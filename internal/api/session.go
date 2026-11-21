package api

import (
	"net/http"
	"time"

	"github.com/uhiddename/reloc/internal/auth"
)

const sessionCookie = "__Host-reloc_session"

// The session cookie: __Host- makes the browser take it only with Secure,
// Path=/ and no Domain, so a subdomain can't plant one. HttpOnly keeps it
// from scripts; Lax keeps it off cross-site POSTs.
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(auth.SessionMaxTTL / time.Second),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
