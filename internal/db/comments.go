package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Comments and layout notes (rules 95–103), in one table (tech/01). The API
// decides who may see and do what (internal/web/comments_api.go); these
// statements only read and write.

// Thing is a module or layout as comments need it: whose it is, who may see
// it and whether it takes comments.
type Thing struct {
	Kind, ID, Name     string // Kind is "module" or "layout"
	Visibility         string
	OwnerID, OwnerName string
	OwnerStatus        string
	CommentsOn         bool
}

// Comment is a comment, a layout note or a reply to either.
type Comment struct {
	ID, ParentID string // ParentID is "" for a comment on the item itself, or a note
	AuthorID     string
	AuthorName   string
	AuthorStatus string
	Text         string
	CreatedAt    time.Time
	EditedAt     *time.Time
	ModuleID     string // what it's on: one of these two
	LayoutID     string
	On           Thing  // that module or layout
	ItemID       string // a layout note (or a reply to one): the placed item; "" for a comment
	AboutKind    string // … and what the item places
	AboutID      string
	AboutName    string // its name when the note was written
	About        Thing  // … as it is now; About.ID is "" once it's deleted
	Removed      bool   // the item is no longer in the layout (rule 100)
}

// IsNote: a layout note or a reply to one.
func (c Comment) IsNote() bool { return c.ItemID != "" }

// commentQuery selects comments with what they're on and what a note's item
// places. extra adds columns, scanned into extraDest.
func commentQuery(extra, where string) string {
	return `
		SELECT c.id, coalesce(c.parent_id, ''), c.author_id, au.display_name, au.status, c.body, c.created_at, c.edited_at,
		       coalesce(c.module_id, ''), coalesce(c.layout_id, ''),
		       CASE WHEN c.module_id IS NULL THEN 'layout' ELSE 'module' END, coalesce(m.id, l.id),
		       coalesce(m.name, l.name), coalesce(m.visibility, l.visibility),
		       ou.id, ou.display_name, ou.status, coalesce(m.comments_on, l.comments_on),
		       coalesce(c.item_id, ''), coalesce(c.about_kind, ''), coalesce(c.about_id, ''), c.about_name,
		       coalesce(am.id, al.id, ''), coalesce(am.name, al.name, ''), coalesce(am.visibility, al.visibility, ''),
		       coalesce(aou.id, ''), coalesce(aou.display_name, ''), coalesce(aou.status, ''),
		       coalesce(am.comments_on, al.comments_on, false),
		       c.item_id IS NOT NULL AND NOT EXISTS (
		           SELECT 1 FROM layout_items li
		           WHERE li.layout_id = c.layout_id AND li.item_id = c.item_id AND li.kind = c.about_kind AND li.ref_id = c.about_id)` +
		extra + `
		FROM comments c
		JOIN users au ON au.id = c.author_id
		LEFT JOIN modules m ON m.id = c.module_id
		LEFT JOIN layouts l ON l.id = c.layout_id
		JOIN users ou ON ou.id = coalesce(m.owner_id, l.owner_id)
		LEFT JOIN modules am ON c.about_kind = 'module' AND am.id = c.about_id
		LEFT JOIN layouts al ON c.about_kind = 'layout' AND al.id = c.about_id
		LEFT JOIN users aou ON aou.id = coalesce(am.owner_id, al.owner_id)
		` + where
}

func scanComment(row pgx.Row, extraDest ...any) (Comment, error) {
	var c Comment
	dest := append([]any{&c.ID, &c.ParentID, &c.AuthorID, &c.AuthorName, &c.AuthorStatus, &c.Text, &c.CreatedAt, &c.EditedAt,
		&c.ModuleID, &c.LayoutID,
		&c.On.Kind, &c.On.ID, &c.On.Name, &c.On.Visibility,
		&c.On.OwnerID, &c.On.OwnerName, &c.On.OwnerStatus, &c.On.CommentsOn,
		&c.ItemID, &c.AboutKind, &c.AboutID, &c.AboutName,
		&c.About.ID, &c.About.Name, &c.About.Visibility,
		&c.About.OwnerID, &c.About.OwnerName, &c.About.OwnerStatus,
		&c.About.CommentsOn,
		&c.Removed}, extraDest...)
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	c.About.Kind = c.AboutKind
	return c, err
}

func (s *Store) queryComments(ctx context.Context, sql string, args ...any) ([]Comment, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Comment, error) { return scanComment(r) })
}

