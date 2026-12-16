package roles

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

type apiTest struct {
	*fixture
	h http.Handler
}

// newAPI serves the role API with the real authorizer. Principals: "root"
// (admin), "kw" (kassenwart, see setup) and "reader" (only core.roles.read),
// each as acct(name).
func newAPI(t *testing.T) *apiTest {
	t.Helper()
	f := newFixture(t)
	f.setup()
	f.create("rollenleser", access.RolesRead)
	f.must(f.svc.AssignAs(f.ctx, root, acct("reader"), "rollenleser"))
	h, err := NewHandler(f.svc, NewAuthorizer(fakeIdentifier{}, f.svc))
	if err != nil {
		t.Fatal(err)
	}
	return &apiTest{fixture: f, h: h}
}

func (a *apiTest) do(principal, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return serve(a.h, principal, method, path, body)
}

func serve(h http.Handler, principal, method, path, body string, mods ...func(*http.Request)) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if principal != "" {
		req.Header.Set("X-Test-Principal", principal)
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type errBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields"`
	Rights []string          `json:"rights"`
	Any    bool              `json:"any"`
}

// wantError checks an error answer that names no rights, as every 403 of
// the rules against privilege escalation must.
func (a *apiTest) wantError(rec *httptest.ResponseRecorder, status int, code string, fields map[string]string) {
	a.t.Helper()
	if rec.Code != status {
		a.t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	got := decodeBody[errBody](a.t, rec)
	if got.Error != code || !reflect.DeepEqual(got.Fields, fields) || got.Rights != nil || got.Any {
		a.t.Fatalf("body = %+v, want error %q fields %v and no rights", got, code, fields)
	}
}

// wantMissing checks a 403 that names the missing right, byte for byte.
func (a *apiTest) wantMissing(rec *httptest.ResponseRecorder, right access.Right) {
	a.t.Helper()
	want := `{"error":"forbidden","rights":["` + string(right) + `"]}` + "\n"
	if rec.Code != http.StatusForbidden || rec.Body.String() != want {
		a.t.Fatalf("got %d %s, want 403 %s", rec.Code, rec.Body, want)
	}
}

// missingRight is the right the role API checks first for method.
func missingRight(method string) access.Right {
	if method == "GET" {
		return access.RolesRead
	}
	return access.RolesWrite
}

var apiRoutes = []struct{ method, path, body string }{
	{"GET", Prefix, ""},
	{"GET", Prefix + "?principal=" + acct("kw"), ""},
	{"GET", Prefix + "/rights", ""},
	{"GET", Prefix + "/lesen", ""},
	{"GET", Prefix + "/lesen/principals", ""},
	{"POST", Prefix, `{"id":"neu","name":"Neu","rights":[]}`},
	{"PATCH", Prefix + "/lesen", `{"name":"Leser"}`},
	{"DELETE", Prefix + "/lesen", ""},
	{"PUT", Prefix + "/lesen/rights", `{"rights":[]}`},
	{"PUT", Prefix + "/lesen/principals/" + acct("p1"), ""},
	{"DELETE", Prefix + "/lesen/principals/" + acct("p1"), ""},
	{"GET", Prefix + "/lesen/groups", ""},
	{"PUT", Prefix + "/lesen/groups/" + manGroup, ""},
	{"PUT", Prefix + "/lesen/groups/" + manGroup, `{"confirm_reach":1}`},
	{"DELETE", Prefix + "/lesen/groups/" + manGroup, ""},
}

func TestNewHandlerChecksArguments(t *testing.T) {
	f := newFixture(t)
	if h, err := NewHandler(f.svc, nil); err == nil || h != nil {
		t.Fatalf("NewHandler(svc, nil) = %v, %v; want error", h, err)
	}
	if h, err := NewHandler(nil, access.DenyAll{}); err == nil || h != nil {
		t.Fatalf("NewHandler(nil, DenyAll) = %v, %v; want error", h, err)
	}
}

func TestAPIAuthorization(t *testing.T) {
	a := newAPI(t)
	before := len(a.entries())
	for _, rt := range apiRoutes {
		t.Run("unauthenticated "+rt.method+" "+rt.path, func(t *testing.T) {
			rec := a.do("", rt.method, rt.path, rt.body)
			a.wantError(rec, http.StatusUnauthorized, "unauthenticated", nil)
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q", cc)
			}
		})
		t.Run("reader "+rt.method+" "+rt.path, func(t *testing.T) {
			rec := a.do(acct("reader"), rt.method, rt.path, rt.body)
			if rt.method == "GET" {
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body)
				}
				return
			}
			a.wantMissing(rec, access.RolesWrite)
		})
		t.Run("no roles "+rt.method+" "+rt.path, func(t *testing.T) {
			a.wantMissing(a.do("nobody", rt.method, rt.path, rt.body), missingRight(rt.method))
		})
	}
	if n := len(a.entries()); n != before {
		t.Fatalf("refused requests wrote %d audit entries", n-before)
	}
	if _, err := a.svc.GetRole(a.ctx, "lesen"); err != nil {
		t.Fatalf("role changed by refused requests: %v", err)
	}
}

