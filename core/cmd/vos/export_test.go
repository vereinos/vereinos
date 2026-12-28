package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/clubexport"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/groups"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// testKinds are the kinds as the core lists them for an administrator.
var testKinds = []exportKind{
	{Key: "members", Path: "members", Columns: []string{"given_name", "family_name", "joined_on", "left_on", "status", "id"},
		Preselected: []string{"given_name", "family_name", "status"}, Formats: []string{"xlsx", "csv", "json", "vcard"}, Status: true, Lang: true},
	{Key: "roles", Path: "roles", Columns: []string{"id", "name", "builtin", "rights"}, Preselected: []string{"name", "rights"},
		Formats: []string{"xlsx", "csv", "json"}},
	{Key: "role_assignments", Path: "role-assignments", Columns: []string{"role_id", "role_name", "given_name", "family_name", "member_id", "account_id"},
		Preselected: []string{"role_name", "given_name", "family_name"}, Formats: []string{"xlsx", "csv", "json"}},
	{Key: "calendar", Path: "calendar", Columns: []string{"start", "end", "all_day", "title", "location", "description", "url", "source"},
		Preselected: []string{"start", "end", "title", "location"}, Formats: []string{"xlsx", "csv", "json", "ics"}, Lang: true},
}

const kindsRoute = "GET /api/v1/club-export/kinds"

// exportCore is a fake core whose downloads answer body and record their
// query.
type exportCore struct {
	*fakeCore
	mu      sync.Mutex
	queries []string
}

func newExportCore(t *testing.T, kinds []exportKind, body string, extra map[string]http.HandlerFunc) *exportCore {
	t.Helper()
	e := &exportCore{}
	routes := map[string]http.HandlerFunc{kindsRoute: reply(http.StatusOK, map[string]any{"kinds": kinds})}
	for _, k := range testKinds {
		routes["GET /api/v1/club-export/"+k.Path] = func(w http.ResponseWriter, r *http.Request) {
			e.mu.Lock()
			e.queries = append(e.queries, r.URL.RawQuery)
			e.mu.Unlock()
			if r.Header.Get("Accept") == "application/json" {
				t.Errorf("a download asked for JSON")
			}
			_, _ = io.WriteString(w, body)
		}
	}
	for k, h := range extra {
		routes[k] = h
	}
	e.fakeCore = newFakeCore(t, routes)
	return e
}

func TestExportRequests(t *testing.T) {
	cases := []struct {
		args  []string
		path  string
		query string
	}{
		{[]string{"export", "members"}, "/members", "columns=given_name%2Cfamily_name%2Cstatus&format=csv"},
		{[]string{"export", "members", "--status", "left", "--sep", "tab", "--columns", "family_name,id"}, "/members", "columns=family_name%2Cid&format=csv&sep=%09&status=left"},
		{[]string{"export", "members", "--lang", "de"}, "/members", "columns=given_name%2Cfamily_name%2Cstatus&format=csv&lang=de"},
		{[]string{"export", "roles", "--format", "json", "--columns", "name"}, "/roles", "columns=name&format=json"},
		{[]string{"export", "role-assignments", "--sep", ";"}, "/role-assignments", "columns=role_name%2Cgiven_name%2Cfamily_name&format=csv&sep=%3B"},
		{[]string{"export", "calendar", "--format", "ics", "--lang", "en"}, "/calendar", "columns=start%2Cend%2Ctitle%2Clocation&format=ics&lang=en"},
		{[]string{"export", "--format", "vcard", "members"}, "/members", "columns=given_name%2Cfamily_name%2Cstatus&format=vcard"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			configDir(t)
			f := newExportCore(t, testKinds, "a;b\r\n", nil)
			env := signIn(t, f.fakeCore)
			r := runCLI(t, env, "", tc.args...)
			if r.code != 0 || r.stdout != "a;b\r\n" {
				t.Fatalf("result = %+v", r)
			}
			if got, want := f.callList(), []string{kindsRoute, "GET /api/v1/club-export" + tc.path}; !reflect.DeepEqual(got, want) {
				t.Fatalf("calls = %v, want %v", got, want)
			}
			if f.queries[0] != tc.query {
				t.Fatalf("query = %s, want %s", f.queries[0], tc.query)
			}
		})
	}
}

