//go:build unix

package backup

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGenerateKeyPair(t *testing.T) {
	now := time.Date(2026, 11, 19, 10, 0, 0, 500, time.UTC)
	k, err := GenerateKeyPair(now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(k.Identity, "AGE-SECRET-KEY-PQ-1") || !strings.HasPrefix(k.Recipient, "age1pq1") || !k.Created.Equal(now.Truncate(time.Second)) {
		t.Fatalf("%.30s… %.20s… %v", k.Identity, k.Recipient, k.Created)
	}
	ids, err := ReadIdentities(strings.NewReader(k.IdentityFile()))
	if err != nil || len(ids) != 1 {
		t.Fatalf("identity file: %v", err)
	}
	if r, kind, err := ParseRecipient(k.Recipient); err != nil || r != k.Recipient || kind != RecipientPQ {
		t.Fatalf("ParseRecipient: %q %v", kind, err)
	}
	// The recipients file is what Keygen writes.
	p := filepath.Join(t.TempDir(), "r.txt")
	if err := os.WriteFile(p, []byte(RecipientsFile(k.Recipient, k.Created)), 0o644); err != nil {
		t.Fatal(err)
	}
	if rs, err := ReadRecipients(p); err != nil || len(rs) != 1 {
		t.Fatalf("recipients file: %v", err)
	}
}

func TestParseRecipient(t *testing.T) {
	pq, err := GenerateKeyPair(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	const x = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"
	cases := []struct {
		name, in, kind string
	}{
		{"pq", pq.Recipient, RecipientPQ},
		{"pq with line break", pq.Recipient + "\n", RecipientPQ},
		{"x25519", x, RecipientX25519},
		{"empty", "", ""},
		{"two", x + "\n" + x, ""},
		{"comment", "# " + x, ""},
		{"space", " " + x, ""},
		{"identity", pq.Identity, ""},
		{"garbage", "age1nonsense", ""},
		{"crlf", x + "\r\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, kind, err := ParseRecipient(tc.in)
			if kind != tc.kind || (tc.kind == "") != (err != nil) {
				t.Fatalf("kind %q, err %v", kind, err)
			}
			if err != nil && (!errors.Is(err, ErrUsage) || (len(tc.in) > 8 && strings.Contains(err.Error(), tc.in))) {
				t.Errorf("error %v", err)
			}
		})
	}
}

func TestInstallRecipient(t *testing.T) {
	k, err := GenerateKeyPair(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	me := os.Geteuid()
	cases := []struct {
		name  string
		setup func(t *testing.T, request string)
		owner int
		ok    bool
		// kept: the request is not removed (its directory is refused).
		kept bool
	}{
		{"valid", func(t *testing.T, p string) { write(t, p, k.Recipient+"\n") }, me, true, false},
		{"valid without line break", func(t *testing.T, p string) { write(t, p, k.Recipient) }, me, true, false},
		{"symlink", func(t *testing.T, p string) {
			target := filepath.Join(filepath.Dir(p), "target.txt")
			write(t, target, k.Recipient+"\n")
			if err := os.Symlink(target, p); err != nil {
				t.Fatal(err)
			}
		}, me, false, false},
		{"too large", func(t *testing.T, p string) { write(t, p, k.Recipient+"\n"+strings.Repeat("#", MaxRecipientRequest)) }, me, false, false},
		{"no key", func(t *testing.T, p string) { write(t, p, "\n") }, me, false, false},
		{"two keys", func(t *testing.T, p string) { write(t, p, k.Recipient+"\n"+k.Recipient+"\n") }, me, false, false},
		{"an identity", func(t *testing.T, p string) { write(t, p, k.Identity+"\n") }, me, false, false},
		{"directory", func(t *testing.T, p string) {
			if err := os.Mkdir(p, 0o700); err != nil {
				t.Fatal(err)
			}
		}, me, false, false},
		{"missing", func(*testing.T, string) {}, me, false, false},
		{"foreign owner", func(t *testing.T, p string) { write(t, p, k.Recipient+"\n") }, me + 1, false, true},
	}
	if me == 0 {
		cases = append(cases, struct {
			name  string
			setup func(t *testing.T, request string)
			owner int
			ok    bool
			kept  bool
		}{"request of another user", func(t *testing.T, p string) {
			write(t, p, k.Recipient+"\n")
			if err := os.Chown(p, 65534, 65534); err != nil {
				t.Fatal(err)
			}
		}, me, false, false})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			request := filepath.Join(dir, "request.txt")
			tc.setup(t, request)
			recipients := filepath.Join(t.TempDir(), "backup-recipients.txt")
			kind, err := InstallRecipient(request, recipients, tc.owner, now)
			if tc.ok != (err == nil) {
				t.Fatalf("err %v", err)
			}
			if err != nil {
				if !errors.Is(err, ErrUsage) {
					t.Errorf("error %v does not wrap ErrUsage (exit 2)", err)
				}
				if strings.Contains(err.Error(), k.Recipient[10:40]) || strings.Contains(err.Error(), "AGE-SECRET") {
					t.Errorf("the error names the key: %v", err)
				}
				if _, serr := os.Lstat(recipients); !errors.Is(serr, fs.ErrNotExist) {
					t.Errorf("recipients file written: %v", serr)
				}
			} else {
				fi, serr := os.Stat(recipients)
				if serr != nil || fi.Mode().Perm() != 0o644 || kind != RecipientPQ || RecipientsState(recipients) != RecipientsOK {
					t.Fatalf("recipients file %v %v, kind %q", fi, serr, kind)
				}
				data, _ := os.ReadFile(recipients)
				if string(data) != RecipientsFile(k.Recipient, now) {
					t.Errorf("content %q", data)
				}
			}
			_, serr := os.Lstat(request)
			if gone := errors.Is(serr, fs.ErrNotExist); gone == tc.kept {
				t.Errorf("request removed %v, want %v", gone, !tc.kept)
			}
		})
	}
}

