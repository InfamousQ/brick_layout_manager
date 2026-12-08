package web

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The frontend's texts (rule 84, tech/02) live in js/i18n/{en,fi,sv}.js. There
// is no JavaScript test runner (no Node, tech/04), so these checks run here:
// every language has the same keys, every key the code asks for exists, and
// every error code the API sends has a text.

const jsDir = "../../frontend/public/js"

var textKey = regexp.MustCompile(`(?m)^\s*'([A-Za-z0-9_./-]+)':`)

func textKeys(t *testing.T, lang string) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(jsDir, "i18n", lang+".js"))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, m := range textKey.FindAllStringSubmatch(string(src), -1) {
		keys = append(keys, m[1])
	}
	if len(keys) == 0 {
		t.Fatalf("%s.js: no texts found", lang)
	}
	return keys
}

func TestTextsSameInEveryLanguage(t *testing.T) {
	en := textKeys(t, "en")
	for i, k := range en {
		if slices.Contains(en[:i], k) {
			t.Errorf("en.js: %q twice", k)
		}
	}
	for _, lang := range []string{"fi", "sv"} {
		keys := textKeys(t, lang)
		for _, k := range en {
			if !slices.Contains(keys, k) {
				t.Errorf("%s.js lacks %q", lang, k)
			}
		}
		for _, k := range keys {
			if !slices.Contains(en, k) {
				t.Errorf("%s.js has %q, which en.js doesn't", lang, k)
			}
		}
	}
}

func TestTextsUsedExist(t *testing.T) {
	en := textKeys(t, "en")
	used := regexp.MustCompile(`\btn?\('([A-Za-z0-9_./-]+)'`)
	err := filepath.WalkDir(jsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range used.FindAllStringSubmatch(string(src), -1) {
			if !slices.Contains(en, m[1]) {
				t.Errorf("%s asks for %q, which en.js lacks", p, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Codes sent by the API (tech/03) and shown by the frontend as error.<code>
// and field.<code>.
func TestErrorCodesHaveTexts(t *testing.T) {
	en := textKeys(t, "en")
	read := func(glob string) string {
		files, _ := filepath.Glob(glob)
		var b strings.Builder
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(src)
		}
		return b.String()
	}

	web := read("*.go")
	codes := map[string]bool{"check_fields": true, "server_error": true}
	for _, re := range []string{`writeError\(w, [^,]+, "(\w+)"`, `writeErrorCode\(w, [^,]+, "\w+", "(\w+)"`} {
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(web, -1) {
			codes[m[1]] = true
		}
	}
	delete(codes, "too_many_attempts") // worded from its minutes: error.tooMany*
	if len(codes) < 10 {
		t.Fatalf("only %d error codes found: the patterns need updating", len(codes))
	}
	for c := range codes {
		if !slices.Contains(en, "error."+c) {
			t.Errorf("en.js lacks error.%s", c)
		}
	}

	domain := read("../domain/*.go")
	fields := 0
	for _, re := range []string{`Code: "(\w+)"`, `fieldErr\("(\w+)"`, `return "(plate_\w+)"`, `ItemError\("(\w+)"`, `Item\w+ += "(\w+)"`} {
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(domain, -1) {
			fields++
			if !slices.Contains(en, "field."+m[1]) {
				t.Errorf("en.js lacks field.%s", m[1])
			}
		}
	}
	if fields < 15 {
		t.Fatalf("only %d field codes found: the patterns need updating", fields)
	}
}
