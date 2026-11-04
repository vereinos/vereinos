package api_test

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/api"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// ownerNames reads ownerName from GET /api/apiaries (the one apiary) and
// GET /api/apiaries/{id} as c; neither body may hold the keeper's subject.
func (s *shared) ownerNames(t *testing.T, c *http.Cookie) (list, one *string) {
	t.Helper()
	w := s.call(c, "GET", "/api/apiaries", nil)
	mustStatus(t, w, http.StatusOK)
	var l struct {
		Apiaries []struct {
			ID        string  `json:"id"`
			OwnerName *string `json:"ownerName"`
		} `json:"apiaries"`
	}
	decodeBody(t, w, &l)
	if len(l.Apiaries) != 1 || l.Apiaries[0].ID != s.a.ID {
		t.Fatalf("list: %+v", l)
	}
	w2 := s.call(c, "GET", "/api/apiaries/"+s.a.ID, nil)
	mustStatus(t, w2, http.StatusOK)
	var a struct {
		OwnerName *string `json:"ownerName"`
	}
	decodeBody(t, w2, &a)
	for _, body := range []string{w.Body.String(), w2.Body.String()} {
		if strings.Contains(body, anna.sub) {
			t.Errorf("subject of the keeper in %s", body)
		}
	}
	return l.Apiaries[0].OwnerName, a.OwnerName
}

// TestOwnerName: helpers read the display name of the keeper from the
// directory, the keeper reads null; a keeper the directory does not know
// has no name, and the answer is still 200.
func TestOwnerName(t *testing.T) {
	s := newShared(t)
	for _, tc := range []struct {
		name string
		c    *http.Cookie
		want *string
	}{
		{"keeper", s.anna, nil},
		{"editor", s.bernd, &anna.name},
		{"viewer", s.clara, &anna.name},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list, one := s.ownerNames(t, tc.c)
			for _, got := range []*string{list, one} {
				if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
					t.Errorf("ownerName %v, want %v", got, tc.want)
				}
			}
		})
	}
	s.setDirectory(bernd, clara, dieter, erika)
	s.now = s.now.Add(directory.RefreshEvery)
	for _, c := range []*http.Cookie{s.bernd, s.clara} {
		if list, one := s.ownerNames(t, c); list != nil || one != nil {
			t.Errorf("name of a keeper out of the directory: %v %v", list, one)
		}
	}
	// Changing and creating are the keeper's: null.
	w := s.call(s.anna, "PATCH", "/api/apiaries/"+s.a.ID, map[string]any{"name": "Neu"})
	mustStatus(t, w, http.StatusOK)
	created := s.call(s.anna, "POST", "/api/apiaries", map[string]any{"name": "Zweiter"})
	mustStatus(t, created, http.StatusCreated)
	for _, body := range []string{w.Body.String(), created.Body.String()} {
		if !strings.Contains(body, `"ownerName":null`) {
			t.Errorf("body %s", body)
		}
	}
}

