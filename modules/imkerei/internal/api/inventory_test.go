package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// medicine is Anna's item "Oxalsäure" in ml that counts her product of
// that name, at her apiary with a hive shared with Bernd (EDITOR).
type medicine struct {
	*env
	anna, bernd   *http.Cookie
	apiary, hive  string
	product, item string
	purchase      map[string]any
	from, to      string
}

func newMedicine(t *testing.T) *medicine {
	t.Helper()
	m := &medicine{env: newEnv(t), from: year2026From, to: year2026To}
	m.anna, m.bernd = m.signIn(withRecords(anna)), m.signIn(withRecords(bernd))
	m.apiary = m.create(m.anna, "/api/apiaries", map[string]any{"name": "Garten"})
	m.hive = m.create(m.anna, "/api/hives", map[string]any{"name": "Volk", "apiaryId": m.apiary})
	mustStatus(t, m.call(m.anna, "POST", "/api/apiaries/"+m.apiary+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}),
		http.StatusCreated)
	m.product = m.create(m.anna, "/api/treatment-products", map[string]any{"name": "Oxalsäure", "physicalForm": "LIQUID",
		"withdrawalPeriodDays": 3})
	m.item = m.create(m.anna, "/api/inventory/items", map[string]any{"name": "Oxalsäure", "category": "TREATMENT", "unit": "ml",
		"treatmentProductId": m.product})
	m.purchase = map[string]any{"type": "PURCHASE", "quantity": 100, "date": "2026-09-01T10:00:00.000Z", "supplier": "Apotheke",
		"lotNumber": "L1"}
	return m
}

