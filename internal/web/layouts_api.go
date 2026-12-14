package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// Layouts (tech/03, "Layouts"; rules 85–94). Reads follow the layout's
// visibility; every change is made by the owner, others get "not found".

// layoutJSON is a layout as the API shows it to v: items when loaded, the
// copy count only to the owner (rule 94).
func layoutJSON(l db.Layout, v domain.Viewer) map[string]any {
	out := map[string]any{
		"id": l.ID, "name": l.Name, "width": l.Width, "height": l.Height,
		"visibility": l.Visibility, "description": l.Description, "commentsOn": l.CommentsOn,
		"owner":     map[string]string{"id": l.OwnerID, "displayName": l.OwnerName},
		"createdAt": l.CreatedAt.UTC(),
		"updatedAt": l.UpdatedAt.UTC(),
	}
	if l.Items != nil {
		items := make([]domain.LayoutItem, len(l.Items))
		for i, it := range l.Items {
			items[i] = it.LayoutItem
		}
		out["items"] = items
	}
	if domain.SeesCopies(v, l.OwnerID) {
		out["copies"] = l.Copies
	}
	return out
}

// library is everything needed to draw some layouts: each module and layout
// they contain, all the way down, that the viewer may see – modules without
// notes (rule 4) – and a placeholder for each one the viewer may not see or
// that was deleted (rule 91). Only the owner of the layout that places a
// placeholder learns its last known name.
func (a *api) library(ctx context.Context, v domain.Viewer, roots []db.Layout) (map[string]any, error) {
	ids := make([]string, len(roots))
	for i, l := range roots {
		ids[i] = l.ID
	}
	layouts, modules, err := a.store.LayoutTree(ctx, ids)
	if err != nil {
		return nil, err
	}
	outModules := map[string]any{}
	outLayouts := map[string]any{}
	unavailable := map[string]map[string]any{}
	done := map[string]bool{}
	queue := append([]db.Layout(nil), roots...)
	for len(queue) > 0 {
		l := queue[0]
		queue = queue[1:]
		if done[l.ID] {
			continue
		}
		done[l.ID] = true
		for _, it := range l.Items {
			visible := false
			if it.Kind == "module" {
				if m, ok := modules[it.Ref]; ok && domain.CanView(v, m.OwnerID, m.OwnerStatus, m.Visibility) {
					visible = true
					if _, seen := outModules[m.ID]; !seen {
						outModules[m.ID] = moduleJSON(m, false, v)
					}
				}
			} else if c, ok := layouts[it.Ref]; ok && domain.CanView(v, c.OwnerID, c.OwnerStatus, c.Visibility) {
				visible = true
				if _, seen := outLayouts[c.ID]; !seen {
					outLayouts[c.ID] = layoutJSON(c, v)
					queue = append(queue, c)
				}
			}
			if visible {
				continue
			}
			p, ok := unavailable[it.Ref]
			if !ok {
				p = map[string]any{"kind": it.Kind, "width": it.LastWidth, "height": it.LastHeight}
				unavailable[it.Ref] = p
			}
			if v.UserID != "" && v.UserID == l.OwnerID {
				p["name"] = it.LastName
			}
		}
	}
	return map[string]any{"modules": outModules, "layouts": outLayouts, "unavailable": unavailable}, nil
}

func (a *api) myLayouts(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	list, err := a.store.MyLayouts(r.Context(), u.ID, searchQuery(r))
	if err != nil {
		a.serverError(w, err)
		return
	}
	out := make([]any, 0, len(list))
	var open []db.Layout
	for _, l := range list {
		if l.Visibility == "admin-hidden" {
			out = append(out, map[string]any{"id": l.ID, "name": l.Name, "visibility": l.Visibility, "reason": ""})
			continue
		}
		out = append(out, layoutJSON(l, viewer(r)))
		open = append(open, l)
	}
	lib, err := a.library(r.Context(), viewer(r), open)
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"layouts": out, "library": lib})
}

