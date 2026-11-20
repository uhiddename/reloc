package store

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uhiddename/reloc/internal/auth"
)

// testPasswordHash passes the password_hash check; store never parses it.
const testPasswordHash = "$argon2id$test"

// testUser returns a user with a unique username and email: tests of other
// packages share the database.
func testUser() auth.User {
	name := "u" + strings.ToLower(rand.Text())
	return auth.User{Username: name, Email: name + "@example.com"}
}

// deleteUserOnCleanup deletes the user when the test ends.
func deleteUserOnCleanup(t *testing.T, s *Store, username string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := s.db.Exec(context.Background(), "delete from users where username = $1", username); err != nil {
			t.Error(err)
		}
	})
}

// createTestUser creates a user and deletes it when the test ends.
func createTestUser(t *testing.T, s *Store, u auth.User, passwordHash string) auth.User {
	t.Helper()
	deleteUserOnCleanup(t, s, u.Username)
	got, err := s.CreateUser(context.Background(), u, passwordHash)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCreateUser(t *testing.T) {
	s := testStore(t)
	want := testUser()
	before := time.Now()
	got := createTestUser(t, s, want, testPasswordHash)

	if got.ID <= 0 {
		t.Errorf("ID = %d, want positive", got.ID)
	}
	if got.Username != want.Username || got.Email != want.Email {
		t.Errorf("got %s %s, want %s %s", got.Username, got.Email, want.Username, want.Email)
	}
	// a second of slack for a database clock a little behind ours
	if got.CreatedAt.Before(before.Add(-time.Second)) || !got.UpdatedAt.Equal(got.CreatedAt) {
		t.Errorf("CreatedAt = %v, UpdatedAt = %v; want now, both equal", got.CreatedAt, got.UpdatedAt)
	}
	if got.LastSignInAt != nil {
		t.Errorf("LastSignInAt = %v, want nil", got.LastSignInAt)
	}
}

func TestCreateUserTaken(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	first := createTestUser(t, s, testUser(), testPasswordHash)

	tests := []struct {
		name string
		user auth.User
		want error
	}{
		{"username", auth.User{Username: first.Username, Email: testUser().Email}, ErrUsernameTaken},
		{"email", auth.User{Username: testUser().Username, Email: first.Email}, ErrUserEmailTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.user.Username != first.Username {
				deleteUserOnCleanup(t, s, tt.user.Username)
			}
			_, err := s.CreateUser(ctx, tt.user, testPasswordHash)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if !strings.HasPrefix(err.Error(), "store: create user: ") {
				t.Errorf("err = %q, want the store: create user: prefix", err)
			}
		})
	}
}

func TestUserByEmail(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	want := createTestUser(t, s, testUser(), testPasswordHash)

	got, err := s.UserByEmail(ctx, want.Email)
	if err != nil {
		t.Fatal(err)
	}
	if !equalUsers(got, want) {
		t.Errorf("UserByEmail() = %+v, want %+v", got, want)
	}
}

func TestCredentialsByEmail(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	want := createTestUser(t, s, testUser(), testPasswordHash)

	got, err := s.CredentialsByEmail(ctx, want.Email)
	if err != nil {
		t.Fatal(err)
	}
	if !equalUsers(got.User, want) {
		t.Errorf("User = %+v, want %+v", got.User, want)
	}
	if got.PasswordHash != testPasswordHash {
		t.Errorf("PasswordHash = %q, want %q", got.PasswordHash, testPasswordHash)
	}
}

// Not found says nothing about the email: the error may reach a log.
func TestUserByEmailNotFound(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	email := testUser().Email

	_, err := s.UserByEmail(ctx, email)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByEmail() err = %v, want ErrNotFound", err)
	}
	if err != nil && strings.Contains(err.Error(), email) {
		t.Errorf("UserByEmail() err = %q contains the email", err)
	}

	_, err = s.CredentialsByEmail(ctx, email)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("CredentialsByEmail() err = %v, want ErrNotFound", err)
	}
	if err != nil && strings.Contains(err.Error(), email) {
		t.Errorf("CredentialsByEmail() err = %q contains the email", err)
	}
}

// The trigger sets updated_at on any update, whatever the update says.
func TestUsersUpdatedAt(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u := createTestUser(t, s, testUser(), testPasswordHash)

	var updatedAt time.Time
	err := s.db.QueryRow(ctx,
		"update users set updated_at = '2000-01-01' where id = $1 returning updated_at", u.ID,
	).Scan(&updatedAt)
	if err != nil {
		t.Fatal(err)
	}
	if !updatedAt.After(u.CreatedAt) {
		t.Errorf("updated_at = %v, want after created_at %v", updatedAt, u.CreatedAt)
	}
}

// The database checks what auth.ValidateUsername and auth.ValidateEmail
// check, so neither lets through what the other refuses.
func TestUsersChecks(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	const domain = "@example.com"

	tests := []struct {
		name     string
		username string
		email    string
		hash     string
		ok       bool
	}{
		{"64 character username", "a" + strings.Repeat("b", 63), "", testPasswordHash, true},
		{"254 cyrillic email", "", strings.Repeat("я", 254-len(domain)) + domain, testPasswordHash, true},
		{"65 character username", "a" + strings.Repeat("b", 64), "", testPasswordHash, false},
		{"upper case username", "Raijin", "", testPasswordHash, false},
		{"hyphen in username", "rai-jin", "", testPasswordHash, false},
		{"upper case email", "", "Raijin@example.com", testPasswordHash, false},
		{"email without at", "", "raijin.example.com", testPasswordHash, false},
		{"email without domain dot", "", "raijin@example", testPasswordHash, false},
		{"email with space", "", "rai jin@example.com", testPasswordHash, false},
		{"255 character email", "", strings.Repeat("a", 255-len(domain)) + domain, testPasswordHash, false},
		{"plain password", "", "", "password", false},
		{"bcrypt hash", "", "", "$2a$10$abcdefghijklmnopqrstuu", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := testUser()
			if tt.username != "" {
				u.Username = tt.username
			}
			if tt.email != "" {
				u.Email = tt.email
			}
			deleteUserOnCleanup(t, s, u.Username)
			_, err := s.db.Exec(ctx,
				"insert into users (username, email, password_hash) values ($1, $2, $3)",
				u.Username, u.Email, tt.hash,
			)
			if tt.ok {
				if err != nil {
					t.Errorf("insert: %v, want ok", err)
				}
				return
			}
			pgErr, ok := errors.AsType[*pgconn.PgError](err)
			if !ok || pgErr.Code != "23514" {
				t.Errorf("insert: %v, want check_violation (23514)", err)
			}
		})
	}
}

// equalUsers compares users with times by Equal: pgx returns them in the
// local zone, with no monotonic reading.
func equalUsers(a, b auth.User) bool {
	return a.ID == b.ID &&
		a.Username == b.Username &&
		a.Email == b.Email &&
		a.CreatedAt.Equal(b.CreatedAt) &&
		a.UpdatedAt.Equal(b.UpdatedAt) &&
		(a.LastSignInAt == nil) == (b.LastSignInAt == nil) &&
		(a.LastSignInAt == nil || a.LastSignInAt.Equal(*b.LastSignInAt))
}