// TestInventoryRules: the rules of items and movements, and items belong
// to their person only.
func TestInventoryRules(t *testing.T) {
	m := newMedicine(t)
	const secret = "Geheimlieferant "
	items := "/api/inventory/items"
	moves := items + "/" + m.item + "/movements"
	purchase := func(more map[string]any) map[string]any {
		b := map[string]any{"type": "PURCHASE", "quantity": 10, "date": "2026-09-01T10:00:00.000Z", "supplier": secret, "lotNumber": secret}
		for k, v := range more {
			if v == nil {
				delete(b, k)
			} else {
				b[k] = v
			}
		}
		return b
	}
	item := func(more map[string]any) map[string]any {
		b := map[string]any{"name": secret, "category": "TREATMENT", "unit": "ml"}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	cases := []struct {
		name, method, path string
		body               any
		status             int
		msg                string
	}{
		{"purchase without supplier", "POST", moves, purchase(map[string]any{"supplier": nil}), 400, "A treatment purchase needs a supplier and a lot number"},
		{"purchase with blank supplier", "POST", moves, purchase(map[string]any{"supplier": "  "}), 400, "A treatment purchase needs a supplier and a lot number"},
		{"purchase without lot", "POST", moves, purchase(map[string]any{"lotNumber": nil}), 400, "A treatment purchase needs a supplier and a lot number"},
		{"purchase of 0", "POST", moves, purchase(map[string]any{"quantity": 0}), 400, "A purchase or consumption needs a positive quantity, an adjustment a non-zero one"},
		{"purchase negative", "POST", moves, purchase(map[string]any{"quantity": -1}), 400, "A purchase or consumption needs a positive quantity, an adjustment a non-zero one"},
		{"adjustment of 0", "POST", moves, map[string]any{"type": "ADJUSTMENT", "quantity": 0, "date": "2026-09-01T10:00:00.000Z"}, 400,
			"A purchase or consumption needs a positive quantity, an adjustment a non-zero one"},
		{"consumption of a medicine by hand", "POST", moves, purchase(map[string]any{"type": "CONSUMPTION"}), 400,
			"Consumption of a veterinary medicine comes from treatments only"},
		{"production", "POST", moves, purchase(map[string]any{"type": "PRODUCTION"}), 400, "type must be one of PURCHASE, CONSUMPTION, ADJUSTMENT"},
		{"no date", "POST", moves, purchase(map[string]any{"date": nil}), 400, "date is required"},
		{"date", "POST", moves, purchase(map[string]any{"date": "1.9.2026"}), 400, "date must be an ISO 8601 date-time"},
		{"expiry", "POST", moves, purchase(map[string]any{"expiryDate": "bald"}), 400, "expiryDate must be an ISO 8601 date-time"},
		{"supplier too long", "POST", moves, purchase(map[string]any{"supplier": strings.Repeat(secret, 13)}), 400, "supplier is too long"},
		{"lot too long", "POST", moves, purchase(map[string]any{"lotNumber": strings.Repeat(secret, 7)}), 400, "lotNumber is too long"},
		{"price", "POST", moves, purchase(map[string]any{"totalPrice": -1}), 400, "totalPrice is out of range"},
		{"note too long", "POST", moves, purchase(map[string]any{"note": strings.Repeat(secret, 70)}), 400, "note is too long"},
		{"quantity too large", "POST", moves, purchase(map[string]any{"quantity": 2e9}), 400, "quantity is out of range"},
		{"movement unknown field", "POST", moves, purchase(map[string]any{"createdBy": anna.sub}), 400, ""},
		{"category HONEY", "POST", items, item(map[string]any{"category": "HONEY"}), 400, "HONEY items come from fillings only"},
		{"material to HONEY", "PATCH", items + "/" + m.item, map[string]any{"category": "HONEY"}, 400, "HONEY items come from fillings only"},
		{"category unknown", "POST", items, item(map[string]any{"category": "EQUIPMENT"}), 400,
			"category must be one of FEED, TREATMENT, SUPPLIES, PACKAGING, OTHER"},
		{"feed type of a medicine", "POST", items, item(map[string]any{"feedTypeId": "SYRUP_1_1"}), 400, "feedTypeId needs the category FEED"},
		{"unknown feed type", "POST", items, item(map[string]any{"category": "FEED", "feedTypeId": "Geheim"}), 400, "Unknown feed type"},
		{"product of material", "POST", items, item(map[string]any{"category": "SUPPLIES", "treatmentProductId": m.product}), 400,
			"treatmentProductId, catalogId and withdrawalPeriodDays need the category TREATMENT"},
		{"catalog of material", "POST", items, item(map[string]any{"category": "OTHER", "catalogId": "oxybee"}), 400,
			"treatmentProductId, catalogId and withdrawalPeriodDays need the category TREATMENT"},
		{"medicine to material", "PATCH", items + "/" + m.item, map[string]any{"category": "SUPPLIES"}, 400,
			"The category cannot change from or to TREATMENT"},
		{"filter unknown", "GET", items + "?category=geheim", nil, 400, "category must be one of FEED, TREATMENT, SUPPLIES, PACKAGING, OTHER"},
		{"sale price", "POST", items, item(map[string]any{"salePriceGross": 5}), 400, "salePriceGross is not supported yet"},
		{"vat", "PATCH", items + "/" + m.item, map[string]any{"vatRate": 7}, 400, "vatRate is not supported yet"},
		{"withdrawal without catalog", "POST", items, item(map[string]any{"withdrawalPeriodDays": 3}), 400,
			"A withdrawal period can only be set for catalog medicines"},
		{"withdrawal without catalog on change", "PATCH", items + "/" + m.item, map[string]any{"withdrawalPeriodDays": 3}, 400,
			"A withdrawal period can only be set for catalog medicines"},
		{"unknown catalog", "POST", items, item(map[string]any{"catalogId": "geheim"}), 400, "Unknown veterinary medicine"},
		{"unknown product", "POST", items, item(map[string]any{"treatmentProductId": store.NewUUID()}), 400, "Unknown treatment product"},
		{"unit", "POST", items, item(map[string]any{"unit": "kg"}), 400, "unit must be one of g, ml, pcs"},
		{"no name", "POST", items, map[string]any{"category": "TREATMENT", "unit": "ml"}, 400, "name is required"},
		{"name blank", "POST", items, item(map[string]any{"name": "  "}), 400, "name must have 1 to 100 characters"},
		{"same name", "POST", items, item(map[string]any{"name": " Oxalsäure "}), 409,
			"An item with this name, feed type or treatment product already exists"},
		{"same product", "POST", items, item(map[string]any{"treatmentProductId": m.product}), 409,
			"An item with this name, feed type or treatment product already exists"},
		{"unit on change", "PATCH", items + "/" + m.item, map[string]any{"unit": "g"}, 400, ""},
		{"archived null", "PATCH", items + "/" + m.item, map[string]any{"archived": nil}, 400, "archived must not be null"},
		{"include archived", "GET", items + "?includeArchived=ja", nil, 400, "includeArchived must be true or false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := m.call(m.anna, tc.method, tc.path, tc.body)
			mustStatus(t, w, tc.status)
			if tc.msg != "" && message(t, w) != tc.msg {
				t.Errorf("message %q", message(t, w))
			}
			if strings.Contains(w.Body.String(), "Geheim") {
				t.Errorf("the error repeats a value: %s", w.Body.String())
			}
		})
	}
	if n := m.count("stock_movements", "1 = 1"); n != 0 {
		t.Fatalf("%d movements after refused requests", n)
	}
	// The item of someone else is 404, every way.
	for _, r := range []struct{ method, path string }{
		{"PATCH", items + "/" + m.item}, {"DELETE", items + "/" + m.item}, {"GET", moves}, {"POST", moves}, {"GET", items + "/" + m.item + "/lots"},
	} {
		var body any
		if r.method != "GET" && r.method != "DELETE" {
			body = m.purchase
			if r.method == "PATCH" {
				body = map[string]any{"name": "meins"}
			}
		}
		mustStatus(t, m.call(m.bernd, r.method, r.path, body), http.StatusNotFound)
	}
	var list []itemJSON
	decodeBody(t, m.call(m.bernd, "GET", items, nil), &list)
	if len(list) != 0 {
		t.Errorf("Bernd lists: %+v", list)
	}
	// An item with movements stays; archived it books no more.
	mustStatus(t, m.call(m.anna, "POST", moves, m.purchase), http.StatusCreated)
	mustFail(t, m.call(m.anna, "DELETE", items+"/"+m.item, nil), http.StatusConflict, "Item has stock movements; archive it instead of deleting it")
	w := m.call(m.anna, "PATCH", items+"/"+m.item, map[string]any{"archived": true, "notes": "leer"})
	mustStatus(t, w, http.StatusOK)
	var it itemJSON
	decodeBody(t, w, &it)
	if !it.Archived || it.TreatmentProductID != nil || it.Quantity != 100 {
		t.Fatalf("archived: %s", w.Body.String())
	}
	mustFail(t, m.call(m.anna, "POST", moves, m.purchase), http.StatusBadRequest, "Item is archived")
	if decodeBody(t, m.call(m.anna, "GET", items, nil), &list); len(list) != 0 {
		t.Errorf("archived item listed: %+v", list)
	}
	if decodeBody(t, m.call(m.anna, "GET", items+"?includeArchived=true", nil), &list); len(list) != 1 {
		t.Errorf("archived item not listed: %+v", list)
	}
	// Without movements an item goes.
	x := m.create(m.anna, items, map[string]any{"name": "Leer", "category": "TREATMENT", "unit": "pcs"})
	mustStatus(t, m.call(m.anna, "DELETE", items+"/"+x, nil), http.StatusNoContent)
	mustStatus(t, m.call(m.anna, "DELETE", items+"/"+x, nil), http.StatusNotFound)
}

