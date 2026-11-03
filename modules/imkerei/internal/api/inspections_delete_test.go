package api_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestDeleteInspectionOffline: a delete from the offline queue
// (2g-ii-c-ii-b-iii) with ifUpdatedAt and commandId keeps an inspection
// changed since (409), and its repeat is 200 with the answer of the first
// one, for an editor of the apiary only. Broken queries are 400.
func TestDeleteInspectionOffline(t *testing.T) {
	const (
		command = "4c5d6e7f-8a9b-4c0d-8e1f-2a3b4c5d6e7f"
		other   = "4c5d6e7f-8a9b-4c0d-8e1f-2a3b4c5d6e70"
	)
	query := func(base, cmd string) string {
		q := url.Values{}
		if base != "" {
			q.Set("ifUpdatedAt", base)
		}
		if cmd != "" {
			q.Set("commandId", cmd)
		}
		return q.Encode()
	}
	for _, tc := range []struct {
		name   string
		before func(s *shared, base string) // runs before the delete
		who    func(s *shared) *http.Cookie
		query  func(base string) string
		want   int
		body   string // part of the answer
		gone   bool   // the inspection is gone afterwards
	}{
		{"matching base", nil, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, command) }, http.StatusOK, "has been successfully removed", true},
		{"command in upper case", nil, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, strings.ToUpper(command)) }, http.StatusOK, "has been successfully removed", true},
		{"changed since", func(s *shared, _ string) {
			mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"notes": "anders"}), http.StatusOK)
		}, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, command) }, http.StatusConflict, "inspection has changed", false},
		{"repeat", func(s *shared, b string) {
			mustStatus(t, s.call(s.bernd, "DELETE", "/api/inspections/"+s.i.ID+"?"+query(b, command), nil), http.StatusOK)
		}, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, command) }, http.StatusOK, "has been successfully removed", true},
		{"repeat with another command", func(s *shared, b string) {
			mustStatus(t, s.call(s.bernd, "DELETE", "/api/inspections/"+s.i.ID+"?"+query(b, command), nil), http.StatusOK)
		}, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, other) }, http.StatusNotFound, "", true},
		{"deleted elsewhere", func(s *shared, _ string) {
			mustStatus(t, s.call(s.anna, "DELETE", "/api/inspections/"+s.i.ID, nil), http.StatusOK)
		}, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, command) }, http.StatusNotFound, "", true},
		{"repeat after the share became read-only", func(s *shared, b string) {
			mustStatus(t, s.call(s.bernd, "DELETE", "/api/inspections/"+s.i.ID+"?"+query(b, command), nil), http.StatusOK)
			mustStatus(t, s.call(s.anna, "PATCH", "/api/apiaries/"+s.a.ID+"/members/"+s.berndM.ID, map[string]any{"role": "VIEWER"}), http.StatusOK)
		}, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, command) }, http.StatusNotFound, "", true},
		{"viewer before the precondition", nil, func(s *shared) *http.Cookie { return s.clara },
			func(string) string { return query("2026-01-01T00:00:00.000Z", command) }, http.StatusForbidden, "", false},
		{"stranger before the precondition", nil, func(s *shared) *http.Cookie { return s.dieter },
			func(string) string { return query("2026-01-01T00:00:00.000Z", command) }, http.StatusNotFound, "", false},
		{"broken ifUpdatedAt", nil, func(s *shared) *http.Cookie { return s.bernd },
			func(string) string { return query("gestern", command) }, http.StatusBadRequest, "ifUpdatedAt must be an ISO 8601 date-time", false},
		{"empty ifUpdatedAt", nil, func(s *shared) *http.Cookie { return s.bernd },
			func(string) string { return "ifUpdatedAt=&commandId=" + command }, http.StatusBadRequest, "ifUpdatedAt", false},
		{"broken commandId", nil, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return query(b, "cmd-1") }, http.StatusBadRequest, "commandId must be a UUID", false},
		{"empty commandId", nil, func(s *shared) *http.Cookie { return s.bernd },
			func(b string) string { return "commandId=&ifUpdatedAt=" + url.QueryEscape(b) }, http.StatusBadRequest, "commandId must be a UUID", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newShared(t)
			base := s.inspectionState(s.anna, s.i.ID).UpdatedAt
			s.now = s.now.Add(time.Minute)
			if tc.before != nil {
				tc.before(s, base)
			}
			w := s.call(tc.who(s), "DELETE", "/api/inspections/"+s.i.ID+"?"+tc.query(base), nil)
			mustStatus(t, w, tc.want)
			if !strings.Contains(w.Body.String(), tc.body) {
				t.Errorf("answer %q, want %q", w.Body.String(), tc.body)
			}
			if tc.want == http.StatusOK && w.Body.String() != "Inspection #"+s.i.ID+" has been successfully removed" {
				t.Errorf("answer %q", w.Body.String())
			}
			gone := s.count("inspections", "id = ?", s.i.ID) == 0
			if gone != tc.gone {
				t.Errorf("gone = %v, want %v", gone, tc.gone)
			}
		})
	}
}

// TestDeleteInspectionTombstones: the tombstone of a delete with a
// command goes with the apiary; a delete without one writes none.
func TestDeleteInspectionTombstones(t *testing.T) {
	s := newShared(t)
	const command = "4c5d6e7f-8a9b-4c0d-8e1f-2a3b4c5d6e7f"
	var second idJSON
	w := s.call(s.anna, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-21T10:00:00.000Z"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &second)
	mustStatus(t, s.call(s.anna, "DELETE", "/api/inspections/"+second.ID, nil), http.StatusOK)
	if n := s.count("inspection_deletions", "1 = 1"); n != 0 {
		t.Fatalf("%d tombstones without a command", n)
	}
	mustStatus(t, s.call(s.anna, "DELETE", "/api/inspections/"+s.i.ID+"?commandId="+command, nil), http.StatusOK)
	if n := s.count("inspection_deletions", "inspection_id = ? AND command_id = ? AND apiary_id = ?", s.i.ID, command, s.a.ID); n != 1 {
		t.Fatalf("%d tombstones with the command", n)
	}
	mustStatus(t, s.call(s.anna, "DELETE", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	if n := s.count("inspection_deletions", "1 = 1"); n != 0 {
		t.Errorf("%d tombstones after deleting the apiary", n)
	}
}
