package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	previewRoute = "POST /api/v1/club-import/members/preview"
	importRoute  = "POST /api/v1/club-import/members"
	statusRoute  = "GET /api/v1/auth/status"
	totpRoute    = "POST /api/v1/auth/reauth/totp"
)

// suggested is the mapping the fake core suggests.
var suggested = map[string]string{"given_name": "Vorname", "family_name": "Nachname", "joined_on": "Eintritt", "status": "Status"}

// importRequest is a multipart request as the fake core got it.
type importRequest struct {
	fields map[string]string
	file   string
}

// importCore is a fake core for the import: it reads the multipart
// requests and answers a preview from preview, the import from result.
type importCore struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	calls   []string
	reqs    map[string][]importRequest
	fresh   bool
	preview func(mapping map[string]string) (int, any)
	result  func() (int, any)
}

func newImportCore(t *testing.T) *importCore {
	t.Helper()
	ic := &importCore{t: t, reqs: map[string][]importRequest{}, fresh: true}
	ic.preview = func(m map[string]string) (int, any) { return http.StatusOK, previewOf(m, 0) }
	ic.result = func() (int, any) { return http.StatusOK, map[string]int{"created": 3, "updated": 0, "skipped": 1} }
	ic.srv = httptest.NewServer(http.HandlerFunc(ic.serve))
	t.Cleanup(ic.srv.Close)
	if err := saveSession(savedSession{URL: ic.srv.URL, Token: testToken, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return ic
}

func (ic *importCore) serve(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.Path
	ic.mu.Lock()
	ic.calls = append(ic.calls, key)
	ic.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		writeJSONResponse(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
		return
	}
	switch key {
	case statusRoute:
		writeJSONResponse(w, http.StatusOK, map[string]any{"authenticated": true, "account": map[string]any{"factors": map[string]any{"totp": true}}})
		return
	case totpRoute:
		ic.fresh = true
		writeJSONResponse(w, http.StatusOK, map[string]any{})
		return
	case previewRoute, importRoute:
	default:
		ic.t.Errorf("unexpected request %s", key)
		writeJSONResponse(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if key == importRoute && !ic.fresh {
		writeJSONResponse(w, http.StatusForbidden, map[string]string{"error": "reauth_required"})
		return
	}
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		ic.t.Errorf("%s: no multipart form: %v", key, err)
		return
	}
	req := importRequest{fields: map[string]string{}}
	for k, v := range r.MultipartForm.Value {
		req.fields[k] = v[0]
	}
	fh := r.MultipartForm.File["file"]
	if len(fh) != 1 {
		ic.t.Errorf("%s: %d files", key, len(fh))
		return
	}
	f, _ := fh[0].Open()
	data, _ := io.ReadAll(f)
	req.file = string(data)
	ic.mu.Lock()
	ic.reqs[key] = append(ic.reqs[key], req)
	ic.mu.Unlock()
	if key == previewRoute {
		var m map[string]string
		if raw, ok := req.fields["mapping"]; ok {
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				ic.t.Errorf("mapping is no JSON object: %s", raw)
			}
		}
		status, body := ic.preview(m)
		writeJSONResponse(w, status, body)
		return
	}
	status, body := ic.result()
	writeJSONResponse(w, status, body)
}

func (ic *importCore) callList() []string {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	return append([]string(nil), ic.calls...)
}

// previewOf answers a preview for mapping (the suggestion if nil) with
// invalid faulty rows; the rows carry names and dates the CLI must not
// show.
func previewOf(m map[string]string, invalid int) map[string]any {
	if m == nil {
		m = suggested
	}
	p := map[string]any{
		"sep": ";", "header": []string{"Vorname", "Nachname", "Eintritt", "Status", "Name"}, "mapping": m, "missing": []string{},
		"rows": 4 + invalid, "new": 3, "existing": 1, "invalid": invalid, "errors": []any{}, "errors_truncated": false,
		"sample": [][]string{{"Erika", "Musterfrau", "01.02.2020", "aktiv", "Mustermann"}},
		"digest": "d-" + strings.Join(sortedValues(m), ","),
	}
	if invalid > 0 {
		p["errors"] = []map[string]any{
			{"line": 7, "field": "joined_on", "code": "invalid_date", "cells": []string{"Max", "Musterfrau", "31.02.2024"}},
			{"line": 9, "field": "", "code": "duplicate_in_file", "cells": []string{"Erika", "Musterfrau", "01.02.2020"}},
		}
	}
	return p
}

func sortedValues(m map[string]string) []string {
	var out []string
	for _, k := range importFields {
		if v, ok := m[k]; ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// importFile writes a member list and returns its path.
func importFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const memberCSV = "Vorname;Nachname;Eintritt;Status;Name\nErika;Musterfrau;01.02.2020;aktiv;Mustermann\n"

// noContents fails if the output holds a cell of the file.
func noContents(t *testing.T, r result) {
	t.Helper()
	for _, cell := range []string{"Erika", "Musterfrau", "Max", "01.02.2020", "31.02.2024", "aktiv", "Mustermann"} {
		if strings.Contains(r.stdout+r.stderr, cell) {
			t.Fatalf("output holds the cell %q:\n%s%s", cell, r.stdout, r.stderr)
		}
	}
}

// The answers go along with preview and import; what the core asks or
// warns about is told with counts and lines only.
func TestImportAnswers(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["omitted"], p["without_contacts"], p["existing_contacts"], p["number_hint"], p["combined_address"] = 1, 2, 1, true, 3
		p["contact_rows"], p["contact_rows_truncated"] = []map[string]any{{"line": 4, "name": "Erika Musterfrau"}, {"line": 6, "name": "Max"}}, true
		p["questions"] = map[string]any{"joined_on": map[string]any{"count": 4, "examples": []any{}},
			"postal_code": map[string]any{"count": 5, "examples": []map[string]string{{"from": "Musterfrau", "to": "Mustermann"}}}, "phone": map[string]any{"count": 6}}
		p["duplicates"] = []map[string]any{{"line": 2, "name": "Erika Musterfrau", "open": true}, {"line": 3, "name": "Erika Musterfrau", "open": false}, {"line": 11, "name": "Max", "open": true}}
		p["errors"] = []map[string]any{{"line": 9, "field": "", "code": "namesake_in_register"}, {"line": 10, "field": "", "code": "namesake_in_register"}}
		p["check_phones"] = []map[string]any{{"line": 8, "phone": "49-Erika"}}
		p["name_warnings"], p["name_warnings_truncated"] = []map[string]any{{"line": 12, "name": "Erika Musterfrau"}}, true
		return http.StatusOK, p
	}
	path := importFile(t, "m.csv", memberCSV)
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path,
		"--joined-on", "2020-01-01", "--fill-postal", "--fill-phone", "--row-date", "3=2021-02-03", "--omit", "5", "--omit", "7",
		"--distinct", "2", "--distinct", "3")
	if r.code != 0 {
		t.Fatalf("result = %+v", r)
	}
	for _, want := range []string{
		"Rows left out (--omit): 1\n", "contact data is not imported: 2\n", "left out: line 4, 6 and more\n", "member list among them: 1. To add it, export them (vos export members --columns id,", "joining date: 4 (", "four digits: 5 (", "at the start: 6 (",
		"solves it: line 2, 11\n", "please check: line 8\n", "still missing there (--omit), import, and only then add them in the browser: line 9, 10\n", "person again: line 12 and more\n", "leading zeros may be missing", "in one column: 3;",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	noContents(t, r)
	want := `{"joined_on":"2020-01-01","fill_postal":true,"fill_phone":true,"rows":{"2":{"distinct":true},"3":{"joined_on":"2021-02-03","distinct":true},"5":{"omit":true},"7":{"omit":true}}}`
	for _, route := range []string{previewRoute, importRoute} {
		reqs := ic.reqs[route]
		if len(reqs) != 1 || reqs[0].fields["options"] != want {
			t.Fatalf("%s: %+v", route, reqs)
		}
	}

	// Rows without a date: the message names the flag.
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 1)
		p["questions"] = map[string]any{"joined_on": map[string]any{"count": 1}}
		return http.StatusOK, p
	}
	if r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path); r.code == 0 || !strings.Contains(r.stderr, "--joined-on") {
		t.Fatalf("without a date: %+v", r)
	}
	ic.preview = func(map[string]string) (int, any) {
		return http.StatusBadRequest, map[string]any{"error": "invalid", "fields": map[string]string{"options": "invalid"}}
	}
	if r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--omit", "2"); r.code == 0 || !strings.Contains(r.stderr, "do not fit the file") {
		t.Fatalf("refused answers: %+v", r)
	}

	for _, args := range [][]string{
		{"--joined-on", "31.12.2020"}, {"--joined-on", ""}, {"--row-date", "3"}, {"--row-date", "x=2020-01-01"}, {"--row-date", "3=gestern"},
		{"--omit", "0"}, {"--omit", "3", "--omit", "3"}, {"--omit", "3", "--row-date", "3=2020-01-01"},
		{"--distinct", "x"}, {"--distinct", "3", "--distinct", "3"}, {"--distinct", "3", "--omit", "3"}, {"--confirm-names", "0"}, {"--confirm-names", "x"},
	} {
		if r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", append([]string{"import", "members", "--file", path}, args...)...); r.code != 2 {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

// Many names of the register among the new rows need --confirm-names with
// their number; the import does not even start without it.
func TestImportConfirmNames(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["name_matches"], p["confirm_names"] = 7, 7
		return http.StatusOK, p
	}
	path := importFile(t, "m.csv", memberCSV)
	run := func(args ...string) result {
		return runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", append([]string{"import", "members", "--file", path}, args...)...)
	}
	for _, args := range [][]string{nil, {"--confirm-names", "6"}} {
		r := run(args...)
		if r.code != 1 || !strings.Contains(r.stderr, "confirm it with --confirm-names 7") || len(ic.reqs[importRoute]) != 0 {
			t.Fatalf("%v: %+v", args, r)
		}
		noContents(t, r)
	}
	if r := run("--dry-run"); r.code != 0 || !strings.Contains(r.stderr, "--confirm-names 7") || !strings.Contains(r.stderr, "vos export members --columns id,") {
		t.Fatalf("dry run: %+v", r)
	}
	if r := run("--confirm-names", "7"); r.code != 0 {
		t.Fatalf("confirmed: %+v", r)
	}
	if got := ic.reqs[importRoute]; len(got) != 1 || got[0].fields["confirm_names"] != "7" {
		t.Fatalf("import requests %+v", got)
	}
	for _, req := range ic.reqs[previewRoute] {
		if _, ok := req.fields["confirm_names"]; ok {
			t.Fatal("the preview got confirm_names")
		}
	}

	ic.result = func() (int, any) {
		return http.StatusUnprocessableEntity, map[string]string{"error": "names_unconfirmed"}
	}
	if r := run("--confirm-names", "7"); r.code != 1 || !strings.Contains(r.stderr, "nothing was imported") {
		t.Fatalf("refused: %+v", r)
	}
}

