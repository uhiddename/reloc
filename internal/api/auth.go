package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/uhiddename/reloc/internal/auth"
)

// never encode auth.User directly, like vpn.Client
type userResponse struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	Email        string     `json:"email"`
	LastSignInAt *time.Time `json:"last_sign_in_at"`
}

func newUserResponse(u auth.User) userResponse {
	return userResponse{
		ID:           u.ID,
		Username:     u.Username,
		Email:        u.Email,
		LastSignInAt: u.LastSignInAt,
	}
}

type signInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// signIn starts a session and sets its cookie. A session from an earlier
// cookie is ended first: every sign-in gets a new token, so a token
// someone planted before it is worthless after it (session fixation).
func (s *server) signIn(w http.ResponseWriter, r *http.Request) {
	req, err := decodeBodyInto[signInRequest](w, r)
	if err != nil {
		writeBadRequest(w, "invalid JSON: "+err.Error())
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.app.SignOut(r.Context(), c.Value); err != nil {
			slog.Warn("sign-in: end the old session", "err", err)
		}
	}
	u, token, err := s.app.SignIn(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, r, err)
		return
	}
	setSessionCookie(w, token)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, newUserResponse(u))
}

// signOut ends the session of the cookie and clears it. It always succeeds:
// no cookie, or one of a session already gone, is signed out already.
func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.app.SignOut(r.Context(), c.Value); err != nil {
			writeError(w, r, err)
			return
		}
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// me returns the user of the session. The operator's token has no user.
func (s *server) me(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorResponse{"unauthorized"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, newUserResponse(p.User))
}
