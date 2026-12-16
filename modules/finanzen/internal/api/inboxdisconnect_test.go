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

	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// disconnect posts disconnecting beitraege with open as sub-kasse.
func (k *korb) disconnect(open any) *httptest.ResponseRecorder {
	k.t.Helper()
	return k.do(k.kasse, "POST", "/api/inbox/sources/beitraege/disconnect", map[string]any{"open": open})
}

// source is beitraege in GET /api/inbox/sources, with the raw body.
func (k *korb) source() (sourceView, string) {
	k.t.Helper()
	w := k.do(k.kasse, "GET", "/api/inbox/sources", nil)
	mustStatus(k.t, w, http.StatusOK)
	v := decodeBody[inboxSourcesView](k.t, w)
	if len(v.Sources) != 1 {
		k.t.Fatalf("%s", w.Body.String())
	}
	return v.Sources[0], w.Body.String()
}

// TestInboxDisconnectAPI: disconnecting with the number of the question
// ignores the open rows and answers {ignored}; a disconnected source says
// disconnected_at, is fetched neither alone nor with every source, keeps
// its cutoff and lets no ignore be taken back; the reconciliation names it
// disconnected and never ok; connecting it again opens the rows anew and a
// fetch adds nothing twice (AK 3, 4, 5).
func TestInboxDisconnectAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-03", 200))
	src, body := k.source()
	if src.DisconnectedAt != nil || !strings.Contains(body, `"disconnected_at":null`) {
		t.Fatalf("%s", body)
	}
	rows := func() any {
		return k.query(`SELECT group_concat(state || coalesce('/' || reason, ''), ' ') FROM (SELECT * FROM ledger_inbox ORDER BY n)`)
	}

	w := k.disconnect(1)
	if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != `{"error":"source_changed","open":2}` {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/sources/beitraege/disconnect", map[string]any{}), http.StatusBadRequest, "invalid")
	wantError(t, k.disconnect(-1), http.StatusBadRequest, "invalid")
	wantError(t, k.disconnect("2"), http.StatusBadRequest, "invalid")
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/sources/beitraege/disconnect", map[string]any{"open": 2, "x": 1}), http.StatusBadRequest, "invalid")
	wantError(t, k.doOrigin(k.kasse, "https://evil.example", "POST", "/api/inbox/sources/beitraege/disconnect", map[string]any{"open": 2}), http.StatusForbidden, "forbidden")
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/sources/spenden/disconnect", map[string]any{"open": 0}), http.StatusNotFound, "not_found")
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/sources/Bad!/disconnect", map[string]any{"open": 0}), http.StatusNotFound, "not_found")
	if got := rows(); got != "NEW NEW" || k.audits(store.AuditInboxSource) != 1 {
		t.Fatalf("refusal changed: %v", got)
	}

	w = k.disconnect(2)
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"ignored":2}` {
		t.Fatal(got)
	}
	if got := rows(); got != "IGNORED/disconnected IGNORED/disconnected" {
		t.Fatal(got)
	}
	if n := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'DISCONNECTED' AND object_id = 'beitraege' AND sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("%v DISCONNECTED", n)
	}
	if src, _ = k.source(); src.DisconnectedAt == nil {
		t.Fatal("no disconnected_at")
	}
	wantError(t, k.disconnect(0), http.StatusConflict, "source_disconnected")

	calls := k.core.LedgerCalls("beitraege")
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/fetch", map[string]any{"module": "beitraege"}), http.StatusConflict, "source_disconnected")
	w = k.do(k.kasse, "POST", "/api/inbox/fetch", map[string]any{})
	mustStatus(t, w, http.StatusOK)
	if strings.TrimSpace(w.Body.String()) != `{"results":[]}` || k.core.LedgerCalls("beitraege") != calls {
		t.Fatalf("fetched a disconnected source: %s", w.Body.String())
	}
	wantError(t, k.cutoff("2026-01-01", true), http.StatusConflict, "source_disconnected")
	n := k.n(1, 1)
	w = k.decide(n, "reopen", nil)
	if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != `{"error":"not_ignored","why":"disconnected"}` {
		t.Fatalf("reopen: %d %s", w.Code, w.Body.String())
	}
	if p := k.proposal(n); p.Reopen != nil || p.Reason == nil || *p.Reason != store.ReasonDisconnected {
		t.Fatalf("proposal %+v", p)
	}

	auditor := k.signIn("sub-pruefer", RightRead, RightAudit)
	rec := decodeBody[inbox.Reconciliation](t, k.do(auditor, "GET", reconcilePath, nil))
	if rec.Verdict == inbox.VerdictOK || rec.Verdict != inbox.VerdictIncomplete || len(rec.Sources) != 1 || rec.Sources[0].State != inbox.StateDisconnected ||
		rec.Sources[0].DisconnectedAt == nil {
		t.Fatalf("%+v", rec)
	}
	if k.core.LedgerIDsCalls("beitraege") != 0 {
		t.Error("the reconciliation asked for the disconnected source")
	}

	// Connecting again: the same route, a new cutoff, the rows open anew.
	w = k.do(k.kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-03-03"})
	mustStatus(t, w, http.StatusCreated)
	if got := decodeBody[store.LedgerSource](t, w); got.DisconnectedAt != nil || got.CutoffOn != "2026-03-03" || got.Cursor != 0 {
		t.Fatalf("%s", w.Body.String())
	}
	if got := rows(); got != "IGNORED/before_cutoff NEW" {
		t.Fatal(got)
	}
	k.deliver()
	if got := rows(); got != "IGNORED/before_cutoff NEW" {
		t.Fatalf("after fetching again: %v", got)
	}
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-03-03"}), http.StatusConflict, "already_connected")
	if n := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'CONNECTED'`); n != int64(2) {
		t.Fatalf("%v CONNECTED", n)
	}

	// Booked: disconnecting no longer works, a reversal does not free it.
	k.bookRow(k.n(2, 1))
	wantError(t, k.disconnect(0), http.StatusConflict, "source_booked")

	for _, secret := range []string{korbText, korbID(1), "sub-kasse"} {
		if strings.Contains(k.logs.String(), secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestInboxDisconnectRights: only lesen and buchen together disconnect;
// lesen alone, buchen alone and a sub cash box are refused without a side
// effect (AK 5).
func TestInboxDisconnectRights(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100))
	for _, rights := range [][]string{{RightRead}, {RightBook}, {RightSubCash, RightBook}, {RightSubCash}} {
		c := k.signIn("sub-"+strings.Join(rights, "-"), rights...)
		wantError(t, k.do(c, "POST", "/api/inbox/sources/beitraege/disconnect", map[string]any{"open": 1}), http.StatusForbidden, "forbidden")
	}
	if got := k.query(`SELECT coalesce(disconnected_at, '-') FROM ledger_sources`); got != "-" {
		t.Fatalf("disconnected: %v", got)
	}
	both := k.signIn("sub-both", RightRead, RightBook)
	mustStatus(t, k.do(both, "POST", "/api/inbox/sources/beitraege/disconnect", map[string]any{"open": 1}), http.StatusOK)
}

