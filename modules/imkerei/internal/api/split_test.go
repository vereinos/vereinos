package api_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// hiveDetailJSON is what the tests read of one hive.
type hiveDetailJSON struct {
	ID               string  `json:"id"`
	ApiaryID         string  `json:"apiaryId"`
	Name             string  `json:"name"`
	Status           string  `json:"status"`
	InstallationDate *string `json:"installationDate"`
	UpdatedAt        string  `json:"updatedAt"`
	Settings         struct {
		Inspection *struct {
			FrequencyDays int `json:"frequencyDays"`
		} `json:"inspection"`
	} `json:"settings"`
	Boxes []struct {
		ID            string  `json:"id"`
		Position      int     `json:"position"`
		FrameCount    int     `json:"frameCount"`
		MaxFrameCount int     `json:"maxFrameCount"`
		HasExcluder   bool    `json:"hasExcluder"`
		Type          string  `json:"type"`
		Variant       *string `json:"variant"`
		FrameSizeID   *string `json:"frameSizeId"`
	} `json:"boxes"`
	ParentHiveID *string        `json:"parentHiveId"`
	ParentHive   *hiveRefJSON   `json:"parentHive"`
	Offspring    []hiveRefJSON  `json:"offspring"`
	Raw          map[string]any `json:"-"`
}

type hiveRefJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (e *env) hive(c *http.Cookie, id string) hiveDetailJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/hives/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var h hiveDetailJSON
	decodeBody(e.t, w, &h)
	decodeBody(e.t, w, &h.Raw)
	return h
}

func (e *env) status(c *http.Cookie, id string) string {
	e.t.Helper()
	return e.hive(c, id).Status
}

// splitJSON is the answer to a split.
type splitJSON struct {
	SplitID      string `json:"splitId"`
	SourceHiveID string `json:"sourceHiveId"`
	NewHiveID    string `json:"newHiveId"`
}

// split splits hive id with body and fails unless the answer is 201.
func (e *env) split(c *http.Cookie, id string, body map[string]any) splitJSON {
	e.t.Helper()
	w := e.call(c, "POST", "/api/hives/"+id+"/split", body)
	mustStatus(e.t, w, http.StatusCreated)
	var out splitJSON
	decodeBody(e.t, w, &out)
	return out
}

// splitFixture is Anna's apiary A with hive H: brood boxes of 8 frames
// (ZANDER, at most 11) and 10 frames and a honey box of 9.
type splitFixture struct {
	*env
	c                   *http.Cookie
	a, h                string
	brood8, brood10, hb string
}

func newSplitFixture(t *testing.T) *splitFixture {
	t.Helper()
	f := &splitFixture{env: newEnv(t)}
	f.c = f.signIn(anna)
	var a, h idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach"}), &a)
	w := f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Mutter", "apiaryId": a.ID, "installationDate": "2025-05-01T00:00:00.000Z",
		"settings": map[string]any{"inspection": map[string]any{"frequencyDays": 9}},
		"boxes": []any{
			box(0, 8, "BROOD", map[string]any{"variant": "ZANDER", "frameSizeId": sizeZander, "maxFrameCount": 11, "hasExcluder": true}),
			box(1, 10, "BROOD", map[string]any{"variant": "ZANDER"}),
			box(2, 9, "HONEY", map[string]any{"variant": "ZANDER"}),
		}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &h)
	f.a, f.h = a.ID, h.ID
	boxes := f.hive(f.c, h.ID).Boxes
	f.brood8, f.brood10, f.hb = boxes[0].ID, boxes[1].ID, boxes[2].ID
	return f
}

// body is a split of 3 frames from the 8 and 2 from the 10.
func (f *splitFixture) body(more map[string]any) map[string]any {
	b := map[string]any{"date": "2026-10-24T10:00:00.000Z", "newHiveName": "Ableger 1", "queenDisposition": "STAYED_WITH_SOURCE",
		"framesMoved": []any{map[string]any{"boxId": f.brood8, "count": 3}, map[string]any{"boxId": f.brood10, "count": 2}}}
	maps.Copy(b, more)
	for k, v := range more {
		if v == nil {
			delete(b, k)
		}
	}
	return b
}

func TestGoldenSplit(t *testing.T) {
	f := newSplitFixture(t)
	e := f.env
	e.now = e.now.Add(time.Minute)
	w := e.call(f.c, "POST", "/api/hives/"+f.h+"/split", f.body(map[string]any{"notes": "Weiselzelle im Ableger", "followUpDays": 24}))
	mustStatus(t, w, http.StatusCreated)
	golden(t, "hive-split", w)
	var s splitJSON
	decodeBody(t, w, &s)
	w = e.call(f.c, "GET", "/api/hives/"+s.NewHiveID, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "hive-get-split", w)
	w = e.call(f.c, "GET", "/api/hives/"+f.h, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "hive-get-offspring", w)
	w = e.call(f.c, "GET", "/api/actions?type=SPLIT", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "action-list-split", w)
	e.now = e.now.Add(time.Minute)
	mustStatus(t, e.call(f.c, "POST", "/api/actions", action("STATUS_CHANGE", map[string]any{"toStatus": "SOLD"},
		map[string]any{"hiveId": s.NewHiveID, "date": "2026-10-25T10:00:00.000Z"})), http.StatusCreated)
	w = e.vosExport(anna.sub)
	mustStatus(t, w, http.StatusOK)
	golden(t, "vos-export-split", w)
}

