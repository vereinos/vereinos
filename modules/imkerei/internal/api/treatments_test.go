package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/api"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// withRecords is u with the right for the medicine record.
func withRecords(u user) user {
	u.rights = append(slices.Clone(u.rights), api.RightRecords)
	return u
}

// create sends body to path, wants 201 and returns the id of the answer.
func (e *env) create(c *http.Cookie, path string, body any) string {
	e.t.Helper()
	w := e.call(c, "POST", path, body)
	mustStatus(e.t, w, http.StatusCreated)
	var x idJSON
	decodeBody(e.t, w, &x)
	return x.ID
}

// treatmentBody is a TREATMENT action at hive with details.
func treatmentBody(hive, date string, details map[string]any) map[string]any {
	d := map[string]any{"type": "TREATMENT"}
	for k, v := range details {
		d[k] = v
	}
	return map[string]any{"hiveId": hive, "date": date, "type": "TREATMENT", "details": d}
}

// itemJSON is what the tests read of a stock item.
type itemJSON struct {
	ID                   string  `json:"id"`
	Unit                 string  `json:"unit"`
	TreatmentProductID   *string `json:"treatmentProductId"`
	WithdrawalPeriodDays *int    `json:"withdrawalPeriodDays"`
	Quantity             float64 `json:"quantity"`
	Archived             bool    `json:"archived"`
}

// movementJSON is what the tests read of a movement.
type movementJSON struct {
	Type      string  `json:"type"`
	Quantity  float64 `json:"quantity"`
	LotNumber *string `json:"lotNumber"`
	ActionID  *string `json:"actionId"`
	HiveID    *string `json:"hiveId"`
	Date      string  `json:"date"`
}

// recordsJSON is what the tests read of the medicine record.
type recordsJSON struct {
	Acquisitions []struct {
		ID       string  `json:"id"`
		Type     string  `json:"type"`
		Date     string  `json:"date"`
		ItemName string  `json:"itemName"`
		Note     *string `json:"note"`
		Held     bool    `json:"held"`
	} `json:"acquisitions"`
	Administrations []struct {
		ActionID             string  `json:"actionId"`
		Date                 string  `json:"date"`
		Product              string  `json:"product"`
		HiveName             string  `json:"hiveName"`
		WithdrawalPeriodDays *int    `json:"withdrawalPeriodDays"`
		WithdrawalUntil      *string `json:"withdrawalUntil"`
		Duration             *string `json:"duration"`
		AdministeredBy       *string `json:"administeredBy"`
		Held                 bool    `json:"held"`
	} `json:"administrations"`
}

func (e *env) records(c *http.Cookie, from, to string) recordsJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/inventory/medicine-records?from="+from+"&to="+to, nil)
	mustStatus(e.t, w, http.StatusOK)
	var r recordsJSON
	decodeBody(e.t, w, &r)
	return r
}

func (e *env) movements(c *http.Cookie, item string) []movementJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/inventory/items/"+item+"/movements", nil)
	mustStatus(e.t, w, http.StatusOK)
	var list []movementJSON
	decodeBody(e.t, w, &list)
	return list
}

const (
	year2026From = "2026-01-01T00:00:00.000Z"
	year2026To   = "2026-12-31T23:59:59.999Z"
)

