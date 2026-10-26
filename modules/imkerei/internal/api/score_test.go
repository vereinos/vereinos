package api_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

// scoreOf is the score of an answer as JSON values; ok is false if the
// answer has none.
func scoreOf(t *testing.T, w interface{ Bytes() []byte }, field string) (map[string]any, bool) {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	sc, ok := out[field]
	if !ok {
		return nil, false
	}
	m, _ := sc.(map[string]any)
	return m, true
}

// scoreValues builds the JSON of a score.
func scoreValues(overall, population, stores, queen any, warnings []any, confidence float64) map[string]any {
	return map[string]any{"overallScore": overall, "populationScore": population, "storesScore": stores, "queenScore": queen,
		"warnings": warnings, "confidence": confidence}
}

// emptyScore is the score without anything observed or stored.
var emptyScore = scoreValues(nil, nil, nil, nil, []any{}, 0.0)

// scaleObservations are case (a) of the score calculation.
var scaleObservations = map[string]any{"strength": 8, "cappedBrood": 6, "uncappedBrood": 4, "honeyStores": 7, "pollenStores": 5,
	"queenCells": 0, "swarmCells": false, "supersedureCells": false, "queenSeen": true}

var scaleScore = scoreValues(6.78, 6.5, 6.33, 7.78, []any{}, 1.0)

// scoreFixture is an apiary of Anna of one inspection type with a hive.
type scoreFixture struct {
	*env
	t      *testing.T
	c      *http.Cookie
	apiary string
	hive   string
}

func newScoreFixture(t *testing.T, e *env, c *http.Cookie, inspectionType string) scoreFixture {
	t.Helper()
	var a, h idJSON
	w := e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Stand " + inspectionType, "settings": map[string]any{"inspectionType": inspectionType}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &a)
	w = e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &h)
	return scoreFixture{env: e, t: t, c: c, apiary: a.ID, hive: h.ID}
}

// inspect adds an inspection of the hive with the fields of body.
func (f scoreFixture) inspect(body map[string]any) string {
	f.t.Helper()
	body["hiveId"] = f.hive
	if _, ok := body["date"]; !ok {
		body["date"] = "2026-10-20T10:00:00.000Z"
	}
	w := f.call(f.c, "POST", "/api/inspections", body)
	mustStatus(f.t, w, http.StatusCreated)
	var in idJSON
	decodeBody(f.t, w, &in)
	return in.ID
}

func (f scoreFixture) inspectionScore(id string) (map[string]any, bool) {
	f.t.Helper()
	w := f.call(f.c, "GET", "/api/inspections/"+id, nil)
	mustStatus(f.t, w, http.StatusOK)
	return scoreOf(f.t, w.Body, "score")
}

// hiveScore is what GET /api/hives/{id} tells about the score.
type hiveScore struct {
	Score    map[string]any `json:"hiveScore"`
	Overall  *float64       `json:"lastInspectionOverallScore"`
	Warnings []any          `json:"lastInspectionWarnings"`
}

func (f scoreFixture) hiveScore() hiveScore {
	f.t.Helper()
	w := f.call(f.c, "GET", "/api/hives/"+f.hive, nil)
	mustStatus(f.t, w, http.StatusOK)
	var out hiveScore
	decodeBody(f.t, w, &out)
	return out
}

func mustEqual(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		x, _ := json.Marshal(want)
		t.Errorf("%s: %s, want %s", what, g, x)
	}
}

