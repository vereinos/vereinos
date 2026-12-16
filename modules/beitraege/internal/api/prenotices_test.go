package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func prenoticeRoleCases() []roleCase {
	return []roleCase{
		{"POST", "/api/prenotices/list", func(e *env, admin *http.Cookie) (string, any) {
			e.collectable(admin)
			return "/api/prenotices/list", map[string]any{"format": "html", "lang": "de"}
		}, 200},
		{"GET", "/api/audit-report", func(*env, *http.Cookie) (string, any) { return "/api/audit-report", nil }, 200},
		{"GET", "/api/audit-report/csv", func(*env, *http.Cookie) (string, any) { return "/api/audit-report/csv?lang=de", nil }, 200},
	}
}

// TestPrenoticeListPage: the page in de and en with reference, account
// holder, masked IBAN, amount, day and creditor ID, never a full IBAN;
// one LIST row per mandate; the log holds the number of lines only.
func TestPrenoticeListPage(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	start := len(e.logs.String())
	for _, lang := range []string{"de", "en"} {
		w := e.do(kasse, "POST", "/api/prenotices/list", map[string]any{"collection_date": "2027-03-03", "format": "html", "lang": lang})
		mustStatus(t, w, http.StatusOK)
		h := w.Header()
		if h.Get("Content-Type") != "text/html; charset=utf-8" || h.Get("Content-Security-Policy") != printout.CSP || h.Get("Cache-Control") != "no-store" {
			t.Fatalf("headers %v", h)
		}
		golden(t, "prenotices_"+lang+".html", w.Body.Bytes())
		body := w.Body.String()
		for _, want := range []string{"VFL-1", "VFL-2", "VFL-3", "Hildegard Kontoinhaberin", "DE89 •••• 3000", "AT61 •••• 3201", "DE98ZZZ09999999999"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %q", lang, want)
			}
		}
		for _, iban := range []string{ibanDE, ibanAT, groupForTest(ibanDE)[:14]} {
			if strings.Contains(body, iban) {
				t.Errorf("%s: page holds the IBAN %q", lang, iban)
			}
		}
	}
	if !strings.Contains(e.do(kasse, "POST", "/api/prenotices/list", map[string]any{"format": "html", "lang": "de"}).Body.String(), "240,00 €") {
		t.Error("no amount of the family")
	}
	// Three prints on one day: one row per mandate.
	e.exec(`SELECT 1`)
	var rows, list int
	if err := e.db.QueryRow(`SELECT count(*), count(DISTINCT mandate_id) FROM prenotices WHERE source = 'LIST' AND due_on = '2027-03-03'`).Scan(&rows, &list); err != nil ||
		rows != 3 || list != 3 {
		t.Fatalf("prenotices %d over %d mandates %v", rows, list, err)
	}
	var cents int64
	if err := e.db.QueryRow(`SELECT p.amount_cents FROM prenotices p JOIN mandates m ON m.id = p.mandate_id WHERE m.reference = 'VFL-1'`).Scan(&cents); err != nil || cents != 24000 {
		t.Fatalf("amount %d %v", cents, err)
	}
	logs := e.logs.String()[start:]
	for _, secret := range []string{"VFL-", "Hildegard", "3000", "DE89"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q: %s", secret, logs)
		}
	}
	if !strings.Contains(logs, `"msg":"prenotice list","rows":3`) {
		t.Errorf("log without rows: %s", logs)
	}
}

