package api_test

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// feedTypeJSON is what the tests read of a feed type.
type feedTypeJSON struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Form         string   `json:"form"`
	Density      *float64 `json:"density"`
	SugarContent float64  `json:"sugarContent"`
	Archived     bool     `json:"archived"`
}

const feedTypes = "/api/users/feed-types"

// feedTypeBody is a feed type to create.
func feedTypeBody(label string, more map[string]any) map[string]any {
	body := map[string]any{"label": label, "form": "INVERT_SYRUP", "density": 1.3, "sugarContent": 70}
	for k, v := range more {
		body[k] = v
	}
	return body
}

// feedingBody is a FEEDING action at hive with details.
func feedingBody(hive string, details map[string]any) map[string]any {
	return action("FEEDING", details, map[string]any{"hiveId": hive, "date": "2026-10-20T17:00:00.000Z"})
}

// num returns the number d[k], NaN without one.
func num(d map[string]any, k string) float64 {
	v, ok := d[k].(float64)
	if !ok {
		return math.NaN()
	}
	return v
}

func near(got, want float64) bool { return math.Abs(got-want) < 1e-6 }

// by reports whether the author name got is want.
func by(got *string, want string) bool { return got != nil && *got == want }

// feedTypeList reads the feed types c sees with query.
func (e *env) feedTypeList(c *http.Cookie, query string) []feedTypeJSON {
	e.t.Helper()
	w := e.call(c, "GET", feedTypes+query, nil)
	mustStatus(e.t, w, http.StatusOK)
	var list []feedTypeJSON
	decodeBody(e.t, w, &list)
	return list
}

func TestGoldenFeedTypes(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten am Bach"})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a})
	w := e.call(c, "POST", feedTypes, feedTypeBody(" Mein Sirup ", nil))
	mustStatus(t, w, http.StatusCreated)
	golden(t, "feed-type-create", w)
	var ft idJSON
	decodeBody(t, w, &ft)
	e.now = e.now.Add(time.Minute)
	solid := e.create(c, feedTypes, map[string]any{"label": "Apifonda", "form": "FONDANT", "density": nil, "sugarContent": 88})
	mustStatus(t, e.call(c, "PUT", feedTypes+"/"+solid, map[string]any{"archived": true}), http.StatusOK)
	w = e.call(c, "GET", feedTypes, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "feed-types", w)
	w = e.call(c, "POST", "/api/actions", action("FEEDING", map[string]any{"feedType": "Sirup", "feedTypeId": ft.ID, "amount": 2, "unit": "l"},
		map[string]any{"hiveId": h, "date": "2026-10-20T17:00:00.000Z", "notes": "abends"}))
	mustStatus(t, w, http.StatusCreated)
	golden(t, "action-create-feeding-custom", w)
}

