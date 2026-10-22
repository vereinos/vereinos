package auth

import (
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1: the seed is the ASCII string
// "12345678901234567890".
func TestHOTPVectorsRFC6238(t *testing.T) {
	seed := []byte("12345678901234567890")
	cases := []struct {
		unix int64
		code string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	}
	for _, tc := range cases {
		step := totpStep(time.Unix(tc.unix, 0))
		if got := hotp(seed, uint64(step), 8); got != tc.code {
			t.Errorf("T=%d: 8 digits %s, want %s", tc.unix, got, tc.code)
		}
		if got, want := hotp(seed, uint64(step), 6), tc.code[2:]; got != want {
			t.Errorf("T=%d: 6 digits %s, want %s", tc.unix, got, want)
		}
		if _, ok := matchTOTP(seed, tc.code[2:], time.Unix(tc.unix, 0)); !ok {
			t.Errorf("T=%d: matchTOTP rejected %s", tc.unix, tc.code[2:])
		}
	}
}

func TestMatchTOTPSkew(t *testing.T) {
	key := []byte("12345678901234567890")
	now := time.Unix(1111111111, 0)
	cur := totpStep(now)
	cases := []struct {
		delta int64
		ok    bool
	}{{-2, false}, {-1, true}, {0, true}, {1, true}, {2, false}}
	for _, tc := range cases {
		code := hotp(key, uint64(cur+tc.delta), totpDigits)
		step, ok := matchTOTP(key, code, now)
		if ok != tc.ok {
			t.Errorf("step %+d: ok = %v, want %v", tc.delta, ok, tc.ok)
		}
		if ok && step != cur+tc.delta {
			t.Errorf("step %+d: matched step %d, want %d", tc.delta, step, cur+tc.delta)
		}
	}
}

func TestNormalizeTOTP(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"287082", "287082", true},
		{"287 082", "287082", true},
		{" 287-082 ", "287082", true},
		{"28708", "", false},
		{"2870821", "", false},
		{"28708a", "", false},
		{"２８７０８２", "", false}, // full-width digits
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeTOTP(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("normalizeTOTP(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestTOTPURI(t *testing.T) {
	secret := []byte("12345678901234567890")
	got := totpURI("verein.example", "Erika M:x", secret)
	want := "otpauth://totp/VereinOS%20%28verein.example%29:Erika%20M%3Ax?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=VereinOS%20%28verein.example%29&algorithm=SHA1&digits=6&period=30"
	if got != want {
		t.Fatalf("uri =\n%s\nwant\n%s", got, want)
	}
}

func TestTOTPLimiter(t *testing.T) {
	l := newTOTPLimiter()
	now := time.Unix(1_800_000_000, 0)
	try := func(id string, at time.Time, outcome totpOutcome) bool {
		t.Helper()
		if !l.attempt(id, at) {
			return false
		}
		l.done(id, at, outcome)
		return true
	}
	locked := func(id string, at time.Time) bool {
		t.Helper()
		if !l.attempt(id, at) {
			return true
		}
		l.done(id, at, totpReleased)
		return false
	}
	// Failures older than the window do not count.
	for range totpMaxFailures - 1 {
		try("a", now, totpFailed)
	}
	now = now.Add(totpFailureWindow)
	try("a", now, totpFailed)
	if locked("a", now) {
		t.Fatal("locked by failures outside the window")
	}
	for range totpMaxFailures - 2 {
		try("a", now, totpFailed)
	}
	if locked("a", now) {
		t.Fatal("locked after 4 failures")
	}
	try("a", now, totpFailed)
	if !locked("a", now) || locked("b", now) {
		t.Fatal("5th failure did not lock the account, or locked another")
	}
	if !locked("a", now.Add(totpLockDuration-time.Second)) || locked("a", now.Add(totpLockDuration)) {
		t.Fatal("lock does not last exactly totpLockDuration")
	}
	// Success forgets failures; a released try does not count.
	for range totpMaxFailures - 1 {
		try("c", now, totpFailed)
	}
	try("c", now, totpSucceeded)
	for range 10 {
		try("c", now, totpReleased)
	}
	try("c", now, totpFailed)
	if locked("c", now) {
		t.Fatal("failures before a success, or released tries, still counted")
	}
}

// Tries in flight count like failures: of many concurrent tries only
// totpMaxFailures may check a code.
func TestTOTPLimiterReservesTries(t *testing.T) {
	l := newTOTPLimiter()
	now := time.Unix(1_800_000_000, 0)
	l.done("d", now, totpFailed) // done without attempt must not go negative
	if !l.attempt("d", now) {
		t.Fatal("first try refused")
	}
	l.done("d", now, totpReleased)
	l = newTOTPLimiter()

	granted := 0
	for range 20 {
		if l.attempt("a", now) {
			granted++
		}
	}
	if granted != totpMaxFailures {
		t.Fatalf("granted %d tries in flight, want %d", granted, totpMaxFailures)
	}
	// Another account is not affected.
	if !l.attempt("b", now) {
		t.Fatal("tries of one account blocked another")
	}
	l.done("b", now, totpReleased)
	// A released try frees its place.
	l.done("a", now, totpReleased)
	if !l.attempt("a", now) {
		t.Fatal("released try did not free its place")
	}
	// Five failures lock the account; nothing is left in flight.
	for range totpMaxFailures {
		l.done("a", now, totpFailed)
	}
	if l.attempt("a", now) {
		t.Fatal("not locked after 5 failures in flight")
	}
	if n := l.inflight["a"]; n != 0 {
		t.Fatalf("inflight = %d after all tries ended", n)
	}

	// 3 failures and 2 tries in flight: the next try waits.
	c := newTOTPLimiter()
	for range 3 {
		c.attempt("c", now)
		c.done("c", now, totpFailed)
	}
	c.attempt("c", now)
	c.attempt("c", now)
	if c.attempt("c", now) {
		t.Fatal("6th try granted with 3 failures and 2 in flight")
	}
	c.done("c", now, totpSucceeded)
	if !c.attempt("c", now) {
		t.Fatal("try refused after a success")
	}
}

func TestQRCode(t *testing.T) {
	q, err := qrCode(strings.Repeat("x", 150))
	if err != nil {
		t.Fatal(err)
	}
	if q.Size < 21 || (q.Size-17)%4 != 0 {
		t.Fatalf("size %d is no QR version", q.Size)
	}
	// The top-left finder pattern: a dark 7×7 ring around a light ring
	// around a dark 3×3 square.
	bits := mustDecodeModules(t, q)
	for y := range 7 {
		for x := range 7 {
			ring := x == 0 || x == 6 || y == 0 || y == 6
			core := x >= 2 && x <= 4 && y >= 2 && y <= 4
			if bits(x, y) != (ring || core) {
				t.Fatalf("finder pattern wrong at (%d,%d)", x, y)
			}
		}
	}
}
