package postgres

import (
	"context"
	"database/sql"
	"errors"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

// errNotImplemented is returned by the stubs below until they are written.
var errNotImplemented = errors.New("not implemented")

type VocabRepository struct {
	db *sql.DB
}

func NewVocabRepository(db *sql.DB) *VocabRepository {
	return &VocabRepository{db: db}
}

// Compile-time check that VocabRepository implements the interface.
var _ repository.VocabRepository = (*VocabRepository)(nil)

// Every query must filter by user_id, so a user can only ever touch their own vocab.

// Create inserts a vocab entry and returns it with its ID and timestamps.
func (r *VocabRepository) Create(ctx context.Context, userID string, word string, exampleSentences string, comment string) (model.Vocab, error) {
	// TODO: INSERT INTO vocabulary (user_id, word, example_sentences, comment) VALUES (...)
	//       RETURNING id, created_at, updated_at, word, example_sentences, comment
	return model.Vocab{}, errNotImplemented
}

// Get returns one vocab entry. Returns ErrNotFound if it doesn't exist or belongs to another user.
func (r *VocabRepository) Get(ctx context.Context, userID string, id string) (model.Vocab, error) {
	// TODO: SELECT ... FROM vocabulary WHERE id = $1 AND user_id = $2
	return model.Vocab{}, errNotImplemented
}

// Search returns the user's vocab entries that match the query.
func (r *VocabRepository) Search(ctx context.Context, userID string, query string) ([]model.Vocab, error) {
	// TODO: SELECT ... FROM vocabulary WHERE user_id = $1 AND word ILIKE ...
	return nil, errNotImplemented
}

// Delete removes one vocab entry.
func (r *VocabRepository) Delete(ctx context.Context, userID string, id string) error {
	// TODO: DELETE FROM vocabulary WHERE id = $1 AND user_id = $2
	return errNotImplemented
}