// The import prints exportToEdit to be copied: it must run word for word,
// also while the club has the contact columns turned off, as in testKinds.
func TestExportToEditRuns(t *testing.T) {
	configDir(t)
	t.Chdir(t.TempDir())
	f := newExportCore(t, testKinds, "id\r\n", nil)
	r := runCLI(t, signIn(t, f.fakeCore), "", strings.Fields(exportToEdit)[1:]...)
	if r.code != 0 {
		t.Fatalf("result = %+v", r)
	}
	if _, err := os.Stat("members-export.csv"); err != nil {
		t.Fatal(err)
	}
}

// Wrong usage stops before any request; what only the list of kinds tells
// stops before the download.
func TestExportUsage(t *testing.T) {
	cases := []struct {
		args  []string
		msg   string
		calls []string
	}{
		{[]string{"export"}, "want 1 argument", nil},
		{[]string{"export", "events"}, `unknown kind "events" or not allowed: want members, roles, role-assignments, calendar`, []string{kindsRoute}},
		{[]string{"export", "members", "--format", "pdf"}, `unknown format "pdf"`, nil},
		{[]string{"export", "members", "--status", "gone"}, `unknown status "gone"`, nil},
		{[]string{"export", "calendar", "--lang", "fr"}, `unknown language "fr"`, nil},
		{[]string{"export", "members", "--sep", "|"}, `unknown separator "|"`, nil},
		{[]string{"export", "members", "--format", "json", "--sep", ";"}, "--sep is for --format csv only", nil},
		{[]string{"export", "members", "--out", ""}, "--out needs a file name", nil},
		{[]string{"export", "members", "--format", "ics"}, "members offers the formats xlsx, csv, json, vcard", []string{kindsRoute}},
		{[]string{"export", "calendar", "--format", "vcard"}, "calendar offers the formats", []string{kindsRoute}},
		{[]string{"export", "roles", "--status", "all"}, "--status is for members and department memberships only", []string{kindsRoute}},
		{[]string{"export", "roles", "--lang", "de"}, "--lang is for members, groups and calendar only", []string{kindsRoute}},
		{[]string{"export", "roles", "--columns", "name,title"}, `unknown column "title" for roles`, []string{kindsRoute}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			configDir(t)
			f := newExportCore(t, testKinds, "x", nil)
			env := signIn(t, f.fakeCore)
			r := runCLI(t, env, "", tc.args...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.msg) || r.stdout != "" {
				t.Fatalf("result = %+v, want exit 2 with %q", r, tc.msg)
			}
			if got := f.callList(); !reflect.DeepEqual(got, tc.calls) && !(len(got) == 0 && tc.calls == nil) {
				t.Fatalf("calls = %v, want %v", got, tc.calls)
			}
		})
	}
}

// XLSX is no text: on a terminal only with --out.
func TestExportXLSXNotToTerminal(t *testing.T) {
	configDir(t)
	f := newExportCore(t, testKinds, "PK", nil)
	env := signIn(t, f.fakeCore)
	prev := isTerminal
	isTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { isTerminal = prev })
	r := runCLI(t, env, "", "export", "members", "--format", "xlsx")
	if r.code != 2 || !strings.Contains(r.stderr, "use --out") || r.stdout != "" || len(f.callList()) != 0 {
		t.Fatalf("result = %+v, calls %v", r, f.callList())
	}
	// To a pipe it goes.
	isTerminal = func(io.Writer) bool { return false }
	if r := runCLI(t, env, "", "export", "members", "--format", "xlsx"); r.code != 0 || r.stdout != "PK" {
		t.Fatalf("pipe: %+v", r)
	}
}