// ThingFor returns a module or layout as comments need it.
func (s *Store) ThingFor(ctx context.Context, kind, id string) (Thing, error) {
	table := "modules"
	if kind == "layout" {
		table = "layouts"
	}
	t := Thing{Kind: kind}
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, t.name, t.visibility, u.id, u.display_name, u.status, t.comments_on
		FROM `+table+` t JOIN users u ON u.id = t.owner_id WHERE t.id = $1`, id,
	).Scan(&t.ID, &t.Name, &t.Visibility, &t.OwnerID, &t.OwnerName, &t.OwnerStatus, &t.CommentsOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func onColumn(kind string) string {
	if kind == "layout" {
		return "c.layout_id"
	}
	return "c.module_id"
}

// ItemComments returns the comments on a module or layout and all their
// replies, oldest first (rule 103: the frontend turns them round).
func (s *Store) ItemComments(ctx context.Context, kind, id string) ([]Comment, error) {
	return s.queryComments(ctx, commentQuery("", `
		WHERE `+onColumn(kind)+` = $1 AND c.item_id IS NULL
		ORDER BY c.created_at, c.id`), id)
}

// LayoutNotes returns a layout's notes and their replies, oldest first, also
// those on items since removed (rule 100).
func (s *Store) LayoutNotes(ctx context.Context, layoutID string) ([]Comment, error) {
	return s.queryComments(ctx, commentQuery("", `
		WHERE c.layout_id = $1 AND c.item_id IS NOT NULL
		ORDER BY c.created_at, c.id`), layoutID)
}

// NotesAbout returns every layout note about a module or layout placed in
// layouts, with their replies, oldest first (rule 99). Each one's On is the
// layout it's in.
func (s *Store) NotesAbout(ctx context.Context, kind, id string) ([]Comment, error) {
	return s.queryComments(ctx, commentQuery("", `
		WHERE c.about_kind = $1 AND c.about_id = $2
		ORDER BY c.created_at, c.id`), kind, id)
}

// NoteCounts counts the notes (not their replies) on each item of a layout
// that is still in it, leaving out those by members who are blocked unless
// withBlocked (rule 97).
func (s *Store) NoteCounts(ctx context.Context, layoutID string, withBlocked bool) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.item_id, count(*)
		FROM comments c
		JOIN users u ON u.id = c.author_id
		JOIN layout_items li ON li.layout_id = c.layout_id AND li.item_id = c.item_id
		                    AND li.kind = c.about_kind AND li.ref_id = c.about_id
		WHERE c.layout_id = $1 AND c.parent_id IS NULL AND c.item_id IS NOT NULL
		  AND ($2 OR u.status = 'active')
		GROUP BY c.item_id`, layoutID, withBlocked)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// CommentTarget is one comment with what's needed to decide what may be done
// to it.
type CommentTarget struct {
	Comment
	// HiddenAbove: a comment above it, or it, was written by a member who is
	// now blocked, so it's hidden from everyone but admins (rules 96, 97).
	HiddenAbove bool
	Replies     int // how many replies are under it, all the way down
}

// hiddenAbove is true when a blocked member wrote the comment at `start` or
// one above it.
const hiddenAbove = `
	EXISTS (
		WITH RECURSIVE up(id) AS (
			SELECT %s
			UNION
			SELECT p.parent_id FROM up JOIN comments p ON p.id = up.id WHERE p.parent_id IS NOT NULL
		)
		SELECT 1 FROM up JOIN comments a ON a.id = up.id JOIN users ua ON ua.id = a.author_id
		WHERE ua.status <> 'active')`

// replyCount counts the replies under a comment, all the way down.
const replyCount = `
	(WITH RECURSIVE down(id) AS (
		SELECT c.id
		UNION ALL
		SELECT d.id FROM down JOIN comments d ON d.parent_id = down.id
	) SELECT count(*) - 1 FROM down)`

// Comment returns one comment with its target, ErrNotFound if there's none.
func (s *Store) Comment(ctx context.Context, id string) (CommentTarget, error) {
	var t CommentTarget
	c, err := scanComment(s.pool.QueryRow(ctx, commentQuery(`,
		`+fmt.Sprintf(hiddenAbove, "c.id")+`,
		`+replyCount, `WHERE c.id = $1`), id), &t.HiddenAbove, &t.Replies)
	t.Comment = c
	return t, err
}

// NewComment is a comment, note or reply to add. A reply takes its parent's
// target (module, layout, item and what it places).
type NewComment struct {
	ID, AuthorID, Text string
	ParentID           string
	ModuleID, LayoutID string
	ItemID             string
	AboutKind, AboutID string
	AboutName          string
}