// TestInspectionScore: at an apiary that is not subjective every
// inspection has a score, calculated from its observations, with the
// scores set by hand first.
func TestInspectionScore(t *testing.T) {
	e := newEnv(t)
	f := newScoreFixture(t, e, e.signIn(anna), "data_driven")

	calculated := f.inspect(map[string]any{"observations": scaleObservations})
	sc, ok := f.inspectionScore(calculated)
	if !ok {
		t.Fatal("no score")
	}
	mustEqual(t, "calculated", sc, scaleScore)

	// Scheduled and without observations, there still is a score.
	scheduled := f.inspect(map[string]any{"date": "2026-11-02T10:00:00.000Z"})
	sc, ok = f.inspectionScore(scheduled)
	if !ok {
		t.Fatal("scheduled: no score")
	}
	mustEqual(t, "scheduled", sc, emptyScore)

	// A stored overall score counts first, the rest is calculated.
	stored := f.inspect(map[string]any{"observations": scaleObservations, "score": map[string]any{"overallScore": 9}})
	sc, _ = f.inspectionScore(stored)
	mustEqual(t, "stored", sc, scoreValues(9.0, 6.5, 6.33, 7.78, []any{}, 1.0))

	// PATCH with observations and no score drops the stored scores.
	mustStatus(t, f.call(f.c, "PATCH", "/api/inspections/"+stored, map[string]any{
		"observations": map[string]any{"queenCells": 3, "swarmCells": true, "supersedureCells": true}}), http.StatusOK)
	sc, _ = f.inspectionScore(stored)
	mustEqual(t, "after new observations", sc, scoreValues(3.5, nil, nil, 3.5, []any{"swarm_preparation", "supersedure"}, 1.0/3))
	if n := f.count("inspections", "id = ? AND overall_score IS NULL", stored); n != 1 {
		t.Error("the stored score is still there")
	}

	// PATCH with a score only keeps the observations.
	mustStatus(t, f.call(f.c, "PATCH", "/api/inspections/"+stored, map[string]any{
		"score": map[string]any{"queenScore": 5.25}}), http.StatusOK)
	sc, _ = f.inspectionScore(stored)
	mustEqual(t, "after a score", sc, scoreValues(3.5, nil, nil, 5.25, []any{"swarm_preparation", "supersedure"}, 1.0/3))

	// PATCH with both stores the score with the new observations.
	mustStatus(t, f.call(f.c, "PATCH", "/api/inspections/"+stored, map[string]any{
		"observations": scaleObservations, "score": map[string]any{"populationScore": 2}}), http.StatusOK)
	sc, _ = f.inspectionScore(stored)
	mustEqual(t, "after both", sc, scoreValues(6.78, 2.0, 6.33, 7.78, []any{}, 1.0))

	// Other fields leave the stored score alone.
	mustStatus(t, f.call(f.c, "PATCH", "/api/inspections/"+stored, map[string]any{"notes": "ruhig"}), http.StatusOK)
	sc, _ = f.inspectionScore(stored)
	mustEqual(t, "after notes", sc, scoreValues(6.78, 2.0, 6.33, 7.78, []any{}, 1.0))

	// The list has the same scores.
	var list []map[string]any
	decodeBody(t, f.call(f.c, "GET", "/api/inspections?hiveId="+f.hive, nil), &list)
	byID := map[string]any{}
	for _, in := range list {
		byID[in["id"].(string)] = in["score"]
	}
	mustEqual(t, "list", byID, map[string]any{
		calculated: scaleScore, scheduled: emptyScore, stored: scoreValues(6.78, 2.0, 6.33, 7.78, []any{}, 1.0),
	})
}

// TestSubjectiveScore: a subjective apiary shows no score, keeps the
// scores stored by hand and shows them again once it is no longer
// subjective.
func TestSubjectiveScore(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	f := newScoreFixture(t, e, c, "subjective")
	id := f.inspect(map[string]any{"observations": map[string]any{"cappedBrood": 0, "uncappedBrood": 0},
		"score": map[string]any{"overallScore": 8, "storesScore": 6.5}})
	if sc, ok := f.inspectionScore(id); ok {
		t.Errorf("score %v", sc)
	}
	want := hiveScore{Score: emptyScore, Overall: ptr(8.0), Warnings: []any{}}
	mustEqual(t, "hive", f.hiveScore(), want)

	// New observations leave the stored scores.
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"observations": map[string]any{"strength": 5}}), http.StatusOK)
	mustEqual(t, "hive after new observations", f.hiveScore(), want)
	var list []map[string]any
	decodeBody(t, e.call(c, "GET", "/api/hives?apiaryId="+f.apiary, nil), &list)
	if len(list) != 1 || !reflect.DeepEqual(list[0]["hiveScore"], emptyScore) || list[0]["lastInspectionOverallScore"] != 8.0 {
		t.Errorf("list: %v", list)
	}

	// Switching the apiary shows the score with the stored values.
	mustStatus(t, e.call(c, "PATCH", "/api/apiaries/"+f.apiary, map[string]any{"settings": map[string]any{"inspectionType": "data_driven"}}), http.StatusOK)
	sc, ok := f.inspectionScore(id)
	wantScore := scoreValues(8.0, 5.0, 6.5, nil, []any{}, 1.0/3)
	if !ok {
		t.Fatal("no score after switching")
	}
	mustEqual(t, "after switching", sc, wantScore)
	mustEqual(t, "hive after switching", f.hiveScore(), hiveScore{Score: wantScore, Overall: ptr(8.0), Warnings: []any{}})
}

