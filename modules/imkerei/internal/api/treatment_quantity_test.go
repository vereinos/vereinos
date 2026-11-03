package api_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"
)

// TestTreatmentQuantityKept: a treatment changed only in its lot number
// keeps its quantity as stored, whether the client sends the details as
// the answer has them (with enteredQuantity and enteredUnit, as the UI
// does), only the quantity as shown (a client that knows no more), or
// the entered quantity alone. With enteredQuantity, the quantity as shown
// can be set on purpose.
func TestTreatmentQuantityKept(t *testing.T) {
	for _, tc := range []struct {
		name      string
		q         float64
		unit      string
		shown     float64
		shownUnit string
	}{
		{"decimal ml", 2.5, "ml", 3, "ml"},
		{"litres", 1.234, "l", 1.23, "L"},
		{"l shown as L", 2.5, "l", 2.5, "L"},
		{"l shown as ml", 0.5, "l", 500, "ml"},
		{"grams", 12.34, "g", 12.3, "g"},
		{"pieces", 2, "pcs", 2, "pcs"},
		{"ml shown as L", 1500, "ml", 1.5, "L"},
		{"L shown as ml", 0.0255, "L", 26, "ml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c := e.signIn(anna)
			a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten am Bach"})
			h := e.create(c, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a})
			id := e.create(c, "/api/actions", treatmentBody(h, "2026-10-20T08:00:00.000Z", map[string]any{"product": "Milchsäure 15 %",
				"quantity": tc.q, "unit": tc.unit, "lotNumber": "L-1"}))
			read := func() map[string]any {
				t.Helper()
				w := e.call(c, "GET", "/api/actions?hiveId="+h, nil)
				mustStatus(t, w, http.StatusOK)
				var list []actionJSON
				decodeBody(t, w, &list)
				for _, a := range list {
					if a.ID == id {
						return a.Details
					}
				}
				t.Fatalf("action %s not listed", id)
				return nil
			}
			stored := func() (any, any) {
				d := e.exportedDetails(anna.sub)[id]
				return d["quantity"], d["unit"]
			}
			d := read()
			if d["quantity"] != tc.shown || d["unit"] != tc.shownUnit || d["enteredQuantity"] != tc.q || d["enteredUnit"] != tc.unit {
				t.Fatalf("answer %v, want %v %s shown and %v %s entered", d, tc.shown, tc.shownUnit, tc.q, tc.unit)
			}
			for i, body := range []map[string]any{
				d,
				without(d, "enteredQuantity", "enteredUnit"),
				with(without(d, "enteredQuantity", "enteredUnit"), "quantity", tc.q, "unit", tc.unit),
			} {
				lot := []string{"L-2", "L-3", "L-4"}[i]
				w := e.call(c, "PUT", "/api/actions/"+id, map[string]any{"type": "TREATMENT", "details": with(body, "lotNumber", lot)})
				mustStatus(t, w, http.StatusOK)
				if q, unit := stored(); q != tc.q || unit != tc.unit {
					t.Errorf("body %d: stored %v %v, want %v %s", i, q, unit, tc.q, tc.unit)
				}
				if got := read(); got["lotNumber"] != lot {
					t.Errorf("body %d: lot %v, want %s", i, got["lotNumber"], lot)
				}
			}
			if tc.shown == tc.q && tc.shownUnit == tc.unit {
				return
			}
			w := e.call(c, "PUT", "/api/actions/"+id, map[string]any{"type": "TREATMENT", "details": with(d,
				"enteredQuantity", tc.shown, "enteredUnit", treatmentUnitIn(tc.shownUnit))})
			mustStatus(t, w, http.StatusOK)
			if q, unit := stored(); q != tc.shown || unit != treatmentUnitIn(tc.shownUnit) {
				t.Errorf("set to %v %s on purpose: stored %v %v", tc.shown, tc.shownUnit, q, unit)
			}
		})
	}
}

// TestTreatmentEnteredRules: enteredQuantity and enteredUnit go together,
// only with a quantity, and in its limits.
func TestTreatmentEnteredRules(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten am Bach"})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a})
	base := map[string]any{"product": "Milchsäure 15 %", "quantity": 3, "unit": "ml"}
	for _, tc := range []struct {
		name    string
		details map[string]any
		status  int
		msg     string
	}{
		{"both", with(base, "enteredQuantity", 2.5, "enteredUnit", "ml"), http.StatusCreated, ""},
		{"both null", with(base, "enteredQuantity", nil, "enteredUnit", nil), http.StatusCreated, ""},
		{"quantity alone", with(base, "enteredQuantity", 2.5), http.StatusBadRequest, "go together"},
		{"unit alone", with(base, "enteredUnit", "ml"), http.StatusBadRequest, "go together"},
		{"without quantity", with(base, "quantity", nil, "enteredQuantity", 2.5, "enteredUnit", "ml"), http.StatusBadRequest, "need a quantity"},
		{"zero", with(base, "enteredQuantity", 0, "enteredUnit", "ml"), http.StatusBadRequest, "enteredQuantity must be above 0"},
		{"too much", with(base, "enteredQuantity", 1e6+1, "enteredUnit", "ml"), http.StatusBadRequest, "enteredQuantity must be above 0"},
		{"unit", with(base, "enteredQuantity", 2.5, "enteredUnit", "kg"), http.StatusBadRequest, "enteredUnit must be one of"},
	} {
		w := e.call(c, "POST", "/api/actions", treatmentBody(h, "2026-10-20T08:00:00.000Z", tc.details))
		if w.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", tc.name, w.Code, w.Body, tc.status)
			continue
		}
		if tc.msg != "" && !strings.Contains(w.Body.String(), tc.msg) {
			t.Errorf("%s: %s, want %q", tc.name, w.Body, tc.msg)
		}
	}
}

// treatmentUnitIn is the unit a client sends for one an answer shows.
func treatmentUnitIn(unit string) string {
	if unit == "L" {
		return "l"
	}
	return unit
}

func with(m map[string]any, kv ...any) map[string]any {
	out := maps.Clone(m)
	for i := 0; i < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func without(m map[string]any, keys ...string) map[string]any {
	out := maps.Clone(m)
	for _, k := range keys {
		delete(out, k)
	}
	return out
}
