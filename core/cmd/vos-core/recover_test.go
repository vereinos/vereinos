package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const (
	accountA = "00000000-0000-4000-8000-00000000000a"
	accountB = "00000000-0000-4000-8000-00000000000b"
)

// recoverFixture is a data directory with a migrated core.db.
type recoverFixture struct {
	t       *testing.T
	dir     string
	st      *store.Store
	environ []string
	now     time.Time
}

func newRecoverFixture(t *testing.T, accounts ...string) *recoverFixture {
	t.Helper()
	dir := t.TempDir()
	cfgFile := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	// The same key as newTestCore, so both write one chain.
	if err := os.WriteFile(filepath.Join(dir, auth.KeyFile), testKey, 0o600); err != nil {
		t.Fatal(err)
	}
	f := &recoverFixture{t: t, dir: dir, st: st, environ: []string{"VOS_CONFIG=" + cfgFile, "VOS_DATA_DIR=" + dir}, now: time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)}
	for i, id := range accounts {
		f.addAccount(id, []string{"Vorstand", "Kasse"}[i%2])
	}
	return f
}

func (f *recoverFixture) addAccount(id, name string) {
	f.t.Helper()
	if _, err := f.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, '2026-10-01T08:00:00Z')`, id, name); err != nil {
		f.t.Fatal(err)
	}
}

// addOrphanAdmin gives admin to a principal without an account. Only this
// insert bypasses the trigger role_assignments_need_account.
func (f *recoverFixture) addOrphanAdmin(id string) {
	f.t.Helper()
	err := f.st.Tx(context.Background(), func(tx *sql.Tx) error {
		var trigger string
		if err := tx.QueryRow(`SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'role_assignments_need_account'`).Scan(&trigger); err != nil {
			return err
		}
		if _, err := tx.Exec(`DROP TRIGGER role_assignments_need_account`); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-01-01T00:00:00Z')`, id); err != nil {
			return err
		}
		_, err := tx.Exec(trigger)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// run runs `vos-core recover args…` as the owner of core.db.
func (f *recoverFixture) run(args ...string) (code int, stdout, stderr string) {
	return f.runAs(os.Geteuid(), args...)
}

func (f *recoverFixture) runAs(euid int, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runRecover(context.Background(), args, recoverEnv{
		environ: f.environ,
		stdout:  &out,
		stderr:  &errOut,
		euid:    func() int { return euid },
		now:     func() time.Time { return f.now },
	})
	return code, out.String(), errOut.String()
}

// token returns the token of a printed link and checks the link.
func (f *recoverFixture) token(stdout string) string {
	f.t.Helper()
	prefix := config.Defaults().PublicURL + "/wiederherstellen#"
	if !strings.HasPrefix(stdout, prefix) || !strings.HasSuffix(stdout, "\n") || strings.Count(stdout, "\n") != 1 {
		f.t.Fatalf("stdout = %q, want exactly one line with the link", stdout)
	}
	return strings.TrimSuffix(strings.TrimPrefix(stdout, prefix), "\n")
}

func (f *recoverFixture) storedHashes() [][]byte {
	f.t.Helper()
	rows, err := f.st.DB().Query(`SELECT token_hash FROM recovery_tokens`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var h []byte
		if err := rows.Scan(&h); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, h)
	}
	return out
}

