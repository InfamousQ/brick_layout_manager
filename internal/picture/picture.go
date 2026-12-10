// Package picture draws modules and layouts as SVG files (rule 104): the
// picture shared by link or embedded on other sites, and shown in the module
// and layout views. It looks like the frontend's canvas drawings (ui/01,
// js/render/): a black base, the plates in drawing order with a thin edge,
// studs where the topmost surface has them (rules 82, 83); a layout's light
// surface, nested layouts on a darker one with an outline, and hatched
// "Not available" placeholders (rule 91).
//
// One SVG unit is one stud. Nothing is drawn per stud: a module is one rect
// for its base and one per plate, and studs are a pattern filling the base
// and each plate that has them, so a later plate covers the studs below it.
// Each module is drawn once, as a group in <defs>, and placed with <use>.
// Nested layouts are written out as groups, so every placed module, at any
// depth, is an element of its own carrying data-module and data-owner, which
// the layout view highlights (rule 105).
//
// The output uses presentation attributes only – no <style>, no style=""
// and no scripts – so it can be placed in a page under the app's CSP.
package picture

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// Module is what a module picture needs. Plate notes are never part of it (rule 4).
type Module struct {
	ID, Name           string
	OwnerID, OwnerName string
	Width, Height      int
	Plates             []domain.Plate
	BaseStuds          bool
}

// Item is one module or layout placed in a layout. X and Y are the top-left
// stud of the area it covers, counted from 1; it's turned clockwise by
// Rotation degrees. LastWidth and LastHeight are its unturned size when it
// was placed, used for a placeholder.
type Item struct {
	Kind, Ref             string // "module" or "layout"
	X, Y, Rotation        int
	LastWidth, LastHeight int
}

// Layout is what a layout picture needs.
type Layout struct {
	ID, Name           string
	OwnerID, OwnerName string
	Width, Height      int
	Items              []Item
}

// Library holds the modules and layouts the viewer may see, by ID. An item
// whose module or layout isn't here is drawn as a placeholder (rule 91).
type Library struct {
	Modules map[string]Module
	Layouts map[string]Layout
}

// Texts are the few words in a picture, in the viewer's language.
type Texts struct {
	NotAvailable string
	ModuleDesc   string // "Module by {name}, {width} × {height} studs."
	LayoutDesc   string
}

var texts = map[string]Texts{
	"en": {"Not available", "Module by {name}, {width} × {height} studs.", "Layout by {name}, {width} × {height} studs."},
	"fi": {"Ei saatavilla", "Moduuli, tekijä {name}, {width} × {height} nuppia.", "Kokoonpano, tekijä {name}, {width} × {height} nuppia."},
	"sv": {"Inte tillgänglig", "Modul av {name}, {width} × {height} knoppar.", "Layout av {name}, {width} × {height} knoppar."},
}

// TextsFor gives the texts in lang, English when it isn't one of the three (rule 84).
func TextsFor(lang string) Texts {
	if t, ok := texts[lang]; ok {
		return t
	}
	return texts[domain.DefaultLanguage]
}

func (t Texts) desc(pattern, name string, w, h int) string {
	return strings.NewReplacer("{name}", name, "{width}", strconv.Itoa(w), "{height}", strconv.Itoa(h)).Replace(pattern)
}

// Options for one picture.
type Options struct {
	Texts   Texts
	PageURL string // the module's or layout's page, put in the description; may be empty
}

// The look, as in the frontend (js/render/*.js).
const (
	surface        = "#FFFFFF" // a layout's area
	ink            = "#1B2A34" // outlines
	placeholderHex = "#C9CBCF" // "Not available"
	placeholderInk = "#3D4146" // its text
	edgeWidth      = 1.0 / 12  // a plate's edge: 1 px at 12 px per stud
	studRadius     = 0.3       // of a stud, in studs
	studLine       = 1.0 / 18  // a stud's edge: 1 px at 18 px per stud
	maxPixels      = 1000.0    // the longest side, in px, when nothing else sizes the picture
	maxPixelsStud  = 24.0      // … but at most this many px per stud
	maxDepth       = 16        // layouts can't loop (rule 87); this only guards the drawing
	idPrefix       = "blm-"    // ids in the file, kept apart from the page's own when placed in it
	studsPattern   = idPrefix + "studs"
	hatchPattern   = idPrefix + "hatch"
)

// ModuleSVG draws one module.
func ModuleSVG(m Module, o Options) []byte {
	d := newDrawing()
	d.addModule(m)
	var body bytes.Buffer
	body.WriteString(`<use href="#` + moduleID(m.ID) + `"` + attr("data-module", m.ID) + attr("data-owner", m.OwnerID) + "/>\n")
	desc := o.Texts.desc(o.Texts.ModuleDesc, m.OwnerName, m.Width, m.Height)
	return d.finish(m.Width, m.Height, m.Name, desc, o.PageURL, attr("data-module", m.ID), body.Bytes())
}

