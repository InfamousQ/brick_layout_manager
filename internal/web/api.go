package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

type api struct {
	store    *db.Store
	log      *slog.Logger
	sessions *scs.SessionManager
	limiter  *limiter
	hashing  hashSlots
}

// routes adds the endpoints that need a session. scs loads the session, then
// loadUser finds the signed-in user.
func (a *api) routes(r chi.Router) {
	r.Use(a.sessions.LoadAndSave, a.loadUser)
	r.Post("/auth/sign-up", a.signUp)
	r.Post("/auth/sign-in", a.signIn)
	r.Post("/auth/sign-out", a.signOut)
	r.Get("/me", a.getMe)
	r.Get("/settings", a.publicSettings)
	r.Get("/gallery", a.gallery)
	r.Get("/profiles/{id}", a.profile)
	r.Get("/modules/{id}", a.module)
	r.Get("/layouts/{id}", a.getLayout)
	r.Get("/gallery/layouts", a.publicLayouts)
	r.Get("/modules/{id}/comments", a.moduleComments)
	r.Get("/layouts/{id}/comments", a.layoutComments)
	r.Get("/layouts/{id}/notes", a.layoutNotes)
	r.Get("/modules/{id}/in-layouts", a.moduleInLayouts)
	r.Get("/layouts/{id}/in-layouts", a.layoutInLayouts)

	// Signed-in members only.
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Patch("/me", a.updateMe)
		r.Get("/modules", a.myModules)
		r.Post("/modules", a.createModule)
		r.Put("/modules/{id}", a.saveModule)
		r.Patch("/modules/{id}", a.renameModule)
		r.Delete("/modules/{id}", a.deleteModule)
		r.Put("/modules/{id}/visibility", a.setVisibility)
		r.Put("/modules/{id}/copies", a.setModuleCopies)
		r.Post("/modules/{id}/duplicate", a.duplicateModule)
		r.Get("/modules/{id}/history", a.moduleHistory)
		r.Get("/layouts", a.myLayouts)
		r.Post("/layouts", a.createLayout)
		r.Put("/layouts/{id}", a.saveLayout)
		r.Patch("/layouts/{id}", a.renameLayout)
		r.Delete("/layouts/{id}", a.deleteLayout)
		r.Put("/layouts/{id}/visibility", a.setLayoutVisibility)
		r.Put("/layouts/{id}/copies", a.setLayoutCopies)
		r.Get("/layouts/{id}/can-contain/{child}", a.canContain)

		// Comments and layout notes (rules 95–103).
		r.Post("/modules/{id}/comments", a.postModuleComment)
		r.Post("/layouts/{id}/comments", a.postLayoutComment)
		r.Put("/modules/{id}/comments-on", a.setModuleCommentsOn)
		r.Put("/layouts/{id}/comments-on", a.setLayoutCommentsOn)
		r.Post("/layouts/{id}/notes", a.addLayoutNote)
		r.Get("/modules/{id}/layout-notes", a.moduleNotesAbout)
		r.Get("/layouts/{id}/layout-notes", a.layoutNotesAbout)
		r.Post("/comments/{id}/replies", a.reply)
		r.Patch("/comments/{id}", a.editComment)
		r.Delete("/comments/{id}", a.deleteComment)
		r.Get("/me/discussions", a.discussions)
	})

	// Admins only (tech/03, /api/admin).
	r.Route("/admin", func(r chi.Router) {
		r.Use(requireAdmin)
		r.Get("/users", a.adminUsers)
		r.Patch("/users/{id}", a.adminChangeUser)
		r.Get("/settings", a.adminSettings)
		r.Patch("/settings", a.adminChangeSettings)
	})
}

func viewer(r *http.Request) domain.Viewer {
	if u := currentUser(r); u != nil {
		return domain.Viewer{UserID: u.ID, IsAdmin: u.HasRole("admin")}
	}
	return domain.Viewer{}
}

// --- Authentication ------------------------------------------------------------

type credentials struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	Language    string `json:"language"` // sign-up only: the language the page was in (rule 84)
}

