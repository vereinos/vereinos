package api_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
)

// lena may only read apiaries.
var lena = user{"sub-lena-T3v", "Lena Leserin", []string{api.RightRead}}

// lotT is what the tests read of a lot.
type lotT struct {
	ID          string  `json:"id"`
	LotNumber   string  `json:"lotNumber"`
	HoneyType   string  `json:"honeyType"`
	QuantityKg  float64 `json:"quantityKg"`
	FilledKg    float64 `json:"filledKg"`
	RemainingKg float64 `json:"remainingKg"`
	Closed      bool    `json:"closed"`
	Harvests    []struct {
		ID         string `json:"id"`
		ApiaryName string `json:"apiaryName"`
	} `json:"harvests"`
	Hives               []map[string]any `json:"hives"`
	WithdrawalConflicts []map[string]any `json:"withdrawalConflicts"`
	WithdrawalAck       *struct {
		ConfirmedAt     string `json:"confirmedAt"`
		Note            string `json:"note"`
		ConfirmedBySelf bool   `json:"confirmedBySelf"`
	} `json:"withdrawalAck"`
	NeedsWithdrawalAck bool `json:"needsWithdrawalAck"`
	Fillings           []struct {
		ID            string  `json:"id"`
		ProductItemID string  `json:"productItemId"`
		JarCount      int     `json:"jarCount"`
		HoneyKg       float64 `json:"honeyKg"`
		BestBefore    string  `json:"bestBefore"`
	} `json:"fillings"`
	StockWarnings []struct {
		ItemID    string  `json:"itemId"`
		Needed    float64 `json:"needed"`
		Available float64 `json:"available"`
	} `json:"stockWarnings"`
}

const (
	fillDate   = "2026-08-01T09:00:00.000Z"
	bestBefore = "2028-08-01T09:00:00.000Z"
)

// honeyEnv is the shared fixture with two completed harvests of Anna at
// H, a lot of both, packaging (glasses in stock, 5 lids) and a jar type of
// 500 g.
type honeyEnv struct {
	*shared
	first, second, lot, jar, glass, lid string
}

// completedHarvest runs a harvest of hive at apiary through weight and
// finish as c.
func (e *env) completedHarvest(c *http.Cookie, apiary, hive, date string) string {
	e.t.Helper()
	body := harvestBody(apiary, map[string]int{hive: 4})
	body["date"] = date
	id := e.create(c, "/api/harvests", body)
	mustStatus(e.t, e.call(c, "PUT", "/api/harvests/"+id+"/weight", map[string]any{"totalWeight": 20}), http.StatusOK)
	mustStatus(e.t, e.call(c, "POST", "/api/harvests/"+id+"/finalize", nil), http.StatusOK)
	return id
}

// packaging is an item of PACKAGING with stock bought as c.
func (e *env) packaging(c *http.Cookie, name string, stock float64) string {
	e.t.Helper()
	id := e.create(c, "/api/inventory/items", map[string]any{"name": name, "category": "PACKAGING", "unit": "pcs"})
	mustStatus(e.t, e.call(c, "POST", "/api/inventory/items/"+id+"/movements", map[string]any{"type": "PURCHASE", "quantity": stock,
		"date": "2026-07-01T10:00:00.000Z"}), http.StatusCreated)
	return id
}

func newHoneyEnv(t *testing.T) *honeyEnv {
	t.Helper()
	h := &honeyEnv{shared: newShared(t)}
	h.first = h.completedHarvest(h.anna, h.a.ID, h.h.ID, "2026-07-15T08:00:00.000Z")
	h.second = h.completedHarvest(h.anna, h.a.ID, h.h.ID, "2026-07-20T08:00:00.000Z")
	h.lot = h.create(h.anna, "/api/honey/lots", map[string]any{"lotNumber": "2026-FT-01", "honeyType": "Frühtracht",
		"harvestDate": "2026-07-20T00:00:00.000Z", "quantityKg": 40, "harvestIds": []string{h.first, h.second}})
	h.glass = h.packaging(h.anna, "Glas 500 g", 100)
	h.lid = h.packaging(h.anna, "Deckel", 5)
	h.jar = h.create(h.anna, "/api/honey/jar-types", map[string]any{"name": "DIB 500 g", "fillWeightG": 500,
		"components": []any{map[string]any{"itemId": h.glass, "quantity": 1}, map[string]any{"itemId": h.lid, "quantity": 1}}})
	return h
}

// fill fills jars of the jar type from the lot as Anna.
func (h *honeyEnv) fill(jars int, more map[string]any) *httptest.ResponseRecorder {
	h.t.Helper()
	body := map[string]any{"date": fillDate, "bestBefore": bestBefore, "lines": []any{map[string]any{"jarTypeId": h.jar, "jarCount": jars}}}
	for k, v := range more {
		body[k] = v
	}
	return h.call(h.anna, "POST", "/api/honey/lots/"+h.lot+"/fillings", body)
}

func (h *honeyEnv) lotOf(c *http.Cookie, id string) lotT {
	h.t.Helper()
	w := h.call(c, "GET", "/api/honey/lots/"+id, nil)
	mustStatus(h.t, w, http.StatusOK)
	var l lotT
	decodeBody(h.t, w, &l)
	return l
}