// AddComment stores a new comment and returns it.
func (s *Store) AddComment(ctx context.Context, n NewComment) (Comment, error) {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO comments (id, module_id, layout_id, item_id, about_kind, about_id, about_name, parent_id, author_id, body)
		VALUES ($1, nullif($2, ''), nullif($3, ''), nullif($4, ''), nullif($5, ''), nullif($6, ''), $7, nullif($8, ''), $9, $10)`,
		n.ID, n.ModuleID, n.LayoutID, n.ItemID, n.AboutKind, n.AboutID, n.AboutName, n.ParentID, n.AuthorID, n.Text)
	if err != nil {
		return Comment{}, err
	}
	return scanComment(s.pool.QueryRow(ctx, commentQuery("", `WHERE c.id = $1`), n.ID))
}

// EditComment changes the text of the author's own comment and marks it edited.
func (s *Store) EditComment(ctx context.Context, id, authorID, text string) (Comment, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE comments SET body = $3, edited_at = now() WHERE id = $1 AND author_id = $2`, id, authorID, text)
	if err != nil {
		return Comment{}, err
	}
	if tag.RowsAffected() == 0 {
		return Comment{}, ErrNotFound
	}
	return scanComment(s.pool.QueryRow(ctx, commentQuery("", `WHERE c.id = $1`), id))
}

// DeleteComment deletes a comment with all the replies under it (rule 96)
// and returns how many replies went with it. When logIt (someone else than
// the author deleted it), the deletion is logged (rule 66).
func (s *Store) DeleteComment(ctx context.Context, actorID string, c Comment, logIt bool) (int, error) {
	var replies int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			WITH RECURSIVE down(id) AS (
				SELECT id FROM comments WHERE id = $1
				UNION ALL
				SELECT d.id FROM down JOIN comments d ON d.parent_id = down.id
			) SELECT count(*) - 1 FROM down`, c.ID).Scan(&replies)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM comments WHERE id = $1`, c.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if !logIt {
			return nil
		}
		action := "comment-deleted"
		if c.IsNote() {
			action = "note-deleted"
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO activity_log (actor_id, action, module_id, module_name, layout_id, subject_user_id, details)
			VALUES ($1, $2, nullif($3, ''), $4, nullif($5, ''), $6, $7)`,
			actorID, action, c.ModuleID, moduleNameIf(c), c.LayoutID, c.AuthorID, "By “"+c.AuthorName+"”")
		return err
	})
	return replies, err
}

func moduleNameIf(c Comment) string {
	if c.ModuleID != "" {
		return c.On.Name
	}
	return ""
}

// SetModuleCommentsOn turns comments on the owner's module on or off (rule
// 96). It isn't an edit: "last changed" stays.
func (s *Store) SetModuleCommentsOn(ctx context.Context, userID, id string, on bool) (Module, error) {
	var m Module
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := ownModuleForUpdate(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE modules SET comments_on = $2 WHERE id = $1`, id, on); err != nil {
			return err
		}
		var err error
		m, err = moduleTx(ctx, tx, id)
		return err
	})
	return m, err
}

// SetLayoutCommentsOn is SetModuleCommentsOn for a layout.
func (s *Store) SetLayoutCommentsOn(ctx context.Context, userID, id string, on bool) (Layout, error) {
	var l Layout
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := ownLayoutForUpdate(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE layouts SET comments_on = $2 WHERE id = $1`, id, on); err != nil {
			return err
		}
		var err error
		l, err = layoutWithItems(ctx, tx, id)
		return err
	})
	return l, err
}

// PlacedItem is one item of a saved layout, for adding a note to it.
type PlacedItem struct {
	Kind, Ref, LastName string
}

// LayoutItemByID finds an item in a saved layout (rule 98).
func (s *Store) LayoutItemByID(ctx context.Context, layoutID, itemID string) (PlacedItem, error) {
	var p PlacedItem
	err := s.pool.QueryRow(ctx, `
		SELECT kind, ref_id, last_name FROM layout_items WHERE layout_id = $1 AND item_id = $2`, layoutID, itemID,
	).Scan(&p.Kind, &p.Ref, &p.LastName)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// Discussion is one entry of a member's Discussions (rule 102).
type Discussion struct {
	CommentTarget
	ParentAuthor string // whom a reply answers
}

// Discussions lists what a member has written, newest first.
func (s *Store) Discussions(ctx context.Context, userID string, limit, offset int) ([]Discussion, error) {
	rows, err := s.pool.Query(ctx, commentQuery(`,
		`+fmt.Sprintf(hiddenAbove, "c.parent_id")+`,
		coalesce((SELECT pu.display_name FROM comments pc JOIN users pu ON pu.id = pc.author_id WHERE pc.id = c.parent_id), ''),
		`+replyCount, `
		WHERE c.author_id = $1
		ORDER BY c.created_at DESC, c.id DESC
		LIMIT $2 OFFSET $3`), userID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Discussion, error) {
		var d Discussion
		c, err := scanComment(r, &d.HiddenAbove, &d.ParentAuthor, &d.Replies)
		d.Comment = c
		return d, err
	})
}
