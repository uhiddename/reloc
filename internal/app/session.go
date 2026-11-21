package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/uhiddename/reloc/internal/auth"
	"github.com/uhiddename/reloc/internal/store"
)

var ErrNoSession = errors.New("no session")

func (a *App) SignIn(ctx context.Context, email, password string) (auth.User, string, error) {
	var zero auth.User
	c, err := a.store.CredentialsByEmail(ctx, normalizeEmail(email))
	switch {
	case errors.Is(err, store.ErrNotFound):
		auth.DummyCheckPassword(password)
		return zero, "", ErrBadCredentials
	case err != nil:
		return zero, "", fmt.Errorf("app: login: %w", err)
	}
	ok, err := auth.CheckPassword(c.PasswordHash, password)
	if err != nil {
		return zero, "", fmt.Errorf("app: login: %w", err)
	}
	if !ok {
		return zero, "", ErrBadCredentials
	}
	token, hash := auth.NewSessionToken()
	now := time.Now()

	_, err = a.store.CreateSession(ctx, hash, c.ID, now, now.Add(auth.SessionIdleTTL))
	if err != nil {
		return zero, "", fmt.Errorf("app: login: %w", err)
	}
	c.LastSignInAt = &now

	return c.User, token, nil
}

// Authenticate returns the user of a live session and extends it.
func (a *App) Authenticate(ctx context.Context, token string) (auth.User, error) {
	hash := auth.HashSessionToken(token)
	sess, u, err := a.store.SessionByTokenHash(ctx, hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return auth.User{}, ErrNoSession
	case err != nil:
		return auth.User{}, fmt.Errorf("app: authenticate: %w", err)
	}
	now := time.Now()
	if sess.NeedsTouch(now) {
		if err := a.store.TouchSession(ctx, hash, now, sess.ExpiresAtIfUsed(now)); err != nil {
			slog.Warn("app: touch session", "err", err)
		}
	}
	return u, nil
}

// SignOut ends the session; an unknown or expired token is not an error.
func (a *App) SignOut(ctx context.Context, token string) error {
	if err := a.store.DeleteSession(ctx, auth.HashSessionToken(token)); err != nil {
		return fmt.Errorf("app: logout: %w", err)
	}
	return nil
}
