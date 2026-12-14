package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func (r result) layout() map[string]any {
	l, _ := r.body["layout"].(map[string]any)
	return l
}

func (r result) library(part string) map[string]any {
	lib, _ := r.body["library"].(map[string]any)
	m, _ := lib[part].(map[string]any)
	return m
}

func layoutSave(l map[string]any, items ...map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{
		"name": l["name"], "width": l["width"], "height": l["height"], "description": l["description"],
		"items": items, "baseUpdatedAt": l["updatedAt"],
	}
}

func item(kind, ref string, x, y, rotation int) map[string]any {
	return map[string]any{"kind": kind, "ref": ref, "x": x, "y": y, "rotation": rotation}
}

// newModule creates a module with one plate and the given visibility.
func (e *env) newModule(t *testing.T, c *http.Client, name, visibility string) string {
	t.Helper()
	r := e.call(t, c, "POST", "/api/modules", map[string]any{"name": name, "width": 16, "height": 8})
	m := r.module()
	body := saveBody(m, []map[string]any{{"x": 1, "y": 1, "width": 4, "height": 4, "colour": "bright-red", "note": "secret"}})
	body["name"] = name
	if r := e.call(t, c, "PUT", "/api/modules/"+m["id"].(string), body); r.status != 200 {
		t.Fatalf("save module: %d %v", r.status, r.body)
	}
	if visibility == "public" {
		e.call(t, c, "PUT", "/api/modules/"+m["id"].(string)+"/visibility", map[string]string{"visibility": "public"})
	}
	return m["id"].(string)
}

func (e *env) newLayout(t *testing.T, c *http.Client, name string, w, h int) map[string]any {
	t.Helper()
	r := e.call(t, c, "POST", "/api/layouts", map[string]any{"name": name, "width": w, "height": h})
	if r.status != 201 {
		t.Fatalf("create layout: %d %v", r.status, r.body)
	}
	return r.layout()
}

