package memberdir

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
)

// names are the display names of the accounts; distinct words, so the
// log check cannot hit them by chance.
var names = map[string]string{accErika: "Erika Mustermann", accMax: "Maxi Imker", accLocked: "Gesperrte Person"}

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
		ID: id, Version: "2026.10.0", Name: map[string]string{"en": id}, Image: "ghcr.io/vereinos/vereinos-" + id,
		Permissions: perms,
		Resources:   manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

// newEnv has three accounts (accLocked locked) and three modules: chat
// and imkerei with core.members.read, kasse without.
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
	for _, id := range []string{accErika, accMax, accLocked} {
		e.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, '2026-10-01T08:00:00Z')`, id, names[id])
	}
	e.lock(accLocked)
	for _, m := range []*manifest.Manifest{
		moduleManifest("chat", manifest.MembersRead),
		moduleManifest("imkerei", manifest.TilesWrite, manifest.MembersRead),
		moduleManifest("kasse", manifest.TilesWrite),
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

func (e *env) lock(id string) {
	e.t.Helper()
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-20T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, id)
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

// members decodes a 200 answer and fails unless every entry has exactly
// the keys sub and name.
func members(t *testing.T, r reply) []entry {
	t.Helper()
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s %s", r.status, r.header.Get("Content-Type"), r.raw)
	}
	var raw map[string][]map[string]any
	if err := json.Unmarshal([]byte(r.raw), &raw); err != nil || len(raw) != 1 || raw["members"] == nil {
		t.Fatalf("body %s: %v", r.raw, err)
	}
	var out []entry
	for _, m := range raw["members"] {
		sub, ok1 := m["sub"].(string)
		name, ok2 := m["name"].(string)
		if len(m) != 2 || !ok1 || !ok2 {
			t.Fatalf("entry %v", m)
		}
		out = append(out, entry{sub, name})
	}
	return out
}

// noPersonalData fails if the log holds an account ID, a display name, a
// subject of any module or one of extra.
func (e *env) noPersonalData(extra ...string) {
	e.t.Helper()
	log := e.logs.String()
	for _, s := range extra {
		if strings.Contains(log, s) {
			e.t.Errorf("log holds %q:\n%s", s, log)
		}
	}
	for id, name := range names {
		bad := []string{id, name}
		for _, m := range []string{"chat", "imkerei", "kasse"} {
			bad = append(bad, e.p.Subject(m, id))
		}
		for _, s := range bad {
			if strings.Contains(log, s) {
				e.t.Errorf("log holds %q:\n%s", s, log)
			}
		}
	}
}

// Acceptance 1, 7 and 9: the active accounts with the subject of the
// module and the display name, sorted by subject; nothing in the audit
// log, nothing personal in the log.
func TestDirectory(t *testing.T) {
	e := newEnv(t)
	before := e.auditCount()
	r := e.get("chat")
	got := members(t, r)
	want := []entry{{e.p.Subject("chat", accErika), names[accErika]}, {e.p.Subject("chat", accMax), names[accMax]}}
	slices.SortFunc(want, func(a, b entry) int { return strings.Compare(a.Sub, b.Sub) })
	if !slices.Equal(got, want) {
		t.Fatalf("members = %v, want %v", got, want)
	}
	sum := sha256.Sum256([]byte(r.raw))
	if etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:16]) + `"`; r.header.Get("ETag") != etag {
		t.Errorf("ETag = %q, want %q", r.header.Get("ETag"), etag)
	}
	if r.header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("Cache-Control = %q", r.header.Get("Cache-Control"))
	}
	for k := range r.header {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("CORS header %s", k)
		}
	}
	// HEAD: same headers, no body.
	if h := e.do("HEAD", Path, over("chat"), e.basic("chat")); h.status != http.StatusOK || h.raw != "" || h.header.Get("ETag") != r.header.Get("ETag") {
		t.Errorf("HEAD: %d %q %q", h.status, h.raw, h.header.Get("ETag"))
	}
	if !strings.Contains(e.logs.String(), "module=chat count=2 status=200") {
		t.Errorf("no debug line:\n%s", e.logs.String())
	}
	if n := e.auditCount(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	e.noPersonalData()
}

// No active account: an empty list, not null.
func TestDirectoryEmpty(t *testing.T) {
	e := newEnv(t)
	e.lock(accErika)
	e.lock(accMax)
	if r := e.get("chat"); r.status != http.StatusOK || r.raw != `{"members":[]}`+"\n" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
}