func TestGoldenTreatments(t *testing.T) {
	e := newEnv(t)
	c, cb := e.signIn(withRecords(anna)), e.signIn(bernd)
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten am Bach", "latitude": 50.83})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a})
	mustStatus(t, e.call(c, "POST", "/api/apiaries/"+a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	w := e.call(c, "POST", "/api/treatment-products", map[string]any{"name": "Oxalsäure 3,5 %", "physicalForm": "LIQUID",
		"applicationMethod": "TRICKLE", "defaultUnit": "ml", "density": 1.02, "withdrawalPeriodDays": 0, "ingredients": []any{}})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "treatment-product-create", w)
	e.now = e.now.Add(time.Minute)
	w = e.call(c, "GET", "/api/treatment-products", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "treatment-products", w)
	w = e.call(c, "GET", "/api/veterinary-medicines", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "veterinary-medicines", w)

	// From the catalog: unit and product of the medicine.
	w = e.call(c, "POST", "/api/inventory/items", map[string]any{"name": "Oxybee", "category": "TREATMENT", "unit": "g", "catalogId": "oxybee",
		"withdrawalPeriodDays": 0, "minQuantity": 500, "notes": "Kühlschrank"})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "inventory-item-catalog", w)
	var item itemJSON
	decodeBody(t, w, &item)
	product := *item.TreatmentProductID
	w = e.call(c, "POST", "/api/inventory/items/"+item.ID+"/movements", map[string]any{"type": "PURCHASE", "quantity": 1000,
		"date": "2026-09-01T10:00:00.000Z", "supplier": "Apotheke am Markt", "lotNumber": "OX-2026-17", "expiryDate": "2027-09-30T00:00:00.000Z",
		"totalPrice": 29.9, "note": "Rechnung 4711"})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "inventory-purchase", w)
	e.now = e.now.Add(time.Minute)
	mustStatus(t, e.call(c, "POST", "/api/inventory/items/"+item.ID+"/movements", map[string]any{"type": "PURCHASE", "quantity": 500,
		"date": "2026-09-02T10:00:00.000Z", "supplier": "Imkerbedarf Süd", "lotNumber": "OX-2026-03", "expiryDate": "2027-03-31T00:00:00.000Z"}),
		http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/inventory/items/"+item.ID+"/movements", map[string]any{"type": "ADJUSTMENT", "quantity": -20,
		"date": "2026-09-15T10:00:00.000Z", "lotNumber": "OX-2026-17", "note": "verschüttet"}), http.StatusCreated)

	// A treatment copies name and withdrawal period of its product and
	// books its consumption; a helper's books on the keeper's item.
	w = e.call(c, "POST", "/api/actions", treatmentBody(h, "2026-10-20T08:00:00+02:00", map[string]any{"product": "Oxybee",
		"productId": product, "quantity": 30, "unit": "ml", "lotNumber": " OX-2026-17 ", "duration": "einmalig",
		"miteCountMethod": "NATURAL_DROP", "miteCountBefore": 12.5, "miteCountAfter": 1, "miteSampleSize": 300}))
	mustStatus(t, w, http.StatusCreated)
	golden(t, "action-create-treatment", w)
	mustStatus(t, e.call(cb, "POST", "/api/actions", treatmentBody(h, "2026-10-22T09:00:00.000Z", map[string]any{"product": "Oxybee",
		"productId": product, "quantity": 0.025, "unit": "L", "lotNumber": "OX-2026-03"})), http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/actions", treatmentBody(h, "2026-10-23T09:00:00.000Z", map[string]any{"product": "Apivar",
		"productId": "586904d9-da9e-475b-acfe-120d66ad0946", "quantity": 2, "unit": "pcs"})), http.StatusCreated)
	w = e.call(c, "GET", "/api/inventory/items/"+item.ID+"/lots", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "inventory-lots", w)
	w = e.call(c, "GET", "/api/inventory/items/"+item.ID+"/movements", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "inventory-movements", w)
	w = e.call(c, "GET", "/api/inventory/items", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "inventory-items", w)
	w = e.call(c, "GET", "/api/inventory/medicine-records?from="+year2026From+"&to="+year2026To, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "medicine-records", w)
	w = e.vosCall("GET", "/vos/export?subject="+anna.sub)
	mustStatus(t, w, http.StatusOK)
	golden(t, "vos-export-treatments", w)
}