func TestExportOut(t *testing.T) {
	configDir(t)
	f := newExportCore(t, testKinds, "given_name\r\nAnna\r\n", nil)
	env := signIn(t, f.fakeCore)
	out := filepath.Join(t.TempDir(), "m.csv")
	r := runCLI(t, env, "", "export", "members", "--columns", "given_name", "--out", out)
	if r.code != 0 || r.stdout != "" || !strings.Contains(r.stderr, "Saved to") {
		t.Fatalf("result = %+v", r)
	}
	data, err := os.ReadFile(out)
	if err != nil || string(data) != "given_name\r\nAnna\r\n" {
		t.Fatalf("file = %q %v", data, err)
	}
	if fi, err := os.Stat(out); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("mode = %v %v", fi.Mode(), err)
	}
	// An existing file stays as it is; nothing is asked.
	before := len(f.callList())
	r = runCLI(t, env, "", "export", "members", "--out", out)
	if r.code != 1 || !strings.Contains(r.stderr, "exists already") {
		t.Fatalf("existing file: %+v", r)
	}
	if again, _ := os.ReadFile(out); string(again) != string(data) || len(f.callList()) != before {
		t.Fatalf("file changed or core asked: %q %v", again, f.callList())
	}
}

// A download that breaks off or is cancelled leaves no file.
func TestExportRemovesPartialFile(t *testing.T) {
	for _, name := range []string{"broken", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			configDir(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out := filepath.Join(t.TempDir(), "m.csv")
			h := func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, "given_name\r\nAnna\r\n")
				w.(http.Flusher).Flush()
				if name == "broken" {
					panic(http.ErrAbortHandler)
				}
				// Cancelled once the file is there, as Ctrl+C would.
				for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
					if _, err := os.Stat(out); err == nil {
						break
					}
				}
				cancel()
				<-r.Context().Done()
			}
			f := newExportCore(t, testKinds, "", map[string]http.HandlerFunc{"GET /api/v1/club-export/members": h})
			env := signIn(t, f.fakeCore)
			var stdout, stderr bytes.Buffer
			code := runContext(ctx, []string{"export", "members", "--out", out}, strings.NewReader(""), &stdout, &stderr, func(k string) string { return env[k] })
			if code != 1 || !strings.Contains(stderr.String(), "incomplete file") || strings.Contains(stderr.String(), "Anna") ||
				(name == "cancelled") != strings.Contains(stderr.String(), "vos: cancelled;") {
				t.Fatalf("exit %d, stderr %q", code, stderr.String())
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("partial file left: %v", err)
			}
		})
	}
}

func TestExportReauth(t *testing.T) {
	configDir(t)
	fresh := false
	const download = "GET /api/v1/club-export/calendar"
	f := newExportCore(t, testKinds, "", map[string]http.HandlerFunc{
		download: func(w http.ResponseWriter, _ *http.Request) {
			if !fresh {
				writeJSONResponse(w, http.StatusForbidden, map[string]string{"error": "reauth_required"})
				return
			}
			_, _ = io.WriteString(w, "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")
		},
		"GET /api/v1/auth/status": reply(http.StatusOK, map[string]any{"authenticated": true, "account": map[string]any{"factors": map[string]any{"totp": true}}}),
		"POST /api/v1/auth/reauth/totp": func(w http.ResponseWriter, _ *http.Request) {
			fresh = true
			writeJSONResponse(w, http.StatusOK, map[string]any{})
		},
	})
	env := signIn(t, f.fakeCore)
	out := filepath.Join(t.TempDir(), "c.ics")
	r := runCLI(t, env, "123456\n", "export", "calendar", "--format", "ics", "--out", out)
	if r.code != 0 || !strings.Contains(r.stderr, "Code from the authenticator app") || strings.Contains(r.stdout+r.stderr, "123456") {
		t.Fatalf("result = %+v", r)
	}
	want := []string{kindsRoute, download, "GET /api/v1/auth/status", "POST /api/v1/auth/reauth/totp", download}
	if got := f.callList(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if data, _ := os.ReadFile(out); !strings.HasPrefix(string(data), "BEGIN:VCALENDAR\r\n") {
		t.Fatalf("file = %q", data)
	}
}

func TestExportErrors(t *testing.T) {
	cases := []struct {
		name  string
		kinds []exportKind
		route http.HandlerFunc
		args  []string
		msg   string
	}{
		{"invalid", testKinds, reply(http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]string{"columns": "required"}}),
			[]string{"export", "calendar", "--format", "ics", "--columns", "start,end"}, "invalid input (columns: required)"},
		{"failed", testKinds, reply(http.StatusInternalServerError, map[string]string{"error": "internal"}), []string{"export", "calendar"}, "the core failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			var extra map[string]http.HandlerFunc
			if tc.route != nil {
				extra = map[string]http.HandlerFunc{"GET /api/v1/club-export/" + tc.args[1]: tc.route}
			}
			f := newExportCore(t, tc.kinds, "", extra)
			env := signIn(t, f.fakeCore)
			out := filepath.Join(t.TempDir(), "x")
			r := runCLI(t, env, "", append(tc.args, "--out", out)...)
			if r.code != 1 || !strings.Contains(r.stderr, tc.msg) {
				t.Fatalf("result = %+v, want exit 1 with %q", r, tc.msg)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("file created: %v", err)
			}
		})
	}
}

