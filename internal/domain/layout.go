package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Layout limits (rules 85, 88; Proposed values).
const (
	LayoutSizeMin  = 1
	LayoutSizeMax  = 4000
	MaxLayoutItems = 1000
	maxRefLength   = 64
)

// LayoutItem is one module or layout placed in a layout, as the API exchanges
// it: X and Y are the top-left stud of the area it covers, counted from 1, and
// it is turned clockwise by Rotation degrees (rule 89). ID is the item's own,
// kept from save to save so layout notes stay with it (rule 100); one the
// browser leaves out is made by the server.
type LayoutItem struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // "module" or "layout"
	Ref      string `json:"ref"`  // the module's or layout's ID
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Rotation int    `json:"rotation"` // 0, 90, 180 or 270
}

// Footprint is the size an item of width × height covers when turned by
// rotation degrees: a quarter turn swaps the two.
func Footprint(width, height, rotation int) (int, int) {
	if rotation == 90 || rotation == 270 {
		return height, width
	}
	return width, height
}

// NormalizeLayoutName trims the name; an empty name becomes "Untitled
// layout" in the member's language (as rule 31 for modules).
func NormalizeLayoutName(s, lang string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return inLanguage(untitledLayouts, lang)
	}
	return s
}

var untitledLayouts = map[string]string{"en": "Untitled layout", "fi": "Nimetön kokoonpano", "sv": "Namnlös layout"}

func checkLayoutSize(n int) *FieldError {
	if n < LayoutSizeMin || n > LayoutSizeMax {
		return &FieldError{Code: "number_between", Params: map[string]int{"min": LayoutSizeMin, "max": LayoutSizeMax},
			Message: fmt.Sprintf("Use a whole number from %d to %d.", LayoutSizeMin, LayoutSizeMax)}
	}
	return nil
}

// ValidateNewLayout checks the New layout dialog (US-7.2). name must already be normalised.
func ValidateNewLayout(name string, width, height int) FieldErrors {
	errs := FieldErrors{}
	errs.add("name", checkName(name))
	errs.add("width", checkLayoutSize(width))
	errs.add("height", checkLayoutSize(height))
	return errs
}

// ValidateLayout checks a whole layout as the layout editor saves it: the
// size, the description and each item's form. Whether the items may be
// placed and make no loop needs the database (rules 86, 87). An item must
// start inside the layout; that it fits completely is the editor's check,
// since a module made bigger elsewhere may stick out (rule 89).
func ValidateLayout(name string, width, height int, description string, items []LayoutItem) FieldErrors {
	errs := ValidateNewLayout(name, width, height)
	if utf8.RuneCountInString(description) > DescriptionMax {
		errs.add("description", tooLong(DescriptionMax))
	}
	if len(items) > MaxLayoutItems {
		errs["items"] = FieldError{Code: "too_many_items", Params: map[string]int{"max": MaxLayoutItems},
			Message: fmt.Sprintf("A layout can have at most %d items.", MaxLayoutItems)}
		return errs
	}
	if len(errs) > 0 {
		return errs
	}
	if e := checkItemIDs(items); e != nil {
		errs["items"] = *e
		return errs
	}
	for i, it := range items {
		switch {
		case (it.Kind != "module" && it.Kind != "layout") || it.Ref == "" || len(it.Ref) > maxRefLength ||
			(it.Rotation != 0 && it.Rotation != 90 && it.Rotation != 180 && it.Rotation != 270):
			errs["items"] = ItemError("item_invalid", i, "the item isn't valid.")
		case it.X < 1 || it.Y < 1 || it.X > width || it.Y > height:
			errs["items"] = ItemError("item_outside", i, "it must be inside the layout.")
		}
		if len(errs) > 0 {
			break
		}
	}
	return errs
}

// ItemError is a field error about the item at index i (shown counted from 1).
func ItemError(code string, i int, message string) FieldError {
	return FieldError{Code: code, Params: map[string]int{"item": i + 1}, Message: fmt.Sprintf("Item %d: %s", i+1, message)}
}

// The item errors found with the database (rules 86, 87).
const (
	ItemNotAvailable = "item_not_available"
	ItemLoop         = "layout_loop"
)

// CanUse decides whether a member may place a module or layout in their
// layout (rule 86): their own, unless hidden by an admin, or anyone's public
// one whose owner isn't blocked.
func CanUse(v Viewer, ownerID, ownerStatus, visibility string) bool {
	if v.UserID == "" {
		return false
	}
	if v.UserID == ownerID {
		return visibility == "public" || visibility == "hidden"
	}
	return visibility == "public" && ownerStatus == "active"
}
