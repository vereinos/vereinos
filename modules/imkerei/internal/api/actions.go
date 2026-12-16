package api

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of actions.
const (
	maxInspectionActions = 50
	maxFrameDelta        = 1000
	// maxBoxConfigNumber bounds the counts of a BOX_CONFIGURATION: every
	// box of a hive with the most frames a box may hold.
	maxBoxConfigNumber = maxBoxes * maxBoxNumber
)

var (
	maintenanceComponents = []string{"BOX", "BOTTOM_BOARD", "COVER"}
	maintenanceStatuses   = []string{"CLEANED", "REPLACED"}
)

// actionInput is createActionSchema of Stockkarte: an action at an
// inspection. type is required there, and details goes with it.
type actionInput struct {
	Type    opt[string]          `json:"type"`
	Notes   opt[string]          `json:"notes"`
	Details opt[json.RawMessage] `json:"details"`
}

// standaloneActionInput is createStandaloneActionSchema (POST
// /api/actions).
type standaloneActionInput struct {
	actionInput
	HiveID   opt[string] `json:"hiveId"`
	Date     opt[string] `json:"date"`
	ClientID opt[string] `json:"clientId"`
}

// actionUpdateInput is updateActionSchema (PUT /api/actions/{id}):
// everything but hiveId.
type actionUpdateInput struct {
	actionInput
	Date opt[string] `json:"date"`
}

// apply validates in and copies type, notes and details onto dst. A new
// type needs its details; details replace the old ones and must name the
// type of the action. Errors name fields, never values.
func (in actionInput) apply(dst *store.Action) error {
	typ := dst.Type
	if in.Type.Set {
		t, err := in.Type.value("type")
		if err != nil {
			return err
		}
		typ = t
	}
	if !slices.Contains(store.ActionTypes, typ) {
		return badRequest("type must be one of " + strings.Join(store.ActionTypes, ", "))
	}
	switch typ {
	case store.ActionSplit:
		return errSplitAction
	case store.ActionHarvest:
		return errHarvestAction
	}
	if !slices.Contains(store.SupportedActionTypes, typ) {
		return badRequest(typ + " actions are not supported yet")
	}
	if in.Notes.Set {
		dst.Notes = nil
		if !in.Notes.Null && in.Notes.V != "" {
			notes := in.Notes.V
			if utf8.RuneCountInString(notes) > maxNotesLen {
				return badRequest("notes is too long")
			}
			dst.Notes = &notes
		}
	}
	switch {
	case in.Details.Set:
		raw, err := in.Details.value("details")
		if err != nil {
			return err
		}
		dst.Type = typ
		if err := parseDetails(raw, dst); err != nil {
			return err
		}
	case typ != dst.Type:
		return badRequest("details is required")
	}
	if dst.Type == store.ActionNote && dst.Notes == nil {
		return badRequest("details.content must not be empty")
	}
	return nil
}

// errSplitAction refuses a SPLIT anywhere but POST /api/hives/{id}/split
// (Stockkarte stores one without details).
var errSplitAction = badRequest("SPLIT actions are created by splitting a hive")

// errHarvestAction refuses a HARVEST anywhere but the finish of a harvest
// (POST /api/harvests/{id}/finalize).
var errHarvestAction = badRequest("HARVEST actions are created by finishing a harvest")

// applySplit is apply for a SPLIT action dst (updateSplitActionPair of
// Stockkarte): only notes change here, details are ignored, and another
// type is refused.
func (in actionInput) applySplit(dst *store.Action) error {
	if in.Type.Set && (in.Type.Null || in.Type.V != store.ActionSplit) {
		return badRequest("type of a SPLIT action cannot change")
	}
	if in.Notes.Set {
		dst.Notes = nil
		if !in.Notes.Null && in.Notes.V != "" {
			notes := in.Notes.V
			if utf8.RuneCountInString(notes) > maxNotesLen {
				return badRequest("notes is too long")
			}
			dst.Notes = &notes
		}
	}
	return nil
}

// strict decodes raw into v; unknown fields are an error.
func strict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return decodeError(err)
	}
	return nil
}

