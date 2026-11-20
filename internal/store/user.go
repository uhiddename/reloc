package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uhiddename/reloc/internal/auth"
)

const (
	insertUserSQL = `
insert into users (username, email, password_hash)
values (@username, @email, @password_hash)
returning id, created_at, updated_at
`
	userColumns    = `u.id, u.created_at, u.updated_at, u.username, u.email, u.last_sign_in_at`
	selectUsersSQL = `
select ` + userColumns + `
from users u
`
	selectCredentialsSQL = `
select ` + userColumns + `, u.password_hash
from users u
`
)

var (
	ErrUsernameTaken  = errors.New("username is already taken")
	ErrUserEmailTaken = errors.New("user email is already taken")
)

func (s *Store) CreateUser(ctx context.Context, u auth.User, passwordHash string) (auth.User, error) {
	u, err := s.createUser(ctx, u, passwordHash)
	if err != nil {
		return auth.User{}, fmt.Errorf("store: create user: %w", err)
	}
	return u, nil
}

func (s *Store) UserByEmail(ctx context.Context, email string) (auth.User, error) {
	u, err := s.userByEmail(ctx, email)
	if err != nil {
		return auth.User{}, fmt.Errorf("store: user by email: %w", err)
	}
	return u, nil
}

func (s *Store) CredentialsByEmail(ctx context.Context, email string) (auth.Credentials, error) {
	c, err := s.credentialsByEmail(ctx, email)
	if err != nil {
		return auth.Credentials{}, fmt.Errorf("store: credentials by email: %w", err)
	}
	return c, nil
}

type userRow struct {
	ID           int64      `db:"id"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"`
	Username     string     `db:"username"`
	Email        string     `db:"email"`
	LastSignInAt *time.Time `db:"last_sign_in_at"`
}

func (r userRow) user() (auth.User, error) {
	return auth.User{
		ID:           r.ID,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
		Username:     r.Username,
		Email:        r.Email,
		LastSignInAt: r.LastSignInAt,
	}, nil
}

func userConflict(err error) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || pgErr.Code != pgErrCodeUniqueViolation {
		return err
	}
	switch pgErr.ConstraintName {
	case "users_username_key":
		return fmt.Errorf("%w: %s", ErrUsernameTaken, pgErr.ConstraintName)
	case "users_email_key":
		return fmt.Errorf("%w: %s", ErrUserEmailTaken, pgErr.ConstraintName)
	}
	return err
}

func (s *Store) createUser(ctx context.Context, u auth.User, passwordHash string) (auth.User, error) {
	err := s.db.QueryRow(ctx, insertUserSQL, pgx.NamedArgs{
		"username":      u.Username,
		"email":         u.Email,
		"password_hash": passwordHash,
	}).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return auth.User{}, userConflict(err)
	}
	return u, nil
}

func (s *Store) userByEmail(ctx context.Context, email string) (auth.User, error) {
	var zero auth.User
	pgRows, err := s.db.Query(ctx, selectUsersSQL+"where u.email = @email", pgx.NamedArgs{"email": email})
	if err != nil {
		return zero, err
	}
	row, err := pgx.CollectExactlyOneRow(pgRows, pgx.RowToStructByName[userRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return zero, ErrNotFound
	case err != nil:
		return zero, err
	}
	return row.user()
}

type credentialsRow struct {
	userRow
	PasswordHash string `db:"password_hash"`
}

func (s *Store) credentialsByEmail(ctx context.Context, email string) (auth.Credentials, error) {
	var zero auth.Credentials
	pgRows, err := s.db.Query(ctx, selectCredentialsSQL+"where u.email = @email", pgx.NamedArgs{"email": email})
	if err != nil {
		return zero, err
	}
	row, err := pgx.CollectExactlyOneRow(pgRows, pgx.RowToStructByName[credentialsRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return zero, ErrNotFound
	case err != nil:
		return zero, err
	}
	u, err := row.user()
	if err != nil {
		return zero, err
	}
	return auth.Credentials{User: u, PasswordHash: row.PasswordHash}, nil
}