// publicLayouts is the layout gallery (rule 93): public, non-empty layouts
// of active members, with what's needed to draw them. "owner" limits it to
// one member (profiles).
func (a *api) publicLayouts(w http.ResponseWriter, r *http.Request) {
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	offset = max(0, min(offset, 10000))
	list, err := a.store.PublicLayouts(r.Context(), searchQuery(r), r.URL.Query().Get("owner"), galleryPageSize+1, offset)
	if err != nil {
		a.serverError(w, err)
		return
	}
	var next any
	if len(list) > galleryPageSize {
		list = list[:galleryPageSize]
		next = offset + galleryPageSize
	}
	out := make([]any, 0, len(list))
	for _, l := range list {
		out = append(out, layoutJSON(l, viewer(r)))
	}
	lib, err := a.library(r.Context(), viewer(r), list)
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"layouts": out, "library": lib, "nextOffset": next})
}

func (a *api) getLayout(w http.ResponseWriter, r *http.Request) {
	l, err := a.store.Layout(r.Context(), chi.URLParam(r, "id"))
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	v := viewer(r)
	if errors.Is(err, db.ErrNotFound) || !domain.CanView(v, l.OwnerID, l.OwnerStatus, l.Visibility) {
		writeErrorCode(w, http.StatusNotFound, "not_found", "layout_not_found", "Layout not found.", nil)
		return
	}
	a.writeLayout(w, r, http.StatusOK, l)
}

// writeLayout answers with a layout and its library. Each item carries how
// many layout notes are on it (rule 98), for the markers in the editor and
// the view; notes on an item the viewer sees as "Not available" count only
// for the layout's owner and admins.
func (a *api) writeLayout(w http.ResponseWriter, r *http.Request, status int, l db.Layout) {
	v := viewer(r)
	lib, err := a.library(r.Context(), v, []db.Layout{l})
	if err != nil {
		a.serverError(w, err)
		return
	}
	counts, err := a.store.NoteCounts(r.Context(), l.ID, v.IsAdmin)
	if err != nil {
		a.serverError(w, err)
		return
	}
	out := layoutJSON(l, v)
	modules, _ := lib["modules"].(map[string]any)
	layouts, _ := lib["layouts"].(map[string]any)
	type itemWithNotes struct {
		domain.LayoutItem
		Notes int `json:"notes"`
	}
	items := make([]itemWithNotes, len(l.Items))
	for i, it := range l.Items {
		n := counts[it.ID]
		_, isModule := modules[it.Ref]
		_, isLayout := layouts[it.Ref]
		available := (it.Kind == "module" && isModule) || (it.Kind == "layout" && isLayout)
		if !available && v.UserID != l.OwnerID && !v.IsAdmin {
			n = 0
		}
		items[i] = itemWithNotes{it.LayoutItem, n}
	}
	out["items"] = items
	writeJSON(w, status, map[string]any{"layout": out, "library": lib})
}

func (a *api) createLayout(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name   string `json:"name"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := domain.NormalizeLayoutName(in.Name, u.Language)
	if errs := domain.ValidateNewLayout(name, in.Width, in.Height); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	l, err := a.store.CreateLayout(r.Context(), auth.NewID("l"), u.ID, name, in.Width, in.Height)
	if err != nil {
		a.serverError(w, err)
		return
	}
	a.writeLayout(w, r, http.StatusCreated, l)
}

func (a *api) saveLayout(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name          string              `json:"name"`
		Width         int                 `json:"width"`
		Height        int                 `json:"height"`
		Description   string              `json:"description"`
		Items         []domain.LayoutItem `json:"items"`
		BaseUpdatedAt time.Time           `json:"baseUpdatedAt"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	save := db.LayoutSave{
		Name:          domain.NormalizeLayoutName(in.Name, u.Language),
		Width:         in.Width,
		Height:        in.Height,
		Description:   domain.NormalizeText(in.Description),
		Items:         in.Items,
		BaseUpdatedAt: in.BaseUpdatedAt,
	}
	if save.Items == nil {
		save.Items = []domain.LayoutItem{}
	}
	if errs := domain.ValidateLayout(save.Name, save.Width, save.Height, save.Description, save.Items); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	// An item the browser sent without an ID gets one; IDs then stay from
	// save to save, so layout notes stay with their item (rule 100).
	for i := range save.Items {
		if save.Items[i].ID == "" {
			save.Items[i].ID = auth.NewID("i")
		}
	}
	l, err := a.store.SaveLayout(r.Context(), viewer(r), chi.URLParam(r, "id"), save)
	var itemErr *db.ItemError
	if errors.As(err, &itemErr) {
		msg := "it can't be placed here."
		if itemErr.Code == domain.ItemLoop {
			msg = "the layout would contain itself."
		}
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input",
			domain.FieldErrors{"items": domain.ItemError(itemErr.Code, itemErr.Index, msg)})
		return
	}
	if a.layoutChangeError(w, err) {
		return
	}
	a.writeLayout(w, r, http.StatusOK, l)
}

