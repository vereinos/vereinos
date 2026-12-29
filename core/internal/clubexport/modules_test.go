package clubexport

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/jws"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/xlsx"
)

const testIssuer = "https://verein.test"

// hivesRight is the right of the module kind imkerei.hives,
// recordsRight that of imkerei.medicine_records.
const (
	hivesRight   access.Right = "imkerei.staende.lesen"
	recordsRight access.Right = "imkerei.nachweise.drucken"
)

// testSigner issues call tokens like oidc.CallSigner.
type testSigner struct{ priv *ecdsa.PrivateKey }

func (s *testSigner) CallToken(moduleID, method, target string, _ []byte) (string, error) {
	jti := make([]byte, 16)
	_, _ = rand.Read(jti)
	now := time.Now().Unix()
	return jws.SignES256Typed(s.priv, modcall.TokenType, "k1", map[string]any{
		"iss": testIssuer, "aud": moduleID, "iat": now, "exp": now + 60,
		"jti": base64.RawURLEncoding.EncodeToString(jti), "htm": method, "vos_path": target,
	})
}

// pairwise stands for the pairwise subjects of the OIDC provider.
type pairwise struct{}

func (pairwise) Subject(clientID, accountID string) string {
	return "sub-" + clientID + "-" + accountID[len(accountID)-4:]
}

// hiveCall is a call the test module accepted.
type hiveCall struct {
	subject, cursor string
	columns         []string
	// audited is how many export.module entries the log held by then.
	audited int
}

// hiveModule is the test module imkerei: it checks every call token with
// modcall.Verify and serves GET /vos/club-export/hives, pageSize rows of
// rows per page for the subject of admin, nothing for anyone else.
type hiveModule struct {
	t        *testing.T
	e        *env
	keys     modcall.KeySet
	srv      *httptest.Server
	pageSize int
	rows     []map[string]any
	// broken changes the answer of the page with that number (1 is the
	// first) as named: "status", "cells", "loop".
	broken map[int]string
	// totals replaces the total of the page with that number.
	totals map[int]int
	// delay holds back every answer.
	delay   time.Duration
	mu      sync.Mutex
	calls   []hiveCall
	refused int
}

var hiveExport = manifest.ExportKind{
	Kind: "hives", Name: map[string]string{"de": "Völkerliste", "en": "Hive list"}, Right: string(hivesRight),
	Columns: []manifest.ExportColumn{
		{Key: "apiary", Name: map[string]string{"de": "Stand", "en": "Apiary"}},
		{Key: "name", Name: map[string]string{"de": "Name", "en": "Name"}},
		{Key: "count", Name: map[string]string{"de": "Anzahl", "en": "Count"}},
		{Key: "notes", Name: map[string]string{"de": "Notizen", "en": "Notes"}, Personal: true},
	},
	Preselected: []string{"apiary", "name"},
}

var recordsExport = manifest.ExportKind{
	Kind: "medicine_records", Name: map[string]string{"de": "Bestandsbuch", "en": "Medicine record"}, Right: string(recordsRight),
	Columns: []manifest.ExportColumn{
		{Key: "date", Name: map[string]string{"de": "Datum", "en": "Date"}},
		{Key: "administered_by", Name: map[string]string{"de": "Angewendet von", "en": "Administered by"}, Personal: true},
	},
	Preselected: []string{"date"},
}

