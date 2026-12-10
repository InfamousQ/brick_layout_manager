package web

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
	"github.com/InfamousQ/brick_layout_manager/internal/picture"
)

// Pictures as SVG files (rule 104, tech/03 "Pictures"): /m/<id>.svg and
// /l/<id>.svg, next to the pages they belong to. They follow the module's or
// layout's visibility like the API (rule 49) and show what this viewer may
// see (rule 91). Made on each request – it's one query, as for the page – and
// answered with an ETag, so a browser or a site embedding the picture gets a
// cheap "not modified" until it changes.

func (a *api) moduleSVG(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	m, err := a.store.Module(r.Context(), id)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	v := viewer(r)
	if errors.Is(err, db.ErrNotFound) || !domain.CanView(v, m.OwnerID, m.OwnerStatus, m.Visibility) {
		pictureNotFound(w)
		return
	}
	svg := picture.ModuleSVG(pictureModule(m), pictureOptions(r, "/m/"+m.ID))
	writeSVG(w, r, svg, m.Name, m.Visibility == "public")
}

func (a *api) layoutSVG(w http.ResponseWriter, r *http.Request) {
	l, err := a.store.Layout(r.Context(), chi.URLParam(r, "id"))
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	v := viewer(r)
	if errors.Is(err, db.ErrNotFound) || !domain.CanView(v, l.OwnerID, l.OwnerStatus, l.Visibility) {
		pictureNotFound(w)
		return
	}
	lib, err := a.pictureLibrary(r, v, l)
	if err != nil {
		a.serverError(w, err)
		return
	}
	svg := picture.LayoutSVG(pictureLayout(l), lib, pictureOptions(r, "/l/"+l.ID))
	writeSVG(w, r, svg, l.Name, l.Visibility == "public")
}

// pictureLibrary is what the layout contains, all the way down, that the
// viewer may see – the same choice as the API's library.
func (a *api) pictureLibrary(r *http.Request, v domain.Viewer, root db.Layout) (picture.Library, error) {
	lib := picture.Library{Modules: map[string]picture.Module{}, Layouts: map[string]picture.Layout{}}
	layouts, modules, err := a.store.LayoutTree(r.Context(), []string{root.ID})
	if err != nil {
		return lib, err
	}
	for _, m := range modules {
		if domain.CanView(v, m.OwnerID, m.OwnerStatus, m.Visibility) {
			lib.Modules[m.ID] = pictureModule(m)
		}
	}
	for _, l := range layouts {
		if l.ID != root.ID && domain.CanView(v, l.OwnerID, l.OwnerStatus, l.Visibility) {
			lib.Layouts[l.ID] = pictureLayout(l)
		}
	}
	return lib, nil
}

func pictureModule(m db.Module) picture.Module {
	return picture.Module{
		ID: m.ID, Name: m.Name, OwnerID: m.OwnerID, OwnerName: m.OwnerName,
		Width: m.Width, Height: m.Height, Plates: m.Plates, BaseStuds: m.BaseStuds,
	}
}

func pictureLayout(l db.Layout) picture.Layout {
	items := make([]picture.Item, len(l.Items))
	for i, it := range l.Items {
		items[i] = picture.Item{
			Kind: it.Kind, Ref: it.Ref, X: it.X, Y: it.Y, Rotation: it.Rotation,
			LastWidth: it.LastWidth, LastHeight: it.LastHeight,
		}
	}
	return picture.Layout{
		ID: l.ID, Name: l.Name, OwnerID: l.OwnerID, OwnerName: l.OwnerName,
		Width: l.Width, Height: l.Height, Items: items,
	}
}

// pictureOptions: the words in the viewer's language – the member's own
// choice, otherwise the browser's (rule 84) – and the page's address.
func pictureOptions(r *http.Request, page string) picture.Options {
	return picture.Options{Texts: picture.TextsFor(requestLanguage(r)), PageURL: pageURL(r, page)}
}

func requestLanguage(r *http.Request) string {
	if u := currentUser(r); u != nil && domain.IsLanguage(u.Language) {
		return u.Language
	}
	// The first language of the browser's list that we have. The list is
	// in order of preference in practice, so the q-values aren't weighed.
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if domain.IsLanguage(primary) {
			return primary
		}
	}
	return domain.DefaultLanguage
}

// pageURL is the full address of page on the host the request came to.
// Behind apply.build's edge the scheme comes from X-Forwarded-Proto.
func pageURL(r *http.Request, page string) string {
	if r.Host == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host + page
}

// writeSVG answers with a picture. A public one may be kept by shared
// caches; one only its owner and admins see stays private. Either way it's
// checked again on each use (no-cache) against its ETag.
func writeSVG(w http.ResponseWriter, r *http.Request, svg []byte, name string, public bool) {
	sum := sha256.Sum256(svg)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	h := w.Header()
	h.Set("Content-Type", "image/svg+xml; charset=utf-8")
	h.Set("ETag", etag)
	h.Add("Vary", "Cookie")
	h.Add("Vary", "Accept-Language")
	if public {
		h.Set("Cache-Control", "public, no-cache")
	} else {
		h.Set("Cache-Control", "private, no-cache")
	}
	if cd := mime.FormatMediaType("inline", map[string]string{"filename": fileName(name) + ".svg"}); cd != "" {
		h.Set("Content-Disposition", cd)
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && strings.Contains(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write(svg) // the body is dropped automatically for HEAD
}

// fileName turns a name into a file name for saving the picture.
func fileName(name string) string {
	s := strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r):
			return '-'
		}
		return r
	}, strings.TrimSpace(name))
	if s == "" {
		return "picture"
	}
	return s
}

// pictureNotFound is the same for a missing picture and one the viewer may
// not see (rule 49).
func pictureNotFound(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "Not found", http.StatusNotFound)
}
