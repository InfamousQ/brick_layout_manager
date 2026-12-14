package web

import (
	"errors"
	"net/http"
	"sort"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// Comments and layout notes (tech/03, "Comments and layout notes"; rules
// 95–103). Comments are on a module or layout; a layout note is on one item
// placed in a layout. Both are trees of replies. Reading follows what the
// reader may see (rule 49); a blocked member's comments – and the replies
// under them – are left out for everyone but admins (rule 97).
//
// Rule 55 (a confirmed email before writing) waits for email confirmation,
// which isn't in the proof of concept yet, as for creating modules.

// --- Who may see what ------------------------------------------------------------

func canSee(v domain.Viewer, t db.Thing) bool {
	return t.ID != "" && domain.CanView(v, t.OwnerID, t.OwnerStatus, t.Visibility)
}

// noteItemShown: notes on an item the viewer sees only as "Not available"
// are shown only to the layout's owner and the item's owner (rule 98), and
// to admins.
func noteItemShown(v domain.Viewer, c db.Comment) bool {
	if canSee(v, c.About) || v.IsAdmin {
		return true
	}
	return v.UserID != "" && (v.UserID == c.On.OwnerID || (c.About.ID != "" && v.UserID == c.About.OwnerID))
}

// isAboutOwner: the viewer owns the module or layout a layout note is about.
func isAboutOwner(v domain.Viewer, c db.Comment) bool {
	return c.IsNote() && c.About.ID != "" && v.UserID != "" && v.UserID == c.About.OwnerID
}

// readableInPlace: the viewer may read (and reply to) this comment or note
// where it is, apart from hidden authors above it. The owner of the placed
// module or layout reads a layout's notes about it even without seeing the
// layout (rule 99).
func readableInPlace(v domain.Viewer, c db.Comment) (ok bool, reason string) {
	if c.IsNote() {
		if isAboutOwner(v, c) || (canSee(v, c.On) && noteItemShown(v, c)) {
			return true, ""
		}
		return false, "not_available"
	}
	if !canSee(v, c.On) {
		return false, "not_available"
	}
	if !c.On.CommentsOn {
		return false, "comments_off"
	}
	return true, ""
}

// --- JSON ----------------------------------------------------------------------------

type commentNode struct {
	c       db.Comment
	replies []*commentNode
}

// commentTree arranges comments (oldest first) into trees, leaving out those
// hidden from v together with every reply under them (rules 96, 97).
func commentTree(list []db.Comment, v domain.Viewer) []*commentNode {
	children := map[string][]db.Comment{}
	var roots []db.Comment
	for _, c := range list {
		if c.ParentID == "" {
			roots = append(roots, c)
		} else {
			children[c.ParentID] = append(children[c.ParentID], c)
		}
	}
	var build func([]db.Comment, int) []*commentNode
	build = func(cs []db.Comment, depth int) []*commentNode {
		out := []*commentNode{}
		for _, c := range cs {
			if domain.AuthorHidden(v, c.AuthorStatus) {
				continue
			}
			n := &commentNode{c: c}
			if depth < 1000 { // replies can't loop; this only guards the walk
				n.replies = build(children[c.ID], depth+1)
			}
			out = append(out, n)
		}
		return out
	}
	return build(roots, 0)
}

func countNodes(nodes []*commentNode) int {
	n := len(nodes)
	for _, c := range nodes {
		n += countNodes(c.replies)
	}
	return n
}

func commentJSON(c db.Comment) map[string]any {
	var edited any
	if c.EditedAt != nil {
		edited = c.EditedAt.UTC()
	}
	return map[string]any{
		"id": c.ID, "parent": nullIfEmpty(c.ParentID),
		"author":  map[string]string{"id": c.AuthorID, "displayName": c.AuthorName},
		"text":    c.Text,
		"created": c.CreatedAt.UTC(),
		"edited":  edited,
	}
}

func treeJSON(nodes []*commentNode) []any {
	out := make([]any, 0, len(nodes))
	for _, n := range nodes {
		j := commentJSON(n.c)
		j["replies"] = treeJSON(n.replies)
		out = append(out, j)
	}
	return out
}

func ownerJSON(t db.Thing) map[string]string {
	return map[string]string{"id": t.OwnerID, "displayName": t.OwnerName}
}

// --- Errors --------------------------------------------------------------------------

func writeThingNotFound(w http.ResponseWriter, kind string) {
	if kind == "layout" {
		writeErrorCode(w, http.StatusNotFound, "not_found", "layout_not_found", "Layout not found.", nil)
		return
	}
	writeErrorCode(w, http.StatusNotFound, "not_found", "module_not_found", "Module not found.", nil)
}

func writeCommentNotFound(w http.ResponseWriter) {
	writeErrorCode(w, http.StatusNotFound, "not_found", "comment_not_found", "Comment not found.", nil)
}

func writeCommentsOff(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "comments_off", "Comments are turned off.")
}

