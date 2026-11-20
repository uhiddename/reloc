package auth

import (
	"errors"
	"strings"
	"testing"

	"github.com/uhiddename/reloc/internal/validation"
)

func TestValidateUsername(t *testing.T) {
	tests := []struct {
		name     string
		username string
		ok       bool
	}{
		{"one letter", "a", true},
		{"letters", "raijin", true},
		{"letters and digits", "r2d2", true},
		{"64 characters", "a" + strings.Repeat("b", 63), true},
		{"empty", "", false},
		{"65 characters", "a" + strings.Repeat("b", 64), false},
		{"digit first", "2pac", false},
		{"upper case", "Raijin", false},
		{"hyphen", "rai-jin", false},
		{"underscore", "rai_jin", false},
		{"dot", "rai.jin", false},
		{"space", "rai jin", false},
		{"trailing space", "raijin ", false},
		{"trailing newline", "raijin\n", false},
		{"cyrillic", "райдзин", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUsername(tt.username)
			if tt.ok {
				if err != nil {
					t.Errorf("ValidateUsername(%q) = %v, want nil", tt.username, err)
				}
				return
			}
			if _, ok := errors.AsType[*validation.Error](err); !ok {
				t.Errorf("ValidateUsername(%q) = %v, want *validation.Error", tt.username, err)
			}
		})
	}
}

func TestValidateEmail(t *testing.T) {
	const domain = "@example.com"
	tests := []struct {
		name  string
		email string
		ok    bool
	}{
		{"short", "a@b.c", true},
		{"usual", "raijin@example.com", true},
		{"tag and subdomain", "raijin+reloc@mail.example.co", true},
		{"cyrillic", "райдзин@пример.рф", true},
		{"254 characters", strings.Repeat("a", 254-len(domain)) + domain, true},
		// runes, not bytes, like length() in the database
		{"254 cyrillic characters", strings.Repeat("я", 254-len(domain)) + domain, true},
		{"255 characters", strings.Repeat("a", 255-len(domain)) + domain, false},
		{"empty", "", false},
		{"no at", "raijin.example.com", false},
		{"no domain dot", "raijin@example", false},
		{"two ats", "rai@jin@example.com", false},
		{"nothing before at", "@example.com", false},
		{"nothing before dot", "raijin@.com", false},
		{"nothing after dot", "raijin@example.", false},
		{"space", "rai jin@example.com", false},
		{"tab", "raijin@exa\tmple.com", false},
		{"trailing newline", "raijin@example.com\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEmail(tt.email)
			if tt.ok {
				if err != nil {
					t.Errorf("ValidateEmail(%q) = %v, want nil", tt.email, err)
				}
				return
			}
			invalid, ok := errors.AsType[*validation.Error](err)
			if !ok {
				t.Fatalf("ValidateEmail(%q) = %v, want *validation.Error", tt.email, err)
			}
			if tt.email != "" && strings.Contains(invalid.Msg, tt.email) {
				t.Errorf("Msg = %q contains the email", invalid.Msg)
			}
		})
	}
}
