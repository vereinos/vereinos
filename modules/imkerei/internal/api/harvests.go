package api

import (
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of harvests.
const (
	maxHarvestHives      = 200
	maxFramesTaken       = 100
	maxHarvestWeight     = 100000
	maxHoneyTypeLen      = 60
	maxHarvestNotesLen   = 2000
	minWaterContent      = 10
	maxWaterContent      = 30
	defaultHarvestWeight = "kg"
)

var harvestUnits = []string{"kg", "g"}

// harvestHiveInput is harvestHiveSchema of Stockkarte without the fields
// the server computes.
type harvestHiveInput struct {
	HiveID      opt[string]  `json:"hiveId"`
	FramesTaken opt[float64] `json:"framesTaken"`
}

// harvestInput is createHarvestSchema and updateHarvestSchema of
// Stockkarte with honeyType and waterContent; apiaryId only for POST.
// The weight has its own route (PUT …/weight).
type harvestInput struct {
	ApiaryID     opt[string]             `json:"apiaryId"`
	Date         opt[string]             `json:"date"`
	Notes        opt[string]             `json:"notes"`
	HarvestHives opt[[]harvestHiveInput] `json:"harvestHives"`
	HoneyType    opt[string]             `json:"honeyType"`
	WaterContent opt[float64]            `json:"waterContent"`
	// ClientID is the id of an entry of the offline queue, on create only.
	ClientID opt[string] `json:"clientId"`
}

// hives validates harvestHives: 1 to maxHarvestHives entries, each hive
// once with a whole number of frames from 1 to maxFramesTaken.
func (in harvestInput) hives() ([]store.HarvestHiveInput, error) {
	list, err := in.HarvestHives.value("harvestHives")
	if err != nil {
		return nil, err
	}
	if len(list) == 0 || len(list) > maxHarvestHives {
		return nil, badRequest("harvestHives must have 1 to " + strconv.Itoa(maxHarvestHives) + " entries")
	}
	out := make([]store.HarvestHiveInput, 0, len(list))
	for i, hh := range list {
		field := "harvestHives[" + strconv.Itoa(i) + "]."
		if !hh.HiveID.Set {
			return nil, badRequest(field + "hiveId is required")
		}
		id, err := hh.HiveID.value(field + "hiveId")
		if err != nil {
			return nil, err
		}
		if id, err = uuidField(field+"hiveId", id); err != nil {
			return nil, err
		}
		if !hh.FramesTaken.Set || hh.FramesTaken.Null || !wholeNumber(hh.FramesTaken.V, 1, maxFramesTaken) {
			return nil, badRequest(field + "framesTaken must be a whole number from 1 to " + strconv.Itoa(maxFramesTaken))
		}
		if slices.ContainsFunc(out, func(o store.HarvestHiveInput) bool { return o.HiveID == id }) {
			return nil, badRequest("harvestHives: each hive at most once")
		}
		out = append(out, store.HarvestHiveInput{HiveID: id, FramesTaken: int(hh.FramesTaken.V)})
	}
	return out, nil
}

// apply validates date, notes, honey type and water content of in and
// copies those that are set onto dst. Errors name fields, never values.
func (in harvestInput) apply(dst *store.Harvest) error {
	if in.Date.Set {
		date, err := in.Date.value("date")
		if err != nil {
			return err
		}
		if dst.Date, err = parseDate(date); err != nil {
			return badRequest("date must be an ISO 8601 date-time")
		}
	}
	for _, f := range []struct {
		name      string
		in        opt[string]
		dst       **string
		max       int
		multiline bool
	}{
		{"notes", in.Notes, &dst.Notes, maxHarvestNotesLen, true},
		{"honeyType", in.HoneyType, &dst.HoneyType, maxHoneyTypeLen, false},
	} {
		if !f.in.Set {
			continue
		}
		var v *string
		if !f.in.Null {
			v = &f.in.V
		}
		s, err := keeperValue(f.name, v, f.max, f.multiline)
		if err != nil {
			return err
		}
		*f.dst = s
	}
	if in.WaterContent.Set {
		dst.WaterContent = nil
		if !in.WaterContent.Null {
			w := in.WaterContent.V
			if w < minWaterContent || w > maxWaterContent {
				return badRequest("waterContent must be from " + strconv.Itoa(minWaterContent) + " to " + strconv.Itoa(maxWaterContent))
			}
			dst.WaterContent = &w
		}
	}
	return nil
}

// harvestApiary is the apiary of a new harvest: the header x-apiary-id or
// apiaryId of the body; one is required, and both must name the same.
// "all" in the header counts as none.
func harvestApiary(r *http.Request, in harvestInput) (string, error) {
	header := r.Header.Get("X-Apiary-Id")
	if header == "all" {
		header = ""
	}
	if header != "" {
		var err error
		if header, err = uuidField("x-apiary-id", header); err != nil {
			return "", err
		}
	}
	if !in.ApiaryID.Set {
		if header == "" {
			return "", badRequest("apiaryId is required")
		}
		return header, nil
	}
	body, err := in.ApiaryID.value("apiaryId")
	if err != nil {
		return "", err
	}
	if body, err = uuidField("apiaryId", body); err != nil {
		return "", err
	}
	if header != "" && header != body {
		return "", badRequest("x-apiary-id and apiaryId must name the same apiary")
	}
	return body, nil
}

type harvestHiveJSON struct {
	ID              string   `json:"id"`
	HiveID          *string  `json:"hiveId"`
	HiveName        string   `json:"hiveName"`
	FramesTaken     int      `json:"framesTaken"`
	HoneyAmount     *float64 `json:"honeyAmount,omitempty"`
	HoneyAmountUnit string   `json:"honeyAmountUnit"`
	HoneyPercentage *float64 `json:"honeyPercentage,omitempty"`
}

// withdrawalConflictJSON is WithdrawalConflict of Stockkarte; until is the
// start of the first day without withdrawal period.
type withdrawalConflictJSON struct {
	HiveID        string `json:"hiveId"`
	HiveName      string `json:"hiveName"`
	Product       string `json:"product"`
	TreatmentDate string `json:"treatmentDate"`
	Until         string `json:"until"`
	HarvestDate   string `json:"harvestDate"`
}

// harvestJSON is harvestResponseSchema of Stockkarte: totalWeight,
// notes, honeyAmount and honeyPercentage are left out when empty, as
// mapToResponse has it. New: honeyType, waterContent with its rating and
// the withdrawal conflicts.
type harvestJSON struct {
	ID                  string                   `json:"id"`
	ApiaryID            string                   `json:"apiaryId"`
	Date                string                   `json:"date"`
	Status              string                   `json:"status"`
	TotalWeight         *float64                 `json:"totalWeight,omitempty"`
	TotalWeightUnit     string                   `json:"totalWeightUnit"`
	Notes               *string                  `json:"notes,omitempty"`
	HoneyType           *string                  `json:"honeyType"`
	WaterContent        *float64                 `json:"waterContent"`
	WaterContentRating  *string                  `json:"waterContentRating"`
	HoneyLotID          *string                  `json:"honeyLotId"`
	HoneyLotNumber      *string                  `json:"honeyLotNumber"`
	InLot               bool                     `json:"inLot"`
	HarvestHives        []harvestHiveJSON        `json:"harvestHives"`
	WithdrawalConflicts []withdrawalConflictJSON `json:"withdrawalConflicts"`
	CreatedAt           string                   `json:"createdAt"`
	UpdatedAt           string                   `json:"updatedAt"`
}

// harvestListJSON is harvestListResponseSchema of Stockkarte with the
// fields new in harvestJSON.
type harvestListJSON struct {
	ID                  string                   `json:"id"`
	ApiaryID            string                   `json:"apiaryId"`
	Date                string                   `json:"date"`
	Status              string                   `json:"status"`
	TotalWeight         *float64                 `json:"totalWeight,omitempty"`
	TotalWeightUnit     string                   `json:"totalWeightUnit"`
	HiveCount           int                      `json:"hiveCount"`
	TotalFrames         int                      `json:"totalFrames"`
	HoneyType           *string                  `json:"honeyType"`
	WaterContent        *float64                 `json:"waterContent"`
	WaterContentRating  *string                  `json:"waterContentRating"`
	HoneyLotID          *string                  `json:"honeyLotId"`
	HoneyLotNumber      *string                  `json:"honeyLotNumber"`
	InLot               bool                     `json:"inLot"`
	WithdrawalConflicts []withdrawalConflictJSON `json:"withdrawalConflicts"`
	CreatedAt           string                   `json:"createdAt"`
}

// waterRating is the rating of the water content of h, nil without one.
func waterRating(h store.Harvest) *string {
	if h.WaterContent == nil {
		return nil
	}
	honeyType := ""
	if h.HoneyType != nil {
		honeyType = *h.HoneyType
	}
	r := store.RateWaterContent(*h.WaterContent, honeyType)
	return &r
}

// harvestLot is the lot of h as the reader may see it: ID and number for
// the keeper only, since lots are hers alone; whether h is in a lot for
// everyone who reads h.
func harvestLot(h store.Harvest) (id, number *string, inLot bool) {
	if h.Role == store.RoleOwner {
		id, number = h.HoneyLotID, h.HoneyLotNumber
	}
	return id, number, h.HoneyLotID != nil
}

func harvestHivesOut(list []store.HarvestHive) []harvestHiveJSON {
	out := make([]harvestHiveJSON, 0, len(list))
	for _, hh := range list {
		out = append(out, harvestHiveJSON{
			ID: hh.ID, HiveID: hh.HiveID, HiveName: hh.HiveName, FramesTaken: hh.FramesTaken, HoneyAmount: hh.HoneyAmount,
			HoneyAmountUnit: hh.HoneyAmountUnit, HoneyPercentage: hh.HoneyPercentage,
		})
	}
	return out
}

func conflictsOut(list []store.WithdrawalConflict) []withdrawalConflictJSON {
	out := make([]withdrawalConflictJSON, 0, len(list))
	for _, c := range list {
		out = append(out, withdrawalConflictJSON{
			HiveID: c.HiveID, HiveName: c.HiveName, Product: c.Product, TreatmentDate: store.FormatTime(c.TreatmentDate),
			Until: store.FormatTime(c.Until), HarvestDate: store.FormatTime(c.HarvestDate),
		})
	}
	return out
}

func harvestOut(h store.Harvest) harvestJSON {
	lotID, lotNumber, inLot := harvestLot(h)
	return harvestJSON{
		ID: h.ID, ApiaryID: h.ApiaryID, Date: store.FormatTime(h.Date), Status: h.Status, TotalWeight: h.TotalWeight,
		TotalWeightUnit: h.TotalWeightUnit, Notes: h.Notes, HoneyType: h.HoneyType, WaterContent: h.WaterContent,
		WaterContentRating: waterRating(h), HoneyLotID: lotID, HoneyLotNumber: lotNumber, InLot: inLot, HarvestHives: harvestHivesOut(h.Hives),
		WithdrawalConflicts: conflictsOut(h.Conflicts), CreatedAt: store.FormatTime(h.CreatedAt), UpdatedAt: store.FormatTime(h.UpdatedAt),
	}
}

func harvestListOut(h store.Harvest) harvestListJSON {
	frames := 0
	for _, hh := range h.Hives {
		frames += hh.FramesTaken
	}
	lotID, lotNumber, inLot := harvestLot(h)
	return harvestListJSON{
		ID: h.ID, ApiaryID: h.ApiaryID, Date: store.FormatTime(h.Date), Status: h.Status, TotalWeight: h.TotalWeight,
		TotalWeightUnit: h.TotalWeightUnit, HiveCount: len(h.Hives), TotalFrames: frames, HoneyType: h.HoneyType,
		WaterContent: h.WaterContent, WaterContentRating: waterRating(h), HoneyLotID: lotID, HoneyLotNumber: lotNumber, InLot: inLot,
		WithdrawalConflicts: conflictsOut(h.Conflicts), CreatedAt: store.FormatTime(h.CreatedAt),
	}
}

// listHarvests is findAll of Stockkarte's harvests.service.ts with the
// filters status, startDate, endDate and the apiary as for inspections,
// newest first.
func (s *server) listHarvests(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var f store.HarvestFilter
	var err error
	if f.ApiaryID, err = apiaryScope(r); err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	if status := q.Get("status"); status != "" {
		if !slices.Contains(store.HarvestStatuses, status) {
			s.fail(w, r, badRequest("status must be one of "+strings.Join(store.HarvestStatuses, ", ")))
			return
		}
		f.Status = status
	}
	for _, d := range []struct {
		name string
		dst  **time.Time
	}{{"startDate", &f.From}, {"endDate", &f.To}} {
		if v := q.Get(d.name); v != "" {
			t, err := parseDate(v)
			if err != nil {
				s.fail(w, r, badRequest(d.name+" must be an ISO 8601 date-time"))
				return
			}
			*d.dst = &t
		}
	}
	list, err := s.Store.Harvests(r.Context(), s.actor(r, sess), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]harvestListJSON, 0, len(list))
	for _, h := range list {
		out = append(out, harvestListOut(h))
	}
	writeJSON(w, http.StatusOK, out)
}

