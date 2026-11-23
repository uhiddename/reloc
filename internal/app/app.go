package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/uhiddename/reloc/internal/store"
	"golang.org/x/crypto/ssh"
)

var ErrNoAuth = errors.New("ssh key is not configured")

type App struct {
	store      *store.Store
	auth       ssh.AuthMethod
	applyLocks serverLocks
}

func New(s *store.Store) *App {
	return &App{store: s}
}

// WithAuth returns an App that connects to hosts using auth. The new App has
// its own apply locks, so call it once, not per request.
func (a *App) WithAuth(auth ssh.AuthMethod) *App {
	return &App{store: a.store, auth: auth}
}

func (a *App) Ping(ctx context.Context) error {
	if err := a.store.Ping(ctx); err != nil {
		return fmt.Errorf("app: ping: %w", err)
	}
	return nil
}
