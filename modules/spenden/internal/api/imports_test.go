package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/coredir"
	"github.com/vereinos/vereinos/modules/spenden/internal/daily"
	"github.com/vereinos/vereinos/modules/spenden/internal/importcsv"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

const importHeader = "Mitgliedsnummer;Name;Straße;PLZ;Ort;Datum;Betrag;Zahlart;Zweck;Gegenleistung;Pflichtzahlung"

// csvFile joins the header and rows into a file.
func csvFile(rows ...string) []byte {
	return []byte(importHeader + "\n" + strings.Join(rows, "\n") + "\n")
}

type previewBody struct {
	Digest            string `json:"digest"`
	Rows              int    `json:"rows"`
	Members           int    `json:"members"`
	ExistingExternals int    `json:"existing_externals"`
	NewExternals      int    `json:"new_externals"`
	Unanswered        struct {
		Consideration    int `json:"consideration"`
		MemberObligation int `json:"member_obligation"`
	} `json:"unanswered"`
	Items []struct {
		Line        int     `json:"line"`
		DonorKind   string  `json:"donor_kind"`
		DonorMatch  *string `json:"donor_match"`
		DonorID     *string `json:"donor_id"`
		ReceivedOn  *string `json:"received_on"`
		AmountCents *int64  `json:"amount_cents"`
		Method      *string `json:"method"`
	} `json:"items"`
	Errors     []lineError   `json:"errors"`
	ErrorCount int           `json:"error_count"`
	Warnings   []lineWarning `json:"warnings"`
}

type importedBody struct {
	ImportID      string `json:"import_id"`
	Donations     int    `json:"donations"`
	DonorsCreated int    `json:"donors_created"`
}

func (e *env) previewFile(cookie *http.Cookie, file []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(cookie, "POST", "/api/imports/preview", map[string]any{"file": file})
}

func (e *env) importFile(cookie *http.Cookie, file []byte, answers map[string]any) *httptest.ResponseRecorder {
	e.t.Helper()
	body := map[string]any{"file": file, "digest": importcsv.Digest(file)}
	if answers != nil {
		body["answers"] = answers
	}
	return e.do(cookie, "POST", "/api/imports", body)
}

func (e *env) preview(cookie *http.Cookie, file []byte) previewBody {
	e.t.Helper()
	w := e.previewFile(cookie, file)
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[previewBody](e.t, w)
}

func hasLineError(errs []lineError, line int, field, code string) bool {
	for _, x := range errs {
		if x.Line == line && x.Field == field && x.Code == code {
			return true
		}
	}
	return false
}

func hasWarning(ws []lineWarning, line int, code string) bool {
	for _, x := range ws {
		if x.Line == line && x.Code == code {
			return true
		}
	}
	return false
}

// tables is the content of the tables the import writes, as text.
func (e *env) tables() string {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var b strings.Builder
	for _, table := range []string{"donors", "donations", "imports", "audit"} {
		rows, err := db.Query(`SELECT * FROM ` + table + ` ORDER BY rowid`)
		if err != nil {
			e.t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				e.t.Fatal(err)
			}
			fmt.Fprintf(&b, "%s %v\n", table, vals)
		}
		rows.Close()
	}
	return b.String()
}

