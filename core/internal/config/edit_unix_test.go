//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// withUmask sets the process umask until the test ends.
func withUmask(t *testing.T, mask int) {
	t.Helper()
	old := syscall.Umask(mask)
	t.Cleanup(func() { syscall.Umask(old) })
}

func dirMode(t *testing.T, dir string) os.FileMode {
	t.Helper()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestSetCreatesDirs0755DespiteUmask(t *testing.T) {
	withUmask(t, 0o002)
	useEUID(t, 0)
	base := t.TempDir()
	path := filepath.Join(base, "etc", "vereinos", "core.json")
	_, err := Set(path, "tls", "off")
	for _, d := range []string{filepath.Dir(path), filepath.Join(base, "etc")} {
		if got := dirMode(t, d); got != 0o755 {
			t.Errorf("%s: mode %04o, want 0755", d, got)
		}
	}
	if os.Geteuid() == 0 {
		if err != nil {
			t.Fatalf("Set as root: %v", err)
		}
		if got := readConfig(t, path); !strings.Contains(got, `"tls": "off"`) {
			t.Fatalf("file %q", got)
		}
		return
	}
	// Not really root: the new directory belongs to the test user, but its
	// mode passes the rule.
	if err == nil || !strings.Contains(err.Error(), "not root") || strings.Contains(err.Error(), "writable") {
		t.Fatalf("err %v; want only the owner rejected", err)
	}
}

func TestSetKeepsModeOfExistingDirs(t *testing.T) {
	withUmask(t, 0o002)
	if os.Geteuid() == 0 {
		useEUID(t, 1000) // a 0775 directory is fine for non-root only
	}
	parent := filepath.Join(t.TempDir(), "etc")
	if err := os.Mkdir(parent, 0o775); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o775); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "vereinos", "core.json")
	if _, err := Set(path, "tls", "off"); err != nil {
		t.Fatal(err)
	}
	if got := dirMode(t, parent); got != 0o775 {
		t.Errorf("existing %s: mode %04o, want 0775 unchanged", parent, got)
	}
	if got := dirMode(t, filepath.Dir(path)); got != 0o755 {
		t.Errorf("new %s: mode %04o, want 0755", filepath.Dir(path), got)
	}
	// set again: the directory exists now and keeps its mode
	if err := os.Chmod(filepath.Dir(path), 0o775); err != nil {
		t.Fatal(err)
	}
	if _, err := Set(path, "log_level", "debug"); err != nil {
		t.Fatal(err)
	}
	if got := dirMode(t, filepath.Dir(path)); got != 0o775 {
		t.Errorf("existing %s: mode %04o, want 0775 unchanged", filepath.Dir(path), got)
	}
}

func TestSetKeepsModeOfSwappedDir(t *testing.T) {
	withUmask(t, 0o002)
	base := t.TempDir()
	dir := filepath.Join(base, "neu")
	other := filepath.Join(base, "geheim")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "data"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := afterMkdir
	t.Cleanup(func() { afterMkdir = old })
	swapped := false
	afterMkdir = func() {
		if swapped {
			return
		}
		swapped = true
		if err := os.Remove(dir); err != nil {
			t.Error(err)
		}
		if err := os.Rename(other, dir); err != nil {
			t.Error(err)
		}
	}
	_, _ = Set(filepath.Join(dir, "core.json"), "tls", "off") // only the mode matters here
	if !swapped {
		t.Fatal("afterMkdir did not run")
	}
	if got := dirMode(t, dir); got != 0o700 {
		t.Errorf("swapped %s: mode %04o, want 0700 unchanged", dir, got)
	}
}

func TestDirOwnerMessage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my conf")
	if err := os.Mkdir(dir, 0o775); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o775); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = checkDirOwner(dir, info, 0)
	if err == nil {
		t.Fatal("0775 accepted as root")
	}
	msg := err.Error()
	q := "'" + dir + "'"
	if want := "fix: sudo chown root " + q + " && sudo chmod go-w " + q; !strings.HasSuffix(msg, want) {
		t.Errorf("message %q\nwant suffix %q", msg, want)
	}
	if !strings.Contains(msg, "(mode 0775)") {
		t.Errorf("message %q without mode", msg)
	}
	if uid := os.Geteuid(); uid != 0 {
		if n := strings.Count(msg, "uid "); n != 1 {
			t.Errorf("message %q names the uid %d times, want once", msg, n)
		}
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/etc/vereinos":  "/etc/vereinos",
		"/srv/my conf":   "'/srv/my conf'",
		"/srv/it's":      `'/srv/it'\''s'`,
		"/srv/$HOME":     "'/srv/$HOME'",
		"":               "''",
		"/opt/v-1.2_a=b": "/opt/v-1.2_a=b",
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %s, want %s", in, got, want)
		}
	}
}
