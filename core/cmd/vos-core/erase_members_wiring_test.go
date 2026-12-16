package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// addMemberModule registers id with core.register.read, so it knows
// members without an account, and a route to a test module.
func addMemberModule(t *testing.T, c *core, id string) *eraseModule {
	t.Helper()
	man := moduleManifest(id)
	man.Permissions = append(man.Permissions, manifest.RegisterRead)
	return addEraseModuleWith(t, c, man)
}

// erasureParts returns "part kind subject" of the open parts of the
// erasures of target type and id, sorted.
func erasureParts(t *testing.T, c *core, targetType, id string) []string {
	t.Helper()
	rows, err := c.st.DB().Query(`SELECT p.part || ' ' || p.subject_kind || coalesce(' ' || p.subject, '')
		FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id
		WHERE e.target_type = ? AND e.target_id = ? ORDER BY 1`, targetType, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func memberParts(t *testing.T, c *core, id string) []string {
	t.Helper()
	return erasureParts(t, c, "member", id)
}

// lockedBuffer is a log sink for slog from several goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// debugLog sends the default logger at debug level to the returned buffer
// for the test; services built after it log there.
func debugLog(t *testing.T) *lockedBuffer {
	t.Helper()
	logs := &lockedBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return logs
}

// AC 4 and 6, request (HTTP, which vos members erase calls): the preview
// names the modules that know members also without an account; erasing a
// member without account queues a member part there, a member with
// account an account part and a member part in the same module. The
// worker calls them with the pseudonym and subject_kind=member, and no
// pseudonym, ID or request target reaches the log (AC 12).
func TestEraseMemberPartsOnRequest(t *testing.T) {
	ctx := context.Background()
	logs := debugLog(t)
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	_, annaID, annaMember := invited(t, h, admin, "Anna")
	chat := addEraseModule(t, c, "chat")
	fees := addMemberModule(t, c, "beitraege")

	plain := admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Max", "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	r := admin.want(admin.do("GET", members.Prefix+"/"+plain+"/erase-preview", nil), http.StatusOK)
	if r.body["account"] != false || fmt.Sprint(r.body["modules"]) != "[beitraege]" {
		t.Fatalf("preview without account = %v", r.body)
	}
	r = admin.want(admin.do("GET", members.Prefix+"/"+annaMember+"/erase-preview", nil), http.StatusOK)
	if r.body["account"] != true || fmt.Sprint(r.body["modules"]) != "[beitraege chat]" {
		t.Fatalf("preview with account = %v", r.body)
	}

	admin.want(admin.do("POST", members.Prefix+"/"+plain+"/erase", nil), http.StatusOK)
	pseudo := func(id string) string { return c.oidc.MemberPseudonym("beitraege", id) }
	if got := memberParts(t, c, plain); !slices.Equal(got, []string{"beitraege member " + pseudo(plain), "core account"}) {
		t.Fatalf("parts of the member without account = %q", got)
	}
	admin.want(admin.do("POST", members.Prefix+"/"+annaMember+"/erase", nil), http.StatusOK)
	if got := memberParts(t, c, annaMember); !slices.Equal(got, []string{"beitraege member " + pseudo(annaMember), "core account"}) {
		t.Fatalf("parts of the member with account = %q", got)
	}
	wantAccount := []string{"beitraege account " + c.oidc.Subject("beitraege", annaID), "chat account " + c.oidc.Subject("chat", annaID), "core account"}
	if got := erasureParts(t, c, "account", annaID); !slices.Equal(got, wantAccount) {
		t.Fatalf("parts of the account = %q", got)
	}

	if _, err := c.erasure.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e, p := queueSize(t, c); e+p != 0 {
		t.Fatalf("queue: %d erasures, %d parts", e, p)
	}
	fees.mu.Lock()
	targets := slices.Clone(fees.targets)
	fees.mu.Unlock()
	slices.Sort(targets)
	want := []string{
		modcall.EraseTarget(c.oidc.Subject("beitraege", annaID), modcall.SubjectAccount),
		modcall.EraseTarget(pseudo(annaMember), modcall.SubjectMember),
		modcall.EraseTarget(pseudo(plain), modcall.SubjectMember),
	}
	slices.Sort(want)
	if !slices.Equal(targets, want) {
		t.Fatalf("calls of beitraege:\n%q\nwant\n%q", targets, want)
	}
	if got, _ := chat.calls(); len(got) != 1 {
		t.Fatalf("calls of chat %q, want the account only", got)
	}
	if !strings.Contains(logs.String(), "erasure: parts done") {
		t.Fatalf("the log of the worker was not captured:\n%s", logs)
	}
	noPersonInLog(t, logs.String(), c, annaID, annaMember, plain)
}

// noPersonInLog fails if the log holds a pseudonym, a subject, an ID of
// the persons or a request target with a subject.
func noPersonInLog(t *testing.T, logs string, c *core, ids ...string) {
	t.Helper()
	secrets := []string{"subject=", "subject_kind"}
	for _, id := range ids {
		secrets = append(secrets, id)
		for _, m := range []string{"beitraege", "chat"} {
			secrets = append(secrets, c.oidc.MemberPseudonym(m, id), c.oidc.Subject(m, id))
		}
	}
	for _, s := range secrets {
		if strings.Contains(logs, s) {
			t.Fatalf("the log holds %q", s)
		}
	}
}

// AC 4, retention: the purge of a member with account queues a member
// part in the module that knows members; its account goes as before.
func TestPurgeQueuesMemberParts(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	_, bobID, bobMember := invited(t, h, admin, "Bob")
	addEraseModule(t, c, "chat")
	addMemberModule(t, c, "beitraege")
	if _, err := c.st.DB().Exec(`UPDATE members SET joined_on = '2000-01-01' WHERE id = ?`, bobMember); err != nil {
		t.Fatal(err)
	}
	if _, err := c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, bobMember, "2001-06-30"); err != nil {
		t.Fatal(err)
	}
	if n, err := c.members.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("members purge = %d, %v", n, err)
	}
	if _, err := c.auth.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if got := memberParts(t, c, bobMember); !slices.Equal(got, []string{"beitraege member " + c.oidc.MemberPseudonym("beitraege", bobMember), "core account"}) {
		t.Fatalf("parts of the member = %q", got)
	}
	want := []string{"beitraege account " + c.oidc.Subject("beitraege", bobID), "chat account " + c.oidc.Subject("chat", bobID), "core account"}
	if got := erasureParts(t, c, "account", bobID); !slices.Equal(got, want) {
		t.Fatalf("parts of the account = %q", got)
	}
	want = []string{
		"erasure.start member/" + bobMember + " modules=1 reason=retention",
		"erasure.start account/" + bobID + " modules=2 reason=member_erased",
	}
	if got := erasureEntries(t, c); !slices.Equal(got, want) {
		t.Fatalf("entries = %q, want %q", got, want)
	}
}
