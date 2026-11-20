package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/uhiddename/reloc/internal/validation"
	"golang.org/x/crypto/argon2"
)

func TestHashPassword(t *testing.T) {
	const password = "correct horse battery staple"
	hash := HashPassword(password)

	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash = %q, want the argon2id PHC format with the current parameters", hash)
	}
	if strings.Contains(hash, password) {
		t.Error("hash contains the password")
	}

	ok, err := CheckPassword(hash, password)
	if err != nil || !ok {
		t.Errorf("CheckPassword(hash, password) = %v, %v; want true, nil", ok, err)
	}
	for _, wrong := range []string{"", "correct horse battery stapl", "Correct horse battery staple", password + " "} {
		ok, err := CheckPassword(hash, wrong)
		if err != nil || ok {
			t.Errorf("CheckPassword(hash, %q) = %v, %v; want false, nil", wrong, ok, err)
		}
	}
}

// The salt is random, so the same password never gives the same hash.
func TestHashPasswordSalt(t *testing.T) {
	a, b := HashPassword("same password"), HashPassword("same password")
	if a == b {
		t.Fatalf("two hashes of one password are equal: %q", a)
	}
}

// A hash made with other parameters still checks: they are read from it.
func TestCheckPasswordOtherParams(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("old password"), salt, 1, 8*1024, 2, 16)
	hash := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=2$%s$%s",
		b64.EncodeToString(salt), b64.EncodeToString(key))

	ok, err := CheckPassword(hash, "old password")
	if err != nil || !ok {
		t.Errorf("CheckPassword(old hash, password) = %v, %v; want true, nil", ok, err)
	}
	ok, err = CheckPassword(hash, "new password")
	if err != nil || ok {
		t.Errorf("CheckPassword(old hash, wrong) = %v, %v; want false, nil", ok, err)
	}
}

// withPart replaces the i-th $-separated part of a PHC hash.
func withPart(hash string, i int, v string) string {
	parts := strings.Split(hash, "$")
	parts[i] = v
	return strings.Join(parts, "$")
}

func TestCheckPasswordMalformed(t *testing.T) {
	valid := HashPassword("password")
	parts := strings.Split(valid, "$")

	tests := []struct {
		name string
		hash string
	}{
		{"empty", ""},
		{"plain text", "password"},
		{"text before", "x" + valid},
		{"part missing", strings.Join(parts[:5], "$")},
		{"part extra", valid + "$x"},
		{"argon2i", withPart(valid, 1, "argon2i")},
		{"bcrypt", "$2a$10$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"},
		{"old version", withPart(valid, 2, "v=16")},
		{"no version", withPart(valid, 2, "")},
		{"params not numbers", withPart(valid, 3, "m=a,t=2,p=1")},
		{"params missing", withPart(valid, 3, "m=19456,t=2")},
		{"zero memory", withPart(valid, 3, "m=0,t=2,p=1")},
		{"zero time", withPart(valid, 3, "m=19456,t=0,p=1")},
		{"zero threads", withPart(valid, 3, "m=19456,t=2,p=0")},
		{"threads overflow", withPart(valid, 3, "m=19456,t=2,p=256")},
		{"negative memory", withPart(valid, 3, "m=-1,t=2,p=1")},
		{"salt not base64", withPart(valid, 4, "!!!!")},
		{"salt empty", withPart(valid, 4, "")},
		{"key not base64", withPart(valid, 5, "!!!!")},
		{"key empty", withPart(valid, 5, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, err := CheckPassword(tt.hash, "password")
			if !errors.Is(err, ErrMalformedHash) || ok {
				t.Errorf("CheckPassword(%q) = %v, %v; want false, ErrMalformedHash", tt.hash, ok, err)
			}
		})
	}
}

// DummyCheckPassword ignores the result, so the dummy hash must be valid:
// a malformed one would return early and make the check fast.
func TestDummyHash(t *testing.T) {
	ok, err := CheckPassword(dummyHash(), "password")
	if err != nil || ok {
		t.Fatalf("CheckPassword(dummyHash) = %v, %v; want false, nil", ok, err)
	}
	DummyCheckPassword("password")
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		ok       bool
	}{
		{"empty", "", false},
		{"11 characters", strings.Repeat("a", 11), false},
		{"12 characters", strings.Repeat("a", 12), true},
		// runes, not bytes: 12 of them are 24 bytes
		{"11 cyrillic", strings.Repeat("я", 11), false},
		{"12 cyrillic", strings.Repeat("я", 12), true},
		{"spaces count", "            ", true},
		{"256 bytes", strings.Repeat("a", 256), true},
		{"257 bytes", strings.Repeat("a", 257), false},
		// bytes, not runes: 129 of them are 258 bytes
		{"129 cyrillic", strings.Repeat("я", 129), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePassword(tt.password)
			if tt.ok {
				if err != nil {
					t.Errorf("ValidatePassword() = %v, want nil", err)
				}
				return
			}
			invalid, ok := errors.AsType[*validation.Error](err)
			if !ok {
				t.Fatalf("ValidatePassword() = %v, want *validation.Error", err)
			}
			if !strings.HasPrefix(invalid.Msg, "password: ") {
				t.Errorf("Msg = %q, want it to start with password: ", invalid.Msg)
			}
			if tt.password != "" && strings.Contains(invalid.Msg, tt.password) {
				t.Errorf("Msg = %q contains the password", invalid.Msg)
			}
		})
	}
}
