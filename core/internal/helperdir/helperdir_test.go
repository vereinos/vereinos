package helperdir

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// The accounts of the tests: host A holds a right of the module, host B
// none, guest G helps A and B, member M helps A.
const (
	accA = "00000000-0000-4000-8000-0000000000a1"
	accB = "00000000-0000-4000-8000-0000000000a2"
	accG = "00000000-0000-4000-8000-0000000000a3"
	accM = "00000000-0000-4000-8000-0000000000a4"

	memA = "00000000-0000-4000-8000-0000000000b1"
	memB = "00000000-0000-4000-8000-0000000000b2"
	memM = "00000000-0000-4000-8000-0000000000b4"
)

// names are the display names; distinct words, so the log check cannot
// hit them by chance.
var names = map[string]string{accA: "Anna Gastgeberin", accB: "Bodo Ohnerecht", accG: "Gustav Gastwort", accM: "Mira Mitgliedsname"}

// notes of the relations, which never leave the core.
const noteA, noteB = "Schwager Quendel", "Nachbar Pfirsich"

type noSessions struct{}

func (noSessions) Identify(*http.Request) (access.Principal, error) {
	return access.Principal{}, access.ErrUnauthenticated
}

type noAccounts struct{}

func (noAccounts) Account(context.Context, string) (oidc.Account, error) {
	return oidc.Account{}, oidc.ErrNoAccount
}

type noRights struct{}

func (noRights) HasRight(context.Context, string, access.Right) (bool, error) { return false, nil }

func (noRights) Guest(context.Context, string) (bool, error) { return false, nil }

func (noRights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

// fakeRights holds rights by account, club-wide; err fails every check.
// calls counts the queries.
type fakeRights struct {
	held  map[string][]string
	err   error
	calls int
}

func (f *fakeRights) HoldersOfAny(_ context.Context, rights []access.Right) (map[string]bool, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]bool{}
	for account, held := range f.held {
		for _, r := range rights {
			if slices.Contains(held, string(r)) {
				out[account] = true
			}
		}
	}
	return out, nil
}

type env struct {
	t       *testing.T
	st      *store.Store
	audit   *audit.Log
	p       *oidc.Provider
	h       http.Handler
	rights  *fakeRights
	secrets map[string]string
	logs    *bytes.Buffer
}

