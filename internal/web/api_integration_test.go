package web

// Integration tests: the real handler, a real PostgreSQL and HTTPS (so Secure
// cookies behave as in a browser). They run when TEST_DATABASE_URL points at a
// PostgreSQL server where the user may create databases; each test gets a
// fresh database that is dropped afterwards. See README.md.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/seed"
)

type env struct {
	srv   *httptest.Server
	pool  *pgxpool.Pool
	store *db.Store
}

func newEnv(t *testing.T, withDemoData bool, options ...func(*Config)) *env {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	name := "blm_test_" + strings.ToLower(rand.Text()[:12])
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		admin.Close(ctx)
	})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(pool)
	if withDemoData {
		if err := seed.Run(ctx, store, log); err != nil {
			t.Fatal(err)
		}
	}
	// No rate limits unless a test sets them: every test signs up from 127.0.0.1.
	hcfg := Config{FrontendDir: t.TempDir(), DB: store, Store: store, Log: log, RateLimits: &RateLimits{}}
	for _, o := range options {
		o(&hcfg)
	}
	srv := httptest.NewTLSServer(NewHandler(hcfg))
	t.Cleanup(srv.Close)
	return &env{srv: srv, pool: pool, store: store}
}

// browser is a client with its own cookie jar, like one browser.
func (e *env) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Transport: e.srv.Client().Transport, Jar: jar}
}

type result struct {
	status int
	body   map[string]any
	resp   *http.Response
}

func (e *env) call(t *testing.T, c *http.Client, method, path string, body any) result {
	t.Helper()
	return e.callWith(t, c, nil, method, path, body)
}

// callWith sends extra headers, such as X-Forwarded-For for a client address.
func (e *env) callWith(t *testing.T, c *http.Client, headers map[string]string, method, path string, body any) result {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s %s: not JSON: %s", method, path, raw)
		}
	}
	return result{status: resp.StatusCode, body: out, resp: resp}
}

func (r result) errorKind() string {
	e, _ := r.body["error"].(map[string]any)
	k, _ := e["kind"].(string)
	return k
}

// fieldError returns the code of a field's error ("" if none), checking it
// has the English message too (tech/03).
func (r result) fieldError(field string) string {
	e, _ := r.body["error"].(map[string]any)
	f, _ := e["fields"].(map[string]any)
	fe, _ := f[field].(map[string]any)
	code, _ := fe["code"].(string)
	if msg, _ := fe["message"].(string); code != "" && msg == "" {
		return ""
	}
	return code
}

func (r result) errorCode() string {
	e, _ := r.body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func (r result) user() map[string]any {
	u, _ := r.body["user"].(map[string]any)
	return u
}

func sessionCookie(resp *http.Response) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == cookieName {
			return c
		}
	}
	return nil
}

func signUpBody(email, name string) map[string]string {
	return map[string]string{"email": email, "displayName": name, "password": "a long password"}
}

