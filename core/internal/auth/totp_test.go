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
	// Failures older than the window do not count.
	for range totpMaxFailures - 1 {
		l.fail("a", now)
	}
	now = now.Add(totpFailureWindow)
	l.fail("a", now)
	if l.isLocked("a", now) {
		t.Fatal("locked by failures outside the window")
	}
	for range totpMaxFailures - 2 {
		l.fail("a", now)
	}
	if l.isLocked("a", now) {
		t.Fatal("locked after 4 failures")
	}
	l.fail("a", now)
	if !l.isLocked("a", now) || l.isLocked("b", now) {
		t.Fatal("5th failure did not lock the account, or locked another")
	}
	if !l.isLocked("a", now.Add(totpLockDuration-time.Second)) || l.isLocked("a", now.Add(totpLockDuration)) {
		t.Fatal("lock does not last exactly totpLockDuration")
	}
	// Success forgets failures.
	for range totpMaxFailures - 1 {
		l.fail("c", now)
	}
	l.succeed("c")
	l.fail("c", now)
	if l.isLocked("c", now) {
		t.Fatal("failures before a success still counted")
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