// moduleManifest is the module id with rights id.lesen and id.helfen,
// id.helfen a guest right if guests.
func moduleManifest(id string, guests bool, perms ...string) *manifest.Manifest {
	m := &manifest.Manifest{
		ID: id, Version: "2026.11.0", Name: map[string]string{"en": id}, Image: "ghcr.io/vereinos/vereinos-" + id,
		Permissions: perms,
		Provides:    manifest.Provides{Rights: []string{id + ".lesen", id + ".helfen"}},
		Resources:   manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
	if guests {
		m.Provides.GuestRights = []string{id + ".helfen"}
	}
	return m
}

// newEnv has hosts A (imkerei.lesen and chat.lesen) and B (no right),
// guest G helping A and B, member M helping A. Modules: imkerei with
// guest rights and chat without, both with core.helpers.read; kasse
// with core.members.read only.
func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, audit: log, secrets: map[string]string{}, logs: &bytes.Buffer{},
		rights: &fakeRights{held: map[string][]string{accA: {"imkerei.lesen", "chat.lesen"}}}}
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	const ts = "2026-10-01T08:00:00Z"
	for _, m := range [][2]string{{memA, "Anna"}, {memB, "Bodo"}, {memM, "Mira"}} {
		e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, ?, 'Muster', '2020-01-01', ?, ?)`, m[0], m[1], ts, ts)
	}
	for acc, mem := range map[string]string{accA: memA, accB: memB, accM: memM} {
		e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, ?, ?, ?)`, acc, names[acc], ts, mem)
	}
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, ?, ?, 'guest')`, accG, names[accG], ts)
	for i, r := range [][3]string{{memA, accG, noteA}, {memB, accG, noteB}, {memA, accM, ""}} {
		e.exec(`INSERT INTO helper_relations (id, host_member_id, helper_account_id, note, created_at) VALUES (?, ?, ?, ?, ?)`,
			"00000000-0000-4000-8000-00000000000"+string(rune('1'+i)), r[0], r[1], r[2], ts)
	}
	for _, m := range []*manifest.Manifest{
		moduleManifest("imkerei", true, manifest.HelpersRead),
		moduleManifest("chat", false, manifest.HelpersRead),
		moduleManifest("kasse", true, manifest.MembersRead),
	} {
		e.setClient(m)
	}
	e.p, err = oidc.New(context.Background(), st, log, oidc.Options{
		Issuer: "http://localhost:8300", Key: bytes.Repeat([]byte{0x42}, 32),
		Sessions: noSessions{}, Accounts: noAccounts{}, Rights: noRights{}, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.h, err = New(Options{Store: st, Clients: e.p, Rights: e.rights, Logger: logger}); err != nil {
		t.Fatal(err)
	}
	return e
}

// setClient stores m as the manifest of its client, as installation or
// an agreed update does.
func (e *env) setClient(m *manifest.Manifest) {
	e.t.Helper()
	secret, err := oidc.SetClient(context.Background(), e.st, e.audit, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, m,
		[]string{"https://" + m.ID + ".verein.example/cb"}, time.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	e.secrets[m.ID] = secret
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) auditCount() int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

type reply struct {
	status int
	header http.Header
	raw    string
}

// over sends a request over the back channel of module (none for "").
func over(module string) func(*http.Request) *http.Request {
	return func(r *http.Request) *http.Request {
		if module == "" {
			return r
		}
		return r.WithContext(oidc.WithModule(r.Context(), module))
	}
}

func (e *env) basic(id string) func(*http.Request) *http.Request {
	return basicWith(id, e.secrets[id])
}

func basicWith(id, secret string) func(*http.Request) *http.Request {
	return func(r *http.Request) *http.Request {
		r.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret))
		return r
	}
}

func hdr(k, v string) func(*http.Request) *http.Request {
	return func(r *http.Request) *http.Request { r.Header.Set(k, v); return r }
}

func (e *env) do(method, target string, mods ...func(*http.Request) *http.Request) reply {
	e.t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for _, m := range mods {
		req = m(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return reply{rec.Code, rec.Header(), rec.Body.String()}
}

// get reads the directory as module with its own client.
func (e *env) get(module string, mods ...func(*http.Request) *http.Request) reply {
	e.t.Helper()
	return e.do("GET", Path, append([]func(*http.Request) *http.Request{over(module), e.basic(module)}, mods...)...)
}

// contractKeys are the keys of an entry in sdk/contracts/vos-helpers.v1.json.
func contractKeys(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "contracts", "vos-helpers.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Properties struct {
			Helpers struct {
				Items struct {
					Properties map[string]any `json:"properties"`
				} `json:"items"`
			} `json:"helpers"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(c.Properties.Helpers.Items.Properties))
	for k := range c.Properties.Helpers.Items.Properties {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// decode decodes a 200 answer and fails unless every entry has exactly
// the keys of the contract (acceptance 6).
func decode(t *testing.T, r reply) []entry {
	t.Helper()
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s %s", r.status, r.header.Get("Content-Type"), r.raw)
	}
	var raw map[string][]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(r.raw), &raw); err != nil || len(raw) != 1 || raw["helpers"] == nil {
		t.Fatalf("body %s: %v", r.raw, err)
	}
	want := contractKeys(t)
	if !slices.Equal(want, []string{"guest", "host", "name", "sub"}) {
		t.Fatalf("contract keys %v", want)
	}
	var out []entry
	for _, m := range raw["helpers"] {
		var keys []string
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, want) {
			t.Fatalf("entry keys %v, want %v", keys, want)
		}
		var en entry
		if json.Unmarshal(m["host"], &en.Host) != nil || json.Unmarshal(m["sub"], &en.Sub) != nil ||
			json.Unmarshal(m["name"], &en.Name) != nil || json.Unmarshal(m["guest"], &en.Guest) != nil {
			t.Fatalf("entry %s", m)
		}
		out = append(out, en)
	}
	return out
}

