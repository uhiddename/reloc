package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uhiddename/reloc/internal/auth"
)

// closeTimes reports whether a and b differ by less than a microsecond:
// the database keeps microseconds, Go has nanoseconds.
func closeTimes(a, b time.Time) bool {
	d := a.Sub(b)
	return d > -time.Microsecond && d < time.Microsecond
}

// createTestSession starts a session of a new user; both go when the test ends.
func createTestSession(t *testing.T, s *Store) (auth.User, []byte, auth.Session) {
	t.Helper()
	u := createTestUser(t, s, testUser(), testPasswordHash)
	_, hash := auth.NewSessionToken()
	now := time.Now()
	sess, err := s.CreateSession(context.Background(), hash, u.ID, now, now.Add(auth.SessionIdleTTL))
	if err != nil {
		t.Fatal(err)
	}
	return u, hash, sess
}

func TestCreateSession(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := createTestUser(t, s, testUser(), testPasswordHash)
	_, hash := auth.NewSessionToken()
	now := time.Now()
	expires := now.Add(auth.SessionIdleTTL)

	created, err := s.CreateSession(ctx, hash, u.ID, now, expires)
	if err != nil {
		t.Fatal(err)
	}
	if created.UserID != u.ID || !closeTimes(created.ExpiresAt, expires) || created.CreatedAt.IsZero() {
		t.Errorf("CreateSession() = %+v, want user %d, expiring at %v", created, u.ID, expires)
	}

	sess, got, err := s.SessionByTokenHash(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	if sess.UserID != u.ID || !sess.CreatedAt.Equal(created.CreatedAt) || !closeTimes(sess.ExpiresAt, expires) {
		t.Errorf("session = %+v, want %+v", sess, created)
	}
	// the session's own created_at, not the user's
	if sess.CreatedAt.Equal(u.CreatedAt) {
		t.Errorf("session CreatedAt = user CreatedAt %v", u.CreatedAt)
	}
	if got.ID != u.ID || got.Username != u.Username || got.Email != u.Email {
		t.Errorf("user = %+v, want %+v", got, u)
	}
	// the sign-in is recorded with the session
	if got.LastSignInAt == nil || !closeTimes(*got.LastSignInAt, now) {
		t.Errorf("LastSignInAt = %v, want %v", got.LastSignInAt, now)
	}
}

// Neither the session nor the sign-in is written for a user that doesn't exist.
func TestCreateSessionUnknownUser(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, hash := auth.NewSessionToken()
	now := time.Now()

	_, err := s.CreateSession(ctx, hash, -1, now, now.Add(auth.SessionIdleTTL))
	if err == nil {
		t.Fatal("CreateSession() for user -1 succeeded")
	}
	var n int
	if err := s.db.QueryRow(ctx, "select count(*) from sessions where token_hash = $1", hash).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d sessions stored, want 0", n)
	}
}

func TestSessionByTokenHashNotFound(t *testing.T) {
	s := testStore(t)
	_, hash := auth.NewSessionToken()
	if _, _, err := s.SessionByTokenHash(context.Background(), hash); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// An expired session is not found, as if it were gone.
func TestSessionByTokenHashExpired(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, hash, _ := createTestSession(t, s)

	_, err := s.db.Exec(ctx,
		"update sessions set created_at = now() - interval '10 days', expires_at = now() - interval '1 second' where token_hash = $1",
		hash,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SessionByTokenHash(ctx, hash); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestTouchSession(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, hash, _ := createTestSession(t, s)
	seen := time.Now().Add(time.Hour)
	expires := seen.Add(auth.SessionIdleTTL)

	if err := s.TouchSession(ctx, hash, seen, expires); err != nil {
		t.Fatal(err)
	}
	sess, _, err := s.SessionByTokenHash(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !closeTimes(sess.LastSeenAt, seen) || !closeTimes(sess.ExpiresAt, expires) {
		t.Errorf("session = %+v, want seen at %v, expiring at %v", sess, seen, expires)
	}
}

// A session gone meanwhile, by a logout in another tab, is not an error.
func TestTouchSessionGone(t *testing.T) {
	s := testStore(t)
	_, hash := auth.NewSessionToken()
	now := time.Now()
	if err := s.TouchSession(context.Background(), hash, now, now.Add(time.Hour)); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}

// Logout twice, or after the session expired, is still a logout.
func TestDeleteSession(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, hash, _ := createTestSession(t, s)

	for i := range 2 {
		if err := s.DeleteSession(ctx, hash); err != nil {
			t.Fatalf("delete %d: %v", i+1, err)
		}
	}
	if _, _, err := s.SessionByTokenHash(ctx, hash); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: err = %v, want ErrNotFound", err)
	}
}

func TestSessionsCascade(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, hash, _ := createTestSession(t, s)

	if _, err := s.db.Exec(ctx, "delete from users where id = $1", u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(ctx, "select count(*) from sessions where token_hash = $1", hash).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d sessions left after the user was deleted, want 0", n)
	}
}

func TestSessionsChecks(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := createTestUser(t, s, testUser(), testPasswordHash)
	_, hash := auth.NewSessionToken()

	tests := []struct {
		name    string
		hash    []byte
		expires string
	}{
		{"short hash", hash[:31], "now() + interval '1 day'"},
		{"long hash", append(hash[:32:32], 0), "now() + interval '1 day'"},
		{"expires at creation", hash, "now()"},
		{"expired at creation", hash, "now() - interval '1 day'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.db.Exec(ctx,
				"insert into sessions (user_id, token_hash, expires_at) values ($1, $2, "+tt.expires+")",
				u.ID, tt.hash,
			)
			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != "23514" {
				t.Errorf("insert: %v, want check_violation (23514)", err)
			}
		})
	}
}