// TestApiariesWithoutSharesNoDirectory: a keeper whose list holds only own
// apiaries (shared with others or not) causes no fetch of the directory; a
// helper does.
func TestApiariesWithoutSharesNoDirectory(t *testing.T) {
	e := newEnv(t)
	a, b := e.signIn(anna), e.signIn(bernd)
	id := e.create(a, "/api/apiaries", map[string]any{"name": "Garten"})
	e.create(a, "/api/apiaries", map[string]any{"name": "Wiese"})
	mustStatus(t, e.call(a, "POST", "/api/apiaries/"+id+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	calls := func() int {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.dirCalls
	}
	// Every Current would fetch again from here on.
	e.now = e.now.Add(directory.RefreshEvery)
	before := calls()
	var list struct {
		Apiaries []struct {
			ID string `json:"id"`
		} `json:"apiaries"`
	}
	decodeBody(t, e.call(a, "GET", "/api/apiaries", nil), &list)
	if len(list.Apiaries) != 2 || calls() != before {
		t.Fatalf("keeper: %+v, %d fetches", list, calls()-before)
	}
	decodeBody(t, e.call(b, "GET", "/api/apiaries", nil), &list)
	if len(list.Apiaries) != 1 || list.Apiaries[0].ID != id || calls() != before+1 {
		t.Fatalf("helper: %+v, %d fetches", list, calls()-before)
	}
}

// TestKeeperLotsAPI: GET /api/apiaries/{id}/treatment-lots gives the keeper
// and an editor the open lots of the keeper's item for the product, in the
// order of the lots of the item, and nothing else; a viewer gets 403, a
// stranger 404, a missing productId 400. The stock itself stays the
// keeper's.
func TestKeeperLotsAPI(t *testing.T) {
	m := newMedicine(t)
	c, d := m.signIn(clara), m.signIn(dieter)
	mustStatus(t, m.call(m.anna, "POST", "/api/apiaries/"+m.apiary+"/members", map[string]any{"userId": clara.sub, "role": "VIEWER"}),
		http.StatusCreated)
	moves := "/api/inventory/items/" + m.item + "/movements"
	for _, b := range []map[string]any{
		{"type": "PURCHASE", "quantity": 100, "date": "2026-09-01T10:00:00.000Z", "supplier": "Geheimlieferant", "lotNumber": "SPÄT",
			"expiryDate": "2028-01-31T00:00:00.000Z", "totalPrice": 12.5},
		{"type": "PURCHASE", "quantity": 50, "date": "2026-09-02T10:00:00.000Z", "supplier": "Geheimlieferant", "lotNumber": "FRÜH",
			"expiryDate": "2027-01-31T00:00:00.000Z"},
		{"type": "PURCHASE", "quantity": 10, "date": "2026-09-03T10:00:00.000Z", "supplier": "Geheimlieferant", "lotNumber": "REST"},
	} {
		mustStatus(t, m.call(m.anna, "POST", moves, b), http.StatusCreated)
	}
	// Bernd's own item for a built-in product Anna has none of.
	builtin := store.BuiltinTreatmentProducts[0].ID
	own := m.create(m.bernd, "/api/inventory/items", map[string]any{"name": "Eigenes", "category": "TREATMENT", "unit": "g",
		"treatmentProductId": builtin})
	mustStatus(t, m.call(m.bernd, "POST", "/api/inventory/items/"+own+"/movements", map[string]any{"type": "PURCHASE", "quantity": 3,
		"date": "2026-09-01T10:00:00.000Z", "supplier": "Hof", "lotNumber": "HELFER"}), http.StatusCreated)
	var keeperLots []map[string]any
	decodeBody(t, m.call(m.anna, "GET", "/api/inventory/items/"+m.item+"/lots", nil), &keeperLots)

	path := func(product string) string {
		return "/api/apiaries/" + m.apiary + "/treatment-lots?productId=" + url.QueryEscape(product)
	}
	for _, tc := range []struct {
		name   string
		c      *http.Cookie
		path   string
		status int
		unit   any
		lots   []map[string]any
	}{
		{"keeper", m.anna, path(m.product), http.StatusOK, "ml", keeperLots},
		{"editor", m.bernd, path(m.product), http.StatusOK, "ml", keeperLots},
		{"viewer", c, path(m.product), http.StatusForbidden, nil, nil},
		{"stranger", d, path(m.product), http.StatusNotFound, nil, nil},
		{"unknown apiary", m.anna, "/api/apiaries/nope/treatment-lots?productId=" + m.product, http.StatusNotFound, nil, nil},
		{"no productId", m.bernd, "/api/apiaries/" + m.apiary + "/treatment-lots", http.StatusBadRequest, nil, nil},
		{"empty productId", m.bernd, path(""), http.StatusBadRequest, nil, nil},
		{"productId too long", m.bernd, path(strings.Repeat("x", 257)), http.StatusBadRequest, nil, nil},
		{"product without an item of the keeper", m.bernd, path(builtin), http.StatusOK, nil, []map[string]any{}},
		{"unknown product", m.bernd, path("nope"), http.StatusOK, nil, []map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := m.call(tc.c, "GET", tc.path, nil)
			mustStatus(t, w, tc.status)
			if tc.status != http.StatusOK {
				return
			}
			var out map[string]any
			decodeBody(t, w, &out)
			if keys := slices.Sorted(maps.Keys(out)); !slices.Equal(keys, []string{"lots", "unit"}) {
				t.Fatalf("fields %v", keys)
			}
			if out["unit"] != tc.unit {
				t.Errorf("unit %v, want %v", out["unit"], tc.unit)
			}
			lots, _ := out["lots"].([]any)
			if out["lots"] == nil || len(lots) != len(tc.lots) {
				t.Fatalf("lots %v, want %v", out["lots"], tc.lots)
			}
			for i, l := range lots {
				lot := l.(map[string]any)
				if keys := slices.Sorted(maps.Keys(lot)); !slices.Equal(keys, []string{"expiryDate", "lotNumber", "quantity"}) {
					t.Errorf("fields of a lot %v", keys)
				}
				if !maps.Equal(lot, tc.lots[i]) {
					t.Errorf("lot %d: %v, want %v", i, lot, tc.lots[i])
				}
			}
			for _, secret := range []string{"Geheimlieferant", "12.5", "HELFER", m.item, anna.sub} {
				if strings.Contains(w.Body.String(), secret) {
					t.Errorf("%q in %s", secret, w.Body.String())
				}
			}
		})
	}
	if names := []string{keeperLots[0]["lotNumber"].(string), keeperLots[1]["lotNumber"].(string), keeperLots[2]["lotNumber"].(string)}; !slices.Equal(names, []string{"FRÜH", "SPÄT", "REST"}) {
		t.Errorf("order of the keeper's lots: %v", names)
	}
	// The stock of the keeper stays out of the helper's reach.
	for _, p := range []string{"/api/inventory/items/" + m.item + "/lots", "/api/inventory/items/" + m.item + "/movements"} {
		mustStatus(t, m.call(m.bernd, "GET", p, nil), http.StatusNotFound)
	}
	// An archived item: nothing.
	mustStatus(t, m.call(m.anna, "PATCH", "/api/inventory/items/"+m.item, map[string]any{"archived": true}), http.StatusOK)
	w := m.call(m.bernd, "GET", path(m.product), nil)
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"unit":null,"lots":[]}` {
		t.Errorf("archived item: %s", got)
	}
	// The read right alone is not enough.
	readOnly := m.signIn(user{bernd.sub, bernd.name, []string{api.RightRead}})
	mustStatus(t, m.call(readOnly, "GET", path(m.product), nil), http.StatusForbidden)
}