// TestImportRights: both routes without a session 401, with spenden.lesen
// only 403, with spenden.verwalten 2xx; a foreign Origin 403; a body over
// MaxImportBody 413 (AK 11).
func TestImportRights(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	file := csvFile(";Erika;Weg 1;09111;Chemnitz;01.02.2026;50;bar;;nein;")
	for _, tc := range []struct {
		target string
		body   map[string]any
		ok     int
	}{
		{"/api/imports/preview", map[string]any{"file": file}, 200},
		{"/api/imports", map[string]any{"file": file, "digest": importcsv.Digest(file)}, 201},
	} {
		t.Run(tc.target, func(t *testing.T) {
			wantError(t, e.do(nil, "POST", tc.target, tc.body), http.StatusUnauthorized, "unauthorized")
			wantError(t, e.do(e.signIn("sub-read", RightRead), "POST", tc.target, tc.body), http.StatusForbidden, "forbidden")
			with := e.signIn("sub-with", RightRead, RightManage)
			wantError(t, e.doOrigin(with, "https://evil.example", "POST", tc.target, tc.body), http.StatusForbidden, "forbidden")
			mustStatus(t, e.do(with, "POST", tc.target, tc.body), tc.ok)
			prefix := `{"file":"`
			big := prefix + strings.Repeat("A", MaxImportBody+1-len(prefix)-2) + `"}`
			if len(big) != MaxImportBody+1 {
				t.Fatal(len(big))
			}
			wantError(t, e.do(with, "POST", tc.target, big), http.StatusRequestEntityTooLarge, "too_large")
			wantError(t, e.do(with, "POST", tc.target, map[string]any{}), http.StatusBadRequest, "invalid")
			wantError(t, e.do(with, "POST", tc.target, map[string]any{"file": file, "digest": "x", "extra": 1}), http.StatusBadRequest, "invalid")
		})
	}
}

// TestImportFileErrors: every error of the file as a whole answers 422
// with its code (AK 2).
func TestImportFileErrors(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	var many strings.Builder
	many.WriteString("Datum;Betrag;Zahlart\n")
	for range importcsv.MaxRows + 1 {
		many.WriteString("01.02.2026;5;bar\n")
	}
	for _, tc := range []struct {
		name, file, code string
		line             int
	}{
		{"empty", "", importcsv.CodeEmptyFile, 0},
		{"unknown column", "Datum;Betrag;Zahlart;E-Mail\n01.02.2026;5;bar;a@b.example\n", importcsv.CodeUnknownColumn, 1},
		{"duplicate column", "Datum;Betrag;Zahlart;Datum\n01.02.2026;5;bar;x\n", importcsv.CodeDuplicateColumn, 1},
		{"missing column", "Datum;Betrag\n01.02.2026;5\n", importcsv.CodeMissingColumn, 1},
		{"5 001 rows", many.String(), importcsv.CodeTooManyRows, importcsv.MaxRows + 2},
		{"over 1 MiB", "Datum;Betrag;Zahlart\n" + strings.Repeat("01.02.2026;5;bar\n", importcsv.MaxBytes/17+1), importcsv.CodeFileTooLarge, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, w := range []*httptest.ResponseRecorder{e.previewFile(kasse, []byte(tc.file)), e.importFile(kasse, []byte(tc.file), nil)} {
				got := decodeBody[struct {
					Error string `json:"error"`
					Code  string `json:"code"`
					Line  int    `json:"line"`
				}](t, w)
				if w.Code != http.StatusUnprocessableEntity || got.Error != "invalid_file" || got.Code != tc.code || got.Line != tc.line {
					t.Fatalf("%d %s", w.Code, w.Body.String())
				}
			}
		})
	}
}

// listDirectory is a register with given member numbers.
type listDirectory struct {
	Directory
	members []coredir.Member
}

func (d *listDirectory) Members(context.Context) ([]coredir.Member, error) { return d.members, nil }

func (d *listDirectory) MemberKnown(_ context.Context, m string) (bool, error) {
	for _, x := range d.members {
		if x.Member == m {
			return true, nil
		}
	}
	return false, nil
}

func number(s string) *string { return &s }

