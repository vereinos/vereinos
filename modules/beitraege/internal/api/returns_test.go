package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// bookedEnv books the collection of collectionEnv on 2027-03-03 and
// moves the clock to 2027-03-10. Items: VFL-1 (Anna and Ben, 24000),
// VFL-2 (Cleo), VFL-3 (Dora).
func bookedEnv(t *testing.T) (*env, *http.Cookie, *time.Time, store.Collection) {
	t.Helper()
	e, kasse, now := collectionEnvClock(t, "")
	c := e.newCollection(kasse)
	target := "/api/collections/" + c.ID + "/state"
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	*now = time.Date(2027, 3, 3, 7, 0, 0, 0, time.UTC)
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "BOOKED"}), http.StatusOK)
	*now = time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	if len(c.Items) != 3 || c.Items[0].MandateReference != "VFL-1" || c.Items[0].AmountCents != 24000 {
		t.Fatalf("items %+v", c.Items)
	}
	return e, kasse, now, c
}

func returnTarget(id string) string { return "/api/collection-items/" + id + "/return" }

// TestReturnAPI: the return of an item with a bank fee; the preview
// offers the item again and creates a collection with it only when it
// is ticked. Neither logs amounts, codes or identifiers.
func TestReturnAPI(t *testing.T) {
	e, kasse, now, c := bookedEnv(t)
	vfl1 := c.Items[0]
	for _, body := range []any{
		map[string]any{"returned_on": "2027-03-08"},
		map[string]any{"reason": "AM04"},
		map[string]any{"returned_on": "2027-03-08", "reason": "XX01"},
		map[string]any{"returned_on": "2027-03-11", "reason": "AM04"},
		map[string]any{"returned_on": "2027-03-02", "reason": "AM04"},
		map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "extra": 1},
		map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350, "fee_member": stranger, "fee_actual": true},
		map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350, "fee_actual": true},
		map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 0, "fee_member": ben, "fee_actual": true},
		map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 5001, "fee_member": ben, "fee_actual": true},
	} {
		wantError(t, e.do(kasse, "POST", returnTarget(vfl1.ID), body), http.StatusBadRequest, "invalid")
	}
	for _, actual := range []any{nil, false} {
		body := map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350, "fee_member": ben}
		if actual != nil {
			body["fee_actual"] = actual
		}
		wantError(t, e.do(kasse, "POST", returnTarget(vfl1.ID), body), http.StatusBadRequest, "fee_not_confirmed")
	}
	wantError(t, e.do(kasse, "POST", returnTarget(vfl1.ID), map[string]any{"returned_on": "2027-03-08", "reason": "MD01", "fee_cents": 350,
		"fee_member": ben, "fee_actual": true}), http.StatusBadRequest, "fee_not_allowed")
	wantError(t, e.do(kasse, "POST", returnTarget("nope"), map[string]any{"returned_on": "2027-03-08", "reason": "AM04"}), http.StatusNotFound, "not_found")
	wantError(t, e.do(kasse, "POST", returnTarget("nope"), map[string]any{"returned_on": "2099-01-01", "reason": "XX01"}), http.StatusNotFound, "not_found")
	if n := e.count("charges"); n != 4 {
		t.Fatalf("charges %d", n)
	}

	body := map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350, "fee_member": ben, "fee_actual": true}
	w := e.do(kasse, "POST", returnTarget(vfl1.ID), body)
	mustStatus(t, w, http.StatusCreated)
	res := decodeBody[store.ReturnResult](t, w)
	if res.Item.ID != vfl1.ID || res.Item.Returned == nil || res.Item.Returned.Reason != "AM04" || res.Item.Returned.ReturnedOn != "2027-03-08" ||
		res.FeeChargeID == nil {
		t.Fatalf("return %s", w.Body.String())
	}
	wantError(t, e.do(kasse, "POST", returnTarget(vfl1.ID), body), http.StatusConflict, "already_returned")
	if e.auditRows("RETURN_BOOKED", "INSUFFICIENT_FUNDS") != 1 {
		t.Fatal("RETURN_BOOKED")
	}
	got := decodeBody[store.Collection](t, e.do(kasse, "GET", "/api/collections/"+c.ID, nil))
	if got.Items[0].Returned == nil || got.Items[1].Returned != nil {
		t.Fatalf("collection %+v", got.Items)
	}
	fee := decodeBody[store.ChargeDetail](t, e.do(kasse, "GET", "/api/charges/"+*res.FeeChargeID, nil))
	if fee.Kind != store.KindReturnFee || fee.Member != ben || fee.AmountCents != 350 || fee.DueOn != "2027-03-08" {
		t.Fatalf("fee %+v", fee)
	}
	items := e.openItems(kasse, "?member="+ben)
	if len(items) != 2 || items[0].Kind != store.KindFee || items[0].BalanceCents != 12000 || items[1].Kind != store.KindReturnFee {
		t.Fatalf("open items %+v", items)
	}

	pv := e.collectionPreview(kasse, "")
	if pv.NbOfTxs != 0 || len(pv.Recollect) != 1 || pv.Recollect[0].ID != vfl1.ID || pv.Recollect[0].AmountCents != 24000 ||
		pv.Recollect[0].MandateReference != "VFL-1" || pv.Recollect[0].Reason != "AM04" {
		t.Fatalf("preview %+v", pv)
	}
	reasons := map[string]string{}
	for _, sk := range pv.Skipped {
		reasons[sk.Member+" "+sk.FeeTypeID] = sk.Reason
	}
	if reasons[anna+" "+feeA] != "returned" || reasons[ben+" "+feeA] != "returned" || reasons[ben+" rf:"+vfl1.ID] != "return_fee" {
		t.Fatalf("skipped %v", reasons)
	}
	wantError(t, e.do(kasse, "GET", "/api/collections/preview?recollect=nope", nil), http.StatusConflict, "recollect_invalid")
	wantError(t, e.do(kasse, "GET", "/api/collections/preview?recollect="+vfl1.ID+"&recollect="+vfl1.ID, nil), http.StatusBadRequest, "invalid")
	w = e.do(kasse, "GET", "/api/collections/preview?recollect="+vfl1.ID, nil)
	mustStatus(t, w, http.StatusOK)
	ticked := decodeBody[store.CollectionPreview](t, w)
	if ticked.NbOfTxs != 1 || ticked.CtrlSumCents != 24000 {
		t.Fatalf("ticked %+v", ticked)
	}
	date := map[string]any{"collection_date": pv.CollectionDate}
	wantError(t, e.do(kasse, "POST", "/api/collections", date), http.StatusBadRequest, "invalid")
	for _, ids := range []any{[]string{"nope"}, []string{c.Items[1].ID}} {
		wantError(t, e.do(kasse, "POST", "/api/collections", map[string]any{"collection_date": pv.CollectionDate, "recollect_item_ids": ids}),
			http.StatusConflict, "recollect_invalid")
	}
	wantError(t, e.do(kasse, "POST", "/api/collections", map[string]any{"collection_date": pv.CollectionDate,
		"recollect_item_ids": []string{vfl1.ID, vfl1.ID}}), http.StatusBadRequest, "invalid")
	if n := e.count("collections"); n != 1 {
		t.Fatalf("collections %d", n)
	}
	w = e.do(kasse, "POST", "/api/collections", map[string]any{"collection_date": pv.CollectionDate, "recollect_item_ids": []string{vfl1.ID}})
	mustStatus(t, w, http.StatusCreated)
	second := decodeBody[store.Collection](t, w)
	if second.NbOfTxs != ticked.NbOfTxs || second.CtrlSumCents != ticked.CtrlSumCents {
		t.Fatalf("second %+v", second)
	}
	wantError(t, e.do(kasse, "POST", returnTarget(second.Items[0].ID), map[string]any{"returned_on": "2027-03-08", "reason": "AM04"}),
		http.StatusConflict, "collection_not_booked")

	// MD01 makes the mandate invalid; a return after 13 months is too late.
	mustStatus(t, e.do(kasse, "POST", returnTarget(c.Items[1].ID), map[string]any{"returned_on": "2027-03-09", "reason": "MD01"}), http.StatusCreated)
	var cleoMandate store.Mandate
	for _, m := range decodeBody[[]store.Mandate](t, e.do(kasse, "GET", "/api/mandates", nil)) {
		if m.Reference == "VFL-2" {
			cleoMandate = m
		}
	}
	if cleoMandate.Status != "INVALID" || cleoMandate.EndedOn == nil || *cleoMandate.EndedOn != "2027-03-09" {
		t.Fatalf("mandate %+v", cleoMandate)
	}
	*now = time.Date(2028, 5, 1, 9, 0, 0, 0, time.UTC)
	wantError(t, e.do(kasse, "POST", returnTarget(c.Items[2].ID), map[string]any{"returned_on": "2028-04-04", "reason": "AM04"}),
		http.StatusConflict, "return_too_late")

	// The export of the member has the reason code and the fee; that of
	// the account neither the code nor members.
	ex, _ := e.memberExport(anna)
	var ret *store.PaymentExport
	for i, p := range ex.Payments {
		if p.Method == "RETURN" {
			ret = &ex.Payments[i]
		}
	}
	if ret == nil || ret.ReturnReason == nil || *ret.ReturnReason != "AM04" || ret.AmountCents != -12000 {
		t.Fatalf("anna %+v", ex.Payments)
	}
	benEx, _ := e.memberExport(ben)
	kinds := map[string]bool{}
	for _, ch := range benEx.Charges {
		kinds[ch.Kind] = true
	}
	if !kinds[store.KindReturnFee] || !kinds[store.KindFee] {
		t.Fatalf("ben %+v", benEx.Charges)
	}
	w = e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), "AM04") || strings.Contains(w.Body.String(), "return_reason") {
		t.Fatalf("account export %s", w.Body.String())
	}
	// Erased, Anna's returns stay as receipts.
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member"), http.StatusOK)
	e.exec(`SELECT 1`)
	var returns int
	if err := e.db.QueryRow(`SELECT count(*) FROM payments p JOIN charges c ON c.id = p.charge_id WHERE p.method = 'RETURN' AND c.member = ?`, anna).
		Scan(&returns); err != nil || returns != 1 {
		t.Fatalf("returns %d %v", returns, err)
	}

	logs := e.logs.String()
	if strings.Count(logs, `"msg":"collection item returned"`) != 2 {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	secrets := []string{"AM04", "MD01", "INSUFFICIENT", "NOT_AUTHORISED", "350", "24000", "12000", "VFL-", anna, ben, cleo, dora, "sub-kasse",
		"Hildegard", "2027-03-08", "2027-03-09", vfl1.ID, *res.FeeChargeID, c.ID, ibanDE, ibanDE[len(ibanDE)-4:], ibanAT[len(ibanAT)-4:]}
	for _, sec := range secrets {
		if strings.Contains(logs, sec) {
			t.Errorf("log holds %q", sec)
		}
	}
}

// TestReturnFeeAPI: the fee charge can be cancelled and paid by
// transfer like any charge.
func TestReturnFeeAPI(t *testing.T) {
	e, kasse, _, c := bookedEnv(t)
	w := e.do(kasse, "POST", returnTarget(c.Items[1].ID), map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350,
		"fee_actual": true})
	mustStatus(t, w, http.StatusCreated)
	id := *decodeBody[store.ReturnResult](t, w).FeeChargeID
	mustStatus(t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": id, "amount_cents": 350, "paid_on": "2027-03-09",
		"method": "TRANSFER"}), http.StatusCreated)
	w = e.do(kasse, "POST", "/api/charges/"+id+"/cancel", map[string]any{})
	mustStatus(t, w, http.StatusCreated)
	if got := decodeBody[store.Charge](t, w); got.Kind != store.KindReturnFee || got.AmountCents != -350 {
		t.Fatalf("cancel %+v", got)
	}
}