// Details the club has turned off need a decision before the import: on,
// or left out with --map field=.
func TestImportDisabledFields(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	enabling := false
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		if m == nil {
			m = map[string]string{"given_name": "Vorname", "family_name": "Nachname", "joined_on": "Eintritt", "email": "Name"}
			p = previewOf(m, 0)
		}
		if m["email"] != "" {
			p["disabled"], p["without_contacts"] = []string{"email"}, 3
			if enabling {
				p["enabling"] = []string{"email"}
			}
		}
		return http.StatusOK, p
	}
	path := importFile(t, "m.csv", memberCSV)
	for _, extra := range [][]string{nil, {"--dry-run"}} {
		r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", append([]string{"import", "members", "--file", path}, extra...)...)
		if r.code != 1 || !strings.Contains(r.stderr, "Turned off in the club: email\n") || !strings.Contains(r.stderr, "turn them on with the import (--enable email), or leave them out (--map email=)\n") {
			t.Fatalf("%v: %+v", extra, r)
		}
		noContents(t, r)
	}
	if len(ic.reqs[importRoute]) != 0 {
		t.Fatal("imported without a decision")
	}
	if r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--map", "email="); r.code != 0 || len(ic.reqs[importRoute]) != 1 {
		t.Fatalf("left out: %+v", r)
	}
	enabling = true
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--enable", "email")
	if r.code != 0 || len(ic.reqs[importRoute]) != 2 || ic.reqs[importRoute][1].fields["options"] != `{"enable":["email"]}` ||
		!strings.Contains(r.stderr, "The import turns on in the club: email\n") || strings.Contains(r.stderr, "Turned off") {
		t.Fatalf("turned on: %+v", r)
	}
	if r := runCLI(t, nil, "", "import", "members", "--file", path, "--enable", "birth_date"); r.code != 2 {
		t.Fatalf("unknown detail: %+v", r)
	}
}

