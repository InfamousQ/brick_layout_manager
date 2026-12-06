package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/InfamousQ/brick_layout_manager/internal/db"
)

// withLimits sets rate limits and stops the limits' clock in the middle of
// a day, an hour and a quarter hour, so no test runs into a new window.
func withLimits(l RateLimits) func(*Config) {
	frozen := time.Now().UTC().Truncate(24 * time.Hour).Add(12*time.Hour + 7*time.Minute + 30*time.Second)
	return func(c *Config) {
		c.RateLimits = &l
		c.RateLimitClock = func() time.Time { return frozen }
	}
}

// from makes a request look as if it came from addr, through the edge.
func from(addr string) map[string]string { return map[string]string{"X-Forwarded-For": addr} }

func withClientIPHeader(c *Config) { c.ClientIPHeader = "X-Forwarded-For" }

func signIn(email, password string) map[string]string {
	return map[string]string{"email": email, "password": password}
}

func TestSignUpRateLimit(t *testing.T) {
	e := newEnv(t, false, withLimits(RateLimits{SignUpPerIP: []Limit{{2, time.Hour}}}))

	// Invalid input isn't counted: a person fixing typos isn't locked out.
	for range 3 {
		if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("bad", "A")); r.status != 400 {
			t.Fatalf("invalid input: %d", r.status)
		}
	}
	for i, email := range []string{"a@example.com", "b@example.com"} {
		if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody(email, "Member "+email[:1])); r.status != 201 {
			t.Fatalf("sign-up %d: %d %v", i, r.status, r.body)
		}
	}
	r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("c@example.com", "Member C"))
	if r.status != 429 || r.errorKind() != "too_many_attempts" || r.resp.Header.Get("Retry-After") == "" {
		t.Fatalf("third sign-up from one address: %d %v", r.status, r.body)
	}
	if n := e.count(t, `SELECT count(*) FROM users`); n != 2 {
		t.Fatalf("%d users, want 2", n)
	}
	// Email addresses aren't stored in the counters.
	if n := e.count(t, `SELECT count(*) FROM rate_limits WHERE key LIKE '%example%'`); n != 0 {
		t.Fatal("an email address in rate_limits")
	}
}

func TestSignUpRateLimitPerEmail(t *testing.T) {
	e := newEnv(t, false, withLimits(RateLimits{SignUpPerEmail: Limit{2, time.Hour}}))
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("A@example.com", "Other")); r.status != 409 {
		t.Fatalf("taken email: %d", r.status)
	}
	// The third try with the same email no longer says whether it's taken.
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Third")); r.status != 429 {
		t.Fatalf("third try: %d %v", r.status, r.body)
	}
}

func TestTakenDisplayNameIsGivenBack(t *testing.T) {
	// Looking for a free display name doesn't use up the limit; a taken
	// email does (it stops testing which emails have accounts).
	e := newEnv(t, false, withLimits(RateLimits{SignUpPerEmail: Limit{2, time.Hour}}))
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Matti"))
	for range 4 {
		if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("b@example.com", "Matti")); r.status != 409 {
			t.Fatalf("taken name: %d %v", r.status, r.body)
		}
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("b@example.com", "Matti K")); r.status != 201 {
		t.Fatalf("free name after 4 taken ones: %d %v", r.status, r.body)
	}
}