type roleBody struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Builtin   bool     `json:"builtin"`
	Rights    []string `json:"rights"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

func TestAPIRoles(t *testing.T) {
	a := newAPI(t)

	rec := a.do(acct("kw"), "POST", Prefix, `{"id":"schriftfuehrer","name":"Schriftführer","rights":["core.members.read"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d, body %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != Prefix+"/schriftfuehrer" {
		t.Fatalf("Location = %q", loc)
	}
	want := roleBody{ID: "schriftfuehrer", Name: "Schriftführer", Rights: []string{"core.members.read"},
		CreatedAt: "2026-10-22T09:30:00Z", UpdatedAt: "2026-10-22T09:30:00Z"}
	if got := decodeBody[roleBody](t, rec); !reflect.DeepEqual(got, want) {
		t.Fatalf("POST body = %+v, want %+v", got, want)
	}

	rec = a.do(acct("reader"), "GET", Prefix+"/schriftfuehrer", "")
	if got := decodeBody[roleBody](t, rec); rec.Code != 200 || !reflect.DeepEqual(got, want) {
		t.Fatalf("GET = %d %+v", rec.Code, got)
	}

	rec = a.do(acct("reader"), "GET", Prefix, "")
	list := decodeBody[struct{ Roles []roleBody }](t, rec)
	if len(list.Roles) != 7 || list.Roles[0].ID != AdminRole || !list.Roles[0].Builtin || list.Roles[0].Rights == nil {
		t.Fatalf("GET list = %+v", list)
	}

	rec = a.do(acct("reader"), "GET", Prefix+"?principal="+acct("kw"), "")
	mine := decodeBody[struct{ Roles []roleBody }](t, rec)
	if len(mine.Roles) != 1 || mine.Roles[0].ID != "kassenwart" {
		t.Fatalf("GET ?principal=kw = %+v", mine)
	}
	a.wantError(a.do(acct("reader"), "GET", Prefix+"?principal=bad%21", ""), 400, "invalid", map[string]string{"principal": "invalid"})
	a.wantError(a.do(acct("reader"), "GET", Prefix+"?principal=", ""), 400, "invalid", map[string]string{"principal": "invalid"})

	rec = a.do(acct("reader"), "GET", Prefix+"/rights", "")
	cat := decodeBody[struct{ Rights []string }](t, rec)
	if len(cat.Rights) != 29 || cat.Rights[0] != "core.members.read" || cat.Rights[10] != "core.modules.manage" || cat.Rights[11] != "core.privacy.manage" || cat.Rights[12] != "core.ai.manage" || cat.Rights[13] != "core.terminal.use" || cat.Rights[14] != "core.mcp.use" || cat.Rights[15] != "core.transport.apply" || cat.Rights[16] != "core.departments.write" || cat.Rights[17] != "core.guests.invite" || cat.Rights[18] != "core.groups.read" || cat.Rights[19] != "core.groups.write" || cat.Rights[20] != "core.calendar.manage" || cat.Rights[21] != "core.members.birthdate" || cat.Rights[22] != "core.mail.broadcast" || cat.Rights[23] != "core.mail.mandatory" || cat.Rights[26] != "imkerei.nachweise.drucken" {
		t.Fatalf("GET rights = %+v", cat)
	}

	rec = a.do(acct("kw"), "PATCH", Prefix+"/schriftfuehrer", `{"name":"Schriftführung"}`)
	if got := decodeBody[roleBody](t, rec); rec.Code != 200 || got.Name != "Schriftführung" {
		t.Fatalf("PATCH = %d %+v", rec.Code, got)
	}

	rec = a.do(acct("kw"), "PUT", Prefix+"/schriftfuehrer/rights", `{"rights":["core.members.write","core.members.read"]}`)
	if got := decodeBody[roleBody](t, rec); rec.Code != 200 || !reflect.DeepEqual(got.Rights, []string{"core.members.read", "core.members.write"}) {
		t.Fatalf("PUT rights = %d %+v", rec.Code, got)
	}

	for range 2 { // idempotent
		if rec := a.do(acct("kw"), "PUT", Prefix+"/schriftfuehrer/principals/"+acct("p1"), ""); rec.Code != http.StatusNoContent {
			t.Fatalf("PUT principal = %d %s", rec.Code, rec.Body)
		}
	}
	rec = a.do(acct("reader"), "GET", Prefix+"/schriftfuehrer/principals", "")
	ps := decodeBody[struct{ Principals []string }](t, rec)
	if !reflect.DeepEqual(ps.Principals, []string{acct("p1")}) {
		t.Fatalf("GET principals = %+v", ps)
	}
	for range 2 {
		if rec := a.do(acct("kw"), "DELETE", Prefix+"/schriftfuehrer/principals/"+acct("p1"), ""); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE principal = %d %s", rec.Code, rec.Body)
		}
	}
	rec = a.do(acct("reader"), "GET", Prefix+"/leer/principals", "")
	if body := strings.TrimSpace(rec.Body.String()); body != `{"principals":[]}` {
		t.Fatalf("empty principals = %s", body)
	}

	if rec := a.do(acct("kw"), "DELETE", Prefix+"/schriftfuehrer", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %s", rec.Code, rec.Body)
	}
	a.wantError(a.do(acct("reader"), "GET", Prefix+"/schriftfuehrer", ""), 404, "not_found", nil)
}