func TestSignUpSignInSignOut(t *testing.T) {
	e := newEnv(t, false)
	b := e.browser()

	// The first account becomes admin (rule 28) and is signed in.
	r := e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("First@Example.com ", "First Member"))
	if r.status != 201 {
		t.Fatalf("sign-up: %d %v", r.status, r.body)
	}
	if got := r.user()["email"]; got != "first@example.com" {
		t.Errorf("email not normalised: %v", got)
	}
	if roles := r.user()["roles"].([]any); len(roles) != 2 || roles[1] != "admin" {
		t.Errorf("first account roles = %v", roles)
	}
	c := sessionCookie(r.resp)
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || len(c.Value) != 43 {
		t.Fatalf("session cookie = %+v", c)
	}
	if r := e.call(t, b, "GET", "/api/me", nil); r.user()["displayName"] != "First Member" {
		t.Fatalf("me after sign-up = %v", r.body)
	}

	// The session is in PostgreSQL under the cookie's token (tech/01).
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE token = $1`, c.Value); n != 1 {
		t.Fatalf("sessions with the cookie's token: %d", n)
	}

	// The second account is a plain member.
	other := e.browser()
	r = e.call(t, other, "POST", "/api/auth/sign-up", signUpBody("second@example.com", "Second"))
	if roles := r.user()["roles"].([]any); len(roles) != 1 {
		t.Errorf("second account roles = %v", roles)
	}

	// Taken email, taken display name (ignoring case), invalid input.
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("FIRST@example.com", "Someone")); r.status != 409 || r.fieldError("email") == "" {
		t.Errorf("taken email: %d %v", r.status, r.body)
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("x@example.com", "first MEMBER")); r.status != 409 || r.fieldError("displayName") == "" {
		t.Errorf("taken display name: %d %v", r.status, r.body)
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", map[string]string{"email": "bad", "displayName": "x", "password": "short"}); r.status != 400 || r.fieldError("password") == "" {
		t.Errorf("invalid input: %d %v", r.status, r.body)
	}

	// Sign out ends the session; the old token no longer works.
	if r := e.call(t, b, "POST", "/api/auth/sign-out", nil); r.status != 204 {
		t.Fatalf("sign-out: %d", r.status)
	} else if c := sessionCookie(r.resp); c == nil || c.MaxAge >= 0 {
		t.Fatalf("sign-out didn't clear the cookie: %+v", c)
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE token = $1`, c.Value); n != 0 {
		t.Fatal("sign-out left the session in the database")
	}
	if r := e.call(t, b, "GET", "/api/me", nil); r.user() != nil {
		t.Fatal("still signed in after sign-out")
	}
	replay := e.browser()
	replay.Jar.SetCookies(mustURL(e.srv.URL), []*http.Cookie{{Name: cookieName, Value: c.Value}})
	if r := e.call(t, replay, "GET", "/api/me", nil); r.user() != nil {
		t.Fatal("a signed-out token still works")
	}

	// Wrong password and unknown email get the same answer.
	wrong := e.call(t, b, "POST", "/api/auth/sign-in", map[string]string{"email": "first@example.com", "password": "wrong password"})
	unknown := e.call(t, b, "POST", "/api/auth/sign-in", map[string]string{"email": "nobody@example.com", "password": "wrong password"})
	if wrong.status != 401 || unknown.status != 401 || wrong.errorKind() != unknown.errorKind() {
		t.Fatalf("wrong: %d %v, unknown: %d %v", wrong.status, wrong.body, unknown.status, unknown.body)
	}

	// Signing in gives a new token.
	r = e.call(t, b, "POST", "/api/auth/sign-in", map[string]string{"email": "first@example.com", "password": "a long password"})
	if r.status != 200 || sessionCookie(r.resp) == nil || sessionCookie(r.resp).Value == c.Value {
		t.Fatalf("sign-in: %d %v", r.status, r.body)
	}
	first := sessionCookie(r.resp).Value

	// Signing in again (here as someone else) replaces the browser's session:
	// new token, the old one deleted (no session fixation).
	r = e.call(t, b, "POST", "/api/auth/sign-in", map[string]string{"email": "second@example.com", "password": "a long password"})
	if r.status != 200 || sessionCookie(r.resp).Value == first {
		t.Fatalf("second sign-in: %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE token = $1`, first); n != 0 {
		t.Fatal("the previous session survived a new sign-in")
	}
	if r := e.call(t, b, "GET", "/api/me", nil); r.user()["displayName"] != "Second" {
		t.Fatalf("me after switching = %v", r.body)
	}
}