func (a *api) canContain(w http.ResponseWriter, r *http.Request) {
	err := a.store.CanContain(r.Context(), viewer(r), chi.URLParam(r, "id"), chi.URLParam(r, "child"))
	if errors.Is(err, db.ErrLoop) {
		writeErrorCode(w, http.StatusConflict, "not_allowed", "layout_loop", "The layout would contain itself.", nil)
		return
	}
	if a.layoutChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) setLayoutVisibility(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Visibility string `json:"visibility"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Visibility != "public" && in.Visibility != "hidden" {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", domain.Field("visibility", domain.ErrVisibility))
		return
	}
	l, err := a.store.SetLayoutVisibility(r.Context(), u.ID, chi.URLParam(r, "id"), in.Visibility)
	if a.layoutChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"layout": layoutJSON(l, viewer(r))})
}

// setLayoutCopies records how many copies the owner has (rule 94).
func (a *api) setLayoutCopies(w http.ResponseWriter, r *http.Request) {
	n, ok := copiesInput(w, r)
	if !ok {
		return
	}
	l, err := a.store.SetLayoutCopies(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), n)
	if a.layoutChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"layout": layoutJSON(l, viewer(r))})
}

func (a *api) renameLayout(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := domain.NormalizeLayoutName(in.Name, u.Language)
	if errs := domain.ValidateRename(name); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return
	}
	l, err := a.store.RenameLayout(r.Context(), u.ID, chi.URLParam(r, "id"), name)
	if a.layoutChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"layout": layoutJSON(l, viewer(r))})
}

func (a *api) deleteLayout(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if a.layoutChangeError(w, a.store.DeleteLayout(r.Context(), u.ID, chi.URLParam(r, "id"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// layoutChangeError writes the answer for a failed layout change and reports
// whether there was one.
func (a *api) moduleInLayouts(w http.ResponseWriter, r *http.Request) { a.inLayouts(w, r, "module") }
func (a *api) layoutInLayouts(w http.ResponseWriter, r *http.Request) { a.inLayouts(w, r, "layout") }

// inLayouts is "In layouts" on a module's or layout's page: the layouts that
// place it themselves, each with how many times, most recently changed
// first – only those the viewer may see, so a hidden layout isn't revealed
// (rule 49).
func (a *api) inLayouts(w http.ResponseWriter, r *http.Request, kind string) {
	t, ok := a.visibleThing(w, r, kind)
	if !ok {
		return
	}
	list, err := a.store.LayoutsPlacing(r.Context(), kind, t.ID)
	if err != nil {
		a.serverError(w, err)
		return
	}
	v := viewer(r)
	out := make([]any, 0, len(list))
	for _, p := range list {
		if !domain.CanView(v, p.OwnerID, p.OwnerStatus, p.Visibility) {
			continue
		}
		out = append(out, map[string]any{
			"id": p.ID, "name": p.Name, "times": p.Times,
			"owner": map[string]string{"id": p.OwnerID, "displayName": p.OwnerName},
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"layouts": out})
}

func (a *api) layoutChangeError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, db.ErrNotFound):
		writeErrorCode(w, http.StatusNotFound, "not_found", "layout_not_found", "Layout not found.", nil)
	case errors.Is(err, db.ErrAdminHidden):
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "layout_admin_hidden", "This layout is hidden by an admin and can't be changed.", nil)
	case errors.Is(err, db.ErrConflict):
		writeErrorCode(w, http.StatusConflict, "conflict", "layout_conflict", "This layout was changed in another window or on another device.", nil)
	default:
		a.serverError(w, err)
	}
	return true
}

// searchQuery is the trimmed "q" parameter, at most 100 characters.
func searchQuery(r *http.Request) string {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		q = string([]rune(q)[:100])
	}
	return q
}
