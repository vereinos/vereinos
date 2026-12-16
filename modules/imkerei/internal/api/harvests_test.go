package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// harvestOutJSON is what the tests read of a harvest.
type harvestOutJSON struct {
	ID                 string   `json:"id"`
	ApiaryID           string   `json:"apiaryId"`
	Date               string   `json:"date"`
	Status             string   `json:"status"`
	TotalWeight        *float64 `json:"totalWeight"`
	TotalWeightUnit    string   `json:"totalWeightUnit"`
	Notes              *string  `json:"notes"`
	HoneyType          *string  `json:"honeyType"`
	WaterContent       *float64 `json:"waterContent"`
	WaterContentRating *string  `json:"waterContentRating"`
	HiveCount          int      `json:"hiveCount"`
	TotalFrames        int      `json:"totalFrames"`
	HarvestHives       []struct {
		ID              string   `json:"id"`
		HiveID          *string  `json:"hiveId"`
		HiveName        string   `json:"hiveName"`
		FramesTaken     int      `json:"framesTaken"`
		HoneyAmount     *float64 `json:"honeyAmount"`
		HoneyAmountUnit string   `json:"honeyAmountUnit"`
		HoneyPercentage *float64 `json:"honeyPercentage"`
	} `json:"harvestHives"`
	WithdrawalConflicts []struct {
		HiveID        string `json:"hiveId"`
		HiveName      string `json:"hiveName"`
		Product       string `json:"product"`
		TreatmentDate string `json:"treatmentDate"`
		Until         string `json:"until"`
		HarvestDate   string `json:"harvestDate"`
	} `json:"withdrawalConflicts"`
}

const harvestDate = "2026-07-15T08:00:00.000Z"

// harvestBody is a new harvest at apiary with frames per hive.
func harvestBody(apiary string, hives map[string]int) map[string]any {
	list := []any{}
	for id, frames := range hives {
		list = append(list, map[string]any{"hiveId": id, "framesTaken": frames})
	}
	return map[string]any{"apiaryId": apiary, "date": harvestDate, "harvestHives": list}
}

// harvest reads harvest id as c.
func (e *env) harvest(c *http.Cookie, id string) harvestOutJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/harvests/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var h harvestOutJSON
	decodeBody(e.t, w, &h)
	return h
}

// callHeader is call with the header x-apiary-id.
func (e *env) callHeader(c *http.Cookie, method, path, apiary string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
	r.AddCookie(c)
	r.Header.Set("Origin", moduleURL)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Apiary-Id", apiary)
	return e.do(r)
}

// TestHarvestRoles: owner and editor run a harvest from draft to delete;
// a viewer reads and gets 403 for every change, a stranger 404 for all.
func TestHarvestRoles(t *testing.T) {
	s := newShared(t)
	type op struct {
		name, method, path string
		body               any
		ok                 int
	}
	ops := func(id string) []op {
		p := "/api/harvests/" + id
		return []op{
			{"list", "GET", "/api/harvests?apiaryId=" + s.a.ID, nil, 200},
			{"get", "GET", p, nil, 200},
			{"put", "PUT", p, map[string]any{"notes": "Linde", "harvestHives": []any{map[string]any{"hiveId": s.h.ID, "framesTaken": 5}}}, 200},
			{"weight", "PUT", p + "/weight", map[string]any{"totalWeight": 12.5}, 200},
			{"finalize", "POST", p + "/finalize", nil, 200},
			{"reopen", "POST", p + "/reopen", nil, 200},
			{"delete", "DELETE", p, nil, 200},
		}
	}
	for _, tc := range []struct {
		name string
		c    *http.Cookie
	}{{"owner", s.anna}, {"editor", s.bernd}} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(tc.c, "POST", "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2}))
			mustStatus(t, w, http.StatusCreated)
			var h harvestOutJSON
			decodeBody(t, w, &h)
			if h.Status != store.HarvestDraft || h.ApiaryID != s.a.ID {
				t.Fatalf("created: %+v", h)
			}
			for _, o := range ops(h.ID) {
				mustStatus(t, s.call(tc.c, o.method, o.path, o.body), o.ok)
			}
			if n := s.count("harvests", "1 = 1"); n != 0 {
				t.Fatalf("%d harvests left", n)
			}
		})
	}
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2}))
	for _, tc := range []struct {
		name        string
		c           *http.Cookie
		read, write int
	}{{"viewer", s.clara, 200, 403}, {"stranger", s.dieter, 404, 404}} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, s.call(tc.c, "POST", "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2})), tc.write)
			for _, o := range ops(id) {
				want := tc.write
				if o.method == "GET" {
					want = tc.read
				}
				t.Run(o.name, func(t *testing.T) { mustStatus(t, s.call(tc.c, o.method, o.path, o.body), want) })
			}
		})
	}
	if h := s.harvest(s.anna, id); h.Status != store.HarvestDraft || h.Notes != nil || len(h.HarvestHives) != 1 {
		t.Fatalf("harvest changed: %+v", h)
	}
	if n := s.count("harvests", "1 = 1"); n != 1 {
		t.Fatalf("%d harvests, want 1", n)
	}
}

