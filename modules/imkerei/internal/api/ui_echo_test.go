package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"
)

// toActionInput is toActionInput of web/imkerei (src/lib/actions.ts),
// rebuilt here: an action as read becomes what the UI sends back in the
// PATCH of an inspection. Only input fields go; a feeding sends what was
// entered (amount and unit from enteredAmount and enteredUnit) and none
// of what the module derives, a status change no fromStatus, a treatment
// no withdrawalPeriodDays or withdrawalUntil and quantity and unit as
// entered.
func toActionInput(a actionJSON) map[string]any {
	d := map[string]any{}
	for k, v := range a.Details {
		d[k] = v
	}
	switch a.Type {
	case "FEEDING":
		if v, ok := d["enteredAmount"]; ok {
			d["amount"] = v
		}
		if v, ok := d["enteredUnit"]; ok {
			d["unit"] = v
		}
		for _, k := range []string{"density", "sugarContent", "amountG", "sugarG"} {
			delete(d, k)
		}
	case "STATUS_CHANGE":
		delete(d, "fromStatus")
	case "TREATMENT":
		if v, ok := d["enteredQuantity"]; ok {
			d["quantity"] = v
		}
		if v, ok := d["enteredUnit"]; ok {
			d["unit"] = v
		}
		delete(d, "withdrawalPeriodDays")
		delete(d, "withdrawalUntil")
	}
	out := map[string]any{"type": a.Type, "details": d}
	if a.Notes != nil {
		out["notes"] = *a.Notes
	}
	return out
}

// boxState is what must not change of the boxes of a hive.
func (e *env) boxState(c *http.Cookie, id string) string {
	e.t.Helper()
	w := e.call(c, "GET", "/api/hives/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var h struct {
		Boxes json.RawMessage `json:"boxes"`
	}
	decodeBody(e.t, w, &h)
	return string(h.Boxes)
}

// TestUIEcho: the keeper edits an inspection her helper wrote and the UI
// sends the old actions back the way toActionInput has them, plus a new
// note. Every old action keeps its id and its author, and the boxes do
// not change (no FRAME counted twice). Otherwise each edit would change
// who wrote someone else's entries.
func TestUIEcho(t *testing.T) {
	s := newShared(t)
	mine := s.create(s.anna, feedTypes, feedTypeBody("Mein Sirup", nil))
	w := s.call(s.anna, "PUT", "/api/hives/"+s.h.ID+"/boxes", map[string]any{"boxes": []any{
		box(0, 6, "BROOD", map[string]any{"variant": "DEUTSCH_NORMAL", "color": "#c80"}),
		box(1, 9, "HONEY", map[string]any{"variant": "DEUTSCH_NORMAL_FLAT", "hasExcluder": true}),
	}})
	mustStatus(t, w, http.StatusOK)

	actions := []any{
		action("FEEDING", map[string]any{"feedType": "SYRUP_3_2", "feedTypeId": "SYRUP_3_2", "amount": 2.5, "unit": "l",
			"enteredAmount": 2.5, "enteredUnit": "l"}, map[string]any{"notes": "für den Winter"}),
		action("FEEDING", map[string]any{"feedType": "Mein Sirup", "feedTypeId": mine, "amount": 750, "unit": "ml",
			"enteredAmount": 750, "enteredUnit": "ml"}, nil),
		frame(2),
		action("MAINTENANCE", map[string]any{"component": "BOTTOM_BOARD", "status": "CLEANED"}, nil),
		action("NOTE", map[string]any{"content": "Wabe gebrochen"}, nil),
		action("STATUS_CHANGE", map[string]any{"toStatus": "INACTIVE"}, nil),
		action("TREATMENT", map[string]any{"product": "Oxalsäure 3,5 %", "quantity": 50, "unit": "ml", "lotNumber": "L-17"}, nil),
	}
	w = s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-26T10:00:00.000Z", "actions": actions})
	mustStatus(t, w, http.StatusCreated)
	var ins idJSON
	decodeBody(t, w, &ins)
	if got := s.frames(s.anna, s.h.ID); !slices.Equal(got, []int{8, 9}) {
		t.Fatalf("frames after the inspection: %v, want [8 9]", got)
	}
	boxes := s.boxState(s.anna, s.h.ID)

	was := s.inspectionActions(s.anna, ins.ID)
	if len(was) != len(actions) {
		t.Fatalf("%d actions, want %d", len(was), len(actions))
	}
	var body []any
	for _, a := range was {
		if !by(a.CreatedByUserName, bernd.name) {
			t.Fatalf("action %s by %v, want the helper", a.Type, a.CreatedByUserName)
		}
		body = append(body, toActionInput(a))
	}
	body = append(body, action("NOTE", map[string]any{"content": "Nachgetragen"}, nil))
	w = s.call(s.anna, "PATCH", "/api/inspections/"+ins.ID, map[string]any{"actions": body})
	mustStatus(t, w, http.StatusOK)

	now := s.inspectionActions(s.anna, ins.ID)
	if len(now) != len(was)+1 {
		t.Fatalf("%d actions after the PATCH, want %d", len(now), len(was)+1)
	}
	for i, a := range was {
		if now[i].ID != a.ID || !by(now[i].CreatedByUserName, bernd.name) {
			t.Errorf("%s: now %s by %v, was %s by the helper", a.Type, now[i].ID, now[i].CreatedByUserName, a.ID)
		}
	}
	if n := now[len(was)]; n.Type != "NOTE" || !by(n.CreatedByUserName, anna.name) {
		t.Errorf("new note: %+v", n)
	}
	if got := s.boxState(s.anna, s.h.ID); got != boxes {
		t.Errorf("boxes changed:\n%s\nwas\n%s", got, boxes)
	}
}