// hivesKind is a kind of a module as the core lists it.
var hivesKind = exportKind{Key: "imkerei.hives", Path: "imkerei.hives", Module: "imkerei", Columns: []string{"apiary", "name", "status", "notes"},
	Preselected: []string{"apiary", "name", "status"}, Formats: []string{"xlsx", "csv", "json"}}

// A kind of a module comes from the list of the core like the others.
func TestExportModuleKind(t *testing.T) {
	configDir(t)
	const download = "GET /api/v1/club-export/imkerei.hives"
	var query string
	f := newExportCore(t, append(slices.Clone(testKinds), hivesKind), "", map[string]http.HandlerFunc{
		download: func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.RawQuery
			_, _ = io.WriteString(w, "apiary;notes\r\nWiese;'=1+1\r\n")
		},
	})
	env := signIn(t, f.fakeCore)
	out := filepath.Join(t.TempDir(), "hives.csv")
	r := runCLI(t, env, "", "export", "imkerei.hives", "--format", "csv", "--sep", ";", "--columns", "apiary,notes", "--out", out)
	if r.code != 0 || !strings.Contains(r.stderr, "Saved to") {
		t.Fatalf("result = %+v", r)
	}
	if data, _ := os.ReadFile(out); string(data) != "apiary;notes\r\nWiese;'=1+1\r\n" {
		t.Fatalf("file = %q", data)
	}
	if want := "columns=apiary%2Cnotes&format=csv&sep=%3B"; query != want {
		t.Fatalf("query = %s, want %s", query, want)
	}
	if got, want := f.callList(), []string{kindsRoute, download}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}

	cases := []struct {
		kinds []exportKind
		args  []string
		msg   string
	}{
		{append(slices.Clone(testKinds[3:]), hivesKind), []string{"export", "imkerei.treatments"}, `unknown kind "imkerei.treatments" or not allowed: want calendar, imkerei.hives`},
		{testKinds[3:], []string{"export", "members"}, `unknown kind "members" or not allowed: want calendar`},
		{nil, []string{"export", "imkerei.hives"}, `this account may export none`},
		{[]exportKind{hivesKind}, []string{"export", "imkerei.hives", "--format", "vcard"}, "imkerei.hives offers the formats xlsx, csv, json"},
		{[]exportKind{hivesKind}, []string{"export", "imkerei.hives", "--status", "all"}, "--status is for members and department memberships only"},
		{[]exportKind{hivesKind}, []string{"export", "imkerei.hives", "--columns", "apiary,owner"}, `unknown column "owner" for imkerei.hives`},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			configDir(t)
			kinds := tc.kinds
			if kinds == nil {
				kinds = []exportKind{}
			}
			f := newExportCore(t, kinds, "x", nil)
			env := signIn(t, f.fakeCore)
			r := runCLI(t, env, "", tc.args...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.msg) || r.stdout != "" {
				t.Fatalf("result = %+v, want exit 2 with %q", r, tc.msg)
			}
			if got := f.callList(); !reflect.DeepEqual(got, []string{kindsRoute}) {
				t.Fatalf("calls = %v", got)
			}
		})
	}
}

// allowAll is an administrator in a fresh session.
type allowAll struct{}

