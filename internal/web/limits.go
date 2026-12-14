package web

// Protection against bots and floods on the account endpoints (tech/01):
// rate limits per client address and per email, and a cap on how many
// password hashes run at once.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/InfamousQ/brick_layout_manager/internal/db"
)

// Limit allows Max attempts per Window. Max 0 means no limit.
type Limit struct {
	Max    int
	Window time.Duration
}

// RateLimits are the levels for sign-up, sign-in and comments (tech/01, Proposed).
// Windows are fixed (they start on the hour, the quarter hour, at midnight UTC).
type RateLimits struct {
	SignUpPerIP    []Limit // account creation attempts from one address
	SignUpPerEmail Limit   // attempts with one email address

	SignInFailPerIP Limit // failed sign-ins from one address
	// Failed sign-ins for one email from one address: the limit a guesser
	// meets. Counting per address too means someone guessing from elsewhere
	// can't lock the member out of their own address.
	SignInFailPerEmailAndIP Limit
	// Failed sign-ins for one email from all addresses together: a much
	// higher ceiling against guessing from many addresses.
	SignInFailPerEmail Limit

	// Comments, layout notes and replies one member posts or edits (rule 97).
	CommentPerMember []Limit
}

// DefaultRateLimits are used unless Config says otherwise.
var DefaultRateLimits = RateLimits{
	SignUpPerIP:             []Limit{{5, time.Hour}, {20, 24 * time.Hour}},
	SignUpPerEmail:          Limit{3, time.Hour},
	SignInFailPerIP:         Limit{50, 15 * time.Minute},
	SignInFailPerEmailAndIP: Limit{10, 15 * time.Minute},
	SignInFailPerEmail:      Limit{100, 15 * time.Minute},
	CommentPerMember:        []Limit{{5, time.Minute}, {100, 24 * time.Hour}},
}

type limiter struct {
	store   *db.Store
	log     *slog.Logger
	limits  RateLimits
	ipFrom  string       // the header with the client address; "" = the connection's address
	cleaned atomic.Int64 // when old windows were last deleted (Unix seconds)
	warned  atomic.Bool  // a bad CLIENT_IP_HEADER value has been logged

	// now is the clock; tests fix it so a test can't run across the start
	// of a new window. nil means time.Now.
	now func() time.Time
}

func (lm *limiter) clock() time.Time {
	if lm.now != nil {
		return lm.now()
	}
	return time.Now()
}

// clientIP is the address rate limits count by. Behind apply.build's edge the
// connection comes from the edge, so the real address is read from the header
// named by CLIENT_IP_HEADER. For X-Forwarded-For the last entry is used: it is
// the one the edge added, and a client can't forge it. IPv6 addresses count
// per /64, the block one connection usually gets. If the header is missing or
// can't be read, the connection's address is used and headerOK is false.
func clientIP(r *http.Request, header string) (addr string, headerOK bool) {
	if header != "" {
		if v := r.Header.Values(header); len(v) > 0 {
			parts := strings.Split(v[len(v)-1], ",")
			if a, ok := parseAddr(parts[len(parts)-1]); ok {
				return a, true
			}
		}
	}
	if a, ok := parseAddr(r.RemoteAddr); ok {
		return a, header == ""
	}
	return "unknown", false
}

// parseAddr reads an IP address that may come with a port ("203.0.113.7:4711",
// "[2001:db8::1]:4711") or in brackets, and returns the key it counts under.
func parseAddr(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		host := strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
		if h, _, err := net.SplitHostPort(raw); err == nil {
			host = h
		}
		if addr, err = netip.ParseAddr(host); err != nil {
			return "", false
		}
	}
	addr = addr.Unmap()
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String(), true
	}
	return addr.String(), true
}

// clientIP for the rate limits: the first time the configured header can't
// be read, that is logged, since every visitor then shares the edge's limits.
func (lm *limiter) clientIP(r *http.Request) string {
	addr, ok := clientIP(r, lm.ipFrom)
	if !ok && lm.ipFrom != "" && lm.warned.CompareAndSwap(false, true) {
		lm.log.Warn("CLIENT_IP_HEADER has no readable address; using the connection's address",
			"header", lm.ipFrom, "value", r.Header.Get(lm.ipFrom), "remote", r.RemoteAddr)
	}
	return addr
}

// emailKey keeps email addresses out of the rate-limit table.
func emailKey(email string) string {
	sum := sha256.Sum256([]byte(email))
	return hex.EncodeToString(sum[:12])
}

// tooMany is returned when a limit is reached; RetryAfter is when its window ends.
type tooMany struct{ RetryAfter time.Duration }

func (e tooMany) Error() string { return "too many attempts" }

func retryAfter(now time.Time, l Limit) time.Duration {
	now = now.UTC()
	return now.Truncate(l.Window).Add(l.Window).Sub(now)
}

// limitKey names one counter: the action, the window length (so an hourly
// and a daily limit on the same thing don't share a row) and who it counts,
// e.g. "sign-up/ip/1h0m0s:203.0.113.7".
func limitKey(action string, l Limit, subject string) string {
	return action + "/" + l.Window.String() + ":" + subject
}

// attempt is one request's use of the rate limits: the counters it added to,
// so they can be given back when the attempt shouldn't count (a successful
// sign-in, or one turned away because the server was busy).
type attempt struct {
	lm      *limiter
	counted []counter
}

type counter struct {
	key   string
	start time.Time // the window it was counted in
}