// wholeNumber reports whether v is a whole number from lo to hi. Numbers
// are read as float64: a fraction in an int field would put its value
// into the error of encoding/json.
func wholeNumber(v, lo, hi float64) bool {
	return v == math.Trunc(v) && v >= lo && v <= hi
}

// parseDetails reads the details of dst.Type (actionDetailsSchema of
// Stockkarte) from raw and sets them on dst, the others to nil. A NOTE
// keeps its content in the notes (actionNotes).
func parseDetails(raw json.RawMessage, dst *store.Action) error {
	var head struct {
		Type *string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return badRequest("details must be an object with a type")
	}
	if head.Type == nil {
		return badRequest("details.type is required")
	}
	if *head.Type != dst.Type {
		return badRequest("details.type must be the type of the action")
	}
	dst.Feeding, dst.Treatment, dst.Frames, dst.BoxConfiguration, dst.Maintenance, dst.StatusChange = nil, nil, nil, nil, nil, nil
	switch dst.Type {
	case store.ActionFeeding:
		var in feedingInput
		if err := strict(raw, &in); err != nil {
			return err
		}
		f, err := in.feeding()
		if err != nil {
			return err
		}
		dst.Feeding = &f
	case store.ActionTreatment:
		var in treatmentInput
		if err := strict(raw, &in); err != nil {
			return err
		}
		t, err := in.treatment()
		if err != nil {
			return err
		}
		dst.Treatment = &t
	case store.ActionFrame:
		var in struct {
			Type     string   `json:"type"`
			Quantity *float64 `json:"quantity"`
		}
		if err := strict(raw, &in); err != nil {
			return err
		}
		if in.Quantity == nil {
			return badRequest("details.quantity is required")
		}
		if !wholeNumber(*in.Quantity, -maxFrameDelta, maxFrameDelta) {
			return badRequest("details.quantity must be a whole number from -1000 to 1000")
		}
		n := int(*in.Quantity)
		dst.Frames = &n
	case store.ActionBoxConfiguration:
		c, err := parseBoxConfiguration(raw)
		if err != nil {
			return err
		}
		dst.BoxConfiguration = &c
	case store.ActionMaintenance:
		var in struct {
			Type      string  `json:"type"`
			Component *string `json:"component"`
			Status    *string `json:"status"`
		}
		if err := strict(raw, &in); err != nil {
			return err
		}
		if in.Component == nil || !slices.Contains(maintenanceComponents, *in.Component) {
			return badRequest("details.component must be one of " + strings.Join(maintenanceComponents, ", "))
		}
		if in.Status == nil || !slices.Contains(maintenanceStatuses, *in.Status) {
			return badRequest("details.status must be one of " + strings.Join(maintenanceStatuses, ", "))
		}
		dst.Maintenance = &store.Maintenance{Component: *in.Component, Status: *in.Status}
	case store.ActionNote:
		var in struct {
			Type    string  `json:"type"`
			Content *string `json:"content"`
		}
		if err := strict(raw, &in); err != nil {
			return err
		}
		if in.Content == nil || *in.Content == "" {
			return badRequest("details.content must not be empty")
		}
		if utf8.RuneCountInString(*in.Content) > maxNotesLen {
			return badRequest("details.content is too long")
		}
		dst.Notes = in.Content
	case store.ActionStatusChange:
		var in struct {
			Type       string  `json:"type"`
			FromStatus *string `json:"fromStatus"`
			ToStatus   *string `json:"toStatus"`
		}
		if err := strict(raw, &in); err != nil {
			return err
		}
		if in.ToStatus == nil || !slices.Contains(store.Statuses, *in.ToStatus) {
			return badRequest("details.toStatus must be one of " + strings.Join(store.Statuses, ", "))
		}
		if in.FromStatus != nil && !slices.Contains(store.Statuses, *in.FromStatus) {
			return badRequest("details.fromStatus must be one of " + strings.Join(store.Statuses, ", "))
		}
		dst.StatusChange = &store.StatusChange{From: in.FromStatus, To: *in.ToStatus}
	case store.ActionOther:
		var in struct {
			Type string `json:"type"`
		}
		if err := strict(raw, &in); err != nil {
			return err
		}
	}
	return nil
}

