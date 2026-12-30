package clubexport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/xlsx"
)

const (
	rolesPath       = Prefix + "/roles"
	assignmentsPath = Prefix + "/role-assignments"
)

// withRoles gives admin the role admin and creates "vorstand" (members
// read and write) held by other (account without member), reader (Anna
// Abel) and roler (Zoe Zander).
func (e *env) withRoles() (anna, zoe members.Member) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.roles.Assign(ctx, admin, roles.AdminRole); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.roles.CreateRole(ctx, by, "vorstand", "Vorstand", []access.Right{access.MembersWrite, access.MembersRead}); err != nil {
		e.t.Fatal(err)
	}
	zoe = e.add("Zoe", "Zander", "2020-01-01", "")
	anna = e.add("Anna", "Abel", "2020-01-01", "")
	for account, m := range map[string]string{reader: anna.ID, roler: zoe.ID} {
		if _, err := e.st.DB().Exec(`UPDATE accounts SET member_id = ? WHERE id = ?`, m, account); err != nil {
			e.t.Fatal(err)
		}
	}
	for _, p := range []string{roler, other, reader} {
		if err := e.roles.Assign(ctx, p, "vorstand"); err != nil {
			e.t.Fatal(err)
		}
	}
	return anna, zoe
}

func TestKindAccess(t *testing.T) {
	e := newEnv(t, 0)
	e.withRoles()
	rq := "?format=csv&columns=name"
	aq := "?format=csv&columns=role_name"
	cases := []struct {
		name    string
		account string
		fresh   bool
		path    string
		status  int
		code    string
	}{
		{"roles without session", "", true, rolesPath + rq, 401, "unauthenticated"},
		{"roles without right", other, true, rolesPath + rq, 403, "forbidden"},
		{"roles with members only", reader, true, rolesPath + rq, 403, "forbidden"},
		{"roles without fresh session", roler, false, rolesPath + rq, 403, "reauth_required"},
		{"roles", roler, true, rolesPath + rq, 200, ""},
		{"assignments without right", other, true, assignmentsPath + aq, 403, "forbidden"},
		{"assignments with members only", reader, true, assignmentsPath + aq, 403, "forbidden"},
		{"assignments with roles only", roler, true, assignmentsPath + aq, 403, "forbidden"},
		{"assignments without fresh session", admin, false, assignmentsPath + aq, 403, "reauth_required"},
		{"assignments", admin, true, assignmentsPath + aq, 200, ""},
		{"members with roles only", roler, true, membersPath + "?format=csv&columns=id", 403, "forbidden"},
	}
	for _, c := range cases {
		for _, check := range []bool{false, true} {
			path, status := c.path, c.status
			if check {
				path = strings.Replace(path, "?", "/check?", 1)
				if status == 200 {
					status = 204
				}
			}
			t.Run(path+" "+c.name, func(t *testing.T) {
				rec := e.do(c.account, c.fresh, "GET", path, "")
				if rec.Code != status || (c.code != "" && !strings.Contains(rec.Body.String(), `"error":"`+c.code+`"`)) {
					t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, c.code)
				}
				if status != 200 && (strings.Contains(rec.Body.String(), "Vorstand") || strings.Contains(rec.Body.String(), "Abel")) {
					t.Fatalf("data in %s", rec.Body)
				}
			})
		}
	}
	// The wizard opens with either right.
	for account, status := range map[string]int{roler: 200, reader: 200, other: 403, "": 401} {
		if rec := e.do(account, false, "GET", Prefix+"/wizard", ""); rec.Code != status {
			t.Errorf("wizard as %q: %d, want %d", account, rec.Code, status)
		}
	}
}

// fixedRoles are the built-in admin and a role of the club with unsorted
// rights and characters that need care.
var fixedRoles = &fakeRoles{roles: []roles.Role{
	{ID: "admin", Name: "Administration", Builtin: true, Rights: []access.Right{}},
	{ID: "kasse", Name: `=Kasse; "Geld"`, Rights: []access.Right{access.RolesRead, access.MembersRead}},
}}

