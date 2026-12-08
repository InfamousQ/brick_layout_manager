package domain

// Copies (rule 94): how many of a module or layout its owner has. 0 means
// designed but not built yet. Only the owner sees and changes the number.
const (
	CopiesMin     = 0
	CopiesMax     = 99
	CopiesDefault = 1
)

// ValidateCopies checks a copy count.
func ValidateCopies(n int) FieldErrors {
	if n < CopiesMin || n > CopiesMax {
		return FieldErrors{"copies": FieldError{Code: "number_between", Params: map[string]int{"min": CopiesMin, "max": CopiesMax},
			Message: "Use a number from 0 to 99."}}
	}
	return nil
}

// SeesCopies reports whether the viewer may see an item's copy count: only
// its owner (rule 94).
func SeesCopies(v Viewer, ownerID string) bool { return v.UserID != "" && v.UserID == ownerID }