// parseBoxConfiguration reads boxConfigurationActionDetailsSchema.
func parseBoxConfiguration(raw json.RawMessage) (store.BoxConfiguration, error) {
	var in struct {
		Type          string   `json:"type"`
		BoxesAdded    *float64 `json:"boxesAdded"`
		BoxesRemoved  *float64 `json:"boxesRemoved"`
		FramesAdded   *float64 `json:"framesAdded"`
		FramesRemoved *float64 `json:"framesRemoved"`
		TotalBoxes    *float64 `json:"totalBoxes"`
		TotalFrames   *float64 `json:"totalFrames"`
		Boxes         *[]struct {
			Type       *string  `json:"type"`
			FrameCount *float64 `json:"frameCount"`
		} `json:"boxes"`
	}
	if err := strict(raw, &in); err != nil {
		return store.BoxConfiguration{}, err
	}
	var c store.BoxConfiguration
	for _, n := range []struct {
		field string
		v     *float64
		dst   *int
	}{
		{"boxesAdded", in.BoxesAdded, &c.BoxesAdded}, {"boxesRemoved", in.BoxesRemoved, &c.BoxesRemoved},
		{"framesAdded", in.FramesAdded, &c.FramesAdded}, {"framesRemoved", in.FramesRemoved, &c.FramesRemoved},
		{"totalBoxes", in.TotalBoxes, &c.TotalBoxes}, {"totalFrames", in.TotalFrames, &c.TotalFrames},
	} {
		if n.v == nil {
			return c, badRequest("details." + n.field + " is required")
		}
		if !wholeNumber(*n.v, 0, maxBoxConfigNumber) {
			return c, badRequest("details." + n.field + " must be a whole number from 0 to " + strconv.Itoa(maxBoxConfigNumber))
		}
		*n.dst = int(*n.v)
	}
	if in.Boxes == nil {
		return c, nil
	}
	if len(*in.Boxes) > maxBoxes {
		return c, badRequest("details.boxes has at most " + strconv.Itoa(maxBoxes) + " entries")
	}
	c.Boxes = []store.BoxSummary{}
	for i, b := range *in.Boxes {
		field := "details.boxes[" + strconv.Itoa(i) + "]."
		if b.Type == nil || !slices.Contains(boxTypes, *b.Type) {
			return c, badRequest(field + "type must be one of " + boxTypeList)
		}
		if b.FrameCount == nil || !wholeNumber(*b.FrameCount, 0, maxBoxNumber) {
			return c, badRequest(field + "frameCount must be a whole number from 0 to " + strconv.Itoa(maxBoxNumber))
		}
		c.Boxes = append(c.Boxes, store.BoxSummary{Type: *b.Type, FrameCount: int(*b.FrameCount)})
	}
	return c, nil
}

// inspectionActions validates the actions of an inspection: at most
// maxInspectionActions, each with a type.
func inspectionActions(list []actionInput) ([]store.Action, error) {
	if len(list) > maxInspectionActions {
		return nil, badRequest("an inspection has at most " + strconv.Itoa(maxInspectionActions) + " actions")
	}
	out := make([]store.Action, 0, len(list))
	for i, in := range list {
		field := "actions[" + strconv.Itoa(i) + "]."
		if !in.Type.Set {
			return nil, badRequest(field + "type is required")
		}
		var a store.Action
		if err := in.apply(&a); err != nil {
			return nil, badRequest(field + err.Error())
		}
		out = append(out, a)
	}
	return out, nil
}

// actionJSON is actionResponseSchema of Stockkarte. notes is left out when
// empty, as mapPrismaToDto has it; harvestId is set for a HARVEST.
type actionJSON struct {
	ID                string  `json:"id"`
	HiveID            string  `json:"hiveId"`
	InspectionID      *string `json:"inspectionId"`
	HarvestID         *string `json:"harvestId"`
	Date              string  `json:"date"`
	Type              string  `json:"type"`
	Notes             *string `json:"notes,omitempty"`
	Details           any     `json:"details"`
	CreatedByUserName *string `json:"createdByUserName"`
	// HarvestApiary is the apiary of the harvest of a HARVEST action,
	// with id and name null where the reader does not reach it.
	HarvestApiary *apiaryRefJSON `json:"harvestApiary,omitempty"`
}

type apiaryRefJSON struct {
	ID   *string `json:"id"`
	Name *string `json:"name"`
}