// TestPrenoticeListCSV: BOM, separator per language, CRLF, the file name;
// an account holder that starts like a formula gets a leading '.
func TestPrenoticeListCSV(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	for _, tc := range []struct {
		lang, sep, name, amount string
	}{
		{"de", ";", "vorabankuendigung-2027-03-03.csv", "240,00"},
		{"en", ",", "prenotice-2027-03-03.csv", "240.00"},
	} {
		w := e.do(kasse, "POST", "/api/prenotices/list", map[string]any{"format": "csv", "lang": tc.lang})
		mustStatus(t, w, http.StatusOK)
		h := w.Header()
		if h.Get("Content-Type") != "text/csv; charset=utf-8" || h.Get("Content-Disposition") != "attachment; filename="+tc.name ||
			h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("headers %v", h)
		}
		body := w.Body.String()
		lines := strings.Split(strings.TrimPrefix(body, "\uFEFF"), "\r\n")
		if !strings.HasPrefix(body, "\uFEFF") || len(lines) != 5 || lines[4] != "" {
			t.Fatalf("%s: %q", tc.lang, body)
		}
		want := strings.Join([]string{"VFL-1", "Hildegard Kontoinhaberin", "DE89 •••• 3000", tc.amount, "2027-03-03", "TSV Beispielstadt e. V.", "DE98ZZZ09999999999"}, tc.sep)
		if lines[1] != want {
			t.Fatalf("%s: line %q, want %q", tc.lang, lines[1], want)
		}
		if strings.Contains(body, ibanDE) || strings.Contains(body, ibanAT) {
			t.Fatalf("%s: full IBAN in the file", tc.lang)
		}
	}
	vfl1 := decodeBody[[]store.Mandate](t, e.do(kasse, "GET", "/api/mandates", nil))[0]
	for _, name := range []string{`=HYPERLINK("https://evil.example","x")`, "+1", "-1", "@SUM(1)", "  =1"} {
		mustStatus(t, e.do(kasse, "PATCH", "/api/mandates/"+vfl1.ID, map[string]any{"holder_name": name}), http.StatusOK)
		w := e.do(kasse, "POST", "/api/prenotices/list", map[string]any{"format": "csv", "lang": "de"})
		mustStatus(t, w, http.StatusOK)
		line := strings.Split(w.Body.String(), "\r\n")[1]
		field := strings.Split(strings.TrimPrefix(line, "VFL-1;"), ";")[0]
		if strings.HasPrefix(field, `"`) {
			field = strings.ReplaceAll(strings.Trim(field, `"`), `""`, `"`)
		}
		if field != "'"+name {
			t.Errorf("holder %q written as %q", name, field)
		}
	}
}

// TestPrenoticeListInvalid: 400 for a wrong day, format or language, 409
// without a creditor ID; nothing is written.
func TestPrenoticeListInvalid(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	for _, body := range []any{
		map[string]any{"format": "html"},
		map[string]any{"format": "pdf", "lang": "de"},
		map[string]any{"lang": "de"},
		map[string]any{"format": "csv", "lang": "fr"},
		map[string]any{"format": "csv", "lang": "de", "collection_date": "2027-03-02"},
		map[string]any{"format": "csv", "lang": "de", "collection_date": "2027-03-06"},
		map[string]any{"format": "csv", "lang": "de", "collection_date": ""},
		map[string]any{"format": "csv", "lang": "de", "collection_date": "morgen"},
		map[string]any{"format": "csv", "lang": "de", "x": 1},
	} {
		wantError(t, e.do(kasse, "POST", "/api/prenotices/list", body), http.StatusBadRequest, "invalid")
	}
	if e.count("prenotices") != 0 {
		t.Fatal("rows written")
	}
	none := newEnv(t)
	admin := none.signIn("sub-kasse", allRights...)
	wantError(t, none.do(admin, "POST", "/api/prenotices/list", map[string]any{"format": "html", "lang": "de"}), http.StatusConflict, "creditor_missing")
}

