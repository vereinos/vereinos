package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

const inboxEpoch = "epoch-aaaaaaaaaaaaaaaa"

func ledgerSource(module string, reachable bool) fakecore.LedgerSource {
	return fakecore.LedgerSource{Module: module, Name: map[string]string{"de": "Quelle " + module, "en": "Source " + module}, Reachable: reachable,
		Kinds: []fakecore.LedgerKind{{Kind: "fees.collection", Name: map[string]string{"de": "Einzug", "en": "Collection"}, Personal: false}}}
}

// feed is n entries with seq 1…n on day, the last with text.
func feed(n int, day, text string) []fakecore.LedgerEntry {
	out := make([]fakecore.LedgerEntry, n)
	for i := range out {
		out[i] = fakecore.LedgerEntry{Seq: int64(i + 1), ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1), Rev: 1, Kind: "fees.collection",
			Date: day, Direction: "IN", AmountCents: 100, AccountHint: "BANK", Text: "Beitragseinzug", Count: 1,
			BankRef: map[string]string{"line_key": "k1"}}
	}
	if n > 0 {
		out[n-1].Text = text
	}
	return out
}

type inboxSources struct {
	Sources []struct {
		Module    string         `json:"module"`
		CutoffOn  string         `json:"cutoff_on"`
		Cursor    int64          `json:"cursor"`
		Counts    map[string]int `json:"counts"`
		Conflicts int            `json:"conflicts"`
		Reachable *bool          `json:"reachable"`
		Name      *struct {
			De string `json:"de"`
		} `json:"name"`
	} `json:"sources"`
	Available []struct {
		Module    string `json:"module"`
		Reachable bool   `json:"reachable"`
	} `json:"available"`
	CutoffDefault *string `json:"cutoff_default"`
}

