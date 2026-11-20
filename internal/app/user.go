package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/uhiddename/reloc/internal/auth"
	"github.com/uhiddename/reloc/internal/store"
)

var ErrBadCredentials = errors.New("wrong email or password")

func (a *App) CreateUser(ctx context.Context, u auth.User, password string) (auth.User, error) {
	u, err := a.createUser(ctx, u, password)
	if err != nil {
		return auth.User{}, fmt.Errorf("app: create user: %w", err)
	}
	return u, nil
}

func (a *App) Login(ctx context.Context, email, password string) (auth.User, error) {
	var zero auth.User
	c, err := a.store.CredentialsByEmail(ctx, normalizeEmail(email))
	switch {
	case errors.Is(err, store.ErrNotFound):
		auth.DummyCheckPassword(password)
		return zero, ErrBadCredentials
	case err != nil:
		return zero, fmt.Errorf("app: login: %w", err)
	}
	ok, err := auth.CheckPassword(c.PasswordHash, password)
	if err != nil {
		return zero, fmt.Errorf("app: login: %w", err)
	}
	if !ok {
		return zero, ErrBadCredentials
	}
	return c.User, nil
}

func (a *App) createUser(ctx context.Context, u auth.User, password string) (auth.User, error) {
	var zero auth.User
	u.Email = normalizeEmail(u.Email)
	if err := auth.ValidateUsername(u.Username); err != nil {
		return zero, err
	}
	if err := auth.ValidateEmail(u.Email); err != nil {
		return zero, err
	}
	if err := auth.ValidatePassword(password); err != nil {
		return zero, err
	}
	u, err := a.store.CreateUser(ctx, u, auth.HashPassword(password))
	if err != nil {
		return zero, err
	}
	return u, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
