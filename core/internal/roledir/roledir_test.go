package roledir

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
)

const (
	accErika  = "00000000-0000-4000-8000-0000000000b1"
	accMax    = "00000000-0000-4000-8000-0000000000b2"
	accLocked = "00000000-0000-4000-8000-0000000000b3"
	accAdmin  = "00000000-0000-4000-8000-0000000000b4"
)

// names are the display names of the accounts and roles; distinct words,
// so the log check cannot hit them by chance.
var names = map[string]string{accErika: "Erika Mustermann", accMax: "Maxi Imker", accLocked: "Gesperrte Person", accAdmin: "Verwalterin Quax"}

// roleNames are the roles the club created.
var roleNames = map[string]string{"trainer": "Übungsleitung Zett", "kassenwart": "Schatzmeisterei Ypsilon", "jugendwart": "Jugendarbeit Xaver"}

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

type env struct {
	t       *testing.T
	st      *store.Store
	p       *oidc.Provider
	h       http.Handler
	secrets map[string]string
	logs    *bytes.Buffer
}

func moduleManifest(id string, perms ...string) *manifest.Manifest {
	return &manifest.Manifest{
		ID: id, Version: "2026.11.0", Name: map[string]string{"en": id}, Image: "ghcr.io/vereinos/vereinos-" + id,
		Permissions: perms,
		Resources:   manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

// newEnv has four accounts: accAdmin holds admin, accErika trainer and
// kassenwart, accMax trainer, accLocked trainer and is locked;
// jugendwart has no holder. Modules: chat and imkerei with
// core.roles.read, kasse with core.members.read only.
func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, secrets: map[string]string{}, logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, id := range []string{accErika, accMax, accLocked, accAdmin} {
		e.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, '2026-10-01T08:00:00Z')`, id, names[id])
	}
	for id, name := range roleNames {
		e.exec(`INSERT INTO roles (id, name, created_at, updated_at) VALUES (?, ?, '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z')`, id, name)
	}
	for _, a := range [][2]string{
		{accAdmin, "admin"}, {accErika, "trainer"}, {accErika, "kassenwart"}, {accMax, "trainer"}, {accLocked, "trainer"},
	} {
		e.assign(a[0], a[1])
	}
	e.lock(accLocked)
	for _, m := range []*manifest.Manifest{
		moduleManifest("chat", manifest.MembersRead, manifest.RolesRead),
		moduleManifest("imkerei", manifest.RolesRead),
		moduleManifest("kasse", manifest.MembersRead),
	} {
		secret, err := oidc.SetClient(ctx, st, log, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, m, []string{"https://" + m.ID + ".verein.example/cb"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		e.secrets[m.ID] = secret
	}
	e.p, err = oidc.New(ctx, st, log, oidc.Options{
		Issuer: "http://localhost:8300", Key: bytes.Repeat([]byte{0x42}, 32),
		Sessions: noSessions{}, Accounts: noAccounts{}, Rights: noRights{}, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.h, err = New(Options{Store: st, Clients: e.p, Logger: logger}); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) assign(account, role string) {
	e.t.Helper()
	e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-10-01T08:00:00Z')`, account, role)
}

// lock locks account id as the administration does: its roles are
// withdrawn and remembered for unlocking (account_locked_roles).
func (e *env) lock(id string) {
	e.t.Helper()
	e.exec(`INSERT INTO account_locked_roles (account_id, role_id) SELECT principal_id, role_id FROM role_assignments WHERE principal_id = ?`, id)
	e.exec(`DELETE FROM role_assignments WHERE principal_id = ?`, id)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-20T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, id)
}

// A locked account never lists, even if an assignment survived the lock
// (the triggers of 0009 rule that out; dropped here to test the filter).
func TestDirectoryLockedHolder(t *testing.T) {
	e := newEnv(t)
	e.exec(`DROP TRIGGER accounts_no_lock_with_roles`)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-20T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accMax)
	got := decodeRoles(t, e.get("chat"))
	if len(got) != 3 || !slices.Equal(got[2].Members, e.subs("chat", accErika)) {
		t.Fatalf("roles = %v", got)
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

// decodeRoles decodes a 200 answer and fails unless every role has
// exactly the keys id, name and members.
func decodeRoles(t *testing.T, r reply) []role {
	t.Helper()
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s %s", r.status, r.header.Get("Content-Type"), r.raw)
	}
	var raw map[string][]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(r.raw), &raw); err != nil || len(raw) != 1 || raw["roles"] == nil {
		t.Fatalf("body %s: %v", r.raw, err)
	}
	var out []role
	for _, m := range raw["roles"] {
		var ro role
		if len(m) != 3 || json.Unmarshal(m["id"], &ro.ID) != nil || json.Unmarshal(m["name"], &ro.Name) != nil ||
			json.Unmarshal(m["members"], &ro.Members) != nil || ro.Members == nil {
			t.Fatalf("role %s", m)
		}
		out = append(out, ro)
	}
	return out
}

