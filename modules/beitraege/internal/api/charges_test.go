package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/fakecore"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func membership(member, dep, feeType, from string) fakecore.Membership {
	return fakecore.Membership{Member: member, DepartmentID: dep, FeeTypeID: &feeType, StartedOn: from}
}

// setupRun gives feeA a yearly rate of 12000 cents from 2027, due 30 days
// in, and Anna, Ben, Cleo and Dora a membership with it since 2020.
func (e *env) setupRun(admin *http.Cookie) {
	e.t.Helper()
	create(e, admin, "/api/fee-rates", map[string]any{"fee_type_id": feeA, "valid_from": "2027-01-01", "amount_cents": 12000, "period_kind": "YEAR", "due_offset_days": 30})
	e.core.SetMemberships(
		membership(anna, "dep-1", feeA, "2020-01-01"),
		membership(ben, "dep-1", feeA, "2020-01-01"),
		membership(cleo, "dep-1", feeA, "2020-01-01"),
		membership(dora, "dep-1", feeA, "2020-01-01"),
	)
}

func (e *env) preview(c *http.Cookie, period string) store.Preview {
	e.t.Helper()
	w := e.do(c, "POST", "/api/charge-runs/preview", map[string]any{"period": period})
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[store.Preview](e.t, w)
}

func expect(pv store.Preview) map[string]any {
	return map[string]any{"count": pv.Count, "total_cents": pv.TotalCents}
}

// run creates the charges of period as its preview shows them and returns
// how many.
func (e *env) run(c *http.Cookie, period string) int {
	e.t.Helper()
	w := e.do(c, "POST", "/api/charge-runs", map[string]any{"period": period, "expect": expect(e.preview(c, period))})
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[struct {
		Created int `json:"created"`
	}](e.t, w).Created
}

func (e *env) charges(c *http.Cookie, query string) []store.Charge {
	e.t.Helper()
	w := e.do(c, "GET", "/api/charges"+query, nil)
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[[]store.Charge](e.t, w)
}

// current returns the highest revision of member in period not
// cancelled.
func (e *env) current(c *http.Cookie, member, period string) store.Charge {
	e.t.Helper()
	var out store.Charge
	for _, ch := range e.charges(c, "?member="+member+"&period="+period) {
		if ch.CancelsChargeID == nil && !ch.Cancelled && ch.Revision >= out.Revision {
			out = ch
		}
	}
	if out.ID == "" {
		e.t.Fatalf("no current charge of %s in %s", member, period)
	}
	return out
}

func (e *env) pay(c *http.Cookie, chargeID string, cents int64) {
	e.t.Helper()
	mustStatus(e.t, e.do(c, "POST", "/api/payments", map[string]any{"charge_id": chargeID, "amount_cents": cents, "paid_on": "2027-02-01", "method": "TRANSFER"}), http.StatusCreated)
}

func (e *env) openItems(c *http.Cookie, query string) []store.OpenItem {
	e.t.Helper()
	return e.openItemPage(c, query).Items
}

func (e *env) openItemPage(c *http.Cookie, query string) store.OpenItemPage {
	e.t.Helper()
	w := e.do(c, "GET", "/api/open-items"+query, nil)
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[store.OpenItemPage](e.t, w)
}

