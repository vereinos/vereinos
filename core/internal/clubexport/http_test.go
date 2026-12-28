package clubexport

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

const membersPath = Prefix + "/members"

func TestAccess(t *testing.T) {
	e := newEnv(t, 0)
	e.add("Anna", "Abel", "2020-01-01", "")
	q := "?format=csv&columns=given_name"
	cases := []struct {
		name    string
		account string
		fresh   bool
		method  string
		path    string
		status  int
		code    string
	}{
		{"download without session", "", true, "GET", membersPath + q, 401, "unauthenticated"},
		{"check without session", "", true, "GET", membersPath + "/check" + q, 401, "unauthenticated"},
		{"wizard without session", "", true, "GET", Prefix + "/wizard", 401, "unauthenticated"},
		{"download without right", other, true, "GET", membersPath + q, 403, "forbidden"},
		{"check without right", other, true, "GET", membersPath + "/check" + q, 403, "forbidden"},
		{"wizard without right", other, true, "GET", Prefix + "/wizard", 403, "forbidden"},
		{"delete wizard without right", other, true, "DELETE", Prefix + "/wizard", 403, "forbidden"},
		{"download without fresh session", reader, false, "GET", membersPath + q, 403, "reauth_required"},
		{"check without fresh session", reader, false, "GET", membersPath + "/check" + q, 403, "reauth_required"},
		{"download", reader, true, "GET", membersPath + q, 200, ""},
		{"check", reader, true, "GET", membersPath + "/check" + q, 204, ""},
		// The wizard state needs no fresh session: it holds no data.
		{"wizard without fresh session", reader, false, "GET", Prefix + "/wizard", 200, ""},
		{"delete wizard without fresh session", reader, false, "DELETE", Prefix + "/wizard", 204, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := e.do(c.account, c.fresh, c.method, c.path, "")
			if rec.Code != c.status || (c.code != "" && !strings.Contains(rec.Body.String(), `"error":"`+c.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
			if c.status != 200 || c.path == Prefix+"/wizard" {
				if strings.Contains(rec.Body.String(), "Abel") {
					t.Fatalf("data in %s", rec.Body)
				}
			}
		})
	}
}

func TestCSVDownload(t *testing.T) {
	e := newEnv(t, 2)
	e.add("Bert", "Abel", "2020-01-01", "")
	e.add("Anna", "Becker", "2018-03-04", "2021-06-30")
	e.add("Carl", "Cramer", "2019-01-01", "2099-12-31") // notice to a date: still active
	e.add("Anna", "Abel", "2020-01-01", "")

	cases := []struct {
		status string
		want   string
	}{
		{"active", "Abel;Anna\r\nAbel;Bert\r\nCramer;Carl\r\n"},
		{"left", "Becker;Anna\r\n"},
		{"all", "Abel;Anna\r\nAbel;Bert\r\nBecker;Anna\r\nCramer;Carl\r\n"},
	}
	for _, c := range cases {
		t.Run(c.status, func(t *testing.T) {
			rec := e.do(admin, true, "GET", membersPath+"?format=csv&columns=family_name,given_name&status="+c.status+"&sep=%3B", "")
			if rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if got, want := rec.Body.String(), "\ufefffamily_name;given_name\r\n"+c.want; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			h := rec.Header()
			if h.Get("Content-Type") != "text/csv; charset=utf-8" || h.Get("Content-Disposition") != `attachment; filename="members-2026-11-09.csv"` ||
				h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
				t.Fatalf("headers = %v", h)
			}
		})
	}
}

