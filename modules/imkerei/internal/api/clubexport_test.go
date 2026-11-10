package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/api"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
	"codeberg.org/oerm/vereinos/sdk/vosauth"
	"codeberg.org/oerm/vereinos/sdk/vosauth/vosauthtest"
	"codeberg.org/oerm/vereinos/sdk/vosconform"
	"codeberg.org/oerm/vereinos/sdk/vosconform/conformtest"
)

// manifestExport is a kind of provides.exports as the tests read it.
type manifestExport struct {
	Kind    string `json:"kind"`
	Right   string `json:"right"`
	Columns []struct {
		Key      string `json:"key"`
		Personal bool   `json:"personal"`
	} `json:"columns"`
	Preselected []string `json:"preselected"`
}

// manifestExports returns provides.exports of module.json.
func manifestExports(t *testing.T) []manifestExport {
	t.Helper()
	b, err := os.ReadFile("../../module.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Provides struct {
			Exports []manifestExport `json:"exports"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m.Provides.Exports
}

// exportColumns are the column keys of kind in the manifest.
func exportColumns(t *testing.T, kind string) []string {
	t.Helper()
	ex := manifestExports(t)
	i := slices.IndexFunc(ex, func(e manifestExport) bool { return e.Kind == kind })
	if i < 0 {
		t.Fatalf("provides.exports without %s: %+v", kind, ex)
	}
	var keys []string
	for _, c := range ex[i].Columns {
		keys = append(keys, c.Key)
	}
	return keys
}

// hiveColumns are the column keys of the kind hives in the manifest.
func hiveColumns(t *testing.T) []string {
	t.Helper()
	return exportColumns(t, "hives")
}

// TestManifestExports: the manifest announces what the endpoint serves:
// the hive list with the read right and notes as personal, the medicine
// record with the right of the record and supplier and administered by
// as personal; personal columns are never preselected.
func TestManifestExports(t *testing.T) {
	ex := manifestExports(t)
	if len(ex) != 2 || ex[0].Kind != "hives" || ex[1].Kind != "medicine_records" {
		t.Fatalf("provides.exports: %+v", ex)
	}
	for i, tc := range []struct {
		columns, preselected, personal []string
		right                          string
	}{
		{store.HiveExportColumns, []string{"apiary", "name", "status"}, []string{"notes"}, api.RightRead},
		{store.MedicineExportColumns, []string{"entry_type", "date", "product", "quantity", "unit", "lot_number", "apiary", "hive"},
			[]string{"supplier", "administered_by"}, api.RightRecords},
	} {
		e := ex[i]
		if got := exportColumns(t, e.Kind); !slices.Equal(got, tc.columns) {
			t.Errorf("%s: columns %v, store %v", e.Kind, got, tc.columns)
		}
		if e.Right != tc.right || !slices.Equal(e.Preselected, tc.preselected) {
			t.Errorf("%s: right %q, preselected %v", e.Kind, e.Right, e.Preselected)
		}
		for _, c := range e.Columns {
			if c.Personal != slices.Contains(tc.personal, c.Key) || c.Personal && slices.Contains(e.Preselected, c.Key) {
				t.Errorf("%s column %s: personal %v", e.Kind, c.Key, c.Personal)
			}
		}
	}
}

// clubExportEnv is newShared with Dieter's apiary Waldrand shared with
// Anna, so she sees her own hive and one of his.
func clubExportEnv(t *testing.T) *shared {
	t.Helper()
	s := newShared(t)
	w := s.call(s.dieter, "POST", "/api/apiaries/"+s.b.ID+"/members", map[string]any{"userId": anna.sub, "role": "VIEWER"})
	mustStatus(t, w, http.StatusCreated)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"notes": "Königin von Erika", "installationDate": "2026-04-30T23:30:00.000Z"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Altes Volk", "apiaryId": s.a.ID, "status": "ARCHIVED"}), http.StatusCreated)
	return s
}

func clubExportTarget(subject string, columns ...string) string {
	return "/vos/club-export/hives?subject=" + url.QueryEscape(subject) + "&columns=" + url.QueryEscape(strings.Join(columns, ","))
}

type clubPageJSON struct {
	Contract string  `json:"contract"`
	Module   string  `json:"module"`
	Kind     string  `json:"kind"`
	Total    int     `json:"total"`
	Rows     [][]any `json:"rows"`
	Next     *string `json:"next"`
}

// clubPage calls target of the hive list, checks the page against the
// contract and decodes it.
func (e *env) clubPage(target string, columns int) clubPageJSON {
	e.t.Helper()
	return e.clubPageOf("hives", target, columns)
}

// clubPageOf is clubPage for kind.
func (e *env) clubPageOf(kind, target string, columns int) clubPageJSON {
	e.t.Helper()
	w := e.vosCall("GET", target)
	mustStatus(e.t, w, http.StatusOK)
	if err := vosconform.ValidateClubExport(w.Body.Bytes(), clientID, kind, columns); err != nil {
		e.t.Fatalf("%v: %s", err, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		e.t.Errorf("Cache-Control %q", w.Header().Get("Cache-Control"))
	}
	var p clubPageJSON
	decodeBody(e.t, w, &p)
	return p
}

// TestVosClubExport: every account gets the hives it sees in the surface,
// without ARCHIVED ones, with the columns asked for.
func TestVosClubExport(t *testing.T) {
	s := clubExportEnv(t)
	for _, tc := range []struct {
		name    string
		subject string
		want    [][]any
	}{
		{"own and shared", anna.sub, [][]any{{"Garten am Bach", "Volk 1"}, {"Waldrand", "Waldvolk"}}},
		{"editor of a share", bernd.sub, [][]any{{"Garten am Bach", "Volk 1"}}},
		{"viewer of a share", clara.sub, [][]any{{"Garten am Bach", "Volk 1"}}},
		{"own only", dieter.sub, [][]any{{"Waldrand", "Waldvolk"}}},
		{"nothing", erika.sub, [][]any{}},
		{"unknown subject", "never-seen", [][]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := s.clubPage(clubExportTarget(tc.subject, "apiary", "name"), 2)
			if p.Total != len(tc.want) || p.Next != nil || !jsonEqual(p.Rows, tc.want) {
				t.Fatalf("page %+v, want %v", p, tc.want)
			}
		})
	}

	p := s.clubPage(clubExportTarget(anna.sub, "notes", "installation_date", "status", "name"), 4)
	want := [][]any{{"Königin von Erika", "2026-05-01", "ACTIVE", "Volk 1"}, {"", nil, "ACTIVE", "Waldvolk"}}
	if !jsonEqual(p.Rows, want) {
		t.Fatalf("rows %v, want %v", p.Rows, want)
	}
	// Notes only when asked for.
	if w := s.vosCall("GET", clubExportTarget(anna.sub, "apiary", "name", "status", "installation_date")); strings.Contains(w.Body.String(), "Erika") {
		t.Fatalf("notes without asking: %s", w.Body.String())
	}

	// Without a fresh directory shares do not count (fail closed).
	s.dirStatus = http.StatusForbidden
	s.now = s.now.Add(directory.MaxAge + time.Minute)
	p = s.clubPage(clubExportTarget(anna.sub, "name"), 1)
	if !jsonEqual(p.Rows, [][]any{{"Volk 1"}}) || p.Total != 1 {
		t.Fatalf("stale directory: %+v", p)
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestVosClubExportErrors: the answers of vos-club-export.v1 for wrong
// requests, before the store is asked for rows.
func TestVosClubExportErrors(t *testing.T) {
	e := newEnv(t)
	cols := "&columns=apiary,name"
	for _, tc := range []struct {
		method, target string
		status         int
		body           string
	}{
		{"GET", "/vos/club-export/hives?subject=x" + cols + "&cursor=%25%25", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x" + cols + "&cursor=", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x" + cols + "&cursor=W10&cursor=W10", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x" + cols + "&cursor=WyJhIiwiYiJd", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x&columns=", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x" + cols + cols, http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x&columns=name,owner_sub", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x&columns=name,name", http.StatusBadRequest, `{"error":"invalid"}`},
		{"GET", "/vos/club-export/hives?subject=x&subject=y" + cols, http.StatusBadRequest, `{"error":"subject_required"}`},
		{"GET", "/vos/club-export/treatments?subject=x" + cols, http.StatusNotFound, `{"error":"not_found"}`},
		{"GET", "/vos/club-export/?subject=x" + cols, http.StatusNotFound, `{"error":"not_found"}`},
		{"PUT", "/vos/club-export/hives?subject=x" + cols, http.StatusMethodNotAllowed, `{"error":"method_not_allowed"}`},
	} {
		w := e.vosCall(tc.method, tc.target)
		if w.Code != tc.status || w.Body.String() != tc.body+"\n" {
			t.Errorf("%s %s: %d %s", tc.method, tc.target, w.Code, w.Body.String())
		}
	}
	_ = e.st.Close()
	if w := e.vosCall("GET", "/vos/club-export/hives?subject=x"+cols); w.Code != http.StatusInternalServerError || w.Body.String() != `{"error":"internal"}`+"\n" {
		t.Errorf("closed store: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(e.logs.String(), "subject=") || strings.Contains(e.logs.String(), "columns=") {
		t.Errorf("query in the log:\n%s", e.logs.String())
	}
}

// pageStore answers HiveExport with full pages of large rows.
type pageStore struct {
	failingStore
	cell  string
	actor store.Actor
	limit int
}

func (p *pageStore) HiveExport(_ context.Context, actor store.Actor, columns []string, _ string, limit int) (store.ExportPage, error) {
	p.actor, p.limit = actor, limit
	page := store.ExportPage{Total: 10 * limit, More: true}
	for i := range limit {
		page.Rows = append(page.Rows, store.ExportRow{Cells: []any{p.cell}, Cursor: "c" + strings.Repeat("x", i%3) + string(rune('a'+i%26))})
	}
	return page, nil
}

// TestVosClubExportPageSize: a page stays well below the 4 MiB of the
// contract even with the longest notes, and goes on after its last row.
func TestVosClubExportPageSize(t *testing.T) {
	e := newEnv(t)
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(e.key))
	if err != nil {
		t.Fatal(err)
	}
	// Control characters take six bytes each in JSON.
	ps := &pageStore{failingStore: failingStore{t: t}, cell: strings.Repeat("\u0001", store.MaxExportCell)}
	h := api.New(api.Config{
		Store: ps, ModuleID: clientID, Version: "x",
		Calls: vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: clientID, Now: func() time.Time { return e.now }},
	})
	target := clubExportTarget(anna.sub, "notes")
	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set("Authorization", "Bearer "+e.key.CallToken(t, issuer, clientID, "GET", target, e.now))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.ValidateClubExport(w.Body.Bytes(), clientID, "hives", 1); err != nil {
		t.Fatal(err)
	}
	var p clubPageJSON
	decodeBody(t, w, &p)
	if len(p.Rows) == 0 || len(p.Rows) >= 500 || p.Next == nil || p.Total != 5000 {
		t.Fatalf("%d rows, next %v, total %d", len(p.Rows), p.Next, p.Total)
	}
	n := len(p.Rows)
	if want := "c" + strings.Repeat("x", (n-1)%3) + string(rune('a'+(n-1)%26)); *p.Next != want {
		t.Fatalf("next %q, want the cursor of row %d %q", *p.Next, n-1, want)
	}
	if ps.actor != (store.Actor{Sub: anna.sub}) || ps.limit != 500 {
		t.Fatalf("actor %+v, limit %d", ps.actor, ps.limit)
	}
}

func medicineTarget(subject string, columns ...string) string {
	return "/vos/club-export/medicine_records?subject=" + url.QueryEscape(subject) + "&columns=" + url.QueryEscape(strings.Join(columns, ","))
}

// TestVosClubExportMedicine: the keeper gets her whole record with the
// cells of each entry type, without notes; a helper gets nothing of it;
// administered by is a name of the directory or null, never a subject.
func TestVosClubExportMedicine(t *testing.T) {
	e, _, _ := recordYear(t)
	all := store.MedicineExportColumns
	p := e.clubPageOf("medicine_records", medicineTarget(anna.sub, all...), len(all))
	want := [][]any{
		{"PURCHASE", "2026-03-01", "Oxalsäure 3,5 %", 500, "ml", `=HYPERLINK("https://x.example","Apotheke")`, "OX-1", "2027-03-31",
			nil, nil, nil, nil, nil, nil, false},
		{"ADJUSTMENT", "2026-04-01", "Oxalsäure 3,5 %", -5, "ml", nil, "OX-1", nil, nil, nil, nil, nil, nil, nil, false},
		{"TREATMENT", "2026-07-01", "Oxalsäure 3,5 %", 30, "ml", nil, "OX-1", nil, "Garten am Bach", "Volk 2", "3 Tage", 3, "2026-07-04", nil, true},
		{"TREATMENT", "2026-08-01", "Oxalsäure 3,5 %", 12.5, "ml", nil, "OX-1", nil, "Garten am Bach", "Volk 1", "einmalig", 3, "2026-08-04",
			bernd.name, false},
		{"TREATMENT", "2026-09-01", "Thymol <frei>", nil, "g", nil, nil, nil, "Garten am Bach", "Volk 1", nil, nil, nil, anna.name, false},
	}
	if p.Total != len(want) || p.Next != nil || !jsonEqual(p.Rows, want) {
		t.Fatalf("page %+v\nwant %v", p, want)
	}
	for _, word := range []string{"Rechnung 17", "verschüttet", anna.sub, bernd.sub} {
		if w := e.vosCall("GET", medicineTarget(anna.sub, all...)); strings.Contains(w.Body.String(), word) {
			t.Errorf("%q in the export: %s", word, w.Body.String())
		}
	}
	// The helper Bernd treated at Anna's apiary: not his record.
	if p := e.clubPageOf("medicine_records", medicineTarget(bernd.sub, "date"), 1); p.Total != 0 || len(p.Rows) != 0 {
		t.Fatalf("helper: %+v", p)
	}

	// A subject missing from the directory has no name.
	e.mu.Lock()
	e.directory = []user{clara}
	e.mu.Unlock()
	e.now = e.now.Add(directory.RefreshEvery + time.Minute)
	p = e.clubPageOf("medicine_records", medicineTarget(anna.sub, "administered_by"), 1)
	if !jsonEqual(p.Rows, [][]any{{nil}, {nil}, {nil}, {nil}, {nil}}) {
		t.Fatalf("names without directory entry: %v", p.Rows)
	}
	// Without a fresh directory no names at all.
	e.mu.Lock()
	e.directory = []user{anna, bernd}
	e.mu.Unlock()
	e.dirStatus = http.StatusForbidden
	e.now = e.now.Add(directory.MaxAge + time.Minute)
	p = e.clubPageOf("medicine_records", medicineTarget(anna.sub, "administered_by", "date"), 2)
	if p.Total != 5 || !jsonEqual(p.Rows[3], []any{nil, "2026-08-01"}) {
		t.Fatalf("stale directory: %v", p.Rows)
	}
}

// TestVosClubExportMedicineErrors: wrong columns and cursors of the
// medicine record are 400 invalid.
func TestVosClubExportMedicineErrors(t *testing.T) {
	e := newEnv(t)
	for _, target := range []string{
		medicineTarget("x", "date", "notes"),
		medicineTarget("x", "date", "date"),
		medicineTarget("x", "date") + "&cursor=%25%25",
		medicineTarget("x", "date") + "&cursor=WyJhIiwiYiJd",
		medicineTarget("x", "date") + "&cursor=" + strings.Repeat("A", store.MaxCursor+1),
	} {
		if w := e.vosCall("GET", target); w.Code != http.StatusBadRequest || w.Body.String() != `{"error":"invalid"}`+"\n" {
			t.Errorf("%s: %d %s", target, w.Code, w.Body.String())
		}
	}
}

// TestVosClubExportMedicineConformance puts the kind medicine_records
// through the checks of vos-club-export.v1.
func TestVosClubExportMedicineConformance(t *testing.T) {
	e, _, _ := recordYear(t)
	opts := e.conformOptions()
	conformtest.ClubExport(t, e.conformCall(), conformtest.ClubExportOptions{
		ModuleID: clientID, Kind: "medicine_records", Columns: exportColumns(t, "medicine_records"),
		Subject: anna.sub, UnknownSubject: opts.UnknownSubject, Raw: opts.Raw,
	})
}