// TestStatusChange: the status of the hive is the one of its newest
// STATUS_CHANGE action, by date; without any left it stays.
func TestStatusChange(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	ids := map[string]string{}
	change := func(name, to, date string) func(*testing.T) {
		return func(t *testing.T) {
			w := e.call(c, "POST", "/api/actions", action("STATUS_CHANGE", map[string]any{"toStatus": to},
				map[string]any{"hiveId": h.ID, "date": date}))
			mustStatus(t, w, http.StatusCreated)
			var x actionJSON
			decodeBody(t, w, &x)
			ids[name] = x.ID
		}
	}
	call := func(method, name string, body any) func(*testing.T) {
		return func(t *testing.T) { mustStatus(t, e.call(c, method, "/api/actions/"+ids[name], body), http.StatusOK) }
	}
	steps := []struct {
		name string
		do   func(*testing.T)
		want string
	}{
		{"dead", change("dead", "DEAD", "2026-10-20T10:00:00.000Z"), "DEAD"},
		{"sold back-dated changes nothing", change("sold", "SOLD", "2026-10-10T10:00:00.000Z"), "DEAD"},
		{"unknown, newest", change("unknown", "UNKNOWN", "2026-10-22T10:00:00.000Z"), "UNKNOWN"},
		{"newest moved back", call("PUT", "unknown", map[string]any{"date": "2026-10-01T10:00:00.000Z"}), "DEAD"},
		{"newest moved forward", call("PUT", "unknown", map[string]any{"date": "2026-10-23T10:00:00.000Z"}), "UNKNOWN"},
		{"newest is a note now", call("PUT", "unknown", action("NOTE", map[string]any{"content": "doch nicht"}, nil)), "DEAD"},
		{"note is a change again", call("PUT", "unknown", action("STATUS_CHANGE", map[string]any{"toStatus": "INACTIVE"}, nil)), "INACTIVE"},
		{"delete the newest", call("DELETE", "unknown", nil), "DEAD"},
		{"delete dead", call("DELETE", "dead", nil), "SOLD"},
		{"delete the last", call("DELETE", "sold", nil), "SOLD"},
	}
	var updated string
	for i, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			e.now = e.now.Add(time.Minute)
			s.do(t)
			got := e.hive(c, h.ID)
			if got.Status != s.want {
				t.Fatalf("status %s, want %s", got.Status, s.want)
			}
			if i > 0 && got.Status == steps[i-1].want && got.UpdatedAt != updated {
				t.Errorf("updatedAt moved without a change of status: %s, was %s", got.UpdatedAt, updated)
			}
			if got.Status != "ACTIVE" && i == 0 && got.UpdatedAt != store0(e.now) {
				t.Errorf("updatedAt %s did not follow the status", got.UpdatedAt)
			}
			updated = got.UpdatedAt
		})
	}
	// fromStatus is the status before; given, it is kept.
	var x actionJSON
	w := e.call(c, "POST", "/api/actions", action("STATUS_CHANGE", map[string]any{"toStatus": "DEAD"}, map[string]any{"hiveId": h.ID}))
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &x)
	if x.Details["fromStatus"] != "SOLD" || x.Details["toStatus"] != "DEAD" || e.status(c, h.ID) != "DEAD" {
		t.Fatalf("status change: %+v", x)
	}
	w = e.call(c, "PUT", "/api/actions/"+x.ID, map[string]any{"details": map[string]any{"type": "STATUS_CHANGE", "toStatus": "UNKNOWN"}})
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &x)
	if x.Details["fromStatus"] != "SOLD" || x.Details["toStatus"] != "UNKNOWN" || e.status(c, h.ID) != "UNKNOWN" {
		t.Fatalf("status change after PUT: %+v", x)
	}
	w = e.call(c, "POST", "/api/actions", action("STATUS_CHANGE", map[string]any{"fromStatus": "INACTIVE", "toStatus": "ACTIVE"},
		map[string]any{"hiveId": h.ID}))
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &x)
	if x.Details["fromStatus"] != "INACTIVE" || e.status(c, h.ID) != "ACTIVE" {
		t.Fatalf("status change with fromStatus: %+v", x)
	}
	// PATCH of the hive writes no action.
	n := e.count("actions", "1 = 1")
	mustStatus(t, e.call(c, "PATCH", "/api/hives/"+h.ID, map[string]any{"status": "DEAD"}), http.StatusOK)
	if e.count("actions", "1 = 1") != n || e.status(c, h.ID) != "DEAD" {
		t.Fatal("PATCH of the status wrote an action or did not set it")
	}
}

