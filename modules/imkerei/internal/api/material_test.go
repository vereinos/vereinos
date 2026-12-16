package api_test

import (
	"encoding/json"
	"math"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
)

// materialItemJSON is what the tests read of an item of working material.
type materialItemJSON struct {
	ID         string  `json:"id"`
	Category   string  `json:"category"`
	Unit       string  `json:"unit"`
	FeedTypeID *string `json:"feedTypeId"`
	Quantity   float64 `json:"quantity"`
}

// TestMaterialStock: working material with manual consumption, a FEED item
// that feedings of its feed type book on, the filter by category, and
// helpers and readers reach none of it.
func TestMaterialStock(t *testing.T) {
	m := newMedicine(t)
	items := "/api/inventory/items"
	jars := m.create(m.anna, items, map[string]any{"name": "Gläser 500 g", "category": "PACKAGING", "unit": "pcs", "minQuantity": 100})
	syrup := m.create(m.anna, items, map[string]any{"name": "Sirup", "category": "FEED", "unit": "g", "feedTypeId": "SYRUP_3_2"})
	mustFail(t, m.call(m.anna, "POST", items, map[string]any{"name": "Sirup 2", "category": "FEED", "unit": "ml", "feedTypeId": "SYRUP_3_2"}),
		http.StatusConflict, "An item with this name, feed type or treatment product already exists")

	// Bought without supplier and lot, consumed by hand.
	mustStatus(t, m.call(m.anna, "POST", items+"/"+jars+"/movements", map[string]any{"type": "PURCHASE", "quantity": 120,
		"date": "2026-09-01T10:00:00.000Z"}), http.StatusCreated)
	w := m.call(m.anna, "POST", items+"/"+jars+"/movements", map[string]any{"type": "CONSUMPTION", "quantity": 50,
		"date": "2026-09-02T10:00:00.000Z", "note": "Markt"})
	mustStatus(t, w, http.StatusCreated)
	var mv movementJSON
	decodeBody(t, w, &mv)
	if mv.Type != "CONSUMPTION" || mv.Quantity != -50 || mv.ActionID != nil {
		t.Fatalf("consumption: %s", w.Body.String())
	}
	for _, q := range []float64{0, -5} {
		mustFail(t, m.call(m.anna, "POST", items+"/"+jars+"/movements", map[string]any{"type": "CONSUMPTION", "quantity": q,
			"date": "2026-09-02T10:00:00.000Z"}), http.StatusBadRequest,
			"A purchase or consumption needs a positive quantity, an adjustment a non-zero one")
	}

	// A feeding of 2 l syrup 3:2 by the helper books 2620 g on Anna's item.
	w = m.call(m.bernd, "POST", "/api/actions", action("FEEDING", map[string]any{"feedType": "Syrup 3:2", "feedTypeId": "SYRUP_3_2",
		"amount": 2, "unit": "l"}, map[string]any{"hiveId": m.hive, "date": "2026-09-03T10:00:00.000Z"}))
	mustStatus(t, w, http.StatusCreated)
	var moves []movementJSON
	decodeBody(t, m.call(m.anna, "GET", items+"/"+syrup+"/movements", nil), &moves)
	if len(moves) != 1 || moves[0].Type != "CONSUMPTION" || math.Abs(moves[0].Quantity+2620) > 1e-6 || moves[0].ActionID == nil ||
		moves[0].HiveID == nil || *moves[0].HiveID != m.hive {
		t.Fatalf("feeding consumption: %+v", moves)
	}

	var list []materialItemJSON
	decodeBody(t, m.call(m.anna, "GET", items+"?category=PACKAGING", nil), &list)
	if len(list) != 1 || list[0].ID != jars || list[0].Quantity != 70 {
		t.Errorf("filtered by PACKAGING: %+v", list)
	}
	decodeBody(t, m.call(m.anna, "GET", items, nil), &list)
	if len(list) != 3 {
		t.Errorf("all items: %+v", list)
	}

	// Leaving FEED unlinks the feed type.
	w = m.call(m.anna, "PATCH", items+"/"+syrup, map[string]any{"category": "OTHER"})
	mustStatus(t, w, http.StatusOK)
	var it materialItemJSON
	decodeBody(t, w, &it)
	if it.Category != "OTHER" || it.FeedTypeID != nil {
		t.Errorf("feed to other: %s", w.Body.String())
	}
	w = m.call(m.anna, "PATCH", items+"/"+syrup, map[string]any{"category": "FEED", "feedTypeId": "SYRUP_3_2"})
	mustStatus(t, w, http.StatusOK)

	// The helper gets nothing of Anna's material, a reader may not book.
	for _, r := range []struct{ method, path string }{
		{"PATCH", items + "/" + jars}, {"GET", items + "/" + jars + "/movements"}, {"POST", items + "/" + jars + "/movements"},
	} {
		var body any
		if r.method == "PATCH" {
			body = map[string]any{"name": "meins"}
		} else if r.method == "POST" {
			body = map[string]any{"type": "CONSUMPTION", "quantity": 1, "date": "2026-09-02T10:00:00.000Z"}
		}
		mustStatus(t, m.call(m.bernd, r.method, r.path, body), http.StatusNotFound)
	}
	if decodeBody(t, m.call(m.bernd, "GET", items+"?category=FEED", nil), &list); len(list) != 0 {
		t.Errorf("Bernd lists: %+v", list)
	}
	reader := m.signIn(user{"sub-gast-R1d", "Gast", []string{api.RightRead}})
	if decodeBody(t, m.call(reader, "GET", items, nil), &list); len(list) != 0 {
		t.Errorf("the reader lists: %+v", list)
	}
	mustStatus(t, m.call(reader, "POST", items+"/"+jars+"/movements", map[string]any{"type": "CONSUMPTION", "quantity": 1,
		"date": "2026-09-02T10:00:00.000Z"}), http.StatusForbidden)

	// The export has the feed type, the erase takes every category.
	var export struct {
		StockItems []materialItemJSON `json:"stockItems"`
	}
	if err := json.Unmarshal(m.vosExport(anna.sub).Body.Bytes(), &export); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range export.StockItems {
		if e.ID == syrup {
			found = e.FeedTypeID != nil && *e.FeedTypeID == "SYRUP_3_2"
		}
	}
	if len(export.StockItems) != 3 || !found {
		t.Errorf("export: %+v", export.StockItems)
	}
	mustStatus(t, m.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	if n := m.count("stock_items", "1 = 1"); n != 0 {
		t.Errorf("%d items after the erase", n)
	}
}
