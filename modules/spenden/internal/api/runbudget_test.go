package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// runPart is the answer of one call of POST /api/receipts/runs.
type runPart struct {
	Issued []struct {
		ID      string `json:"id"`
		Number  string `json:"number"`
		DonorID string `json:"donor_id"`
	} `json:"issued"`
	Skipped   []runNote `json:"skipped"`
	Remaining int       `json:"remaining"`
	Stopped   *string   `json:"stopped"`
}

// withRunClock stops the clock of runs and sets their budget and batch
// size until the end of t.
func withRunClock(t *testing.T, budget time.Duration, batch int) {
	t.Helper()
	oldBudget, oldBatch, oldNow := runBudget, runBatch, runNow
	t.Cleanup(func() { runBudget, runBatch, runNow = oldBudget, oldBatch, oldNow })
	now := time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC)
	runBudget, runBatch, runNow = budget, batch, func() time.Time { return now }
}

// budgetEnv is a club with one open donation each for memberA, memberB
// and memberC, all with an address in the core.
func budgetEnv(t *testing.T) (*env, func() runPart) {
	t.Helper()
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	for _, m := range []string{memberA, memberB, memberC} {
		e.give(kasse, e.donor(kasse, map[string]any{"member": m}).ID, true, "2026-03-01", 1000, "TRANSFER")
		e.core.SetAddress(m, coreAddress)
	}
	return e, func() runPart {
		t.Helper()
		w := e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true})
		mustStatus(t, w, http.StatusOK)
		if strings.Contains(w.Body.String(), `"stopped"`) {
			t.Fatalf("stopped: %s", w.Body.String())
		}
		return decodeBody[runPart](t, w)
	}
}

// TestRunBudget: a call whose budget is spent ends after its first
// receipt with 200, remaining names the donors still open, the receipts
// it issued can be printed, and further calls issue the rest without a
// double or a gap in the numbers, as one call without a budget would.
func TestRunBudget(t *testing.T) {
	withRunClock(t, 0, runBatch)
	e, run := budgetEnv(t)
	first := run()
	if len(first.Issued) != 1 || first.Remaining != 2 || len(first.Skipped) != 0 {
		t.Fatalf("first %+v", first)
	}
	if !strings.Contains(e.logs.String(), `"msg":"receipt run","issued":1,"skipped":0,"remaining":2,"stopped":false,"budget_hit":true`) {
		t.Fatalf("log %s", e.logs.String())
	}
	kasse := e.signIn("sub-print", RightRead, RightConfirm)
	w := e.do(kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{first.Issued[0].ID}, "confirm": true})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "Nr. "+first.Issued[0].Number) {
		t.Fatalf("print %s", w.Body.String())
	}

	runBudget = 20 * time.Second
	parts := []runPart{first}
	for len(parts) < 5 && parts[len(parts)-1].Remaining > 0 {
		parts = append(parts, run())
	}
	var numbers, donorIDs []string
	for _, p := range parts {
		for _, r := range p.Issued {
			numbers, donorIDs = append(numbers, r.Number), append(donorIDs, r.DonorID)
		}
	}
	slices.Sort(numbers)
	slices.Sort(donorIDs)
	if len(parts) != 2 || len(numbers) != 3 || len(slices.Compact(donorIDs)) != 3 {
		t.Fatalf("parts %+v", parts)
	}
	for i, n := range numbers {
		if n != store.ReceiptNumber(2026, i+1) {
			t.Fatalf("numbers %v", numbers)
		}
	}
	// Every receipt in the store came back in the answer of a call.
	all, err := e.store.Receipts(context.Background(), store.ReceiptFilter{Year: 2026})
	if err != nil || len(all) != len(numbers) {
		t.Fatalf("%d receipts in the store, %d answered: %v", len(all), len(numbers), err)
	}
	if again := run(); len(again.Issued) != 0 || again.Remaining != 0 {
		t.Fatalf("after the rest %+v", again)
	}

	_, whole := budgetEnv(t)
	if one := whole(); len(one.Issued) != len(numbers) || one.Remaining != 0 {
		t.Fatalf("without a budget %+v", one)
	}
}

// TestRunBudgetAddresses: with the budget spent after the first block of
// addresses, the call asks the core for no further block.
func TestRunBudgetAddresses(t *testing.T) {
	withRunClock(t, 0, 1)
	e, run := budgetEnv(t)
	before := len(e.core.AddressRequests())
	first := run()
	if got := len(e.core.AddressRequests()) - before; got != 1 {
		t.Fatalf("%d address requests, want 1", got)
	}
	if len(first.Issued) != 1 || first.Remaining != 2 {
		t.Fatalf("first %+v", first)
	}
	runBudget = 20 * time.Second
	before = len(e.core.AddressRequests())
	if rest := run(); len(rest.Issued) != 2 || rest.Remaining != 0 {
		t.Fatalf("rest %+v", rest)
	}
	if got := len(e.core.AddressRequests()) - before; got != 2 {
		t.Fatalf("%d address requests for the rest, want 2", got)
	}
}

// TestRunBudgetProgress: donors that cannot be issued do not use up a
// call; past the budget it still looks on until it has issued one.
func TestRunBudgetProgress(t *testing.T) {
	withRunClock(t, 0, 1)
	e := newEnv(t, "2026-12-10")
	kasse := e.readyClub()
	for _, m := range []string{memberA, memberB, memberC} {
		e.give(kasse, e.donor(kasse, map[string]any{"member": m}).ID, true, "2026-03-01", 1000, "TRANSFER")
	}
	// Donors are looked at in the order of their ID; only the last one
	// has an address.
	list, err := e.store.RunDonors(context.Background(), 2026)
	if err != nil || len(list) != 3 {
		t.Fatalf("%d donors: %v", len(list), err)
	}
	e.core.SetAddress(*list[2].Member, coreAddress)
	w := e.do(kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true})
	mustStatus(t, w, http.StatusOK)
	res := decodeBody[runPart](t, w)
	if len(res.Issued) != 1 || res.Issued[0].DonorID != list[2].DonorID || len(res.Skipped) != 2 || res.Remaining != 0 {
		t.Fatalf("run %s", w.Body.String())
	}
}

// TestRunBudgetSlowCore: with a core that takes 6 s per block of
// addresses, a call starts a block only while runBlockTime of its budget
// is left, so the last block ends within the budget.
func TestRunBudgetSlowCore(t *testing.T) {
	withRunClock(t, 20*time.Second, 1)
	e, run := budgetEnv(t)
	start := runNow()
	before := len(e.core.AddressRequests())
	// Each request for addresses moves the clock on by 6 s.
	runNow = func() time.Time {
		return start.Add(time.Duration(len(e.core.AddressRequests())-before) * 6 * time.Second)
	}
	first := run()
	blocks := len(e.core.AddressRequests()) - before
	// Blocks start at 0 s and 6 s; at 12 s less than runBlockTime (13 s)
	// of the 20 s is left.
	if blocks != 2 {
		t.Fatalf("%d address requests, want 2", blocks)
	}
	if end := runNow().Sub(start); end > runBudget {
		t.Fatalf("last block ended at %v, past the budget %v", end, runBudget)
	}
	if len(first.Issued) != 2 || first.Remaining != 1 {
		t.Fatalf("first %+v", first)
	}
	before = len(e.core.AddressRequests())
	start = runNow()
	if rest := run(); len(rest.Issued) != 1 || rest.Remaining != 0 {
		t.Fatalf("rest %+v", rest)
	}
}