// Acceptance 2: another module gets other subjects for the same accounts.
func TestDirectoryPairwise(t *testing.T) {
	e := newEnv(t)
	a, b := members(t, e.get("chat")), members(t, e.get("imkerei"))
	if len(a) != 2 || len(b) != 2 {
		t.Fatalf("chat %v, imkerei %v", a, b)
	}
	for _, m := range b {
		if m.Sub != e.p.Subject("imkerei", accErika) && m.Sub != e.p.Subject("imkerei", accMax) {
			t.Errorf("imkerei sub %s is no subject of imkerei", m.Sub)
		}
		for _, n := range a {
			if m.Sub == n.Sub {
				t.Errorf("sub %s at both modules", m.Sub)
			}
		}
	}
	e.noPersonalData()
}

// Acceptance 3, 4, 5, 7 and 9: refusals in the order of the checks, in the
// error form of the tiles.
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
		{"not over the back channel, POST", "POST", Path, []mod{chat}, 404, "not_found"},
		{"POST", "POST", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"POST without credentials", "POST", Path, []mod{over("chat")}, 405, "method_not_allowed"},
		{"PUT", "PUT", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"DELETE", "DELETE", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"OPTIONS", "OPTIONS", Path, []mod{over("chat"), chat}, 405, "method_not_allowed"},
		{"no credentials", "GET", Path, []mod{over("chat")}, 401, "invalid_client"},
		{"wrong secret", "GET", Path, []mod{over("chat"), basicWith("chat", e.secrets["imkerei"])}, 401, "invalid_client"},
		{"unknown client", "GET", Path, []mod{over("chat"), basicWith("gibt-es", "x")}, 401, "invalid_client"},
		{"client of another module", "GET", Path, []mod{over("chat"), e.basic("imkerei")}, 401, "invalid_client"},
		{"bearer instead of basic", "GET", Path, []mod{over("chat"), hdr("Authorization", "Bearer x")}, 401, "invalid_client"},
		{"cookie instead of basic", "GET", Path, []mod{over("chat"), hdr("Cookie", "vos_session=x")}, 401, "invalid_client"},
		{"wrong secret with query", "GET", Path + "?since=x", []mod{over("chat"), basicWith("chat", "x")}, 401, "invalid_client"},
		{"without permission", "GET", Path, []mod{over("kasse"), e.basic("kasse")}, 403, "forbidden"},
		{"without permission with query", "GET", Path + "?since=x", []mod{over("kasse"), e.basic("kasse")}, 403, "forbidden"},
		{"since", "GET", Path + "?since=x", []mod{over("chat"), chat}, 400, "invalid_request"},
		{"empty query", "GET", Path + "?", []mod{over("chat"), chat}, 400, "invalid_request"},
		{"page", "GET", Path + "?page=2&limit=10", []mod{over("chat"), chat}, 400, "invalid_request"},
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

// Acceptance 6, 7 and 9: If-None-Match with the ETag gives 304 without a
// body until a name changes or an account is locked.
func TestDirectoryETag(t *testing.T) {
	e := newEnv(t)
	before := e.auditCount()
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
	// Another module has its own ETag: its subjects differ.
	if r := e.get("imkerei", hdr("If-None-Match", etag)); r.status != http.StatusOK || r.header.Get("ETag") == etag {
		t.Errorf("imkerei with the ETag of chat: %d", r.status)
	}

	e.exec(`UPDATE accounts SET display_name = 'Erika Neu' WHERE id = ?`, accErika)
	renamed := e.get("chat", hdr("If-None-Match", etag))
	if renamed.status != http.StatusOK || renamed.header.Get("ETag") == etag || !strings.Contains(renamed.raw, "Erika Neu") {
		t.Fatalf("after renaming: %d %q", renamed.status, renamed.header.Get("ETag"))
	}
	e.lock(accMax)
	locked := e.get("chat", hdr("If-None-Match", renamed.header.Get("ETag")))
	if got := members(t, locked); locked.header.Get("ETag") == renamed.header.Get("ETag") || len(got) != 1 || got[0].Sub != e.p.Subject("chat", accErika) {
		t.Fatalf("after locking: %q %v", locked.header.Get("ETag"), got)
	}
	if n := e.auditCount(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	e.noPersonalData("Erika Neu")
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

// A guest is never in the directory (docs/konzept-gastkonten.md).
func TestDirectoryWithoutGuests(t *testing.T) {
	e := newEnv(t)
	const guest = "00000000-0000-4000-8000-0000000000a1"
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', '2026-10-01T08:00:00Z', 'guest')`, guest)
	for _, m := range members(t, e.get("chat")) {
		if m.Sub == e.p.Subject("chat", guest) || m.Name == "Tom" {
			t.Fatalf("guest in the directory: %v", m)
		}
	}
}