// TestPrenoticeListRecollect: a returned item is on the list only when
// its ID is in recollect_item_ids, with its amount in the line and the
// LIST row; a wrong ID writes nothing.
func TestPrenoticeListRecollect(t *testing.T) {
	e, kasse, _, c := bookedEnv(t)
	vfl1 := c.Items[0]
	mustStatus(t, e.do(kasse, "POST", returnTarget(vfl1.ID), map[string]any{"returned_on": "2027-03-08", "reason": "AM04"}), http.StatusCreated)
	day := e.collectionPreview(kasse, "").CollectionDate
	tooMany := make([]string, store.MaxRecollect+1)
	for i := range tooMany {
		tooMany[i] = "x" + strconv.Itoa(i)
	}
	listRows := func() int {
		var n int
		if err := e.db.QueryRow(`SELECT count(*) FROM prenotices WHERE source = 'LIST'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, tc := range []struct {
		name   string
		ids    any
		status int
		code   string
		line   string
	}{
		{"unknown", []string{"nope"}, http.StatusConflict, "recollect_invalid", ""},
		{"not returned", []string{c.Items[1].ID}, http.StatusConflict, "recollect_invalid", ""},
		{"twice", []string{vfl1.ID, vfl1.ID}, http.StatusBadRequest, "invalid", ""},
		{"too many", tooMany, http.StatusBadRequest, "invalid", ""},
		{"without", nil, http.StatusOK, "", ""},
		{"ticked", []string{vfl1.ID}, http.StatusOK, "", "VFL-1;Hildegard Kontoinhaberin;DE89 •••• 3000;240,00;" + day},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.exec(`DELETE FROM prenotices`)
			body := map[string]any{"collection_date": day, "format": "csv", "lang": "de"}
			if tc.ids != nil {
				body["recollect_item_ids"] = tc.ids
			}
			w := e.do(kasse, "POST", "/api/prenotices/list", body)
			if tc.code != "" {
				wantError(t, w, tc.status, tc.code)
				if n := listRows(); n != 0 {
					t.Fatalf("%d rows written", n)
				}
				return
			}
			mustStatus(t, w, tc.status)
			lines := strings.Split(strings.TrimPrefix(w.Body.String(), "\uFEFF"), "\r\n")
			if tc.line == "" {
				if len(lines) != 2 || listRows() != 0 {
					t.Fatalf("without recollect: %q", lines)
				}
				return
			}
			if len(lines) != 3 || !strings.HasPrefix(lines[1], tc.line) {
				t.Fatalf("lines %q, want %q", lines, tc.line)
			}
			var cents int64
			if err := e.db.QueryRow(`SELECT p.amount_cents FROM prenotices p JOIN mandates m ON m.id = p.mandate_id
				WHERE m.reference = 'VFL-1' AND p.source = 'LIST' AND p.due_on = ?`, day).Scan(&cents); err != nil || cents != vfl1.AmountCents || listRows() != 1 {
				t.Fatalf("LIST row %d %v", cents, err)
			}
		})
	}
}

// TestPreviewPrenoticeWarnings: the preview lists the mandates without a
// fitting pre-notification and the collection is created all the same,
// with the file it has without pre-notifications.
func TestPreviewPrenoticeWarnings(t *testing.T) {
	plain, kasse := collectionEnv(t, "")
	pv := plain.collectionPreview(kasse, "")
	if len(pv.PrenoticeWarnings) != 3 || pv.PrenoticeWarnings[0].MandateReference != "VFL-1" || pv.PrenoticeWarnings[0].Reason != store.PrenoticeMissing {
		t.Fatalf("warnings %+v", pv.PrenoticeWarnings)
	}
	want := plain.newCollection(kasse)

	noticed, kasse2 := collectionEnv(t, "")
	mandates := decodeBody[[]store.Mandate](t, noticed.do(kasse2, "GET", "/api/mandates", nil))
	noticed.exec(`INSERT INTO prenotices (id, mandate_id, created_at, amount_cents, due_on, source) VALUES
		('p1', ?, '2027-02-01T10:00:00.000Z', 24000, '2027-03-03', 'LIST'),
		('p2', ?, '2027-02-01T10:00:00.000Z', 1, '2027-03-03', 'LIST')`, mandates[0].ID, mandates[1].ID)
	pv = noticed.collectionPreview(kasse2, "")
	raw, _ := json.Marshal(pv.PrenoticeWarnings)
	if len(pv.PrenoticeWarnings) != 2 || pv.PrenoticeWarnings[0].Reason != store.PrenoticeAmount || pv.PrenoticeWarnings[1].Reason != store.PrenoticeMissing {
		t.Fatalf("warnings %s", raw)
	}
	got := noticed.newCollection(kasse2)
	if got.FileHash != want.FileHash || got.NbOfTxs != want.NbOfTxs || got.CtrlSumCents != want.CtrlSumCents {
		t.Fatalf("collection %+v, want %+v", got, want)
	}
	// Nothing to collect: an empty list, not null.
	if w := noticed.do(kasse2, "GET", "/api/collections/preview", nil); !strings.Contains(w.Body.String(), `"prenotice_warnings":[]`) {
		t.Fatalf("preview %s", w.Body.String())
	}
}

// TestAuditReportAPI: JSON and CSV without IBAN or names; since and lang
// checked.
func TestAuditReportAPI(t *testing.T) {
	e, kasse := collectionEnv(t, "")
	reader := e.signIn("sub-reader", RightRead)
	w := e.do(reader, "GET", "/api/audit-report", nil)
	mustStatus(t, w, http.StatusOK)
	r := decodeBody[store.AuditReport](t, w)
	if r.Since != nil || len(r.Entries) != 4 || r.Created != 4 || r.Entries[0].Action != store.AuditCreditorChanged || r.Entries[1].MandateReference == nil ||
		*r.Entries[1].MandateReference != "VFL-1" {
		t.Fatalf("report %s", w.Body.String())
	}
	e.newCollection(kasse)
	if r := decodeBody[store.AuditReport](t, e.do(reader, "GET", "/api/audit-report", nil)); r.Since == nil || len(r.Entries) != 0 {
		t.Fatalf("after the collection %+v", r)
	}
	if r := decodeBody[store.AuditReport](t, e.do(reader, "GET", "/api/audit-report?since=2027-03-01T00:00:00%2B01:00", nil)); len(r.Entries) != 4 {
		t.Fatalf("since %+v", r)
	}
	for _, lang := range []string{"de", "en"} {
		w := e.do(reader, "GET", "/api/audit-report/csv?since=2027-01-01T00:00:00Z&lang="+lang, nil)
		mustStatus(t, w, http.StatusOK)
		body := w.Body.String()
		name := map[string]string{"de": "kassenpruefung-2027-03-01.csv", "en": "audit-report-2027-03-01.csv"}[lang]
		if !strings.HasPrefix(body, "\uFEFF") || len(strings.Split(body, "\r\n")) != 6 || w.Header().Get("Content-Disposition") != "attachment; filename="+name {
			t.Fatalf("%s: %q %v", lang, body, w.Header())
		}
		if lang == "de" && !strings.Contains(body, ";sub-kasse;Mandat;") {
			t.Fatalf("de: %q", body)
		}
		for _, secret := range []string{ibanDE, ibanAT, "3000", "Hildegard", "Kontoinhaberin"} {
			if strings.Contains(body, secret) || strings.Contains(e.do(reader, "GET", "/api/audit-report?since=2027-01-01T00:00:00Z", nil).Body.String(), secret) {
				t.Errorf("%s: report holds %q", lang, secret)
			}
		}
	}
	for _, target := range []string{"/api/audit-report?since=gestern", "/api/audit-report?since=2027-01-01T00:00:00Z&since=2027-01-02T00:00:00Z",
		"/api/audit-report/csv", "/api/audit-report/csv?lang=fr", "/api/audit-report/csv?lang=de&since=x"} {
		wantError(t, e.do(reader, "GET", target, nil), http.StatusBadRequest, "invalid")
	}
}
