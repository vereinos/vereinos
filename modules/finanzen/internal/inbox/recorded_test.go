package inbox

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestRecorded: every state of a source is one a recorded state may
// have; Recorded keeps module, name, cutoff, state and the groups of a
// complete source, never kinds or lists of entries (F8-iv-b).
func TestRecorded(t *testing.T) {
	disconnectedAt := "2026-11-25T10:00:00.000000Z"
	for _, s := range []string{StateComplete, StateUnavailable, StateInvalid, StateMissing, StateBusy, StateTooMany, StateChanged, StateTimeout, StateDisconnected} {
		if !store.KnownReconcileState(s) {
			t.Errorf("store does not know %q", s)
		}
	}
	gone := store.EmptyAuditList[store.GoneItem]()
	gone.Items = append(gone.Items, store.GoneItem{N: 7, Date: "2026-03-02", Kind: "fees.collection", Direction: "IN", AmountCents: 100})
	missing := store.EmptyAuditList[store.MissingItem]()
	missing.Items = append(missing.Items, store.MissingItem{ID: "10000000-0000-4000-8000-000000000001", Rev: 1})
	in := []SourceReconciliation{
		{Module: "beitraege", Name: &Name{De: "Beiträge", En: "Fees"}, Kinds: []Kind{{Kind: "fees.collection", Personal: true}},
			CutoffOn: "2026-01-01", State: StateComplete, Groups: &store.ReconcileGroups{Gone: store.CashGroup{Count: 1, InCents: 100}},
			GoneItems: gone, MissingItems: missing},
		{Module: "spenden", CutoffOn: "2026-01-01", State: StateTimeout, Groups: &store.ReconcileGroups{}},
		{Module: "imkerei", CutoffOn: "2026-01-01", State: StateDisconnected, DisconnectedAt: &disconnectedAt},
	}
	out := Recorded(in)
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	// A disconnected source keeps only its state, not since when (F8-ii-d).
	for _, bad := range []string{"gone_items", "missing_items", "kinds", "fees.collection", "10000000-", `"n":`, "disconnected_at", disconnectedAt} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("%q in %s", bad, raw)
		}
	}
	if len(out) != 3 || out[0].Name.De != "Beiträge" || out[0].Groups.Gone.Count != 1 || out[1].Groups != nil ||
		out[2].State != store.ReconcileDisconnected || out[2].Groups != nil {
		t.Fatalf("%s", raw)
	}
	if Verdict(in) != store.VerdictDeviations {
		t.Errorf("verdict %s", Verdict(in))
	}
}
