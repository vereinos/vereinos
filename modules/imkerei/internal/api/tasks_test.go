package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

func (f failingStore) Tasks(context.Context, store.Actor, string) ([]store.Task, error) {
	return nil, f.touched()
}
func (f failingStore) UpdateTask(context.Context, store.Actor, string, store.TaskChange) (store.Task, error) {
	return store.Task{}, f.touched()
}
func (f failingStore) CreateHarvestTask(context.Context, store.Actor, string, string, string, string) (store.Task, bool, error) {
	return store.Task{}, false, f.touched()
}
func (f failingStore) TaskSettings(context.Context, string) (bool, error) { return false, f.touched() }
func (f failingStore) SetTaskSettings(context.Context, string, bool) error {
	return f.touched()
}

type taskOutJSON struct {
	ID       string  `json:"id"`
	HiveID   string  `json:"hiveId"`
	HiveName string  `json:"hiveName"`
	ApiaryID string  `json:"apiaryId"`
	Kind     string  `json:"kind"`
	Source   string  `json:"source"`
	SourceID *string `json:"sourceId"`
	DueDate  string  `json:"dueDate"`
	Status   string  `json:"status"`
	Overdue  bool    `json:"overdue"`
	Role     string  `json:"role"`
}

func (s *shared) tasks(c *http.Cookie, apiary string, status int) []taskOutJSON {
	s.t.Helper()
	w := s.call(c, "GET", "/api/tasks?apiaryId="+apiary+"&status=open", nil)
	mustStatus(s.t, w, status)
	var out []taskOutJSON
	if status == http.StatusOK {
		decodeBody(s.t, w, &out)
	}
	return out
}