// TestStockQuantityBound: quantities of movements (both ways) and the
// minimum stock may reach 1e9 exactly, not more.
func TestStockQuantityBound(t *testing.T) {
	m := newMedicine(t)
	items := "/api/inventory/items"
	moves := items + "/" + m.item + "/movements"
	purchase := func(q float64) map[string]any {
		b := map[string]any{}
		for k, v := range m.purchase {
			b[k] = v
		}
		b["quantity"] = q
		return b
	}
	adjustment := func(q float64) map[string]any {
		return map[string]any{"type": "ADJUSTMENT", "quantity": q, "date": "2026-09-02T10:00:00.000Z"}
	}
	for _, tc := range []struct {
		name, method, path string
		body               map[string]any
		status             int
		msg                string
	}{
		{"purchase above", "POST", moves, purchase(1e9 + 1), 400, "quantity is out of range"},
		{"purchase at bound", "POST", moves, purchase(1e9), 201, ""},
		{"adjustment above", "POST", moves, adjustment(1e9 + 1), 400, "quantity is out of range"},
		{"adjustment below", "POST", moves, adjustment(-1e9 - 1), 400, "quantity is out of range"},
		{"adjustment at bound", "POST", moves, adjustment(-1e9), 201, ""},
		{"minimum above", "PATCH", items + "/" + m.item, map[string]any{"minQuantity": 1e9 + 1}, 400, "minQuantity is out of range"},
		{"minimum at bound", "PATCH", items + "/" + m.item, map[string]any{"minQuantity": 1e9}, 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := m.call(m.anna, tc.method, tc.path, tc.body)
			mustStatus(t, w, tc.status)
			if tc.msg != "" && message(t, w) != tc.msg {
				t.Errorf("message %q", message(t, w))
			}
		})
	}
	if n := m.count("stock_movements", "1 = 1"); n != 2 {
		t.Errorf("%d movements, want 2", n)
	}
}