func (allowAll) Identify(*http.Request) (access.Principal, error) {
	return access.Principal{ID: exportAdmin, Fresh: true}, nil
}

func (a allowAll) Authorize(r *http.Request, _ access.Right) (access.Principal, error) {
	return a.Identify(r)
}

func (allowAll) HasRight(context.Context, string, access.Right) (bool, error) { return true, nil }

func (allowAll) Guest(context.Context, string) (bool, error) { return false, nil }

func (allowAll) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

const exportAdmin = "aaaaaaaa-0000-4000-8000-000000000001"

// Acceptance 5 of part 2c: vos export groups and group-members fetch the
// export API of the core, so they get what the browser gets.
func TestExportGroupsLikeBrowser(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	ms, err := members.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := roles.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	rs, err := roles.New(st, log, cat)
	if err != nil {
		t.Fatal(err)
	}
	depts, err := departments.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	gs, err := groups.New(st, log)
	if err != nil {
		t.Fatal(err)
	}
	cal, err := calendar.New(calendar.Options{Store: st, Rights: allowAll{}, PublicURL: "https://verein.example",
		Clients: func(context.Context) ([]oidc.Client, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	svc, err := clubexport.New(clubexport.Options{Store: st, Members: ms, Roles: rs, Calendar: cal, Departments: depts, Groups: gs, Audit: log,
		Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	h, err := clubexport.NewHandler(svc, allowAll{}, allowAll{})
	if err != nil {
		t.Fatal(err)
	}

	by := audit.Actor{Type: audit.ActorUser, ID: exportAdmin}
	foot, err := depts.Create(ctx, by, departments.NewDepartment{Name: "Fußball"})
	if err != nil {
		t.Fatal(err)
	}
	anna, err := ms.Create(ctx, by, members.NewMember{GivenName: "Anna", FamilyName: "Abel", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := depts.Add(ctx, by, access.Scope{All: true}, anna.ID, departments.NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.Create(ctx, by, groups.NewGroup{Name: "Fußballer", Kind: groups.KindRule, Rule: []groups.RuleLine{{DepartmentID: foot.ID, Subtree: true}}}); err != nil {
		t.Fatal(err)
	}
	trainers, err := gs.Create(ctx, by, groups.NewGroup{Name: "Übungsleiter", Kind: groups.KindManual})
	if err != nil {
		t.Fatal(err)
	}
	if err := gs.AddMember(ctx, by, trainers.ID, anna.ID); err != nil {
		t.Fatal(err)
	}

	configDir(t)
	serve := func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }
	f := newFakeCore(t, map[string]http.HandlerFunc{
		kindsRoute:                              serve,
		"GET /api/v1/club-export/groups":        serve,
		"GET /api/v1/club-export/group-members": serve,
	})
	env := signIn(t, f)
	browser := func(path string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/club-export/"+path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	for _, tc := range []struct {
		args []string
		path string
		want []string
	}{
		{[]string{"export", "groups", "--format", "json"}, "groups?format=json&columns=name,kind,count",
			[]string{`"name":"Fußballer","kind":"rule","count":1`, `"name":"Übungsleiter","kind":"manual","count":1`}},
		{[]string{"export", "groups", "--columns", "name,rule", "--lang", "en"}, "groups?format=csv&columns=name,rule&lang=en",
			[]string{"Fußballer,Fußball (with sub-departments)\r\n"}},
		{[]string{"export", "group-members"}, "group-members?format=csv&columns=group,given_name,family_name,source",
			[]string{"Fußballer,Anna,Abel,rule\r\n", "Übungsleiter,Anna,Abel,manual\r\n"}},
	} {
		r := runCLI(t, env, "", tc.args...)
		if r.code != 0 {
			t.Fatalf("%v = %+v", tc.args, r)
		}
		if want := browser(tc.path); r.stdout != want {
			t.Errorf("%v = %q, the browser gets %q", tc.args, r.stdout, want)
		}
		for _, w := range tc.want {
			if !strings.Contains(r.stdout, w) {
				t.Errorf("%v = %q, want %q in it", tc.args, r.stdout, w)
			}
		}
	}
}
