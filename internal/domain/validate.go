// Package domain holds the rules from spec/02 that don't need the database:
// input validation and who may see what.
package domain

import (
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FieldErrors maps an input field to what's wrong with it (tech/03's error shape).
type FieldErrors map[string]string

// Limits. Display name and password lengths are proof-of-concept values (not yet in spec/02).
const (
	DisplayNameMin = 2
	DisplayNameMax = 40
	PasswordMin    = 10
	PasswordMax    = 200
	BioMax         = 2000 // rule 65 (Proposed)
	URLMax         = 2000 // rule 54 (Proposed)
)

func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func NormalizeDisplayName(s string) string { return strings.Join(strings.Fields(s), " ") }

// ValidateSignUp checks the sign-up form. email and name must already be normalised.
func ValidateSignUp(email, name, password string) FieldErrors {
	errs := FieldErrors{}
	if msg := checkEmail(email); msg != "" {
		errs["email"] = msg
	}
	if msg := checkDisplayName(name); msg != "" {
		errs["displayName"] = msg
	}
	switch n := utf8.RuneCountInString(password); {
	case n < PasswordMin:
		errs["password"] = "Use at least 10 characters."
	case n > PasswordMax:
		errs["password"] = "Use at most 200 characters."
	}
	return errs
}

// ValidateProfile checks the profile fields a member can edit (rule 65).
func ValidateProfile(name, bio, websiteURL string) FieldErrors {
	errs := FieldErrors{}
	if msg := checkDisplayName(name); msg != "" {
		errs["displayName"] = msg
	}
	if utf8.RuneCountInString(bio) > BioMax {
		errs["bio"] = "Use at most 2,000 characters."
	}
	if msg := CheckURL(websiteURL); msg != "" {
		errs["websiteUrl"] = msg
	}
	return errs
}

func checkEmail(email string) string {
	if email == "" {
		return "Enter your email address."
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "Enter a valid email address."
	}
	return ""
}

func checkDisplayName(name string) string {
	n := utf8.RuneCountInString(name)
	if n < DisplayNameMin || n > DisplayNameMax {
		return "Use 2–40 characters."
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "Use letters, numbers and punctuation only."
		}
	}
	return ""
}

// CheckURL accepts "" or a full http(s) address (rule 54).
func CheckURL(s string) string {
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > URLMax {
		return "Enter a full address starting with http:// or https://."
	}
	return ""
}

// --- Visibility (rules 4, 43, 49, 51) -------------------------------------------

type Viewer struct {
	UserID  string
	IsAdmin bool
}

// CanView decides who may open a module. Anyone else gets "not found" (rule 49).
func CanView(v Viewer, ownerID, ownerStatus, visibility string) bool {
	isOwner := v.UserID != "" && v.UserID == ownerID
	switch visibility {
	case "public":
		// A blocked member's public modules are shown to no one but admins (rule 51).
		return ownerStatus == "active" || v.IsAdmin
	case "hidden":
		return isOwner || v.IsAdmin
	case "admin-hidden":
		return v.IsAdmin
	}
	return false
}

// ShowNotes: rectangle notes go only to the owner, for the editor (rule 4).
func ShowNotes(v Viewer, ownerID string) bool {
	return v.UserID != "" && v.UserID == ownerID
}

// --- Roles (rules 27, 41) --------------------------------------------------------

// Roles a member can hold. Member is everyone's and can't be removed.
var knownRoles = []string{"member", "coordinator", "admin"}

// NormalizeRoles validates a full set of roles from an admin and returns it
// in a fixed order without repeats. Member is required (rule 41).
func NormalizeRoles(roles []string) ([]string, string) {
	has := map[string]bool{}
	for _, r := range roles {
		if !slices.Contains(knownRoles, r) {
			return nil, "Unknown role."
		}
		has[r] = true
	}
	if !has["member"] {
		return nil, "The Member role can't be removed."
	}
	out := []string{}
	for _, r := range knownRoles {
		if has[r] {
			out = append(out, r)
		}
	}
	return out, ""
}
