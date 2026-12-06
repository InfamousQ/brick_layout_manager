package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
)

// Sessions are handled by the scs library (tech/01, implementation-option/02):
// a random token in the cookie, the session itself in PostgreSQL. scs creates
// and checks tokens, keeps both limits and writes the cookie; this file only
// configures it and links a session to a user.

// The session cookie (tech/01, tech/03). "__Host-" makes browsers insist on
// Secure, Path=/ and no Domain, so no other site or subdomain can set it.
const cookieName = "__Host-blm_session"

// userIDKey is the only value kept in a session: who is signed in.
const userIDKey = "userID"

// newSessionManager sets scs up for tech/01's limits: a session ends after
// SessionIdle without use (every request extends it) and, however much it is
// used, absolute after sign-in.
func newSessionManager(store *db.Store, absolute time.Duration, log *slog.Logger) *scs.SessionManager {
	sm := scs.New()
	sm.Store = store.SessionStore()
	sm.IdleTimeout = auth.SessionIdle
	sm.Lifetime = absolute
	sm.Cookie.Name = cookieName
	sm.Cookie.Path = "/"
	sm.Cookie.HttpOnly = true
	sm.Cookie.Secure = true
	sm.Cookie.SameSite = http.SameSiteLaxMode
	sm.Cookie.Persist = true // remembered across browser restarts, until it expires
	sm.ErrorFunc = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Error("session", "error", err)
		writeError(w, http.StatusInternalServerError, "server_error", "Something went wrong. Please try again.")
	}
	return sm
}

type userKey struct{}

// currentUser is the signed-in user, or nil for a visitor.
func currentUser(r *http.Request) *db.User {
	u, _ := r.Context().Value(userKey{}).(*db.User)
	return u
}

// loadUser runs after scs has loaded the session. It looks up the signed-in
// user on every request, so a blocked or deleted member is signed out at once.
// A cookie that leads nowhere (expired, signed out, user blocked) is cleared.
func (a *api) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := a.sessions.GetString(ctx, userIDKey)
		if id == "" {
			if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
				if err := a.sessions.Destroy(ctx); err != nil {
					a.serverError(w, err)
					return
				}
			}
			next.ServeHTTP(w, r)
			return
		}
		user, err := a.store.ActiveUser(ctx, id)
		switch {
		case errors.Is(err, db.ErrNotFound):
			if err := a.sessions.Destroy(ctx); err != nil {
				a.serverError(w, err)
				return
			}
		case err != nil:
			a.serverError(w, err)
			return
		default:
			r = r.WithContext(context.WithValue(ctx, userKey{}, &user))
		}
		next.ServeHTTP(w, r)
	})
}

// requireUser refuses visitors with tech/03's "not signed in" error.
func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil {
			writeError(w, http.StatusUnauthorized, "not_signed_in", "Sign in first.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// startSession signs the user in. RenewToken gives a brand-new token (no
// session fixation), deletes the browser's old session and restarts the
// absolute limit.
func (a *api) startSession(ctx context.Context, userID string) error {
	if err := a.sessions.RenewToken(ctx); err != nil {
		return err
	}
	a.sessions.Put(ctx, userIDKey, userID)
	return nil
}

// endUserSessions ends every session of one user, on every device: needed for
// blocking, password reset and account deletion (tech/01), which aren't in the
// proof of concept yet. scs doesn't index sessions by user, so this goes
// through all live sessions – fine for hundreds of members.
func endUserSessions(ctx context.Context, sm *scs.SessionManager, userID string) error {
	return sm.Iterate(ctx, func(ctx context.Context) error {
		if sm.GetString(ctx, userIDKey) == userID {
			return sm.Destroy(ctx)
		}
		return nil
	})
}
