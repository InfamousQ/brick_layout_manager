// Package domain holds the rules from spec/02 that don't need the database:
// input validation and who may see what.
package domain

import (
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FieldError says what's wrong with one input field (tech/03). The frontend
// shows Code in the member's language, filled in from Params; Message is the
// same in English, for logs, tests and other API callers.
type FieldError struct {
	Code    string         `json:"code"`
	Params  map[string]int `json:"params,omitempty"`
	Message string         `json:"message"`
}

func (e FieldError) String() string { return e.Message }

// FieldErrors maps an input field to what's wrong with it (tech/03's error shape).
type FieldErrors map[string]FieldError

// Field returns errors for one field, for errors found outside this package.
func Field(name string, e *FieldError) FieldErrors { return FieldErrors{name: *e} }

func (errs FieldErrors) add(field string, e *FieldError) {
	if e != nil {
		errs[field] = *e
	}
}

func fieldErr(code, message string) *FieldError { return &FieldError{Code: code, Message: message} }

func tooLong(max int) *FieldError {
	return &FieldError{Code: "too_long", Params: map[string]int{"max": max}, Message: fmt.Sprintf("Use at most %d characters.", max)}
}

// The field errors the handlers report themselves.
var (
	ErrEmailTaken       = fieldErr("email_taken", "An account with this email already exists.")
	ErrDisplayNameTaken = fieldErr("display_name_taken", "This display name is taken.")
	ErrVisibility       = fieldErr("visibility_invalid", "Choose public or hidden.")
	ErrEmptyPublic      = fieldErr("visibility_empty", "Draw something first: an empty module can't be public.")
	ErrStatus           = fieldErr("status_invalid", "Use active or blocked.")
	ErrLanguage         = fieldErr("language_invalid", "Choose one of the offered languages.")
)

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
	errs.add("email", checkEmail(email))
	errs.add("displayName", checkDisplayName(name))
	switch n := utf8.RuneCountInString(password); {
	case n < PasswordMin:
		errs["password"] = FieldError{Code: "too_short", Params: map[string]int{"min": PasswordMin},
			Message: fmt.Sprintf("Use at least %d characters.", PasswordMin)}
	case n > PasswordMax:
		errs.add("password", tooLong(PasswordMax))
	}
	return errs
}

// ValidateProfile checks the profile fields a member can edit (rule 65).
func ValidateProfile(name, bio, websiteURL string) FieldErrors {
	errs := FieldErrors{}
	errs.add("displayName", checkDisplayName(name))
	if utf8.RuneCountInString(bio) > BioMax {
		errs.add("bio", tooLong(BioMax))
	}
	errs.add("websiteUrl", CheckURL(websiteURL))
	return errs
}

func checkEmail(email string) *FieldError {
	if email == "" {
		return fieldErr("email_missing", "Enter your email address.")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return fieldErr("email_invalid", "Enter a valid email address.")
	}
	return nil
}

func checkDisplayName(name string) *FieldError {
	n := utf8.RuneCountInString(name)
	if n < DisplayNameMin || n > DisplayNameMax {
		return &FieldError{Code: "length_between", Params: map[string]int{"min": DisplayNameMin, "max": DisplayNameMax},
			Message: fmt.Sprintf("Use %d–%d characters.", DisplayNameMin, DisplayNameMax)}
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fieldErr("invalid_characters", "Use letters, numbers and punctuation only.")
		}
	}
	return nil
}

// CheckURL accepts "" or a full http(s) address (rule 54).
func CheckURL(s string) *FieldError {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > URLMax {
		return fieldErr("url_invalid", "Enter a full address starting with http:// or https://.")
	}
	return nil
}

// --- Languages (rule 84) ------------------------------------------------------------

// Languages the interface is offered in; English is the main one.
var Languages = []string{"en", "fi", "sv"}

const DefaultLanguage = "en"

func IsLanguage(s string) bool { return slices.Contains(Languages, s) }

// The texts the server itself stores in a member's language: the name of a
// module without one (rule 31) and the end of a duplicate's name (US-2.5).
// Everything else is translated by the frontend (tech/02).
var (
	untitledNames = map[string]string{"en": "Untitled module", "fi": "Nimetön moduuli", "sv": "Namnlös modul"}
	copySuffixes  = map[string]string{"en": " (copy)", "fi": " (kopio)", "sv": " (kopia)"}
)

func inLanguage(texts map[string]string, lang string) string {
	if s, ok := texts[lang]; ok {
		return s
	}
	return texts[DefaultLanguage]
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

// ShowNotes: plate notes go only to the owner, for the editor (rule 4).
func ShowNotes(v Viewer, ownerID string) bool {
	return v.UserID != "" && v.UserID == ownerID
}

// --- Roles (rules 27, 41) --------------------------------------------------------

// Roles a member can hold. Member is everyone's and can't be removed.
var knownRoles = []string{"member", "coordinator", "admin"}

// NormalizeRoles validates a full set of roles from an admin and returns it
// in a fixed order without repeats. Member is required (rule 41).
func NormalizeRoles(roles []string) ([]string, *FieldError) {
	has := map[string]bool{}
	for _, r := range roles {
		if !slices.Contains(knownRoles, r) {
			return nil, fieldErr("role_unknown", "Unknown role.")
		}
		has[r] = true
	}
	if !has["member"] {
		return nil, fieldErr("member_role_required", "The Member role can't be removed.")
	}
	out := []string{}
	for _, r := range knownRoles {
		if has[r] {
			out = append(out, r)
		}
	}
	return out, nil
}
