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
