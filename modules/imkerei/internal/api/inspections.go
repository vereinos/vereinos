package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/modules/imkerei/internal/score"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of an inspection.
const (
	maxWeatherLen  = 50
	minTemperature = -50
	maxTemperature = 60
	maxScore       = 10
)

// observationsJSON is observationSchema of Stockkarte, in and out. Out,
// every value is there (null if not observed) and the lists only when
// they are not empty, as mapObservationsToDto has it.
type observationsJSON struct {
	Strength               *float64 `json:"strength"`
	UncappedBrood          *float64 `json:"uncappedBrood"`
	CappedBrood            *float64 `json:"cappedBrood"`
	HoneyStores            *float64 `json:"honeyStores"`
	PollenStores           *float64 `json:"pollenStores"`
	QueenCells             *float64 `json:"queenCells"`
	SwarmCells             *bool    `json:"swarmCells"`
	SupersedureCells       *bool    `json:"supersedureCells"`
	QueenSeen              *bool    `json:"queenSeen"`
	TotalFrames            *float64 `json:"totalFrames"`
	EggsFrames             *float64 `json:"eggsFrames"`
	UncappedBroodFrames    *float64 `json:"uncappedBroodFrames"`
	CappedBroodFrames      *float64 `json:"cappedBroodFrames"`
	DroneBroodFrames       *float64 `json:"droneBroodFrames"`
	PollenFrames           *float64 `json:"pollenFrames"`
	NectarFrames           *float64 `json:"nectarFrames"`
	HoneyFrames            *float64 `json:"honeyFrames"`
	EmptyFrames            *float64 `json:"emptyFrames"`
	BroodPattern           *string  `json:"broodPattern"`
	AdditionalObservations []string `json:"additionalObservations,omitempty"`
	ReminderObservations   []string `json:"reminderObservations,omitempty"`
}

// Upper bounds of the numbers: brood, stores and pollen are a scale, the
// rest are counts.
const (
	maxScale = 10
	maxCount = 1000
)

// numericObservations map the numbers to the observation types of
// Stockkarte (buildObservationRecords).
var numericObservations = []struct {
	field, typ string
	max        float64
	value      func(*observationsJSON) **float64
}{
	{"strength", "strength", maxCount, func(o *observationsJSON) **float64 { return &o.Strength }},
	{"cappedBrood", "capped_brood", maxScale, func(o *observationsJSON) **float64 { return &o.CappedBrood }},
	{"uncappedBrood", "uncapped_brood", maxScale, func(o *observationsJSON) **float64 { return &o.UncappedBrood }},
	{"honeyStores", "honey_stores", maxScale, func(o *observationsJSON) **float64 { return &o.HoneyStores }},
	{"pollenStores", "pollen_stores", maxScale, func(o *observationsJSON) **float64 { return &o.PollenStores }},
	{"queenCells", "queen_cells", maxCount, func(o *observationsJSON) **float64 { return &o.QueenCells }},
	{"totalFrames", "total_frames", maxCount, func(o *observationsJSON) **float64 { return &o.TotalFrames }},
	{"eggsFrames", "eggs_frames", maxCount, func(o *observationsJSON) **float64 { return &o.EggsFrames }},
	{"uncappedBroodFrames", "uncapped_brood_frames", maxCount, func(o *observationsJSON) **float64 { return &o.UncappedBroodFrames }},
	{"cappedBroodFrames", "capped_brood_frames", maxCount, func(o *observationsJSON) **float64 { return &o.CappedBroodFrames }},
	{"droneBroodFrames", "drone_brood_frames", maxCount, func(o *observationsJSON) **float64 { return &o.DroneBroodFrames }},
	{"pollenFrames", "pollen_frames", maxCount, func(o *observationsJSON) **float64 { return &o.PollenFrames }},
	{"nectarFrames", "nectar_frames", maxCount, func(o *observationsJSON) **float64 { return &o.NectarFrames }},
	{"honeyFrames", "honey_frames", maxCount, func(o *observationsJSON) **float64 { return &o.HoneyFrames }},
	{"emptyFrames", "empty_frames", maxCount, func(o *observationsJSON) **float64 { return &o.EmptyFrames }},
}