func store0(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// TestStatusChangeAtInspections: status changes at inspections, through a
// batch, when an inspection moves, is sent again or deleted.
func TestStatusChangeAtInspections(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	var a, h1, h2 idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID}), &h1)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": a.ID}), &h2)
	change := func(to string) map[string]any { return action("STATUS_CHANGE", map[string]any{"toStatus": to}, nil) }

	var i1 idJSON
	w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h1.ID, "date": "2026-10-20T10:00:00.000Z",
		"actions": []any{change("INACTIVE")}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &i1)
	if s := e.status(c, h1.ID); s != "INACTIVE" {
		t.Fatalf("after an inspection with a status change: %s", s)
	}
	stored := e.actions(c, "?hiveId="+h1.ID)
	if len(stored) != 1 || stored[0].Details["fromStatus"] != "ACTIVE" {
		t.Fatalf("stored status change: %+v", stored)
	}

	// Through a batch.
	var b idJSON
	decodeBody(t, e.call(c, "POST", "/api/batch-inspections", map[string]any{"name": "Runde", "apiaryId": a.ID, "hiveIds": []string{h1.ID}}), &b)
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
	w = e.call(c, "POST", "/api/batch-inspections/"+b.ID+"/inspect", map[string]any{"hiveId": h1.ID, "date": "2026-10-21T10:00:00.000Z",
		"actions": []any{change("DEAD")}})
	mustStatus(t, w, http.StatusCreated)
	var inspected struct {
		Inspection idJSON `json:"inspection"`
	}
	decodeBody(t, w, &inspected)
	if s := e.status(c, h1.ID); s != "DEAD" {
		t.Fatalf("after inspect: %s", s)
	}

	// The same list again changes nothing: no new action, same status.
	e.now = e.now.Add(time.Minute)
	before := e.hive(c, h1.ID)
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+i1.ID, map[string]any{"actions": []any{change("INACTIVE")}}), http.StatusOK)
	after := e.actions(c, "?hiveId="+h1.ID)
	if got := e.hive(c, h1.ID); got.Status != "DEAD" || got.UpdatedAt != before.UpdatedAt || len(after) != 2 ||
		!slices.ContainsFunc(after, func(x actionJSON) bool { return x.ID == stored[0].ID && x.Details["fromStatus"] == "ACTIVE" }) {
		t.Fatalf("after sending the same actions again: %s, %+v", got.Status, after)
	}

	// The inspection of the batch moves to hive 2: both are computed again.
	w = e.call(c, "PATCH", "/api/inspections/"+inspected.Inspection.ID, map[string]any{"hiveId": h2.ID})
	mustStatus(t, w, http.StatusOK)
	if s1, s2 := e.status(c, h1.ID), e.status(c, h2.ID); s1 != "INACTIVE" || s2 != "DEAD" {
		t.Fatalf("after the move: %s, %s", s1, s2)
	}

	// Deleting it leaves the older change of hive 2.
	mustStatus(t, e.call(c, "POST", "/api/actions", action("STATUS_CHANGE", map[string]any{"toStatus": "SOLD"},
		map[string]any{"hiveId": h2.ID, "date": "2026-10-15T10:00:00.000Z"})), http.StatusCreated)
	if s := e.status(c, h2.ID); s != "DEAD" {
		t.Fatalf("a back-dated change: %s", s)
	}
	mustStatus(t, e.call(c, "DELETE", "/api/inspections/"+inspected.Inspection.ID, nil), http.StatusOK)
	if s := e.status(c, h2.ID); s != "SOLD" {
		t.Fatalf("after deleting the inspection: %s", s)
	}
	// Replacing the actions by none: no status change left, the status stays.
	mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+i1.ID, map[string]any{"actions": []any{}}), http.StatusOK)
	if s := e.status(c, h1.ID); s != "INACTIVE" {
		t.Fatalf("after removing the last status change: %s", s)
	}
}

