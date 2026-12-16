package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// cutoff posts a change of the cutoff of beitraege.
func (k *korb) cutoff(day string, preview bool) *httptest.ResponseRecorder {
	k.t.Helper()
	return k.do(k.kasse, "POST", "/api/inbox/sources/beitraege/cutoff", map[string]any{"cutoff_on": day, "preview": preview})
}

// sourceFixed is cutoff_fixed of beitraege in GET /api/inbox/sources.
func (k *korb) sourceFixed() bool {
	k.t.Helper()
	w := k.do(k.kasse, "GET", "/api/inbox/sources", nil)
	mustStatus(k.t, w, http.StatusOK)
	v := decodeBody[inboxSourcesView](k.t, w)
	if len(v.Sources) != 1 || !strings.Contains(w.Body.String(), `"cutoff_fixed":`) {
		k.t.Fatalf("%s", w.Body.String())
	}
	return v.Sources[0].CutoffFixed
}

// TestInboxCutoffAPI: preview gives the counts and changes nothing, the
// change gives the same and writes INBOX_SOURCE/CUTOFF; once a row is
// booked – even with its entry reversed – the cutoff is fixed and
// GET /api/inbox/sources says so (AK 1, 2, 4).
func TestInboxCutoffAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2025-03-02", 100), item(2, 1, "2026-03-02", 200), item(3, 1, "2026-04-02", 300))
	if k.sourceFixed() {
		t.Fatal("fixed before a booking")
	}
	rows := func() any {
		return k.query(`SELECT group_concat(state || coalesce('/' || reason, ''), ' ') FROM (SELECT * FROM ledger_inbox ORDER BY n)`)
	}
	w := k.cutoff("2026-01-01", true)
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"cutoff_on":"2026-01-01","ignored":1,"reopened":0,"superseded":0}` {
		t.Fatal(got)
	}
	if got := rows(); got != "NEW NEW NEW" || k.audits(store.AuditInboxSource) != 1 {
		t.Fatalf("preview changed: %v", got)
	}
	w = k.cutoff("2026-01-01", false)
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"cutoff_on":"2026-01-01","ignored":1,"reopened":0,"superseded":0}` {
		t.Fatal(got)
	}
	if got := rows(); got != "IGNORED/before_cutoff NEW NEW" {
		t.Fatal(got)
	}
	if n := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'CUTOFF' AND object_id = 'beitraege' AND sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("%v CUTOFF", n)
	}
	mustStatus(t, k.cutoff("2025-01-01", false), http.StatusOK)
	if got := rows(); got != "NEW NEW NEW" {
		t.Fatal(got)
	}

	e := k.bookRow(k.n(3, 1))
	if !k.sourceFixed() {
		t.Fatal("not fixed after a booking")
	}
	wantError(t, k.cutoff("2026-01-01", true), http.StatusConflict, "source_booked")
	w = k.do(k.kasse, "POST", "/api/entries/"+e.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Falsch gebucht"})
	mustStatus(t, w, http.StatusCreated)
	if !k.sourceFixed() {
		t.Fatal("not fixed after the reversal")
	}
	wantError(t, k.cutoff("2026-01-01", false), http.StatusConflict, "source_booked")
	if got := k.query(`SELECT cutoff_on FROM ledger_sources`); got != "2025-01-01" {
		t.Fatalf("cutoff %v", got)
	}
	for _, secret := range []string{korbText, "2026-01-01", "Falsch gebucht"} {
		if strings.Contains(k.logs.String(), secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestInboxCutoffRefusals: every refusal answers its code without a side
// effect; the table holds the codes of inboxFail for the cutoff (AK 4).
func TestInboxCutoffRefusals(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	k := newKorbOn(t, newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker}))
	k.deliver(item(1, 1, "2026-03-02", 100))
	before := func() any {
		return k.query(`SELECT (SELECT cutoff_on || cursor FROM ledger_sources) || (SELECT group_concat(state) FROM ledger_inbox) || (SELECT count(*) FROM audit_log)`)
	}
	start := before()
	for _, tc := range []struct {
		target string
		body   any
		status int
		code   string
	}{
		{"/api/inbox/sources/spenden/cutoff", map[string]any{"cutoff_on": "2026-01-01"}, 404, "not_found"},
		{"/api/inbox/sources/Bad!/cutoff", map[string]any{"cutoff_on": "2026-01-01"}, 404, "not_found"},
		{"/api/inbox/sources/beitraege/cutoff", map[string]any{"cutoff_on": ""}, 400, "invalid_cutoff"},
		{"/api/inbox/sources/beitraege/cutoff", map[string]any{"cutoff_on": "2026-02-30"}, 400, "invalid_cutoff"},
		{"/api/inbox/sources/beitraege/cutoff", map[string]any{"cutoff_on": "2024-12-31"}, 400, "invalid_cutoff"},
		{"/api/inbox/sources/beitraege/cutoff", map[string]any{"cutoff_on": "2027-01-01", "preview": true}, 400, "invalid_cutoff"},
		{"/api/inbox/sources/beitraege/cutoff", map[string]any{"cutoff_on": "2026-01-01", "x": 1}, 400, "invalid"},
	} {
		wantError(t, k.do(k.kasse, "POST", tc.target, tc.body), tc.status, tc.code)
	}
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, k.cutoff("2026-01-01", true), http.StatusConflict, "restore_unconfirmed")
	wantError(t, k.decide(k.n(1, 1), "reopen", nil), http.StatusConflict, "restore_unconfirmed")
	wantError(t, k.decide(k.n(1, 1), "unlink", nil), http.StatusConflict, "restore_unconfirmed")
	if got := before(); got != start {
		t.Fatalf("changed: %v, was %v", got, start)
	}

	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{store.ErrNotFound, 404, `{"error":"not_found"}`},
		{store.ErrInvalidCutoff, 400, `{"error":"invalid_cutoff"}`},
		{store.ErrNoOpenYear, 409, `{"error":"no_open_year"}`},
		{store.ErrSourceBooked, 409, `{"error":"source_booked"}`},
		{fmt.Errorf("tx: %w", store.ErrSourceBooked), 409, `{"error":"source_booked"}`},
		{store.ErrRestoreUnconfirmed, 409, `{"error":"restore_unconfirmed"}`},
		{errors.New("other"), 500, `{"error":"internal"}`},
	} {
		w := httptest.NewRecorder()
		k.srv.inboxFail(w, httptest.NewRequest("POST", "/api/inbox/sources/beitraege/cutoff", nil), tc.err)
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Errorf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{&store.ReopenError{Err: store.ErrNotIgnored}, 409, `{"error":"not_ignored"}`},
		{&store.ReopenError{Err: store.ErrNotIgnored, Why: store.ReopenBeforeCutoff}, 409, `{"error":"not_ignored","why":"before_cutoff"}`},
		{&store.ReopenError{Err: store.ErrNotReopenable, Why: store.ReopenNewerRev}, 409, `{"error":"not_reopenable","why":"newer_rev"}`},
		{&store.ReopenError{Err: store.ErrNotReopenable, Why: store.ReopenReversed}, 409, `{"error":"not_reopenable","why":"reversed"}`},
		{&store.ReopenError{Err: store.ErrNotReopenable, Why: store.ReopenBeforeCutoff}, 409, `{"error":"not_reopenable","why":"before_cutoff"}`},
		{store.ErrNotFound, 404, `{"error":"not_found"}`},
		{store.ErrRestoreUnconfirmed, 409, `{"error":"restore_unconfirmed"}`},
		{errors.New("other"), 500, `{"error":"internal"}`},
	} {
		w := httptest.NewRecorder()
		k.srv.reopenFail(w, httptest.NewRequest("POST", "/api/inbox/1/reopen", nil), tc.err)
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Errorf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}