// exportedDetails returns the details of each action in the export of
// sub by id: the quantities as stored, not as an answer shows them.
func (e *env) exportedDetails(sub string) map[string]map[string]any {
	e.t.Helper()
	w := e.vosCall("GET", "/vos/export?subject="+sub)
	mustStatus(e.t, w, http.StatusOK)
	var doc any
	decodeBody(e.t, w, &doc)
	out := map[string]map[string]any{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if id, ok := v["id"].(string); ok {
				if d, ok := v["details"].(map[string]any); ok {
					out[id] = d
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(doc)
	return out
}

// TestUIEchoQuantities: treatments whose quantity the answer rounds or
// shows in another unit, feedings of other clients whose amount is not
// the one entered or that sent density and sugar content themselves, and
// the actions this UI only reads (BOX_CONFIGURATION, OTHER) come back
// from toActionInput unchanged: same id, same author, the quantity as
// stored, no 400.
func TestUIEchoQuantities(t *testing.T) {
	s := newShared(t)
	treatment := func(q float64, unit string) map[string]any {
		return action("TREATMENT", map[string]any{"product": "Milchsäure 15 %", "quantity": q, "unit": unit}, nil)
	}
	actions := []any{
		treatment(2000, "ml"),
		treatment(1234, "ml"),
		treatment(2.5, "ml"),
		treatment(12.34, "g"),
		treatment(0.4, "ml"),
		action("FEEDING", map[string]any{"feedType": "Syrup 3:2", "feedTypeId": "SYRUP_3_2", "amount": 2500, "unit": "ml",
			"enteredAmount": 2.5, "enteredUnit": "l"}, nil),
		action("FEEDING", map[string]any{"feedType": "Syrup 1:1", "feedTypeId": "SYRUP_1_1", "amount": 1, "unit": "l",
			"density": 1.25, "sugarContent": 48}, nil),
		action("BOX_CONFIGURATION", map[string]any{"boxesAdded": 1, "boxesRemoved": 0, "framesAdded": 10, "framesRemoved": 0,
			"totalBoxes": 2, "totalFrames": 20, "boxes": []any{map[string]any{"type": "BROOD", "frameCount": 10},
				map[string]any{"type": "HONEY", "frameCount": 10}}}, nil),
		action("OTHER", nil, map[string]any{"notes": "Waage geeicht"}),
	}
	w := s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-26T10:00:00.000Z", "actions": actions})
	mustStatus(t, w, http.StatusCreated)
	var ins idJSON
	decodeBody(t, w, &ins)
	stored := s.exportedDetails(anna.sub)

	was := s.inspectionActions(s.anna, ins.ID)
	if len(was) != len(actions) {
		t.Fatalf("%d actions, want %d", len(was), len(actions))
	}
	shown := map[string]string{}
	var body []any
	for _, a := range was {
		if a.Type == "TREATMENT" {
			shown[a.ID] = fmt.Sprint(a.Details["quantity"], " ", a.Details["unit"])
		}
		body = append(body, toActionInput(a))
	}
	// What the answer shows, by the order of actions.
	want := []string{"2 L", "1.23 L", "3 ml", "12.3 g", "0.4 ml"}
	for i, q := range want {
		if got := shown[was[i].ID]; got != q {
			t.Errorf("treatment %d shows %q, want %q", i, got, q)
		}
	}
	body = append(body, action("NOTE", map[string]any{"content": "Nachgetragen"}, nil))
	w = s.call(s.anna, "PATCH", "/api/inspections/"+ins.ID, map[string]any{"actions": body})
	mustStatus(t, w, http.StatusOK)

	now := s.inspectionActions(s.anna, ins.ID)
	if len(now) != len(was)+1 {
		t.Fatalf("%d actions after the PATCH, want %d", len(now), len(was)+1)
	}
	after := s.exportedDetails(anna.sub)
	for i, a := range was {
		if now[i].ID != a.ID || !by(now[i].CreatedByUserName, bernd.name) {
			t.Errorf("%s %d: now %s by %v, was %s by the helper", a.Type, i, now[i].ID, now[i].CreatedByUserName, a.ID)
			continue
		}
		if !reflect.DeepEqual(after[a.ID], stored[a.ID]) {
			t.Errorf("%s %d stored as %v, was %v", a.Type, i, after[a.ID], stored[a.ID])
		}
	}

	// A new lot number for the 2.5 ml writes it anew, still with 2.5 ml.
	body = nil
	for _, a := range now {
		in := toActionInput(a)
		if a.ID == was[2].ID {
			in["details"].(map[string]any)["lotNumber"] = "L-9"
		}
		body = append(body, in)
	}
	w = s.call(s.anna, "PATCH", "/api/inspections/"+ins.ID, map[string]any{"actions": body})
	mustStatus(t, w, http.StatusOK)
	var changed map[string]any
	for _, a := range s.inspectionActions(s.anna, ins.ID) {
		if a.Type == "TREATMENT" && a.Details["lotNumber"] == "L-9" {
			changed = s.exportedDetails(anna.sub)[a.ID]
		}
	}
	if changed == nil || changed["quantity"] != 2.5 || changed["unit"] != "ml" {
		t.Errorf("treatment with a new lot number stored as %v, want 2.5 ml", changed)
	}

	// A copy from before enteredQuantity (or Stockkarte) sends the 3 ml it
	// shows without enteredQuantity: a new lot keeps 2.5 ml all the same.
	body = nil
	for _, a := range s.inspectionActions(s.anna, ins.ID) {
		in := toActionInput(a)
		if d, ok := in["details"].(map[string]any); ok && a.Type == "TREATMENT" {
			d["quantity"], d["unit"] = a.Details["quantity"], a.Details["unit"]
			delete(d, "enteredQuantity")
			delete(d, "enteredUnit")
			if d["lotNumber"] == "L-9" {
				d["lotNumber"] = "L-10"
			}
		}
		body = append(body, in)
	}
	w = s.call(s.anna, "PATCH", "/api/inspections/"+ins.ID, map[string]any{"actions": body})
	mustStatus(t, w, http.StatusOK)
	changed = nil
	for _, a := range s.inspectionActions(s.anna, ins.ID) {
		if a.Type == "TREATMENT" && a.Details["lotNumber"] == "L-10" {
			changed = s.exportedDetails(anna.sub)[a.ID]
		}
	}
	if changed == nil || changed["quantity"] != 2.5 || changed["unit"] != "ml" {
		t.Errorf("treatment with a new lot number sent as shown stored as %v, want 2.5 ml", changed)
	}
	after = s.exportedDetails(anna.sub)
	for i, q := range []float64{2000, 1234, 12.34, 0.4} {
		found := false
		for _, d := range after {
			if d["quantity"] == q {
				found = true
			}
		}
		if !found {
			t.Errorf("treatment %d: %v no longer stored", i, q)
		}
	}
}
