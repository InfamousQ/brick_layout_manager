package web

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// The member's own modules: My modules and the editor (tech/03, "Modules").
// Every change is made by the owner; others get "not found" (rule 49).

func (a *api) myModules(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	query := r.URL.Query()
	q := strings.TrimSpace(query.Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	visibility := query.Get("visibility")
	if visibility != "public" && visibility != "hidden" && visibility != "admin-hidden" {
		visibility = ""
	}
	list, err := a.store.MyModules(r.Context(), u.ID, q, query.Get("sort"), visibility)
	if err != nil {
		a.serverError(w, err)
		return
	}
	out := make([]any, 0, len(list))
	for _, m := range list {
		if m.Visibility == "admin-hidden" {
			// A locked stub: no plates, can't be opened (rule 46).
			out = append(out, map[string]any{"id": m.ID, "name": m.Name, "visibility": m.Visibility, "reason": ""})
			continue
		}
		out = append(out, moduleJSON(m, false, viewer(r))) // thumbnails never need notes (rule 4)
	}
	writeJSON(w, http.StatusOK, map[string]any{"modules": out})
}

func (a *api) createModule(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name   string `json:"name"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := domain.NormalizeModuleName(in.Name, u.Language)
	if errs := domain.ValidateNewModule(name, in.Width, in.Height); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	// Rule 55 (confirmed email before creating modules) waits for email
	// confirmation, which isn't in the proof of concept yet.
	m, err := a.store.CreateModule(r.Context(), auth.NewID("m"), u.ID, name, in.Width, in.Height)
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"module": moduleJSON(m, true, viewer(r))})
}

func (a *api) saveModule(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name          string         `json:"name"`
		Width         int            `json:"width"`
		Height        int            `json:"height"`
		Description   string         `json:"description"`
		ProjectURL    string         `json:"projectUrl"`
		Plates        []domain.Plate `json:"plates"`
		BaseStuds     *bool          `json:"baseStuds"`
		BaseUpdatedAt time.Time      `json:"baseUpdatedAt"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	save := db.ModuleSave{
		Name:          domain.NormalizeModuleName(in.Name, u.Language),
		Width:         in.Width,
		Height:        in.Height,
		Description:   domain.NormalizeText(in.Description),
		ProjectURL:    strings.TrimSpace(in.ProjectURL),
		Plates:        in.Plates,
		BaseStuds:     in.BaseStuds == nil || *in.BaseStuds, // on unless the save says otherwise
		BaseUpdatedAt: in.BaseUpdatedAt,
	}
	if save.Plates == nil {
		save.Plates = []domain.Plate{}
	}
	for i := range save.Plates {
		save.Plates[i].Note = strings.ReplaceAll(save.Plates[i].Note, "\r\n", "\n")
	}
	if errs := domain.ValidateModule(save.Name, save.Width, save.Height, save.Description, save.ProjectURL, save.Plates); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	m, madeHidden, err := a.store.SaveModule(r.Context(), u.ID, chi.URLParam(r, "id"), save)
	if a.moduleChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": moduleJSON(m, true, viewer(r)), "madeHidden": madeHidden})
}

func (a *api) setVisibility(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Visibility string `json:"visibility"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	// Only an admin sets or lifts "hidden by an admin" (rule 45).
	if in.Visibility != "public" && in.Visibility != "hidden" {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", domain.Field("visibility", domain.ErrVisibility))
		return
	}
	m, err := a.store.SetVisibility(r.Context(), u.ID, chi.URLParam(r, "id"), in.Visibility)
	if errors.Is(err, db.ErrEmptyModule) {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", domain.Field("visibility", domain.ErrEmptyPublic))
		return
	}
	if a.moduleChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": moduleJSON(m, true, viewer(r))})
}

// copiesInput reads {copies} and answers 400 when it's out of range.
func copiesInput(w http.ResponseWriter, r *http.Request) (int, bool) {
	var in struct {
		Copies *int `json:"copies"`
	}
	if !decodeJSON(w, r, &in) {
		return 0, false
	}
	n := -1
	if in.Copies != nil {
		n = *in.Copies
	}
	if errs := domain.ValidateCopies(n); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return 0, false
	}
	return n, true
}

// setModuleCopies records how many copies the owner has (rule 94).
func (a *api) setModuleCopies(w http.ResponseWriter, r *http.Request) {
	n, ok := copiesInput(w, r)
	if !ok {
		return
	}
	m, err := a.store.SetModuleCopies(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), n)
	if a.moduleChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": moduleJSON(m, true, viewer(r))})
}

func (a *api) renameModule(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := domain.NormalizeModuleName(in.Name, u.Language)
	if errs := domain.ValidateRename(name); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	m, err := a.store.RenameModule(r.Context(), u.ID, chi.URLParam(r, "id"), name)
	if a.moduleChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": moduleJSON(m, true, viewer(r))})
}

func (a *api) duplicateModule(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m, err := a.store.DuplicateModule(r.Context(), u.ID, u.Language, chi.URLParam(r, "id"), auth.NewID("m"))
	if a.moduleChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"module": moduleJSON(m, true, viewer(r))})
}

func (a *api) deleteModule(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if a.moduleChangeError(w, a.store.DeleteModule(r.Context(), u.ID, chi.URLParam(r, "id"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// moduleHistory: the owner and admins see a module's activity log (rule 66).
func (a *api) moduleHistory(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := chi.URLParam(r, "id")
	m, err := a.store.Module(r.Context(), id)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	if errors.Is(err, db.ErrNotFound) || (m.OwnerID != u.ID && !u.HasRole("admin")) {
		writeError(w, http.StatusNotFound, "not_found", "Module not found.")
		return
	}
	list, err := a.store.ModuleHistory(r.Context(), id)
	if err != nil {
		a.serverError(w, err)
		return
	}
	out := make([]any, 0, len(list))
	for _, e := range list {
		var who any
		if e.ActorID != "" {
			who = map[string]string{"id": e.ActorID, "displayName": e.ActorName}
		}
		out = append(out, map[string]any{"at": e.At.UTC(), "who": who, "action": e.Action, "details": e.Details})
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

// moduleChangeError writes the answer for a failed module change and reports
// whether there was one.
func (a *api) moduleChangeError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, db.ErrNotFound):
		writeErrorCode(w, http.StatusNotFound, "not_found", "module_not_found", "Module not found.", nil)
	case errors.Is(err, db.ErrAdminHidden):
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "module_admin_hidden", "This module is hidden by an admin and can't be changed.", nil)
	case errors.Is(err, db.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "This module was changed in another window or on another device.")
	default:
		a.serverError(w, err)
	}
	return true
}
