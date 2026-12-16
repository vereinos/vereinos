package crypt

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosdatakey"
)

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, KeySize) }

func mustNew(t *testing.T, key []byte) *Keys {
	t.Helper()
	k, err := New(key)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSealOpen(t *testing.T) {
	k := mustNew(t, testKey(1))
	const iban = "DE89370400440532013000"
	a := k.Seal("m-1", iban)
	b := k.Seal("m-1", iban)
	if got, err := k.Open("m-1", a); err != nil || got != iban {
		t.Fatalf("Open(Seal(x)) = %q, %v", got, err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same value are equal")
	}
	if bytes.Contains(a, []byte(iban)) || len(a) != 12+len(iban)+16 {
		t.Fatalf("sealed value %x", a)
	}
	flipped := bytes.Clone(a)
	flipped[len(flipped)-1] ^= 1
	nonce := bytes.Clone(a)
	nonce[0] ^= 1
	other := mustNew(t, testKey(2))
	for name, tc := range map[string]struct {
		keys *Keys
		id   string
		val  []byte
	}{
		"other mandate":   {k, "m-2", a},
		"other key":       {other, "m-1", a},
		"flipped bit":     {k, "m-1", flipped},
		"flipped nonce":   {k, "m-1", nonce},
		"too short":       {k, "m-1", a[:20]},
		"empty":           {k, "m-1", nil},
		"id with zero":    {k, "m-1\x00", a},
		"id as extension": {k, "m-", a},
	} {
		if got, err := tc.keys.Open(tc.id, tc.val); !errors.Is(err, ErrOpen) || got != "" {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

// TestSealUses: the old IBAN of a mandate and the IBAN of the club each
// open only under their own additional data.
func TestSealUses(t *testing.T) {
	k := mustNew(t, testKey(1))
	const iban = "DE89370400440532013000"
	cur, old, cred := k.Seal("m-1", iban), k.SealOld("m-1", iban), k.SealCreditor(iban)
	if got, err := k.OpenOld("m-1", old); err != nil || got != iban {
		t.Fatalf("OpenOld = %q, %v", got, err)
	}
	if got, err := k.OpenCreditor(cred); err != nil || got != iban {
		t.Fatalf("OpenCreditor = %q, %v", got, err)
	}
	for name, open := range map[string]func() (string, error){
		"old as current":      func() (string, error) { return k.Open("m-1", old) },
		"current as old":      func() (string, error) { return k.OpenOld("m-1", cur) },
		"old of another":      func() (string, error) { return k.OpenOld("m-2", old) },
		"creditor as current": func() (string, error) { return k.Open("m-1", cred) },
		"current as creditor": func() (string, error) { return k.OpenCreditor(cur) },
		"old as creditor":     func() (string, error) { return k.OpenCreditor(old) },
		"creditor other key":  func() (string, error) { return mustNew(t, testKey(2)).OpenCreditor(cred) },
	} {
		if got, err := open(); !errors.Is(err, ErrOpen) || got != "" {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

func TestDerivedKeys(t *testing.T) {
	k := mustNew(t, testKey(1))
	enc := mustNew(t, testKey(1))
	if k.Check() != enc.Check() || k.IBANHMAC("DE89") != enc.IBANHMAC("DE89") {
		t.Fatal("not stable for the same key")
	}
	other := mustNew(t, testKey(2))
	if k.Check() == other.Check() || k.IBANHMAC("DE89") == other.IBANHMAC("DE89") {
		t.Fatal("the same for another key")
	}
	if k.IBANHMAC("DE89") == k.IBANHMAC("DE90") || len(k.Check()) != 64 {
		t.Fatal("hmac")
	}
	// The derived keys differ from each other and from the data key.
	dk, err := vosdatakey.New(testKey(1))
	if err != nil {
		t.Fatal(err)
	}
	infos := []string{infoIBANEnc, infoIBANHMAC, infoKeyCheck, infoSEPAIDs}
	keys := [][]byte{testKey(1)}
	for _, info := range infos {
		keys = append(keys, dk.Derive(info).Bytes())
	}
	for i := range keys {
		for j := range i {
			if bytes.Equal(keys[i], keys[j]) {
				t.Errorf("keys %d and %d are equal", i, j)
			}
		}
	}
	// The key check is not the IBAN HMAC of its text.
	if k.Check() == k.IBANHMAC(checkText) {
		t.Error("key check and IBAN HMAC share a key")
	}
	if !bytes.Equal(k.SEPAIDKey(), enc.SEPAIDKey()) || bytes.Equal(k.SEPAIDKey(), other.SEPAIDKey()) || len(k.SEPAIDKey()) != 32 {
		t.Error("SEPA ID key")
	}
	k.SEPAIDKey()[0] ^= 1
	if !bytes.Equal(k.SEPAIDKey(), enc.SEPAIDKey()) {
		t.Error("SEPAIDKey hands out its own slice")
	}
	// The cipher key is none of the other keys: a value sealed with an
	// AEAD made from them does not open.
	for _, info := range infos[1:] {
		fake, err := dk.Derive(info).Seal([]byte("x"), additionalData("m"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Open("m", fake); !errors.Is(err, ErrOpen) {
			t.Errorf("cipher key equals the key of %q", info)
		}
	}
	if _, err := k.Open("m", mustSeal(t, dk.Derive(infoIBANEnc), "x", additionalData("m"))); err != nil {
		t.Errorf("the cipher key is not the key of %q: %v", infoIBANEnc, err)
	}
	if k.IBANHMAC("DE89") != hex.EncodeToString(dk.HMAC(infoIBANHMAC, []byte("DE89"))) || k.Check() != dk.Check(infoKeyCheck, checkText) {
		t.Error("HMAC keys differ from their infos")
	}
}

func mustSeal(t *testing.T, s *vosdatakey.Sub, plain string, ad []byte) []byte {
	t.Helper()
	sealed, err := s.Seal([]byte(plain), ad)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// TestErrors: the errors are those of sdk/vosdatakey.
func TestErrors(t *testing.T) {
	if _, err := New(nil); !errors.Is(err, vosdatakey.ErrKey) {
		t.Errorf("New: %v", err)
	}
	if _, err := mustNew(t, testKey(1)).Open("m", nil); !errors.Is(err, vosdatakey.ErrOpen) {
		t.Errorf("Open: %v", err)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("good", testKey(7))
	k, err := Load(good)
	if err != nil || k.Check() != mustNew(t, testKey(7)).Check() {
		t.Fatalf("load: %v", err)
	}
	for name, path := range map[string]string{
		"none":     "",
		"missing":  filepath.Join(dir, "missing"),
		"short":    write("short", testKey(7)[:31]),
		"long":     write("long", append(testKey(7), '\n')),
		"text":     write("text", []byte(strings.Repeat("secret-key-text!", 3))),
		"empty":    write("empty", nil),
		"a folder": dir,
	} {
		_, err := Load(path)
		if !errors.Is(err, ErrKey) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if strings.Contains(err.Error(), "secret-key-text") || strings.Contains(err.Error(), string(testKey(7))) {
			t.Errorf("%s: the error shows the key: %v", name, err)
		}
	}
}

// The test vector, recorded with the package before it used
// sdk/vosdatakey (key testKey(1)): the format and the derived keys must
// never change, or stored IBANs and settings.key_check break. The same
// vector is in sdk/vosdatakey.
const (
	vectorIBAN     = "DE89370400440532013000"
	vectorSealed   = "5ac871dfc4ddf90438cdacae847ea2b6ac01a0a4aab7c615d3c3282366e29a8a80d76bcb4b26eeb55d0d512c0a4816c44779"
	vectorCreditor = "c688dae564da09debc1ef62d7292b44b04e7b1c7220864b54dad88a90db95f2f60dd1690f70c647fcc42562bfb41c573a9a7"
	vectorCheck    = "00354ae2bdcf82b4f5f264c6212d5a9532e08a45e655849640d48bbd7dc9ea04"
	vectorIBANHMAC = "635895d17c5003839780793e0c3b6a26f4deb73c4a61b1a87b89d133c264c4e1"
	vectorSEPAKey  = "0cbef9c65d8c6ad5f317b414006f72da9be7a13f34d4c2d2910cb6b573ffe55e"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVector(t *testing.T) {
	k := mustNew(t, testKey(1))
	if got, err := k.Open("m-1", unhex(t, vectorSealed)); err != nil || got != vectorIBAN {
		t.Errorf("Open = %q, %v", got, err)
	}
	if got, err := k.OpenCreditor(unhex(t, vectorCreditor)); err != nil || got != vectorIBAN {
		t.Errorf("OpenCreditor = %q, %v", got, err)
	}
	if got := k.Check(); got != vectorCheck {
		t.Errorf("Check = %s", got)
	}
	if got := k.IBANHMAC(vectorIBAN); got != vectorIBANHMAC {
		t.Errorf("IBANHMAC = %s", got)
	}
	if got := hex.EncodeToString(k.SEPAIDKey()); got != vectorSEPAKey {
		t.Errorf("SEPAIDKey = %s", got)
	}
}
