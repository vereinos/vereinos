package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// quickCheckT is what the tests read of a quick check.
type quickCheckT struct {
	ID                string   `json:"id"`
	HiveID            *string  `json:"hiveId"`
	ApiaryID          string   `json:"apiaryId"`
	Date              string   `json:"date"`
	Note              *string  `json:"note"`
	Tags              []string `json:"tags"`
	CreatedByUserName *string  `json:"createdByUserName"`
}

func (e *env) quickChecks(c *http.Cookie, query string) []quickCheckT {
	e.t.Helper()
	w := e.call(c, "GET", "/api/quick-checks"+query, nil)
	mustStatus(e.t, w, http.StatusOK)
	var list []quickCheckT
	decodeBody(e.t, w, &list)
	return list
}

func TestGoldenQuickChecks(t *testing.T) {
	f := newBatchFixture(t)
	w := f.call(f.c, "POST", "/api/quick-checks", map[string]any{"apiaryId": f.apiary, "hiveId": f.a, "date": "2026-10-26T09:15:00+01:00",
		"note": "ruhig, braucht bald Honigraum", "tags": []string{"needs_super", "calm"}})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "quick-check-create", w)
	f.now = f.now.Add(time.Minute)
	mustStatus(t, f.call(f.c, "POST", "/api/quick-checks", map[string]any{"apiaryId": f.apiary, "note": "Stand gemäht"}), http.StatusCreated)
	w = f.call(f.c, "GET", "/api/quick-checks?apiaryId="+f.apiary, nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "quick-check-list", w)
}

