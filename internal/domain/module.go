package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ColourKeys are the 42 LEGO colours of spec/05, by the key stored in data
// (rule 11). The frontend has the same list in js/model/colours.js;
// TestColourKeysMatchFrontend keeps the two in step (tech/02, "one source").
var ColourKeys = []string{
	"white", "medium-stone-grey", "dark-stone-grey", "black",
	"brick-yellow", "sand-yellow", "light-nougat", "nougat", "medium-nougat",
	"reddish-brown", "dark-brown", "dark-orange",
	"bright-red", "new-dark-red", "vibrant-coral", "reddish-orange", "bright-orange",
	"flame-yellowish-orange", "bright-yellow", "cool-yellow",
	"spring-yellowish-green", "bright-yellowish-green", "bright-green", "dark-green",
	"earth-green", "olive-green", "sand-green",
	"aqua", "bright-bluish-green", "medium-azur", "dark-azur", "light-royal-blue",
	"medium-blue", "bright-blue", "sand-blue", "earth-blue",
	"lavender", "medium-lavender", "medium-lilac", "bright-reddish-violet",
	"bright-purple", "light-purple",
}

var colourSet = func() map[string]bool {
	m := make(map[string]bool, len(ColourKeys))
	for _, k := range ColourKeys {
		m[k] = true
	}
	return m
}()

func IsColour(key string) bool { return colourSet[key] }

// Module limits (spec/02).
const (
	ModuleSizeMin  = 1    // rule 8
	ModuleSizeMax  = 128  // rule 8
	ModuleNameMax  = 100  // rule 54 (Proposed)
	DescriptionMax = 2000 // rule 54 (Proposed)
	NoteMax        = 200  // rule 54 (Proposed)
	// MaxPlates keeps any module well inside the 1 MiB request limit,
	// even with every note at its longest (tech/03). Proof-of-concept value.
	MaxPlates    = 1000
	UntitledName = "Untitled module" // rule 31
)

// Plate is one plate as the API exchanges it: top-left stud counted from
// 1 (rule 10), size in studs, colour key, whether its top has studs (rule 82)
// and the owner's note.
type Plate struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Colour string `json:"colour"`
	Studs  bool   `json:"studs"`
	Note   string `json:"note,omitempty"`
}

// UnmarshalJSON reads a plate with studs on unless it says otherwise, so
// plates saved before studs could be turned off keep them. Unknown fields
// are refused, as in every request (decodeJSON).
func (p *Plate) UnmarshalJSON(b []byte) error {
	type plain Plate
	v := plain{Studs: true}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return err
	}
	*p = Plate(v)
	return nil
}

// NormalizeModuleName trims the name; an empty name becomes "Untitled module" (rule 31).
func NormalizeModuleName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return UntitledName
	}
	return s
}

// NormalizeText keeps line breaks (rule 53) but makes them all "\n" and trims
// the ends.
func NormalizeText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

func checkName(name string) string {
	if utf8.RuneCountInString(name) > ModuleNameMax {
		return "Use at most 100 characters."
	}
	return ""
}

func checkSize(n int) string {
	if n < ModuleSizeMin || n > ModuleSizeMax {
		return "Use a whole number from 1 to 128."
	}
	return ""
}

// ValidateNewModule checks the New module dialog (US-2.2). name must already be normalised.
func ValidateNewModule(name string, width, height int) FieldErrors {
	errs := FieldErrors{}
	if msg := checkName(name); msg != "" {
		errs["name"] = msg
	}
	if msg := checkSize(width); msg != "" {
		errs["width"] = msg
	}
	if msg := checkSize(height); msg != "" {
		errs["height"] = msg
	}
	return errs
}

// ValidateRename checks a new name. name must already be normalised.
func ValidateRename(name string) FieldErrors {
	errs := FieldErrors{}
	if msg := checkName(name); msg != "" {
		errs["name"] = msg
	}
	return errs
}

// ValidateModule checks a whole module as the editor saves it (tech/03,
// "Save module"): every plate inside the module and at least 1 × 1
// (rule 34), known colours (rule 11), and the text limits of rule 54.
// Strings must already be normalised.
func ValidateModule(name string, width, height int, description, projectURL string, plates []Plate) FieldErrors {
	errs := ValidateNewModule(name, width, height)
	if utf8.RuneCountInString(description) > DescriptionMax {
		errs["description"] = "Use at most 2,000 characters."
	}
	if msg := CheckURL(projectURL); msg != "" {
		errs["projectUrl"] = msg
	}
	if len(plates) > MaxPlates {
		errs["plates"] = fmt.Sprintf("A module can have at most %d plates.", MaxPlates)
		return errs
	}
	if len(errs) > 0 {
		return errs // the plates can't be checked against an invalid size
	}
	for i, r := range plates {
		if msg := checkPlate(r, width, height); msg != "" {
			errs["plates"] = fmt.Sprintf("Plate %d: %s", i+1, msg)
			break
		}
	}
	return errs
}

func checkPlate(r Plate, width, height int) string {
	switch {
	case r.Width < 1 || r.Height < 1:
		return "the size must be at least 1 × 1."
	case r.X < 1 || r.Y < 1 || r.X+r.Width-1 > width || r.Y+r.Height-1 > height:
		return "it must stay inside the module."
	case !IsColour(r.Colour):
		return "unknown colour."
	case utf8.RuneCountInString(r.Note) > NoteMax:
		return "the note can have at most 200 characters."
	}
	return ""
}
