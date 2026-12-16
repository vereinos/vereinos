package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// TestCollectionMembersAPI: the detail of a collection names the members
// of every item, sorted and once each, to whoever may read fees; they are
// pseudonyms the same account sees in the list of charges. The list of
// collections has no items and so no members (Sammeljob AK 5).
func TestCollectionMembersAPI(t *testing.T) {
	e, kasse, _, c := bookedEnv(t)
	reader := e.signIn("sub-reader", RightRead)
	w := e.do(reader, "GET", "/api/collections/"+c.ID, nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[store.Collection](t, w)
	want := map[string][]string{"VFL-1": sorted(anna, ben), "VFL-2": {cleo}, "VFL-3": {dora}}
	seen := map[string]bool{}
	for _, it := range got.Items {
		if !slices.Equal(it.Members, want[it.MandateReference]) {
			t.Errorf("%s: members %v", it.MandateReference, it.Members)
		}
		for _, m := range it.Members {
			seen[m] = true
		}
	}
	if len(got.Items) != 3 {
		t.Fatalf("items %+v", got.Items)
	}
	// Nothing the reader does not see anyway: every member is one of the
	// charges the same account lists.
	var charges []struct {
		Member string `json:"member"`
	}
	w = e.do(reader, "GET", "/api/charges", nil)
	mustStatus(t, w, http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &charges); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, ch := range charges {
		listed[ch.Member] = true
	}
	for m := range seen {
		if !listed[m] {
			t.Errorf("member %s… not in the list of charges", m[:4])
		}
	}
	// The list of collections carries neither items nor members.
	w = e.do(kasse, "GET", "/api/collections", nil)
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), `"members"`) || strings.Contains(w.Body.String(), `"items"`) {
		t.Fatalf("list %s", w.Body.String())
	}
}

func sorted(s ...string) []string {
	slices.Sort(s)
	return s
}

// TestReturnFeeMemberOfItemAPI: the item VFL-2 collected Cleo's charge;
// afterwards only Dora pays through its mandate. The fee of the return
// goes to Cleo, not to Dora (Sammeljob AK 6).
func TestReturnFeeMemberOfItemAPI(t *testing.T) {
	e, kasse, _, c := bookedEnv(t)
	vfl2 := c.Items[1]
	if vfl2.MandateReference != "VFL-2" || !slices.Equal(vfl2.Members, []string{cleo}) {
		t.Fatalf("item %+v", vfl2)
	}
	var mandateID string
	for _, m := range decodeBody[[]store.Mandate](t, e.do(kasse, "GET", "/api/mandates", nil)) {
		if m.Reference == "VFL-2" {
			mandateID = m.ID
		}
	}
	mustStatus(t, e.do(kasse, "PUT", "/api/mandates/"+mandateID+"/payers", map[string]any{"members": []string{dora}}), http.StatusOK)
	body := func(who string) map[string]any {
		return map[string]any{"returned_on": "2027-03-08", "reason": "AM04", "fee_cents": 350, "fee_member": who, "fee_actual": true}
	}
	wantError(t, e.do(kasse, "POST", returnTarget(vfl2.ID), body(dora)), http.StatusBadRequest, "invalid")
	w := e.do(kasse, "POST", returnTarget(vfl2.ID), body(cleo))
	mustStatus(t, w, http.StatusCreated)
	res := decodeBody[store.ReturnResult](t, w)
	if res.FeeChargeID == nil || !slices.Equal(res.Item.Members, []string{cleo}) {
		t.Fatalf("return %+v", res)
	}
	if got := decodeBody[store.Charge](t, e.do(kasse, "GET", "/api/charges/"+*res.FeeChargeID, nil)); got.Member != cleo {
		t.Fatalf("fee of %+v", got)
	}
}

// TestCollectionCreditorTwiceFile: creditor X → Y, collection L1 with Y,
// Y → Z, L1 booked; the next file reports Y as the original creditor ID
// (golden file, checked against the XSD by scripts/xsdcheck-pain008;
// Sammeljob AK 1).
func TestCollectionCreditorTwiceFile(t *testing.T) {
	const creditorY, creditorZ = "AT61ZZZ01234567890", "DE79ZZZ01234567890"
	e, kasse, now := collectionEnvClock(t, "")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	*now = now.Add(time.Minute)
	mustStatus(t, e.do(setup, "PUT", "/api/settings/creditor", creditorBody(creditorY)), http.StatusOK)
	*now = now.Add(time.Minute)
	l1 := e.newCollection(kasse)
	target := "/api/collections/" + l1.ID + "/state"
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "SUBMITTED"}), http.StatusOK)
	*now = now.Add(time.Minute)
	mustStatus(t, e.do(setup, "PUT", "/api/settings/creditor", creditorBody(creditorZ)), http.StatusOK)
	*now = time.Date(2027, 3, 3, 7, 0, 0, 0, time.UTC)
	mustStatus(t, e.do(kasse, "POST", target, map[string]any{"to": "BOOKED"}), http.StatusOK)

	e.exec(`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
		VALUES ('charge-anna-2027-03', ?, ?, 'dep-1', '2027-03', 1, '2027-03-01', 1000, 1000, '2027-03-01T00:00:00.000Z', '2035-12-31')`, anna, feeA)
	next := e.newCollection(kasse)
	w := e.do(kasse, "POST", "/api/collections/"+next.ID+"/file", map[string]any{"confirm": true})
	mustStatus(t, w, http.StatusOK)
	f := w.Body.String()
	if strings.Count(f, "<OrgnlCdtrSchmeId>") != 1 || !strings.Contains(f, "<Id>"+creditorY+"</Id>") || !strings.Contains(f, "<Id>"+creditorZ+"</Id>") ||
		strings.Contains(f, creditorDE) {
		t.Fatalf("file:\n%s", f)
	}
	golden := filepath.Join("testdata", "collection_creditor_twice.xml")
	if *update {
		if err := os.WriteFile(golden, w.Body.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(w.Body.Bytes(), want) {
		t.Fatalf("file differs from %s (go test -run TestCollectionCreditorTwiceFile -update):\n%s", golden, f)
	}
}
