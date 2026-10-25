package push

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"
)

// verifyVAPID checks an Authorization header of VAPID (RFC 8292) and
// returns its claims: the token verifies with the key in k.
func verifyVAPID(t *testing.T, header string) map[string]any {
	t.Helper()
	rest, ok := strings.CutPrefix(header, "vapid t=")
	if !ok {
		t.Fatalf("Authorization %q", header)
	}
	tok, k, ok := strings.Cut(rest, ", k=")
	if !ok {
		t.Fatalf("Authorization %q", header)
	}
	raw := unb64(t, k)
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	if err != nil {
		t.Fatalf("k: %v", err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q", tok)
	}
	var h map[string]any
	if err := json.Unmarshal(unb64(t, parts[0]), &h); err != nil || h["alg"] != "ES256" || h["typ"] != "JWT" {
		t.Fatalf("header %v: %v", h, err)
	}
	sig := unb64(t, parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("VAPID token does not verify with k")
	}
	var claims map[string]any
	if err := json.Unmarshal(unb64(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func TestVAPIDToken(t *testing.T) {
	e := newEnv(t)
	header, err := e.s.authorization("https://fcm.googleapis.com")
	if err != nil {
		t.Fatal(err)
	}
	claims := verifyVAPID(t, header)
	want := map[string]any{"aud": "https://fcm.googleapis.com", "exp": float64(e.now.Add(12 * time.Hour).Unix()), "sub": publicURL}
	if len(claims) != len(want) {
		t.Fatalf("claims %v, want %v", claims, want)
	}
	for k, v := range want {
		if claims[k] != v {
			t.Fatalf("claim %s = %v, want %v", k, claims[k], v)
		}
	}
	if !strings.HasSuffix(header, ", k="+e.s.PublicKey()) {
		t.Fatal("k is not the public key of the API")
	}
	if len(unb64(t, e.s.PublicKey())) != 65 {
		t.Fatal("public key is not an uncompressed point")
	}
}

func TestVAPIDKeySurvivesRestart(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	before := e.s.PublicKey()
	e.restart(testKey)
	if e.s.PublicKey() != before {
		t.Fatal("restart created a new VAPID key")
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 1 {
		t.Fatalf("devices after restart: %d", n)
	}
	var sealed []byte
	if err := e.st.DB().QueryRow(`SELECT private_enc FROM push_vapid_keys`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	raw, _ := e.s.key.Bytes()
	if bytes.Contains(sealed, raw) {
		t.Fatal("private key stored in plain text")
	}
}

// With another core.key the old key does not decrypt: a new one comes,
// and every device goes with what waits for it.
func TestVAPIDNewCoreKeyDropsDevices(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, "normal", "k1")
	if e.queued() != 1 {
		t.Fatalf("queued %d", e.queued())
	}
	before := e.s.PublicKey()
	e.restart(bytes.Repeat([]byte{8}, 32))
	if e.s.PublicKey() == before {
		t.Fatal("same VAPID key with another core.key")
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions`); n != 0 {
		t.Fatalf("devices left: %d", n)
	}
	if e.queued() != 0 {
		t.Fatalf("queue left: %d", e.queued())
	}
	if n := e.count(`SELECT count(*) FROM push_vapid_keys`); n != 1 {
		t.Fatalf("keys: %d", n)
	}
	if !strings.Contains(e.logs.String(), "does not decrypt") {
		t.Fatalf("no warning: %s", e.logs)
	}
	// The new key holds from now on.
	after := e.s.PublicKey()
	e.restart(bytes.Repeat([]byte{8}, 32))
	if e.s.PublicKey() != after {
		t.Fatal("new key did not survive a restart")
	}
}

func TestNewRefusesShortCoreKey(t *testing.T) {
	e := newEnv(t)
	if _, err := New(t.Context(), Options{Store: e.st, Key: []byte("short"), PublicURL: publicURL}); err == nil {
		t.Fatal("short core key accepted")
	}
}