// TestHarvestUnknownHive: a hive that does not exist, one of a stranger
// and one of another own apiary get the same 400 with the same text, at
// POST and PUT, for the owner and an editor.
func TestHarvestUnknownHive(t *testing.T) {
	s := newShared(t)
	other := s.create(s.anna, "/api/apiaries", map[string]any{"name": "Wiese"})
	ownHive := s.create(s.anna, "/api/hives", map[string]any{"name": "Wiesenvolk", "apiaryId": other})
	draft := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2}))
	hives := []struct{ name, id string }{{"unknown", store.NewUUID()}, {"stranger's", s.hb.ID}, {"other own apiary", ownHive}}
	var first string
	for _, u := range []struct {
		name string
		c    *http.Cookie
	}{{"owner", s.anna}, {"editor", s.bernd}} {
		for _, hv := range hives {
			for _, req := range []struct {
				method, path string
				body         any
			}{
				{"POST", "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 1, hv.id: 2})},
				{"PUT", "/api/harvests/" + draft, map[string]any{"harvestHives": []any{map[string]any{"hiveId": hv.id, "framesTaken": 1}}}},
			} {
				t.Run(u.name+" "+hv.name+" "+req.method, func(t *testing.T) {
					w := s.call(u.c, req.method, req.path, req.body)
					mustStatus(t, w, http.StatusBadRequest)
					body := w.Body.String()
					if first == "" {
						first = body
					}
					if body != first || !strings.Contains(body, "harvestHives: unknown hive") || strings.Contains(body, hv.id) {
						t.Fatalf("body %s, want %s", body, first)
					}
				})
			}
		}
	}
	if n := s.count("harvests", "1 = 1"); n != 1 {
		t.Fatalf("%d harvests, want 1", n)
	}
	if h := s.harvest(s.anna, draft); len(h.HarvestHives) != 1 || *h.HarvestHives[0].HiveID != s.h.ID {
		t.Fatalf("hives of the draft changed: %+v", h.HarvestHives)
	}
}

// TestHarvestApiary: the apiary comes from the header or the body, never
// both differing; a PUT never names it.
func TestHarvestApiary(t *testing.T) {
	s := newShared(t)
	hive := map[string]any{"hiveId": s.h.ID, "framesTaken": 2}
	noApiary := map[string]any{"date": harvestDate, "harvestHives": []any{hive}}
	w := s.callHeader(s.anna, "POST", "/api/harvests", s.a.ID, noApiary)
	mustStatus(t, w, http.StatusCreated)
	var h harvestOutJSON
	decodeBody(t, w, &h)
	if h.ApiaryID != s.a.ID {
		t.Fatalf("apiary from the header: %s", h.ApiaryID)
	}
	mustStatus(t, s.callHeader(s.anna, "POST", "/api/harvests", s.a.ID, harvestBody(s.a.ID, map[string]int{s.h.ID: 1})), http.StatusCreated)
	mustStatus(t, s.callHeader(s.anna, "POST", "/api/harvests", "all", harvestBody(s.a.ID, map[string]int{s.h.ID: 1})), http.StatusCreated)

	many := []any{}
	for range 201 {
		many = append(many, map[string]any{"hiveId": store.NewUUID(), "framesTaken": 1})
	}
	cases := []struct {
		name   string
		header string
		method string
		path   string
		body   any
		msg    string
	}{
		{"neither", "", "POST", "/api/harvests", noApiary, "apiaryId is required"},
		{"header and body differ", s.b.ID, "POST", "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 1}), "must name the same apiary"},
		{"header no UUID", "garten", "POST", "/api/harvests", noApiary, "x-apiary-id must be a UUID"},
		{"apiaryId in PUT", "", "PUT", "/api/harvests/" + h.ID, map[string]any{"apiaryId": s.a.ID}, "apiaryId of a harvest cannot change"},
		{"apiaryId in PUT, same header", s.a.ID, "PUT", "/api/harvests/" + h.ID, map[string]any{"apiaryId": s.a.ID}, "apiaryId of a harvest cannot change"},
		{"201 hives", "", "POST", "/api/harvests", map[string]any{"apiaryId": s.a.ID, "date": harvestDate, "harvestHives": many},
			"harvestHives must have 1 to 200 entries"},
		{"no hives", "", "POST", "/api/harvests", map[string]any{"apiaryId": s.a.ID, "date": harvestDate, "harvestHives": []any{}},
			"harvestHives must have 1 to 200 entries"},
		{"hive twice", "", "POST", "/api/harvests", map[string]any{"apiaryId": s.a.ID, "date": harvestDate, "harvestHives": []any{hive, hive}},
			"each hive at most once"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var w *httptest.ResponseRecorder
			if tc.header != "" {
				w = s.callHeader(s.anna, tc.method, tc.path, tc.header, tc.body)
			} else {
				w = s.call(s.anna, tc.method, tc.path, tc.body)
			}
			mustStatus(t, w, http.StatusBadRequest)
			if !strings.Contains(w.Body.String(), tc.msg) {
				t.Errorf("message %s, want %q", w.Body.String(), tc.msg)
			}
		})
	}
	if n := s.count("harvests", "1 = 1"); n != 3 {
		t.Fatalf("%d harvests, want 3", n)
	}
}