func chargeRoleCases() []roleCase {
	run := func(e *env, admin *http.Cookie) {
		e.setupRun(admin)
		e.run(admin, "2027")
	}
	// credit gives Anna 12000 cents of credit on 2027 and an open 2028.
	credit := func(e *env, admin *http.Cookie) (from, to string) {
		run(e, admin)
		e.run(admin, "2028")
		c := e.current(admin, anna, "2027")
		e.pay(admin, c.ID, 12000)
		mustStatus(e.t, e.do(admin, "POST", "/api/charges/"+c.ID+"/cancel", map[string]any{}), http.StatusCreated)
		return c.ID, e.current(admin, anna, "2028").ID
	}
	return []roleCase{
		{"POST", "/api/charge-runs/preview", func(e *env, admin *http.Cookie) (string, any) {
			e.setupRun(admin)
			return "/api/charge-runs/preview", map[string]any{"period": "2027"}
		}, 200},
		{"POST", "/api/charge-runs", func(e *env, admin *http.Cookie) (string, any) {
			e.setupRun(admin)
			return "/api/charge-runs", map[string]any{"period": "2027", "expect": expect(e.preview(admin, "2027"))}
		}, 200},
		{"GET", "/api/charges", func(e *env, admin *http.Cookie) (string, any) { return "/api/charges?period=2027", nil }, 200},
		{"GET", "/api/charges/{id}", func(e *env, admin *http.Cookie) (string, any) {
			run(e, admin)
			return "/api/charges/" + e.current(admin, anna, "2027").ID, nil
		}, 200},
		{"POST", "/api/charges/{id}/cancel", func(e *env, admin *http.Cookie) (string, any) {
			run(e, admin)
			return "/api/charges/" + e.current(admin, anna, "2027").ID + "/cancel", map[string]any{}
		}, 201},
		{"POST", "/api/charges/{id}/correct", func(e *env, admin *http.Cookie) (string, any) {
			run(e, admin)
			return "/api/charges/" + e.current(admin, anna, "2027").ID + "/correct", map[string]any{"amount_cents": 100}
		}, 201},
		{"POST", "/api/payments", func(e *env, admin *http.Cookie) (string, any) {
			run(e, admin)
			return "/api/payments", map[string]any{"charge_id": e.current(admin, anna, "2027").ID, "amount_cents": 100, "paid_on": "2027-02-01", "method": "CASH", "note": "bar"}
		}, 201},
		{"POST", "/api/offsets", func(e *env, admin *http.Cookie) (string, any) {
			from, to := credit(e, admin)
			return "/api/offsets", map[string]any{"from_charge_id": from, "to_charge_id": to, "amount_cents": 100}
		}, 201},
		{"POST", "/api/refunds", func(e *env, admin *http.Cookie) (string, any) {
			from, _ := credit(e, admin)
			return "/api/refunds", map[string]any{"charge_id": from, "amount_cents": 100, "paid_on": "2027-03-01"}
		}, 201},
		{"GET", "/api/open-items", func(e *env, admin *http.Cookie) (string, any) { return "/api/open-items?state=all", nil }, 200},
	}
}

// TestChargeRun: preview with hints, a run that does not match its
// preview, a run, a second run, and a rate change or cancellation that
// creates nothing again.
func TestChargeRun(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	proof := create(e, kasse, "/api/reductions", map[string]any{"name": "Schüler", "kind": "PERCENT", "value": 50, "needs_proof": true})
	create(e, kasse, "/api/member-reductions", map[string]any{"member": ben, "reduction_id": proof["id"], "valid_from": "2026-01-01"})
	mustStatus(t, e.do(kasse, "PUT", "/api/payers/"+anna, map[string]any{"method": "DEBIT"}), http.StatusOK)
	e.core.SetMemberships(
		membership(anna, "dep-1", feeA, "2020-01-01"),
		membership(ben, "dep-1", feeA, "2020-01-01"),
		membership(cleo, "dep-2", feeA, "2027-07-10"),
		membership(dora, "dep-1", feeA, "2020-01-01"),
		membership(dora, "dep-2", feeB, "2020-01-01"),
		fakecore.Membership{Member: dora, DepartmentID: "dep-3", StartedOn: "2020-01-01"},
	)
	pv := e.preview(kasse, "2027")
	// Anna 12000, Ben 6000, Cleo 6 of 12 months 6000, Dora 12000.
	if pv.Period != "2027" || pv.Count != 4 || pv.TotalCents != 36000 ||
		fmt.Sprint(pv.Departments) != "[{dep-1 3 30000} {dep-2 1 6000}]" {
		t.Fatalf("preview %+v", pv)
	}
	hints := map[string]store.Hint{}
	for _, h := range pv.Hints {
		hints[h.Code] = h
	}
	if h := hints[store.HintMemberWithoutPayerRow]; h.Count != 3 || slices.Contains(h.Members, anna) {
		t.Errorf("without payer %+v", h)
	}
	if h := hints[store.HintProofMissingOrOld]; h.Count != 1 || h.Members[0] != ben {
		t.Errorf("proof %+v", h)
	}
	if h := hints[store.HintFeeTypeWithoutRate]; h.Count != 1 || h.Members[0] != dora || len(h.FeeTypeIDs) != 1 || h.FeeTypeIDs[0] != feeB {
		t.Errorf("without rate %+v", h)
	}
	if len(pv.Hints) != 3 {
		t.Errorf("hints %+v", pv.Hints)
	}

	for _, bad := range []map[string]any{
		{"count": 3, "total_cents": 36000},
		{"count": 4, "total_cents": 35999},
	} {
		wantError(t, e.do(kasse, "POST", "/api/charge-runs", map[string]any{"period": "2027", "expect": bad}), http.StatusConflict, "preview_changed")
	}
	if got := e.charges(kasse, ""); len(got) != 0 {
		t.Fatalf("a refused run wrote %d charges", len(got))
	}
	if n := e.run(kasse, "2027"); n != 4 {
		t.Fatalf("created %d", n)
	}
	c := e.current(kasse, cleo, "2027")
	if c.AmountCents != 6000 || c.BaseCents != 6000 || c.DueOn != "2027-07-10" || c.DepartmentID != "dep-2" || c.Revision != 1 ||
		c.CreatedBySub == nil || *c.CreatedBySub != "sub-kasse" || c.RetainUntil != store.RetainUntil(time.Now(), time.Date(2027, 7, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("cleo %+v", c)
	}
	b := e.current(kasse, ben, "2027")
	if b.Reduction == nil || b.Reduction.Name != "Schüler" || b.BaseCents != 12000 || b.AmountCents != 6000 || b.DueOn != "2027-01-31" {
		t.Fatalf("ben %+v", b)
	}
	if n := e.run(kasse, "2027"); n != 0 {
		t.Fatalf("second run created %d", n)
	}
	// A cancelled key stays cancelled; a new rate leaves charges alone.
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+e.current(kasse, anna, "2027").ID+"/cancel", map[string]any{}), http.StatusCreated)
	rates := decodeBody[[]store.FeeRate](t, e.do(kasse, "GET", "/api/fee-rates", nil))
	mustStatus(t, e.do(kasse, "PUT", "/api/fee-rates/"+rates[0].ID, map[string]any{"fee_type_id": feeA, "valid_from": "2027-01-01", "amount_cents": 99999, "period_kind": "YEAR", "due_offset_days": 0}), http.StatusOK)
	if pv := e.preview(kasse, "2027"); pv.Count != 0 || pv.TotalCents != 0 {
		t.Fatalf("after cancel and rate change %+v", pv)
	}
	if e.current(kasse, ben, "2027").AmountCents != 6000 {
		t.Fatal("a rate change changed a charge")
	}
	if n := e.run(kasse, "2027-Q3"); n != 0 {
		t.Fatalf("quarter of a yearly rate created %d", n)
	}
	for _, bad := range []any{
		map[string]any{"period": "2027-Q5"}, map[string]any{"period": "27"}, map[string]any{"period": "2027-13"}, map[string]any{},
		map[string]any{"period": 2027}, map[string]any{"period": "1999"},
		map[string]any{"period": strconv.Itoa(time.Now().Year() + 4)}, map[string]any{"period": "2207"},
	} {
		wantError(t, e.do(kasse, "POST", "/api/charge-runs/preview", bad), http.StatusBadRequest, "invalid")
	}
	for _, bad := range []any{
		map[string]any{"period": "2028"},
		map[string]any{"period": "2028", "expect": map[string]any{"count": 1}},
		map[string]any{"period": "2028", "expect": map[string]any{"count": 1, "total_cents": 1}, "retain_until": "2099-12-31"},
		map[string]any{"period": "2207", "expect": map[string]any{"count": 0, "total_cents": 0}},
	} {
		wantError(t, e.do(kasse, "POST", "/api/charge-runs", bad), http.StatusBadRequest, "invalid")
	}
}

