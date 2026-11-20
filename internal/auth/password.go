package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/uhiddename/reloc/internal/validation"
	"golang.org/x/crypto/argon2"
)

const (
	// OWASP's minimum for argon2id: 19 MiB, 2 passes, 1 thread.
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16

	minPasswordRunes = 12
	maxPasswordBytes = 256
)

var (
	b64 = base64.RawStdEncoding

	// dummyHash is checked when no user has the email, so that login takes as
	// long as with a wrong password and its timing doesn't tell which emails
	// exist. Lazy: hashing costs 19 MiB and tens of ms, and the CLI never needs it.
	dummyHash = sync.OnceValue(func() string {
		return HashPassword("never matches: the real hash is never this")
	})

	ErrMalformedHash = errors.New("auth: malformed password hash")
)

func ValidatePassword(password string) error {
	switch {
	case utf8.RuneCountInString(password) < minPasswordRunes:
		return validation.Errorf(
			"password: want at least %d characters",
			minPasswordRunes,
		)
	case len(password) > maxPasswordBytes:
		return validation.Errorf(
			"password: want at most %d bytes",
			maxPasswordBytes,
		)
	default:
		return nil
	}
}

// HashPassword returns the password's argon2id hash in the PHC format,
// with its own random salt, so equal passwords hash differently.
func HashPassword(password string) string {
	salt := make([]byte, saltLen)
	rand.Read(salt) // never fails since Go 1.24
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

// CheckPassword reports whether password matches hash. It reads the
// parameters from the hash, so hashes made with older ones still work.
func CheckPassword(hash, password string) (bool, error) {
	// "", "argon2id", "v=19", "m=...,t=...,p=...", salt, key
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, ErrMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrMalformedHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, ErrMalformedHash
	}
	if memory == 0 || time == 0 || threads == 0 {
		return false, ErrMalformedHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, ErrMalformedHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return false, ErrMalformedHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

func DummyCheckPassword(password string) {
	// return is deliberately ignored: never fails given dummy hash
	_, _ = CheckPassword(dummyHash(), password)
}