// TestHarvestFlow: DRAFT → weight → finalize → reopen → finalize, with
// the distribution by frames and one HARVEST action per hive with honey.
func TestHarvestFlow(t *testing.T) {
	s := newShared(t)
	h2 := s.create(s.anna, "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID})
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 3, h2: 1}))
	p := "/api/harvests/" + id
	harvestActions := func() []actionJSON {
		t.Helper()
		return s.actions(s.anna, "?type=HARVEST")
	}

	w := s.call(s.bernd, "POST", p+"/finalize", nil)
	mustStatus(t, w, http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "Cannot finalize harvest without total weight") {
		t.Errorf("finalize without weight: %s", w.Body.String())
	}
	mustStatus(t, s.call(s.bernd, "POST", p+"/reopen", nil), http.StatusBadRequest)

	w = s.call(s.bernd, "PUT", p+"/weight", map[string]any{"totalWeight": 20})
	mustStatus(t, w, http.StatusOK)
	var h harvestOutJSON
	decodeBody(t, w, &h)
	want := map[string][2]float64{s.h.ID: {15, 75}, h2: {5, 25}}
	check := func(h harvestOutJSON, status string) {
		t.Helper()
		if h.Status != status || h.TotalWeight == nil || *h.TotalWeight != 20 || h.TotalWeightUnit != "kg" {
			t.Fatalf("harvest %+v, want %s with 20 kg", h, status)
		}
		for _, hh := range h.HarvestHives {
			w := want[*hh.HiveID]
			if hh.HoneyAmount == nil || *hh.HoneyAmount != w[0] || hh.HoneyPercentage == nil || *hh.HoneyPercentage != w[1] ||
				hh.HoneyAmountUnit != "kg" {
				t.Errorf("hive %s: %v kg, %v %%, want %v", hh.HiveName, hh.HoneyAmount, hh.HoneyPercentage, w)
			}
		}
	}
	check(h, store.HarvestInProgress)
	if n := len(harvestActions()); n != 0 {
		t.Fatalf("%d HARVEST actions before the finish", n)
	}

	for round := range 2 {
		w = s.call(s.bernd, "POST", p+"/finalize", nil)
		mustStatus(t, w, http.StatusOK)
		decodeBody(t, w, &h)
		check(h, store.HarvestCompleted)
		list := harvestActions()
		if len(list) != 2 {
			t.Fatalf("round %d: %d HARVEST actions, want 2", round, len(list))
		}
		for _, a := range list {
			if a.HarvestID == nil || *a.HarvestID != id || a.Date != harvestDate || a.Details["type"] != "HARVEST" ||
				a.Details["amount"] != want[a.HiveID][0] || a.Details["unit"] != "kg" || a.CreatedByUserName == nil ||
				*a.CreatedByUserName != bernd.name {
				t.Errorf("round %d: action %+v", round, a)
			}
		}

		// A completed harvest and its actions do not change.
		w = s.call(s.anna, "PUT", p, map[string]any{"notes": "später"})
		mustStatus(t, w, http.StatusBadRequest)
		if !strings.Contains(w.Body.String(), "Reopen it first") {
			t.Errorf("PUT of a completed harvest: %s", w.Body.String())
		}
		mustStatus(t, s.call(s.anna, "PUT", p+"/weight", map[string]any{"totalWeight": 3}), http.StatusBadRequest)
		mustStatus(t, s.call(s.anna, "POST", p+"/finalize", nil), http.StatusBadRequest)
		mustStatus(t, s.call(s.anna, "DELETE", p, nil), http.StatusConflict)
		for _, a := range list {
			mustStatus(t, s.call(s.anna, "PUT", "/api/actions/"+a.ID, map[string]any{"notes": "x"}), http.StatusConflict)
			mustStatus(t, s.call(s.anna, "DELETE", "/api/actions/"+a.ID, nil), http.StatusConflict)
			mustStatus(t, s.call(s.clara, "DELETE", "/api/actions/"+a.ID, nil), http.StatusForbidden)
			mustStatus(t, s.call(s.dieter, "DELETE", "/api/actions/"+a.ID, nil), http.StatusNotFound)
		}

		w = s.call(s.anna, "POST", p+"/reopen", nil)
		mustStatus(t, w, http.StatusOK)
		decodeBody(t, w, &h)
		check(h, store.HarvestInProgress)
		if n := len(harvestActions()); n != 0 {
			t.Fatalf("round %d: %d HARVEST actions after reopen", round, n)
		}
	}

	// A hive whose share rounds to 0 gets no action.
	mustStatus(t, s.call(s.anna, "PUT", p+"/weight", map[string]any{"totalWeight": 0.1}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", p+"/finalize", nil), http.StatusOK)
	if list := harvestActions(); len(list) != 1 || list[0].HiveID != s.h.ID {
		t.Fatalf("actions with a share of 0: %+v", list)
	}
	mustStatus(t, s.call(s.anna, "POST", p+"/reopen", nil), http.StatusOK)
	mustStatus(t, s.call(s.anna, "DELETE", p, nil), http.StatusOK)
	if n := s.count("harvest_hives", "1 = 1") + s.count("actions", "type = 'HARVEST'"); n != 0 {
		t.Fatalf("%d rows left after the delete", n)
	}
}

// TestHarvestMovedHive: a hive in an unfinished harvest does not move
// (409). One that moved before that rule, or after the harvest was
// finished, is never written to by an editor of the harvest's apiary
// only: finalize refuses it with the 400 of an unknown hive and copies no
// new name, reopen leaves its action alone.
func TestHarvestMovedHive(t *testing.T) {
	s := newShared(t)
	wiese := s.create(s.anna, "/api/apiaries", map[string]any{"name": "Wiese"})
	h2 := s.create(s.anna, "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID})
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 3, h2: 1}))
	p := "/api/harvests/" + id
	mustStatus(t, s.call(s.bernd, "PUT", p+"/weight", map[string]any{"totalWeight": 20}), http.StatusOK)
	move := func(apiary, name string) {
		t.Helper()
		mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+h2, map[string]any{"apiaryId": apiary, "name": name}), http.StatusOK)
	}
	actionsAt := func(hive string) int {
		t.Helper()
		return s.count("actions", "type = 'HARVEST' AND harvest_id = ? AND hive_id = ?", id, hive)
	}
	nameOf := func(h harvestOutJSON) string {
		t.Helper()
		for _, hh := range h.HarvestHives {
			if hh.HiveID != nil && *hh.HiveID == h2 {
				return hh.HiveName
			}
		}
		t.Fatalf("hive %s not in the harvest", h2)
		return ""
	}

	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+h2, map[string]any{"apiaryId": wiese, "name": "Wiesenvolk"}), http.StatusConflict)
	s.exec(`UPDATE hives SET apiary_id = ?, name = 'Wiesenvolk' WHERE id = ?`, wiese, h2)
	w := s.call(s.bernd, "POST", p+"/finalize", nil)
	mustStatus(t, w, http.StatusBadRequest)
	if body := w.Body.String(); !strings.Contains(body, "harvestHives: unknown hive") || strings.Contains(body, h2) {
		t.Fatalf("finalize with a moved hive: %s", body)
	}
	h := s.harvest(s.bernd, id)
	if h.Status != store.HarvestInProgress || nameOf(h) != "Volk 2" || s.count("actions", "type = 'HARVEST'") != 0 {
		t.Fatalf("after the refused finalize: %s, name %q, %d actions", h.Status, nameOf(h), s.count("actions", "type = 'HARVEST'"))
	}

	move(s.a.ID, "Wiesenvolk")
	mustStatus(t, s.call(s.bernd, "POST", p+"/finalize", nil), http.StatusOK)
	if h := s.harvest(s.bernd, id); nameOf(h) != "Wiesenvolk" || actionsAt(s.h.ID) != 1 || actionsAt(h2) != 1 {
		t.Fatalf("finalize at home: name %q, actions %d/%d", nameOf(h), actionsAt(s.h.ID), actionsAt(h2))
	}

	move(wiese, "Wiese 2")
	mustStatus(t, s.call(s.bernd, "POST", p+"/reopen", nil), http.StatusOK)
	if h := s.harvest(s.bernd, id); h.Status != store.HarvestInProgress || nameOf(h) != "Wiesenvolk" || actionsAt(s.h.ID) != 0 || actionsAt(h2) != 1 {
		t.Fatalf("reopen: %s, name %q, actions %d/%d", h.Status, nameOf(h), actionsAt(s.h.ID), actionsAt(h2))
	}
	mustStatus(t, s.call(s.bernd, "POST", p+"/finalize", nil), http.StatusBadRequest)
	if actionsAt(s.h.ID) != 0 || actionsAt(h2) != 1 {
		t.Fatalf("refused finalize wrote: actions %d/%d", actionsAt(s.h.ID), actionsAt(h2))
	}

	// Back home, the kept action is replaced, not doubled.
	move(s.a.ID, "Wiese 2")
	mustStatus(t, s.call(s.bernd, "POST", p+"/finalize", nil), http.StatusOK)
	if actionsAt(s.h.ID) != 1 || actionsAt(h2) != 1 || s.count("harvest_actions", "1 = 1") != 2 {
		t.Fatalf("finalize back home: actions %d/%d, %d details", actionsAt(s.h.ID), actionsAt(h2), s.count("harvest_actions", "1 = 1"))
	}
}

