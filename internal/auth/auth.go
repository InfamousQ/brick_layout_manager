// Package auth holds the security building blocks: session tokens, opaque IDs
// and password hashing. It has no database or HTTP code, so it is unit tested
// on its own. How sessions are stored and checked is in tech/01.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// Session lifetimes (tech/01, tech/03: remembered for about a month, extended
// while used). Sessions themselves are handled by the scs library (web package).
const (
	SessionIdle = 30 * 24 * time.Hour // ends if unused this long

	// The absolute limit: a session ends this long after sign-in, however much
	// it is used (OWASP). Set with SESSION_ABSOLUTE_DAYS; 2 months by default.
	DefaultSessionAbsoluteDays = 60
	maxSessionAbsoluteDays     = 3650
)

// SessionAbsoluteFromDays reads SESSION_ABSOLUTE_DAYS: whole days from 1 to
// 3650, or "" for the default.
func SessionAbsoluteFromDays(s string) (time.Duration, error) {
	days := DefaultSessionAbsoluteDays
	if s = strings.TrimSpace(s); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxSessionAbsoluteDays {
			return 0, fmt.Errorf("SESSION_ABSOLUTE_DAYS must be a whole number of days from 1 to %d, got %q", maxSessionAbsoluteDays, s)
		}
		days = n
	}
	return time.Duration(days) * 24 * time.Hour, nil
}

// NewID returns an opaque random ID with a type prefix, e.g. "u_k3j…" (tech/01).
func NewID(prefix string) string {
	return prefix + "_" + strings.ToLower(rand.Text())
}

// --- Passwords: argon2id -----------------------------------------------------

type argonParams struct {
	memory  uint32 // KiB
	time    uint32
	threads uint8
	keyLen  uint32
}

// OWASP's argon2id baseline: 19 MiB memory, 2 iterations, 1 thread.
var currentParams = argonParams{memory: 19 * 1024, time: 2, threads: 1, keyLen: 32}

var b64 = base64.RawStdEncoding

// HashPassword returns a self-describing string ("$argon2id$v=19$m=…,t=…,p=…$salt$key"),
// so the settings can change later without breaking stored hashes.
func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	p := currentParams
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, p.keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

var errBadHash = errors.New("unrecognised password hash")

// VerifyPassword reports whether password matches the stored hash, and whether
// the hash used older settings and should be replaced (rehash on sign-in).
func VerifyPassword(password, encoded string) (ok, needsRehash bool, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, false, errBadHash
	}
	var p argonParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return false, false, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, false, errBadHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return false, false, errBadHash
	}
	p.keyLen = uint32(len(key))
	other := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, p.keyLen)
	ok = subtle.ConstantTimeCompare(key, other) == 1
	return ok, ok && p != currentParams, nil
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// DummyHash is checked against when an email has no account, so a wrong email
// takes as long as a wrong password and can't be told apart by timing.
func DummyHash() string {
	dummyOnce.Do(func() { dummyHash = HashPassword("not-a-real-password") })
	return dummyHash
}
