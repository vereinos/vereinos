package api_test

import (
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

// stateJSON is what the tests of ifUpdatedAt read of an inspection.
type stateJSON struct {
	Status    string `json:"status"`
	Notes     string `json:"notes"`
	UpdatedAt string `json:"updatedAt"`
	Actions   []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"actions"`
}

func (e *env) inspectionState(c *http.Cookie, id string) stateJSON {
	e.t.Helper()
	w := e.call(c, "GET", "/api/inspections/"+id, nil)
	mustStatus(e.t, w, http.StatusOK)
	var s stateJSON
	decodeBody(e.t, w, &s)
	return s
}

// editedInspection creates a completed inspection with notes, an
// observation and two actions and returns its ID and updatedAt.
func editedInspection(t *testing.T, e *env, c *http.Cookie) (string, string) {
	t.Helper()
	var a, h, in idJSON
	decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
	w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "notes": "alt",
		"observations": map[string]any{"strength": 8, "queenSeen": true},
		"actions":      []any{frame(1), action("NOTE", map[string]any{"content": "Windel"}, nil)}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &in)
	e.now = e.now.Add(time.Minute)
	return in.ID, e.inspectionState(c, in.ID).UpdatedAt
}

// TestInspectionIfUpdatedAt: an edit made without network (2g-ii-c-ii-a)
// changes an inspection only if no one changed it since; a repeat of a
// change that went through is 200 without a write, any other change 409.
func TestInspectionIfUpdatedAt(t *testing.T) {
	edit := func(base string, more map[string]any) map[string]any {
		body := map[string]any{"notes": "neu", "observations": map[string]any{"strength": 8, "queenSeen": true},
			"actions": []any{frame(1), action("NOTE", map[string]any{"content": "Windel"}, nil)}, "ifUpdatedAt": base}
		maps.Copy(body, more)
		return body
	}
	for _, tc := range []struct {
		name    string
		before  func(e *env, c *http.Cookie, id, base string) // a change before the patch
		body    func(base string) map[string]any
		want    int
		written bool
		notes   string // notes afterwards
		frames  int    // FRAME actions afterwards
	}{
		{"matching base", nil, func(b string) map[string]any { return edit(b, nil) }, http.StatusOK, true, "neu", 1},
		{"matching base, new action", nil, func(b string) map[string]any {
			return edit(b, map[string]any{"actions": []any{frame(1), frame(2), action("NOTE", map[string]any{"content": "Windel"}, nil)}})
		}, http.StatusOK, true, "neu", 2},
		{"stale base", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"notes": "anders"}), http.StatusOK)
		}, func(b string) map[string]any {
			return edit(b, map[string]any{"actions": []any{frame(1), frame(2)}})
		}, http.StatusConflict, false, "anders", 1},
		{"stale base, only other observations", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"weatherConditions": "sonnig"}), http.StatusOK)
		}, func(b string) map[string]any {
			return map[string]any{"observations": map[string]any{"strength": 9}, "ifUpdatedAt": b}
		}, http.StatusConflict, false, "alt", 1},
		{"repeat after success", func(e *env, c *http.Cookie, id, base string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, edit(base, nil)), http.StatusOK)
		}, func(b string) map[string]any { return edit(b, nil) }, http.StatusOK, false, "neu", 1},
		{"stale base, nothing to change", nil, func(string) map[string]any {
			return map[string]any{"notes": "alt", "ifUpdatedAt": "2026-01-01T00:00:00.000Z"}
		}, http.StatusOK, false, "alt", 1},
		{"with ifOpen on a completed one", nil, func(b string) map[string]any {
			return map[string]any{"notes": "neu", "ifUpdatedAt": b, "ifOpen": false}
		}, http.StatusOK, true, "neu", 1},
		{"without ifUpdatedAt", func(e *env, c *http.Cookie, id, _ string) {
			mustStatus(t, e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"notes": "anders"}), http.StatusOK)
		}, func(string) map[string]any { return map[string]any{"notes": "neu"} }, http.StatusOK, true, "neu", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c := e.signIn(anna)
			id, base := editedInspection(t, e, c)
			if tc.before != nil {
				tc.before(e, c, id, base)
				e.now = e.now.Add(time.Minute)
			}
			before := e.inspectionState(c, id)

			w := e.call(c, "PATCH", "/api/inspections/"+id, tc.body(base))
			mustStatus(t, w, tc.want)
			after := e.inspectionState(c, id)
			if tc.want == http.StatusConflict && !strings.Contains(w.Body.String(), "inspection has changed") {
				t.Errorf("body %s", w.Body.String())
			}
			if tc.want == http.StatusOK && !strings.Contains(w.Body.String(), `"updatedAt":"`+after.UpdatedAt+`"`) {
				t.Errorf("answer %s, want updatedAt %s", w.Body.String(), after.UpdatedAt)
			}
			if got := after.UpdatedAt != before.UpdatedAt; got != tc.written {
				t.Errorf("written %v, want %v", got, tc.written)
			}
			if after.Notes != tc.notes {
				t.Errorf("notes %q, want %q", after.Notes, tc.notes)
			}
			frames := 0
			for _, a := range after.Actions {
				if a.Type == "FRAME" {
					frames++
				}
			}
			if frames != tc.frames || len(after.Actions) != tc.frames+1 {
				t.Errorf("actions %+v, want %d frames and a note", after.Actions, tc.frames)
			}
			if !tc.written && (before.Notes != after.Notes || len(before.Actions) != len(after.Actions)) {
				t.Error("the inspection changed")
			}
		})
	}
}

// TestInspectionIfUpdatedAtInput: access comes before ifUpdatedAt, so no
// one without it learns whether an inspection changed; the field must be
// a time and belongs to PATCH only.
func TestInspectionIfUpdatedAtInput(t *testing.T) {
	s := newShared(t)
	stale := "2026-01-01T00:00:00.000Z"
	var ib idJSON
	w := s.call(s.dieter, "POST", "/api/inspections", map[string]any{"hiveId": s.hb.ID, "date": "2026-10-20T10:00:00.000Z"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &ib)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"notes": "x", "ifUpdatedAt": stale}),
		http.StatusNotFound)
	mustStatus(t, s.call(s.dieter, "PATCH", "/api/inspections/"+ib.ID, map[string]any{"notes": "x", "ifUpdatedAt": stale}),
		http.StatusConflict)
	// Clara views A only: 403, not 409.
	mustStatus(t, s.call(s.clara, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"notes": "x", "ifUpdatedAt": stale}),
		http.StatusForbidden)

	for _, tc := range []struct {
		name, method, path string
		body               map[string]any
	}{
		{"ifUpdatedAt in POST", "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-20T10:00:00.000Z", "ifUpdatedAt": stale}},
		{"ifUpdatedAt null", "PATCH", "/api/inspections/" + s.i.ID, map[string]any{"notes": "x", "ifUpdatedAt": nil}},
		{"ifUpdatedAt no time", "PATCH", "/api/inspections/" + s.i.ID, map[string]any{"notes": "x", "ifUpdatedAt": "gestern"}},
		{"ifUpdatedAt a number", "PATCH", "/api/inspections/" + s.i.ID, map[string]any{"notes": "x", "ifUpdatedAt": 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, s.call(s.anna, tc.method, tc.path, tc.body), http.StatusBadRequest)
		})
	}
}

// TestInspectionTouchedByActions: a change of an action of an inspection
// through /api/actions is a change of the inspection; marking it overdue
// is not.
func TestInspectionTouchedByActions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(e *env, c *http.Cookie, actionID string)
	}{
		{"PUT", func(e *env, c *http.Cookie, x string) {
			mustStatus(t, e.call(c, "PUT", "/api/actions/"+x, map[string]any{"notes": "nachgetragen"}), http.StatusOK)
		}},
		{"DELETE", func(e *env, c *http.Cookie, x string) {
			mustStatus(t, e.call(c, "DELETE", "/api/actions/"+x, nil), http.StatusOK)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c := e.signIn(anna)
			id, base := editedInspection(t, e, c)
			tc.change(e, c, e.inspectionState(c, id).Actions[0].ID)
			if got := e.inspectionState(c, id).UpdatedAt; got == base {
				t.Fatalf("updatedAt stayed %s", got)
			}
			e.now = e.now.Add(time.Minute)
			w := e.call(c, "PATCH", "/api/inspections/"+id, map[string]any{"notes": "neu", "ifUpdatedAt": base})
			mustStatus(t, w, http.StatusConflict)
		})
	}

	t.Run("overdue", func(t *testing.T) {
		e := newEnv(t)
		c := e.signIn(anna)
		var a, h, in idJSON
		decodeBody(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
		decodeBody(t, e.call(c, "POST", "/api/hives", map[string]any{"name": "Volk", "apiaryId": a.ID}), &h)
		w := e.call(c, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z", "status": "SCHEDULED"})
		mustStatus(t, w, http.StatusCreated)
		decodeBody(t, w, &in)
		before := e.inspectionColumn(in.ID, "updated_at")
		e.now = e.now.Add(time.Minute)
		after := e.inspectionState(c, in.ID)
		if after.Status != "OVERDUE" || after.UpdatedAt != before {
			t.Errorf("after: %s at %s, before at %s", after.Status, after.UpdatedAt, before)
		}
		w = e.call(c, "PATCH", "/api/inspections/"+in.ID, map[string]any{"notes": "geplant", "ifUpdatedAt": before})
		mustStatus(t, w, http.StatusOK)
	})
}