// TestHoneyLotsAPI: a lot from two own completed harvests marks them;
// a draft, a harvest at an apiary of someone else or in another lot is
// 400; a lot number once per person; the suggestion counts on.
func TestHoneyLotsAPI(t *testing.T) {
	h := newHoneyEnv(t)
	l := h.lotOf(h.anna, h.lot)
	if l.LotNumber != "2026-FT-01" || len(l.Harvests) != 2 || l.Harvests[0].ApiaryName != "Garten am Bach" || len(l.Hives) != 1 ||
		l.RemainingKg != 40 || l.NeedsWithdrawalAck {
		t.Fatalf("lot: %+v", l)
	}
	if hv := h.harvest(h.anna, h.first); hv.Status != "COMPLETED" {
		t.Fatalf("harvest: %+v", hv)
	}
	var hv struct {
		HoneyLotID     *string `json:"honeyLotId"`
		HoneyLotNumber *string `json:"honeyLotNumber"`
	}
	decodeBody(t, h.call(h.anna, "GET", "/api/harvests/"+h.first, nil), &hv)
	if hv.HoneyLotID == nil || *hv.HoneyLotID != h.lot || hv.HoneyLotNumber == nil || *hv.HoneyLotNumber != "2026-FT-01" {
		t.Fatalf("harvest in the lot: %+v", hv)
	}
	suggest := func(c *http.Cookie, honeyType string) string {
		t.Helper()
		w := h.call(c, "GET", "/api/honey/lot-number?"+url.Values{"honeyType": {honeyType}, "harvestDate": {"2026-07-20T08:00:00.000Z"}}.Encode(), nil)
		mustStatus(t, w, http.StatusOK)
		var out struct{ LotNumber, BestBefore string }
		decodeBody(t, w, &out)
		if out.BestBefore != "2028-10-26T12:00:00.000Z" {
			t.Errorf("best-before: %s", out.BestBefore)
		}
		return out.LotNumber
	}
	for _, tc := range []struct {
		c         *http.Cookie
		honeyType string
		want      string
	}{{h.anna, "Frühtracht", "2026-FT-02"}, {h.anna, "Akazie", "2026-AK-01"}, {h.dieter, "Frühtracht", "2026-FT-01"}} {
		if got := suggest(tc.c, tc.honeyType); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.honeyType, got, tc.want)
		}
	}
	draft := h.create(h.anna, "/api/harvests", harvestBody(h.a.ID, map[string]int{h.h.ID: 2}))
	foreign := h.completedHarvest(h.dieter, h.b.ID, h.hb.ID, "2026-07-15T08:00:00.000Z")
	lot := func(number string, harvests ...string) map[string]any {
		harvests = append([]string{}, harvests...)
		return map[string]any{"lotNumber": number, "honeyType": "Frühtracht", "harvestDate": "2026-07-20T00:00:00.000Z", "quantityKg": 10,
			"harvestIds": harvests}
	}
	const refused = "Harvests must be completed, from your own apiaries and in no other lot"
	for _, tc := range []struct {
		name   string
		c      *http.Cookie
		body   any
		status int
		msg    string
	}{
		{"draft", h.anna, lot("A-1", draft), 400, refused},
		{"of another keeper", h.anna, lot("A-1", foreign), 400, refused},
		{"in another lot", h.anna, lot("A-1", h.first), 400, refused},
		{"helper of the apiary", h.bernd, lot("A-1", h.first), 400, refused},
		{"same number", h.anna, lot("2026-FT-01"), 409, "A lot with this number already exists"},
		{"same number of another person", h.dieter, lot("2026-FT-01", foreign), 201, ""},
		{"lot number form", h.anna, lot("-1"), 400, ""},
		{"lot number too long", h.anna, lot(strings.Repeat("1", 41)), 400, ""},
		{"no honey type", h.anna, map[string]any{"lotNumber": "B", "harvestDate": fillDate, "quantityKg": 1}, 400, "honeyType is required"},
		{"quantity", h.anna, map[string]any{"lotNumber": "B", "honeyType": "x", "harvestDate": fillDate, "quantityKg": 100001}, 400, ""},
		{"water", h.anna, map[string]any{"lotNumber": "B", "honeyType": "x", "harvestDate": fillDate, "quantityKg": 1, "waterContent": 9}, 400, ""},
		{"closed", h.anna, map[string]any{"lotNumber": "B", "honeyType": "x", "harvestDate": fillDate, "quantityKg": 1, "closed": true}, 400, ""},
		{"too many harvests", h.anna, lot("B", make([]string, 51)...), 400, "harvestIds must have at most 50 entries"},
		{"unknown field", h.anna, map[string]any{"lotNumber": "B", "honeyType": "x", "harvestDate": fillDate, "quantityKg": 1, "ownerSub": "x"}, 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := h.call(tc.c, "POST", "/api/honey/lots", tc.body)
			mustStatus(t, w, tc.status)
			if tc.msg != "" && message(t, w) != tc.msg {
				t.Errorf("message %q", message(t, w))
			}
		})
	}
	var list []lotT
	decodeBody(t, h.call(h.anna, "GET", "/api/honey/lots?lotNumber=2026-FT-01", nil), &list)
	if len(list) != 1 || list[0].ID != h.lot {
		t.Fatalf("lot by number: %+v", list)
	}
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"closed": true}), http.StatusOK)
	for query, want := range map[string]int{"": 0, "?includeClosed=true": 1, "?lotNumber=2026-FT-01": 1} {
		decodeBody(t, h.call(h.anna, "GET", "/api/honey/lots"+query, nil), &list)
		if len(list) != want {
			t.Errorf("lots%s: %d, want %d", query, len(list), want)
		}
	}
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lots?includeClosed=ja", nil), http.StatusBadRequest)
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lot-number?honeyType=x", nil), http.StatusBadRequest)
}

