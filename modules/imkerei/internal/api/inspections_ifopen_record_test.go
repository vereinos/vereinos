package api_test

import (
	"maps"
	"net/http"
	"testing"
	"time"
)

// TestInspectionIfOpenRecord: a planned inspection recorded without
// network (plan.record, 2g-ii-c-ii-b-ii) goes with ifOpen and, if known,
// ifUpdatedAt. On one no longer planned only a patch with the same
// content counts as a repeat; one completed elsewhere on the same day
// with other content is a conflict, so nothing is swallowed.
func TestInspectionIfOpenRecord(t *testing.T) {
	const planned = "2026-10-20T10:00:00.000Z"
	record := func(more map[string]any) map[string]any {
		body := map[string]any{"date": planned, "status": "COMPLETED", "notes": "offline erfasst",
			"observations": map[string]any{"strength": 7}, "ifOpen": true}
		maps.Copy(body, more)
		return body
	}
	for _, tc := range []struct {
		name    string
		before  func(e *env, c *http.Cookie, id, base string) // a change before the patch
		body    func(base string) map[string]any
		want    int
		written bool
		status  string // afterwards
		notes   string // afterwards
	}{
		{"planned", nil, func(string) map[string]any { return record(nil) }, http.StatusOK, true, "COMPLETED", "offline erfasst"},
		{"planned, matching base", nil, func(b string) map[string]any { return record(map[string]any{"ifUpdatedAt": b}) },
			http.StatusOK, true, "COMPLETED", "offline erfasst"},
		{"completed elsewhere, same day, other content", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"status": "COMPLETED", "notes": "anderswo"}), http.StatusOK)
		}, func(string) map[string]any { return record(nil) }, http.StatusConflict, false, "COMPLETED", "anderswo"},
		{"own repeat", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, record(nil)), http.StatusOK)
		}, func(string) map[string]any { return record(nil) }, http.StatusOK, false, "COMPLETED", "offline erfasst"},
		{"own repeat with base", func(e *env, c *http.Cookie, id, base string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, record(map[string]any{"ifUpdatedAt": base})), http.StatusOK)
		}, func(b string) map[string]any { return record(map[string]any{"ifUpdatedAt": b}) }, http.StatusOK, false, "COMPLETED", "offline erfasst"},
		{"cancelled elsewhere", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"status": "CANCELLED"}), http.StatusOK)
		}, func(string) map[string]any { return record(nil) }, http.StatusConflict, false, "CANCELLED", "Plan"},
		{"cancel repeated", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"status": "CANCELLED", "ifOpen": true}), http.StatusOK)
		}, func(string) map[string]any { return map[string]any{"status": "CANCELLED", "ifOpen": true} },
			http.StatusOK, false, "CANCELLED", "Plan"},
		{"plan changed elsewhere, with base", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"notes": "geändert"}), http.StatusOK)
		}, func(b string) map[string]any { return record(map[string]any{"ifUpdatedAt": b}) }, http.StatusConflict, false, "OVERDUE", "geändert"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c := e.signIn(anna)
			var a, h, in idJSON
			decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
			decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
			w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": planned, "status": "SCHEDULED", "notes": "Plan"})
			mustStatus(t, w, http.StatusCreated)
			decodeBody(t, w, &in)
			e.now = e.now.Add(time.Minute)
			base := e.inspectionState(c, in.ID).UpdatedAt
			if tc.before != nil {
				tc.before(e, c, in.ID, base)
				e.now = e.now.Add(time.Minute)
			}
			was := e.inspectionColumn(in.ID, "updated_at")

			w = e.call(c, "PATCH", "/api/inspections/"+in.ID, tc.body(base))
			mustStatus(t, w, tc.want)
			if got := e.inspectionColumn(in.ID, "updated_at") != was; got != tc.written {
				t.Errorf("written %v, want %v", got, tc.written)
			}
			s := e.inspectionState(c, in.ID)
			if s.Status != tc.status || s.Notes != tc.notes {
				t.Errorf("status %s notes %q, want %s %q", s.Status, s.Notes, tc.status, tc.notes)
			}
		})
	}
}

// TestInspectionIfOpenRecordAccess: on a hive of someone else the
// recording is 404 before any 409, so no one learns the status.
func TestInspectionIfOpenRecordAccess(t *testing.T) {
	s := newShared(t)
	var ib idJSON
	w := s.call(s.dieter, "POST", "/api/inspections", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-20T10:00:00.000Z", "status": "SCHEDULED"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &ib)
	mustStatus(t, s.call(s.dieter, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"status": "COMPLETED", "notes": "Dieter"}), http.StatusOK)
	body := map[string]any{"date": "2026-10-20T10:00:00.000Z", "status": "COMPLETED", "notes": "Anna", "ifOpen": true}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+ib.ID, body), http.StatusNotFound)
	mustStatus(t, s.call(s.dieter, "PATCH", "/api/inspections/"+ib.ID, body), http.StatusConflict)
}