// TestSplit: 3 + 2 frames of brood boxes with 8 and 10 make a daughter
// with one brood box of 5 frames shaped like the lowest brood box of the
// mother; the mother keeps 5 and 8.
func TestSplit(t *testing.T) {
	f := newSplitFixture(t)
	s := f.split(f.c, f.h, f.body(nil))
	if s.SourceHiveID != f.h || s.NewHiveID == "" || s.SplitID == "" {
		t.Fatalf("answer: %+v", s)
	}
	if got := f.frames(f.c, f.h); !slices.Equal(got, []int{5, 8, 9}) {
		t.Errorf("frames of the mother: %v", got)
	}
	d := f.hive(f.c, s.NewHiveID)
	if d.Name != "Ableger 1" || d.Status != "ACTIVE" || d.ApiaryID != f.a || d.InstallationDate == nil ||
		*d.InstallationDate != "2026-10-24T10:00:00.000Z" || d.Settings.Inspection == nil || d.Settings.Inspection.FrequencyDays != 9 {
		t.Errorf("daughter: %+v", d)
	}
	if len(d.Boxes) != 1 {
		t.Fatalf("boxes of the daughter: %+v", d.Boxes)
	}
	if b := d.Boxes[0]; b.Position != 0 || b.FrameCount != 5 || b.MaxFrameCount != 11 || b.Type != "BROOD" || b.HasExcluder ||
		b.Variant == nil || *b.Variant != "ZANDER" || b.FrameSizeID == nil || *b.FrameSizeID != sizeZander {
		t.Errorf("brood box of the daughter: %+v", b)
	}
	if d.ParentHiveID == nil || *d.ParentHiveID != f.h || d.ParentHive == nil || d.ParentHive.Name != "Mutter" || len(d.Offspring) != 0 {
		t.Errorf("lineage of the daughter: %+v", d)
	}
	m := f.hive(f.c, f.h)
	if m.ParentHiveID != nil || m.ParentHive != nil || len(m.Offspring) != 1 || m.Offspring[0].ID != s.NewHiveID {
		t.Errorf("lineage of the mother: %+v", m)
	}
	list := f.actions(f.c, "?type=SPLIT")
	if len(list) != 2 {
		t.Fatalf("SPLIT actions: %+v", list)
	}
	byHive := map[string]actionJSON{}
	for _, x := range list {
		byHive[x.HiveID] = x
		if x.Details["splitId"] != s.SplitID || x.Details["framesMoved"] != 5.0 || x.Details["queenDisposition"] != "STAYED_WITH_SOURCE" ||
			x.InspectionID != nil || x.Date != "2026-10-24T10:00:00.000Z" || x.CreatedByUserName == nil || *x.CreatedByUserName != anna.name {
			t.Errorf("SPLIT action: %+v", x)
		}
	}
	if byHive[f.h].Details["role"] != "SOURCE" || byHive[f.h].Details["counterpartHiveId"] != s.NewHiveID ||
		byHive[s.NewHiveID].Details["role"] != "NEW" || byHive[s.NewHiveID].Details["counterpartHiveId"] != f.h {
		t.Errorf("roles: %+v", byHive)
	}
	// No log of the boxes, as in Stockkarte; the list of hives stays as it was.
	if n := f.count("actions", "type = 'BOX_CONFIGURATION'"); n != 0 {
		t.Errorf("%d box logs", n)
	}
	w := f.call(f.c, "GET", "/api/hives", nil)
	if strings.Contains(w.Body.String(), "parentHive") {
		t.Errorf("the list has the lineage: %s", w.Body.String())
	}
	if body := f.call(f.c, "GET", "/api/hives/"+f.h, nil).Body.String(); !strings.Contains(body, `"parentHiveId":null,"parentHive":null`) {
		t.Errorf("mother without a mother: %s", body)
	}
	want := `"parentHiveId":"` + f.h + `","parentHive":{"id":"` + f.h + `","name":"Mutter","status":"ACTIVE"}`
	if body := f.call(f.c, "GET", "/api/hives/"+s.NewHiveID, nil).Body.String(); !strings.Contains(body, want) {
		t.Errorf("daughter: %s", body)
	}

	// To another apiary of Anna, from a plain brood box: the daughter takes
	// its capacity of 10 and no variant.
	var a2, plain idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/apiaries", map[string]any{"name": "Wiese"}), &a2)
	w = f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Schlicht", "apiaryId": f.a, "boxes": []any{box(0, 4, "BROOD", nil)}})
	decodeBody(t, w, &plain)
	pb := f.hive(f.c, plain.ID).Boxes[0].ID
	s2 := f.split(f.c, plain.ID, map[string]any{"date": "2026-10-25T08:00:00+02:00", "newHiveName": "Wiesenableger", "apiaryId": a2.ID,
		"queenDisposition": "NEW_IS_QUEENLESS", "framesMoved": []any{map[string]any{"boxId": strings.ToUpper(pb), "count": 4}}, "followUpDays": nil})
	d2 := f.hive(f.c, s2.NewHiveID)
	if d2.ApiaryID != a2.ID || d2.Boxes[0].FrameCount != 4 || d2.Boxes[0].MaxFrameCount != 10 || d2.Boxes[0].Variant != nil ||
		*d2.InstallationDate != "2026-10-25T06:00:00.000Z" {
		t.Errorf("daughter at another apiary: %+v", d2)
	}
	if got := f.frames(f.c, plain.ID); !slices.Equal(got, []int{0}) {
		t.Errorf("frames of the plain mother: %v", got)
	}
}

