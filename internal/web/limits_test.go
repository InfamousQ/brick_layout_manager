package web

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientIP(t *testing.T) {
	xff := func(v ...string) map[string][]string { return map[string][]string{"X-Forwarded-For": v} }
	cases := []struct {
		name, header, remote string
		headers              map[string][]string
		want                 string
		headerOK             bool
	}{
		{"connection address", "", "198.51.100.4:5000", nil, "198.51.100.4", true},
		{"header ignored when not configured", "", "198.51.100.4:5000", xff("203.0.113.9"), "198.51.100.4", true},
		{"forwarded", "X-Forwarded-For", "10.0.0.1:5000", xff("203.0.113.9"), "203.0.113.9", true},
		// A client can send its own X-Forwarded-For; the edge appends the real
		// address, so only the last entry is trusted.
		{"forged entries before the edge's", "X-Forwarded-For", "10.0.0.1:5000", xff("1.2.3.4, 203.0.113.9"), "203.0.113.9", true},
		{"several header lines", "X-Forwarded-For", "10.0.0.1:5000", xff("1.2.3.4", "203.0.113.9"), "203.0.113.9", true},
		{"other header", "X-Real-Ip", "10.0.0.1:5000", map[string][]string{"X-Real-Ip": {"203.0.113.9"}}, "203.0.113.9", true},
		{"with a port", "X-Forwarded-For", "10.0.0.1:5000", xff("203.0.113.9:4711"), "203.0.113.9", true},
		{"IPv6 with a port", "X-Forwarded-For", "10.0.0.1:5000", xff("[2001:db8:1:2::1]:4711"), "2001:db8:1:2::/64", true},
		{"IPv6 in brackets", "X-Forwarded-For", "10.0.0.1:5000", xff("[2001:db8:1:2::1]"), "2001:db8:1:2::/64", true},
		{"IPv6 per /64", "X-Forwarded-For", "10.0.0.1:5000", xff("2001:db8:1:2:aaaa::1"), "2001:db8:1:2::/64", true},
		{"IPv4 in IPv6", "", "[::ffff:198.51.100.4]:5000", nil, "198.51.100.4", true},
		// Unreadable or missing: the connection's address rather than one shared
		// "unknown" bucket, and reported so it can be logged.
		{"missing header", "X-Forwarded-For", "10.0.0.1:5000", nil, "10.0.0.1", false},
		{"garbage", "X-Forwarded-For", "10.0.0.1:5000", xff("unknown"), "10.0.0.1", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for k, vs := range c.headers {
			for _, v := range vs {
				r.Header.Add(k, v)
			}
		}
		if got, ok := clientIP(r, c.header); got != c.want || ok != c.headerOK {
			t.Errorf("%s: got %q %v, want %q %v", c.name, got, ok, c.want, c.headerOK)
		}
	}
}

func TestLimitKeysDifferPerWindow(t *testing.T) {
	// An hourly and a daily limit must not share a counter: at midnight their
	// windows start at the same moment.
	if limitKey("sign-up/ip", Limit{5, time.Hour}, "x") == limitKey("sign-up/ip", Limit{20, 24 * time.Hour}, "x") {
		t.Fatal("same key for different windows")
	}
}

func TestHashSlots(t *testing.T) {
	s := make(hashSlots, 1)
	ran := false
	if err := s.run(context.Background(), func() { ran = true }); err != nil || !ran {
		t.Fatalf("free slot: ran=%v err=%v", ran, err)
	}
	if len(s) != 0 {
		t.Fatal("slot not given back")
	}

	// All slots taken: a request whose client has gone gives up without running.
	s <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ran = false
	if err := s.run(ctx, func() { ran = true }); !errors.Is(err, context.Canceled) || ran {
		t.Fatalf("taken slots: ran=%v err=%v", ran, err)
	}
}

func TestWriteTooMany(t *testing.T) {
	w := httptest.NewRecorder()
	now := time.Date(2026, 12, 6, 10, 11, 50, 0, time.UTC)
	if got := retryAfter(now, Limit{5, 15 * time.Minute}); got != 3*time.Minute+10*time.Second {
		t.Fatalf("retryAfter = %v", got)
	}
	writeTooMany(w, tooMany{RetryAfter: 3*time.Minute + 10*time.Second})
	if w.Code != 429 || w.Header().Get("Retry-After") != "190" {
		t.Fatalf("%d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
}