func (a *api) signUp(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in credentials
	if !decodeJSON(w, r, &in) {
		return
	}
	// An admin can close sign-up (admin panel); the first account can always be made.
	if allowed, err := a.store.SignUpAllowed(ctx); err != nil {
		a.serverError(w, err)
		return
	} else if !allowed {
		writeError(w, http.StatusForbidden, "sign_up_closed", "Sign-up is closed at the moment.")
		return
	}
	email := domain.NormalizeEmail(in.Email)
	name := domain.NormalizeDisplayName(in.DisplayName)
	if errs := domain.ValidateSignUp(email, name, in.Password); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	lang := in.Language // an unknown one isn't worth refusing a sign-up for
	if !domain.IsLanguage(lang) {
		lang = domain.DefaultLanguage
	}
	// Counted only with valid input, so typing mistakes don't use up the limit;
	// checked before hashing, so a flood costs no CPU or memory.
	attempt, err := a.limiter.signUpAttempt(ctx, r, email)
	if a.limitFailed(w, err) {
		return
	}
	var hash string
	if err := a.hashing.run(ctx, func() { hash = auth.HashPassword(in.Password) }); err != nil {
		attempt.refund(ctx) // turned away unprocessed: the person may try again
		writeBusy(w)
		return
	}
	user, err := a.store.CreateUser(ctx, db.NewUser{
		ID: auth.NewID("u"), Email: email, DisplayName: name, PasswordHash: hash, Language: lang,
	})
	switch {
	case errors.Is(err, db.ErrEmailTaken):
		writeFieldErrors(w, http.StatusConflict, "already_in_use", domain.Field("email", domain.ErrEmailTaken))
		return
	case errors.Is(err, db.ErrDisplayNameTaken):
		// Display names are public, so trying another reveals nothing: given
		// back, so a person looking for a free name isn't locked out. (A taken
		// email stays counted: that limit stops testing which emails have accounts.)
		attempt.refund(ctx)
		writeFieldErrors(w, http.StatusConflict, "already_in_use", domain.Field("displayName", domain.ErrDisplayNameTaken))
		return
	case err != nil:
		attempt.refund(ctx) // our failure, not the person's: they may try again
		a.serverError(w, err)
		return
	}
	if err := a.startSession(ctx, user.ID); err != nil {
		// The account exists; signing in will work. The attempt still counted,
		// since retrying the sign-up now only gets "already in use".
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": meJSON(user)})
}

func (a *api) signIn(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in credentials
	if !decodeJSON(w, r, &in) {
		return
	}
	email := domain.NormalizeEmail(in.Email)
	// Counted before the password is checked (given back below when it's
	// right), so parallel guesses can't all pass while the count is low.
	attempt, err := a.limiter.signInAttempt(ctx, r, email)
	if a.limitFailed(w, err) {
		return
	}
	user, err := a.store.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		attempt.refund(ctx)
		a.serverError(w, err)
		return
	}
	known := err == nil && user.PasswordHash != ""
	var ok bool
	var newHash string
	var verifyErr error
	if err := a.hashing.run(ctx, func() {
		if !known {
			auth.VerifyPassword(in.Password, auth.DummyHash()) // same time as a wrong password
			return
		}
		var rehash bool
		ok, rehash, verifyErr = auth.VerifyPassword(in.Password, user.PasswordHash)
		if ok && rehash {
			newHash = auth.HashPassword(in.Password)
		}
	}); err != nil {
		attempt.refund(ctx) // turned away unprocessed: the person may try again
		writeBusy(w)
		return
	}
	if verifyErr != nil {
		attempt.refund(ctx)
		a.serverError(w, verifyErr)
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "wrong_credentials", "Wrong email or password.") // stays counted
		return
	}
	attempt.refund(ctx) // only failures count
	// Checked only after the password, so blocking doesn't reveal accounts.
	if user.Status != "active" {
		writeError(w, http.StatusForbidden, "account_blocked", "This account has been blocked by an admin.")
		return
	}
	if newHash != "" {
		if err := a.store.SetPasswordHash(ctx, user.ID, newHash); err != nil {
			a.log.Error("rehashing password", "error", err)
		}
	}
	if err := a.startSession(ctx, user.ID); err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": meJSON(user)})
}

// limitFailed answers a rate-limit error (429) or a database error, and
// reports whether it did.
func (a *api) limitFailed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	var tm tooMany
	if errors.As(err, &tm) {
		writeTooMany(w, tm)
	} else {
		a.serverError(w, err)
	}
	return true
}