// TestFeedTypeRules: the fields of userFeedTypeSchema, a label once per
// person, those of others 404; deleting leaves the copy in feedings.
func TestFeedTypeRules(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	a := e.create(ca, "/api/apiaries", map[string]any{"name": "Garten"})
	h := e.create(ca, "/api/hives", map[string]any{"name": "Volk", "apiaryId": a})
	const secret = "Geheimsirup der Halterin"
	mine := e.create(ca, feedTypes, feedTypeBody(secret, nil))
	cases := []struct {
		name         string
		c            *http.Cookie
		method, path string
		body         any
		status       int
		msg          string
	}{
		{"same label", ca, "POST", feedTypes, feedTypeBody(secret, map[string]any{"form": "SYRUP"}), 409, "You already have a feed type with this label"},
		{"same label trimmed", ca, "POST", feedTypes, feedTypeBody("  "+secret+" ", nil), 409, "You already have a feed type with this label"},
		{"rename to a taken label", ca, "PUT", feedTypes + "/" + mine, map[string]any{"label": secret}, 200, ""},
		{"no label", ca, "POST", feedTypes, map[string]any{"form": "SYRUP", "sugarContent": 50}, 400, "label is required"},
		{"label null", ca, "POST", feedTypes, feedTypeBody("x", map[string]any{"label": nil}), 400, "label must not be null"},
		{"label empty", ca, "POST", feedTypes, feedTypeBody("  ", nil), 400, "label must have 1 to 80 characters"},
		{"label too long", ca, "POST", feedTypes, feedTypeBody(strings.Repeat("Geheimnis", 9), nil), 400, "label must have 1 to 80 characters"},
		{"no form", ca, "POST", feedTypes, map[string]any{"label": "Neu", "sugarContent": 50}, 400, "form is required"},
		{"form", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"form": "GEHEIMFORM"}), 400,
			"form must be one of SYRUP, INVERT_SYRUP, FONDANT, CANDY, DRY_SUGAR, HONEY, PROTEIN, OTHER"},
		{"density 0", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"density": 0}), 400, "density must be above 0 and at most 2"},
		{"density 2.1", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"density": 2.1}), 400, "density must be above 0 and at most 2"},
		{"density text", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"density": "Geheimdichte"}), 400, ""},
		{"no sugar", ca, "POST", feedTypes, map[string]any{"label": "Neu", "form": "SYRUP"}, 400, "sugarContent is required"},
		{"sugar null", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"sugarContent": nil}), 400, "sugarContent must not be null"},
		{"sugar 101", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"sugarContent": 101}), 400, "sugarContent must be from 0 to 100"},
		{"sugar negative", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"sugarContent": -1}), 400, "sugarContent must be from 0 to 100"},
		{"archived when creating", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"archived": true}), 400, "archived cannot be set when creating"},
		{"unknown field", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"userId": anna.sub}), 400, ""},
		{"id in body", ca, "POST", feedTypes, feedTypeBody("Neu", map[string]any{"id": store.NewUUID()}), 400, ""},
		{"archived null", ca, "PUT", feedTypes + "/" + mine, map[string]any{"archived": nil}, 400, "archived must not be null"},
		{"sugar 101 on change", ca, "PUT", feedTypes + "/" + mine, map[string]any{"sugarContent": 100.5}, 400, "sugarContent must be from 0 to 100"},
		{"change of someone else", cb, "PUT", feedTypes + "/" + mine, map[string]any{"label": "Neu"}, 404, "Not Found"},
		{"delete of someone else", cb, "DELETE", feedTypes + "/" + mine, nil, 404, "Not Found"},
		{"change unknown", ca, "PUT", feedTypes + "/" + store.NewUUID(), map[string]any{"label": "Neu"}, 404, "Not Found"},
		{"delete unknown", ca, "DELETE", feedTypes + "/" + store.NewUUID(), nil, 404, "Not Found"},
		{"delete a built-in id", ca, "DELETE", feedTypes + "/SYRUP_1_1", nil, 404, "Not Found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(tc.c, tc.method, tc.path, tc.body)
			mustStatus(t, w, tc.status)
			if tc.msg != "" && message(t, w) != tc.msg {
				t.Errorf("message %q", message(t, w))
			}
			if strings.Contains(w.Body.String(), "Geheim") && tc.status != 200 {
				t.Errorf("the error repeats a value: %s", w.Body.String())
			}
		})
	}
	// The same label is fine for another person.
	mustStatus(t, e.call(cb, "POST", feedTypes, feedTypeBody(secret, nil)), http.StatusCreated)
	// Nothing of the refused changes stuck; the own feed type changes.
	w := e.call(ca, "PUT", feedTypes+"/"+mine, map[string]any{"label": " Sirup ", "density": nil, "form": "SYRUP"})
	mustStatus(t, w, http.StatusOK)
	var ft feedTypeJSON
	decodeBody(t, w, &ft)
	if ft.ID != mine || ft.Label != "Sirup" || ft.Density != nil || ft.Form != "SYRUP" || ft.SugarContent != 70 || ft.Archived {
		t.Fatalf("after the change: %s", w.Body.String())
	}
	if n := e.count("user_feed_types", "owner_sub = ?", anna.sub); n != 1 {
		t.Errorf("%d feed types", n)
	}
	// A feeding with it keeps the copy when it goes.
	mustStatus(t, e.call(ca, "PUT", feedTypes+"/"+mine, map[string]any{"density": 1.3}), http.StatusOK)
	x := e.create(ca, "/api/actions", feedingBody(h, map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 2, "unit": "l"}))
	w = e.call(ca, "DELETE", feedTypes+"/"+mine, nil)
	mustStatus(t, w, http.StatusNoContent)
	if w.Body.Len() != 0 {
		t.Errorf("body of a 204: %s", w.Body.String())
	}
	mustStatus(t, e.call(ca, "DELETE", feedTypes+"/"+mine, nil), http.StatusNotFound)
	list := e.actions(ca, "?type=FEEDING")
	if len(list) != 1 || list[0].ID != x {
		t.Fatalf("feedings: %+v", list)
	}
	d := list[0].Details
	if _, has := d["feedTypeId"]; has || d["feedType"] != "Sirup" || !near(num(d, "density"), 1.3) || !near(num(d, "sugarContent"), 70) ||
		!near(num(d, "amountG"), 2600) || !near(num(d, "sugarG"), 1820) {
		t.Errorf("feeding after deleting its feed type: %v", d)
	}
}