func (e *env) subs(module string, accounts ...string) []string {
	out := []string{}
	for _, a := range accounts {
		out = append(out, e.p.Subject(module, a))
	}
	slices.Sort(out)
	return out
}

// noPersonalData fails if the log holds an account ID, a display name, a
// role ID or name, a subject of any module or one of extra.
func (e *env) noPersonalData(extra ...string) {
	e.t.Helper()
	log := e.logs.String()
	bad := append([]string(nil), extra...)
	for id, name := range names {
		bad = append(bad, id, name)
		for _, m := range []string{"chat", "imkerei", "kasse"} {
			bad = append(bad, e.p.Subject(m, id))
		}
	}
	for id, name := range roleNames {
		bad = append(bad, id, name)
	}
	bad = append(bad, "admin", "Administration")
	for _, s := range bad {
		if strings.Contains(log, s) {
			e.t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}

// Acceptance 1 and 3: roles the club created, sorted by ID, with the
// subjects of their active holders, sorted; no admin role, no locked
// account; nothing in the audit log, nothing personal in the log.
func TestDirectory(t *testing.T) {
	e := newEnv(t)
	before := e.auditCount()
	r := e.get("chat")
	got := decodeRoles(t, r)
	want := []role{
		{"jugendwart", roleNames["jugendwart"], []string{}},
		{"kassenwart", roleNames["kassenwart"], e.subs("chat", accErika)},
		{"trainer", roleNames["trainer"], e.subs("chat", accErika, accMax)},
	}
	if len(got) != len(want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Name != want[i].Name || !slices.Equal(got[i].Members, want[i].Members) {
			t.Fatalf("roles = %v, want %v", got, want)
		}
	}
	if strings.Contains(r.raw, e.p.Subject("chat", accLocked)) || strings.Contains(r.raw, e.p.Subject("chat", accAdmin)) {
		t.Errorf("locked account or admin listed: %s", r.raw)
	}
	sum := sha256.Sum256([]byte(r.raw))
	if etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`; r.header.Get("ETag") != etag {
		t.Errorf("ETag = %q, want %q", r.header.Get("ETag"), etag)
	}
	if r.header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("Cache-Control = %q", r.header.Get("Cache-Control"))
	}
	if h := e.do("HEAD", Path, over("chat"), e.basic("chat")); h.status != http.StatusOK || h.raw != "" || h.header.Get("ETag") != r.header.Get("ETag") {
		t.Errorf("HEAD: %d %q %q", h.status, h.raw, h.header.Get("ETag"))
	}
	if !strings.Contains(e.logs.String(), "module=chat roles=3 holders=3 status=200") {
		t.Errorf("no debug line:\n%s", e.logs.String())
	}
	if n := e.auditCount(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	e.noPersonalData()
}

// Only the admin role: an empty list, not null.
func TestDirectoryEmpty(t *testing.T) {
	e := newEnv(t)
	e.exec(`DELETE FROM roles WHERE builtin = 0`)
	if r := e.get("chat"); r.status != http.StatusOK || r.raw != `{"roles":[]}`+"\n" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

// Acceptance 1: another module gets other subjects for the same accounts.
func TestDirectoryPairwise(t *testing.T) {
	e := newEnv(t)
	a, b := decodeRoles(t, e.get("chat")), decodeRoles(t, e.get("imkerei"))
	if len(a) != 3 || len(b) != 3 {
		t.Fatalf("chat %v, imkerei %v", a, b)
	}
	if want := e.subs("imkerei", accErika, accMax); !slices.Equal(b[2].Members, want) {
		t.Errorf("imkerei trainer = %v, want %v", b[2].Members, want)
	}
	for _, s := range b[2].Members {
		if slices.Contains(a[2].Members, s) {
			t.Errorf("sub %s at both modules", s)
		}
	}
	e.noPersonalData()
}

// Acceptance 1 and 3: refusals in the order of the checks.
func TestDirectoryRefused(t *testing.T) {
	e := newEnv(t)
	before := e.auditCount()
	type mod = func(*http.Request) *http.Request
	chat := e.basic("chat")
	for _, tc := range []struct {
		name   string
		method string
		target string
		mods   []mod
		status int
		code   string
	}{
		{"path below", "GET", Path + "/x", []mod{over("chat"), chat}, 404, "not_found"},
		{"path beside", "GET", Path + "x", []mod{over("chat"), chat}, 404, "not_found"},
		{"not over the back channel", "GET", Path, []mod{chat}, 404, "not_found"},
		{"POST", "POST", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"PUT", "PUT", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"DELETE", "DELETE", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"no credentials", "GET", Path, []mod{over("chat")}, 401, "invalid_client"},
		{"wrong secret", "GET", Path, []mod{over("chat"), basicWith("chat", e.secrets["imkerei"])}, 401, "invalid_client"},
		{"unknown client", "GET", Path, []mod{over("chat"), basicWith("gibt-es", "x")}, 401, "invalid_client"},
		{"client of another module", "GET", Path, []mod{over("chat"), e.basic("imkerei")}, 401, "invalid_client"},
		{"bearer instead of basic", "GET", Path, []mod{over("chat"), hdr("Authorization", "Bearer x")}, 401, "invalid_client"},
		{"without permission", "GET", Path, []mod{over("kasse"), e.basic("kasse")}, 403, "forbidden"},
		{"without permission with query", "GET", Path + "?since=x", []mod{over("kasse"), e.basic("kasse")}, 403, "forbidden"},
		{"since", "GET", Path + "?since=x", []mod{over("chat"), chat}, 400, "invalid_request"},
		{"empty query", "GET", Path + "?", []mod{over("chat"), chat}, 400, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.do(tc.method, tc.target, tc.mods...)
			if r.status != tc.status || r.raw != `{"error":"`+tc.code+`"}`+"\n" || r.header.Get("Content-Type") != "application/json" || r.header.Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %q %v, want %d %s", r.status, r.raw, r.header, tc.status, tc.code)
			}
			if r.header.Get("ETag") != "" {
				t.Error("ETag on a refusal")
			}
			if (tc.status == 401) != (r.header.Get("WWW-Authenticate") == `Basic realm="vereinos"`) {
				t.Errorf("WWW-Authenticate = %q", r.header.Get("WWW-Authenticate"))
			}
			if (tc.status == 405) != (r.header.Get("Allow") == "GET, HEAD") {
				t.Errorf("Allow = %q", r.header.Get("Allow"))
			}
		})
	}
	log := e.logs.String()
	for _, s := range []string{"reason=not_backchannel", "module=chat reason=method", "module=chat client=invalid reason=invalid_client",
		"module=chat client=imkerei reason=invalid_client", "module=kasse reason=no_permission", "module=chat reason=query"} {
		if !strings.Contains(log, s) {
			t.Errorf("log lacks %q:\n%s", s, log)
		}
	}
	e.noPersonalData(e.secrets["chat"], e.secrets["imkerei"], e.secrets["kasse"], "since")
	if n := e.auditCount(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
}

// Acceptance 1: If-None-Match with the ETag gives 304 without a body until
// a role, a name or an assignment changes.
func TestDirectoryETag(t *testing.T) {
	e := newEnv(t)
	first := e.get("chat")
	etag := first.header.Get("ETag")
	if first.status != http.StatusOK || len(etag) != 24 {
		t.Fatalf("%d %q", first.status, etag)
	}
	for _, inm := range []string{etag, "W/" + etag, `"anderes", ` + etag, "*"} {
		r := e.get("chat", hdr("If-None-Match", inm))
		if r.status != http.StatusNotModified || r.raw != "" || r.header.Get("ETag") != etag || r.header.Get("Cache-Control") != "private, no-cache" {
			t.Errorf("If-None-Match %s: %d %q %v", inm, r.status, r.raw, r.header)
		}
	}
	if r := e.get("chat", hdr("If-None-Match", `"anderes"`)); r.status != http.StatusOK || r.raw != first.raw {
		t.Errorf("other ETag: %d", r.status)
	}
	if r := e.get("imkerei", hdr("If-None-Match", etag)); r.status != http.StatusOK || r.header.Get("ETag") == etag {
		t.Errorf("imkerei with the ETag of chat: %d", r.status)
	}
	// Each change gives a new ETag.
	prev := etag
	for _, change := range []func(){
		func() { e.assign(accMax, "jugendwart") },
		func() { e.exec(`UPDATE roles SET name = 'Neuer Name Wau' WHERE id = 'trainer'`) },
		func() { e.lock(accMax) },
		func() { e.exec(`DELETE FROM roles WHERE id = 'kassenwart'`) },
	} {
		change()
		r := e.get("chat", hdr("If-None-Match", prev))
		if r.status != http.StatusOK || r.header.Get("ETag") == prev {
			t.Fatalf("after a change: %d %q", r.status, r.header.Get("ETag"))
		}
		prev = r.header.Get("ETag")
	}
	got := decodeRoles(t, e.get("chat"))
	if len(got) != 2 || got[0].ID != "jugendwart" || len(got[0].Members) != 0 || got[1].Name != "Neuer Name Wau" ||
		!slices.Equal(got[1].Members, e.subs("chat", accErika)) {
		t.Fatalf("after the changes: %v", got)
	}
	e.noPersonalData("Neuer Name Wau")
}

// failingClients fails the client check with an error that is not
// oidc.ErrInvalidClient, as a broken database would.
type failingClients struct{ Clients }

func (failingClients) VerifyClient(context.Context, string, string) (oidc.Client, error) {
	return oidc.Client{}, errors.New("database is locked")
}

func TestDirectoryInternalError(t *testing.T) {
	e := newEnv(t)
	h, err := New(Options{Store: e.st, Clients: failingClients{e.p}, Logger: slog.New(slog.NewTextHandler(e.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	e.h = h
	if r := e.get("chat"); r.status != http.StatusInternalServerError || r.raw != `{"error":"internal"}`+"\n" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

func TestNewRequiresStoreAndClients(t *testing.T) {
	e := newEnv(t)
	for _, o := range []Options{{Clients: e.p}, {Store: e.st}} {
		if _, err := New(o); err == nil {
			t.Errorf("New(%+v) without error", o)
		}
	}
}

// A guest never lists, even if an assignment got past the trigger of
// migration 0042 (dropped here to test the filter).
func TestDirectoryWithoutGuests(t *testing.T) {
	e := newEnv(t)
	const guest = "00000000-0000-4000-8000-0000000000a1"
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', '2026-10-01T08:00:00Z', 'guest')`, guest)
	e.exec(`DROP TRIGGER role_assignments_no_guest`)
	e.assign(guest, "trainer")
	r := e.get("chat")
	if strings.Contains(r.raw, e.p.Subject("chat", guest)) {
		t.Fatalf("guest listed: %s", r.raw)
	}
}

// fakeGroups stands in for roles.Service.GroupHolders.
type fakeGroups struct {
	holders map[string][]string
	err     error
}

func (f fakeGroups) GroupHolders(context.Context) (map[string][]string, error) {
	return f.holders, f.err
}

// Holders through groups are listed with the direct ones, each once,
// never for a built-in role; modules learn neither group nor origin
// (part 3 of the club structure).
func TestDirectoryGroupHolders(t *testing.T) {
	e := newEnv(t)
	var err error
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	groups := fakeGroups{holders: map[string][]string{"jugendwart": {accMax}, "trainer": {accErika}, "admin": {accAdmin}}}
	if e.h, err = New(Options{Store: e.st, Clients: e.p, Groups: groups, Logger: logger}); err != nil {
		t.Fatal(err)
	}
	r := e.get("chat")
	got := decodeRoles(t, r)
	want := []role{
		{"jugendwart", roleNames["jugendwart"], e.subs("chat", accMax)},
		{"kassenwart", roleNames["kassenwart"], e.subs("chat", accErika)},
		{"trainer", roleNames["trainer"], e.subs("chat", accErika, accMax)},
	}
	if len(got) != len(want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].ID != want[i].ID || !slices.Equal(got[i].Members, want[i].Members) {
			t.Fatalf("roles = %v, want %v", got, want)
		}
	}
	if strings.Contains(r.raw, "group") || strings.Contains(r.raw, "origin") {
		t.Fatalf("groups or origins in the directory: %s", r.raw)
	}

	groups.err = errors.New("resolver down")
	if e.h, err = New(Options{Store: e.st, Clients: e.p, Groups: groups, Logger: logger}); err != nil {
		t.Fatal(err)
	}
	if r := e.get("chat"); r.status != http.StatusInternalServerError {
		t.Fatalf("failing group holders = %d %s", r.status, r.raw)
	}
}
