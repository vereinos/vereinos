package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// maxTaskAhead is how far ahead a task may be moved.
const maxTaskAhead = 365

// taskJSON is a task as the UI gets it. overdue is due before today in
// the time zone of the club.
type taskJSON struct {
	ID       string  `json:"id"`
	HiveID   string  `json:"hiveId"`
	HiveName string  `json:"hiveName"`
	ApiaryID string  `json:"apiaryId"`
	Kind     string  `json:"kind"`
	Source   string  `json:"source"`
	SourceID *string `json:"sourceId"`
	DueDate  string  `json:"dueDate"`
	Status   string  `json:"status"`
	ClosedAt *string `json:"closedAt"`
	Overdue  bool    `json:"overdue"`
	Role     string  `json:"role"`
}

func (s *server) taskOut(t store.Task) taskJSON {
	return taskJSON{
		ID: t.ID, HiveID: t.HiveID, HiveName: t.HiveName, ApiaryID: t.ApiaryID, Kind: t.Kind, Source: t.Source, SourceID: t.SourceID,
		DueDate: t.DueDate, Status: t.Status, ClosedAt: optTime(t.ClosedAt), Role: string(t.Role),
		Overdue: t.Status == store.TaskOpen && t.DueDate < s.today(),
	}
}

// today is the calendar day of now in the time zone of the club.
func (s *server) today() string {
	return s.Now().In(s.Store.Location()).Format(time.DateOnly)
}

// dueDay checks a due day (YYYY-MM-DD): a calendar day no more than
// maxTaskAhead days after today.
func (s *server) dueDay(field, v string) (string, error) {
	loc := s.Store.Location()
	d, err := time.ParseInLocation(time.DateOnly, v, loc)
	if err != nil || d.Format(time.DateOnly) != v {
		return "", badRequest(field + " must be a date YYYY-MM-DD")
	}
	today, _ := time.ParseInLocation(time.DateOnly, s.today(), loc)
	if d.After(today.AddDate(0, 0, maxTaskAhead)) {
		return "", badRequest(field + " may be at most 365 days ahead")
	}
	if d.Year() < 1900 {
		return "", badRequest(field + " must be a date YYYY-MM-DD")
	}
	return v, nil
}

// failTask answers the errors of tasks the common ones do not know.
func (s *server) failTask(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrTaskOpen):
		writeError(w, http.StatusConflict, "An open task of this kind exists at the hive")
	case errors.Is(err, store.ErrHarvestTask):
		writeError(w, http.StatusBadRequest, "hiveId must be a hive of the completed harvest sourceId")
	default:
		s.fail(w, r, err)
	}
}

// listTasks is GET /api/tasks?apiaryId=<id>|all&status=open: the open
// tasks, earliest due first. Read as the inspections planned.
func (s *server) listTasks(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := apiaryScope(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if st := r.URL.Query().Get("status"); st != "" && st != "open" {
		s.fail(w, r, badRequest("status must be open"))
		return
	}
	list, err := s.Store.Tasks(r.Context(), s.actor(r, sess), apiary)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]taskJSON, 0, len(list))
	for _, t := range list {
		out = append(out, s.taskOut(t))
	}
	writeJSON(w, http.StatusOK, out)
}

// updateTask is PATCH /api/tasks/{id} with {status} (OPEN, DONE,
// DISMISSED), {dueDate} or both.
func (s *server) updateTask(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Status  opt[string] `json:"status"`
		DueDate opt[string] `json:"dueDate"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Status.Set && !in.DueDate.Set {
		s.fail(w, r, badRequest("status or dueDate is required"))
		return
	}
	var c store.TaskChange
	if in.Status.Set {
		v, err := in.Status.value("status")
		if err == nil && !slices.Contains(store.TaskStatuses, v) {
			err = badRequest("status must be one of " + strings.Join(store.TaskStatuses, ", "))
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		c.Status = &v
	}
	if in.DueDate.Set {
		v, err := in.DueDate.value("dueDate")
		if err == nil {
			v, err = s.dueDay("dueDate", v)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		c.DueDate = &v
	}
	id := strings.ToLower(r.PathValue("id"))
	if !store.IsUUID(id) {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	t, err := s.Store.UpdateTask(r.Context(), s.actor(r, sess), id, c)
	if err != nil {
		s.failTask(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.taskOut(t))
}

// createTask is POST /api/tasks with {hiveId, kind, dueDate, source:
// "harvest", sourceId}: a follow-up of a completed harvest. 201 with the
// new task, 200 with the open one of that kind the hive has already.
func (s *server) createTask(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		HiveID   string `json:"hiveId"`
		Kind     string `json:"kind"`
		DueDate  string `json:"dueDate"`
		Source   string `json:"source"`
		SourceID string `json:"sourceId"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Source != store.TaskFromHarvest {
		s.fail(w, r, badRequest("source must be harvest"))
		return
	}
	if !slices.Contains(store.HarvestTaskKinds, in.Kind) {
		s.fail(w, r, badRequest("kind must be one of "+strings.Join(store.HarvestTaskKinds, ", ")))
		return
	}
	hive, err := uuidField("hiveId", in.HiveID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	harvest, err := uuidField("sourceId", in.SourceID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	due, err := s.dueDay("dueDate", in.DueDate)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	t, created, err := s.Store.CreateHarvestTask(r.Context(), s.actor(r, sess), hive, in.Kind, harvest, due)
	if err != nil {
		s.failTask(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, s.taskOut(t))
}

// taskSettingsJSON is the setting of tasks of the own account.
type taskSettingsJSON struct {
	Notify bool `json:"notify"`
}

// getTaskSettings is GET /api/tasks/settings.
func (s *server) getTaskSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	notify, err := s.Store.TaskSettings(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, taskSettingsJSON{notify})
}

// putTaskSettings is PUT /api/tasks/settings with {notify}.
func (s *server) putTaskSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Notify *bool `json:"notify"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Notify == nil {
		s.fail(w, r, badRequest("notify is required"))
		return
	}
	if err := s.Store.SetTaskSettings(r.Context(), sess.Sub, *in.Notify); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, taskSettingsJSON{*in.Notify})
}
