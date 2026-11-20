package auth

import (
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/uhiddename/reloc/internal/validation"
)

const (
	maxEmailRunes = 254
)

var (
	// Keep in sync with the username domain in the database.
	usernameRe = regexp.MustCompile(`^[a-z][a-z0-9]{0,63}$`)
	// A rough shape only, like the email domain; keep them in sync.
	emailRe = regexp.MustCompile(`^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$`)
)

type User struct {
	ID           int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Username     string
	Email        string
	LastSignInAt *time.Time
}

type Credentials struct {
	User
	PasswordHash string
}

func ValidateUsername(username string) error {
	if !usernameRe.MatchString(username) {
		return validation.Errorf(
			"username %q: want a lower-case letter, then up to 63 lower-case letters or digits",
			username,
		)
	}
	return nil
}

// ValidateEmail checks an email that is already normalized.
func ValidateEmail(email string) error {
	if utf8.RuneCountInString(email) > maxEmailRunes || !emailRe.MatchString(email) {
		return validation.Errorf("email is not valid")
	}
	return nil
}
