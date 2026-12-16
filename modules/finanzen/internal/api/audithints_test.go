package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestAuditHints: the hints of GET /api/years/{year}/audit for
// finanzen.pruefen without finanzen.lesen, the same with four eyes on and
// off, more than store.MaxAuditList cut, without sub, text or name, and
// no document number in the log (AK 4).
func TestAuditHints(t *testing.T) {
	b := newBooks(t)
	till := b.createAccount(b.kasse, map[string]any{"code": "T1", "name": "Theke", "kind": "CASH", "cash_mode": "OPEN_TILL"})
	moved := b.book(b.transfer(b.cash.ID, till.ID, "2026-11-25", 500))
	b.now = b.now.Add(time.Hour)
	b.count(b.cash.ID, "2026-11-25", b.preview(b.cash.ID, "2026-11-25").BookCents)
	var in []store.NewEntry
	for range store.MaxAuditList + 1 {
		in = append(in, store.NewEntry{Kind: store.BookIn, AccountID: b.bank.ID, BookedOn: "2026-11-25", Text: "Ausgleich Hilde Muster",
			Lines: []store.NewLine{{Area: "IDEELL", CategoryID: b.cat.both, AmountCents: 100}}})
	}
	if _, err := b.store.BookEntries(context.Background(), in, store.Source{Kind: store.SourceManual}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}

	pruefer := b.signIn("sub-pruefer", RightAudit)
	hints := func() (store.AuditList[store.AuditHint], string) {
		t.Helper()
		w := b.do(pruefer, "GET", "/api/years/2026/audit", nil)
		mustStatus(t, w, http.StatusOK)
		var raw struct {
			Hints json.RawMessage `json:"hints"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if s := w.Body.String(); strings.Contains(s, "sub-") || strings.Contains(s, "Hilde") || strings.Contains(s, "Theke") {
			t.Fatalf("%s", s)
		}
		return decodeBody[auditBody](t, w).Hints, string(raw.Hints)
	}
	off, offRaw := hints()
	if off.Count != store.MaxAuditList+2 || !off.Truncated || len(off.Items) != store.MaxAuditList {
		t.Fatalf("%d %v %d", off.Count, off.Truncated, len(off.Items))
	}
	var out store.Entry
	for _, e := range moved {
		if e.Kind == store.KindTransferOut {
			out = e
		}
	}
	if first := off.Items[0]; first != (store.AuditHint{Rule: store.HintTransferBeforeCount, DocNo: out.DocNo, AccountID: b.cash.ID,
		BookedOn: "2026-11-25", AmountCents: -500, ToAccountID: till.ID, CountedOn: "2026-11-25"}) {
		t.Fatalf("%+v", first)
	}
	if second := off.Items[1]; second.Rule != store.HintCashDifferenceCategory || second.AmountCents != 100 || second.ToAccountID != "" {
		t.Fatalf("%+v", second)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(offRaw), &struct {
		Items *[]map[string]any `json:"items"`
	}{&items}); err != nil {
		t.Fatal(err)
	}
	allowed := []string{"rule", "doc_no", "account_id", "booked_on", "amount_cents", "to_account_id", "counted_on"}
	for _, it := range items[:2] {
		for k := range it {
			if !slices.Contains(allowed, k) {
				t.Fatalf("field %s in %v", k, it)
			}
		}
	}

	b.fourEyes(true)
	if _, onRaw := hints(); onRaw != offRaw {
		t.Fatal("the hints differ with four eyes on")
	}
	if logs := b.logs.String(); strings.Contains(logs, out.DocNo) || strings.Contains(logs, "B1-2026-") {
		t.Fatalf("%s", logs)
	}
}