// TestSplitRefused: every refused split answers 400, 403 or 404 and
// changes nothing; the errors name no value.
func TestSplitRefused(t *testing.T) {
	f := newSplitFixture(t)
	cb, cd := f.signIn(bernd), f.signIn(dieter)
	var other, foreign, bernds idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Nachbar", "apiaryId": f.a, "boxes": []any{box(0, 6, "BROOD", nil)}}), &other)
	otherBox := f.hive(f.c, other.ID).Boxes[0].ID
	decodeBody(t, f.call(cd, "POST", "/api/apiaries", map[string]any{"name": "Dieters Wald"}), &foreign)
	decodeBody(t, f.call(cb, "POST", "/api/apiaries", map[string]any{"name": "Bernds Garten"}), &bernds)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	const secret = "Geheimnis"
	moves := func(m ...any) map[string]any { return map[string]any{"framesMoved": append([]any{}, m...)} }
	mv := func(id string, n any) map[string]any { return map[string]any{"boxId": id, "count": n} }
	many := make([]any, 21)
	for i := range many {
		many[i] = mv(f.brood8, 1)
	}
	cases := []struct {
		name   string
		c      *http.Cookie
		body   map[string]any
		status int
		msg    string
	}{
		{"honey box", f.c, f.body(moves(mv(f.hb, 1))), 400, "Frames can only be moved from brood boxes"},
		{"too many frames", f.c, f.body(moves(mv(f.brood8, 9))), 400, "Cannot move more frames from a box than it has"},
		{"twice the same box", f.c, f.body(moves(mv(f.brood8, 1), mv(f.brood8, 1))), 400, "framesMoved must not name a box twice"},
		{"box of another hive", f.c, f.body(moves(mv(otherBox, 1))), 400, "Box does not belong to the source hive"},
		{"unknown box", f.c, f.body(moves(mv("00000000-0000-4000-8000-999999999999", 1))), 400, "Box does not belong to the source hive"},
		{"queenId without MOVED_TO_NEW", f.c, f.body(map[string]any{"queenId": "00000000-0000-4000-8000-999999999999"}), 400, "queenId only goes with MOVED_TO_NEW"},
		{"queenId of no queen of the mother", f.c, f.body(map[string]any{"queenId": "00000000-0000-4000-8000-999999999999", "queenDisposition": "MOVED_TO_NEW"}), 400, "Queen is not the current queen of the source hive"},
		{"queenId no UUID", f.c, f.body(map[string]any{"queenId": secret, "queenDisposition": "MOVED_TO_NEW"}), 400, ""},
		{"no frames", f.c, f.body(moves()), 400, ""},
		{"21 boxes", f.c, f.body(moves(many...)), 400, ""},
		{"count 0", f.c, f.body(moves(mv(f.brood8, 0))), 400, ""},
		{"count fraction", f.c, f.body(moves(mv(f.brood8, 1.5))), 400, ""},
		{"count 1001", f.c, f.body(moves(mv(f.brood8, 1001))), 400, ""},
		{"boxId no UUID", f.c, f.body(moves(mv(secret, 1))), 400, ""},
		{"no date", f.c, f.body(map[string]any{"date": nil}), 400, ""},
		{"date", f.c, f.body(map[string]any{"date": "24.10.2026"}), 400, ""},
		{"no name", f.c, f.body(map[string]any{"newHiveName": nil}), 400, ""},
		{"empty name", f.c, f.body(map[string]any{"newHiveName": "  "}), 400, ""},
		{"name too long", f.c, f.body(map[string]any{"newHiveName": strings.Repeat(secret, 23)}), 400, ""},
		{"notes too long", f.c, f.body(map[string]any{"notes": strings.Repeat(secret, 1112)}), 400, ""},
		{"queen disposition", f.c, f.body(map[string]any{"queenDisposition": secret}), 400, ""},
		{"no queen disposition", f.c, f.body(map[string]any{"queenDisposition": nil}), 400, ""},
		{"followUpDays", f.c, f.body(map[string]any{"followUpDays": 366}), 400, ""},
		{"followUpDays fraction", f.c, f.body(map[string]any{"followUpDays": 2.5}), 400, ""},
		{"unknown field", f.c, f.body(map[string]any{"mood": secret}), 400, ""},
		{"apiary no UUID", f.c, f.body(map[string]any{"apiaryId": secret}), 400, ""},
		{"apiary of a stranger", f.c, f.body(map[string]any{"apiaryId": foreign.ID}), 404, "Not Found"},
		{"apiary of another owner", cb, f.body(map[string]any{"apiaryId": bernds.ID}), 403, "A split can only go to an apiary of the same owner"},
		{"stranger", cd, f.body(nil), 404, "Not Found"},
	}
	before := f.count("hives", "1 = 1")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := f.call(tc.c, "POST", "/api/hives/"+f.h+"/split", tc.body)
			mustStatus(t, w, tc.status)
			var e struct {
				Message string `json:"message"`
			}
			decodeBody(t, w, &e)
			if tc.msg != "" && e.Message != tc.msg {
				t.Errorf("message %q, want %q", e.Message, tc.msg)
			}
			if strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), f.brood8) {
				t.Errorf("the error names a value: %s", w.Body.String())
			}
		})
	}
	if n := f.count("hives", "1 = 1"); n != before {
		t.Errorf("%d hives, want %d", n, before)
	}
	if got := f.frames(f.c, f.h); !slices.Equal(got, []int{8, 10, 9}) {
		t.Errorf("frames of the mother: %v", got)
	}
	if n := f.count("actions", "type = 'SPLIT'"); n != 0 {
		t.Errorf("%d SPLIT actions", n)
	}
	// SPLIT only comes from a split.
	for _, path := range []string{"/api/actions", "/api/inspections"} {
		body := action("SPLIT", map[string]any{"framesMoved": 2, "queenDisposition": "MOVED_TO_NEW"}, map[string]any{"hiveId": f.h})
		if path == "/api/inspections" {
			body = map[string]any{"hiveId": f.h, "date": "2026-10-20T10:00:00.000Z", "actions": []any{
				action("SPLIT", map[string]any{"framesMoved": 2, "queenDisposition": "MOVED_TO_NEW"}, nil)}}
		}
		w := f.call(f.c, "POST", path, body)
		mustStatus(t, w, http.StatusBadRequest)
		if !strings.Contains(w.Body.String(), "SPLIT actions are created by splitting a hive") {
			t.Errorf("%s: %s", path, w.Body.String())
		}
	}
}

