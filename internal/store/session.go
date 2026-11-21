package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/uhiddename/reloc/internal/auth"
)

const (
	insertSessionSQL = `
insert into sessions (user_id, token_hash, expires_at)
values (@user_id, @token_hash, @expires_at)
returning created_at
`
	selectSessionSQL = `
select
	` + userColumns + `,
	s.created_at as session_created_at, s.last_seen_at, s.expires_at
from sessions s
join users u on u.id = s.user_id
where s.token_hash = @token_hash
  and s.expires_at > @now
`
	touchSessionSQL = `
update sessions
set last_seen_at = @last_seen_at,
	expires_at = @expires_at
where token_hash = @token_hash
`
	deleteSessionSQL = `
delete from sessions
where token_hash = @token_hash
`
	setLastSignInAtSQL = `
update users
set last_sign_in_at = @at
where id = @id
`
)

// CreateSession starts a session and records the sign-in, both or neither.
func (s *Store) CreateSession(
	ctx context.Context,
	tokenHash []byte,
	userID int64,
	now, expiresAt time.Time,
) (auth.Session, error) {
	sess := auth.Session{UserID: userID, LastSeenAt: now, ExpiresAt: expiresAt}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, insertSessionSQL, pgx.StrictNamedArgs{
			"user_id":    userID,
			"token_hash": tokenHash,
			"expires_at": expiresAt,
		}).Scan(&sess.CreatedAt)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, setLastSignInAtSQL, pgx.StrictNamedArgs{
			"id": userID,
			"at": now,
		})
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return auth.Session{}, fmt.Errorf("store: create session: %w", err)
	}
	return sess, nil
}

type sessionRow struct {
	userRow
	SessionCreatedAt time.Time `db:"session_created_at"`
	LastSeenAt       time.Time `db:"last_seen_at"`
	ExpiresAt        time.Time `db:"expires_at"`
}

func (r sessionRow) session() (auth.Session, error) {
	return auth.Session{
		UserID:     r.ID,
		CreatedAt:  r.SessionCreatedAt,
		LastSeenAt: r.LastSeenAt,
		ExpiresAt:  r.ExpiresAt,
	}, nil
}

func (s *Store) SessionByTokenHash(
	ctx context.Context,
	tokenHash []byte,
) (auth.Session, auth.User, error) {
	sess, u, err := s.sessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return auth.Session{},
			auth.User{},
			fmt.Errorf("store: session by token hash: %w", err)
	}
	return sess, u, nil
}

func (s *Store) TouchSession(
	ctx context.Context,
	tokenHash []byte,
	lastSeenAt, expiresAt time.Time,
) error {
	if _, err := s.db.Exec(ctx, touchSessionSQL, pgx.StrictNamedArgs{
		"token_hash":   tokenHash,
		"last_seen_at": lastSeenAt,
		"expires_at":   expiresAt,
	}); err != nil {
		return fmt.Errorf("store: touch session: %w", err)
	}
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.db.Exec(ctx, deleteSessionSQL, pgx.StrictNamedArgs{
		"token_hash": tokenHash,
	}); err != nil {
		return fmt.Errorf("store: delete session: %w", err)
	}
	return nil
}

func (s *Store) sessionByTokenHash(ctx context.Context, tokenHash []byte) (auth.Session, auth.User, error) {
	pgRows, err := s.db.Query(ctx, selectSessionSQL, pgx.StrictNamedArgs{
		"token_hash": tokenHash,
		"now":        time.Now(),
	})
	if err != nil {
		return auth.Session{}, auth.User{}, err
	}
	row, err := pgx.CollectExactlyOneRow(pgRows, pgx.RowToStructByName[sessionRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return auth.Session{}, auth.User{}, ErrNotFound
	case err != nil:
		return auth.Session{}, auth.User{}, err
	}
	u, err := row.user()
	if err != nil {
		return auth.Session{}, auth.User{}, err
	}
	sess, err := row.session()
	if err != nil {
		return auth.Session{}, auth.User{}, err
	}
	return sess, u, nil
}