func TestImportDryRun(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	path := importFile(t, "Mitglieder.CSV", memberCSV)
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--dry-run")
	if r.code != 0 || r.stdout != "" {
		t.Fatalf("result = %+v", r)
	}
	for _, want := range []string{"  given_name    Vorname\n", "  left_on       (none)\n", "Rows: 4 (3 new, 0 changed, 0 unchanged, 1 already in the member list, 0 with errors)\n"} {
		if !strings.Contains(r.stderr, want) {
			t.Fatalf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "Sheet") {
		t.Fatalf("sheet hint for a CSV file:\n%s", r.stderr)
	}
	noContents(t, r)
	if got := ic.callList(); !reflect.DeepEqual(got, []string{previewRoute}) {
		t.Fatalf("calls = %v", got)
	}
	req := ic.reqs[previewRoute][0]
	if req.file != memberCSV || len(req.fields) != 0 {
		t.Fatalf("request = %+v", req)
	}
}

// Errors in the preview: listed by line, field and code, exit 1, no
// import; with and without --dry-run.
func TestImportStopsOnErrors(t *testing.T) {
	for _, dry := range []bool{false, true} {
		configDir(t)
		ic := newImportCore(t)
		ic.preview = func(m map[string]string) (int, any) {
			p := previewOf(m, 2)
			p["errors_truncated"] = true
			return http.StatusOK, p
		}
		args := []string{"import", "members", "--file", importFile(t, "m.csv", memberCSV)}
		if dry {
			args = append(args, "--dry-run")
		}
		r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", args...)
		if r.code != 1 || !strings.Contains(r.stderr, "vos: ") {
			t.Fatalf("dry %v: result = %+v", dry, r)
		}
		for _, want := range []string{"Rows: 6 (3 new, 0 changed, 0 unchanged, 1 already in the member list, 2 with errors)\n", "Errors:\n",
			"  line 7      joined_on     invalid_date\n", "  line 9      (row)         duplicate_in_file\n", "Only the first 2 errors are listed.\n"} {
			if !strings.Contains(r.stderr, want) {
				t.Fatalf("dry %v: stderr lacks %q:\n%s", dry, want, r.stderr)
			}
		}
		noContents(t, r)
		if got := ic.callList(); !reflect.DeepEqual(got, []string{previewRoute}) {
			t.Fatalf("dry %v: calls = %v", dry, got)
		}
	}
}

func TestImportMissingField(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["missing"] = []string{"joined_on"}
		p["new"], p["existing"] = 0, 0
		return http.StatusOK, p
	}
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.csv", memberCSV), "--map", "joined_on=")
	if r.code != 1 || !strings.Contains(r.stderr, "Required fields without a column: joined_on\n") || !strings.Contains(r.stderr, "nothing was imported") {
		t.Fatalf("result = %+v", r)
	}
	if got := ic.reqs[previewRoute][1].fields["mapping"]; got != `{"family_name":"Nachname","given_name":"Vorname","status":"Status"}` {
		t.Fatalf("mapping = %s", got)
	}
	if got := ic.callList(); !reflect.DeepEqual(got, []string{previewRoute, previewRoute}) {
		t.Fatalf("calls = %v", got)
	}
}

