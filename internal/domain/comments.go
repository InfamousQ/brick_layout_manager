package domain

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

// Comments and layout notes (rules 95–103).

// CommentMax is the longest comment, layout note or reply (rule 95).
const CommentMax = 2000

// ValidateComment checks a comment's text. text must already be normalised
// (NormalizeText): plain text, line breaks kept (rule 53).
func ValidateComment(text string) FieldErrors {
	errs := FieldErrors{}
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		errs.add("text", ErrCommentEmpty)
	case n > CommentMax:
		errs.add("text", tooLong(CommentMax))
	}
	return errs
}

var (
	ErrCommentEmpty = fieldErr("comment_empty", "Write something first.")
	ErrCommentOrder = fieldErr("comment_order_invalid", "Choose oldest or latest first.")
	ErrCommentsOn   = fieldErr("comments_on_missing", "Say whether comments are on or off.")
)

// The orders a member can list comments in (rule 103); oldest first is the default.
const (
	CommentsOldestFirst = "oldest"
	CommentsLatestFirst = "latest"
)

func IsCommentOrder(s string) bool { return s == CommentsOldestFirst || s == CommentsLatestFirst }

// AuthorHidden: a blocked member's comments and notes – and so the replies
// under them – are shown to no one but admins while they're blocked (rule 97).
func AuthorHidden(v Viewer, authorStatus string) bool {
	return authorStatus != "active" && !v.IsAdmin
}

// CommentRoles are the parts a member may play for one comment or note.
type CommentRoles struct {
	Author     bool // wrote it
	ItemOwner  bool // owns the module or layout it's on (for a layout note: the layout)
	AboutOwner bool // a layout note: owns the module or layout placed (rule 99)
}

// CanDeleteComment: the author, the owner of what it's on, for a layout note
// the owner of the placed module or layout, and admins (rules 95, 96, 100).
func CanDeleteComment(v Viewer, r CommentRoles) bool {
	return v.UserID != "" && (r.Author || r.ItemOwner || r.AboutOwner || v.IsAdmin)
}

// itemIDPattern: layout item IDs are made by the browser or the server
// (tech/03) and kept across saves, so layout notes stay with their item.
var itemIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

func ValidItemID(id string) bool { return itemIDPattern.MatchString(id) }

// checkItemIDs: each item's ID, when given, is well formed and used once.
func checkItemIDs(items []LayoutItem) *FieldError {
	seen := make(map[string]bool, len(items))
	for i, it := range items {
		if it.ID == "" {
			continue
		}
		if !ValidItemID(it.ID) || seen[it.ID] {
			e := ItemError("item_invalid", i, fmt.Sprintf("the item's ID %q isn't valid or is used twice.", it.ID))
			return &e
		}
		seen[it.ID] = true
	}
	return nil
}