// TestFeedingCustom: a feeding takes an own feed type by id or label and
// computes with its values; what the client sends goes first; the copy
// stays when the feed type changes. The same on its own, at inspections,
// in inspect and when changed.
func TestFeedingCustom(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	a := e.create(c, "/api/apiaries", map[string]any{"name": "Garten"})
	h := e.create(c, "/api/hives", map[string]any{"name": "Volk", "apiaryId": a})
	mine := e.create(c, feedTypes, feedTypeBody("Mein Sirup", nil))
	solid := e.create(c, feedTypes, map[string]any{"label": "Teig", "form": "FONDANT", "density": nil, "sugarContent": 88})
	mustStatus(t, e.call(c, "PUT", feedTypes+"/"+solid, map[string]any{"archived": true}), http.StatusOK)
	has := func(d map[string]any, k string) bool { _, ok := d[k]; return ok }
	for _, tc := range []struct {
		name    string
		details map[string]any
		check   func(d map[string]any) bool
	}{
		{"by id, 2 l", map[string]any{"feedType": "irgendwas", "feedTypeId": mine, "amount": 2, "unit": "l"}, func(d map[string]any) bool {
			return d["feedType"] == "Mein Sirup" && d["feedTypeId"] == mine && near(num(d, "amountG"), 2600) && near(num(d, "sugarG"), 1820) &&
				near(num(d, "density"), 1.3) && near(num(d, "sugarContent"), 70) && d["enteredUnit"] == "l"
		}},
		{"by label, any case and spaces", map[string]any{"feedType": " mein sirup ", "amount": 1, "unit": "kg"}, func(d map[string]any) bool {
			return d["feedType"] == "Mein Sirup" && d["feedTypeId"] == mine && near(num(d, "amountG"), 1000) && near(num(d, "sugarG"), 700)
		}},
		{"density of the client wins", map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 500, "unit": "ml", "density": 1.2},
			func(d map[string]any) bool {
				return near(num(d, "amountG"), 600) && near(num(d, "density"), 1.2) && near(num(d, "sugarG"), 420)
			}},
		{"sugar of the client wins", map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 1, "unit": "kg", "sugarContent": 50},
			func(d map[string]any) bool { return near(num(d, "sugarG"), 500) && near(num(d, "density"), 1.3) }},
		{"solid feed by volume", map[string]any{"feedType": "x", "feedTypeId": solid, "amount": 500, "unit": "ml"}, func(d map[string]any) bool {
			return d["feedType"] == "Teig" && !has(d, "amountG") && !has(d, "sugarG") && !has(d, "density") && near(num(d, "sugarContent"), 88)
		}},
		{"archived: not by label", map[string]any{"feedType": "Teig", "amount": 1, "unit": "kg"}, func(d map[string]any) bool {
			return !has(d, "feedTypeId") && !has(d, "sugarG") && near(num(d, "amountG"), 1000)
		}},
		{"built-in goes first", map[string]any{"feedType": "Syrup 1:1", "amount": 1, "unit": "kg"}, func(d map[string]any) bool {
			return d["feedTypeId"] == "SYRUP_1_1" && near(num(d, "sugarG"), 500)
		}},
		{"upper-case id", map[string]any{"feedType": "x", "feedTypeId": strings.ToUpper(mine), "amount": 1, "unit": "kg"}, func(d map[string]any) bool {
			return d["feedTypeId"] == mine
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, "POST", "/api/actions", feedingBody(h, tc.details))
			mustStatus(t, w, http.StatusCreated)
			var x actionJSON
			decodeBody(t, w, &x)
			if !tc.check(x.Details) {
				t.Errorf("details: %v", x.Details)
			}
			// The same at an inspection.
			w = e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h, "date": "2026-10-20T10:00:00.000Z",
				"actions": []any{action("FEEDING", tc.details, nil)}})
			mustStatus(t, w, http.StatusCreated)
			var in idJSON
			decodeBody(t, w, &in)
			if got := e.inspectionActions(c, in.ID); len(got) != 1 || !tc.check(got[0].Details) {
				t.Errorf("at an inspection: %+v", got)
			}
			// And when an action changes to it.
			w = e.call(c, "PUT", "/api/actions/"+x.ID, action("FEEDING", tc.details, nil))
			mustStatus(t, w, http.StatusOK)
			decodeBody(t, w, &x)
			if !tc.check(x.Details) {
				t.Errorf("changed: %v", x.Details)
			}
		})
	}
	// In inspect of a batch inspection.
	b := e.create(c, "/api/batch-inspections", map[string]any{"name": "Runde", "apiaryId": a, "hiveIds": []string{h}})
	mustStatus(t, e.call(c, "POST", "/api/batch-inspections/"+b+"/start", nil), http.StatusCreated)
	w := e.call(c, "POST", "/api/batch-inspections/"+b+"/inspect", map[string]any{"hiveId": h, "date": "2026-10-21T10:00:00.000Z",
		"actions": []any{action("FEEDING", map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 2, "unit": "l"}, nil)}})
	mustStatus(t, w, http.StatusCreated)
	var out struct {
		Inspection idJSON `json:"inspection"`
	}
	decodeBody(t, w, &out)
	if got := e.inspectionActions(c, out.Inspection.ID); len(got) != 1 || !near(num(got[0].Details, "sugarG"), 1820) {
		t.Errorf("in inspect: %+v", got)
	}
	// Archived by id still works.
	w = e.call(c, "POST", "/api/actions", feedingBody(h, map[string]any{"feedType": "x", "feedTypeId": solid, "amount": 1, "unit": "kg"}))
	mustStatus(t, w, http.StatusCreated)
	var x actionJSON
	decodeBody(t, w, &x)
	if !near(num(x.Details, "sugarG"), 880) || x.Details["feedType"] != "Teig" {
		t.Errorf("archived by id: %v", x.Details)
	}
	// The feed type changes: old feedings keep 70, new ones compute with 60.
	old := e.create(c, "/api/actions", feedingBody(h, map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 2, "unit": "l"}))
	mustStatus(t, e.call(c, "PUT", feedTypes+"/"+mine, map[string]any{"sugarContent": 60, "label": "Mein Sirup neu"}), http.StatusOK)
	w = e.call(c, "PUT", "/api/actions/"+old, map[string]any{"notes": "nachgetragen"})
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &x)
	if x.Details["feedType"] != "Mein Sirup" || !near(num(x.Details, "sugarContent"), 70) || !near(num(x.Details, "sugarG"), 1820) {
		t.Errorf("old feeding after the change of the feed type: %v", x.Details)
	}
	w = e.call(c, "POST", "/api/actions", feedingBody(h, map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 2, "unit": "l"}))
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &x)
	if x.Details["feedType"] != "Mein Sirup neu" || !near(num(x.Details, "sugarContent"), 60) || !near(num(x.Details, "sugarG"), 1560) {
		t.Errorf("new feeding after the change of the feed type: %v", x.Details)
	}
	// Unknown ids are 400 without the value.
	for _, id := range []string{store.NewUUID(), "SIRUP_GEHEIM"} {
		w := e.call(c, "POST", "/api/actions", feedingBody(h, map[string]any{"feedType": "x", "feedTypeId": id, "amount": 1, "unit": "kg"}))
		mustStatus(t, w, http.StatusBadRequest)
		if strings.Contains(w.Body.String(), id) {
			t.Errorf("the error repeats the id: %s", w.Body.String())
		}
	}
	// The export has the feed types and the copies.
	w = e.vosCall("GET", "/vos/export?subject="+anna.sub)
	mustStatus(t, w, http.StatusOK)
	var ex struct {
		FeedTypes []feedTypeJSON `json:"feedTypes"`
	}
	decodeBody(t, w, &ex)
	if len(ex.FeedTypes) != 2 || ex.FeedTypes[0].Label != "Mein Sirup neu" || ex.FeedTypes[1].Label != "Teig" || !ex.FeedTypes[1].Archived {
		t.Errorf("export: %+v", ex.FeedTypes)
	}
	if !strings.Contains(w.Body.String(), `"feedType": "Mein Sirup",`) && !strings.Contains(w.Body.String(), `"feedType":"Mein Sirup",`) {
		t.Errorf("export lacks the copied label: %s", w.Body.String())
	}
}