// TestImportMatch: members by number, external donors found, ambiguous
// and new; the preview writes nothing and shows no names, addresses or
// earmarks (AK 4, AK 6).
func TestImportMatch(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA, memberB)
	kasse := e.signIn("sub-kasse", allRights...)
	found := e.donor(kasse, external("Müller, Hans", "Lindenweg 3", "09111", "Chemnitz"))
	e.donor(kasse, external("Erna Doppel", "Weg 1", "09112", "Chemnitz"))
	e.donor(kasse, external("erna  DOPPEL", "Weg 2", "09112", "Chemnitz"))
	mem := e.donor(kasse, map[string]any{"member": memberB})
	file := csvFile(
		"M-4711-0;Vorname Ignoriert;;;;01.02.2026;50;bar;Jugendkasse;nein;nein",
		"M-9999;;;;;01.02.2026;50;bar;;nein;nein",
		"M-4711-1;;;;;02.02.2026;10,50;Überweisung;;;",
		";Mueller Hans;Lindenweg 3;09111;Chemnitz;03.02.2026;20;bar;;nein;",
		";Erna Doppel;Weg 3;09112;Chemnitz;03.02.2026;20;bar;;nein;",
		";Zacharias Neu;Kastanienallee 9;09113;Chemnitz;04.02.2026;30;bar;;;",
		";Ohne Anschrift;;;;04.02.2026;30;bar;;nein;",
		";Halbe Anschrift;Weg 9;;;04.02.2026;30;bar;;nein;",
		";;;;;04.02.2026;30;bar;;nein;",
		";Extern Pflicht;;;;04.02.2026;30;bar;;nein;ja",
		";Zukunft;;;;25.11.2026;30;bar;;nein;",
		";Uralt;;;;31.12.2017;30;bar;;nein;",
	)
	before := e.tables()
	p := e.preview(kasse, file)
	if after := e.tables(); after != before {
		t.Fatalf("the preview wrote:\n%s\n%s", before, after)
	}
	if p.Digest != importcsv.Digest(file) || p.Rows != 12 || p.Members != 2 || p.ExistingExternals != 1 || p.NewExternals != 5 ||
		p.Unanswered.Consideration != 2 || p.Unanswered.MemberObligation != 1 {
		t.Fatalf("%+v", p)
	}
	it := p.Items
	if *it[0].DonorMatch != "member" || it[0].DonorID != nil || it[0].DonorKind != "member" || *it[0].ReceivedOn != "2026-02-01" || *it[0].AmountCents != 5000 || *it[0].Method != "CASH" {
		t.Fatalf("item 2 %+v", it[0])
	}
	if it[1].DonorMatch != nil || *it[2].DonorMatch != "member" || *it[2].DonorID != mem.ID || *it[2].AmountCents != 1050 || *it[2].Method != "TRANSFER" {
		t.Fatalf("items 3, 4 %+v %+v", it[1], it[2])
	}
	if *it[3].DonorMatch != "existing" || *it[3].DonorID != found.ID || it[3].DonorKind != "external" {
		t.Fatalf("item 5 %+v", it[3])
	}
	if it[4].DonorMatch != nil || *it[5].DonorMatch != "new" || it[5].DonorID != nil || *it[6].DonorMatch != "new" {
		t.Fatalf("items 6-8 %+v %+v %+v", it[4], it[5], it[6])
	}
	for _, want := range []lineError{{3, "member_number", "unknown_member_number"}, {6, "name", "ambiguous_donor"},
		{9, "address", "incomplete_address"}, {10, "name", "required"}, {11, "member_obligation", "member_obligation_external"},
		{12, "date", "in_future"}, {13, "date", "too_old"}} {
		if !hasLineError(p.Errors, want.Line, want.Field, want.Code) {
			t.Errorf("lacks %+v in %+v", want, p.Errors)
		}
	}
	if p.ErrorCount != 7 || len(p.Errors) != 7 {
		t.Errorf("errors %+v", p.Errors)
	}
	if !hasWarning(p.Warnings, 2, "name_ignored") || !hasWarning(p.Warnings, 8, "no_address") || !hasWarning(p.Warnings, 5, "address_ignored") || len(p.Warnings) != 6 {
		t.Errorf("warnings %+v", p.Warnings)
	}
	w := e.previewFile(kasse, file)
	for _, s := range []string{"Ignoriert", "Mueller", "Müller", "Lindenweg", "Kastanienallee", "Zacharias", "Jugendkasse", "09113", "M-4711", memberA, memberB} {
		if strings.Contains(w.Body.String(), s) {
			t.Errorf("preview holds %q", s)
		}
	}
	// The ambiguous member number needs a register that has one twice.
	e.withDirectory(&listDirectory{members: []coredir.Member{{Member: memberA, MemberNumber: number("7")}, {Member: memberB, MemberNumber: number("7")}}})
	p = e.preview(kasse, csvFile("7;;;;;01.02.2026;50;bar;;nein;nein"))
	if !hasLineError(p.Errors, 2, "member_number", "ambiguous_member_number") {
		t.Fatalf("%+v", p.Errors)
	}
}

