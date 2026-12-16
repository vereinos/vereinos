package vosdatakey_test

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

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, vosdatakey.KeySize) }

func mustNew(t *testing.T, raw []byte) *vosdatakey.Key {
	t.Helper()
	k, err := vosdatakey.New(raw)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func mustSeal(t *testing.T, s *vosdatakey.Sub, plain, ad []byte) []byte {
	t.Helper()
	sealed, err := s.Seal(plain, ad)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The test vector of modules/beitraege/internal/crypt, recorded before it
// used this package, with its infos and additional data written out.
const (
	vectorPlain    = "DE89370400440532013000"
	vectorEncInfo  = "beitraege iban enc v1"
	vectorSealed   = "5ac871dfc4ddf90438cdacae847ea2b6ac01a0a4aab7c615d3c3282366e29a8a80d76bcb4b26eeb55d0d512c0a4816c44779"
	vectorAD       = "mandates.iban\x00m-1"
	vectorCreditor = "c688dae564da09debc1ef62d7292b44b04e7b1c7220864b54dad88a90db95f2f60dd1690f70c647fcc42562bfb41c573a9a7"
	vectorCredAD   = "settings.creditor_iban"
	vectorCheck    = "00354ae2bdcf82b4f5f264c6212d5a9532e08a45e655849640d48bbd7dc9ea04"
	vectorHMAC     = "635895d17c5003839780793e0c3b6a26f4deb73c4a61b1a87b89d133c264c4e1"
	vectorSEPAKey  = "0cbef9c65d8c6ad5f317b414006f72da9be7a13f34d4c2d2910cb6b573ffe55e"
)

func TestVector(t *testing.T) {
	k := mustNew(t, testKey(1))
	enc := k.Derive(vectorEncInfo)
	for name, tc := range map[string]struct{ sealed, ad string }{
		"mandate":  {vectorSealed, vectorAD},
		"creditor": {vectorCreditor, vectorCredAD},
	} {
		if got, err := enc.Open(unhex(t, tc.sealed), []byte(tc.ad)); err != nil || string(got) != vectorPlain {
			t.Errorf("%s: Open = %q, %v", name, got, err)
		}
	}
	if got := k.Check("beitraege key check v1", "vereinos beitraege key check v1"); got != vectorCheck {
		t.Errorf("Check = %s", got)
	}
	if got := hex.EncodeToString(k.HMAC("beitraege iban hmac v1", []byte(vectorPlain))); got != vectorHMAC {
		t.Errorf("HMAC = %s", got)
	}
	if got := hex.EncodeToString(k.Derive("beitraege sepa ids v1").Bytes()); got != vectorSEPAKey {
		t.Errorf("Bytes = %s", got)
	}
}

func TestSealOpen(t *testing.T) {
	k := mustNew(t, testKey(1))
	s := k.Derive("test enc v1")
	plain := []byte("DE89370400440532013000")
	ad := []byte("table.column\x00r-1")
	a := mustSeal(t, s, plain, ad)
	b := mustSeal(t, s, plain, ad)
	if got, err := s.Open(a, ad); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Open(Seal(x)) = %q, %v", got, err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same value are equal")
	}
	if bytes.Contains(a, plain) || len(a) != 12+len(plain)+16 {
		t.Fatalf("sealed value %x", a)
	}
	if got, err := s.Open(mustSeal(t, s, nil, nil), nil); err != nil || len(got) != 0 {
		t.Fatalf("empty plain text: %q, %v", got, err)
	}
	flip := func(i int) []byte {
		c := bytes.Clone(a)
		c[i] ^= 1
		return c
	}
	for name, tc := range map[string]struct {
		sub    *vosdatakey.Sub
		sealed []byte
		ad     string
	}{
		"other ad":        {s, a, "table.column\x00r-2"},
		"no ad":           {s, a, ""},
		"other key":       {mustNew(t, testKey(2)).Derive("test enc v1"), a, string(ad)},
		"other info":      {k.Derive("test enc v2"), a, string(ad)},
		"flipped nonce":   {s, flip(0), string(ad)},
		"flipped text":    {s, flip(12), string(ad)},
		"flipped tag":     {s, flip(len(a) - 1), string(ad)},
		"too short":       {s, a[:27], string(ad)},
		"empty":           {s, nil, string(ad)},
		"ad with zero":    {s, a, string(ad) + "\x00"},
		"ad as prefix":    {s, a, "table.column\x00r-"},
		"ad as extension": {s, a, string(ad) + "0"},
	} {
		if got, err := tc.sub.Open(tc.sealed, []byte(tc.ad)); !errors.Is(err, vosdatakey.ErrOpen) || got != nil {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

func TestDerive(t *testing.T) {
	raw := testKey(1)
	k := mustNew(t, raw)
	same := mustNew(t, testKey(1))
	other := mustNew(t, testKey(2))
	msg := []byte("message")
	infos := []string{"a v1", "b v1", "a v2", ""}
	seen := map[string]string{hex.EncodeToString(raw): "raw key"}
	for _, info := range infos {
		key := k.Derive(info).Bytes()
		if len(key) != vosdatakey.KeySize {
			t.Errorf("%q: %d bytes", info, len(key))
		}
		if prev, ok := seen[hex.EncodeToString(key)]; ok {
			t.Errorf("key of %q equals %s", info, prev)
		}
		seen[hex.EncodeToString(key)] = "key of " + info
		if !bytes.Equal(key, same.Derive(info).Bytes()) || !bytes.Equal(k.HMAC(info, msg), same.HMAC(info, msg)) {
			t.Errorf("%q: not stable for the same key", info)
		}
		if bytes.Equal(key, other.Derive(info).Bytes()) || bytes.Equal(k.HMAC(info, msg), other.HMAC(info, msg)) {
			t.Errorf("%q: the same for another key", info)
		}
		if len(k.HMAC(info, msg)) != 32 || len(k.Check(info, "text")) != 64 {
			t.Errorf("%q: hmac size", info)
		}
	}
	if bytes.Equal(k.HMAC("a v1", msg), k.HMAC("b v1", msg)) || k.Check("a v1", "t") == k.Check("b v1", "t") {
		t.Error("HMAC the same for two infos")
	}
	if bytes.Equal(k.HMAC("a v1", msg), k.HMAC("a v1", []byte("other"))) {
		t.Error("HMAC the same for two messages")
	}
	if k.Check("a v1", "t") != hex.EncodeToString(k.HMAC("a v1", []byte("t"))) {
		t.Error("Check is not the HMAC in hex")
	}
}

// TestCopies: neither New nor Bytes share a slice with the caller.
func TestCopies(t *testing.T) {
	raw := testKey(1)
	k := mustNew(t, raw)
	want := mustNew(t, testKey(1)).Derive("x").Bytes()
	raw[0] ^= 1
	if !bytes.Equal(k.Derive("x").Bytes(), want) {
		t.Error("New keeps the caller's slice")
	}
	s := k.Derive("x")
	b := s.Bytes()
	b[0] ^= 1
	if !bytes.Equal(s.Bytes(), want) {
		t.Error("Bytes hands out its own slice")
	}
	sealed := mustSeal(t, s, []byte("v"), nil)
	if got, err := s.Open(sealed, nil); err != nil || string(got) != "v" {
		t.Errorf("Open after changing Bytes: %q, %v", got, err)
	}
}

func TestNew(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33, 64} {
		if _, err := vosdatakey.New(make([]byte, n)); !errors.Is(err, vosdatakey.ErrKey) {
			t.Errorf("%d bytes: %v", n, err)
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
	k, err := vosdatakey.Load(good)
	if err != nil || k.Check("c", "t") != mustNew(t, testKey(7)).Check("c", "t") {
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
		_, err := vosdatakey.Load(path)
		if !errors.Is(err, vosdatakey.ErrKey) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if strings.Contains(err.Error(), "secret-key-text") || strings.Contains(err.Error(), string(testKey(7))) {
			t.Errorf("%s: the error shows the key: %v", name, err)
		}
	}
}
