package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestBatchCreateReplay: a create with an id of the client is answered
// 200 with the stored batch when repeated for the same apiary and set of
// hives; every other use of the id is 409, after the rights.
func TestBatchCreateReplay(t *testing.T) {
	s := newShared(t)
	var y idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": s.a.ID}), &y)
	const id = "3c1d5e7f-9a0b-4c2d-8e4f-6a7b8c9d0e1f"
	const secretName = "Geheimrunde"
	body := func(id, apiary string, hives ...string) map[string]any {
		return map[string]any{"id": id, "name": secretName, "apiaryId": apiary, "hiveIds": hives}
	}
	first := s.call(s.bernd, "POST", "/api/batch-inspections", body(id, s.a.ID, s.h.ID, y.ID))
	mustStatus(t, first, http.StatusCreated)
	var b batchT
	decodeBody(t, first, &b)
	if b.ID != id || b.Status != "DRAFT" || len(b.Hives) != 2 {
		t.Fatalf("created: %s", first.Body.String())
	}
	batches := s.count("batch_inspections", "1 = 1")

	// Name and order may change since; the repeat answers what is stored.
	path := "/api/batch-inspections/" + id
	mustStatus(t, s.call(s.anna, "PATCH", path, map[string]any{"name": "Umbenannt"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", path+"/reorder", map[string]any{"hiveOrders": []any{
		map[string]any{"hiveId": s.h.ID, "order": 7}}}), http.StatusOK)

	for _, tc := range []struct {
		name   string
		who    *http.Cookie
		body   map[string]any
		status int
		msg    string
	}{
		{"repeat", s.bernd, body(id, s.a.ID, s.h.ID, y.ID), http.StatusOK, ""},
		{"upper-case id", s.bernd, body(strings.ToUpper(id), s.a.ID, s.h.ID, y.ID), http.StatusOK, ""},
		{"other order", s.bernd, body(id, s.a.ID, y.ID, s.h.ID), http.StatusOK, ""},
		{"owner", s.anna, body(id, s.a.ID, s.h.ID, y.ID), http.StatusOK, ""},
		{"fewer hives", s.bernd, body(id, s.a.ID, s.h.ID), http.StatusConflict, "This id is taken already"},
		{"a hive twice", s.bernd, body(id, s.a.ID, s.h.ID, y.ID, y.ID), http.StatusBadRequest, "hiveIds must not repeat a hive"},
		{"other apiary", s.dieter, body(id, s.b.ID, s.hb.ID), http.StatusConflict, "This id is taken already"},
		{"viewer", s.clara, body(id, s.a.ID, s.h.ID, y.ID), http.StatusForbidden, "You have view-only access to this apiary"},
		{"no access", s.dieter, body(id, s.a.ID, s.h.ID, y.ID), http.StatusNotFound, "Not Found"},
		{"id no UUID", s.bernd, body("batch-1", s.a.ID, s.h.ID, y.ID), http.StatusBadRequest, "id must be a UUID"},
		{"id null", s.bernd, body("", s.a.ID, s.h.ID, y.ID), http.StatusBadRequest, "id must not be null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.body["id"] == "" {
				tc.body["id"] = nil
			}
			w := s.call(tc.who, "POST", "/api/batch-inspections", tc.body)
			if tc.status != http.StatusOK {
				mustFail(t, w, tc.status, tc.msg)
				if strings.Contains(w.Body.String(), "Umbenannt") {
					t.Errorf("the answer shows the batch: %s", w.Body.String())
				}
				return
			}
			mustStatus(t, w, http.StatusOK)
			var got batchT
			decodeBody(t, w, &got)
			if got.ID != id || got.Name != "Umbenannt" || got.Hives[0].HiveID != y.ID || got.Hives[1].Order != 7 {
				t.Errorf("repeat answers %s", w.Body.String())
			}
		})
	}
	if n := s.count("batch_inspections", "1 = 1"); n != batches {
		t.Fatalf("%d batches after the repeats, want %d", n, batches)
	}
	if n := s.count("batch_inspection_hives", "batch_inspection_id = ?", id); n != 2 {
		t.Fatalf("%d entries after the repeats", n)
	}

	// The rights come first for the other steps too.
	mustStatus(t, s.call(s.bernd, "POST", path+"/start", nil), http.StatusCreated)
	skip := map[string]any{"hiveId": y.ID, "actionId": "5e3f7a9b-1c2d-4e6f-8a0b-2c3d4e5f6a7b"}
	mustStatus(t, s.call(s.bernd, "POST", path+"/skip", skip), http.StatusCreated)
	mustStatus(t, s.call(s.bernd, "DELETE", path+"/hives/"+s.h.ID, nil), http.StatusOK)
	for _, c := range []struct {
		who    *http.Cookie
		status int
	}{{s.clara, http.StatusForbidden}, {s.dieter, http.StatusNotFound}} {
		mustStatus(t, s.call(c.who, "POST", path+"/start", nil), c.status)
		mustStatus(t, s.call(c.who, "POST", path+"/skip", skip), c.status)
		mustStatus(t, s.call(c.who, "DELETE", path+"/hives/"+s.h.ID, nil), c.status)
	}
}