// TestHoneyFillingAPI: 10 jars of 500 g book +10 jars with lot and
// best-before date on new finished goods and the parts out, with a warning
// for the lids; the lots of the item show it. The refusals of a filling,
// the locks after it, and undoing a filling while its jars are in stock.
func TestHoneyFillingAPI(t *testing.T) {
	h := newHoneyEnv(t)
	w := h.fill(10, nil)
	mustStatus(t, w, http.StatusCreated)
	var l lotT
	decodeBody(t, w, &l)
	if len(l.Fillings) != 1 || l.Fillings[0].JarCount != 10 || l.Fillings[0].HoneyKg != 5 || l.FilledKg != 5 || l.RemainingKg != 35 {
		t.Fatalf("lot after filling: %+v", l)
	}
	if len(l.StockWarnings) != 1 || l.StockWarnings[0].ItemID != h.lid || l.StockWarnings[0].Needed != 10 || l.StockWarnings[0].Available != 5 {
		t.Fatalf("warnings: %+v", l.StockWarnings)
	}
	product := l.Fillings[0].ProductItemID
	var lots []struct {
		LotNumber  string  `json:"lotNumber"`
		ExpiryDate *string `json:"expiryDate"`
		Quantity   float64 `json:"quantity"`
	}
	decodeBody(t, h.call(h.anna, "GET", "/api/inventory/items/"+product+"/lots", nil), &lots)
	if len(lots) != 1 || lots[0].LotNumber != "2026-FT-01" || lots[0].ExpiryDate == nil || *lots[0].ExpiryDate != bestBefore || lots[0].Quantity != 10 {
		t.Fatalf("lots of the finished goods: %+v", lots)
	}
	var items []struct {
		ID        string  `json:"id"`
		Category  string  `json:"category"`
		HoneyType *string `json:"honeyType"`
		JarTypeID *string `json:"jarTypeId"`
		Quantity  float64 `json:"quantity"`
	}
	decodeBody(t, h.call(h.anna, "GET", "/api/inventory/items?category=HONEY", nil), &items)
	if len(items) != 1 || items[0].ID != product || items[0].HoneyType == nil || *items[0].HoneyType != "Frühtracht" || items[0].JarTypeID == nil ||
		*items[0].JarTypeID != h.jar {
		t.Fatalf("finished goods: %+v", items)
	}
	moves := h.movements(h.anna, h.glass)
	if len(moves) != 2 || moves[0].Type != "CONSUMPTION" || moves[0].Quantity != -10 {
		t.Fatalf("glasses: %+v", moves)
	}

	// Refusals of a filling.
	for _, tc := range []struct {
		name string
		w    *httptest.ResponseRecorder
		msg  string
	}{
		{"too much honey", h.fill(73, nil), "Not enough honey left in the lot"},
		{"best-before on the day", h.fill(1, map[string]any{"bestBefore": fillDate}), "The best-before date must follow the filling"},
		{"no lines", h.fill(1, map[string]any{"lines": []any{}}), "lines must have 1 to 10 entries"},
		{"jar count", h.fill(0, nil), "lines[0].jarCount must be a whole number from 1 to 10000"},
		{"unknown jar type", h.fill(1, map[string]any{"lines": []any{map[string]any{"jarTypeId": h.lot, "jarCount": 1}}}), "Unknown or archived container"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, tc.w, http.StatusBadRequest)
			if message(t, tc.w) != tc.msg {
				t.Errorf("message %q", message(t, tc.w))
			}
		})
	}

	// Locks once jars were filled.
	for _, tc := range []struct {
		name, method, path string
		body               any
		status             int
	}{
		{"lot number", "PATCH", "/api/honey/lots/" + h.lot, map[string]any{"lotNumber": "2026-FT-09"}, 400},
		{"honey type", "PATCH", "/api/honey/lots/" + h.lot, map[string]any{"honeyType": "Linde"}, 400},
		{"quantity below the filled honey", "PATCH", "/api/honey/lots/" + h.lot, map[string]any{"quantityKg": 4.8}, 400},
		{"delete lot", "DELETE", "/api/honey/lots/" + h.lot, nil, 409},
		{"fill weight", "PATCH", "/api/honey/jar-types/" + h.jar, map[string]any{"fillWeightG": 250}, 400},
		{"delete jar type", "DELETE", "/api/honey/jar-types/" + h.jar, nil, 409},
		{"reopen harvest", "POST", "/api/harvests/" + h.first + "/reopen", nil, 409},
		{"delete part", "DELETE", "/api/inventory/items/" + h.lid, nil, 409},
		{"delete finished goods", "DELETE", "/api/inventory/items/" + product, nil, 409},
		{"notes still change", "PATCH", "/api/honey/lots/" + h.lot, map[string]any{"notes": "Eimer 2", "lotNumber": "2026-FT-01"}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) { mustStatus(t, h.call(h.anna, tc.method, tc.path, tc.body), tc.status) })
	}
	if msg := message(t, h.call(h.anna, "POST", "/api/harvests/"+h.first+"/reopen", nil)); msg != "harvest_in_lot" {
		t.Errorf("reopen: %q", msg)
	}

	// Finished goods by hand.
	moveOn := func(body map[string]any) *httptest.ResponseRecorder {
		body["date"] = fillDate
		return h.call(h.anna, "POST", "/api/inventory/items/"+product+"/movements", body)
	}
	mustStatus(t, h.call(h.anna, "POST", "/api/inventory/items", map[string]any{"name": "Honig", "category": "HONEY", "unit": "pcs"}), 400)
	mustStatus(t, moveOn(map[string]any{"type": "PURCHASE", "quantity": 1, "lotNumber": "2026-FT-01"}), 400)
	mustStatus(t, moveOn(map[string]any{"type": "ADJUSTMENT", "quantity": -1, "lotNumber": "2026-FT-02"}), 400)
	mustStatus(t, h.call(h.anna, "PATCH", "/api/inventory/items/"+product, map[string]any{"category": "OTHER"}), 400)

	// Undo: all jars in stock, then not.
	w = h.call(h.anna, "DELETE", "/api/honey/fillings/"+l.Fillings[0].ID, nil)
	mustStatus(t, w, http.StatusOK)
	if decodeBody(t, w, &l); len(l.Fillings) != 0 {
		t.Fatalf("lot after undo: %+v", l)
	}
	if n := h.count("stock_movements", "filling_id IS NOT NULL"); n != 0 {
		t.Fatalf("%d movements of the filling left", n)
	}
	if moves := h.movements(h.anna, h.glass); len(moves) != 1 {
		t.Fatalf("glasses after undo: %+v", moves)
	}
	w = h.fill(10, nil)
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &l)
	mustStatus(t, moveOn(map[string]any{"type": "CONSUMPTION", "quantity": 1, "lotNumber": "2026-FT-01"}), http.StatusCreated)
	mustStatus(t, h.call(h.anna, "DELETE", "/api/honey/fillings/"+l.Fillings[0].ID, nil), http.StatusConflict)

	// A closed lot is not filled.
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"closed": true}), http.StatusOK)
	if w := h.fill(1, nil); w.Code != http.StatusBadRequest || message(t, w) != "The lot is closed" {
		t.Fatalf("closed lot: %d %s", w.Code, w.Body.String())
	}
}

