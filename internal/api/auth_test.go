package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uhiddename/reloc/internal/auth"
)

const testPassword = "correct horse battery staple"

// user creates a user with a unique name and email: tests of other packages
// share the database. The user and its sessions go when the test ends.
func (e testEnv) user(t *testing.T) auth.User {
	t.Helper()
	name := "u" + strings.ToLower(rand.Text())
	u, err := e.app.CreateUser(context.Background(), auth.User{Username: name, Email: name + "@example.com"}, testPassword)
	t.Cleanup(func() {
		if _, err := e.db.Exec(context.Background(), "delete from users where username = $1", name); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// request sends a request with the cookies, and, when bearer is set, the
// Authorization header.
func (e testEnv) request(method, path, body, bearer string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	e.handler.ServeHTTP(w, r)
	return w
}

func signInBody(email, password string) string {
	b, err := json.Marshal(signInRequest{Email: email, Password: password})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// signIn signs u in and returns the session cookie.
func (e testEnv) signIn(t *testing.T, u auth.User, cookies ...*http.Cookie) *http.Cookie {
	t.Helper()
	w := e.request(http.MethodPost, "/api/v1/sign-in", signInBody(u.Email, testPassword), "", cookies...)
	if w.Code != http.StatusOK {
		t.Fatalf("sign-in: status = %d, want 200; body: %s", w.Code, w.Body)
	}
	c := responseCookie(t, w)
	if c == nil {
		t.Fatal("sign-in set no session cookie")
	}
	return c
}

// responseCookie returns the session cookie the response sets, or nil.
func responseCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	var found *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			if found != nil {
				t.Errorf("%s is set twice", sessionCookie)
			}
			found = c
		}
	}
	return found
}

// wantCleared fails unless the response deletes the session cookie.
func wantCleared(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	c := responseCookie(t, w)
	if c == nil || c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("session cookie = %+v, want it cleared", c)
	}
}

func TestSignIn(t *testing.T) {
	e := newTestEnv(t)
	u := e.user(t)

	w := e.request(http.MethodPost, "/api/v1/sign-in", signInBody(u.Email, testPassword), "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	c := responseCookie(t, w)
	if c == nil {
		t.Fatal("no session cookie")
	}
	if c.Value == "" || c.Path != "/" || c.Domain != "" || !c.Secure || !c.HttpOnly ||
		c.SameSite != http.SameSiteLaxMode || c.MaxAge != int(auth.SessionMaxTTL/time.Second) {
		t.Errorf("cookie = %+v, want __Host- rules: Secure, Path=/, no Domain; HttpOnly, Lax, 30 days", c)
	}

	var got userResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID || got.Username != u.Username || got.Email != u.Email || got.LastSignInAt == nil {
		t.Errorf("body = %+v, want user %d with last_sign_in_at", got, u.ID)
	}
	if strings.Contains(w.Body.String(), "argon2") || strings.Contains(w.Body.String(), c.Value) {
		t.Errorf("body holds a secret: %s", w.Body)
	}
}

// A wrong password and an unknown email look the same, and set no cookie.
func TestSignInRefused(t *testing.T) {
	e := newTestEnv(t)
	u := e.user(t)

	tests := []struct {
		name, email, password string
	}{
		{"wrong password", u.Email, testPassword + "!"},
		{"unknown email", "nobody" + u.Email, testPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := e.request(http.MethodPost, "/api/v1/sign-in", signInBody(tt.email, tt.password), "")
			wantError(t, w, http.StatusUnauthorized, "wrong email or password")
			if c := responseCookie(t, w); c != nil {
				t.Errorf("cookie set: %+v", c)
			}
		})
	}
}

func TestSignInBadRequest(t *testing.T) {
	e := newTestEnv(t)
	for _, body := range []string{"", "not json", `{"email": "a@b.c", "password": "x", "extra": 1}`} {
		w := e.request(http.MethodPost, "/api/v1/sign-in", body, "")
		if w.Code != http.StatusBadRequest {
			t.Errorf("body %q: status = %d, want 400", body, w.Code)
		}
	}
}

// A sign-in with an old cookie ends the old session: the new one has its
// own token, so a planted cookie is worthless after it.
func TestSignInEndsOldSession(t *testing.T) {
	e := newTestEnv(t)
	u := e.user(t)
	old := e.signIn(t, u)
	fresh := e.signIn(t, u, old)

	if fresh.Value == old.Value {
		t.Fatal("sign-in kept the old token")
	}
	if w := e.request(http.MethodGet, "/api/v1/me", "", "", old); w.Code != http.StatusUnauthorized {
		t.Errorf("old cookie: status = %d, want 401", w.Code)
	}
	if w := e.request(http.MethodGet, "/api/v1/me", "", "", fresh); w.Code != http.StatusOK {
		t.Errorf("new cookie: status = %d, want 200", w.Code)
	}
}

