package conformtest

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// ledgerModule is the reference of GET /vos/ledger and /vos/ledger/ids
// with five entries, four of them in 2026; broken changes one thing
// about it.
type ledgerModule struct {
	broken string
}

type refEntry struct {
	seq       int64
	id        string
	rev       int
	date      string
	kind      string
	direction string
}

var refEntries = []refEntry{
	{1, "00000000-0000-4000-8000-000000000001", 1, "2025-12-30", "fees.collection", "IN"},
	{2, "00000000-0000-4000-8000-000000000002", 1, "2026-01-02", "fees.collection", "IN"},
	{3, "00000000-0000-4000-8000-000000000003", 1, "2026-01-09", "fees.return", "OUT"},
	{4, "00000000-0000-4000-8000-000000000003", 2, "2026-01-10", "fees.return", "OUT"},
	{5, "00000000-0000-4000-8000-000000000004", 1, "2026-02-01", "fees.collection", "IN"},
}

const refEpoch = "Zq3vX9kLm2Np8RtY"

// params reads the parameters of r: after, limit up to max and, with
// withYear, year. It answers 400 itself and returns false.
func (m *ledgerModule) params(w http.ResponseWriter, r *http.Request, max int, withYear bool) (after int64, limit, year int, ok bool) {
	ref := &refModule{}
	q := r.URL.Query()
	bad := func() (int64, int, int, bool) {
		ref.write(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return 0, 0, 0, false
	}
	a, err := strconv.ParseInt(q.Get("after"), 10, 64)
	if err != nil || a < 0 {
		return bad()
	}
	l, err := strconv.Atoi(q.Get("limit"))
	if err != nil || l < 1 || (l > max && m.broken != "limit") {
		return bad()
	}
	if withYear {
		y, err := strconv.Atoi(q.Get("year"))
		if err != nil || y < 2000 || y > 2100 {
			return bad()
		}
		year = y
	}
	return a, l, year, true
}

func (m *ledgerModule) handler() http.Handler {
	ref := &refModule{}
	mux := http.NewServeMux()
	mux.HandleFunc(LedgerPath, ref.only(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		after, limit, _, ok := m.params(w, r, vosconform.MaxLedgerPage, false)
		if !ok {
			return
		}
		if m.broken == "limit" {
			limit = len(refEntries)
		}
		epoch := refEpoch
		if m.broken == "epoch" && after > 0 {
			epoch = "OtherEpoch0123456"
		}
		entries := []map[string]any{}
		for _, e := range refEntries {
			if m.broken == "repeat" && e.seq == 5 {
				e.id, e.rev = refEntries[2].id, refEntries[2].rev
			}
			if e.seq > after && len(entries) < limit {
				entries = append(entries, map[string]any{
					"seq": e.seq, "id": e.id, "rev": e.rev, "kind": e.kind, "date": e.date, "direction": e.direction,
					"amount_cents": 4000, "account_hint": "BANK", "text": "Beitrag " + e.date, "count": 1,
				})
			}
		}
		ref.write(w, http.StatusOK, map[string]any{"contract": vosconform.Ledger, "module": "ref", "epoch": epoch, "head": len(refEntries), "entries": entries})
	}))
	mux.HandleFunc(LedgerIDsPath, ref.only(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		after, limit, year, ok := m.params(w, r, vosconform.MaxLedgerIDsPage, true)
		if !ok {
			return
		}
		ids := []map[string]any{}
		for _, e := range refEntries {
			if m.broken == "ids" && e.seq == 3 {
				continue
			}
			if e.seq > after && len(ids) < limit && strings.HasPrefix(e.date, strconv.Itoa(year)+"-") {
				ids = append(ids, map[string]any{"seq": e.seq, "id": e.id, "rev": e.rev})
			}
		}
		ref.write(w, http.StatusOK, map[string]any{"contract": vosconform.LedgerIDs, "module": "ref", "epoch": refEpoch, "year": year, "ids": ids})
	}))
	return mux
}

var refLedgerOptions = LedgerOptions{ModuleID: "ref", Kinds: []string{"fees.collection", "fees.return"}, Year: 2026}

func TestLedger(t *testing.T) {
	Ledger(t, callOf((&ledgerModule{}).handler()), refLedgerOptions)

	key := vosauthtest.NewKey(t, "k-1")
	_, call, raw := guarded(t, (&ledgerModule{}).handler(), key)
	opts := refLedgerOptions
	opts.Raw, opts.Issuer, opts.Kid = raw, refIssuer, key.Kid
	Ledger(t, call, opts)

	for _, tc := range []struct{ broken, fails string }{
		{"limit", "$.entries: more than limit entries"},
		{"epoch", "the epoch changed between pages"},
		{"ids", "misses an entry of the feed in 2026"},
		{"repeat", "(id, rev) repeats across pages (00000000-0000-4000-8000-000000000003 rev 1)"},
	} {
		t.Run(tc.broken, func(t *testing.T) {
			var r recorder
			ledger(&r, callOf((&ledgerModule{broken: tc.broken}).handler()), refLedgerOptions, nil)
			if all := strings.Join(r.errs, "\n"); !strings.Contains(all, tc.fails) {
				t.Fatalf("failures %q, want %q in them", all, tc.fails)
			}
		})
	}
	// Without a token the guard must refuse; a module that answers 200
	// fails.
	var r recorder
	h := (&ledgerModule{}).handler()
	opts = refLedgerOptions
	opts.Raw = rawOf(h)
	ledger(&r, callOf(h), opts, func(string, string) string { return "forged" })
	all := strings.Join(r.errs, "\n")
	for _, want := range []string{
		"GET " + LedgerTarget(0, 200) + " without a token: status 200, want 401",
		"GET " + LedgerIDsTarget(2026, 0, 2000) + " with a forged token: status 200, want 401",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("failures %q, want %q in them", all, want)
		}
	}
}

func TestLedgerTargets(t *testing.T) {
	for got, want := range map[string]string{
		LedgerTarget(5, 200):           "/vos/ledger?after=5&limit=200",
		LedgerIDsTarget(2026, 0, 2000): "/vos/ledger/ids?year=2026&after=0&limit=2000",
		LedgerTarget(1<<53-1, 1):       fmt.Sprintf("/vos/ledger?after=%d&limit=1", int64(1<<53-1)),
	} {
		if got != want {
			t.Errorf("target %q, want %q", got, want)
		}
	}
}