func TestDownloadHeaders(t *testing.T) {
	e := newEnv(t, 0)
	for _, c := range []struct{ format, ext, ctype string }{
		{"xlsx", "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"csv", "csv", "text/csv; charset=utf-8"},
		{"json", "json", "application/json; charset=utf-8"},
		{"vcard", "vcf", "text/vcard; charset=utf-8"},
	} {
		rec := e.do(admin, true, "GET", membersPath+"?format="+c.format+"&columns=given_name", "")
		if rec.Code != 200 || rec.Header().Get("Content-Type") != c.ctype ||
			rec.Header().Get("Content-Disposition") != `attachment; filename="members-2026-11-09.`+c.ext+`"` {
			t.Errorf("%s: %d %v", c.format, rec.Code, rec.Header())
		}
	}
}

func TestInvalidParameters(t *testing.T) {
	e := newEnv(t, 0)
	e.add("Anna", "Abel", "2020-01-01", "")
	cases := []struct{ query, field, code string }{
		{"columns=given_name", "format", CodeRequired},
		{"format=xls&columns=given_name", "format", CodeUnknown},
		{"format=csv&columns=rights", "columns", CodeUnknown},
		{"format=csv&columns=email", "columns", CodeDisabled},
		{"format=csv&columns=birth_date", "columns", CodeUnknown},
		{"format=csv", "columns", CodeRequired},
		{"format=csv&columns=", "columns", CodeRequired},
		{"format=csv&columns=given_name,,id", "columns", CodeEmpty},
		{"format=csv&columns=given_name,", "columns", CodeEmpty},
		{"format=csv&columns=id,id", "columns", CodeDuplicate},
		{"format=csv&columns=id,given_name,family_name,joined_on,left_on,status,id", "columns", CodeDuplicate},
		{"format=csv&columns=given_name&sep=|", "sep", CodeUnknown},
		{"format=csv&columns=given_name&sep=%3B%3B", "sep", CodeUnknown},
		{"format=csv&columns=given_name&status=gone", "status", CodeUnknown},
		{"format=csv&format=json&columns=given_name", "format", CodeRepeated},
		{"format=csv&columns=given_name&columns=id", "columns", CodeRepeated},
		{"format=CSV&columns=given_name", "format", CodeUnknown},
		{"format=csv&columns=Given_Name", "columns", CodeUnknown},
		// An unencoded ";" breaks the query; it must not fall back to ",".
		{"format=csv&columns=given_name&sep=;", "query", CodeInvalid},
		{"format=csv&columns=given_name&sep=%ZZ", "query", CodeInvalid},
	}
	for _, c := range cases {
		for _, path := range []string{membersPath, membersPath + "/check"} {
			t.Run(path+"?"+c.query, func(t *testing.T) {
				rec := e.do(admin, true, "GET", path+"?"+c.query, "")
				want := fmt.Sprintf(`"%s":"%s"`, c.field, c.code)
				if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"error":"invalid"`) || !strings.Contains(rec.Body.String(), want) {
					t.Fatalf("got %d %s, want 400 with %s", rec.Code, rec.Body, want)
				}
			})
		}
	}
	if n := len(e.entries(ActionMembers)); n != 0 {
		t.Fatalf("%d audit entries for refused requests", n)
	}
}

func TestAuditEntry(t *testing.T) {
	e := newEnv(t, 0)
	m := e.add("Zebulon", "Quirinius", "2020-01-01", "")
	e.add("Xanthippe", "Ottokar", "2020-01-01", "2021-01-01")

	if rec := e.do(admin, true, "GET", membersPath+"/check?format=json&columns=id,given_name", ""); rec.Code != 204 {
		t.Fatalf("check: %d", rec.Code)
	}
	if n := len(e.entries(ActionMembers)); n != 0 {
		t.Fatalf("check wrote %d entries", n)
	}
	if rec := e.do(admin, true, "GET", membersPath+"?format=json&columns=id,given_name&status=all", ""); rec.Code != 200 {
		t.Fatalf("download: %d", rec.Code)
	}
	recs := e.entries(ActionMembers)
	if len(recs) != 1 {
		t.Fatalf("%d entries, want 1", len(recs))
	}
	r := recs[0]
	if r.Actor.Type != "user" || r.Actor.ID != admin || r.Target.Type != "" {
		t.Fatalf("entry = %+v", r)
	}
	want := map[string]string{"format": "json", "columns": "id,given_name", "status": "all", "count": "2"}
	if fmt.Sprint(r.Details) != fmt.Sprint(want) {
		t.Fatalf("details = %v, want %v", r.Details, want)
	}
	for _, v := range r.Details {
		if strings.Contains(v, m.ID) || strings.Contains(v, "Zebulon") {
			t.Fatalf("details hold personal data: %v", r.Details)
		}
	}
	e.do(admin, true, "GET", membersPath+"?format=vcard&columns=given_name", "")
	if recs := e.entries(ActionMembers); len(recs) != 2 || recs[1].Details["count"] != "1" || recs[1].Details["status"] != "active" {
		t.Fatalf("second entry = %+v", recs)
	}
}

// Ten thousand members are read in pages and all of them are written.
func TestManyMembersInPages(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	tx, err := e.st.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10_000 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (?, 'A', ?, '2020-01-01', NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
			fmt.Sprintf("%08x-0000-4000-8000-000000000000", i), fmt.Sprintf("N%05d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rec := e.do(admin, true, "GET", membersPath+"?format=csv&columns=family_name", "")
	lines := strings.Split(strings.TrimSuffix(rec.Body.String(), "\r\n"), "\r\n")
	if rec.Code != 200 || len(lines) != 10_001 {
		t.Fatalf("%d, %d lines", rec.Code, len(lines))
	}
	for i, l := range lines[1:] {
		if l != fmt.Sprintf("N%05d", i) {
			t.Fatalf("line %d = %q", i+1, l)
		}
	}
	if pages := e.counted.lists; pages < 10_000/members.MaxLimit {
		t.Fatalf("%d reads, want one page of at most %d per read", pages, members.MaxLimit)
	}
	if got := e.entries(ActionMembers)[0].Details["count"]; got != "10000" {
		t.Fatalf("count = %s", got)
	}
}

// Not parallel: newEnv gives the service its own logger, and the members
// service logs through the default one.
func TestLogsHoldNoPersonalData(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	e := newEnv(t, 1)
	a := e.add("Zebulon", "Quirinius", "2020-01-01", "")
	b := e.add("Xanthippe", "Ottokar", "2020-01-01", "2021-01-01")
	for _, path := range []string{
		membersPath + "?format=csv&columns=id,given_name,family_name&status=all",
		membersPath + "?format=json&columns=id,given_name,family_name&status=all",
		membersPath + "?format=vcard&columns=id&status=all",
		membersPath + "/check?format=csv&columns=Zebulon",
		membersPath + "?format=Quirinius&columns=" + a.ID,
	} {
		e.do(admin, true, "GET", path, "")
	}
	e.do(admin, true, "PUT", Prefix+"/wizard", `{"kind":"members","step":1,"columns":["Zebulon"],"status":"active","format":"csv","sep":","}`)

	// A read that fails half way breaks the answer and logs no member.
	failing := &fakeMembers{list: []members.Member{{ID: a.ID, GivenName: "Zebulon", FamilyName: "Quirinius", JoinedOn: "2020-01-01"}}, failAt: 1}
	s, err := New(Options{Store: e.st, Members: failing, Roles: e.roles, Calendar: e.cal, Audit: e.log, PageSize: 1, Logger: slog.New(slog.NewTextHandler(e.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(s, e.auth, e.auth)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", membersPath+"?format=csv&columns=given_name", nil)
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
	if !strings.Contains(all, "download incomplete") {
		t.Fatalf("the failure is not logged: %s", all)
	}
	for _, secret := range []string{"Zebulon", "Quirinius", "Xanthippe", "Ottokar", a.ID, b.ID} {
		if strings.Contains(all, secret) {
			t.Fatalf("logs hold %q:\n%s", secret, all)
		}
	}
}

func TestWizardAPI(t *testing.T) {
	e := newEnv(t, 0)
	path := Prefix + "/wizard"
	valid := `{"kind":"members","step":1,"columns":["family_name","given_name"],"status":"left","format":"csv","sep":";"}`

	if rec := e.do(reader, false, "GET", path, ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("no state: %d %s", rec.Code, rec.Body)
	}
	rec := e.do(reader, false, "PUT", path, valid)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != valid {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(reader, false, "GET", path, ""); strings.TrimSpace(rec.Body.String()) != valid {
		t.Fatalf("get: %s", rec.Body)
	}
	// Each account has its own.
	if rec := e.do(admin, false, "GET", path, ""); strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("other account sees %s", rec.Body)
	}
	// No columns yet is a state too.
	if rec := e.do(admin, false, "PUT", path, `{"kind":"members","step":1,"columns":[],"status":"all","format":"vcard","sep":","}`); rec.Code != 200 {
		t.Fatalf("empty columns: %d %s", rec.Code, rec.Body)
	}

	bad := []struct{ name, body, code string }{
		{"unknown field", `{"kind":"members","step":1,"columns":[],"status":"all","format":"csv","sep":",","name":"Anna"}`, "invalid_body"},
		{"unknown column", `{"kind":"members","step":1,"columns":["birth_date"],"status":"all","format":"csv","sep":","}`, `"columns":"unknown"`},
		{"repeated column", `{"kind":"members","step":1,"columns":["id","id"],"status":"all","format":"csv","sep":","}`, `"columns":"duplicate"`},
		{"unknown kind", `{"kind":"other","step":1,"columns":[],"status":"all","format":"csv","sep":","}`, `"kind":"unknown"`},
		{"step too far", `{"kind":"members","step":3,"columns":[],"status":"all","format":"csv","sep":","}`, `"step":"unknown"`},
		{"negative step", `{"kind":"members","step":-1,"columns":[],"status":"all","format":"csv","sep":","}`, `"step":"unknown"`},
		{"unknown format", `{"kind":"members","step":1,"columns":[],"status":"all","format":"xls","sep":","}`, `"format":"unknown"`},
		{"unknown sep", `{"kind":"members","step":1,"columns":[],"status":"all","format":"csv","sep":"|"}`, `"sep":"unknown"`},
		{"unknown status", `{"kind":"members","step":1,"columns":[],"status":"gone","format":"csv","sep":","}`, `"status":"unknown"`},
		{"missing fields", `{"kind":"members"}`, `"invalid"`},
		{"two objects", valid + valid, "invalid_body"},
		{"not JSON", `kind=members`, "invalid_body"},
		{"too large", `{"kind":"members","step":1,"columns":[],"status":"all","format":"csv","sep":","` + strings.Repeat(" ", MaxWizardState) + `}`, "too_large"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			rec := e.do(reader, false, "PUT", path, c.body)
			if rec.Code != 400 || !strings.Contains(rec.Body.String(), c.code) {
				t.Fatalf("got %d %s, want 400 %s", rec.Code, rec.Body, c.code)
			}
		})
	}
	// Refused writes keep the old state.
	if rec := e.do(reader, false, "GET", path, ""); strings.TrimSpace(rec.Body.String()) != valid {
		t.Fatalf("state after refused writes: %s", rec.Body)
	}

	r := httptest.NewRequest("PUT", path, strings.NewReader(valid))
	r.Header.Set("X-Test-Account", reader)
	r.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: %d", rec.Code)
	}

	if rec := e.do(reader, false, "DELETE", path, ""); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := e.do(reader, false, "DELETE", path, ""); rec.Code != 204 {
		t.Fatalf("delete again: %d", rec.Code)
	}
	if rec := e.do(reader, false, "GET", path, ""); strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("after delete: %s", rec.Body)
	}
}

func TestWizardRetention(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	state := WizardState{Kind: KindMembers, Step: 2, Columns: []string{"id"}, Status: "all", Format: "json", Sep: ","}
	for _, id := range []string{admin, reader, other} {
		if _, err := e.s.SaveWizard(ctx, id, state); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		var n int
		if err := e.st.DB().QueryRow(`SELECT count(*) FROM export_wizard`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	e.now = e.now.Add(WizardTTL - time.Second)
	if w, err := e.s.Wizard(ctx, admin); err != nil || w == nil || w.Step != 2 {
		t.Fatalf("just before the end: %v %v", w, err)
	}
	if n, err := e.s.Purge(ctx); err != nil || n != 0 {
		t.Fatalf("purge before the end: %d %v", n, err)
	}

	// After 90 days, reading deletes the state of the account ...
	e.now = e.now.Add(2 * time.Second)
	if w, err := e.s.Wizard(ctx, admin); err != nil || w != nil {
		t.Fatalf("after the end: %v %v", w, err)
	}
	if n := count(); n != 2 {
		t.Fatalf("%d rows after reading, want 2", n)
	}
	// ... and the purge, which runs at every start, those of the others.
	if n, err := e.s.Purge(ctx); err != nil || n != 2 || count() != 0 {
		t.Fatalf("purge: %d %v, %d rows left", n, err, count())
	}
}

func TestWizardGoesWithTheAccount(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	state := WizardState{Kind: KindMembers, Step: 0, Columns: []string{"id"}, Status: "all", Format: "json", Sep: ","}
	for _, id := range []string{admin, reader} {
		if _, err := e.s.SaveWizard(ctx, id, state); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.st.DB().Exec(`DELETE FROM accounts WHERE id = ?`, reader); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM export_wizard WHERE account_id = ?`, reader).Scan(&n); err != nil || n != 0 {
		t.Fatalf("state of the deleted account: %d %v", n, err)
	}
	if w, err := e.s.Wizard(ctx, admin); err != nil || w == nil {
		t.Fatalf("state of the other account: %v %v", w, err)
	}
}

func TestBrokenStateIsDropped(t *testing.T) {
	e := newEnv(t, 0)
	if _, err := e.st.DB().Exec(`INSERT INTO export_wizard (account_id, state, updated_at) VALUES (?, '{"kind":"other"}', ?)`, admin, e.now.UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if w, err := e.s.Wizard(context.Background(), admin); err != nil || w != nil {
		t.Fatalf("broken state: %v %v", w, err)
	}
	ex, err := ExportOf(context.Background(), e.st, admin)
	if err != nil || ex != nil {
		t.Fatalf("export after dropping: %v %v", ex, err)
	}
}

func TestExportOf(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	if ex, err := ExportOf(ctx, e.st, admin); err != nil || ex != nil {
		t.Fatalf("without state: %v %v", ex, err)
	}
	if _, err := e.s.SaveWizard(ctx, admin, WizardState{Kind: KindMembers, Step: 1, Columns: []string{"id"}, Status: "all", Format: "json", Sep: ","}); err != nil {
		t.Fatal(err)
	}
	ex, err := ExportOf(ctx, e.st, admin)
	if err != nil || ex == nil || ex.UpdatedAt != "2026-11-09T10:00:00Z" || !strings.Contains(string(ex.State), `"step":1`) {
		t.Fatalf("export = %+v %v", ex, err)
	}
}

func TestDeskSource(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	src := e.s.DeskSource(e.auth)
	if src.Key() != DeskSourceKey || src.Section() != "wizards" {
		t.Fatalf("source = %s %s", src.Key(), src.Section())
	}
	state := WizardState{Kind: KindMembers, Step: 1, Columns: []string{"id"}, Status: "all", Format: "json", Sep: ","}
	for _, id := range []string{reader, other} {
		if _, err := e.s.SaveWizard(ctx, id, state); err != nil {
			t.Fatal(err)
		}
	}
	items := func(account string) string {
		t.Helper()
		got, err := src.Items(ctx, deskRequest(account))
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%+v", got)
	}
	if got := items(reader); !strings.Contains(got, "ID:export") || !strings.Contains(got, "URL:/verwaltung/export") {
		t.Fatalf("items = %s", got)
	}
	// Without a state, and without the right even with one, nothing.
	if got := items(admin); got != "[]" {
		t.Fatalf("without state: %s", got)
	}
	if got := items(other); got != "[]" {
		t.Fatalf("without right: %s", got)
	}
	got, _ := src.Items(ctx, deskRequest(reader))
	if got[0].Step.Done != 1 || got[0].Step.Total != 3 || got[0].Title.Key != "export.title" || got[0].Text.Key != "export.text" {
		t.Fatalf("item = %+v %+v", got[0], *got[0].Step)
	}
}

func TestNew(t *testing.T) {
	st := storetest.New(t)
	for _, o := range []Options{{}, {Store: st}, {Store: st, Members: &fakeMembers{}}, {Store: st, Members: &fakeMembers{}, Roles: &fakeRoles{}}, {Store: st, Members: &fakeMembers{}, Audit: nopAudit{}}} {
		if _, err := New(o); err == nil {
			t.Errorf("New(%+v) accepted", o)
		}
	}
	if _, err := NewHandler(nil, testAuth{}, testAuth{}); err == nil {
		t.Error("NewHandler without service")
	}
	s := newFakeService(t, nil, 0)
	if s.pageSize != members.MaxLimit {
		t.Errorf("page size = %d", s.pageSize)
	}
	// Without a calendar the service serves the desk and the purge only.
	if _, err := NewHandler(s, testAuth{}, testAuth{}); err == nil {
		t.Error("NewHandler without calendar")
	}
	s.calendar = newEnv(t, 0).cal
	if _, err := NewHandler(s, testAuth{}, nil); err == nil {
		t.Error("NewHandler without authorizer")
	}
	if _, err := NewHandler(s, nil, testAuth{}); err == nil {
		t.Error("NewHandler without identifier")
	}
	if _, err := NewHandler(s, testAuth{}, testAuth{}); err != nil {
		t.Errorf("NewHandler: %v", err)
	}
}

func deskRequest(account string) desk.Request {
	return desk.Request{AccountID: account, Now: time.Now(), Location: time.UTC}
}

// Without lang, or with en, the header holds the keys, so scripts keep
// working; de gives German headers in CSV and XLSX and leaves the rest.
func TestMemberHeaders(t *testing.T) {
	e := newEnv(t, 0)
	e.add("Erika", "Muster", "2020-01-01", "")
	const query = "&columns=given_name,joined_on,status,id"
	get := func(q string) string {
		t.Helper()
		rec := e.do(admin, true, "GET", membersPath+"?format="+q+query, "")
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	plain := get("csv")
	if !strings.HasPrefix(plain, "\ufeffgiven_name,joined_on,status,id\r\nErika,2020-01-01,active,") {
		t.Fatalf("without lang: %q", plain)
	}
	if get("csv&lang=en") != plain {
		t.Error("lang=en differs")
	}
	_, rest, _ := strings.Cut(plain, "\r\n")
	if got := get("csv&lang=de"); got != "\ufeffVorname,Eintritt,Status,VereinOS-Kennung\r\n"+rest {
		t.Errorf("lang=de: %q", got)
	}
	if get("json&lang=de") != get("json") || get("vcard&lang=de") != get("vcard") {
		t.Error("JSON or vCard changed with lang")
	}
	for _, r := range e.entries(ActionMembers) {
		if _, ok := r.Details["lang"]; ok {
			t.Fatal("the audit entry names the language")
		}
	}
	if rec := e.do(admin, true, "GET", membersPath+"?format=csv&lang=fr"+query, ""); rec.Code != 400 {
		t.Errorf("lang=fr: %d", rec.Code)
	}
}
