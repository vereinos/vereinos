package api_test

import (
	"encoding/json"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// action is the body of an action of type typ with details.
func action(typ string, details map[string]any, more map[string]any) map[string]any {
	d := map[string]any{"type": typ}
	maps.Copy(d, details)
	out := map[string]any{"type": typ, "details": d}
	maps.Copy(out, more)
	return out
}

func frame(n int) map[string]any { return action("FRAME", map[string]any{"quantity": n}, nil) }

// actionJSON is what the tests read of an action.
type actionJSON struct {
	ID                string         `json:"id"`
	HiveID            string         `json:"hiveId"`
	InspectionID      *string        `json:"inspectionId"`
	HarvestID         *string        `json:"harvestId"`
	Date              string         `json:"date"`
	Type              string         `json:"type"`
	Notes             *string        `json:"notes"`
	Details           map[string]any `json:"details"`
	CreatedByUserName *string        `json:"createdByUserName"`
}

func (e *env) actions(c *http.Cookie, query string) []actionJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/actions"+query, nil)
	mustStatus(e.t, w, http.StatusOK)
	var list []actionJSON
	decodeBody(e.t, w, &list)
	return list
}

// frames returns the frame counts of the boxes of hive id by position.
func (e *env) frames(c *http.Cookie, id string) []int {
	e.t.Helper()
	w := e.call(c, "GET", "/api/hives/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var h struct {
		Boxes []struct {
			FrameCount int `json:"frameCount"`
		} `json:"boxes"`
	}
	decodeBody(e.t, w, &h)
	out := []int{}
	for _, b := range h.Boxes {
		out = append(out, b.FrameCount)
	}
	return out
}

func TestGoldenActions(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	var a, h idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach"}), &a)
	decodeBody(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID}), &h)
	date := map[string]any{"hiveId": h.ID, "date": "2026-10-20T17:00:00+02:00"}
	with := func(more map[string]any) map[string]any {
		out := maps.Clone(date)
		maps.Copy(out, more)
		return out
	}
	ids := map[string]string{}
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"feeding", action("FEEDING", map[string]any{"feedType": "Syrup 3:2", "amount": 0.5, "unit": "L", "concentration": "3:2",
			"waterAddedMl": 100}, with(map[string]any{"notes": "abends"}))},
		{"frame", action("FRAME", map[string]any{"quantity": -2}, date)},
		{"box-configuration", action("BOX_CONFIGURATION", map[string]any{"boxesAdded": 1, "boxesRemoved": 0, "framesAdded": 10,
			"framesRemoved": 0, "totalBoxes": 2, "totalFrames": 20, "boxes": []any{
				map[string]any{"type": "BROOD", "frameCount": 10}, map[string]any{"type": "HONEY", "frameCount": 10}}}, date)},
		{"maintenance", action("MAINTENANCE", map[string]any{"component": "BOTTOM_BOARD", "status": "CLEANED"}, date)},
		{"note", action("NOTE", map[string]any{"content": "Varroa-Windel eingeschoben"}, date)},
		// Without a date: now.
		{"other", action("OTHER", nil, map[string]any{"hiveId": h.ID, "notes": "Fluglochkeil gesetzt"})},
		// fromStatus is the status of the hive before.
		{"status-change", action("STATUS_CHANGE", map[string]any{"toStatus": "DEAD"}, with(map[string]any{"notes": "Varroa"}))},
	} {
		e.now = e.now.Add(time.Minute)
		w := e.call(ca, "POST", "/api/actions", tc.body)
		mustStatus(t, w, http.StatusCreated)
		golden(t, "action-create-"+tc.name, w)
		var x idJSON
		decodeBody(t, w, &x)
		ids[tc.name] = x.ID
	}
	// A helper's action shows his name.
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	mustStatus(t, e.call(cb, "POST", "/api/actions", action("FEEDING", map[string]any{"feedType": "FONDANT", "amount": 2.5,
		"unit": "kg"}, map[string]any{"hiveId": h.ID, "date": "2026-10-21T09:00:00.000Z"})), http.StatusCreated)
	w := e.call(ca, "GET", "/api/actions", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "action-list", w)

	e.now = e.now.Add(10 * time.Minute)
	w = e.call(ca, "PUT", "/api/actions/"+ids["feeding"], map[string]any{"date": "2026-10-22T08:00:00.000Z",
		"details": map[string]any{"type": "FEEDING", "feedType": "Zuckerwasser", "feedTypeId": "SYRUP_2_1", "amount": 2, "unit": "l"}})
	mustStatus(t, w, http.StatusOK)
	golden(t, "action-update", w)
	// The type changes with its details; notes stay unless sent.
	w = e.call(ca, "PUT", "/api/actions/"+ids["feeding"], action("OTHER", nil, nil))
	mustStatus(t, w, http.StatusOK)
	var other actionJSON
	decodeBody(t, w, &other)
	if other.Type != "OTHER" || other.Notes == nil || *other.Notes != "abends" || len(other.Details) != 1 {
		t.Fatalf("after a change of type: %+v", other)
	}
	if n := e.count("feeding_actions", "action_id = ?", ids["feeding"]); n != 0 {
		t.Errorf("%d feeding rows after the change of type", n)
	}
	// A NOTE keeps its content in the notes.
	w = e.call(ca, "PUT", "/api/actions/"+ids["note"], map[string]any{"notes": "Windel gezogen"})
	mustStatus(t, w, http.StatusOK)
	var note actionJSON
	decodeBody(t, w, &note)
	if note.Details["content"] != "Windel gezogen" || *note.Notes != "Windel gezogen" {
		t.Fatalf("note: %+v", note)
	}
	w = e.call(ca, "DELETE", "/api/actions/"+ids["frame"], nil)
	mustStatus(t, w, http.StatusOK)
	if got := w.Body.String(); got != `{"message":"Action deleted successfully"}`+"\n" {
		t.Fatalf("DELETE answer: %s", got)
	}
	if n := e.count("frame_actions", "1 = 1"); n != 0 {
		t.Errorf("%d frame rows after DELETE", n)
	}
	mustStatus(t, e.call(ca, "DELETE", "/api/actions/"+ids["frame"], nil), http.StatusNotFound)
}

