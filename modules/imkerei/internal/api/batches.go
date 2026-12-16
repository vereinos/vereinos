package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of a batch inspection.
const (
	maxBatchHives = 200
	maxBatchOrder = 1_000_000
)

// batchHiveJSON is batchInspectionHiveWithDetailsSchema of Stockkarte.
type batchHiveJSON struct {
	ID           string         `json:"id"`
	HiveID       string         `json:"hiveId"`
	Order        int            `json:"order"`
	Status       string         `json:"status"`
	InspectionID *string        `json:"inspectionId"`
	CompletedAt  *string        `json:"completedAt"`
	SkippedCount int            `json:"skippedCount"`
	Hive         *batchHiveInfo `json:"hive"`
}

type batchHiveInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	ApiaryID string `json:"apiaryId"`
}

type progressJSON struct {
	Total                     int      `json:"total"`
	Completed                 int      `json:"completed"`
	Pending                   int      `json:"pending"`
	Cancelled                 int      `json:"cancelled"`
	ElapsedMinutes            *int     `json:"elapsedMinutes"`
	AverageMinutesPerHive     *float64 `json:"averageMinutesPerHive"`
	EstimatedRemainingMinutes *int     `json:"estimatedRemainingMinutes"`
}

// batchJSON is batchInspectionResponseSchema of Stockkarte.
type batchJSON struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	ApiaryID    string          `json:"apiaryId"`
	Status      string          `json:"status"`
	StartedAt   *string         `json:"startedAt"`
	CompletedAt *string         `json:"completedAt"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
	Hives       []batchHiveJSON `json:"hives"`
	Progress    progressJSON    `json:"progress"`
}

// currentJSON is currentHiveToInspectSchema of Stockkarte.
type currentJSON struct {
	BatchInspectionHive batchHiveJSON `json:"batchInspectionHive"`
	Position            int           `json:"position"`
	HasNext             bool          `json:"hasNext"`
	HasPrevious         bool          `json:"hasPrevious"`
}

// batchHiveOut is entry h of a batch of apiary. A hive that stands at
// another apiary now is null: its name and status are no longer for the
// people of apiary (Stockkarte shows them).
func batchHiveOut(apiary string, h store.BatchHive) batchHiveJSON {
	out := batchHiveJSON{
		ID: h.ID, HiveID: h.HiveID, Order: h.Order, Status: h.Status, InspectionID: h.InspectionID, SkippedCount: h.SkippedCount,
	}
	if h.HiveApiaryID == apiary {
		out.Hive = &batchHiveInfo{ID: h.HiveID, Name: h.HiveName, Status: h.HiveStatus, ApiaryID: h.HiveApiaryID}
	}
	if h.CompletedAt != nil {
		t := store.FormatTime(*h.CompletedAt)
		out.CompletedAt = &t
	}
	return out
}

func batchOut(b store.Batch) batchJSON {
	p := b.Progress
	out := batchJSON{
		ID: b.ID, Name: b.Name, ApiaryID: b.ApiaryID, Status: b.Status,
		CreatedAt: store.FormatTime(b.CreatedAt), UpdatedAt: store.FormatTime(b.UpdatedAt),
		Hives: make([]batchHiveJSON, 0, len(b.Hives)),
		Progress: progressJSON{
			Total: p.Total, Completed: p.Completed, Pending: p.Pending, Cancelled: p.Cancelled,
			ElapsedMinutes: p.ElapsedMinutes, AverageMinutesPerHive: p.AverageMinutesPerHive,
			EstimatedRemainingMinutes: p.EstimatedRemainingMinutes,
		},
	}
	if b.StartedAt != nil {
		t := store.FormatTime(*b.StartedAt)
		out.StartedAt = &t
	}
	if b.CompletedAt != nil {
		t := store.FormatTime(*b.CompletedAt)
		out.CompletedAt = &t
	}
	for _, h := range b.Hives {
		out.Hives = append(out.Hives, batchHiveOut(b.ApiaryID, h))
	}
	return out
}

func currentOut(c store.BatchCurrent) currentJSON {
	return currentJSON{BatchInspectionHive: batchHiveOut(c.ApiaryID, c.Hive), Position: c.Position, HasNext: c.HasNext, HasPrevious: c.HasPrevious}
}

// clientID is the clientId of a new record from the offline queue: nil
// without one, else a UUID in lower case.
func clientID(in opt[string]) (*string, error) {
	if !in.Set {
		return nil, nil
	}
	v, err := in.value("clientId")
	if err != nil {
		return nil, err
	}
	if v, err = uuidField("clientId", v); err != nil {
		return nil, err
	}
	return &v, nil
}

// createdStatus is 201 for a new record, 200 for a repeat.
func createdStatus(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusOK
}

// uuidField returns v in lower case if it is a UUID, else a badRequest
// naming field.
func uuidField(field, v string) (string, error) {
	v = strings.ToLower(v)
	if !store.IsUUID(v) {
		return "", badRequest(field + " must be a UUID")
	}
	return v, nil
}

// listBatches is findAll of Stockkarte's batch-inspections.service.ts with
// the apiary as for inspections, newest first.
func (s *server) listBatches(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := apiaryScope(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.Batches(r.Context(), s.actor(r, sess), apiary)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]batchJSON, 0, len(list))
	for _, b := range list {
		out = append(out, batchOut(b))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getBatch(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	b, err := s.Store.Batch(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchOut(b))
}

// createBatch is POST /api/batch-inspections with {id?, name, apiaryId,
// hiveIds}: the hives in the order of the list, as DRAFT. A repeat of the
// id for the same apiary and set of hives answers 200 with the batch as
// it is now.
func (s *server) createBatch(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		ID       opt[string]   `json:"id"`
		Name     opt[string]   `json:"name"`
		ApiaryID opt[string]   `json:"apiaryId"`
		HiveIDs  opt[[]string] `json:"hiveIds"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, f := range []struct {
		name string
		set  bool
	}{{"name", in.Name.Set}, {"apiaryId", in.ApiaryID.Set}, {"hiveIds", in.HiveIDs.Set}} {
		if !f.set {
			s.fail(w, r, badRequest(f.name+" is required"))
			return
		}
	}
	var id string
	if in.ID.Set {
		v, err := in.ID.value("id")
		if err == nil {
			id, err = uuidField("id", v)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	name, err := in.Name.value("name")
	if err == nil {
		name, err = text("name", name, maxNameLen, true)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	apiary, err := in.ApiaryID.value("apiaryId")
	if err == nil {
		apiary, err = uuidField("apiaryId", apiary)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	given, err := in.HiveIDs.value("hiveIds")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(given) == 0 || len(given) > maxBatchHives {
		s.fail(w, r, badRequest("hiveIds must hold 1 to "+strconv.Itoa(maxBatchHives)+" hives"))
		return
	}
	hives := make([]string, 0, len(given))
	seen := make(map[string]bool, len(given))
	for _, h := range given {
		id, err := uuidField("hiveIds", h)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if seen[id] {
			s.fail(w, r, badRequest("hiveIds must not repeat a hive"))
			return
		}
		seen[id] = true
		hives = append(hives, id)
	}
	b, err := s.Store.CreateBatch(r.Context(), s.actor(r, sess), id, apiary, name, hives)
	s.writeReplayable(w, r, err, func() any { return batchOut(b) })
}

// writeReplayable answers 201 with out() after a change, 200 after a
// repeat (store.ErrReplay) and the error else.
func (s *server) writeReplayable(w http.ResponseWriter, r *http.Request, err error, out func() any) {
	switch {
	case errors.Is(err, store.ErrReplay):
		writeJSON(w, http.StatusOK, out())
	case err != nil:
		s.fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, out())
	}
}

// updateBatch is PATCH /api/batch-inspections/{id} with {name?}, only for
// a DRAFT.
func (s *server) updateBatch(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Name opt[string] `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var name *string
	if in.Name.Set {
		v, err := in.Name.value("name")
		if err == nil {
			v, err = text("name", v, maxNameLen, true)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		name = &v
	}
	b, err := s.Store.UpdateBatch(r.Context(), s.actor(r, sess), r.PathValue("id"), name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchOut(b))
}

// reorderBatch is PATCH /api/batch-inspections/{id}/reorder with
// {hiveOrders:[{hiveId, order}]}, only for a DRAFT.
func (s *server) reorderBatch(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		HiveOrders *[]struct {
			HiveID *string `json:"hiveId"`
			// A float: a fraction in an int would put its value into the
			// error of encoding/json.
			Order *float64 `json:"order"`
		} `json:"hiveOrders"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.HiveOrders == nil {
		s.fail(w, r, badRequest("hiveOrders is required"))
		return
	}
	if len(*in.HiveOrders) > maxBatchHives {
		s.fail(w, r, badRequest("hiveOrders has at most "+strconv.Itoa(maxBatchHives)+" entries"))
		return
	}
	orders := make([]store.HiveOrder, 0, len(*in.HiveOrders))
	for i, o := range *in.HiveOrders {
		field := "hiveOrders[" + strconv.Itoa(i) + "]."
		if o.HiveID == nil {
			s.fail(w, r, badRequest(field+"hiveId is required"))
			return
		}
		hive, err := uuidField(field+"hiveId", *o.HiveID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if o.Order == nil || !wholeNumber(*o.Order, 0, maxBatchOrder) {
			s.fail(w, r, badRequest(field+"order must be a whole number from 0 to "+strconv.Itoa(maxBatchOrder)))
			return
		}
		orders = append(orders, store.HiveOrder{HiveID: hive, Order: int(*o.Order)})
	}
	b, err := s.Store.ReorderBatch(r.Context(), s.actor(r, sess), r.PathValue("id"), orders)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchOut(b))
}

// deleteBatch is DELETE /api/batch-inspections/{id} in any status; the
// inspections made with it stay.
func (s *server) deleteBatch(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteBatch(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Batch inspection deleted successfully"})
}

// startBatch answers 201 for a DRAFT it starts and 200 for a batch
// IN_PROGRESS already.
func (s *server) startBatch(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	b, err := s.Store.StartBatch(r.Context(), s.actor(r, sess), r.PathValue("id"))
	s.writeReplayable(w, r, err, func() any { return batchOut(b) })
}

func (s *server) currentBatchHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	c, err := s.Store.CurrentBatchHive(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, currentOut(c))
}

// skipBatchHive is POST /api/batch-inspections/{id}/skip, without a body
// (Stockkarte) or with {hiveId, actionId}: then hiveId must be the
// current hive, and a repeat of actionId for it answers 200 with the
// current hive of today, null once nothing is left to inspect.
func (s *server) skipBatchHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		HiveID   opt[string] `json:"hiveId"`
		ActionID opt[string] `json:"actionId"`
	}
	given, err := decodeOptional(r, &in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var skip store.BatchSkip
	if given {
		for _, f := range []struct {
			name string
			o    opt[string]
			to   *string
		}{{"hiveId", in.HiveID, &skip.HiveID}, {"actionId", in.ActionID, &skip.ActionID}} {
			if !f.o.Set {
				s.fail(w, r, badRequest(f.name+" is required"))
				return
			}
			v, err := f.o.value(f.name)
			if err == nil {
				*f.to, err = uuidField(f.name, v)
			}
			if err != nil {
				s.fail(w, r, err)
				return
			}
		}
	}
	c, err := s.Store.SkipBatchHive(r.Context(), s.actor(r, sess), r.PathValue("id"), skip)
	s.writeReplayable(w, r, err, func() any {
		if c == nil {
			return nil
		}
		return currentOut(*c)
	})
}

// cancelBatchHive is DELETE /api/batch-inspections/{id}/hives/{hiveId}; an
// entry left out already answers 200 as well, in any status of the batch.
func (s *server) cancelBatchHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	b, err := s.Store.CancelBatchHive(r.Context(), s.actor(r, sess), r.PathValue("id"), strings.ToLower(r.PathValue("hiveId")))
	if err != nil && !errors.Is(err, store.ErrReplay) {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchOut(b))
}

// inspectBatchHive is POST /api/batch-inspections/{id}/inspect with the
// body of POST /api/inspections, for the current hive. The answer is the
// inspection as POST /api/inspections has it and the next hive, null
// after the last. A repeat of the same id by the same person for the same
// entry answers 200 with the stored inspection and the current hive.
func (s *server) inspectBatchHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	insp, err := newInspection(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	insp, next, err := s.Store.InspectBatchHive(r.Context(), s.actor(r, sess), r.PathValue("id"), insp)
	status := http.StatusCreated
	switch {
	case errors.Is(err, store.ErrReplay):
		status = http.StatusOK
	case err != nil:
		s.fail(w, r, err)
		return
	}
	out := struct {
		Inspection createdInspectionJSON `json:"inspection"`
		Next       *currentJSON          `json:"next"`
	}{Inspection: createdInspectionOut(insp)}
	if next != nil {
		c := currentOut(*next)
		out.Next = &c
	}
	writeJSON(w, status, out)
}