// TestCatalogItems: a catalog medicine brings its own product, once per
// person, with the unit of the catalog; its withdrawal period goes to it.
func TestCatalogItems(t *testing.T) {
	m := newMedicine(t)
	items := "/api/inventory/items"
	body := map[string]any{"name": "Formicpro", "category": "TREATMENT", "unit": "ml", "catalogId": "formicpro", "withdrawalPeriodDays": 0}
	w := m.call(m.anna, "POST", items, body)
	mustStatus(t, w, http.StatusCreated)
	var first itemJSON
	decodeBody(t, w, &first)
	if first.Unit != "pcs" || first.TreatmentProductID == nil || first.WithdrawalPeriodDays == nil || *first.WithdrawalPeriodDays != 0 {
		t.Fatalf("catalog item: %s", w.Body.String())
	}
	// A second item of the medicine would count the same product.
	body["name"] = "Formicpro 2"
	mustFail(t, m.call(m.anna, "POST", items, body), http.StatusConflict, "An item with this name, feed type or treatment product already exists")
	mustFail(t, m.call(m.anna, "PATCH", items+"/"+first.ID, map[string]any{"treatmentProductId": m.product}), http.StatusBadRequest,
		"The product of a catalog medicine cannot be changed")
	w = m.call(m.anna, "PATCH", items+"/"+first.ID, map[string]any{"withdrawalPeriodDays": 14})
	mustStatus(t, w, http.StatusOK)
	var changed itemJSON
	decodeBody(t, w, &changed)
	if *changed.WithdrawalPeriodDays != 14 {
		t.Errorf("withdrawal period: %s", w.Body.String())
	}
	mustStatus(t, m.call(m.anna, "DELETE", items+"/"+first.ID, nil), http.StatusNoContent)
	delete(body, "withdrawalPeriodDays")
	w = m.call(m.anna, "POST", items, body)
	mustStatus(t, w, http.StatusCreated)
	var second itemJSON
	decodeBody(t, w, &second)
	if *second.TreatmentProductID != *first.TreatmentProductID || *second.WithdrawalPeriodDays != 14 {
		t.Errorf("second item of the medicine: %s", w.Body.String())
	}
	if n := m.count("treatment_products", "name = 'Formicpro 68,2 g'"); n != 1 {
		t.Errorf("%d products of the medicine", n)
	}
	// Bernd gets a product of his own.
	w = m.call(m.bernd, "POST", items, body)
	mustStatus(t, w, http.StatusCreated)
	var his itemJSON
	decodeBody(t, w, &his)
	if *his.TreatmentProductID == *first.TreatmentProductID || his.WithdrawalPeriodDays != nil {
		t.Errorf("Bernd's item: %s", w.Body.String())
	}
}