func TestRolesExport(t *testing.T) {
	s := newFakeRoleService(t, nil, fixedRoles, 0)
	all := []string{"id", "name", "builtin", "rights"}
	rk := kind(KindRoles)

	csv := export(t, s, Request{Kind: rk, Format: FormatCSV, Columns: all, Sep: ';'})
	wantCSV := "\ufeffid;name;builtin;rights\r\n" +
		"admin;Administration;true;\r\n" +
		"kasse;\"'=Kasse; \"\"Geld\"\"\";false;core.members.read core.roles.read\r\n"
	if csv != wantCSV {
		t.Errorf("CSV\n%q\nwant\n%q", csv, wantCSV)
	}

	js := export(t, s, Request{Kind: rk, Format: FormatJSON, Columns: all})
	wantJSON := `{"format":"vereinos.roles-export.v1","exported_at":"2026-11-09T10:00:00Z","columns":["id","name","builtin","rights"],"roles":[` + "\n" +
		`{"id":"admin","name":"Administration","builtin":true,"rights":[]},` + "\n" +
		`{"id":"kasse","name":"=Kasse; \"Geld\"","builtin":false,"rights":["core.members.read","core.roles.read"]}` + "\n" +
		"]}\n"
	if js != wantJSON {
		t.Errorf("JSON\n%s\nwant\n%s", js, wantJSON)
	}

	rows := cells(t, export(t, s, Request{Kind: rk, Format: FormatXLSX, Columns: []string{"name", "rights", "builtin"}}))
	want := [][]string{{"name", "rights", "builtin"}, {"Administration", "", "true"}, {`=Kasse; "Geld"`, "core.members.read core.roles.read", "false"}}
	if fmt.Sprintf("%q", rows) != fmt.Sprintf("%q", want) {
		t.Errorf("XLSX %q\nwant %q", rows, want)
	}
	if unzip(t, exportRaw(t, s, Request{Kind: rk, Format: FormatXLSX, Columns: all}))["xl/workbook.xml"] == nil {
		t.Error("no workbook")
	}
}

func TestRolesExportThroughTheAPI(t *testing.T) {
	e := newEnv(t, 0)
	e.withRoles()
	rec := e.do(roler, true, "GET", rolesPath+"?format=csv&columns=id,builtin,rights", "")
	want := "\ufeffid,builtin,rights\r\nadmin,true,\r\nvorstand,false,core.members.read core.members.write\r\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("%d %q, want %q", rec.Code, rec.Body, want)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="roles-2026-11-09.csv"` {
		t.Fatalf("file name: %s", got)
	}
}

func TestAssignmentsExport(t *testing.T) {
	e := newEnv(t, 1) // one assignment per read: the export reads every page
	anna, zoe := e.withRoles()
	cols := "role_name,given_name,family_name"

	rec := e.do(admin, true, "GET", assignmentsPath+"?format=csv&columns="+cols, "")
	want := "\ufeffrole_name,given_name,family_name\r\n" +
		"Administration,,\r\n" + // admin has no member
		"Vorstand,,\r\n" + // nor has other, so it comes first
		"Vorstand,Anna,Abel\r\n" +
		"Vorstand,Zoe,Zander\r\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("%d %q, want %q", rec.Code, rec.Body, want)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="role-assignments-2026-11-09.csv"` {
		t.Fatalf("file name: %s", got)
	}

	all := e.do(admin, true, "GET", assignmentsPath+"?format=json&columns=role_id,member_id,account_id", "")
	for _, id := range []string{anna.ID, zoe.ID, reader, roler, other, admin} {
		if !strings.Contains(all.Body.String(), `"`+id+`"`) {
			t.Fatalf("%s missing in %s", id, all.Body)
		}
	}
	if !strings.Contains(all.Body.String(), `{"role_id":"vorstand","member_id":"","account_id":"`+other+`"}`) {
		t.Fatalf("account without member: %s", all.Body)
	}

	// IDs not chosen appear in no format.
	for _, f := range kind(KindRoleAssignments).Formats {
		rec := e.do(admin, true, "GET", assignmentsPath+"?format="+string(f)+"&columns="+cols, "")
		body := rec.Body.String()
		if f == FormatXLSX {
			body = string(unzip(t, rec.Body.Bytes())[xlsx.SheetPart])
			if got := cells(t, body); len(got) != 5 || got[3][1] != "Anna" {
				t.Fatalf("XLSX rows = %q", got)
			}
		}
		for _, id := range []string{anna.ID, zoe.ID, reader, roler, other, admin, "member_id", "account_id"} {
			if strings.Contains(body, id) {
				t.Errorf("%s: %q in %s", f, id, body)
			}
		}
	}
}