func TestQuickChecks(t *testing.T) {
	f := newBatchFixture(t)
	create := func(body map[string]any) quickCheckT {
		t.Helper()
		body["apiaryId"] = f.apiary
		w := f.call(f.c, "POST", "/api/quick-checks", body)
		mustStatus(t, w, http.StatusCreated)
		var q quickCheckT
		decodeBody(t, w, &q)
		return q
	}
	a1 := create(map[string]any{"hiveId": f.a, "date": "2026-10-20T10:00:00.000Z", "tags": []string{"calm"}})
	a2 := create(map[string]any{"hiveId": f.a, "date": "2026-10-24T10:00:00.000Z", "note": "  ruhig  "})
	b1 := create(map[string]any{"hiveId": f.b, "date": "2026-10-22T10:00:00.000Z", "tags": []string{"low_stores", "varroa_present"}})
	stand := create(map[string]any{"tags": []string{"honey_bound"}})
	if stand.HiveID != nil || stand.Date != "2026-10-26T12:00:00.000Z" || a2.Note == nil || *a2.Note != "  ruhig  " ||
		len(b1.Tags) != 2 || b1.Tags[0] != "low_stores" || a1.Note != nil {
		t.Fatalf("created: %+v %+v %+v %+v", a1, a2, b1, stand)
	}
	ids := func(list []quickCheckT) string {
		var out []string
		for _, q := range list {
			out = append(out, q.ID)
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct {
		query string
		want  []quickCheckT
	}{
		{"", []quickCheckT{stand, a2, b1, a1}},
		{"?hiveId=" + f.a, []quickCheckT{a2, a1}},
		{"?startDate=2026-10-21T00:00:00.000Z&endDate=2026-10-24T10:00:00.000Z", []quickCheckT{a2, b1}},
		{"?apiaryId=all", []quickCheckT{stand, a2, b1, a1}},
	} {
		if got := ids(f.quickChecks(f.c, tc.query)); got != ids(tc.want) {
			t.Errorf("%s: %s, want %s", tc.query, got, ids(tc.want))
		}
	}
	mustStatus(t, f.call(f.c, "GET", "/api/quick-checks?hiveId=x", nil), http.StatusBadRequest)
	mustStatus(t, f.call(f.c, "GET", "/api/quick-checks?startDate=gestern", nil), http.StatusBadRequest)

	// No PATCH, no photos; DELETE answers 204 and then 404.
	mustStatus(t, f.call(f.c, "PATCH", "/api/quick-checks/"+a1.ID, map[string]any{"note": "x"}), http.StatusNotFound)
	mustStatus(t, f.call(f.c, "GET", "/api/quick-checks/"+a1.ID+"/photos/"+a2.ID+"/download-url", nil), http.StatusNotFound)
	mustStatus(t, f.call(f.c, "POST", "/api/quick-checks/"+a1.ID+"/photos", map[string]any{}), http.StatusNotFound)
	w := f.call(f.c, "DELETE", "/api/quick-checks/"+a1.ID, nil)
	mustStatus(t, w, http.StatusNoContent)
	if w.Body.Len() != 0 {
		t.Errorf("body of 204: %q", w.Body.String())
	}
	mustStatus(t, f.call(f.c, "GET", "/api/quick-checks/"+a1.ID, nil), http.StatusNotFound)
	mustStatus(t, f.call(f.c, "DELETE", "/api/quick-checks/"+a1.ID, nil), http.StatusNotFound)
	mustStatus(t, f.call(f.c, "GET", "/api/quick-checks/unknown", nil), http.StatusNotFound)
}

func TestQuickCheckValidation(t *testing.T) {
	f := newBatchFixture(t)
	const secret = "Geheimnotiz"
	for _, tc := range []struct {
		name string
		body map[string]any
		want string
	}{
		{"unknown tag", map[string]any{"tags": []string{"calm", "angry"}}, "tags may only hold calm, defensive, aggressive, nervous, varroa_present, " +
			"small_hive_beetle, wax_moths, ants_present, healthy, active, sluggish, thriving, honey_bound, overcrowded, needs_super, queen_issues, " +
			"requires_treatment, low_stores, prepare_for_winter"},
		{"repeated tag", map[string]any{"tags": []string{"calm", "needs_super", "calm"}}, "tags must not repeat a value"},
		{"note too long", map[string]any{"note": secret + strings.Repeat("x", 2001-len(secret))}, "note is too long"},
		{"neither tag nor note", map[string]any{}, "a quick check needs a tag or a note"},
		{"empty tags, blank note", map[string]any{"tags": []string{}, "note": "   "}, "a quick check needs a tag or a note"},
		{"tags null", map[string]any{"tags": nil, "note": secret}, "tags must not be null"},
		{"note null", map[string]any{"note": nil, "tags": []string{"calm"}}, "note must not be null"},
		{"unknown field", map[string]any{"note": secret, "photos": []string{}}, `invalid JSON: json: unknown field "photos"`},
		{"no apiary", map[string]any{"apiaryId": nil, "note": secret}, "apiaryId is required"},
		{"apiary no UUID", map[string]any{"apiaryId": secret, "note": "x"}, "apiaryId must be a UUID"},
		{"hive no UUID", map[string]any{"hiveId": secret, "note": "x"}, "hiveId must be a UUID"},
		{"date", map[string]any{"date": "26.10.2026", "note": secret}, "date must be an ISO 8601 date-time"},
		{"id no UUID", map[string]any{"id": secret, "note": "x"}, "id must be a UUID"},
		{"id null", map[string]any{"id": nil, "note": "x"}, "id must not be null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"apiaryId": f.apiary}
			for k, v := range tc.body {
				if k == "apiaryId" && v == nil {
					delete(body, k)
					continue
				}
				body[k] = v
			}
			w := f.call(f.c, "POST", "/api/quick-checks", body)
			mustFail(t, w, http.StatusBadRequest, tc.want)
			if strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), "angry") {
				t.Errorf("the answer names the value: %s", w.Body.String())
			}
		})
	}
	if n := f.count("quick_checks", "1 = 1"); n != 0 {
		t.Fatalf("%d quick checks stored", n)
	}
	// 2000 characters are fine, also in multi-byte letters.
	mustStatus(t, f.call(f.c, "POST", "/api/quick-checks", map[string]any{"apiaryId": f.apiary, "note": strings.Repeat("ä", 2000)}),
		http.StatusCreated)
}