// TestUndoSplit: the frames go back, daughter and actions go; records
// of the daughter need force, and force needs the owner.
func TestUndoSplit(t *testing.T) {
	f := newSplitFixture(t)
	cb := f.signIn(bernd)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	undo := func(c *http.Cookie, hive, split, query string) *httpResult {
		w := f.call(c, "DELETE", "/api/hives/"+hive+"/splits/"+split+query, nil)
		return &httpResult{w.Code, w.Body.String()}
	}

	// Without records an editor may.
	s := f.split(cb, f.h, f.body(nil))
	if r := undo(cb, s.NewHiveID, s.SplitID, ""); r.code != 400 || !strings.Contains(r.body, "Split does not belong to this hive") {
		t.Fatalf("undo at the daughter: %+v", r)
	}
	if r := undo(cb, f.h, "00000000-0000-4000-8000-999999999999", ""); r.code != 404 || !strings.Contains(r.body, "Split not found") {
		t.Fatalf("unknown split: %+v", r)
	}
	if r := undo(cb, f.h, "kein-split", ""); r.code != 404 {
		t.Fatalf("split no UUID: %+v", r)
	}
	if r := undo(cb, f.h, s.SplitID, ""); r.code != 200 || r.body != `{"success":true}`+"\n" {
		t.Fatalf("undo: %+v", r)
	}
	// The 5 frames go back to the lowest brood box (Stockkarte), not to
	// the boxes they came from.
	if got := f.frames(f.c, f.h); !slices.Equal(got, []int{10, 8, 9}) {
		t.Errorf("frames after undo: %v", got)
	}
	if n := f.count("hives", "id = ?", s.NewHiveID) + f.count("actions", "type = 'SPLIT'") + f.count("boxes", "hive_id = ?", s.NewHiveID); n != 0 {
		t.Errorf("%d rows of the split left", n)
	}
	if r := undo(f.c, f.h, s.SplitID, ""); r.code != 404 {
		t.Fatalf("undo twice: %+v", r)
	}

	// With an inspection at the daughter: 409, force as editor 403, force
	// as owner 200 with everything of the daughter.
	s = f.split(f.c, f.h, f.body(nil))
	mustStatus(t, f.call(cb, "POST", "/api/inspections", map[string]any{"hiveId": s.NewHiveID, "date": "2026-10-25T10:00:00.000Z",
		"actions": []any{frame(1)}}), http.StatusCreated)
	if r := undo(f.c, f.h, s.SplitID, ""); r.code != 409 || !strings.Contains(r.body, "The new hive already has records; pass force=true to undo anyway.") {
		t.Fatalf("undo with records: %+v", r)
	} else if c := conflictOf(t, r.body); !slices.Equal(c.Reasons, []string{"inspections", "actions"}) || c.DaughterChangedAt != nil {
		t.Errorf("reasons with an inspection: %+v", c)
	}
	if r := undo(cb, f.h, s.SplitID, "?force=true"); r.code != 403 {
		t.Fatalf("force as editor: %+v", r)
	}
	if r := undo(f.c, f.h, s.SplitID, "?force=true"); r.code != 200 {
		t.Fatalf("force as owner: %+v", r)
	}
	if n := f.count("hives", "id = ?", s.NewHiveID) + f.count("inspections", "1 = 1") + f.count("actions", "1 = 1"); n != 0 {
		t.Errorf("%d rows left after force", n)
	}
	// Back to the lowest brood box, beyond its capacity of 11.
	if got := f.frames(f.c, f.h); !slices.Equal(got, []int{12, 6, 9}) {
		t.Errorf("frames after force: %v", got)
	}

	// A quick check or a split of the daughter counts as a record too.
	for record, want := range map[string][]string{"quick check": {"quickChecks"}, "split of the daughter": {"actions", "offspring"}} {
		s = f.split(f.c, f.h, f.body(nil))
		if record == "quick check" {
			mustStatus(t, f.call(f.c, "POST", "/api/quick-checks", map[string]any{"apiaryId": f.a, "hiveId": s.NewHiveID, "tags": []string{"calm"}}),
				http.StatusCreated)
		} else {
			db := f.hive(f.c, s.NewHiveID).Boxes[0].ID
			f.split(f.c, s.NewHiveID, map[string]any{"date": "2026-10-26T10:00:00.000Z", "newHiveName": "Enkel",
				"queenDisposition": "NEW_IS_QUEENLESS", "framesMoved": []any{map[string]any{"boxId": db, "count": 1}}})
		}
		if r := undo(f.c, f.h, s.SplitID, ""); r.code != 409 {
			t.Fatalf("%s: %+v", record, r)
		} else if c := conflictOf(t, r.body); !slices.Equal(c.Reasons, want) {
			t.Errorf("%s: reasons %v, want %v", record, c.Reasons, want)
		}
		mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID+"?force=true", nil), http.StatusOK)
	}
}