// TestTreatmentProductRules: own products only change, built-in ones are
// 403, those of others 404, a name is once per person; the fields of the
// schema of Stockkarte.
func TestTreatmentProductRules(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	const secret = "Geheimmittel der Halterin"
	mine := e.create(ca, "/api/treatment-products", map[string]any{"name": secret, "physicalForm": "LIQUID"})
	builtin := store.BuiltinTreatmentProducts[0].ID
	cases := []struct {
		name         string
		c            *http.Cookie
		method, path string
		body         any
		status       int
		msg          string
	}{
		{"change built-in", ca, "PUT", "/api/treatment-products/" + builtin, map[string]any{"name": "Neu"}, 403, "Built-in products cannot be changed"},
		{"delete built-in", ca, "DELETE", "/api/treatment-products/" + builtin, nil, 403, "Built-in products cannot be changed"},
		{"change of someone else", cb, "PUT", "/api/treatment-products/" + mine, map[string]any{"name": "Neu"}, 404, "Not Found"},
		{"delete of someone else", cb, "DELETE", "/api/treatment-products/" + mine, nil, 404, "Not Found"},
		{"change unknown", ca, "PUT", "/api/treatment-products/" + store.NewUUID(), map[string]any{"name": "Neu"}, 404, "Not Found"},
		{"same name", ca, "POST", "/api/treatment-products", map[string]any{"name": secret, "physicalForm": "GEL"}, 409,
			"You already have a product with this name"},
		{"ingredients", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL", "ingredients": []any{
			map[string]any{"activeIngredientId": store.NewUUID(), "concentration": 44, "concentrationUnit": "mg/ml"}}}, 400,
			"ingredients are not supported yet"},
		{"ingredients on change", ca, "PUT", "/api/treatment-products/" + mine, map[string]any{"ingredients": []any{map[string]any{}}}, 400,
			"ingredients are not supported yet"},
		{"no name", ca, "POST", "/api/treatment-products", map[string]any{"physicalForm": "GEL"}, 400, "name is required"},
		{"name too short", ca, "POST", "/api/treatment-products", map[string]any{"name": "G", "physicalForm": "GEL"}, 400,
			"name must have 2 to 120 characters"},
		{"name too long", ca, "POST", "/api/treatment-products", map[string]any{"name": strings.Repeat(secret, 5), "physicalForm": "GEL"}, 400,
			"name must have 2 to 120 characters"},
		{"no form", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu"}, 400, "physicalForm is required"},
		{"form", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "SCHAUM"}, 400,
			"physicalForm must be one of LIQUID, POWDER, GEL, STRIP, GASEOUS"},
		{"method", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL", "applicationMethod": "GIESSEN"}, 400,
			"applicationMethod must be one of TRICKLE, SPRAY, SUBLIMATE, EVAPORATE, INSERT, OTHER"},
		{"unit too long", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL",
			"defaultUnit": "Geheimeinheit-1234"}, 400, "defaultUnit is too long"},
		{"density 0", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL", "density": 0}, 400,
			"density must be above 0 and at most 10"},
		{"density 11", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL", "density": 11}, 400,
			"density must be above 0 and at most 10"},
		{"withdrawal 366", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL", "withdrawalPeriodDays": 366},
			400, "withdrawalPeriodDays must be a whole number from 0 to 365"},
		{"withdrawal fraction", ca, "PUT", "/api/treatment-products/" + mine, map[string]any{"withdrawalPeriodDays": 1.5}, 400,
			"withdrawalPeriodDays must be a whole number from 0 to 365"},
		{"name null", ca, "PUT", "/api/treatment-products/" + mine, map[string]any{"name": nil}, 400, "name must not be null"},
		{"unknown field", ca, "POST", "/api/treatment-products", map[string]any{"name": "Neu", "physicalForm": "GEL", "userId": anna.sub}, 400, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(tc.c, tc.method, tc.path, tc.body)
			mustStatus(t, w, tc.status)
			if tc.msg != "" && message(t, w) != tc.msg {
				t.Errorf("message %q", message(t, w))
			}
			if strings.Contains(w.Body.String(), "Geheim") {
				t.Errorf("the error repeats a value: %s", w.Body.String())
			}
		})
	}
	// Nothing of the refused changes stuck; the own product changes.
	w := e.call(ca, "PUT", "/api/treatment-products/"+mine, map[string]any{"name": "Oxalsäure", "applicationMethod": "SPRAY",
		"withdrawalPeriodDays": nil, "density": 1.1})
	mustStatus(t, w, http.StatusOK)
	var p struct {
		Name                 string  `json:"name"`
		UserID               *string `json:"userId"`
		PhysicalForm         string  `json:"physicalForm"`
		WithdrawalPeriodDays *int    `json:"withdrawalPeriodDays"`
	}
	decodeBody(t, w, &p)
	if p.Name != "Oxalsäure" || p.PhysicalForm != "LIQUID" || p.WithdrawalPeriodDays != nil || p.UserID == nil || *p.UserID != anna.sub {
		t.Fatalf("after the change: %s", w.Body.String())
	}
	if n := e.count("treatment_products", "1 = 1"); n != 1 {
		t.Errorf("%d products", n)
	}
	mustStatus(t, e.call(ca, "DELETE", "/api/treatment-products/"+mine, nil), http.StatusOK)
	mustStatus(t, e.call(ca, "DELETE", "/api/treatment-products/"+mine, nil), http.StatusNotFound)
}

