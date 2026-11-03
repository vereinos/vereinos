package api_test

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
	"time"
)

// row reads one column of the inspection id.
func (e *env) inspectionColumn(id, column string) string {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.dbPath)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var v sql.NullString
	if err := db.QueryRow(`SELECT `+column+` FROM inspections WHERE id = ?`, id).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v.String
}

// TestInspectionIfOpen: a plan sent again after a time without network
// (2g-ii-d) changes an inspection only while it is planned; a repeat on
// one cancelled already is 200 without a write, any other change 409.
func TestInspectionIfOpen(t *testing.T) {
	const (
		planned = "2026-10-20T10:00:00.000Z"
		later   = "2030-10-23T00:00:00.000Z"
	)
	reschedule := map[string]any{"date": later, "isAllDay": true, "status": "SCHEDULED", "ifOpen": true}
	cancel := map[string]any{"status": "CANCELLED", "ifOpen": true}
	for _, tc := range []struct {
		name    string
		status  string // stored before the patch
		body    map[string]any
		want    int
		written bool
		after   string // status afterwards
	}{
		{"reschedule scheduled", "SCHEDULED", reschedule, http.StatusOK, true, "SCHEDULED"},
		{"reschedule overdue", "OVERDUE", reschedule, http.StatusOK, true, "SCHEDULED"},
		{"cancel scheduled", "SCHEDULED", cancel, http.StatusOK, true, "CANCELLED"},
		{"cancel overdue", "OVERDUE", cancel, http.StatusOK, true, "CANCELLED"},
		{"reschedule completed", "COMPLETED", reschedule, http.StatusConflict, false, "COMPLETED"},
		{"cancel completed", "COMPLETED", cancel, http.StatusConflict, false, "COMPLETED"},
		{"cancel cancelled", "CANCELLED", cancel, http.StatusOK, false, "CANCELLED"},
		{"reschedule cancelled", "CANCELLED", reschedule, http.StatusConflict, false, "CANCELLED"},
		{"move date of cancelled", "CANCELLED", map[string]any{"date": later, "ifOpen": true}, http.StatusConflict, false, "CANCELLED"},
		{"notes on cancelled", "CANCELLED", map[string]any{"notes": "überschrieben", "ifOpen": true}, http.StatusConflict, false, "CANCELLED"},
		{"ifOpen false on completed", "COMPLETED", map[string]any{"status": "CANCELLED", "ifOpen": false}, http.StatusOK, true, "CANCELLED"},
		{"without ifOpen on completed", "COMPLETED", map[string]any{"status": "CANCELLED"}, http.StatusOK, true, "CANCELLED"},
		{"without ifOpen on cancelled", "CANCELLED", map[string]any{"date": later, "status": "SCHEDULED"}, http.StatusOK, true, "SCHEDULED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c := e.signIn(anna)
			var a, h, in idJSON
			decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
			decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
			w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": planned, "notes": "bleibt"})
			mustStatus(t, w, http.StatusCreated)
			decodeBody(t, w, &in)
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"status": tc.status}), http.StatusOK)
			e.now = e.now.Add(time.Minute)
			before, date := e.inspectionColumn(in.ID, "updated_at"), e.inspectionColumn(in.ID, "date")

			w = e.call(c, "PATCH", "/api/inspections/"+in.ID, tc.body)
			mustStatus(t, w, tc.want)
			if tc.want == http.StatusConflict && !strings.Contains(w.Body.String(), "inspection is no longer planned") {
				t.Errorf("body %s", w.Body.String())
			}
			if got := e.inspectionColumn(in.ID, "updated_at") != before; got != tc.written {
				t.Errorf("written %v, want %v", got, tc.written)
			}
			if !tc.written && e.inspectionColumn(in.ID, "date") != date {
				t.Error("the date changed")
			}
			if got := e.inspectionColumn(in.ID, "status"); got != tc.after {
				t.Errorf("status %s, want %s", got, tc.after)
			}
			if e.inspectionColumn(in.ID, "notes") != "bleibt" {
				t.Error("the notes changed")
			}
		})
	}
}

// TestInspectionIfOpenAccess: access comes before ifOpen, so no one
// without it learns the status; ifOpen belongs to PATCH only.
func TestInspectionIfOpenAccess(t *testing.T) {
	s := newShared(t)
	var ib idJSON
	w := s.call(s.dieter, "POST", "/api/inspections", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-20T10:00:00.000Z"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &ib)
	mustStatus(t, s.call(s.dieter, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"status": "COMPLETED"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"status": "CANCELLED", "ifOpen": true}),
		http.StatusNotFound)
	mustStatus(t, s.call(s.dieter, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"status": "CANCELLED", "ifOpen": true}),
		http.StatusConflict)
	// Clara views A only: 403, not 409.
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"status": "COMPLETED"}), http.StatusOK)
	mustStatus(t, s.call(s.clara, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"status": "CANCELLED", "ifOpen": true}),
		http.StatusForbidden)

	for _, tc := range []struct {
		name, method, path string
		body               map[string]any
	}{
		{"ifOpen in POST", "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-20T10:00:00.000Z", "ifOpen": true}},
		{"ifOpen null", "PATCH", "/api/inspections/" + s.i.ID, map[string]any{"status": "CANCELLED", "ifOpen": nil}},
		{"ifOpen text", "PATCH", "/api/inspections/" + s.i.ID, map[string]any{"status": "CANCELLED", "ifOpen": "ja"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, s.call(s.anna, tc.method, tc.path, tc.body), http.StatusBadRequest)
		})
	}
}