// TestInboxReopenAPI: GET /api/inbox/{n} says whether an ignore can be
// taken back; taking it back makes the row open again without the
// account that ignored it (also in /vos/export), writes
// INBOX_DECIDED/REOPENED and lets it be booked; refusals answer their code
// with why; two at once give one 200 and one not_ignored (AK 6, 7, 8).
func TestInboxReopenAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2024-03-02", 200), item(3, 1, "2026-03-02", 300))
	n := k.n(1, 1)
	if p := k.proposal(n); p.Reopen != nil {
		t.Fatalf("open row: %v", *p.Reopen)
	}
	wantError(t, k.decide(n, "reopen", nil), http.StatusConflict, "not_ignored")
	p := k.proposal(n)
	mustStatus(t, k.decide(n, "ignore", map[string]any{"payload_sha256": p.PayloadSHA256, "reason": "not_ours"}), http.StatusOK)
	if p := k.proposal(n); p.Reopen == nil || *p.Reopen != "ok" || !strings.Contains(k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d", n), nil).Body.String(), `"reopen":"ok"`) {
		t.Fatalf("%v", p.Reopen)
	}
	if body := k.vosCall("GET", "/vos/export?subject=sub-kasse").Body.String(); !strings.Contains(body, korbID(1)+`/1","state":"IGNORED"`) {
		t.Fatalf("%s", body)
	}

	// Two at once: one takes it back, the other finds it open.
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- k.decide(n, "reopen", nil).Code }()
	}
	got := []int{<-codes, <-codes}
	if got[0]+got[1] != http.StatusOK+http.StatusConflict {
		t.Fatalf("%v", got)
	}
	it := k.proposal(n)
	if it.State != "NEW" || it.Reason != nil || it.DecidedAt != nil || it.RetainUntil != "2036-12-31" || it.Reopen != nil {
		t.Fatalf("%+v", it.InboxItem)
	}
	if got := k.query(`SELECT count(*) FROM ledger_inbox WHERE decided_by_sub IS NOT NULL`); got != int64(0) {
		t.Fatalf("%v subs", got)
	}
	if body := k.vosCall("GET", "/vos/export?subject=sub-kasse").Body.String(); strings.Contains(body, korbID(1)+`/1","state"`) {
		t.Fatalf("export still names the decision: %s", body)
	}
	if n := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'REOPENED' AND object_id = ?`, "beitraege/"+korbID(1)+"/1"); n != int64(1) {
		t.Fatalf("%v REOPENED", n)
	}
	k.bookRow(n)

	// Before the cutoff: not_ignored with why, and reopen null.
	old := k.n(2, 1)
	if p := k.proposal(old); p.Reopen != nil || !strings.Contains(k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d", old), nil).Body.String(), `"reopen":null`) {
		t.Fatal("reopen before the cutoff")
	}
	w := k.decide(old, "reopen", nil)
	wantError(t, w, http.StatusConflict, "not_ignored")
	if !strings.Contains(w.Body.String(), `"why":"before_cutoff"`) {
		t.Fatal(w.Body.String())
	}

	// A higher revision since: not_reopenable with why.
	n3 := k.n(3, 1)
	p3 := k.proposal(n3)
	mustStatus(t, k.decide(n3, "ignore", map[string]any{"payload_sha256": p3.PayloadSHA256, "reason": "source_error"}), http.StatusOK)
	k.deliver(item(3, 2, "2024-06-02", 300))
	if p := k.proposal(n3); p.Reopen == nil || *p.Reopen != "newer_rev" {
		t.Fatalf("%v", p.Reopen)
	}
	w = k.decide(n3, "reopen", nil)
	wantError(t, w, http.StatusConflict, "not_reopenable")
	if !strings.Contains(w.Body.String(), `"why":"newer_rev"`) {
		t.Fatal(w.Body.String())
	}
	wantError(t, k.decide(999, "reopen", nil), http.StatusNotFound, "not_found")
	for _, secret := range []string{korbText, "not_ours", "source_error"} {
		if strings.Contains(k.logs.String(), secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestReopenRecordsDocumented: /vos/records and docs/datenschutz/finanzen.md
// both say that taking back an ignore clears decided_by_sub (AK 8).
func TestReopenRecordsDocumented(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{"beim Zurücknehmen eines Ignorierens und beim Lösen einer Verknüpfung wird das Feld sofort geleert", "taking back an ignore or a link clears the field at once",
		"wer ihren Stichtag später geändert hat, steht nur im Prüfprotokoll"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "finanzen.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"beim Zurücknehmen eines Ignorierens (F8-ii-b) wird `decided_by_sub` sofort geleert", "`INBOX_DECIDED`/`REOPENED`", "`INBOX_SOURCE`/`CUTOFF`"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("docs/datenschutz/finanzen.md lacks %q", want)
		}
	}
}
