// Package web is the HTTP layer: it serves the static frontend (tech/02) and
// the JSON API under /api (tech/03), with the security headers, the 1 MiB body
// limit and the cross-site request check from tech/01.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
)

// MaxBody is apply.build's request body limit, enforced by the app too (tech/01).
const MaxBody = 1 << 20

// Pinger is what the health check needs from the database.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Config struct {
	FrontendDir string
	TestMode    bool
	DB          Pinger    // for the health check
	Store       *db.Store // nil in tests that need no database: then only health and static files work
	Log         *slog.Logger

	// SessionAbsolute ends a session this long after sign-in (SESSION_ABSOLUTE_DAYS).
	// Zero means the default, 2 months.
	SessionAbsolute time.Duration

	// ClientIPHeader names the header the edge puts the client's address in
	// (CLIENT_IP_HEADER, e.g. X-Forwarded-For). Empty: the connection's address.
	ClientIPHeader string

	// RateLimits for sign-up and sign-in; nil means DefaultRateLimits.
	RateLimits *RateLimits

	// RateLimitClock replaces time.Now for the rate limits (tests only).
	RateLimitClock func() time.Time
}

// NewHandler returns the whole application as one http.Handler.
func NewHandler(cfg Config) http.Handler {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.SessionAbsolute <= 0 {
		cfg.SessionAbsolute = auth.DefaultSessionAbsoluteDays * 24 * time.Hour
	}

	// Cross-site protection: requests that change data must come from our own
	// pages (Origin / Sec-Fetch-Site), which replaces CSRF tokens (tech/01).
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErrorCode(w, http.StatusForbidden, "not_allowed", "cross_site", "The request didn't come from the tool's own pages.", nil)
	}))

	r := chi.NewRouter()
	r.Use(
		accessLog(cfg.Log),
		middleware.Recoverer, // a panic becomes a 500 with the stack in the log, not a dropped connection
		securityHeaders,
		cop.Handler,
		limitBody,
		middleware.GetHead, // HEAD requests are answered by the GET routes (apply.build's health check)
	)

	var a *api
	if cfg.Store != nil {
		limits := DefaultRateLimits
		if cfg.RateLimits != nil {
			limits = *cfg.RateLimits
		}
		a = &api{
			store:    cfg.Store,
			log:      cfg.Log,
			sessions: newSessionManager(cfg.Store, cfg.SessionAbsolute, cfg.Log),
			limiter:  &limiter{store: cfg.Store, log: cfg.Log, limits: limits, ipFrom: cfg.ClientIPHeader, now: cfg.RateLimitClock},
			hashing:  make(hashSlots, HashSlots),
		}
	}

	r.Route("/api", func(r chi.Router) {
		r.Use(noStore)
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeErrorCode(w, http.StatusNotFound, "not_found", "no_endpoint", "No such API endpoint.", nil)
		})
		r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			writeErrorCode(w, http.StatusMethodNotAllowed, "not_allowed", "method_not_allowed", "Method not allowed.", nil)
		})
		// The health check skips the session lookup, so it answers even with a stale cookie.
		r.Get("/health", healthHandler(cfg))
		if a != nil {
			r.Group(a.routes)
		}
	})
	if a != nil {
		// The pictures of modules and layouts, next to their pages (rule 104).
		// They need the session to know who is looking (rule 49).
		r.Group(func(r chi.Router) {
			r.Use(a.sessions.LoadAndSave, a.loadUser)
			r.Get("/m/{id}.svg", a.moduleSVG)
			r.Get("/l/{id}.svg", a.layoutSVG)
		})
	}
	r.Handle("/*", staticHandler(cfg.FrontendDir))
	return r
}

// --- API -------------------------------------------------------------------

func healthHandler(cfg Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// apply.build's check must be answered within 3 s, so the database gets 2.
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		status, dbState := http.StatusOK, "ok"
		if cfg.DB == nil || cfg.DB.Ping(ctx) != nil {
			status, dbState = http.StatusServiceUnavailable, "unreachable"
		}
		writeJSON(w, status, map[string]any{
			"status":   map[bool]string{true: "ok", false: "error"}[status == http.StatusOK],
			"database": dbState,
			"testMode": cfg.TestMode,
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) // the body is dropped automatically for HEAD
}

// writeError uses tech/03's single error shape: a machine-readable kind, a
// code the frontend shows in the member's language (the kind itself, or a
// more exact one from writeErrorCode) and an English message for logs and
// other API callers.
func writeError(w http.ResponseWriter, status int, kind, message string) {
	writeErrorCode(w, status, kind, kind, message, nil)
}

// writeErrorCode is writeError with a code more exact than the kind (such as
// module_not_found) and the values the frontend fills into its text.
func writeErrorCode(w http.ResponseWriter, status int, kind, code, message string, params map[string]int) {
	e := map[string]any{"kind": kind, "code": code, "message": message}
	if params != nil {
		e["params"] = params
	}
	writeJSON(w, status, map[string]any{"error": e})
}

// --- Static frontend ---------------------------------------------------------

// staticHandler serves files from dir. App routes that aren't files (such as
// /m/abc123) get index.html, so routing happens in the browser (tech/02).
// Paths that look like files (with an extension) but don't exist get 404, so
// a missing script isn't answered with HTML. Directories are never listed.
func staticHandler(dir string) http.Handler {
	fsys := os.DirFS(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeErrorCode(w, http.StatusMethodNotAllowed, "not_allowed", "method_not_allowed", "Method not allowed.", nil)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if serveFile(w, r, fsys, name) {
			return
		}
		if path.Ext(name) != "" {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		if !serveFile(w, r, fsys, "index.html") {
			http.Error(w, "Not found", http.StatusNotFound)
		}
	})
}

// serveFile serves one regular file with Cache-Control: no-cache and an ETag,
// so the browser re-checks each file cheaply and picks up a new release on
// the next page load (tech/02). It reports false if name isn't a regular file.
func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) bool {
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		return false
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, st.ModTime().UnixNano(), st.Size()))
	http.ServeContent(w, r, st.Name(), st.ModTime(), rs)
	return true
}

// --- Middleware --------------------------------------------------------------

// limitBody refuses bodies over MaxBody with 413, matching apply.build's limit.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > MaxBody {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "The request is over the 1 MiB limit.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, MaxBody) // also covers bodies without a length
		next.ServeHTTP(w, r)
	})
}

// securityHeaders sets the headers from tech/02 on every response.
func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; " +
		"img-src 'self' data: blob:; connect-src 'self'; " +
		"frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// accessLog logs each request. It includes the forwarding headers on purpose:
// the first technical spike needs to see what apply.build's edge sends
// (tech/04, open question about trusting forwarded client addresses).
func accessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"ms", time.Since(start).Milliseconds(),
				"remote", r.RemoteAddr,
				"x_forwarded_for", r.Header.Get("X-Forwarded-For"),
				"x_forwarded_proto", r.Header.Get("X-Forwarded-Proto"),
				"x_real_ip", r.Header.Get("X-Real-Ip"),
			)
		})
	}
}

// noStore: API answers depend on who asks, so no cache may keep them.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