func TestSignInRateLimit(t *testing.T) {
	e := newEnv(t, false, withLimits(RateLimits{
		SignInFailPerEmailAndIP: Limit{3, 15 * time.Minute},
		SignInFailPerIP:         Limit{5, 15 * time.Minute},
	}))
	b := e.browser()
	e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	e.call(t, b, "POST", "/api/auth/sign-up", signUpBody("b@example.com", "Member B"))

	// Successful sign-ins don't count.
	for range 4 {
		if r := e.call(t, b, "POST", "/api/auth/sign-in", signIn("a@example.com", "a long password")); r.status != 200 {
			t.Fatalf("sign-in: %d", r.status)
		}
	}
	for range 3 {
		if r := e.call(t, b, "POST", "/api/auth/sign-in", signIn("a@example.com", "wrong password")); r.status != 401 {
			t.Fatalf("wrong password: %d", r.status)
		}
	}
	// Locked for this email from this address, even with the right password…
	for range 5 {
		if r := e.call(t, b, "POST", "/api/auth/sign-in", signIn("A@example.com", "a long password")); r.status != 429 {
			t.Fatalf("after 3 failures: %d %v", r.status, r.body)
		}
	}
	// (Refused requests checked no password, so they didn't count as the
	// address's failures: that is still at 3 of 5.)
	// …but not for another email, until the address has 5 failures.
	if r := e.call(t, b, "POST", "/api/auth/sign-in", signIn("b@example.com", "a long password")); r.status != 200 {
		t.Fatalf("other email: %d", r.status)
	}
	for range 2 {
		e.call(t, b, "POST", "/api/auth/sign-in", signIn("nobody@example.com", "wrong password"))
	}
	if r := e.call(t, b, "POST", "/api/auth/sign-in", signIn("b@example.com", "a long password")); r.status != 429 {
		t.Fatalf("after 5 failures from one address: %d", r.status)
	}

	// Old windows are cleaned up (the clock is frozen at midday UTC today).
	if _, err := e.store.DeleteOldRateLimits(context.Background(), time.Now().Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if r := e.call(t, b, "POST", "/api/auth/sign-in", signIn("a@example.com", "a long password")); r.status != 200 {
		t.Fatalf("after the counters are gone: %d", r.status)
	}
}

func TestGuessingElsewhereDoesntLockMemberOut(t *testing.T) {
	// A guesser on another address uses up only their own per-email limit;
	// the member still signs in from home, until the email's overall ceiling.
	e := newEnv(t, false, withClientIPHeader, withLimits(RateLimits{
		SignInFailPerEmailAndIP: Limit{3, 15 * time.Minute},
		SignInFailPerEmail:      Limit{8, 15 * time.Minute},
	}))
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))
	home, attacker := from("198.51.100.4"), from("203.0.113.9")
	signInFrom := func(addr map[string]string, password string) int {
		return e.callWith(t, e.browser(), addr, "POST", "/api/auth/sign-in", signIn("a@example.com", password)).status
	}

	for range 3 {
		signInFrom(attacker, "guess")
	}
	if got := signInFrom(attacker, "guess"); got != 429 {
		t.Fatalf("guesser after 3 failures: %d", got)
	}
	if got := signInFrom(home, "a long password"); got != 200 {
		t.Fatalf("member from home: %d", got)
	}
	// Guessing from many addresses meets the email's overall ceiling (8).
	for i := range 5 {
		signInFrom(from(fmt.Sprintf("203.0.113.%d", 10+i)), "guess")
	}
	if got := signInFrom(home, "a long password"); got != 429 {
		t.Fatalf("after 8 failures from many addresses: %d", got)
	}
}

func TestSignInRateLimitHoldsUnderParallelRequests(t *testing.T) {
	// A burst of parallel guesses must not all pass while the count is still
	// low: each one is counted before its password is checked.
	e := newEnv(t, false, withLimits(RateLimits{SignInFailPerEmailAndIP: Limit{3, 15 * time.Minute}}))
	e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "Member A"))

	var mu sync.Mutex
	statuses := map[int]int{}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", signIn("a@example.com", "wrong password"))
			mu.Lock()
			statuses[r.status]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if statuses[401] != 3 || statuses[429] != 9 {
		t.Fatalf("statuses %v, want 3 × 401 and 9 × 429", statuses)
	}
}

