package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"net/url"
	"strings"
	"sync"
	"time"
)

// TOTP as in RFC 6238 with the values every authenticator app supports:
// HMAC-SHA-1, 6 digits, 30-second steps.
const (
	totpDigits      = 6
	totpPeriod      = 30
	totpSecretBytes = 20
	// totpSkew accepts the codes of one step before and after the current
	// one, for clocks that are a little off.
	totpSkew = 1

	// After totpMaxFailures wrong codes within totpFailureWindow, every
	// code of the account is refused for totpLockDuration.
	totpMaxFailures   = 5
	totpFailureWindow = 15 * time.Minute
	totpLockDuration  = 15 * time.Minute
)

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret returns a random secret.
func newTOTPSecret() []byte {
	b := make([]byte, totpSecretBytes)
	_, _ = rand.Read(b) // never fails; crashes the program if the OS has no randomness
	return b
}

// hotp is RFC 4226: HMAC-SHA-1 of the counter, dynamically truncated to
// digits decimal digits.
func hotp(key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	out := make([]byte, digits)
	for i := digits - 1; i >= 0; i-- {
		out[i] = byte('0' + v%10)
		v /= 10
	}
	return string(out)
}

// totpStep is the RFC 6238 time step of t.
func totpStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// normalizeTOTP drops spaces the person may have typed ("123 456") and
// reports whether exactly totpDigits ASCII digits are left.
func normalizeTOTP(code string) (string, bool) {
	code = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '-' {
			return -1
		}
		return r
	}, code)
	if len(code) != totpDigits {
		return "", false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return "", false
		}
	}
	return code, true
}

// matchTOTP compares code with the codes of the steps around now. It
// checks every candidate step, so the time taken does not tell which one
// matched, and returns the matched step.
func matchTOTP(key []byte, code string, now time.Time) (int64, bool) {
	code, ok := normalizeTOTP(code)
	if !ok {
		return 0, false
	}
	cur := totpStep(now)
	var step int64
	found := 0
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		s := cur + d
		if s < 0 {
			continue
		}
		eq := subtle.ConstantTimeCompare([]byte(hotp(key, uint64(s), totpDigits)), []byte(code))
		// Keep the first match without branching on it.
		take := eq & (1 - found)
		step = int64(subtle.ConstantTimeSelect(take, int(s), int(step)))
		found |= eq
	}
	return step, found == 1
}

// totpURI is the otpauth URI authenticator apps read from the QR code.
// The issuer names the host, so test and production instances can be told
// apart in the app.
func totpURI(host, accountName string, secret []byte) string {
	issuer := uriEscape("VereinOS (" + host + ")")
	return "otpauth://totp/" + issuer + ":" + uriEscape(accountName) +
		"?secret=" + totpBase32.EncodeToString(secret) +
		"&issuer=" + issuer + "&algorithm=SHA1&digits=6&period=30"
}

// uriEscape percent-encodes everything but unreserved characters; spaces
// become %20, because some apps show a "+" literally.
func uriEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// totpLimiter counts wrong codes per account in memory. Nothing of it is
// stored: a restart forgets the counters.
//
// Every check of a code first reserves a try with attempt and ends it with
// done. Reserving and counting under one mutex keeps concurrent requests
// from checking more than totpMaxFailures codes before the lock.
type totpLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	inflight map[string]int
	locked   map[string]time.Time
}

func newTOTPLimiter() *totpLimiter {
	return &totpLimiter{failures: map[string][]time.Time{}, inflight: map[string]int{}, locked: map[string]time.Time{}}
}

// totpOutcome is how a reserved try ended.
type totpOutcome int

const (
	// totpReleased: no code was judged wrong (replay, missing TOTP, error).
	totpReleased totpOutcome = iota
	// totpFailed: a wrong code; counts towards the lock.
	totpFailed
	// totpSucceeded: a right code; forgets the failures.
	totpSucceeded
)

// attempt reserves a try for the account. It refuses while the account is
// locked, and while the recent failures plus the tries in flight would
// allow more than totpMaxFailures wrong codes. A true result must be
// ended with done.
func (l *totpLimiter) attempt(accountID string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if until, ok := l.locked[accountID]; ok {
		if now.Before(until) {
			return false
		}
		delete(l.locked, accountID)
	}
	if len(l.recent(accountID, now))+l.inflight[accountID] >= totpMaxFailures {
		return false
	}
	l.inflight[accountID]++
	return true
}

// done ends a try reserved with attempt. The totpMaxFailures-th failure
// within the window locks the account.
func (l *totpLimiter) done(accountID string, now time.Time, outcome totpOutcome) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inflight[accountID] <= 1 {
		delete(l.inflight, accountID)
	} else {
		l.inflight[accountID]--
	}
	switch outcome {
	case totpSucceeded:
		delete(l.failures, accountID)
	case totpFailed:
		recent := append(l.recent(accountID, now), now)
		if len(recent) >= totpMaxFailures {
			l.locked[accountID] = now.Add(totpLockDuration)
			delete(l.failures, accountID)
			return
		}
		l.failures[accountID] = recent
	}
}

// recent drops the failures outside the window and returns the rest.
// The caller holds l.mu.
func (l *totpLimiter) recent(accountID string, now time.Time) []time.Time {
	recent := l.failures[accountID][:0]
	for _, t := range l.failures[accountID] {
		if now.Sub(t) < totpFailureWindow {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(l.failures, accountID)
		return nil
	}
	l.failures[accountID] = recent
	return recent
}
