package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"vocabbackend/internal/repository"
)

type SessionRepository struct {
	db *sql.DB
}

func NewSessionRepository(db *sql.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// Compile-time check that SessionRepository implements the interface.
var _ repository.SessionRepository = (*SessionRepository)(nil)

func (r *SessionRepository) Create(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt,
	)
	return err
}

// Refresh checks and extends the session in one statement, so it can't expire in between.
func (r *SessionRepository) Refresh(ctx context.Context, tokenHash string, expiresAt time.Time) (string, error) {
	var userID string
	err := r.db.QueryRowContext(ctx,
		`UPDATE sessions
		 SET expires_at = $2
		 WHERE token_hash = $1 AND expires_at > now()
		 RETURNING user_id`,
		tokenHash, expiresAt,
	).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", repository.ErrNotFound
	}
	return userID, err
}

func (r *SessionRepository) Delete(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE token_hash = $1`,
		tokenHash,
	)
	return err
}
