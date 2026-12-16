package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/erasure"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// eraseModule is a module that checks the call token of every request
// with modcall.Verify and answers POST /vos/erase.
type eraseModule struct {
	id   string
	keys modcall.KeySet

	mu       sync.Mutex
	status   int
	retained []string
	subjects []string
	targets  []string
	refused  int
}

func (m *eraseModule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := modcall.Verify(r, m.keys, "http://localhost:8300", m.id, time.Now()); err != nil || r.Method != http.MethodPost || r.URL.Path != modcall.ErasePath {
		m.refused++
		modcall.Reject(w)
		return
	}
	m.subjects = append(m.subjects, r.URL.Query().Get("subject"))
	m.targets = append(m.targets, r.URL.RequestURI())
	if m.status != 0 {
		w.WriteHeader(m.status)
		return
	}
	doc := map[string]any{"contract": "vos-erase.v1", "module": m.id, "status": "erased", "retained": append([]string{}, m.retained...)}
	if k := r.URL.Query().Get("subject_kind"); k != "" {
		doc["subject_kind"] = k
	}
	_ = json.NewEncoder(w).Encode(doc)
}

// calls returns the subjects of the accepted calls and the number of
// refused ones.
func (m *eraseModule) calls() ([]string, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.subjects), m.refused
}

// addEraseModule registers id as OIDC client with a route to a test
// module.
func addEraseModule(t *testing.T, c *core, id string, retained ...string) *eraseModule {
	t.Helper()
	return addEraseModuleWith(t, c, moduleManifest(id), retained...)
}