type frameJSON struct {
	Type     string `json:"type"`
	Quantity int    `json:"quantity"`
}

type boxConfigurationJSON struct {
	Type          string              `json:"type"`
	BoxesAdded    int                 `json:"boxesAdded"`
	BoxesRemoved  int                 `json:"boxesRemoved"`
	FramesAdded   int                 `json:"framesAdded"`
	FramesRemoved int                 `json:"framesRemoved"`
	TotalBoxes    int                 `json:"totalBoxes"`
	TotalFrames   int                 `json:"totalFrames"`
	Boxes         *[]store.BoxSummary `json:"boxes,omitempty"`
}

type maintenanceJSON struct {
	Type      string `json:"type"`
	Component string `json:"component"`
	Status    string `json:"status"`
}

type noteJSON struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

// harvestDetailsJSON is the honey of a HARVEST.
type harvestDetailsJSON struct {
	Type   string  `json:"type"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit"`
}

type otherJSON struct {
	Type string `json:"type"`
}

// statusChangeJSON leaves fromStatus out when it is not known, as
// mapPrismaToDto has it.
type statusChangeJSON struct {
	Type       string  `json:"type"`
	FromStatus *string `json:"fromStatus,omitempty"`
	ToStatus   string  `json:"toStatus"`
}

// splitJSON leaves counterpartHiveId out when the other hive is gone or
// out of reach of the reader.
type splitJSON struct {
	Type              string  `json:"type"`
	SplitID           string  `json:"splitId"`
	Role              string  `json:"role"`
	CounterpartHiveID *string `json:"counterpartHiveId,omitempty"`
	FramesMoved       int     `json:"framesMoved"`
	QueenDisposition  string  `json:"queenDisposition"`
}

// actionDetailsOut returns type and details of a as mapPrismaToDto has
// them: an action without its details shows as OTHER. With convert, a
// feeding or treatment in L or ml is shown in the unit of its size.
func actionDetailsOut(a store.Action, convert bool) (string, any) {
	switch {
	case a.Type == store.ActionFeeding && a.Feeding != nil:
		return a.Type, feedingOut(*a.Feeding, convert)
	case a.Type == store.ActionTreatment && a.Treatment != nil:
		return a.Type, treatmentOut(*a.Treatment, a.Date, convert)
	case a.Type == store.ActionFrame && a.Frames != nil:
		return a.Type, frameJSON{Type: a.Type, Quantity: *a.Frames}
	case a.Type == store.ActionBoxConfiguration && a.BoxConfiguration != nil:
		c := a.BoxConfiguration
		out := boxConfigurationJSON{
			Type: a.Type, BoxesAdded: c.BoxesAdded, BoxesRemoved: c.BoxesRemoved, FramesAdded: c.FramesAdded,
			FramesRemoved: c.FramesRemoved, TotalBoxes: c.TotalBoxes, TotalFrames: c.TotalFrames,
		}
		if c.Boxes != nil {
			out.Boxes = &c.Boxes
		}
		return a.Type, out
	case a.Type == store.ActionMaintenance && a.Maintenance != nil:
		return a.Type, maintenanceJSON{Type: a.Type, Component: a.Maintenance.Component, Status: a.Maintenance.Status}
	case a.Type == store.ActionStatusChange && a.StatusChange != nil:
		return a.Type, statusChangeJSON{Type: a.Type, FromStatus: a.StatusChange.From, ToStatus: a.StatusChange.To}
	case a.Type == store.ActionSplit && a.Split != nil:
		p := a.Split
		return a.Type, splitJSON{Type: a.Type, SplitID: p.SplitID, Role: p.Role, CounterpartHiveID: p.CounterpartHiveID,
			FramesMoved: p.FramesMoved, QueenDisposition: p.QueenDisposition}
	case a.Type == store.ActionHarvest && a.Harvest != nil:
		return a.Type, harvestDetailsJSON{Type: a.Type, Amount: a.Harvest.Amount, Unit: a.Harvest.Unit}
	case a.Type == store.ActionNote:
		content := ""
		if a.Notes != nil {
			content = *a.Notes
		}
		return a.Type, noteJSON{Type: a.Type, Content: content}
	}
	return store.ActionOther, otherJSON{Type: store.ActionOther}
}