var flagObservations = []struct {
	typ   string
	value func(*observationsJSON) **bool
}{
	{"swarm_cells", func(o *observationsJSON) **bool { return &o.SwarmCells }},
	{"supersedure_cells", func(o *observationsJSON) **bool { return &o.SupersedureCells }},
	{"queen_seen", func(o *observationsJSON) **bool { return &o.QueenSeen }},
}

// The enums of observations.schema.ts.
var (
	broodPatterns          = []string{"solid", "spotty", "scattered", "patchy", "excellent", "poor"}
	additionalObservations = []string{"calm", "defensive", "aggressive", "nervous", "varroa_present", "small_hive_beetle",
		"wax_moths", "ants_present", "healthy", "active", "sluggish", "thriving"}
	reminderObservations = []string{"honey_bound", "overcrowded", "needs_super", "queen_issues", "requires_treatment",
		"low_stores", "prepare_for_winter"}
)

const (
	typeBroodPattern = "brood_pattern"
	prefixAdditional = "additional_"
	prefixReminder   = "reminder_"
)

// rows validates o and turns it into observation rows. The lists are
// stored once per value and come back in the order of their enum.
func (o observationsJSON) rows() ([]store.Observation, error) {
	var out []store.Observation
	for _, n := range numericObservations {
		v := *n.value(&o)
		if v == nil {
			continue
		}
		if *v != math.Trunc(*v) || *v < 0 || *v > n.max {
			return nil, badRequest("observations." + n.field + " must be a whole number from 0 to " + formatNumber(n.max))
		}
		out = append(out, store.Observation{Type: n.typ, Number: v})
	}
	for _, f := range flagObservations {
		if v := *f.value(&o); v != nil {
			out = append(out, store.Observation{Type: f.typ, Flag: v})
		}
	}
	if o.BroodPattern != nil {
		if !slices.Contains(broodPatterns, *o.BroodPattern) {
			return nil, badRequest("observations.broodPattern must be one of " + strings.Join(broodPatterns, ", "))
		}
		out = append(out, store.Observation{Type: typeBroodPattern, Text: o.BroodPattern})
	}
	for _, list := range []struct {
		field, prefix string
		given, enum   []string
	}{
		{"additionalObservations", prefixAdditional, o.AdditionalObservations, additionalObservations},
		{"reminderObservations", prefixReminder, o.ReminderObservations, reminderObservations},
	} {
		for _, v := range list.given {
			if !slices.Contains(list.enum, v) {
				return nil, badRequest("observations." + list.field + " may only hold " + strings.Join(list.enum, ", "))
			}
		}
		yes := true
		for _, v := range list.enum {
			if slices.Contains(list.given, v) {
				out = append(out, store.Observation{Type: list.prefix + v, Flag: &yes})
			}
		}
	}
	return out, nil
}

func formatNumber(f float64) string {
	b, _ := json.Marshal(f) // a finite float always marshals
	return string(b)
}

// observationsOut is mapObservationsToDto of Stockkarte. Unknown types are
// left out.
func observationsOut(rows []store.Observation) observationsJSON {
	byType := make(map[string]store.Observation, len(rows))
	for _, r := range rows {
		byType[r.Type] = r
	}
	var o observationsJSON
	for _, n := range numericObservations {
		*n.value(&o) = byType[n.typ].Number
	}
	for _, f := range flagObservations {
		*f.value(&o) = byType[f.typ].Flag
	}
	o.BroodPattern = byType[typeBroodPattern].Text
	set := func(prefix string, enum []string) []string {
		var out []string
		for _, v := range enum {
			if r, ok := byType[prefix+v]; ok && r.Flag != nil && *r.Flag {
				out = append(out, v)
			}
		}
		return out
	}
	o.AdditionalObservations = set(prefixAdditional, additionalObservations)
	o.ReminderObservations = set(prefixReminder, reminderObservations)
	return o
}

// scoreInput is scoreOverrideSchema; a missing score counts as null.
type scoreInput struct {
	OverallScore    *float64 `json:"overallScore"`
	PopulationScore *float64 `json:"populationScore"`
	StoresScore     *float64 `json:"storesScore"`
	QueenScore      *float64 `json:"queenScore"`
}