func TestAPIErrors(t *testing.T) {
	a := newAPI(t)
	before := len(a.entries())
	tests := []struct {
		name, principal, method, path, body string
		status                              int
		code                                string
		fields                              map[string]string
	}{
		{"invalid id", acct("root"), "POST", Prefix, `{"id":"A","name":"x"}`, 400, "invalid", map[string]string{"id": "invalid"}},
		{"reserved id", acct("root"), "POST", Prefix, `{"id":"rights","name":"x"}`, 400, "invalid", map[string]string{"id": "reserved"}},
		{"invalid name", acct("root"), "POST", Prefix, `{"id":"neu","name":""}`, 400, "invalid", map[string]string{"name": "required"}},
		{"name too long", acct("root"), "PATCH", Prefix + "/lesen", `{"name":"` + strings.Repeat("n", 65) + `"}`, 400, "invalid", map[string]string{"name": "too_long"}},
		{"unknown right", acct("root"), "PUT", Prefix + "/lesen/rights", `{"rights":["core.unknown"]}`, 400, "invalid", map[string]string{"rights": "unknown_right"}},
		{"rights missing", acct("root"), "PUT", Prefix + "/lesen/rights", `{}`, 400, "invalid", map[string]string{"rights": "required"}},
		{"missing prerequisite on create", acct("root"), "POST", Prefix, `{"id":"neu","name":"x","rights":["core.members.write"]}`, 400, "invalid", map[string]string{"rights": "missing_requirement"}},
		{"groups.write without groups.read", acct("root"), "POST", Prefix, `{"id":"neu","name":"x","rights":["core.members.read","core.groups.write"]}`, 400, "invalid", map[string]string{"rights": "missing_requirement"}},
		{"groups.read without members.read", acct("root"), "POST", Prefix, `{"id":"neu","name":"x","rights":["core.groups.read"]}`, 400, "invalid", map[string]string{"rights": "missing_requirement"}},
		{"missing prerequisite on create, module", acct("root"), "POST", Prefix, `{"id":"neu","name":"x","rights":["imkerei.nachweise.drucken"]}`, 400, "invalid", map[string]string{"rights": "missing_requirement"}},
		{"prerequisite taken away", acct("root"), "PUT", Prefix + "/kassenwart/rights", `{"rights":["core.members.read","core.members.write","core.roles.write"]}`, 400, "invalid", map[string]string{"rights": "missing_requirement"}},
		{"invalid principal", acct("root"), "PUT", Prefix + "/lesen/principals/a%20b", "", 400, "invalid", map[string]string{"principal": "invalid"}},
		{"duplicate id", acct("root"), "POST", Prefix, `{"id":"lesen","name":"x"}`, 409, "exists", nil},
		{"unknown role", acct("root"), "GET", Prefix + "/missing", "", 404, "not_found", nil},
		{"unknown role rename", acct("root"), "PATCH", Prefix + "/missing", `{"name":"x"}`, 404, "not_found", nil},
		{"unknown role delete", acct("root"), "DELETE", Prefix + "/missing", "", 404, "not_found", nil},
		{"unknown role principals", acct("root"), "GET", Prefix + "/missing/principals", "", 404, "not_found", nil},
		{"unknown role assign", acct("root"), "PUT", Prefix + "/missing/principals/p1", "", 404, "not_found", nil},
		{"rename admin", acct("root"), "PATCH", Prefix + "/admin", `{"name":"x"}`, 409, "builtin", nil},
		{"rights of admin", acct("root"), "PUT", Prefix + "/admin/rights", `{"rights":[]}`, 409, "builtin", nil},
		{"delete admin", acct("root"), "DELETE", Prefix + "/admin", "", 409, "builtin", nil},
		{"last admin", acct("root"), "DELETE", Prefix + "/admin/principals/" + acct("root"), "", 409, "last_admin", nil},
		{"escalate to admin", acct("kw"), "PUT", Prefix + "/admin/principals/" + acct("kw"), "", 403, "forbidden", nil},
		// The account check comes after the rights check: who may not assign
		// the role does not learn which accounts exist.
		{"no account", acct("root"), "PUT", Prefix + "/lesen/principals/" + acct("nobody"), "", 400, "invalid", map[string]string{"principal": "unknown_account"}},
		{"no account, well-formed", acct("root"), "PUT", Prefix + "/lesen/principals/p1", "", 400, "invalid", map[string]string{"principal": "unknown_account"}},
		{"no account, escalate to admin", acct("kw"), "PUT", Prefix + "/admin/principals/" + acct("nobody"), "", 403, "forbidden", nil},
		{"no account, foreign right", acct("kw"), "PUT", Prefix + "/imker/principals/" + acct("nobody"), "", 403, "forbidden", nil},
		{"grant foreign right", acct("kw"), "PUT", Prefix + "/lesen/rights", `{"rights":["imkerei.staende.lesen"]}`, 403, "forbidden", nil},
		{"unknown field", acct("root"), "POST", Prefix, `{"id":"neu","name":"x","builtin":true}`, 400, "invalid_body", nil},
		{"two objects", acct("root"), "PATCH", Prefix + "/lesen", `{"name":"x"}{}`, 400, "invalid_body", nil},
		{"too large", acct("root"), "PATCH", Prefix + "/lesen", `{"name":"` + strings.Repeat("x", maxBody) + `"}`, 413, "too_large", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a.wantError(a.do(tt.principal, tt.method, tt.path, tt.body), tt.status, tt.code, tt.fields)
		})
	}
	t.Run("no account, without roles.write", func(t *testing.T) {
		a.wantMissing(a.do(acct("reader"), "PUT", Prefix+"/leer/principals/"+acct("nobody"), ""), access.RolesWrite)
	})
	t.Run("content type", func(t *testing.T) {
		req := httptest.NewRequest("POST", Prefix, strings.NewReader(`{"id":"neu","name":"x"}`))
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("X-Test-Principal", acct("root"))
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		a.wantError(rec, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
	})
	if n := len(a.entries()); n != before {
		t.Fatalf("failed requests wrote %d audit entries", n-before)
	}
	if ps := a.principals("lesen"); len(ps) != 0 {
		t.Fatalf("failed requests assigned lesen to %v", ps)
	}
}