// TestImportGroup: three rows of one new external donor give one donor;
// a different address within the group is address_conflict (AK 4).
func TestImportGroup(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	conflict := csvFile(
		";Hans Neu;Weg 1;09111;Chemnitz;01.02.2026;50;bar;;nein;",
		";hans  neu;Weg 2;09111;Chemnitz;02.02.2026;50;bar;;nein;",
	)
	p := e.preview(kasse, conflict)
	if !hasLineError(p.Errors, 3, "address", "address_conflict") || p.NewExternals != 1 {
		t.Fatalf("%+v", p)
	}
	w := e.importFile(kasse, conflict, nil)
	got := decodeBody[struct {
		Error      string      `json:"error"`
		Errors     []lineError `json:"errors"`
		ErrorCount int         `json:"error_count"`
	}](t, w)
	if w.Code != http.StatusUnprocessableEntity || got.Error != "import_invalid" || got.ErrorCount != 1 || !hasLineError(got.Errors, 3, "address", "address_conflict") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	file := csvFile(
		";Hans Neu;Weg 1;09111;Chemnitz;01.02.2026;50;bar;;nein;",
		";Hans Neu;Weg 1;09111;Chemnitz;02.02.2026;50;bar;;nein;",
		";Hans Neu;Weg 1;09111;Chemnitz;03.02.2026;50;bar;;nein;",
	)
	w = e.importFile(kasse, file, nil)
	mustStatus(t, w, http.StatusCreated)
	res := decodeBody[importedBody](t, w)
	if res.Donations != 3 || res.DonorsCreated != 1 || e.query(`SELECT count(*) FROM donors`) != int64(1) {
		t.Fatalf("%+v", res)
	}
}

// TestImportCoreKey: without the core a file with member numbers is 503,
// one with external donors only goes through; without the key external
// donors are 503, with another key 409 (AK 5).
func TestImportCoreKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	e := newEnvAt(t, path, "2026-11-24", store.Options{Key: dataKey(t, 1)})
	e.core.SetRegisterStatus(http.StatusInternalServerError)
	kasse := e.signIn("sub-kasse", allRights...)
	members := csvFile("M-4711-0;;;;;01.02.2026;50;bar;;nein;nein")
	externals := csvFile(";Erika;Weg 1;09111;Chemnitz;01.02.2026;50;bar;;nein;")
	wantError(t, e.previewFile(kasse, members), http.StatusServiceUnavailable, "core_unavailable")
	wantError(t, e.importFile(kasse, members, nil), http.StatusServiceUnavailable, "core_unavailable")
	mustStatus(t, e.previewFile(kasse, externals), http.StatusOK)
	mustStatus(t, e.importFile(kasse, externals, nil), http.StatusCreated)
	e.withDirectory(nil)
	wantError(t, e.previewFile(kasse, members), http.StatusServiceUnavailable, "core_unavailable")
	e.store.Close()
	for _, tc := range []struct {
		name   string
		key    byte
		status int
		code   string
	}{{"none", 0, 503, "key_unavailable"}, {"other", 2, 409, "key_changed"}} {
		t.Run(tc.name, func(t *testing.T) {
			o := store.Options{}
			if tc.key != 0 {
				o.Key = dataKey(t, tc.key)
			}
			e := newEnvAt(t, path, "2026-11-24", o)
			e.core.SetMembers(1000, memberA)
			kasse := e.signIn("sub-kasse", allRights...)
			other := csvFile(";Otto;Weg 1;09111;Chemnitz;01.02.2026;50;bar;;nein;")
			wantError(t, e.previewFile(kasse, other), tc.status, tc.code)
			wantError(t, e.importFile(kasse, other, nil), tc.status, tc.code)
			// Members need no key.
			mustStatus(t, e.importFile(kasse, csvFile("M-4711-0;;;;;01.02.2026;50;bar;"+tc.name+";nein;nein"), nil), http.StatusCreated)
		})
	}
}

