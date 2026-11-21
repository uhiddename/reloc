package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

const (
	sessionTokenBytes = 32

	// A session unused this long ends.
	SessionIdleTTL = 7 * 24 * time.Hour
	// A session ends this long after login, used or not.
	SessionMaxTTL = 30 * 24 * time.Hour
	// last_seen_at and expires_at are written at most this often.
	SessionTouchEvery = time.Hour
)

type Session struct {
	UserID     int64
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// NewSessionToken returns a random token for the cookie and its hash for
// the database. Only the hash is stored, so a copy of the database can't
// be used to log in.
func NewSessionToken() (token string, hash []byte) {
	b := make([]byte, sessionTokenBytes)
	rand.Read(b) // never fails since Go 1.24
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashSessionToken(token)
}

// HashSessionToken hashes the token as it came, unparsed, so a garbage
// cookie just finds no session. sha256, not argon2: the token is random
// and long, nothing to guess, and the hash is looked up by index.
func HashSessionToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// ExpiresAt is when a session used at now ends: SessionIdleTTL from now,
// but never past SessionMaxTTL from its creation.
func (s Session) ExpiresAtIfUsed(now time.Time) time.Time {
	idle := now.Add(SessionIdleTTL)
	if limit := s.CreatedAt.Add(SessionMaxTTL); idle.After(limit) {
		return limit
	}
	return idle
}

// NeedsTouch reports whether a use at now should be written down.
func (s Session) NeedsTouch(now time.Time) bool {
	return now.Sub(s.LastSeenAt) >= SessionTouchEvery
}

// Principal is who made the request.
type Principal struct {
	UserID int64
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
