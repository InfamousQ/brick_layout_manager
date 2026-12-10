package picture

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// parse checks the picture is well-formed XML and returns its elements as
// "name attr=value …" lines, for simple assertions.
func parse(t *testing.T, svg []byte) []xml.StartElement {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(string(svg)))
	var out []xml.StartElement
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("not well-formed: %v\n%s", err, svg)
		}
		if se, ok := tok.(xml.StartElement); ok {
			out = append(out, se.Copy())
		}
	}
}

func get(se xml.StartElement, name string) (string, bool) {
	for _, a := range se.Attr {
		if a.Name.Local == name {
			return a.Value, true
		}
	}
	return "", false
}

func find(els []xml.StartElement, name, attr, value string) []xml.StartElement {
	var out []xml.StartElement
	for _, e := range els {
		if e.Name.Local != name {
			continue
		}
		if v, ok := get(e, attr); attr == "" || (ok && v == value) {
			out = append(out, e)
		}
	}
	return out
}

var en = Options{Texts: TextsFor("en")}

func shop() Module {
	return Module{
		ID: "m_shop", Name: `Corner <shop> & "café"`, OwnerID: "u_anna", OwnerName: "Anna",
		Width: 8, Height: 6, BaseStuds: true,
		Plates: []domain.Plate{
			{X: 1, Y: 1, Width: 4, Height: 2, Colour: "bright-red", Studs: true, Note: "secret note"},
			{X: 3, Y: 2, Width: 6, Height: 5, Colour: "black", Studs: false},
		},
	}
}

func TestModuleSVG(t *testing.T) {
	svg := ModuleSVG(shop(), Options{Texts: TextsFor("en"), PageURL: "https://example.com/m/m_shop"})
	els := parse(t, svg)
	s := string(svg)

	root := els[0]
	if root.Name.Local != "svg" {
		t.Fatalf("root = %s", root.Name.Local)
	}
	for attr, want := range map[string]string{"viewBox": "0 0 8 6", "width": "192", "height": "144", "data-module": "m_shop"} {
		if v, _ := get(root, attr); v != want {
			t.Errorf("svg %s = %q, want %q", attr, v, want)
		}
	}
	if strings.Contains(s, "secret note") {
		t.Error("a plate note is in the picture (rule 4)")
	}
	if !strings.Contains(s, "<title id=\"blm-title\">Corner &lt;shop&gt; &amp; &quot;café&quot;</title>") {
		t.Errorf("title not escaped:\n%s", s)
	}
	if !strings.Contains(s, "Module by Anna, 8 × 6 studs. https://example.com/m/m_shop</desc>") {
		t.Errorf("description:\n%s", s)
	}
	if u := find(els, "use", "data-module", "m_shop"); len(u) != 1 {
		t.Fatalf("placed modules = %d", len(u))
	} else if v, _ := get(u[0], "data-owner"); v != "u_anna" {
		t.Errorf("data-owner = %q", v)
	}
	// The base, then each plate: colour, edge, studs only where it has them (rules 82, 83).
	studs := find(els, "rect", "fill", "url(#blm-studs)")
	if len(studs) != 2 {
		t.Errorf("stud fills = %d, want 2 (base and the red plate)", len(studs))
	}
	if len(find(els, "rect", "fill", "#B40000")) != 1 || len(find(els, "rect", "fill", domain.EmptyHex)) != 2 {
		t.Error("plates not drawn in their colours")
	}
	// The black plate gets a light edge, the red one a dark edge.
	if !strings.Contains(s, `stroke="#FFFFFF" stroke-opacity="0.3"`) || !strings.Contains(s, `stroke="#000000" stroke-opacity="0.45"`) {
		t.Error("edge colours")
	}
	if strings.Contains(s, "style") || strings.Contains(s, "<script") {
		t.Error("the picture must use presentation attributes only")
	}
}

func TestModuleWithoutStuds(t *testing.T) {
	m := shop()
	m.BaseStuds = false
	m.Plates[0].Studs = false
	s := string(ModuleSVG(m, en))
	if strings.Contains(s, "blm-studs") {
		t.Error("no surface has studs, so the pattern isn't needed")
	}
}

