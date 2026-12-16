package oidc

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

func (e *env) callSigner() *CallSigner {
	e.t.Helper()
	s, err := NewCallSigner(context.Background(), e.st, CallSignerOptions{PublicURL: issuer + "/", Key: testKey, Now: func() time.Time { return e.now }})
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

// jwksKeys returns the keys the provider publishes under /oidc/jwks.
func (e *env) jwksKeys() modcall.KeySet {
	e.t.Helper()
	rec := e.serve(httptest.NewRequest("GET", JWKSPath, nil))
	keys, err := modcall.ParseJWKS(rec.Body.Bytes())
	if err != nil || len(keys) != 1 {
		e.t.Fatalf("jwks: %v, %v", keys, err)
	}
	return keys
}

func TestCallToken(t *testing.T) {
	e := newEnv(t)
	s := e.callSigner()
	const target = "/vos/export?subject=s-1"
	tok, err := s.CallToken("imkerei", "GET", target)
	if err != nil {
		t.Fatal(err)
	}
	header, claims := e.verifyIDToken(tok) // the signature against the JWKS of /oidc/jwks
	if header["typ"] != CallTokenType || header["alg"] != "ES256" || header["kid"] != e.p.key.kid {
		t.Fatalf("header = %v", header)
	}
	if got := slices.Sorted(maps.Keys(claims)); !slices.Equal(got, []string{"aud", "exp", "htm", "iat", "iss", "jti", "vos_path"}) {
		t.Fatalf("claims = %v", got)
	}
	if claims["iss"] != issuer || claims["aud"] != "imkerei" || claims["htm"] != "GET" || claims["vos_path"] != target ||
		claims["iat"] != float64(e.now.Unix()) || claims["exp"] != float64(e.now.Add(60*time.Second).Unix()) {
		t.Fatalf("claims = %v", claims)
	}
	if jti, _ := claims["jti"].(string); len(jti) != 22 {
		t.Fatalf("jti = %v, want 16 bytes base64url", claims["jti"])
	}
	tok2, _ := s.CallToken("imkerei", "GET", target)
	if _, claims2 := e.verifyIDToken(tok2); claims2["jti"] == claims["jti"] {
		t.Fatal("two tokens share a jti")
	}

	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, err := modcall.Verify(r, e.jwksKeys(), issuer, "imkerei", e.now); err != nil {
		t.Fatalf("modcall.Verify refuses a call token of the provider: %v", err)
	}

	// An ID token of the provider for the same module, same key and
	// same aud, is no call token.
	idt := e.exchange(accMember, "imkerei").IDToken
	r.Header.Set("Authorization", "Bearer "+idt)
	if _, err := modcall.Verify(r, e.jwksKeys(), issuer, "imkerei", e.now); !errors.Is(err, modcall.ErrInvalidToken) {
		t.Fatalf("ID token accepted as call token: %v", err)
	}

	for _, bad := range [][3]string{{"", "GET", target}, {"imkerei", "", target}, {"imkerei", "GET", "vos/health"}} {
		if _, err := s.CallToken(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("CallToken%q issued", bad)
		}
	}
}

// NewCallSigner never makes a key: the running core would not publish it.
func TestNewCallSignerNeedsKey(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	opts := CallSignerOptions{PublicURL: issuer, Key: testKey}
	if _, err := NewCallSigner(ctx, st, opts); !errors.Is(err, ErrNoSigningKey) {
		t.Fatalf("empty store: %v", err)
	}
	e := newEnv(t)
	if _, err := NewCallSigner(ctx, e.st, CallSignerOptions{PublicURL: issuer, Key: bytes.Repeat([]byte{7}, keySize)}); !errors.Is(err, ErrNoSigningKey) {
		t.Fatalf("other core key: %v", err)
	}
	if n := e.count("oidc_signing_keys"); n != 1 {
		t.Fatalf("%d signing keys, want the one of the provider", n)
	}
	for _, o := range []CallSignerOptions{{PublicURL: "ftp://x", Key: testKey}, {PublicURL: issuer, Key: []byte("short")}} {
		if _, err := NewCallSigner(ctx, e.st, o); err == nil || errors.Is(err, ErrNoSigningKey) {
			t.Errorf("%+v: %v", o.PublicURL, err)
		}
	}
}