// TestFeedTypeSharing: a helper feeds with the keeper's feed types only
// and sees them with the apiary if he may write; a viewer sees none there;
// erase removes the own feed types and leaves the keeper's feedings.
func TestFeedTypeSharing(t *testing.T) {
	s := newShared(t)
	mine := s.create(s.anna, feedTypes, feedTypeBody("Sirup der Halterin", nil))
	his := s.create(s.bernd, feedTypes, feedTypeBody("Sirup des Helfers", nil))
	hers := s.create(s.clara, feedTypes, feedTypeBody("Sirup der Zuschauerin", nil))
	dieters := s.create(s.dieter, feedTypes, feedTypeBody("Sirup von Dieter", nil))
	for _, tc := range []struct {
		name   string
		c      *http.Cookie
		id     string
		status int
	}{
		{"unknown", s.anna, store.NewUUID(), 400},
		{"of a stranger", s.anna, dieters, 400},
		{"helper with his own", s.bernd, his, 400},
		{"helper with the keeper's", s.bernd, mine, 201},
		{"helper with a built-in one", s.bernd, "SYRUP_1_1", 201},
		{"keeper with her own", s.anna, mine, 201},
		{"viewer", s.clara, mine, 403},
		{"viewer with her own", s.clara, hers, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(tc.c, "POST", "/api/actions", feedingBody(s.h.ID, map[string]any{"feedType": "x", "feedTypeId": tc.id, "amount": 1, "unit": "kg"}))
			mustStatus(t, w, tc.status)
			if tc.status == 400 && message(t, w) != "Unknown feed type" {
				t.Errorf("message %q", message(t, w))
			}
		})
	}
	// At an inspection and when changed, the same.
	w := s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z", "actions": []any{
		action("FEEDING", map[string]any{"feedType": "x", "feedTypeId": his, "amount": 1, "unit": "kg"}, nil)}})
	mustFail(t, w, http.StatusBadRequest, "Unknown feed type")
	w = s.call(s.bernd, "PUT", "/api/actions/"+s.x.ID, action("FEEDING", map[string]any{"feedType": "x", "feedTypeId": his, "amount": 1, "unit": "kg"}, nil))
	mustFail(t, w, http.StatusBadRequest, "Unknown feed type")
	// The helper's label finds nothing at the keeper's hive: free text.
	w = s.call(s.bernd, "POST", "/api/actions", feedingBody(s.h.ID, map[string]any{"feedType": "Sirup des Helfers", "amount": 1, "unit": "kg"}))
	mustStatus(t, w, http.StatusCreated)
	var x actionJSON
	decodeBody(t, w, &x)
	if _, has := x.Details["feedTypeId"]; has {
		t.Errorf("the helper's feed type found by label: %v", x.Details)
	}

	labels := func(c *http.Cookie, query string) []string {
		t.Helper()
		var out []string
		for _, ft := range s.feedTypeList(c, query) {
			out = append(out, ft.Label)
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		c     *http.Cookie
		query string
		want  []string
	}{
		{"keeper", s.anna, "", []string{"Sirup der Halterin"}},
		{"keeper at her apiary", s.anna, "?apiaryId=" + s.a.ID, []string{"Sirup der Halterin"}},
		{"editor alone", s.bernd, "", []string{"Sirup des Helfers"}},
		{"editor at all apiaries", s.bernd, "?apiaryId=all", []string{"Sirup des Helfers"}},
		{"editor at the keeper's apiary", s.bernd, "?apiaryId=" + s.a.ID, []string{"Sirup der Halterin"}},
		{"viewer alone", s.clara, "", []string{"Sirup der Zuschauerin"}},
		{"viewer at the keeper's apiary", s.clara, "?apiaryId=" + s.a.ID, nil},
	} {
		if got := labels(tc.c, tc.query); strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	if w := s.call(s.clara, "GET", feedTypes+"?apiaryId="+s.a.ID, nil); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("viewer at the keeper's apiary: %s", w.Body.String())
	}
	r := httptest.NewRequest("GET", feedTypes, nil)
	r.AddCookie(s.bernd)
	r.Header.Set("X-Apiary-Id", s.a.ID)
	if w := s.do(r); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Sirup der Halterin") || strings.Contains(w.Body.String(), anna.sub) {
		t.Errorf("with the header: %d %s", w.Code, w.Body.String())
	}
	for _, q := range []string{"?apiaryId=" + s.b.ID, "?apiaryId=" + store.NewUUID(), "?apiaryId=Garten"} {
		mustStatus(t, s.call(s.bernd, "GET", feedTypes+q, nil), http.StatusNotFound)
	}

	// Erase of the helper: his feed type goes, the keeper's feedings stay.
	fed := s.create(s.bernd, "/api/actions", feedingBody(s.h.ID, map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 2, "unit": "l"}))
	before := len(s.actions(s.anna, "?type=FEEDING"))
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
	if s.count("user_feed_types", "owner_sub = ?", bernd.sub) != 0 || s.count("user_feed_types", "1 = 1") != 3 {
		t.Error("feed types after the erase of the helper")
	}
	list := s.actions(s.anna, "?type=FEEDING")
	if len(list) != before {
		t.Fatalf("%d feedings after the erase, want %d", len(list), before)
	}
	for _, a := range list {
		if a.ID == fed && (a.Details["feedTypeId"] != mine || !near(num(a.Details, "sugarG"), 1820)) {
			t.Errorf("the helper's feeding after his erase: %v", a.Details)
		}
	}
	// Erase of the keeper: her feed types and feedings go.
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	if s.count("user_feed_types", "owner_sub = ?", anna.sub) != 0 || s.count("feeding_actions", "1 = 1") != 0 {
		t.Error("data of the keeper after her erase")
	}
	if got := labels(s.dieter, ""); strings.Join(got, ",") != "Sirup von Dieter" {
		t.Errorf("Dieter's feed types after the erases: %v", got)
	}
}