func (in scoreInput) scores() (store.Scores, error) {
	for _, v := range []*float64{in.OverallScore, in.PopulationScore, in.StoresScore, in.QueenScore} {
		if v != nil && (*v < 0 || *v > maxScore) {
			return store.Scores{}, badRequest("score values must be from 0 to 10")
		}
	}
	return store.Scores{Overall: in.OverallScore, Population: in.PopulationScore, Stores: in.StoresScore, Queen: in.QueenScore}, nil
}

// scoreJSON is scoreSchema of Stockkarte, also hiveScore of a hive.
type scoreJSON struct {
	OverallScore    *float64 `json:"overallScore"`
	PopulationScore *float64 `json:"populationScore"`
	StoresScore     *float64 `json:"storesScore"`
	QueenScore      *float64 `json:"queenScore"`
	Warnings        []string `json:"warnings"`
	Confidence      float64  `json:"confidence"`
}

// noScore is the score of nothing observed and stored, the default
// hiveScore of Stockkarte.
func noScore() scoreJSON {
	return scoreOut(score.Calculate(score.Metrics{}))
}

func scoreOut(r score.Result) scoreJSON {
	return scoreJSON{
		OverallScore: r.Overall, PopulationScore: r.Population, StoresScore: r.Stores, QueenScore: r.Queen,
		Warnings: r.Warnings, Confidence: r.Confidence,
	}
}

// effectiveScore is the score of an inspection: the scores stored by hand
// before those calculated from its observations m.
func effectiveScore(stored store.Scores, m score.Metrics) score.Result {
	return score.Effective([4]*float64{stored.Overall, stored.Population, stored.Stores, stored.Queen}, m)
}

// metrics are the observations that count for the score.
func (o observationsJSON) metrics() score.Metrics {
	return score.Metrics{
		Strength: o.Strength, CappedBrood: o.CappedBrood, UncappedBrood: o.UncappedBrood, HoneyStores: o.HoneyStores,
		PollenStores: o.PollenStores, QueenCells: o.QueenCells,
		SwarmCells: o.SwarmCells, SupersedureCells: o.SupersedureCells, QueenSeen: o.QueenSeen,
		TotalFrames: o.TotalFrames, EggsFrames: o.EggsFrames, UncappedBroodFrames: o.UncappedBroodFrames,
		CappedBroodFrames: o.CappedBroodFrames, PollenFrames: o.PollenFrames, NectarFrames: o.NectarFrames, HoneyFrames: o.HoneyFrames,
	}
}

// inspectionJSON is inspectionResponseSchema of Stockkarte, with the
// actions oldest first.
type inspectionJSON struct {
	ID                string           `json:"id"`
	HiveID            string           `json:"hiveId"`
	Date              string           `json:"date"`
	IsAllDay          bool             `json:"isAllDay"`
	Temperature       *float64         `json:"temperature"`
	WeatherConditions *string          `json:"weatherConditions"`
	Notes             *string          `json:"notes"`
	Observations      observationsJSON `json:"observations"`
	Status            string           `json:"status"`
	Score             *scoreJSON       `json:"score,omitempty"`
	Actions           []actionJSON     `json:"actions"`
	CreatedByUserName *string          `json:"createdByUserName"`
	UpdatedAt         string           `json:"updatedAt"`
}

// author is who reads inspections: the subject and name of the session
// and the directory, for the names of other creators.
type author struct {
	sess *session.Session
	snap *directory.Snapshot
}

// name returns the display name of subject by for a record at an apiary
// of owner: from the session for the reader, from the directory for
// others, nil if it is not known now. A helper shows only at the apiaries
// of the hosts he helps (directory.Snapshot.NameFor).
func (a author) name(owner string, by *string) *string {
	switch {
	case by == nil:
		return nil
	case *by == a.sess.Sub && a.sess.Name != "":
		return &a.sess.Name
	}
	if name, ok := a.snap.NameFor(owner, *by); ok {
		return &name
	}
	return nil
}

func inspectionOut(in store.Inspection, a author) inspectionJSON {
	out := inspectionJSON{
		ID: in.ID, HiveID: in.HiveID, Date: store.FormatTime(in.Date), IsAllDay: in.IsAllDay, Temperature: in.Temperature,
		WeatherConditions: in.WeatherConditions, Notes: in.Notes, Observations: observationsOut(in.Observations),
		Status: in.Status, Actions: actionsOut(in.Actions, a), CreatedByUserName: a.name(in.OwnerSub, in.CreatedBy),
		UpdatedAt: store.FormatTime(in.UpdatedAt),
	}
	if in.InspectionType != store.InspectionSubjective {
		sc := scoreOut(effectiveScore(in.Scores, out.Observations.metrics()))
		out.Score = &sc
	}
	return out
}