// TestUndoSplitDaughterChanged: a daughter changed itself, or touched in
// a batch, needs force; an untouched PENDING entry of a batch does not,
// a batch lists every hive of the apiary.
func TestUndoSplitDaughterChanged(t *testing.T) {
	f := newSplitFixture(t)
	cb := f.signIn(bernd)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	undo := func(split string) httpResult {
		w := f.call(cb, "DELETE", "/api/hives/"+f.h+"/splits/"+split, nil)
		return httpResult{w.Code, w.Body.String()}
	}
	for _, tc := range []struct {
		name    string
		change  func(daughter string)
		want    int
		reasons []string
	}{
		{"untouched", func(string) {}, http.StatusOK, nil},
		{"renamed", func(d string) {
			mustStatus(t, f.call(cb, "PATCH", "/api/hives/"+d, map[string]any{"name": "Ableger umbenannt"}), http.StatusOK)
		}, http.StatusConflict, []string{"daughterChanged"}},
		// Only the date of the split corrected: the server cannot tell
		// that from other changes of the daughter, so it counts.
		{"date corrected", func(d string) {
			a := f.actions(cb, "?hiveId="+d)[0]
			mustStatus(t, f.call(cb, "PUT", "/api/actions/"+a.ID, map[string]any{"date": "2026-10-23T09:00:00.000Z"}), http.StatusOK)
		}, http.StatusConflict, []string{"daughterChanged"}},
		{"pending in a batch", func(d string) {
			b := f.newBatch(cb, f.a, d)
			mustStatus(t, f.call(cb, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
		}, http.StatusOK, nil},
		{"skipped in a batch", func(d string) {
			b := f.newBatch(cb, f.a, d)
			mustStatus(t, f.call(cb, "POST", "/api/batch-inspections/"+b.ID+"/start", nil), http.StatusCreated)
			mustStatus(t, f.call(cb, "POST", "/api/batch-inspections/"+b.ID+"/skip", nil), http.StatusCreated)
		}, http.StatusConflict, []string{"batches"}},
		{"left out of a batch", func(d string) {
			b := f.newBatch(cb, f.a, f.h, d)
			mustStatus(t, f.call(cb, "DELETE", "/api/batch-inspections/"+b.ID+"/hives/"+d, nil), http.StatusOK)
		}, http.StatusConflict, []string{"batches"}},
	} {
		// From the lowest brood box only, where an undo puts the frames
		// back, so the mother never runs out.
		s := f.split(cb, f.h, f.body(map[string]any{"framesMoved": []any{map[string]any{"boxId": f.brood8, "count": 1}}}))
		f.now = f.now.Add(time.Minute)
		if n := f.count("hives", "id = ? AND updated_at = created_at", s.NewHiveID); n != 1 {
			t.Errorf("%s: a new daughter counts as changed", tc.name)
		}
		tc.change(s.NewHiveID)
		got := undo(s.SplitID)
		if got.code != tc.want {
			t.Errorf("%s: undo without force %d, want %d", tc.name, got.code, tc.want)
		}
		if tc.want == http.StatusConflict {
			c := conflictOf(t, got.body)
			if !slices.Equal(c.Reasons, tc.reasons) {
				t.Errorf("%s: reasons %v, want %v", tc.name, c.Reasons, tc.reasons)
			}
			changed := slices.Contains(tc.reasons, "daughterChanged")
			if changed && (c.DaughterChangedAt == nil || *c.DaughterChangedAt != store.FormatTime(f.now)) {
				t.Errorf("%s: daughterChangedAt %v, want %s", tc.name, c.DaughterChangedAt, store.FormatTime(f.now))
			}
			if !changed && c.DaughterChangedAt != nil {
				t.Errorf("%s: daughterChangedAt %s without the reason", tc.name, *c.DaughterChangedAt)
			}
		}
		if tc.want == http.StatusConflict {
			mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID+"?force=true", nil), http.StatusOK)
		}
	}
}

// splitConflict is the body of a 409 of an undo.
type splitConflict struct {
	StatusCode        int      `json:"statusCode"`
	Reasons           []string `json:"reasons"`
	DaughterChangedAt *string  `json:"daughterChangedAt"`
}

func conflictOf(t *testing.T, body string) splitConflict {
	t.Helper()
	var c splitConflict
	if err := json.Unmarshal([]byte(body), &c); err != nil || c.StatusCode != http.StatusConflict {
		t.Fatalf("409 body %q: %v", body, err)
	}
	return c
}

type httpResult struct {
	code int
	body string
}

// TestSplitActions: PUT on a SPLIT changes date and notes only; a new
// date goes to the other half and the installation date of the daughter.
// DELETE takes both halves, the hives stay.
func TestSplitActions(t *testing.T) {
	f := newSplitFixture(t)
	s := f.split(f.c, f.h, f.body(map[string]any{"notes": "erst"}))
	list := f.actions(f.c, "?hiveId="+f.h)
	src := list[0]
	f.now = f.now.Add(time.Minute)
	w := f.call(f.c, "PUT", "/api/actions/"+src.ID, map[string]any{"date": "2026-10-23T09:00:00.000Z", "notes": "später",
		"details": map[string]any{"type": "SPLIT", "framesMoved": 99, "queenDisposition": "MOVED_TO_NEW"}})
	mustStatus(t, w, http.StatusOK)
	var got actionJSON
	decodeBody(t, w, &got)
	if got.Date != "2026-10-23T09:00:00.000Z" || got.Notes == nil || *got.Notes != "später" || got.Details["framesMoved"] != 5.0 ||
		got.Details["queenDisposition"] != "STAYED_WITH_SOURCE" {
		t.Fatalf("after PUT: %+v", got)
	}
	other := f.actions(f.c, "?hiveId="+s.NewHiveID)
	if len(other) != 1 || other[0].Date != "2026-10-23T09:00:00.000Z" || other[0].Notes == nil || *other[0].Notes != "erst" {
		t.Fatalf("other half: %+v", other)
	}
	if d := f.hive(f.c, s.NewHiveID); *d.InstallationDate != "2026-10-23T09:00:00.000Z" {
		t.Errorf("installation date: %s", *d.InstallationDate)
	}
	// From the daughter's side too.
	mustStatus(t, f.call(f.c, "PUT", "/api/actions/"+other[0].ID, map[string]any{"date": "2026-10-22T09:00:00.000Z"}), http.StatusOK)
	if x := f.actions(f.c, "?hiveId="+f.h); x[0].Date != "2026-10-22T09:00:00.000Z" || *f.hive(f.c, s.NewHiveID).InstallationDate != "2026-10-22T09:00:00.000Z" {
		t.Errorf("after PUT at the daughter: %+v", x)
	}
	for _, body := range []map[string]any{{"type": "NOTE", "details": map[string]any{"type": "NOTE", "content": "x"}}, {"type": nil}} {
		mustStatus(t, f.call(f.c, "PUT", "/api/actions/"+src.ID, body), http.StatusBadRequest)
	}
	// DELETE takes both halves; hives, boxes and the lineage stay.
	mustStatus(t, f.call(f.c, "DELETE", "/api/actions/"+other[0].ID, nil), http.StatusOK)
	if n := f.count("actions", "type = 'SPLIT'") + f.count("split_actions", "1 = 1"); n != 0 {
		t.Errorf("%d SPLIT rows left", n)
	}
	if d := f.hive(f.c, s.NewHiveID); d.ParentHiveID == nil || len(d.Boxes) != 1 || d.Boxes[0].FrameCount != 5 {
		t.Errorf("daughter after DELETE: %+v", d)
	}
	if got := f.frames(f.c, f.h); !slices.Equal(got, []int{5, 8, 9}) {
		t.Errorf("mother after DELETE: %v", got)
	}
	// The split is gone: undo knows it no more.
	mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil), http.StatusNotFound)
	// Deleting the daughter for good leaves the mother without offspring.
	s = f.split(f.c, f.h, f.body(map[string]any{"framesMoved": []any{map[string]any{"boxId": f.brood8, "count": 1}}}))
	mustStatus(t, f.call(f.c, "DELETE", "/api/hives/"+s.NewHiveID+"/permanent", nil), http.StatusNoContent)
	x := f.actions(f.c, "?type=SPLIT")
	if m := f.hive(f.c, f.h); len(m.Offspring) != 1 || len(x) != 1 || x[0].Details["counterpartHiveId"] != nil {
		t.Errorf("after deleting a daughter: %+v, %+v", m.Offspring, x)
	}
}