// TestParallelRuns: two runs of the same preview at once create every
// key once; the later one finds its preview changed.
func TestParallelRuns(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	body := map[string]any{"period": "2027", "expect": expect(e.preview(kasse, "2027"))}
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.do(kasse, "POST", "/api/charge-runs", body).Code
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	if fmt.Sprint(codes) != "[200 409 409 409]" {
		t.Fatalf("codes %v", codes)
	}
	if got := e.charges(kasse, ""); len(got) != 4 {
		t.Fatalf("%d charges", len(got))
	}
}

// TestPseudonymLock: when too many members with charges are unknown to
// the core, preview and run stop; held members do not count; a core that
// fails gives 503 and nothing written.
func TestPseudonymLock(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	create(e, kasse, "/api/fee-rates", map[string]any{"fee_type_id": feeA, "valid_from": "2027-01-01", "amount_cents": 100, "period_kind": "YEAR", "due_offset_days": 0})
	var members []string
	var ms []fakecore.Membership
	for i := range 20 {
		m := fmt.Sprintf("Member%02dxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", i)
		members = append(members, m)
		ms = append(ms, membership(m, "dep-1", feeA, "2020-01-01"))
	}
	e.core.SetMembers(1000, members...)
	e.core.SetMemberships(ms...)
	if n := e.run(kasse, "2027"); n != 20 {
		t.Fatalf("created %d", n)
	}
	// A new key of the core: 5 of 20 unknown.
	e.core.SetMembers(1000, members[5:]...)
	e.core.SetMemberships(ms[5:]...)
	wantError(t, e.do(kasse, "POST", "/api/charge-runs/preview", map[string]any{"period": "2028"}), http.StatusConflict, "pseudonyms_unresolved")
	wantError(t, e.do(kasse, "POST", "/api/charge-runs", map[string]any{"period": "2028", "expect": map[string]any{"count": 15, "total_cents": 1500}}),
		http.StatusConflict, "pseudonyms_unresolved")
	// Known to the register only still counts as resolved.
	e.core.SetMembers(1000, members...)
	if pv := e.preview(kasse, "2028"); pv.Count != 15 {
		t.Fatalf("register only %+v", pv)
	}
	// So does a membership without a fee type: no charge, but known.
	e.core.SetMembers(1000, members[5:]...)
	noFee := append([]fakecore.Membership{}, ms[5:]...)
	for _, m := range members[:5] {
		noFee = append(noFee, fakecore.Membership{Member: m, DepartmentID: "dep-1", StartedOn: "2020-01-01"})
	}
	e.core.SetMemberships(noFee...)
	if pv := e.preview(kasse, "2028"); pv.Count != 15 {
		t.Fatalf("membership without fee type %+v", pv)
	}
	e.core.SetMemberships(ms[5:]...)
	e.core.SetMembers(1000, members[5:]...)
	for _, m := range members[:5] {
		mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+m+"&subject_kind=member"), http.StatusOK)
	}
	if pv := e.preview(kasse, "2028"); pv.Count != 15 {
		t.Fatalf("after holds %+v", pv)
	}
	e.core.SetStatus(http.StatusInternalServerError)
	wantError(t, e.do(kasse, "POST", "/api/charge-runs/preview", map[string]any{"period": "2028"}), http.StatusServiceUnavailable, "core_unavailable")
	wantError(t, e.do(kasse, "POST", "/api/charge-runs", map[string]any{"period": "2028", "expect": map[string]any{"count": 15, "total_cents": 1500}}),
		http.StatusServiceUnavailable, "core_unavailable")
	if got := e.charges(kasse, "?period=2028"); len(got) != 0 {
		t.Fatalf("written while the core failed: %d", len(got))
	}
}

