package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

type VocabRepository struct {
	db *sql.DB
}

func NewVocabRepository(db *sql.DB) *VocabRepository {
	return &VocabRepository{db: db}
}

// Compile-time check that VocabRepository implements the interface.
var _ repository.VocabRepository = (*VocabRepository)(nil)

// Every query filters by user_id, so a user can only ever touch their own vocab.
// Create, Update and Delete run in one transaction: either every entry is saved, or none.
//
// word, example_sentences and comment are nullable in the table. An empty string is
// stored as NULL (NULLIF) and NULL is read back as "" (COALESCE), so Go only sees strings.

// vocabColumns is the column list every SELECT / RETURNING reads, in scanVocab's order.
const vocabColumns = `id, created_at, updated_at,
	COALESCE(word, ''), COALESCE(example_sentences, ''), COALESCE(comment, '')`

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanVocab(s scanner) (model.Vocab, error) {
	var v model.Vocab
	err := s.Scan(&v.ID, &v.CreatedAt, &v.UpdatedAt, &v.Word, &v.ExampleSentences, &v.Comment)
	return v, err
}

// Create inserts the entries with the IDs the client chose.
// Returns ErrNoteExists (wrapped with the ID) if an ID is already used.
func (r *VocabRepository) Create(ctx context.Context, userID string, vocabs []model.Vocab) ([]model.Vocab, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // undoes everything if we return before Commit

	saved := make([]model.Vocab, 0, len(vocabs))
	for _, v := range vocabs {
		s, err := scanVocab(tx.QueryRowContext(ctx,
			`INSERT INTO vocabulary (id, user_id, word, example_sentences, comment)
			VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''))
			RETURNING `+vocabColumns,
			v.ID, userID, v.Word, v.ExampleSentences, v.Comment,
		))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return nil, fmt.Errorf("vocab %s: %w", v.ID, repository.ErrNoteExists)
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, s)
	}
	return saved, tx.Commit()
}

// Update replaces the word, example sentences and comment of existing entries.
// Returns ErrNotFound (wrapped with the ID) if an entry doesn't exist or isn't the user's.
func (r *VocabRepository) Update(ctx context.Context, userID string, vocabs []model.Vocab) ([]model.Vocab, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	saved := make([]model.Vocab, 0, len(vocabs))
	for _, v := range vocabs {
		s, err := scanVocab(tx.QueryRowContext(ctx,
			`UPDATE vocabulary SET
				word = NULLIF($1, ''),
				example_sentences = NULLIF($2, ''),
				comment = NULLIF($3, ''),
				updated_at = CURRENT_TIMESTAMP
			WHERE id = $4 AND user_id = $5
			RETURNING `+vocabColumns,
			v.Word, v.ExampleSentences, v.Comment, v.ID, userID,
		))
		if errors.Is(err, sql.ErrNoRows) || isInvalidID(err) {
			return nil, fmt.Errorf("vocab %s: %w", v.ID, repository.ErrNotFound)
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, s)
	}
	return saved, tx.Commit()
}

// Get returns the user's entries with the given IDs, newest first, in one query.
// IDs that don't exist or belong to someone else are left out of the result.
func (r *VocabRepository) Get(ctx context.Context, userID string, ids []string) ([]model.Vocab, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+vocabColumns+` FROM vocabulary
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
	return collectVocabs(rows)
}

// Query returns up to query.Limit of the user's entries, newest first.
// Each time filter is skipped when it's the zero time. Start times are inclusive
// and end times exclusive, the same as NoteRepository.Query.
// func (r *VocabRepository) Query(ctx context.Context, userID string, query model.VocabQuery) ([]model.Vocab, error) {
// 	rows, err := r.db.QueryContext(ctx,
// 		`SELECT `+vocabColumns+` FROM vocabulary
// 		WHERE user_id = $1
// 		AND ($2::timestamptz IS NULL OR created_at >= $2)
// 		AND ($3::timestamptz IS NULL OR created_at <  $3)
// 		AND ($4::timestamptz IS NULL OR updated_at >= $4)
// 		AND ($5::timestamptz IS NULL OR updated_at <  $5)
// 		ORDER BY created_at DESC
// 		LIMIT $6`,
// 		userID,
// 		nullIfZero(query.StartCreatedAt),
// 		nullIfZero(query.EndCreatedAt),
// 		nullIfZero(query.StartUpdatedAt),
// 		nullIfZero(query.EndUpdatedAt),
// 		query.Limit,
// 	)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return collectVocabs(rows)
// }

// collectVocabs reads every row and closes rows.
func collectVocabs(rows *sql.Rows) ([]model.Vocab, error) {
	defer rows.Close()

	vocabs := make([]model.Vocab, 0) // not nil, so the JSON is [] instead of null
	for rows.Next() {
		v, err := scanVocab(rows)
		if err != nil {
			return nil, err
		}
		vocabs = append(vocabs, v)
	}
	return vocabs, rows.Err()
}

// Delete removes the entries.
// Returns ErrNotFound (wrapped with the ID) if an entry doesn't exist or isn't the user's.
func (r *VocabRepository) Delete(ctx context.Context, userID string, ids []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, id := range ids {
		result, err := tx.ExecContext(ctx,
			`DELETE FROM vocabulary WHERE id = $1 AND user_id = $2`,
			id, userID,
		)
		if isInvalidID(err) {
			return fmt.Errorf("vocab %s: %w", id, repository.ErrNotFound)
		}
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("vocab %s: %w", id, repository.ErrNotFound)
		}
	}
	return tx.Commit()
}

func (r *VocabRepository) Search(ctx context.Context, userID string) ([]model.Vocab, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return nil, nil
}
