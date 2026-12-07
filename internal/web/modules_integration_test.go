package web

import (
	"testing"
)

func (r result) module() map[string]any {
	m, _ := r.body["module"].(map[string]any)
	return m
}

// saveBody is a whole-module save as the editor sends it.
func saveBody(m map[string]any, plates []map[string]any) map[string]any {
	return map[string]any{
		"name": m["name"], "width": m["width"], "height": m["height"],
		"description": m["description"], "projectUrl": m["projectUrl"],
		"plates": plates, "baseUpdatedAt": m["updatedAt"],
	}
}

func TestModuleLifecycle(t *testing.T) {
	e := newEnv(t, false)
	owner, other := e.browser(), e.browser()
	e.call(t, owner, "POST", "/api/auth/sign-up", signUpBody("owner@example.com", "Owner"))
	e.call(t, other, "POST", "/api/auth/sign-up", signUpBody("other@example.com", "Other"))

	// Visitors can't list or create.
	if r := e.call(t, e.browser(), "GET", "/api/modules", nil); r.status != 401 || r.errorKind() != "not_signed_in" {
		t.Fatalf("visitor list: %d %v", r.status, r.body)
	}

	// Create: hidden, empty, name normalised (rules 31, 44).
	r := e.call(t, owner, "POST", "/api/modules", map[string]any{"name": "  ", "width": 32, "height": 16})
	if r.status != 201 {
		t.Fatalf("create: %d %v", r.status, r.body)
	}
	m := r.module()
	id := m["id"].(string)
	if m["name"] != "Untitled module" || m["visibility"] != "hidden" || len(m["plates"].([]any)) != 0 {
		t.Fatalf("new module = %v", m)
	}
	if r := e.call(t, owner, "POST", "/api/modules", map[string]any{"name": "x", "width": 0, "height": 129}); r.status != 400 || r.fieldError("width") == "" || r.fieldError("height") == "" {
		t.Errorf("invalid size: %d %v", r.status, r.body)
	}

	// An empty module can't be published (rule 64).
	if r := e.call(t, owner, "PUT", "/api/modules/"+id+"/visibility", map[string]string{"visibility": "public"}); r.status != 400 || r.fieldError("visibility") == "" {
		t.Errorf("publish empty: %d %v", r.status, r.body)
	}

	// Save plates with a note.
	plates := []map[string]any{
		{"x": 1, "y": 1, "width": 32, "height": 16, "colour": "dark-green"},
		{"x": 3, "y": 3, "width": 4, "height": 4, "colour": "bright-red", "note": "Shed"},
	}
	body := saveBody(m, plates)
	body["name"] = "Park"
	r = e.call(t, owner, "PUT", "/api/modules/"+id, body)
	if r.status != 200 || r.module()["name"] != "Park" || r.body["madeHidden"] != false {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	saved := r.module()
	if saved["updatedAt"] == m["updatedAt"] {
		t.Error("updatedAt didn't change")
	}

	// Plates keep their studs unless turned off; the base can be smooth (rules 82, 83).
	if p := saved["plates"].([]any); p[0].(map[string]any)["studs"] != true || saved["baseStuds"] != true {
		t.Errorf("studs default: %v, base %v", p[0], saved["baseStuds"])
	}
	smooth := saveBody(saved, []map[string]any{{"x": 1, "y": 1, "width": 2, "height": 2, "colour": "white", "studs": false}})
	smooth["baseStuds"] = false
	if r := e.call(t, owner, "PUT", "/api/modules/"+id, smooth); r.status != 200 ||
		r.module()["baseStuds"] != false || r.module()["plates"].([]any)[0].(map[string]any)["studs"] != false {
		t.Fatalf("save smooth: %d %v", r.status, r.body)
	} else {
		back := saveBody(r.module(), plates)
		back["name"] = "Park"
		if r := e.call(t, owner, "PUT", "/api/modules/"+id, back); r.status != 200 || r.module()["baseStuds"] != true {
			t.Fatalf("restore: %d %v", r.status, r.body)
		} else {
			saved = r.module()
		}
	}

	// Saving again from the old version is a conflict and changes nothing (rule 59).
	if r := e.call(t, owner, "PUT", "/api/modules/"+id, saveBody(m, nil)); r.status != 409 || r.errorKind() != "conflict" {
		t.Fatalf("stale save: %d %v", r.status, r.body)
	}
	// A plate outside the module is refused.
	bad := saveBody(saved, []map[string]any{{"x": 30, "y": 1, "width": 4, "height": 1, "colour": "white"}})
	if r := e.call(t, owner, "PUT", "/api/modules/"+id, bad); r.status != 400 || r.fieldError("plates") == "" {
		t.Errorf("plate outside: %d %v", r.status, r.body)
	}

	// Others: the hidden module is "not found" for reading and changing (rule 49).
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/modules/" + id},
		{"PUT", "/api/modules/" + id},
		{"PATCH", "/api/modules/" + id},
		{"DELETE", "/api/modules/" + id},
		{"POST", "/api/modules/" + id + "/duplicate"},
		{"GET", "/api/modules/" + id + "/history"},
	} {
		var b any
		switch c.method {
		case "PUT":
			b = saveBody(saved, plates)
		case "PATCH":
			b = map[string]string{"name": "Mine now"}
		}
		if r := e.call(t, other, c.method, c.path, b); r.status != 404 {
			t.Errorf("other %s %s: %d %v", c.method, c.path, r.status, r.body)
		}
	}

	// Publish; then removing the last plate hides it again (rule 64).
	if r := e.call(t, owner, "PUT", "/api/modules/"+id+"/visibility", map[string]string{"visibility": "public"}); r.status != 200 || r.module()["visibility"] != "public" {
		t.Fatalf("publish: %d %v", r.status, r.body)
	} else if r.module()["updatedAt"] != saved["updatedAt"] {
		t.Error("publishing changed updatedAt; an open editor would get a conflict")
	}
	if r := e.call(t, other, "GET", "/api/modules/"+id, nil); r.status != 200 {
		t.Errorf("other can't read the public module: %d", r.status)
	} else if note := r.module()["plates"].([]any)[1].(map[string]any)["note"]; note != nil {
		t.Errorf("note sent to someone else: %v", note)
	}
	r = e.call(t, owner, "PUT", "/api/modules/"+id, saveBody(saved, []map[string]any{}))
	if r.status != 200 || r.body["madeHidden"] != true || r.module()["visibility"] != "hidden" {
		t.Fatalf("empty save of a public module: %d %v", r.status, r.body)
	}
	saved = r.module()

	// Rename, duplicate.
	if r := e.call(t, owner, "PATCH", "/api/modules/"+id, map[string]string{"name": "Big park"}); r.status != 200 || r.module()["name"] != "Big park" {
		t.Fatalf("rename: %d %v", r.status, r.body)
	}
	// Renaming is an edit: an editor still on the old version gets a conflict.
	if r := e.call(t, owner, "PUT", "/api/modules/"+id, saveBody(saved, plates)); r.status != 409 {
		t.Errorf("save after rename elsewhere: %d", r.status)
	}
	r = e.call(t, owner, "POST", "/api/modules/"+id+"/duplicate", nil)
	if r.status != 201 || r.module()["name"] != "Big park (copy)" || r.module()["visibility"] != "hidden" {
		t.Fatalf("duplicate: %d %v", r.status, r.body)
	}
	copyID := r.module()["id"].(string)

	// My modules: search, filter, sort; never notes.
	r = e.call(t, owner, "GET", "/api/modules?sort=name&q=copy", nil)
	if list := r.body["modules"].([]any); len(list) != 1 || list[0].(map[string]any)["id"] != copyID {
		t.Errorf("search: %v", r.body)
	}
	r = e.call(t, owner, "GET", "/api/modules?visibility=public", nil)
	if list := r.body["modules"].([]any); len(list) != 0 {
		t.Errorf("public filter: %v", list)
	}
	if r := e.call(t, other, "GET", "/api/modules", nil); len(r.body["modules"].([]any)) != 0 {
		t.Errorf("other sees owner's modules: %v", r.body)
	}

	// History: newest first; edits logged once per 15 minutes (rule 67).
	r = e.call(t, owner, "GET", "/api/modules/"+id+"/history", nil)
	var actions []string
	for _, x := range r.body["entries"].([]any) {
		actions = append(actions, x.(map[string]any)["action"].(string))
	}
	want := []string{"renamed", "hidden", "published", "edited", "renamed", "created"}
	if len(actions) != len(want) {
		t.Fatalf("history = %v, want %v", actions, want)
	}
	for i := range want {
		if actions[i] != want[i] {
			t.Fatalf("history = %v, want %v", actions, want)
		}
	}

	// Hidden by an admin: a locked stub in the list; the owner can't change it but can delete it (rule 46).
	if _, err := e.pool.Exec(t.Context(), `UPDATE modules SET visibility = 'admin-hidden' WHERE id = $1`, copyID); err != nil {
		t.Fatal(err)
	}
	r = e.call(t, owner, "GET", "/api/modules?visibility=admin-hidden", nil)
	if list := r.body["modules"].([]any); len(list) != 1 || list[0].(map[string]any)["plates"] != nil {
		t.Errorf("locked stub: %v", list)
	}
	if r := e.call(t, owner, "PUT", "/api/modules/"+copyID+"/visibility", map[string]string{"visibility": "hidden"}); r.status != 403 {
		t.Errorf("owner changes admin-hidden: %d", r.status)
	}
	if r := e.call(t, owner, "DELETE", "/api/modules/"+copyID, nil); r.status != 204 {
		t.Errorf("delete admin-hidden: %d %v", r.status, r.body)
	}
	if r := e.call(t, owner, "DELETE", "/api/modules/"+id, nil); r.status != 204 {
		t.Errorf("delete: %d", r.status)
	}
	if r := e.call(t, owner, "GET", "/api/modules/"+id, nil); r.status != 404 {
		t.Errorf("deleted module still there: %d", r.status)
	}
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'deleted'`); n != 2 {
		t.Errorf("deleted entries: %d", n)
	}
}