// --map goes onto the suggestion; the import sends the mapping and digest
// of the last preview.
func TestImportWithMap(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.xlsx", "PK\x03\x04xlsx"),
		"--map", "family_name=Name", "--map", " status = ", "--sep", "tab")
	if r.code != 0 || r.stdout != "Imported: 3 created, 0 updated, 1 skipped (already in the member list or unchanged).\n" {
		t.Fatalf("result = %+v", r)
	}
	if !strings.Contains(r.stderr, "  family_name   Name\n") || !strings.Contains(r.stderr, "  status        (none)\n") || strings.Contains(r.stderr, "Sheet") {
		t.Fatalf("stderr = %s", r.stderr)
	}
	noContents(t, r)
	if got := ic.callList(); !reflect.DeepEqual(got, []string{previewRoute, previewRoute, importRoute}) {
		t.Fatalf("calls = %v", got)
	}
	want := map[string]string{"given_name": "Vorname", "family_name": "Name", "joined_on": "Eintritt"}
	wantJSON, _ := json.Marshal(want)
	first, second, imp := ic.reqs[previewRoute][0], ic.reqs[previewRoute][1], ic.reqs[importRoute][0]
	if !maps.Equal(first.fields, map[string]string{"sep": "\t"}) {
		t.Fatalf("first preview = %v", first.fields)
	}
	if !maps.Equal(second.fields, map[string]string{"sep": "\t", "mapping": string(wantJSON)}) {
		t.Fatalf("second preview = %v", second.fields)
	}
	if !maps.Equal(imp.fields, map[string]string{"sep": "\t", "mapping": string(wantJSON), "digest": "d-" + strings.Join(sortedValues(want), ",")}) {
		t.Fatalf("import = %v", imp.fields)
	}
	if imp.file != "PK\x03\x04xlsx" {
		t.Fatalf("file = %q", imp.file)
	}
}

