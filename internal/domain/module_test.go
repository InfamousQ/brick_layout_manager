package domain

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The API and the frontend must accept the same 42 colours (tech/02).
func TestColourKeysMatchFrontend(t *testing.T) {
	src, err := os.ReadFile("../../frontend/public/js/model/colours.js")
	if err != nil {
		t.Fatal(err)
	}
	var js []string
	for _, m := range regexp.MustCompile(`key: '([a-z-]+)'`).FindAllStringSubmatch(string(src), -1) {
		js = append(js, m[1])
	}
	if len(ColourKeys) != 42 || !slices.Equal(js, ColourKeys) {
		t.Fatalf("colour keys differ:\n go: %v\n js: %v", ColourKeys, js)
	}
}

func TestNormalizeModuleName(t *testing.T) {
	for in, want := range map[string]string{
		"":                 "Untitled module",
		"   ":              "Untitled module",
		"  Corner   shop ": "Corner shop",
	} {
		if got := NormalizeModuleName(in); got != want {
			t.Errorf("NormalizeModuleName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateModule(t *testing.T) {
	ok := []Rect{
		{X: 1, Y: 1, Width: 32, Height: 32, Colour: "black"},
		{X: 32, Y: 32, Width: 1, Height: 1, Colour: "white", Note: "corner"},
	}
	if errs := ValidateModule("Corner shop", 32, 32, "", "https://example.com", ok); len(errs) > 0 {
		t.Fatalf("valid module refused: %v", errs)
	}

	cases := []struct {
		name   string
		width  int
		rects  []Rect
		desc   string
		url    string
		field  string
		substr string
	}{
		{name: "too wide", width: 129, field: "width"},
		{name: "outside right", width: 32, rects: []Rect{{X: 30, Y: 1, Width: 4, Height: 1, Colour: "white"}}, field: "rectangles", substr: "inside"},
		{name: "x from 1", width: 32, rects: []Rect{{X: 0, Y: 1, Width: 1, Height: 1, Colour: "white"}}, field: "rectangles", substr: "inside"},
		{name: "zero size", width: 32, rects: []Rect{{X: 1, Y: 1, Width: 0, Height: 1, Colour: "white"}}, field: "rectangles", substr: "1 × 1"},
		{name: "unknown colour", width: 32, rects: []Rect{{X: 1, Y: 1, Width: 1, Height: 1, Colour: "pink"}}, field: "rectangles", substr: "colour"},
		{name: "long note", width: 32, rects: []Rect{{X: 1, Y: 1, Width: 1, Height: 1, Colour: "white", Note: strings.Repeat("n", 201)}}, field: "rectangles", substr: "note"},
		{name: "long description", width: 32, desc: strings.Repeat("d", 2001), field: "description"},
		{name: "bad url", width: 32, url: "javascript:alert(1)", field: "projectUrl"},
		{name: "too many", width: 32, rects: make([]Rect, MaxRectangles+1), field: "rectangles", substr: "at most"},
	}
	for _, c := range cases {
		errs := ValidateModule("M", c.width, 32, c.desc, c.url, c.rects)
		if !strings.Contains(errs[c.field], c.substr) || errs[c.field] == "" {
			t.Errorf("%s: errors = %v, want %s containing %q", c.name, errs, c.field, c.substr)
		}
	}
}