// TestInboxSourcesAPI: connected and connectable sources with the
// default cutoff; a hanging core costs at most 3 s and leaves reachable
// null (AK 2).
func TestInboxSourcesAPI(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse := e.signIn("sub-kasse", allRights...)
	e.core.SetLedgerSources(ledgerSource("beitraege", true), ledgerSource("spenden", false))
	w := e.do(kasse, "GET", "/api/inbox/sources", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[inboxSources](t, w); got.CutoffDefault != nil || len(got.Sources) != 0 || len(got.Available) != 2 {
		t.Fatalf("%s", w.Body.String())
	}
	e.openYears(kasse, 2025, 2026)
	mustStatus(t, e.do(kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-02-01"}), http.StatusCreated)
	w = e.do(kasse, "GET", "/api/inbox/sources", nil)
	got := decodeBody[inboxSources](t, w)
	if *got.CutoffDefault != "2025-01-01" || len(got.Sources) != 1 || got.Sources[0].Module != "beitraege" || got.Sources[0].CutoffOn != "2026-02-01" ||
		got.Sources[0].Reachable == nil || !*got.Sources[0].Reachable || got.Sources[0].Name.De != "Quelle beitraege" ||
		len(got.Available) != 1 || got.Available[0].Module != "spenden" || got.Available[0].Reachable {
		t.Fatalf("%s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "sub-kasse") || strings.Contains(w.Body.String(), "epoch") {
		t.Fatalf("sub or epoch in %s", w.Body.String())
	}
	release := e.core.HoldLedgerSources()
	defer release()
	start := time.Now()
	w = e.do(kasse, "GET", "/api/inbox/sources", nil)
	if took := time.Since(start); took > 3500*time.Millisecond {
		t.Fatalf("took %v", took)
	}
	mustStatus(t, w, http.StatusOK)
	got = decodeBody[inboxSources](t, w)
	if len(got.Sources) != 1 || got.Sources[0].Reachable != nil || got.Sources[0].Name != nil || len(got.Available) != 0 {
		t.Fatalf("%s", w.Body.String())
	}
}

// TestInboxConnectAPI: the cutoff is required and bounded, the source
// must be listed by the core, once; reading and sub cash boxes get 403
// (AK 3).
func TestInboxConnectAPI(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse := e.signIn("sub-kasse", allRights...)
	reader := e.signIn("sub-reader", RightRead)
	// A sub cash box without finanzen.lesen; buchen alone opens nothing.
	partial := e.signIn("sub-partial", RightSubCash, RightBook)
	e.core.SetLedgerSources(ledgerSource("beitraege", true))
	body := func(module, cutoff string) map[string]any {
		return map[string]any{"module": module, "cutoff_on": cutoff}
	}
	wantError(t, e.do(kasse, "POST", "/api/inbox/sources", body("beitraege", "2026-01-01")), http.StatusConflict, "no_open_year")
	e.openYears(kasse, 2026, 2026)
	for _, tc := range []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"no cutoff", map[string]any{"module": "beitraege"}, 400, "invalid_cutoff"},
		{"cutoff before the open year", body("beitraege", "2025-12-31"), 400, "invalid_cutoff"},
		{"cutoff after the last year", body("beitraege", "2027-01-01"), 400, "invalid_cutoff"},
		{"cutoff not a day", body("beitraege", "01.02.2026"), 400, "invalid_cutoff"},
		{"bad module", body("../x", "2026-01-01"), 400, "invalid"},
		{"unknown field", map[string]any{"module": "beitraege", "cutoff_on": "2026-01-01", "x": 1}, 400, "invalid"},
		{"not listed", body("spenden", "2026-01-01"), 404, "unknown_source"},
	} {
		if w := e.do(kasse, "POST", "/api/inbox/sources", tc.body); w.Code != tc.status || !strings.Contains(w.Body.String(), `"`+tc.code+`"`) {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	wantError(t, e.do(reader, "POST", "/api/inbox/sources", body("beitraege", "2026-01-01")), http.StatusForbidden, "forbidden")
	wantError(t, e.do(partial, "POST", "/api/inbox/sources", body("beitraege", "2026-01-01")), http.StatusForbidden, "forbidden")
	wantError(t, e.do(partial, "GET", "/api/inbox/sources", nil), http.StatusForbidden, "forbidden")
	wantError(t, e.do(partial, "GET", "/api/inbox", nil), http.StatusForbidden, "forbidden")
	wantError(t, e.do(partial, "POST", "/api/inbox/fetch", map[string]any{}), http.StatusForbidden, "forbidden")
	wantError(t, e.do(reader, "POST", "/api/inbox/fetch", map[string]any{}), http.StatusForbidden, "forbidden")
	w := e.do(kasse, "POST", "/api/inbox/sources", body("beitraege", "2026-02-01"))
	mustStatus(t, w, http.StatusCreated)
	wantError(t, e.do(kasse, "POST", "/api/inbox/sources", body("beitraege", "2026-02-01")), http.StatusConflict, "already_connected")
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'CONNECTED' AND object_id = 'beitraege' AND sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("%v CONNECTED", n)
	}
	if n := e.core.LedgerCalls("beitraege"); n != 0 {
		t.Fatalf("connecting fetched %d pages", n)
	}
	e.core.SetLedgerSourcesStatus(http.StatusServiceUnavailable)
	wantError(t, e.do(kasse, "POST", "/api/inbox/sources", body("spenden", "2026-02-01")), http.StatusServiceUnavailable, "core_unavailable")
}

// TestInboxFetchAPI: "Jetzt abholen" answers per source, lists the rows
// as text; an unknown source is 404, a restore lock 409 (AK 4, 9).
func TestInboxFetchAPI(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	kasse := e.signIn("sub-kasse", allRights...)
	reader := e.signIn("sub-reader", RightRead)
	e.openYears(kasse, 2026, 2026)
	e.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, e.do(kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-02-01"}), http.StatusCreated)
	evil := `<script>alert("x")</script>`
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: inboxEpoch, Entries: feed(3, "2026-03-02", evil)})
	wantError(t, e.do(kasse, "POST", "/api/inbox/fetch", map[string]any{"module": "spenden"}), http.StatusNotFound, "not_found")
	wantError(t, e.do(kasse, "POST", "/api/inbox/fetch", map[string]any{"module": 1}), http.StatusBadRequest, "invalid")
	w := e.do(kasse, "POST", "/api/inbox/fetch", "")
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"results":[{"module":"beitraege","stored":3,"ignored":0,"superseded":0,"conflicts":0,"more":false}]}` {
		t.Fatalf("%s", got)
	}
	w = e.do(reader, "GET", "/api/inbox?source=beitraege&state=NEW&year=2026&conflict=false&limit=2", nil)
	mustStatus(t, w, http.StatusOK)
	var list struct {
		Entries []map[string]any `json:"entries"`
		More    bool             `json:"more"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Entries) != 2 || !list.More {
		t.Fatalf("%s", w.Body.String())
	}
	for _, k := range []string{"n", "source", "id", "rev", "kind", "date", "direction", "amount_cents", "account_hint", "area_hint", "category_hint",
		"text", "count", "bank_ref", "reverses", "doc_ref", "payload_sha256", "state", "reason", "entry_id", "decided_at", "conflict_sha256",
		"conflict_payload", "conflict_at", "fetched_at", "retain_until"} {
		if _, ok := list.Entries[0][k]; !ok {
			t.Errorf("no %s", k)
		}
	}
	if _, ok := list.Entries[0]["decided_by_sub"]; ok {
		t.Error("decided_by_sub in the answer")
	}
	w = e.do(reader, "GET", fmt.Sprintf("/api/inbox?after=%v", list.Entries[1]["n"]), nil)
	if strings.Contains(w.Body.String(), "<script>") || !strings.Contains(w.Body.String(), "\\u003cscript\\u003e") ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%s %v", w.Body.String(), w.Header())
	}
	if strings.Contains(e.logs.String(), "alert") || strings.Contains(e.logs.String(), "k1") {
		t.Fatal("feed content in the log")
	}
	for _, q := range []string{"state=OPEN", "year=26", "conflict=yes", "limit=201", "limit=0", "after=-1", "source=a&source=b", "foo=1"} {
		wantError(t, e.do(reader, "GET", "/api/inbox?"+q, nil), http.StatusBadRequest, "invalid")
	}

	// Restore: fetching waits, the confirmation sets the cursors to 0.
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.do(kasse, "POST", "/api/inbox/fetch", map[string]any{}), http.StatusConflict, "restore_unconfirmed")
	wantError(t, e.do(kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-02-01"}), http.StatusConflict, "restore_unconfirmed")
	mustStatus(t, e.do(kasse, "POST", "/api/restore/ack", map[string]any{"restored_at": "2026-11-24T03:00:00Z", "confirm": true, "next_numbers": []any{}}), http.StatusOK)
	if c := e.query(`SELECT cursor FROM ledger_sources WHERE module = 'beitraege'`); c != int64(0) {
		t.Fatalf("cursor %v", c)
	}
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'RESET' AND sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("%v RESET", n)
	}
	w = e.do(kasse, "POST", "/api/inbox/fetch", map[string]any{"module": "beitraege"})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"stored":0`) || e.query(`SELECT count(*) FROM ledger_inbox`) != int64(3) {
		t.Fatalf("%s", w.Body.String())
	}
}

// TestInboxSubject: /vos/export names the sources an account connected,
// /vos/erase clears connected_by_sub (AK 12).
func TestInboxSubject(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse := e.signIn("sub-kasse", allRights...)
	e.openYears(kasse, 2026, 2026)
	e.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, e.do(kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-02-01"}), http.StatusCreated)
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"ledger_sources":[{"module":"beitraege","cutoff_on":"2026-02-01","connected_at":`) {
		t.Fatalf("%s", w.Body.String())
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if n := e.query(`SELECT count(*) FROM ledger_sources WHERE connected_by_sub IS NOT NULL`); n != int64(0) {
		t.Fatalf("%v", n)
	}
	w = e.vosCall("GET", "/vos/export?subject=sub-kasse")
	if !strings.Contains(w.Body.String(), `"ledger_sources":[]`) {
		t.Fatalf("%s", w.Body.String())
	}
}
