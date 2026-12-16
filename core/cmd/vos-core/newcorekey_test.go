package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
)

// keyDir is a data directory with or without core.db and core.key.
func keyDir(t *testing.T, db bool, key []byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if db {
		if err := os.WriteFile(filepath.Join(dir, "core.db"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if key != nil {
		if err := os.WriteFile(filepath.Join(dir, auth.KeyFile), key, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadCoreKey(t *testing.T) {
	cases := []struct {
		name      string
		db        bool
		key       []byte
		code      int
		stderrHas []string
		keyAfter  bool
	}{
		{name: "first start", keyAfter: true},
		{name: "existing key with core.db", db: true, key: testKey, keyAfter: true},
		{name: "core.db without key", db: true, code: exitConfig,
			stderrHas: []string{"core.key is missing", "core.db exists", "docs/backup.md", "vos-core --new-core-key", "lost for good"}},
		{name: "key of wrong size", db: true, key: make([]byte, 31), code: exitConfig, stderrHas: []string{"exactly 32 bytes"}, keyAfter: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := keyDir(t, tc.db, tc.key)
			var stderr strings.Builder
			key, code := loadCoreKey(dir, &stderr)
			if code != tc.code {
				t.Fatalf("exit %d, want %d; stderr:\n%s", code, tc.code, stderr.String())
			}
			if (code == 0) != (len(key) == auth.KeySize) {
				t.Fatalf("key of %d bytes with exit %d", len(key), code)
			}
			if tc.key != nil && code == 0 && !bytes.Equal(key, tc.key) {
				t.Fatal("loaded another key than the existing one")
			}
			for _, s := range tc.stderrHas {
				if !strings.Contains(stderr.String(), s) {
					t.Errorf("stderr lacks %q:\n%s", s, stderr.String())
				}
			}
			if code == 0 && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			_, err := os.Stat(filepath.Join(dir, auth.KeyFile))
			if exists := err == nil; exists != tc.keyAfter {
				t.Fatalf("core.key exists = %v, want %v", exists, tc.keyAfter)
			}
		})
	}
}

// TestMainRefusesWithoutCoreKey runs the built program on a data directory
// with core.db but without core.key: it ends with exit code 2 and the hint
// before the server starts, and creates no key.
func TestMainRefusesWithoutCoreKey(t *testing.T) {
	dir := keyDir(t, true, nil)
	cfgFile := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = []string{"VOS_CORE_TEST_RUN_MAIN=1", "VOS_DATA_DIR=" + dir, "VOS_ADDR=127.0.0.1:1", "VOS_CONFIG=" + cfgFile}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != exitConfig {
		t.Fatalf("exit = %v, want code %d; stderr:\n%s", err, exitConfig, stderr.String())
	}
	for _, s := range []string{"--new-core-key", "docs/backup.md", filepath.Join(dir, auth.KeyFile)} {
		if !strings.Contains(stderr.String(), s) {
			t.Errorf("stderr lacks %q:\n%s", s, stderr.String())
		}
	}
	if strings.Contains(stderr.String(), "listening") || stdout.Len() != 0 {
		t.Errorf("the server started; stdout %q, stderr:\n%s", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, auth.KeyFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("core.key after the refusal: %v, want none", err)
	}
}

func TestNewCoreKey(t *testing.T) {
	existing := bytes.Repeat([]byte{9}, auth.KeySize)
	cases := []struct {
		name      string
		db        bool
		key       []byte
		noDir     bool
		locked    bool
		otherUser bool
		code      int
		stderrHas []string
	}{
		{name: "core.db without key", db: true, code: 0,
			stderrHas: []string{"Created a new core.key", "data_key", "TOTP", "audit log", "pairwise", "systemctl start vereinos", "docs/backup.md"}},
		{name: "empty data directory", code: 0, stderrHas: []string{"Created a new core.key"}},
		{name: "key exists", db: true, key: existing, code: exitConfig, stderrHas: []string{"core.key exists; nothing changed (there is no rotation)"}},
		{name: "key exists without core.db", key: existing, code: exitConfig, stderrHas: []string{"nothing changed"}},
		{name: "vos-core runs", db: true, locked: true, code: exitRuntime, stderrHas: []string{"stop vos-core first"}},
		{name: "wrong user", db: true, otherUser: true, code: exitConfig, stderrHas: []string{"sudo -u", "vos-core --new-core-key"}},
		{name: "no data directory", noDir: true, code: exitRuntime, stderrHas: []string{"there is no data directory"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.otherUser && runtime.GOOS == "windows" {
				t.Skip("no file owner")
			}
			dir := keyDir(t, tc.db, tc.key)
			if tc.noDir {
				dir = filepath.Join(t.TempDir(), "missing")
			}
			if tc.locked {
				unlock, err := backup.TryLock(filepath.Join(dir, coreLockFile))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = unlock() }()
			}
			cfgFile := filepath.Join(t.TempDir(), "core.json")
			if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			euid := os.Geteuid()
			if tc.otherUser {
				euid++
			}
			var stdout, stderr strings.Builder
			code, serve := dispatch([]string{"--new-core-key"}, recoverEnv{
				environ: []string{"VOS_CONFIG=" + cfgFile, "VOS_DATA_DIR=" + dir},
				stdout:  &stdout, stderr: &stderr,
				euid: func() int { return euid },
				now:  time.Now,
			})
			if serve || code != tc.code {
				t.Fatalf("dispatch = %d, %v; want %d; stderr:\n%s", code, serve, tc.code, stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			for _, s := range tc.stderrHas {
				if !strings.Contains(stderr.String(), s) {
					t.Errorf("stderr lacks %q:\n%s", s, stderr.String())
				}
			}
			keyPath := filepath.Join(dir, auth.KeyFile)
			data, err := os.ReadFile(keyPath)
			switch {
			case tc.key != nil:
				if !bytes.Equal(data, tc.key) {
					t.Fatal("core.key changed")
				}
			case tc.code != 0:
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("core.key after exit %d: %v, want none", tc.code, err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains([]byte(stderr.String()), data) {
					t.Error("stderr holds the key")
				}
				// The next start loads the new key.
				var hint strings.Builder
				key, code := loadCoreKey(dir, &hint)
				if code != 0 || !bytes.Equal(key, data) {
					t.Fatalf("start after --new-core-key: exit %d, %s", code, hint.String())
				}
			}
		})
	}
}

func TestUsageNamesNewCoreKey(t *testing.T) {
	if !strings.Contains(coreUsage, "vos-core --new-core-key ") {
		t.Error("usage lacks --new-core-key")
	}
}
