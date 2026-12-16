package api

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// varroaCountJSON is a varroa count as the surface reads it. value is
// store.VarroaValue; days is that of a natural fall, else null.
type varroaCountJSON struct {
	ID                string   `json:"id"`
	HiveID            string   `json:"hiveId"`
	ApiaryID          string   `json:"apiaryId"`
	Method            string   `json:"method"`
	Date              string   `json:"date"`
	BoardInsertedAt   *string  `json:"boardInsertedAt"`
	Days              *int     `json:"days"`
	Mites             int      `json:"mites"`
	BeeGrams          *int     `json:"beeGrams"`
	Value             *float64 `json:"value"`
	Note              *string  `json:"note"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
	CreatedByUserName *string  `json:"createdByUserName"`
	// CanDelete: the reader may delete it (the keeper, a helper only its own).
	CanDelete bool `json:"canDelete"`
}

func varroaCountOut(c store.VarroaCount, actor store.Actor, a author) varroaCountJSON {
	out := varroaCountJSON{
		ID: c.ID, HiveID: c.HiveID, ApiaryID: c.ApiaryID, Method: c.Method, Date: c.Date, BoardInsertedAt: c.BoardInsertedAt,
		Mites: c.Mites, BeeGrams: c.BeeGrams, Note: c.Note, CreatedAt: store.FormatTime(c.CreatedAt), UpdatedAt: store.FormatTime(c.UpdatedAt),
		CreatedByUserName: a.name(c.OwnerSub, c.CreatedBy), CanDelete: c.CanDelete(actor),
	}
	if d := store.VarroaDays(c.Date, c.BoardInsertedAt); d > 0 {
		out.Days = &d
	}
	if v, ok := c.Value(); ok {
		out.Value = &v
	}
	return out
}

// parseDay reads a civil day YYYY-MM-DD.
func parseDay(field, v string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, v)
	if err != nil || t.Year() < 1900 || t.Year() > 2200 {
		return time.Time{}, badRequest(field + " must be a day as YYYY-MM-DD")
	}
	return t, nil
}

// listVarroaCounts is GET /api/varroa-counts with the filters hiveId,
// startDate and endDate (days) and the apiary as for quick checks, newest
// first.
func (s *server) listVarroaCounts(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var f store.VarroaCountFilter
	var err error
	if f.ApiaryID, err = apiaryScope(r); err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	if hive := q.Get("hiveId"); hive != "" {
		if f.HiveID, err = uuidField("hiveId", hive); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	for _, d := range []struct {
		name string
		dst  *string
	}{{"startDate", &f.From}, {"endDate", &f.To}} {
		if v := q.Get(d.name); v != "" {
			if _, err := parseDay(d.name, v); err != nil {
				s.fail(w, r, err)
				return
			}
			*d.dst = v
		}
	}
	actor, a := s.reader(r, sess)
	list, err := s.Store.VarroaCounts(r.Context(), actor, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]varroaCountJSON, 0, len(list))
	for _, c := range list {
		out = append(out, varroaCountOut(c, actor, a))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getVarroaCount(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	actor, a := s.reader(r, sess)
	c, err := s.Store.VarroaCount(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, varroaCountOut(c, actor, a))
}

// createVarroaCount is POST /api/varroa-counts with {id?, hiveId, method,
// date, boardInsertedAt?, mites, beeGrams?, note?}: boardInsertedAt only
// and always for NATURAL_FALL, 1 to 30 days before date; beeGrams only and
// always for a sample. date is at most one day after today in the time
// zone of the club (a device a zone ahead). An id of the client must be a
// UUID that is not taken (409); a repeat by the same person for the same
// hive answers 200 with the stored count.
func (s *server) createVarroaCount(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		ID              opt[string]  `json:"id"`
		HiveID          opt[string]  `json:"hiveId"`
		Method          opt[string]  `json:"method"`
		Date            opt[string]  `json:"date"`
		BoardInsertedAt opt[*string] `json:"boardInsertedAt"`
		Mites           opt[int]     `json:"mites"`
		BeeGrams        opt[*int]    `json:"beeGrams"`
		Note            opt[*string] `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.varroaCountIn(in.ID, in.HiveID, in.Method, in.Date, in.BoardInsertedAt, in.Mites, in.BeeGrams, in.Note)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	actor, a := s.reader(r, sess)
	c, err = s.Store.CreateVarroaCount(r.Context(), actor, c)
	switch {
	case errors.Is(err, store.ErrReplay):
		writeJSON(w, http.StatusOK, varroaCountOut(c, actor, a))
	case err != nil:
		s.fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, varroaCountOut(c, actor, a))
	}
}