func TestImportReauth(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.fresh = false
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "123456\n", "import", "members", "--file", importFile(t, "m.csv", memberCSV))
	if r.code != 0 || !strings.Contains(r.stderr, "Code from the authenticator app") || strings.Contains(r.stdout+r.stderr, "123456") {
		t.Fatalf("result = %+v", r)
	}
	want := []string{previewRoute, importRoute, statusRoute, totpRoute, importRoute}
	if got := ic.callList(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

// A file over the limit of the core is not sent.
func TestImportTooLarge(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	path := importFile(t, "m.csv", strings.Repeat("x", maxImportFile+1))
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path)
	if r.code != 1 || !strings.Contains(r.stderr, "larger than 2 MiB") || len(ic.callList()) != 0 {
		t.Fatalf("result = %+v, calls %v", r, ic.callList())
	}
	// Exactly the limit goes out.
	if r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--dry-run", "--file", importFile(t, "n.csv", strings.Repeat("x", maxImportFile))); r.code != 0 {
		t.Fatalf("limit: %+v", r)
	}
}

func TestImportUsage(t *testing.T) {
	cases := []struct {
		args []string
		msg  string
	}{
		{[]string{"import"}, "want 1 argument"},
		{[]string{"import", "roles", "--file", "x"}, `unknown kind "roles"`},
		{[]string{"import", "members"}, "--file is required"},
		{[]string{"import", "members", "--file", "x", "--sep", "|"}, `unknown separator "|"`},
		{[]string{"import", "members", "--file", "x", "--map", "family_name"}, `--map "family_name": want field=Column`},
		{[]string{"import", "members", "--file", "x", "--map", "birth_date=Geburt"}, `unknown field "birth_date" in --map`},
		{[]string{"import", "members", "--file", "x", "--map", "status=A", "--map", "status=B"}, "--map names status twice"},
		{[]string{"import", "members", "--file", "x", "--sheet", "0"}, "--sheet 0: want a number from 1 to 64"},
		{[]string{"import", "members", "--file", "x", "--sheet", "65"}, "--sheet 65: want a number from 1 to 64"},
		{[]string{"import", "members", "--file", "x", "--sheet", "Aktive"}, `invalid value "Aktive" for flag -sheet`},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			configDir(t)
			ic := newImportCore(t)
			r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", tc.args...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.msg) {
				t.Fatalf("result = %+v, want exit 2 with %q", r, tc.msg)
			}
			if got := ic.callList(); len(got) != 0 {
				t.Fatalf("calls = %v", got)
			}
		})
	}
	if r := runCLI(t, nil, "", "import", "--help"); r.code != 0 || !strings.Contains(r.stderr, "vos import members --file") {
		t.Fatalf("help: %+v", r)
	}
}