func actionOut(a store.Action, au author) actionJSON {
	typ, details := actionDetailsOut(a, true)
	out := actionJSON{
		ID: a.ID, HiveID: a.HiveID, InspectionID: a.InspectionID, HarvestID: a.HarvestID, Date: store.FormatTime(a.Date), Type: typ, Notes: a.Notes,
		Details: details, CreatedByUserName: au.name(a.OwnerSub, a.CreatedBy),
	}
	if h := a.HarvestApiary; h != nil {
		out.HarvestApiary = &apiaryRefJSON{ID: h.ID, Name: h.Name}
	}
	return out
}

func actionsOut(list []store.Action, au author) []actionJSON {
	out := make([]actionJSON, 0, len(list))
	for _, a := range list {
		out = append(out, actionOut(a, au))
	}
	return out
}

// listActions is findAll of Stockkarte's actions.service.ts with the
// filters hiveId, type, startDate, endDate and the apiary as for
// inspections, newest first.
func (s *server) listActions(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var f store.ActionFilter
	var err error
	if f.ApiaryID, err = apiaryScope(r); err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	if hive := q.Get("hiveId"); hive != "" {
		if f.HiveID = strings.ToLower(hive); !store.IsUUID(f.HiveID) {
			s.fail(w, r, badRequest("hiveId must be a UUID"))
			return
		}
	}
	if typ := q.Get("type"); typ != "" {
		if !slices.Contains(store.ActionTypes, typ) {
			s.fail(w, r, badRequest("type must be one of "+strings.Join(store.ActionTypes, ", ")))
			return
		}
		f.Type = typ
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
	actor, au := s.reader(r, sess)
	list, err := s.Store.Actions(r.Context(), actor, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, actionsOut(list, au))
}

// createAction is POST /api/actions: an action of its own at a hive,
// dated now without date. Frames do not change the boxes. A repeat of a
// clientId with the same content is 200 with the same action, other
// content 409.
func (s *server) createAction(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in standaloneActionInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var a store.Action
	switch {
	case !in.HiveID.Set:
		s.fail(w, r, badRequest("hiveId is required"))
		return
	case !in.Type.Set:
		s.fail(w, r, badRequest("type is required"))
		return
	}
	hive, err := in.HiveID.value("hiveId")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a.HiveID = strings.ToLower(hive); !store.IsUUID(a.HiveID) {
		s.fail(w, r, badRequest("hiveId must be a UUID"))
		return
	}
	if err := applyDate(in.Date, &a); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := in.apply(&a); err != nil {
		s.fail(w, r, err)
		return
	}
	if a.ClientID, err = clientID(in.ClientID); err != nil {
		s.fail(w, r, err)
		return
	}
	actor, au := s.reader(r, sess)
	a, created, err := s.Store.CreateActionOnce(r.Context(), actor, a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, createdStatus(created), actionOut(a, au))
}

// applyDate sets the date of dst if in is given.
func applyDate(in opt[string], dst *store.Action) error {
	if !in.Set {
		return nil
	}
	date, err := in.value("date")
	if err != nil {
		return err
	}
	if dst.Date, err = parseDate(date); err != nil {
		return badRequest("date must be an ISO 8601 date-time")
	}
	return nil
}

// updateAction is PUT /api/actions/{id}: date, type, notes and details
// change, details replace the old ones. Frames of an action at an
// inspection follow to the brood boxes (store.UpdateAction). A SPLIT
// takes only date and notes; a HARVEST changes only with its harvest
// (409).
func (s *server) updateAction(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in actionUpdateInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	actor, au := s.reader(r, sess)
	a, err := s.Store.UpdateAction(r.Context(), actor, r.PathValue("id"), func(a *store.Action) error {
		if err := applyDate(in.Date, a); err != nil {
			return err
		}
		if a.Type == store.ActionSplit {
			return in.applySplit(a)
		}
		return in.apply(a)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, actionOut(a, au))
}

// deleteAction is DELETE /api/actions/{id} with the answer of Stockkarte.
// An unknown action or one out of reach is 404, where Stockkarte answers
// 403.
func (s *server) deleteAction(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteAction(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Action deleted successfully"})
}