// TestCancelCorrect: cancellation and correction as receipts of their
// own, by the session's subject.
func TestCancelCorrect(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	other := e.signIn("sub-other", RightRead, RightManage)
	e.setupRun(kasse)
	e.run(kasse, "2027")
	a := e.current(kasse, anna, "2027")
	w := e.do(other, "POST", "/api/charges/"+a.ID+"/cancel", map[string]any{})
	mustStatus(t, w, http.StatusCreated)
	storno := decodeBody[store.Charge](t, w)
	if storno.AmountCents != -12000 || storno.Revision != 1 || storno.CancelsChargeID == nil || *storno.CancelsChargeID != a.ID ||
		storno.CreatedBySub == nil || *storno.CreatedBySub != "sub-other" || storno.Period != "2027" || storno.DueOn != a.DueOn {
		t.Fatalf("storno %+v", storno)
	}
	wantError(t, e.do(kasse, "POST", "/api/charges/"+a.ID+"/cancel", map[string]any{}), http.StatusConflict, "already_cancelled")
	wantError(t, e.do(kasse, "POST", "/api/charges/"+storno.ID+"/cancel", map[string]any{}), http.StatusConflict, "is_cancellation")
	wantError(t, e.do(kasse, "POST", "/api/charges/"+a.ID+"/correct", map[string]any{"amount_cents": 1}), http.StatusConflict, "not_latest")
	wantError(t, e.do(kasse, "POST", "/api/charges/"+storno.ID+"/correct", map[string]any{"amount_cents": 1}), http.StatusConflict, "is_cancellation")
	wantError(t, e.do(kasse, "POST", "/api/charges/none/cancel", map[string]any{}), http.StatusNotFound, "not_found")

	b := e.current(kasse, ben, "2027")
	w = e.do(other, "POST", "/api/charges/"+b.ID+"/correct", map[string]any{"amount_cents": 5000, "due_on": "2027-03-01"})
	mustStatus(t, w, http.StatusCreated)
	corr := decodeBody[store.Correction](t, w)
	if corr.Cancellation.AmountCents != -12000 || *corr.Cancellation.CancelsChargeID != b.ID || corr.Cancellation.Revision != 1 ||
		corr.Charge.Revision != 2 || corr.Charge.AmountCents != 5000 || corr.Charge.DueOn != "2027-03-01" || *corr.Charge.CreatedBySub != "sub-other" ||
		corr.Charge.Reduction != nil {
		t.Fatalf("correction %+v", corr)
	}
	if got := e.charges(kasse, "?member="+ben); len(got) != 3 || !got[0].Cancelled || got[2].Revision != 2 {
		t.Fatalf("ben %+v", got)
	}
	wantError(t, e.do(kasse, "POST", "/api/charges/"+b.ID+"/correct", map[string]any{"amount_cents": 1}), http.StatusConflict, "not_latest")
	w = e.do(kasse, "POST", "/api/charges/"+corr.Charge.ID+"/correct", map[string]any{"amount_cents": 4000})
	mustStatus(t, w, http.StatusCreated)
	if again := decodeBody[store.Correction](t, w); again.Charge.Revision != 3 || again.Charge.DueOn != "2027-03-01" {
		t.Fatalf("again %+v", again)
	}
	for _, bad := range []map[string]any{{"amount_cents": -1}, {"amount_cents": 10_000_001}, {"amount_cents": 1, "due_on": "2027-02-30"}, {"due_on": "2027-03-01"},
		{"amount_cents": 1, "due_on": "1999-12-31"}, {"amount_cents": 1, "due_on": "2030-01-01"}, {"amount_cents": 1, "due_on": "2207-01-15"}, {"amount_cents": 1.5}} {
		wantError(t, e.do(kasse, "POST", "/api/charges/"+e.current(kasse, cleo, "2027").ID+"/correct", bad), http.StatusBadRequest, "invalid")
	}
	wantError(t, e.do(kasse, "POST", "/api/charges/"+b.ID+"/cancel", map[string]any{"x": 1}), http.StatusBadRequest, "invalid")
	detail := decodeBody[store.ChargeDetail](t, e.do(kasse, "GET", "/api/charges/"+corr.Charge.ID, nil))
	if detail.ID != corr.Charge.ID || detail.Payments == nil {
		t.Fatalf("detail %+v", detail)
	}
	wantError(t, e.do(kasse, "GET", "/api/charges/none", nil), http.StatusNotFound, "not_found")
}

