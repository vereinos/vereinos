package api

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// maxPosition bounds positionRow and positionCol.
const maxPosition = 1000

// hiveJSON is the hive of Stockkarte (hiveResponseSchema for the list,
// hiveDetailResponseSchema for one hive, updateHiveResponseSchema after a
// change) in one form. boxes is missing in a list without includeBoxes.
// parentHiveId and parentHive are only in the answer for one hive, and
// only there offspring is filled. What this module does not have yet
// comes empty: no alerts or photo.
type hiveJSON struct {
	ID                         string             `json:"id"`
	Name                       string             `json:"name"`
	ApiaryID                   string             `json:"apiaryId"`
	Status                     string             `json:"status"`
	Notes                      string             `json:"notes,omitempty"`
	InstallationDate           *string            `json:"installationDate,omitempty"`
	PositionRow                *int               `json:"positionRow,omitempty"`
	PositionCol                *int               `json:"positionCol,omitempty"`
	Settings                   store.HiveSettings `json:"settings"`
	InspectionType             string             `json:"inspectionType"`
	Boxes                      *[]boxJSON         `json:"boxes,omitempty"`
	Alerts                     []struct{}         `json:"alerts"`
	ActiveQueen                *activeQueenJSON   `json:"activeQueen"`
	HiveScore                  scoreJSON          `json:"hiveScore"`
	Offspring                  []hiveRefJSON      `json:"offspring"`
	LastInspectionDate         *string            `json:"lastInspectionDate,omitempty"`
	LastInspectionStrength     *float64           `json:"lastInspectionStrength"`
	LastInspectionTotalFrames  *float64           `json:"lastInspectionTotalFrames"`
	LastInspectionOverallScore *float64           `json:"lastInspectionOverallScore"`
	PreviousInspectionStrength *float64           `json:"previousInspectionStrength"`
	LastInspectionWarnings     []string           `json:"lastInspectionWarnings"`
	FeaturePhotoID             *string            `json:"featurePhotoId"`
	FeaturePhotoURL            *string            `json:"featurePhotoUrl"`
	UpdatedAt                  string             `json:"updatedAt"`
	// ParentHiveID and ParentHive are set for one hive, maybe null, and
	// missing in the list.
	ParentHiveID opt[string]      `json:"parentHiveId,omitzero"`
	ParentHive   opt[hiveRefJSON] `json:"parentHive,omitzero"`
}

// hiveRefJSON is hiveProvenanceRefSchema of Stockkarte.
type hiveRefJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func hiveOut(h store.Hive) hiveJSON {
	out := hiveJSON{
		ID: h.ID, Name: h.Name, ApiaryID: h.ApiaryID, Status: h.Status, Notes: h.Notes,
		PositionRow: h.PositionRow, PositionCol: h.PositionCol, Settings: h.Settings, InspectionType: h.InspectionType,
		Alerts: []struct{}{}, Offspring: []hiveRefJSON{}, LastInspectionWarnings: []string{},
		LastInspectionStrength: h.Last.Strength, LastInspectionTotalFrames: h.Last.TotalFrames,
		LastInspectionOverallScore: h.Last.Scores.Overall, PreviousInspectionStrength: h.Last.PreviousStrength,
		HiveScore: noScore(), UpdatedAt: store.FormatTime(h.UpdatedAt), ActiveQueen: activeQueenOut(h.ActiveQueen),
	}
	// The score is the one of the last completed inspection, none at a
	// subjective apiary; there the stored overall score still shows.
	if h.Last.Date != nil && h.InspectionType != store.InspectionSubjective {
		r := effectiveScore(h.Last.Scores, observationsOut(h.Last.Observations).metrics())
		out.HiveScore, out.LastInspectionOverallScore, out.LastInspectionWarnings = scoreOut(r), r.Overall, r.Warnings
	}
	if h.InstallationDate != nil {
		d := store.FormatTime(*h.InstallationDate)
		out.InstallationDate = &d
	}
	if h.Last.Date != nil {
		d := store.FormatTime(*h.Last.Date)
		out.LastInspectionDate = &d
	}
	if h.Boxes != nil {
		boxes := boxesOut(h.Boxes, true)
		out.Boxes = &boxes
	}
	// A mother out of reach of the reader does not show, not even its ID.
	if l := h.Lineage; l != nil {
		out.ParentHiveID, out.ParentHive = opt[string]{Set: true, Null: true}, opt[hiveRefJSON]{Set: true, Null: true}
		if p := l.Parent; p != nil {
			out.ParentHiveID.Null, out.ParentHiveID.V = false, p.ID
			out.ParentHive.Null, out.ParentHive.V = false, hiveRefJSON{ID: p.ID, Name: p.Name, Status: p.Status}
		}
		for _, c := range l.Offspring {
			out.Offspring = append(out.Offspring, hiveRefJSON{ID: c.ID, Name: c.Name, Status: c.Status})
		}
	}
	return out
}