// TestHarvestEdit: PUT changes fields and hives and keeps the
// distribution right; the list has the counts of Stockkarte.
func TestHarvestEdit(t *testing.T) {
	s := newShared(t)
	h2 := s.create(s.anna, "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID})
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2}))
	mustStatus(t, s.call(s.anna, "PUT", "/api/harvests/"+id+"/weight", map[string]any{"totalWeight": 3000, "totalWeightUnit": "g"}), http.StatusOK)
	w := s.call(s.anna, "PUT", "/api/harvests/"+id, map[string]any{"date": "2026-07-16T08:00:00.000Z", "notes": "Zeile 1\r\nZeile 2",
		"honeyType": "  Heidehonig ", "waterContent": 22,
		"harvestHives": []any{map[string]any{"hiveId": s.h.ID, "framesTaken": 1}, map[string]any{"hiveId": h2, "framesTaken": 2}}})
	mustStatus(t, w, http.StatusOK)
	var h harvestOutJSON
	decodeBody(t, w, &h)
	if h.Date != "2026-07-16T08:00:00.000Z" || h.Notes == nil || *h.Notes != "Zeile 1\nZeile 2" || h.HoneyType == nil ||
		*h.HoneyType != "Heidehonig" || h.WaterContent == nil || *h.WaterContent != 22 || h.WaterContentRating == nil ||
		*h.WaterContentRating != store.WaterAboveQualityMark || h.Status != store.HarvestInProgress {
		t.Fatalf("after PUT: %+v", h)
	}
	if len(h.HarvestHives) != 2 || *h.HarvestHives[1].HoneyAmount != 2000 || h.HarvestHives[1].HoneyAmountUnit != "g" {
		t.Fatalf("distribution after PUT: %+v", h.HarvestHives)
	}
	w = s.call(s.anna, "PUT", "/api/harvests/"+id, map[string]any{"honeyType": nil, "notes": "", "waterContent": nil})
	mustStatus(t, w, http.StatusOK)
	h = harvestOutJSON{}
	decodeBody(t, w, &h)
	if h.HoneyType != nil || h.Notes != nil || h.WaterContent != nil || h.WaterContentRating != nil || len(h.HarvestHives) != 2 {
		t.Fatalf("after clearing: %+v", h)
	}
	w = s.call(s.clara, "GET", "/api/harvests?apiaryId="+s.a.ID+"&status=IN_PROGRESS", nil)
	mustStatus(t, w, http.StatusOK)
	var list []harvestOutJSON
	decodeBody(t, w, &list)
	if len(list) != 1 || list[0].HiveCount != 2 || list[0].TotalFrames != 3 || list[0].HarvestHives != nil {
		t.Fatalf("list: %s", w.Body.String())
	}
	for _, q := range []string{"status=DRAFT", "startDate=2026-07-17T00:00:00Z", "endDate=2026-07-15T23:00:00Z"} {
		w = s.call(s.anna, "GET", "/api/harvests?"+q, nil)
		mustStatus(t, w, http.StatusOK)
		if strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("%s: %s", q, w.Body.String())
		}
	}
	mustStatus(t, s.call(s.anna, "GET", "/api/harvests?status=DONE", nil), http.StatusBadRequest)
}

