package web

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type svgResult struct {
	status int
	body   string
	header http.Header
}

func (e *env) getSVG(t *testing.T, c *http.Client, path string, headers map[string]string) svgResult {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return svgResult{resp.StatusCode, string(b), resp.Header}
}

// Pictures as SVG files (rule 104): they follow visibility (rule 49), leave
// out notes (rule 4) and placeholders' names (rule 91), and are cached by ETag.
func TestPictures(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>app</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, false, func(c *Config) { c.FrontendDir = dir })
	admin, owner, other, visitor := e.browser(), e.browser(), e.browser(), e.browser()
	e.call(t, admin, "POST", "/api/auth/sign-up", signUpBody("admin@example.com", "Admin")) // the first account is an admin (rule 28)
	e.call(t, owner, "POST", "/api/auth/sign-up", signUpBody("owner@example.com", "Owner"))
	e.call(t, other, "POST", "/api/auth/sign-up", signUpBody("other@example.com", "Other & Co"))

	public := e.newModule(t, other, "Station <1>", "public")
	hidden := e.newModule(t, other, "Secret", "hidden")
	mine := e.newModule(t, owner, "Mine", "hidden")

	// A public module: anyone, with the right type and no notes.
	r := e.getSVG(t, visitor, "/m/"+public+".svg", nil)
	if r.status != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("public module: %d %s", r.status, r.header.Get("Content-Type"))
	}
	if strings.Contains(r.body, "secret") || !strings.Contains(r.body, "Station &lt;1&gt;") ||
		!strings.Contains(r.body, `data-module="`+public+`"`) || !strings.Contains(r.body, "Module by Other &amp; Co") {
		t.Errorf("public module picture:\n%s", r.body)
	}
	if !strings.Contains(r.header.Get("Cache-Control"), "public") || r.header.Get("ETag") == "" {
		t.Errorf("caching: %v", r.header)
	}
	if cd := r.header.Get("Content-Disposition"); !strings.Contains(cd, "inline") || !strings.Contains(cd, ".svg") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	// Not modified while it's the same.
	if r2 := e.getSVG(t, visitor, "/m/"+public+".svg", map[string]string{"If-None-Match": r.header.Get("ETag")}); r2.status != 304 {
		t.Errorf("If-None-Match: %d", r2.status)
	}
	// In the browser's language for a visitor.
	if r := e.getSVG(t, visitor, "/m/"+public+".svg", map[string]string{"Accept-Language": "sv-SE,en;q=0.5"}); !strings.Contains(r.body, "Modul av") {
		t.Errorf("Swedish description:\n%s", r.body)
	}

	// Hidden: the owner only; to anyone else it's like a missing one.
	for _, c := range []*http.Client{visitor, owner} {
		if r := e.getSVG(t, c, "/m/"+hidden+".svg", nil); r.status != 404 {
			t.Errorf("hidden module for others: %d", r.status)
		}
	}
	if r := e.getSVG(t, visitor, "/m/m_nope.svg", nil); r.status != 404 {
		t.Errorf("missing module: %d", r.status)
	}
	for _, c := range []*http.Client{other, admin} {
		if r := e.getSVG(t, c, "/m/"+hidden+".svg", nil); r.status != 200 || !strings.Contains(r.header.Get("Cache-Control"), "private") {
			t.Errorf("hidden module for its owner and admins: %d %v", r.status, r.header.Get("Cache-Control"))
		}
	}

	// A layout with a public module, the owner's hidden one and someone
	// else's hidden one, which the owner placed while it was public.
	l := e.newLayout(t, owner, "Club", 64, 32)
	id := l["id"].(string)
	e.call(t, other, "PUT", "/api/modules/"+hidden+"/visibility", map[string]string{"visibility": "public"})
	res := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l,
		item("module", public, 1, 1, 0), item("module", mine, 20, 1, 90), item("module", hidden, 40, 1, 0)))
	if res.status != 200 {
		t.Fatalf("save layout: %d %v", res.status, res.body)
	}
	e.call(t, other, "PUT", "/api/modules/"+hidden+"/visibility", map[string]string{"visibility": "hidden"})

	if r := e.getSVG(t, visitor, "/l/"+id+".svg", nil); r.status != 404 {
		t.Errorf("hidden layout for a visitor: %d", r.status)
	}
	r = e.getSVG(t, owner, "/l/"+id+".svg", nil)
	if r.status != 200 {
		t.Fatalf("layout for its owner: %d", r.status)
	}
	if !strings.Contains(r.body, `data-module="`+public+`"`) || !strings.Contains(r.body, `data-module="`+mine+`"`) ||
		strings.Contains(r.body, hidden) || strings.Contains(r.body, "Secret") ||
		!strings.Contains(r.body, `data-unavailable="module"`) {
		t.Errorf("layout picture for its owner:\n%s", r.body)
	}
	// Public: a visitor sees it, with the owner's hidden module as a placeholder too.
	e.call(t, owner, "PUT", "/api/layouts/"+id+"/visibility", map[string]string{"visibility": "public"})
	r = e.getSVG(t, visitor, "/l/"+id+".svg", nil)
	if r.status != 200 || strings.Contains(r.body, mine) || strings.Count(r.body, `data-unavailable="module"`) != 2 {
		t.Errorf("public layout for a visitor: %d\n%s", r.status, r.body)
	}

	// The pages themselves are still the app.
	for _, p := range []string{"/m/" + public, "/l/" + id} {
		if r := e.getSVG(t, visitor, p, nil); r.status != 200 || !strings.Contains(r.body, "<title>app</title>") {
			t.Errorf("%s: %d %q", p, r.status, r.body)
		}
	}
}