func required[T any](o opt[T], field string) (T, error) {
	if !o.Set {
		var zero T
		return zero, badRequest(field + " is required")
	}
	return o.value(field)
}

// varroaCountIn checks the fields of a new count; the answers never name
// a value.
func (s *server) varroaCountIn(id, hive, method, date opt[string], board opt[*string], mites opt[int], grams opt[*int],
	note opt[*string]) (store.VarroaCount, error) {
	var c store.VarroaCount
	var err error
	if id.Set {
		v, err := id.value("id")
		if err == nil {
			c.ID, err = uuidField("id", v)
		}
		if err != nil {
			return c, err
		}
	}
	v, err := required(hive, "hiveId")
	if err == nil {
		c.HiveID, err = uuidField("hiveId", v)
	}
	if err != nil {
		return c, err
	}
	if c.Method, err = required(method, "method"); err != nil {
		return c, err
	}
	if !slices.Contains(store.VarroaMethods, c.Method) {
		return c, badRequest("method must be one of " + strings.Join(store.VarroaMethods, ", "))
	}
	if c.Date, err = required(date, "date"); err != nil {
		return c, err
	}
	day, err := parseDay("date", c.Date)
	if err != nil {
		return c, err
	}
	y, m, d := s.Now().In(s.Store.Location()).Date()
	if day.After(time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)) {
		return c, badRequest("date must not be in the future")
	}
	if c.Mites, err = required(mites, "mites"); err != nil {
		return c, err
	}
	if c.Mites < 0 || c.Mites > store.MaxVarroaMites {
		return c, badRequest("mites must be 0 to 100000")
	}
	boardDay := board.V
	if board.Null {
		boardDay = nil
	}
	beeGrams := grams.V
	if grams.Null {
		beeGrams = nil
	}
	if c.Method == store.VarroaNaturalFall {
		if boardDay == nil || beeGrams != nil {
			return c, badRequest("a natural fall needs boardInsertedAt and no beeGrams")
		}
		from, err := parseDay("boardInsertedAt", *boardDay)
		if err != nil {
			return c, err
		}
		if n := int(day.Sub(from).Hours() / 24); n < store.MinVarroaBoardDay || n > store.MaxVarroaBoardDay {
			return c, badRequest("boardInsertedAt must be 1 to 30 days before date")
		}
		c.BoardInsertedAt = boardDay
	} else {
		if beeGrams == nil || boardDay != nil {
			return c, badRequest("a sample needs beeGrams and no boardInsertedAt")
		}
		if *beeGrams < store.MinVarroaGrams || *beeGrams > store.MaxVarroaGrams {
			return c, badRequest("beeGrams must be 1 to 500")
		}
		c.BeeGrams = beeGrams
	}
	if note.Set && !note.Null && note.V != nil {
		if utf8.RuneCountInString(*note.V) > store.MaxVarroaNote {
			return c, badRequest("note is too long")
		}
		if strings.TrimSpace(*note.V) != "" {
			c.Note = note.V
		}
	}
	return c, nil
}