// TestHarvestWithdrawal: a treatment with a withdrawal period on the day
// of the harvest shows as a conflict in the harvest and the list; a
// harvest after the period does not.
func TestHarvestWithdrawal(t *testing.T) {
	s := newShared(t)
	product := s.create(s.anna, "/api/treatment-products", map[string]any{"name": "Mittel 7", "physicalForm": "LIQUID", "withdrawalPeriodDays": 7})
	// 23:30 in Berlin on 14 July: the period runs 14 to 20 July there.
	s.create(s.anna, "/api/actions", treatmentBody(s.h.ID, "2026-07-14T21:30:00.000Z",
		map[string]any{"product": "AS", "unit": "ml", "quantity": 20, "productId": product}))
	in := s.create(s.bernd, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2}))
	body := harvestBody(s.a.ID, map[string]int{s.h.ID: 2})
	body["date"] = "2026-07-20T22:00:00.000Z"
	after := s.create(s.bernd, "/api/harvests", body)

	h := s.harvest(s.clara, in)
	if len(h.WithdrawalConflicts) != 1 {
		t.Fatalf("conflicts: %+v", h.WithdrawalConflicts)
	}
	c := h.WithdrawalConflicts[0]
	if c.HiveID != s.h.ID || c.HiveName != "Volk 1" || c.Product != "Mittel 7" || c.TreatmentDate != "2026-07-14T21:30:00.000Z" ||
		c.Until != "2026-07-20T22:00:00.000Z" || c.HarvestDate != harvestDate {
		t.Errorf("conflict %+v", c)
	}
	if h := s.harvest(s.anna, after); len(h.WithdrawalConflicts) != 0 {
		t.Errorf("conflicts after the period: %+v", h.WithdrawalConflicts)
	}
	w := s.call(s.anna, "GET", "/api/harvests", nil)
	mustStatus(t, w, http.StatusOK)
	var list []harvestOutJSON
	decodeBody(t, w, &list)
	for _, l := range list {
		if want := map[string]int{in: 1, after: 0}[l.ID]; len(l.WithdrawalConflicts) != want {
			t.Errorf("list %s: %d conflicts, want %d", l.ID, len(l.WithdrawalConflicts), want)
		}
	}
	// A conflict warns, it does not block.
	mustStatus(t, s.call(s.anna, "PUT", "/api/harvests/"+in+"/weight", map[string]any{"totalWeight": 4}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", "/api/harvests/"+in+"/finalize", nil), http.StatusOK)
}

// TestHarvestValidation: every field has its limits, and an error never
// repeats the value.
func TestHarvestValidation(t *testing.T) {
	s := newShared(t)
	const secret = "Geheimnis"
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 2}))
	post := func(more map[string]any) map[string]any {
		b := harvestBody(s.a.ID, map[string]int{s.h.ID: 2})
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	frames := func(v any) map[string]any {
		return post(map[string]any{"harvestHives": []any{map[string]any{"hiveId": s.h.ID, "framesTaken": v}}})
	}
	put := "/api/harvests/" + id
	cases := []struct {
		name, method, path string
		body               any
		value              string
	}{
		{"honeyType with a newline", "POST", "/api/harvests", post(map[string]any{"honeyType": secret + "\nLinde"}), ""},
		{"honeyType with a control character", "POST", "/api/harvests", post(map[string]any{"honeyType": secret + "\u0007"}), ""},
		{"honeyType with RLO", "POST", "/api/harvests", post(map[string]any{"honeyType": secret + "‮"}), ""},
		{"honeyType with LRM", "PUT", put, map[string]any{"honeyType": "‎" + secret}, ""},
		{"honeyType with an isolate", "PUT", put, map[string]any{"honeyType": secret + "⁦x⁩"}, ""},
		{"honeyType too long", "POST", "/api/harvests", post(map[string]any{"honeyType": strings.Repeat(secret, 7)}), ""},
		{"notes with RLO", "POST", "/api/harvests", post(map[string]any{"notes": secret + "‮"}), ""},
		{"notes with a tab", "PUT", put, map[string]any{"notes": secret + "\tx"}, ""},
		{"notes too long", "PUT", put, map[string]any{"notes": strings.Repeat(secret, 223)}, ""},
		{"waterContent too low", "POST", "/api/harvests", post(map[string]any{"waterContent": 9.9}), "9.9"},
		{"waterContent too high", "PUT", put, map[string]any{"waterContent": 30.1}, "30.1"},
		{"framesTaken 0", "POST", "/api/harvests", frames(0), ""},
		{"framesTaken 101", "POST", "/api/harvests", frames(101), "101"},
		{"framesTaken fraction", "POST", "/api/harvests", frames(1.5), "1.5"},
		{"framesTaken missing", "POST", "/api/harvests", post(map[string]any{"harvestHives": []any{map[string]any{"hiveId": s.h.ID}}}), ""},
		{"hiveId no UUID", "POST", "/api/harvests", post(map[string]any{"harvestHives": []any{map[string]any{"hiveId": secret, "framesTaken": 1}}}), ""},
		{"hives null", "PUT", put, map[string]any{"harvestHives": nil}, ""},
		{"hive with an unknown field", "POST", "/api/harvests", post(map[string]any{"harvestHives": []any{map[string]any{"hiveId": s.h.ID,
			"framesTaken": 1, "honeyAmount": 3}}}), ""},
		{"no date", "POST", "/api/harvests", map[string]any{"apiaryId": s.a.ID, "harvestHives": []any{map[string]any{"hiveId": s.h.ID, "framesTaken": 1}}}, ""},
		{"date", "POST", "/api/harvests", post(map[string]any{"date": "15.07.2026"}), "15.07.2026"},
		{"date null", "PUT", put, map[string]any{"date": nil}, ""},
		{"totalWeight in PUT", "PUT", put, map[string]any{"totalWeight": 3}, ""},
		{"weight 0", "PUT", put + "/weight", map[string]any{"totalWeight": 0}, ""},
		{"weight rounds to 0", "PUT", put + "/weight", map[string]any{"totalWeight": 0.04}, "0.04"},
		{"weight negative", "PUT", put + "/weight", map[string]any{"totalWeight": -1}, ""},
		{"weight too large", "PUT", put + "/weight", map[string]any{"totalWeight": 100001}, "100001"},
		{"weight missing", "PUT", put + "/weight", map[string]any{"totalWeightUnit": "kg"}, ""},
		{"weight unit", "PUT", put + "/weight", map[string]any{"totalWeight": 3, "totalWeightUnit": "lb"}, "lb"},
		{"HARVEST in inspect", "POST", "/api/batch-inspections/" + s.bi.ID + "/inspect", map[string]any{"hiveId": s.h.ID, "date": harvestDate,
			"actions": []any{map[string]any{"type": "HARVEST", "details": map[string]any{"type": "HARVEST", "amount": 3, "unit": "kg"}}}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(s.anna, tc.method, tc.path, tc.body)
			mustStatus(t, w, http.StatusBadRequest)
			body := w.Body.String()
			if strings.Contains(body, secret) || tc.value != "" && strings.Contains(body, tc.value) {
				t.Fatalf("the error repeats a value: %s", body)
			}
			if strings.HasPrefix(tc.name, "HARVEST") && !strings.Contains(body, "HARVEST actions are created by finishing a harvest") {
				t.Errorf("message: %s", body)
			}
		})
	}
	if n := s.count("harvests", "1 = 1"); n != 1 {
		t.Fatalf("%d harvests, want 1", n)
	}
	if h := s.harvest(s.anna, id); h.HoneyType != nil || h.Notes != nil || h.TotalWeight != nil || h.HarvestHives[0].FramesTaken != 2 {
		t.Fatalf("harvest changed: %+v", h)
	}
	// A newline is fine in notes, and plain text in honeyType.
	w := s.call(s.anna, "PUT", put, map[string]any{"notes": "Zeile 1\nZeile 2", "honeyType": "Lindenhonig (Stadt)"})
	mustStatus(t, w, http.StatusOK)
}

