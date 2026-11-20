package oidc

import (
	"bytes"
	"regexp"
	"testing"
)

// keyedProvider is a Provider with only the keys derived from coreKey,
// enough for Subject and MemberPseudonym.
func keyedProvider(t *testing.T, coreKey []byte) *Provider {
	t.Helper()
	sub, err := deriveKey(coreKey, pairwiseInfo)
	if err != nil {
		t.Fatal(err)
	}
	member, err := deriveKey(coreKey, memberPseudonymInfo)
	if err != nil {
		t.Fatal(err)
	}
	return &Provider{subKey: sub, memberKey: member}
}

var pseudonymPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// Acceptance 1: golden values with a fixed key (checked against an
// independent HKDF/HMAC computation); deterministic, 43
// characters base64url, per module, apart from the subject, from another
// core.key and with the separator byte.
func TestMemberPseudonym(t *testing.T) {
	p := keyedProvider(t, testKey)
	const member = "00000000-0000-4000-8000-0000000000b1"
	for _, tc := range []struct{ module, member, want string }{
		{"imkerei", member, "xhfrfQSarn2cPp9LQwA5VpwIZV12MhyLahax4uC-O1w"},
		{"kasse", member, "mh0asmG9mG6nl3ubpsL-Q_QlC9EabEJn5Oh-EBlwVbo"},
		{"ab", "c", "dtVaaxZzTW_Y44DUagKXYrAhrqxUBEVR-zmtr6moECY"},
		{"a", "bc", "hu8IaTmolqOPP-sNrysbjX4m48mUtKfEbxn6ze9hYhU"},
	} {
		got := p.MemberPseudonym(tc.module, tc.member)
		if got != tc.want || !pseudonymPattern.MatchString(got) {
			t.Errorf("MemberPseudonym(%q, %q) = %q, want %q", tc.module, tc.member, got, tc.want)
		}
		if again := p.MemberPseudonym(tc.module, tc.member); again != got {
			t.Errorf("not deterministic: %q, %q", got, again)
		}
		if sub := p.Subject(tc.module, tc.member); sub == got {
			t.Errorf("pseudonym of %q equals the subject of the same ID", tc.member)
		}
	}
	other := keyedProvider(t, bytes.Repeat([]byte{0x17}, keySize))
	if other.MemberPseudonym("imkerei", member) == p.MemberPseudonym("imkerei", member) {
		t.Error("another core.key gives the same pseudonym")
	}
}

// New derives the key: the provider of the core gives the golden value.
func TestMemberPseudonymProvider(t *testing.T) {
	e := newEnv(t)
	if got, want := e.p.MemberPseudonym("imkerei", "00000000-0000-4000-8000-0000000000b1"), keyedProvider(t, testKey).MemberPseudonym("imkerei", "00000000-0000-4000-8000-0000000000b1"); got != want {
		t.Fatalf("MemberPseudonym = %q, want %q", got, want)
	}
}
