package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
)

// runAuditAs runs `vos-core audit args…` on the fixture as user euid.
func (f *recoverFixture) runAuditAs(euid int, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runAudit(context.Background(), args, recoverEnv{
		environ: f.environ,
		stdout:  &out,
		stderr:  &errOut,
		euid:    func() int { return euid },
	})
	return code, out.String(), errOut.String()
}

func (f *recoverFixture) runAudit(args ...string) (int, string, string) {
	return f.runAuditAs(os.Geteuid(), args...)
}

// appendEntries writes n entries with the fixture's core.key.
func (f *recoverFixture) appendEntries(n int) {
	f.t.Helper()
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		f.t.Fatal(err)
	}
	for range n {
		if _, err := log.Append(context.Background(), audit.Entry{
			Actor:  audit.Actor{Type: audit.ActorUser, ID: accountA},
			Action: "member.update",
			Target: audit.Target{Type: "member", ID: "secret-member-id"},
		}); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *recoverFixture) auditCount() int {
	f.t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestAuditVerifyIntact(t *testing.T) {
	f := newRecoverFixture(t)
	f.appendEntries(3)
	code, stdout, stderr := f.runAudit("verify")
	if code != 0 || stdout != "audit log intact: 3 entries (seq 1–3)\n" {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if n := f.auditCount(); n != 3 {
		t.Fatalf("%d entries after verify, want 3: verify must not write", n)
	}
}

func TestAuditVerifyBroken(t *testing.T) {
	f := newRecoverFixture(t)
	f.appendEntries(3)
	if _, err := f.st.DB().Exec(`DROP TRIGGER audit_log_no_update`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`UPDATE audit_log SET action = 'member.create' WHERE seq = 2`); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := f.runAudit("verify")
	if code != exitBroken || stdout != "audit log broken at seq 2: mac_mismatch\n" {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if stderr != breakHint+"\n" || !strings.Contains(stderr, "Was tun bei Bruch?") {
		t.Fatalf("stderr %q, want the next step", stderr)
	}
	for _, leak := range []string{"secret-member-id", accountA, "member.create", string(testKey)} {
		if strings.Contains(stdout+stderr, leak) {
			t.Errorf("output reveals %q", leak)
		}
	}
}

func TestAuditVerifyRefuses(t *testing.T) {
	t.Run("no core.key", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.appendEntries(1)
		keyPath := filepath.Join(f.dir, auth.KeyFile)
		if err := os.Remove(keyPath); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := f.runAudit("verify")
		if code != exitConfig || stdout != "" || !strings.Contains(stderr, "backup of core.key") || strings.Contains(stderr, "next to core.db") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("audit verify created %s (%v)", keyPath, err)
		}
	})
	t.Run("unusable core.key", func(t *testing.T) {
		f := newRecoverFixture(t)
		if err := os.WriteFile(filepath.Join(f.dir, auth.KeyFile), []byte("short"), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := f.runAudit("verify"); code != exitConfig || stdout != "" || !strings.Contains(stderr, "exactly 32 bytes") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
	})
	t.Run("other core.key", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.appendEntries(2)
		if err := os.WriteFile(filepath.Join(f.dir, auth.KeyFile), bytes.Repeat([]byte{0x99}, auth.KeySize), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, stdout, _ := f.runAudit("verify"); code != exitBroken || !strings.HasPrefix(stdout, "audit log broken at seq 1: ") {
			t.Fatalf("exit %d, stdout %q", code, stdout)
		}
	})
	t.Run("no database", func(t *testing.T) {
		f := newRecoverFixture(t)
		empty := filepath.Join(t.TempDir(), "nothing")
		f.environ[1] = "VOS_DATA_DIR=" + empty
		code, stdout, stderr := f.runAudit("verify")
		if code != exitRuntime || stdout != "" || !strings.Contains(stderr, "no database") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		if _, err := os.Stat(empty); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("audit verify created %s (%v)", empty, err)
		}
	})
	t.Run("other user", func(t *testing.T) {
		if _, ok := fileOwner(must(os.Stat(os.Args[0]))); !ok {
			t.Skip("no file owners on this system")
		}
		f := newRecoverFixture(t)
		code, stdout, stderr := f.runAuditAs(os.Geteuid()+1, "verify")
		if code != exitConfig || stdout != "" || !strings.Contains(stderr, "sudo -u ") || !strings.Contains(stderr, "vos-core audit verify") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
	})
	t.Run("bad usage", func(t *testing.T) {
		f := newRecoverFixture(t)
		for _, args := range [][]string{nil, {"nope"}, {"verify", "extra"}, {"--verify"}, {"help"}} {
			if code, stdout, stderr := f.runAudit(args...); code != exitConfig || stdout != "" || !strings.Contains(stderr, "usage: vos-core audit verify") {
				t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
			}
		}
	})
	t.Run("help", func(t *testing.T) {
		f := newRecoverFixture(t)
		for _, arg := range []string{"-h", "--help"} {
			code, stdout, stderr := f.runAudit(arg)
			if code != 0 || stderr != "" || !strings.Contains(stdout, "usage: vos-core audit verify") || !strings.Contains(stdout, "3 broken") {
				t.Fatalf("%s: exit %d, stdout %q, stderr %q", arg, code, stdout, stderr)
			}
		}
	})
	t.Run("bad configuration", func(t *testing.T) {
		f := newRecoverFixture(t)
		f.environ = append(f.environ, "VOS_PUBLIC_URL=http://192.168.1.5")
		if code, stdout, stderr := f.runAudit("verify"); code != exitConfig || stdout != "" || !strings.Contains(stderr, "invalid configuration") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
	})
}

func TestIntactLine(t *testing.T) {
	cases := []struct {
		rep  audit.Report
		want string
	}{
		{audit.Report{Checked: 4711, FirstSeq: 120, LastSeq: 4830, Legacy: 12}, "audit log intact: 4711 entries (seq 120–4830), 12 older entries without checksum"},
		{audit.Report{Checked: 2, FirstSeq: 3, LastSeq: 4, Legacy: 1}, "audit log intact: 2 entries (seq 3–4), 1 older entry without checksum"},
		{audit.Report{Checked: 1, FirstSeq: 7, LastSeq: 7}, "audit log intact: 1 entry (seq 7–7)"},
		{audit.Report{Legacy: 3}, "audit log intact: no entries with checksum, 3 older entries without checksum"},
		{audit.Report{}, "audit log intact: no entries with checksum"},
	}
	for _, tc := range cases {
		if got := intactLine(tc.rep); got != tc.want {
			t.Errorf("intactLine(%+v) = %q, want %q", tc.rep, got, tc.want)
		}
	}
}