// TestHoneyWithdrawalAPI: a lot whose harvest fell into a withdrawal
// period is filled only after a confirmation with a note; a new list of
// harvests takes it back.
func TestHoneyWithdrawalAPI(t *testing.T) {
	h := newHoneyEnv(t)
	product := h.create(h.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	mustStatus(t, h.call(h.anna, "POST", "/api/actions", treatmentBody(h.h.ID, "2026-07-12T10:00:00.000Z",
		map[string]any{"product": "M7", "unit": "ml", "quantity": 20, "productId": product})), http.StatusCreated)
	if l := h.lotOf(h.anna, h.lot); len(l.WithdrawalConflicts) != 1 || !l.NeedsWithdrawalAck || l.WithdrawalAck != nil {
		t.Fatalf("lot with a conflict: %+v", l)
	}
	w := h.fill(1, nil)
	mustStatus(t, w, http.StatusConflict)
	if message(t, w) != "withdrawal_unconfirmed" {
		t.Fatalf("message %q", message(t, w))
	}
	ack := "/api/honey/lots/" + h.lot + "/withdrawal-ack"
	for _, body := range []any{map[string]any{}, map[string]any{"note": "  "}, map[string]any{"note": "a\u202eb"},
		map[string]any{"note": "a\nb"}, map[string]any{"note": strings.Repeat("x", 501)}} {
		mustStatus(t, h.call(h.anna, "POST", ack, body), http.StatusBadRequest)
	}
	mustStatus(t, h.call(h.bernd, "POST", ack, map[string]any{"note": "geprüft"}), http.StatusNotFound)
	w = h.call(h.anna, "POST", ack, map[string]any{"note": " Rückstandsanalyse liegt vor "})
	mustStatus(t, w, http.StatusOK)
	var l lotT
	decodeBody(t, w, &l)
	if l.WithdrawalAck == nil || l.WithdrawalAck.ConfirmedAt != "2026-10-26T12:00:00.000Z" || l.WithdrawalAck.Note != "Rückstandsanalyse liegt vor" ||
		!l.WithdrawalAck.ConfirmedBySelf || l.NeedsWithdrawalAck {
		t.Fatalf("confirmation: %+v", l.WithdrawalAck)
	}
	if n := h.count("honey_lots", "withdrawal_ack_by_sub = ?", anna.sub); n != 1 {
		t.Fatalf("confirmation without the subject: %d", n)
	}
	mustStatus(t, h.fill(1, nil), http.StatusCreated)
	w = h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"harvestIds": []string{h.first}})
	mustStatus(t, w, http.StatusOK)
	if decodeBody(t, w, &l); l.WithdrawalAck != nil || !l.NeedsWithdrawalAck {
		t.Fatalf("after a new list of harvests: %+v", l)
	}
	mustStatus(t, h.fill(1, nil), http.StatusConflict)
	// Without conflicts there is nothing to confirm.
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"harvestIds": []string{h.second}}), http.StatusOK)
	mustStatus(t, h.call(h.anna, "POST", ack, map[string]any{"note": "geprüft"}), http.StatusBadRequest)
}