// inspectionInput is createInspectionSchema (POST) and
// updateInspectionSchema (PATCH).
type inspectionInput struct {
	ID                opt[string]            `json:"id"`
	HiveID            opt[string]            `json:"hiveId"`
	Date              opt[string]            `json:"date"`
	IsAllDay          opt[bool]              `json:"isAllDay"`
	Temperature       opt[float64]           `json:"temperature"`
	WeatherConditions opt[string]            `json:"weatherConditions"`
	Notes             opt[string]            `json:"notes"`
	Observations      opt[observationsJSON]  `json:"observations"`
	Actions           opt[[]actionInput]     `json:"actions"`
	Weights           opt[[]json.RawMessage] `json:"weights"`
	Status            opt[string]            `json:"status"`
	Score             opt[scoreInput]        `json:"score"`
}

// apply validates in and copies its fields onto dst; id is left to the
// caller. actions replace all actions of the inspection. Errors name
// fields, never values: notes may hold anything.
func (in inspectionInput) apply(dst *store.Inspection) error {
	if in.Actions.Set {
		list, err := in.Actions.value("actions")
		if err != nil {
			return err
		}
		if dst.Actions, err = inspectionActions(list); err != nil {
			return err
		}
	}
	if in.Weights.Set && len(in.Weights.V) > 0 {
		return badRequest("weights are not supported yet")
	}
	if in.HiveID.Set {
		id, err := in.HiveID.value("hiveId")
		if err != nil {
			return err
		}
		if dst.HiveID = strings.ToLower(id); !store.IsUUID(dst.HiveID) {
			return badRequest("hiveId must be a UUID")
		}
	}
	if in.Date.Set {
		date, err := in.Date.value("date")
		if err != nil {
			return err
		}
		if dst.Date, err = parseDate(date); err != nil {
			return badRequest("date must be an ISO 8601 date-time")
		}
	}
	if in.IsAllDay.Set {
		allDay, err := in.IsAllDay.value("isAllDay")
		if err != nil {
			return err
		}
		dst.IsAllDay = allDay
	}
	if in.Temperature.Set {
		dst.Temperature = nil
		if !in.Temperature.Null {
			t := in.Temperature.V
			if t < minTemperature || t > maxTemperature {
				return badRequest("temperature must be from -50 to 60")
			}
			dst.Temperature = &t
		}
	}
	if in.WeatherConditions.Set {
		dst.WeatherConditions = nil
		if !in.WeatherConditions.Null {
			w := in.WeatherConditions.V
			if utf8.RuneCountInString(w) > maxWeatherLen {
				return badRequest("weatherConditions is too long")
			}
			dst.WeatherConditions = &w
		}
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
	if in.Observations.Set {
		obs, err := in.Observations.value("observations")
		if err != nil {
			return err
		}
		if dst.Observations, err = obs.rows(); err != nil {
			return err
		}
		// New observations without a score drop the scores set by hand,
		// as getScoreData of Stockkarte does: the score is calculated
		// again. A subjective apiary has no calculated score to go back to.
		if !in.Score.Set && dst.InspectionType != store.InspectionSubjective {
			dst.Scores = store.Scores{}
		}
	}
	if in.Status.Set {
		status, err := in.Status.value("status")
		if err != nil {
			return err
		}
		if !slices.Contains(store.InspectionStatuses, status) {
			return badRequest("status must be one of " + strings.Join(store.InspectionStatuses, ", "))
		}
		dst.Status = status
	}
	if in.Score.Set {
		score, err := in.Score.value("score")
		if err != nil {
			return err
		}
		if dst.Scores, err = score.scores(); err != nil {
			return err
		}
	}
	return nil
}

// reader returns the actor and the author names of the session; shares
// count only while the directory is fresh.
func (s *server) reader(r *http.Request, sess *session.Session) (store.Actor, author) {
	snap, fresh := s.Directory.Current(r.Context())
	if !fresh {
		snap = nil
	}
	return actorOf(r, sess, fresh), author{sess: sess, snap: snap}
}

// apiaryScope is the apiary of a list: the header x-apiary-id, else the
// query apiaryId; "all" or none is every apiary. A value that is no UUID
// cannot be reached (404).
func apiaryScope(r *http.Request) (string, error) {
	apiary := r.Header.Get("X-Apiary-Id")
	if apiary == "" {
		apiary = r.URL.Query().Get("apiaryId")
	}
	if apiary == "all" {
		return "", nil
	}
	apiary = strings.ToLower(apiary)
	if apiary != "" && !store.IsUUID(apiary) {
		return "", store.ErrNotFound
	}
	return apiary, nil
}

func (s *server) writeInspections(w http.ResponseWriter, list []store.Inspection, a author) {
	out := make([]inspectionJSON, 0, len(list))
	for _, in := range list {
		out = append(out, inspectionOut(in, a))
	}
	writeJSON(w, http.StatusOK, out)
}

// listInspections is findAll of Stockkarte's inspections.service.ts with
// the filters hiveId, startDate, endDate, status and the apiary as for
// hives, newest first.
func (s *server) listInspections(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var f store.InspectionFilter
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
	if status := q.Get("status"); status != "" {
		if !slices.Contains(store.InspectionStatuses, status) {
			s.fail(w, r, badRequest("status must be one of "+strings.Join(store.InspectionStatuses, ", ")))
			return
		}
		f.Status = status
	}
	actor, a := s.reader(r, sess)
	list, err := s.Store.Inspections(r.Context(), actor, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeInspections(w, list, a)
}

// dueInspections is GET /api/inspections/status/overdue and
// …/due-today, oldest first.
func (s *server) dueInspections(due store.Due) func(http.ResponseWriter, *http.Request, *session.Session) {
	return func(w http.ResponseWriter, r *http.Request, sess *session.Session) {
		apiary, err := apiaryScope(r)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		actor, a := s.reader(r, sess)
		list, err := s.Store.Inspections(r.Context(), actor, store.InspectionFilter{ApiaryID: apiary, Due: due})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.writeInspections(w, list, a)
	}
}

// getInspection answers 404 for an unknown inspection or one out of
// reach, where Stockkarte answers null.
func (s *server) getInspection(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	actor, a := s.reader(r, sess)
	in, err := s.Store.Inspection(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inspectionOut(in, a))
}

// createdInspectionJSON is the answer to the creation of an inspection.
type createdInspectionJSON struct {
	ID     string `json:"id"`
	HiveID string `json:"hiveId"`
	Status string `json:"status"`
	Date   string `json:"date"`
}

func createdInspectionOut(in store.Inspection) createdInspectionJSON {
	return createdInspectionJSON{in.ID, in.HiveID, in.Status, store.FormatTime(in.Date)}
}

// newInspection reads and validates the body of POST /api/inspections
// (createInspectionSchema). An id of the client must be a UUID.
func newInspection(r *http.Request) (store.Inspection, error) {
	var in inspectionInput
	if err := decode(r, &in); err != nil {
		return store.Inspection{}, err
	}
	switch {
	case !in.HiveID.Set:
		return store.Inspection{}, badRequest("hiveId is required")
	case !in.Date.Set:
		return store.Inspection{}, badRequest("date is required")
	}
	insp := store.Inspection{IsAllDay: true}
	if in.ID.Set {
		id, err := in.ID.value("id")
		if err != nil {
			return store.Inspection{}, err
		}
		if insp.ID = strings.ToLower(id); !store.IsUUID(insp.ID) {
			return store.Inspection{}, badRequest("id must be a UUID")
		}
	}
	if err := in.apply(&insp); err != nil {
		return store.Inspection{}, err
	}
	return insp, nil
}

// createInspection answers 201 with id, hiveId, status and date. An id of
// the client must be a UUID that is not taken (409); a repeat by the same
// person for the same hive answers 200 with the stored inspection, so that
// a client can send a request again after a lost answer.
func (s *server) createInspection(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	insp, err := newInspection(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	insp, err = s.Store.CreateInspection(r.Context(), s.actor(r, sess), insp)
	switch {
	case errors.Is(err, store.ErrReplay):
		writeJSON(w, http.StatusOK, createdInspectionOut(insp))
	case err != nil:
		s.fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, createdInspectionOut(insp))
	}
}

// inspectionPatch is the body of PATCH /api/inspections/{id}: the fields
// of updateInspectionSchema and two preconditions for changes sent again
// after a time without network: ifOpen for a plan, ifUpdatedAt for an
// edit based on the inspection as it was at that time.
type inspectionPatch struct {
	inspectionInput
	IfOpen      opt[bool]   `json:"ifOpen"`
	IfUpdatedAt opt[string] `json:"ifUpdatedAt"`
}

// change returns the change of the patch. With ifOpen an inspection that
// is no longer planned stays: a patch that leaves it as it is (the repeat
// of a cancel, or of a planned inspection recorded offline) is a repeat
// (ErrUnchanged), any other one a conflict (ErrNotPlanned). With ifUpdatedAt an inspection changed since
// then stays: a patch that leaves it as it is is a repeat (ErrUnchanged),
// any other one a conflict (ErrChanged).
func (p inspectionPatch) change() (func(*store.Inspection) error, error) {
	ifOpen, err := p.IfOpen.value("ifOpen")
	if err != nil {
		return nil, err
	}
	var base *time.Time
	if p.IfUpdatedAt.Set {
		v, err := p.IfUpdatedAt.value("ifUpdatedAt")
		if err != nil {
			return nil, err
		}
		t, err := parseDate(v)
		if err != nil {
			return nil, badRequest("ifUpdatedAt must be an ISO 8601 date-time")
		}
		base = &t
	}
	if !ifOpen && base == nil {
		return p.apply, nil
	}
	return func(dst *store.Inspection) error {
		was := *dst
		if err := p.apply(dst); err != nil {
			return err
		}
		if ifOpen && !store.IsPlanned(was.Status) {
			// Same status and date are not enough: an inspection completed
			// elsewhere on the same day would swallow one recorded offline.
			if store.SameInspection(was, *dst) {
				return store.ErrUnchanged
			}
			return store.ErrNotPlanned
		}
		if base != nil && !base.Equal(was.UpdatedAt) {
			if store.SameInspection(was, *dst) {
				return store.ErrUnchanged
			}
			return store.ErrChanged
		}
		return nil
	}, nil
}

// updateInspection changes the fields given; observations and notes
// replace the old ones. id in the body must be the one of the path.
// Access is checked before ifOpen and ifUpdatedAt, so a conflict tells
// nothing to those without it.
func (s *server) updateInspection(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in inspectionPatch
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	id := r.PathValue("id")
	if in.ID.Set && (in.ID.Null || in.ID.V != id) {
		s.fail(w, r, badRequest("id does not match the path"))
		return
	}
	change, err := in.change()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	insp, err := s.Store.UpdateInspection(r.Context(), s.actor(r, sess), id, change)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		ID        string `json:"id"`
		HiveID    string `json:"hiveId"`
		Status    string `json:"status"`
		Date      string `json:"date"`
		IsAllDay  bool   `json:"isAllDay"`
		UpdatedAt string `json:"updatedAt"`
	}{insp.ID, insp.HiveID, insp.Status, store.FormatTime(insp.Date), insp.IsAllDay, store.FormatTime(insp.UpdatedAt)})
}

// deleteInspection answers with the text of Stockkarte. With
// revertFrames=true the frames of its actions are taken back from the
// brood boxes, else the boxes stay. Two queries come from the offline
// queue: ifUpdatedAt keeps an inspection changed since then (409), and
// commandId, a UUID, makes the repeat of a delete succeed again.
func (s *server) deleteInspection(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id := r.PathValue("id")
	q := r.URL.Query()
	o := store.DeleteOptions{RevertFrames: q.Get("revertFrames") == "true"}
	if q.Has("ifUpdatedAt") {
		t, err := parseDate(q.Get("ifUpdatedAt"))
		if err != nil {
			s.fail(w, r, badRequest("ifUpdatedAt must be an ISO 8601 date-time"))
			return
		}
		o.IfUpdatedAt = &t
	}
	if q.Has("commandId") {
		command, err := uuidField("commandId", q.Get("commandId"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		o.CommandID = command
	}
	if err := s.Store.DeleteInspection(r.Context(), s.actor(r, sess), id, o); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("Inspection #" + id + " has been successfully removed"))
}