// TestRestoreCatalogItem: restoring an archived catalog item links its
// product again, so treatments book on it; while another item holds the
// product it stays archived (409), and someone else's item is 404.
func TestRestoreCatalogItem(t *testing.T) {
	items := "/api/inventory/items"
	for _, tc := range []struct {
		name   string
		taken  bool
		bernd  bool
		status int
	}{
		{name: "restored", status: http.StatusOK},
		{name: "product held by a new item", taken: true, status: http.StatusConflict},
		{name: "item of someone else", bernd: true, status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMedicine(t)
			w := m.call(m.anna, "POST", items, map[string]any{"name": "Oxybee", "category": "TREATMENT", "unit": "ml", "catalogId": "oxybee"})
			mustStatus(t, w, http.StatusCreated)
			var it itemJSON
			decodeBody(t, w, &it)
			product := *it.TreatmentProductID
			mustStatus(t, m.call(m.anna, "PATCH", items+"/"+it.ID, map[string]any{"archived": true}), http.StatusOK)
			if tc.taken {
				m.create(m.anna, items, map[string]any{"name": "Oxybee neu", "category": "TREATMENT", "unit": "ml", "treatmentProductId": product})
			}
			who := m.anna
			if tc.bernd {
				who = m.bernd
			}
			w = m.call(who, "PATCH", items+"/"+it.ID, map[string]any{"archived": false})
			mustStatus(t, w, tc.status)
			if tc.status != http.StatusOK {
				if n := m.count("stock_items", "id = ? AND archived = 1 AND treatment_product_id IS NULL", it.ID); n != 1 {
					t.Errorf("the item is no longer archived without a product")
				}
				return
			}
			var back itemJSON
			decodeBody(t, w, &back)
			if back.Archived || back.TreatmentProductID == nil || *back.TreatmentProductID != product {
				t.Fatalf("restored item: %s", w.Body.String())
			}
			mustStatus(t, m.call(m.anna, "POST", items+"/"+it.ID+"/movements", map[string]any{"type": "PURCHASE", "quantity": 100,
				"date": "2026-09-01T10:00:00.000Z", "supplier": "Apotheke", "lotNumber": "L1"}), http.StatusCreated)
			m.create(m.anna, "/api/actions", treatmentBody(m.hive, "2026-10-01T10:00:00.000Z", map[string]any{"product": "Oxybee 39,4 mg/ml",
				"productId": product, "quantity": 5, "unit": "ml", "lotNumber": "L1"}))
			var consumption int
			for _, mv := range m.movements(m.anna, it.ID) {
				if mv.Type == "CONSUMPTION" && mv.Quantity == -5 {
					consumption++
				}
			}
			if consumption != 1 {
				t.Errorf("no consumption after the restore: %+v", m.movements(m.anna, it.ID))
			}
		})
	}
}

// TestConsumptionAPI: a treatment books on the item of the keeper and is
// replaced and taken back with it; lots sort by expiry.
func TestConsumptionAPI(t *testing.T) {
	m := newMedicine(t)
	moves := "/api/inventory/items/" + m.item + "/movements"
	for _, b := range []map[string]any{
		{"type": "PURCHASE", "quantity": 100, "date": "2026-09-01T10:00:00.000Z", "supplier": "Apotheke", "lotNumber": "SPÄT",
			"expiryDate": "2028-01-31T00:00:00.000Z"},
		{"type": "PURCHASE", "quantity": 50, "date": "2026-09-02T10:00:00.000Z", "supplier": "Apotheke", "lotNumber": "FRÜH",
			"expiryDate": "2027-01-31T00:00:00.000Z"},
		{"type": "PURCHASE", "quantity": 10, "date": "2026-09-03T10:00:00.000Z", "supplier": "Apotheke", "lotNumber": "REST"},
	} {
		mustStatus(t, m.call(m.anna, "POST", moves, b), http.StatusCreated)
	}
	x := m.create(m.anna, "/api/actions", treatmentBody(m.hive, "2026-10-01T10:00:00.000Z", map[string]any{"product": "Oxalsäure",
		"productId": m.product, "quantity": 10, "unit": "ml", "lotNumber": "REST"}))
	consumption := func() []movementJSON {
		var out []movementJSON
		for _, mv := range m.movements(m.anna, m.item) {
			if mv.Type == "CONSUMPTION" {
				out = append(out, mv)
			}
		}
		return out
	}
	if c := consumption(); len(c) != 1 || c[0].Quantity != -10 || *c[0].LotNumber != "REST" || *c[0].ActionID != x || *c[0].HiveID != m.hive {
		t.Fatalf("consumption: %+v", c)
	}
	mustStatus(t, m.call(m.anna, "PUT", "/api/actions/"+x, map[string]any{"details": map[string]any{"type": "TREATMENT", "product": "Oxalsäure",
		"productId": m.product, "quantity": 12, "unit": "ml", "lotNumber": "REST"}}), http.StatusOK)
	if c := consumption(); len(c) != 1 || c[0].Quantity != -12 {
		t.Fatalf("consumption after PUT: %+v", c)
	}
	var lots []struct {
		LotNumber  string  `json:"lotNumber"`
		ExpiryDate *string `json:"expiryDate"`
		Quantity   float64 `json:"quantity"`
	}
	decodeBody(t, m.call(m.anna, "GET", "/api/inventory/items/"+m.item+"/lots", nil), &lots)
	if len(lots) != 2 || lots[0].LotNumber != "FRÜH" || lots[1].LotNumber != "SPÄT" || lots[0].Quantity != 50 {
		t.Fatalf("lots: %+v", lots)
	}
	mustStatus(t, m.call(m.anna, "DELETE", "/api/actions/"+x, nil), http.StatusOK)
	if c := consumption(); len(c) != 0 {
		t.Fatalf("consumption after DELETE: %+v", c)
	}
	// A helper's treatment books on the keeper's item.
	y := m.create(m.bernd, "/api/actions", treatmentBody(m.hive, "2026-10-02T10:00:00.000Z", map[string]any{"product": "Oxalsäure",
		"productId": m.product, "quantity": 0.005, "unit": "L", "lotNumber": "FRÜH"}))
	if c := consumption(); len(c) != 1 || c[0].Quantity != -5 || *c[0].ActionID != y {
		t.Fatalf("consumption of the helper: %+v", c)
	}
	// At an inspection too.
	m.create(m.bernd, "/api/inspections", map[string]any{"hiveId": m.hive, "date": "2026-10-03T10:00:00.000Z", "actions": []any{
		action("TREATMENT", map[string]any{"product": "Oxalsäure", "productId": m.product, "quantity": 2, "unit": "ml"}, nil)}})
	if c := consumption(); len(c) != 2 {
		t.Fatalf("consumption at an inspection: %+v", c)
	}
}

