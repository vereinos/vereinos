//go:build !windows

package backup

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Keygen gives the recipients file 0644 whatever the umask: the core and
// the supervisor read it as their own users.
func TestKeygenIgnoresUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	p := filepath.Join(t.TempDir(), "backup-recipients.txt")
	if _, _, err := Keygen(p, created); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode %04o, want 0644", fi.Mode().Perm())
	}
}

func TestRecipientsState(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.txt")
	if _, _, err := Keygen(good, created); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked.txt")
	if _, _, err := Keygen(locked, created); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o200); err != nil {
		t.Fatal(err)
	}
	// A directory this user may not enter: stat fails as well.
	closed := filepath.Join(dir, "closed")
	if err := os.Mkdir(closed, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Keygen(filepath.Join(closed, "r.txt"), created); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(closed, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	empty := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(empty, []byte("# no key\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	open := filepath.Join(dir, "open.txt")
	if _, _, err := Keygen(open, created); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o666); err != nil {
		t.Fatal(err)
	}

	// root reads every file.
	unreadable := RecipientsUnreadable
	if os.Geteuid() == 0 {
		unreadable = RecipientsOK
	}
	for _, tc := range []struct {
		name, path, want string
	}{
		{"key", good, RecipientsOK},
		{"missing", filepath.Join(dir, "missing.txt"), RecipientsMissing},
		{"no read permission", locked, unreadable},
		{"directory closed", filepath.Join(closed, "r.txt"), unreadable},
		{"no key", empty, RecipientsInvalid},
		{"writable by others", open, RecipientsInvalid},
	} {
		if got := RecipientsState(tc.path); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