// hit counts the attempt and fails if that goes over the limit. Counting
// first and comparing afterwards is atomic in the database, so a burst of
// parallel requests can't all slip under the limit.
func (a *attempt) hit(ctx context.Context, action, subject string, l Limit) error {
	if l.Max <= 0 {
		return nil
	}
	a.lm.cleanUp(ctx)
	now := a.lm.clock()
	c := counter{limitKey(action, l, subject), now.UTC().Truncate(l.Window)}
	n, err := a.lm.store.HitRateLimit(ctx, c.key, c.start)
	if err != nil {
		return err
	}
	a.counted = append(a.counted, c)
	if n > l.Max {
		return tooMany{retryAfter(now, l)}
	}
	return nil
}

// refund takes the attempt back off every counter it added to. It runs even
// if the client has gone away; a failure is only logged.
func (a *attempt) refund(ctx context.Context) {
	if a == nil || len(a.counted) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, c := range a.counted {
		if err := a.lm.store.UnhitRateLimit(ctx, c.key, c.start); err != nil {
			a.lm.log.Error("giving back a rate-limit count", "error", err)
		}
	}
	a.counted = nil
}

// cleanUp deletes finished windows at most once an hour. The app runs no
// background work (implementation-option/02), so it happens on the way, with
// its own time limit so a client going away doesn't cut it short. If it
// fails, the next request tries again.
func (lm *limiter) cleanUp(ctx context.Context) {
	last, now := lm.cleaned.Load(), lm.clock()
	if now.Unix()-last < 3600 || !lm.cleaned.CompareAndSwap(last, now.Unix()) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if _, err := lm.store.DeleteOldRateLimits(ctx, now.Add(-25*time.Hour)); err != nil { // the longest window is a day
		lm.log.Error("deleting old rate-limit counters", "error", err)
		lm.cleaned.CompareAndSwap(now.Unix(), last)
	}
}

// writeTooMany answers 429 with tech/03's "too many attempts" error.
func writeTooMany(w http.ResponseWriter, e tooMany) {
	secs := max(1, int(e.RetryAfter.Seconds()+0.5))
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	// The frontend words it from the minutes: 0 for "later" (over an hour),
	// 1 for "in a few minutes".
	mins, msg := 1, "Too many attempts. Please try again in a few minutes."
	if e.RetryAfter > time.Hour {
		mins, msg = 0, "Too many attempts. Please try again later."
	} else if m := (secs + 59) / 60; m > 1 {
		mins, msg = m, fmt.Sprintf("Too many attempts. Please try again in %d minutes.", m)
	}
	writeErrorCode(w, http.StatusTooManyRequests, "too_many_attempts", "too_many_attempts", msg, map[string]int{"minutes": mins})
}

// --- Password hashing slots ---------------------------------------------------------

// HashSlots is how many password hashes may run at once. Each argon2id hash
// takes 19 MiB, and the Tiny size has 256 MiB, so a burst of sign-ups or
// sign-ins must queue instead of running the app out of memory.
const HashSlots = 3

// hashWait is how long a request waits for a slot before giving up.
const hashWait = 15 * time.Second

type hashSlots chan struct{}

var errBusy = errors.New("server busy")

// run calls fn when a slot is free. It gives up with errBusy after hashWait,
// or when the client goes away.
func (s hashSlots) run(ctx context.Context, fn func()) error {
	t := time.NewTimer(hashWait)
	defer t.Stop()
	select {
	case s <- struct{}{}:
	case <-t.C:
		return errBusy
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s }()
	fn()
	return nil
}

func writeBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "10")
	writeError(w, http.StatusServiceUnavailable, "server_busy", "The server is busy. Please try again in a moment.")
}

// --- The account endpoints' limits -------------------------------------------------

// signUpAttempt counts a sign-up with valid input, per address and per email.
// A refused one stays counted (sign-up limits count attempts, not failures);
// one that fails on a database error is given back.
func (lm *limiter) signUpAttempt(ctx context.Context, r *http.Request, email string) (*attempt, error) {
	a := &attempt{lm: lm}
	err := func() error {
		ip := lm.clientIP(r)
		for _, l := range lm.limits.SignUpPerIP {
			if err := a.hit(ctx, "sign-up/ip", ip, l); err != nil {
				return err
			}
		}
		return a.hit(ctx, "sign-up/email", emailKey(email), lm.limits.SignUpPerEmail)
	}()
	var tm tooMany
	if err != nil && !errors.As(err, &tm) {
		a.refund(ctx)
	}
	return a, err
}

// signInAttempt counts a sign-in per address, per email and address, and
// per email before the password is checked, so a locked-out guesser learns
// nothing and costs no hashing. Only failures are meant to count: the caller
// gives back a successful one (refund), and a refused one is given back here,
// since no password was checked.
func (lm *limiter) signInAttempt(ctx context.Context, r *http.Request, email string) (*attempt, error) {
	a := &attempt{lm: lm}
	ip, em := lm.clientIP(r), emailKey(email)
	err := a.hit(ctx, "sign-in-fail/ip", ip, lm.limits.SignInFailPerIP)
	if err == nil {
		err = a.hit(ctx, "sign-in-fail/email-ip", em+"@"+ip, lm.limits.SignInFailPerEmailAndIP)
	}
	if err == nil {
		err = a.hit(ctx, "sign-in-fail/email", em, lm.limits.SignInFailPerEmail)
	}
	if err != nil {
		a.refund(ctx)
	}
	return a, err
}

// commentAttempt counts one comment, note or reply posted or edited by a
// member (rule 97, tech/01). A refused one isn't counted, so waiting is enough.
func (lm *limiter) commentAttempt(ctx context.Context, userID string) (*attempt, error) {
	a := &attempt{lm: lm}
	var err error
	for _, l := range lm.limits.CommentPerMember {
		if err = a.hit(ctx, "comment/member", userID, l); err != nil {
			break
		}
	}
	if err != nil {
		a.refund(ctx)
	}
	return a, err
}