// visibleThing loads the module or layout named in the path ("module" or
// "layout") and answers "not found" when v may not see it (rule 49).
func (a *api) visibleThing(w http.ResponseWriter, r *http.Request, kind string) (db.Thing, bool) {
	t, err := a.store.ThingFor(r.Context(), kind, chi.URLParam(r, "id"))
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return t, false
	}
	if errors.Is(err, db.ErrNotFound) || !canSee(viewer(r), t) {
		writeThingNotFound(w, kind)
		return t, false
	}
	return t, true
}

// commentText reads {"text": …}, normalised and checked (rule 95).
func commentText(w http.ResponseWriter, r *http.Request, dst any, text *string) bool {
	if !decodeJSON(w, r, dst) {
		return false
	}
	*text = domain.NormalizeText(*text)
	if errs := domain.ValidateComment(*text); len(errs) > 0 {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", errs)
		return false
	}
	return true
}

// --- Comments on a module or layout ---------------------------------------------------

func (a *api) moduleComments(w http.ResponseWriter, r *http.Request) { a.listComments(w, r, "module") }
func (a *api) layoutComments(w http.ResponseWriter, r *http.Request) { a.listComments(w, r, "layout") }

func (a *api) listComments(w http.ResponseWriter, r *http.Request, kind string) {
	t, ok := a.visibleThing(w, r, kind)
	if !ok {
		return
	}
	if !t.CommentsOn {
		writeJSON(w, http.StatusOK, map[string]any{"commentsOn": false, "count": 0, "comments": []any{}})
		return
	}
	list, err := a.store.ItemComments(r.Context(), kind, t.ID)
	if err != nil {
		a.serverError(w, err)
		return
	}
	tree := commentTree(list, viewer(r))
	writeJSON(w, http.StatusOK, map[string]any{"commentsOn": true, "count": countNodes(tree), "comments": treeJSON(tree)})
}

func (a *api) postModuleComment(w http.ResponseWriter, r *http.Request) {
	a.postComment(w, r, "module")
}
func (a *api) postLayoutComment(w http.ResponseWriter, r *http.Request) {
	a.postComment(w, r, "layout")
}

