package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

func testPDF(s string) []byte { return []byte("%PDF-1.7\n" + s + "\n%%EOF\n") }

// nopSender drops the hints.
type nopSender struct{}

func (nopSender) Send(context.Context, notify.Notification) error { return nil }

// The inbox is mounted with the session of the core, its counter and desk
// sources are registered, the board API needs core.inbox.manage, and the
// erasure of a member takes the consent along through the hook chain.
func TestInboxWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, _, member := invited(t, h, admin, "Klaus")

	klaus.want(klaus.do("PUT", inbox.ConsentPath, map[string]any{"given": true}), http.StatusOK)
	// The PDFs go under data_dir/inbox; the test core has its own.
	c.inbox = mustInbox(t, c)
	if _, err := c.inbox.Deliver(ctx, inbox.Input{Source: "core.test", Kind: "invitation", Title: map[string]string{"de": "Einladung"},
		Filename: "e.pdf", Key: "k", AllActive: true}, bytes.NewReader(testPDF("x"))); err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	klaus.h, admin.h = h, h

	r := klaus.want(klaus.do("GET", inbox.Prefix, nil), http.StatusOK)
	if items, _ := r.body["items"].([]any); len(items) != 1 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("inbox: %v", r.body)
	}
	r = klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK)
	counters, _ := r.body["counters"].(map[string]any)
	if in, _ := counters["inbox"].(map[string]any); in["unread"] != float64(1) || in["url"] != "http://localhost:8300/postfach" {
		t.Fatalf("counter: %v", counters)
	}
	r = klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)
	sections, _ := r.body["sections"].(map[string]any)
	news, _ := sections["new"].([]any)
	if len(news) != 1 || news[0].(map[string]any)["source"] != inbox.Source {
		t.Fatalf("desk new: %v", sections["new"])
	}
	klaus.want(klaus.do("GET", inbox.AdminPrefix+"/print-list", nil), http.StatusForbidden)
	r = admin.want(admin.do("GET", inbox.AdminPrefix+"/print-list", nil), http.StatusOK)
	if items, _ := r.body["items"].([]any); len(items) != 0 {
		t.Fatalf("print list: %v", r.body)
	}
	anon := newBrowser(t, h)
	anon.want(anon.do("POST", inbox.DocumentsPath, nil), http.StatusUnauthorized)

	// Left long ago: the purge erases the member, the consent goes, the
	// delivery stays.
	if _, err := st.DB().Exec(`UPDATE members SET joined_on = '2000-01-01' WHERE id = ?`, member); err != nil {
		t.Fatal(err)
	}
	if _, err := c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, member, "2001-06-30"); err != nil {
		t.Fatal(err)
	}
	if n, err := c.members.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("members purge = %d, %v", n, err)
	}
	var consents, deliveries int
	_ = st.DB().QueryRow(`SELECT (SELECT count(*) FROM inbox_consents), (SELECT count(*) FROM inbox_deliveries WHERE member_id = ?)`, member).Scan(&consents, &deliveries)
	if consents != 0 || deliveries != 1 {
		t.Fatalf("after the erasure: %d consents, %d deliveries", consents, deliveries)
	}
}

// mustInbox rebuilds the inbox of c with a temporary directory.
func mustInbox(t *testing.T, c *core) *inbox.Service {
	t.Helper()
	ib, err := newInbox(c.st, c.audit, testKey, t.TempDir(), 0, c.notify)
	if err != nil {
		t.Fatal(err)
	}
	c.members.SetBeforeErase(eraseHooks(c.auth, ib, c.erasure))
	return ib
}

func TestInboxVerifyCommand(t *testing.T) {
	f := newRecoverFixture(t)
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	ib, err := inbox.New(inbox.Options{Store: f.st, Audit: log, Key: testKey, Dir: inboxDir(f.dir), Sender: nopSender{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		VALUES ('00000000-0000-4000-8000-000000000001', 'Erika', 'Muster', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := ib.Deliver(context.Background(), inbox.Input{Source: "core.test", Kind: "x", Title: map[string]string{"de": "Geheimer Titel"},
		Filename: "x.pdf", Key: "k", AllActive: true}, bytes.NewReader(testPDF("x"))); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := runInbox(context.Background(), args, recoverEnv{environ: f.environ, stdout: &out, stderr: &errOut, euid: os.Geteuid})
		return code, out.String(), errOut.String()
	}
	if code, stdout, stderr := run("verify"); code != 0 || stdout != "inbox intact: 1 document, 1 file, 1 delivery, 2 events\n" {
		t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	if code, _, _ := run("check"); code != exitConfig {
		t.Fatalf("unknown subcommand: exit %d", code)
	}
	if code, stdout, _ := run("--help"); code != 0 || !strings.Contains(stdout, "usage: vos-core inbox verify") {
		t.Fatalf("help: %d %s", code, stdout)
	}
	entries, err := os.ReadDir(inboxDir(f.dir))
	if err != nil || len(entries) != 1 {
		t.Fatalf("files: %v %v", entries, err)
	}
	path := filepath.Join(inboxDir(f.dir), entries[0].Name())
	_ = os.Chmod(path, 0o600)
	if err := os.WriteFile(path, testPDF("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run("verify")
	if code != exitBroken || stdout != "inbox broken at file "+strings.TrimSuffix(entries[0].Name(), ".pdf")+": file_changed\n" ||
		!strings.Contains(stderr, "docs/postfach.md") || strings.Contains(stdout+stderr, "Geheimer") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