// hiveInput is createHiveSchema (POST) and updateHiveSchema (PATCH).
type hiveInput struct {
	ID               opt[string]            `json:"id"`
	Name             opt[string]            `json:"name"`
	ApiaryID         opt[string]            `json:"apiaryId"`
	Notes            opt[string]            `json:"notes"`
	InstallationDate opt[string]            `json:"installationDate"`
	Status           opt[string]            `json:"status"`
	PositionRow      opt[int]               `json:"positionRow"`
	PositionCol      opt[int]               `json:"positionCol"`
	Settings         opt[hiveSettingsInput] `json:"settings"`
	Boxes            opt[[]boxInput]        `json:"boxes"`
	FeaturePhotoID   opt[string]            `json:"featurePhotoId"`
}

type hiveSettingsInput struct {
	AutumnFeeding *struct {
		StartMonth *int     `json:"startMonth"`
		EndMonth   *int     `json:"endMonth"`
		AmountKg   *float64 `json:"amountKg"`
	} `json:"autumnFeeding"`
	Inspection *struct {
		FrequencyDays   *int  `json:"frequencyDays"`
		CalendarEnabled *bool `json:"calendarEnabled"`
	} `json:"inspection"`
}

// defaultHiveSettings are the settings of a new hive without settings, as
// in Stockkarte.
func defaultHiveSettings() store.HiveSettings {
	return store.HiveSettings{
		AutumnFeeding: &store.AutumnFeeding{StartMonth: 8, EndMonth: 10, AmountKg: 12},
		Inspection:    &store.InspectionSettings{FrequencyDays: 7, CalendarEnabled: true},
	}
}

// settings validates in and fills missing values with the defaults of
// Stockkarte (zod .default()).
func (in hiveSettingsInput) settings() (store.HiveSettings, error) {
	var out store.HiveSettings
	def := defaultHiveSettings()
	if f := in.AutumnFeeding; f != nil {
		a := *def.AutumnFeeding
		if f.StartMonth != nil {
			a.StartMonth = *f.StartMonth
		}
		if f.EndMonth != nil {
			a.EndMonth = *f.EndMonth
		}
		if f.AmountKg != nil {
			a.AmountKg = *f.AmountKg
		}
		if a.StartMonth < 1 || a.StartMonth > 12 || a.EndMonth < 1 || a.EndMonth > 12 {
			return out, badRequest("settings.autumnFeeding: months must be between 1 and 12")
		}
		if !(a.AmountKg > 0 && a.AmountKg <= 1000) {
			return out, badRequest("settings.autumnFeeding.amountKg must be above 0 and at most 1000")
		}
		out.AutumnFeeding = &a
	}
	if i := in.Inspection; i != nil {
		s := *def.Inspection
		if i.FrequencyDays != nil {
			s.FrequencyDays = *i.FrequencyDays
		}
		if i.CalendarEnabled != nil {
			s.CalendarEnabled = *i.CalendarEnabled
		}
		if s.FrequencyDays < 1 || s.FrequencyDays > 365 {
			return out, badRequest("settings.inspection.frequencyDays must be between 1 and 365")
		}
		out.Inspection = &s
	}
	return out, nil
}

// apply validates in and copies its fields onto h. boxes are left to the
// caller: POST stores them, PATCH ignores them as Stockkarte does.
func (in hiveInput) apply(h *store.Hive) error {
	if in.Name.Set {
		name, err := in.Name.value("name")
		if err != nil {
			return err
		}
		if h.Name, err = text("name", name, maxNameLen, true); err != nil {
			return err
		}
	}
	if in.ApiaryID.Set {
		id, err := in.ApiaryID.value("apiaryId")
		if err != nil {
			return err
		}
		id = strings.ToLower(id)
		if !store.IsUUID(id) {
			return badRequest("apiaryId must be a UUID")
		}
		h.ApiaryID = id
	}
	if in.Notes.Set {
		h.Notes = ""
		if !in.Notes.Null {
			notes := in.Notes.V
			if utf8.RuneCountInString(notes) > maxNotesLen {
				return badRequest("notes is too long")
			}
			h.Notes = notes
		}
	}
	if in.InstallationDate.Set {
		h.InstallationDate = nil
		if !in.InstallationDate.Null {
			t, err := time.Parse(time.RFC3339Nano, in.InstallationDate.V)
			if err != nil || t.Year() < 1900 || t.Year() > 2200 {
				return badRequest("installationDate must be an ISO 8601 date-time")
			}
			h.InstallationDate = &t
		}
	}
	if in.Status.Set {
		status, err := in.Status.value("status")
		if err != nil {
			return err
		}
		if !slices.Contains(store.Statuses, status) {
			return badRequest("status must be one of " + strings.Join(store.Statuses, ", "))
		}
		h.Status = status
	}
	if err := position(in.PositionRow, "positionRow", &h.PositionRow); err != nil {
		return err
	}
	if err := position(in.PositionCol, "positionCol", &h.PositionCol); err != nil {
		return err
	}
	if in.Settings.Set {
		settings, err := in.Settings.value("settings")
		if err != nil {
			return err
		}
		if h.Settings, err = settings.settings(); err != nil {
			return err
		}
	}
	if in.FeaturePhotoID.Set && !in.FeaturePhotoID.Null {
		return badRequest("featurePhotoId: photos are not supported yet")
	}
	return nil
}

