package crypt

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	keys := [][]byte{testKey(1), k.ibanHMAC, k.keyCheck, k.sepaIDs}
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
	// The cipher key is neither of the HMAC keys: a value sealed with an
	// AEAD made from them does not open.
	if !bytes.Equal(k.SEPAIDKey(), enc.SEPAIDKey()) || bytes.Equal(k.SEPAIDKey(), other.SEPAIDKey()) || len(k.SEPAIDKey()) != 32 {
		t.Error("SEPA ID key")
	}
	k.SEPAIDKey()[0] ^= 1
	if !bytes.Equal(k.SEPAIDKey(), enc.SEPAIDKey()) {
		t.Error("SEPAIDKey hands out its own slice")
	}
	for _, raw := range [][]byte{k.ibanHMAC, k.keyCheck, k.sepaIDs} {
		aead, err := newAEAD(raw)
		if err != nil {
			t.Fatal(err)
		}
		fake := &Keys{aead: aead}
		if _, err := k.Open("m", fake.Seal("m", "x")); !errors.Is(err, ErrOpen) {
			t.Error("cipher key equals an HMAC key")
		}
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