func (m *hiveModule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	claims, err := modcall.Verify(r, m.keys, testIssuer, "imkerei", time.Now())
	if err != nil || claims.VosPath != r.URL.RequestURI() || claims.Htm != r.Method {
		m.mu.Lock()
		m.refused++
		m.mu.Unlock()
		modcall.Reject(w)
		return
	}
	q := r.URL.Query()
	// Not e.entries: its t.Fatal must not run outside the test goroutine.
	audited, _ := m.e.log.List(context.Background(), audit.Filter{Action: ActionModule, Limit: audit.MaxLimit})
	call := hiveCall{subject: q.Get("subject"), cursor: q.Get("cursor"), columns: strings.Split(q.Get("columns"), ","), audited: len(audited)}
	m.mu.Lock()
	m.calls = append(m.calls, call)
	page := len(m.calls)
	m.mu.Unlock()
	if r.URL.Path != modcall.ClubExportPath+"hives" {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}
	var all []map[string]any
	if call.subject == (pairwise{}).Subject("imkerei", admin) {
		all = m.rows
	}
	start, _ := strconv.Atoi(call.cursor)
	end := min(start+m.pageSize, len(all))
	rows := [][]any{}
	for _, row := range all[start:end] {
		cells := []any{}
		for _, c := range call.columns {
			cells = append(cells, row[c])
		}
		rows = append(rows, cells)
	}
	total := len(all)
	if t, ok := m.totals[page]; ok {
		total = t
	}
	time.Sleep(m.delay)
	var next any
	if end < len(all) {
		next = strconv.Itoa(end)
	}
	switch m.broken[page] {
	case "status":
		w.WriteHeader(http.StatusInternalServerError)
		return
	case "cells":
		rows = append(rows, make([]any, len(call.columns)+1))
	case "loop":
		next = call.cursor
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"contract": "vos-club-export.v1", "module": "imkerei", "kind": "hives", "total": total, "rows": rows, "next": next})
}

func (m *hiveModule) seen() []hiveCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

// withHives gives admin the right of imkerei.hives and rebuilds the
// service of e with the module imkerei holding n rows, pageSize per page.
// The modules also hold "aaa" (another active one) and "zzz" (inactive),
// both with a kind admin may download.
func (e *env) withHives(n, pageSize int) *hiveModule {
	e.t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		e.t.Fatal(err)
	}
	m := &hiveModule{t: e.t, e: e, keys: modcall.KeySet{"k1": &priv.PublicKey}, pageSize: pageSize, broken: map[int]string{}, totals: map[int]int{}}
	for i := range n {
		m.rows = append(m.rows, map[string]any{"apiary": fmt.Sprintf("Stand %03d", i), "name": "Volk " + strconv.Itoa(i), "count": i - 1, "notes": "Notiz von Anna Muster"})
	}
	m.srv = httptest.NewServer(m)
	e.t.Cleanup(m.srv.Close)
	e.auth.rights[admin] = append(e.auth.rights[admin], hivesRight, "aaa.lesen", "zzz.lesen")
	other := func(id string) manifest.ExportKind {
		k := hiveExport
		k.Kind, k.Right = "list", id+".lesen"
		return k
	}
	mods := []Module{
		{ID: "zzz", Exports: []manifest.ExportKind{other("zzz")}},
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Upstream: m.srv.URL, Exports: []manifest.ExportKind{hiveExport, recordsExport}},
		{ID: "aaa", Upstream: "http://127.0.0.1:9", Exports: []manifest.ExportKind{other("aaa")}},
	}
	e.modules = &mods
	e.rebuild(modcall.New(&testSigner{priv: priv}, modcall.Options{}))
	return m
}

// rebuild builds service and handler of e again with its modules.
func (e *env) rebuild(caller Caller) {
	e.t.Helper()
	var err error
	e.s, err = New(Options{Store: e.st, Members: e.counted, Roles: e.roleSrc, Calendar: e.cal, Audit: e.log, Now: func() time.Time { return e.now },
		Logger:  e.s.log,
		Modules: func(context.Context) ([]Module, error) { return *e.modules, nil }, Caller: caller, Subjects: pairwise{}})
	if err != nil {
		e.t.Fatal(err)
	}
	if e.h, err = NewHandler(e.s, e.auth, e.auth); err != nil {
		e.t.Fatal(err)
	}
}

// aborted serves a download and tells whether the handler broke the
// connection (http.ErrAbortHandler).
func (e *env) aborted(path string) (body string, aborted bool) {
	e.t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("X-Test-Account", admin)
	r.Header.Set("X-Test-Fresh", "1")
	func() {
		defer func() {
			if v := recover(); v != nil {
				if v != http.ErrAbortHandler {
					panic(v)
				}
				aborted = true
			}
		}()
		e.h.ServeHTTP(rec, r)
	}()
	return rec.Body.String(), aborted
}

