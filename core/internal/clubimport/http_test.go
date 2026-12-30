package clubimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/clubexport"
	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/sdk/vostable"
)

const (
	previewPath = Prefix + "/members/preview"
	importPath  = Prefix + "/members"
)

// register lists the members as "given family joined left status".
func (e *env) register() []string {
	e.t.Helper()
	all, err := e.members.List(context.Background(), members.ListOptions{Status: members.StatusAll})
	if err != nil {
		e.t.Fatal(err)
	}
	out := []string{}
	for _, m := range all {
		out = append(out, strings.Join([]string{m.GivenName, m.FamilyName, m.JoinedOn, m.LeftOn, string(e.members.Status(m))}, " "))
	}
	return out
}

// importFile previews f and imports it with the digest of the preview.
func (e *env) importFile(f form) *httptest.ResponseRecorder {
	e.t.Helper()
	f.digest = e.preview(f).Digest
	return e.post(importPath, f)
}

// noRoles is an empty role source; the round trip exports only members.
type noRoles struct{}

func (noRoles) ListRoles(context.Context) ([]roles.Role, error) { return nil, nil }
func (noRoles) ListAssignments(context.Context, int, int) ([]roles.Assignment, error) {
	return nil, nil
}
func (noRoles) CountAssignments(context.Context) (int, error) { return 0, nil }

// noCalendar is an empty calendar; the round trip exports only members.
type noCalendar struct{}

func (noCalendar) ClubEvents(context.Context, string, int, func(calendar.Event) error) error {
	return nil
}
func (noCalendar) CountClubEvents(context.Context, string) (int, error) { return 0, nil }
func (noCalendar) NewICS(io.Writer) *calendar.ICS                       { return nil }
func (noCalendar) Location(string) *time.Location                       { return time.UTC }