// TestOpenItems: the balance per key over revisions and cancellations,
// offsets and refunds at their limits, and the filters.
func TestOpenItems(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	e.core.SetMemberships(
		membership(anna, "dep-1", feeA, "2020-01-01"),
		membership(ben, "dep-1", feeA, "2020-01-01"),
		membership(cleo, "dep-2", feeA, "2020-01-01"),
	)
	e.run(kasse, "2027")
	e.run(kasse, "2028")

	// Anna pays 5000 on revision 1, which is then corrected to 10000.
	a := e.current(kasse, anna, "2027")
	e.pay(kasse, a.ID, 5000)
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+a.ID+"/correct", map[string]any{"amount_cents": 10000}), http.StatusCreated)
	a2 := e.current(kasse, anna, "2027")
	items := e.openItems(kasse, "?member="+anna+"&period=2027")
	if len(items) != 1 || items[0].ChargedCents != 10000 || items[0].PaidCents != 5000 || items[0].BalanceCents != 5000 ||
		*items[0].CurrentChargeID != a2.ID || items[0].DueOn != "2027-01-31" || items[0].DepartmentID != "dep-1" {
		t.Fatalf("anna %+v", items)
	}

	// Ben pays 2027 in full, then it is cancelled: credit.
	b27, b28 := e.current(kasse, ben, "2027"), e.current(kasse, ben, "2028")
	e.pay(kasse, b27.ID, 12000)
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+b27.ID+"/cancel", map[string]any{}), http.StatusCreated)
	items = e.openItems(kasse, "?state=credit")
	if len(items) != 1 || items[0].Member != ben || items[0].BalanceCents != -12000 || items[0].CurrentChargeID != nil {
		t.Fatalf("credit %+v", items)
	}
	e.pay(kasse, b28.ID, 1000)
	offset := func(from, to string, cents int64) *httptest.ResponseRecorder {
		return e.do(kasse, "POST", "/api/offsets", map[string]any{"from_charge_id": from, "to_charge_id": to, "amount_cents": cents})
	}
	wantError(t, offset(b27.ID, b28.ID, 11001), http.StatusConflict, "insufficient") // open at 2028 is 11000
	mustStatus(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": b28.ID, "amount_cents": 3000, "paid_on": "2027-06-02", "method": "CASH"}), http.StatusCreated)
	// Now 2028 is open 8000, 2027 has 12000 credit.
	wantError(t, offset(b27.ID, b28.ID, 8001), http.StatusConflict, "insufficient")
	wantError(t, offset(a2.ID, b28.ID, 1), http.StatusConflict, "different_members")
	w := offset(b27.ID, b28.ID, 8000)
	mustStatus(t, w, http.StatusCreated)
	pair := decodeBody[[]store.Payment](t, w)
	if len(pair) != 2 || pair[0].AmountCents != -8000 || pair[1].AmountCents != 8000 || pair[0].Method != "OFFSET" || pair[0].ChargeID != b27.ID {
		t.Fatalf("pair %+v", pair)
	}
	// 4000 credit left on 2027: the credit limit of the offset and the refund.
	wantError(t, offset(b27.ID, e.current(kasse, anna, "2028").ID, 1), http.StatusConflict, "different_members")
	mustStatus(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": b28.ID, "amount_cents": 5000, "paid_on": "2027-06-02", "method": "OTHER"}), http.StatusCreated)
	// 2028 now has 5000 credit, open 0.
	wantError(t, offset(b27.ID, b28.ID, 1), http.StatusConflict, "insufficient")
	refund := func(id string, cents int64) *httptest.ResponseRecorder {
		return e.do(kasse, "POST", "/api/refunds", map[string]any{"charge_id": id, "amount_cents": cents, "paid_on": "2027-07-01"})
	}
	wantError(t, refund(b27.ID, 4001), http.StatusConflict, "insufficient")
	mustStatus(t, refund(b27.ID, 4000), http.StatusCreated)
	wantError(t, refund(b27.ID, 1), http.StatusConflict, "insufficient")
	wantError(t, refund(a2.ID, 1), http.StatusConflict, "insufficient")
	mustStatus(t, refund(b28.ID, 5000), http.StatusCreated)
	wantError(t, refund("none", 1), http.StatusUnprocessableEntity, "unknown_charge")
	wantError(t, offset("none", b28.ID, 1), http.StatusUnprocessableEntity, "unknown_charge")

	storno := e.charges(kasse, "?member="+ben+"&period=2027")[1]
	wantError(t, refund(storno.ID, 1), http.StatusConflict, "is_cancellation")
	wantError(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": storno.ID, "amount_cents": 1, "paid_on": "2027-06-02", "method": "CASH"}),
		http.StatusConflict, "is_cancellation")

	keys := func(items []store.OpenItem) string {
		var out []string
		for _, it := range items {
			out = append(out, it.Member[:1]+it.Period[2:]+fmt.Sprint(it.BalanceCents))
		}
		return strings.Join(out, " ")
	}
	for _, tc := range []struct{ query, want string }{
		// By due day, then member.
		{"", "A275000 C2712000 A2812000 C2812000"},
		{"?state=open", "A275000 C2712000 A2812000 C2812000"},
		{"?state=all", "A275000 B270 C2712000 A2812000 B280 C2812000"},
		{"?state=credit", ""},
		{"?state=all&member=" + ben, "B270 B280"},
		{"?state=all&period=2028", "A2812000 B280 C2812000"},
		{"?department=dep-2", "C2712000 C2812000"},
		{"?state=all&department=dep-1&within=2027", "A275000 B270"},
		{"?fee_type_id=" + feeA + "&period=2027", "A275000 C2712000"},
		{"?fee_type_id=" + feeB, ""},
		{"?state=all&within=2028", "A2812000 B280 C2812000"},
		{"?state=all&within=2027-Q1", ""},
		{"?state=all&limit=2", "A275000 B270"},
	} {
		if got := keys(e.openItems(kasse, tc.query)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.query, got, tc.want)
		}
	}
	for _, bad := range []string{"?state=paid", "?state=open&state=all", "?period=2027-Q5", "?member=x!", "?department=", "?fee_type_id=a%20b",
		"?limit=0", "?limit=501", "?limit=-1", "?limit=1e2", "?limit=", "?limit=1&limit=2", "?within=2027-Q5", "?after=x!", "?after=bm90LWpzb24"} {
		wantError(t, e.do(kasse, "GET", "/api/open-items"+bad, nil), http.StatusBadRequest, "invalid")
	}
	for _, bad := range []string{"?period=x", "?member=a&member=b"} {
		wantError(t, e.do(kasse, "GET", "/api/charges"+bad, nil), http.StatusBadRequest, "invalid")
	}
}