func TestModuleKindsList(t *testing.T) {
	e := newEnv(t, 0)
	e.withHives(1, 10)
	keys := func(account string) []string {
		var out struct {
			Kinds []map[string]any `json:"kinds"`
		}
		rec := e.do(account, false, "GET", Prefix+"/kinds", "")
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("kinds: %d %s", rec.Code, rec.Body)
		}
		var ks []string
		for _, k := range out.Kinds {
			ks = append(ks, k["key"].(string))
			if k["key"] == "imkerei.hives" {
				raw, _ := json.Marshal(k)
				want := `{"column_names":{"apiary":{"de":"Stand","en":"Apiary"},"count":{"de":"Anzahl","en":"Count"},"name":{"de":"Name","en":"Name"},"notes":{"de":"Notizen","en":"Notes"}},` +
					`"columns":["apiary","name","count","notes"],"formats":["xlsx","csv","json"],"key":"imkerei.hives","lang":false,"module":"imkerei","module_name":{"de":"Imkerei","en":"Beekeeping"},` +
					`"name":{"de":"Völkerliste","en":"Hive list"},"path":"imkerei.hives","personal":["notes"],"preselected":["apiary","name"],"status":false}`
				if string(raw) != want {
					t.Errorf("kind = %s\nwant   %s", raw, want)
				}
			}
			if _, ok := k["module"]; !ok && strings.Contains(k["key"].(string), ".") {
				t.Errorf("module kind without module: %v", k)
			}
			if k["key"] == "aaa.list" && !reflect.DeepEqual(k["module_name"], map[string]any{}) {
				t.Errorf("module without a name: module_name %v", k["module_name"])
			}
			if _, ok := k["module"]; ok && !strings.Contains(k["key"].(string), ".") {
				t.Errorf("core kind with module fields: %v", k)
			}
		}
		return ks
	}
	// Core kinds first and unchanged, then the active modules by ID; zzz
	// is not active.
	if got, want := keys(admin), []string{"members", "roles", "role_assignments", "calendar", "aaa.list", "imkerei.hives"}; !slices.Equal(got, want) {
		t.Fatalf("admin kinds = %v, want %v", got, want)
	}
	// Without the right of the module: only what reader had before.
	if got, want := keys(reader), []string{"members", "calendar"}; !slices.Equal(got, want) {
		t.Fatalf("reader kinds = %v, want %v", got, want)
	}
}

// kindsOf returns the keys of GET /kinds of account and its "wizard".
func (e *env) kindsOf(account string) ([]string, bool) {
	e.t.Helper()
	var out struct {
		Kinds []struct {
			Key string `json:"key"`
		} `json:"kinds"`
		Wizard *bool `json:"wizard"`
	}
	rec := e.do(account, false, "GET", Prefix+"/kinds", "")
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Wizard == nil {
		e.t.Fatalf("kinds: %d %s", rec.Code, rec.Body)
	}
	var keys []string
	for _, k := range out.Kinds {
		keys = append(keys, k.Key)
	}
	return keys, *out.Wizard
}