func TestKindParameters(t *testing.T) {
	e := newEnv(t, 0)
	cases := []struct{ path, query, field, code string }{
		{rolesPath, "format=vcard&columns=name", "format", CodeUnknown},
		{rolesPath, "format=csv&columns=name&status=", "status", CodeUnknown},
		{rolesPath, "format=csv&columns=name&status=active", "status", CodeUnknown},
		{rolesPath, "format=csv&columns=given_name", "columns", CodeUnknown},
		{rolesPath, "format=csv&columns=name,name", "columns", CodeDuplicate},
		{rolesPath, "columns=name", "format", CodeRequired},
		{assignmentsPath, "format=vcard&columns=role_name", "format", CodeUnknown},
		{assignmentsPath, "format=xlsx&columns=role_name&status=all", "status", CodeUnknown},
		{assignmentsPath, "format=xlsx&columns=rights", "columns", CodeUnknown},
		{membersPath, "format=csv&columns=rights", "columns", CodeUnknown},
		{membersPath, "format=xlsx&columns=role_name", "columns", CodeUnknown},
	}
	for _, c := range cases {
		for _, path := range []string{c.path, c.path + "/check"} {
			t.Run(path+"?"+c.query, func(t *testing.T) {
				rec := e.do(admin, true, "GET", path+"?"+c.query, "")
				want := fmt.Sprintf(`"%s":"%s"`, c.field, c.code)
				if rec.Code != 400 || !strings.Contains(rec.Body.String(), want) {
					t.Fatalf("got %d %s, want 400 with %s", rec.Code, rec.Body, want)
				}
			})
		}
	}
	// Valid ones pass.
	for _, path := range []string{rolesPath + "/check?format=xlsx&columns=id,name,builtin,rights", assignmentsPath + "/check?format=json&columns=role_id,role_name,given_name,family_name,member_id,account_id&sep=%3B"} {
		if rec := e.do(admin, true, "GET", path, ""); rec.Code != 204 {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestKindAudit(t *testing.T) {
	e := newEnv(t, 0)
	anna, zoe := e.withRoles()
	e.do(admin, true, "GET", rolesPath+"/check?format=csv&columns=name", "")
	e.do(admin, true, "GET", rolesPath+"?format=xlsx&columns=name,rights", "")
	e.do(admin, true, "GET", assignmentsPath+"?format=json&columns=role_name,given_name,account_id", "")
	e.do(admin, true, "GET", assignmentsPath+"?format=vcard&columns=role_name", "")

	cases := []struct {
		action string
		want   map[string]string
	}{
		{ActionRoles, map[string]string{"format": "xlsx", "columns": "name,rights", "count": "2"}},
		{ActionRoleAssignments, map[string]string{"format": "json", "columns": "role_name,given_name,account_id", "count": "4"}},
	}
	for _, c := range cases {
		recs := e.entries(c.action)
		if len(recs) != 1 {
			t.Fatalf("%s: %d entries, want 1", c.action, len(recs))
		}
		r := recs[0]
		if r.Actor.Type != "user" || r.Actor.ID != admin || r.Target.Type != "" || fmt.Sprint(r.Details) != fmt.Sprint(c.want) {
			t.Fatalf("%s: %+v, want details %v", c.action, r, c.want)
		}
		for _, v := range r.Details {
			for _, secret := range []string{"Anna", "Zander", anna.ID, zoe.ID, reader, roler, other} {
				if strings.Contains(v, secret) {
					t.Fatalf("details hold %q: %v", secret, r.Details)
				}
			}
		}
	}
	if n := len(e.entries(ActionMembers)); n != 0 {
		t.Fatalf("%d member entries", n)
	}
}

// Two downloads of the same data at different times give the same bytes.
func TestXLSXReproducible(t *testing.T) {
	e := newEnv(t, 0)
	e.withRoles()
	for _, path := range []string{
		membersPath + "?format=xlsx&columns=given_name,family_name,status&status=all",
		rolesPath + "?format=xlsx&columns=id,name,builtin,rights",
		assignmentsPath + "?format=xlsx&columns=role_name,given_name,family_name",
	} {
		first := e.do(admin, true, "GET", path, "")
		e.now = e.now.Add(26*time.Hour + 7*time.Second)
		second := e.do(admin, true, "GET", path, "")
		if first.Code != 200 || !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
			t.Fatalf("%s: %d, %d and %d bytes differ", path, first.Code, first.Body.Len(), second.Body.Len())
		}
		unzip(t, first.Body.Bytes())
		h := second.Header()
		if h.Get("Content-Type") != contentTypes[FormatXLSX] || !strings.HasSuffix(h.Get("Content-Disposition"), `-2026-11-10.xlsx"`) ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
			t.Fatalf("headers = %v", h)
		}
		e.now = time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	}
}

// failingRoles fails reading the assignments with an error that names a
// person.
type failingRoles struct{ fakeRoles }

func (f *failingRoles) ListAssignments(context.Context, int, int) ([]roles.Assignment, error) {
	return nil, errors.New("roles: Zoe Zander " + roler)
}

// Not parallel: it replaces the default logger.
func TestKindLogsHoldNoPersonalData(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	e := newEnv(t, 1)
	anna, zoe := e.withRoles()
	for _, f := range []string{"xlsx", "csv", "json"} {
		e.do(admin, true, "GET", assignmentsPath+"?format="+f+"&columns=role_name,given_name,family_name,member_id,account_id", "")
		e.do(admin, true, "GET", rolesPath+"?format="+f+"&columns=id,name,rights", "")
	}
	e.do(admin, true, "GET", assignmentsPath+"?format=csv&columns="+anna.ID, "")
	e.do(admin, false, "PUT", Prefix+"/wizard", `{"kind":"role_assignments","step":1,"columns":["Zander"],"status":"active","format":"csv","sep":","}`)

	s, err := New(Options{Store: e.st, Members: e.counted, Roles: &failingRoles{}, Calendar: e.cal, Audit: e.log, Logger: slog.New(slog.NewTextHandler(e.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(s, e.auth, e.auth)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", assignmentsPath+"?format=xlsx&columns=given_name", nil)
	r.Header.Set("X-Test-Account", admin)
	r.Header.Set("X-Test-Fresh", "1")
	aborted := func() (aborted bool) {
		defer func() { aborted = recover() == http.ErrAbortHandler }()
		h.ServeHTTP(httptest.NewRecorder(), r)
		return false
	}()
	if !aborted {
		t.Fatal("a failed read did not abort the answer")
	}

	all := logs.String() + e.logs.String()
	if !strings.Contains(all, "download incomplete") || !strings.Contains(all, "kind=role_assignments") {
		t.Fatalf("the failure is not logged: %s", all)
	}
	for _, secret := range []string{"Anna", "Abel", "Zoe", "Zander", anna.ID, zoe.ID, reader, roler, other} {
		if strings.Contains(all, secret) {
			t.Fatalf("logs hold %q:\n%s", secret, all)
		}
	}
}

func TestWizardKinds(t *testing.T) {
	e := newEnv(t, 0)
	path := Prefix + "/wizard"
	good := []string{
		`{"kind":"roles","step":1,"columns":["name","rights"],"status":"active","format":"xlsx","sep":","}`,
		`{"kind":"role_assignments","step":2,"columns":["role_name","given_name","family_name"],"status":"active","format":"json","sep":";"}`,
		`{"kind":"members","step":2,"columns":["given_name"],"status":"left","format":"xlsx","sep":";"}`,
	}
	for _, body := range good {
		if rec := e.do(admin, false, "PUT", path, body); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != body {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	bad := []struct{ body, want string }{
		{`{"kind":"roles","step":1,"columns":["given_name"],"status":"active","format":"csv","sep":","}`, `"columns":"unknown"`},
		{`{"kind":"roles","step":1,"columns":[],"status":"active","format":"vcard","sep":","}`, `"format":"unknown"`},
		{`{"kind":"role_assignments","step":1,"columns":["rights"],"status":"active","format":"csv","sep":","}`, `"columns":"unknown"`},
		{`{"kind":"members","step":1,"columns":["role_name"],"status":"active","format":"csv","sep":","}`, `"columns":"unknown"`},
	}
	for _, c := range bad {
		if rec := e.do(admin, false, "PUT", path, c.body); rec.Code != 400 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s, want 400 %s", c.body, rec.Code, rec.Body, c.want)
		}
	}

	// A state saved by part a still reads.
	partA := `{"kind":"members","step":1,"columns":["family_name","given_name"],"status":"active","format":"vcard","sep":";"}`
	if _, err := e.st.DB().Exec(`UPDATE export_wizard SET state = ? WHERE account_id = ?`, partA, admin); err != nil {
		t.Fatal(err)
	}
	if rec := e.do(admin, false, "GET", path, ""); strings.TrimSpace(rec.Body.String()) != partA {
		t.Fatalf("state of part a: %s", rec.Body)
	}
}

// The desk card needs every right of the kind the account saved.
func TestDeskSourceKinds(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	src := e.s.DeskSource(e.auth)
	cases := []struct {
		account string
		kind    string
		columns []string
		card    bool
	}{
		{reader, KindMembers, []string{"id"}, true},
		{reader, KindRoles, []string{"name"}, false},
		{reader, KindRoleAssignments, []string{"role_name"}, false},
		{roler, KindRoles, []string{"name"}, true},
		{roler, KindRoleAssignments, []string{"role_name"}, false},
		{roler, KindMembers, []string{"id"}, false},
		{admin, KindRoleAssignments, []string{"role_name"}, true},
		{other, KindRoles, []string{"name"}, false},
	}
	for _, c := range cases {
		t.Run(c.account+" "+c.kind, func(t *testing.T) {
			if _, err := e.s.SaveWizard(ctx, c.account, WizardState{Kind: c.kind, Step: 1, Columns: c.columns, Status: "active", Format: "csv", Sep: ","}); err != nil {
				t.Fatal(err)
			}
			got, err := src.Items(ctx, deskRequest(c.account))
			if err != nil || (len(got) == 1) != c.card {
				t.Fatalf("items = %+v %v, want card %v", got, err, c.card)
			}
		})
	}
}