// TestActionFilters: hiveId, type, startDate, endDate and the apiary;
// newest first, then by ID.
func TestActionFilters(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, b, h1, h2 idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "A"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "B"}), &b)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "1", "apiaryId": a.ID}), &h1)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "2", "apiaryId": b.ID}), &h2)
	add := func(hive idJSON, date string, body map[string]any) string {
		t.Helper()
		body = maps.Clone(body)
		body["hiveId"], body["date"] = hive.ID, date
		w := e.call(c, "POST", "/api/actions", body)
		mustStatus(t, w, http.StatusCreated)
		var x idJSON
		decodeBody(t, w, &x)
		return x.ID
	}
	other := action("OTHER", nil, nil)
	x1 := add(h1, "2026-10-01T10:00:00Z", other)
	x2 := add(h1, "2026-10-05T10:00:00Z", frame(1))
	x3 := add(h2, "2026-10-05T10:00:00Z", other)
	x4 := add(h2, "2026-10-09T10:00:00Z", frame(2))
	ids := func(query string) []string {
		out := []string{}
		for _, x := range e.actions(c, query) {
			out = append(out, x.ID)
		}
		return out
	}
	same := slices.Sorted(slices.Values([]string{x2, x3}))
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"", []string{x4, same[0], same[1], x1}},
		{"?hiveId=" + h1.ID, []string{x2, x1}},
		{"?type=FRAME", []string{x4, x2}},
		{"?type=TREATMENT", []string{}},
		{"?startDate=2026-10-05T10:00:00Z&endDate=2026-10-05T10:00:00Z", same},
		{"?apiaryId=" + b.ID, []string{x4, x3}},
		{"?apiaryId=all", []string{x4, same[0], same[1], x1}},
	} {
		if got := ids(tc.query); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.query, got, tc.want)
		}
	}
	r := httptest.NewRequest("GET", "/api/actions?apiaryId="+b.ID, nil)
	r.AddCookie(c)
	r.Header.Set("X-Apiary-Id", a.ID)
	w := e.do(r)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), x1) || strings.Contains(w.Body.String(), x3) {
		t.Errorf("x-apiary-id does not go first: %s", w.Body.String())
	}
}

// TestFeedingActions: the module derives amountG and sugarG from the
// built-in feed types and shows litres as Stockkarte does.
func TestFeedingActions(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	num := func(d map[string]any, k string) float64 {
		v, _ := d[k].(float64)
		return v
	}
	for _, tc := range []struct {
		name    string
		details map[string]any
		check   func(d map[string]any) bool
	}{
		{"syrup 2:1, 2 l", map[string]any{"feedTypeId": "SYRUP_2_1", "feedType": "Sirup", "amount": 2, "unit": "l"}, func(d map[string]any) bool {
			return num(d, "amountG") == 2660 && math.Abs(num(d, "sugarG")-1774.2) < 0.05 && num(d, "density") == 1.33 && num(d, "sugarContent") == 66.7
		}},
		{"label Syrup 3:2", map[string]any{"feedType": "Syrup 3:2", "amount": 1, "unit": "kg"}, func(d map[string]any) bool {
			return d["feedTypeId"] == "SYRUP_3_2" && num(d, "amountG") == 1000 && num(d, "sugarG") == 615
		}},
		{"amountG of the client is replaced", map[string]any{"feedType": "FONDANT", "amount": 1.5, "unit": "kg", "amountG": 7, "sugarG": 3},
			func(d map[string]any) bool { return num(d, "amountG") == 1500 && num(d, "sugarG") == 1320 }},
		{"0.5 L comes back as 500 ml", map[string]any{"feedType": "SYRUP_1_1", "amount": 0.5, "unit": "L"}, func(d map[string]any) bool {
			return num(d, "amount") == 500 && d["unit"] == "ml" && num(d, "enteredAmount") == 0.5 && d["enteredUnit"] == "l" &&
				num(d, "amountG") == 615
		}},
		{"free text", map[string]any{"feedType": "Eigenmischung", "amount": 2, "unit": "l", "amountG": 9}, func(d map[string]any) bool {
			_, g := d["amountG"]
			_, id := d["feedTypeId"]
			return !g && !id && d["unit"] == "l"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, "POST", "/api/actions", action("FEEDING", tc.details, map[string]any{"hiveId": h.ID}))
			mustStatus(t, w, http.StatusCreated)
			var x actionJSON
			decodeBody(t, w, &x)
			if !tc.check(x.Details) {
				t.Errorf("details: %v", x.Details)
			}
			// The same at an inspection.
			w = e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z",
				"actions": []any{action("FEEDING", tc.details, nil)}})
			mustStatus(t, w, http.StatusCreated)
			var in idJSON
			decodeBody(t, w, &in)
			var got struct {
				Actions []actionJSON `json:"actions"`
			}
			decodeBody(t, e.call(c, "GET", "/api/inspections/"+in.ID, nil), &got)
			if len(got.Actions) != 1 || !tc.check(got.Actions[0].Details) {
				t.Errorf("at an inspection: %+v", got.Actions)
			}
		})
	}
	mustStatus(t, e.call(c, "POST", "/api/actions", action("FEEDING", map[string]any{"feedType": "Eigen", "amount": 1, "unit": "kg",
		"feedTypeId": "0b5e6a3c-8f2d-4d7e-b1a9-2c4d6e8f0a1b"}, map[string]any{"hiveId": h.ID})), http.StatusBadRequest)
}

// TestFrameActions: frame actions at inspections keep the brood boxes up
// to date; actions of their own do not.
func TestFrameActions(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h, h2 idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Ableger", "apiaryId": a.ID, "boxes": []any{box(0, 5, "BROOD", nil)}}), &h2)
	start := []int{10, 8, 5}
	reset := func() {
		t.Helper()
		mustStatus(t, e.call(c, "PUT", "/api/hives/"+h.ID+"/boxes", map[string]any{"boxes": []any{
			box(0, 10, "BROOD", nil), box(1, 8, "BROOD", nil), box(2, 5, "HONEY", nil),
		}}), http.StatusOK)
	}
	inspect := func(actions ...any) string {
		t.Helper()
		w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "actions": actions})
		mustStatus(t, w, http.StatusCreated)
		var in idJSON
		decodeBody(t, w, &in)
		return in.ID
	}
	expect := func(step string, hive idJSON, want ...int) {
		t.Helper()
		if got := e.frames(c, hive.ID); !slices.Equal(got, want) {
			t.Fatalf("%s: frames %v, want %v", step, got, want)
		}
	}

	reset()
	inspect(frame(3))
	expect("+3", h, 10, 11, 5)
	reset()
	inspect(frame(-12))
	expect("-12", h, 6, 0, 5)
	reset()
	inspect(frame(2), frame(-1), action("OTHER", nil, nil))
	expect("+2 and -1", h, 10, 9, 5)

	reset()
	id := inspect(frame(2))
	expect("+2", h, 10, 10, 5)
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"actions": []any{frame(2)}}), http.StatusOK)
	expect("PATCH with the same actions", h, 10, 10, 5)
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"notes": "ohne Aktionen"}), http.StatusOK)
	expect("PATCH without actions", h, 10, 10, 5)
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"actions": []any{frame(1)}}), http.StatusOK)
	expect("PATCH from +2 to +1", h, 10, 9, 5)
	mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+id, nil), http.StatusOK)
	expect("DELETE without revertFrames", h, 10, 9, 5)

	reset()
	id = inspect(frame(-3))
	expect("-3", h, 10, 5, 5)
	mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+id+"?revertFrames=true", nil), http.StatusOK)
	expect("DELETE with revertFrames", h, start...)

	// Actions of their own change no box, nor do their changes.
	w := e.call(c, "POST", "/api/actions", action("FRAME", map[string]any{"quantity": 2}, map[string]any{"hiveId": h.ID}))
	mustStatus(t, w, http.StatusCreated)
	var x idJSON
	decodeBody(t, w, &x)
	mustStatus(t, e.call(c, "PUT", "/api/actions/"+x.ID, frame(-5)), http.StatusOK)
	mustStatus(t, e.call(c, "DELETE", "/api/actions/"+x.ID, nil), http.StatusOK)
	expect("POST /api/actions", h, start...)

	// A PATCH to another hive applies the difference there.
	id = inspect(frame(1))
	expect("+1", h, 10, 9, 5)
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"hiveId": h2.ID, "actions": []any{frame(3)}}), http.StatusOK)
	expect("old hive after the move", h, 10, 9, 5)
	expect("new hive after the move", h2, 7)
}