// TestInboxDisconnectFail: the codes of disconnecting in inboxFail and of
// the refused take-back (AK 5).
func TestInboxDisconnectFail(t *testing.T) {
	k := newKorb(t)
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{store.ErrSourceDisconnected, 409, `{"error":"source_disconnected"}`},
		{fmt.Errorf("tx: %w", store.ErrSourceDisconnected), 409, `{"error":"source_disconnected"}`},
		{&store.SourceChangedError{Open: 0}, 409, `{"error":"source_changed","open":0}`},
		{fmt.Errorf("tx: %w", &store.SourceChangedError{Open: 7}), 409, `{"error":"source_changed","open":7}`},
		{store.ErrSourceBooked, 409, `{"error":"source_booked"}`},
		{store.ErrRestoreUnconfirmed, 409, `{"error":"restore_unconfirmed"}`},
		{store.ErrNotFound, 404, `{"error":"not_found"}`},
		{errors.New("other"), 500, `{"error":"internal"}`},
	} {
		w := httptest.NewRecorder()
		k.srv.inboxFail(w, httptest.NewRequest("POST", "/api/inbox/sources/beitraege/disconnect", nil), tc.err)
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Errorf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	k.srv.reopenFail(w, httptest.NewRequest("POST", "/api/inbox/1/reopen", nil), &store.ReopenError{Err: store.ErrNotIgnored, Why: store.ReopenDisconnected})
	if strings.TrimSpace(w.Body.String()) != `{"error":"not_ignored","why":"disconnected"}` {
		t.Errorf("%s", w.Body.String())
	}
}

// TestInboxDisconnectRestore: while a restore waits for its confirmation
// disconnecting is refused and changes nothing (AK 2).
func TestInboxDisconnectRestore(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	k := newKorbOn(t, newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker}))
	k.deliver(item(1, 1, "2026-03-02", 100))
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, k.disconnect(1), http.StatusConflict, "restore_unconfirmed")
	if got := k.query(`SELECT coalesce(disconnected_at, '-') || (SELECT group_concat(state) FROM ledger_inbox) FROM ledger_sources`); got != "-NEW" {
		t.Fatalf("changed: %v", got)
	}
}

// TestInboxDisconnectSubject: /vos/export names the source an account
// disconnected, /vos/erase clears the account, and /vos/records and the
// docs say how long it is kept (AK 6).
func TestInboxDisconnectSubject(t *testing.T) {
	k := newKorb(t)
	mustStatus(t, k.disconnect(0), http.StatusOK)
	body := k.vosCall("GET", "/vos/export?subject=sub-kasse").Body.String()
	if !strings.Contains(body, `"ledger_sources_disconnected":[{"module":"beitraege","disconnected_at":"`) {
		t.Fatalf("export: %s", body)
	}
	mustStatus(t, k.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if got := k.query(`SELECT coalesce(disconnected_by_sub, '-') || (disconnected_at IS NOT NULL) FROM ledger_sources`); got != "-1" {
		t.Fatalf("after erase: %v", got)
	}
	if body := k.vosCall("GET", "/vos/export?subject=sub-kasse").Body.String(); !strings.Contains(body, `"ledger_sources_disconnected":[]`) {
		t.Fatalf("export after erase: %s", body)
	}

	w := k.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{`"id":"ledger_sources_disconnected_by"`, "beim Wiederanschließen wird das Feld geleert", "connecting it again clears the field"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "finanzen.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"beim Wiederanschließen wird `disconnected_by_sub` geleert", "`INBOX_SOURCE`/`DISCONNECTED`"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("docs/datenschutz/finanzen.md lacks %q", want)
		}
	}
}