// TestOpenItemPages: 250 keys at limit=100 come in three pages, each key
// exactly once, by due day and member; the last next is null.
func TestOpenItemPages(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	create(e, kasse, "/api/fee-rates", feeRate(feeA, "2027-01-01", 1000))
	var members []string
	var ms []fakecore.Membership
	for i := range 250 {
		m := fmt.Sprintf("member-%03d", i)
		members = append(members, m)
		// Two departments and two due days, so the order is not that of
		// the members alone.
		dep, from := "dep-1", "2020-01-01"
		if i%2 == 1 {
			dep, from = "dep-2", "2027-03-15"
		}
		ms = append(ms, membership(m, dep, feeA, from))
	}
	e.core.SetMembers(1000, members...)
	e.core.SetMemberships(ms...)
	if n := e.run(kasse, "2027"); n != 250 {
		t.Fatalf("created %d", n)
	}
	seen := map[string]int{}
	var order []store.OpenItem
	after, pages := "", 0
	for {
		page := e.openItemPage(kasse, "?state=all&limit=100"+after)
		pages++
		for _, it := range page.Items {
			seen[it.Member]++
			order = append(order, it)
		}
		if page.Next == nil {
			if len(page.Items) != 50 {
				t.Fatalf("last page has %d items", len(page.Items))
			}
			break
		}
		if len(page.Items) != 100 || pages > 3 {
			t.Fatalf("page %d: %d items", pages, len(page.Items))
		}
		after = "&after=" + *page.Next
	}
	if pages != 3 || len(seen) != 250 {
		t.Fatalf("%d pages, %d members", pages, len(seen))
	}
	for m, n := range seen {
		if n != 1 {
			t.Errorf("%s %d times", m, n)
		}
	}
	if !slices.IsSortedFunc(order, func(a, b store.OpenItem) int {
		return strings.Compare(a.DueOn+" "+a.Member, b.DueOn+" "+b.Member)
	}) {
		t.Error("not by due day and member")
	}
	if order[0].DueOn != "2027-01-31" || order[249].DueOn != "2027-03-15" {
		t.Errorf("due days %s … %s", order[0].DueOn, order[249].DueOn)
	}
	// The department filter pages in SQL too.
	page := e.openItemPage(kasse, "?state=all&department=dep-2&limit=500")
	if len(page.Items) != 125 || page.Next != nil {
		t.Fatalf("dep-2: %d items, next %v", len(page.Items), page.Next)
	}
}