// LayoutSVG draws a layout with everything in it that lib holds.
func LayoutSVG(l Layout, lib Library, o Options) []byte {
	d := newDrawing()
	var body bytes.Buffer
	body.WriteString(`<rect width="` + num(float64(l.Width)) + `" height="` + num(float64(l.Height)) + `" fill="` + surface + `"/>` + "\n")
	d.items(&body, l, lib, o.Texts, 0)
	body.WriteString(outline(l.Width, l.Height, "0.18"))
	desc := o.Texts.desc(o.Texts.LayoutDesc, l.OwnerName, l.Width, l.Height)
	return d.finish(l.Width, l.Height, l.Name, desc, o.PageURL, attr("data-layout", l.ID), body.Bytes())
}

// drawing collects the <defs> a picture needs while its body is written.
type drawing struct {
	defs    bytes.Buffer
	modules map[string]bool
	studs   bool
	hatch   bool
}

func newDrawing() *drawing { return &drawing{modules: map[string]bool{}} }

func moduleID(id string) string { return idPrefix + "m-" + id }

// addModule defines a module once, at (0, 0), unturned.
func (d *drawing) addModule(m Module) {
	if d.modules[m.ID] {
		return
	}
	d.modules[m.ID] = true
	b := &d.defs
	w, h := float64(m.Width), float64(m.Height)
	b.WriteString(`<g id="` + moduleID(m.ID) + `">` + "\n")
	b.WriteString(rect(0, 0, w, h, `fill="`+domain.EmptyHex+`"`))
	if m.BaseStuds {
		b.WriteString(rect(0, 0, w, h, `fill="url(#`+studsPattern+`)"`))
		d.studs = true
	}
	for _, p := range m.Plates {
		// Studs are counted from 1 (rule 10); plates stay inside the module.
		x, y := float64(p.X-1), float64(p.Y-1)
		pw := math.Min(float64(p.Width), w-x)
		ph := math.Min(float64(p.Height), h-y)
		if pw <= 0 || ph <= 0 {
			continue
		}
		hex := domain.ColourHex(p.Colour)
		b.WriteString(rect(x, y, pw, ph, `fill="`+hex+`"`))
		if pw > edgeWidth && ph > edgeWidth {
			b.WriteString(rect(x+edgeWidth/2, y+edgeWidth/2, pw-edgeWidth, ph-edgeWidth,
				`fill="none" stroke-width="`+num(edgeWidth)+`" `+edgeColour(hex)))
		}
		if p.Studs {
			b.WriteString(rect(x, y, pw, ph, `fill="url(#`+studsPattern+`)"`))
			d.studs = true
		}
	}
	b.WriteString("</g>\n")
}

// items writes a layout's items in drawing order, the first at the bottom.
func (d *drawing) items(b *bytes.Buffer, l Layout, lib Library, t Texts, depth int) {
	for _, it := range l.Items {
		var w, h int
		var mod Module
		var nested Layout
		available := false
		switch it.Kind {
		case "module":
			mod, available = lib.Modules[it.Ref]
			w, h = mod.Width, mod.Height
		case "layout":
			nested, available = lib.Layouts[it.Ref]
			w, h = nested.Width, nested.Height
		}
		if !available {
			w, h = it.LastWidth, it.LastHeight
		}
		if w <= 0 || h <= 0 {
			continue
		}
		tr := placeAt(it.X-1, it.Y-1, w, h, it.Rotation)
		switch {
		case !available:
			d.hatch = true
			b.WriteString(`<g` + tr + ` data-unavailable="` + it.Kind + `">` + "\n")
			b.WriteString(rect(0, 0, float64(w), float64(h), `fill="`+placeholderHex+`"`))
			b.WriteString(rect(0, 0, float64(w), float64(h), `fill="url(#`+hatchPattern+`)"`))
			b.WriteString(label(t.NotAvailable, w, h))
			b.WriteString("</g>\n")
		case it.Kind == "module":
			d.addModule(mod)
			b.WriteString(`<use href="#` + moduleID(mod.ID) + `"` + tr + attr("data-module", mod.ID) + attr("data-owner", mod.OwnerID) + "/>\n")
		default:
			b.WriteString(`<g` + tr + attr("data-layout", nested.ID) + attr("data-owner", nested.OwnerID) + ">\n")
			b.WriteString(rect(0, 0, float64(w), float64(h), `fill="`+ink+`" fill-opacity="0.07"`))
			if depth < maxDepth {
				d.items(b, nested, lib, t, depth+1)
			}
			b.WriteString(outline(w, h, "0.45"))
			b.WriteString("</g>\n")
		}
	}
}

