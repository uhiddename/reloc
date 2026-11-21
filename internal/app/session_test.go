package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/uhiddename/reloc/internal/auth"
)

// login creates a user and logs in; the user and its sessions go when the
// test ends.
func (e testEnv) login(t *testing.T) (auth.User, string) {
	t.Helper()
	ctx := context.Background()
	u := testUser()
	e.deleteUserOnCleanup(t, u.Username)
	if _, err := e.app.CreateUser(ctx, u, testPassword); err != nil {
		t.Fatal(err)
	}
	got, token, err := e.app.SignIn(ctx, u.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return got, token
}

// sessionTimes reads the session's last_seen_at and expires_at as stored.
func (e testEnv) sessionTimes(t *testing.T, token string) (lastSeen, expires time.Time) {
	t.Helper()
	err := e.db.QueryRow(context.Background(),
		"select last_seen_at, expires_at from sessions where token_hash = $1",
		auth.HashSessionToken(token),
	).Scan(&lastSeen, &expires)
	if err != nil {
		t.Fatal(err)
	}
	return lastSeen, expires
}

func (e testEnv) execSession(t *testing.T, token, set string) {
	t.Helper()
	_, err := e.db.Exec(context.Background(),
		"update sessions set "+set+" where token_hash = $1",
		auth.HashSessionToken(token),
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoginSession(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	before := time.Now()
	u, token := e.login(t)

	if u.LastSignInAt == nil || u.LastSignInAt.Before(before) {
		t.Errorf("LastSignInAt = %v, want now", u.LastSignInAt)
	}
	got, err := e.app.Authenticate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID {
		t.Errorf("Authenticate() = user %d, want %d", got.ID, u.ID)
	}

	_, expires := e.sessionTimes(t, token)
	want := before.Add(auth.SessionIdleTTL)
	if expires.Before(want.Add(-time.Second)) || expires.After(want.Add(time.Minute)) {
		t.Errorf("expires_at = %v, want about %v", expires, want)
	}
}

// Every login is a new session with its own token; the old ones live on.
func TestLoginTwice(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u, first := e.login(t)

	_, second, err := e.app.SignIn(ctx, u.Email, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatal("two logins gave the same token")
	}
	for _, token := range []string{first, second} {
		if _, err := e.app.Authenticate(ctx, token); err != nil {
			t.Errorf("Authenticate() err = %v", err)
		}
	}
}

func TestAuthenticateRefused(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	_, expired := e.login(t)
	e.execSession(t, expired, "created_at = now() - interval '10 days', expires_at = now() - interval '1 second'")
	_, loggedOut := e.login(t)
	if err := e.app.SignOut(ctx, loggedOut); err != nil {
		t.Fatal(err)
	}
	unknown, _ := auth.NewSessionToken()

	tests := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"garbage", "not a token"},
		{"unknown", unknown},
		{"expired", expired},
		{"logged out", loggedOut},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := e.app.Authenticate(ctx, tt.token)
			if !errors.Is(err, ErrNoSession) {
				t.Errorf("Authenticate() err = %v, want ErrNoSession", err)
			}
			if u != (auth.User{}) {
				t.Errorf("Authenticate() = %+v, want the zero User", u)
			}
		})
	}
}

// A use is written at most once per SessionTouchEvery, and it moves the
// end of the session forward.
func TestAuthenticateTouch(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	t.Run("seen long ago", func(t *testing.T) {
		_, token := e.login(t)
		e.execSession(t, token, "last_seen_at = now() - interval '2 hours', expires_at = now() + interval '1 day'")
		before := time.Now()

		if _, err := e.app.Authenticate(ctx, token); err != nil {
			t.Fatal(err)
		}
		lastSeen, expires := e.sessionTimes(t, token)
		if lastSeen.Before(before) {
			t.Errorf("last_seen_at = %v, want now", lastSeen)
		}
		if want := before.Add(auth.SessionIdleTTL); expires.Before(want) {
			t.Errorf("expires_at = %v, want at least %v", expires, want)
		}
	})

	t.Run("seen recently", func(t *testing.T) {
		_, token := e.login(t)
		e.execSession(t, token, "last_seen_at = now() - interval '1 minute', expires_at = now() + interval '1 day'")
		wantSeen, wantExpires := e.sessionTimes(t, token)

		if _, err := e.app.Authenticate(ctx, token); err != nil {
			t.Fatal(err)
		}
		lastSeen, expires := e.sessionTimes(t, token)
		if !lastSeen.Equal(wantSeen) || !expires.Equal(wantExpires) {
			t.Errorf("session written: %v, %v; want %v, %v unchanged", lastSeen, expires, wantSeen, wantExpires)
		}
	})

	// SessionMaxTTL after login, the session ends however often it is used
	t.Run("absolute limit", func(t *testing.T) {
		_, token := e.login(t)
		e.execSession(t, token, "created_at = now() - interval '29 days', last_seen_at = now() - interval '2 hours'")
		var created time.Time
		err := e.db.QueryRow(ctx, "select created_at from sessions where token_hash = $1",
			auth.HashSessionToken(token)).Scan(&created)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := e.app.Authenticate(ctx, token); err != nil {
			t.Fatal(err)
		}
		_, expires := e.sessionTimes(t, token)
		if want := created.Add(auth.SessionMaxTTL); !expires.Equal(want) {
			t.Errorf("expires_at = %v, want %v", expires, want)
		}
	})
}

// Logout twice, or with a token that never was, is still a logout.
func TestLogout(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	_, token := e.login(t)

	for _, tok := range []string{token, token, "not a token"} {
		if err := e.app.SignOut(ctx, tok); err != nil {
			t.Errorf("Logout(%q) err = %v", tok, err)
		}
	}
	if _, err := e.app.Authenticate(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("after logout: err = %v, want ErrNoSession", err)
	}
}