func (a *api) postComment(w http.ResponseWriter, r *http.Request, kind string) {
	t, ok := a.visibleThing(w, r, kind)
	if !ok {
		return
	}
	if !t.CommentsOn {
		writeCommentsOff(w)
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if !commentText(w, r, &in, &in.Text) {
		return
	}
	n := db.NewComment{Text: in.Text}
	if kind == "layout" {
		n.LayoutID = t.ID
	} else {
		n.ModuleID = t.ID
	}
	a.addComment(w, r, n)
}

// addComment counts the post against the member's limit (rule 97) and stores it.
func (a *api) addComment(w http.ResponseWriter, r *http.Request, n db.NewComment) {
	u := currentUser(r)
	if _, err := a.limiter.commentAttempt(r.Context(), u.ID); a.limitFailed(w, err) {
		return
	}
	n.ID, n.AuthorID = auth.NewID("c"), u.ID
	c, err := a.store.AddComment(r.Context(), n)
	if err != nil {
		a.serverError(w, err)
		return
	}
	j := commentJSON(c)
	j["replies"] = []any{}
	writeJSON(w, http.StatusCreated, map[string]any{"comment": j})
}

// reply answers a comment, a layout note or a reply to either (rules 95, 98, 99).
func (a *api) reply(w http.ResponseWriter, r *http.Request) {
	v := viewer(r)
	t, err := a.store.Comment(r.Context(), chi.URLParam(r, "id"))
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	if errors.Is(err, db.ErrNotFound) || (t.HiddenAbove && !v.IsAdmin) {
		writeCommentNotFound(w)
		return
	}
	if ok, reason := readableInPlace(v, t.Comment); !ok {
		if reason == "comments_off" {
			writeCommentsOff(w)
		} else {
			writeCommentNotFound(w)
		}
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if !commentText(w, r, &in, &in.Text) {
		return
	}
	a.addComment(w, r, db.NewComment{
		Text: in.Text, ParentID: t.ID,
		ModuleID: t.ModuleID, LayoutID: t.LayoutID,
		ItemID: t.ItemID, AboutKind: t.AboutKind, AboutID: t.AboutID, AboutName: t.AboutName,
	})
}

// editComment changes the author's own text (rule 95); it's marked edited.
func (a *api) editComment(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var in struct {
		Text string `json:"text"`
	}
	if !commentText(w, r, &in, &in.Text) {
		return
	}
	t, err := a.store.Comment(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, db.ErrNotFound) {
		writeCommentNotFound(w)
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	if t.AuthorID != u.ID {
		writeError(w, http.StatusForbidden, "not_allowed", "Only the author can edit a comment.")
		return
	}
	if _, err := a.limiter.commentAttempt(r.Context(), u.ID); a.limitFailed(w, err) {
		return
	}
	c, err := a.store.EditComment(r.Context(), t.ID, u.ID, in.Text)
	if errors.Is(err, db.ErrNotFound) {
		writeCommentNotFound(w)
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comment": commentJSON(c)})
}

// deleteComment deletes a comment or note with every reply under it (rule
// 96). Deletions by anyone but the author are logged.
func (a *api) deleteComment(w http.ResponseWriter, r *http.Request) {
	v := viewer(r)
	t, err := a.store.Comment(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, db.ErrNotFound) {
		writeCommentNotFound(w)
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	roles := domain.CommentRoles{
		Author:     t.AuthorID == v.UserID,
		ItemOwner:  t.On.OwnerID == v.UserID,
		AboutOwner: isAboutOwner(v, t.Comment),
	}
	if !domain.CanDeleteComment(v, roles) {
		writeError(w, http.StatusForbidden, "not_allowed", "You can't delete this comment.")
		return
	}
	replies, err := a.store.DeleteComment(r.Context(), v.UserID, t.Comment, !roles.Author)
	if errors.Is(err, db.ErrNotFound) {
		writeCommentNotFound(w)
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": replies + 1, "replies": replies})
}

// --- Turning comments on and off (rule 96) ----------------------------------------------

func commentsOnInput(w http.ResponseWriter, r *http.Request) (bool, bool) {
	var in struct {
		On *bool `json:"on"`
	}
	if !decodeJSON(w, r, &in) {
		return false, false
	}
	if in.On == nil {
		writeFieldErrors(w, http.StatusBadRequest, "invalid_input", domain.Field("on", domain.ErrCommentsOn))
		return false, false
	}
	return *in.On, true
}

func (a *api) setModuleCommentsOn(w http.ResponseWriter, r *http.Request) {
	on, ok := commentsOnInput(w, r)
	if !ok {
		return
	}
	m, err := a.store.SetModuleCommentsOn(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), on)
	if a.moduleChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"module": moduleJSON(m, true, viewer(r))})
}

func (a *api) setLayoutCommentsOn(w http.ResponseWriter, r *http.Request) {
	on, ok := commentsOnInput(w, r)
	if !ok {
		return
	}
	l, err := a.store.SetLayoutCommentsOn(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), on)
	if a.layoutChangeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"layout": layoutJSON(l, viewer(r))})
}