func ptr[T any](v T) *T { return &v }

// TestHiveScore: a hive takes the score of its last completed inspection,
// in the list as well.
func TestHiveScore(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	f := newScoreFixture(t, e, c, "data_driven")
	empty := hiveScore{Score: emptyScore, Warnings: []any{}}
	mustEqual(t, "without inspections", f.hiveScore(), empty)

	f.inspect(map[string]any{"date": "2026-10-01T10:00:00.000Z", "observations": scaleObservations})
	mustEqual(t, "one inspection", f.hiveScore(), hiveScore{Score: scaleScore, Overall: ptr(6.78), Warnings: []any{}})

	last := f.inspect(map[string]any{"date": "2026-10-10T10:00:00.000Z", "observations": map[string]any{
		"totalFrames": 10, "eggsFrames": 0, "uncappedBroodFrames": 0, "cappedBroodFrames": 0, "queenCells": 2, "swarmCells": true}})
	noBrood := scoreValues(1.78, 0.0, nil, 5.33, []any{"no_brood", "swarm_preparation"}, 2.0/3)
	want := hiveScore{Score: noBrood, Overall: ptr(1.78), Warnings: []any{"no_brood", "swarm_preparation"}}
	mustEqual(t, "two inspections", f.hiveScore(), want)

	// Newer inspections that are not completed do not count.
	f.inspect(map[string]any{"date": "2026-10-15T10:00:00.000Z", "status": "CANCELLED", "observations": scaleObservations})
	f.inspect(map[string]any{"date": "2026-11-15T10:00:00.000Z", "observations": scaleObservations})
	mustEqual(t, "with cancelled and scheduled", f.hiveScore(), want)

	// A stored overall score counts first.
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+last, map[string]any{"score": map[string]any{"overallScore": 4}}), http.StatusOK)
	want = hiveScore{Score: scoreValues(4.0, 0.0, nil, 5.33, []any{"no_brood", "swarm_preparation"}, 2.0/3), Overall: ptr(4.0),
		Warnings: []any{"no_brood", "swarm_preparation"}}
	mustEqual(t, "stored overall", f.hiveScore(), want)

	// The list has the same values for every hive.
	other := newScoreFixture(t, e, c, "data_driven")
	other.inspect(map[string]any{"observations": scaleObservations})
	var list []struct {
		ID string `json:"id"`
		hiveScore
	}
	decodeBody(t, e.call(c, "GET", "/api/hives", nil), &list)
	got := map[string]hiveScore{}
	for _, h := range list {
		got[h.ID] = h.hiveScore
	}
	mustEqual(t, "list", got, map[string]hiveScore{
		f.hive: want, other.hive: {Score: scaleScore, Overall: ptr(6.78), Warnings: []any{}},
	})
	var boxes []struct {
		ID string `json:"id"`
		hiveScore
	}
	decodeBody(t, e.call(c, "GET", "/api/hives?includeBoxes=true&apiaryId="+f.apiary, nil), &boxes)
	if len(boxes) != 1 || !reflect.DeepEqual(boxes[0].hiveScore, want) {
		t.Errorf("list with boxes: %+v", boxes)
	}
}

// TestScoreForReaders: whoever reads an inspection or a hive sees the
// score, a viewer as well; a stranger still gets 404.
func TestScoreForReaders(t *testing.T) {
	s := newShared(t)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"observations": scaleObservations}), http.StatusOK)
	for _, c := range []*http.Cookie{s.anna, s.bernd, s.clara} {
		w := s.call(c, "GET", "/api/inspections/"+s.i.ID, nil)
		mustStatus(t, w, http.StatusOK)
		sc, _ := scoreOf(t, w.Body, "score")
		mustEqual(t, "inspection", sc, scaleScore)
		w = s.call(c, "GET", "/api/hives/"+s.h.ID, nil)
		mustStatus(t, w, http.StatusOK)
		sc, _ = scoreOf(t, w.Body, "hiveScore")
		mustEqual(t, "hive", sc, scaleScore)
	}
	mustStatus(t, s.call(s.dieter, "GET", "/api/inspections/"+s.i.ID, nil), http.StatusNotFound)
	mustStatus(t, s.call(s.dieter, "GET", "/api/hives/"+s.h.ID, nil), http.StatusNotFound)
}