// TestMedicineRecordsAPI: the record of a year holds the purchases and
// corrections and the treatments at own apiaries of that year, with the
// end of the withdrawal period; it needs its right.
func TestMedicineRecordsAPI(t *testing.T) {
	m := newMedicine(t)
	moves := "/api/inventory/items/" + m.item + "/movements"
	for _, b := range []map[string]any{
		{"type": "PURCHASE", "quantity": 100, "date": "2025-12-31T23:59:59.999Z", "supplier": "Apotheke", "lotNumber": "ALT"},
		{"type": "PURCHASE", "quantity": 100, "date": "2026-03-01T10:00:00.000Z", "supplier": "Apotheke", "lotNumber": "NEU", "note": "Beleg 1"},
		{"type": "ADJUSTMENT", "quantity": -5, "date": "2026-04-01T10:00:00.000Z", "lotNumber": "NEU"},
		{"type": "PURCHASE", "quantity": 100, "date": "2027-01-01T00:00:00.000Z", "supplier": "Apotheke", "lotNumber": "NÄCHST"},
	} {
		mustStatus(t, m.call(m.anna, "POST", moves, b), http.StatusCreated)
	}
	for _, d := range []string{"2025-10-01T10:00:00.000Z", "2026-08-01T10:00:00.000Z"} {
		m.create(m.bernd, "/api/actions", treatmentBody(m.hive, d, map[string]any{"product": "x", "productId": m.product, "quantity": 1, "unit": "ml"}))
	}
	m.create(m.anna, "/api/actions", treatmentBody(m.hive, "2026-09-01T10:00:00.000Z", map[string]any{"product": "Thymol frei", "unit": "g"}))
	// Bernd's own apiary: his record, not Anna's.
	ba := m.create(m.bernd, "/api/apiaries", map[string]any{"name": "Bernds Garten"})
	bh := m.create(m.bernd, "/api/hives", map[string]any{"name": "Bernds Volk", "apiaryId": ba})
	m.create(m.bernd, "/api/actions", treatmentBody(bh, "2026-08-02T10:00:00.000Z", map[string]any{"product": "Ameisensäure", "unit": "ml"}))

	r := m.records(m.anna, m.from, m.to)
	if len(r.Acquisitions) != 2 || r.Acquisitions[0].Type != "PURCHASE" || *r.Acquisitions[0].Note != "Beleg 1" ||
		r.Acquisitions[1].Type != "ADJUSTMENT" || r.Acquisitions[0].ItemName != "Oxalsäure" {
		t.Errorf("acquisitions: %+v", r.Acquisitions)
	}
	if len(r.Administrations) != 2 {
		t.Fatalf("administrations: %+v", r.Administrations)
	}
	d := r.Administrations[0]
	if d.Date != "2026-08-01T10:00:00.000Z" || d.Product != "Oxalsäure" || *d.WithdrawalPeriodDays != 3 ||
		*d.WithdrawalUntil != "2026-08-04T10:00:00.000Z" || d.AdministeredBy == nil || *d.AdministeredBy != bernd.name || d.Held {
		t.Errorf("treatment: %+v", d)
	}
	if free := r.Administrations[1]; free.Product != "Thymol frei" || free.WithdrawalPeriodDays != nil || free.WithdrawalUntil != nil ||
		*free.AdministeredBy != anna.name {
		t.Errorf("treatment without product: %+v", free)
	}
	// Bernd sees his own apiary only, none of Anna's.
	r = m.records(m.bernd, m.from, m.to)
	if len(r.Acquisitions) != 0 || len(r.Administrations) != 1 || r.Administrations[0].HiveName != "Bernds Volk" {
		t.Errorf("Bernd's record: %+v", r)
	}
	ca := m.signIn(anna)
	mustFail(t, m.call(ca, "GET", "/api/inventory/medicine-records?from="+m.from+"&to="+m.to, nil), http.StatusForbidden, "Forbidden resource")
	for _, q := range []struct{ query, msg string }{
		{"?from=" + m.to + "&to=" + m.from, "from must not be after to"},
		{"?to=" + m.to, "from is required"},
		{"?from=" + m.from, "to is required"},
		{"?from=2026&to=" + m.to, "from must be an ISO 8601 date-time"},
	} {
		mustFail(t, m.call(m.anna, "GET", "/api/inventory/medicine-records"+q.query, nil), http.StatusBadRequest, q.msg)
	}
}

