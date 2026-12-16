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

	"github.com/vereinos/vereinos/core/internal/audit"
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

// ReadKey never creates a key and checks an existing one like LoadKey.
func TestReadKey(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadKey(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadKey without file = %v, want fs.ErrNotExist", err)
	}
	if _, err := os.Stat(filepath.Join(dir, KeyFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadKey created %s (%v)", KeyFile, err)
	}
	key, err := LoadKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadKey(dir); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("ReadKey = %x, %v; want the stored key", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, KeyFile), []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	var kerr *KeyError
	if _, err := ReadKey(dir); !errors.As(err, &kerr) {
		t.Fatalf("ReadKey of a short key = %v, want KeyError", err)
	}
}

// audit derives its key from the core key itself (it cannot import auth).
func TestAuditKeySize(t *testing.T) {
	if audit.KeySize != KeySize {
		t.Fatalf("audit.KeySize = %d, auth.KeySize = %d", audit.KeySize, KeySize)
	}
}

func TestLoadKeyRefusesWithDatabase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, dbFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := LoadKey(dir)
	if !errors.Is(err, ErrKeyMissingWithData) || key != nil {
		t.Fatalf("LoadKey = %x, %v; want ErrKeyMissingWithData", key, err)
	}
	if !strings.Contains(err.Error(), filepath.Join(dir, KeyFile)) {
		t.Errorf("error %q lacks the path", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, KeyFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("core.key after the refusal: %v, want none", err)
	}
}

func TestLoadKeyReadsExisting(t *testing.T) {
	for _, withDB := range []bool{false, true} {
		t.Run(map[bool]string{false: "without core.db", true: "with core.db"}[withDB], func(t *testing.T) {
			dir := t.TempDir()
			want := bytes.Repeat([]byte{7}, KeySize)
			if err := os.WriteFile(filepath.Join(dir, KeyFile), want, 0o600); err != nil {
				t.Fatal(err)
			}
			if withDB {
				if err := os.WriteFile(filepath.Join(dir, dbFile), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := LoadKey(dir)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("LoadKey = %x, %v; want %x", got, err, want)
			}
			if data, _ := os.ReadFile(filepath.Join(dir, KeyFile)); !bytes.Equal(data, want) {
				t.Fatal("LoadKey changed core.key")
			}
		})
	}
}

func TestLoadKeyRejectsWithDatabase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, dbFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, KeyFile), make([]byte, 31), 0o600); err != nil {
		t.Fatal(err)
	}
	var kerr *KeyError
	if _, err := LoadKey(dir); !errors.As(err, &kerr) || errors.Is(err, ErrKeyMissingWithData) {
		t.Fatalf("LoadKey = %v, want a KeyError", err)
	}
}

func TestCreateKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := CreateKey(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, KeyFile)
	key, err := os.ReadFile(path)
	if err != nil || len(key) != KeySize || bytes.Equal(key, make([]byte, KeySize)) {
		t.Fatalf("core.key = %d bytes, %v; want %d random bytes", len(key), err, KeySize)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("core.key mode %04o, want 0600", info.Mode().Perm())
	}
	if got, err := LoadKey(dir); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("LoadKey after CreateKey = %x, %v; want the created key", got, err)
	}

	err = CreateKey(dir)
	if !errors.Is(err, ErrKeyExists) {
		t.Fatalf("second CreateKey = %v, want ErrKeyExists", err)
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(again, key) {
		t.Fatal("second CreateKey changed core.key")
	}
}