// TestSplitVisibility: a viewer of apiary A only does not see a mother or
// daughter at apiary B, neither as parentHive nor as counterpartHiveId;
// changing a SPLIT needs write access at both apiaries.
func TestSplitVisibility(t *testing.T) {
	f := newSplitFixture(t)
	cb, cc := f.signIn(bernd), f.signIn(clara)
	var b idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/apiaries", map[string]any{"name": "Wiese"}), &b)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": clara.sub, "role": "VIEWER"}), http.StatusCreated)
	mustStatus(t, f.call(f.c, "POST", "/api/apiaries/"+f.a+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	// The daughter of H stands at B.
	s := f.split(f.c, f.h, f.body(map[string]any{"apiaryId": b.ID}))
	m := f.hive(cc, f.h)
	if len(m.Offspring) != 0 {
		t.Errorf("the viewer sees the daughter: %+v", m.Offspring)
	}
	for _, x := range f.actions(cc, "?hiveId="+f.h) {
		if _, ok := x.Details["counterpartHiveId"]; ok || x.Details["splitId"] != s.SplitID {
			t.Errorf("the viewer sees the counterpart: %+v", x)
		}
	}
	mustStatus(t, f.call(cc, "GET", "/api/hives/"+s.NewHiveID, nil), http.StatusNotFound)
	// A daughter at A of a mother at B.
	var hb idJSON
	decodeBody(t, f.call(f.c, "POST", "/api/hives", map[string]any{"name": "Wiesenvolk", "apiaryId": b.ID, "boxes": []any{box(0, 6, "BROOD", nil)}}), &hb)
	s2 := f.split(f.c, hb.ID, map[string]any{"date": "2026-10-24T10:00:00.000Z", "newHiveName": "Zurück", "apiaryId": f.a,
		"queenDisposition": "MOVED_TO_NEW", "framesMoved": []any{map[string]any{"boxId": f.hive(f.c, hb.ID).Boxes[0].ID, "count": 2}}})
	d := f.hive(cc, s2.NewHiveID)
	if d.ParentHiveID != nil || d.ParentHive != nil || d.Raw["parentHiveId"] != nil || !hasKey(d.Raw, "parentHive") {
		t.Errorf("the viewer sees the mother: %+v", d.Raw)
	}
	if x := f.actions(cc, "?hiveId="+s2.NewHiveID); len(x) != 1 || x[0].Details["counterpartHiveId"] != nil {
		t.Errorf("the viewer sees the mother in the action: %+v", x)
	}
	if d := f.hive(f.c, s2.NewHiveID); d.ParentHive == nil || d.ParentHive.ID != hb.ID {
		t.Errorf("the owner does not see the mother: %+v", d.Raw)
	}
	// Bernd edits at A only: the SPLIT of the daughter at A and its undo
	// need write access at B too.
	x := f.actions(cb, "?hiveId="+s2.NewHiveID)
	for _, call := range []struct{ method, path string }{
		{"PUT", "/api/actions/" + x[0].ID}, {"DELETE", "/api/actions/" + x[0].ID},
	} {
		var body any
		if call.method == "PUT" {
			body = map[string]any{"date": "2026-10-20T10:00:00.000Z"}
		}
		w := f.call(cb, call.method, call.path, body)
		mustStatus(t, w, http.StatusForbidden)
		if !strings.Contains(w.Body.String(), "A split needs write access to the apiaries of both hives") {
			t.Errorf("%s: %s", call.method, w.Body.String())
		}
	}
	mustStatus(t, f.call(cb, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil), http.StatusForbidden)
	// The viewer may not undo either.
	mustStatus(t, f.call(cc, "DELETE", "/api/hives/"+f.h+"/splits/"+s.SplitID, nil), http.StatusForbidden)
}

func hasKey(m map[string]any, k string) bool {
	_, ok := m[k]
	return ok
}