func TestSessionLifetime(t *testing.T) {
	e := newEnv(t, false)
	b := e.browser()
	e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	ctx := context.Background()

	// Every use extends the idle limit to 30 days, with a fresh cookie.
	e.pool.Exec(ctx, `UPDATE sessions SET expiry = now() + interval '1 day'`)
	r := e.call(t, b, "GET", "/api/me", nil)
	if r.user() == nil || sessionCookie(r.resp) == nil {
		t.Fatal("session not extended")
	}
	if idle, _ := e.sessionDays(t); idle < 29.99 {
		t.Fatalf("expiry not extended: %.2f days left", idle)
	}

	// Unused past the idle limit: refused, and the cookie is cleared.
	e.pool.Exec(ctx, `UPDATE sessions SET expiry = now() - interval '1 second'`)
	r = e.call(t, b, "GET", "/api/me", nil)
	if r.user() != nil {
		t.Fatal("an expired session still works")
	}
	if c := sessionCookie(r.resp); c == nil || c.MaxAge >= 0 {
		t.Fatalf("cookie not cleared after expiry: %+v", c)
	}

	// Blocking signs the member out at once.
	e.call(t, b, "POST", "/api/auth/sign-in", map[string]string{"email": "a@example.com", "password": "a long password"})
	e.pool.Exec(ctx, `UPDATE users SET status = 'blocked'`)
	r = e.call(t, b, "GET", "/api/me", nil)
	if r.user() != nil {
		t.Fatal("blocked user still signed in")
	}
	if c := sessionCookie(r.resp); c == nil || c.MaxAge >= 0 {
		t.Fatalf("blocked user's cookie not cleared: %+v", c)
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE expiry > now()`); n != 0 {
		t.Fatalf("blocked user's session still stored (%d)", n)
	}
}

// sessionDays reads the only session: days until it expires (the idle limit,
// capped by the absolute one) and until its absolute limit, which scs keeps
// inside the session data.
func (e *env) sessionDays(t *testing.T) (expiry, absolute float64) {
	t.Helper()
	var data []byte
	var expires time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT data, expiry FROM sessions`).Scan(&data, &expires); err != nil {
		t.Fatal(err)
	}
	deadline, _, err := scs.GobCodec{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	day := 24 * time.Hour
	return float64(time.Until(expires)) / float64(day), float64(time.Until(deadline)) / float64(day)
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAbsoluteLimitDefaultsToTwoMonths(t *testing.T) {
	e := newEnv(t, false)
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	idle, absolute := e.sessionDays(t)
	if absolute < 59.99 || absolute > 60.01 {
		t.Errorf("absolute limit = %.2f days, want 60", absolute)
	}
	if idle < 29.99 || idle > 30.01 {
		t.Errorf("idle limit = %.2f days, want 30", idle)
	}
}

func TestAbsoluteLimitFromConfig(t *testing.T) {
	// Shorter than the 30-day idle limit: the session and its cookie end with it,
	// and using the session doesn't move it.
	e := newEnv(t, false, func(c *Config) { c.SessionAbsolute = 7 * 24 * time.Hour })
	b := e.browser()
	r := e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	if c := sessionCookie(r.resp); c == nil || c.MaxAge > 7*86400+1 {
		t.Errorf("cookie outlives the session: %+v", c)
	}
	e.call(t, b, "GET", "/api/me", nil)
	idle, absolute := e.sessionDays(t)
	if absolute < 6.99 || absolute > 7.01 || idle > absolute+0.0001 {
		t.Errorf("idle %.2f, absolute %.2f days; want both 7", idle, absolute)
	}
}

func TestAbsoluteLimitEndsSession(t *testing.T) {
	e := newEnv(t, false, func(c *Config) { c.SessionAbsolute = 2 * time.Second })
	b := e.browser()
	e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	if r := e.call(t, b, "GET", "/api/me", nil); r.user() == nil {
		t.Fatal("not signed in")
	}
	time.Sleep(2100 * time.Millisecond)
	if r := e.call(t, b, "GET", "/api/me", nil); r.user() != nil {
		t.Fatal("still signed in after the absolute limit")
	}
}

func TestEndUserSessions(t *testing.T) {
	// For blocking, password reset and account deletion (tech/01): all of one
	// member's sessions end, on every device; other members stay signed in.
	e := newEnv(t, false)
	phone, laptop, other := e.browser(), e.browser(), e.browser()
	r := e.call(t, phone, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	id := r.user()["id"].(string)
	e.call(t, laptop, "POST", "/api/auth/sign-in", map[string]string{"email": "a@example.com", "password": "a long password"})
	e.call(t, other, "POST", "/api/auth/sign-up", signUpBody("b@example.com", "Member B"))

	sm := newSessionManager(e.store, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := endUserSessions(context.Background(), sm, id); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]*http.Client{"phone": phone, "laptop": laptop} {
		if r := e.call(t, c, "GET", "/api/me", nil); r.user() != nil {
			t.Errorf("%s still signed in", name)
		}
	}
	if r := e.call(t, other, "GET", "/api/me", nil); r.user()["displayName"] != "Member B" {
		t.Error("another member was signed out")
	}
}

func TestProfileUpdate(t *testing.T) {
	e := newEnv(t, false)
	b := e.browser()
	if r := e.call(t, b, "PATCH", "/api/me", map[string]string{"bio": "x"}); r.status != 401 {
		t.Fatalf("signed out: %d", r.status)
	}
	e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("b@example.com", "Member B"))

	r := e.call(t, b, "PATCH", "/api/me", map[string]string{"bio": "Line 1\r\nLine 2", "websiteUrl": "https://example.com"})
	if r.status != 200 || r.user()["bio"] != "Line 1\nLine 2" || r.user()["websiteUrl"] != "https://example.com" {
		t.Fatalf("update: %d %v", r.status, r.body)
	}
	if r := e.call(t, b, "PATCH", "/api/me", map[string]string{"websiteUrl": "javascript:alert(1)"}); r.status != 400 || r.fieldError("websiteUrl") == "" {
		t.Errorf("bad URL: %d %v", r.status, r.body)
	}
	if r := e.call(t, b, "PATCH", "/api/me", map[string]string{"displayName": "member b"}); r.status != 409 {
		t.Errorf("taken name: %d %v", r.status, r.body)
	}
	if r := e.call(t, b, "PATCH", "/api/me", map[string]any{"role": "admin"}); r.status != 400 {
		t.Errorf("unknown field accepted: %d", r.status)
	}
}

// The member's language (rule 84): chosen at sign-up, changed in the
// account, and used for the names the server makes.
func TestLanguage(t *testing.T) {
	e := newEnv(t, false)
	b := e.browser()
	body := signUpBody("fi@example.com", "Suomi")
	body["language"] = "fi"
	if r := e.call(t, b, "POST", "/api/auth/sign-up", body); r.status != 201 || r.user()["language"] != "fi" {
		t.Fatalf("sign-up in Finnish: %d %v", r.status, r.body)
	}
	other := signUpBody("de@example.com", "Deutsch")
	other["language"] = "de" // unknown: English, not refused
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", other); r.status != 201 || r.user()["language"] != "en" {
		t.Fatalf("sign-up with an unknown language: %d %v", r.status, r.body)
	}

	r := e.call(t, b, "POST", "/api/modules", map[string]any{"name": "", "width": 8, "height": 8})
	if r.status != 201 || r.module()["name"] != "Nimetön moduuli" {
		t.Fatalf("untitled in Finnish: %d %v", r.status, r.body)
	}
	id := r.module()["id"].(string)
	if r := e.call(t, b, "POST", "/api/modules/"+id+"/duplicate", nil); r.status != 201 || r.module()["name"] != "Nimetön moduuli (kopio)" {
		t.Errorf("copy in Finnish: %d %v", r.status, r.body)
	}

	if r := e.call(t, b, "PATCH", "/api/me", map[string]string{"language": "sv"}); r.status != 200 || r.user()["language"] != "sv" || r.user()["displayName"] != "Suomi" {
		t.Fatalf("change to Swedish: %d %v", r.status, r.body)
	}
	if r := e.call(t, b, "GET", "/api/me", nil); r.user()["language"] != "sv" {
		t.Errorf("language not kept: %v", r.body)
	}
	if r := e.call(t, b, "PATCH", "/api/me", map[string]string{"language": "de"}); r.status != 400 || r.fieldError("language") != "language_invalid" {
		t.Errorf("unknown language: %d %v", r.status, r.body)
	}

	// An account from before languages has none (null) until one is saved;
	// a profile change doesn't give it one.
	old := e.browser()
	e.call(t, old, "POST", "/api/auth/sign-up", signUpBody("old@example.com", "Old Member"))
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET language = NULL WHERE email = 'old@example.com'`); err != nil {
		t.Fatal(err)
	}
	if r := e.call(t, old, "PATCH", "/api/me", map[string]string{"bio": "Hi"}); r.status != 200 || r.user()["language"] != nil {
		t.Errorf("old account after a profile change: %d %v", r.status, r.body)
	}
	if r := e.call(t, old, "PATCH", "/api/me", map[string]string{"language": "fi"}); r.user()["language"] != "fi" {
		t.Errorf("old account choosing Finnish: %v", r.body)
	}
}

// Errors carry a code the frontend translates (tech/03); kinds with several
// meanings get a more exact one.
func TestErrorCodes(t *testing.T) {
	e := newEnv(t, false)
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("admin@example.com", "First")) // the admin (rule 28)
	b := e.browser()
	e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	cases := []struct {
		method, path string
		body         any
		status       int
		code         string
	}{
		{"GET", "/api/modules/m_missing", nil, 404, "module_not_found"},
		{"GET", "/api/profiles/u_missing", nil, 404, "member_not_found"},
		{"GET", "/api/nothing-here", nil, 404, "no_endpoint"},
		{"GET", "/api/admin/users", nil, 403, "admins_only"},
		{"PATCH", "/api/me", map[string]string{"bio": strings.Repeat("b", 2001)}, 400, "check_fields"},
	}
	for _, c := range cases {
		if r := e.call(t, b, c.method, c.path, c.body); r.status != c.status || r.errorCode() != c.code {
			t.Errorf("%s %s: %d %q, want %d %q", c.method, c.path, r.status, r.errorCode(), c.status, c.code)
		}
	}
	r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", map[string]string{"email": "a@example.com", "password": "wrong password"})
	if r.status != 401 || r.errorCode() != "wrong_credentials" {
		t.Errorf("wrong password: %d %v", r.status, r.body)
	}
	if r := e.call(t, b, "PATCH", "/api/me", map[string]string{"bio": strings.Repeat("b", 2001)}); r.fieldError("bio") != "too_long" {
		t.Errorf("long bio: %v", r.body)
	} else if p := r.body["error"].(map[string]any)["fields"].(map[string]any)["bio"].(map[string]any)["params"].(map[string]any); p["max"] != float64(2000) {
		t.Errorf("long bio params: %v", p)
	}
}

func TestGalleryProfilesAndModules(t *testing.T) {
	e := newEnv(t, true)
	visitor := e.browser()

	names := func(r result) []string {
		var out []string
		for _, m := range r.body["modules"].([]any) {
			out = append(out, m.(map[string]any)["name"].(string))
		}
		return out
	}

	// Public, non-empty modules of active members, newest first, no notes.
	r := e.call(t, visitor, "GET", "/api/gallery", nil)
	got := strings.Join(names(r), ", ")
	if got != "Corner shop, Town park, Straight road, River bend, Train station, Farm field" {
		t.Fatalf("gallery = %s", got)
	}
	if strings.Contains(mustJSON(r.body), `"note"`) {
		t.Fatal("gallery contains plate notes")
	}
	if r.body["nextOffset"] != nil {
		t.Errorf("nextOffset = %v", r.body["nextOffset"])
	}

	// Demo layouts (rule 93): public ones newest first, the hidden draft left out;
	// the nested Town centre and its modules come with the library.
	r = e.call(t, visitor, "GET", "/api/gallery/layouts", nil)
	var layoutNames []string
	for _, l := range r.body["layouts"].([]any) {
		layoutNames = append(layoutNames, l.(map[string]any)["name"].(string))
	}
	if strings.Join(layoutNames, ", ") != "Club layout 2027, Town centre" || len(r.library("layouts")) != 1 || len(r.library("modules")) != 6 {
		t.Errorf("layout gallery = %v, library %v", layoutNames, r.body["library"])
	}
	if strings.Contains(mustJSON(r.body), `"note"`) {
		t.Error("layout gallery contains plate notes")
	}

	// Search by module name and by owner, ignoring case; wildcards are literal.
	for q, want := range map[string]string{
		"RIVER": "River bend", "ben builder": "Corner shop, Straight road", "%": "", "secret": "", "spam": "",
	} {
		r := e.call(t, visitor, "GET", "/api/gallery?q="+urlQuery(q), nil)
		if got := strings.Join(names(r), ", "); got != want {
			t.Errorf("q=%q: %s, want %s", q, got, want)
		}
	}

	// Find the demo members' IDs through the gallery.
	ids := map[string]string{}
	for _, m := range e.call(t, visitor, "GET", "/api/gallery", nil).body["modules"].([]any) {
		o := m.(map[string]any)["owner"].(map[string]any)
		ids[o["displayName"].(string)] = o["id"].(string)
	}

	// Profiles: public module count; blocked members are not found.
	p := e.call(t, visitor, "GET", "/api/profiles/"+ids["Anna Admin"], nil)
	prof := p.body["profile"].(map[string]any)
	if prof["publicModules"] != float64(2) || prof["websiteUrl"] != "https://example.com/anna" {
		t.Errorf("profile = %v", prof)
	}
	if _, hasEmail := prof["email"]; hasEmail {
		t.Error("profile reveals the email (rule 42)")
	}
	var bobID, secretID, spamID, shopID string
	ctx := context.Background()
	e.pool.QueryRow(ctx, `SELECT id FROM users WHERE display_name = 'Blocked Bob'`).Scan(&bobID)
	e.pool.QueryRow(ctx, `SELECT id FROM modules WHERE name = 'Secret project'`).Scan(&secretID)
	e.pool.QueryRow(ctx, `SELECT id FROM modules WHERE name = 'Spam module'`).Scan(&spamID)
	e.pool.QueryRow(ctx, `SELECT id FROM modules WHERE name = 'Corner shop'`).Scan(&shopID)
	if r := e.call(t, visitor, "GET", "/api/profiles/"+bobID, nil); r.status != 404 {
		t.Errorf("blocked member's profile: %d", r.status)
	}

	// Owner filter for profile pages.
	if got := strings.Join(names(e.call(t, visitor, "GET", "/api/gallery?owner="+ids["Cleo Crafter"], nil)), ", "); got != "Town park, River bend" {
		t.Errorf("owner filter = %s", got)
	}

	// Module view: visibility (rules 43, 49, 51) and notes only for the owner (rule 4).
	signIn := func(email string) *http.Client {
		c := e.browser()
		if r := e.call(t, c, "POST", "/api/auth/sign-in", map[string]string{"email": email, "password": seed.DemoPassword}); r.status != 200 {
			t.Fatalf("sign in %s: %d %v", email, r.status, r.body)
		}
		return c
	}
	ben, anna, cleo := signIn("ben@example.com"), signIn("anna@example.com"), signIn("cleo@example.com")

	cases := []struct {
		name   string
		c      *http.Client
		id     string
		status int
		notes  bool
	}{
		{"public, visitor", visitor, shopID, 200, false},
		{"public, owner", ben, shopID, 200, true},
		{"hidden, visitor", visitor, secretID, 404, false},
		{"hidden, other member", cleo, secretID, 404, false},
		{"hidden, owner", ben, secretID, 200, true},
		{"hidden, admin", anna, secretID, 200, false},
		{"blocked owner's public module, visitor", visitor, spamID, 404, false},
		{"blocked owner's public module, admin", anna, spamID, 200, false},
		{"missing", visitor, "m_nonexistent", 404, false},
	}
	for _, tc := range cases {
		r := e.call(t, tc.c, "GET", "/api/modules/"+tc.id, nil)
		if r.status != tc.status {
			t.Errorf("%s: %d, want %d", tc.name, r.status, tc.status)
			continue
		}
		if hasNotes := strings.Contains(mustJSON(r.body), `"note"`); r.status == 200 && hasNotes != tc.notes {
			t.Errorf("%s: notes = %v, want %v", tc.name, hasNotes, tc.notes)
		}
	}

	// A blocked member can't sign in, but only the right password reveals that.
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", map[string]string{"email": "bob@example.com", "password": seed.DemoPassword}); r.status != 403 || r.errorKind() != "account_blocked" {
		t.Errorf("blocked, right password: %d %v", r.status, r.body)
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", map[string]string{"email": "bob@example.com", "password": "wrong password"}); r.status != 401 {
		t.Errorf("blocked, wrong password: %d", r.status)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