// export returns the member list as the export writes it in format
// (query value, e.g. "xlsx" or "csv&sep=%3B"), with every column but
// groups, which needs core.groups.read and is not imported, and the
// optional fields that are turned off, and every
// member.
func (e *env) export(format string) string {
	e.t.Helper()
	exp, err := clubexport.New(clubexport.Options{Store: e.st, Members: e.members, Roles: noRoles{}, Calendar: noCalendar{}, Audit: e.log})
	if err != nil {
		e.t.Fatal(err)
	}
	h, err := clubexport.NewHandler(exp, e.auth, e.auth)
	if err != nil {
		e.t.Fatal(err)
	}
	kind, _ := clubexport.KindOf(clubexport.KindMembers)
	cfg, err := e.members.Fields(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	cols := slices.DeleteFunc(slices.Clone(kind.Columns), func(c string) bool {
		return c == "groups" || slices.Contains(members.ImportOptional, c) && !cfg.Has(c)
	})
	r := httptest.NewRequest("GET", clubexport.Prefix+"/members?format="+format+"&status=all&columns="+strings.Join(cols, ","), nil)
	r.Header.Set("X-Test-Account", admin)
	r.Header.Set("X-Test-Fresh", "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 200 {
		e.t.Fatalf("export: %d", rec.Code)
	}
	return rec.Body.String()
}

// A file of the own export, CSV or XLSX, imports into an empty register
// with the same names, dates and status.
func TestRoundTripWithExport(t *testing.T) {
	src := newEnv(t)
	left, future := year(-1)+"-06-30", year(1)+"-03-31"
	src.add("Erika", "Muster", "2020-01-01", "")
	src.add("Jürgen", "Müller-Lüdenscheidt", "2019-05-17", left)
	src.add("-Anna", "=Formel", "2021-02-03", future)
	src.add("Max", "Muster, Dr.", "2018-12-31", "")
	for _, format := range []string{"csv&sep=%3B", "csv&sep=%2C", "xlsx"} {
		t.Run(format, func(t *testing.T) {
			file := src.export(format)

			dst := newEnv(t)
			p := dst.preview(form{file: file})
			if len(p.Missing) != 0 || p.New != 4 || p.UnknownID != 4 || p.Invalid != 0 || len(p.Mapping) != 6 || (p.Sep == "") != (format == "xlsx") {
				t.Fatalf("preview: %+v", p)
			}
			rec := dst.post(importPath, form{file: file, digest: p.Digest})
			if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":4,"updated":0,"skipped":0}` {
				t.Fatalf("import: %d %s", rec.Code, rec.Body)
			}
			if got, want := dst.register(), src.register(); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("register after import:\n%q\nwant\n%q", got, want)
			}
			// Imported again, everything is skipped: the ids of the file are
			// not those of the new members, name and joining date are.
			if rec := dst.importFile(form{file: file}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":0,"updated":0,"skipped":4}` {
				t.Fatalf("second import: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// An XLSX file goes through preview and import like a CSV file: lines are
// the row numbers of the sheet, the separator is empty and ignored.
func TestXLSXUpload(t *testing.T) {
	e := newEnv(t)
	rows := (`<row r="2"><c t="inlineStr"><is><t>Vorname</t></is></c><c t="inlineStr"><is><t>Nachname</t></is></c><c t="inlineStr"><is><t>Eintritt</t></is></c></row>` +
		`<row r="4"><c t="inlineStr"><is><t>Erika</t></is></c><c t="inlineStr"><is><t>Muster</t></is></c><c s="1"><v>43831</v></c></row>` +
		`<row r="9"><c t="inlineStr"><is><t>Max</t></is></c><c t="inlineStr"><is><t>Muster</t></is></c><c t="inlineStr"><is><t>31.02.2024</t></is></c></row>`)
	p := e.preview(form{file: xlsxFile(t, sheet{"M", rows}), sep: ptr(",")})
	if p.Sep != "" || p.New != 1 || p.Invalid != 1 || len(p.Errors) != 1 || p.Errors[0].Line != 9 || p.Errors[0].Field != FieldJoinedOn {
		t.Fatalf("preview: %+v", p)
	}
	if fmt.Sprint(p.Sample) != "[[Erika Muster 2020-01-01] [Max Muster 31.02.2024]]" {
		t.Fatalf("sample: %q", p.Sample)
	}

	file := xlsxFile(t, sheet{"M", strings.Replace(rows, "31.02.2024", "29.02.2024", 1)})
	if rec := e.importFile(form{file: file}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":2,"updated":0,"skipped":0}` {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if got := e.register(); fmt.Sprint(got) != "[Erika Muster 2020-01-01  active Max Muster 2024-02-29  active]" {
		t.Fatalf("register: %q", got)
	}

	// Limits as with CSV, and a broken file names only its code.
	var big bytes.Buffer
	zw := zip.NewWriter(&big)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "x", Method: zip.Store})
	_, _ = w.Write(make([]byte, vostable.MaxFileSize))
	_ = zw.Close()
	if rec := e.post(previewPath, form{file: big.String()}); rec.Code != http.StatusRequestEntityTooLarge || errorCode(t, rec) != "too_large" {
		t.Fatalf("large: %d %s", rec.Code, rec.Body)
	}
	var many strings.Builder
	many.WriteString(`<row><c t="inlineStr"><is><t>Vorname</t></is></c></row>`)
	for range vostable.MaxRows + 1 {
		many.WriteString(`<row><c t="inlineStr"><is><t>Erika</t></is></c></row>`)
	}
	if rec := e.post(previewPath, form{file: xlsxFile(t, sheet{"M", many.String()})}); rec.Code != 422 || errorCode(t, rec) != vostable.CodeTooManyRows {
		t.Fatalf("rows: %d %s", rec.Code, rec.Body)
	}
	broken := xlsxFile(t, sheet{"M", xlsxRow("Erika Muster", num("Erika"))})
	for _, path := range []string{previewPath, importPath} {
		if rec := e.post(path, form{file: broken}); rec.Code != 422 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid_xlsx"}` {
			t.Fatalf("%s broken: %d %s", path, rec.Code, rec.Body)
		}
	}
}

// A file with one bad row: the preview names line, field and code, the
// import answers 422, the register stays as it was (acceptance 4).
func TestInvalidRowBlocksImport(t *testing.T) {
	e := newEnv(t)
	file := "Vorname;Nachname;Eintritt\nErika;Muster;01.01.2020\nMax;Muster;31.02.2024\n"
	p := e.preview(form{file: file})
	if p.Invalid != 1 || p.New != 1 || len(p.Errors) != 1 {
		t.Fatalf("preview: %+v", p)
	}
	if got := p.Errors[0]; got.Line != 3 || got.Field != "joined_on" || got.Code != members.CodeInvalidDate || fmt.Sprint(got.Cells) != "[Max Muster 31.02.2024]" {
		t.Fatalf("error: %+v", got)
	}
	before := e.snapshot()
	rec := e.post(importPath, form{file: file, digest: p.Digest})
	if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_rows" {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before {
		t.Fatal("refused import changed the store")
	}
}

// An insert that fails half way rolls everything back: no member, no
// import.members (acceptance 5).
func TestFailureRollsBack(t *testing.T) {
	e := newEnv(t)
	if _, err := e.st.DB().Exec(`CREATE TRIGGER test_fail_import BEFORE INSERT ON members WHEN NEW.given_name = 'Boom' BEGIN SELECT RAISE(ABORT, 'test: insert fails'); END`); err != nil {
		t.Fatal(err)
	}
	before := e.snapshot()
	rec := e.importFile(form{file: "Vorname;Nachname;Eintritt\nErika;Muster;2020-01-01\nBoom;Muster;2020-01-01\nMax;Muster;2020-01-01\n"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before || len(e.entries(ActionMembers)) != 0 {
		t.Fatal("failed import left members or entries")
	}
}

// A row that is in the register is skipped and counted; one twice in the
// file is an error (acceptance 6).
func TestDuplicates(t *testing.T) {
	e := newEnv(t)
	e.add("Erika", "Muster", "2020-01-01", "")
	rec := e.importFile(form{file: "Vorname;Nachname;Eintritt\nERIKA;muster;01.01.2020\nMax;Muster;2020-01-01\n"})
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":1,"updated":0,"skipped":1}` {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if got := e.register(); len(got) != 2 {
		t.Fatalf("register: %q", got)
	}
	p := e.preview(form{file: "Vorname;Nachname;Eintritt\nAnna;Muster;2020-01-01\nanna ;Muster;2020-01-01\n"})
	if p.Invalid != 1 || p.Errors[0].Line != 3 || p.Errors[0].Code != members.CodeDuplicateInFile {
		t.Fatalf("preview: %+v", p)
	}
}

// Limits of the file (acceptance 7).
func TestLimits(t *testing.T) {
	e := newEnv(t)
	header := "Vorname;Nachname;Eintritt\n"
	big := header + strings.Repeat("x", vostable.MaxFileSize-len(header)+1)
	for _, path := range []string{previewPath, importPath} {
		if rec := e.post(path, form{file: big}); rec.Code != http.StatusRequestEntityTooLarge || errorCode(t, rec) != "too_large" {
			t.Fatalf("%s with %d bytes: %d %s", path, len(big), rec.Code, rec.Body)
		}
	}
	// Exactly the limit is read (and is no valid CSV here).
	if rec := e.post(previewPath, form{file: big[:len(big)-1]}); rec.Code == http.StatusRequestEntityTooLarge {
		t.Fatal("a file of exactly vostable.MaxFileSize was refused as too large")
	}
	rows := header + strings.Repeat("Erika;Muster;2020-01-01\n", vostable.MaxRows+1)
	if rec := e.post(previewPath, form{file: rows}); rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != vostable.CodeTooManyRows {
		t.Fatalf("%d rows: %d %s", vostable.MaxRows+1, rec.Code, rec.Body)
	}
	if rec := e.post(previewPath, form{file: strings.Repeat("a;", vostable.MaxColumns) + "b\n"}); rec.Code != 422 || errorCode(t, rec) != vostable.CodeTooManyColumns {
		t.Fatalf("columns: %d %s", rec.Code, rec.Body)
	}
	if rec := e.post(previewPath, form{file: "a;b\nx;\"y\n"}); rec.Code != 422 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid_csv","fields":{"line":"2"}}` {
		t.Fatalf("broken quote: %d %s", rec.Code, rec.Body)
	}
	p := e.preview(form{file: header + strings.Repeat("ä", MaxCell+1) + ";Muster;2020-01-01\n"})
	if p.Invalid != 1 || p.Errors[0].Code != CodeCellTooLong || p.Errors[0].Line != 2 {
		t.Fatalf("long cell: %+v", p)
	}
}

// Rights, fresh session and digest (acceptance 8).
func TestAccess(t *testing.T) {
	e := newEnv(t)
	file := "Vorname;Nachname;Eintritt\nErika;Muster;2020-01-01\n"
	for _, tt := range []struct {
		account string
		fresh   bool
		method  string
		path    string
		status  int
		code    string
	}{
		{"", true, "POST", previewPath, 401, "unauthenticated"},
		{reader, true, "POST", previewPath, 403, "forbidden"},
		{other, true, "POST", importPath, 403, "forbidden"},
		{reader, false, "GET", Prefix + "/wizard", 403, "forbidden"},
		{admin, false, "POST", importPath, 403, "reauth_required"},
		{admin, false, "POST", previewPath, 200, ""},
	} {
		body, ct := form{file: file}.body(t)
		rec := e.send(tt.account, tt.fresh, tt.method, tt.path, body, ct)
		if rec.Code != tt.status || (tt.code != "" && errorCode(t, rec) != tt.code) {
			t.Errorf("%s %s as %q: %d %s, want %d %s", tt.method, tt.path, tt.account, rec.Code, rec.Body, tt.status, tt.code)
		}
	}
	p := e.preview(form{file: file})
	before := e.snapshot()
	for name, f := range map[string]form{
		"no digest":       {file: file},
		"other digest":    {file: file, digest: strings.Repeat("0", 64)},
		"file changed":    {file: strings.Replace(file, "Erika", "Erik", 1), digest: p.Digest},
		"mapping changed": {file: file, digest: p.Digest, mapping: `{"given_name":"Nachname","family_name":"Vorname","joined_on":"Eintritt"}`},
	} {
		if rec := e.post(importPath, f); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if e.snapshot() != before {
		t.Fatal("refused imports changed the store")
	}
	// The same file with another separator detection and an explicit
	// mapping equal to the suggestion keeps the digest.
	same := form{file: file, sep: ptr(";"), mapping: `{"given_name":"Vorname","family_name":"Nachname","joined_on":"Eintritt","status":""}`, digest: p.Digest}
	if rec := e.post(importPath, same); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
}

func TestRequestShape(t *testing.T) {
	e := newEnv(t)
	file := "A;B;C\nErika;Muster;2020-01-01\n"
	for _, tt := range []struct {
		name   string
		f      form
		status int
		body   string
	}{
		{"no file", form{noFile: true}, 400, `{"error":"invalid","fields":{"file":"required"}}`},
		{"unknown field", form{file: file, extra: map[string]string{"name": "x"}}, 400, `{"error":"invalid_body"}`},
		{"unknown separator", form{file: file, sep: ptr("|")}, 400, `{"error":"invalid","fields":{"sep":"unknown"}}`},
		{"mapping no JSON", form{file: file, mapping: "given_name=A"}, 400, `{"error":"invalid","fields":{"mapping":"invalid"}}`},
		{"mapping to an unknown column", form{file: file, mapping: `{"given_name":"X"}`}, 400, `{"error":"invalid","fields":{"given_name":"unknown"}}`},
		{"mapping incomplete", form{file: file, mapping: `{"given_name":"A"}`, digest: "x"}, 409, `{"error":"digest_mismatch"}`},
		{"empty file", form{file: ""}, 422, `{"error":"empty_file"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := e.post(importPath, tt.f)
			if rec.Code != tt.status || strings.TrimSpace(rec.Body.String()) != tt.body {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tt.status, tt.body)
			}
		})
	}
	// Mapping incomplete with its own digest.
	f := form{file: file, mapping: `{"given_name":"A"}`}
	f.digest = e.preview(f).Digest
	if rec := e.post(importPath, f); rec.Code != 422 || errorCode(t, rec) != "mapping_incomplete" {
		t.Fatalf("incomplete: %d %s", rec.Code, rec.Body)
	}
	if rec := e.send(admin, true, "POST", previewPath, strings.NewReader(file), "text/csv"); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("plain CSV body: %d", rec.Code)
	}
	// The mapping of a request is used; the answer has the header and
	// the sample.
	p := e.preview(form{file: file, mapping: `{"given_name":"A","family_name":"B","joined_on":"C"}`})
	if p.New != 1 || fmt.Sprint(p.Header) != "[A B C]" || fmt.Sprint(p.Sample) != "[[Erika Muster 2020-01-01]]" || p.Sep != ";" {
		t.Fatalf("preview: %+v", p)
	}
}

// The audit log has one import.members with numbers and fields; it and
// the logs never hold a name or a date of the file (acceptance 9).
// Not parallel: it replaces the default logger, which members uses.
func TestAuditAndLogsHoldNoPersonalData(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	e := newEnv(t)
	e.add("Ottokar", "Quirinius", "2001-02-03", "")
	file := "Vorname;Nachname;Eintritt;Austritt\nZebulon;Xanthippe;1999-08-07;\nOttokar;Quirinius;03.02.2001;\nYgritte;Wolkenstein;1998-07-06;" + year(-1) + "-05-04\n"
	if rec := e.importFile(form{file: file}); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	recs := e.entries(ActionMembers)
	if len(recs) != 1 {
		t.Fatalf("%d entries", len(recs))
	}
	want := map[string]string{"count_created": "2", "count_updated": "0", "count_skipped": "1", "columns": "given_name,family_name,joined_on,left_on", "rows": "3", "format": "csv", "sheet": "0"}
	if r := recs[0]; r.Actor != (audit.Actor{Type: audit.ActorUser, ID: admin}) || r.Target.Type != "" || fmt.Sprint(r.Details) != fmt.Sprint(want) {
		t.Fatalf("entry = %+v", r)
	}
	creates := e.entries(members.ActionCreate)
	if len(creates) != 3 || creates[2].Details[members.DetailSource] != members.SourceImport {
		t.Fatalf("member.create entries: %+v", creates)
	}

	// Errors of all kinds.
	e.post(previewPath, form{file: file + "Zebulon;;1999-02-31;\n"})
	e.post(importPath, form{file: file, digest: "Zebulon"})
	e.post(importPath, form{file: "Zebulon;Zebulon\n"})
	e.post(previewPath, form{file: file, mapping: `{"given_name":"Zebulon"}`})
	e.json(admin, "PUT", Prefix+"/wizard", `{"step":1,"sep":";","mapping":{"Zebulon":"Xanthippe"}}`)

	all, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := json.Marshal(all)
	for _, secret := range []string{"Zebulon", "Xanthippe", "Ygritte", "Wolkenstein", "1999-08-07", "1998-07-06", "07.08.1999"} {
		for name, text := range map[string]string{"audit log": string(entries), "default log": logs.String(), "service log": e.logs.String()} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
	}
	if !strings.Contains(e.logs.String(), "created=2") {
		t.Fatalf("no import in the log: %s", e.logs)
	}
}

// The upload is read part by part and never with ParseMultipartForm,
// which writes large files to a temporary file (acceptance 10).
func TestNoTemporaryFiles(t *testing.T) {
	src, err := os.ReadFile("http.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "r.MultipartReader()") {
		t.Fatal("http.go does not use MultipartReader")
	}
	if regexp.MustCompile(`\.(ParseMultipartForm|ParseForm|FormFile|FormValue|PostFormValue)\(`).Match(src) {
		t.Fatal("http.go parses the form into a temporary file")
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	e := newEnv(t)
	e.importFile(form{file: "Vorname;Nachname;Eintritt\n" + strings.Repeat("Erika;Muster;2020-01-01\n", 1) + strings.Repeat(" ", 1<<20)})
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("temporary files: %v", files)
	}
}

func TestWizard(t *testing.T) {
	e := newEnv(t)
	path := Prefix + "/wizard"
	if rec := e.json(admin, "GET", path, ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("without state: %d %s", rec.Code, rec.Body)
	}
	state := `{"step":1,"sep":"\t","sheet":2,"mapping":{"given_name":"Vorname","joined_on":"Mitglied seit"}}`
	rec := e.json(admin, "PUT", path, state)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != state {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if rec := e.json(admin, "GET", path, ""); strings.TrimSpace(rec.Body.String()) != state {
		t.Fatalf("read: %s", rec.Body)
	}
	// A state saved before the sheet existed reads as the first sheet.
	if rec := e.json(admin, "PUT", path, `{"step":0,"sep":"","mapping":null}`); strings.TrimSpace(rec.Body.String()) != `{"step":0,"sep":"","sheet":0,"mapping":{}}` {
		t.Fatalf("empty mapping: %s", rec.Body)
	}
	for _, tt := range []struct {
		body   string
		status int
		want   string
	}{
		{`{"step":4,"sep":"|","mapping":{}}`, 400, `{"error":"invalid","fields":{"sep":"unknown","step":"unknown"}}`},
		{`{"step":0,"sep":"","sheet":64,"mapping":{}}`, 400, `{"error":"invalid","fields":{"sheet":"unknown"}}`},
		{`{"step":0,"sep":"","sheet":-1,"mapping":{}}`, 400, `{"error":"invalid","fields":{"sheet":"unknown"}}`},
		{`{"step":0,"sep":"","sheet":"Aktive","mapping":{}}`, 400, `{"error":"invalid_body"}`},
		{`{"step":0,"sep":"","mapping":{"birth_date":"Geburt"}}`, 400, `{"error":"invalid","fields":{"mapping.mapping":"unknown"}}`},
		{`{"step":0,"sep":"","mapping":{"given_name":"A","family_name":"A"}}`, 400, `{"error":"invalid","fields":{"mapping.family_name":"repeated","mapping.given_name":"repeated"}}`},
		{`{"step":0,"sep":"","mapping":{"given_name":"` + strings.Repeat("a", vostable.MaxHeader+1) + `"}}`, 400, `{"error":"invalid","fields":{"mapping.given_name":"invalid"}}`},
		{`{"step":0,"sep":"","mapping":{},"file":"x"}`, 400, `{"error":"invalid_body"}`},
		{`{"step":0,"sep":"","mapping":{"given_name":"` + strings.Repeat("a", MaxWizardState) + `"}}`, 400, `{"error":"too_large"}`},
	} {
		if rec := e.json(admin, "PUT", path, tt.body); rec.Code != tt.status || strings.TrimSpace(rec.Body.String()) != tt.want {
			t.Errorf("PUT %.60s: %d %s, want %d %s", tt.body, rec.Code, rec.Body, tt.status, tt.want)
		}
	}
	if rec := e.send(admin, false, "PUT", path, strings.NewReader(state), "text/plain"); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: %d", rec.Code)
	}

	// The desk shows the state while the account holds the right.
	src := e.s.DeskSource(e.auth)
	e.json(admin, "PUT", path, state)
	items, err := src.Items(context.Background(), desk.Request{AccountID: admin})
	if err != nil || len(items) != 1 || items[0].URL != MembersPagePath || items[0].Step.Done != 1 || items[0].Step.Total != WizardSteps || items[0].Title.Key != "import.title" {
		t.Fatalf("desk: %+v %v", items, err)
	}
	if src.Key() != DeskSourceKey || src.Section() != desk.SectionWizards {
		t.Fatalf("source %s %s", src.Key(), src.Section())
	}
	if _, err := e.st.DB().Exec(`INSERT INTO import_wizard (account_id, state, updated_at) VALUES (?, '{"step":0,"sep":"","mapping":{}}', ?)`, reader, e.now.UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if items, _ := src.Items(context.Background(), desk.Request{AccountID: reader}); len(items) != 0 {
		t.Fatalf("desk without the right: %+v", items)
	}

	// A done import deletes the state.
	if rec := e.importFile(form{file: "Vorname;Nachname;Eintritt\nErika;Muster;2020-01-01\n"}); rec.Code != 200 {
		t.Fatalf("import: %d", rec.Code)
	}
	if w, err := e.s.Wizard(context.Background(), admin); w != nil || err != nil {
		t.Fatalf("state after the import: %+v %v", w, err)
	}

	// Old and unreadable states are gone; the access report reads without
	// deleting.
	e.json(admin, "PUT", path, state)
	if x, err := ExportOf(context.Background(), e.st, admin); err != nil || x == nil || string(x.State) != state {
		t.Fatalf("export: %+v %v", x, err)
	}
	e.now = e.now.Add(WizardTTL + time.Hour)
	if n, err := e.s.Purge(context.Background()); err != nil || n != 2 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if _, err := e.st.DB().Exec(`INSERT INTO import_wizard (account_id, state, updated_at) VALUES (?, '{"step":7}', ?)`, admin, e.now.UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if w, err := e.s.Wizard(context.Background(), admin); w != nil || err != nil {
		t.Fatalf("unreadable state: %+v %v", w, err)
	}
	if rec := e.json(admin, "DELETE", path, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
}