func position(in opt[int], field string, dst **int) error {
	if !in.Set {
		return nil
	}
	if in.Null {
		*dst = nil
		return nil
	}
	if in.V < 0 || in.V > maxPosition {
		return badRequest(field + " is out of range")
	}
	v := in.V
	*dst = &v
	return nil
}

// listHives is findAll of Stockkarte's hive.service.ts: the apiary from
// the header x-apiary-id or the query apiaryId ("all" or none: every
// apiary the caller reaches), then status if given, else only ACTIVE hives
// unless includeInactive; with includeInactive, includeArchived=false
// (default true) leaves out ARCHIVED ones.
func (s *server) listHives(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	q := r.URL.Query()
	apiary := r.Header.Get("X-Apiary-Id")
	if apiary == "" {
		apiary = q.Get("apiaryId")
	}
	if apiary == "all" {
		apiary = ""
	}
	f := store.HiveFilter{ApiaryID: strings.ToLower(apiary)}
	if f.ApiaryID != "" && !store.IsUUID(f.ApiaryID) {
		writeError(w, http.StatusNotFound, "Apiary not found or does not belong to the user")
		return
	}
	includeInactive := false
	switch q.Get("includeInactive") {
	case "", "false":
	case "true":
		includeInactive = true
	default:
		s.fail(w, r, badRequest("includeInactive must be true or false"))
		return
	}
	includeArchived := true
	switch q.Get("includeArchived") {
	case "", "true":
	case "false":
		includeArchived = false
	default:
		s.fail(w, r, badRequest("includeArchived must be true or false"))
		return
	}
	switch q.Get("includeBoxes") {
	case "", "false":
	case "true":
		f.WithBoxes = true
	default:
		s.fail(w, r, badRequest("includeBoxes must be true or false"))
		return
	}
	switch status := q.Get("status"); {
	case status != "":
		if !slices.Contains(store.Statuses, status) {
			s.fail(w, r, badRequest("status must be one of "+strings.Join(store.Statuses, ", ")))
			return
		}
		f.Status = status
	case !includeInactive:
		f.Status = store.StatusActive
	default:
		f.ExcludeArchived = !includeArchived
	}
	list, err := s.Store.Hives(r.Context(), s.actor(r, sess), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]hiveJSON, 0, len(list))
	for _, h := range list {
		out = append(out, hiveOut(h))
	}
	writeJSON(w, http.StatusOK, out)
}

// createHive answers like Stockkarte with id and status only. apiaryId is
// required here (in Stockkarte it may come from the header).
func (s *server) createHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in hiveInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case in.ID.Set:
		s.fail(w, r, badRequest("id must not be set"))
		return
	case !in.Name.Set:
		s.fail(w, r, badRequest("name is required"))
		return
	case !in.ApiaryID.Set:
		s.fail(w, r, badRequest("apiaryId is required"))
		return
	}
	h := store.Hive{Status: store.StatusActive, Settings: defaultHiveSettings()}
	if err := in.apply(&h); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Boxes.Set && !in.Boxes.Null {
		var err error
		if h.Boxes, err = parseBoxes(in.Boxes.V); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	h, err := s.Store.CreateHive(r.Context(), s.actor(r, sess), h)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}{h.ID, h.Status})
}

func (s *server) getHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	h, err := s.Store.Hive(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hiveOut(h))
}

// updateHive changes the fields given. id in the body (updateHiveSchema)
// must be the one of the path.
func (s *server) updateHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in hiveInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	id := r.PathValue("id")
	if in.ID.Set && (in.ID.Null || in.ID.V != id) {
		s.fail(w, r, badRequest("id does not match the path"))
		return
	}
	h, err := s.Store.UpdateHive(r.Context(), s.actor(r, sess), id, in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hiveOut(h))
}

// archiveHive is DELETE /api/hives/{id}: the hive stays, as ARCHIVED.
func (s *server) archiveHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	h, err := s.Store.UpdateHive(r.Context(), s.actor(r, sess), r.PathValue("id"), func(h *store.Hive) error {
		h.Status = store.StatusArchived
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hiveOut(h))
}

func (s *server) deleteHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteHive(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
