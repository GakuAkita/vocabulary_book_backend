package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

// invalidTextRepresentation is the Postgres error code for a value that can't be parsed,
// e.g. "abc" given where a UUID is expected.
const invalidTextRepresentation = "22P02"

type NoteRepository struct {
	db *sql.DB
}

func NewNoteRepository(db *sql.DB) *NoteRepository {
	return &NoteRepository{db: db}
}

// Compile-time check that NoteRepository implements the interface.
var _ repository.NoteRepository = (*NoteRepository)(nil)

// Every query filters by user_id, so a user can only ever touch their own notes.
// Create, Update and Delete run in one transaction: either every note is saved, or none.

// Create inserts the notes with the IDs the client chose.
// Returns ErrNoteExists (wrapped with the ID) if an ID is already used.
func (r *NoteRepository) Create(ctx context.Context, userID string, notes []model.Note) ([]model.Note, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // undoes everything if we return before Commit

	saved := make([]model.Note, 0, len(notes))
	for _, n := range notes {
		var s model.Note
		err := tx.QueryRowContext(ctx,
			`INSERT INTO note (id, user_id, text) VALUES ($1, $2, $3)
			RETURNING id, text, created_at, updated_at`,
			n.ID, userID, n.Text,
		).Scan(&s.ID, &s.Text, &s.CreatedAt, &s.UpdatedAt)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return nil, fmt.Errorf("note %s: %w", n.ID, repository.ErrNoteExists)
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, s)
	}
	return saved, tx.Commit()
}

// Update changes the text of existing notes.
// Returns ErrNotFound (wrapped with the ID) if a note doesn't exist or isn't the user's.
func (r *NoteRepository) Update(ctx context.Context, userID string, notes []model.Note) ([]model.Note, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	saved := make([]model.Note, 0, len(notes))
	for _, n := range notes {
		var s model.Note
		err := tx.QueryRowContext(ctx,
			`UPDATE note SET text = $1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $2 AND user_id = $3
			RETURNING id, text, created_at, updated_at`,
			n.Text, n.ID, userID,
		).Scan(&s.ID, &s.Text, &s.CreatedAt, &s.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) || isInvalidID(err) {
			return nil, fmt.Errorf("note %s: %w", n.ID, repository.ErrNotFound)
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, s)
	}
	return saved, tx.Commit()
}

// Get returns the user's notes with the given IDs, newest first, in one query.
// IDs that don't exist or belong to someone else are left out of the result.
// It's a single read, so it needs no transaction.
func (r *NoteRepository) Get(ctx context.Context, userID string, ids []string) ([]model.Note, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, text, created_at, updated_at FROM note
		WHERE id = ANY($1) AND user_id = $2
		ORDER BY created_at DESC`,
		ids, userID,
	)
	if isInvalidID(err) {
		return nil, repository.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := make([]model.Note, 0, len(ids)) // not nil, so the JSON is [] instead of null
	for rows.Next() {
		var n model.Note
		if err := rows.Scan(&n.ID, &n.Text, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// Query returns up to query.Limit of the user's notes, newest first.
// Each time filter is skipped when it's the zero time. Start times are inclusive
// and end times exclusive, so a client can page backwards by passing the oldest
// created_at it received as the next end_created_at without getting duplicates.
func (r *NoteRepository) Query(ctx context.Context, userID string, query model.NoteQuery) ([]model.Note, error) {
	// A NULL parameter turns its condition off: ($2 IS NULL OR ...) is then always true.
	// This keeps the SQL fixed instead of building the WHERE clause as a string.
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, text, created_at, updated_at FROM note
		WHERE user_id = $1
		AND ($2::timestamptz IS NULL OR created_at >= $2)
		AND ($3::timestamptz IS NULL OR created_at <  $3)
		AND ($4::timestamptz IS NULL OR updated_at >= $4)
		AND ($5::timestamptz IS NULL OR updated_at <  $5)
		ORDER BY created_at DESC
		LIMIT $6`,
		userID,
		nullIfZero(query.StartCreatedAt),
		nullIfZero(query.EndCreatedAt),
		nullIfZero(query.StartUpdatedAt),
		nullIfZero(query.EndUpdatedAt),
		query.Limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := make([]model.Note, 0) // not nil, so the JSON is [] instead of null
	for rows.Next() {
		var n model.Note
		if err := rows.Scan(&n.ID, &n.Text, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// nullIfZero turns the zero time into nil, which is sent to Postgres as NULL.
func nullIfZero(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// Delete removes the notes.
// Returns ErrNotFound (wrapped with the ID) if a note doesn't exist or isn't the user's.
func (r *NoteRepository) Delete(ctx context.Context, userID string, ids []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, id := range ids {
		result, err := tx.ExecContext(ctx,
			`DELETE FROM note WHERE id = $1 AND user_id = $2`,
			id, userID,
		)
		if isInvalidID(err) {
			return fmt.Errorf("note %s: %w", id, repository.ErrNotFound)
		}
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("note %s: %w", id, repository.ErrNotFound)
		}
	}
	return tx.Commit()
}

// isInvalidID reports whether err means the id wasn't a valid UUID.
// We treat that as "not found" instead of a 500.
func isInvalidID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == invalidTextRepresentation
}
