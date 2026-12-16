package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

const (
	recordPath   = "/api/years/2025/audit/reconciliation/record"
	recordedPath = "/api/years/2025/audit/reconciliation/recorded"
)

// reconcile is GET of the reconciliation of 2025 as cookie.
func (b closingBooks) reconcile(cookie *http.Cookie) inbox.Reconciliation {
	b.t.Helper()
	w := b.do(cookie, "GET", "/api/years/2025/audit/reconciliation", nil)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[inbox.Reconciliation](b.t, w)
}

// TestRecordReconciliationRights: both routes need finanzen.lesen and
// finanzen.pruefen together, never a sub cash box (AK 2).
func TestRecordReconciliationRights(t *testing.T) {
	b := newAuditBooks(t)
	n := 0
	for _, rt := range b.srv.routes() {
		if !strings.HasPrefix(rt.pattern, "POST /api/years/{year}/audit/reconciliation/record") &&
			!strings.HasPrefix(rt.pattern, "GET /api/years/{year}/audit/reconciliation/recorded") {
			continue
		}
		n++
		if !slices.Equal(rt.allRights, []string{RightRead, RightAudit}) || rt.partial != partialDeny || rt.right != "" || len(rt.anyRight) > 0 {
			t.Errorf("%+v", rt)
		}
	}
	if n != 2 {
		t.Fatalf("%d routes", n)
	}
	body := map[string]any{"checked_at": "2026-01-02T10:00:00Z"}
	wantError(t, b.do(nil, "POST", recordPath, body), http.StatusUnauthorized, "unauthorized")
	for _, rights := range [][]string{{RightAudit}, {RightRead}, {RightSubCash}, {RightSubCash, RightAudit}, {RightRead, RightBook, RightClose, RightSetup, RightConfirm}} {
		c := b.signIn("sub-"+strings.Join(rights, "-"), rights...)
		wantError(t, b.do(c, "POST", recordPath, body), http.StatusForbidden, "forbidden")
		wantError(t, b.do(c, "GET", recordedPath, nil), http.StatusForbidden, "forbidden")
	}
}