// TestTasksAPI: an inspection with two flags gives two tasks the owner
// and her helpers see; strangers get 404; viewers, a guest among them,
// read but may not change them.
func TestTasksAPI(t *testing.T) {
	s := newShared(t)
	s.share(s.a.ID, tom, "VIEWER")
	w := s.call(s.anna, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-24T10:00:00.000Z",
		"observations": map[string]any{"reminderObservations": []string{"needs_super", "low_stores"}}})
	mustStatus(t, w, http.StatusCreated)
	ctom := s.signIn(tom)
	for name, c := range map[string]*http.Cookie{"anna": s.anna, "bernd": s.bernd, "clara": s.clara, "tom": ctom} {
		list := s.tasks(c, "all", http.StatusOK)
		if len(list) != 2 || list[0].HiveName != "Volk 1" || list[0].DueDate != "2026-10-24" || !list[0].Overdue {
			t.Errorf("%s: %+v", name, list)
		}
		s.tasks(c, s.a.ID, http.StatusOK)
	}
	if list := s.tasks(s.dieter, "all", http.StatusOK); len(list) != 0 {
		t.Errorf("dieter sees %+v", list)
	}
	s.tasks(s.dieter, s.a.ID, http.StatusNotFound)
	s.tasks(s.anna, s.a.ID+"&status=done", http.StatusBadRequest)

	list := s.tasks(s.anna, s.a.ID, http.StatusOK)
	id := list[0].ID
	path := "/api/tasks/" + id
	for _, c := range []*http.Cookie{s.clara, ctom} {
		mustStatus(t, s.call(c, "PATCH", path, map[string]any{"status": "DONE"}), http.StatusForbidden)
	}
	mustStatus(t, s.call(s.dieter, "PATCH", path, map[string]any{"status": "DONE"}), http.StatusNotFound)

	for _, tc := range []struct {
		name string
		body map[string]any
		code int
		want string // status or due day after the change
	}{
		{"done", map[string]any{"status": "DONE"}, 200, "DONE"},
		{"open", map[string]any{"status": "OPEN"}, 200, "OPEN"},
		{"dismissed", map[string]any{"status": "DISMISSED"}, 200, "DISMISSED"},
		{"open again", map[string]any{"status": "OPEN"}, 200, "OPEN"},
		{"move", map[string]any{"dueDate": "2026-10-28"}, 200, "2026-10-28"},
		{"move a year", map[string]any{"dueDate": "2027-10-26"}, 200, "2027-10-26"},
		{"too far", map[string]any{"dueDate": "2027-10-27"}, 400, ""},
		{"no date", map[string]any{"dueDate": "28.10.2026"}, 400, ""},
		{"bad day", map[string]any{"dueDate": "2026-02-30"}, 400, ""},
		{"null", map[string]any{"dueDate": nil}, 400, ""},
		{"unknown status", map[string]any{"status": "LATER"}, 400, ""},
		{"nothing", map[string]any{}, 400, ""},
		{"unknown field", map[string]any{"note": "x"}, 400, ""},
	} {
		w := s.call(s.bernd, "PATCH", path, tc.body)
		mustStatus(t, w, tc.code)
		if tc.code != 200 {
			continue
		}
		var got taskOutJSON
		decodeBody(t, w, &got)
		if got.Status != tc.want && got.DueDate != tc.want {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/tasks/not-a-uuid", map[string]any{"status": "DONE"}), http.StatusNotFound)

	// Settings: the own account; off by default.
	w = s.call(s.anna, "GET", "/api/tasks/settings", nil)
	mustStatus(t, w, http.StatusOK)
	if w.Body.String() != `{"notify":false}`+"\n" {
		t.Errorf("settings: %s", w.Body)
	}
	mustStatus(t, s.call(s.anna, "PUT", "/api/tasks/settings", map[string]any{"notify": true}), http.StatusOK)
	if w := s.call(s.anna, "GET", "/api/tasks/settings", nil); w.Body.String() != `{"notify":true}`+"\n" {
		t.Errorf("settings after PUT: %s", w.Body)
	}
	if w := s.call(s.bernd, "GET", "/api/tasks/settings", nil); w.Body.String() != `{"notify":false}`+"\n" {
		t.Errorf("settings of bernd: %s", w.Body)
	}
	mustStatus(t, s.call(s.anna, "PUT", "/api/tasks/settings", map[string]any{}), http.StatusBadRequest)
	mustStatus(t, s.call(ctom, "GET", "/api/tasks/settings", nil), http.StatusForbidden)
}

// TestHarvestTasksAPI: POST /api/tasks only for the three follow-ups of a
// completed harvest.
func TestHarvestTasksAPI(t *testing.T) {
	s := newShared(t)
	var h idJSON
	w := s.call(s.anna, "POST", "/api/harvests", map[string]any{"apiaryId": s.a.ID, "date": "2026-10-26T10:00:00.000Z",
		"harvestHives": []any{map[string]any{"hiveId": s.h.ID, "framesTaken": 4}}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &h)
	mustStatus(t, s.call(s.anna, "PUT", "/api/harvests/"+h.ID+"/weight", map[string]any{"totalWeight": 10}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "POST", "/api/harvests/"+h.ID+"/finalize", nil), http.StatusOK)
	body := func(kind, source, due string) map[string]any {
		return map[string]any{"hiveId": s.h.ID, "kind": kind, "dueDate": due, "source": source, "sourceId": h.ID}
	}
	for _, tc := range []struct {
		name string
		c    *http.Cookie
		body map[string]any
		code int
	}{
		{"remove supers", s.bernd, body("REMOVE_SUPERS", "harvest", "2026-10-26"), 201},
		{"again", s.anna, body("REMOVE_SUPERS", "harvest", "2026-10-27"), 200},
		{"feeding", s.anna, body("PLAN_FEEDING", "harvest", "2026-10-29"), 201},
		{"treatment", s.anna, body("PLAN_TREATMENT", "harvest", "2026-11-02"), 201},
		{"other kind", s.anna, body("FEED", "harvest", "2026-10-26"), 400},
		{"other source", s.anna, body("REMOVE_SUPERS", "manual", "2026-10-26"), 400},
		{"bad day", s.anna, body("REMOVE_SUPERS", "harvest", "morgen"), 400},
		{"viewer", s.clara, body("PLAN_FEEDING", "harvest", "2026-10-26"), 403},
		{"stranger", s.dieter, body("PLAN_FEEDING", "harvest", "2026-10-26"), 404},
		{"hive not in harvest", s.anna, map[string]any{"hiveId": s.hb.ID, "kind": "PLAN_FEEDING", "dueDate": "2026-10-26",
			"source": "harvest", "sourceId": h.ID}, 400},
	} {
		w := s.call(tc.c, "POST", "/api/tasks", tc.body)
		if w.Code != tc.code {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
	list := s.tasks(s.anna, "all", http.StatusOK)
	if len(list) != 3 || list[0].Kind != "REMOVE_SUPERS" || list[0].Source != "harvest" || list[0].SourceID == nil || *list[0].SourceID != h.ID {
		t.Errorf("tasks: %+v", list)
	}
}

// TestTasksExport: /vos/export holds the tasks and the setting; erase
// removes them.
func TestTasksExport(t *testing.T) {
	s := newShared(t)
	mustStatus(t, s.call(s.anna, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-24T10:00:00.000Z",
		"observations": map[string]any{"reminderObservations": []string{"low_stores"}}}), http.StatusCreated)
	mustStatus(t, s.call(s.anna, "PUT", "/api/tasks/settings", map[string]any{"notify": true}), http.StatusOK)
	var out struct {
		Data struct {
			Tasks        []taskOutJSON `json:"tasks"`
			TaskSettings *struct {
				Notify bool `json:"notify"`
			} `json:"taskSettings"`
		}
	}
	decodeBody(t, s.vosExport(anna.sub), &out.Data)
	if len(out.Data.Tasks) != 1 || out.Data.Tasks[0].Kind != "FEED" || out.Data.TaskSettings == nil || !out.Data.TaskSettings.Notify {
		t.Fatalf("export: %+v", out.Data)
	}
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	out.Data.Tasks, out.Data.TaskSettings = nil, nil
	decodeBody(t, s.vosExport(anna.sub), &out.Data)
	if len(out.Data.Tasks) != 0 || out.Data.TaskSettings != nil {
		t.Errorf("after erase: %+v", out.Data)
	}
}