func TestRefundedAttemptsDontCount(t *testing.T) {
	// An attempt turned away unprocessed (server busy) is given back.
	e := newEnv(t, false)
	frozen := time.Now().UTC().Truncate(time.Hour).Add(30 * time.Minute)
	lm := &limiter{store: e.store, log: discardLog(), limits: RateLimits{SignUpPerIP: []Limit{{1, time.Hour}}},
		now: func() time.Time { return frozen }}
	r := httptest.NewRequest("POST", "/", nil)
	ctx := context.Background()
	a, err := lm.signUpAttempt(ctx, r, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	a.refund(ctx)
	if _, err := lm.signUpAttempt(ctx, r, "a@example.com"); err != nil {
		t.Fatalf("after a refund: %v", err)
	}
	if _, err := lm.signUpAttempt(ctx, r, "a@example.com"); err == nil {
		t.Fatal("limit not applied")
	}
}

// adminEnv: an admin (the first account) and a member, each signed in.
func adminEnv(t *testing.T) (e *env, admin, member *http.Client, adminID, memberID string) {
	e = newEnv(t, false)
	admin, member = e.browser(), e.browser()
	adminID = e.call(t, admin, "POST", "/api/auth/sign-up", signUpBody("admin@example.com", "The Admin")).user()["id"].(string)
	memberID = e.call(t, member, "POST", "/api/auth/sign-up", signUpBody("member@example.com", "A Member")).user()["id"].(string)
	return
}

func TestSignUpSwitch(t *testing.T) {
	e, admin, member, _, _ := adminEnv(t)
	settings := func() bool {
		r := e.call(t, e.browser(), "GET", "/api/settings", nil)
		return r.body["settings"].(map[string]any)["signUpOpen"].(bool)
	}
	if !settings() {
		t.Fatal("sign-up closed by default")
	}

	if r := e.call(t, member, "PATCH", "/api/admin/settings", map[string]any{"signUpOpen": false}); r.status != 403 {
		t.Fatalf("member closing sign-up: %d", r.status)
	}
	r := e.call(t, admin, "PATCH", "/api/admin/settings", map[string]any{"signUpOpen": false})
	if r.status != 200 || r.body["settings"].(map[string]any)["signUpOpen"] != false {
		t.Fatalf("closing sign-up: %d %v", r.status, r.body)
	}
	if client := r.body["client"].(map[string]any); client["address"] != "127.0.0.1" {
		t.Errorf("client address = %v", client)
	}
	if settings() {
		t.Fatal("public settings still say open")
	}
	r = e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("new@example.com", "Newcomer"))
	if r.status != 403 || r.errorKind() != "sign_up_closed" {
		t.Fatalf("sign-up while closed: %d %v", r.status, r.body)
	}
	// Signing in still works.
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", signIn("member@example.com", "a long password")); r.status != 200 {
		t.Fatalf("sign-in while closed: %d", r.status)
	}
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'setting-changed' AND details = 'Sign-up closed'`); n != 1 {
		t.Errorf("log entries: %d", n)
	}

	// Setting the value it already has logs nothing.
	e.call(t, admin, "PATCH", "/api/admin/settings", map[string]any{"signUpOpen": false})
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'setting-changed'`); n != 1 {
		t.Errorf("unchanged setting logged: %d entries", n)
	}

	e.call(t, admin, "PATCH", "/api/admin/settings", map[string]any{"signUpOpen": true})
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("new@example.com", "Newcomer")); r.status != 201 {
		t.Fatalf("sign-up after reopening: %d", r.status)
	}
}

func TestFirstAccountWhileClosed(t *testing.T) {
	// Closed on an installation without accounts: the first account (the
	// admin, rule 28) can still be made, the second can't.
	e := newEnv(t, false)
	e.pool.Exec(context.Background(), `INSERT INTO app_meta (key, value) VALUES ('sign_up_open', 'off')`)
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("a@example.com", "First")); r.status != 201 {
		t.Fatalf("first account: %d %v", r.status, r.body)
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-up", signUpBody("b@example.com", "Second")); r.status != 403 {
		t.Fatalf("second account: %d", r.status)
	}
}