func TestImportErrors(t *testing.T) {
	cases := []struct {
		name    string
		preview func(map[string]string) (int, any)
		result  func() (int, any)
		args    []string
		msg     string
	}{
		{"broken xlsx", func(map[string]string) (int, any) {
			return 422, map[string]string{"error": "invalid_xlsx"}
		}, nil, nil, "cannot be read as XLSX"},
		{"broken csv", func(map[string]string) (int, any) {
			return 422, map[string]any{"error": "invalid_csv", "fields": map[string]string{"line": "4"}}
		}, nil, nil, "cannot be read as CSV; check quotes and the separator (--sep) (line 4)"},
		{"too large", func(map[string]string) (int, any) { return 413, map[string]string{"error": "too_large"} }, nil, nil, "larger than 2 MiB"},
		{"broken ods", func(map[string]string) (int, any) {
			return 422, map[string]string{"error": "invalid_ods"}
		}, nil, nil, "cannot be read as ODS"},
		{"ods too large", func(map[string]string) (int, any) {
			return 422, map[string]string{"error": "ods_too_large"}
		}, nil, nil, "ODS file holds more data"},
		{"no such sheet", func(map[string]string) (int, any) {
			return 422, map[string]any{"error": "invalid_sheet", "fields": map[string]string{"sheet": "unknown"}}
		}, nil, nil, "no such sheet (--sheet counts from 1)"},
		{"no such column", func(m map[string]string) (int, any) {
			if m == nil {
				return 200, previewOf(nil, 0)
			}
			return 400, map[string]any{"error": "invalid", "fields": map[string]string{"family_name": "unknown"}}
		}, nil, []string{"--map", "family_name=Zuname"}, "--map does not fit the file (family_name: the file has no such column)"},
		{"changed since the preview", nil, func() (int, any) {
			return 409, map[string]string{"error": "digest_mismatch"}
		}, nil, "changed since the preview; nothing was imported"},
		{"not allowed", func(map[string]string) (int, any) { return 403, map[string]string{"error": "forbidden"} }, nil, nil, "not allowed"},
		{"leaving not allowed", nil, func() (int, any) { return 403, map[string]string{"error": "forbidden"} }, nil, "roles you may not withdraw"},
		{"last administrator", nil, func() (int, any) { return 409, map[string]string{"error": "last_admin"} }, nil, "last administrator; nothing was imported"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			ic := newImportCore(t)
			if tc.preview != nil {
				ic.preview = tc.preview
			}
			if tc.result != nil {
				ic.result = tc.result
			}
			args := append([]string{"import", "members", "--file", importFile(t, "m.csv", memberCSV)}, tc.args...)
			r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", args...)
			if r.code != 1 || !strings.Contains(r.stderr, tc.msg) {
				t.Fatalf("result = %+v, want exit 1 with %q", r, tc.msg)
			}
		})
	}
}

// Nothing new: no import, no confirmation.
func TestImportNothingNew(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.fresh = false
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["new"] = 0
		return http.StatusOK, p
	}
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.csv", memberCSV))
	if r.code != 0 || !strings.Contains(r.stdout, "Nothing to import") || !reflect.DeepEqual(ic.callList(), []string{previewRoute}) {
		t.Fatalf("result = %+v, calls %v", r, ic.callList())
	}
}

// Only department memberships to add: the file is imported, and both the
// summary and the result count them.
func TestImportOnlyDepartments(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["new"], p["existing"], p["departments"] = 0, 4, 2
		return http.StatusOK, p
	}
	ic.result = func() (int, any) {
		return http.StatusOK, map[string]int{"created": 0, "updated": 0, "skipped": 4, "departments": 2}
	}
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.csv", memberCSV))
	if r.code != 0 || !strings.Contains(r.stderr, "Department memberships to add: 2") || !strings.Contains(r.stdout, "Department memberships added: 2.") {
		t.Fatalf("result = %+v, calls %v", r, ic.callList())
	}
}