func (s *server) deleteVarroaCount(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteVarroaCount(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// varroaStatusJSON is store.VarroaHiveStatus.
type varroaStatusJSON struct {
	HiveID          string   `json:"hiveId"`
	ApiaryID        string   `json:"apiaryId"`
	CountID         string   `json:"countId"`
	Date            string   `json:"date"`
	Method          string   `json:"method"`
	Value           float64  `json:"value"`
	Threshold       *float64 `json:"threshold"`
	TreatmentNeeded bool     `json:"treatmentNeeded"`
}

// varroaStatus is GET /api/varroa/status: store.VarroaStatus of the
// reader, for one apiary (apiaryScope) or all.
func (s *server) varroaStatus(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := apiaryScope(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	actor := s.actor(r, sess)
	if apiary != "" {
		if _, err := s.Store.Role(r.Context(), actor, apiary); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	list, err := s.Store.VarroaStatus(r.Context(), actor, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []varroaStatusJSON{}
	for _, st := range list {
		if apiary != "" && st.ApiaryID != apiary {
			continue
		}
		out = append(out, varroaStatusJSON{st.HiveID, st.ApiaryID, st.CountID, st.Date, st.Method, st.Value, st.Threshold, st.TreatmentNeeded})
	}
	writeJSON(w, http.StatusOK, out)
}

// varroaMonthJSON is a month of the thresholds: what holds and the
// default of the module; custom when the keeper stored the month.
type varroaMonthJSON struct {
	Month             int      `json:"month"`
	FallPerDay        *float64 `json:"fallPerDay"`
	Per10g            *float64 `json:"per10g"`
	DefaultFallPerDay *float64 `json:"defaultFallPerDay"`
	DefaultPer10g     *float64 `json:"defaultPer10g"`
	Custom            bool     `json:"custom"`
}

type varroaThresholdsJSON struct {
	Months []varroaMonthJSON `json:"months"`
	// ConfirmedAt is when the keeper saved them; null shows "Vorgabe –
	// bitte prüfen". Always null for the thresholds of another keeper.
	ConfirmedAt *string `json:"confirmedAt"`
}

func varroaThresholdsOut(t store.VarroaThresholds) varroaThresholdsJSON {
	out := varroaThresholdsJSON{Months: make([]varroaMonthJSON, 0, 12)}
	for _, m := range t.Months {
		out.Months = append(out.Months, varroaMonthJSON{m.Month, m.FallPerDay, m.Per10g, m.DefaultFallPerDay, m.DefaultPer10g, m.Custom})
	}
	if t.ConfirmedAt != nil {
		at := store.FormatTime(*t.ConfirmedAt)
		out.ConfirmedAt = &at
	}
	return out
}

// getVarroaThresholds is GET /api/varroa/thresholds: the own thresholds
// (the right to write), or with apiaryId those of the keeper of that
// apiary for a reader there (the result of a count in the dialog), as the
// feed types of the keeper.
func (s *server) getVarroaThresholds(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := apiaryScope(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if apiary != "" {
		t, err := s.Store.ApiaryVarroaThresholds(r.Context(), s.actor(r, sess), apiary)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, varroaThresholdsOut(t))
		return
	}
	if !sess.Has(RightWrite) {
		writeError(w, http.StatusForbidden, "Forbidden resource")
		return
	}
	t, err := s.Store.VarroaThresholds(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, varroaThresholdsOut(t))
}

// putVarroaThresholds is PUT /api/varroa/thresholds with {months: [{month,
// fallPerDay, per10g}]} for all twelve months (null: no assessment, 0 to
// 1000): they replace the own thresholds and count as checked.
func (s *server) putVarroaThresholds(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Months []struct {
			Month      int      `json:"month"`
			FallPerDay *float64 `json:"fallPerDay"`
			Per10g     *float64 `json:"per10g"`
		} `json:"months"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.Months) != 12 {
		s.fail(w, r, badRequest("months must hold the twelve months"))
		return
	}
	var months [12]store.VarroaMonth
	seen := [12]bool{}
	for _, m := range in.Months {
		if m.Month < 1 || m.Month > 12 || seen[m.Month-1] {
			s.fail(w, r, badRequest("months must hold each month 1 to 12 once"))
			return
		}
		seen[m.Month-1] = true
		for _, v := range []*float64{m.FallPerDay, m.Per10g} {
			if v != nil && (math.IsNaN(*v) || *v < 0 || *v > store.MaxVarroaValue) {
				s.fail(w, r, badRequest("a threshold must be 0 to 1000"))
				return
			}
		}
		months[m.Month-1] = store.VarroaMonth{Month: m.Month, FallPerDay: m.FallPerDay, Per10g: m.Per10g}
	}
	t, err := s.Store.SetVarroaThresholds(r.Context(), sess.Sub, months)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, varroaThresholdsOut(t))
}

// resetVarroaThresholds is POST /api/varroa/thresholds/reset: the
// defaults hold again and wait to be checked.
func (s *server) resetVarroaThresholds(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	t, err := s.Store.ResetVarroaThresholds(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, varroaThresholdsOut(t))
}
