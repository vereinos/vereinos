package api_test

import (
	"maps"
	"net/http"
	"testing"
)

// withClient is body with clientId.
func withClient(body map[string]any, client string) map[string]any {
	out := maps.Clone(body)
	out["clientId"] = client
	return out
}

// TestActionClientID: POST /api/actions with a clientId is 201, a repeat
// 200 with the same action and one consumption, other content 409
// client_id_reused; an invalid clientId 400. Without one nothing changes.
func TestActionClientID(t *testing.T) {
	m := newMedicine(t)
	mustStatus(t, m.call(m.anna, "POST", "/api/inventory/items/"+m.item+"/movements", m.purchase), http.StatusCreated)
	const client = "0b6c3f2e-9d41-4a7e-8f15-2c9e7a1d5b60"
	body := treatmentBody(m.hive, "2026-10-01T10:00:00.000Z", map[string]any{"product": "Oxalsäure", "productId": m.product,
		"quantity": 10, "unit": "ml", "lotNumber": "L1"})
	w := m.call(m.bernd, "POST", "/api/actions", withClient(body, client))
	mustStatus(t, w, http.StatusCreated)
	var first idJSON
	decodeBody(t, w, &first)
	w = m.call(m.bernd, "POST", "/api/actions", withClient(body, client))
	mustStatus(t, w, http.StatusOK)
	var again idJSON
	decodeBody(t, w, &again)
	if again.ID != first.ID {
		t.Errorf("repeat gave %s, want %s", again.ID, first.ID)
	}
	consumed := 0
	for _, mv := range m.movements(m.anna, m.item) {
		if mv.Type == "CONSUMPTION" {
			consumed++
			if *mv.LotNumber != "L1" || *mv.ActionID != first.ID {
				t.Errorf("consumption %+v", mv)
			}
		}
	}
	if consumed != 1 {
		t.Errorf("%d consumptions", consumed)
	}
	other := maps.Clone(body)
	other["notes"] = "anders"
	w = m.call(m.bernd, "POST", "/api/actions", withClient(other, client))
	mustStatus(t, w, http.StatusConflict)
	if got := message(t, w); got != "client_id_reused" {
		t.Errorf("message %q", got)
	}
	mustStatus(t, m.call(m.bernd, "POST", "/api/actions", withClient(body, "kein-uuid")), http.StatusBadRequest)
	// Without clientId: a new action each time.
	mustStatus(t, m.call(m.bernd, "POST", "/api/actions", body), http.StatusCreated)
	mustStatus(t, m.call(m.bernd, "POST", "/api/actions", body), http.StatusCreated)

	// An unknown product is the same refusal with and without clientId.
	unknown := treatmentBody(m.hive, "2026-10-01T10:00:00.000Z", map[string]any{"product": "x", "productId": "4c9f1a2b-3d4e-4f50-8a61-7b8c9d0e1f20",
		"unit": "ml"})
	for _, b := range []map[string]any{unknown, withClient(unknown, "0b6c3f2e-9d41-4a7e-8f15-2c9e7a1d5b61")} {
		w := m.call(m.bernd, "POST", "/api/actions", b)
		mustStatus(t, w, http.StatusBadRequest)
		if got := message(t, w); got != "Unknown treatment product" {
			t.Errorf("unknown product: %q", got)
		}
	}
}

// TestActionClientIDRights: the rights come before the client id. Someone
// without access gets 404 for a clientId taken or not, a viewer 403; a
// guest with EDITOR writes.
func TestActionClientIDRights(t *testing.T) {
	e := newEnv(t)
	ca, cb, cc, ct := e.signIn(anna), e.signIn(bernd), e.signIn(clara), e.signIn(tom)
	var a, h idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID}), &h)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": bernd.sub, "role": "VIEWER"}), http.StatusCreated)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": tom.sub, "role": "EDITOR"}), http.StatusCreated)
	const taken = "0b6c3f2e-9d41-4a7e-8f15-2c9e7a1d5b70"
	note := action("NOTE", map[string]any{"content": "ruhig"}, map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z"})
	mustStatus(t, e.call(ca, "POST", "/api/actions", withClient(note, taken)), http.StatusCreated)
	for _, tc := range []struct {
		name   string
		c      *http.Cookie
		client string
		status int
	}{
		{"stranger, taken", cc, taken, http.StatusNotFound},
		{"stranger, free", cc, "0b6c3f2e-9d41-4a7e-8f15-2c9e7a1d5b71", http.StatusNotFound},
		{"viewer, taken", cb, taken, http.StatusForbidden},
		{"viewer, free", cb, "0b6c3f2e-9d41-4a7e-8f15-2c9e7a1d5b72", http.StatusForbidden},
		// The client id is unique per author: the guest's is his own.
		{"guest editor", ct, taken, http.StatusCreated},
		{"guest editor again", ct, taken, http.StatusOK},
	} {
		if w := e.call(tc.c, "POST", "/api/actions", withClient(note, tc.client)); w.Code != tc.status {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
}

// TestHarvestClientID: POST /api/harvests with a clientId is 201, a repeat
// 200 with the same draft, other content 409; an invalid one 400, a
// clientId on PUT 400. Rights come first.
func TestHarvestClientID(t *testing.T) {
	e := newEnv(t)
	ca, cc, ct := e.signIn(anna), e.signIn(clara), e.signIn(tom)
	var a, h idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID}), &h)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": tom.sub, "role": "EDITOR"}), http.StatusCreated)
	const client = "0b6c3f2e-9d41-4a7e-8f15-2c9e7a1d5b80"
	body := withClient(harvestBody(a.ID, map[string]int{h.ID: 4}), client)
	mustStatus(t, e.call(cc, "POST", "/api/harvests", body), http.StatusNotFound)
	w := e.call(ct, "POST", "/api/harvests", body)
	mustStatus(t, w, http.StatusCreated)
	var first idJSON
	decodeBody(t, w, &first)
	w = e.call(ct, "POST", "/api/harvests", body)
	mustStatus(t, w, http.StatusOK)
	var again idJSON
	decodeBody(t, w, &again)
	if again.ID != first.ID {
		t.Errorf("repeat gave %s, want %s", again.ID, first.ID)
	}
	if got := e.harvest(ca, first.ID); len(got.HarvestHives) != 1 {
		t.Errorf("hives of the draft: %+v", got.HarvestHives)
	}
	w = e.call(ct, "POST", "/api/harvests", withClient(harvestBody(a.ID, map[string]int{h.ID: 5}), client))
	mustStatus(t, w, http.StatusConflict)
	if got := message(t, w); got != "client_id_reused" {
		t.Errorf("message %q", got)
	}
	mustStatus(t, e.call(ct, "POST", "/api/harvests", withClient(harvestBody(a.ID, map[string]int{h.ID: 4}), "x")), http.StatusBadRequest)
	mustStatus(t, e.call(ct, "PUT", "/api/harvests/"+first.ID, map[string]any{"clientId": client}), http.StatusBadRequest)
	var list []idJSON
	decodeBody(t, e.call(ca, "GET", "/api/harvests", nil), &list)
	if len(list) != 1 {
		t.Errorf("%d harvests", len(list))
	}
	// Without clientId a new draft each time.
	mustStatus(t, e.call(ca, "POST", "/api/harvests", harvestBody(a.ID, map[string]int{h.ID: 4})), http.StatusCreated)
}