func TestAdminUsers(t *testing.T) {
	e, admin, member, adminID, memberID := adminEnv(t)

	if r := e.call(t, e.browser(), "GET", "/api/admin/users", nil); r.status != 401 {
		t.Fatalf("visitor: %d", r.status)
	}
	if r := e.call(t, member, "GET", "/api/admin/users", nil); r.status != 403 || r.errorKind() != "not_allowed" {
		t.Fatalf("member: %d", r.status)
	}

	e.call(t, member, "POST", "/api/modules", map[string]any{"name": "Shop", "width": 16, "height": 16})
	r := e.call(t, admin, "GET", "/api/admin/users", nil)
	users := r.body["users"].([]any)
	if r.status != 200 || len(users) != 2 {
		t.Fatalf("list: %d %v", r.status, r.body)
	}
	first := users[0].(map[string]any) // newest first
	if first["email"] != "member@example.com" || first["modules"] != float64(1) || first["status"] != "active" {
		t.Errorf("member as admins see them: %v", first)
	}
	if r := e.call(t, admin, "GET", "/api/admin/users?q=ADMIN%40", nil); len(r.body["users"].([]any)) != 1 {
		t.Errorf("search by email: %v", r.body)
	}

	patch := func(c *http.Client, id string, body any) result {
		return e.call(t, c, "PATCH", "/api/admin/users/"+id, body)
	}

	// Roles: give coordinator; Member can't be removed; unknown roles refused.
	r = patch(admin, memberID, map[string]any{"roles": []string{"coordinator", "member"}})
	if roles := r.body["user"].(map[string]any)["roles"].([]any); r.status != 200 || len(roles) != 2 || roles[1] != "coordinator" {
		t.Fatalf("give coordinator: %d %v", r.status, r.body)
	}
	if r := patch(admin, memberID, map[string]any{"roles": []string{"admin"}}); r.status != 400 || r.fieldError("roles") == "" {
		t.Errorf("removing Member: %d %v", r.status, r.body)
	}
	if r := patch(admin, "u_nobody", map[string]any{"status": "blocked"}); r.status != 404 {
		t.Errorf("unknown member: %d", r.status)
	}
	if r := patch(member, adminID, map[string]any{"status": "blocked"}); r.status != 403 {
		t.Errorf("member blocking the admin: %d", r.status)
	}

	// Blocking signs the member out everywhere and keeps them out.
	if r := patch(admin, memberID, map[string]any{"status": "blocked"}); r.status != 200 || r.body["user"].(map[string]any)["status"] != "blocked" {
		t.Fatalf("block: %d %v", r.status, r.body)
	}
	if r := e.call(t, member, "GET", "/api/me", nil); r.user() != nil {
		t.Error("blocked member still signed in")
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", signIn("member@example.com", "a long password")); r.errorKind() != "account_blocked" {
		t.Errorf("blocked sign-in: %d %v", r.status, r.body)
	}
	if r := patch(admin, memberID, map[string]any{"status": "active"}); r.status != 200 {
		t.Fatalf("unblock: %d", r.status)
	}
	if r := e.call(t, e.browser(), "POST", "/api/auth/sign-in", signIn("member@example.com", "a long password")); r.status != 200 {
		t.Errorf("sign-in after unblock: %d", r.status)
	}

	// Rule 41: the last active admin can't block themselves or drop the role.
	if r := patch(admin, adminID, map[string]any{"status": "blocked"}); r.status != 403 {
		t.Errorf("last admin blocking themselves: %d", r.status)
	}
	if r := patch(admin, adminID, map[string]any{"roles": []string{"member"}}); r.status != 403 {
		t.Errorf("last admin removing their role: %d", r.status)
	}
	// With a second admin, they can.
	patch(admin, memberID, map[string]any{"roles": []string{"member", "admin"}})
	if r := patch(admin, adminID, map[string]any{"roles": []string{"member"}}); r.status != 200 {
		t.Errorf("removing own admin role with another admin: %d %v", r.status, r.body)
	}
	if r := e.call(t, admin, "GET", "/api/admin/users", nil); r.status != 403 {
		t.Errorf("former admin still has access: %d", r.status)
	}

	// The actor is checked again inside the transaction: someone who has
	// just lost the admin role can't finish a change.
	if _, _, err := e.store.ChangeUser(context.Background(), adminID, memberID, db.UserChange{Roles: []string{"member"}}); !errors.Is(err, db.ErrNotAdmin) {
		t.Errorf("change by a former admin: %v", err)
	}

	want := map[string]int{"role-given": 2, "user-blocked": 1, "user-unblocked": 1, "role-removed": 2, "signed-up": 2} // coordinator and own admin removed
	for action, n := range want {
		if got := e.count(t, `SELECT count(*) FROM activity_log WHERE action = $1`, action); got != n {
			t.Errorf("%s entries: %d, want %d", action, got, n)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM activity_log WHERE action = 'user-blocked' AND actor_id = $1 AND subject_user_id = $2`, adminID, memberID); n != 1 {
		t.Error("block entry doesn't name who and whom")
	}
}