// The wizard opens for every right of a kind with rights, also a module
// right alone of an active module; the club events alone do not open it.
func TestWizardAccessByKinds(t *testing.T) {
	e := newEnv(t, 0)
	e.withHives(1, 10)
	e.auth.rights[other] = []access.Right{recordsRight}
	state := `{"kind":"imkerei.medicine_records","step":1,"columns":["date"],"status":"active","format":"csv","sep":","}`
	check := func(name, account string, wantKeys []string, want bool) {
		t.Helper()
		keys, wizard := e.kindsOf(account)
		if !slices.Equal(keys, wantKeys) || wizard != want {
			t.Errorf("%s: kinds %v wizard %v, want %v %v", name, keys, wizard, wantKeys, want)
		}
		status := 403
		if want {
			status = 200
		}
		if rec := e.do(account, false, "GET", Prefix+"/wizard", ""); rec.Code != status {
			t.Errorf("%s: GET wizard %d %s, want %d", name, rec.Code, rec.Body, status)
		}
	}
	check("module right only", other, []string{"calendar", "imkerei.medicine_records"}, true)
	if rec := e.do(other, false, "PUT", Prefix+"/wizard", state); rec.Code != 200 {
		t.Fatalf("PUT wizard with module right: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(other, false, "DELETE", Prefix+"/wizard", ""); rec.Code != 204 {
		t.Fatalf("DELETE wizard with module right: %d %s", rec.Code, rec.Body)
	}
	check("core right", reader, []string{"members", "calendar"}, true)
	check("roles right", roler, []string{"roles", "calendar"}, true)

	e.auth.rights[other] = nil
	check("no right", other, []string{"calendar"}, false)
	for _, m := range []string{"PUT", "DELETE"} {
		if rec := e.do(other, false, m, Prefix+"/wizard", state); rec.Code != 403 {
			t.Errorf("%s wizard without right: %d %s", m, rec.Code, rec.Body)
		}
	}

	// The right of an inactive module does not count.
	e.auth.rights[other] = []access.Right{recordsRight}
	(*e.modules)[1].Upstream = ""
	check("inactive module", other, []string{"calendar"}, false)
	if rec := e.do("", false, "GET", Prefix+"/kinds", ""); rec.Code != 401 {
		t.Errorf("kinds without session: %d", rec.Code)
	}
}

// Every refusal comes before the module is asked.
func TestModuleDownloadRefusals(t *testing.T) {
	e := newEnv(t, 0)
	m := e.withHives(3, 10)
	cases := []struct {
		name, account string
		fresh         bool
		path          string
		status        int
		code          string
	}{
		{"unauthenticated", "", true, "/imkerei.hives?format=csv&columns=name", 401, "unauthenticated"},
		{"without the right", reader, true, "/imkerei.hives?format=csv&columns=name", 403, "forbidden"},
		{"check without the right", reader, true, "/imkerei.hives/check?format=csv&columns=name", 403, "forbidden"},
		{"not fresh", admin, false, "/imkerei.hives?format=csv&columns=name", 403, "reauth_required"},
		{"unknown column", admin, true, "/imkerei.hives?format=csv&columns=name,owner", 400, "invalid"},
		{"column twice", admin, true, "/imkerei.hives?format=csv&columns=name,name", 400, "invalid"},
		{"vcard", admin, true, "/imkerei.hives?format=vcard&columns=name", 400, "invalid"},
		{"ics", admin, true, "/imkerei.hives?format=ics&columns=name", 400, "invalid"},
		{"status", admin, true, "/imkerei.hives?format=csv&columns=name&status=all", 400, "invalid"},
		{"lang", admin, true, "/imkerei.hives?format=csv&columns=name&lang=de", 400, "invalid"},
		{"unknown kind", admin, true, "/imkerei.treatments?format=csv&columns=name", 404, "not_found"},
		{"unknown module", admin, true, "/brett.hives?format=csv&columns=name", 404, "not_found"},
		{"no dot", admin, true, "/hives?format=csv&columns=name", 404, "not_found"},
		{"check", admin, true, "/imkerei.hives/check?format=csv&columns=name", 204, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.do(tc.account, tc.fresh, "GET", Prefix+tc.path, "")
			if rec.Code != tc.status || (tc.code != "" && !strings.Contains(rec.Body.String(), `"error":"`+tc.code+`"`)) {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
		})
	}
	if calls := m.seen(); len(calls) != 0 || len(e.entries(ActionModule)) != 0 {
		t.Fatalf("module asked %d times, %d audit entries", len(calls), len(e.entries(ActionModule)))
	}
}

func TestModuleDownload(t *testing.T) {
	const n = 7 // three pages of three
	for _, format := range []string{"csv", "xlsx", "json"} {
		t.Run(format, func(t *testing.T) {
			e := newEnv(t, 0)
			m := e.withHives(n, 3)
			query := "?format=" + format + "&columns=count,apiary"
			if format == "csv" {
				query += "&sep=%3B"
			}
			rec := e.do(admin, true, "GET", Prefix+"/imkerei.hives"+query, "")
			if rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="imkerei.hives-2026-11-09.`+format+`"` {
				t.Errorf("Content-Disposition = %s", cd)
			}
			var got [][]string
			switch format {
			case "csv":
				r := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), "\ufeff")))
				r.Comma = ';'
				recs, err := r.ReadAll()
				if err != nil {
					t.Fatal(err)
				}
				got = recs
			case "xlsx":
				parts := unzip(t, rec.Body.Bytes())
				if !strings.Contains(string(parts["xl/workbook.xml"]), `name="imkerei.hives"`) {
					t.Errorf("workbook = %s", parts["xl/workbook.xml"])
				}
				got = cells(t, string(parts[xlsx.SheetPart]))
			case "json":
				var doc struct {
					Format  string           `json:"format"`
					Columns []string         `json:"columns"`
					Rows    []map[string]any `json:"rows"`
				}
				dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
				dec.UseNumber()
				if err := dec.Decode(&doc); err != nil || doc.Format != "vereinos.module-export.v1" || !slices.Equal(doc.Columns, []string{"count", "apiary"}) {
					t.Fatalf("json %v: %s", err, rec.Body)
				}
				got = [][]string{doc.Columns}
				for _, row := range doc.Rows {
					if len(row) != 2 {
						t.Errorf("row with keys %v", row)
					}
					got = append(got, []string{string(row["count"].(json.Number)), row["apiary"].(string)})
				}
			}
			want := [][]string{{"count", "apiary"}}
			for i := range n {
				want = append(want, []string{strconv.Itoa(i - 1), fmt.Sprintf("Stand %03d", i)})
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("rows = %v\nwant %v", got, want)
			}

			calls := m.seen()
			if len(calls) != 3 {
				t.Fatalf("%d calls, want 3", len(calls))
			}
			for i, c := range calls {
				if c.subject != "sub-imkerei-0001" || !slices.Equal(c.columns, []string{"count", "apiary"}) || c.cursor != []string{"", "3", "6"}[i] {
					t.Errorf("call %d = %+v", i, c)
				}
			}
			// The entry comes after the first page and before the second.
			if calls[0].audited != 0 || calls[1].audited != 1 {
				t.Errorf("audit entries at the calls: %d, %d", calls[0].audited, calls[1].audited)
			}
			if m.refused != 0 {
				t.Errorf("%d calls refused", m.refused)
			}
			entries := e.entries(ActionModule)
			if len(entries) != 1 {
				t.Fatalf("%d entries", len(entries))
			}
			d := entries[0].Details
			if want := map[string]string{"module": "imkerei", "kind": "hives", "format": format, "columns": "count,apiary", "count": "7"}; fmt.Sprint(d) != fmt.Sprint(want) {
				t.Errorf("details = %v, want %v", d, want)
			}
			if entries[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: admin}) || entries[0].Target != (audit.Target{}) {
				t.Errorf("entry = %+v", entries[0])
			}
			if raw, _ := json.Marshal(entries[0]); strings.Contains(string(raw), "sub-") || strings.Contains(string(raw), "Stand") {
				t.Errorf("entry holds subject or values: %s", raw)
			}
		})
	}
}

// A cell of the module that looks like a formula stays text: CSV puts an
// apostrophe in front, XLSX has inline strings only. Numbers stay numbers.
func TestModuleFormulas(t *testing.T) {
	e := newEnv(t, 0)
	m := e.withHives(2, 10)
	m.rows[0]["name"] = `=HYPERLINK("https://evil.example","x")`
	m.rows[1]["name"] = "@SUM(A1)"
	m.rows[1]["notes"] = nil

	rec := e.do(admin, true, "GET", Prefix+"/imkerei.hives?format=csv&columns=name,count,notes", "")
	want := "\ufeffname,count,notes\r\n\"'=HYPERLINK(\"\"https://evil.example\"\",\"\"x\"\")\",-1,Notiz von Anna Muster\r\n'@SUM(A1),0,\r\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("csv = %q\nwant %q", rec.Body, want)
	}
	rec = e.do(admin, true, "GET", Prefix+"/imkerei.hives?format=xlsx&columns=name,count", "")
	sheet := string(unzip(t, rec.Body.Bytes())[xlsx.SheetPart])
	if strings.Contains(sheet, "<f>") || strings.Contains(sheet, "<f ") || strings.Contains(sheet, "<v>") || !strings.Contains(sheet, `=HYPERLINK(&#34;https://evil.example&#34;,&#34;x&#34;)`) {
		t.Fatalf("sheet = %s", sheet)
	}
	if got := cells(t, sheet); fmt.Sprint(got) != `[[name count] [=HYPERLINK("https://evil.example","x") -1] [@SUM(A1) 0]]` {
		t.Fatalf("cells = %v", got)
	}
	rec = e.do(admin, true, "GET", Prefix+"/imkerei.hives?format=json&columns=name,count,notes", "")
	if !strings.Contains(rec.Body.String(), `{"name":"@SUM(A1)","count":0,"notes":null}`) {
		t.Fatalf("json = %s", rec.Body)
	}
}

// Whatever goes wrong before the first byte is 502 without an entry.
func TestModuleUnavailable(t *testing.T) {
	cases := []struct {
		name, reason string
		setup        func(e *env, m *hiveModule)
	}{
		{"not reachable", reasonUnreachable, func(e *env, m *hiveModule) { m.srv.Close() }},
		{"status 500", reasonStatus, func(e *env, m *hiveModule) { m.broken[1] = "status" }},
		{"wrong number of cells", reasonInvalid, func(e *env, m *hiveModule) { m.broken[1] = "cells" }},
		{"not active", reasonInactive, func(e *env, m *hiveModule) { (*e.modules)[1].Upstream = "" }},
		{"wrong token", reasonStatus, func(e *env, m *hiveModule) {
			other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			m.keys = modcall.KeySet{"k1": &other.PublicKey}
		}},
		{"more rows than total", reasonTotal, func(e *env, m *hiveModule) { m.totals[1] = 1 }},
		{"last page short of total", reasonTotal, func(e *env, m *hiveModule) { m.pageSize, m.totals[1] = 10, 6 }},
		{"last page over total", reasonTotal, func(e *env, m *hiveModule) { m.pageSize, m.totals[1] = 10, 4 }},
		{"total over limit", reasonTooMany, func(e *env, m *hiveModule) { m.totals[1] = MaxModuleRows + 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, 0)
			m := e.withHives(5, 2)
			tc.setup(e, m)
			rec := e.do(admin, true, "GET", Prefix+"/imkerei.hives?format=csv&columns=name", "")
			if rec.Code != http.StatusBadGateway || strings.TrimSpace(rec.Body.String()) != `{"error":"module_unavailable"}` {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if n := len(e.entries(ActionModule)); n != 0 {
				t.Fatalf("%d audit entries", n)
			}
			if logs := e.logs.String(); !strings.Contains(logs, "module not available") || !strings.Contains(logs, "reason="+tc.reason) || strings.Contains(logs, "sub-") || strings.Contains(logs, "Volk") {
				t.Fatalf("logs = %s", logs)
			}
		})
	}
}

// What goes wrong after the first byte breaks the connection.
func TestModuleAbort(t *testing.T) {
	cases := []struct {
		name, reason string
		rows, page   int
		setup        func(m *hiveModule)
	}{
		{"error on page 2", reasonStatus, 5, 2, func(m *hiveModule) { m.broken[2] = "status" }},
		{"invalid page 3", reasonInvalid, 5, 2, func(m *hiveModule) { m.broken[3] = "cells" }},
		{"repeated cursor", reasonCursor, 5, 2, func(m *hiveModule) { m.broken[2] = "loop" }},
		{"too many pages", reasonPages, MaxModulePages + 1, 1, func(*hiveModule) {}},
		{"more rows than the first total", reasonTotal, 5, 2, func(m *hiveModule) { m.totals[1] = 3 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, 0)
			m := e.withHives(tc.rows, tc.page)
			tc.setup(m)
			body, aborted := e.aborted(Prefix + "/imkerei.hives?format=csv&columns=name")
			if !aborted {
				t.Fatalf("not aborted: %d bytes", len(body))
			}
			if n := len(e.entries(ActionModule)); n != 1 {
				t.Fatalf("%d audit entries", n)
			}
			logs := e.logs.String()
			if !strings.Contains(logs, "download incomplete") || !strings.Contains(logs, "reason="+tc.reason) || strings.Contains(logs, "sub-") || strings.Contains(logs, "Volk") {
				t.Fatalf("logs = %s", logs)
			}
		})
	}
}

// A module export may outlast the server's WriteTimeout: each page moves
// the write deadline, but never past writeMax.
func TestModuleWriteDeadline(t *testing.T) {
	cases := []struct {
		name     string
		max      time.Duration
		complete bool
	}{
		{"extended per page", time.Minute, true},
		{"capped", 250 * time.Millisecond, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, 0)
			m := e.withHives(6, 1)
			m.delay = 100 * time.Millisecond
			e.h.writeStep, e.h.writeMax = 300*time.Millisecond, tc.max
			srv := httptest.NewUnstartedServer(e.h)
			srv.Config.ReadTimeout, srv.Config.WriteTimeout = 300*time.Millisecond, 300*time.Millisecond
			srv.Start()
			t.Cleanup(srv.Close)

			r, err := http.NewRequest("GET", srv.URL+Prefix+"/imkerei.hives?format=csv&columns=name", nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("X-Test-Account", admin)
			r.Header.Set("X-Test-Fresh", "1")
			var body []byte
			res, err := srv.Client().Do(r)
			if err == nil {
				body, err = io.ReadAll(res.Body)
				res.Body.Close()
			}
			complete := err == nil && res.StatusCode == http.StatusOK && strings.Count(string(body), "Volk") == 6
			if complete != tc.complete {
				t.Fatalf("complete = %v (err %v), body %q", complete, err, body)
			}
			if n := len(m.seen()); n != 6 && tc.complete {
				t.Fatalf("%d pages", n)
			}
		})
	}
}

// A saved state of a module kind lives as long as the module.
func TestModuleWizard(t *testing.T) {
	e := newEnv(t, 0)
	e.withHives(1, 10)
	state := `{"kind":"imkerei.hives","step":1,"columns":["name"],"status":"active","format":"json","sep":","}`
	if rec := e.do(admin, false, "PUT", Prefix+"/wizard", state); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{
		`{"kind":"imkerei.hives","step":1,"columns":["owner"],"status":"active","format":"json","sep":","}`,
		`{"kind":"imkerei.hives","step":1,"columns":["name"],"status":"active","format":"vcard","sep":","}`,
		`{"kind":"imkerei.treatments","step":1,"columns":["name"],"status":"active","format":"json","sep":","}`,
	} {
		if rec := e.do(admin, false, "PUT", Prefix+"/wizard", bad); rec.Code != 400 {
			t.Errorf("%s: %d %s", bad, rec.Code, rec.Body)
		}
	}
	src := e.s.DeskSource(e.auth)
	items, err := src.Items(context.Background(), desk.Request{AccountID: admin})
	if err != nil || len(items) != 1 {
		t.Fatalf("desk = %v, %v", items, err)
	}
	// Without the right the card hides, the state stays.
	rights := e.auth.rights[admin]
	e.auth.rights[admin] = slices.DeleteFunc(slices.Clone(rights), func(r access.Right) bool { return r == hivesRight })
	if items, err := src.Items(context.Background(), desk.Request{AccountID: admin}); err != nil || len(items) != 0 {
		t.Fatalf("desk without right = %v, %v", items, err)
	}
	e.auth.rights[admin] = rights
	// The module is removed: the state goes, so does the card.
	*e.modules = (*e.modules)[:1]
	if items, err := src.Items(context.Background(), desk.Request{AccountID: admin}); err != nil || len(items) != 0 {
		t.Fatalf("desk after removal = %v, %v", items, err)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM export_wizard`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d states left, %v", n, err)
	}
	if rec := e.do(admin, false, "GET", Prefix+"/wizard", ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("wizard = %d %s", rec.Code, rec.Body)
	}
}

func TestModuleOptions(t *testing.T) {
	e := newEnv(t, 0)
	_, err := New(Options{Store: e.st, Members: e.counted, Roles: e.roleSrc, Audit: e.log,
		Modules: func(context.Context) ([]Module, error) { return nil, nil }})
	if err == nil {
		t.Fatal("modules without caller accepted")
	}
}

func TestSheetName(t *testing.T) {
	long := Kind{Key: strings.Repeat("m", 32) + "." + strings.Repeat("k", 32)}
	if got := sheetName(long); len(got) != 31 {
		t.Fatalf("sheetName = %q", got)
	}
	if got := sheetName(Kind{Key: "imkerei.hives"}); got != "imkerei.hives" {
		t.Fatalf("sheetName = %q", got)
	}
}
