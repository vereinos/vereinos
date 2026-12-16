package modcall

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/jws"
)

var (
	update = flag.Bool("update", false, "write new test vectors to sdk/testdata/vos-call with fresh keys")
	add    = flag.Bool("add", false, "append the raw-number cases missing in sdk/testdata/vos-call, signed with a fresh key "+rawKid+", and keep all other keys and cases")
)

const (
	vecIssuer = "https://verein.example"
	vecModule = "imkerei"
	vecDir    = "../../../sdk/testdata/vos-call"
	// rawKid signs only the cases of rawNumberCases, so -add can append
	// them without the private parts of the other keys.
	rawKid = "k-raw"
)

// vecNow is the fixed "now" of the test vectors.
var vecNow = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

// vector is one case of sdk/testdata/vos-call/cases.json.
type vector struct {
	Name   string `json:"name"`
	Method string `json:"method"`
	Target string `json:"target"`
	// Authorization holds the values of the Authorization header; none
	// means no header.
	Authorization []string `json:"authorization"`
	Now           int64    `json:"now"`
	Valid         bool     `json:"valid"`
}

type vectorFile struct {
	Comment  string   `json:"comment"`
	Issuer   string   `json:"issuer"`
	ModuleID string   `json:"module_id"`
	Cases    []vector `json:"cases"`
}

type testKey struct {
	kid  string
	priv *ecdsa.PrivateKey
}

func newTestKey(t *testing.T, kid string) testKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{kid: kid, priv: priv}
}

// jwksJSON returns the public JWKS of keys, never the private part.
func jwksJSON(t *testing.T, keys ...testKey) []byte {
	t.Helper()
	type jwk struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		Use string `json:"use"`
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	for _, k := range keys {
		b, err := k.priv.PublicKey.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		set.Keys = append(set.Keys, jwk{Kty: "EC", Crv: "P-256", X: b64.EncodeToString(b[1:33]), Y: b64.EncodeToString(b[33:65]), Use: "sig", Alg: "ES256", Kid: k.kid})
	}
	data, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}

// signRaw signs header and claims as given, so tests can build any token.
func signRaw(t *testing.T, priv *ecdsa.PrivateKey, header, claims any) string {
	t.Helper()
	input := encodeJSON(t, header) + "." + encodeJSON(t, claims)
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + b64.EncodeToString(sig)
}

func encodeJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b64.EncodeToString(data)
}

func callHeader(kid string) map[string]any {
	return map[string]any{"alg": "ES256", "typ": TokenType, "kid": kid}
}

// callClaims are valid claims for GET /vos/export?subject=s-1 issued at iat.
func callClaims(iat int64) map[string]any {
	return map[string]any{
		"iss": vecIssuer, "aud": vecModule, "iat": iat, "exp": iat + 60,
		"jti": "AAECAwQFBgcICQoLDA0ODw", "htm": "GET", "vos_path": "/vos/export?subject=s-1",
	}
}

func with(c map[string]any, kv ...any) map[string]any {
	out := make(map[string]any, len(c))
	for k, v := range c {
		out[k] = v
	}
	for i := 0; i < len(kv); i += 2 {
		if kv[i+1] == nil {
			delete(out, kv[i].(string))
		} else {
			out[kv[i].(string)] = kv[i+1]
		}
	}
	return out
}

// rawNumberCases are tokens whose iat or exp is an integer value written
// with a fraction or an exponent. JSON.parse turns both into integers, so a
// JavaScript check that looks only at the parsed value would accept them.
func rawNumberCases(t *testing.T, raw testKey) []vector {
	t.Helper()
	now := vecNow.Unix()
	claims := callClaims(now)
	sign := func(c map[string]any) []string {
		return []string{"Bearer " + signRaw(t, raw.priv, callHeader(raw.kid), c)}
	}
	get, path := "GET", "/vos/export?subject=s-1"
	return []vector{
		{Name: "iat with a fraction (1793016000.0)", Method: get, Target: path, Authorization: sign(with(claims, "iat", json.Number("1793016000.0"))), Now: now},
		{Name: "exp with an exponent (1.79301606e9)", Method: get, Target: path, Authorization: sign(with(claims, "exp", json.Number("1.79301606e9"))), Now: now},
	}
}

