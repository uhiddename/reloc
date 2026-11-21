package app

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/uhiddename/reloc/internal/auth"
	"github.com/uhiddename/reloc/internal/store"
	"github.com/uhiddename/reloc/internal/validation"
)

const testPassword = "correct horse battery staple"

// testUser returns a user with a unique username and email: tests of other
// packages share the database.
func testUser() auth.User {
	name := "u" + strings.ToLower(rand.Text())
	return auth.User{Username: name, Email: name + "@example.com"}
}

// deleteUserOnCleanup deletes the user when the test ends.
func (e testEnv) deleteUserOnCleanup(t *testing.T, username string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := e.db.Exec(context.Background(), "delete from users where username = $1", username); err != nil {
			t.Error(err)
		}
	})
}

func TestCreateUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := testUser()
	e.deleteUserOnCleanup(t, u.Username)

	// the email is trimmed and lower-cased; the username is kept as is
	in := auth.User{Username: u.Username, Email: "  " + strings.ToUpper(u.Email) + "\n"}
	got, err := e.app.CreateUser(ctx, in, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID <= 0 || got.Username != u.Username || got.Email != u.Email {
		t.Errorf("CreateUser() = %+v, want a new user %s %s", got, u.Username, u.Email)
	}

	c, err := e.st.CredentialsByEmail(ctx, u.Email)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := auth.CheckPassword(c.PasswordHash, testPassword)
	if err != nil || !ok {
		t.Errorf("stored hash: CheckPassword() = %v, %v; want true, nil", ok, err)
	}
}

func TestCreateUserInvalid(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	tests := []struct {
		name     string
		change   func(*auth.User)
		password string
		field    string
	}{
		{"upper case username", func(u *auth.User) { u.Username = "Raijin" }, testPassword, "username"},
		{"empty username", func(u *auth.User) { u.Username = "" }, testPassword, "username"},
		{"email without at", func(u *auth.User) { u.Email = "raijin.example.com" }, testPassword, "email"},
		{"empty email", func(u *auth.User) { u.Email = "" }, testPassword, "email"},
		{"short password", func(*auth.User) {}, "short", "password"},
		{"long password", func(*auth.User) {}, strings.Repeat("a", 257), "password"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := testUser()
			email := u.Email
			tt.change(&u)
			e.deleteUserOnCleanup(t, u.Username)

			_, err := e.app.CreateUser(ctx, u, tt.password)
			invalid, ok := errors.AsType[*validation.Error](err)
			if !ok {
				t.Fatalf("CreateUser() err = %v, want *validation.Error", err)
			}
			if !strings.HasPrefix(invalid.Msg, tt.field) {
				t.Errorf("Msg = %q, want it about the %s", invalid.Msg, tt.field)
			}
			// the field is named once, not by every wrapper
			if n := strings.Count(err.Error(), tt.field); n != 1 {
				t.Errorf("err = %q names %s %d times, want once", err, tt.field, n)
			}
			if _, err := e.st.UserByEmail(ctx, email); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("user is stored: UserByEmail() err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := testUser()
	e.deleteUserOnCleanup(t, u.Username)
	want, err := e.app.CreateUser(ctx, u, testPassword)
	if err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{u.Email, strings.ToUpper(u.Email), " " + u.Email + " "} {
		got, token, err := e.app.SignIn(ctx, email, testPassword)
		if err != nil {
			t.Errorf("Login(%q) err = %v", email, err)
			continue
		}
		if got.ID != want.ID {
			t.Errorf("Login(%q) = user %d, want %d", email, got.ID, want.ID)
		}
		if token == "" {
			t.Errorf("Login(%q) token is empty", email)
		}
	}
}

// A wrong password and an unknown email give the same error, so the answer
// doesn't tell which emails exist.
func TestLoginRefused(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := testUser()
	e.deleteUserOnCleanup(t, u.Username)
	if _, err := e.app.CreateUser(ctx, u, testPassword); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		email    string
		password string
	}{
		{"wrong password", u.Email, testPassword + "!"},
		{"empty password", u.Email, ""},
		{"password with spaces", u.Email, " " + testPassword + " "},
		{"unknown email", testUser().Email, testPassword},
		{"empty email", "", testPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, token, err := e.app.SignIn(ctx, tt.email, tt.password)
			if err != ErrBadCredentials {
				t.Errorf("Login() err = %v, want exactly ErrBadCredentials", err)
			}
			if got != (auth.User{}) || token != "" {
				t.Errorf("Login() = %+v, %q; want the zero User and no token", got, token)
			}
		})
	}
}

// A broken hash in the database is a failure to see in the logs, not a
// wrong password.
func TestLoginMalformedHash(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := testUser()
	e.deleteUserOnCleanup(t, u.Username)
	if _, err := e.st.CreateUser(ctx, u, "$argon2id$broken"); err != nil {
		t.Fatal(err)
	}

	_, _, err := e.app.SignIn(ctx, u.Email, testPassword)
	if !errors.Is(err, auth.ErrMalformedHash) || errors.Is(err, ErrBadCredentials) {
		t.Errorf("Login() err = %v, want ErrMalformedHash, not ErrBadCredentials", err)
	}
}
