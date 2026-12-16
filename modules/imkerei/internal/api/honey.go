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

// Limits of honey (honey.schema.ts of Stockkarte; the note of a
// confirmation is the module's).
const (
	maxLotQuantityKg   = 100000
	maxContainerLen    = 60
	maxLotNotesLen     = 2000
	maxAckNoteLen      = 500
	maxJarTypeNameLen  = 60
	minFillWeightG     = 10
	maxFillWeightG     = 40000
	maxPartQuantity    = 1000
	maxJarCount        = 10000
	maxFillingNoteLen  = 1000
	lotNumberFieldHint = "lotNumber must have 1 to 40 characters: letters, digits, - / . _ and spaces, starting with a letter or digit"
)

// lotInput is createHoneyLotSchema and updateHoneyLotSchema of
// Stockkarte; closed only for PATCH.
type lotInput struct {
	LotNumber    opt[string]   `json:"lotNumber"`
	HoneyType    opt[string]   `json:"honeyType"`
	HarvestDate  opt[string]   `json:"harvestDate"`
	QuantityKg   opt[float64]  `json:"quantityKg"`
	Container    opt[string]   `json:"container"`
	WaterContent opt[float64]  `json:"waterContent"`
	Notes        opt[string]   `json:"notes"`
	HarvestIDs   opt[[]string] `json:"harvestIds"`
	Closed       opt[bool]     `json:"closed"`
}

// lotNumber validates a lot number: trimmed, of the form of
// store.ValidLotNumber.
func lotNumber(v string) (string, error) {
	v = strings.TrimSpace(v)
	if !store.ValidLotNumber(v) {
		return "", badRequest(lotNumberFieldHint)
	}
	return v, nil
}

// honeyType validates a honey type: 1 to maxHoneyTypeLen characters
// without control characters.
func honeyType(field, v string) (string, error) {
	s, err := keeperValue(field, &v, maxHoneyTypeLen, false)
	if err != nil {
		return "", err
	}
	if s == nil {
		return "", badRequest(field + " is required")
	}
	return *s, nil
}