// TestQuickCheckAuthor: the creator's name comes at run time, the link
// goes with the creator's erase or 30 days after it went missing, and the
// quick check stays with the keeper.
func TestQuickCheckAuthor(t *testing.T) {
	create := func(s *shared) string {
		t.Helper()
		w := s.call(s.bernd, "POST", "/api/quick-checks", map[string]any{"apiaryId": s.a.ID, "hiveId": s.h.ID, "note": "von Bernd"})
		mustStatus(t, w, http.StatusCreated)
		var q quickCheckT
		decodeBody(t, w, &q)
		if q.CreatedByUserName == nil || *q.CreatedByUserName != bernd.name {
			t.Fatalf("created: %+v", q)
		}
		return q.ID
	}
	name := func(s *shared, id string) *string {
		t.Helper()
		var q quickCheckT
		decodeBody(t, s.call(s.anna, "GET", "/api/quick-checks/"+id, nil), &q)
		return q.CreatedByUserName
	}
	t.Run("names and erase", func(t *testing.T) {
		s := newShared(t)
		id := create(s)
		if n := name(s, id); n == nil || *n != bernd.name {
			t.Fatalf("Anna sees %v", n)
		}
		if n := name(s, s.q.ID); n == nil || *n != anna.name {
			t.Fatalf("Anna's own: %v", n)
		}
		var ex struct {
			AuthoredQuickChecks []map[string]any `json:"authoredQuickChecks"`
		}
		w := s.vosCall("GET", "/vos/export?subject="+bernd.sub)
		decodeBody(t, w, &ex)
		if len(ex.AuthoredQuickChecks) != 1 || len(ex.AuthoredQuickChecks[0]) != 4 || ex.AuthoredQuickChecks[0]["id"] != id ||
			strings.Contains(w.Body.String(), "von Bernd") {
			t.Fatalf("export of the helper: %s", w.Body.String())
		}
		w = s.vosCall("GET", "/vos/export?subject="+anna.sub)
		if !strings.Contains(w.Body.String(), "von Bernd") || strings.Contains(w.Body.String(), bernd.sub) {
			t.Fatalf("export of the keeper: %s", w.Body.String())
		}
		mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
		if n := name(s, id); n != nil {
			t.Fatalf("name after the erase: %v", *n)
		}
		if s.count("quick_checks", "id = ? AND created_by_sub IS NULL AND note = 'von Bernd'", id) != 1 ||
			s.count("quick_checks", "id = ? AND created_by_sub = ?", s.q.ID, anna.sub) != 1 {
			t.Fatal("the link stayed, or the quick check went")
		}
	})
	t.Run("missing for 30 days", func(t *testing.T) {
		s := newShared(t)
		id := create(s)
		mustStatus(t, s.call(s.bernd, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNoContent)
		s.setDirectory(anna, clara, dieter, erika)
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("missing_authors", "sub = ?", bernd.sub) != 1 {
			t.Fatal("Bernd not noted as missing")
		}
		s.now = s.now.Add(store.MissingRetention - time.Minute)
		s.dir.Refresh(t.Context())
		if s.count("quick_checks", "created_by_sub = ?", bernd.sub) != 1 {
			t.Fatal("link gone before 30 days")
		}
		s.now = s.now.Add(directory.RefreshEvery)
		s.dir.Refresh(t.Context())
		if s.count("quick_checks", "id = ? AND created_by_sub IS NULL", id) != 1 || s.count("quick_checks", "id = ? AND created_by_sub = ?", s.q.ID, anna.sub) != 1 {
			t.Fatal("link after 30 days")
		}
		if s.count("missing_authors", "1 = 1") != 0 {
			t.Error("missing_authors not cleaned up")
		}
	})
}

// TestQuickCheckReplay: POST /api/quick-checks with the id of the client
// again is 200 with the stored quick check, one row, as long as the same
// person sends it for the same hive and apiary; else 409.
func TestQuickCheckReplay(t *testing.T) {
	s := newShared(t)
	var other idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID}), &other)
	const id = "3f2e1d0c-9b8a-4765-8432-10fedcba9876"
	body := func(hive string) map[string]any {
		b := map[string]any{"id": id, "apiaryId": s.a.ID, "date": "2026-10-25T10:00:00.000Z", "note": "Geheimnotiz", "tags": []string{"calm"}}
		if hive != "" {
			b["hiveId"] = hive
		}
		return b
	}
	first := s.call(s.bernd, "POST", "/api/quick-checks", body(s.h.ID))
	mustStatus(t, first, http.StatusCreated)
	var q quickCheckT
	decodeBody(t, first, &q)
	if q.ID != id {
		t.Fatalf("id %s, want %s", q.ID, id)
	}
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
		{"repeat with another note", s.bernd, func() map[string]any {
			b := body(s.h.ID)
			b["note"] = "anders"
			return b
		}(), http.StatusOK},
		{"another person", s.anna, body(s.h.ID), http.StatusConflict},
		{"another hive", s.bernd, body(other.ID), http.StatusConflict},
		{"no hive", s.bernd, body(""), http.StatusConflict},
		{"another apiary", s.dieter, func() map[string]any {
			b := body("")
			b["apiaryId"] = s.b.ID
			return b
		}(), http.StatusConflict},
		{"viewer", s.clara, body(s.h.ID), http.StatusForbidden},
		{"no access", s.dieter, body(s.h.ID), http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.call(tc.who, "POST", "/api/quick-checks", tc.body)
			mustStatus(t, w, tc.status)
			if tc.status == http.StatusOK && w.Body.String() != first.Body.String() {
				t.Errorf("answer %s, want %s", w.Body.String(), first.Body.String())
			}
			if tc.status != http.StatusOK && strings.Contains(w.Body.String(), "Geheimnotiz") {
				t.Errorf("the answer shows the quick check: %s", w.Body.String())
			}
		})
	}
	if n := s.count("quick_checks", "id = ?", id); n != 1 {
		t.Fatalf("%d quick checks with the id", n)
	}
	if n := s.count("quick_checks", "id = ? AND note = 'Geheimnotiz'", id); n != 1 {
		t.Fatal("a repeat changed the quick check")
	}
}