// finish wraps the body in the <svg> element with its title, description and defs.
func (d *drawing) finish(w, h int, title, desc, pageURL, rootData string, body []byte) []byte {
	var b bytes.Buffer
	scale := math.Min(maxPixelsStud, maxPixels/float64(max(w, h)))
	pw := max(1, int(math.Round(float64(w)*scale)))
	ph := max(1, int(math.Round(float64(h)*scale)))
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d"`, w, h, pw, ph)
	b.WriteString(` role="img" aria-labelledby="` + idPrefix + `title" aria-describedby="` + idPrefix + `desc"` + rootData + ">\n")
	b.WriteString(`<title id="` + idPrefix + `title">` + escape(title) + "</title>\n")
	if pageURL != "" {
		desc += " " + pageURL
	}
	b.WriteString(`<desc id="` + idPrefix + `desc">` + escape(desc) + "</desc>\n")
	b.WriteString("<defs>\n")
	if d.studs {
		// One stud per tile, in the coordinates of whatever it fills, so the
		// studs line up with each module's grid however it's placed.
		b.WriteString(`<pattern id="` + studsPattern + `" width="1" height="1" patternUnits="userSpaceOnUse">` +
			`<circle cx="0.5" cy="0.5" r="` + num(studRadius) + `" fill="#FFFFFF" fill-opacity="0.1" stroke="#000000" stroke-opacity="0.18" stroke-width="` + num(studLine) + `"/>` +
			"</pattern>\n")
	}
	if d.hatch {
		b.WriteString(`<pattern id="` + hatchPattern + `" width="2" height="2" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">` +
			`<rect width="0.12" height="2" fill="#000000" fill-opacity="0.14"/></pattern>` + "\n")
	}
	b.Write(d.defs.Bytes())
	b.WriteString("</defs>\n")
	b.Write(body)
	b.WriteString("</svg>\n")
	return b.Bytes()
}

// placeAt is the transform that puts an item of unturned size w × h, turned
// clockwise by rotation, with the top-left corner of the area it covers at
// (x, y) – as placeAt in js/render/layout-canvas.js.
func placeAt(x, y, w, h, rotation int) string {
	switch rotation {
	case 90:
		return fmt.Sprintf(` transform="translate(%d %d) rotate(90)"`, x+h, y)
	case 180:
		return fmt.Sprintf(` transform="translate(%d %d) rotate(180)"`, x+w, y+h)
	case 270:
		return fmt.Sprintf(` transform="translate(%d %d) rotate(270)"`, x, y+w)
	}
	if x == 0 && y == 0 {
		return ""
	}
	return fmt.Sprintf(` transform="translate(%d %d)"`, x, y)
}

// outline is a 1 px line just inside a w × h area at any size.
func outline(w, h int, opacity string) string {
	return rect(0, 0, float64(w), float64(h),
		`fill="none" stroke="`+ink+`" stroke-opacity="`+opacity+`" stroke-width="1" vector-effect="non-scaling-stroke"`)
}

// label is the placeholder's text, as large as fits, left out when it can't
// be read anyway.
func label(text string, w, h int) string {
	n := float64(max(1, utf8.RuneCountInString(text)))
	size := math.Min(math.Min(float64(h)*0.35, float64(w)*0.9/(n*0.6)), 3)
	if size < 0.6 {
		return ""
	}
	return `<text x="` + num(float64(w)/2) + `" y="` + num(float64(h)/2) + `" text-anchor="middle" dominant-baseline="central"` +
		` font-family="system-ui, sans-serif" font-weight="600" font-size="` + num(size) + `" fill="` + placeholderInk + `">` +
		escape(text) + "</text>\n"
}

func rect(x, y, w, h float64, rest string) string {
	var b strings.Builder
	b.WriteString("<rect")
	if x != 0 {
		b.WriteString(` x="` + num(x) + `"`)
	}
	if y != 0 {
		b.WriteString(` y="` + num(y) + `"`)
	}
	b.WriteString(` width="` + num(w) + `" height="` + num(h) + `" ` + rest + "/>\n")
	return b.String()
}

// num writes a length with at most 4 decimals.
func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*10000)/10000, 'f', -1, 64)
}

func attr(name, value string) string {
	return " " + name + `="` + escape(value) + `"`
}

// escape makes text safe inside XML text and double-quoted attributes.
func escape(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\'':
			b.WriteString("&apos;")
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteRune(r)
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF || r == utf8.RuneError:
			// Not allowed in XML: left out.
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// edgeColour: a dark edge on light and mid colours, a light one on very dark
// colours (as edgeColour in js/render/plates.js).
func edgeColour(hex string) string {
	if luminance(hex) < 0.07 {
		return `stroke="#FFFFFF" stroke-opacity="0.3"`
	}
	return `stroke="#000000" stroke-opacity="0.45"`
}

// luminance of a #RRGGBB colour (WCAG).
func luminance(hex string) float64 {
	lin := func(i int) float64 {
		n, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		v := float64(n) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	if len(hex) != 7 {
		return 1
	}
	return 0.2126*lin(1) + 0.7152*lin(3) + 0.0722*lin(5)
}