// TestFrameActionsAtInspectionEdited: PUT and DELETE /api/actions/{id} on
// an action of an inspection move the brood boxes as a PATCH of the
// inspection would, so the FRAME actions of an inspection always add up
// to what the boxes got, and revertFrames restores the start.
func TestFrameActionsAtInspectionEdited(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	// Room for 10 frames either way: nothing is cut at 0 or the capacity.
	total := func() int {
		t.Helper()
		n := 0
		for _, f := range e.frames(c, h.ID) {
			n += f
		}
		return n
	}
	note := action("NOTE", map[string]any{"content": "Windel"}, nil)
	put := func(ids []string, i int, body map[string]any) {
		t.Helper()
		mustStatus(t, e.call(c, "PUT", "/api/actions/"+ids[i], body), http.StatusOK)
	}
	del := func(ids []string, i int) {
		t.Helper()
		mustStatus(t, e.call(c, "DELETE", "/api/actions/"+ids[i], nil), http.StatusOK)
	}
	patch := func(id string, actions ...any) {
		t.Helper()
		mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"actions": actions}), http.StatusOK)
	}
	for _, tc := range []struct {
		name    string
		actions []any
		// edit changes the actions of inspection id, ids oldest first.
		edit func(id string, ids []string)
		// moved is how many frames the boxes got after edit.
		moved int
	}{
		{"PUT +3 to +1", []any{frame(3)}, func(_ string, ids []string) { put(ids, 0, frame(1)) }, 1},
		{"PUT -4 to +2", []any{frame(-4)}, func(_ string, ids []string) { put(ids, 0, frame(2)) }, 2},
		{"PUT FRAME to NOTE", []any{frame(2), frame(1)}, func(_ string, ids []string) { put(ids, 0, note) }, 1},
		{"PUT NOTE to FRAME", []any{note}, func(_ string, ids []string) { put(ids, 0, frame(4)) }, 4},
		{"PUT only the date", []any{frame(2)}, func(_ string, ids []string) {
			put(ids, 0, map[string]any{"date": "2026-10-21T10:00:00.000Z"})
		}, 2},
		{"PUT only the notes", []any{frame(-2)}, func(_ string, ids []string) { put(ids, 0, map[string]any{"notes": "zwei raus"}) }, -2},
		{"DELETE +3 of +3 and -1", []any{frame(3), frame(-1)}, func(_ string, ids []string) { del(ids, 0) }, -1},
		{"DELETE the only one", []any{frame(-3)}, func(_ string, ids []string) { del(ids, 0) }, 0},
		{"DELETE a NOTE", []any{frame(2), note}, func(_ string, ids []string) { del(ids, 1) }, 2},
		{"PUT, then PATCH", []any{frame(3), frame(1)}, func(id string, ids []string) {
			put(ids, 0, frame(5))
			patch(id, frame(5), frame(-2))
		}, 3},
		{"PATCH, then PUT and DELETE", []any{frame(1)}, func(id string, _ []string) {
			patch(id, frame(1), frame(2), frame(4))
			ids := e.inspectionActionIDs(c, id)
			put(ids, 1, frame(-1))
			del(ids, 2)
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, e.call(c, "PUT", "/api/hives/"+h.ID+"/boxes", map[string]any{"boxes": []any{
				box(0, 5, "BROOD", nil), box(1, 5, "BROOD", nil), box(2, 5, "HONEY", nil),
			}}), http.StatusOK)
			before := total()
			w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "actions": tc.actions})
			mustStatus(t, w, http.StatusCreated)
			var in idJSON
			decodeBody(t, w, &in)
			tc.edit(in.ID, e.inspectionActionIDs(c, in.ID))
			sum := 0
			for _, x := range e.inspectionActions(c, in.ID) {
				if x.Type == "FRAME" {
					sum += int(x.Details["quantity"].(float64))
				}
			}
			if got := total() - before; got != sum || got != tc.moved {
				t.Fatalf("boxes got %d frames, the FRAME actions say %d, want %d", got, sum, tc.moved)
			}
			mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+in.ID+"?revertFrames=true", nil), http.StatusOK)
			// The total comes back; which brood box holds the frames
			// depends on the order of the steps, as in Stockkarte.
			if got := total(); got != before {
				t.Fatalf("after revertFrames: %d frames %v, want %d", got, e.frames(c, h.ID), before)
			}
		})
	}
}

// inspectionActions returns the actions of inspection id, oldest first.
func (e *env) inspectionActions(c *http.Cookie, id string) []actionJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/inspections/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var in struct {
		Actions []actionJSON `json:"actions"`
	}
	decodeBody(e.t, w, &in)
	return in.Actions
}

func (e *env) inspectionActionIDs(c *http.Cookie, id string) []string {
	e.t.Helper()
	var ids []string
	for _, x := range e.inspectionActions(c, id) {
		ids = append(ids, x.ID)
	}
	return ids
}