// --- Layout notes (rules 98–100) ---------------------------------------------------------

// layoutNotes lists a layout's notes by item: items still in the layout
// first, then removed ones (rule 100). Notes on an item the viewer sees as
// "Not available" are left out unless they own the layout or the item.
func (a *api) layoutNotes(w http.ResponseWriter, r *http.Request) {
	t, ok := a.visibleThing(w, r, "layout")
	if !ok {
		return
	}
	list, err := a.store.LayoutNotes(r.Context(), t.ID)
	if err != nil {
		a.serverError(w, err)
		return
	}
	v := viewer(r)
	var shown []db.Comment
	for _, c := range list {
		if noteItemShown(v, c) {
			shown = append(shown, c)
		}
	}
	type group struct {
		first db.Comment
		notes []db.Comment
	}
	var order []string
	groups := map[string]*group{}
	for _, c := range shown {
		g, ok := groups[c.ItemID]
		if !ok {
			g = &group{first: c}
			groups[c.ItemID] = g
			order = append(order, c.ItemID)
		}
		g.notes = append(g.notes, c)
	}
	out := []any{}
	for _, removed := range []bool{false, true} {
		for _, id := range order {
			g := groups[id]
			if g.first.Removed != removed {
				continue
			}
			tree := commentTree(g.notes, v)
			if len(tree) == 0 {
				continue
			}
			out = append(out, noteGroupJSON(v, g.first, tree))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// noteGroupJSON is one placed item with its notes: what it places, its name
// and owner when the viewer may see it, and whether it was removed.
func noteGroupJSON(v domain.Viewer, c db.Comment, tree []*commentNode) map[string]any {
	name := c.AboutName
	if c.About.ID != "" {
		name = c.About.Name
	}
	g := map[string]any{
		"itemId": c.ItemID, "kind": c.AboutKind, "ref": c.AboutID, "name": name,
		"available": canSee(v, c.About), "removed": c.Removed,
		"count": countNodes(tree), "notes": treeJSON(tree),
	}
	if canSee(v, c.About) {
		g["owner"] = ownerJSON(c.About)
	}
	return g
}

// addLayoutNote: the layout's owner writes a note on an item of the saved
// layout (rule 98).
func (a *api) addLayoutNote(w http.ResponseWriter, r *http.Request) {
	t, ok := a.visibleThing(w, r, "layout")
	if !ok {
		return
	}
	u := currentUser(r)
	if t.OwnerID != u.ID {
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "layout_owner_only", "Only the layout's owner can add notes.", nil)
		return
	}
	if t.Visibility == "admin-hidden" {
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "layout_admin_hidden", "This layout is hidden by an admin and can't be changed.", nil)
		return
	}
	var in struct {
		ItemID string `json:"itemId"`
		Text   string `json:"text"`
	}
	if !commentText(w, r, &in, &in.Text) {
		return
	}
	item, err := a.store.LayoutItemByID(r.Context(), t.ID, in.ItemID)
	if errors.Is(err, db.ErrNotFound) {
		writeErrorCode(w, http.StatusNotFound, "not_found", "item_not_found", "The item isn't in the saved layout.", nil)
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	a.addComment(w, r, db.NewComment{
		Text: in.Text, LayoutID: t.ID,
		ItemID: in.ItemID, AboutKind: item.Kind, AboutID: item.Ref, AboutName: item.LastName,
	})
}

func (a *api) moduleNotesAbout(w http.ResponseWriter, r *http.Request) { a.notesAbout(w, r, "module") }
func (a *api) layoutNotesAbout(w http.ResponseWriter, r *http.Request) { a.notesAbout(w, r, "layout") }

// notesAbout is "Notes from layouts" (rule 99): the notes about the owner's
// module or layout from every layout it's placed in – also layouts the owner
// can't see, of which they get only the name and owner – newest first.
func (a *api) notesAbout(w http.ResponseWriter, r *http.Request, kind string) {
	v := viewer(r)
	t, err := a.store.ThingFor(r.Context(), kind, chi.URLParam(r, "id"))
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		a.serverError(w, err)
		return
	}
	if errors.Is(err, db.ErrNotFound) || t.OwnerID != v.UserID {
		writeThingNotFound(w, kind)
		return
	}
	list, err := a.store.NotesAbout(r.Context(), kind, t.ID)
	if err != nil {
		a.serverError(w, err)
		return
	}
	type group struct {
		first  db.Comment
		latest int64
		notes  []db.Comment
	}
	groups := map[string]*group{}
	var keys []string
	for _, c := range list {
		key := c.LayoutID + "/" + c.ItemID
		g, ok := groups[key]
		if !ok {
			g = &group{first: c}
			groups[key] = g
			keys = append(keys, key)
		}
		g.notes = append(g.notes, c)
		g.latest = max(g.latest, c.CreatedAt.UnixNano())
	}
	sort.SliceStable(keys, func(i, j int) bool { return groups[keys[i]].latest > groups[keys[j]].latest })
	out := []any{}
	for _, key := range keys {
		g := groups[key]
		tree := commentTree(g.notes, v)
		if len(tree) == 0 {
			continue
		}
		l := g.first.On
		out = append(out, map[string]any{
			"layout": map[string]any{
				"id": l.ID, "name": l.Name, "owner": ownerJSON(l), "canOpen": canSee(v, l),
			},
			"itemId": g.first.ItemID, "removed": g.first.Removed,
			"count": countNodes(tree), "notes": treeJSON(tree),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"layouts": out})
}

// --- Discussions (rule 102) ---------------------------------------------------------------

const discussionsPageSize = 20

// discussions lists what the member has written, newest first, with what
// each entry is on and whether they can see it in place now. Names of
// things they may no longer see are left out (rule 49).
func (a *api) discussions(w http.ResponseWriter, r *http.Request) {
	v := viewer(r)
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	offset = max(0, min(offset, 100000))
	list, err := a.store.Discussions(r.Context(), v.UserID, discussionsPageSize+1, offset)
	if err != nil {
		a.serverError(w, err)
		return
	}
	var next any
	if len(list) > discussionsPageSize {
		list = list[:discussionsPageSize]
		next = offset + discussionsPageSize
	}
	out := make([]any, 0, len(list))
	for _, d := range list {
		out = append(out, discussionJSON(v, d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out, "nextOffset": next})
}

func discussionJSON(v domain.Viewer, d db.Discussion) map[string]any {
	c := d.Comment
	kind := map[[2]bool]string{{false, false}: "comment", {false, true}: "reply", {true, false}: "note", {true, true}: "note-reply"}[[2]bool{c.IsNote(), c.ParentID != ""}]
	ok, reason := readableInPlace(v, c)
	if ok && d.HiddenAbove && !v.IsAdmin {
		ok, reason = false, "parent_hidden"
	}
	j := commentJSON(c)
	j["kind"] = kind
	j["replies"] = d.Replies
	j["visible"] = ok
	j["reason"] = nullIfEmpty(reason)
	if c.ParentID != "" && (ok || reason != "not_available") {
		j["replyTo"] = d.ParentAuthor
	}
	if reason == "not_available" {
		return j // nothing about where it is (rule 49)
	}
	if !c.IsNote() {
		j["on"] = map[string]any{"kind": c.On.Kind, "id": c.On.ID, "name": c.On.Name}
		return j
	}
	item := map[string]any{"kind": c.AboutKind, "id": c.AboutID}
	if canSee(v, c.About) || isAboutOwner(v, c) || v.UserID == c.On.OwnerID {
		item["name"] = c.AboutName
		if c.About.ID != "" {
			item["name"] = c.About.Name
		}
	}
	j["on"] = map[string]any{"kind": "layout", "id": c.On.ID, "name": c.On.Name, "canOpen": canSee(v, c.On)}
	j["item"] = item
	j["removed"] = c.Removed
	return j
}