// pairs is what the directory of module should list, sorted.
func (e *env) pairs(module string, ps ...[2]string) []entry {
	out := []entry{}
	for _, p := range ps {
		out = append(out, entry{Host: e.p.Subject(module, p[0]), Sub: e.p.Subject(module, p[1]), Name: names[p[1]], Guest: p[1] == accG})
	}
	slices.SortFunc(out, func(a, b entry) int {
		if c := strings.Compare(a.Host, b.Host); c != 0 {
			return c
		}
		return strings.Compare(a.Sub, b.Sub)
	})
	return out
}

func (e *env) want(module string, ps ...[2]string) {
	e.t.Helper()
	if got, want := decode(e.t, e.get(module)), e.pairs(module, ps...); !slices.Equal(got, want) {
		e.t.Fatalf("%s: helpers = %+v, want %+v", module, got, want)
	}
}

// noPersonalData fails if the log holds an account or member ID, a name,
// a note, a subject of any module or one of extra.
func (e *env) noPersonalData(extra ...string) {
	e.t.Helper()
	log := e.logs.String()
	bad := append([]string{noteA, noteB, memA, memB, memM}, extra...)
	for id, name := range names {
		bad = append(bad, id, name)
		for _, m := range []string{"chat", "imkerei", "kasse"} {
			bad = append(bad, e.p.Subject(m, id))
		}
	}
	for _, s := range bad {
		if strings.Contains(log, s) {
			e.t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}

// Acceptance 5 and 6: with guest rights (A, M) and (A, G), not (B, G);
// keys exactly those of the contract; no note, no ID; ETag; nothing in
// the audit log, nothing personal in the log.
func TestDirectory(t *testing.T) {
	e := newEnv(t)
	before := e.auditCount()
	e.rights.held[accB] = []string{"imkerei.lesen"}
	if err := vosconform.ValidateHelpers([]byte(e.get("imkerei").raw)); err != nil {
		t.Fatalf("answer breaks %s: %v", vosconform.Helpers, err)
	}
	delete(e.rights.held, accB)
	r := e.get("imkerei")
	got := decode(t, r)
	if want := e.pairs("imkerei", [2]string{accA, accM}, [2]string{accA, accG}); !slices.Equal(got, want) {
		t.Fatalf("helpers = %+v, want %+v", got, want)
	}
	for _, s := range []string{noteA, noteB, accA, accG, accM, memA, e.p.Subject("imkerei", accB)} {
		if strings.Contains(r.raw, s) {
			t.Errorf("answer holds %q: %s", s, r.raw)
		}
	}
	sum := sha256.Sum256([]byte(r.raw))
	if etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`; r.header.Get("ETag") != etag {
		t.Errorf("ETag = %q, want %q", r.header.Get("ETag"), etag)
	}
	if r.header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("Cache-Control = %q", r.header.Get("Cache-Control"))
	}
	if h := e.do("HEAD", Path, over("imkerei"), e.basic("imkerei")); h.status != http.StatusOK || h.raw != "" || h.header.Get("ETag") != r.header.Get("ETag") {
		t.Errorf("HEAD: %d %q %q", h.status, h.raw, h.header.Get("ETag"))
	}
	if !strings.Contains(e.logs.String(), "module=imkerei count=2 status=200") {
		t.Errorf("no debug line:\n%s", e.logs.String())
	}
	if n := e.auditCount(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	e.noPersonalData()
}

// Acceptance 5: without guest rights only member helpers.
func TestDirectoryWithoutGuestRights(t *testing.T) {
	e := newEnv(t)
	e.want("chat", [2]string{accA, accM})
	e.noPersonalData()
}

// Acceptance 5: a locked helper or host account drops the pair.
func TestDirectoryLocked(t *testing.T) {
	for _, tc := range []struct {
		name, account string
		want          [][2]string
	}{
		{"guest", accG, [][2]string{{accA, accM}}},
		{"member helper", accM, [][2]string{{accA, accG}}},
		{"host", accA, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.exec(`UPDATE accounts SET disabled_at = '2026-10-20T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, tc.account)
			e.want("imkerei", tc.want...)
		})
	}
}