// TestVosHarvests: the export of the keeper has her harvests; the erase
// of a helper unlinks him from the HARVEST actions he made, that of the
// keeper takes the harvests. The log holds no honey type, note or amount.
func TestVosHarvests(t *testing.T) {
	s := newShared(t)
	body := harvestBody(s.a.ID, map[string]int{s.h.ID: 2})
	body["honeyType"], body["notes"] = "Robinie-Geheim", "Notiz-Geheim"
	id := s.create(s.bernd, "/api/harvests", body)
	mustStatus(t, s.call(s.bernd, "PUT", "/api/harvests/"+id+"/weight", map[string]any{"totalWeight": 47.3}), http.StatusOK)
	mustStatus(t, s.call(s.bernd, "POST", "/api/harvests/"+id+"/finalize", nil), http.StatusOK)

	var doc struct {
		Apiaries []struct {
			ID       string `json:"id"`
			Harvests []struct {
				ID          string   `json:"id"`
				Status      string   `json:"status"`
				TotalWeight *float64 `json:"totalWeight"`
				HoneyType   *string  `json:"honeyType"`
				Hives       []struct {
					HiveID      *string  `json:"hiveId"`
					HiveName    string   `json:"hiveName"`
					HoneyAmount *float64 `json:"honeyAmount"`
				} `json:"hives"`
			} `json:"harvests"`
			Hives []struct {
				Actions []struct {
					Type             string  `json:"type"`
					HarvestID        *string `json:"harvestId"`
					CreatedBySubject bool    `json:"createdBySubject"`
				} `json:"actions"`
			} `json:"hives"`
		} `json:"apiaries"`
		AuthoredActions []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"authoredActions"`
	}
	decodeBody(t, s.vosExport(anna.sub), &doc)
	if len(doc.Apiaries) != 1 || len(doc.Apiaries[0].Harvests) != 1 {
		t.Fatalf("export: %+v", doc)
	}
	hv := doc.Apiaries[0].Harvests[0]
	if hv.ID != id || hv.Status != store.HarvestCompleted || *hv.TotalWeight != 47.3 || *hv.HoneyType != "Robinie-Geheim" ||
		len(hv.Hives) != 1 || *hv.Hives[0].HiveID != s.h.ID || *hv.Hives[0].HoneyAmount != 47.3 {
		t.Fatalf("exported harvest: %+v", hv)
	}
	found := false
	for _, a := range doc.Apiaries[0].Hives[0].Actions {
		if a.Type == "HARVEST" {
			found = a.HarvestID != nil && *a.HarvestID == id && !a.CreatedBySubject
		}
	}
	if !found {
		t.Errorf("export has no HARVEST action of the harvest: %+v", doc.Apiaries[0].Hives)
	}
	decodeBody(t, s.vosExport(bernd.sub), &doc)
	if len(doc.Apiaries) != 0 || len(doc.AuthoredActions) != 1 || doc.AuthoredActions[0].Type != "HARVEST" {
		t.Fatalf("export of the helper: %+v", doc)
	}

	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
	if n := s.count("actions", "type = 'HARVEST' AND created_by_sub IS NOT NULL"); n != 0 {
		t.Fatalf("%d HARVEST actions still name the helper", n)
	}
	if n := s.count("actions", "type = 'HARVEST'"); n != 1 {
		t.Fatalf("%d HARVEST actions, want 1", n)
	}
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	for _, table := range []string{"harvests", "harvest_hives", "harvest_actions"} {
		if n := s.count(table, "1 = 1"); n != 0 {
			t.Errorf("%d rows in %s after the erase", n, table)
		}
	}
	logs := s.logs.String()
	for _, v := range []string{"Robinie-Geheim", "Notiz-Geheim", "47.3"} {
		if strings.Contains(logs, v) {
			t.Errorf("the log holds %q", v)
		}
	}
}

// TestOrphanHarvestActionDelete: the HARVEST action a moved hive kept
// loses its harvest when the harvest is deleted; then DELETE takes it
// with the usual 200, while PUT still refuses it.
func TestOrphanHarvestActionDelete(t *testing.T) {
	s := newShared(t)
	wiese := s.create(s.anna, "/api/apiaries", map[string]any{"name": "Wiese"})
	h2 := s.create(s.anna, "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID})
	id := s.create(s.anna, "/api/harvests", harvestBody(s.a.ID, map[string]int{s.h.ID: 3, h2: 1}))
	p := "/api/harvests/" + id
	mustStatus(t, s.call(s.anna, "PUT", p+"/weight", map[string]any{"totalWeight": 20}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", p+"/finalize", nil), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+h2, map[string]any{"apiaryId": wiese}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", p+"/reopen", nil), http.StatusOK)
	mustStatus(t, s.call(s.anna, "DELETE", p, nil), http.StatusOK)

	w := s.call(s.anna, "GET", "/api/actions?type=HARVEST&hiveId="+h2, nil)
	mustStatus(t, w, http.StatusOK)
	var list []struct {
		ID        string  `json:"id"`
		HarvestID *string `json:"harvestId"`
	}
	decodeBody(t, w, &list)
	if len(list) != 1 || list[0].HarvestID != nil {
		t.Fatalf("HARVEST actions of the moved hive: %+v", list)
	}
	a := "/api/actions/" + list[0].ID
	mustStatus(t, s.call(s.anna, "PUT", a, map[string]any{"notes": "x"}), http.StatusConflict)
	mustStatus(t, s.call(s.anna, "DELETE", a, nil), http.StatusOK)
	mustStatus(t, s.call(s.anna, "GET", a, nil), http.StatusNotFound)
	if n := s.count("actions", "type = 'HARVEST'"); n != 0 {
		t.Fatalf("%d HARVEST actions left", n)
	}
}
