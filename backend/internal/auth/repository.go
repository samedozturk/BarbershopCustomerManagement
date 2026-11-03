package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type repository struct{ db queryRower }

type user struct {
	id           int64
	passwordHash string
}

func (r repository) create(ctx context.Context, email, passwordHash string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx,
		"INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id",
		email, passwordHash,
	).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return 0, errEmailExists
	}
	return id, err
}

func (r repository) findByEmail(ctx context.Context, email string) (user, error) {
	var u user
	err := r.db.QueryRow(ctx,
		"SELECT id, password_hash FROM users WHERE email = $1",
		email,
	).Scan(&u.id, &u.passwordHash)
	return u, err
}