// TestHoneyTraceAPI: harvests with apiary, hives (one deleted for good as
// the copy of its name without treatments), treatments in the window with
// their conflict, fillings with the jars left.
func TestHoneyTraceAPI(t *testing.T) {
	h := newHoneyEnv(t)
	gone := h.create(h.anna, "/api/hives", map[string]any{"name": "Volk weg", "apiaryId": h.a.ID})
	third := h.completedHarvest(h.anna, h.a.ID, gone, "2026-07-21T08:00:00.000Z")
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/lots/"+h.lot, map[string]any{"harvestIds": []string{h.first, h.second, third}}), http.StatusOK)
	product := h.create(h.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	for _, tc := range []struct{ hive, date, product string }{
		{h.h.ID, "2026-07-12T10:00:00.000Z", product}, // conflict with the first harvest
		{h.h.ID, "2025-06-01T10:00:00.000Z", ""},      // more than 365 days before
		{gone, "2026-07-01T10:00:00.000Z", ""},
	} {
		d := map[string]any{"product": "Ameisensäure", "unit": "ml", "quantity": 20}
		if tc.product != "" {
			d["productId"] = tc.product
		}
		mustStatus(t, h.call(h.anna, "POST", "/api/actions", treatmentBody(tc.hive, tc.date, d)), http.StatusCreated)
	}
	mustStatus(t, h.call(h.anna, "DELETE", "/api/hives/"+gone+"/permanent", nil), http.StatusNoContent)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/lots/"+h.lot+"/withdrawal-ack", map[string]any{"note": "geprüft"}), http.StatusOK)
	mustStatus(t, h.fill(4, nil), http.StatusCreated)
	w := h.call(h.anna, "GET", "/api/honey/lots/"+h.lot+"/trace", nil)
	mustStatus(t, w, http.StatusOK)
	var tr struct {
		Lot        lotT `json:"lot"`
		WindowDays int  `json:"windowDays"`
		Harvests   []struct {
			ID         string `json:"id"`
			Date       string `json:"date"`
			ApiaryName string `json:"apiaryName"`
			Hives      []struct {
				HiveID      *string `json:"hiveId"`
				HiveName    string  `json:"hiveName"`
				Deleted     bool    `json:"deleted"`
				FramesTaken int     `json:"framesTaken"`
				Treatments  []struct {
					Product         string  `json:"product"`
					Date            string  `json:"date"`
					WithdrawalUntil *string `json:"withdrawalUntil"`
					Conflict        bool    `json:"conflict"`
				} `json:"treatments"`
			} `json:"hives"`
		} `json:"harvests"`
		Fillings []struct {
			JarCount   int     `json:"jarCount"`
			BestBefore string  `json:"bestBefore"`
			StockLeft  float64 `json:"stockLeft"`
		} `json:"fillings"`
	}
	decodeBody(t, w, &tr)
	if tr.Lot.ID != h.lot || tr.WindowDays != 365 || len(tr.Harvests) != 3 || tr.Harvests[0].ApiaryName != "Garten am Bach" {
		t.Fatalf("trace: %s", w.Body.String())
	}
	first := tr.Harvests[0].Hives
	if len(first) != 1 || first[0].HiveName != "Volk 1" || first[0].Deleted || first[0].FramesTaken != 4 || len(first[0].Treatments) != 1 ||
		!first[0].Treatments[0].Conflict || first[0].Treatments[0].WithdrawalUntil == nil {
		t.Fatalf("hive of the first harvest: %+v", first)
	}
	// Eight days later the period of 7 days is over.
	if second := tr.Harvests[1].Hives; len(second[0].Treatments) != 1 || second[0].Treatments[0].Conflict {
		t.Fatalf("hive of the second harvest: %+v", second)
	}
	if third := tr.Harvests[2].Hives; len(third) != 1 || third[0].HiveID != nil || !third[0].Deleted || third[0].HiveName != "Volk weg" ||
		len(third[0].Treatments) != 0 {
		t.Fatalf("deleted hive: %+v", third)
	}
	if len(tr.Fillings) != 1 || tr.Fillings[0].JarCount != 4 || tr.Fillings[0].StockLeft != 4 || tr.Fillings[0].BestBefore != bestBefore {
		t.Fatalf("fillings: %+v", tr.Fillings)
	}
	if strings.Contains(w.Body.String(), anna.sub) {
		t.Errorf("trace names the subject: %s", w.Body.String())
	}
}

// TestHoneyJarTypesAPI: the rules of a jar type at the API.
func TestHoneyJarTypesAPI(t *testing.T) {
	h := newHoneyEnv(t)
	feed := h.create(h.anna, "/api/inventory/items", map[string]any{"name": "Sirup", "category": "FEED", "unit": "g"})
	theirs := h.packaging(h.dieter, "Fremdglas", 10)
	jar := func(more map[string]any) map[string]any {
		b := map[string]any{"name": "250 g", "fillWeightG": 250}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	part := func(id string, q float64) []any { return []any{map[string]any{"itemId": id, "quantity": q}} }
	for _, tc := range []struct {
		name   string
		body   any
		status int
	}{
		{"fill weight low", jar(map[string]any{"fillWeightG": 9}), 400},
		{"fill weight not whole", jar(map[string]any{"fillWeightG": 250.5}), 400},
		{"no name", map[string]any{"fillWeightG": 250}, 400},
		{"name too long", jar(map[string]any{"name": strings.Repeat("x", 61)}), 400},
		{"part of feed", jar(map[string]any{"components": part(feed, 1)}), 400},
		{"part of another person", jar(map[string]any{"components": part(theirs, 1)}), 400},
		{"quantity 0", jar(map[string]any{"components": part(h.glass, 0)}), 400},
		{"quantity too large", jar(map[string]any{"components": part(h.glass, 1001)}), 400},
		{"archived", jar(map[string]any{"archived": true}), 400},
		{"same name", jar(map[string]any{"name": "DIB 500 g"}), 409},
		{"ok", jar(map[string]any{"components": part(h.glass, 1)}), 201},
	} {
		t.Run(tc.name, func(t *testing.T) { mustStatus(t, h.call(h.anna, "POST", "/api/honey/jar-types", tc.body), tc.status) })
	}
	var list []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		InUse      bool   `json:"inUse"`
		Components []struct {
			ItemName string `json:"itemName"`
			Unit     string `json:"unit"`
		} `json:"components"`
	}
	decodeBody(t, h.call(h.anna, "GET", "/api/honey/jar-types", nil), &list)
	if len(list) != 2 || list[0].Name != "DIB 500 g" || len(list[0].Components) != 2 || list[0].Components[0].ItemName != "Deckel" || list[0].InUse {
		t.Fatalf("jar types: %+v", list)
	}
	mustStatus(t, h.call(h.anna, "PATCH", "/api/honey/jar-types/"+list[1].ID, map[string]any{"archived": true, "components": []any{}}), http.StatusOK)
	mustStatus(t, h.call(h.anna, "DELETE", "/api/honey/jar-types/"+list[1].ID, nil), http.StatusNoContent)
	mustStatus(t, h.call(h.anna, "DELETE", "/api/inventory/items/"+h.lid, nil), http.StatusConflict)
}

// foreignOrigin is call with the Origin of another site.
func (e *env) foreignOrigin(c *http.Cookie, method, path string, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.AddCookie(c)
	r.Header.Set("Origin", "https://evil.example")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return e.do(r)
}

// TestHoneyRoles: every route of honey for the keeper; helpers of the
// apiary (EDITOR, VIEWER) and a stranger get 404 for her lot, jar type,
// filling, labels, trace page and CSV; a session with only the read right and a guest with only the
// right to help get 403, also for GET; a write from another site 403.
func TestHoneyRoles(t *testing.T) {
	h := newHoneyEnv(t)
	cl, ct := h.signIn(lena), h.signIn(tom)
	product := h.create(h.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	mustStatus(t, h.call(h.anna, "POST", "/api/actions", treatmentBody(h.h.ID, "2026-07-12T10:00:00.000Z",
		map[string]any{"product": "M7", "unit": "ml", "quantity": 20, "productId": product})), http.StatusCreated)
	lot, jar := "/api/honey/lots/"+h.lot, "/api/honey/jar-types/"+h.jar

	// The keeper, route by route.
	steps := []struct {
		method, path string
		body         any
		status       int
	}{
		{"GET", "/api/honey/lots", nil, 200},
		{"GET", lot, nil, 200},
		{"PATCH", lot, map[string]any{"container": "Eimer 1"}, 200},
		{"POST", lot + "/withdrawal-ack", map[string]any{"note": "geprüft"}, 200},
		{"GET", "/api/honey/lot-number?honeyType=Linde&harvestDate=2026-07-20T08:00:00.000Z", nil, 200},
		{"GET", "/api/honey/jar-types", nil, 200},
		{"PATCH", jar, map[string]any{"name": "DIB 500"}, 200},
		{"POST", lot + "/fillings", map[string]any{"date": fillDate, "bestBefore": bestBefore,
			"lines": []any{map[string]any{"jarTypeId": h.jar, "jarCount": 2}}}, 201},
		{"GET", lot + "/trace", nil, 200},
	}
	for _, s := range steps {
		mustStatus(t, h.call(h.anna, s.method, s.path, s.body), s.status)
	}
	l := h.lotOf(h.anna, h.lot)
	filling := "/api/honey/fillings/" + l.Fillings[0].ID
	labels := lot + "/labels?filling=" + l.Fillings[0].ID
	for _, path := range []string{labels, lot + "/trace/print", lot + "/trace/csv"} {
		mustStatus(t, h.call(h.anna, "GET", path, nil), http.StatusOK)
	}

	routes := []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/honey/lots", nil},
		{"POST", "/api/honey/lots", map[string]any{"lotNumber": "X", "honeyType": "x", "harvestDate": fillDate, "quantityKg": 1}},
		{"GET", lot, nil},
		{"PATCH", lot, map[string]any{"notes": "x"}},
		{"DELETE", lot, nil},
		{"POST", lot + "/withdrawal-ack", map[string]any{"note": "x"}},
		{"GET", lot + "/trace", nil},
		{"GET", lot + "/trace/print", nil},
		{"GET", lot + "/trace/csv", nil},
		{"GET", labels, nil},
		{"POST", lot + "/fillings", map[string]any{"date": fillDate, "bestBefore": bestBefore,
			"lines": []any{map[string]any{"jarTypeId": h.jar, "jarCount": 1}}}},
		{"DELETE", filling, nil},
		{"GET", "/api/honey/lot-number?honeyType=x&harvestDate=" + fillDate, nil},
		{"GET", "/api/honey/jar-types", nil},
		{"POST", "/api/honey/jar-types", map[string]any{"name": "x", "fillWeightG": 100}},
		{"PATCH", jar, map[string]any{"name": "x"}},
		{"DELETE", jar, nil},
	}
	ownOnes := map[string]bool{lot: true, lot + "/withdrawal-ack": true, lot + "/trace": true, lot + "/fillings": true, filling: true, jar: true,
		lot + "/trace/print": true, lot + "/trace/csv": true, labels: true}
	for _, u := range []struct {
		name string
		c    *http.Cookie
	}{{"editor", h.bernd}, {"viewer", h.clara}, {"stranger", h.dieter}} {
		for _, r := range routes {
			if !ownOnes[r.path] {
				continue
			}
			t.Run(u.name+" "+r.method+" "+r.path, func(t *testing.T) {
				w := h.call(u.c, r.method, r.path, r.body)
				mustStatus(t, w, http.StatusNotFound)
				if message(t, w) != "Not Found" {
					t.Errorf("message %q", message(t, w))
				}
			})
		}
		var list []lotT
		decodeBody(t, h.call(u.c, "GET", "/api/honey/lots?includeClosed=true", nil), &list)
		if len(list) != 0 {
			t.Errorf("%s sees lots: %+v", u.name, list)
		}
	}
	for _, u := range []struct {
		name string
		c    *http.Cookie
	}{{"read only", cl}, {"guest", ct}} {
		for _, r := range routes {
			t.Run(u.name+" "+r.method+" "+r.path, func(t *testing.T) {
				mustStatus(t, h.call(u.c, r.method, r.path, r.body), http.StatusForbidden)
			})
		}
	}
	for _, r := range routes {
		if r.method == "GET" {
			continue
		}
		t.Run("foreign origin "+r.method+" "+r.path, func(t *testing.T) {
			body := ""
			if r.body != nil {
				body = `{}`
			}
			mustStatus(t, h.foreignOrigin(h.anna, r.method, r.path, body), http.StatusForbidden)
		})
	}
	// Nothing changed; the keeper finishes the round.
	if l := h.lotOf(h.anna, h.lot); len(l.Fillings) != 1 || l.Closed {
		t.Fatalf("lot after the refusals: %+v", l)
	}
	for _, s := range []struct {
		method, path string
		body         any
		status       int
	}{
		{"DELETE", filling, nil, 200},
		{"DELETE", lot, nil, 204},
		{"POST", "/api/honey/jar-types", map[string]any{"name": "Klein", "fillWeightG": 250}, 201},
		{"POST", "/api/honey/lots", map[string]any{"lotNumber": "2026-FT-01", "honeyType": "x", "harvestDate": fillDate, "quantityKg": 1}, 201},
	} {
		mustStatus(t, h.call(h.anna, s.method, s.path, s.body), s.status)
	}
	if n := h.count("jar_types", "1 = 1"); n != 2 {
		t.Fatalf("%d jar types", n)
	}
	mustStatus(t, h.call(h.anna, "DELETE", jar, nil), http.StatusNoContent)
}

// foreignKeyCheck counts the rows of PRAGMA foreign_key_check.
func (e *env) foreignKeyCheck() int {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.dbPath)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n
}

