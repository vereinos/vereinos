package groups

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/departments"
)

// grants is an Authorizer that holds a fixed set of rights; nil means not
// signed in.
type grants struct {
	rights map[access.Right]bool
}

func (g *grants) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	if g.rights == nil {
		return access.Principal{}, access.ErrUnauthenticated
	}
	if !g.rights[right] {
		return access.Principal{}, access.Forbidden(right)
	}
	return access.Principal{ID: "acc-1"}, nil
}

func (g *grants) set(rights ...access.Right) {
	g.rights = map[access.Right]bool{}
	for _, r := range rights {
		g.rights[r] = true
	}
}

type api struct {
	*fixture
	auth *grants
	h    http.Handler
}

func newAPI(t *testing.T) *api {
	t.Helper()
	f := newFixture(t)
	g := &grants{}
	g.set(access.MembersRead, access.GroupsRead, access.GroupsWrite)
	h, err := NewHandler(f.svc, g)
	if err != nil {
		t.Fatal(err)
	}
	return &api{fixture: f, auth: g, h: h}
}

type answer struct {
	code int
	body map[string]any
	raw  string
	hdr  http.Header
}

func (a *api) do(method, path, body string) answer {
	a.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	out := answer{code: rec.Code, raw: rec.Body.String(), hdr: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (a *api) want(method, path, body string, code int) answer {
	a.t.Helper()
	got := a.do(method, path, body)
	if got.code != code {
		a.t.Fatalf("%s %s: %d %s, want %d", method, path, got.code, got.raw, code)
	}
	return got
}

func (r answer) str(key string) string { s, _ := r.body[key].(string); return s }

func (r answer) field(key string) string {
	f, _ := r.body["fields"].(map[string]any)
	s, _ := f[key].(string)
	return s
}

// ids returns the ids of the list under key.
func (r answer) ids(key string) []string {
	out := []string{}
	list, _ := r.body[key].([]any)
	for _, v := range list {
		out = append(out, v.(map[string]any)["id"].(string))
	}
	return out
}

func TestNewHandlerNeedsServiceAndAuthorizer(t *testing.T) {
	f := newFixture(t)
	if _, err := NewHandler(nil, &grants{}); err == nil {
		t.Error("no service accepted")
	}
	if _, err := NewHandler(f.svc, nil); err == nil {
		t.Error("no authorizer accepted")
	}
}

// Criterion 7 at the API: every path needs groups.read, every write also
// groups.write, checked before the path or the body is looked at.
func TestAPIRights(t *testing.T) {
	a := newAPI(t)
	g := a.group("Vorstand", KindManual)
	anna := a.member("Anna", "")
	gp := Prefix + "/" + g.ID
	paths := []struct {
		method, path, body string
		write              bool
	}{
		{"GET", Prefix, "", false},
		{"POST", Prefix, `{"name":"X","kind":"manual"}`, true},
		{"PATCH", gp, `{"name":"X"}`, true},
		{"DELETE", gp, "", true},
		{"GET", gp + "/members", "", false},
		{"POST", gp + "/members", `{"member_id":"` + anna + `"}`, true},
		{"DELETE", gp + "/members/" + anna, "", true},
		{"GET", "/api/v1/members/" + anna + "/groups", "", false},
		{"POST", Prefix + "/preview", `{"rule":[]}`, true},
		{"PATCH", Prefix + "/not-a-path/at/all", "{", true},
	}
	a.auth.rights = nil
	for _, p := range paths {
		a.want(p.method, p.path, p.body, http.StatusUnauthorized)
	}
	a.auth.set(access.MembersRead, access.GroupsWrite)
	for _, p := range paths {
		if r := a.want(p.method, p.path, p.body, http.StatusForbidden); !strings.Contains(r.raw, string(access.GroupsRead)) {
			t.Errorf("%s %s without groups.read: %s", p.method, p.path, r.raw)
		}
	}
	a.auth.set(access.MembersRead, access.GroupsRead)
	for _, p := range paths {
		r := a.do(p.method, p.path, p.body)
		if p.write && (r.code != http.StatusForbidden || !strings.Contains(r.raw, string(access.GroupsWrite))) {
			t.Errorf("%s %s without groups.write: %d %s", p.method, p.path, r.code, r.raw)
		}
		if !p.write && r.code != http.StatusOK {
			t.Errorf("%s %s with groups.read: %d %s", p.method, p.path, r.code, r.raw)
		}
		if r.hdr.Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: Cache-Control %q", p.method, p.path, r.hdr.Get("Cache-Control"))
		}
	}
	if n := len(a.groupRecords()); n != 1 {
		t.Fatalf("audit entries = %d, want only the create", n)
	}
}

// Criteria 2 and 6 through the API: a manual group with its members, the
// conflicts and the rule group that refuses entries.
func TestAPIManualGroup(t *testing.T) {
	a := newAPI(t)
	anna, bert := a.member("Anna", ""), a.member("Bert", "")
	created := a.want("POST", Prefix, `{"name":"Übungsleiter","kind":"manual"}`, http.StatusCreated)
	id := created.str("id")
	if created.str("key") != "uebungsleiter" || created.str("kind") != "manual" || created.body["rule"] != nil || created.body["count"] != float64(0) {
		t.Fatalf("created %s", created.raw)
	}
	gp := Prefix + "/" + id
	a.want("POST", gp+"/members", `{"member_id":"`+bert+`"}`, http.StatusNoContent)
	a.want("POST", gp+"/members", `{"member_id":"`+anna+`"}`, http.StatusNoContent)
	ms := a.want("GET", gp+"/members", "", http.StatusOK)
	list, _ := ms.body["members"].([]any)
	if len(list) != 2 || ms.str("on") != today {
		t.Fatalf("members %s", ms.raw)
	}
	first := list[0].(map[string]any)
	if first["id"] != anna || first["given_name"] != "Anna" || first["family_name"] != "Mustermann" || first["source"] != "manual" {
		t.Fatalf("first member %v", first)
	}
	if got := a.want("GET", "/api/v1/members/"+anna+"/groups", "", http.StatusOK).ids("groups"); len(got) != 1 || got[0] != id {
		t.Fatalf("groups of anna %v", got)
	}
	l := a.want("GET", Prefix, "", http.StatusOK)
	if groups, _ := l.body["groups"].([]any); len(groups) != 1 || groups[0].(map[string]any)["count"] != float64(2) {
		t.Fatalf("list %s", l.raw)
	}
	a.want("DELETE", gp+"/members/"+anna, "", http.StatusNoContent)
	a.want("DELETE", gp+"/members/"+anna, "", http.StatusNotFound)
	if got := a.want("GET", gp+"/members", "", http.StatusOK).ids("members"); len(got) != 1 || got[0] != bert {
		t.Fatalf("after removing %v", got)
	}

	// Conflicts: the name without case, the key.
	if r := a.want("POST", Prefix, `{"name":"übungsLEITER","kind":"manual"}`, http.StatusConflict); r.str("error") != "exists" || r.field("name") != "exists" {
		t.Fatalf("same name %s", r.raw)
	}
	if r := a.want("POST", Prefix, `{"name":"Trainer","key":"uebungsleiter","kind":"manual"}`, http.StatusConflict); r.field("key") != "exists" {
		t.Fatalf("same key %s", r.raw)
	}
	other := a.want("POST", Prefix, `{"name":"Trainer","kind":"manual"}`, http.StatusCreated).str("id")
	if r := a.want("PATCH", Prefix+"/"+other, `{"name":"ÜBUNGSLEITER"}`, http.StatusConflict); r.field("name") != "exists" {
		t.Fatalf("rename to a taken name %s", r.raw)
	}

	// A rule group has no entries.
	foot := a.dept("Fußball", "")
	rule := a.want("POST", Prefix, `{"name":"Alle Fußball","kind":"rule","rule":[{"department_id":"`+foot+`","subtree":true}]}`, http.StatusCreated)
	rp := Prefix + "/" + rule.str("id")
	if r, _ := rule.body["rule"].([]any); len(r) != 1 || r[0].(map[string]any)["fee_type_id"] != nil || r[0].(map[string]any)["subtree"] != true {
		t.Fatalf("rule %s", rule.raw)
	}
	if r := a.want("POST", rp+"/members", `{"member_id":"`+anna+`"}`, http.StatusConflict); r.str("error") != "rule_group" {
		t.Fatalf("add to rule group %s", r.raw)
	}
	if r := a.want("DELETE", rp+"/members/"+anna, "", http.StatusConflict); r.str("error") != "rule_group" {
		t.Fatalf("remove from rule group %s", r.raw)
	}
	if r := a.want("PATCH", rp, `{"kind":"manual"}`, http.StatusBadRequest); r.field("kind") != CodeFixed {
		t.Fatalf("kind change %s", r.raw)
	}

	// Department and group: the rule keeps the department; deleting the
	// groups removes rule and entries.
	if _, err := a.depts.CreateFeeType(a.ctx, testActor, foot, departments.NewFeeType{Name: "Jugend"}); err != nil {
		t.Fatal(err)
	}
	a.want("DELETE", rp, "", http.StatusNoContent)
	a.want("DELETE", gp, "", http.StatusNoContent)
	a.want("DELETE", gp, "", http.StatusNotFound)
	a.want("GET", gp+"/members", "", http.StatusNotFound)
	var rows int
	if err := a.st.DB().QueryRow(`SELECT (SELECT count(*) FROM group_rules) + (SELECT count(*) FROM group_members)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows = %d, %v", rows, err)
	}
}

func TestAPIErrors(t *testing.T) {
	a := newAPI(t)
	foot := a.dept("Fußball", "")
	g := a.group("Vorstand", KindManual)
	gp := Prefix + "/" + g.ID
	anna := a.member("Anna", "")
	for _, c := range []struct {
		name, method, path, body string
		code                     int
		errCode, field, fieldVal string
	}{
		{"unknown kind", "POST", Prefix, `{"name":"X","kind":"auto"}`, 400, "invalid", "kind", "invalid"},
		{"rule without lines", "POST", Prefix, `{"name":"X","kind":"rule","rule":[]}`, 400, "invalid", "rule", "required"},
		{"fee type with subtree", "POST", Prefix, `{"name":"X","kind":"rule","rule":[{"department_id":"` + foot + `","subtree":true,"fee_type_id":"` + departments.NewID() + `"}]}`, 400, "invalid", "rule.0.subtree", "invalid"},
		{"unknown department", "POST", Prefix, `{"name":"X","kind":"rule","rule":[{"department_id":"` + departments.NewID() + `"}]}`, 400, "invalid", "rule.0.department_id", "unknown"},
		{"unknown field", "POST", Prefix, `{"name":"X","kind":"manual","colour":"red"}`, 400, "invalid_body", "", ""},
		{"unknown field in a line", "POST", Prefix, `{"name":"X","kind":"rule","rule":[{"department_id":"` + foot + `","age":12}]}`, 400, "invalid_body", "", ""},
		{"two objects", "POST", Prefix, `{"name":"X","kind":"manual"}{}`, 400, "invalid_body", "", ""},
		{"rule for a manual group", "PATCH", gp, `{"rule":[{"department_id":"` + foot + `"}]}`, 400, "invalid", "rule", "invalid"},
		{"unknown group", "PATCH", Prefix + "/" + departments.NewID(), `{"name":"X"}`, 404, "not_found", "", ""},
		{"malformed group", "DELETE", Prefix + "/x", "", 404, "not_found", "", ""},
		{"unknown member", "POST", gp + "/members", `{"member_id":"` + departments.NewID() + `"}`, 400, "invalid", "member_id", "unknown"},
		{"members of an unknown group", "GET", Prefix + "/" + departments.NewID() + "/members", "", 404, "not_found", "", ""},
		{"bad day", "GET", gp + "/members?on=2026-02-30", "", 400, "invalid", "on", "invalid_date"},
		{"bad day of a member", "GET", "/api/v1/members/" + anna + "/groups?on=heute", "", 400, "invalid", "on", "invalid_date"},
		{"groups of an unknown member", "GET", "/api/v1/members/" + departments.NewID() + "/groups", "", 404, "not_found", "", ""},
		{"too large", "POST", Prefix, `{"name":"` + strings.Repeat("x", maxBody) + `","kind":"manual"}`, 413, "too_large", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := a.want(c.method, c.path, c.body, c.code)
			if r.str("error") != c.errCode || (c.field != "" && r.field(c.field) != c.fieldVal) {
				t.Fatalf("answer %s", r.raw)
			}
		})
	}
	req := httptest.NewRequest("POST", Prefix, strings.NewReader(`{"name":"X","kind":"manual"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("form post = %d", rec.Code)
	}
	if n := len(a.groupRecords()); n != 1 {
		t.Fatalf("audit entries = %d", n)
	}
}

// tripwire is a request body that fails the test when it is read.
type tripwire struct{ t *testing.T }

func (w tripwire) Read([]byte) (int, error) {
	w.t.Error("body read")
	return 0, io.EOF
}

// The preview through the API: refused without groups.write before the
// body is read, the codes of Create for an invalid rule, the count of
// MembersOf for a valid one, and no write and no audit entry.
func TestAPIPreview(t *testing.T) {
	a := newAPI(t)
	foot := a.dept("Fußball", "")
	youth := a.dept("Jugend", foot)
	fee := a.fee(foot, "Kinder")
	anna, bert := a.member("Anna", ""), a.member("Bert", "")
	a.join(anna, foot, fee, "2025-01-01", "")
	a.join(bert, youth, "", "2025-01-01", "")

	a.auth.set(access.MembersRead, access.GroupsRead)
	req := httptest.NewRequest("POST", Prefix+"/preview", tripwire{t})
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(access.GroupsWrite)) {
		t.Fatalf("without groups.write: %d %s", rec.Code, rec.Body.String())
	}
	a.auth.set(access.MembersRead, access.GroupsRead, access.GroupsWrite)

	line := func(dept string, subtree bool, fee string) string {
		f := "null"
		if fee != "" {
			f = `"` + fee + `"`
		}
		return fmt.Sprintf(`{"department_id":%q,"subtree":%t,"fee_type_id":%s}`, dept, subtree, f)
	}
	for _, c := range []struct {
		name, rule string
		want       float64
	}{
		{"department", line(foot, false, ""), 1},
		{"with subtree", line(foot, true, ""), 2},
		{"fee type or sub-department", line(foot, false, fee) + "," + line(youth, false, ""), 2},
	} {
		r := a.want("POST", Prefix+"/preview", `{"rule":[`+c.rule+`]}`, http.StatusOK)
		if r.body["count"] != c.want || len(r.body) != 1 {
			t.Errorf("%s: %s", c.name, r.raw)
		}
	}
	for _, c := range []struct{ name, body, field, code string }{
		{"no rule", `{}`, "rule", "required"},
		{"fee type with subtree", `{"rule":[` + line(foot, true, fee) + `]}`, "rule.0.subtree", "invalid"},
		{"unknown department", `{"rule":[` + line(departments.NewID(), false, "") + `]}`, "rule.0.department_id", "unknown"},
		{"line twice", `{"rule":[` + line(foot, false, "") + "," + line(foot, false, "") + `]}`, "rule.1", "duplicate"},
	} {
		if r := a.want("POST", Prefix+"/preview", c.body, http.StatusBadRequest); r.str("error") != "invalid" || r.field(c.field) != c.code {
			t.Errorf("%s: %s", c.name, r.raw)
		}
	}
	if r := a.want("POST", Prefix+"/preview", `{"rule":[],"name":"X"}`, http.StatusBadRequest); r.str("error") != "invalid_body" {
		t.Errorf("unknown field: %s", r.raw)
	}
	if len(a.groupRecords()) != 0 {
		t.Fatal("the preview was recorded")
	}
	if gs, err := a.svc.List(a.ctx); err != nil || len(gs) != 0 {
		t.Fatalf("groups after the preview = %v, %v", gs, err)
	}
}

// Criterion 4 through the API: the members of a rule group follow the
// memberships and the tree.
func TestAPIRuleFollowsStructure(t *testing.T) {
	a := newAPI(t)
	foot, tennis := a.dept("Fußball", ""), a.dept("Tennis", "")
	youth := a.fee(foot, "Jugend")
	id := a.want("POST", Prefix, `{"name":"Fußball","kind":"rule","rule":[{"department_id":"`+foot+`","subtree":true},{"department_id":"`+tennis+`","fee_type_id":null}]}`, http.StatusCreated).str("id")
	members := func(query string) []string {
		return a.want("GET", Prefix+"/"+id+"/members"+query, "", http.StatusOK).ids("members")
	}
	anna := a.member("Anna", "")
	if got := members(""); len(got) != 0 {
		t.Fatalf("before %v", got)
	}
	a.join(anna, foot, youth, "2025-01-01", "")
	if got := members(""); len(got) != 1 || got[0] != anna {
		t.Fatalf("after joining %v", got)
	}
	if got := members("?on=2024-12-31"); len(got) != 0 {
		t.Fatalf("before the start %v", got)
	}
	r := a.want("GET", Prefix+"/"+id+"/members", "", http.StatusOK)
	if list, _ := r.body["members"].([]any); list[0].(map[string]any)["source"] != "rule" {
		t.Fatalf("source %s", r.raw)
	}
	// Narrowing the rule to the fee type, then a fee change.
	a.want("PATCH", Prefix+"/"+id, `{"rule":[{"department_id":"`+foot+`","fee_type_id":"`+youth+`"}]}`, http.StatusOK)
	if got := members(""); len(got) != 1 {
		t.Fatalf("with fee type %v", got)
	}
}

// Criterion 9, log part: no log line of the package holds a name of a
// group or a member, also when a request fails.
func TestLogsHoldNoNames(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	a := newAPI(t)
	anna := a.member("Annabell", "")
	id := a.want("POST", Prefix, `{"name":"Herzsportgruppe","kind":"manual"}`, http.StatusCreated).str("id")
	a.want("POST", Prefix+"/"+id+"/members", `{"member_id":"`+anna+`"}`, http.StatusNoContent)
	a.want("GET", Prefix+"/"+id+"/members", "", http.StatusOK)
	a.want("POST", Prefix, `{"name":"herzsportgruppe","kind":"manual"}`, http.StatusConflict)
	if err := a.st.Close(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct{ method, path, body string }{
		{"GET", Prefix, ""},
		{"POST", Prefix, `{"name":"Rehasportgruppe","kind":"manual"}`},
		{"PATCH", Prefix + "/" + id, `{"name":"Koronarsportgruppe"}`},
		{"GET", Prefix + "/" + id + "/members", ""},
		{"POST", Prefix + "/" + id + "/members", `{"member_id":"` + anna + `"}`},
		{"GET", "/api/v1/members/" + anna + "/groups", ""},
	} {
		a.want(p.method, p.path, p.body, http.StatusInternalServerError)
	}
	logged := buf.String()
	if !strings.Contains(logged, "groups api: request failed") {
		t.Fatalf("no failure logged: %s", logged)
	}
	for _, name := range []string{"Herzsport", "herzsport", "Rehasport", "Koronar", "Annabell", "Mustermann"} {
		if strings.Contains(logged, name) {
			t.Errorf("log holds %q:\n%s", name, logged)
		}
	}
}