// Issue #40: an assignment without an account (left from an older
// database) does not count as an administrator.
func TestAPILastAdminCountsAccounts(t *testing.T) {
	a := newAPI(t)
	orphan := acct("ghost")
	a.orphan(orphan, AdminRole)
	before := len(a.entries())
	a.wantError(a.do(acct("root"), "DELETE", Prefix+"/admin/principals/"+acct("root"), ""), 409, "last_admin", nil)
	if n := len(a.entries()); n != before {
		t.Fatalf("refused request wrote %d audit entries", n-before)
	}
	// The orphan can go while root keeps admin.
	if rec := a.do(acct("root"), "DELETE", Prefix+"/admin/principals/"+orphan, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE orphan = %d %s", rec.Code, rec.Body)
	}
	if ps := a.principals(AdminRole); !reflect.DeepEqual(ps, []string{acct("root")}) {
		t.Fatalf("admins = %v", ps)
	}
	// With a second account holding admin, root may give it up.
	if rec := a.do(acct("root"), "PUT", Prefix+"/admin/principals/"+acct("root2"), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT root2 = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(acct("root"), "DELETE", Prefix+"/admin/principals/"+acct("root"), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE root = %d %s", rec.Code, rec.Body)
	}
}

// allowAll lets every request through as "root".
type allowAll struct{}

func (allowAll) Authorize(*http.Request, access.Right) (access.Principal, error) {
	return access.Principal{ID: acct("root"), Fresh: true}, nil
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Not parallel: it replaces the default logger.
func TestAPILogsNoPrincipalIDs(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	f := newFixture(t)
	f.setup()
	viaRoles, err := NewHandler(f.svc, NewAuthorizer(fakeIdentifier{}, f.svc))
	if err != nil {
		t.Fatal(err)
	}
	direct, err := NewHandler(f.svc, allowAll{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	// The authorizer fails on the closed store: 500, not a grant.
	if rec := serve(viaRoles, "secret-actor", "GET", Prefix, ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("authorize on closed store = %d, want 500", rec.Code)
	}
	for _, rt := range []struct{ method, path string }{
		{"PUT", Prefix + "/lesen/principals/secret-person"},
		{"DELETE", Prefix + "/lesen/principals/secret-person"},
		{"GET", Prefix + "?principal=secret-person"},
	} {
		if rec := serve(direct, "", rt.method, rt.path, ""); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s %s on closed store = %d, want 500", rt.method, rt.path, rec.Code)
		}
	}
	out := logs.String()
	if !strings.Contains(out, "roles api") {
		t.Fatalf("expected error logs, got %q", out)
	}
	for _, id := range []string{"secret-person", "secret-actor"} {
		if strings.Contains(out, id) {
			t.Fatalf("log contains principal ID %q:\n%s", id, out)
		}
	}
}

func TestAPIAssignDisabledAccount(t *testing.T) {
	a := newAPI(t)
	if _, err := a.st.DB().ExecContext(a.ctx,
		`UPDATE accounts SET disabled_at = '2026-10-22T09:00:00Z', disabled_reason = 'member_left' WHERE id = ?`, acct("p2")); err != nil {
		t.Fatal(err)
	}
	before := len(a.entries())
	a.wantError(a.do(acct("root"), "PUT", Prefix+"/lesen/principals/"+acct("p2"), ""), 400, "invalid", map[string]string{"principal": "account_disabled"})
	if n := len(a.entries()); n != before {
		t.Fatalf("audit entries = %d, want %d", n, before)
	}
}

func TestAPIAssignLeavingMember(t *testing.T) {
	a := newAPI(t)
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
		 VALUES ('m2', 'P', 'Zwei', '2020-01-01', '2099-12-31', '2026-10-22T09:00:00Z', '2026-10-22T09:00:00Z')`,
		`UPDATE accounts SET member_id = 'm2' WHERE id = '` + acct("p2") + `'`,
	} {
		if _, err := a.st.DB().ExecContext(a.ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	before := len(a.entries())
	a.wantError(a.do(acct("root"), "PUT", Prefix+"/lesen/principals/"+acct("p2"), ""), 400, "invalid", map[string]string{"principal": "member_leaving"})
	if n := len(a.entries()); n != before {
		t.Fatalf("audit entries = %d, want %d", n, before)
	}
}

func stale(r *http.Request) { r.Header.Set("X-Test-Stale", "1") }

func (a *apiTest) doStale(principal, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return serve(a.h, principal, method, path, body, stale)
}

// Every write needs a fresh confirmation, checked before the path and the
// body are read; a refused request changes nothing and logs nothing.
func TestAPIWriteNeedsFreshSession(t *testing.T) {
	a := newAPI(t)
	a.must(a.svc.AssignAs(a.ctx, root, acct("p2"), "lesen"))
	before := len(a.entries())
	lesen, err := a.svc.GetRole(a.ctx, "lesen")
	if err != nil {
		t.Fatal(err)
	}
	writes := []struct{ name, method, path, body string }{
		{"assign", "PUT", Prefix + "/lesen/principals/" + acct("p1"), ""},
		{"unassign", "DELETE", Prefix + "/lesen/principals/" + acct("p2"), ""},
		{"create", "POST", Prefix, `{"id":"neu","name":"Neu","rights":["core.members.read"]}`},
		{"rename", "PATCH", Prefix + "/lesen", `{"name":"Leser"}`},
		{"set rights", "PUT", Prefix + "/lesen/rights", `{"rights":["core.members.write"]}`},
		{"delete", "DELETE", Prefix + "/lesen", ""},
	}
	for _, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			for _, p := range []string{acct("root"), acct("kw")} {
				rec := a.doStale(p, w.method, w.path, w.body)
				a.wantError(rec, http.StatusForbidden, "reauth_required", nil)
				if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
					t.Errorf("Cache-Control = %q", cc)
				}
			}
			// Without the right it stays forbidden, without a login 401.
			a.wantMissing(a.doStale(acct("reader"), w.method, w.path, w.body), access.RolesWrite)
			a.wantMissing(a.doStale("nobody", w.method, w.path, w.body), access.RolesWrite)
			a.wantError(a.doStale("", w.method, w.path, w.body), http.StatusUnauthorized, "unauthenticated", nil)
		})
	}
	if n := len(a.entries()); n != before {
		t.Fatalf("refused requests wrote %d audit entries", n-before)
	}
	if got, err := a.svc.GetRole(a.ctx, "lesen"); err != nil || !reflect.DeepEqual(got, lesen) {
		t.Fatalf("lesen = %+v (%v), want unchanged %+v", got, err, lesen)
	}
	if ps := a.principals("lesen"); !reflect.DeepEqual(ps, []string{acct("p2")}) {
		t.Fatalf("lesen principals = %v, want only p2", ps)
	}
	if _, err := a.svc.GetRole(a.ctx, "neu"); err == nil {
		t.Fatal("role neu created by a stale session")
	}
	// The same session, fresh again, may write.
	if rec := a.do(acct("root"), "PUT", Prefix+"/lesen/principals/"+acct("p1"), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("fresh assign = %d %s", rec.Code, rec.Body)
	}
}

// The confirmation is checked before Content-Type, body and path.
func TestAPIReauthBeforeParsing(t *testing.T) {
	a := newAPI(t)
	before := len(a.entries())
	tests := []struct {
		name, method, path, body, contentType string
	}{
		{"wrong content type", "POST", Prefix, `{"id":"neu","name":"x"}`, "text/plain"},
		{"no content type", "PATCH", Prefix + "/lesen", `{"name":"x"}`, ""},
		{"invalid body", "POST", Prefix, `{"id":`, "application/json"},
		{"unknown field", "PATCH", Prefix + "/lesen", `{"name":"x","builtin":true}`, "application/json"},
		{"too large", "PATCH", Prefix + "/lesen", `{"name":"` + strings.Repeat("x", maxBody) + `"}`, "application/json"},
		{"invalid principal", "PUT", Prefix + "/lesen/principals/a%20b", "", ""},
		{"unknown role", "DELETE", Prefix + "/missing", "", ""},
		{"admin", "PUT", Prefix + "/admin/rights", `{"rights":[]}`, "application/json"},
		{"last admin", "DELETE", Prefix + "/admin/principals/" + acct("root"), "", ""},
		{"unknown route", "POST", Prefix + "/lesen/principals", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body io.Reader
			if tt.body != "" {
				body = strings.NewReader(tt.body)
			}
			req := httptest.NewRequest(tt.method, tt.path, body)
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}
			req.Header.Set("X-Test-Principal", acct("root"))
			stale(req)
			rec := httptest.NewRecorder()
			a.h.ServeHTTP(rec, req)
			a.wantError(rec, http.StatusForbidden, "reauth_required", nil)
		})
	}
	if n := len(a.entries()); n != before {
		t.Fatalf("refused requests wrote %d audit entries", n-before)
	}
}

func TestAPIReadNeedsNoFreshSession(t *testing.T) {
	a := newAPI(t)
	for _, rt := range apiRoutes {
		if rt.method != "GET" {
			continue
		}
		for _, p := range []string{acct("reader"), acct("root")} {
			if rec := a.doStale(p, rt.method, rt.path, ""); rec.Code != http.StatusOK {
				t.Errorf("stale GET %s as %s = %d %s", rt.path, p, rec.Code, rec.Body)
			}
		}
		if rec := a.doStale(acct("reader"), "HEAD", rt.path, ""); rec.Code == http.StatusForbidden {
			t.Errorf("stale HEAD %s = 403", rt.path)
		}
	}
}

// zeroFresh authorizes every request as "root" but leaves Fresh unset.
type zeroFresh struct{}

func (zeroFresh) Authorize(*http.Request, access.Right) (access.Principal, error) {
	return access.Principal{ID: acct("root")}, nil
}

// A principal whose Fresh was never set may read but not write.
func TestAPIZeroPrincipalFailsClosed(t *testing.T) {
	f := newFixture(t)
	f.setup()
	before := len(f.entries())
	h, err := NewHandler(f.svc, zeroFresh{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rt := range apiRoutes {
		rec := serve(h, "", rt.method, rt.path, rt.body)
		if rt.method == "GET" {
			if rec.Code != http.StatusOK {
				t.Errorf("GET %s = %d", rt.path, rec.Code)
			}
			continue
		}
		if rec.Code != http.StatusForbidden || decodeBody[errBody](t, rec).Error != "reauth_required" {
			t.Errorf("%s %s = %d %s, want 403 reauth_required", rt.method, rt.path, rec.Code, rec.Body)
		}
	}
	if n := len(f.entries()); n != before {
		t.Fatalf("refused requests wrote %d audit entries", n-before)
	}
}

// GET …/rights keeps rights for vos and stand and adds groups in catalog
// order, with the module name and the right names from the manifest; a
// right without a name has none in the answer.
func TestAPIRightGroups(t *testing.T) {
	a := newAPI(t)
	m := *imkerei(t)
	m.Provides.RightNames = maps.Clone(m.Provides.RightNames)
	delete(m.Provides.RightNames, "imkerei.nachweise.drucken")
	cat, err := NewCatalog(&m)
	if err != nil {
		t.Fatal(err)
	}
	a.must(a.svc.SetCatalog(cat))

	rec := a.do(acct("reader"), "GET", Prefix+"/rights", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET rights = %d %s", rec.Code, rec.Body)
	}
	var got struct {
		Rights []string          `json:"rights"`
		Groups []json.RawMessage `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if want := rightStrings(cat.Rights()); !reflect.DeepEqual(got.Rights, want) {
		t.Fatalf("rights = %v, want %v", got.Rights, want)
	}
	var core strings.Builder
	core.WriteString(`{"module":"core","rights":[`)
	for i, r := range access.CoreRights() {
		if i > 0 {
			core.WriteString(",")
		}
		reqs, _ := json.Marshal(rightStrings(access.Requires(r)))
		core.WriteString(`{"id":"` + string(r) + `","requires":` + string(reqs) + `}`)
	}
	core.WriteString(`]}`)
	want := []string{
		core.String(),
		`{"module":"imkerei","name":{"de":"Imkerei","en":"Beekeeping"},"rights":[` +
			`{"id":"imkerei.staende.lesen","name":{"de":"Stände und Völker ansehen","en":"View apiaries and hives"},"requires":[]},` +
			`{"id":"imkerei.staende.schreiben","name":{"de":"Stände, Völker und Durchsichten pflegen","en":"Manage apiaries, hives and inspections"},"requires":["imkerei.staende.lesen"]},` +
			`{"id":"imkerei.nachweise.drucken","requires":["imkerei.staende.lesen"]},` +
			`{"id":"imkerei.helfen","name":{"de":"An freigegebenen Ständen mitarbeiten","en":"Help at shared apiaries"},"requires":[]},` +
			`{"id":"imkerei.verkauf","name":{"de":"Honig verkaufen und Kunden pflegen","en":"Sell honey and manage customers"},"requires":[]}]}`,
	}
	if len(got.Groups) != len(want) {
		t.Fatalf("groups = %s", rec.Body)
	}
	if !strings.Contains(want[0], `{"id":"core.members.write","requires":["core.members.read"]}`) ||
		!strings.Contains(want[0], `{"id":"core.groups.read","requires":["core.members.read"]},{"id":"core.groups.write","requires":["core.groups.read"]}`) {
		t.Fatalf("core group = %s", want[0])
	}
	for i, g := range got.Groups {
		if string(g) != want[i] {
			t.Errorf("group %d = %s\nwant %s", i, g, want[i])
		}
	}
	// The catalog of the service keeps its names.
	if n := a.svc.Catalog().Groups()[1].Rights[0].Name["de"]; n != "Stände und Völker ansehen" {
		t.Fatalf("name in catalog = %q", n)
	}
	// Without core.roles.read nothing.
	if rec := a.do(acct("p1"), "GET", Prefix+"/rights", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("GET rights without right = %d", rec.Code)
	}
}

// GET /roles?holders=1 lists the direct, group and scoped holders of every
// role at once; a locked account holds none through groups (direct ones
// are withdrawn before locking); together with principal= it is refused (W1d, AC 11).
func TestAPIRoleHolders(t *testing.T) {
	a := newScopeAPI(t)
	a.add("a", person{start: "2020-01-01", manual: true, direct: "lesen"})
	a.add("d", person{start: "2020-01-01", manual: true, disabled: true})

	type holder struct {
		Principal string   `json:"principal"`
		Role      string   `json:"role"`
		Origins   []string `json:"origins"`
	}
	type scoped struct {
		Principal  string `json:"principal"`
		Role       string `json:"role"`
		Department string `json:"department"`
	}
	type body struct {
		Roles   []struct{ ID string } `json:"roles"`
		Holders []holder              `json:"holders"`
		Scoped  []scoped              `json:"scoped"`
	}
	rec := a.do(acct("reader"), "GET", Prefix+"?holders=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ?holders=1 = %d %s", rec.Code, rec.Body)
	}
	got := decodeBody[body](t, rec)
	if len(got.Roles) == 0 {
		t.Fatalf("no roles: %s", rec.Body)
	}
	of := func(principal string) []holder {
		out := []holder{}
		for _, h := range got.Holders {
			if h.Principal == principal {
				out = append(out, h)
			}
		}
		return out
	}
	tests := []struct {
		name, principal string
		want            []holder
	}{
		{"direct and through groups", acct("a"), []holder{
			{acct("a"), "lesen", []string{OriginDirect, OriginGroupPrefix + manGroup}},
			{acct("a"), "trainer", []string{OriginGroupPrefix + ruleGroup}},
		}},
		{"locked: none through groups", acct("d"), []holder{}},
		{"admin", acct("root"), []holder{{acct("root"), AdminRole, []string{OriginDirect}}}},
		{"only scoped", acct("x"), []holder{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if h := of(tt.principal); !reflect.DeepEqual(h, tt.want) {
				t.Fatalf("holders of %s = %+v, want %+v", tt.name, h, tt.want)
			}
		})
	}
	if want := []scoped{{acct("x"), "leitung", depFB}}; !reflect.DeepEqual(got.Scoped, want) {
		t.Fatalf("scoped = %+v, want %+v", got.Scoped, want)
	}

	a.wantMissing(a.do(acct("p1"), "GET", Prefix+"?holders=1", ""), access.RolesRead)
	a.wantError(a.do(acct("reader"), "GET", Prefix+"?holders=1&principal="+acct("a"), ""), http.StatusBadRequest, "invalid", nil)
	a.wantError(a.do(acct("reader"), "GET", Prefix+"?holders=yes", ""), http.StatusBadRequest, "invalid", nil)
	// Without holders=1 the list stays as it was.
	if rec := a.do(acct("reader"), "GET", Prefix, ""); strings.Contains(rec.Body.String(), "holders") || strings.Contains(rec.Body.String(), "scoped\"") {
		t.Fatalf("plain list changed: %s", rec.Body)
	}
}
