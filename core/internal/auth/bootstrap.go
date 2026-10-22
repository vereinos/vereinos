package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"strings"
	"sync"
	"time"
)

const (
	bootstrapTTL         = 60 * time.Minute
	maxBootstrapFailures = 5
	// codeLen base32 characters carry 5 bits each: 100 bits.
	codeLen   = 20
	codeGroup = 5
)

// bootstrap is the one-time setup code. Only its hash is kept.
type bootstrap struct {
	mu       sync.Mutex
	hash     [32]byte
	expires  time.Time
	failures int
	consumed bool
}

// newBootstrap creates a code valid for bootstrapTTL and returns it
// grouped for reading, e.g. "ABCDE-FGHIJ-KLMNO-PQRST".
func newBootstrap(now time.Time) (*bootstrap, string) {
	var raw [13]byte         // 104 bits, cut to 100 below
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw[:])[:codeLen]
	b := &bootstrap{hash: sha256.Sum256([]byte(code)), expires: now.Add(bootstrapTTL)}
	var groups []string
	for i := 0; i < codeLen; i += codeGroup {
		groups = append(groups, code[i:i+codeGroup])
	}
	return b, strings.Join(groups, "-")
}

// normalizeCode accepts the code in any case, with or without hyphens and
// spaces.
func normalizeCode(code string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '-', ' ', '\t':
			return -1
		}
		return r
	}, strings.ToUpper(code))
}

// check compares code. A wrong code counts as a failure; locked reports
// whether this failure locked the code for good.
func (b *bootstrap) check(code string, now time.Time) (ok, locked bool) {
	if b == nil {
		return false, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.usableLocked(now) {
		return false, false
	}
	sum := sha256.Sum256([]byte(normalizeCode(code)))
	if subtle.ConstantTimeCompare(sum[:], b.hash[:]) == 1 {
		return true, false
	}
	b.failures++
	return false, b.failures == maxBootstrapFailures
}

// usable reports whether the code may still be used.
func (b *bootstrap) usable(now time.Time) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.usableLocked(now)
}

func (b *bootstrap) usableLocked(now time.Time) bool {
	return !b.consumed && b.failures < maxBootstrapFailures && now.Before(b.expires)
}

// consume marks the code as used after a successful setup.
func (b *bootstrap) consume() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.consumed = true
	b.mu.Unlock()
}