// TestPaymentsInvalid: what a payment by hand refuses.
func TestPaymentsInvalid(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	e.run(kasse, "2027")
	id := e.current(kasse, anna, "2027").ID
	good := func() map[string]any {
		return map[string]any{"charge_id": id, "amount_cents": 100, "paid_on": "2027-02-01", "method": "TRANSFER", "note": strings.Repeat("ä", 200)}
	}
	mustStatus(t, e.do(kasse, "POST", "/api/payments", good()), http.StatusCreated)
	for _, tc := range []struct {
		field string
		value any
	}{
		{"amount_cents", 0}, {"amount_cents", -1}, {"amount_cents", 1.5}, {"amount_cents", 10_000_001}, {"amount_cents", nil},
		{"paid_on", "2027-02-30"}, {"paid_on", "01.02.2027"}, {"paid_on", nil},
		{"paid_on", "1999-12-31"}, {"paid_on", "2207-01-15"}, {"paid_on", "9999-12-31"},
		{"paid_on", time.Now().AddDate(1, 0, 2).Format(time.DateOnly)},
		{"method", "DEBIT"}, {"method", "RETURN"}, {"method", "REFUND"}, {"method", "OFFSET"}, {"method", "cash"}, {"method", nil},
		{"note", strings.Repeat("a", 201)}, {"note", "a\nb"},
		{"retain_until", "2099-12-31"}, {"created_by_sub", "sub-x"},
	} {
		body := good()
		body[tc.field] = tc.value
		if w := e.do(kasse, "POST", "/api/payments", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s=%v: %d %s", tc.field, tc.value, w.Code, w.Body.String())
		}
	}
	wantError(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": "none", "amount_cents": 1, "paid_on": "2027-02-01", "method": "CASH"}),
		http.StatusUnprocessableEntity, "unknown_charge")
	for _, bad := range []map[string]any{
		{"from_charge_id": id, "to_charge_id": id, "amount_cents": 0},
		{"from_charge_id": id, "to_charge_id": id},
	} {
		wantError(t, e.do(kasse, "POST", "/api/offsets", bad), http.StatusBadRequest, "invalid")
	}
	for _, bad := range []map[string]any{
		{"charge_id": id, "amount_cents": 1, "paid_on": "x"},
		{"charge_id": id, "amount_cents": 1, "paid_on": "1999-12-31"},
		{"charge_id": id, "amount_cents": 1, "paid_on": "2207-01-15"},
		{"charge_id": id, "amount_cents": -1, "paid_on": "2027-01-01"},
		{"charge_id": id, "amount_cents": 1},
	} {
		wantError(t, e.do(kasse, "POST", "/api/refunds", bad), http.StatusBadRequest, "invalid")
	}
	detail := decodeBody[store.ChargeDetail](t, e.do(kasse, "GET", "/api/charges/"+id, nil))
	if len(detail.Payments) != 1 || detail.Payments[0].Note == nil || detail.Payments[0].RetainUntil != store.RetainUntil(time.Now(), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)) || *detail.Payments[0].CreatedBySub != "sub-kasse" {
		t.Fatalf("%+v", detail.Payments)
	}
}