// signOut ends this browser's session; scs then clears the cookie.
func (a *api) signOut(w http.ResponseWriter, r *http.Request) {
	if err := a.sessions.Destroy(r.Context()); err != nil {
		a.serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Own account -------------------------------------------------------------

func meJSON(u db.User) map[string]any {
	return map[string]any{
		"id": u.ID, "email": u.Email, "displayName": u.DisplayName, "roles": u.Roles,
		"emailConfirmed": u.EmailConfirmed, "bio": u.Bio, "websiteUrl": u.WebsiteURL,
		"language":     nullIfEmpty(u.Language), // null: not chosen yet (rule 84)
		"commentOrder": u.CommentOrder,          // rule 103
	}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (a *api) getMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusOK, map[string]any{"user": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": meJSON(*u)})
}

func (a *api) updateMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r) // never nil: the route requires a user
	var in struct {
		DisplayName  *string `json:"displayName"`
		Bio          *string `json:"bio"`
		WebsiteURL   *string `json:"websiteUrl"`
		Language     *string `json:"language"`
		CommentOrder *string `json:"commentOrder"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name, bio, website, lang, order := u.DisplayName, u.Bio, u.WebsiteURL, u.Language, u.CommentOrder
	if in.DisplayName != nil {
		name = domain.NormalizeDisplayName(*in.DisplayName)
	}
	if in.Bio != nil {
		bio = strings.TrimSpace(strings.ReplaceAll(*in.Bio, "\r\n", "\n"))
	}
	if in.WebsiteURL != nil {
		website = strings.TrimSpace(*in.WebsiteURL)
	}
	errs := domain.ValidateProfile(name, bio, website)
	if in.Language != nil {
		lang = *in.Language
		if !domain.IsLanguage(lang) {
			errs["language"] = *domain.ErrLanguage
		}
	}
	if in.CommentOrder != nil {
		order = *in.CommentOrder
		if !domain.IsCommentOrder(order) {
			errs["commentOrder"] = *domain.ErrCommentOrder
		}
	}
	if len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	user, err := a.store.UpdateProfile(r.Context(), u.ID, db.ProfileChange{
		DisplayName: name, Bio: bio, WebsiteURL: website, Language: lang, CommentOrder: order,
	})
	switch {
	case errors.Is(err, db.ErrDisplayNameTaken):
		writeFieldErrors(w, http.StatusConflict, "already_in_use", domain.Field("displayName", domain.ErrDisplayNameTaken))
		return
	case err != nil:
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": meJSON(user)})
}

// --- Gallery, profiles, modules ------------------------------------------------

const galleryPageSize = 24

// moduleJSON is a module as the API shows it to v: plate notes only when
// withNotes (rule 4), the copy count only to the owner (rule 94).
func moduleJSON(m db.Module, withNotes bool, v domain.Viewer) map[string]any {
	plates := make([]db.Plate, len(m.Plates))
	copy(plates, m.Plates)
	if !withNotes {
		for i := range plates {
			plates[i].Note = "" // left out of the JSON (rule 4)
		}
	}
	out := map[string]any{
		"id": m.ID, "name": m.Name, "width": m.Width, "height": m.Height,
		"visibility": m.Visibility, "description": m.Description, "projectUrl": m.ProjectURL,
		"plates":     plates,
		"baseStuds":  m.BaseStuds,
		"commentsOn": m.CommentsOn,
		"owner":      map[string]string{"id": m.OwnerID, "displayName": m.OwnerName},
		"createdAt":  m.CreatedAt.UTC(),
		"updatedAt":  m.UpdatedAt.UTC(),
	}
	if domain.SeesCopies(v, m.OwnerID) {
		out["copies"] = m.Copies
	}
	return out
}

func (a *api) gallery(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	offset = max(0, min(offset, 10000))

	list, err := a.store.Gallery(r.Context(), q, r.URL.Query().Get("owner"), galleryPageSize+1, offset)
	if err != nil {
		a.serverError(w, err)
		return
	}
	var next any // null when there's nothing more
	if len(list) > galleryPageSize {
		list = list[:galleryPageSize]
		next = offset + galleryPageSize
	}
	out := make([]any, 0, len(list))
	for _, m := range list {
		out = append(out, moduleJSON(m, false, viewer(r))) // the gallery is a public view: never notes
	}
	writeJSON(w, http.StatusOK, map[string]any{"modules": out, "nextOffset": next})
}

func (a *api) profile(w http.ResponseWriter, r *http.Request) {
	p, err := a.store.Profile(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, db.ErrNotFound) {
		writeErrorCode(w, http.StatusNotFound, "not_found", "member_not_found", "No such member.", nil)
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": map[string]any{
		"id": p.ID, "displayName": p.DisplayName, "bio": p.Bio, "websiteUrl": p.WebsiteURL,
		"publicModules": p.PublicModules, "publicLayouts": p.PublicLayouts,
	}})
}

func (a *api) module(w http.ResponseWriter, r *http.Request) {
	m, err := a.store.Module(r.Context(), chi.URLParam(r, "id"))
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	v := viewer(r)
	// A module the viewer may not see looks exactly like a missing one (rule 49).
	if errors.Is(err, db.ErrNotFound) || !domain.CanView(v, m.OwnerID, m.OwnerStatus, m.Visibility) {
		writeErrorCode(w, http.StatusNotFound, "not_found", "module_not_found", "Module not found.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": moduleJSON(m, domain.ShowNotes(v, m.OwnerID), v)})
}

// --- Helpers -------------------------------------------------------------------

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "The request is over the 1 MiB limit.")
		} else {
			writeErrorCode(w, http.StatusBadRequest, "invalid_input", "invalid_json", "The request isn't valid JSON.", nil)
		}
		return false
	}
	return true
}

func writeFieldErrors(w http.ResponseWriter, status int, kind string, fields domain.FieldErrors) {
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"kind": kind, "code": "check_fields", "message": "Please check the highlighted fields.", "fields": fields,
	}})
}

func (a *api) serverError(w http.ResponseWriter, err error) {
	a.log.Error("server error", "error", err)
	writeError(w, http.StatusInternalServerError, "server_error", "Something went wrong. Please try again.")
}