// An existing recipients file stays byte for byte; the request goes.
func TestInstallRecipientKeepsExisting(t *testing.T) {
	recipients := filepath.Join(t.TempDir(), "backup-recipients.txt")
	if _, _, err := Keygen(recipients, created); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(recipients)
	k, err := GenerateKeyPair(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request := filepath.Join(t.TempDir(), "request.txt")
	write(t, request, k.Recipient+"\n")
	if _, err := InstallRecipient(request, recipients, os.Geteuid(), time.Now()); !errors.Is(err, ErrRecipientsExist) || !errors.Is(err, ErrUsage) {
		t.Fatalf("err %v", err)
	}
	if after, _ := os.ReadFile(recipients); !bytes.Equal(before, after) {
		t.Fatal("recipients file changed")
	}
	if _, err := os.Lstat(request); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("request still there: %v", err)
	}
}

// A request directory that is a symlink is refused before anything is
// read or removed through it.
func TestInstallRecipientSymlinkDir(t *testing.T) {
	real := t.TempDir()
	request := filepath.Join(real, "request.txt")
	k, _ := GenerateKeyPair(time.Now())
	write(t, request, k.Recipient+"\n")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRecipient(filepath.Join(link, "request.txt"), filepath.Join(t.TempDir(), "r.txt"), os.Geteuid(), time.Now()); !errors.Is(err, ErrUsage) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(request); err != nil {
		t.Fatalf("the request behind the symlink was touched: %v", err)
	}
}

// A directory swapped between the check and the opening is left alone:
// its request is neither read nor removed.
func TestInstallRecipientDirSwapped(t *testing.T) {
	checked, other := t.TempDir(), t.TempDir()
	k, _ := GenerateKeyPair(time.Now())
	write(t, filepath.Join(checked, "request.txt"), k.Recipient+"\n")
	victim := filepath.Join(other, "request.txt")
	write(t, victim, k.Recipient+"\n")
	open := openRequestDir
	t.Cleanup(func() { openRequestDir = open })
	openRequestDir = func(string) (*os.Root, error) { return os.OpenRoot(other) }

	recipients := filepath.Join(t.TempDir(), "r.txt")
	if _, err := InstallRecipient(filepath.Join(checked, "request.txt"), recipients, os.Geteuid(), time.Now()); !errors.Is(err, ErrUsage) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("the request in the swapped directory was removed: %v", err)
	}
	if _, err := os.Stat(recipients); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("recipients written: %v", err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
