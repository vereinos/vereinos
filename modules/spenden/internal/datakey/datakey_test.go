package datakey

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkVector is Check("spenden key check v1", "vereinos spenden key
// check v1") of the key 32 × 0x01. sdk/vosdatakey must give the same, so
// that the key_check written now stays valid after the switch.
const checkVector = "c1f88d1dd58bef5973e72d8c5dc93e4ffc4253b8be83e194dd2c1fc3e80f42b6"

func TestCheckVector(t *testing.T) {
	k, err := New(bytes.Repeat([]byte{1}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Check("spenden key check v1", "vereinos spenden key check v1"); got != checkVector {
		t.Fatalf("Check = %s", got)
	}
	other, _ := New(bytes.Repeat([]byte{2}, KeySize))
	if other.Check("spenden key check v1", "vereinos spenden key check v1") == checkVector {
		t.Fatal("another key gives the same check")
	}
	if k.Check("beitraege key check v1", "vereinos spenden key check v1") == checkVector {
		t.Fatal("another info gives the same check")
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
	good := write("good", bytes.Repeat([]byte{7}, KeySize))
	if _, err := Load(good); err != nil {
		t.Fatal(err)
	}
	secret := "geheimer-schluessel-text-0123456"
	for name, path := range map[string]string{
		"empty path": "", "missing": filepath.Join(dir, "none"), "dir": dir,
		"short":   write("short", bytes.Repeat([]byte{7}, KeySize-1)),
		"newline": write("newline", append(bytes.Repeat([]byte{7}, KeySize), '\n')),
		"text":    write("text", []byte(secret+"789")),
	} {
		_, err := Load(path)
		if !errors.Is(err, ErrKey) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", name, err)
		}
	}
	raw := bytes.Repeat([]byte{3}, KeySize)
	k, _ := New(raw)
	want := k.Check("i", "t")
	raw[0] = 9
	if k.Check("i", "t") != want {
		t.Fatal("New does not copy raw")
	}
}
