package jws

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
)

func TestSignES256(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, kid, header string
	}{
		{"with kid", "k1", `{"alg":"ES256","typ":"JWT","kid":"k1"}`},
		{"without kid", "", `{"alg":"ES256","typ":"JWT"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tok, err := SignES256(priv, tc.kid, map[string]any{"aud": "x", "exp": 1})
			if err != nil {
				t.Fatal(err)
			}
			parts := strings.Split(tok, ".")
			if len(parts) != 3 {
				t.Fatalf("token %q", tok)
			}
			h, _ := b64.DecodeString(parts[0])
			if string(h) != tc.header {
				t.Fatalf("header = %s, want %s", h, tc.header)
			}
			p, _ := b64.DecodeString(parts[1])
			var claims map[string]any
			if err := json.Unmarshal(p, &claims); err != nil || claims["aud"] != "x" {
				t.Fatalf("claims %s: %v", p, err)
			}
			sig, _ := b64.DecodeString(parts[2])
			if len(sig) != 64 {
				t.Fatalf("signature has %d bytes, want 64 (R ‖ S)", len(sig))
			}
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
			if !ecdsa.Verify(&priv.PublicKey, sum[:], r, s) {
				t.Fatal("signature does not verify")
			}
		})
	}
}

func TestSignES256Typed(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := SignES256Typed(priv, "vos-call+jwt", "k1", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	h, _ := b64.DecodeString(strings.Split(tok, ".")[0])
	if string(h) != `{"alg":"ES256","typ":"vos-call+jwt","kid":"k1"}` {
		t.Fatalf("header = %s", h)
	}
	if _, err := SignES256Typed(priv, "", "k1", struct{}{}); err == nil {
		t.Fatal("signed without typ")
	}
}

func TestSignES256RefusesOtherCurves(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SignES256(priv, "", struct{}{}); err == nil {
		t.Fatal("P-384 key signed")
	}
	if _, err := SignES256(nil, "", struct{}{}); err == nil {
		t.Fatal("nil key signed")
	}
}
