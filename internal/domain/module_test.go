package domain

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The API and the frontend must accept the same 42 colours (tech/02).
func TestColoursMatchFrontend(t *testing.T) {
	src, err := os.ReadFile("../../frontend/public/js/model/colours.js")
	if err != nil {
		t.Fatal(err)
	}
	var js []Colour
	for _, m := range regexp.MustCompile(`key: '([a-z-]+)'.*?hex: '(#[0-9A-F]{6})'`).FindAllStringSubmatch(string(src), -1) {
		js = append(js, Colour{m[1], m[2]})
	}
	if len(Colours) != 42 || !slices.Equal(js, Colours) {
		t.Fatalf("colours differ:\n go: %v\n js: %v", Colours, js)
	}
	if !slices.Equal(ColourKeys, func() []string {
		k := make([]string, len(js))
		for i, c := range js {
			k[i] = c.Key
		}
		return k
	}()) {
		t.Fatal("ColourKeys don't follow Colours")
	}
	if ColourHex("black") != EmptyHex || !strings.Contains(string(src), "EMPTY_HEX = byKey.get('black').hex") {
		t.Error("the empty colour isn't Black in both")
	}
}

func TestNormalizeModuleName(t *testing.T) {
	for in, want := range map[string]string{
		"":                 "Untitled module",
		"   ":              "Untitled module",
		"  Corner   shop ": "Corner shop",
	} {
		if got := NormalizeModuleName(in, "en"); got != want {
			t.Errorf("NormalizeModuleName(%q) = %q, want %q", in, got, want)
		}
	}
	// An empty name in the member's language (rules 31, 84); unknown is English.
	for lang, want := range map[string]string{"fi": "Nimetön moduuli", "sv": "Namnlös modul", "": "Untitled module", "de": "Untitled module"} {
		if got := NormalizeModuleName("", lang); got != want {
			t.Errorf("NormalizeModuleName in %q = %q, want %q", lang, got, want)
		}
	}
}

func TestCopyName(t *testing.T) {
	if got := CopyName("Park", "en"); got != "Park (copy)" {
		t.Errorf("en: %q", got)
	}
	if got := CopyName("Puisto", "fi"); got != "Puisto (kopio)" {
		t.Errorf("fi: %q", got)
	}
	if got := CopyName("Park", "sv"); got != "Park (kopia)" {
		t.Errorf("sv: %q", got)
	}
	long := CopyName(strings.Repeat("ä", ModuleNameMax), "fi")
	if n := len([]rune(long)); n != ModuleNameMax || !strings.HasSuffix(long, " (kopio)") {
		t.Errorf("long name: %d runes, %q", n, long)
	}
}

func TestValidateModule(t *testing.T) {
	ok := []Plate{
		{X: 1, Y: 1, Width: 32, Height: 32, Colour: "black"},
		{X: 32, Y: 32, Width: 1, Height: 1, Colour: "white", Note: "corner"},
	}
	if errs := ValidateModule("Corner shop", 32, 32, "", "https://example.com", ok); len(errs) > 0 {
		t.Fatalf("valid module refused: %v", errs)
	}

	cases := []struct {
		name   string
		width  int
		plates []Plate
		desc   string
		url    string
		field  string
		substr string
	}{
		{name: "too wide", width: 129, field: "width"},
		{name: "outside right", width: 32, plates: []Plate{{X: 30, Y: 1, Width: 4, Height: 1, Colour: "white"}}, field: "plates", substr: "inside"},
		{name: "x from 1", width: 32, plates: []Plate{{X: 0, Y: 1, Width: 1, Height: 1, Colour: "white"}}, field: "plates", substr: "inside"},
		{name: "zero size", width: 32, plates: []Plate{{X: 1, Y: 1, Width: 0, Height: 1, Colour: "white"}}, field: "plates", substr: "1 × 1"},
		{name: "unknown colour", width: 32, plates: []Plate{{X: 1, Y: 1, Width: 1, Height: 1, Colour: "pink"}}, field: "plates", substr: "colour"},
		{name: "long note", width: 32, plates: []Plate{{X: 1, Y: 1, Width: 1, Height: 1, Colour: "white", Note: strings.Repeat("n", 201)}}, field: "plates", substr: "note"},
		{name: "long description", width: 32, desc: strings.Repeat("d", 2001), field: "description"},
		{name: "bad url", width: 32, url: "javascript:alert(1)", field: "projectUrl"},
		{name: "too many", width: 32, plates: make([]Plate, MaxPlates+1), field: "plates", substr: "at most"},
	}
	for _, c := range cases {
		errs := ValidateModule("M", c.width, 32, c.desc, c.url, c.plates)
		if !strings.Contains(errs[c.field].Message, c.substr) || errs[c.field].Code == "" {
			t.Errorf("%s: errors = %v, want %s containing %q", c.name, errs, c.field, c.substr)
		}
	}
}

func TestPlateStudsDefaultOn(t *testing.T) {
	var plates []Plate
	in := `[{"x":1,"y":1,"width":2,"height":2,"colour":"white"},` +
		`{"x":1,"y":1,"width":2,"height":2,"colour":"white","studs":false}]`
	if err := json.Unmarshal([]byte(in), &plates); err != nil {
		t.Fatal(err)
	}
	if !plates[0].Studs || plates[1].Studs {
		t.Errorf("studs = %v, %v; want true (missing), false", plates[0].Studs, plates[1].Studs)
	}
	if err := json.Unmarshal([]byte(`[{"x":1,"studz":true}]`), &plates); err == nil {
		t.Error("an unknown plate field was accepted")
	}
}