func TestLayouts(t *testing.T) {
	e := newEnv(t, false)
	owner, other, visitor := e.browser(), e.browser(), e.browser()
	e.call(t, owner, "POST", "/api/auth/sign-up", signUpBody("owner@example.com", "Owner"))
	e.call(t, other, "POST", "/api/auth/sign-up", signUpBody("other@example.com", "Other"))

	mine := e.newModule(t, owner, "Mine", "hidden")
	theirsPublic := e.newModule(t, other, "Station", "public")
	theirsHidden := e.newModule(t, other, "Secret", "hidden")

	// Create: hidden, empty, the name normalised (rules 88, 90).
	l := e.newLayout(t, owner, "  ", 192, 96)
	id := l["id"].(string)
	if l["name"] != "Untitled layout" || l["visibility"] != "hidden" || len(l["items"].([]any)) != 0 {
		t.Fatalf("new layout = %v", l)
	}
	if r := e.call(t, owner, "POST", "/api/layouts", map[string]any{"name": "x", "width": 0, "height": 4001}); r.status != 400 || r.fieldError("width") == "" || r.fieldError("height") == "" {
		t.Errorf("invalid size: %d %v", r.status, r.body)
	}
	if r := e.call(t, visitor, "POST", "/api/layouts", map[string]any{"name": "x", "width": 10, "height": 10}); r.status != 401 {
		t.Errorf("visitor create: %d", r.status)
	}

	// Own and public modules can be placed, someone else's hidden one can't (rule 86).
	r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("module", mine, 1, 1, 0), item("module", theirsPublic, 20, 1, 90)))
	if r.status != 200 {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	l = r.layout()
	if items := l["items"].([]any); len(items) != 2 || items[1].(map[string]any)["rotation"] != float64(90) {
		t.Fatalf("items = %v", l["items"])
	}
	lib := r.library("modules")
	if len(lib) != 2 {
		t.Fatalf("library modules = %v", lib)
	}
	if p := lib[mine].(map[string]any)["plates"].([]any)[0].(map[string]any); p["note"] != nil {
		t.Errorf("a layout shows no notes (rule 4): %v", p)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("module", theirsHidden, 1, 1, 0))); r.status != 400 || r.errorCode() != "check_fields" || r.fieldError("items") == "" {
		t.Errorf("hidden module of another member: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("module", "m_nope", 1, 1, 0))); r.status != 400 {
		t.Errorf("missing module: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("module", mine, 193, 1, 0))); r.status != 400 {
		t.Errorf("outside the layout: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("module", mine, 1, 1, 45))); r.status != 400 {
		t.Errorf("rotation 45: %d %v", r.status, r.body)
	}

	// Changed elsewhere: the old version is refused (rule 92).
	stale := layoutSave(l)
	r = e.call(t, owner, "PATCH", "/api/layouts/"+id, map[string]string{"name": "Club layout"})
	if r.status != 200 || r.layout()["name"] != "Club layout" {
		t.Fatalf("rename: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, stale); r.status != 409 || r.errorKind() != "conflict" {
		t.Errorf("stale save: %d %v", r.status, r.body)
	}
	l = e.call(t, owner, "GET", "/api/layouts/"+id, nil).layout()

	// Visibility (rule 90): hidden for others until public.
	if r := e.call(t, other, "GET", "/api/layouts/"+id, nil); r.status != 404 {
		t.Errorf("other sees hidden layout: %d", r.status)
	}
	if r := e.call(t, other, "PUT", "/api/layouts/"+id, layoutSave(l)); r.status != 404 {
		t.Errorf("other saves: %d", r.status)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id+"/visibility", map[string]string{"visibility": "public"}); r.status != 200 {
		t.Fatalf("publish: %d %v", r.status, r.body)
	}
	// The visitor sees the public module, and a placeholder for the owner's hidden one, without its name (rule 91).
	r = e.call(t, visitor, "GET", "/api/layouts/"+id, nil)
	if r.status != 200 {
		t.Fatalf("visitor view: %d %v", r.status, r.body)
	}
	if _, ok := r.library("modules")[theirsPublic]; !ok {
		t.Errorf("public module missing: %v", r.body["library"])
	}
	if p, ok := r.library("unavailable")[mine].(map[string]any); !ok || p["name"] != nil || p["width"] != float64(16) {
		t.Errorf("placeholder for the hidden module = %v", r.body["library"])
	}

	// Nesting: the other member places the public layout in theirs; a loop is refused (rule 87).
	outer := e.newLayout(t, other, "Outer", 400, 200)
	outerID := outer["id"].(string)
	r = e.call(t, other, "PUT", "/api/layouts/"+outerID, layoutSave(outer, item("layout", id, 1, 1, 0)))
	if r.status != 200 {
		t.Fatalf("nest: %d %v", r.status, r.body)
	}
	outer = r.layout()
	if _, ok := r.library("layouts")[id]; !ok {
		t.Errorf("nested layout missing from the library: %v", r.body["library"])
	}
	if r := e.call(t, other, "PUT", "/api/layouts/"+outerID, layoutSave(outer, item("layout", outerID, 1, 1, 0))); r.status != 400 {
		t.Errorf("layout in itself: %d %v", r.status, r.body)
	}
	e.call(t, other, "PUT", "/api/layouts/"+outerID+"/visibility", map[string]string{"visibility": "public"})
	// The owner can't put Outer (which contains theirs) into theirs.
	if r := e.call(t, owner, "GET", "/api/layouts/"+id+"/can-contain/"+outerID, nil); r.status != 409 || r.errorCode() != "layout_loop" {
		t.Errorf("can-contain loop: %d %v", r.status, r.body)
	}
	r = e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("layout", outerID, 1, 1, 0)))
	if r.status != 400 || r.fieldError("items") == "" {
		t.Errorf("loop save: %d %v", r.status, r.body)
	}
	// Even when Outer is hidden again, so the owner can't see it, the loop is found.
	e.call(t, other, "PUT", "/api/layouts/"+outerID+"/visibility", map[string]string{"visibility": "hidden"})
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("layout", outerID, 1, 1, 0))); r.status != 400 {
		t.Errorf("loop through a hidden layout: %d %v", r.status, r.body)
	}
	// A layout with no loop can be nested.
	inner := e.newLayout(t, owner, "Inner", 50, 50)
	if r := e.call(t, owner, "GET", "/api/layouts/"+id+"/can-contain/"+inner["id"].(string), nil); r.status != 200 {
		t.Errorf("can-contain: %d %v", r.status, r.body)
	}

	// Deleting a placed module leaves a placeholder that keeps its name for the layout's owner (rule 91).
	if r := e.call(t, other, "DELETE", "/api/modules/"+theirsPublic, nil); r.status != 204 {
		t.Fatalf("delete module: %d", r.status)
	}
	r = e.call(t, owner, "GET", "/api/layouts/"+id, nil)
	if p, ok := r.library("unavailable")[theirsPublic].(map[string]any); !ok || p["name"] != "Station" || p["height"] != float64(8) {
		t.Errorf("placeholder after delete = %v", r.body["library"])
	}
	// The placeholder can stay in later saves, but can't be added anew elsewhere.
	l = r.layout()
	if r := e.call(t, owner, "PUT", "/api/layouts/"+id, layoutSave(l, item("module", theirsPublic, 5, 5, 0))); r.status != 200 {
		t.Errorf("keep placeholder: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+inner["id"].(string), layoutSave(inner, item("module", theirsPublic, 1, 1, 0))); r.status != 400 {
		t.Errorf("add deleted module: %d %v", r.status, r.body)
	}

	// My layouts and the public list.
	r = e.call(t, owner, "GET", "/api/layouts", nil)
	if list := r.body["layouts"].([]any); r.status != 200 || len(list) != 2 {
		t.Errorf("my layouts: %d %v", r.status, r.body)
	}
	r = e.call(t, visitor, "GET", "/api/gallery/layouts?q=club", nil)
	if list := r.body["layouts"].([]any); r.status != 200 || len(list) != 1 {
		t.Errorf("public layouts: %d %v", r.status, r.body)
	}
	// Gallery and profiles (rule 93): an empty public layout isn't listed.
	e.call(t, owner, "PUT", "/api/layouts/"+inner["id"].(string)+"/visibility", map[string]string{"visibility": "public"})
	ownerID := e.call(t, owner, "GET", "/api/me", nil).user()["id"].(string)
	r = e.call(t, visitor, "GET", "/api/gallery/layouts?owner="+ownerID, nil)
	if list := r.body["layouts"].([]any); r.status != 200 || len(list) != 1 || list[0].(map[string]any)["items"] == nil || r.body["library"] == nil {
		t.Errorf("member's public layouts: %d %v", r.status, r.body)
	}
	if r := e.call(t, visitor, "GET", "/api/profiles/"+ownerID, nil); r.body["profile"].(map[string]any)["publicLayouts"] != float64(1) {
		t.Errorf("profile: %v", r.body)
	}

	// Deleting the nested layout leaves a placeholder in Outer.
	if r := e.call(t, owner, "DELETE", "/api/layouts/"+id, nil); r.status != 204 {
		t.Fatalf("delete layout: %d", r.status)
	}
	r = e.call(t, other, "GET", "/api/layouts/"+outerID, nil)
	if p, ok := r.library("unavailable")[id].(map[string]any); !ok || p["kind"] != "layout" || p["name"] != "Club layout" {
		t.Errorf("placeholder for the deleted layout = %v", r.body["library"])
	}
	if r := e.call(t, owner, "GET", "/api/layouts/"+id, nil); r.status != 404 || r.errorCode() != "layout_not_found" {
		t.Errorf("deleted layout: %d %v", r.status, r.body)
	}
}