func TestMe(t *testing.T) {
	e := newTestEnv(t)
	u := e.user(t)
	c := e.signIn(t, u)

	w := e.request(http.MethodGet, "/api/v1/me", "", "", c)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	var got userResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID || got.Username != u.Username || got.Email != u.Email {
		t.Errorf("body = %+v, want user %d", got, u.ID)
	}
}

// The operator's token passes the API but has no user to show.
func TestMeWithoutSession(t *testing.T) {
	e := newTestEnv(t)
	wantError(t, e.request(http.MethodGet, "/api/v1/me", "", testToken), http.StatusUnauthorized, "unauthorized")
	wantError(t, e.request(http.MethodGet, "/api/v1/me", "", ""), http.StatusUnauthorized, "unauthorized")
}

// A dead cookie is refused and cleared, and the token next to it doesn't
// save it: a cookie is never tried as something else.
func TestDeadCookie(t *testing.T) {
	e := newTestEnv(t)
	dead := &http.Cookie{Name: sessionCookie, Value: "not a session"}

	for _, path := range []string{"/api/v1/me", "/api/v1/servers"} {
		t.Run(path, func(t *testing.T) {
			w := e.request(http.MethodGet, path, "", testToken, dead)
			wantError(t, w, http.StatusUnauthorized, "unauthorized")
			wantCleared(t, w)
		})
	}
}

// Without a cookie, the operator's token works as before.
func TestBearerWithoutCookie(t *testing.T) {
	e := newTestEnv(t)
	if w := e.request(http.MethodGet, "/api/v1/servers", "", testToken); w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body: %s", w.Code, w.Body)
	}
}

// A session cookie opens the rest of the API too.
func TestSessionOpensAPI(t *testing.T) {
	e := newTestEnv(t)
	c := e.signIn(t, e.user(t))
	if w := e.request(http.MethodGet, "/api/v1/servers", "", "", c); w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body: %s", w.Code, w.Body)
	}
}

// Signing out always succeeds and always clears the cookie: twice, with an
// unknown cookie, with none.
func TestSignOut(t *testing.T) {
	e := newTestEnv(t)
	c := e.signIn(t, e.user(t))

	for i, cookies := range [][]*http.Cookie{
		{c},
		{c},
		{{Name: sessionCookie, Value: "not a session"}},
		nil,
	} {
		w := e.request(http.MethodPost, "/api/v1/sign-out", "", "", cookies...)
		if w.Code != http.StatusNoContent {
			t.Errorf("sign-out %d: status = %d, want 204; body: %s", i+1, w.Code, w.Body)
		}
		wantCleared(t, w)
	}
	if w := e.request(http.MethodGet, "/api/v1/me", "", "", c); w.Code != http.StatusUnauthorized {
		t.Errorf("after sign-out: status = %d, want 401", w.Code)
	}
}

// A browser on another site can't sign in or out on our behalf; safe
// methods, our own pages and clients without Origin pass.
func TestCrossOrigin(t *testing.T) {
	e := newTestEnv(t)

	tests := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		refused bool
	}{
		{"sign-in, cross-site", http.MethodPost, "/api/v1/sign-in", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		{"sign-out, cross-site", http.MethodPost, "/api/v1/sign-out", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		{"sign-out, same-site", http.MethodPost, "/api/v1/sign-out", map[string]string{"Sec-Fetch-Site": "same-site"}, true},
		{"sign-out, other Origin", http.MethodPost, "/api/v1/sign-out", map[string]string{"Origin": "https://evil.example"}, true},
		{"sign-out, same-origin", http.MethodPost, "/api/v1/sign-out", map[string]string{"Sec-Fetch-Site": "same-origin"}, false},
		{"sign-out, own Origin", http.MethodPost, "/api/v1/sign-out", map[string]string{"Origin": "http://example.com"}, false},
		{"sign-out, no Origin", http.MethodPost, "/api/v1/sign-out", nil, false},
		{"GET, cross-site", http.MethodGet, "/api/v1/servers", map[string]string{"Sec-Fetch-Site": "cross-site", "Authorization": "Bearer " + testToken}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// httptest requests are to example.com
			r := httptest.NewRequest(tt.method, tt.path, nil)
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			e.handler.ServeHTTP(w, r)
			if refused := w.Code == http.StatusForbidden; refused != tt.refused {
				t.Errorf("status = %d, refused = %v; want refused = %v", w.Code, refused, tt.refused)
			}
		})
	}
}
