// Package repository defines the storage interfaces used by the handlers.
package repository

import (
	"context"
	"errors"

	"vocabbackend/internal/model"
)

var ErrNotFound = errors.New("not found")

// UserRepository saves and loads users. It doesn't say which database is used.
type UserRepository interface {
	Create(ctx context.Context, name string, email string) (model.User, error)
	Get(ctx context.Context, id string) (model.User, error)
	Delete(ctx context.Context, id string) error
}

type NoteRepository interface {
	Create(ctx context.Context, userID string, text string) (model.Note, error)
	Get(ctx context.Context, userID string, id string) (model.Note, error)
	List(ctx context.Context, userID string) ([]model.Note, error)
	Delete(ctx context.Context, userID string, id string) error
}

type VocabRepository interface {
	Create(ctx context.Context, userID string, word string, exampleSentences string, comment string) (model.Vocab, error)
	Get(ctx context.Context, userID string, id string) (model.Vocab, error)
	Search(ctx context.Context, userID string, query string) ([]model.Vocab, error)
	Delete(ctx context.Context, userID string, id string) error
}