// Copies (rule 94): set by the owner, 0–99, shown only to the owner, and not
// an edit ("last changed" stays).
func TestCopies(t *testing.T) {
	e := newEnv(t, false)
	owner, other, visitor := e.browser(), e.browser(), e.browser()
	e.call(t, owner, "POST", "/api/auth/sign-up", signUpBody("owner@example.com", "Owner"))
	e.call(t, other, "POST", "/api/auth/sign-up", signUpBody("other@example.com", "Other"))

	road := e.newModule(t, owner, "Road", "public")
	before := e.call(t, owner, "GET", "/api/modules/"+road, nil).module()
	if before["copies"] != float64(1) {
		t.Fatalf("new module copies = %v", before["copies"])
	}
	r := e.call(t, owner, "PUT", "/api/modules/"+road+"/copies", map[string]int{"copies": 4})
	if r.status != 200 || r.module()["copies"] != float64(4) || r.module()["updatedAt"] != before["updatedAt"] {
		t.Fatalf("set copies: %d %v", r.status, r.body)
	}
	for _, body := range []any{map[string]int{"copies": 100}, map[string]int{"copies": -1}, map[string]any{}} {
		if r := e.call(t, owner, "PUT", "/api/modules/"+road+"/copies", body); r.status != 400 || r.fieldError("copies") == "" {
			t.Errorf("copies %v: %d %v", body, r.status, r.body)
		}
	}
	if r := e.call(t, owner, "PUT", "/api/modules/"+road+"/copies", map[string]int{"copies": 0}); r.status != 200 {
		t.Errorf("copies 0: %d %v", r.status, r.body)
	}
	if r := e.call(t, other, "PUT", "/api/modules/"+road+"/copies", map[string]int{"copies": 9}); r.status != 404 {
		t.Errorf("someone else's module: %d", r.status)
	}

	l := e.newLayout(t, owner, "Street", 96, 32)
	lid := l["id"].(string)
	e.call(t, owner, "PUT", "/api/layouts/"+lid, layoutSave(l, item("module", road, 1, 1, 0), item("module", road, 1, 17, 0)))
	e.call(t, owner, "PUT", "/api/layouts/"+lid+"/visibility", map[string]string{"visibility": "public"})
	r = e.call(t, owner, "PUT", "/api/layouts/"+lid+"/copies", map[string]int{"copies": 2})
	if r.status != 200 || r.layout()["copies"] != float64(2) {
		t.Fatalf("set layout copies: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "PUT", "/api/layouts/"+lid+"/copies", map[string]int{"copies": 100}); r.status != 400 {
		t.Errorf("layout copies 100: %d", r.status)
	}
	if r := e.call(t, other, "PUT", "/api/layouts/"+lid+"/copies", map[string]int{"copies": 9}); r.status != 404 {
		t.Errorf("someone else's layout: %d", r.status)
	}

	// The owner sees the counts in the layout's library; nobody else does.
	if m := e.call(t, owner, "GET", "/api/layouts/"+lid, nil).library("modules")[road].(map[string]any); m["copies"] != float64(0) {
		t.Errorf("owner's library = %v", m)
	}
	for name, c := range map[string]*http.Client{"other": other, "visitor": visitor} {
		for _, path := range []string{"/api/modules/" + road, "/api/layouts/" + lid, "/api/gallery", "/api/gallery/layouts"} {
			if r := e.call(t, c, "GET", path, nil); r.status != 200 || strings.Contains(mustJSON(r.body), `"copies"`) {
				t.Errorf("%s sees copies in %s: %d %v", name, path, r.status, r.body)
			}
		}
	}
}

// "In layouts" (ui/02): the layouts that place a module or layout themselves,
// with how many times, most recently changed first – only those the viewer
// may see (rule 49).
func TestInLayouts(t *testing.T) {
	e := newEnv(t, false)
	admin, _ := e.signUp(t, "admin@example.com", "Admin") // the first account is admin (rule 28)
	owner, _ := e.signUp(t, "owner@example.com", "Owner")
	other, _ := e.signUp(t, "other@example.com", "Other")
	visitor := e.browser()

	station := e.newModule(t, other, "Station", "public")
	secret := e.newModule(t, other, "Secret", "hidden")

	save := func(l map[string]any, items ...map[string]any) {
		t.Helper()
		if r := e.call(t, owner, "PUT", "/api/layouts/"+l["id"].(string), layoutSave(l, items...)); r.status != 200 {
			t.Fatalf("save %v: %d %v", l["name"], r.status, r.body)
		}
	}
	publish := func(l map[string]any) {
		t.Helper()
		if r := e.call(t, owner, "PUT", "/api/layouts/"+l["id"].(string)+"/visibility", map[string]string{"visibility": "public"}); r.status != 200 {
			t.Fatalf("publish %v: %d %v", l["name"], r.status, r.body)
		}
	}
	// Yard (hidden) places the station twice; Town (public) places it once and
	// Yard too; City (public) places only Town, so the station is in it only
	// through Town.
	yard := e.newLayout(t, owner, "Yard", 64, 32)
	save(yard, item("module", station, 1, 1, 0), item("module", station, 20, 1, 0))
	town := e.newLayout(t, owner, "Town", 192, 96)
	save(town, item("module", station, 1, 1, 0), item("layout", yard["id"].(string), 1, 40, 0))
	publish(town)
	city := e.newLayout(t, owner, "City", 400, 200)
	save(city, item("layout", town["id"].(string), 1, 1, 0))
	publish(city)

	names := func(c *http.Client, path string) string {
		t.Helper()
		r := e.call(t, c, "GET", path, nil)
		if r.status != 200 {
			t.Fatalf("GET %s: %d %v", path, r.status, r.body)
		}
		var out []string
		for _, l := range r.body["layouts"].([]any) {
			m := l.(map[string]any)
			owner := m["owner"].(map[string]any)
			out = append(out, fmt.Sprintf("%v %v×%v", m["name"], owner["displayName"], m["times"]))
		}
		return strings.Join(out, ", ")
	}
	stationPath := "/api/modules/" + station + "/in-layouts"
	for _, tc := range []struct {
		who  string
		c    *http.Client
		want string
	}{
		{"visitor", visitor, "Town Owner×1"},
		{"module's owner", other, "Town Owner×1"},
		{"layouts' owner", owner, "Town Owner×1, Yard Owner×2"},
		{"admin", admin, "Town Owner×1, Yard Owner×2"},
	} {
		if got := names(tc.c, stationPath); got != tc.want {
			t.Errorf("station in layouts, %s: %q, want %q", tc.who, got, tc.want)
		}
	}

	// A layout: Yard is in Town for whoever may see Yard; Town is in City.
	if got := names(owner, "/api/layouts/"+yard["id"].(string)+"/in-layouts"); got != "Town Owner×1" {
		t.Errorf("yard in layouts: %q", got)
	}
	if got := names(visitor, "/api/layouts/"+town["id"].(string)+"/in-layouts"); got != "City Owner×1" {
		t.Errorf("town in layouts: %q", got)
	}
	if got := names(visitor, "/api/layouts/"+city["id"].(string)+"/in-layouts"); got != "" {
		t.Errorf("city in layouts: %q", got)
	}

	// What the viewer may not see is "not found" (rule 49).
	if r := e.call(t, visitor, "GET", "/api/layouts/"+yard["id"].(string)+"/in-layouts", nil); r.status != 404 || r.errorCode() != "layout_not_found" {
		t.Errorf("hidden layout: %d %v", r.status, r.body)
	}
	if r := e.call(t, visitor, "GET", "/api/modules/"+secret+"/in-layouts", nil); r.status != 404 || r.errorCode() != "module_not_found" {
		t.Errorf("hidden module: %d %v", r.status, r.body)
	}
	if r := e.call(t, visitor, "GET", "/api/modules/m_nope/in-layouts", nil); r.status != 404 {
		t.Errorf("missing module: %d", r.status)
	}
}
