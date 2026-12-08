package web

// The admin panel's endpoints (tech/03, /api/admin; ui/02 Admin): the member
// list with roles and blocking, and the app-wide settings.

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// requireAdmin refuses visitors (not signed in) and members who aren't admins.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		switch {
		case u == nil:
			writeError(w, http.StatusUnauthorized, "not_signed_in", "Sign in first.")
		case !u.HasRole("admin"):
			writeErrorCode(w, http.StatusForbidden, "not_allowed", "admins_only", "Only admins can do this.", nil)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// --- Settings ------------------------------------------------------------------

// publicSettings tells every page what it needs to know, such as whether to
// offer sign-up.
func (a *api) publicSettings(w http.ResponseWriter, r *http.Request) {
	open, err := a.store.SignUpAllowed(r.Context())
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": map[string]any{"signUpOpen": open}})
}

func (a *api) writeAdminSettings(w http.ResponseWriter, r *http.Request) {
	st, err := a.store.Settings(r.Context())
	if err != nil {
		a.serverError(w, err)
		return
	}
	addr, headerOK := clientIP(r, a.limiter.ipFrom)
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": map[string]any{"signUpOpen": st.SignUpOpen},
		// What the rate limits see of this request, so the admin can check
		// that CLIENT_IP_HEADER is right (tech/04).
		"client": map[string]any{
			"address":       addr,
			"header":        a.limiter.ipFrom,
			"headerOK":      headerOK, // false: the header is missing or unreadable, so the connection's address is used
			"remoteAddr":    r.RemoteAddr,
			"xForwardedFor": r.Header.Get("X-Forwarded-For"),
			"xRealIp":       r.Header.Get("X-Real-Ip"),
		},
	})
}

func (a *api) adminSettings(w http.ResponseWriter, r *http.Request) {
	a.writeAdminSettings(w, r)
}

func (a *api) adminChangeSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SignUpOpen *bool `json:"signUpOpen"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.SignUpOpen != nil {
		if err := a.store.SetSignUpOpen(r.Context(), currentUser(r).ID, *in.SignUpOpen); err != nil {
			a.serverError(w, err)
			return
		}
	}
	a.writeAdminSettings(w, r)
}

// --- Members ---------------------------------------------------------------------

const adminUsersPageSize = 50

func adminUserJSON(u db.AdminUser) map[string]any {
	return map[string]any{
		"id": u.ID, "email": u.Email, "displayName": u.DisplayName, "roles": u.Roles,
		"status": u.Status, "emailConfirmed": u.EmailConfirmed, "modules": u.Modules,
		"createdAt": u.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// adminUsers lists members, newest first, with search by name or email (US-5.1).
func (a *api) adminUsers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	offset = max(0, min(offset, 100000))

	list, err := a.store.AdminUsers(r.Context(), q, adminUsersPageSize+1, offset)
	if err != nil {
		a.serverError(w, err)
		return
	}
	var next any // null when there's nothing more
	if len(list) > adminUsersPageSize {
		list = list[:adminUsersPageSize]
		next = offset + adminUsersPageSize
	}
	out := make([]any, 0, len(list))
	for _, u := range list {
		out = append(out, adminUserJSON(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out, "nextOffset": next})
}

// adminChangeUser gives or removes roles and blocks or unblocks (US-5.2,
// US-5.3). Body: {"status": "active"|"blocked"} and/or {"roles": [...]},
// the full new set of roles. Blocking ends the member's sessions (tech/01).
func (a *api) adminChangeUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := currentUser(r)
	targetID := chi.URLParam(r, "id")
	var in struct {
		Status *string  `json:"status"`
		Roles  []string `json:"roles"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	change := db.UserChange{Status: in.Status}
	if in.Status != nil && *in.Status != "active" && *in.Status != "blocked" {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", domain.Field("status", domain.ErrStatus))
		return
	}
	if in.Roles != nil {
		roles, ferr := domain.NormalizeRoles(in.Roles)
		if ferr != nil {
			writeFieldErrors(w, http.StatusBadRequest, "invalid_input", domain.Field("roles", ferr))
			return
		}
		change.Roles = roles
	}

	u, statusBefore, err := a.store.ChangeUser(ctx, actor.ID, targetID, change)
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeErrorCode(w, http.StatusNotFound, "not_found", "member_not_found", "No such member.", nil)
		return
	case errors.Is(err, db.ErrNotAdmin):
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "admins_only", "Only admins can do this.", nil)
		return
	case errors.Is(err, db.ErrLastAdmin):
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "last_admin",
			"You are the last active admin. Make another member an admin first.", nil)
		return
	case err != nil:
		a.serverError(w, err)
		return
	}
	// The change is saved. Ending sessions only tidies up: a blocked member
	// is refused on their next request anyway (loadUser), so a failure here is
	// logged and the admin still sees the block.
	if u.Status == "blocked" && statusBefore != "blocked" { // only when this change blocked them
		if err := endUserSessions(ctx, a.sessions, u.ID); err != nil {
			a.log.Error("ending a blocked member's sessions", "user", u.ID, "error", err)
		}
		if u.ID == actor.ID {
			// This request's own session would otherwise be saved again.
			if err := a.sessions.Destroy(ctx); err != nil {
				a.log.Error("ending own session after blocking", "error", err)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": adminUserJSON(u)})
}
