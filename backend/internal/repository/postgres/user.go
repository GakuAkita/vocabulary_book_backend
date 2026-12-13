package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

// uniqueViolation is the Postgres error code for a UNIQUE constraint failure.
const uniqueViolation = "23505"

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Compile-time check that UserRepository implements the interface.
var _ repository.UserRepository = (*UserRepository)(nil)

func (r *UserRepository) Create(ctx context.Context, email, hashedPassword string) (model.User, error) {
	u := model.User{Email: email, HashedPassword: hashedPassword}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO users (email, hashed_password) VALUES ($1, $2) RETURNING id, created_at`,
		email, hashedPassword,
	).Scan(&u.ID, &u.CreatedAt)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return u, repository.ErrEmailTaken
	}
	return u, err
}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	return r.getOne(ctx, `WHERE email = $1`, email)
}

func (r *UserRepository) GetUserByUserID(ctx context.Context, id string) (model.User, error) {
	return r.getOne(ctx, `WHERE id = $1`, id)
}

func (r *UserRepository) GetUserByGoogleSub(ctx context.Context, sub string) (model.User, error) {
	return r.getOne(ctx, `WHERE google_sub = $1`, sub)
}

// CreateGoogleUser creates a user without a password (hashed_password stays NULL).
func (r *UserRepository) CreateGoogleUser(ctx context.Context, email, sub string) (model.User, error) {
	u := model.User{Email: email}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO users (email, google_sub) VALUES ($1, $2) RETURNING id, created_at`,
		email, sub,
	).Scan(&u.ID, &u.CreatedAt)

	// The email or the sub was taken in the meantime (e.g. two sign-ins at the same moment).
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return u, repository.ErrEmailTaken
	}
	return u, err
}

// LinkGoogle sets google_sub only if it is still NULL, so an account that is already
// linked can't be taken over by a different Google account.
func (r *UserRepository) LinkGoogle(ctx context.Context, userID, sub string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE users SET google_sub = $2 WHERE id = $1 AND google_sub IS NULL`,
		userID, sub,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		// This Google account is already linked to another user.
		return repository.ErrNotFound
	}
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return repository.ErrNotFound
	}
	return nil
}

// getOne loads a single user matching the WHERE clause.
// hashed_password is NULL for Google-only users, so COALESCE turns it into "".
func (r *UserRepository) getOne(ctx context.Context, where string, arg string) (model.User, error) {
	var u model.User
	err := r.db.QueryRowContext(ctx,
		`SELECT id, email, COALESCE(hashed_password, ''), created_at FROM users `+where, arg,
	).Scan(&u.ID, &u.Email, &u.HashedPassword, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, repository.ErrNotFound
	}
	return u, err
}

func (r *UserRepository) Delete(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM users WHERE id = $1`, id,
	)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return repository.ErrNotFound
	}
	return nil
}