// TestHoldOnErase: /vos/erase of the keeper holds the purchases and
// treatments of the record, once, without notes and creator, and the
// purge ends them six years after the year of the latest entry.
func TestHoldOnErase(t *testing.T) {
	m := newMedicine(t)
	yearAgo := m.now.AddDate(-1, 0, 0).Format(time.RFC3339)
	sixYearsAgo := m.now.AddDate(-6, 0, 0).Format(time.RFC3339)
	b := map[string]any{"type": "PURCHASE", "quantity": 100, "date": yearAgo, "supplier": "Apotheke am Markt", "lotNumber": "L1",
		"note": "Quittung im Ordner"}
	mustStatus(t, m.call(m.anna, "POST", "/api/inventory/items/"+m.item+"/movements", b), http.StatusCreated)
	for _, d := range []string{yearAgo, sixYearsAgo} {
		body := treatmentBody(m.hive, d, map[string]any{"product": "x", "productId": m.product, "quantity": 10, "unit": "ml", "lotNumber": "L1"})
		body["notes"] = "Notiz des Helfers"
		m.create(m.bernd, "/api/actions", body)
	}
	for range 2 {
		mustStatus(t, m.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	}
	mustStatus(t, m.call(m.anna, "GET", "/api/inventory/items", nil), http.StatusUnauthorized)
	if n := m.count("medicine_record_holds", "1 = 1"); n != 3 {
		t.Fatalf("%d held entries", n)
	}
	// /api has nothing of hers left but the held entries of her record.
	c := m.signIn(withRecords(anna))
	for _, path := range []string{"/api/apiaries", "/api/inventory/items?includeArchived=true", "/api/actions"} {
		w := m.call(c, "GET", path, nil)
		mustStatus(t, w, http.StatusOK)
		if strings.Contains(w.Body.String(), "Oxalsäure") || strings.Contains(w.Body.String(), m.hive) {
			t.Errorf("%s after erase: %s", path, w.Body.String())
		}
	}
	r := m.records(c, m.now.AddDate(-10, 0, 0).Format(time.RFC3339), m.now.Format(time.RFC3339))
	if len(r.Acquisitions) != 1 || !r.Acquisitions[0].Held || r.Acquisitions[0].Note != nil || len(r.Administrations) != 2 ||
		!r.Administrations[0].Held || r.Administrations[0].AdministeredBy != nil || !r.Administrations[1].Held {
		t.Errorf("record after erase: %+v", r)
	}
	if bernds := m.records(m.bernd, m.now.AddDate(-10, 0, 0).Format(time.RFC3339), m.now.Format(time.RFC3339)); len(bernds.Administrations) != 0 {
		t.Errorf("Bernd sees: %+v", bernds)
	}
	w := m.vosExport(anna.sub)
	mustStatus(t, w, http.StatusOK)
	var ex struct {
		Held []map[string]any `json:"heldMedicineRecords"`
	}
	decodeBody(t, w, &ex)
	if len(ex.Held) != 3 {
		t.Fatalf("held in the export: %s", w.Body.String())
	}
	for _, word := range []string{"Quittung", "Notiz", bernd.sub, "createdBy", `"note"`, `"notes"`} {
		if strings.Contains(w.Body.String(), word) {
			t.Errorf("the export holds %q: %s", word, w.Body.String())
		}
	}
	// The hourly purge ends them on January 1st, six years after the year
	// of the latest entry (2025), 00:00 in the club time zone (default
	// Europe/Berlin).
	end := time.Date(2030, 12, 31, 23, 0, 0, 0, time.UTC)
	m.now = end.Add(-time.Second)
	if n, err := m.st.PurgeHolds(t.Context()); err != nil || n != 0 {
		t.Fatalf("purge a second before the end: %d, %v", n, err)
	}
	m.now = end
	if n, err := m.st.PurgeHolds(t.Context()); err != nil || n != 3 {
		t.Fatalf("purge at the end: %d, %v", n, err)
	}
	if decodeBody(t, m.vosExport(anna.sub), &ex); len(ex.Held) != 0 {
		t.Errorf("held after the purge: %+v", ex.Held)
	}
}

// TestHoldOnDelete: deleting a hive or an apiary for good and undoing a
// split with force hold its treatments; deleting a treatment does not.
func TestHoldOnDelete(t *testing.T) {
	treat := func(m *medicine, hive string) string {
		return m.create(m.bernd, "/api/actions", treatmentBody(hive, "2026-10-01T10:00:00.000Z", map[string]any{"product": "x",
			"productId": m.product, "quantity": 10, "unit": "ml"}))
	}
	for _, tc := range []struct {
		name string
		del  func(m *medicine) string
	}{
		{"hive", func(m *medicine) string {
			x := treat(m, m.hive)
			mustStatus(t, m.call(m.anna, "DELETE", "/api/hives/"+m.hive+"/permanent", nil), http.StatusNoContent)
			return x
		}},
		{"apiary", func(m *medicine) string {
			x := treat(m, m.hive)
			mustStatus(t, m.call(m.anna, "DELETE", "/api/apiaries/"+m.apiary, nil), http.StatusOK)
			return x
		}},
		{"undo split", func(m *medicine) string {
			w := m.call(m.anna, "PUT", "/api/hives/"+m.hive+"/boxes", map[string]any{"boxes": []any{box(0, 10, "BROOD", nil)}})
			mustStatus(t, w, http.StatusOK)
			var h struct {
				Boxes []struct {
					ID string `json:"id"`
				} `json:"boxes"`
			}
			decodeBody(t, w, &h)
			w = m.call(m.anna, "POST", "/api/hives/"+m.hive+"/split", map[string]any{"date": "2026-09-24T10:00:00.000Z", "newHiveName": "Ableger",
				"queenDisposition": "MOVED_TO_NEW", "framesMoved": []any{map[string]any{"boxId": h.Boxes[0].ID, "count": 2}}})
			mustStatus(t, w, http.StatusCreated)
			var sp struct {
				SplitID   string `json:"splitId"`
				NewHiveID string `json:"newHiveId"`
			}
			decodeBody(t, w, &sp)
			x := treat(m, sp.NewHiveID)
			mustStatus(t, m.call(m.anna, "DELETE", "/api/hives/"+m.hive+"/splits/"+sp.SplitID, nil), http.StatusConflict)
			mustStatus(t, m.call(m.anna, "DELETE", "/api/hives/"+m.hive+"/splits/"+sp.SplitID+"?force=true", nil), http.StatusOK)
			return x
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMedicine(t)
			// Deleting a treatment is a correction of the keeper.
			mustStatus(t, m.call(m.anna, "DELETE", "/api/actions/"+treat(m, m.hive), nil), http.StatusOK)
			if n := m.count("medicine_record_holds", "1 = 1"); n != 0 {
				t.Fatalf("%d held after deleting a treatment", n)
			}
			x := tc.del(m)
			r := m.records(m.anna, m.from, m.to)
			if len(r.Administrations) != 1 || !r.Administrations[0].Held || r.Administrations[0].ActionID != x ||
				*r.Administrations[0].WithdrawalUntil != "2026-10-04T10:00:00.000Z" {
				t.Fatalf("record: %+v", r)
			}
			if n := m.count("actions", "id = ?", x); n != 0 {
				t.Errorf("the treatment is still there")
			}
		})
	}
}