// TestFeedingPatchSameList: a PATCH of an inspection with the unchanged
// actions keeps a feeding with an own feed type, its id and author, also
// after the feed type changed; sent density counts.
func TestFeedingPatchSameList(t *testing.T) {
	s := newShared(t)
	mine := s.create(s.anna, feedTypes, feedTypeBody("Sirup der Halterin", nil))
	list := []any{
		action("FEEDING", map[string]any{"feedType": "Sirup der Halterin", "feedTypeId": mine, "amount": 2, "unit": "l"}, nil),
		action("FEEDING", map[string]any{"feedType": "Sirup", "feedTypeId": "SYRUP_2_1", "amount": 0.5, "unit": "L"}, nil),
		frame(1),
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": list}), http.StatusOK)
	was := s.inspectionActions(s.anna, s.i.ID)
	if len(was) != 3 || !near(num(was[0].Details, "sugarG"), 1820) {
		t.Fatalf("actions: %+v", was)
	}
	same := func(label string) {
		t.Helper()
		now := s.inspectionActions(s.anna, s.i.ID)
		if len(now) != len(was) {
			t.Fatalf("%s: %d actions, want %d", label, len(now), len(was))
		}
		for i := range was {
			if now[i].ID != was[i].ID || !by(now[i].CreatedByUserName, anna.name) {
				t.Errorf("%s: action %d is %s by %v, was %s", label, i, now[i].ID, now[i].CreatedByUserName, was[i].ID)
			}
		}
		if !near(num(now[0].Details, "sugarG"), 1820) || now[0].Details["feedType"] != "Sirup der Halterin" {
			t.Errorf("%s: the copy changed: %v", label, now[0].Details)
		}
	}
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": list}), http.StatusOK)
	same("the same list")
	mustStatus(t, s.call(s.anna, "PUT", feedTypes+"/"+mine, map[string]any{"label": "Neuer Name", "sugarContent": 60}), http.StatusOK)
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": list}), http.StatusOK)
	same("after the change of the feed type")
	// Density sent by the client counts: a new action by Bernd.
	changed := []any{action("FEEDING", map[string]any{"feedType": "x", "feedTypeId": mine, "amount": 2, "unit": "l", "density": 1.2}, nil), list[1], list[2]}
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": changed}), http.StatusOK)
	now := s.inspectionActions(s.anna, s.i.ID)
	if len(now) != 3 {
		t.Fatalf("with density: %+v", now)
	}
	// The new action comes last; the two kept ones stay first.
	if now[0].ID != was[1].ID || now[1].ID != was[2].ID {
		t.Errorf("with density, the other actions changed: %+v", now)
	}
	if n := now[2]; n.ID == was[0].ID || !by(n.CreatedByUserName, bernd.name) || !near(num(n.Details, "amountG"), 2400) ||
		!near(num(n.Details, "sugarG"), 1440) || n.Details["feedType"] != "Neuer Name" {
		t.Errorf("with density: %+v", n)
	}
}
