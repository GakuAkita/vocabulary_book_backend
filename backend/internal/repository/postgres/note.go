package postgres

import (
	"context"
	"database/sql"
	"errors"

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

func (r *NoteRepository) Create(ctx context.Context, userID, text string) (model.Note, error) {
	n := model.Note{Text: text}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO note (user_id, text) VALUES ($1, $2) RETURNING id, created_at, updated_at`,
		userID, text,
	).Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}

func (r *NoteRepository) Get(ctx context.Context, userID, id string) (model.Note, error) {
	var n model.Note
	err := r.db.QueryRowContext(ctx,
		`SELECT id, text, created_at, updated_at FROM note WHERE id = $1 AND user_id = $2`,
		id, userID,
	).Scan(&n.ID, &n.Text, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) || isInvalidID(err) {
		return n, repository.ErrNotFound
	}
	return n, err
}

// List returns the user's notes, newest first.
func (r *NoteRepository) List(ctx context.Context, userID string) ([]model.Note, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, text, created_at, updated_at FROM note WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := []model.Note{} // not nil, so the JSON is [] instead of null
	for rows.Next() {
		var n model.Note
		if err := rows.Scan(&n.ID, &n.Text, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

func (r *NoteRepository) Delete(ctx context.Context, userID, id string) error {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM note WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if isInvalidID(err) {
		return repository.ErrNotFound
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return repository.ErrNotFound
	}
	return nil
}

// isInvalidID reports whether err means the id wasn't a valid UUID.
// We treat that as "not found" instead of a 500.
func isInvalidID(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == invalidTextRepresentation
}
