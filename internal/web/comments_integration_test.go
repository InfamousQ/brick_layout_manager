package web

import (
	"net/http"
	"testing"
	"time"
)

// Comments and layout notes (rules 95–103).

func (r result) comment() map[string]any {
	c, _ := r.body["comment"].(map[string]any)
	return c
}

func (r result) comments() []any {
	list, _ := r.body["comments"].([]any)
	return list
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func replies(c any) []any {
	list, _ := asMap(c)["replies"].([]any)
	return list
}

func (e *env) signUp(t *testing.T, email, name string) (*http.Client, string) {
	t.Helper()
	c := e.browser()
	r := e.call(t, c, "POST", "/api/auth/sign-up", signUpBody(email, name))
	if r.status != 201 {
		t.Fatalf("sign-up %s: %d %v", email, r.status, r.body)
	}
	return c, r.user()["id"].(string)
}

func (e *env) post(t *testing.T, c *http.Client, path, text string) string {
	t.Helper()
	r := e.call(t, c, "POST", path, map[string]string{"text": text})
	if r.status != 201 {
		t.Fatalf("POST %s: %d %v", path, r.status, r.body)
	}
	return r.comment()["id"].(string)
}

func TestComments(t *testing.T) {
	e := newEnv(t, false)
	admin, _ := e.signUp(t, "admin@example.com", "Admin") // the first account is admin (rule 28)
	owner, _ := e.signUp(t, "owner@example.com", "Owner")
	anna, annaID := e.signUp(t, "anna@example.com", "Anna")
	ben, benID := e.signUp(t, "ben@example.com", "Ben")
	visitor := e.browser()

	mod := e.newModule(t, owner, "Corner shop", "public")
	path := "/api/modules/" + mod + "/comments"

	// Comments start on (rule 96), the list is empty and visitors may read it.
	if m := e.call(t, visitor, "GET", "/api/modules/"+mod, nil).module(); m["commentsOn"] != true {
		t.Fatalf("new module commentsOn = %v", m["commentsOn"])
	}
	r := e.call(t, visitor, "GET", path, nil)
	if r.status != 200 || r.body["commentsOn"] != true || len(r.comments()) != 0 {
		t.Fatalf("empty list: %d %v", r.status, r.body)
	}
	// A visitor can't write (US-8.2).
	if r := e.call(t, visitor, "POST", path, map[string]string{"text": "Hi"}); r.status != 401 {
		t.Errorf("visitor posts: %d", r.status)
	}
	// Plain text up to 2,000 characters, not empty (rule 95).
	if r := e.call(t, anna, "POST", path, map[string]string{"text": "  \n "}); r.status != 400 || r.fieldError("text") != "comment_empty" {
		t.Errorf("empty comment: %d %v", r.status, r.body)
	}
	long := make([]byte, 2001)
	for i := range long {
		long[i] = 'x'
	}
	if r := e.call(t, anna, "POST", path, map[string]string{"text": string(long)}); r.status != 400 || r.fieldError("text") != "too_long" {
		t.Errorf("long comment: %d %v", r.status, r.body)
	}

	// A tree: a comment, a reply, a reply to the reply (rule 95).
	c1 := e.post(t, anna, path, "  Nice <b>shop</b>!\r\nLine two  ")
	c2 := e.post(t, ben, "/api/comments/"+c1+"/replies", "Thanks")
	c3 := e.post(t, anna, "/api/comments/"+c2+"/replies", "You're welcome")
	c4 := e.post(t, owner, path, "Owner here")
	r = e.call(t, visitor, "GET", path, nil)
	list := r.comments()
	if r.body["count"] != float64(4) || len(list) != 2 || asMap(list[0])["id"] != c1 || asMap(list[1])["id"] != c4 {
		t.Fatalf("tree roots: %v", r.body)
	}
	first := asMap(list[0])
	if first["text"] != "Nice <b>shop</b>!\nLine two" || asMap(first["author"])["displayName"] != "Anna" || first["edited"] != nil {
		t.Errorf("first comment = %v", first)
	}
	if rs := replies(first); len(rs) != 1 || asMap(rs[0])["id"] != c2 || len(replies(rs[0])) != 1 || asMap(replies(rs[0])[0])["id"] != c3 {
		t.Errorf("replies = %v", first["replies"])
	}

	// The author edits (marked edited); nobody else can (rule 95).
	if r := e.call(t, ben, "PATCH", "/api/comments/"+c1, map[string]string{"text": "Hacked"}); r.status != 403 {
		t.Errorf("someone else edits: %d", r.status)
	}
	r = e.call(t, anna, "PATCH", "/api/comments/"+c1, map[string]string{"text": "Nice shop!"})
	if r.status != 200 || r.comment()["text"] != "Nice shop!" || r.comment()["edited"] == nil {
		t.Errorf("edit: %d %v", r.status, r.body)
	}

	// Comments off: hidden, not deleted; no new ones (rule 96).
	if r := e.call(t, anna, "PUT", "/api/modules/"+mod+"/comments-on", map[string]bool{"on": false}); r.status != 404 {
		t.Errorf("someone else turns comments off: %d", r.status)
	}
	before := e.call(t, owner, "GET", "/api/modules/"+mod, nil).module()
	r = e.call(t, owner, "PUT", "/api/modules/"+mod+"/comments-on", map[string]bool{"on": false})
	if r.status != 200 || r.module()["commentsOn"] != false || r.module()["updatedAt"] != before["updatedAt"] {
		t.Fatalf("comments off: %d %v", r.status, r.body)
	}
	if r := e.call(t, visitor, "GET", path, nil); r.body["commentsOn"] != false || len(r.comments()) != 0 {
		t.Errorf("list while off: %v", r.body)
	}
	if r := e.call(t, anna, "POST", path, map[string]string{"text": "More"}); r.status != 403 || r.errorCode() != "comments_off" {
		t.Errorf("post while off: %d %v", r.status, r.body)
	}
	if r := e.call(t, ben, "POST", "/api/comments/"+c1+"/replies", map[string]string{"text": "More"}); r.status != 403 || r.errorCode() != "comments_off" {
		t.Errorf("reply while off: %d %v", r.status, r.body)
	}
	e.call(t, owner, "PUT", "/api/modules/"+mod+"/comments-on", map[string]bool{"on": true})
	if r := e.call(t, visitor, "GET", path, nil); r.body["count"] != float64(4) {
		t.Errorf("back on: %v", r.body)
	}

	// A blocked member's comments, and the replies under them, are shown only
	// to admins while they're blocked (rule 97).
	patchUser := func(id, status string) {
		if r := e.call(t, admin, "PATCH", "/api/admin/users/"+id, map[string]any{"status": status}); r.status != 200 {
			t.Fatalf("%s %s: %d %v", status, id, r.status, r.body)
		}
	}
	patchUser(annaID, "blocked")
	if r := e.call(t, visitor, "GET", path, nil); r.body["count"] != float64(1) || asMap(r.comments()[0])["id"] != c4 {
		t.Errorf("visitor while Anna is blocked: %v", r.body)
	}
	if r := e.call(t, ben, "POST", "/api/comments/"+c2+"/replies", map[string]string{"text": "x"}); r.status != 404 {
		t.Errorf("reply under a hidden comment: %d", r.status)
	}
	if r := e.call(t, admin, "GET", path, nil); r.body["count"] != float64(4) {
		t.Errorf("admin while Anna is blocked: %v", r.body)
	}
	patchUser(annaID, "active")
	anna = e.browser() // blocking ended Anna's sessions
	e.call(t, anna, "POST", "/api/auth/sign-in", signIn("anna@example.com", "a long password"))

	// Who may delete: the author, the item's owner, admins – not others (rule 96).
	if r := e.call(t, anna, "DELETE", "/api/comments/"+c4, nil); r.status != 403 {
		t.Errorf("someone else deletes: %d", r.status)
	}
	// The owner deletes Anna's comment: its replies go with it, and it's logged.
	r = e.call(t, owner, "DELETE", "/api/comments/"+c1, nil)
	if r.status != 200 || r.body["deleted"] != float64(3) || r.body["replies"] != float64(2) {
		t.Fatalf("owner deletes: %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM comments`); n != 1 {
		t.Errorf("comments left = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'comment-deleted' AND module_id = $1 AND subject_user_id = $2`, mod, annaID); n != 1 {
		t.Errorf("owner's deletion logged %d times", n)
	}
	// The author deletes their own: not logged.
	own := e.post(t, ben, path, "Mine")
	if r := e.call(t, ben, "DELETE", "/api/comments/"+own, nil); r.status != 200 {
		t.Errorf("author deletes: %d", r.status)
	}
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'comment-deleted' AND subject_user_id = $1`, benID); n != 0 {
		t.Errorf("author's own deletion logged")
	}
	// An admin deletes any.
	if r := e.call(t, admin, "DELETE", "/api/comments/"+c4, nil); r.status != 200 {
		t.Errorf("admin deletes: %d", r.status)
	}
	if r := e.call(t, admin, "DELETE", "/api/comments/"+c4, nil); r.status != 404 || r.errorCode() != "comment_not_found" {
		t.Errorf("delete again: %d %v", r.status, r.body)
	}

	// Comments follow their item: a hidden module's comments are "not found"
	// for others (rule 97), and deleting the module deletes them.
	e.post(t, anna, path, "Still here")
	e.call(t, owner, "PUT", "/api/modules/"+mod+"/visibility", map[string]string{"visibility": "hidden"})
	if r := e.call(t, anna, "GET", path, nil); r.status != 404 || r.errorCode() != "module_not_found" {
		t.Errorf("hidden module's comments: %d %v", r.status, r.body)
	}
	if r := e.call(t, anna, "POST", path, map[string]string{"text": "x"}); r.status != 404 {
		t.Errorf("post on a hidden module: %d", r.status)
	}
	// Layouts have comments too.
	l := e.newLayout(t, owner, "Town", 64, 32)
	e.call(t, owner, "PUT", "/api/layouts/"+l["id"].(string)+"/visibility", map[string]string{"visibility": "public"})
	e.post(t, ben, "/api/layouts/"+l["id"].(string)+"/comments", "Great town")
	if r := e.call(t, visitor, "GET", "/api/layouts/"+l["id"].(string)+"/comments", nil); r.body["count"] != float64(1) {
		t.Errorf("layout comments: %v", r.body)
	}
	if r := e.call(t, owner, "DELETE", "/api/modules/"+mod, nil); r.status != 204 {
		t.Fatalf("delete module: %d", r.status)
	}
	if n := e.count(t, `SELECT count(*) FROM comments WHERE module_id IS NOT NULL`); n != 0 {
		t.Errorf("comments outlived their module: %d", n)
	}
}

func TestLayoutNotes(t *testing.T) {
	e := newEnv(t, false)
	e.signUp(t, "admin@example.com", "Admin")
	owner, _ := e.signUp(t, "owner@example.com", "Owner")
	builder, _ := e.signUp(t, "builder@example.com", "Builder")
	other, _ := e.signUp(t, "other@example.com", "Other")
	visitor := e.browser()

	road := e.newModule(t, builder, "Road", "public")
	l := e.newLayout(t, owner, "Club layout", 96, 32)
	lid := l["id"].(string)
	// Items saved without an ID get one, kept from save to save (tech/03).
	r := e.call(t, owner, "PUT", "/api/layouts/"+lid, layoutSave(l, item("module", road, 1, 1, 0), item("module", road, 17, 1, 0)))
	if r.status != 200 {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	l = r.layout()
	items := l["items"].([]any)
	first, second := asMap(items[0]), asMap(items[1])
	itemID := first["id"].(string)
	if itemID == "" || itemID == second["id"] || first["notes"] != float64(0) {
		t.Fatalf("item IDs = %v", items)
	}
	bad := item("module", road, 1, 1, 0)
	bad["id"] = "has space"
	if r := e.call(t, owner, "PUT", "/api/layouts/"+lid, layoutSave(l, bad)); r.status != 400 || r.fieldError("items") != "item_invalid" {
		t.Errorf("bad item ID: %d %v", r.status, r.body)
	}

	// Only the layout's owner adds notes, on an item of the saved layout (rule 98).
	notes := "/api/layouts/" + lid + "/notes"
	if r := e.call(t, owner, "POST", notes, map[string]string{"itemId": "i_nope", "text": "?"}); r.status != 404 || r.errorCode() != "item_not_found" {
		t.Errorf("note on a missing item: %d %v", r.status, r.body)
	}
	r = e.call(t, owner, "POST", notes, map[string]string{"itemId": itemID, "text": "Can this road be 48 studs long?"})
	if r.status != 201 {
		t.Fatalf("add note: %d %v", r.status, r.body)
	}
	note := r.comment()["id"].(string)

	// Hidden layout: the builder can't see it, but sees the note about their
	// module – with the layout's name and owner, not its contents (rule 99).
	if r := e.call(t, builder, "GET", notes, nil); r.status != 404 {
		t.Errorf("builder reads a hidden layout's notes: %d", r.status)
	}
	r = e.call(t, builder, "GET", "/api/modules/"+road+"/layout-notes", nil)
	groups, _ := r.body["layouts"].([]any)
	if r.status != 200 || len(groups) != 1 {
		t.Fatalf("notes about the module: %d %v", r.status, r.body)
	}
	g := asMap(groups[0])
	if asMap(g["layout"])["name"] != "Club layout" || asMap(g["layout"])["canOpen"] != false || g["itemId"] != itemID || g["removed"] != false {
		t.Errorf("group = %v", g)
	}
	if r := e.call(t, other, "GET", "/api/modules/"+road+"/layout-notes", nil); r.status != 404 {
		t.Errorf("someone else reads notes about the module: %d", r.status)
	}
	// … and can reply there, though the layout is hidden from them.
	reply := e.post(t, builder, "/api/comments/"+note+"/replies", "Yes, I'll build a longer one.")
	if r := e.call(t, other, "POST", "/api/comments/"+note+"/replies", map[string]string{"text": "x"}); r.status != 404 {
		t.Errorf("reply on a hidden layout's note: %d", r.status)
	}

	// Public layout: anyone reads the notes; any member replies; only the
	// item with the note is marked (rule 98).
	e.call(t, owner, "PUT", "/api/layouts/"+lid+"/visibility", map[string]string{"visibility": "public"})
	r = e.call(t, visitor, "GET", notes, nil)
	list, _ := r.body["items"].([]any)
	if r.status != 200 || len(list) != 1 || asMap(list[0])["itemId"] != itemID || asMap(list[0])["count"] != float64(2) || asMap(list[0])["name"] != "Road" {
		t.Fatalf("visitor's notes: %d %v", r.status, r.body)
	}
	r = e.call(t, visitor, "GET", "/api/layouts/"+lid, nil)
	if items := r.layout()["items"].([]any); asMap(items[0])["notes"] != float64(1) || asMap(items[1])["notes"] != float64(0) {
		t.Errorf("note counts = %v", items)
	}
	e.post(t, other, "/api/comments/"+reply+"/replies", "Me too")
	if r := e.call(t, other, "POST", notes, map[string]string{"itemId": itemID, "text": "x"}); r.status != 403 || r.errorCode() != "layout_owner_only" {
		t.Errorf("someone else adds a note: %d %v", r.status, r.body)
	}
	// Turning comments off doesn't touch layout notes (rule 98).
	e.call(t, owner, "PUT", "/api/layouts/"+lid+"/comments-on", map[string]bool{"on": false})
	if r := e.call(t, visitor, "GET", notes, nil); len(r.body["items"].([]any)) != 1 {
		t.Errorf("notes with comments off: %v", r.body)
	}

	// The note stays with its item when it's moved, even behind another (rule 100).
	moved := asMap(items[0])
	moved["x"] = float64(40)
	delete(moved, "notes") // the editor sends only what it saves
	delete(second, "notes")
	r = e.call(t, owner, "PUT", "/api/layouts/"+lid, layoutSave(l, second, moved))
	if r.status != 200 {
		t.Fatalf("move: %d %v", r.status, r.body)
	}
	l = r.layout()
	if items := l["items"].([]any); asMap(items[1])["id"] != itemID || asMap(items[1])["notes"] != float64(1) {
		t.Errorf("after moving = %v", items)
	}
	// Removing the item keeps its notes, marked removed (rule 100).
	r = e.call(t, owner, "PUT", "/api/layouts/"+lid, layoutSave(l, second))
	if r.status != 200 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}
	l = r.layout()
	if r := e.call(t, visitor, "GET", notes, nil); asMap(r.body["items"].([]any)[0])["removed"] != true {
		t.Errorf("removed item's notes = %v", r.body)
	}
	if r := e.call(t, owner, "POST", notes, map[string]string{"itemId": itemID, "text": "x"}); r.status != 404 {
		t.Errorf("note on a removed item: %d", r.status)
	}

	// The builder deletes the note about their module, with its replies (rule 100).
	if r := e.call(t, other, "DELETE", "/api/comments/"+note, nil); r.status != 403 {
		t.Errorf("someone else deletes the note: %d", r.status)
	}
	r = e.call(t, builder, "DELETE", "/api/comments/"+note, nil)
	if r.status != 200 || r.body["deleted"] != float64(3) {
		t.Fatalf("builder deletes: %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'note-deleted' AND layout_id = $1`, lid); n != 1 {
		t.Errorf("note deletion logged %d times", n)
	}

	// Notes on an item a viewer sees as "Not available" are shown only to the
	// layout's owner and the item's owner (rule 98).
	secondID := asMap(l["items"].([]any)[0])["id"].(string)
	e.call(t, owner, "POST", notes, map[string]string{"itemId": secondID, "text": "Hidden later"})
	e.call(t, builder, "PUT", "/api/modules/"+road+"/visibility", map[string]string{"visibility": "hidden"})
	if r := e.call(t, visitor, "GET", notes, nil); len(r.body["items"].([]any)) != 0 {
		t.Errorf("visitor sees notes on a placeholder: %v", r.body)
	}
	if r := e.call(t, visitor, "GET", "/api/layouts/"+lid, nil); asMap(r.layout()["items"].([]any)[0])["notes"] != float64(0) {
		t.Errorf("visitor sees a note count on a placeholder: %v", r.layout()["items"])
	}
	if r := e.call(t, owner, "GET", notes, nil); len(r.body["items"].([]any)) != 1 {
		t.Errorf("owner's notes on a placeholder: %v", r.body)
	}
	if r := e.call(t, builder, "GET", notes, nil); len(r.body["items"].([]any)) != 1 {
		t.Errorf("item owner's notes on a placeholder: %v", r.body)
	}

	// Deleting the layout deletes its notes.
	e.call(t, owner, "DELETE", "/api/layouts/"+lid, nil)
	if n := e.count(t, `SELECT count(*) FROM comments`); n != 0 {
		t.Errorf("notes outlived their layout: %d", n)
	}
}

func TestDiscussionsAndOrder(t *testing.T) {
	e := newEnv(t, false)
	e.signUp(t, "admin@example.com", "Admin")
	owner, _ := e.signUp(t, "owner@example.com", "Owner")
	anna, _ := e.signUp(t, "anna@example.com", "Anna")

	// The comment order setting (rule 103): oldest first by default.
	if r := e.call(t, anna, "GET", "/api/me", nil); r.user()["commentOrder"] != "oldest" {
		t.Errorf("default order = %v", r.user()["commentOrder"])
	}
	if r := e.call(t, anna, "PATCH", "/api/me", map[string]string{"commentOrder": "latest"}); r.status != 200 || r.user()["commentOrder"] != "latest" {
		t.Errorf("set order: %d %v", r.status, r.body)
	}
	if r := e.call(t, anna, "PATCH", "/api/me", map[string]string{"commentOrder": "random"}); r.status != 400 || r.fieldError("commentOrder") != "comment_order_invalid" {
		t.Errorf("bad order: %d %v", r.status, r.body)
	}

	shop := e.newModule(t, owner, "Shop", "public")
	park := e.newModule(t, owner, "Park", "public")
	c1 := e.post(t, owner, "/api/modules/"+shop+"/comments", "Ask me anything")
	e.post(t, anna, "/api/comments/"+c1+"/replies", "Reply on shop")
	time.Sleep(5 * time.Millisecond)
	e.post(t, anna, "/api/modules/"+park+"/comments", "Comment on park")

	// Only the member sees their own discussions, newest first (rule 102).
	r := e.call(t, anna, "GET", "/api/me/discussions", nil)
	entries, _ := r.body["entries"].([]any)
	if r.status != 200 || len(entries) != 2 {
		t.Fatalf("discussions: %d %v", r.status, r.body)
	}
	park1, shop1 := asMap(entries[0]), asMap(entries[1])
	if park1["kind"] != "comment" || asMap(park1["on"])["name"] != "Park" || park1["visible"] != true {
		t.Errorf("park entry = %v", park1)
	}
	if shop1["kind"] != "reply" || shop1["replyTo"] != "Owner" || asMap(shop1["on"])["id"] != shop {
		t.Errorf("shop entry = %v", shop1)
	}
	if r := e.browser(); e.call(t, r, "GET", "/api/me/discussions", nil).status != 401 {
		t.Errorf("visitor's discussions")
	}

	// Not visible in place: comments off (named), the item hidden (not named).
	e.call(t, owner, "PUT", "/api/modules/"+shop+"/comments-on", map[string]bool{"on": false})
	e.call(t, owner, "PUT", "/api/modules/"+park+"/visibility", map[string]string{"visibility": "hidden"})
	entries = e.call(t, anna, "GET", "/api/me/discussions", nil).body["entries"].([]any)
	park1, shop1 = asMap(entries[0]), asMap(entries[1])
	if park1["visible"] != false || park1["reason"] != "not_available" || park1["on"] != nil {
		t.Errorf("hidden item's entry = %v", park1)
	}
	if shop1["visible"] != false || shop1["reason"] != "comments_off" || asMap(shop1["on"])["name"] != "Shop" {
		t.Errorf("comments-off entry = %v", shop1)
	}
	// The author can still edit and delete from the list (rule 102).
	if r := e.call(t, anna, "PATCH", "/api/comments/"+park1["id"].(string), map[string]string{"text": "Edited"}); r.status != 200 {
		t.Errorf("edit a hidden entry: %d", r.status)
	}
	if r := e.call(t, anna, "DELETE", "/api/comments/"+park1["id"].(string), nil); r.status != 200 {
		t.Errorf("delete a hidden entry: %d", r.status)
	}
}

func TestCommentRateLimit(t *testing.T) {
	e := newEnv(t, false, withLimits(RateLimits{CommentPerMember: []Limit{{2, time.Minute}}}))
	owner, _ := e.signUp(t, "owner@example.com", "Owner")
	mod := e.newModule(t, owner, "Shop", "public")
	path := "/api/modules/" + mod + "/comments"
	c := e.post(t, owner, path, "One")
	if r := e.call(t, owner, "PATCH", "/api/comments/"+c, map[string]string{"text": "Two"}); r.status != 200 {
		t.Fatalf("edit: %d", r.status)
	}
	r := e.call(t, owner, "POST", path, map[string]string{"text": "Three"})
	if r.status != 429 || r.resp.Header.Get("Retry-After") == "" {
		t.Errorf("third post: %d %v", r.status, r.body)
	}
	// A refused one isn't counted: still refused, not more so.
	if n := e.count(t, `SELECT coalesce(max(hits), 0) FROM rate_limits WHERE key LIKE 'comment/%'`); n != 2 {
		t.Errorf("hits = %d", n)
	}
}