// TestBoxConfigurationActions: PUT …/boxes logs a change of the number of
// boxes or frames in one BOX_CONFIGURATION action.
func TestBoxConfigurationActions(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID, "boxes": []any{box(0, 10, "BROOD", nil)}}), &h)
	path := "/api/hives/" + h.ID + "/boxes"
	logged := func() []actionJSON { return e.actions(c, "?type=BOX_CONFIGURATION") }
	if got := logged(); len(got) != 0 {
		t.Fatalf("logged on create: %+v", got)
	}
	two := map[string]any{"boxes": []any{box(0, 10, "BROOD", nil), box(1, 9, "HONEY", nil)}}
	e.now = e.now.Add(10 * time.Minute)
	mustStatus(t, e.call(c, "PUT", path, two), http.StatusOK)
	got := logged()
	if len(got) != 1 {
		t.Fatalf("logged: %+v", got)
	}
	want := map[string]any{"type": "BOX_CONFIGURATION", "boxesAdded": 1.0, "boxesRemoved": 0.0, "framesAdded": 9.0, "framesRemoved": 0.0,
		"totalBoxes": 2.0, "totalFrames": 19.0, "boxes": []any{
			map[string]any{"type": "BROOD", "frameCount": 10.0}, map[string]any{"type": "HONEY", "frameCount": 9.0}}}
	x := got[0]
	if !mapsEqual(x.Details, want) || x.InspectionID != nil || x.CreatedByUserName != nil || x.Date != store.FormatTime(e.now) ||
		x.Notes == nil || *x.Notes != "Box configuration updated: +1 boxes +9 frames" || x.HiveID != h.ID {
		t.Fatalf("logged: %+v", x)
	}
	if n := e.count("actions", "created_by_sub IS NULL"); n != 1 {
		t.Errorf("%d actions without creator", n)
	}
	// The same boxes again, or others with the same numbers: no log.
	mustStatus(t, e.call(c, "PUT", path, two), http.StatusOK)
	mustStatus(t, e.call(c, "PUT", path, map[string]any{"boxes": []any{box(0, 9, "BROOD", nil), box(1, 10, "HONEY", nil)}}), http.StatusOK)
	if got := logged(); len(got) != 1 {
		t.Fatalf("logged again: %+v", got)
	}
	// Fewer frames.
	e.now = e.now.Add(time.Minute)
	mustStatus(t, e.call(c, "PUT", path, map[string]any{"boxes": []any{box(0, 9, "BROOD", nil), box(1, 6, "HONEY", nil)}}), http.StatusOK)
	if got := logged(); len(got) != 2 || got[0].Details["framesRemoved"] != 4.0 || *got[0].Notes != "Box configuration updated: -4 frames" {
		t.Fatalf("fewer frames: %+v", got)
	}
	// A refused PUT logs nothing.
	mustStatus(t, e.call(c, "PUT", path, map[string]any{"boxes": []any{box(0, 9, "ATTIC", nil)}}), http.StatusBadRequest)
	if n := e.count("actions", "1 = 1"); n != 2 {
		t.Errorf("%d actions after a refused PUT", n)
	}
}

func mapsEqual(a, b map[string]any) bool {
	return jsonText(a) == jsonText(b)
}

