package api_test

import (
	"net/http"
	"testing"
)

// roundT is what the tests read of the round.
type roundT struct {
	Apiary struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"apiary"`
	Hives []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
		Last   *struct {
			Date        string  `json:"date"`
			QueenSeen   *bool   `json:"queenSeen"`
			Temperament *string `json:"temperament"`
		} `json:"last"`
		LastFeeding      *string `json:"lastFeeding"`
		LastTreatment    *string `json:"lastTreatment"`
		OpenInspectionID *string `json:"openInspectionId"`
		DoneInspectionID *string `json:"doneInspectionId"`
	} `json:"hives"`
}

// roundFixture is Anna's apiary with
//   - "Volk A" (row 0, column 1): completed inspections yesterday and
//     today, a feeding, two treatments (one at an inspection);
//   - "Volk B" (row 0, column 0): an overdue inspection;
//   - "Alpha" without position: nothing;
//   - "Ruhend": INACTIVE.
type roundFixture struct {
	*env
	c                                *http.Cookie
	apiary, a, b, alpha, yesterday   string
	today, overdue, laterToday, feed string
}

func newRoundFixture(t *testing.T) *roundFixture {
	t.Helper()
	f := &roundFixture{env: newEnv(t)}
	f.c = f.signIn(anna)
	var x idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach"}), &x)
	f.apiary = x.ID
	for _, h := range []struct {
		dst  *string
		body map[string]any
	}{
		{&f.a, map[string]any{"name": "Volk A", "positionRow": 0, "positionCol": 1}},
		{&f.b, map[string]any{"name": "Volk B", "positionRow": 0, "positionCol": 0}},
		{&f.alpha, map[string]any{"name": "Alpha"}},
		{new(string), map[string]any{"name": "Ruhend", "status": "INACTIVE", "positionRow": 0, "positionCol": 0}},
	} {
		h.body["apiaryId"] = f.apiary
		w := f.call(f.c, "POST", "/api/hives", h.body)
		mustStatus(t, w, http.StatusCreated)
		decodeBody(t, w, &x)
		*h.dst = x.ID
	}
	inspect := func(hive, date string, more map[string]any) string {
		t.Helper()
		body := map[string]any{"hiveId": hive, "date": date}
		for k, v := range more {
			body[k] = v
		}
		w := f.call(f.c, "POST", "/api/inspections", body)
		mustStatus(t, w, http.StatusCreated)
		decodeBody(t, w, &x)
		return x.ID
	}
	// Now is 2026-10-26 12:00 UTC (13:00 in Berlin); yesterday is 23:30 in
	// Berlin.
	inspect(f.a, "2026-10-20T10:00:00.000Z", map[string]any{"observations": map[string]any{"queenSeen": false}})
	f.yesterday = inspect(f.a, "2026-10-25T22:30:00.000Z", map[string]any{"observations": map[string]any{
		"queenSeen": true, "eggsFrames": 2, "swarmCells": false, "queenCells": 1, "uncappedBroodFrames": 3, "cappedBroodFrames": 4,
		"honeyFrames": 5, "additionalObservations": []string{"calm"}}})
	f.today = inspect(f.a, "2026-10-26T08:00:00.000Z", map[string]any{"observations": map[string]any{"queenSeen": false}})
	f.overdue = inspect(f.b, "2026-10-24T10:00:00.000Z", map[string]any{"status": "SCHEDULED"})
	f.laterToday = inspect(f.alpha, "2026-10-26T18:00:00.000Z", nil)
	inspect(f.alpha, "2026-10-27T09:00:00.000Z", nil)
	w := f.call(f.c, "POST", "/api/actions", map[string]any{"hiveId": f.a, "date": "2026-10-22T17:00:00.000Z", "type": "FEEDING",
		"details": map[string]any{"type": "FEEDING", "feedType": "FONDANT", "amount": 1, "unit": "kg"}})
	mustStatus(t, w, http.StatusCreated)
	mustStatus(t, f.call(f.c, "POST", "/api/actions", map[string]any{"hiveId": f.a, "date": "2026-10-23T17:00:00.000Z", "type": "NOTE",
		"details": map[string]any{"type": "NOTE", "content": "keine Fütterung"}}), http.StatusCreated)
	mustStatus(t, f.call(f.c, "POST", "/api/actions", map[string]any{"hiveId": f.a, "date": "2026-10-21T07:00:00.000Z", "type": "TREATMENT",
		"details": map[string]any{"type": "TREATMENT", "product": "Thymol", "quantity": 2, "unit": "g"}}), http.StatusCreated)
	inspect(f.a, "2026-10-24T07:00:00.000Z", map[string]any{"actions": []any{map[string]any{"type": "TREATMENT",
		"details": map[string]any{"type": "TREATMENT", "product": "Oxalsäure", "quantity": 30, "unit": "ml"}}}})
	return f
}

func TestGoldenRound(t *testing.T) {
	f := newRoundFixture(t)
	w := f.call(f.c, "GET", "/api/today/round/"+f.apiary, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "round", w)
}

func TestRound(t *testing.T) {
	f := newRoundFixture(t)
	var r roundT
	decodeBody(t, f.call(f.c, "GET", "/api/today/round/"+f.apiary, nil), &r)
	if r.Apiary.ID != f.apiary || r.Apiary.Name != "Garten am Bach" || len(r.Hives) != 3 {
		t.Fatalf("round: %+v", r)
	}
	// By position, those without last; the INACTIVE hive is missing.
	b, a, alpha := r.Hives[0], r.Hives[1], r.Hives[2]
	if b.ID != f.b || a.ID != f.a || alpha.ID != f.alpha {
		t.Fatalf("order: %s, %s, %s", b.Name, a.Name, alpha.Name)
	}
	// A: last from yesterday, not today; today's is done.
	if a.Last == nil || a.Last.Date != "2026-10-25T22:30:00.000Z" || a.Last.QueenSeen == nil || !*a.Last.QueenSeen ||
		a.Last.Temperament == nil || *a.Last.Temperament != "calm" {
		t.Errorf("last of A: %+v", a.Last)
	}
	if a.DoneInspectionID == nil || *a.DoneInspectionID != f.today || a.OpenInspectionID != nil || a.Status != "ok" {
		t.Errorf("A: %+v", a)
	}
	if a.LastFeeding == nil || *a.LastFeeding != "2026-10-22T17:00:00.000Z" {
		t.Errorf("feeding of A: %v", a.LastFeeding)
	}
	if a.LastTreatment == nil || *a.LastTreatment != "2026-10-24T07:00:00.000Z" || b.LastTreatment != nil {
		t.Errorf("treatment of A: %v, of B: %v", a.LastTreatment, b.LastTreatment)
	}
	// B: an overdue inspection.
	if b.Status != "warn" || b.OpenInspectionID == nil || *b.OpenInspectionID != f.overdue || b.Last != nil || b.LastFeeding != nil {
		t.Errorf("B: %+v", b)
	}
	// Alpha: one open later today, ok; tomorrow's does not count.
	if alpha.Status != "ok" || alpha.OpenInspectionID == nil || *alpha.OpenInspectionID != f.laterToday || alpha.DoneInspectionID != nil {
		t.Errorf("Alpha: %+v", alpha)
	}
	mustFail(t, f.call(f.c, "GET", "/api/today/round/Garten", nil), http.StatusBadRequest, "apiaryId must be a UUID")
	mustStatus(t, f.call(f.c, "GET", "/api/today/round/00000000-0000-4000-8000-999999999999", nil), http.StatusNotFound)
}