// TestEraseHeld: an erased member with charges is held, not deleted.
func TestEraseHeld(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	e.core.SetMemberships(membership(anna, "dep-1", feeA, "2020-01-01"), membership(ben, "dep-1", feeA, "2020-01-01"))
	e.run(kasse, "2027")
	a := e.current(kasse, anna, "2027")
	e.pay(kasse, a.ID, 1000)

	w := e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"contract":"vos-erase.v1","module":"beitraege","subject_kind":"member","status":"erased","retained":["charges","member_holds","payments"]}` {
		t.Fatalf("erase %s", got)
	}
	w = e.vosCall("POST", "/vos/erase?subject="+dora+"&subject_kind=member")
	if got := strings.TrimSpace(w.Body.String()); !strings.HasSuffix(got, `"retained":[]}`) {
		t.Fatalf("erase without charges %s", got)
	}
	after, body := e.memberExport(anna)
	if len(after.Reductions) != 0 || after.Payer != nil || len(after.Charges) != 1 || len(after.Payments) != 1 || after.HeldSince == nil {
		t.Fatalf("after erase %s", body)
	}
	pv := e.preview(kasse, "2028")
	if pv.Count != 1 {
		t.Fatalf("preview %+v", pv)
	}
	if len(pv.Hints) == 0 || pv.Hints[0].Code != store.HintHeldSkipped || pv.Hints[0].Members[0] != anna {
		t.Fatalf("hints %+v", pv.Hints)
	}
	wantError(t, e.do(kasse, "POST", "/api/charges/"+a.ID+"/correct", map[string]any{"amount_cents": 1}), http.StatusConflict, "member_held")
	e.pay(kasse, a.ID, 1000)
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+a.ID+"/cancel", map[string]any{}), http.StatusCreated)
	mustStatus(t, e.do(kasse, "POST", "/api/refunds", map[string]any{"charge_id": a.ID, "amount_cents": 2000, "paid_on": "2027-03-01"}), http.StatusCreated)
}

// TestChargesExport: a member sees their charges and payments without who
// wrote them; an account those it wrote without the members; erasing the
// account clears created_by_sub and keeps nothing.
func TestChargesExport(t *testing.T) {
	e := newEnv(t)
	kasse := e.family()
	e.core.SetMemberships(membership(anna, "dep-1", feeA, "2020-01-01"), membership(ben, "dep-1", feeA, "2020-01-01"))
	e.run(kasse, "2027")
	a := e.current(kasse, anna, "2027")
	mustStatus(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": a.ID, "amount_cents": 1000, "paid_on": "2027-02-01", "method": "CASH", "note": "Quittung 17"}), http.StatusCreated)
	ex, body := e.memberExport(anna)
	if len(ex.Charges) != 1 || ex.Charges[0].ID != a.ID || len(ex.Payments) != 1 || ex.Payments[0].Note == nil || ex.HeldSince != nil {
		t.Fatalf("member %s", body)
	}
	if strings.Contains(body, "sub-kasse") || strings.Contains(body, "created_by_sub") || strings.Contains(body, ben) {
		t.Fatalf("member export names the writer or another member: %s", body)
	}
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	acc := decodeBody[exportDoc[store.AccountExport]](t, w)
	if len(acc.Data.ChargesCreated) != 2 || len(acc.Data.PaymentsCreated) != 1 || acc.Data.PaymentsCreated[0].Note != nil {
		t.Fatalf("account %s", w.Body.String())
	}
	for _, m := range []string{anna, ben, "Quittung"} {
		if strings.Contains(w.Body.String(), m) {
			t.Errorf("account export holds %s", m)
		}
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse")
	if got := strings.TrimSpace(w.Body.String()); !strings.HasSuffix(got, `"retained":[]}`) {
		t.Fatalf("erase %s", got)
	}
	reader := e.signIn("sub-reader", RightRead)
	for _, c := range e.charges(reader, "") {
		if c.CreatedBySub != nil {
			t.Errorf("created_by_sub %s", *c.CreatedBySub)
		}
	}
	if d := decodeBody[store.ChargeDetail](t, e.do(reader, "GET", "/api/charges/"+a.ID, nil)); d.Payments[0].CreatedBySub != nil || d.AmountCents != a.AmountCents {
		t.Fatalf("payment %+v", d)
	}
	if after := decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse")); len(after.Data.ChargesCreated) != 0 || len(after.Data.PaymentsCreated) != 0 {
		t.Fatalf("after erase %+v", after.Data)
	}
}
