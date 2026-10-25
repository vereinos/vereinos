package oidc

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestVerifyClient(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c, err := e.p.VerifyClient(ctx, "imkerei", e.secrets["imkerei"])
	if err != nil || c.ID != "imkerei" || c.Manifest == nil {
		t.Fatalf("right secret: %+v, %v", c, err)
	}
	for _, tc := range []struct{ name, id, secret string }{
		{"wrong secret", "imkerei", e.secrets["kasse"]},
		{"unknown client", "gibt-es-nicht", e.secrets["imkerei"]},
		{"empty secret", "imkerei", ""},
		{"empty id", "", e.secrets["imkerei"]},
	} {
		if _, err := e.p.VerifyClient(ctx, tc.id, tc.secret); !errors.Is(err, ErrInvalidClient) {
			t.Errorf("%s: %v, want ErrInvalidClient", tc.name, err)
		}
	}
	// A new set makes the old secret invalid.
	old := e.secrets["imkerei"]
	e.setClient(testManifest("imkerei"), imkereiRedirect)
	if _, err := e.p.VerifyClient(ctx, "imkerei", old); !errors.Is(err, ErrInvalidClient) {
		t.Fatalf("old secret after set: %v", err)
	}
}

func TestBasicCredentials(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	if _, _, ok := BasicCredentials(r); ok {
		t.Fatal("ok without header")
	}
	r.SetBasicAuth(url.QueryEscape("a b"), url.QueryEscape("s%e:c"))
	if id, secret, ok := BasicCredentials(r); !ok || id != "a b" || secret != "s%e:c" {
		t.Fatalf("decoded = %q %q %v", id, secret, ok)
	}
	r.SetBasicAuth("imkerei", "%zz")
	if _, _, ok := BasicCredentials(r); ok {
		t.Fatal("ok with a secret that does not decode")
	}
}

// Subject is the sub the module got at sign-in.
func TestSubject(t *testing.T) {
	e := newEnv(t)
	tr := e.exchange(accMember, "imkerei")
	_, claims := e.verifyIDToken(tr.IDToken)
	if claims["sub"] != e.p.Subject("imkerei", accMember) {
		t.Fatalf("sub = %v, Subject = %s", claims["sub"], e.p.Subject("imkerei", accMember))
	}
	if e.p.Subject("kasse", accMember) == e.p.Subject("imkerei", accMember) || e.p.Subject("imkerei", accAdmin) == e.p.Subject("imkerei", accMember) {
		t.Fatal("subjects are not pairwise")
	}
}