// TestBatchStepReplay: start, skip with an action id and leaving out a
// hive answer a repeat with 200 and change nothing.
func TestBatchStepReplay(t *testing.T) {
	f := newBatchFixture(t)
	b := f.newBatch(f.c, f.apiary, f.a, f.b)
	path := "/api/batch-inspections/" + b.ID
	const a1, a2, b1 = "0a1b2c3d-4e5f-4a6b-8c7d-8e9f0a1b2c3d", "1b2c3d4e-5f6a-4b7c-9d8e-9f0a1b2c3d4e", "2c3d4e5f-6a7b-4c8d-ae9f-0a1b2c3d4e5f"

	// start: 201, then 200 with startedAt as it was.
	w := f.call(f.c, "POST", path+"/start", nil)
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &b)
	started := *b.StartedAt
	f.now = f.now.Add(5 * time.Minute)
	w = f.call(f.c, "POST", path+"/start", nil)
	mustStatus(t, w, http.StatusOK)
	var again batchT
	decodeBody(t, w, &again)
	if again.Status != "IN_PROGRESS" || again.StartedAt == nil || *again.StartedAt != started {
		t.Fatalf("second start: %s", w.Body.String())
	}

	// skip: 201, then 200 with the same current hive; it moves once.
	skip := func(hive, action string) map[string]any { return map[string]any{"hiveId": hive, "actionId": action} }
	first := f.call(f.c, "POST", path+"/skip", skip(f.a, a1))
	mustStatus(t, first, http.StatusCreated)
	for _, body := range []map[string]any{skip(f.a, a1), skip(f.a, strings.ToUpper(a1))} {
		w = f.call(f.c, "POST", path+"/skip", body)
		mustStatus(t, w, http.StatusOK)
		if w.Body.String() != first.Body.String() {
			t.Fatalf("repeated skip answers %s, want %s", w.Body.String(), first.Body.String())
		}
	}
	var cur currentT
	decodeBody(t, first, &cur)
	if cur.BatchInspectionHive.HiveID != f.b {
		t.Fatalf("current after skipping A: %+v", cur)
	}
	b = f.batch(f.c, b.ID)
	if b.Hives[1].HiveID != f.a || b.Hives[1].Order != 2 || b.Hives[1].SkippedCount != 1 {
		t.Fatalf("queue after the repeats: %+v", b.Hives)
	}

	// Not the current hive, a known action id at another hive, a bad body.
	for _, tc := range []struct {
		name   string
		body   any
		status int
		msg    string
	}{
		{"not current", skip(f.a, a2), http.StatusBadRequest, "Skipped hive is not the current hive in batch"},
		{"action of another hive", skip(f.b, a1), http.StatusConflict, "This id is taken already"},
		{"empty object", map[string]any{}, http.StatusBadRequest, "hiveId is required"},
		{"no action", map[string]any{"hiveId": f.b}, http.StatusBadRequest, "actionId is required"},
		{"action no UUID", skip(f.b, "skip-1"), http.StatusBadRequest, "actionId must be a UUID"},
		{"hive null", map[string]any{"hiveId": nil, "actionId": b1}, http.StatusBadRequest, "hiveId must not be null"},
		{"unknown field", map[string]any{"hiveId": f.b, "actionId": b1, "x": 1}, http.StatusBadRequest, `invalid JSON: json: unknown field "x"`},
		{"two values", `{"hiveId":"` + f.b + `","actionId":"` + b1 + `"} {}`, http.StatusBadRequest, "body must hold a single JSON value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustFail(t, f.call(f.c, "POST", path+"/skip", tc.body), tc.status, tc.msg)
		})
	}
	if after := f.batch(f.c, b.ID); after.Hives[0].HiveID != f.b || after.Hives[0].SkippedCount != 0 || after.Hives[1].SkippedCount != 1 {
		t.Fatalf("queue after the refused skips: %+v", after.Hives)
	}
	// The action id of this batch is taken in another one, too.
	other := f.newBatch(f.c, f.apiary, f.h)
	mustStatus(t, f.call(f.c, "POST", "/api/batch-inspections/"+other.ID+"/start", nil), http.StatusCreated)
	mustFail(t, f.call(f.c, "POST", "/api/batch-inspections/"+other.ID+"/skip", skip(f.h, a1)), http.StatusConflict, "This id is taken already")

	// skip A, inspect B, then the repeat of the skip of A: A stays next.
	mustStatus(t, f.call(f.c, "POST", path+"/inspect", map[string]any{"hiveId": f.b, "date": "2026-10-26T12:10:00.000Z"}),
		http.StatusCreated)
	w = f.call(f.c, "POST", path+"/skip", skip(f.a, a1))
	mustStatus(t, w, http.StatusOK)
	decodeBody(t, w, &cur)
	if cur.BatchInspectionHive.HiveID != f.a || cur.BatchInspectionHive.SkippedCount != 1 || cur.BatchInspectionHive.Order != 2 {
		t.Fatalf("repeat after the inspection of B: %s", w.Body.String())
	}

	// Leaving out the last open hive twice: 200 and 200, COMPLETED, the
	// repeat keeps updatedAt.
	w = f.call(f.c, "DELETE", path+"/hives/"+f.a, nil)
	mustStatus(t, w, http.StatusOK)
	var done struct {
		batchT
		UpdatedAt string `json:"updatedAt"`
	}
	decodeBody(t, w, &done)
	if done.Status != "COMPLETED" {
		t.Fatalf("after leaving out A: %s", w.Body.String())
	}
	f.now = f.now.Add(5 * time.Minute)
	w = f.call(f.c, "DELETE", path+"/hives/"+f.a, nil)
	mustStatus(t, w, http.StatusOK)
	var twice struct {
		batchT
		UpdatedAt string `json:"updatedAt"`
	}
	decodeBody(t, w, &twice)
	if twice.Status != "COMPLETED" || twice.UpdatedAt != done.UpdatedAt || *twice.CompletedAt != *done.CompletedAt {
		t.Fatalf("repeat of leaving out A: %s", w.Body.String())
	}
	mustFail(t, f.call(f.c, "DELETE", path+"/hives/"+f.h, nil), http.StatusNotFound, "Hive not in this batch")
	mustFail(t, f.call(f.c, "DELETE", path+"/hives/"+f.b, nil), http.StatusBadRequest, "Cannot cancel hives in completed batch")

	// After the end a repeated skip answers 200 with null; start stays 400.
	w = f.call(f.c, "POST", path+"/skip", skip(f.a, a1))
	mustStatus(t, w, http.StatusOK)
	if w.Body.String() != "null\n" {
		t.Fatalf("repeated skip after the end: %s", w.Body.String())
	}
	mustFail(t, f.call(f.c, "POST", path+"/start", nil), http.StatusBadRequest, "Can only start batch inspection from DRAFT status")
	mustFail(t, f.call(f.c, "POST", path+"/skip", skip(f.a, b1)), http.StatusBadRequest, "Batch inspection is not in progress")
}
