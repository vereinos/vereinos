package api_test

import (
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// Built-in frame sizes of the tests.
const (
	sizeDeutschNormal = "f5a1e000-0000-4000-8000-000000000011"
	sizeZander        = "f5a1e000-0000-4000-8000-000000000015"
	sizeZanderFlat    = "f5a1e000-0000-4000-8000-000000000017"
)

// count counts the rows of table that match where (SQL of the test).
func (e *env) count(table, where string, args ...any) int {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.dbPath)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM `+table+` WHERE `+where, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// exec runs q on the database of e, for data a client can no longer make.
func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.dbPath)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

// box is a box of a request.
func box(position, frames int, typ string, more map[string]any) map[string]any {
	b := map[string]any{"position": position, "frameCount": frames, "hasExcluder": false, "type": typ}
	maps.Copy(b, more)
	return b
}

// allObservations sets every field of observationSchema.
var allObservations = map[string]any{
	"strength": 12, "uncappedBrood": 4, "cappedBrood": 6, "honeyStores": 7, "pollenStores": 3, "queenCells": 2,
	"swarmCells": false, "supersedureCells": true, "queenSeen": true,
	"totalFrames": 20, "eggsFrames": 3, "uncappedBroodFrames": 4, "cappedBroodFrames": 5, "droneBroodFrames": 1,
	"pollenFrames": 2, "nectarFrames": 3, "honeyFrames": 6, "emptyFrames": 1, "broodPattern": "solid",
	"additionalObservations": []any{"calm", "defensive", "aggressive", "nervous", "varroa_present", "small_hive_beetle",
		"wax_moths", "ants_present", "healthy", "active", "sluggish", "thriving"},
	"reminderObservations": []any{"honey_bound", "overcrowded", "needs_super", "queen_issues", "requires_treatment",
		"low_stores", "prepare_for_winter"},
}

func TestGoldenInspections(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	var a, h idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach"}), &a)
	w := e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID, "boxes": []any{
		box(0, 10, "BROOD", map[string]any{"variant": "ZANDER", "frameSizeId": sizeZander}),
	}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &h)

	w = e.call(ca, "GET", "/api/frame-sizes", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "frame-sizes", w)

	var hive struct {
		Boxes []struct {
			ID string `json:"id"`
		} `json:"boxes"`
	}
	decodeBody(t, e.call(ca, "GET", "/api/hives/"+h.ID, nil), &hive)
	e.now = e.now.Add(30 * time.Minute)
	w = e.call(ca, "PUT", "/api/hives/"+h.ID+"/boxes", map[string]any{"boxes": []any{
		box(0, 10, "BROOD", map[string]any{"id": hive.Boxes[0].ID, "variant": "ZANDER", "frameSizeId": sizeZander, "color": "#ffcc00"}),
		box(1, 9, "HONEY", map[string]any{"variant": "ZANDER_FLAT", "frameSizeId": sizeZanderFlat, "hasExcluder": true,
			"maxFrameCount": 9, "winterized": true, "addedAt": "2026-05-01T08:00:00+02:00"}),
	}})
	mustStatus(t, w, http.StatusOK)
	golden(t, "boxes-put", w)
	w = e.call(ca, "GET", "/api/actions?hiveId="+h.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "boxes-put-action", w)

	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	w = e.call(cb, "POST", "/api/inspections", map[string]any{
		"hiveId": h.ID, "date": "2026-10-19T09:30:00.000Z", "observations": map[string]any{"strength": 9, "totalFrames": 16},
		"notes": "Bernd war da",
	})
	mustStatus(t, w, http.StatusCreated)
	e.now = e.now.Add(time.Minute)
	w = e.call(ca, "POST", "/api/inspections", map[string]any{
		"hiveId": h.ID, "date": "2026-10-25T14:00:00+02:00", "isAllDay": false, "temperature": 18.5,
		"weatherConditions": "sonnig", "notes": "Weiselzelle gefunden", "observations": allObservations,
		"score": map[string]any{"overallScore": 8, "populationScore": 7.5, "storesScore": 6, "queenScore": nil},
		"actions": []any{
			map[string]any{"type": "FEEDING", "notes": "Futter für den Winter", "details": map[string]any{"type": "FEEDING",
				"feedType": "Syrup 2:1", "amount": 2, "unit": "l"}},
			map[string]any{"type": "FRAME", "details": map[string]any{"type": "FRAME", "quantity": 1}},
			map[string]any{"type": "MAINTENANCE", "details": map[string]any{"type": "MAINTENANCE", "component": "COVER", "status": "REPLACED"}},
			map[string]any{"type": "NOTE", "details": map[string]any{"type": "NOTE", "content": "Weiselzelle gebrochen"}},
		},
		"weights": []any{},
	})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "inspection-create", w)
	var in idJSON
	decodeBody(t, w, &in)
	w = e.call(ca, "GET", "/api/inspections/"+in.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "inspection-get", w)
	w = e.call(ca, "GET", "/api/inspections?hiveId="+h.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "inspection-list", w)
	w = e.call(ca, "GET", "/api/hives/"+h.ID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "hive-get-boxes", w)

	// Bernd shares his apiary with Anna, and she inspects his hive.
	var b, hb idJSON
	decodeBody(t, e.call(cb, "POST", "/api/apiaries", map[string]any{"name": "Bernds Garten"}), &b)
	decodeBody(t, e.call(cb, "POST", "/api/hives", map[string]any{"name": "Bernds Volk", "apiaryId": b.ID}), &hb)
	mustStatus(t, e.call(cb, "POST", "/api/apiaries/"+b.ID+"/members", map[string]any{"userId": anna.sub, "role": "EDITOR"}), http.StatusCreated)
	mustStatus(t, e.call(ca, "POST", "/api/inspections", map[string]any{
		"hiveId": hb.ID, "date": "2026-10-24T10:00:00.000Z", "notes": "bei Bernd",
		"actions": []any{map[string]any{"type": "OTHER", "notes": "Fluglochkeil", "details": map[string]any{"type": "OTHER"}}},
	}), http.StatusCreated)
	w = e.vosExport(anna.sub)
	mustStatus(t, w, http.StatusOK)
	golden(t, "vos-export-inspections", w)
}

// nullObservations is the answer for no observation at all.
func nullObservations() map[string]any {
	out := map[string]any{}
	for k, v := range allObservations {
		if _, list := v.([]any); !list {
			out[k] = nil
		}
	}
	return out
}

// TestObservationsRoundTrip: every field of observationSchema comes back
// as it was sent, alone and all together; a PATCH replaces them all.
func TestObservationsRoundTrip(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)

	type tc struct {
		name string
		obs  map[string]any
	}
	cases := []tc{{"all", allObservations}, {"none", map[string]any{}}}
	for _, k := range slices.Sorted(maps.Keys(allObservations)) {
		cases = append(cases, tc{k, map[string]any{k: allObservations[k]}})
	}
	cases = append(cases,
		tc{"limits", map[string]any{"strength": 1000, "cappedBrood": 10, "uncappedBrood": 0, "emptyFrames": 1000, "queenSeen": false}},
		tc{"nulls", map[string]any{"strength": nil, "broodPattern": nil, "queenSeen": nil}},
		tc{"one badge", map[string]any{"additionalObservations": []any{"thriving"}, "reminderObservations": []any{"low_stores"}}},
	)
	observations := func(id string) map[string]any {
		t.Helper()
		w := e.call(c, "GET", "/api/inspections/"+id, nil)
		mustStatus(t, w, http.StatusOK)
		var got struct {
			Observations map[string]any `json:"observations"`
		}
		decodeBody(t, w, &got)
		return got.Observations
	}
	want := func(obs map[string]any) map[string]any {
		out := nullObservations()
		maps.Copy(out, obs)
		// JSON brings numbers back as float64.
		b, _ := json.Marshal(out)
		var norm map[string]any
		_ = json.Unmarshal(b, &norm)
		return norm
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "observations": tc.obs})
			mustStatus(t, w, http.StatusCreated)
			var in idJSON
			decodeBody(t, w, &in)
			if got := observations(in.ID); !reflect.DeepEqual(got, want(tc.obs)) {
				t.Fatalf("observations:\n got %v\nwant %v", got, want(tc.obs))
			}
		})
	}

	// A PATCH replaces every row; without observations they stay.
	w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-21T10:00:00.000Z", "observations": allObservations})
	var in idJSON
	decodeBody(t, w, &in)
	if n := e.count("inspection_observations", "inspection_id = ?", in.ID); n != 38 {
		t.Fatalf("%d rows for all observations, want 38", n)
	}
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"notes": "nur Notiz"}), http.StatusOK)
	if got := observations(in.ID); !reflect.DeepEqual(got, want(allObservations)) {
		t.Fatalf("observations after a PATCH without them: %v", got)
	}
	patch := map[string]any{"strength": 3, "reminderObservations": []any{"needs_super", "needs_super"}}
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"observations": patch}), http.StatusOK)
	if got := observations(in.ID); !reflect.DeepEqual(got, want(map[string]any{"strength": 3, "reminderObservations": []any{"needs_super"}})) {
		t.Fatalf("observations after PATCH: %v", got)
	}
	if n := e.count("inspection_observations", "inspection_id = ?", in.ID); n != 2 {
		t.Fatalf("%d rows after PATCH, want 2", n)
	}
	if n := e.count("inspection_observations", "inspection_id = ? AND type = 'reminder_needs_super' AND boolean_value = 1", in.ID); n != 1 {
		t.Fatal("type names differ from Stockkarte")
	}
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"observations": map[string]any{}}), http.StatusOK)
	if n := e.count("inspection_observations", "inspection_id = ?", in.ID); n != 0 {
		t.Fatalf("%d rows after PATCH with {}, want 0", n)
	}
}

func TestInspectionValidation(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	var in idJSON
	decodeBody(t, e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z"}), &in)
	const secretNote = "Geheimnis der Halterin "
	base := func(more map[string]any) map[string]any {
		out := map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z"}
		maps.Copy(out, more)
		return out
	}
	obs := func(o map[string]any) map[string]any { return base(map[string]any{"observations": o}) }
	cases := []struct {
		name, method, path string
		body               any
	}{
		{"unknown field", "POST", "/api/inspections", base(map[string]any{"mood": "gut"})},
		{"unknown observation", "POST", "/api/inspections", obs(map[string]any{"varroa": 3})},
		{"strength too high", "POST", "/api/inspections", obs(map[string]any{"strength": 1001})},
		{"strength negative", "POST", "/api/inspections", obs(map[string]any{"strength": -1})},
		{"strength fraction", "POST", "/api/inspections", obs(map[string]any{"strength": 1.5})},
		{"capped brood 11", "POST", "/api/inspections", obs(map[string]any{"cappedBrood": 11})},
		{"honey stores 11", "POST", "/api/inspections", obs(map[string]any{"honeyStores": 11})},
		{"pollen stores 11", "POST", "/api/inspections", obs(map[string]any{"pollenStores": 11})},
		{"queen cells", "POST", "/api/inspections", obs(map[string]any{"queenCells": 1001})},
		{"frames", "POST", "/api/inspections", obs(map[string]any{"honeyFrames": 1001})},
		{"flag as text", "POST", "/api/inspections", obs(map[string]any{"queenSeen": "ja"})},
		{"brood pattern", "POST", "/api/inspections", obs(map[string]any{"broodPattern": "wonky"})},
		{"badge", "POST", "/api/inspections", obs(map[string]any{"additionalObservations": []any{"sleepy"}})},
		{"reminder", "POST", "/api/inspections", obs(map[string]any{"reminderObservations": []any{"call_mum"}})},
		{"observations null", "POST", "/api/inspections", base(map[string]any{"observations": nil})},
		{"temperature high", "POST", "/api/inspections", base(map[string]any{"temperature": 60.5})},
		{"temperature low", "POST", "/api/inspections", base(map[string]any{"temperature": -51})},
		{"weather too long", "POST", "/api/inspections", base(map[string]any{"weatherConditions": strings.Repeat("w", 51)})},
		{"notes too long", "POST", "/api/inspections", base(map[string]any{"notes": strings.Repeat(secretNote, 500)})},
		{"actions", "POST", "/api/inspections", base(map[string]any{"actions": []any{map[string]any{"type": "FEEDING"}}})},
		{"weights", "POST", "/api/inspections", base(map[string]any{"weights": []any{map[string]any{"value": 30}}})},
		{"no hive", "POST", "/api/inspections", map[string]any{"date": "2026-10-20T10:00:00.000Z"}},
		{"no date", "POST", "/api/inspections", map[string]any{"hiveId": h.ID}},
		{"date format", "POST", "/api/inspections", base(map[string]any{"date": "20.10.2026"})},
		{"date year", "POST", "/api/inspections", base(map[string]any{"date": "1500-10-20T10:00:00Z"})},
		{"hive no UUID", "POST", "/api/inspections", base(map[string]any{"hiveId": "volk-1"})},
		{"id no UUID", "POST", "/api/inspections", base(map[string]any{"id": "eins"})},
		{"status", "POST", "/api/inspections", base(map[string]any{"status": "DONE"})},
		{"score high", "POST", "/api/inspections", base(map[string]any{"score": map[string]any{"overallScore": 11}})},
		{"score unknown field", "POST", "/api/inspections", base(map[string]any{"score": map[string]any{"total": 1}})},
		{"all day null", "POST", "/api/inspections", base(map[string]any{"isAllDay": nil})},
		{"patch id mismatch", "PATCH", "/api/inspections/" + in.ID, map[string]any{"id": h.ID}},
		{"patch hive null", "PATCH", "/api/inspections/" + in.ID, map[string]any{"hiveId": nil}},
		{"patch date null", "PATCH", "/api/inspections/" + in.ID, map[string]any{"date": nil}},
		{"patch notes too long", "PATCH", "/api/inspections/" + in.ID, map[string]any{"notes": strings.Repeat(secretNote, 500)}},
		{"filter status", "GET", "/api/inspections?status=DONE", nil},
		{"filter start", "GET", "/api/inspections?startDate=gestern", nil},
		{"filter end", "GET", "/api/inspections?endDate=2026-13-01T00:00:00Z", nil},
		{"filter hive", "GET", "/api/inspections?hiveId=volk", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, tc.method, tc.path, tc.body)
			mustStatus(t, w, http.StatusBadRequest)
			if strings.Contains(w.Body.String(), "Geheimnis") {
				t.Fatalf("the error repeats the notes: %s", w.Body.String())
			}
		})
	}
	if n := e.count("inspections", "1 = 1"); n != 1 {
		t.Fatalf("%d inspections stored, want 1", n)
	}
	// Empty lists of actions and weights are fine; notes "" and null clear.
	w := e.call(c, "POST", "/api/inspections", base(map[string]any{"actions": []any{}, "weights": []any{}, "notes": "erst"}))
	mustStatus(t, w, http.StatusCreated)
	var second idJSON
	decodeBody(t, w, &second)
	for _, empty := range []any{"", nil} {
		mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+second.ID, map[string]any{"notes": "wieder"}), http.StatusOK)
		mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+second.ID, map[string]any{"notes": empty}), http.StatusOK)
		if n := e.count("inspections", "id = ? AND notes IS NULL", second.ID); n != 1 {
			t.Fatalf("notes %v did not clear", empty)
		}
	}
	// A client ID: a repeat is 200 (TestInspectionReplay).
	id := "0a1b2c3d-0000-4000-8000-00000000abcd"
	mustStatus(t, e.call(c, "POST", "/api/inspections", base(map[string]any{"id": id})), http.StatusCreated)
	mustStatus(t, e.call(c, "POST", "/api/inspections", base(map[string]any{"id": id})), http.StatusOK)
	// PATCH answers in its own form; DELETE with the text of Stockkarte.
	w = e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"isAllDay": false, "status": "CANCELLED", "temperature": -3.5})
	mustStatus(t, w, http.StatusOK)
	if got := w.Body.String(); got != `{"id":"`+id+`","hiveId":"`+h.ID+`","status":"CANCELLED","date":"2026-10-20T10:00:00.000Z","isAllDay":false,"updatedAt":"2026-10-26T12:00:00.000Z"}`+"\n" {
		t.Fatalf("PATCH answer: %s", got)
	}
	w = e.call(c, "DELETE", "/api/inspections/"+id+"?revertFrames=true", nil)
	mustStatus(t, w, http.StatusOK)
	if got := w.Body.String(); got != "Inspection #"+id+" has been successfully removed" {
		t.Fatalf("DELETE answer: %q", got)
	}
	mustStatus(t, e.call(c, "GET", "/api/inspections/"+id, nil), http.StatusNotFound)
	mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+id, nil), http.StatusNotFound)
	mustStatus(t, e.call(c, "GET", "/api/inspections/not-a-uuid", nil), http.StatusNotFound)
}

// TestBoxes: the rules of updateBoxes and boxSchema.
func TestBoxes(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	path := "/api/hives/" + h.ID + "/boxes"
	main := box(0, 10, "BROOD", map[string]any{"variant": "DEUTSCH_NORMAL", "frameSizeId": sizeDeutschNormal})
	many := make([]any, 21)
	for i := range many {
		many[i] = box(i, 10, "BROOD", nil)
	}
	for _, tc := range []struct {
		name  string
		boxes any
	}{
		{"incompatible variant", []any{main, box(1, 10, "HONEY", map[string]any{"variant": "ZANDER"})}},
		{"unknown frame size", []any{box(0, 10, "BROOD", map[string]any{"frameSizeId": "f5a1e000-0000-4000-8000-000000000099"})}},
		{"frame size no UUID", []any{box(0, 10, "BROOD", map[string]any{"frameSizeId": "zander"})}},
		{"same position", []any{box(0, 10, "BROOD", nil), box(0, 8, "HONEY", nil)}},
		{"21 boxes", many},
		{"no type", []any{map[string]any{"position": 0, "frameCount": 10, "hasExcluder": false}}},
		{"no position", []any{map[string]any{"frameCount": 10, "hasExcluder": false, "type": "BROOD"}}},
		{"type", []any{box(0, 10, "ATTIC", nil)}},
		{"variant", []any{box(0, 10, "BROOD", map[string]any{"variant": "SQUARE"})}},
		{"color", []any{box(0, 10, "BROOD", map[string]any{"color": "red"})}},
		{"frames negative", []any{box(0, -1, "BROOD", nil)}},
		{"max frames 0", []any{box(0, 1, "BROOD", map[string]any{"maxFrameCount": 0})}},
		{"position negative", []any{box(-1, 1, "BROOD", nil)}},
		{"added at", []any{box(0, 1, "BROOD", map[string]any{"addedAt": "gestern"})}},
		{"unknown field", []any{box(0, 1, "BROOD", map[string]any{"queen": true})}},
		{"no list", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{}
			if tc.boxes != nil {
				body["boxes"] = tc.boxes
			}
			mustStatus(t, e.call(c, "PUT", path, body), http.StatusBadRequest)
			if tc.boxes != nil {
				body = map[string]any{"name": "Neu", "apiaryId": a.ID, "boxes": tc.boxes}
				mustStatus(t, e.call(c, "POST", "/api/hives", body), http.StatusBadRequest)
			}
		})
	}
	if n := e.count("boxes", "1 = 1"); n != 0 {
		t.Fatalf("%d boxes stored", n)
	}
	// Compatible: the flat box of the system, CUSTOM over anything.
	mustStatus(t, e.call(c, "PUT", path, map[string]any{"boxes": []any{
		main, box(1, 10, "HONEY", map[string]any{"variant": "DEUTSCH_NORMAL_FLAT"}), box(2, 0, "FEEDER", map[string]any{"variant": "CUSTOM"}),
	}}), http.StatusOK)
	// PUT needs JSON like POST and PATCH.
	r := httptest.NewRequest("PUT", path, strings.NewReader(`{"boxes":[]}`))
	r.AddCookie(c)
	r.Header.Set("Origin", moduleURL)
	mustStatus(t, e.do(r), http.StatusUnsupportedMediaType)

	type boxOut struct {
		ID       string `json:"id"`
		Position int    `json:"position"`
		AddedAt  string `json:"addedAt"`
	}
	boxes := func(w *httptest.ResponseRecorder) []boxOut {
		t.Helper()
		mustStatus(t, w, http.StatusOK)
		var out struct {
			Boxes []boxOut `json:"boxes"`
		}
		decodeBody(t, w, &out)
		return out.Boxes
	}
	first := boxes(e.call(c, "GET", "/api/hives/"+h.ID, nil))
	if len(first) != 3 || first[0].AddedAt != store.FormatTime(e.now) {
		t.Fatalf("boxes: %+v", first)
	}
	// Sent again without addedAt, a day later: the times stay, by ID or by
	// position; a new box is added now.
	e.now = e.now.Add(24 * time.Hour)
	c = e.signIn(anna)
	got := boxes(e.call(c, "PUT", path, map[string]any{"boxes": []any{
		box(0, 10, "BROOD", map[string]any{"variant": "DEUTSCH_NORMAL"}),
		box(5, 10, "HONEY", map[string]any{"id": first[1].ID}),
		box(3, 10, "HONEY", nil),
	}}))
	if len(got) != 3 || got[0].AddedAt != first[0].AddedAt || got[1].ID == first[2].ID || got[1].AddedAt != store.FormatTime(e.now) ||
		got[2].ID != first[1].ID || got[2].AddedAt != first[1].AddedAt {
		t.Fatalf("after the second PUT: %+v, before %+v", got, first)
	}
	// The list has boxes only with includeBoxes=true.
	var list []map[string]any
	decodeBody(t, e.call(c, "GET", "/api/hives", nil), &list)
	if _, ok := list[0]["boxes"]; ok {
		t.Fatalf("boxes in the list: %v", list[0])
	}
	decodeBody(t, e.call(c, "GET", "/api/hives?includeBoxes=true", nil), &list)
	if bs, ok := list[0]["boxes"].([]any); !ok || len(bs) != 3 {
		t.Fatalf("boxes in the list with includeBoxes: %v", list[0])
	}
	mustStatus(t, e.call(c, "GET", "/api/hives?includeBoxes=ja", nil), http.StatusBadRequest)
	// PATCH ignores boxes.
	mustStatus(t, e.call(c, "PATCH", "/api/hives/"+h.ID, map[string]any{"boxes": []any{}}), http.StatusOK)
	if n := e.count("boxes", "hive_id = ?", h.ID); n != 3 {
		t.Fatalf("%d boxes after a PATCH with boxes", n)
	}

	// Deleting the hive for good takes boxes and inspections along.
	var in idJSON
	decodeBody(t, e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z",
		"observations": map[string]any{"strength": 5}}), &in)
	mustStatus(t, e.call(c, "DELETE", "/api/hives/"+h.ID+"/permanent", nil), http.StatusNoContent)
	for _, table := range []string{"boxes", "inspections", "inspection_observations", "medicine_record_holds"} {
		if n := e.count(table, "1 = 1"); n != 0 {
			t.Errorf("%d rows in %s after deleting the hive", n, table)
		}
	}
}

// TestInspectionStatus: the status from the date, OVERDUE from the next
// day on, and the lists overdue and due-today (UTC days).
func TestInspectionStatus(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	create := func(date string, more map[string]any) idJSON {
		t.Helper()
		body := map[string]any{"hiveId": h.ID, "date": date}
		maps.Copy(body, more)
		w := e.call(c, "POST", "/api/inspections", body)
		mustStatus(t, w, http.StatusCreated)
		var in idJSON
		decodeBody(t, w, &in)
		return in
	}
	status := func(id string) string {
		t.Helper()
		var in idJSON
		decodeBody(t, e.call(c, "GET", "/api/inspections/"+id, nil), &in)
		return in.Status
	}
	ids := func(path string) []string {
		t.Helper()
		w := e.call(c, "GET", path, nil)
		mustStatus(t, w, http.StatusOK)
		var list []idJSON
		decodeBody(t, w, &list)
		out := []string{}
		for _, in := range list {
			out = append(out, in.ID)
		}
		return out
	}
	// Now is 2026-10-26 12:00 UTC.
	past := create("2026-10-26T08:00:00.000Z", nil)
	later := create("2026-10-26T18:00:00.000Z", nil)
	tomorrow := create("2026-10-27T09:00:00+00:00", nil)
	cancelled := create("2026-10-26T20:00:00.000Z", map[string]any{"status": "CANCELLED"})
	for _, tc := range []struct {
		in   idJSON
		want string
	}{
		{past, "COMPLETED"}, {later, "SCHEDULED"}, {tomorrow, "SCHEDULED"}, {cancelled, "CANCELLED"},
	} {
		if tc.in.Status != tc.want || status(tc.in.ID) != tc.want {
			t.Errorf("%+v, want %s", tc.in, tc.want)
		}
	}
	if got := ids("/api/inspections/status/due-today"); !slices.Equal(got, []string{later.ID}) {
		t.Errorf("due today: %v", got)
	}
	if got := ids("/api/inspections/status/overdue"); len(got) != 0 {
		t.Errorf("overdue: %v", got)
	}
	if got := ids("/api/inspections"); !slices.Equal(got, []string{tomorrow.ID, cancelled.ID, later.ID, past.ID}) {
		t.Errorf("list, newest first: %v", got)
	}
	if got := ids("/api/inspections?status=SCHEDULED&startDate=2026-10-26T12:00:00Z&endDate=2026-10-26T23:59:59Z"); !slices.Equal(got, []string{later.ID}) {
		t.Errorf("filtered: %v", got)
	}

	// The next day: the one of yesterday evening is overdue.
	e.now = time.Date(2026, 10, 27, 7, 0, 0, 0, time.UTC)
	c = e.signIn(anna)
	if got := status(later.ID); got != "OVERDUE" {
		t.Errorf("yesterday's is %s", got)
	}
	if got := ids("/api/inspections/status/overdue"); !slices.Equal(got, []string{later.ID}) {
		t.Errorf("overdue: %v", got)
	}
	if got := ids("/api/inspections/status/due-today"); !slices.Equal(got, []string{tomorrow.ID}) {
		t.Errorf("due today: %v", got)
	}
	if got := ids("/api/inspections?status=OVERDUE"); !slices.Equal(got, []string{later.ID}) {
		t.Errorf("list of overdue: %v", got)
	}
	// Another day on, both are overdue, oldest first; the others stay.
	e.now = e.now.Add(24 * time.Hour)
	c = e.signIn(anna)
	if got := ids("/api/inspections/status/overdue"); !slices.Equal(got, []string{later.ID, tomorrow.ID}) {
		t.Errorf("overdue: %v", got)
	}
	if status(past.ID) != "COMPLETED" || status(cancelled.ID) != "CANCELLED" {
		t.Error("completed or cancelled ones changed")
	}
	// The hive tells the last completed one.
	var hive struct {
		LastInspectionDate *string `json:"lastInspectionDate"`
	}
	decodeBody(t, e.call(c, "GET", "/api/hives/"+h.ID, nil), &hive)
	if hive.LastInspectionDate == nil || *hive.LastInspectionDate != "2026-10-26T08:00:00.000Z" {
		t.Errorf("lastInspectionDate: %v", hive.LastInspectionDate)
	}
}

// TestHiveStats: the list of hives takes the last two completed
// inspections of every hive.
func TestHiveStats(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	var h1, h2, h3 idJSON
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "A", "apiaryId": a.ID}), &h1)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "B", "apiaryId": a.ID}), &h2)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "C", "apiaryId": a.ID}), &h3)
	add := func(hive idJSON, date string, strength, frames int, more map[string]any) {
		t.Helper()
		body := map[string]any{"hiveId": hive.ID, "date": date, "observations": map[string]any{"strength": strength, "totalFrames": frames}}
		maps.Copy(body, more)
		mustStatus(t, e.call(c, "POST", "/api/inspections", body), http.StatusCreated)
	}
	add(h1, "2026-10-01T10:00:00Z", 5, 10, nil)
	add(h1, "2026-10-10T10:00:00Z", 7, 12, map[string]any{"score": map[string]any{"overallScore": 6.5}})
	add(h1, "2026-10-05T10:00:00Z", 6, 11, nil)
	add(h1, "2026-10-20T10:00:00Z", 9, 20, map[string]any{"status": "CANCELLED"})
	add(h1, "2026-10-30T10:00:00Z", 9, 20, nil) // scheduled
	add(h2, "2026-10-02T10:00:00Z", 3, 8, nil)
	type stats struct {
		Name     string   `json:"name"`
		Date     *string  `json:"lastInspectionDate"`
		Strength *float64 `json:"lastInspectionStrength"`
		Frames   *float64 `json:"lastInspectionTotalFrames"`
		Score    *float64 `json:"lastInspectionOverallScore"`
		Previous *float64 `json:"previousInspectionStrength"`
	}
	var list []stats
	decodeBody(t, e.call(c, "GET", "/api/hives", nil), &list)
	f := func(v float64) *float64 { return &v }
	s := func(v string) *string { return &v }
	want := []stats{
		{"A", s("2026-10-10T10:00:00.000Z"), f(7), f(12), f(6.5), f(6)},
		{"B", s("2026-10-02T10:00:00.000Z"), f(3), f(8), f(3), nil},
		{"C", nil, nil, nil, nil, nil},
	}
	if !reflect.DeepEqual(list, want) {
		b, _ := json.Marshal(list)
		t.Fatalf("stats: %s", b)
	}
}

// TestInspectionIDOR: nothing of Dieter's apiary B is reached from A, and
// an inspection moves only between hives of one owner.
func TestInspectionIDOR(t *testing.T) {
	s := newShared(t)
	var ib idJSON
	w := s.call(s.dieter, "POST", "/api/inspections", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-20T10:00:00.000Z", "notes": "Dieters"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &ib)
	for _, c := range []*http.Cookie{s.anna, s.bernd, s.clara} {
		for _, tc := range []struct {
			method, path string
			body         any
		}{
			{"GET", "/api/inspections/" + ib.ID, nil},
			{"PATCH", "/api/inspections/" + ib.ID, map[string]any{"notes": "meins"}},
			{"DELETE", "/api/inspections/" + ib.ID, nil},
			{"POST", "/api/inspections", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-20T10:00:00.000Z"}},
			{"PATCH", "/api/inspections/" + s.i.ID, map[string]any{"hiveId": s.hb.ID}},
			{"PUT", "/api/hives/" + s.hb.ID + "/boxes", map[string]any{"boxes": []any{}}},
			{"GET", "/api/inspections?apiaryId=" + s.b.ID, nil},
			{"GET", "/api/inspections/status/overdue?apiaryId=" + s.b.ID, nil},
		} {
			w := s.call(c, tc.method, tc.path, tc.body)
			// Clara views A only: she may not write there, so a write of
			// A's inspection is 403 before the target is looked at.
			want := http.StatusNotFound
			if c == s.clara && tc.method == "PATCH" && strings.Contains(tc.path, s.i.ID) {
				want = http.StatusForbidden
			}
			if w.Code != want {
				t.Errorf("%s %s: %d, want %d", tc.method, tc.path, w.Code, want)
			}
		}
		r := httptest.NewRequest("GET", "/api/inspections", nil)
		r.AddCookie(c)
		r.Header.Set("X-Apiary-Id", s.b.ID)
		mustStatus(t, s.do(r), http.StatusNotFound)
		var list []idJSON
		decodeBody(t, s.call(c, "GET", "/api/inspections", nil), &list)
		if len(list) != 1 || list[0].ID != s.i.ID {
			t.Errorf("list: %+v", list)
		}
	}
	if s.count("inspections", "id = ? AND notes = 'Dieters' AND hive_id = ?", ib.ID, s.hb.ID) != 1 ||
		s.count("inspections", "id = ? AND hive_id = ?", s.i.ID, s.h.ID) != 1 {
		t.Fatal("an inspection changed")
	}

	// Dieter shares B with Bernd and Anna as editors: both reach both
	// hives, but an inspection does not change its owner.
	for _, u := range []user{bernd, anna} {
		mustStatus(t, s.call(s.dieter, "POST", "/api/apiaries/"+s.b.ID+"/members", map[string]any{"userId": u.sub, "role": "EDITOR"}), http.StatusCreated)
	}
	for _, c := range []*http.Cookie{s.bernd, s.anna} {
		w := s.call(c, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"hiveId": s.hb.ID})
		mustStatus(t, w, http.StatusForbidden)
		if !strings.Contains(w.Body.String(), "same owner") {
			t.Fatalf("body %s", w.Body.String())
		}
		mustStatus(t, s.call(c, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"hiveId": s.h.ID}), http.StatusForbidden)
	}
	// Between hives of one owner it moves; not into an apiary where the
	// actor only views.
	var h2, c2 idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID}), &h2)
	decodeBody(t, s.call(s.anna, "POST", "/api/apiaries", map[string]any{"name": "Obstwiese"}), &c2)
	var h3 idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 3", "apiaryId": c2.ID}), &h3)
	s.share(c2.ID, bernd, "VIEWER")
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"hiveId": h3.ID}), http.StatusForbidden)
	w = s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"hiveId": h2.ID})
	mustStatus(t, w, http.StatusOK)
	if s.count("inspections", "id = ? AND hive_id = ?", s.i.ID, h2.ID) != 1 {
		t.Fatal("the inspection did not move")
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"hiveId": h3.ID}), http.StatusOK)
}

// TestInspectionAuthor: the name of the creator comes from the session or
// the directory at run time, and the link goes with the creator's erase or
// expired share, not when the keeper removes the helper.
func TestInspectionAuthor(t *testing.T) {
	name := func(s *shared, c *http.Cookie, id string) *string {
		t.Helper()
		w := s.call(c, "GET", "/api/inspections/"+id, nil)
		mustStatus(t, w, http.StatusOK)
		var in struct {
			CreatedByUserName *string `json:"createdByUserName"`
		}
		decodeBody(t, w, &in)
		return in.CreatedByUserName
	}
	is := func(got *string, want string) bool {
		if want == "" {
			return got == nil
		}
		return got != nil && *got == want
	}
	create := func(s *shared) idJSON {
		t.Helper()
		w := s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-21T10:00:00.000Z", "notes": "von Bernd"})
		mustStatus(t, w, http.StatusCreated)
		var in idJSON
		decodeBody(t, w, &in)
		return in
	}

	t.Run("names and erase", func(t *testing.T) {
		s := newShared(t)
		in := create(s)
		if got := name(s, s.anna, in.ID); !is(got, bernd.name) {
			t.Errorf("Anna sees %v", got)
		}
		if got := name(s, s.bernd, in.ID); !is(got, bernd.name) {
			t.Errorf("Bernd sees %v", got)
		}
		if got := name(s, s.clara, s.i.ID); !is(got, anna.name) {
			t.Errorf("Clara sees %v for Anna's", got)
		}
		// A stale directory: no names of others.
		s.setDirStatus(http.StatusInternalServerError)
		s.now = s.now.Add(directory.RefreshEvery + directory.MaxAge)
		if got := name(s, s.anna, in.ID); got != nil {
			t.Errorf("with a stale directory Anna sees %v", got)
		}
		if got := name(s, s.anna, s.i.ID); !is(got, anna.name) {
			t.Errorf("Anna's own: %v", got)
		}
		s.setDirStatus(0)
		s.now = s.now.Add(directory.RefreshEvery)
		// The keeper removes Bernd: the link stays.
		mustStatus(t, s.call(s.anna, "DELETE", "/api/apiaries/"+s.a.ID+"/members/"+s.berndM.ID, nil), http.StatusNoContent)
		if got := name(s, s.anna, in.ID); !is(got, bernd.name) {
			t.Errorf("after removing the helper Anna sees %v", got)
		}
		// Bernd's erase: the inspection stays, without him.
		mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
		if got := name(s, s.anna, in.ID); got != nil {
			t.Errorf("after the erase Anna sees %v", got)
		}
		if s.count("inspections", "id = ? AND created_by_sub IS NULL AND notes = 'von Bernd'", in.ID) != 1 ||
			s.count("inspections", "created_by_sub = ?", bernd.sub) != 0 {
			t.Error("the link of the erased creator stayed, or the inspection went")
		}
		if s.count("inspections", "id = ? AND created_by_sub = ?", s.i.ID, anna.sub) != 1 {
			t.Error("Anna's link went")
		}
	})

	t.Run("expired share", func(t *testing.T) {
		s := newShared(t)
		in := create(s)
		s.setDirectory(anna, clara, dieter, erika)
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		s.now = s.now.Add(store.MissingRetention - time.Minute)
		s.dir.Refresh(t.Context())
		if s.count("inspections", "id = ? AND created_by_sub = ?", in.ID, bernd.sub) != 1 {
			t.Fatal("link gone before 30 days")
		}
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("inspections", "id = ? AND created_by_sub IS NULL", in.ID) != 1 {
			t.Fatal("link stays after 30 days")
		}
		if s.count("inspections", "id = ? AND created_by_sub = ?", s.i.ID, anna.sub) != 1 {
			t.Error("Anna's link went")
		}
		if !strings.Contains(s.logs.String(), "unlinked=1") {
			t.Errorf("log: %s", s.logs.String())
		}
	})

	t.Run("left the apiary, stale directory", func(t *testing.T) {
		s := newShared(t)
		in := create(s)
		mustStatus(t, s.call(s.bernd, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNoContent)
		s.setDirectory(anna, clara, dieter, erika)
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("missing_authors", "sub = ?", bernd.sub) != 1 {
			t.Fatal("Bernd not noted as missing")
		}
		var ex struct {
			AuthorMissingSince *string `json:"authorMissingSince"`
		}
		decodeBody(t, s.vosExport(bernd.sub), &ex)
		if ex.AuthorMissingSince == nil || *ex.AuthorMissingSince != store.FormatTime(s.now) {
			t.Errorf("export of Bernd: authorMissingSince %v", ex.AuthorMissingSince)
		}
		// Without a directory nothing is unlinked (fail closed).
		s.setDirStatus(http.StatusInternalServerError)
		s.now = s.now.Add(store.MissingRetention + time.Hour)
		s.dir.Refresh(t.Context())
		if s.count("inspections", "id = ? AND created_by_sub = ?", in.ID, bernd.sub) != 1 {
			t.Fatal("link gone without a directory")
		}
		s.setDirStatus(0)
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("inspections", "id = ? AND created_by_sub IS NULL", in.ID) != 1 {
			t.Fatal("link of a helper who left stays after 30 days")
		}
		if s.count("missing_authors", "1 = 1") != 0 {
			t.Error("missing_authors not cleaned up")
		}
		if s.count("inspections", "id = ? AND created_by_sub = ?", s.i.ID, anna.sub) != 1 {
			t.Error("Anna's link went")
		}
	})
}

// TestVosInspections: export and erase with boxes and inspections.
func TestVosInspections(t *testing.T) {
	s := newShared(t)
	mustStatus(t, s.call(s.anna, "PUT", "/api/hives/"+s.h.ID+"/boxes", map[string]any{"boxes": []any{box(0, 10, "BROOD", nil)}}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"notes": "Notiz der Halterin",
		"observations": map[string]any{"strength": 8}}), http.StatusOK)
	var bi idJSON
	decodeBody(t, s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-22T10:00:00.000Z",
		"notes": "Notiz des Helfers", "observations": map[string]any{"queenSeen": true}}), &bi)
	// Dieter's own data must survive Anna's erase.
	mustStatus(t, s.call(s.dieter, "PUT", "/api/hives/"+s.hb.ID+"/boxes", map[string]any{"boxes": []any{box(0, 10, "BROOD", nil)}}), http.StatusOK)
	mustStatus(t, s.call(s.dieter, "POST", "/api/inspections", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-22T10:00:00.000Z",
		"observations": map[string]any{"strength": 4}}), http.StatusCreated)

	export := func(u user) (map[string]any, string) {
		t.Helper()
		w := s.vosExport(u.sub)
		mustStatus(t, w, http.StatusOK)
		var out map[string]any
		decodeBody(t, w, &out)
		return out, w.Body.String()
	}
	ex, body := export(anna)
	for _, word := range []string{"Notiz der Halterin", "Notiz des Helfers", `"boxes":[{`, `"createdBySubject":true`, `"createdBySubject":false`, `"strength":8`} {
		if !strings.Contains(body, word) {
			t.Errorf("export of the keeper lacks %q", word)
		}
	}
	for _, word := range []string{bernd.sub, clara.sub, bernd.name, "created_by", "createdByUserName"} {
		if strings.Contains(body, word) {
			t.Errorf("export of the keeper holds %q", word)
		}
	}
	if got := ex["authoredInspections"].([]any); len(got) != 0 {
		t.Errorf("Anna authored elsewhere: %v", got)
	}
	ex, body = export(bernd)
	authored := ex["authoredInspections"].([]any)
	if len(authored) != 1 {
		t.Fatalf("export of the helper: %s", body)
	}
	if got := authored[0].(map[string]any); len(got) != 5 || got["id"] != bi.ID || got["apiaryId"] != s.a.ID || got["hiveId"] != s.h.ID ||
		got["date"] != "2026-10-22T10:00:00.000Z" || got["status"] != "COMPLETED" {
		t.Errorf("authored: %v", got)
	}
	for _, word := range []string{"Notiz", anna.sub, "queenSeen"} {
		if strings.Contains(body, word) {
			t.Errorf("export of the helper holds %q", word)
		}
	}

	// Anna's erase: nothing of her apiary is left, Dieter's stays.
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	for _, tc := range []struct {
		table, where string
		dieter       int
	}{
		{"boxes", "hive_id = ?", 1},
		{"inspections", "hive_id = ?", 1},
		{"inspection_observations", "inspection_id IN (SELECT id FROM inspections WHERE hive_id = ?)", 1},
	} {
		if n := s.count(tc.table, tc.where, s.h.ID); n != 0 {
			t.Errorf("%d rows of Anna's hive in %s", n, tc.table)
		}
		if n := s.count(tc.table, "1 = 1"); n != tc.dieter {
			t.Errorf("%d rows in %s, want Dieter's %d", n, tc.table, tc.dieter)
		}
	}
	if ex, _ = export(bernd); len(ex["authoredInspections"].([]any)) != 0 {
		t.Errorf("Bernd's authored after Anna's erase: %v", ex["authoredInspections"])
	}

	var rec struct {
		Records []struct {
			ID         string            `json:"id"`
			Storage    string            `json:"storage"`
			Categories map[string]string `json:"data_categories"`
			Retention  map[string]string `json:"retention"`
		} `json:"records"`
	}
	decodeBody(t, s.vosCall("GET", "/vos/records"), &rec)
	found := map[string]bool{}
	for _, r := range rec.Records {
		found[r.Storage] = true
		if r.ID == "inspections" && (!strings.Contains(r.Categories["de"], "Freitext") || !strings.Contains(r.Retention["de"], "Verfasser")) {
			t.Errorf("record of inspections: %+v", r)
		}
		if r.ID == "medicine_record_holds" {
			for _, lang := range []string{"de", "en"} {
				if text := r.Retention[lang]; strings.Contains(text, "(UTC)") || !strings.Contains(text, "Europe/Berlin") ||
					!strings.Contains(text, "VOS_TIMEZONE") {
					t.Errorf("retention of the medicine record (%s): %s", lang, text)
				}
			}
		}
	}
	for _, table := range []string{"boxes", "inspections", "inspection_observations", "medicine_record_holds"} {
		if !found[table] {
			t.Errorf("%s not in /vos/records", table)
		}
	}
}

// TestInspectionReplay: POST /api/inspections with the id of the client
// again is 200 with the stored inspection and changes nothing, as long as
// the same person sends it for the same hive; else 409, and the rights
// come first.
func TestInspectionReplay(t *testing.T) {
	s := newShared(t)
	var other idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID}), &other)
	mustStatus(t, s.call(s.anna, "PUT", "/api/hives/"+s.h.ID+"/boxes", map[string]any{"boxes": []any{box(0, 10, "BROOD", nil)}}),
		http.StatusOK)
	const id = "7d0c6a8e-1f2b-4c3d-9e4f-5a6b7c8d9e0f"
	body := func(hive string) map[string]any {
		return map[string]any{"id": id, "hiveId": hive, "date": "2026-10-25T10:00:00.000Z", "notes": "Geheimnotiz",
			"actions": []any{frame(2), action("NOTE", map[string]any{"content": "Windel"}, nil)}}
	}
	first := s.call(s.bernd, "POST", "/api/inspections", body(s.h.ID))
	mustStatus(t, first, http.StatusCreated)
	if got := s.frames(s.anna, s.h.ID); len(got) != 1 || got[0] != 12 {
		t.Fatalf("frames after the first POST: %v", got)
	}
	actions := s.count("actions", "inspection_id = ?", id)
	for _, tc := range []struct {
		name   string
		who    *http.Cookie
		body   map[string]any
		status int
	}{
		{"repeat", s.bernd, body(s.h.ID), http.StatusOK},
		{"repeat with an upper-case id", s.bernd, func() map[string]any {
			b := body(s.h.ID)
			b["id"] = strings.ToUpper(id)
			return b
		}(), http.StatusOK},
		{"repeat with other fields", s.bernd, func() map[string]any {
			b := body(s.h.ID)
			b["notes"], b["actions"] = "anders", []any{frame(5)}
			return b
		}(), http.StatusOK},
		{"another person", s.anna, body(s.h.ID), http.StatusConflict},
		{"another hive", s.bernd, body(other.ID), http.StatusConflict},
		{"viewer", s.clara, body(s.h.ID), http.StatusForbidden},
		{"no access", s.dieter, body(s.h.ID), http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(tc.who, "POST", "/api/inspections", tc.body)
			mustStatus(t, w, tc.status)
			if tc.status == http.StatusOK && w.Body.String() != first.Body.String() {
				t.Errorf("answer %s, want %s", w.Body.String(), first.Body.String())
			}
			if tc.status != http.StatusOK && strings.Contains(w.Body.String(), "Geheimnotiz") {
				t.Errorf("the answer shows the inspection: %s", w.Body.String())
			}
		})
	}
	if n := s.count("inspections", "id = ?", id); n != 1 {
		t.Fatalf("%d inspections with the id", n)
	}
	if n := s.count("inspections", "id = ? AND notes = 'Geheimnotiz'", id); n != 1 {
		t.Fatal("a repeat changed the inspection")
	}
	if n := s.count("actions", "inspection_id = ?", id); n != actions || n != 2 {
		t.Fatalf("%d actions, want %d", n, actions)
	}
	if got := s.frames(s.anna, s.h.ID); len(got) != 1 || got[0] != 12 {
		t.Fatalf("frames after the repeats: %v", got)
	}
	// After a change, a repeat answers what is stored now.
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+id, map[string]any{"status": "CANCELLED"}), http.StatusOK)
	w := s.call(s.bernd, "POST", "/api/inspections", body(s.h.ID))
	mustStatus(t, w, http.StatusOK)
	var got struct{ Status string }
	decodeBody(t, w, &got)
	if got.Status != "CANCELLED" {
		t.Fatalf("repeat after the change: %s", w.Body.String())
	}
	// The batch inspection keeps 409 for an id given (2c-ii).
	const own = "8e1d7b9f-2a3c-4d5e-8f60-718293a4b5c6"
	mustStatus(t, s.call(s.anna, "POST", "/api/inspections", map[string]any{"id": own, "hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z"}),
		http.StatusCreated)
	mustStatus(t, s.call(s.anna, "POST", "/api/batch-inspections/"+s.bi.ID+"/start", nil), http.StatusCreated)
	mustStatus(t, s.call(s.anna, "POST", "/api/batch-inspections/"+s.bi.ID+"/inspect",
		map[string]any{"id": own, "hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z"}), http.StatusConflict)
}