// TestImportCommit: what is stored, the audit row, the second import of
// the file, a stale digest, the duplicate hint and that neither the file
// nor the street lands in the database or TMPDIR (AK 8, AK 10).
func TestImportCommit(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	ext := e.donor(kasse, external("Erika Bekannt", "Weg 1", "09111", "Chemnitz"))
	mustStatus(t, e.do(kasse, "POST", "/api/donations", map[string]any{"donor_id": ext.ID, "received_on": "2026-03-01", "amount_cents": 2500,
		"method": "CASH", "consideration": false}), http.StatusCreated)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	file := csvFile(
		"M-4711-0;;;;;01.02.2026;50;bar;Jugendkasse;nein;nein",
		";Erika Bekannt;;;;01.03.2026;25;bar;;nein;",
		";Quirin Quastenflosser;Zypressenstraße 77;09111;Chemnitz;01.03.2026;25;bar;;nein;",
		";Quirin Quastenflosser;Zypressenstraße 77;09111;Chemnitz;01.03.2026;25;bar;;nein;",
	)
	// Erika Bekannt without address is another donor than the one with
	// an address: match_hmac takes the postcode.
	p := e.preview(kasse, file)
	if !hasWarning(p.Warnings, 5, "possible_duplicate") || hasWarning(p.Warnings, 4, "possible_duplicate") {
		t.Fatalf("warnings %+v", p.Warnings)
	}
	changed := append([]byte{}, file...)
	changed[len(changed)-3] = 'x'
	w := e.do(kasse, "POST", "/api/imports", map[string]any{"file": changed, "digest": p.Digest})
	wantError(t, w, http.StatusConflict, "preview_stale")
	w = e.importFile(kasse, file, nil)
	mustStatus(t, w, http.StatusCreated)
	res := decodeBody[importedBody](t, w)
	if res.Donations != 4 || res.DonorsCreated != 3 {
		t.Fatalf("%+v", res)
	}
	if n := e.query(`SELECT count(*) FROM donations WHERE source = 'IMPORT' AND import_id = ? AND created_by_sub = 'sub-kasse'`, res.ImportID); n != int64(4) {
		t.Fatalf("donations %v", n)
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'DONATIONS_IMPORTED' AND object_id = ? AND sub = 'sub-kasse'`, res.ImportID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	if n := e.query(`SELECT count(*) FROM imports WHERE id = ? AND file_sha256 = ? AND row_count = 4`, res.ImportID, p.Digest); n != int64(1) {
		t.Fatalf("imports %v", n)
	}
	w = e.importFile(kasse, file, nil)
	again := decodeBody[struct {
		Error     string `json:"error"`
		ImportID  string `json:"import_id"`
		CreatedAt string `json:"created_at"`
	}](t, w)
	if w.Code != http.StatusConflict || again.Error != "already_imported" || again.ImportID != res.ImportID || again.CreatedAt == "" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	p = e.preview(kasse, file)
	for _, line := range []int{2, 3, 4, 5} {
		if !hasWarning(p.Warnings, line, "possible_duplicate") {
			t.Errorf("line %d: no possible_duplicate in %+v", line, p.Warnings)
		}
	}
	db := e.dbText()
	for _, s := range []string{string(file), "Zypressenstraße", "Jugendkasse;nein", "M-4711-0", "Quastenflosser;Zypressen"} {
		if strings.Contains(db, s) {
			t.Errorf("database holds %q", s)
		}
	}
	err := filepath.Walk(tmp, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err == nil && (strings.Contains(string(raw), "Zypressen") || strings.Contains(string(raw), "Quastenflosser")) {
			t.Errorf("%s holds the file", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The account export names the import; the erasure clears its sub.
	doc := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if len(doc.Data.ImportsCreated) != 1 || doc.Data.ImportsCreated[0] != (store.EntryRef{ID: res.ImportID, CreatedOn: "2026-11-24"}) {
		t.Fatalf("export %+v", doc.Data.ImportsCreated)
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if n := e.query(`SELECT count(*) FROM imports WHERE created_by_sub IS NOT NULL`); n != int64(0) {
		t.Fatal("imports.created_by_sub left")
	}
}

// TestImportAllOrNothing: the last of 50 rows invalid stores nothing
// (AK 7).
func TestImportAllOrNothing(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	before := e.tables()
	rows := make([]string, 50)
	for i := range rows {
		rows[i] = fmt.Sprintf(";Spender %d;Weg %d;09111;Chemnitz;01.02.2026;%d;bar;;nein;", i, i, i+1)
	}
	rows[49] = ";Spender 49;Weg 49;09111;Chemnitz;01.02.2026;1.234;bar;;nein;"
	w := e.importFile(kasse, csvFile(rows...), nil)
	got := decodeBody[struct {
		Error  string      `json:"error"`
		Errors []lineError `json:"errors"`
	}](t, w)
	if w.Code != http.StatusUnprocessableEntity || got.Error != "import_invalid" || len(got.Errors) != 1 || got.Errors[0] != (lineError{51, "amount", "ambiguous_amount"}) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if after := e.tables(); after != before {
		t.Fatalf("written:\n%s", after)
	}
}

// failingStore fails ImportDonations with an error of row 2, as if a rule
// broke in the middle of the transaction.
type failingStore struct {
	Store
}

func (failingStore) ImportDonations(context.Context, store.Import, []store.NewDonation, string) (store.ImportResult, error) {
	return store.ImportResult{}, &store.RowError{Index: 2, Field: "donor.id", Err: store.ErrDonorBlocked}
}

// TestImportRowErrorLine: an error of the store names the line of the
// file, not the index of the row.
func TestImportRowErrorLine(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	e.cfg.Store = failingStore{e.store}
	e.handler = New(e.cfg)
	file := []byte(importHeader + "\n;A;;;;01.02.2026;5;bar;;nein;\n\n;B;;;;01.02.2026;6;bar;;nein;\n;;;;;;;;;;\n;C;;;;01.02.2026;7;bar;;nein;\n")
	w := e.importFile(kasse, file, nil)
	got := decodeBody[struct {
		Errors []lineError `json:"errors"`
	}](t, w)
	if w.Code != http.StatusUnprocessableEntity || len(got.Errors) != 1 || got.Errors[0] != (lineError{6, "donor.id", "donor_blocked"}) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

// TestImportParallel: of two imports of one file at once exactly one
// succeeds (AK 8).
func TestImportParallel(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	file := csvFile(";Erika;Weg 1;09111;Chemnitz;01.02.2026;50;bar;;nein;", ";Otto;Weg 2;09111;Chemnitz;01.02.2026;50;bar;;nein;")
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.importFile(kasse, file, nil).Code
		}()
	}
	wg.Wait()
	if !(codes[0] == 201 && codes[1] == 409 || codes[0] == 409 && codes[1] == 201) || e.query(`SELECT count(*) FROM imports`) != int64(1) ||
		e.query(`SELECT count(*) FROM donations`) != int64(2) {
		t.Fatalf("codes %v", codes)
	}
}

// TestImportR11: the answer of a row before the one of the import, the
// answers needed, and what is stored (AK 9, Prüfpunkt R11).
func TestImportR11(t *testing.T) {
	type stored struct {
		receiptable bool
		notice      string
	}
	for _, tc := range []struct {
		name    string
		rows    []string
		answers map[string]any
		code    string
		want    []stored
	}{
		{"all answered in rows", []string{"M-4711-0;;;;;01.02.2026;1;bar;;nein;ja", ";E;;;;02.02.2026;2;bar;;ja;"}, nil, "",
			[]stored{{false, "member_obligation"}, {false, "sponsoring"}}},
		{"row before import", []string{"M-4711-0;;;;;01.02.2026;1;bar;;nein;nein", ";E;;;;02.02.2026;2;bar;;;"},
			map[string]any{"consideration": true, "member_obligation": true}, "", []stored{{true, ""}, {false, "sponsoring"}}},
		{"import answers member", []string{"M-4711-0;;;;;01.02.2026;1;bar;;;"},
			map[string]any{"consideration": false, "member_obligation": true}, "", []stored{{false, "member_obligation"}}},
		{"both yes", []string{"M-4711-0;;;;;01.02.2026;1;bar;;;"},
			map[string]any{"consideration": true, "member_obligation": true}, "", []stored{{false, "sponsoring"}}},
		{"consideration missing", []string{";E;;;;02.02.2026;2;bar;;;"}, nil, "question_unanswered", nil},
		{"consideration missing with obligation", []string{";E;;;;02.02.2026;2;bar;;;"}, map[string]any{"member_obligation": false}, "question_unanswered", nil},
		{"obligation not needed for externals", []string{";E;;;;02.02.2026;2;bar;;;"}, map[string]any{"consideration": false}, "", []stored{{true, ""}}},
		{"obligation needed for open member rows", []string{"M-4711-0;;;;;01.02.2026;1;bar;;nein;", ";E;;;;02.02.2026;2;bar;;nein;"},
			map[string]any{"consideration": false}, "question_unanswered", nil},
		{"obligation not needed when answered in rows", []string{"M-4711-0;;;;;01.02.2026;1;bar;;;nein"},
			map[string]any{"consideration": false}, "", []stored{{true, ""}}},
		{"obligation of an external", []string{";E;;;;02.02.2026;2;bar;;nein;nein"}, nil, "import_invalid", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, "2026-11-24")
			e.core.SetMembers(1000, memberA)
			kasse := e.signIn("sub-kasse", allRights...)
			w := e.importFile(kasse, csvFile(tc.rows...), tc.answers)
			switch tc.code {
			case "question_unanswered":
				wantError(t, w, http.StatusBadRequest, tc.code)
				return
			case "import_invalid":
				got := decodeBody[struct {
					Errors []lineError `json:"errors"`
				}](t, w)
				if w.Code != 422 || !hasLineError(got.Errors, 2, "member_obligation", "member_obligation_external") {
					t.Fatalf("%d %s", w.Code, w.Body.String())
				}
				return
			}
			mustStatus(t, w, http.StatusCreated)
			list := decodeBody[[]store.Donation](t, e.do(kasse, "GET", "/api/donations?year=2026", nil))
			if len(list) != len(tc.want) {
				t.Fatalf("%+v", list)
			}
			for i, d := range list {
				notice := ""
				if d.Notice != nil {
					notice = *d.Notice
				}
				if d.Receiptable != tc.want[i].receiptable || notice != tc.want[i].notice {
					t.Errorf("row %d: %v %q, want %+v", i, d.Receiptable, notice, tc.want[i])
				}
			}
		})
	}
}

// TestImportEraseRace: a member erased while the import ran is blocked
// right after it.
func TestImportEraseRace(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	e.withDirectory(&goneDirectory{listDirectory{members: []coredir.Member{{Member: memberA, MemberNumber: number("1")}}}})
	mustStatus(t, e.importFile(kasse, csvFile("1;;;;;01.02.2026;50;bar;;nein;nein"), nil), http.StatusCreated)
	if n := e.query(`SELECT count(*) FROM donors WHERE member = ? AND blocked_at IS NOT NULL`, memberA); n != int64(1) {
		t.Fatalf("blocked %v", n)
	}
}

// goneDirectory lists members, but MemberKnown denies them: erased in
// between.
type goneDirectory struct{ listDirectory }

func (goneDirectory) MemberKnown(context.Context, string) (bool, error) { return false, nil }

// TestImport5000: a file of 5 000 rows, previewed and imported, with the
// register asked once per call.
func TestImport5000(t *testing.T) {
	if testing.Short() {
		t.Skip("5 000 rows")
	}
	e := newEnv(t, "2026-11-24")
	members := make([]string, 50)
	for i := range members {
		members[i] = pseudo(fmt.Sprintf("m%02d", i))
	}
	e.core.SetMembers(1000, members...)
	kasse := e.signIn("sub-kasse", allRights...)
	rows := make([]string, importcsv.MaxRows)
	for i := range rows {
		day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i%300).Format("02.01.2006")
		if i%2 == 0 {
			rows[i] = fmt.Sprintf("M-4711-%d;;;;;%s;%d,%02d;Überweisung;;nein;nein", (i/2)%50, day, 1+i/100, i%100)
		} else {
			g := (i / 2) % 200
			rows[i] = fmt.Sprintf(";Spender %d;Weg %d;09%03d;Chemnitz;%s;%d;bar;Zweck %d;;", g, g, g, day, 1+i, i)
		}
	}
	file := csvFile(rows...)
	if len(file) > importcsv.MaxBytes {
		t.Fatalf("%d bytes", len(file))
	}
	fetches := e.core.RegisterFetches()
	start := time.Now()
	p := e.preview(kasse, file)
	if p.Rows != 5000 || p.ErrorCount != 0 || p.Members != 50 || p.NewExternals != 200 || p.Unanswered.Consideration != 2500 {
		t.Fatalf("rows %d errors %+v members %d new %d", p.Rows, p.Errors[:min(len(p.Errors), 5)], p.Members, p.NewExternals)
	}
	w := e.importFile(kasse, file, map[string]any{"consideration": false})
	mustStatus(t, w, http.StatusCreated)
	res := decodeBody[importedBody](t, w)
	if res.Donations != 5000 || res.DonorsCreated != 250 {
		t.Fatalf("%+v", res)
	}
	if n := e.core.RegisterFetches() - fetches; n > 2 {
		t.Errorf("register fetched %d times", n)
	}
	t.Logf("5 000 rows previewed and imported in %v", time.Since(start))
}

// TestImportLogs: preview, import, the second import and a failure log
// no names, addresses, amounts, member numbers, pseudonyms, subjects or
// content of the file (AK 12).
func TestImportLogs(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	file := csvFile("M-4711-0;;;;;01.02.2026;7654,32;bar;Jugendkasse;nein;nein",
		";Hildegard Zwiebelmeier;Kastanienallee 77;09111;Oberwiesenthal;01.02.2026;12,34;bar;;nein;")
	mustStatus(t, e.previewFile(kasse, file), http.StatusOK)
	mustStatus(t, e.importFile(kasse, file, nil), http.StatusCreated)
	mustStatus(t, e.importFile(kasse, file, nil), http.StatusConflict)
	mustStatus(t, e.importFile(kasse, csvFile(";Hildegard Zwiebelmeier;;;;01.02.2026;=1;bar;;nein;"), nil), http.StatusUnprocessableEntity)
	e.core.SetRegisterStatus(http.StatusInternalServerError)
	e.cfg.Directory.ForgetMember(memberA)
	wantError(t, e.previewFile(kasse, csvFile("M-4711-0;;;;;01.02.2026;1;bar;;nein;nein")), http.StatusServiceUnavailable, "core_unavailable")
	daily.Run(context.Background(), e.store, nil, e.log)
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/imports"`) || !strings.Contains(logs, `"route":"/api/imports/preview"`) {
		t.Fatalf("log lacks requests:\n%s", logs)
	}
	for _, secret := range []string{"Hildegard", "Zwiebelmeier", "Kastanienallee", "Oberwiesenthal", "09111", "7654", "12,34", "Jugendkasse",
		"M-4711", "memberA", "sub-kasse", importcsv.Digest(file), "Vorname", "Nachname"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// busyStore fails ImportDonations as a database locked by another writer.
type busyStore struct {
	Store
}

func (busyStore) ImportDonations(context.Context, store.Import, []store.NewDonation, string) (store.ImportResult, error) {
	return store.ImportResult{}, fmt.Errorf("%w: database is locked", store.ErrBusy)
}

// TestImportBusy: a database locked past busy_timeout is 503 busy, not
// 500.
func TestImportBusy(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	e.cfg.Store = busyStore{e.store}
	e.handler = New(e.cfg)
	wantError(t, e.importFile(kasse, csvFile(";A;;;;01.02.2026;5;bar;;nein;"), nil), http.StatusServiceUnavailable, "busy")
}