// Acceptance 5: a host who holds only guest rights, or no right of the
// module, hosts nobody in it; another host with a right does.
func TestDirectoryHostRights(t *testing.T) {
	for _, tc := range []struct {
		name string
		held map[string][]string
		want [][2]string
	}{
		{"A only a guest right", map[string][]string{accA: {"imkerei.helfen"}}, nil},
		{"A a right of another module", map[string][]string{accA: {"chat.lesen", "chat.helfen"}}, nil},
		{"B with a right", map[string][]string{accA: {"imkerei.lesen"}, accB: {"imkerei.lesen"}}, [][2]string{{accA, accM}, {accA, accG}, {accB, accG}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.rights.held = tc.held
			e.want("imkerei", tc.want...)
		})
	}
}

// The rights of all hosts come from one query, however many hosts there
// are; a module without rights asks none.
func TestDirectoryOneRightsQuery(t *testing.T) {
	e := newEnv(t)
	e.rights.held = map[string][]string{accA: {"imkerei.lesen"}, accB: {"imkerei.lesen"}}
	e.want("imkerei", [2]string{accA, accM}, [2]string{accA, accG}, [2]string{accB, accG})
	if e.rights.calls != 1 {
		t.Fatalf("%d queries for the rights, want 1", e.rights.calls)
	}
	m := moduleManifest("chat", false, manifest.HelpersRead)
	m.Provides.Rights = nil
	e.setClient(m)
	e.rights.calls = 0
	e.get("chat")
	if e.rights.calls != 0 {
		t.Fatalf("%d queries for a module without rights", e.rights.calls)
	}
}