func TestLayoutSVG(t *testing.T) {
	road := Module{ID: "m_road", Name: "Road", OwnerID: "u_ben", OwnerName: "Ben", Width: 32, Height: 16, BaseStuds: true}
	inner := Layout{ID: "l_inner", Name: "Inner", OwnerID: "u_ben", Width: 40, Height: 40, Items: []Item{
		{Kind: "module", Ref: "m_road", X: 1, Y: 1},
		{Kind: "module", Ref: "m_shop", X: 1, Y: 20, Rotation: 90},
	}}
	l := Layout{ID: "l_club", Name: "Club", OwnerID: "u_anna", OwnerName: "Anna", Width: 100, Height: 50, Items: []Item{
		{Kind: "module", Ref: "m_road", X: 2, Y: 3, Rotation: 0},
		{Kind: "module", Ref: "m_road", X: 40, Y: 1, Rotation: 90},
		{Kind: "module", Ref: "m_road", X: 1, Y: 20, Rotation: 180},
		{Kind: "module", Ref: "m_road", X: 60, Y: 1, Rotation: 270},
		{Kind: "layout", Ref: "l_inner", X: 61, Y: 11},
		{Kind: "module", Ref: "m_gone", X: 1, Y: 40, LastWidth: 10, LastHeight: 4, Rotation: 90},
	}}
	lib := Library{
		Modules: map[string]Module{"m_road": road, "m_shop": shop()},
		Layouts: map[string]Layout{"l_inner": inner},
	}
	svg := LayoutSVG(l, lib, Options{Texts: TextsFor("fi")})
	els := parse(t, svg)
	s := string(svg)

	if v, _ := get(els[0], "width"); v != "1000" {
		t.Errorf("width = %q: the longest side is 1000 px", v)
	}
	if v, _ := get(els[0], "data-layout"); v != "l_club" {
		t.Errorf("root data-layout = %q", v)
	}
	// Each module is defined once, however many times it's placed.
	if n := strings.Count(s, `<g id="blm-m-m_road">`); n != 1 {
		t.Errorf("road defined %d times", n)
	}
	// Turned as placed (as placeAt in js/render/layout-canvas.js).
	var transforms []string
	for _, u := range find(els, "use", "data-module", "m_road") {
		tr, _ := get(u, "transform")
		transforms = append(transforms, tr)
	}
	want := []string{
		"translate(1 2)",
		"translate(55 0) rotate(90)",
		"translate(32 35) rotate(180)",
		"translate(59 32) rotate(270)",
		"", // inside the nested layout, at its corner
	}
	if strings.Join(transforms, "|") != strings.Join(want, "|") {
		t.Errorf("transforms\n got %q\nwant %q", transforms, want)
	}
	// The nested layout is a group, so its modules are elements of their own (rule 105).
	g := find(els, "g", "data-layout", "l_inner")
	if len(g) != 1 {
		t.Fatalf("nested layout groups = %d", len(g))
	}
	if v, _ := get(g[0], "data-owner"); v != "u_ben" {
		t.Errorf("nested layout's owner = %q", v)
	}
	if len(find(els, "use", "data-owner", "u_anna")) != 1 || len(find(els, "use", "data-owner", "u_ben")) != 5 {
		t.Error("modules by owner")
	}
	// A placeholder for what isn't in the library, unnamed, in the viewer's language (rule 91).
	ph := find(els, "g", "data-unavailable", "module")
	if len(ph) != 1 {
		t.Fatalf("placeholders = %d", len(ph))
	}
	if tr, _ := get(ph[0], "transform"); tr != "translate(4 39) rotate(90)" {
		t.Errorf("placeholder transform = %q", tr)
	}
	if !strings.Contains(s, ">Ei saatavilla</text>") || strings.Contains(s, "m_gone") {
		t.Errorf("placeholder text or a hidden ID:\n%s", s)
	}
	if !strings.Contains(s, "Kokoonpano, tekijä Anna, 100 × 50 nuppia.</desc>") {
		t.Error("description in Finnish")
	}
}

func TestLayoutWithoutLibrary(t *testing.T) {
	// A layout whose items are all unavailable still draws, without module defs.
	l := Layout{ID: "l", Name: "L", Width: 10, Height: 10, Items: []Item{{Kind: "layout", Ref: "l_x", X: 1, Y: 1, LastWidth: 2, LastHeight: 2}}}
	els := parse(t, LayoutSVG(l, Library{}, en))
	if len(find(els, "g", "data-unavailable", "layout")) != 1 {
		t.Error("placeholder for a layout")
	}
	if len(find(els, "text", "", "")) != 0 {
		t.Error("a 2 × 2 placeholder is too small for its text")
	}
}

func TestEscape(t *testing.T) {
	if got := escape("a\x00b\x1Fc<'>"); got != "abc&lt;&apos;&gt;" {
		t.Errorf("escape = %q", got)
	}
}

func TestTextsFor(t *testing.T) {
	if TextsFor("de").NotAvailable != "Not available" || TextsFor("sv").NotAvailable != "Inte tillgänglig" {
		t.Error("languages")
	}
	for _, lang := range domain.Languages {
		if _, ok := texts[lang]; !ok {
			t.Errorf("no texts in %s", lang)
		}
	}
}