// TestRecordReconciliationFlow: only the reconciliation held for the
// account and the year with exactly its checked_at is recorded, within 15
// minutes; afterwards /recorded has it and the audit log RECORDED; the
// draft freezes it and its report shows it to a session with finanzen.lesen
// only (AK 2, 4, 5).
func TestRecordReconciliationFlow(t *testing.T) {
	b := newAuditBooks(t)
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	b.srv.held.now = func() time.Time { return now }
	pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
	pruefer2 := b.signIn("sub-pruefer-2", RightRead, RightAudit)
	if w := b.do(pruefer, "GET", recordedPath, nil); w.Body.String() != `{"recorded":null}`+"\n" && w.Body.String() != `{"recorded":null}` {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(pruefer, "GET", "/api/years/2030/audit/reconciliation/recorded", nil), http.StatusNotFound, "year_not_found")

	wantError(t, b.do(pruefer, "POST", recordPath, map[string]any{"checked_at": "2026-01-02T10:00:00Z"}), http.StatusConflict, "reconciliation_expired")
	rec := b.reconcile(pruefer)
	body := map[string]any{"checked_at": rec.CheckedAt}
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		path   string
		body   any
		status int
		code   string
	}{
		{"other time", pruefer, recordPath, map[string]any{"checked_at": "2020-01-01T00:00:00Z"}, 409, "reconciliation_expired"},
		{"other year", pruefer, "/api/years/2026/audit/reconciliation/record", body, 409, "reconciliation_expired"},
		{"other account", pruefer2, recordPath, body, 409, "reconciliation_expired"},
		{"without checked_at", pruefer, recordPath, map[string]any{}, 400, "invalid"},
		{"numbers in the body", pruefer, recordPath, map[string]any{"checked_at": rec.CheckedAt, "verdict": "ok"}, 400, "invalid"},
	} {
		w := b.do(tc.cookie, "POST", tc.path, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
	}
	// After 15 minutes it is gone.
	now = now.Add(HeldReconciliationTTL + time.Second)
	wantError(t, b.do(pruefer, "POST", recordPath, body), http.StatusConflict, "reconciliation_expired")

	// The bookkeeper of the year gets the refusal of the store.
	b.reconcile(b.kasse)
	wantError(t, b.do(b.kasse, "POST", recordPath, map[string]any{"checked_at": b.reconcile(b.kasse).CheckedAt}), http.StatusConflict, "auditor_is_bookkeeper")

	rec = b.reconcile(pruefer)
	w := b.do(pruefer, "POST", recordPath, map[string]any{"checked_at": rec.CheckedAt})
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[recordedView](t, w)
	if got.Recorded == nil || got.Recorded.Verdict != store.VerdictNoSources || got.Recorded.CheckedAt != rec.CheckedAt || got.Recorded.Year != 2025 {
		t.Fatalf("%s", w.Body.String())
	}
	if again := b.do(pruefer, "GET", recordedPath, nil); again.Body.String() != w.Body.String() {
		t.Errorf("recorded %s, read %s", w.Body.String(), again.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'AUDIT_RECONCILIATION' AND detail = 'RECORDED' AND object_id = '2025' AND sub = 'sub-pruefer'`); n != int64(1) {
		t.Fatalf("audit log %v", n)
	}
	logs := b.logs.String()
	if !strings.Contains(logs, "reconciliation recorded") || strings.Contains(logs, rec.CheckedAt) || strings.Contains(logs, "sub-pruefer") {
		t.Errorf("log: %s", logs)
	}

	// The draft freezes it; its report shows it with finanzen.lesen only.
	w = b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	rec = b.reconcile(pruefer)
	wantError(t, b.do(pruefer, "POST", recordPath, map[string]any{"checked_at": rec.CheckedAt}), http.StatusConflict, "draft_open")
	report := "/api/audit-drafts/" + draft.ID + "/report"
	if s := b.do(pruefer, "GET", report, nil).Body.String(); !strings.Contains(s, "<h2>"+printout.ReconcileTitle+"</h2>") {
		t.Errorf("report without the section: %s", s)
	}
	auditOnly := b.signIn("sub-pruefer-only", RightAudit)
	w = b.do(auditOnly, "GET", report, nil)
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), printout.ReconcileTitle) {
		t.Error("report shows the reconciliation without finanzen.lesen")
	}
}

// TestRecordReconciliationHonest: a source that did not answer is
// recorded as incomplete, and the report says "nicht geprüft", never
// that cash book and sources match (AK 3).
func TestRecordReconciliationHonest(t *testing.T) {
	b := newAuditBooks(t)
	b.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, b.do(b.kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-01-01"}), http.StatusCreated)
	b.srv.Inbox = nil
	pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
	rec := b.reconcile(pruefer)
	w := b.do(pruefer, "POST", recordPath, map[string]any{"checked_at": rec.CheckedAt})
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[recordedView](t, w).Recorded
	if got.Verdict != store.VerdictIncomplete || len(got.Sources) != 1 || got.Sources[0].State != inbox.StateUnavailable || got.Sources[0].Groups != nil {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	s := b.do(pruefer, "GET", "/api/audit-drafts/"+draft.ID+"/report", nil).Body.String()
	if !strings.Contains(s, "nicht geprüft (nicht erreichbar)") || strings.Contains(s, "passten Kasse") {
		t.Errorf("%s", s)
	}
}

// TestRecordsReconciliation: /vos/records names the table and the action
// in the audit log (AK 6).
func TestRecordsReconciliation(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	body := e.vosCall("GET", "/vos/records").Body.String()
	for _, want := range []string{`"id":"audit_reconciliations"`, "den Stand der Abstimmung mit den Quellen festgehalten", "recorded the state of the reconciliation"} {
		if !strings.Contains(body, want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
}
