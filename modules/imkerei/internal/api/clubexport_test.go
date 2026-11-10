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
)

// manifestExports returns provides.exports of module.json.
func manifestExports(t *testing.T) []struct {
	Kind    string `json:"kind"`
	Right   string `json:"right"`
	Columns []struct {
		Key      string `json:"key"`
		Personal bool   `json:"personal"`
	} `json:"columns"`
	Preselected []string `json:"preselected"`
} {
	t.Helper()
	b, err := os.ReadFile("../../module.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Provides struct {
			Exports []struct {
				Kind    string `json:"kind"`
				Right   string `json:"right"`
				Columns []struct {
					Key      string `json:"key"`
					Personal bool   `json:"personal"`
				} `json:"columns"`
				Preselected []string `json:"preselected"`
			} `json:"exports"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m.Provides.Exports
}

// hiveColumns are the column keys of the kind hives in the manifest.
func hiveColumns(t *testing.T) []string {
	t.Helper()
	ex := manifestExports(t)
	if len(ex) != 1 || ex[0].Kind != "hives" {
		t.Fatalf("provides.exports: %+v", ex)
	}
	var keys []string
	for _, c := range ex[0].Columns {
		keys = append(keys, c.Key)
	}
	return keys
}

// TestManifestHiveExport: the manifest announces what the endpoint
// serves, with the read right and notes as personal, not preselected.
func TestManifestHiveExport(t *testing.T) {
	ex := manifestExports(t)[0]
	if !slices.Equal(hiveColumns(t), store.HiveExportColumns) {
		t.Fatalf("columns %v, store %v", hiveColumns(t), store.HiveExportColumns)
	}
	if ex.Right != api.RightRead || !slices.Equal(ex.Preselected, []string{"apiary", "name", "status"}) {
		t.Fatalf("right %q, preselected %v", ex.Right, ex.Preselected)
	}
	for _, c := range ex.Columns {
		if c.Personal != (c.Key == "notes") {
			t.Errorf("column %s: personal %v", c.Key, c.Personal)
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

// clubPage calls target, checks the page against the contract and
// decodes it.
func (e *env) clubPage(target string, columns int) clubPageJSON {
	e.t.Helper()
	w := e.vosCall("GET", target)
	mustStatus(e.t, w, http.StatusOK)
	if err := vosconform.ValidateClubExport(w.Body.Bytes(), clientID, "hives", columns); err != nil {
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

func (p *pageStore) HiveExport(_ context.Context, actor store.Actor, columns []string, _ string, limit int) (store.HiveExportPage, error) {
	p.actor, p.limit = actor, limit
	page := store.HiveExportPage{Total: 10 * limit, More: true}
	for i := range limit {
		page.Rows = append(page.Rows, store.HiveExportRow{Cells: []any{p.cell}, Cursor: "c" + strings.Repeat("x", i%3) + string(rune('a'+i%26))})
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