// jsonText is v as JSON; maps come with sorted keys.
func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TestActionValidation: every refused body is 400, nothing is stored, and
// no error repeats a value.
func TestActionValidation(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	var in, x idJSON
	decodeBody(t, e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z"}), &in)
	decodeBody(t, e.call(c, "POST", "/api/actions", action("NOTE", map[string]any{"content": "erst"}, map[string]any{"hiveId": h.ID})), &x)
	const secret = "Geheimnis der Halterin "
	post := func(typ string, details map[string]any, more map[string]any) map[string]any {
		m := map[string]any{"hiveId": h.ID, "notes": secret}
		maps.Copy(m, more)
		return action(typ, details, m)
	}
	feeding := func(more map[string]any) map[string]any {
		d := map[string]any{"feedType": secret, "amount": 1, "unit": "kg"}
		maps.Copy(d, more)
		return post("FEEDING", d, nil)
	}
	treat := func(more map[string]any) map[string]any {
		d := map[string]any{"product": secret, "unit": "ml", "lotNumber": secret}
		maps.Copy(d, more)
		return post("TREATMENT", d, nil)
	}
	boxConfig := func(more map[string]any) map[string]any {
		d := map[string]any{"boxesAdded": 0, "boxesRemoved": 0, "framesAdded": 0, "framesRemoved": 0, "totalBoxes": 1, "totalFrames": 10}
		maps.Copy(d, more)
		for k, v := range d {
			if v == nil {
				delete(d, k)
			}
		}
		return post("BOX_CONFIGURATION", d, nil)
	}
	many := make([]any, 51)
	for i := range many {
		many[i] = frame(1)
	}
	inspection := func(actions any) map[string]any {
		return map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "notes": secret, "actions": actions}
	}
	cases := []struct {
		name, method, path string
		body               any
		// value must not show in the error.
		value string
	}{
		{"unknown field", "POST", "/api/actions", post("OTHER", nil, map[string]any{"mood": "gut"}), ""},
		{"no hive", "POST", "/api/actions", map[string]any{"type": "OTHER", "details": map[string]any{"type": "OTHER"}}, ""},
		{"hive no UUID", "POST", "/api/actions", post("OTHER", nil, map[string]any{"hiveId": "volk"}), ""},
		{"hive null", "POST", "/api/actions", post("OTHER", nil, map[string]any{"hiveId": nil}), ""},
		{"no type", "POST", "/api/actions", map[string]any{"hiveId": h.ID, "details": map[string]any{"type": "OTHER"}}, ""},
		{"unknown type", "POST", "/api/actions", post("WATERING", nil, nil), "WATERING"},
		{"treatment without product", "POST", "/api/actions", post("TREATMENT", map[string]any{"unit": "ml"}, nil), ""},
		{"treatment product empty", "POST", "/api/actions", treat(map[string]any{"product": ""}), ""},
		{"treatment product too long", "POST", "/api/actions", treat(map[string]any{"product": strings.Repeat(secret, 9)}), ""},
		{"treatment without unit", "POST", "/api/actions", post("TREATMENT", map[string]any{"product": secret}, nil), ""},
		{"treatment unit", "POST", "/api/actions", treat(map[string]any{"unit": "Tropfen"}), "Tropfen"},
		{"treatment quantity 0", "POST", "/api/actions", treat(map[string]any{"quantity": 0}), ""},
		{"treatment quantity too large", "POST", "/api/actions", treat(map[string]any{"quantity": 1000001}), "1000001"},
		{"treatment productId no UUID", "POST", "/api/actions", treat(map[string]any{"productId": "Oxalsaeure"}), "Oxalsaeure"},
		{"treatment productId unknown", "POST", "/api/actions", treat(map[string]any{"productId": store.NewUUID()}), ""},
		{"treatment lot too long", "POST", "/api/actions", treat(map[string]any{"lotNumber": strings.Repeat(secret, 5)}), ""},
		{"treatment duration too long", "POST", "/api/actions", treat(map[string]any{"duration": strings.Repeat(secret, 5)}), ""},
		{"treatment mite count method", "POST", "/api/actions", treat(map[string]any{"miteCountMethod": "LUPE"}), "LUPE"},
		{"treatment mites before", "POST", "/api/actions", treat(map[string]any{"miteCountBefore": -1}), ""},
		{"treatment mites after", "POST", "/api/actions", treat(map[string]any{"miteCountAfter": 1000001}), "1000001"},
		{"treatment sample size", "POST", "/api/actions", treat(map[string]any{"miteSampleSize": 2.5}), "2.5"},
		{"treatment sample size 0", "POST", "/api/actions", treat(map[string]any{"miteSampleSize": 0}), ""},
		{"treatment unknown field", "POST", "/api/actions", treat(map[string]any{"withdrawalPeriodDays": 3}), ""},
		{"treatment at an inspection", "POST", "/api/inspections", inspection([]any{action("TREATMENT", map[string]any{"product": secret,
			"unit": "ml", "productId": store.NewUUID()}, nil)}), ""},
		{"HARVEST", "POST", "/api/actions", post("HARVEST", map[string]any{"amount": 10, "unit": "kg"}, nil), ""},
		{"status change without toStatus", "POST", "/api/actions", post("STATUS_CHANGE", nil, nil), ""},
		{"status change toStatus", "POST", "/api/actions", post("STATUS_CHANGE", map[string]any{"toStatus": "HAPPY"}, nil), "HAPPY"},
		{"status change fromStatus", "POST", "/api/actions", post("STATUS_CHANGE", map[string]any{"fromStatus": "SAD", "toStatus": "DEAD"}, nil), "SAD"},
		{"status change unknown field", "POST", "/api/actions", post("STATUS_CHANGE", map[string]any{"toStatus": "DEAD", "reason": "x"}, nil), ""},
		{"SPLIT", "POST", "/api/actions", post("SPLIT", map[string]any{"framesMoved": 2, "queenDisposition": "MOVED_TO_NEW"}, nil), ""},
		{"SPLIT at an inspection", "POST", "/api/inspections", inspection([]any{action("SPLIT", map[string]any{"framesMoved": 2,
			"queenDisposition": "MOVED_TO_NEW"}, nil)}), ""},
		{"type and details.type differ", "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "FEEDING",
			"details": map[string]any{"type": "FRAME", "quantity": 1}}, ""},
		{"no details", "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "OTHER"}, ""},
		{"details null", "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "OTHER", "details": nil}, ""},
		{"details without type", "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "OTHER", "details": map[string]any{}}, ""},
		{"details no object", "POST", "/api/actions", map[string]any{"hiveId": h.ID, "type": "OTHER", "details": 5}, ""},
		{"notes too long", "POST", "/api/actions", post("OTHER", nil, map[string]any{"notes": strings.Repeat(secret, 500)}), ""},
		{"date", "POST", "/api/actions", post("OTHER", nil, map[string]any{"date": "20.10.2026"}), "20.10.2026"},
		{"feedType missing", "POST", "/api/actions", post("FEEDING", map[string]any{"amount": 1, "unit": "kg"}, nil), ""},
		{"feedType empty", "POST", "/api/actions", feeding(map[string]any{"feedType": ""}), ""},
		{"feedType too long", "POST", "/api/actions", feeding(map[string]any{"feedType": strings.Repeat("Geheimnis", 12)}), ""},
		{"amount 0", "POST", "/api/actions", feeding(map[string]any{"amount": 0}), ""},
		{"amount negative", "POST", "/api/actions", feeding(map[string]any{"amount": -1}), ""},
		{"amount too large", "POST", "/api/actions", feeding(map[string]any{"amount": 1000001}), "1000001"},
		{"amount missing", "POST", "/api/actions", post("FEEDING", map[string]any{"feedType": "x", "unit": "kg"}, nil), ""},
		{"amount as text", "POST", "/api/actions", feeding(map[string]any{"amount": "viel"}), "viel"},
		{"unit missing", "POST", "/api/actions", post("FEEDING", map[string]any{"feedType": "x", "amount": 1}, nil), ""},
		{"unit too long", "POST", "/api/actions", feeding(map[string]any{"unit": "Geheimnis-Einheit-123"}), ""},
		{"concentration too long", "POST", "/api/actions", feeding(map[string]any{"concentration": "Geheimnis-Mischung-12"}), ""},
		{"enteredAmount 0", "POST", "/api/actions", feeding(map[string]any{"enteredAmount": 0}), ""},
		{"enteredUnit", "POST", "/api/actions", feeding(map[string]any{"enteredUnit": "cup"}), "cup"},
		{"density 0", "POST", "/api/actions", feeding(map[string]any{"density": 0}), ""},
		{"density too large", "POST", "/api/actions", feeding(map[string]any{"density": 2.125}), "2.125"},
		{"sugarContent too large", "POST", "/api/actions", feeding(map[string]any{"sugarContent": 100.5}), "100.5"},
		{"sugarContent negative", "POST", "/api/actions", feeding(map[string]any{"sugarContent": -1}), ""},
		{"waterAddedMl negative", "POST", "/api/actions", feeding(map[string]any{"waterAddedMl": -1}), ""},
		{"waterAddedMl too large", "POST", "/api/actions", feeding(map[string]any{"waterAddedMl": 1000001}), "1000001"},
		{"amountG 0", "POST", "/api/actions", feeding(map[string]any{"amountG": 0}), ""},
		{"sugarG negative", "POST", "/api/actions", feeding(map[string]any{"sugarG": -1}), ""},
		{"feedTypeId custom", "POST", "/api/actions", feeding(map[string]any{"feedTypeId": "0b5e6a3c-8f2d-4d7e-b1a9-2c4d6e8f0a1b"}), "0b5e6a3c"},
		{"feedTypeId unknown", "POST", "/api/actions", feeding(map[string]any{"feedTypeId": "SIRUP_GEHEIM"}), "SIRUP_GEHEIM"},
		{"feeding unknown field", "POST", "/api/actions", feeding(map[string]any{"brand": "x"}), ""},
		{"frame fraction", "POST", "/api/actions", post("FRAME", map[string]any{"quantity": 1.5}, nil), "1.5"},
		{"frame too many", "POST", "/api/actions", post("FRAME", map[string]any{"quantity": 1001}, nil), "1001"},
		{"frame too few", "POST", "/api/actions", post("FRAME", map[string]any{"quantity": -1001}, nil), "-1001"},
		{"frame missing", "POST", "/api/actions", post("FRAME", nil, nil), ""},
		{"maintenance component", "POST", "/api/actions", post("MAINTENANCE", map[string]any{"component": "ROOF", "status": "CLEANED"}, nil), "ROOF"},
		{"maintenance status", "POST", "/api/actions", post("MAINTENANCE", map[string]any{"component": "BOX", "status": "BROKEN"}, nil), "BROKEN"},
		{"maintenance missing", "POST", "/api/actions", post("MAINTENANCE", map[string]any{"status": "CLEANED"}, nil), ""},
		{"note empty", "POST", "/api/actions", post("NOTE", map[string]any{"content": ""}, nil), ""},
		{"note missing", "POST", "/api/actions", post("NOTE", nil, nil), ""},
		{"note too long", "POST", "/api/actions", post("NOTE", map[string]any{"content": strings.Repeat(secret, 500)}, nil), ""},
		{"note unknown field", "POST", "/api/actions", post("NOTE", map[string]any{"content": "x", "title": "y"}, nil), ""},
		{"other with a field", "POST", "/api/actions", post("OTHER", map[string]any{"what": "x"}, nil), ""},
		{"box config negative", "POST", "/api/actions", boxConfig(map[string]any{"boxesAdded": -1}), ""},
		{"box config fraction", "POST", "/api/actions", boxConfig(map[string]any{"framesAdded": 2.5}), "2.5"},
		{"box config too large", "POST", "/api/actions", boxConfig(map[string]any{"totalFrames": 20001}), "20001"},
		{"box config missing", "POST", "/api/actions", boxConfig(map[string]any{"totalFrames": nil}), ""},
		{"box config boxes", "POST", "/api/actions", boxConfig(map[string]any{"boxes": slices.Repeat([]any{map[string]any{"type": "BROOD", "frameCount": 1}}, 21)}), ""},
		{"box config box type", "POST", "/api/actions", boxConfig(map[string]any{"boxes": []any{map[string]any{"type": "ATTIC", "frameCount": 1}}}), "ATTIC"},
		{"box config frame count", "POST", "/api/actions", boxConfig(map[string]any{"boxes": []any{map[string]any{"type": "BROOD", "frameCount": 1001}}}), "1001"},
		{"51 actions", "POST", "/api/inspections", inspection(many), ""},
		{"actions null", "POST", "/api/inspections", inspection(nil), ""},
		{"action without type", "POST", "/api/inspections", inspection([]any{map[string]any{"details": map[string]any{"type": "OTHER"}}}), ""},
		{"HARVEST at an inspection", "POST", "/api/inspections", inspection([]any{action("HARVEST", map[string]any{"amount": 10, "unit": "kg"}, nil)}), ""},
		{"HARVEST by patch", "PATCH", "/api/inspections/" + in.ID, map[string]any{"actions": []any{action("HARVEST", map[string]any{"amount": 10, "unit": "kg"}, nil)}}, ""},
		{"HARVEST by put", "PUT", "/api/actions/" + x.ID, action("HARVEST", map[string]any{"amount": 10, "unit": "kg"}, nil), ""},
		{"action with hiveId", "POST", "/api/inspections", inspection([]any{action("OTHER", nil, map[string]any{"hiveId": h.ID})}), ""},
		{"action with date", "POST", "/api/inspections", inspection([]any{action("OTHER", nil, map[string]any{"date": "2026-10-20T10:00:00Z"})}), ""},
		{"action out of range", "POST", "/api/inspections", inspection([]any{frame(1), map[string]any{"type": "FRAME", "details": map[string]any{"type": "FRAME", "quantity": 4711}}}), "4711"},
		{"patch actions", "PATCH", "/api/inspections/" + in.ID, map[string]any{"actions": []any{post("OTHER", nil, nil)}}, ""},
		{"patch 51 actions", "PATCH", "/api/inspections/" + in.ID, map[string]any{"actions": many}, ""},
		{"put hiveId", "PUT", "/api/actions/" + x.ID, map[string]any{"hiveId": h.ID}, ""},
		{"put type without details", "PUT", "/api/actions/" + x.ID, map[string]any{"type": "OTHER"}, ""},
		{"put details of another type", "PUT", "/api/actions/" + x.ID, map[string]any{"details": map[string]any{"type": "OTHER"}}, ""},
		{"put note emptied", "PUT", "/api/actions/" + x.ID, map[string]any{"notes": ""}, ""},
		{"put unsupported", "PUT", "/api/actions/" + x.ID, action("SPLIT", map[string]any{"framesMoved": 1, "queenDisposition": "MOVED_TO_NEW"}, nil), ""},
		{"put type null", "PUT", "/api/actions/" + x.ID, map[string]any{"type": nil}, ""},
		{"put date", "PUT", "/api/actions/" + x.ID, map[string]any{"date": "morgen"}, "morgen"},
		{"put notes too long", "PUT", "/api/actions/" + x.ID, map[string]any{"notes": strings.Repeat(secret, 500)}, ""},
		{"filter type", "GET", "/api/actions?type=WATERING", nil, "WATERING"},
		{"filter hive", "GET", "/api/actions?hiveId=volk", nil, "volk"},
		{"filter start", "GET", "/api/actions?startDate=gestern", nil, "gestern"},
		{"filter end", "GET", "/api/actions?endDate=2026-13-01T00:00:00Z", nil, "2026-13"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, tc.method, tc.path, tc.body)
			mustStatus(t, w, http.StatusBadRequest)
			body := w.Body.String()
			if strings.Contains(body, "Geheimnis") || tc.value != "" && strings.Contains(body, tc.value) {
				t.Fatalf("the error repeats a value: %s", body)
			}
			if strings.HasPrefix(tc.name, "HARVEST") && !strings.Contains(body, "HARVEST actions are created by finishing a harvest") {
				t.Errorf("message: %s", body)
			}
			if strings.HasSuffix(tc.name, "productId unknown") || tc.name == "treatment at an inspection" {
				if !strings.Contains(body, "Unknown treatment product") {
					t.Errorf("message: %s", body)
				}
			}
			if strings.HasPrefix(tc.name, "SPLIT") || tc.name == "put unsupported" {
				if !strings.Contains(body, "SPLIT actions are created by splitting a hive") {
					t.Errorf("message: %s", body)
				}
			}
		})
	}
	if n := e.count("actions", "1 = 1"); n != 1 {
		t.Fatalf("%d actions stored, want 1", n)
	}
	if n := e.count("inspections", "1 = 1"); n != 1 {
		t.Fatalf("%d inspections stored, want 1", n)
	}
	if n := e.count("actions", "notes = 'erst'"); n != 1 {
		t.Fatal("a refused PUT changed the action")
	}
	// 50 actions are fine; empty notes of an action are no notes.
	w := e.call(c, "POST", "/api/inspections", inspection(many[:50]))
	mustStatus(t, w, http.StatusCreated)
	w = e.call(c, "POST", "/api/actions", action("OTHER", nil, map[string]any{"hiveId": h.ID, "notes": ""}))
	mustStatus(t, w, http.StatusCreated)
	if strings.Contains(w.Body.String(), `"notes"`) {
		t.Errorf("empty notes in the answer: %s", w.Body.String())
	}
}