// addEraseModuleWith is addEraseModule with the manifest man.
func addEraseModuleWith(t *testing.T, c *core, man *manifest.Manifest, retained ...string) *eraseModule {
	t.Helper()
	id := man.ID
	ctx := context.Background()
	rec := httptest.NewRecorder()
	c.oidc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", oidc.JWKSPath, nil))
	keys, err := modcall.ParseJWKS(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	m := &eraseModule{id: id, keys: keys, retained: retained}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	if _, err := oidc.SetClient(ctx, c.st, c.audit, cliActor, man, []string{redirectOf(id)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := ingress.Set(ctx, c.st, c.audit, cliActor, id, srv.URL, time.Now()); err != nil {
		t.Fatal(err)
	}
	return m
}

// erasureEntries returns the erasure.* entries, oldest first, as
// "action type/id k=v …" with sorted keys.
func erasureEntries(t *testing.T, c *core) []string {
	t.Helper()
	recs, err := c.audit.List(context.Background(), audit.Filter{ActorID: erasure.ActorID})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range slices.Backward(recs) {
		s := r.Action + " " + r.Target.Type + "/" + r.Target.ID
		keys := make([]string, 0, len(r.Details))
		for k := range r.Details {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			s += " " + k + "=" + r.Details[k]
		}
		out = append(out, s)
	}
	return out
}

func queueSize(t *testing.T, c *core) (erasures, parts int) {
	t.Helper()
	if err := c.st.DB().QueryRow(`SELECT (SELECT count(*) FROM erasures), (SELECT count(*) FROM erasure_parts)`).Scan(&erasures, &parts); err != nil {
		t.Fatal(err)
	}
	return erasures, parts
}

// Deleting an account erases its data in both modules with the pairwise
// subject and a valid call token, and records every step.
func TestDeleteAccountErasesModuleData(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	_, annaID, _ := invited(t, h, admin, "Anna")
	chat := addEraseModule(t, c, "chat")
	imk := addEraseModule(t, c, "imkerei", "medicine_record_holds")

	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+annaID, nil), http.StatusNoContent)
	if n, err := c.erasure.RunOnce(ctx); err != nil || n != 3 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	for _, m := range []*eraseModule{chat, imk} {
		if got, refused := m.calls(); len(got) != 1 || got[0] != c.oidc.Subject(m.id, annaID) || refused != 0 {
			t.Fatalf("%s: calls %q, refused %d", m.id, got, refused)
		}
	}
	if e, p := queueSize(t, c); e+p != 0 {
		t.Fatalf("queue: %d erasures, %d parts", e, p)
	}
	target := "account/" + annaID
	want := []string{
		"erasure.start " + target + " modules=2 reason=admin",
		"erasure.part " + target + " part=chat result=erased retained=",
		"erasure.part " + target + " part=imkerei result=erased retained=medicine_record_holds",
		"erasure.part " + target + " part=core result=erased",
		"erasure.done " + target,
	}
	if got := erasureEntries(t, c); !slices.Equal(got, want) {
		t.Fatalf("entries:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if recs, err := c.audit.List(ctx, audit.Filter{Action: "account.delete"}); err != nil || len(recs) != 1 {
		t.Fatalf("account.delete = %v, %v", recs, err)
	}
	all, err := c.audit.List(ctx, audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range all {
		for _, m := range []*eraseModule{chat, imk} {
			if strings.Contains(fmt.Sprint(r.Entry), c.oidc.Subject(m.id, annaID)) {
				t.Fatalf("a subject reached the audit log: %v", r.Entry)
			}
		}
	}
}

// The purge of a member queues the part core only; the purge of its
// locked account queues the modules with reason member_erased.
func TestPurgeQueuesErasures(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	_, bobID, bobMember := invited(t, h, admin, "Bob")
	addEraseModule(t, c, "chat")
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
	want := []string{
		"erasure.start member/" + bobMember + " modules=0 reason=retention",
		"erasure.start account/" + bobID + " modules=1 reason=member_erased",
	}
	if got := erasureEntries(t, c); !slices.Equal(got, want) {
		t.Fatalf("entries = %q, want %q", got, want)
	}
	var memberParts string
	if err := c.st.DB().QueryRow(`SELECT group_concat(p.part) FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id WHERE e.target_type = 'member'`).Scan(&memberParts); err != nil || memberParts != "core" {
		t.Fatalf("parts of the member = %q (%v)", memberParts, err)
	}
	if _, err := c.erasure.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e, p := queueSize(t, c); e+p != 0 {
		t.Fatalf("queue: %d erasures, %d parts", e, p)
	}
}

// The desk shows a stuck erasure to accounts with core.accounts.manage
// only.
func TestErasureDeskHint(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, _, _ := invited(t, h, admin, "Klaus")
	_, annaID, _ := invited(t, h, admin, "Anna")
	chat := addEraseModule(t, c, "chat")
	chat.mu.Lock()
	chat.status = http.StatusServiceUnavailable
	chat.mu.Unlock()

	hint := func(b *browser) []any {
		t.Helper()
		r := b.want(b.do("GET", desk.Prefix, nil), http.StatusOK)
		sections, _ := r.body["sections"].(map[string]any)
		entries, _ := sections["new"].([]any)
		var out []any
		for _, e := range entries {
			if e.(map[string]any)["source"] == "core.erasure" {
				out = append(out, e)
			}
		}
		return out
	}
	if got := hint(admin); len(got) != 0 {
		t.Fatalf("hint without erasures: %v", got)
	}
	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+annaID, nil), http.StatusNoContent)
	if _, err := c.erasure.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := hint(admin); len(got) != 0 {
		t.Fatalf("hint within the hour: %v", got)
	}
	if _, err := c.st.DB().Exec(`UPDATE erasures SET created_at = ?`, time.Now().Add(-2*time.Hour).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	got := hint(admin)
	if len(got) != 1 {
		t.Fatalf("hint after an hour: %v", got)
	}
	e := got[0].(map[string]any)
	if e["url"] != ErasuresPath || e["count"] != float64(1) || !strings.Contains(fmt.Sprint(e["text"]), "offen bei: chat.") ||
		!strings.Contains(fmt.Sprint(e["text"]), "Fehler im Modul") || !strings.Contains(fmt.Sprint(e["text"]), "fault") ||
		!strings.Contains(fmt.Sprint(e["title"]), "Eine Löschung ist nicht abgeschlossen") || strings.Contains(fmt.Sprint(e), annaID) {
		t.Fatalf("hint = %v", e)
	}
	if got := hint(klaus); len(got) != 0 {
		t.Fatalf("hint for an account without core.accounts.manage: %v", got)
	}

	// Removed with its data kept, the module makes the erasure wait.
	if err := oidc.RemoveClient(ctx, c.st, c.audit, cliActor, "chat"); err != nil {
		t.Fatal(err)
	}
	got = hint(admin)
	if len(got) != 1 {
		t.Fatalf("hint for a removed module: %v", got)
	}
	e = got[0].(map[string]any)
	if e["url"] != ErasuresPath || e["count"] != float64(1) || !strings.Contains(fmt.Sprint(e["text"]), "Daten aber behalten: chat.") ||
		!strings.Contains(fmt.Sprint(e["title"]), "Eine Löschung wartet auf ein entferntes Modul") || strings.Contains(fmt.Sprint(e), annaID) {
		t.Fatalf("hint = %v", e)
	}
}

func TestPartNames(t *testing.T) {
	long := func(c string) string { return c + strings.Repeat("x", 31) }
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{[]string{"chat"}, "chat"},
		{[]string{"chat", "core"}, "chat, Kern"},
		{[]string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"}, "a1, a2, a3, a4, a5, a6 (+2 weitere)"},
		{[]string{long("a"), long("b"), long("c")}, long("a") + ", " + long("b") + " (+1 weitere)"},
		{[]string{long("a")}, long("a")},
	} {
		if got := partNames(tc.parts, "Kern", "weitere"); got != tc.want {
			t.Errorf("partNames(%q) = %q, want %q", tc.parts, got, tc.want)
		}
	}
}

// Even with long module ids and large numbers the entries stay within
// the limits of the desk.
func TestErasureItemsFit(t *testing.T) {
	var parts []string
	for i := range 120 {
		parts = append(parts, fmt.Sprintf("m%02d", i)+strings.Repeat("x", 29))
	}
	items := erasureItems(erasure.Stuck{Erasures: 9999, Parts: parts, Waiting: 9999, WaitingModules: parts})
	if len(items) != 2 {
		t.Fatalf("%d items", len(items))
	}
	for _, it := range items {
		if !desk.ValidText(it.Title, desk.MaxTitleLen) || !desk.ValidText(*it.Text, desk.MaxTextLen) {
			t.Errorf("%s: title or text too long: %v %v", it.ID, it.Title, *it.Text)
		}
	}
	if items := erasureItems(erasure.Stuck{}); len(items) != 0 {
		t.Fatalf("items without stuck erasures: %v", items)
	}
}
