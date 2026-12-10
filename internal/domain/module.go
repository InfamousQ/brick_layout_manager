package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Colours are the 42 LEGO colours of spec/05 with the colour each is drawn
// in, by the key stored in data (rule 11). The frontend has the same list in
// js/model/colours.js; TestColoursMatchFrontend keeps the two in step
// (tech/02, "one source").
var Colours = []Colour{
	{"white", "#F4F4F4"},
	{"medium-stone-grey", "#969696"},
	{"dark-stone-grey", "#646464"},
	{"black", "#1B2A34"},
	{"brick-yellow", "#B0A06F"},
	{"sand-yellow", "#897D62"},
	{"light-nougat", "#FFC995"},
	{"nougat", "#BB805A"},
	{"medium-nougat", "#AA7D55"},
	{"reddish-brown", "#5F3109"},
	{"dark-brown", "#372100"},
	{"dark-orange", "#91501C"},
	{"bright-red", "#B40000"},
	{"new-dark-red", "#720E0F"},
	{"vibrant-coral", "#FF698F"},
	{"reddish-orange", "#CA4C0B"},
	{"bright-orange", "#D67923"},
	{"flame-yellowish-orange", "#FCAC00"},
	{"bright-yellow", "#FAC80A"},
	{"cool-yellow", "#FFEC6C"},
	{"spring-yellowish-green", "#E2F99A"},
	{"bright-yellowish-green", "#A5CA18"},
	{"bright-green", "#58AB41"},
	{"dark-green", "#00852B"},
	{"earth-green", "#00451A"},
	{"olive-green", "#77774E"},
	{"sand-green", "#708E7C"},
	{"aqua", "#D3F2EA"},
	{"bright-bluish-green", "#069D9F"},
	{"medium-azur", "#68C3E2"},
	{"dark-azur", "#469BC3"},
	{"light-royal-blue", "#9DC3F7"},
	{"medium-blue", "#7396C8"},
	{"bright-blue", "#1E5AA8"},
	{"sand-blue", "#70819A"},
	{"earth-blue", "#19325A"},
	{"lavender", "#CDA4DE"},
	{"medium-lavender", "#A06EB9"},
	{"medium-lilac", "#441A91"},
	{"bright-reddish-violet", "#901F76"},
	{"bright-purple", "#D3359D"},
	{"light-purple", "#FF9ECD"},
}

// Colour is one LEGO colour: its key and the #RRGGBB it's drawn in.
type Colour struct{ Key, Hex string }

// ColourKeys are the keys of Colours, in the same order.
var ColourKeys = func() []string {
	keys := make([]string, len(Colours))
	for i, c := range Colours {
		keys[i] = c.Key
	}
	return keys
}()

// EmptyHex is the colour of the area no plate covers: Black (rule 12).
const EmptyHex = "#1B2A34"

var colourHex = func() map[string]string {
	m := make(map[string]string, len(Colours))
	for _, c := range Colours {
		m[c.Key] = c.Hex
	}
	return m
}()

// ColourHex is the colour a key is drawn in; unknown keys are magenta so
// they stand out, as in the frontend.
func ColourHex(key string) string {
	if h, ok := colourHex[key]; ok {
		return h
	}
	return "#FF00FF"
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
	MaxPlates = 1000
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

// NormalizeModuleName trims the name; an empty name becomes "Untitled
// module" in the member's language (rules 31, 84).
func NormalizeModuleName(s, lang string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return inLanguage(untitledNames, lang)
	}
	return s
}

// CopyName is the name of a duplicate: "<name> (copy)" in the member's
// language, shortened to fit the name limit (US-2.5).
func CopyName(name, lang string) string {
	suffix := inLanguage(copySuffixes, lang)
	r := []rune(name)
	if max := ModuleNameMax - utf8.RuneCountInString(suffix); len(r) > max {
		r = r[:max]
	}
	return string(r) + suffix
}

// NormalizeText keeps line breaks (rule 53) but makes them all "\n" and trims
// the ends.
func NormalizeText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

func checkName(name string) *FieldError {
	if utf8.RuneCountInString(name) > ModuleNameMax {
		return tooLong(ModuleNameMax)
	}
	return nil
}

func checkSize(n int) *FieldError {
	if n < ModuleSizeMin || n > ModuleSizeMax {
		return &FieldError{Code: "number_between", Params: map[string]int{"min": ModuleSizeMin, "max": ModuleSizeMax},
			Message: fmt.Sprintf("Use a whole number from %d to %d.", ModuleSizeMin, ModuleSizeMax)}
	}
	return nil
}

// ValidateNewModule checks the New module dialog (US-2.2). name must already be normalised.
func ValidateNewModule(name string, width, height int) FieldErrors {
	errs := FieldErrors{}
	errs.add("name", checkName(name))
	errs.add("width", checkSize(width))
	errs.add("height", checkSize(height))
	return errs
}

// ValidateRename checks a new name. name must already be normalised.
func ValidateRename(name string) FieldErrors {
	errs := FieldErrors{}
	errs.add("name", checkName(name))
	return errs
}

// ValidateModule checks a whole module as the editor saves it (tech/03,
// "Save module"): every plate inside the module and at least 1 × 1
// (rule 34), known colours (rule 11), and the text limits of rule 54.
// Strings must already be normalised.
func ValidateModule(name string, width, height int, description, projectURL string, plates []Plate) FieldErrors {
	errs := ValidateNewModule(name, width, height)
	if utf8.RuneCountInString(description) > DescriptionMax {
		errs.add("description", tooLong(DescriptionMax))
	}
	errs.add("projectUrl", CheckURL(projectURL))
	if len(plates) > MaxPlates {
		errs["plates"] = FieldError{Code: "too_many_plates", Params: map[string]int{"max": MaxPlates},
			Message: fmt.Sprintf("A module can have at most %d plates.", MaxPlates)}
		return errs
	}
	if len(errs) > 0 {
		return errs // the plates can't be checked against an invalid size
	}
	for i, r := range plates {
		if code, msg := checkPlate(r, width, height); code != "" {
			errs["plates"] = FieldError{Code: code, Params: map[string]int{"plate": i + 1, "max": NoteMax},
				Message: fmt.Sprintf("Plate %d: %s", i+1, msg)}
			break
		}
	}
	return errs
}

// checkPlate returns a code and an English message for the first problem
// with a plate. The code's params are the plate's number and NoteMax.
func checkPlate(r Plate, width, height int) (string, string) {
	switch {
	case r.Width < 1 || r.Height < 1:
		return "plate_too_small", "the size must be at least 1 × 1."
	case r.X < 1 || r.Y < 1 || r.X+r.Width-1 > width || r.Y+r.Height-1 > height:
		return "plate_outside", "it must stay inside the module."
	case !IsColour(r.Colour):
		return "plate_colour", "unknown colour."
	case utf8.RuneCountInString(r.Note) > NoteMax:
		return "plate_note_too_long", fmt.Sprintf("the note can have at most %d characters.", NoteMax)
	}
	return "", ""
}