// TestTreatmentCopyAPI: deleting a product leaves product name and
// withdrawal period of its treatments; a changed withdrawal period does
// not change withdrawalUntil of treatments written before.
func TestTreatmentCopyAPI(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(withRecords(anna))
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten"})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk", "apiaryId": a})
	p := e.create(c, "/api/treatment-products", map[string]any{"name": "Ameisensäure 60 %", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	x := e.create(c, "/api/actions", treatmentBody(h, "2026-08-01T10:00:00.000Z", map[string]any{"product": "AS", "productId": p, "unit": "ml",
		"quantity": 20}))
	until := func() string {
		r := e.records(c, year2026From, year2026To)
		if len(r.Administrations) != 1 || r.Administrations[0].WithdrawalUntil == nil {
			t.Fatalf("records: %+v", r)
		}
		return *r.Administrations[0].WithdrawalUntil
	}
	if got := until(); got != "2026-08-08T10:00:00.000Z" {
		t.Fatalf("withdrawalUntil %s", got)
	}
	mustStatus(t, e.call(c, "PUT", "/api/treatment-products/"+p, map[string]any{"withdrawalPeriodDays": 30}), http.StatusOK)
	// Notes only: the treatment keeps its copy.
	mustStatus(t, e.call(c, "PUT", "/api/actions/"+x, map[string]any{"notes": "nachgetragen"}), http.StatusOK)
	if got := until(); got != "2026-08-08T10:00:00.000Z" {
		t.Errorf("withdrawalUntil after a change of the product: %s", got)
	}
	mustStatus(t, e.call(c, "DELETE", "/api/treatment-products/"+p, nil), http.StatusOK)
	list := e.actions(c, "?type=TREATMENT")
	if len(list) != 1 || list[0].Details["product"] != "Ameisensäure 60 %" || list[0].Details["productId"] != nil {
		t.Fatalf("after deleting the product: %+v", list)
	}
	r := e.records(c, year2026From, year2026To)
	if r.Administrations[0].Product != "Ameisensäure 60 %" || r.Administrations[0].WithdrawalPeriodDays == nil ||
		*r.Administrations[0].WithdrawalPeriodDays != 7 {
		t.Errorf("record after deleting the product: %+v", r.Administrations[0])
	}
}

// TestTreatmentProductID: a treatment takes built-in products and those
// of the keeper; a helper brings none of his own; an editor sees the
// keeper's with the apiary, a viewer does not.
func TestTreatmentProductID(t *testing.T) {
	s := newShared(t)
	mine := s.create(s.anna, "/api/treatment-products", map[string]any{"name": "Oxalsäure der Halterin", "physicalForm": "LIQUID"})
	his := s.create(s.bernd, "/api/treatment-products", map[string]any{"name": "Mittel des Helfers", "physicalForm": "LIQUID"})
	dieters := s.create(s.dieter, "/api/treatment-products", map[string]any{"name": "Mittel von Dieter", "physicalForm": "LIQUID"})
	for _, tc := range []struct {
		name    string
		c       *http.Cookie
		product string
		status  int
	}{
		{"unknown", s.anna, store.NewUUID(), 400},
		{"of a stranger", s.anna, dieters, 400},
		{"helper with his own", s.bernd, his, 400},
		{"helper with the keeper's", s.bernd, mine, 201},
		{"helper with a built-in one", s.bernd, store.BuiltinTreatmentProducts[1].ID, 201},
		{"keeper with her own", s.anna, strings.ToUpper(mine), 201},
		{"viewer", s.clara, mine, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(tc.c, "POST", "/api/actions", treatmentBody(s.h.ID, "2026-10-25T10:00:00.000Z", map[string]any{"product": "x",
				"productId": tc.product, "unit": "ml"}))
			mustStatus(t, w, tc.status)
			if tc.status == 400 && message(t, w) != "Unknown treatment product" {
				t.Errorf("message %q", message(t, w))
			}
		})
	}
	// At an inspection and when changed, the same.
	w := s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z", "actions": []any{
		action("TREATMENT", map[string]any{"product": "x", "productId": his, "unit": "ml"}, nil)}})
	mustFail(t, w, http.StatusBadRequest, "Unknown treatment product")
	w = s.call(s.bernd, "PUT", "/api/actions/"+s.x.ID, action("TREATMENT", map[string]any{"product": "x", "productId": his, "unit": "ml"}, nil))
	mustFail(t, w, http.StatusBadRequest, "Unknown treatment product")

	names := func(c *http.Cookie, query string) []string {
		t.Helper()
		w := s.call(c, "GET", "/api/treatment-products"+query, nil)
		mustStatus(t, w, http.StatusOK)
		var list []struct {
			Name      string  `json:"name"`
			UserID    *string `json:"userId"`
			IsBuiltIn bool    `json:"isBuiltIn"`
		}
		decodeBody(t, w, &list)
		var out []string
		for _, p := range list {
			if !p.IsBuiltIn {
				out = append(out, p.Name)
				if p.Name == "Oxalsäure der Halterin" && c != s.anna && p.UserID != nil {
					t.Errorf("the keeper's subject shows: %s", w.Body.String())
				}
			}
		}
		return out
	}
	if got := names(s.bernd, ""); !slices.Equal(got, []string{"Mittel des Helfers"}) {
		t.Errorf("Bernd's products: %v", got)
	}
	if got := names(s.bernd, "?apiaryId="+s.a.ID); !slices.Equal(got, []string{"Mittel des Helfers", "Oxalsäure der Halterin"}) {
		t.Errorf("Bernd's products at Anna's apiary: %v", got)
	}
	// A viewer cannot treat: she sees the built-in products and her own only.
	if got := names(s.clara, "?apiaryId="+s.a.ID); len(got) != 0 {
		t.Errorf("Clara's products at Anna's apiary: %v", got)
	}
	r := httptest.NewRequest("GET", "/api/treatment-products", nil)
	r.AddCookie(s.bernd)
	r.Header.Set("X-Apiary-Id", s.a.ID)
	if w := s.do(r); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Oxalsäure der Halterin") {
		t.Errorf("with the header: %d %s", w.Code, w.Body.String())
	}
	for _, q := range []string{"?apiaryId=" + s.b.ID, "?apiaryId=" + store.NewUUID(), "?apiaryId=Garten"} {
		mustStatus(t, s.call(s.bernd, "GET", "/api/treatment-products"+q, nil), http.StatusNotFound)
	}
}

