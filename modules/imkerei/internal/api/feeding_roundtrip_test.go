package api_test

import (
	"net/http"
	"testing"
)

// TestFeedingRoundTrip: feedings sent back by PATCH as GET shows them,
// an amount in ml converted to L included, keep their IDs, creator and
// derived amounts.
func TestFeedingRoundTrip(t *testing.T) {
	s := newShared(t)
	w := s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": []any{
		action("FEEDING", map[string]any{"feedType": "Sirup", "feedTypeId": "SYRUP_2_1", "amount": 750, "unit": "ml"}, nil),
		action("FEEDING", map[string]any{"feedType": "Sirup", "feedTypeId": "SYRUP_2_1", "amount": 1500, "unit": "ml"}, nil),
		action("FEEDING", map[string]any{"feedType": "Fondant", "feedTypeId": "FONDANT", "amount": 2.5, "unit": "kg"}, nil),
	}})
	mustStatus(t, w, http.StatusOK)
	type inspection struct {
		Actions []actionJSON `json:"actions"`
	}
	var before inspection
	decodeBody(t, s.call(s.anna, "GET", "/api/inspections/"+s.i.ID, nil), &before)
	if len(before.Actions) != 3 {
		t.Fatalf("actions: %+v", before.Actions)
	}
	units := map[string]bool{}
	body := []any{}
	for _, a := range before.Actions {
		units[a.Details["unit"].(string)] = true
		body = append(body, map[string]any{"type": a.Type, "notes": a.Notes, "details": a.Details})
	}
	if !units["ml"] || !units["L"] || !units["kg"] {
		t.Fatalf("GET shows units %v, want ml, L and kg", units)
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": body}), http.StatusOK)
	var after inspection
	decodeBody(t, s.call(s.anna, "GET", "/api/inspections/"+s.i.ID, nil), &after)
	if len(after.Actions) != 3 {
		t.Fatalf("actions after PATCH: %+v", after.Actions)
	}
	old := map[string]actionJSON{}
	for _, a := range before.Actions {
		old[a.ID] = a
	}
	for _, a := range after.Actions {
		b, ok := old[a.ID]
		if !ok {
			t.Errorf("feeding %v got a new ID", a.Details)
			continue
		}
		if !by(a.CreatedByUserName, bernd.name) {
			t.Errorf("feeding %v: creator %v", a.Details, a.CreatedByUserName)
		}
		for _, k := range []string{"amountG", "sugarG"} {
			if !near(num(a.Details, k), num(b.Details, k)) {
				t.Errorf("feeding %v: %s %v, was %v", a.Details, k, a.Details[k], b.Details[k])
			}
		}
	}
	for _, a := range before.Actions {
		if a.Details["unit"] == "kg" && (num(a.Details, "amountG") != 2500 || num(a.Details, "sugarG") != 2200) {
			t.Errorf("kg feeding: %v", a.Details)
		}
	}
}