func TestRecoverOneAccount(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	code, stdout, stderr := f.run()
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	token := f.token(stdout)
	if strings.Contains(stderr, token) {
		t.Fatal("the token reached stderr")
	}
	if !strings.Contains(stderr, "30 minutes") || !strings.Contains(stderr, "Vorstand") {
		t.Fatalf("stderr lacks the hints:\n%s", stderr)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token %q is not 32 bytes base64url (%v)", token, err)
	}
	sum := sha256.Sum256(raw)
	hashes := f.storedHashes()
	if len(hashes) != 1 || !bytes.Equal(hashes[0], sum[:]) {
		t.Fatalf("stored %x, want only SHA-256 of the token", hashes)
	}
	var expires string
	if err := f.st.DB().QueryRow(`SELECT expires_at FROM recovery_tokens`).Scan(&expires); err != nil || expires != "2026-10-22T09:30:00Z" {
		t.Fatalf("expires_at = %q (%v), want 30 minutes after the injected clock", expires, err)
	}
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	recs, err := log.List(context.Background(), audit.Filter{Action: "auth.recover_issued"})
	if err != nil || len(recs) != 1 || recs[0].Actor != (audit.Actor{Type: "system", ID: "cli"}) || recs[0].Target.ID != accountA {
		t.Fatalf("audit = %+v (%v)", recs, err)
	}
	// The entry carries a MAC from core.key.
	if rep, err := audit.Verify(context.Background(), f.st.DB(), testKey); err != nil || rep.Break != nil || rep.Checked != 1 || rep.Legacy != 0 {
		t.Fatalf("Verify = %+v, %v; want one entry with MAC", rep, err)
	}

	// A second call replaces the first link.
	f.now = f.now.Add(time.Minute)
	if code, stdout, _ = f.run(); code != 0 {
		t.Fatalf("second call: exit %d", code)
	}
	second := f.token(stdout)
	sum2 := sha256.Sum256(must(base64.RawURLEncoding.DecodeString(second)))
	if hashes := f.storedHashes(); len(hashes) != 1 || !bytes.Equal(hashes[0], sum2[:]) || second == token {
		t.Fatal("the second link did not replace the first")
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestRecoverSeveralAccounts(t *testing.T) {
	f := newRecoverFixture(t, accountA, accountB)
	code, stdout, stderr := f.run()
	if code != exitRuntime || stdout != "" {
		t.Fatalf("exit %d, stdout %q; want 1 and nothing on stdout", code, stdout)
	}
	for _, want := range []string{"--account", accountA, accountB, "Vorstand", "Kasse", "PASSKEYS", "TOTP", "2026-10-01T08:00:00Z"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("list lacks %q:\n%s", want, stderr)
		}
	}
	if len(f.storedHashes()) != 0 {
		t.Fatal("a token was stored without a chosen account")
	}

	code, stdout, _ = f.run("--account", accountB)
	if code != 0 {
		t.Fatalf("--account: exit %d", code)
	}
	f.token(stdout)
	var acc string
	if err := f.st.DB().QueryRow(`SELECT account_id FROM recovery_tokens`).Scan(&acc); err != nil || acc != accountB {
		t.Fatalf("token for %q (%v), want %s", acc, err, accountB)
	}

	code, stdout, stderr = f.run("--account", "00000000-0000-4000-8000-0000000000ff")
	if code != exitRuntime || stdout != "" || !strings.Contains(stderr, accountA) {
		t.Fatalf("unknown account: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
}

func TestRecoverRefuses(t *testing.T) {
	t.Run("no database", func(t *testing.T) {
		f := newRecoverFixture(t)
		empty := filepath.Join(t.TempDir(), "nothing")
		f.environ[1] = "VOS_DATA_DIR=" + empty
		code, stdout, stderr := f.run()
		if code != exitRuntime || stdout != "" || !strings.Contains(stderr, "no database") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		if _, err := os.Stat(empty); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("recover created %s (%v)", empty, err)
		}
	})
	t.Run("no core.key", func(t *testing.T) {
		f := newRecoverFixture(t, accountA)
		keyPath := filepath.Join(f.dir, auth.KeyFile)
		if err := os.Remove(keyPath); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := f.run()
		if code != exitConfig || stdout != "" || !strings.Contains(stderr, "core.key") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("recover created %s (%v)", keyPath, err)
		}
		if len(f.storedHashes()) != 0 {
			t.Fatal("a token was stored without core.key")
		}
	})
	t.Run("no account", func(t *testing.T) {
		code, stdout, stderr := newRecoverFixture(t).run()
		if code != exitRuntime || stdout != "" || !strings.Contains(stderr, "no account yet") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
	})
	t.Run("other user", func(t *testing.T) {
		if _, ok := fileOwner(must(os.Stat(os.Args[0]))); !ok {
			t.Skip("no file owners on this system")
		}
		f := newRecoverFixture(t, accountA)
		code, stdout, stderr := f.runAs(os.Geteuid() + 1)
		if code != exitConfig || stdout != "" || !strings.Contains(stderr, "sudo -u ") || !strings.Contains(stderr, "vos-core recover") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
		if len(f.storedHashes()) != 0 {
			t.Fatal("a token was stored as another user")
		}
	})
	t.Run("bad usage", func(t *testing.T) {
		f := newRecoverFixture(t, accountA)
		for _, args := range [][]string{{"--nope"}, {"extra"}} {
			if code, stdout, _ := f.run(args...); code != exitConfig || stdout != "" {
				t.Fatalf("%v: exit %d, stdout %q", args, code, stdout)
			}
		}
	})
	t.Run("bad configuration", func(t *testing.T) {
		f := newRecoverFixture(t, accountA)
		f.environ = append(f.environ, "VOS_PUBLIC_URL=http://192.168.1.5")
		if code, stdout, stderr := f.run(); code != exitConfig || stdout != "" || !strings.Contains(stderr, "invalid configuration") {
			t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
		}
	})
}

// The whole way back in: an account without any role recovers through
// the web API and becomes admin, logged as the system.
func TestRecoverMakesAdminWhenNoAccountIsAdmin(t *testing.T) {
	ctx := context.Background()
	f := newRecoverFixture(t)
	f.now = time.Now() // the server checks the token with the real clock
	c := newTestCore(t, f.st, nil)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	f.addAccount(accountA, "Vorstand")
	// admin is held by a principal without an account only, as a database
	// from before migration 0007 may hold; today Assign refuses that.
	const ghost = "00000000-0000-4000-8000-0000000000ee"
	if err := c.roles.Assign(ctx, ghost, roles.AdminRole); err == nil {
		t.Fatal("Assign to a principal without an account succeeded")
	}
	f.addOrphanAdmin(ghost)
	if missing, err := adminMissing(ctx, f.st, c.roles); err != nil || !missing {
		t.Fatalf("adminMissing = %v, %v; want true", missing, err)
	}

	code, stdout, stderr := f.run()
	if code != 0 || !strings.Contains(stderr, "becomes admin") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	b := newBrowser(t, h)
	b.want(b.do("GET", roles.Prefix, nil), http.StatusUnauthorized)
	r := b.want(b.do("POST", auth.Prefix+"/recover/begin", map[string]string{"token": f.token(stdout)}), http.StatusOK)
	cred, err := b.key.Create(must(json.Marshal(r.body["options"])))
	if err != nil {
		t.Fatal(err)
	}
	b.want(b.do("POST", auth.Prefix+"/recover/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred), "name": "Neu"}), http.StatusOK)
	if b.cookie == nil {
		t.Fatal("recovery set no session cookie")
	}
	if ok, err := c.roles.HasRight(ctx, accountA, access.RolesWrite); err != nil || !ok {
		t.Fatalf("HasRight(recovered, roles.write) = %v, %v; want true", ok, err)
	}
	recs, err := c.audit.ListBySubject(ctx, accountA, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var assigned, used bool
	for _, r := range recs {
		assigned = assigned || r.Action == roles.ActionAssign && r.Actor.Type == "system" && r.Details["role"] == roles.AdminRole
		used = used || r.Action == "auth.recover_used"
	}
	if !assigned || !used {
		t.Fatalf("audit lacks role.assign admin by the system or auth.recover_used: %+v", recs)
	}
	b.want(b.do("GET", roles.Prefix, nil), http.StatusOK)
	if missing, err := adminMissing(ctx, f.st, c.roles); err != nil || missing {
		t.Fatalf("adminMissing after recovery = %v, %v", missing, err)
	}
}

// With an admin account, a recovered account keeps its roles.
func TestRecoverKeepsRolesWhenAnAdminExists(t *testing.T) {
	ctx := context.Background()
	f := newRecoverFixture(t)
	f.now = time.Now() // the server checks the token with the real clock
	c := newTestCore(t, f.st, nil)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	f.addAccount(accountA, "Vorstand")
	f.addAccount(accountB, "Kasse")
	if err := c.roles.Assign(ctx, accountA, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := f.run("--account", accountB)
	if code != 0 || strings.Contains(stderr, "becomes admin") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	b := newBrowser(t, h)
	r := b.want(b.do("POST", auth.Prefix+"/recover/begin", map[string]string{"token": f.token(stdout)}), http.StatusOK)
	cred, err := b.key.Create(must(json.Marshal(r.body["options"])))
	if err != nil {
		t.Fatal(err)
	}
	b.want(b.do("POST", auth.Prefix+"/recover/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred)}), http.StatusOK)
	if rs, err := c.roles.RolesOf(ctx, accountB); err != nil || len(rs) != 0 {
		t.Fatalf("roles of the recovered account = %+v (%v), want none", rs, err)
	}
}

func TestWarnNoAdmin(t *testing.T) {
	old := slog.SetLogLoggerLevel(slog.LevelError)
	t.Cleanup(func() { slog.SetLogLoggerLevel(old) })
	ctx := context.Background()
	f := newRecoverFixture(t)
	c := newTestCore(t, f.st, nil)
	warned := func() bool {
		var b bytes.Buffer
		if err := warnNoAdmin(ctx, c, setupCodeLogger(&b)); err != nil {
			t.Fatal(err)
		}
		if b.Len() > 0 && (!strings.Contains(b.String(), "level=WARN") || !strings.Contains(b.String(), "vos-core recover")) {
			t.Fatalf("warning = %q", b.String())
		}
		return b.Len() > 0
	}
	if warned() {
		t.Fatal("warned without any account")
	}
	f.addAccount(accountA, "Vorstand")
	if !warned() {
		t.Fatal("no warning with an account but no admin")
	}
	if err := c.roles.Assign(ctx, accountA, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	if warned() {
		t.Fatal("warned although the account is admin")
	}
}

// A database from before migration 0036 whose only admin has a leaving
// date starts with one warning that names nobody, and the notice shows.
// After `vos-core recover` and cancelling the leaving both are gone.
func TestWarnNoEffectiveAdmin(t *testing.T) {
	old := slog.SetLogLoggerLevel(slog.LevelError)
	t.Cleanup(func() { slog.SetLogLoggerLevel(old) })
	ctx := context.Background()
	const memberA = "00000000-0000-4000-8000-0000000000a2"
	f := newRecoverFixture(t)
	f.now = time.Now() // the server checks the token with the real clock
	c := newTestCore(t, f.st, nil)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	f.addAccount(accountA, "Vorstand")
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
			VALUES ('` + memberA + `', 'Erika', 'Mustermann', '2020-01-01', '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z')`,
		`UPDATE accounts SET member_id = '` + memberA + `' WHERE id = '` + accountA + `'`,
	} {
		if _, err := f.st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.roles.Assign(ctx, accountA, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	logged := func() string {
		var b bytes.Buffer
		if err := warnNoAdmin(ctx, c, setupCodeLogger(&b)); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	notices := func() []auth.Notice {
		n, err := c.auth.Notices(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := logged(); got != "" || len(notices()) != 0 {
		t.Fatalf("with an effective admin: log %q, notices %v", got, notices())
	}

	leaving := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	storetest.ExecWithoutTrigger(t, f.st, "members_leave_keeps_admin", `UPDATE members SET left_on = ? WHERE id = ?`, leaving, memberA)
	got := logged()
	if strings.Count(got, "level=WARN") != 1 || strings.Count(got, "no effective administrator") != 1 || !strings.Contains(got, "vos-core recover") {
		t.Fatalf("log = %q, want one warning", got)
	}
	for _, private := range []string{accountA, memberA, "Vorstand", "Erika", "Mustermann", leaving} {
		if strings.Contains(got, private) {
			t.Fatalf("warning names %q: %q", private, got)
		}
	}
	if n := notices(); len(n) != 1 || n[0].ID != auth.NoticeLastAdminLeft || n[0].AccountID != accountA {
		t.Fatalf("notices = %v", n)
	}

	code, stdout, stderr := f.run("--account", accountA)
	if code != 0 {
		t.Fatalf("recover: exit %d, stderr:\n%s", code, stderr)
	}
	b := newBrowser(t, h)
	r := b.want(b.do("POST", auth.Prefix+"/recover/begin", map[string]string{"token": f.token(stdout)}), http.StatusOK)
	cred, err := b.key.Create(must(json.Marshal(r.body["options"])))
	if err != nil {
		t.Fatal(err)
	}
	b.want(b.do("POST", auth.Prefix+"/recover/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred)}), http.StatusOK)
	b.want(b.do("DELETE", members.Prefix+"/"+memberA+"/leave", nil), http.StatusOK)
	if got := logged(); got != "" || len(notices()) != 0 {
		t.Fatalf("after cancelling: log %q, notices %v", got, notices())
	}
}

func TestMainRejectsBadKey(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		mode os.FileMode
		want string
	}{
		{"open permissions", make([]byte, 32), 0o644, "chmod 600"},
		{"wrong size", make([]byte, 16), 0o600, "exactly 32 bytes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := fileOwner(must(os.Stat(os.Args[0]))); !ok && tc.mode != 0o600 {
				t.Skip("no Unix permissions")
			}
			dir := t.TempDir()
			key := filepath.Join(dir, auth.KeyFile)
			if err := os.WriteFile(key, tc.data, tc.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(key, tc.mode); err != nil {
				t.Fatal(err)
			}
			cfgFile := filepath.Join(t.TempDir(), "core.json")
			if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = []string{"VOS_CORE_TEST_RUN_MAIN=1", "VOS_CONFIG=" + cfgFile, "VOS_DATA_DIR=" + dir, "VOS_ADDR=127.0.0.1:1"}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != exitConfig {
				t.Fatalf("exit = %v, want code %d; stderr:\n%s", err, exitConfig, stderr.String())
			}
			if !strings.Contains(stderr.String(), key) || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr lacks %q:\n%s", tc.want, stderr.String())
			}
			if _, err := os.Stat(filepath.Join(dir, "core.db")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("the database was opened despite the bad key")
			}
		})
	}
}

// A locked account gets no recovery link; the hint says to unlock it.
func TestRecoverRefusesLockedAccount(t *testing.T) {
	f := newRecoverFixture(t, accountA, accountB)
	if _, err := f.st.DB().Exec(`UPDATE accounts SET disabled_at = '2026-10-20T08:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accountB); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := f.run("--account", accountB)
	if code != exitRuntime || stdout != "" || !strings.Contains(stderr, "is locked") || !strings.Contains(stderr, "unlock") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 1, no link and the unlock hint", code, stdout, stderr)
	}
	if len(f.storedHashes()) != 0 {
		t.Fatal("a token was stored for a locked account")
	}
	_, _, stderr = f.run()
	if !strings.Contains(stderr, "STATUS") || !strings.Contains(stderr, "locked") {
		t.Fatalf("account list lacks the status:\n%s", stderr)
	}
}

// Without an admin, an account whose member has a leaving date gets no
// link: redeeming it would fail, since the account cannot become admin.
// The hint names only the account id. With an admin the link is issued as
// before.
func TestRecoverRefusesLeavingAccountWithoutAdmin(t *testing.T) {
	const member = "aaaaaaaa-0000-4000-8000-0000000000c1"
	for _, tc := range []struct {
		name, leftOn string // "" is today, by the fixture's clock
		undoable     bool   // the hint may suggest undoing the leaving
	}{
		{"future", "2026-12-31", true},
		{"today", "", false},
		{"past", "2026-10-01", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRecoverFixture(t, accountA, accountB)
			leftOn := tc.leftOn
			if leftOn == "" {
				leftOn = f.now.Local().Format(time.DateOnly)
			}
			for _, q := range []string{
				`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
				 VALUES ('` + member + `', 'Zebulon', 'Quirinius', '2000-01-01', '` + leftOn + `', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
				`UPDATE accounts SET member_id = '` + member + `' WHERE id = '` + accountB + `'`,
			} {
				if _, err := f.st.DB().Exec(q); err != nil {
					t.Fatal(err)
				}
			}

			code, stdout, stderr := f.run("--account", accountB)
			if code != exitRuntime || stdout != "" {
				t.Fatalf("exit %d, stdout %q; want 1 and no link", code, stdout)
			}
			if !strings.Contains(stderr, accountB) || !strings.Contains(stderr, "leaving date") || !strings.Contains(stderr, "--account") {
				t.Fatalf("stderr lacks the account id or the hint:\n%s", stderr)
			}
			if undo := strings.Contains(stderr, "undo the leaving"); undo != tc.undoable {
				t.Fatalf("hint suggests undoing the leaving: %v, want %v:\n%s", undo, tc.undoable, stderr)
			}
			for _, secret := range []string{"Kasse", "Zebulon", "Quirinius", leftOn} {
				if strings.Contains(stderr, secret) {
					t.Errorf("stderr shows %q:\n%s", secret, stderr)
				}
			}
			if len(f.storedHashes()) != 0 {
				t.Fatal("a token was stored for a leaving account")
			}
			var issued int
			if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action = 'auth.recover_issued'`).Scan(&issued); err != nil || issued != 0 {
				t.Fatalf("auth.recover_issued entries = %d (%v), want 0", issued, err)
			}

			_, _, stderr = f.run()
			if !strings.Contains(stderr, "leaving") {
				t.Fatalf("account list lacks the status leaving:\n%s", stderr)
			}

			if _, err := f.st.DB().Exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-01-01T00:00:00Z')`, accountA); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr = f.run("--account", accountB)
			if code != 0 {
				t.Fatalf("with an admin: exit %d, stderr:\n%s", code, stderr)
			}
			f.token(stdout)
		})
	}
}

// A leaving entered between issuing and redeeming the link: the person
// signs in with the new passkey but does not become admin, and the log
// names neither the account nor the member nor the date.
func TestRecoverWithLeavingAfterIssue(t *testing.T) {
	ctx := context.Background()
	const member = "aaaaaaaa-0000-4000-8000-0000000000c2"
	const leftOn = "2027-03-31"
	f := newRecoverFixture(t)
	f.now = time.Now() // the server checks the token with the real clock
	c := newTestCore(t, f.st, nil)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	f.addAccount(accountA, "Vorstand")
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		 VALUES ('` + member + `', 'Zebulon', 'Quirinius', '2000-01-01', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`UPDATE accounts SET member_id = '` + member + `' WHERE id = '` + accountA + `'`,
	} {
		if _, err := f.st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, stderr := f.run()
	if code != 0 || !strings.Contains(stderr, "becomes admin") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	if _, err := f.st.DB().Exec(`UPDATE members SET left_on = ? WHERE id = ?`, leftOn, member); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	b := newBrowser(t, h)
	r := b.want(b.do("POST", auth.Prefix+"/recover/begin", map[string]string{"token": f.token(stdout)}), http.StatusOK)
	cred, err := b.key.Create(must(json.Marshal(r.body["options"])))
	if err != nil {
		t.Fatal(err)
	}
	b.want(b.do("POST", auth.Prefix+"/recover/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred), "name": "Neu"}), http.StatusOK)
	if b.cookie == nil {
		t.Fatal("recovery set no session cookie")
	}
	if missing, err := adminMissing(ctx, f.st, c.roles); err != nil || !missing {
		t.Fatalf("adminMissing after recovery = %v, %v; want true", missing, err)
	}
	if ok, err := c.roles.HasRight(ctx, accountA, access.RolesWrite); err != nil || ok {
		t.Fatalf("HasRight(recovered, roles.write) = %v, %v; want false", ok, err)
	}
	recs, err := c.audit.ListBySubject(ctx, accountA, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var assigned, used bool
	for _, r := range recs {
		assigned = assigned || r.Action == roles.ActionAssign
		used = used || r.Action == "auth.recover_used"
	}
	if assigned || !used {
		t.Fatalf("audit: role.assign %v, auth.recover_used %v; want false, true", assigned, used)
	}
	if !strings.Contains(logs.String(), "cannot become admin") {
		t.Fatalf("log lacks the warning:\n%s", logs.String())
	}
	for _, secret := range []string{accountA, member, "Zebulon", "Quirinius", "Vorstand", "Neu", leftOn} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log shows %q:\n%s", secret, logs.String())
		}
	}
}

// A guest gets no recovery link, with or without an admin; picking the
// account without --account skips guests, and the list marks them.
func TestRecoverRefusesGuest(t *testing.T) {
	const guest = "00000000-0000-4000-8000-00000000000c"
	f := newRecoverFixture(t, accountA)
	if _, err := f.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', '2026-10-01T08:00:00Z', 'guest')`, guest); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := f.run("--account", guest)
	if code != exitRuntime || stdout != "" || !strings.Contains(stderr, "guest account") || !strings.Contains(stderr, "new sign-in link") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 1, no link and the hint", code, stdout, stderr)
	}
	if len(f.storedHashes()) != 0 {
		t.Fatal("a token was stored for a guest")
	}
	// The only other account is chosen without --account.
	code, stdout, _ = f.run()
	if code != 0 || f.token(stdout) == "" {
		t.Fatalf("exit %d without --account", code)
	}
	f.addAccount(accountB, "Kasse")
	_, _, stderr = f.run()
	if !strings.Contains(stderr, guest) || !strings.Contains(stderr, "guest") {
		t.Fatalf("account list lacks the guest:\n%s", stderr)
	}
}
