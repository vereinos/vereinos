package api

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of the free texts of a queen (queen.schema.ts of Stockkarte).
const (
	maxQueenLine  = 200
	maxQueenNotes = 5000
)

// activeQueenJSON is activeQueenSchema of Stockkarte, with marked and
// clipped instead of marking.
type activeQueenJSON struct {
	ID          string  `json:"id"`
	HiveID      string  `json:"hiveId"`
	Year        *int    `json:"year"`
	Color       *string `json:"color"`
	Marked      bool    `json:"marked"`
	Clipped     bool    `json:"clipped"`
	Status      string  `json:"status"`
	Source      *string `json:"source"`
	InstalledAt *string `json:"installedAt"`
}

func activeQueenOut(q *store.Queen) *activeQueenJSON {
	if q == nil || q.HiveID == nil {
		return nil
	}
	return &activeQueenJSON{ID: q.ID, HiveID: *q.HiveID, Year: q.Year, Color: colorOf(q.Year), Marked: q.Marked, Clipped: q.Clipped,
		Status: q.Status, Source: q.Source, InstalledAt: optTime(q.InstalledAt)}
}

func colorOf(year *int) *string {
	c := store.QueenColor(year)
	if c == "" {
		return nil
	}
	return &c
}

// queenJSON is queenResponseSchema of Stockkarte without the breeding
// fields; color follows from year. Hive and apiary show only where the
// reader reaches them.
type queenJSON struct {
	ID              string  `json:"id"`
	HiveID          *string `json:"hiveId"`
	HiveName        *string `json:"hiveName"`
	ApiaryID        *string `json:"apiaryId"`
	ApiaryName      *string `json:"apiaryName"`
	Year            *int    `json:"year"`
	Color           *string `json:"color"`
	Marked          bool    `json:"marked"`
	Clipped         bool    `json:"clipped"`
	Source          *string `json:"source"`
	Status          string  `json:"status"`
	Line            *string `json:"line"`
	Notes           *string `json:"notes"`
	InstalledAt     *string `json:"installedAt"`
	ReplacedAt      *string `json:"replacedAt"`
	StatusChangedAt string  `json:"statusChangedAt"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

func queenOut(q store.Queen) queenJSON {
	return queenJSON{
		ID: q.ID, HiveID: q.HiveID, HiveName: q.HiveName, ApiaryID: q.ApiaryID, ApiaryName: q.ApiaryName, Year: q.Year, Color: colorOf(q.Year),
		Marked: q.Marked, Clipped: q.Clipped, Source: q.Source, Status: q.Status, Line: q.Line, Notes: q.Notes,
		InstalledAt: optTime(q.InstalledAt), ReplacedAt: optTime(q.ReplacedAt), StatusChangedAt: store.FormatTime(q.StatusChangedAt),
		CreatedAt: store.FormatTime(q.CreatedAt), UpdatedAt: store.FormatTime(q.UpdatedAt),
	}
}

// queenEventJSON is queenMovementSchema of Stockkarte with kind instead of
// the free reason.
type queenEventJSON struct {
	ID           string  `json:"id"`
	QueenID      string  `json:"queenId"`
	FromHiveID   *string `json:"fromHiveId"`
	FromHiveName *string `json:"fromHiveName"`
	ToHiveID     *string `json:"toHiveId"`
	ToHiveName   *string `json:"toHiveName"`
	MovedAt      string  `json:"movedAt"`
	Kind         string  `json:"kind"`
	Notes        *string `json:"notes"`
}

func queenEventsOut(list []store.QueenEvent) []queenEventJSON {
	out := make([]queenEventJSON, 0, len(list))
	for _, e := range list {
		out = append(out, queenEventJSON{ID: e.ID, QueenID: e.QueenID, FromHiveID: e.FromHiveID, FromHiveName: e.FromHiveName,
			ToHiveID: e.ToHiveID, ToHiveName: e.ToHiveName, MovedAt: store.FormatTime(e.Date), Kind: e.Kind, Notes: e.Notes})
	}
	return out
}

// queenDetailJSON is queenDetailSchema of Stockkarte without lineage.
type queenDetailJSON struct {
	queenJSON
	Movements []queenEventJSON `json:"movements"`
}

// queenInput is createQueenSchema (POST) and updateQueenSchema (PATCH)
// without name, marking, color and breeding.
type queenInput struct {
	HiveID      opt[string] `json:"hiveId"`
	Year        opt[int]    `json:"year"`
	Marked      opt[bool]   `json:"marked"`
	Clipped     opt[bool]   `json:"clipped"`
	Source      opt[string] `json:"source"`
	Status      opt[string] `json:"status"`
	Line        opt[string] `json:"line"`
	Notes       opt[string] `json:"notes"`
	InstalledAt opt[string] `json:"installedAt"`
	ReplacedAt  opt[string] `json:"replacedAt"`
}

// optText sets *dst from a nullable free text: null or blank clears it.
func optText(in opt[string], field string, limit int, dst **string) error {
	if !in.Set {
		return nil
	}
	*dst = nil
	if in.Null {
		return nil
	}
	v, err := text(field, in.V, limit, false)
	if err != nil {
		return err
	}
	if v != "" {
		*dst = &v
	}
	return nil
}

func optDate(in opt[string], field string, dst **time.Time) error {
	if !in.Set {
		return nil
	}
	*dst = nil
	if in.Null {
		return nil
	}
	t, err := parseDate(in.V)
	if err != nil {
		return badRequest(field + " must be an ISO 8601 date-time")
	}
	*dst = &t
	return nil
}

// apply validates in and copies its fields, except hiveId, onto q.
func (in queenInput) apply(q *store.Queen) error {
	if in.Year.Set {
		q.Year = nil
		if !in.Year.Null {
			if in.Year.V < 1900 || in.Year.V > 2200 {
				return badRequest("year must be between 1900 and 2200")
			}
			y := in.Year.V
			q.Year = &y
		}
	}
	if in.Marked.Set {
		v, err := in.Marked.value("marked")
		if err != nil {
			return err
		}
		q.Marked = v
	}
	if in.Clipped.Set {
		v, err := in.Clipped.value("clipped")
		if err != nil {
			return err
		}
		q.Clipped = v
	}
	if in.Source.Set {
		q.Source = nil
		if !in.Source.Null {
			if !slices.Contains(store.QueenSources, in.Source.V) {
				return badRequest("source must be one of " + strings.Join(store.QueenSources, ", "))
			}
			v := in.Source.V
			q.Source = &v
		}
	}
	if in.Status.Set && !in.Status.Null {
		if !slices.Contains(store.QueenStatuses, in.Status.V) {
			return badRequest("status must be one of " + strings.Join(store.QueenStatuses, ", "))
		}
		q.Status = in.Status.V
	}
	if err := optText(in.Line, "line", maxQueenLine, &q.Line); err != nil {
		return err
	}
	if err := optText(in.Notes, "notes", maxQueenNotes, &q.Notes); err != nil {
		return err
	}
	if err := optDate(in.InstalledAt, "installedAt", &q.InstalledAt); err != nil {
		return err
	}
	return optDate(in.ReplacedAt, "replacedAt", &q.ReplacedAt)
}

// uuidParam is the lower-cased UUID of a path value or query, ok false if
// it is none.
func uuidParam(s string) (string, bool) {
	s = strings.ToLower(s)
	return s, store.IsUUID(s)
}

// listQueens is GET /api/queens: every queen the caller reaches, or those
// in hiveId; status filters.
func (s *server) listQueens(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	q := r.URL.Query()
	var f store.QueenFilter
	if v := q.Get("hiveId"); v != "" {
		id, ok := uuidParam(v)
		if !ok {
			writeError(w, http.StatusNotFound, "Not Found")
			return
		}
		f.HiveID = id
	}
	if v := q.Get("status"); v != "" {
		if !slices.Contains(store.QueenStatuses, v) {
			s.fail(w, r, badRequest("status must be one of "+strings.Join(store.QueenStatuses, ", ")))
			return
		}
		f.Status = v
	}
	list, err := s.Store.Queens(r.Context(), s.actor(r, sess), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]queenJSON, 0, len(list))
	for _, qu := range list {
		out = append(out, queenOut(qu))
	}
	writeJSON(w, http.StatusOK, out)
}

// createQueen is POST /api/queens. With hiveId she is installed there
// (INSTALL, or REQUEEN in place of the current queen).
func (s *server) createQueen(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in queenInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	q := store.Queen{Status: store.QueenActive}
	if in.HiveID.Set && !in.HiveID.Null {
		id, ok := uuidParam(in.HiveID.V)
		if !ok {
			s.fail(w, r, badRequest("hiveId must be a UUID"))
			return
		}
		q.HiveID = &id
	}
	if err := in.apply(&q); err != nil {
		s.fail(w, r, err)
		return
	}
	q, err := s.Store.CreateQueen(r.Context(), s.actor(r, sess), q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, queenOut(q))
}

func (s *server) getQueen(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id, ok := uuidParam(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	q, err := s.Store.Queen(r.Context(), s.actor(r, sess), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, queenOut(q))
}

// updateQueen is PATCH /api/queens/{id}; the hive changes only by a
// transfer.
func (s *server) updateQueen(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id, ok := uuidParam(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	var in queenInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	q, err := s.Store.UpdateQueen(r.Context(), s.actor(r, sess), id, func(q *store.Queen) error {
		if in.HiveID.Set {
			same := q.HiveID != nil && !in.HiveID.Null && strings.ToLower(in.HiveID.V) == *q.HiveID
			if !same && !(q.HiveID == nil && in.HiveID.Null) {
				return badRequest("hiveId changes only by POST /api/queens/{id}/transfer")
			}
		}
		return in.apply(q)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, queenOut(q))
}

func (s *server) deleteQueen(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id, ok := uuidParam(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	if err := s.Store.DeleteQueen(r.Context(), s.actor(r, sess), id); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// transferInput is recordQueenTransferSchema of Stockkarte with status
// for a queen taken out (toHiveId null) instead of the free reason.
type transferInput struct {
	ToHiveID opt[string] `json:"toHiveId"`
	MovedAt  opt[string] `json:"movedAt"`
	Status   opt[string] `json:"status"`
	Notes    opt[string] `json:"notes"`
}

// transferQueen is POST /api/queens/{id}/transfer; it answers the queen
// with her history.
func (s *server) transferQueen(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id, ok := uuidParam(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	var in transferInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	m := store.QueenMove{Date: s.Now().UTC()}
	switch {
	case !in.ToHiveID.Set:
		s.fail(w, r, badRequest("toHiveId is required"))
		return
	case in.ToHiveID.Null:
		status, err := in.Status.value("status")
		if err != nil || (status != store.QueenDead && status != store.QueenUnknown) {
			s.fail(w, r, badRequest("status must be DEAD or UNKNOWN when toHiveId is null"))
			return
		}
		m.Status = status
	default:
		if in.Status.Set {
			s.fail(w, r, badRequest("status only goes with toHiveId null"))
			return
		}
		to, ok := uuidParam(in.ToHiveID.V)
		if !ok {
			s.fail(w, r, badRequest("toHiveId must be a UUID"))
			return
		}
		m.ToHiveID = to
	}
	var at *time.Time
	if err := optDate(in.MovedAt, "movedAt", &at); err != nil {
		s.fail(w, r, err)
		return
	}
	if at != nil {
		m.Date = *at
	}
	if err := optText(in.Notes, "notes", maxQueenNotes, &m.Notes); err != nil {
		s.fail(w, r, err)
		return
	}
	q, events, err := s.Store.TransferQueen(r.Context(), s.actor(r, sess), id, m)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, queenDetailJSON{queenOut(q), queenEventsOut(events)})
}

// queenHistory is GET /api/queens/{id}/history.
func (s *server) queenHistory(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id, ok := uuidParam(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	q, events, err := s.Store.QueenHistory(r.Context(), s.actor(r, sess), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, queenDetailJSON{queenOut(q), queenEventsOut(events)})
}

// hiveQueenHistory is GET /api/queens/hive/{hiveId}/history: the queens
// that are or were in the hive, latest first, each with her events
// there (movements).
func (s *server) hiveQueenHistory(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	id, ok := uuidParam(r.PathValue("hiveId"))
	if !ok {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	list, err := s.Store.HiveQueenHistory(r.Context(), s.actor(r, sess), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]queenDetailJSON, 0, len(list))
	for _, h := range list {
		out = append(out, queenDetailJSON{queenOut(h.Queen), queenEventsOut(h.Events)})
	}
	writeJSON(w, http.StatusOK, out)
}