// TestHoneyExportErase: the export holds lots with confirmation and
// fillings, jar types with parts, the new fields of items, movements and
// harvests; /vos/erase takes them, the held medicine record stays.
func TestHoneyExportErase(t *testing.T) {
	h := newHoneyEnv(t)
	medicine := h.create(h.anna, "/api/inventory/items", map[string]any{"name": "Oxalsäure", "category": "TREATMENT", "unit": "ml"})
	mustStatus(t, h.call(h.anna, "POST", "/api/inventory/items/"+medicine+"/movements", map[string]any{"type": "PURCHASE", "quantity": 100,
		"date": "2026-07-01T10:00:00.000Z", "supplier": "Apotheke", "lotNumber": "OX-1"}), http.StatusCreated)
	product := h.create(h.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	mustStatus(t, h.call(h.anna, "POST", "/api/actions", treatmentBody(h.h.ID, "2026-07-12T10:00:00.000Z",
		map[string]any{"product": "M7", "unit": "ml", "quantity": 20, "productId": product})), http.StatusCreated)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/lots/"+h.lot+"/withdrawal-ack", map[string]any{"note": "geprüft"}), http.StatusOK)
	mustStatus(t, h.fill(3, map[string]any{"note": "erste Gläser"}), http.StatusCreated)
	other := h.create(h.dieter, "/api/honey/jar-types", map[string]any{"name": "Fremd", "fillWeightG": 250})

	var ex struct {
		Apiaries []struct {
			Harvests []struct {
				ID         string  `json:"id"`
				HoneyLotID *string `json:"honeyLotId"`
			} `json:"harvests"`
		} `json:"apiaries"`
		StockItems []struct {
			Category  string  `json:"category"`
			HoneyType *string `json:"honeyType"`
			JarTypeID *string `json:"jarTypeId"`
			Movements []struct {
				FillingID        *string `json:"fillingId"`
				CreatedBySubject bool    `json:"createdBySubject"`
			} `json:"movements"`
		} `json:"stockItems"`
		HoneyLots []struct {
			ID            string   `json:"id"`
			LotNumber     string   `json:"lotNumber"`
			HarvestIDs    []string `json:"harvestIds"`
			WithdrawalAck *struct {
				Note               string `json:"note"`
				ConfirmedBySubject bool   `json:"confirmedBySubject"`
			} `json:"withdrawalAck"`
			Fillings []struct {
				JarCount         int     `json:"jarCount"`
				Note             *string `json:"note"`
				CreatedBySubject bool    `json:"createdBySubject"`
			} `json:"fillings"`
		} `json:"honeyLots"`
		JarTypes []struct {
			ID         string `json:"id"`
			Components []struct {
				ItemID   string  `json:"itemId"`
				Quantity float64 `json:"quantity"`
			} `json:"components"`
		} `json:"jarTypes"`
	}
	w := h.vosExport(anna.sub)
	decodeBody(t, w, &ex)
	if len(ex.HoneyLots) != 1 || ex.HoneyLots[0].LotNumber != "2026-FT-01" || len(ex.HoneyLots[0].HarvestIDs) != 2 ||
		ex.HoneyLots[0].WithdrawalAck == nil || !ex.HoneyLots[0].WithdrawalAck.ConfirmedBySubject || len(ex.HoneyLots[0].Fillings) != 1 ||
		ex.HoneyLots[0].Fillings[0].JarCount != 3 || !ex.HoneyLots[0].Fillings[0].CreatedBySubject {
		t.Fatalf("lots: %+v", ex.HoneyLots)
	}
	if len(ex.JarTypes) != 1 || ex.JarTypes[0].ID != h.jar || len(ex.JarTypes[0].Components) != 2 {
		t.Fatalf("jar types: %+v", ex.JarTypes)
	}
	inLot := 0
	for _, hv := range ex.Apiaries[0].Harvests {
		if hv.HoneyLotID != nil && *hv.HoneyLotID == h.lot {
			inLot++
		}
	}
	if inLot != 2 {
		t.Fatalf("harvests in the lot: %+v", ex.Apiaries[0].Harvests)
	}
	honey, filled := 0, 0
	for _, it := range ex.StockItems {
		if it.Category == "HONEY" && it.HoneyType != nil && it.JarTypeID != nil {
			honey++
		}
		for _, m := range it.Movements {
			if m.FillingID != nil && m.CreatedBySubject {
				filled++
			}
		}
	}
	if honey != 1 || filled != 3 {
		t.Fatalf("finished goods %d, movements of the filling %d", honey, filled)
	}
	var theirs struct {
		HoneyLots []any `json:"honeyLots"`
		JarTypes  []any `json:"jarTypes"`
	}
	decodeBody(t, h.vosExport(dieter.sub), &theirs)
	if len(theirs.HoneyLots) != 0 || len(theirs.JarTypes) != 1 {
		t.Fatalf("export of Dieter: %+v", theirs)
	}

	w = h.vosCall("POST", "/vos/erase?subject="+anna.sub)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"retained":["medicine_record_holds"]`) {
		t.Fatalf("erase: %s", w.Body.String())
	}
	for table, where := range map[string]string{"honey_lots": "1 = 1", "honey_fillings": "1 = 1", "jar_type_parts": "1 = 1",
		"jar_types": "owner_sub = '" + anna.sub + "'", "stock_items": "owner_sub = '" + anna.sub + "'", "stock_movements": "filling_id IS NOT NULL"} {
		if n := h.count(table, where); n != 0 {
			t.Errorf("%s: %d rows left", table, n)
		}
	}
	if n := h.count("medicine_record_holds", "1 = 1"); n == 0 {
		t.Errorf("the medicine record is not held")
	}
	if n := h.count("jar_types", "id = ?", other); n != 1 {
		t.Errorf("jar type of Dieter: %d", n)
	}
	if n := h.foreignKeyCheck(); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}

// TestRecordsHoney: /vos/records names lots, fillings and jar types.
func TestRecordsHoney(t *testing.T) {
	e := newEnv(t)
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	var out struct {
		Records []struct {
			ID        string `json:"id"`
			Purpose   struct{ De string }
			Retention struct{ De string }
		} `json:"records"`
	}
	decodeBody(t, w, &out)
	want := map[string]bool{"honey_lots": true, "honey_fillings": true, "jar_types": true, "jar_type_parts": true}
	for _, r := range out.Records {
		if !want[r.ID] {
			continue
		}
		delete(want, r.ID)
		if !strings.Contains(r.Purpose.De, "Rückverfolgung") || !strings.Contains(r.Retention.De, "/vos/erase") && r.ID != "jar_type_parts" {
			t.Errorf("record %s: %+v", r.ID, r)
		}
	}
	if len(want) != 0 {
		t.Errorf("records missing: %v", want)
	}
}

// TestHoneyLogs: lot numbers, honey types, quantities and notes never
// reach the log, also of refused calls.
func TestHoneyLogs(t *testing.T) {
	h := newHoneyEnv(t)
	body := map[string]any{"lotNumber": "LOS-ZZ-77", "honeyType": "Kornblumenhonig", "harvestDate": fillDate, "quantityKg": 37.37,
		"notes": "Geheimnotiz", "container": "Hobbock Blau"}
	lot := h.create(h.anna, "/api/honey/lots", body)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/lots", body), http.StatusConflict)
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lots?lotNumber=LOS-ZZ-77", nil), http.StatusOK)
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lot-number?honeyType=Kornblumenhonig&harvestDate="+fillDate, nil), http.StatusOK)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/lots/"+lot+"/withdrawal-ack", map[string]any{"note": "Analysebefund"}), http.StatusBadRequest)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/lots/"+lot+"/fillings", map[string]any{"date": fillDate, "bestBefore": bestBefore,
		"note": "Etikettnotiz", "lines": []any{map[string]any{"jarTypeId": h.jar, "jarCount": 7}}}), http.StatusCreated)
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lots/"+lot+"/trace", nil), http.StatusOK)
	for _, kind := range []string{"print", "csv"} {
		mustStatus(t, h.call(h.anna, "GET", "/api/honey/lots/"+lot+"/trace/"+kind, nil), http.StatusOK)
	}
	filling := h.lotOf(h.anna, lot).Fillings[0].ID
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lots/"+lot+"/labels?filling="+filling+"&origin=Ostland&extra=Zusatzwort", nil), http.StatusOK)
	mustStatus(t, h.call(h.anna, "GET", "/api/honey/lots/"+lot+"/labels?filling="+filling+"&origin=Ost%E2%80%AEland", nil), http.StatusBadRequest)
	mustStatus(t, h.call(h.anna, "POST", "/api/honey/jar-types", map[string]any{"name": "Sechseckglas", "fillWeightG": 333}), http.StatusCreated)
	logs := h.logs.String()
	if !strings.Contains(logs, "/api/honey/lots/{id}/fillings") {
		t.Fatalf("no log lines: %s", logs)
	}
	for _, word := range []string{"LOS-ZZ-77", "Kornblumenhonig", "37.37", "Geheimnotiz", "Hobbock", "Analysebefund", "Etikettnotiz",
		"Sechseckglas", "333", "Ostland", "Zusatzwort", "Anna Imkerin", anna.sub, lot} {
		if strings.Contains(logs, word) {
			t.Errorf("the log holds %q", word)
		}
	}
}
