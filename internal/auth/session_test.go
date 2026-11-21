package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"testing"
	"time"
)

func TestNewSessionToken(t *testing.T) {
	token, hash := NewSessionToken()

	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != sessionTokenBytes {
		t.Errorf("token %q: %d bytes, %v; want %d bytes of base64url", token, len(raw), err, sessionTokenBytes)
	}
	// the sessions table checks length(token_hash) = 32
	if len(hash) != 32 {
		t.Errorf("hash is %d bytes, want 32", len(hash))
	}
	if !bytes.Equal(hash, HashSessionToken(token)) {
		t.Error("hash != HashSessionToken(token)")
	}

	other, otherHash := NewSessionToken()
	if other == token || bytes.Equal(otherHash, hash) {
		t.Error("two tokens are equal")
	}
}

// Any cookie value hashes, so a garbage one just finds no session.
func TestHashSessionTokenGarbage(t *testing.T) {
	for _, token := range []string{"", "not base64 !", "\x00"} {
		if got := HashSessionToken(token); len(got) != 32 {
			t.Errorf("HashSessionToken(%q) is %d bytes, want 32", token, len(got))
		}
	}
}

func TestSessionExpiresAtIfUsed(t *testing.T) {
	created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	s := Session{CreatedAt: created}
	day := 24 * time.Hour

	tests := []struct {
		name string
		used time.Time
		want time.Time
	}{
		{"right after login", created, created.Add(SessionIdleTTL)},
		{"used later", created.Add(4 * day), created.Add(4*day + SessionIdleTTL)},
		// 7 days from day 23 would be day 30 exactly: the two limits meet
		{"limits meet", created.Add(23 * day), created.Add(SessionMaxTTL)},
		{"near the limit", created.Add(25 * day), created.Add(SessionMaxTTL)},
		{"past the limit", created.Add(40 * day), created.Add(SessionMaxTTL)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.ExpiresAtIfUsed(tt.used); !got.Equal(tt.want) {
				t.Errorf("ExpiresAtIfUsed(%v) = %v, want %v", tt.used, got, tt.want)
			}
		})
	}
}

func TestSessionNeedsTouch(t *testing.T) {
	seen := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	s := Session{LastSeenAt: seen}

	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"same moment", seen, false},
		{"a minute later", seen.Add(time.Minute), false},
		{"just under", seen.Add(SessionTouchEvery - time.Nanosecond), false},
		{"exactly", seen.Add(SessionTouchEvery), true},
		{"a day later", seen.Add(24 * time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.NeedsTouch(tt.now); got != tt.want {
				t.Errorf("NeedsTouch(%v) = %v, want %v", tt.now, got, tt.want)
			}
		})
	}
}

func TestPrincipal(t *testing.T) {
	ctx := context.Background()
	if p, ok := PrincipalFrom(ctx); ok {
		t.Errorf("PrincipalFrom(empty) = %+v, true; want false", p)
	}

	ctx = WithPrincipal(ctx, Principal{User: User{ID: 42}})
	p, ok := PrincipalFrom(ctx)
	if !ok || p.User.ID != 42 {
		t.Errorf("PrincipalFrom() = %+v, %v; want user 42, true", p, ok)
	}

	// another package can't set it: the key is an unexported type
	type principalKey struct{}
	ctx = context.WithValue(context.Background(), principalKey{}, Principal{User: User{ID: 1}})
	if p, ok := PrincipalFrom(ctx); ok {
		t.Errorf("PrincipalFrom(foreign key) = %+v, true; want false", p)
	}
}