// getHarvest answers 404 for an unknown harvest or one out of reach.
func (s *server) getHarvest(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	h, err := s.Store.Harvest(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, harvestOut(h))
}

// createHarvest is POST /api/harvests: a DRAFT at the apiary of the
// header x-apiary-id or of apiaryId. A repeat of a clientId with the same
// content is 200 with the same harvest, other content 409.
func (s *server) createHarvest(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in harvestInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var h store.Harvest
	var nh store.HarvestInput
	var err error
	switch {
	case !in.Date.Set:
		err = badRequest("date is required")
	case !in.HarvestHives.Set:
		err = badRequest("harvestHives is required")
	}
	if err == nil {
		nh.ApiaryID, err = harvestApiary(r, in)
	}
	if err == nil {
		nh.Hives, err = in.hives()
	}
	if err == nil {
		err = in.apply(&h)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	nh.Date, nh.Notes, nh.HoneyType, nh.WaterContent = h.Date, h.Notes, h.HoneyType, h.WaterContent
	if nh.ClientID, err = clientID(in.ClientID); err != nil {
		s.fail(w, r, err)
		return
	}
	h, created, err := s.Store.CreateHarvestOnce(r.Context(), s.actor(r, sess), nh)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, createdStatus(created), harvestOut(h))
}

