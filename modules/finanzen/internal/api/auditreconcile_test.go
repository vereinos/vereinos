package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
)

const reconcilePath = "/api/years/2026/audit/reconciliation"

// TestReconciliationRights: the route needs finanzen.lesen and
// finanzen.pruefen together, never opens to a sub cash box, and knows
// only fiscal years (AK 5).
func TestReconciliationRights(t *testing.T) {
	k := newKorb(t)
	for _, rt := range k.srv.routes() {
		if rt.pattern != "GET /api/years/{year}/audit/reconciliation" {
			continue
		}
		if !slices.Equal(rt.allRights, []string{RightRead, RightAudit}) || rt.partial != partialDeny || rt.right != "" || len(rt.anyRight) > 0 {
			t.Errorf("%+v", rt)
		}
	}
	wantError(t, k.do(nil, "GET", reconcilePath, nil), http.StatusUnauthorized, "unauthorized")
	for _, rights := range [][]string{{RightAudit}, {RightRead}, {RightSubCash}, {RightSubCash, RightAudit}, {RightRead, RightBook, RightClose, RightSetup, RightConfirm}} {
		c := k.signIn("sub-"+strings.Join(rights, "-"), rights...)
		wantError(t, k.do(c, "GET", reconcilePath, nil), http.StatusForbidden, "forbidden")
	}
	auditor := k.signIn("sub-pruefer", RightRead, RightAudit)
	mustStatus(t, k.do(auditor, "GET", reconcilePath, nil), http.StatusOK)
	for _, y := range []string{"2030", "1999", "abc"} {
		wantError(t, k.do(auditor, "GET", "/api/years/"+y+"/audit/reconciliation", nil), http.StatusNotFound, "year_not_found")
	}
	if k.query(`SELECT count(*) FROM audit_log WHERE sub = 'sub-pruefer'`).(int64) != 0 {
		t.Error("the reconciliation wrote the audit log")
	}
}

// TestReconciliationAnswer: the answer in the form of the spec, and the
// audit page byte for byte as before (AK 5, 6).
func TestReconciliationAnswer(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-03", 200), item(3, 1, "2025-12-30", 300))
	k.bookRow(k.n(1, 1))
	auditor := k.signIn("sub-pruefer", RightRead, RightAudit)
	page := k.do(auditor, "GET", "/api/years/2026/audit", nil).Body.String()
	w := k.do(auditor, "GET", reconcilePath, nil)
	mustStatus(t, w, http.StatusOK)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"year", "checked_at", "verdict", "sources"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("no %s: %s", key, w.Body.String())
		}
	}
	var srcs []map[string]json.RawMessage
	if err := json.Unmarshal(raw["sources"], &srcs); err != nil || len(srcs) != 1 {
		t.Fatalf("%s %v", raw["sources"], err)
	}
	for _, key := range []string{"module", "name", "kinds", "cutoff_on", "state", "groups", "gone_items", "missing_items"} {
		if _, ok := srcs[0][key]; !ok {
			t.Errorf("source without %s", key)
		}
	}
	rec := decodeBody[inbox.Reconciliation](t, w)
	s := rec.Sources[0]
	if rec.Year != 2026 || rec.Verdict != inbox.VerdictPending || s.Module != "beitraege" || s.State != inbox.StateComplete || s.Groups == nil ||
		s.Groups.Booked.Count != 1 || s.Groups.Booked.InCents != 100 || s.Groups.Open.Count != 1 || s.Groups.Open.InCents != 200 ||
		s.Groups.Gone.Count != 0 || s.Groups.MissingInCash.Count != 0 || s.CutoffOn != "2025-01-01" {
		t.Fatalf("%s", w.Body.String())
	}
	if again := k.do(auditor, "GET", "/api/years/2026/audit", nil).Body.String(); again != page {
		t.Errorf("audit page changed:\n%s\n%s", page, again)
	}
	if strings.Contains(k.logs.String(), korbID(1)) || strings.Contains(k.logs.String(), korbText) {
		t.Error("log holds an ID or a text")
	}
}

// TestReconciliationBusy: a second reconciliation while one runs gets 429
// reconciliation_busy with Retry-After (AK 5).
func TestReconciliationBusy(t *testing.T) {
	k := newKorb(t)
	k.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: inboxEpoch, IDsHold: true})
	auditor := k.signIn("sub-pruefer", RightRead, RightAudit)
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequestWithContext(ctx, "GET", reconcilePath, nil)
	r.AddCookie(auditor)
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- k.serve(r) }()
	deadline := time.Now().Add(5 * time.Second)
	for k.core.LedgerIDsCalls("beitraege") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	w := k.do(auditor, "GET", reconcilePath, nil)
	wantError(t, w, http.StatusTooManyRequests, "reconciliation_busy")
	if w.Header().Get("Retry-After") != "5" {
		t.Errorf("Retry-After %q", w.Header().Get("Retry-After"))
	}
	cancel()
	first := <-done
	mustStatus(t, first, http.StatusOK)
	if rec := decodeBody[inbox.Reconciliation](t, first); rec.Verdict != inbox.VerdictIncomplete || rec.Sources[0].State != inbox.StateTimeout {
		t.Errorf("%s", first.Body.String())
	}
	mustStatus(t, k.do(auditor, "GET", reconcilePath, nil), http.StatusOK)
}

// TestReconciliationWithoutSources: no source connected is no_sources
// with an empty list; without the core every source is unavailable
// (AK 4).
func TestReconciliationWithoutSources(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	kasse := e.signIn("sub-kasse", allRights...)
	e.openYears(kasse, 2026, 2026)
	w := e.do(kasse, "GET", reconcilePath, nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"verdict":"no_sources","sources":[]`) {
		t.Errorf("%s", w.Body.String())
	}
	e.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, e.do(kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-01-01"}), http.StatusCreated)
	e.srv.Inbox = nil
	rec := decodeBody[inbox.Reconciliation](t, e.do(kasse, "GET", reconcilePath, nil))
	if rec.Verdict != inbox.VerdictIncomplete || len(rec.Sources) != 1 || rec.Sources[0].State != inbox.StateUnavailable || rec.Sources[0].Groups != nil {
		t.Errorf("%+v", rec)
	}
}
