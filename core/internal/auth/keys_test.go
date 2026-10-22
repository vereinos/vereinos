package auth

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadKeyCreatesFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	key, err := LoadKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != KeySize || bytes.Equal(key, make([]byte, KeySize)) {
		t.Fatalf("key of %d bytes, want %d random bytes", len(key), KeySize)
	}
	info, err := os.Stat(filepath.Join(dir, KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("core.key mode %04o, want 0600", info.Mode().Perm())
	}
	again, err := LoadKey(dir)
	if err != nil || !bytes.Equal(again, key) {
		t.Fatalf("second LoadKey = %x, %v; want the same key", again, err)
	}
}

func TestLoadKeyRejects(t *testing.T) {
	cases := []struct {
		name    string
		data    []byte
		mode    fs.FileMode
		unix    bool
		problem string
	}{
		{"too short", make([]byte, 31), 0o600, false, "exactly 32 bytes"},
		{"too long", make([]byte, 33), 0o600, false, "exactly 32 bytes"},
		{"empty", nil, 0o600, false, "exactly 32 bytes"},
		{"readable by group and others", make([]byte, 32), 0o644, true, "mode 0644"},
		{"writable by group", make([]byte, 32), 0o620, true, "mode 0620"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.unix && runtime.GOOS == "windows" {
				t.Skip("no Unix permissions")
			}
			dir := t.TempDir()
			path := filepath.Join(dir, KeyFile)
			if err := os.WriteFile(path, tc.data, tc.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tc.mode); err != nil { // umask
				t.Fatal(err)
			}
			_, err := LoadKey(dir)
			var kerr *KeyError
			if !errors.As(err, &kerr) || !strings.Contains(err.Error(), tc.problem) || !strings.Contains(err.Error(), path) {
				t.Fatalf("LoadKey = %v, want a KeyError about %q", err, tc.problem)
			}
			if data, _ := os.ReadFile(path); !bytes.Equal(data, tc.data) {
				t.Fatal("LoadKey changed a rejected key file")
			}
		})
	}
}

func TestSealSecret(t *testing.T) {
	aead, err := newTOTPCipher(testKey)
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("12345678901234567890")
	sealed := sealSecret(aead, "acc-1", secret)
	if len(sealed) != 48 || bytes.Contains(sealed, secret) {
		t.Fatalf("sealed = %x", sealed)
	}
	if got, err := openSecret(aead, "acc-1", sealed); err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("openSecret = %q, %v", got, err)
	}
	if _, err := openSecret(aead, "acc-2", sealed); err == nil {
		t.Fatal("secret of another account opened")
	}
	other, _ := newTOTPCipher(bytes.Repeat([]byte{1}, KeySize))
	if _, err := openSecret(other, "acc-1", sealed); err == nil {
		t.Fatal("secret opened with another core key")
	}
	if _, err := openSecret(aead, "acc-1", sealed[:10]); err == nil {
		t.Fatal("short secret opened")
	}
	if _, err := newTOTPCipher(make([]byte, 16)); err == nil {
		t.Fatal("accepted a 16-byte core key")
	}
}