// TestActionIDOR: nothing of Dieter's apiary B is reached from A, in
// every role there.
func TestActionIDOR(t *testing.T) {
	s := newShared(t)
	w := s.call(s.dieter, "POST", "/api/actions", action("NOTE", map[string]any{"content": "Dieters"}, map[string]any{"hiveId": s.hb.ID}))
	mustStatus(t, w, http.StatusCreated)
	var xb idJSON
	decodeBody(t, w, &xb)
	for _, c := range []*http.Cookie{s.anna, s.bernd, s.clara} {
		for _, tc := range []struct {
			method, path string
			body         any
		}{
			{"GET", "/api/actions/" + xb.ID, nil},
			{"PUT", "/api/actions/" + xb.ID, map[string]any{"notes": "meins"}},
			{"DELETE", "/api/actions/" + xb.ID, nil},
			{"POST", "/api/actions", action("OTHER", nil, map[string]any{"hiveId": s.hb.ID})},
			{"GET", "/api/actions?apiaryId=" + s.b.ID, nil},
		} {
			if w := s.call(c, tc.method, tc.path, tc.body); w.Code != http.StatusNotFound {
				t.Errorf("%s %s: %d", tc.method, tc.path, w.Code)
			}
		}
		r := httptest.NewRequest("GET", "/api/actions", nil)
		r.AddCookie(c)
		r.Header.Set("X-Apiary-Id", s.b.ID)
		mustStatus(t, s.do(r), http.StatusNotFound)
		if got := s.actions(c, "?hiveId="+s.hb.ID); len(got) != 0 {
			t.Errorf("actions of B's hive: %+v", got)
		}
		for _, x := range s.actions(c, "") {
			if x.ID == xb.ID {
				t.Error("B's action in the list")
			}
		}
	}
	if s.count("actions", "id = ? AND notes = 'Dieters' AND hive_id = ?", xb.ID, s.hb.ID) != 1 || s.count("actions", "hive_id = ?", s.hb.ID) != 1 {
		t.Fatal("B's actions changed")
	}
}