// A module without rights has no hosts: an empty list, not null.
func TestDirectoryNoRights(t *testing.T) {
	e := newEnv(t)
	m := moduleManifest("chat", false, manifest.HelpersRead)
	m.Provides.Rights = nil
	e.setClient(m)
	if r := e.get("chat"); r.status != http.StatusOK || r.raw != `{"helpers":[]}`+"\n" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

// Acceptance 7: guest rights count as the stored manifest has them; an
// update with new guest rights changes nothing until it is taken over.
func TestDirectoryStoredGuestRights(t *testing.T) {
	e := newEnv(t)
	e.want("chat", [2]string{accA, accM})
	e.setClient(moduleManifest("chat", true, manifest.HelpersRead))
	e.want("chat", [2]string{accA, accM}, [2]string{accA, accG})
}

// A stored manifest with invalid guest rights counts as one without
// (manifest.ParseInstalled), so guests stay out.
func TestDirectoryInvalidStoredGuestRights(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE oidc_clients SET manifest = json_set(manifest, '$.provides.guest_rights', json('["imkerei.lesen","imkerei.helfen"]')) WHERE id = 'imkerei'`)
	e.want("imkerei", [2]string{accA, accM})
}

// Acceptance 5: another module gets other subjects for the same accounts.
func TestDirectoryPairwise(t *testing.T) {
	e := newEnv(t)
	a, b := decode(t, e.get("imkerei")), decode(t, e.get("chat"))
	if len(a) != 2 || len(b) != 1 {
		t.Fatalf("imkerei %v, chat %v", a, b)
	}
	for _, x := range a {
		if x.Host == b[0].Host || x.Sub == b[0].Sub {
			t.Errorf("same subject at both modules: %v %v", x, b[0])
		}
	}
}

// Acceptance 5: the order does not depend on the order of the rows.
func TestDirectorySorted(t *testing.T) {
	e := newEnv(t)
	e.rights.held[accB] = []string{"imkerei.lesen"}
	first := e.get("imkerei")
	e.exec(`CREATE TABLE tmp AS SELECT * FROM helper_relations`)
	e.exec(`DELETE FROM helper_relations`)
	e.exec(`INSERT INTO helper_relations SELECT * FROM tmp ORDER BY id DESC`)
	if r := e.get("imkerei"); r.raw != first.raw {
		t.Fatalf("order changed:\n%s\n%s", first.raw, r.raw)
	}
	got := decode(t, first)
	if !slices.IsSortedFunc(got, func(a, b entry) int {
		if c := strings.Compare(a.Host, b.Host); c != 0 {
			return c
		}
		return strings.Compare(a.Sub, b.Sub)
	}) || len(got) != 3 {
		t.Fatalf("helpers = %+v", got)
	}
}

// Acceptance 4: refusals in the order of the checks.
func TestDirectoryRefused(t *testing.T) {
	e := newEnv(t)
	before := e.auditCount()
	type mod = func(*http.Request) *http.Request
	imk := e.basic("imkerei")
	for _, tc := range []struct {
		name   string
		method string
		target string
		mods   []mod
		status int
		code   string
	}{
		{"path below", "GET", Path + "/x", []mod{over("imkerei"), imk}, 404, "not_found"},
		{"not over the back channel", "GET", Path, []mod{imk}, 404, "not_found"},
		{"POST", "POST", Path, []mod{over("imkerei"), imk}, 405, "method_not_allowed"},
		{"no credentials", "GET", Path, []mod{over("imkerei")}, 401, "invalid_client"},
		{"wrong secret", "GET", Path, []mod{over("imkerei"), basicWith("imkerei", e.secrets["chat"])}, 401, "invalid_client"},
		{"client of another module", "GET", Path, []mod{over("imkerei"), e.basic("chat")}, 401, "invalid_client"},
		{"without permission", "GET", Path, []mod{over("kasse"), e.basic("kasse")}, 403, "forbidden"},
		{"query", "GET", Path + "?since=x", []mod{over("imkerei"), imk}, 400, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.do(tc.method, tc.target, tc.mods...)
			if r.status != tc.status || r.raw != `{"error":"`+tc.code+`"}`+"\n" || r.header.Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %q %v, want %d %s", r.status, r.raw, r.header, tc.status, tc.code)
			}
			if (tc.status == 405) != (r.header.Get("Allow") == "GET, HEAD") {
				t.Errorf("Allow = %q", r.header.Get("Allow"))
			}
		})
	}
	if !strings.Contains(e.logs.String(), `msg="helperdir: refused" module=kasse reason=no_permission`) {
		t.Errorf("log:\n%s", e.logs.String())
	}
	e.noPersonalData(e.secrets["imkerei"], e.secrets["chat"], e.secrets["kasse"])
	if n := e.auditCount(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
}

// Acceptance 4: If-None-Match with the ETag gives 304 until a pair changes.
func TestDirectoryETag(t *testing.T) {
	e := newEnv(t)
	first := e.get("imkerei")
	etag := first.header.Get("ETag")
	if r := e.get("imkerei", hdr("If-None-Match", etag)); r.status != http.StatusNotModified || r.raw != "" {
		t.Fatalf("If-None-Match: %d %q", r.status, r.raw)
	}
	e.exec(`UPDATE accounts SET display_name = 'Neuer Name Wau' WHERE id = ?`, accM)
	if r := e.get("imkerei", hdr("If-None-Match", etag)); r.status != http.StatusOK || r.header.Get("ETag") == etag {
		t.Fatalf("after a change: %d", r.status)
	}
}

// A failing rights check fails the answer, never lets a pair through.
func TestDirectoryRightsFail(t *testing.T) {
	e := newEnv(t)
	e.rights.err = errors.New("database is locked")
	if r := e.get("imkerei"); r.status != http.StatusInternalServerError || r.raw != `{"error":"internal"}`+"\n" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if !strings.Contains(e.logs.String(), `msg="helperdir: list failed" module=imkerei`) {
		t.Errorf("log:\n%s", e.logs.String())
	}
	e.noPersonalData()
}

func TestNewRequires(t *testing.T) {
	e := newEnv(t)
	for _, o := range []Options{{Clients: e.p, Rights: e.rights}, {Store: e.st, Rights: e.rights}, {Store: e.st, Clients: e.p}} {
		if _, err := New(o); err == nil {
			t.Errorf("New(%+v) without error", o)
		}
	}
}
