// Package repository defines the storage interfaces used by the handlers.
package repository

import (
	"context"
	"errors"
	"time"

	"vocabbackend/internal/model"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email already taken")
	ErrNoteExists = errors.New("note already exists")
)

// UserRepository saves and loads users. It doesn't say which database is used.
type UserRepository interface {
	Create(ctx context.Context, email string, hashedPassword string) (model.User, error)
	GetUserByEmail(ctx context.Context, email string) (model.User, error)
	GetUserByUserID(ctx context.Context, id string) (model.User, error)
	GetUserByGoogleSub(ctx context.Context, sub string) (model.User, error)
	// CreateGoogleUser creates a user without a password, linked to the Google account sub.
	// Returns ErrEmailTaken if the email or sub is already used.
	CreateGoogleUser(ctx context.Context, email, sub string) (model.User, error)
	// LinkGoogle attaches the Google account sub to an existing user.
	// Returns ErrNotFound if the user doesn't exist or is already linked to a Google account.
	LinkGoogle(ctx context.Context, userID, sub string) error
	Delete(ctx context.Context, id string) error
}

// SessionRepository saves login sessions. Only the token's hash is stored.
type SessionRepository interface {
	Create(ctx context.Context, tokenHash string, userID string, expiresAt time.Time) error
	// Refresh extends a valid session and returns its user ID.
	// Returns ErrNotFound if the token doesn't exist or has expired.
	Refresh(ctx context.Context, tokenHash string, expiresAt time.Time) (string, error)

	// Delete removes the session. Deleting a token that doesn't exist is not an error.
	Delete(ctx context.Context, tokenHash string) error
}

type NoteRepository interface {
	Create(ctx context.Context, userID string, notes []model.Note) ([]model.Note, error)
	Update(ctx context.Context, userID string, notes []model.Note) ([]model.Note, error)
	Get(ctx context.Context, userID string, ids []string) ([]model.Note, error)
	Delete(ctx context.Context, userID string, ids []string) error
	Query(ctx context.Context, userID string, query model.NoteQuery) ([]model.Note, error)
}

type VocabRepository interface {
	// Create inserts the entries. If skipExisting is true, entries whose ID is
	// already used are left out of the result instead of returning ErrNoteExists.
	Create(ctx context.Context, userID string, vocabs []model.Vocab, skipExisting bool) ([]model.Vocab, error)
	Update(ctx context.Context, userID string, vocabs []model.Vocab) ([]model.Vocab, error)
	Get(ctx context.Context, userID string, ids []string) ([]model.Vocab, error)
	Delete(ctx context.Context, userID string, ids []string) error
	Query(ctx context.Context, userID string, query model.VocabQuery) ([]model.Vocab, error)
}