// TestActionCascade: deleting an inspection, a hive or an apiary takes the
// actions with their details along; a PATCH of hive or date moves them.
func TestActionCascade(t *testing.T) {
	tables := []string{"actions", "feeding_actions", "frame_actions", "box_configuration_actions", "maintenance_actions"}
	all := []any{
		action("FEEDING", map[string]any{"feedType": "FONDANT", "amount": 1, "unit": "kg"}, nil), frame(1),
		action("BOX_CONFIGURATION", map[string]any{"boxesAdded": 1, "boxesRemoved": 0, "framesAdded": 1, "framesRemoved": 0,
			"totalBoxes": 1, "totalFrames": 1}, nil),
		action("MAINTENANCE", map[string]any{"component": "COVER", "status": "REPLACED"}, nil),
		action("NOTE", map[string]any{"content": "x"}, nil), action("OTHER", nil, nil),
	}
	setup := func(t *testing.T) (*env, *http.Cookie, idJSON, idJSON, idJSON) {
		e := newEnv(t)
		c := e.signIn(anna)
		var a, h, in idJSON
		decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
		decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
		w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "actions": all})
		mustStatus(t, w, http.StatusCreated)
		decodeBody(t, w, &in)
		for _, body := range all {
			b := maps.Clone(body.(map[string]any))
			b["hiveId"] = h.ID
			mustStatus(t, e.call(c, "POST", "/api/actions", b), http.StatusCreated)
		}
		for _, table := range tables {
			if e.count(table, "1 = 1") == 0 {
				t.Fatalf("no rows in %s", table)
			}
		}
		return e, c, a, h, in
	}
	empty := func(t *testing.T, e *env, where string, args ...any) {
		t.Helper()
		for _, table := range tables {
			w := where
			if table != "actions" {
				w = "action_id IN (SELECT id FROM actions WHERE " + where + ")"
			}
			if n := e.count(table, w, args...); n != 0 {
				t.Errorf("%d rows in %s", n, table)
			}
		}
	}
	t.Run("inspection", func(t *testing.T) {
		e, c, _, _, in := setup(t)
		mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+in.ID, nil), http.StatusOK)
		if n := e.count("actions", "inspection_id IS NOT NULL"); n != 0 {
			t.Errorf("%d actions of the inspection left", n)
		}
		if n := e.count("feeding_actions", "1 = 1"); n != 1 {
			t.Errorf("%d feedings, want the one of its own", n)
		}
		// Details whose action went are gone too.
		for _, table := range tables[1:] {
			if n := e.count(table, "action_id NOT IN (SELECT id FROM actions)"); n != 0 {
				t.Errorf("%d orphans in %s", n, table)
			}
		}
	})
	t.Run("hive", func(t *testing.T) {
		e, c, _, h, _ := setup(t)
		mustStatus(t, e.call(c, "DELETE", "/api/hives/"+h.ID+"/permanent", nil), http.StatusNoContent)
		empty(t, e, "1 = 1")
		for _, table := range tables {
			if n := e.count(table, "1 = 1"); n != 0 {
				t.Errorf("%d rows in %s", n, table)
			}
		}
	})
	t.Run("apiary", func(t *testing.T) {
		e, c, a, _, _ := setup(t)
		mustStatus(t, e.call(c, "DELETE", "/api/apiaries/"+a.ID, nil), http.StatusOK)
		for _, table := range tables {
			if n := e.count(table, "1 = 1"); n != 0 {
				t.Errorf("%d rows in %s", n, table)
			}
		}
	})
	t.Run("patch moves", func(t *testing.T) {
		e, c, a, h, in := setup(t)
		var h2 idJSON
		decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": a.ID}), &h2)
		mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"hiveId": h2.ID}), http.StatusOK)
		if n := e.count("actions", "inspection_id = ? AND hive_id = ?", in.ID, h2.ID); n != len(all) {
			t.Errorf("%d actions moved with the inspection", n)
		}
		if n := e.count("actions", "inspection_id IS NULL AND hive_id = ?", h.ID); n != len(all) {
			t.Errorf("%d actions of their own stayed", n)
		}
		mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"date": "2026-10-23T08:00:00+02:00"}), http.StatusOK)
		list := e.actions(c, "?hiveId="+h2.ID)
		if len(list) != len(all) {
			t.Fatalf("actions of the new hive: %+v", list)
		}
		for _, x := range list {
			if x.Date != "2026-10-23T06:00:00.000Z" || x.InspectionID == nil || *x.InspectionID != in.ID {
				t.Errorf("action after the PATCH: %+v", x)
			}
		}
		empty(t, e, "inspection_id = ? AND hive_id = ?", in.ID, h.ID)
	})
}