// updateHarvest is PUT /api/harvests/{id}: date, notes, honey type, water
// content and, if sent, the hives change; the apiary never does.
func (s *server) updateHarvest(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in harvestInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.ApiaryID.Set {
		s.fail(w, r, badRequest("apiaryId of a harvest cannot change"))
		return
	}
	if in.ClientID.Set {
		s.fail(w, r, badRequest("clientId is only for a new harvest"))
		return
	}
	var hives []store.HarvestHiveInput
	if in.HarvestHives.Set {
		var err error
		if hives, err = in.hives(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	h, err := s.Store.UpdateHarvest(r.Context(), s.actor(r, sess), r.PathValue("id"), hives, in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, harvestOut(h))
}

// setHarvestWeight is PUT /api/harvests/{id}/weight with {totalWeight,
// totalWeightUnit?}: the weight, rounded to 0.1, is shared among the hives
// by frames, and the harvest is IN_PROGRESS.
func (s *server) setHarvestWeight(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		TotalWeight     opt[float64] `json:"totalWeight"`
		TotalWeightUnit opt[string]  `json:"totalWeightUnit"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.TotalWeight.Set || in.TotalWeight.Null {
		s.fail(w, r, badRequest("totalWeight must be more than 0 and at most "+strconv.Itoa(maxHarvestWeight)))
		return
	}
	weight := math.Round(in.TotalWeight.V*10) / 10
	if weight <= 0 || weight > maxHarvestWeight {
		s.fail(w, r, badRequest("totalWeight must be more than 0 and at most "+strconv.Itoa(maxHarvestWeight)))
		return
	}
	unit := defaultHarvestWeight
	if in.TotalWeightUnit.Set && !in.TotalWeightUnit.Null {
		if unit = in.TotalWeightUnit.V; !slices.Contains(harvestUnits, unit) {
			s.fail(w, r, badRequest("totalWeightUnit must be one of "+strings.Join(harvestUnits, ", ")))
			return
		}
	}
	h, err := s.Store.SetHarvestWeight(r.Context(), s.actor(r, sess), r.PathValue("id"), weight, unit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, harvestOut(h))
}

// finalizeHarvest is POST /api/harvests/{id}/finalize: COMPLETED, with a
// HARVEST action for each hive that got honey. A body is not read.
func (s *server) finalizeHarvest(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	h, err := s.Store.FinalizeHarvest(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, harvestOut(h))
}

// reopenHarvest is POST /api/harvests/{id}/reopen: IN_PROGRESS again,
// without the HARVEST actions of the finish. A body is not read.
func (s *server) reopenHarvest(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	h, err := s.Store.ReopenHarvest(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, harvestOut(h))
}

// deleteHarvest is DELETE /api/harvests/{id} with the answer of
// Stockkarte; a completed harvest is 409.
func (s *server) deleteHarvest(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteHarvest(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Harvest deleted successfully"})
}
