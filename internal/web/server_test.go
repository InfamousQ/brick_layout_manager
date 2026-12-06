package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

const indexHTML = "<!doctype html><title>index</title>"

// newTestHandler builds the app over a temporary frontend folder. A file
// outside that folder (secret.txt) must never be served.
func newTestHandler(t *testing.T, db Pinger) http.Handler {
	t.Helper()
	root := t.TempDir()
	public := filepath.Join(root, "public")
	write := func(name, body string) {
		p := filepath.Join(public, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", indexHTML)
	write("css/app.css", "body{}")
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("TOP-SECRET-CONTENT"), 0o644); err != nil {
		t.Fatal(err)
	}
	return NewHandler(Config{FrontendDir: public, TestMode: true, DB: db})
}

func do(h http.Handler, method, target string, mod func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestStaticFiles(t *testing.T) {
	h := newTestHandler(t, fakeDB{})

	tests := []struct {
		name, path string
		status     int
		body       string // expected body; "" = don't check
	}{
		{"root serves index", "/", 200, indexHTML},
		{"file", "/css/app.css", 200, "body{}"},
		{"app route falls back to index", "/m/abc123", 200, indexHTML},
		{"directory is not listed", "/css/", 200, indexHTML},
		{"missing file with extension is 404", "/js/missing.js", 404, ""},
		// The static handler cleans the path itself (/../x → /x), so nothing
		// outside the folder can be reached.
		{"no escape from the folder", "/../secret.txt", 404, ""},
		{"no escape, cleaned path", "/secret.txt", 404, ""},
		{"no escape, encoded", "/%2e%2e/secret.txt", 404, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(h, "GET", tc.path, nil)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.body != "" && rec.Body.String() != tc.body {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tc.body)
			}
			if strings.Contains(rec.Body.String(), "TOP-SECRET-CONTENT") {
				t.Fatal("served a file from outside the frontend folder")
			}
		})
	}
}

func TestCachingHeaders(t *testing.T) {
	h := newTestHandler(t, fakeDB{})
	rec := do(h, "GET", "/css/app.css", nil)
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q", got)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	rec = do(h, "GET", "/css/app.css", func(r *http.Request) { r.Header.Set("If-None-Match", etag) })
	if rec.Code != http.StatusNotModified {
		t.Fatalf("revalidation status = %d, want 304", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newTestHandler(t, fakeDB{})
	for _, p := range []string{"/", "/api/health", "/api/nope"} {
		rec := do(h, "GET", p, nil)
		if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "script-src 'self'") {
			t.Errorf("%s: missing CSP", p)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: missing nosniff", p)
		}
	}
}

func TestHealth(t *testing.T) {
	ok := newTestHandler(t, fakeDB{})
	rec := do(ok, "GET", "/api/health", nil)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Status   string `json:"status"`
		Database string `json:"database"`
		TestMode bool   `json:"testMode"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.Database != "ok" || !body.TestMode {
		t.Fatalf("body = %+v", body)
	}

	// apply.build's check is a HEAD request: 2xx with no body. A real server
	// is needed here, because only it drops the body of a HEAD response.
	srv := httptest.NewServer(ok)
	defer srv.Close()
	resp, err := http.Head(srv.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || n != 0 {
		t.Fatalf("HEAD: status = %d, body length = %d", resp.StatusCode, n)
	}

	down := newTestHandler(t, fakeDB{err: errors.New("down")})
	if rec := do(down, "GET", "/api/health", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("database down: status = %d, want 503", rec.Code)
	}
}

func TestUnknownAPIEndpoint(t *testing.T) {
	h := newTestHandler(t, fakeDB{})
	rec := do(h, "GET", "/api/nope", nil)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"kind":"not_found"`) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestBodyLimit(t *testing.T) {
	h := newTestHandler(t, fakeDB{})
	rec := do(h, "POST", "/api/anything", func(r *http.Request) {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.ContentLength = MaxBody + 1
	})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestCrossSiteRequestRefused(t *testing.T) {
	h := newTestHandler(t, fakeDB{})
	rec := do(h, "POST", "/api/anything", func(r *http.Request) {
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"kind":"not_allowed"`) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	// Same-origin requests pass the check (and reach the API's 404).
	rec = do(h, "POST", "/api/anything", func(r *http.Request) {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("same-origin: status = %d, want 404", rec.Code)
	}
}