// TestActionAuthor: the name of the creator of an action comes at run
// time; the link goes with the creator's erase or 30 days after it went
// missing, and the action stays.
func TestActionAuthor(t *testing.T) {
	create := func(s *shared) (own, at string) {
		t.Helper()
		w := s.call(s.bernd, "POST", "/api/actions", action("FEEDING", map[string]any{"feedType": "FONDANT", "amount": 1, "unit": "kg"},
			map[string]any{"hiveId": s.h.ID, "notes": "von Bernd"}))
		mustStatus(t, w, http.StatusCreated)
		var x idJSON
		decodeBody(t, w, &x)
		w = s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": []any{frame(1)}})
		mustStatus(t, w, http.StatusOK)
		var in struct {
			Actions []actionJSON `json:"actions"`
		}
		decodeBody(t, s.call(s.anna, "GET", "/api/inspections/"+s.i.ID, nil), &in)
		if len(in.Actions) != 1 {
			t.Fatalf("actions of the inspection: %+v", in.Actions)
		}
		return x.ID, in.Actions[0].ID
	}
	names := func(s *shared, c *http.Cookie) map[string]*string {
		out := map[string]*string{}
		for _, x := range s.actions(c, "") {
			out[x.ID] = x.CreatedByUserName
		}
		return out
	}
	is := func(got *string, want string) bool { return got != nil && *got == want }

	t.Run("names and erase", func(t *testing.T) {
		s := newShared(t)
		own, at := create(s)
		for _, c := range []*http.Cookie{s.anna, s.bernd, s.clara} {
			n := names(s, c)
			if !is(n[own], bernd.name) || !is(n[at], bernd.name) || !is(n[s.x.ID], anna.name) {
				t.Errorf("names: %v", n)
			}
		}
		var ex struct {
			AuthoredActions []map[string]any `json:"authoredActions"`
		}
		w := s.vosExport(bernd.sub)
		decodeBody(t, w, &ex)
		if len(ex.AuthoredActions) != 2 || strings.Contains(w.Body.String(), "von Bernd") || strings.Contains(w.Body.String(), "FONDANT") {
			t.Errorf("export of the helper: %s", w.Body.String())
		}
		for _, a := range ex.AuthoredActions {
			if len(a) != 6 || a["apiaryId"] != s.a.ID || a["hiveId"] != s.h.ID {
				t.Errorf("authored action: %v", a)
			}
		}
		mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
		n := names(s, s.anna)
		if n[own] != nil || n[at] != nil || !is(n[s.x.ID], anna.name) {
			t.Errorf("names after the erase: %v", n)
		}
		if s.count("actions", "created_by_sub = ?", bernd.sub) != 0 || s.count("actions", "id IN (?, ?) AND created_by_sub IS NULL", own, at) != 2 ||
			s.count("feeding_actions", "action_id = ?", own) != 1 {
			t.Error("the link stayed, or the action went")
		}
	})

	t.Run("PATCH with the same actions keeps them", func(t *testing.T) {
		s := newShared(t)
		list := []any{
			action("FEEDING", map[string]any{"feedTypeId": "SYRUP_2_1", "feedType": "Sirup", "amount": 0.5, "unit": "L"},
				map[string]any{"notes": "abends"}),
			frame(1),
			action("MAINTENANCE", map[string]any{"component": "BOX", "status": "REPLACED"}, nil),
			action("NOTE", map[string]any{"content": "ruhig"}, nil),
			action("OTHER", nil, nil),
		}
		mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": list}), http.StatusOK)
		authors := func() map[string]*string {
			out := map[string]*string{}
			for _, x := range s.inspectionActions(s.anna, s.i.ID) {
				out[x.ID] = x.CreatedByUserName
			}
			return out
		}
		was := authors()
		if len(was) != len(list) {
			t.Fatalf("actions: %v", was)
		}
		reversed := slices.Clone(list)
		slices.Reverse(reversed)
		for _, body := range []map[string]any{{"actions": list}, {"actions": reversed}, {"notes": "nur die Notiz"}} {
			mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, body), http.StatusOK)
			now := authors()
			if len(now) != len(was) {
				t.Fatalf("%v: actions %v, want %v", body, now, was)
			}
			for id := range was {
				if !is(now[id], anna.name) {
					t.Fatalf("%v: action %s now by %v, want Anna", body, id, now[id])
				}
			}
		}
		if s.count("actions", "inspection_id = ? AND created_by_sub = ?", s.i.ID, anna.sub) != len(list) {
			t.Error("created_by_sub changed")
		}

		// One changed and one new: only those are Bernd's, the one left
		// out goes.
		changed := slices.Clone(list[:4])
		changed[1] = frame(2)
		changed = append(changed, action("NOTE", map[string]any{"content": "neu"}, nil))
		mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": changed}), http.StatusOK)
		annas, bernds := 0, 0
		for id, by := range authors() {
			switch {
			case is(by, anna.name) && was[id] != nil:
				annas++
			case is(by, bernd.name) && was[id] == nil:
				bernds++
			default:
				t.Errorf("action %s by %v", id, by)
			}
		}
		if annas != 3 || bernds != 2 {
			t.Errorf("Anna's %d, want 3; Bernd's %d, want 2", annas, bernds)
		}
	})

	t.Run("missing for 30 days", func(t *testing.T) {
		s := newShared(t)
		own, at := create(s)
		mustStatus(t, s.call(s.bernd, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNoContent)
		// Only actions: the inspection was Anna's.
		if s.count("inspections", "created_by_sub = ?", bernd.sub) != 0 {
			t.Fatal("Bernd created an inspection")
		}
		s.setDirectory(anna, clara, dieter, erika)
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("missing_authors", "sub = ?", bernd.sub) != 1 {
			t.Fatal("Bernd not noted as missing")
		}
		s.now = s.now.Add(store.MissingRetention - time.Minute)
		s.dir.Refresh(t.Context())
		if s.count("actions", "created_by_sub = ?", bernd.sub) != 2 {
			t.Fatal("link gone before 30 days")
		}
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("actions", "id IN (?, ?) AND created_by_sub IS NULL", own, at) != 2 || s.count("actions", "id = ? AND created_by_sub = ?", s.x.ID, anna.sub) != 1 {
			t.Fatal("link after 30 days")
		}
		if s.count("missing_authors", "1 = 1") != 0 {
			t.Error("missing_authors not cleaned up")
		}
		if !strings.Contains(s.logs.String(), "unlinked=2") {
			t.Errorf("log: %s", s.logs.String())
		}
	})
}

// TestVosActions: export and erase with actions.
func TestVosActions(t *testing.T) {
	s := newShared(t)
	mustStatus(t, s.call(s.bernd, "POST", "/api/actions", action("FEEDING", map[string]any{"feedType": "Futter des Helfers",
		"amount": 0.5, "unit": "L"}, map[string]any{"hiveId": s.h.ID})), http.StatusCreated)
	mustStatus(t, s.call(s.dieter, "POST", "/api/actions", action("OTHER", nil, map[string]any{"hiveId": s.hb.ID})), http.StatusCreated)
	w := s.vosExport(anna.sub)
	mustStatus(t, w, http.StatusOK)
	body := w.Body.String()
	// Unconverted, as stored, with whether the subject created them.
	for _, word := range []string{"Futter des Helfers", `"amount":0.5,"unit":"L"`, `"createdBySubject":true`, `"createdBySubject":false`, s.x.ID} {
		if !strings.Contains(body, word) {
			t.Errorf("export of the keeper lacks %q", word)
		}
	}
	for _, word := range []string{bernd.sub, bernd.name, "createdByUserName"} {
		if strings.Contains(body, word) {
			t.Errorf("export of the keeper holds %q", word)
		}
	}
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	if n := s.count("actions", "hive_id = ?", s.h.ID); n != 0 {
		t.Errorf("%d actions of Anna's hive after her erase", n)
	}
	if n := s.count("actions", "1 = 1"); n != 1 {
		t.Errorf("%d actions, want Dieter's", n)
	}
	if n := s.count("feeding_actions", "1 = 1"); n != 0 {
		t.Errorf("%d feedings after the erase", n)
	}
}