// buildVectors returns the JWKS and the cases of the acceptance criteria,
// signed with fresh keys.
func buildVectors(t *testing.T) ([]byte, vectorFile) {
	t.Helper()
	main, second, foreign, raw := newTestKey(t, "k-main"), newTestKey(t, "k-second"), newTestKey(t, "k-foreign"), newTestKey(t, rawKid)
	now := vecNow.Unix()
	claims := callClaims(now)
	sign := func(c map[string]any) string { return signRaw(t, main.priv, callHeader(main.kid), c) }
	valid := sign(claims)
	parts := strings.Split(valid, ".")

	idToken, err := jws.SignES256(main.priv, main.kid, map[string]any{
		"iss": vecIssuer, "aud": vecModule, "sub": "s-1", "iat": now, "exp": now + 300, "auth_time": now, "nonce": "n-1", "name": "Erika", "vos_rights": []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	hs := encodeJSON(t, map[string]any{"alg": "HS256", "typ": TokenType, "kid": main.kid}) + "." + parts[1]
	mac := hmac.New(sha256.New, []byte("k-main"))
	mac.Write([]byte(hs))
	hs256 := hs + "." + b64.EncodeToString(mac.Sum(nil))
	sig, _ := b64.DecodeString(parts[2])
	sig[10] ^= 0x01
	tamperedSig := parts[0] + "." + parts[1] + "." + b64.EncodeToString(sig)
	tamperedPayload := parts[0] + "." + encodeJSON(t, with(claims, "aud", "kasse")) + "." + parts[2]

	type c struct {
		name, method, target string
		auth                 []string
		now                  int64
		valid                bool
	}
	get, path := "GET", "/vos/export?subject=s-1"
	bearer := func(tok string) []string { return []string{"Bearer " + tok} }
	cases := []c{
		{"valid", get, path, bearer(valid), now, true},
		{"valid, scheme in lower case", get, path, []string{"bearer " + valid}, now, true},
		{"valid, second key of the JWKS", get, path, bearer(signRaw(t, second.priv, callHeader(second.kid), claims)), now, true},
		{"valid, now = exp + 29 s", get, path, bearer(valid), now + 60 + 29, true},
		{"valid, iat = now + 29 s", get, path, bearer(valid), now - 29, true},
		{"valid, lifetime 300 s", get, path, bearer(sign(with(claims, "exp", now+300))), now, true},
		{"no Authorization header", get, path, nil, now, false},
		{"two Authorization headers", get, path, []string{"Bearer " + valid, "Bearer " + valid}, now, false},
		{"Basic instead of Bearer", get, path, []string{"Basic " + valid}, now, false},
		{"empty bearer token", get, path, []string{"Bearer "}, now, false},
		{"not a compact JWS", get, path, bearer(parts[0] + "." + parts[1]), now, false},
		{"alg none", get, path, bearer(encodeJSON(t, map[string]any{"alg": "none", "typ": TokenType, "kid": main.kid}) + "." + parts[1] + "."), now, false},
		{"alg HS256", get, path, bearer(hs256), now, false},
		{"typ JWT", get, path, bearer(signRaw(t, main.priv, map[string]any{"alg": "ES256", "typ": "JWT", "kid": main.kid}, claims)), now, false},
		{"no typ", get, path, bearer(signRaw(t, main.priv, map[string]any{"alg": "ES256", "kid": main.kid}, claims)), now, false},
		{"ID token for the same module", get, path, bearer(idToken), now, false},
		{"no kid", get, path, bearer(signRaw(t, main.priv, map[string]any{"alg": "ES256", "typ": TokenType}, claims)), now, false},
		{"unknown kid", get, path, bearer(signRaw(t, foreign.priv, callHeader(foreign.kid), claims)), now, false},
		{"foreign key with a known kid", get, path, bearer(signRaw(t, foreign.priv, callHeader(main.kid), claims)), now, false},
		{"kid of the other key of the JWKS", get, path, bearer(signRaw(t, main.priv, callHeader(second.kid), claims)), now, false},
		{"crit header", get, path, bearer(signRaw(t, main.priv, with(callHeader(main.kid), "crit", []string{"exp"}), claims)), now, false},
		{"manipulated signature", get, path, bearer(tamperedSig), now, false},
		{"manipulated payload", get, path, bearer(tamperedPayload), now, false},
		{"wrong aud", get, path, bearer(sign(with(claims, "aud", "kasse"))), now, false},
		{"aud as array", get, path, bearer(sign(with(claims, "aud", []string{vecModule}))), now, false},
		{"wrong iss", get, path, bearer(sign(with(claims, "iss", "https://other.example"))), now, false},
		{"iss with trailing slash", get, path, bearer(sign(with(claims, "iss", vecIssuer+"/"))), now, false},
		{"no jti", get, path, bearer(sign(with(claims, "jti", nil))), now, false},
		{"iat as string", get, path, bearer(sign(with(claims, "iat", "1"))), now, false},
		{"expired, now = exp + 31 s", get, path, bearer(valid), now + 60 + 31, false},
		{"expired, now = exp + 30 s", get, path, bearer(valid), now + 60 + 30, false},
		{"from the future, iat = now + 31 s", get, path, bearer(valid), now - 31, false},
		{"lifetime 301 s", get, path, bearer(sign(with(claims, "exp", now+301))), now, false},
		{"exp before iat", get, path, bearer(sign(with(claims, "exp", now-1))), now, false},
		{"valid, iat = 0", get, path, bearer(sign(with(claims, "iat", 0, "exp", 60))), 0, true},
		{"valid, exp = 2^53 - 1", get, path, bearer(sign(with(claims, "iat", int64(MaxSafeInt-60), "exp", int64(MaxSafeInt)))), MaxSafeInt - 60, true},
		{"iat = -1", get, path, bearer(sign(with(claims, "iat", -1, "exp", 59))), 0, false},
		{"exp = 2^53", get, path, bearer(sign(with(claims, "iat", int64(MaxSafeInt-59), "exp", int64(MaxSafeInt+1)))), MaxSafeInt - 59, false},
		{"exp - iat overflows int64", get, path, bearer(sign(with(claims, "iat", int64(-1<<62-1), "exp", int64(1<<62)))), now, false},
		{"other method", "POST", path, bearer(valid), now, false},
		{"other path", get, "/vos/erase?subject=s-1", bearer(valid), now, false},
		{"other query", get, "/vos/export?subject=s-2", bearer(valid), now, false},
		{"query left out", get, "/vos/export", bearer(valid), now, false},
		{"path encoded differently", get, "/vos/%65xport?subject=s-1", bearer(valid), now, false},
	}
	f := vectorFile{
		Comment:  "Test vectors of sdk/pflicht-endpunkte.md. Generated by `go test ./core/internal/modcall -update` with fresh keys; only public keys are in jwks.json.",
		Issuer:   vecIssuer,
		ModuleID: vecModule,
	}
	for _, tc := range cases {
		f.Cases = append(f.Cases, vector{Name: tc.name, Method: tc.method, Target: tc.target, Authorization: tc.auth, Now: tc.now, Valid: tc.valid})
	}
	f.Cases = append(f.Cases, rawNumberCases(t, raw)...)
	return jwksJSON(t, main, second, raw), f
}

// addRawNumberCases appends the cases of rawNumberCases that cases.json
// lacks, signed with a fresh key rawKid that jwks.json gets in addition.
// Existing keys and cases stay byte for byte, because modules and
// implementations in other languages rely on them.
func addRawNumberCases(t *testing.T, jwksPath, casesPath string) {
	t.Helper()
	oldJWKS, err := os.ReadFile(jwksPath)
	if err != nil {
		t.Fatal(err)
	}
	oldCases, err := os.ReadFile(casesPath)
	if err != nil {
		t.Fatal(err)
	}
	var set map[string][]json.RawMessage
	if err := json.Unmarshal(oldJWKS, &set); err != nil {
		t.Fatal(err)
	}
	var f vectorFile
	if err := json.Unmarshal(oldCases, &f); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, v := range f.Cases {
		have[v.Name] = true
	}
	raw := newTestKey(t, rawKid)
	var missing []vector
	for _, v := range rawNumberCases(t, raw) {
		if !have[v.Name] {
			missing = append(missing, v)
		}
	}
	if len(missing) == 0 {
		return
	}
	if strings.Contains(string(oldJWKS), `"kid": "`+rawKid+`"`) {
		t.Fatalf("jwks.json already has %s, whose private part is gone; run -update for fresh keys", rawKid)
	}
	var newSet map[string][]json.RawMessage
	if err := json.Unmarshal(jwksJSON(t, raw), &newSet); err != nil {
		t.Fatal(err)
	}
	set["keys"] = append(set["keys"], newSet["keys"]...)
	f.Cases = append(f.Cases, missing...)
	jwks, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	jwks, cases = append(jwks, '\n'), append(cases, '\n')
	// Both files are written as the generator writes them; anything else
	// before the new entries means the existing ones would change.
	if !keepsPrefix(oldJWKS, jwks, "\n  ]\n}\n") || !keepsPrefix(oldCases, cases, "\n  ]\n}\n") {
		t.Fatal("-add would change existing keys or cases; run -update for fresh keys")
	}
	if err := os.WriteFile(jwksPath, jwks, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(casesPath, cases, 0o644); err != nil {
		t.Fatal(err)
	}
}

// keepsPrefix reports whether updated starts with old up to its closing
// suffix, so that appending changed nothing before.
func keepsPrefix(old, updated []byte, suffix string) bool {
	head, ok := strings.CutSuffix(string(old), suffix)
	return ok && strings.HasPrefix(string(updated), head)
}

// check runs Verify on every case and reports each wrong result.
func check(t *testing.T, jwks []byte, f vectorFile) {
	t.Helper()
	keys, err := ParseJWKS(jwks)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range f.Cases {
		r := httptest.NewRequest(v.Method, v.Target, nil)
		for _, a := range v.Authorization {
			r.Header.Add("Authorization", a)
		}
		c, err := Verify(r, keys, f.Issuer, f.ModuleID, time.Unix(v.Now, 0))
		if v.Valid && (err != nil || c.Aud != f.ModuleID || c.Htm != v.Method || c.VosPath != v.Target) {
			t.Errorf("%s: %v, %+v; want valid", v.Name, err, c)
		}
		if !v.Valid && !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: %v; want ErrInvalidToken", v.Name, err)
		}
	}
}

func TestVerify(t *testing.T) {
	jwks, f := buildVectors(t)
	check(t, jwks, f)
}

// The raw-number cases fail only for how iat and exp are written: the same
// values as plain integers pass.
func TestRawNumbersOnlyFailForTheirText(t *testing.T) {
	raw := newTestKey(t, rawKid)
	keys, err := ParseJWKS(jwksJSON(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	now := vecNow.Unix()
	for name, c := range map[string]map[string]any{
		"iat 1793016000":   with(callClaims(now), "iat", json.Number("1793016000")),
		"exp 1793016060":   with(callClaims(now), "exp", json.Number("1793016060")),
		"iat 1793016000.0": with(callClaims(now), "iat", json.Number("1793016000.0")),
		"exp 1.79301606e9": with(callClaims(now), "exp", json.Number("1.79301606e9")),
		"exp 1793016060e0": with(callClaims(now), "exp", json.Number("1793016060e0")),
		"iat 1793016000E0": with(callClaims(now), "iat", json.Number("1793016000E0")),
	} {
		r := httptest.NewRequest("GET", "/vos/export?subject=s-1", nil)
		r.Header.Set("Authorization", "Bearer "+signRaw(t, raw.priv, callHeader(raw.kid), c))
		_, err := Verify(r, keys, vecIssuer, vecModule, vecNow)
		plain := !strings.ContainsAny(name[4:], ".eE")
		if (err == nil) != plain {
			t.Errorf("%s: %v, want valid = %v", name, err, plain)
		}
	}
}

// TestVectors checks the files in sdk/testdata/vos-call, the basis of
// implementations in other languages; -update writes new ones.
func TestVectors(t *testing.T) {
	jwksPath, casesPath := filepath.Join(vecDir, "jwks.json"), filepath.Join(vecDir, "cases.json")
	if *add {
		addRawNumberCases(t, jwksPath, casesPath)
	}
	if *update {
		jwks, f := buildVectors(t)
		data, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(vecDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(jwksPath, jwks, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(casesPath, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	jwks, err := os.ReadFile(jwksPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(casesPath)
	if err != nil {
		t.Fatal(err)
	}
	var f vectorFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	var set struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(jwks, &set); err != nil || len(set.Keys) == 0 {
		t.Fatalf("jwks.json: %v", err)
	}
	for _, k := range set.Keys {
		if _, private := k["d"]; private {
			t.Fatal("jwks.json holds a private key")
		}
	}
	valid, invalid := 0, 0
	for _, v := range f.Cases {
		if v.Valid {
			valid++
		} else {
			invalid++
		}
	}
	if valid < 5 || invalid < 30 {
		t.Fatalf("cases.json has %d valid and %d invalid cases", valid, invalid)
	}
	names := map[string]bool{}
	for _, v := range f.Cases {
		names[v.Name] = !v.Valid
	}
	for _, v := range rawNumberCases(t, newTestKey(t, rawKid)) {
		if !names[v.Name] {
			t.Errorf("cases.json lacks the invalid case %q; run -add", v.Name)
		}
	}
	check(t, jwks, f)
}

func TestParseJWKS(t *testing.T) {
	k := newTestKey(t, "a")
	keys, err := ParseJWKS(jwksJSON(t, k))
	if err != nil || len(keys) != 1 || !keys["a"].Equal(&k.priv.PublicKey) {
		t.Fatalf("keys = %v, %v", keys, err)
	}
	for name, data := range map[string]string{
		"not JSON":          `{`,
		"duplicate kid":     string(jwksJSON(t, k, newTestKey(t, "a"))),
		"short coordinates": `{"keys":[{"kty":"EC","crv":"P-256","kid":"a","x":"AAAA","y":"AAAA"}]}`,
	} {
		if _, err := ParseJWKS([]byte(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Keys of other types and uses are skipped.
	keys, err = ParseJWKS([]byte(`{"keys":[{"kty":"RSA","kid":"r","n":"AQAB","e":"AQAB"},{"kty":"EC","crv":"P-384","kid":"p"}]}`))
	if err != nil || len(keys) != 0 {
		t.Fatalf("keys = %v, %v", keys, err)
	}
}

func TestReject(t *testing.T) {
	rec := httptest.NewRecorder()
	Reject(rec)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Body.String() != RejectBody {
		t.Fatalf("%d %v %q", rec.Code, rec.Header(), rec.Body)
	}
}
