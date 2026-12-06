package auth

import (
	"strings"
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash := HashPassword("correct horse battery")
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected format: %s", hash)
	}
	ok, rehash, err := VerifyPassword("correct horse battery", hash)
	if err != nil || !ok || rehash {
		t.Fatalf("right password: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	ok, _, err = VerifyPassword("wrong", hash)
	if err != nil || ok {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
}

func TestPasswordSaltsDiffer(t *testing.T) {
	if HashPassword("same") == HashPassword("same") {
		t.Fatal("two hashes of the same password are equal: salt missing")
	}
}

func TestOldSettingsNeedRehash(t *testing.T) {
	saved := currentParams
	currentParams = argonParams{memory: 8 * 1024, time: 1, threads: 1, keyLen: 32}
	old := HashPassword("pw")
	currentParams = saved

	ok, rehash, err := VerifyPassword("pw", old)
	if err != nil || !ok || !rehash {
		t.Fatalf("ok=%v rehash=%v err=%v", ok, rehash, err)
	}
}

func TestBadHashes(t *testing.T) {
	for _, h := range []string{"", "plain", "$bcrypt$x$y$z$w", "$argon2id$v=18$m=1,t=1,p=1$AAAA$AAAA"} {
		if ok, _, err := VerifyPassword("pw", h); ok || err == nil {
			t.Errorf("%q: ok=%v err=%v", h, ok, err)
		}
	}
}

func TestSessionAbsoluteFromDays(t *testing.T) {
	day := 24 * time.Hour
	for in, want := range map[string]time.Duration{"": 60 * day, "60": 60 * day, " 14 ": 14 * day, "1": day, "3650": 3650 * day} {
		got, err := SessionAbsoluteFromDays(in)
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"0", "-5", "3651", "1.5", "2 months", "60d"} {
		if _, err := SessionAbsoluteFromDays(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestIDs(t *testing.T) {
	id := NewID("u")
	if !strings.HasPrefix(id, "u_") || len(id) != 28 || id != strings.ToLower(id) {
		t.Fatalf("id %q", id)
	}
	if NewID("u") == id {
		t.Fatal("ids repeat")
	}
}