// Only changes: the summary counts them, the changes are listed by line
// with field names only, never values, and the file is imported
// (acceptance 10).
func TestImportUpdates(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["new"], p["unknown_id"], p["updated"], p["unchanged"], p["existing"] = 1, 1, 2, 1, 0
		p["changes"] = []map[string]any{
			{"line": 2, "field": "given_name", "old": "Erika", "new": "Max"},
			{"line": 2, "field": "joined_on", "old": "01.02.2020", "new": "31.02.2024"},
			{"line": 5, "field": "left_on", "old": "", "new": "aktiv"},
		}
		p["changes_truncated"] = true
		return http.StatusOK, p
	}
	ic.result = func() (int, any) { return http.StatusOK, map[string]int{"created": 1, "updated": 2, "skipped": 1} }
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.csv", memberCSV))
	if r.code != 0 || r.stdout != "Imported: 1 created, 2 updated, 1 skipped (already in the member list or unchanged).\n" {
		t.Fatalf("result = %+v", r)
	}
	for _, want := range []string{
		"Rows: 4 (1 new (1 with an id not in the member list), 2 changed, 1 unchanged, 0 already in the member list, 0 with errors)\n",
		"may be people erased on request",
		"Changes:\n  line 2: given_name, joined_on\n  line 5: left_on\nOnly the first 3 changed fields are listed.\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Fatalf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	noContents(t, r)
	if got := ic.callList(); !reflect.DeepEqual(got, []string{previewRoute, importRoute}) {
		t.Fatalf("calls = %v", got)
	}

	// Nothing new and nothing changed: no import.
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["new"], p["unchanged"] = 0, 3
		return http.StatusOK, p
	}
	r = runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.csv", memberCSV))
	if r.code != 0 || !strings.Contains(r.stdout, "no new or changed members") || len(ic.callList()) != 3 {
		t.Fatalf("result = %+v, calls %v", r, ic.callList())
	}
}

// --sheet sends the index from 0; the preview names the sheet read by
// number, never by name, and only if there are several (acceptance 6).
func TestImportSheet(t *testing.T) {
	configDir(t)
	ic := newImportCore(t)
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["format"], p["sheets"], p["sheet"] = "ods", []string{"Aktive Mitglieder", "Erika Musterfrau"}, 1
		return http.StatusOK, p
	}
	path := importFile(t, "liste.ods", "PK\x03\x04ods")
	r := runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--sheet", "2", "--dry-run")
	if r.code != 0 || !strings.HasPrefix(r.stderr, "Sheet 2 of 2 read; --sheet chooses another.\n") {
		t.Fatalf("result = %+v", r)
	}
	noContents(t, r)
	if strings.Contains(r.stderr, "Aktive") {
		t.Fatalf("stderr names a sheet:\n%s", r.stderr)
	}
	if req := ic.reqs[previewRoute][0]; !maps.Equal(req.fields, map[string]string{"sheet": "1"}) || req.file != "PK\x03\x04ods" {
		t.Fatalf("request = %+v", req)
	}

	// Without --sheet the core reads the first; the hint says so.
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["sheets"], p["sheet"] = []string{"Aktive Mitglieder", "Erika Musterfrau", "x"}, 0
		return http.StatusOK, p
	}
	r = runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--dry-run")
	if r.code != 0 || !strings.HasPrefix(r.stderr, "Sheet 1 of 3 read; --sheet chooses another.\n") {
		t.Fatalf("result = %+v", r)
	}
	if req := ic.reqs[previewRoute][1]; len(req.fields) != 0 {
		t.Fatalf("request = %+v", req)
	}
	// One sheet: no hint.
	ic.preview = func(m map[string]string) (int, any) {
		p := previewOf(m, 0)
		p["sheets"] = []string{"Aktive Mitglieder"}
		return http.StatusOK, p
	}
	if r = runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", path, "--dry-run"); r.code != 0 || strings.Contains(r.stderr, "Sheet") {
		t.Fatalf("result = %+v", r)
	}

	// A CSV file has no sheets: refused before anything is sent.
	before := len(ic.callList())
	r = runCLI(t, map[string]string{"VOS_URL": ic.srv.URL}, "", "import", "members", "--file", importFile(t, "m.csv", memberCSV), "--sheet", "1")
	if r.code != 2 || !strings.Contains(r.stderr, "--sheet is for XLSX and ODS files only") || len(ic.callList()) != before {
		t.Fatalf("csv: %+v, calls %v", r, ic.callList())
	}
}

func TestPrintable(t *testing.T) {
	if got := printable("Name\x1b[31m\u0085\ufffdü\u202eA\u2066\u200f"); got != "Name?[31m??ü?A??" {
		t.Fatalf("printable = %q", got)
	}
}