// apply validates the fields of in that are set and copies them onto
// dst. Errors name fields, never values.
func (in lotInput) apply(dst *store.HoneyLot) error {
	if in.LotNumber.Set {
		v, err := in.LotNumber.value("lotNumber")
		if err != nil {
			return err
		}
		if dst.LotNumber, err = lotNumber(v); err != nil {
			return err
		}
	}
	if in.HoneyType.Set {
		v, err := in.HoneyType.value("honeyType")
		if err != nil {
			return err
		}
		if dst.HoneyType, err = honeyType("honeyType", v); err != nil {
			return err
		}
	}
	if in.HarvestDate.Set {
		v, err := in.HarvestDate.value("harvestDate")
		if err != nil {
			return err
		}
		if dst.HarvestDate, err = parseDate(v); err != nil {
			return badRequest("harvestDate must be an ISO 8601 date-time")
		}
	}
	if in.QuantityKg.Set {
		q := in.QuantityKg.V
		if in.QuantityKg.Null || !(q > 0) || q > maxLotQuantityKg {
			return badRequest("quantityKg must be more than 0 and at most " + strconv.Itoa(maxLotQuantityKg))
		}
		dst.QuantityKg = q
	}
	for _, f := range []struct {
		name      string
		in        opt[string]
		dst       **string
		max       int
		multiline bool
	}{
		{"container", in.Container, &dst.Container, maxContainerLen, false},
		{"notes", in.Notes, &dst.Notes, maxLotNotesLen, true},
	} {
		if !f.in.Set {
			continue
		}
		s, err := keeperValue(f.name, optValue(f.in), f.max, f.multiline)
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
	if in.Closed.Set {
		v, err := in.Closed.value("closed")
		if err != nil {
			return err
		}
		dst.Closed = v
	}
	return nil
}

// harvestIDs validates harvestIds: at most store.MaxLotHarvests UUIDs.
func (in lotInput) harvestIDs() ([]string, error) {
	list, err := in.HarvestIDs.value("harvestIds")
	if err != nil {
		return nil, err
	}
	if len(list) > store.MaxLotHarvests {
		return nil, badRequest("harvestIds must have at most " + strconv.Itoa(store.MaxLotHarvests) + " entries")
	}
	out := make([]string, 0, len(list))
	for i, id := range list {
		id, err := uuidField("harvestIds["+strconv.Itoa(i)+"]", id)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

type lotHarvestJSON struct {
	ID              string   `json:"id"`
	Date            string   `json:"date"`
	ApiaryID        string   `json:"apiaryId"`
	ApiaryName      string   `json:"apiaryName"`
	TotalWeight     *float64 `json:"totalWeight"`
	TotalWeightUnit string   `json:"totalWeightUnit"`
}

type lotHiveJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// withdrawalAckJSON is the confirmation of the withdrawal conflicts (E1);
// instead of the subject it tells whether the reader confirmed.
type withdrawalAckJSON struct {
	ConfirmedAt     string `json:"confirmedAt"`
	Note            string `json:"note"`
	ConfirmedBySelf bool   `json:"confirmedBySelf"`
}

// fillingJSON is honeyFillingResponseSchema of Stockkarte.
type fillingJSON struct {
	ID            string  `json:"id"`
	LotID         string  `json:"lotId"`
	JarTypeID     string  `json:"jarTypeId"`
	JarTypeName   string  `json:"jarTypeName"`
	FillWeightG   int     `json:"fillWeightG"`
	ProductItemID string  `json:"productItemId"`
	Date          string  `json:"date"`
	JarCount      int     `json:"jarCount"`
	HoneyKg       float64 `json:"honeyKg"`
	BestBefore    string  `json:"bestBefore"`
	Note          *string `json:"note"`
	CreatedAt     string  `json:"createdAt"`
}

// honeyLotJSON is honeyLotResponseSchema of Stockkarte with the rating of
// the water content and the confirmation of the withdrawal conflicts:
// needsWithdrawalAck tells that jars are filled only after one.
type honeyLotJSON struct {
	ID                  string                   `json:"id"`
	LotNumber           string                   `json:"lotNumber"`
	HoneyType           string                   `json:"honeyType"`
	HarvestDate         string                   `json:"harvestDate"`
	QuantityKg          float64                  `json:"quantityKg"`
	FilledKg            float64                  `json:"filledKg"`
	RemainingKg         float64                  `json:"remainingKg"`
	Container           *string                  `json:"container"`
	WaterContent        *float64                 `json:"waterContent"`
	WaterContentRating  *string                  `json:"waterContentRating"`
	Notes               *string                  `json:"notes"`
	Closed              bool                     `json:"closed"`
	Harvests            []lotHarvestJSON         `json:"harvests"`
	Hives               []lotHiveJSON            `json:"hives"`
	WithdrawalConflicts []withdrawalConflictJSON `json:"withdrawalConflicts"`
	WithdrawalAck       *withdrawalAckJSON       `json:"withdrawalAck"`
	NeedsWithdrawalAck  bool                     `json:"needsWithdrawalAck"`
	Fillings            []fillingJSON            `json:"fillings"`
	CreatedAt           string                   `json:"createdAt"`
	UpdatedAt           string                   `json:"updatedAt"`
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

func fillingOut(f store.HoneyFilling) fillingJSON {
	return fillingJSON{
		ID: f.ID, LotID: f.LotID, JarTypeID: f.JarTypeID, JarTypeName: f.JarTypeName, FillWeightG: f.FillWeightG,
		ProductItemID: f.ProductItemID, Date: store.FormatTime(f.Date), JarCount: f.JarCount, HoneyKg: f.HoneyKg,
		BestBefore: store.FormatTime(f.BestBefore), Note: f.Note, CreatedAt: store.FormatTime(f.CreatedAt),
	}
}

func honeyLotOut(l store.HoneyLot, sub string) honeyLotJSON {
	filled := l.FilledKg()
	out := honeyLotJSON{
		ID: l.ID, LotNumber: l.LotNumber, HoneyType: l.HoneyType, HarvestDate: store.FormatTime(l.HarvestDate), QuantityKg: l.QuantityKg,
		FilledKg: round3(filled), RemainingKg: round3(l.QuantityKg - filled), Container: l.Container, WaterContent: l.WaterContent,
		Notes: l.Notes, Closed: l.Closed, Harvests: make([]lotHarvestJSON, 0, len(l.Harvests)), Hives: []lotHiveJSON{},
		WithdrawalConflicts: conflictsOut(l.Conflicts), NeedsWithdrawalAck: l.NeedsAck(), Fillings: make([]fillingJSON, 0, len(l.Fillings)),
		CreatedAt: store.FormatTime(l.CreatedAt), UpdatedAt: store.FormatTime(l.UpdatedAt),
	}
	if l.WaterContent != nil {
		r := store.RateWaterContent(*l.WaterContent, l.HoneyType)
		out.WaterContentRating = &r
	}
	seen := map[string]bool{}
	for _, h := range l.Harvests {
		out.Harvests = append(out.Harvests, lotHarvestJSON{
			ID: h.ID, Date: store.FormatTime(h.Date), ApiaryID: h.ApiaryID, ApiaryName: h.ApiaryName, TotalWeight: h.TotalWeight,
			TotalWeightUnit: h.TotalWeightUnit,
		})
		for _, hh := range h.Hives {
			if hh.HiveID != nil && !seen[*hh.HiveID] {
				seen[*hh.HiveID] = true
				out.Hives = append(out.Hives, lotHiveJSON{ID: *hh.HiveID, Name: hh.HiveName})
			}
		}
	}
	if l.Ack != nil {
		out.WithdrawalAck = &withdrawalAckJSON{
			ConfirmedAt: store.FormatTime(l.Ack.At), Note: l.Ack.Note, ConfirmedBySelf: l.Ack.BySub != nil && *l.Ack.BySub == sub,
		}
	}
	for _, f := range l.Fillings {
		out.Fillings = append(out.Fillings, fillingOut(f))
	}
	return out
}

// listHoneyLots is GET /api/honey/lots: open lots, closed ones too with
// ?includeClosed=true; ?lotNumber= finds the lot of a lot number of
// finished goods, closed or not.
func (s *server) listHoneyLots(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var f store.HoneyLotFilter
	q := r.URL.Query()
	switch q.Get("includeClosed") {
	case "", "false":
	case "true":
		f.IncludeClosed = true
	default:
		s.fail(w, r, badRequest("includeClosed must be true or false"))
		return
	}
	if v := q.Get("lotNumber"); v != "" {
		n, err := lotNumber(v)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		f.LotNumber = n
	}
	list, err := s.Store.HoneyLots(r.Context(), s.actor(r, sess), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]honeyLotJSON, 0, len(list))
	for _, l := range list {
		out = append(out, honeyLotOut(l, sess.Sub))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getHoneyLot(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	l, err := s.Store.HoneyLot(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, honeyLotOut(l, sess.Sub))
}

// createHoneyLot is POST /api/honey/lots: a lot from completed harvests of
// one's own apiaries.
func (s *server) createHoneyLot(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in lotInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, f := range []struct {
		name string
		set  bool
	}{{"lotNumber", in.LotNumber.Set}, {"honeyType", in.HoneyType.Set}, {"harvestDate", in.HarvestDate.Set}, {"quantityKg", in.QuantityKg.Set}} {
		if !f.set {
			s.fail(w, r, badRequest(f.name+" is required"))
			return
		}
	}
	if in.Closed.Set {
		s.fail(w, r, badRequest("closed can only be changed"))
		return
	}
	var l store.HoneyLot
	if err := in.apply(&l); err != nil {
		s.fail(w, r, err)
		return
	}
	harvests := []string{}
	if in.HarvestIDs.Set {
		var err error
		if harvests, err = in.harvestIDs(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	l, err := s.Store.CreateHoneyLot(r.Context(), s.actor(r, sess), l, harvests)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, honeyLotOut(l, sess.Sub))
}

// updateHoneyLot is PATCH /api/honey/lots/{id}: fields, harvests and
// closed; a new list of harvests takes back the confirmation.
func (s *server) updateHoneyLot(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in lotInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var harvests []string
	if in.HarvestIDs.Set {
		var err error
		if harvests, err = in.harvestIDs(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	l, err := s.Store.UpdateHoneyLot(r.Context(), s.actor(r, sess), r.PathValue("id"), harvests, in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, honeyLotOut(l, sess.Sub))
}

// deleteHoneyLot is DELETE /api/honey/lots/{id}: 204, or 409 once jars
// were filled from it.
func (s *server) deleteHoneyLot(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteHoneyLot(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// confirmWithdrawal is POST /api/honey/lots/{id}/withdrawal-ack with
// {note}: the keeper checked the withdrawal conflicts of the lot (E1).
func (s *server) confirmWithdrawal(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Note opt[string] `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	note, err := keeperValue("note", optValue(in.Note), maxAckNoteLen, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if note == nil {
		s.fail(w, r, badRequest("note is required"))
		return
	}
	l, err := s.Store.ConfirmWithdrawal(r.Context(), s.actor(r, sess), r.PathValue("id"), *note)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, honeyLotOut(l, sess.Sub))
}

// suggestLotNumber is GET /api/honey/lot-number?honeyType=&harvestDate=:
// the next free lot number and the default best-before date of a filling
// today.
func (s *server) suggestLotNumber(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	q := r.URL.Query()
	typ, err := honeyType("honeyType", q.Get("honeyType"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := q.Get("harvestDate")
	if v == "" {
		s.fail(w, r, badRequest("harvestDate is required"))
		return
	}
	date, err := parseDate(v)
	if err != nil {
		s.fail(w, r, badRequest("harvestDate must be an ISO 8601 date-time"))
		return
	}
	n, err := s.Store.SuggestLotNumber(r.Context(), s.actor(r, sess), typ, date)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"lotNumber": n, "bestBefore": store.FormatTime(store.DefaultBestBefore(s.Now())),
	})
}

// fillingInput is createHoneyFillingSchema of Stockkarte.
type fillingInput struct {
	Date       opt[string] `json:"date"`
	BestBefore opt[string] `json:"bestBefore"`
	Note       opt[string] `json:"note"`
	Lines      opt[[]struct {
		JarTypeID opt[string]  `json:"jarTypeId"`
		JarCount  opt[float64] `json:"jarCount"`
	}] `json:"lines"`
}

func (in fillingInput) filling() (store.FillingInput, error) {
	var f store.FillingInput
	for _, d := range []struct {
		name string
		in   opt[string]
		dst  *time.Time
	}{{"date", in.Date, &f.Date}, {"bestBefore", in.BestBefore, &f.BestBefore}} {
		if !d.in.Set || d.in.Null {
			return f, badRequest(d.name + " is required")
		}
		t, err := parseDate(d.in.V)
		if err != nil {
			return f, badRequest(d.name + " must be an ISO 8601 date-time")
		}
		*d.dst = t
	}
	if !f.BestBefore.After(f.Date) {
		return f, badRequest("The best-before date must follow the filling")
	}
	if in.Note.Set {
		var err error
		if f.Note, err = keeperValue("note", optValue(in.Note), maxFillingNoteLen, true); err != nil {
			return f, err
		}
	}
	lines, err := in.Lines.value("lines")
	if err != nil {
		return f, err
	}
	if len(lines) == 0 || len(lines) > store.MaxFillingLines {
		return f, badRequest("lines must have 1 to " + strconv.Itoa(store.MaxFillingLines) + " entries")
	}
	for i, l := range lines {
		field := "lines[" + strconv.Itoa(i) + "]."
		if !l.JarTypeID.Set || l.JarTypeID.Null {
			return f, badRequest(field + "jarTypeId is required")
		}
		id, err := uuidField(field+"jarTypeId", l.JarTypeID.V)
		if err != nil {
			return f, err
		}
		if !l.JarCount.Set || l.JarCount.Null || !wholeNumber(l.JarCount.V, 1, maxJarCount) {
			return f, badRequest(field + "jarCount must be a whole number from 1 to " + strconv.Itoa(maxJarCount))
		}
		for _, o := range f.Lines {
			if o.JarTypeID == id {
				return f, badRequest("lines: each container at most once")
			}
		}
		f.Lines = append(f.Lines, store.FillingLine{JarTypeID: id, JarCount: int(l.JarCount.V)})
	}
	return f, nil
}

// stockWarningJSON is an item a filling or a sale took more of than was
// in stock.
type stockWarningJSON struct {
	ItemID    string  `json:"itemId"`
	ItemName  string  `json:"itemName"`
	Unit      string  `json:"unit"`
	Needed    float64 `json:"needed"`
	Available float64 `json:"available"`
}

// createFillings is POST /api/honey/lots/{id}/fillings: jars in, parts
// out, in one go; the answer is the lot with stockWarnings for parts short
// of stock. Online only: no client ID, no replay.
func (s *server) createFillings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in fillingInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	f, err := in.filling()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	l, warnings, err := s.Store.CreateFillings(r.Context(), s.actor(r, sess), r.PathValue("id"), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		honeyLotJSON
		StockWarnings []stockWarningJSON `json:"stockWarnings"`
	}{honeyLotOut(l, sess.Sub), make([]stockWarningJSON, 0, len(warnings))}
	for _, w := range warnings {
		out.StockWarnings = append(out.StockWarnings, stockWarningJSON{
			ItemID: w.ItemID, ItemName: w.ItemName, Unit: w.Unit, Needed: w.Needed, Available: w.Available,
		})
	}
	writeJSON(w, http.StatusCreated, out)
}

// deleteFilling is DELETE /api/honey/fillings/{id}: the filling and its
// movements go while its jars are all in stock; the answer is the lot.
func (s *server) deleteFilling(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	l, err := s.Store.DeleteFilling(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, honeyLotOut(l, sess.Sub))
}

type traceTreatmentJSON struct {
	ActionID             string  `json:"actionId"`
	Date                 string  `json:"date"`
	Product              string  `json:"product"`
	WithdrawalPeriodDays *int    `json:"withdrawalPeriodDays"`
	WithdrawalUntil      *string `json:"withdrawalUntil"`
	Conflict             bool    `json:"conflict"`
}

// traceHiveJSON is a hive of a harvest; deleted marks one deleted for
// good, with the copy of its name and no treatments.
type traceHiveJSON struct {
	HiveID          *string              `json:"hiveId"`
	HiveName        string               `json:"hiveName"`
	Deleted         bool                 `json:"deleted"`
	FramesTaken     int                  `json:"framesTaken"`
	HoneyAmount     *float64             `json:"honeyAmount"`
	HoneyAmountUnit string               `json:"honeyAmountUnit"`
	Treatments      []traceTreatmentJSON `json:"treatments"`
}

type traceHarvestJSON struct {
	lotHarvestJSON
	Hives []traceHiveJSON `json:"hives"`
}

type traceFillingJSON struct {
	fillingJSON
	StockLeft float64 `json:"stockLeft"`
}

// traceLot is GET /api/honey/lots/{id}/trace: harvests, hives and their
// treatments in the store.TraceWindowDays up to the day of each harvest,
// and the fillings with the jars left (new, not in Stockkarte). Sales come
// with the right to sell.
func (s *server) traceLot(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	t, err := s.Store.Trace(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Lot        honeyLotJSON       `json:"lot"`
		WindowDays int                `json:"windowDays"`
		Harvests   []traceHarvestJSON `json:"harvests"`
		Fillings   []traceFillingJSON `json:"fillings"`
	}{honeyLotOut(t.Lot, sess.Sub), store.TraceWindowDays, make([]traceHarvestJSON, 0, len(t.Harvests)), make([]traceFillingJSON, 0, len(t.Fillings))}
	for _, h := range t.Harvests {
		th := traceHarvestJSON{
			lotHarvestJSON: lotHarvestJSON{
				ID: h.ID, Date: store.FormatTime(h.Date), ApiaryID: h.ApiaryID, ApiaryName: h.ApiaryName, TotalWeight: h.TotalWeight,
				TotalWeightUnit: h.TotalWeightUnit,
			},
			Hives: make([]traceHiveJSON, 0, len(h.Hives)),
		}
		for _, hh := range h.Hives {
			hive := traceHiveJSON{
				HiveID: hh.HiveID, HiveName: hh.HiveName, Deleted: hh.HiveID == nil, FramesTaken: hh.FramesTaken, HoneyAmount: hh.HoneyAmount,
				HoneyAmountUnit: hh.HoneyAmountUnit, Treatments: make([]traceTreatmentJSON, 0, len(hh.Treatments)),
			}
			for _, tt := range hh.Treatments {
				hive.Treatments = append(hive.Treatments, traceTreatmentJSON{
					ActionID: tt.ActionID, Date: store.FormatTime(tt.Date), Product: tt.Product, WithdrawalPeriodDays: tt.WithdrawalPeriodDays,
					WithdrawalUntil: optTime(tt.WithdrawalUntil), Conflict: tt.Conflict,
				})
			}
			th.Hives = append(th.Hives, hive)
		}
		out.Harvests = append(out.Harvests, th)
	}
	for _, f := range t.Fillings {
		out.Fillings = append(out.Fillings, traceFillingJSON{fillingJSON: fillingOut(f.HoneyFilling), StockLeft: f.StockLeft})
	}
	writeJSON(w, http.StatusOK, out)
}

// jarTypeInput is createJarTypeSchema and updateJarTypeSchema of
// Stockkarte with the kind of container (new); archived only for PATCH.
type jarTypeInput struct {
	Kind        opt[string]  `json:"kind"`
	Name        opt[string]  `json:"name"`
	FillWeightG opt[float64] `json:"fillWeightG"`
	Components  opt[[]struct {
		ItemID   opt[string]  `json:"itemId"`
		Quantity opt[float64] `json:"quantity"`
	}] `json:"components"`
	Archived opt[bool] `json:"archived"`
}

func (in jarTypeInput) apply(dst *store.JarType) error {
	if in.Kind.Set {
		v, err := in.Kind.value("kind")
		if err != nil {
			return err
		}
		if !slices.Contains(store.Kinds, v) {
			return badRequest("kind must be one of " + strings.Join(store.Kinds, ", "))
		}
		dst.Kind = v
	}
	if in.Name.Set {
		v, err := in.Name.value("name")
		if err != nil {
			return err
		}
		name, err := keeperValue("name", &v, maxJarTypeNameLen, false)
		if err != nil {
			return err
		}
		if name == nil {
			return badRequest("name is required")
		}
		dst.Name = *name
	}
	if in.FillWeightG.Set {
		if in.FillWeightG.Null || !wholeNumber(in.FillWeightG.V, minFillWeightG, maxFillWeightG) {
			return badRequest("fillWeightG must be a whole number from " + strconv.Itoa(minFillWeightG) + " to " + strconv.Itoa(maxFillWeightG))
		}
		dst.FillWeightG = int(in.FillWeightG.V)
	}
	if in.Archived.Set {
		v, err := in.Archived.value("archived")
		if err != nil {
			return err
		}
		dst.Archived = v
	}
	return nil
}

// parts validates components: at most store.MaxJarTypeParts, each item
// once with a quantity per jar above 0 and at most maxPartQuantity.
func (in jarTypeInput) parts() ([]store.JarTypePart, error) {
	list, err := in.Components.value("components")
	if err != nil {
		return nil, err
	}
	if len(list) > store.MaxJarTypeParts {
		return nil, badRequest("components must have at most " + strconv.Itoa(store.MaxJarTypeParts) + " entries")
	}
	out := make([]store.JarTypePart, 0, len(list))
	for i, c := range list {
		field := "components[" + strconv.Itoa(i) + "]."
		if !c.ItemID.Set || c.ItemID.Null {
			return nil, badRequest(field + "itemId is required")
		}
		id, err := uuidField(field+"itemId", c.ItemID.V)
		if err != nil {
			return nil, err
		}
		if q := c.Quantity.V; !c.Quantity.Set || c.Quantity.Null || !(q > 0) || q > maxPartQuantity {
			return nil, badRequest(field + "quantity must be more than 0 and at most " + strconv.Itoa(maxPartQuantity))
		}
		for _, o := range out {
			if o.ItemID == id {
				return nil, badRequest("components: each item at most once")
			}
		}
		out = append(out, store.JarTypePart{ItemID: id, Quantity: c.Quantity.V})
	}
	return out, nil
}

type jarTypePartJSON struct {
	ItemID       string  `json:"itemId"`
	ItemName     string  `json:"itemName"`
	Unit         string  `json:"unit"`
	Quantity     float64 `json:"quantity"`
	ItemArchived bool    `json:"itemArchived"`
}

// jarTypeJSON is jarTypeResponseSchema of Stockkarte; itemArchived marks
// a part a filling skips.
type jarTypeJSON struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	FillWeightG int               `json:"fillWeightG"`
	Archived    bool              `json:"archived"`
	Components  []jarTypePartJSON `json:"components"`
	InUse       bool              `json:"inUse"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

func jarTypeOut(j store.JarType) jarTypeJSON {
	out := jarTypeJSON{
		ID: j.ID, Kind: j.Kind, Name: j.Name, FillWeightG: j.FillWeightG, Archived: j.Archived, Components: make([]jarTypePartJSON, 0, len(j.Parts)),
		InUse: j.InUse, CreatedAt: store.FormatTime(j.CreatedAt), UpdatedAt: store.FormatTime(j.UpdatedAt),
	}
	for _, p := range j.Parts {
		out.Components = append(out.Components, jarTypePartJSON{
			ItemID: p.ItemID, ItemName: p.ItemName, Unit: p.Unit, Quantity: p.Quantity, ItemArchived: p.ItemArchived,
		})
	}
	return out
}

func (s *server) listJarTypes(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.JarTypes(r.Context(), s.actor(r, sess))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]jarTypeJSON, 0, len(list))
	for _, j := range list {
		out = append(out, jarTypeOut(j))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createJarType(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in jarTypeInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case !in.Name.Set:
		s.fail(w, r, badRequest("name is required"))
		return
	case !in.FillWeightG.Set:
		s.fail(w, r, badRequest("fillWeightG is required"))
		return
	case in.Archived.Set:
		s.fail(w, r, badRequest("archived can only be changed"))
		return
	}
	j := store.JarType{Kind: store.KindJar}
	if err := in.apply(&j); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Components.Set {
		var err error
		if j.Parts, err = in.parts(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	j, err := s.Store.CreateJarType(r.Context(), s.actor(r, sess), j)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, jarTypeOut(j))
}

func (s *server) updateJarType(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in jarTypeInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var parts []store.JarTypePart
	if in.Components.Set {
		var err error
		if parts, err = in.parts(); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	j, err := s.Store.UpdateJarType(r.Context(), s.actor(r, sess), r.PathValue("id"), parts, in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, jarTypeOut(j))
}

// deleteJarType is DELETE /api/honey/jar-types/{id}: 204, or 409 once
// honey was filled into the container.
func (s *server) deleteJarType(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteJarType(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