// TestTreatmentWithdrawalUntil: an answer has withdrawalUntil, the date
// plus the copied withdrawal period, only with days above 0; the export
// keeps the period without the date.
func TestTreatmentWithdrawalUntil(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten"})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk", "apiaryId": a})
	product := func(days any) string {
		name := fmt.Sprintf("Mittel %v", days)
		return e.create(c, "/api/treatment-products", map[string]any{"name": name, "physicalForm": "LIQUID", "withdrawalPeriodDays": days})
	}
	cases := []struct {
		name    string
		details map[string]any
		want    any
	}{
		{"30 days", map[string]any{"productId": product(30)}, "2026-08-31T10:00:00.000Z"},
		{"0 days", map[string]any{"productId": product(0)}, nil},
		{"no days", map[string]any{"productId": product(nil)}, nil},
		{"no product", map[string]any{}, nil},
	}
	ids := map[string]string{}
	for _, tc := range cases {
		d := map[string]any{"product": "AS", "unit": "ml", "quantity": 20}
		for k, v := range tc.details {
			d[k] = v
		}
		ids[e.create(c, "/api/actions", treatmentBody(h, "2026-08-01T10:00:00.000Z", d))] = tc.name
	}
	got := map[string]any{}
	for _, x := range e.actions(c, "?type=TREATMENT") {
		got[ids[x.ID]] = x.Details["withdrawalUntil"]
	}
	exported := e.exportedDetails(anna.sub)
	for id, name := range ids {
		if _, ok := exported[id]["withdrawalUntil"]; ok {
			t.Errorf("%s: export has withdrawalUntil: %v", name, exported[id])
		}
	}
	for _, tc := range cases {
		if got[tc.name] != tc.want {
			t.Errorf("%s: withdrawalUntil %v, want %v", tc.name, got[tc.name], tc.want)
		}
	}
	for id, name := range ids {
		if name == "30 days" && exported[id]["withdrawalPeriodDays"] != float64(30) {
			t.Errorf("export lost the withdrawal period: %v", exported[id])
		}
	}
}
