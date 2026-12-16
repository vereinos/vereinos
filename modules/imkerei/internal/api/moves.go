package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// maxMoveHives bounds the hives of one move.
const maxMoveHives = 100

// moveJSON is a move of a hive. An apiary the reader does not reach has
// neither ID nor name; one deleted since has no ID, and its name shows to
// the keeper only.
type moveJSON struct {
	ID             string  `json:"id"`
	HiveID         string  `json:"hiveId"`
	GroupID        string  `json:"groupId"`
	Date           string  `json:"date"`
	FromApiaryID   *string `json:"fromApiaryId"`
	FromApiaryName *string `json:"fromApiaryName"`
	ToApiaryID     *string `json:"toApiaryId"`
	ToApiaryName   *string `json:"toApiaryName"`
	Notes          *string `json:"notes"`
	Latest         bool    `json:"latest"`
	CreatedAt      string  `json:"createdAt"`
}

func moveOut(m store.Move) moveJSON {
	return moveJSON{
		ID: m.ID, HiveID: m.HiveID, GroupID: m.GroupID, Date: store.FormatTime(m.Date),
		FromApiaryID: m.FromApiaryID, FromApiaryName: m.FromName, ToApiaryID: m.ToApiaryID, ToApiaryName: m.ToName,
		Notes: m.Notes, Latest: m.Latest, CreatedAt: store.FormatTime(m.CreatedAt),
	}
}

func movesOut(list []store.Move) []moveJSON {
	out := make([]moveJSON, 0, len(list))
	for _, m := range list {
		out = append(out, moveOut(m))
	}
	return out
}

// parseLocalDay reads a day: YYYY-MM-DD as that day in loc, or an ISO 8601
// date-time.
func parseLocalDay(s string, loc *time.Location) (time.Time, error) {
	if len(s) == len("2006-01-02") {
		t, err := time.ParseInLocation("2006-01-02", s, loc)
		if err != nil {
			return time.Time{}, err
		}
		if t.Year() < 1900 || t.Year() > 2200 {
			return time.Time{}, badRequest("year out of range")
		}
		return t, nil
	}
	return parseDate(s)
}

// moveHives is POST /api/hives/moves: the hives hiveIds move together to
// toApiaryId on date (a day, today without), with notes.
func (s *server) moveHives(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		HiveIDs    []string `json:"hiveIds"`
		ToApiaryID *string  `json:"toApiaryId"`
		Date       *string  `json:"date"`
		Notes      *string  `json:"notes"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.HiveIDs) < 1 || len(in.HiveIDs) > maxMoveHives {
		s.fail(w, r, badRequest("hiveIds must have from 1 to "+strconv.Itoa(maxMoveHives)+" entries"))
		return
	}
	ids := make([]string, 0, len(in.HiveIDs))
	seen := map[string]bool{}
	for _, id := range in.HiveIDs {
		id = strings.ToLower(id)
		if !store.IsUUID(id) {
			s.fail(w, r, badRequest("hiveIds must be UUIDs"))
			return
		}
		if seen[id] {
			s.fail(w, r, badRequest("hiveIds must not name a hive twice"))
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if in.ToApiaryID == nil || !store.IsUUID(strings.ToLower(*in.ToApiaryID)) {
		s.fail(w, r, badRequest("toApiaryId must be a UUID"))
		return
	}
	date := s.Now()
	if in.Date != nil {
		d, err := parseLocalDay(*in.Date, s.Store.Location())
		if err != nil {
			s.fail(w, r, badRequest("date must be a day (YYYY-MM-DD) or an ISO 8601 date-time"))
			return
		}
		date = d
	}
	if in.Notes != nil {
		if utf8.RuneCountInString(*in.Notes) > maxNotesLen {
			s.fail(w, r, badRequest("notes is too long"))
			return
		}
		if strings.TrimSpace(*in.Notes) == "" {
			in.Notes = nil
		}
	}
	moves, err := s.Store.MoveHives(r.Context(), s.actor(r, sess), ids, strings.ToLower(*in.ToApiaryID), date, in.Notes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, movesOut(moves))
}

// listMoves is GET /api/hives/{id}/moves, newest first.
func (s *server) listMoves(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.HiveMoves(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, movesOut(list))
}

// undoMove is DELETE /api/hives/{id}/moves/{moveId}: the latest move of
// the hive is undone; the answer is the hive.
func (s *server) undoMove(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	move := strings.ToLower(r.PathValue("moveId"))
	if !store.IsUUID(move) {
		writeError(w, http.StatusNotFound, "Not Found")
		return
	}
	actor := s.actor(r, sess)
	id := r.PathValue("id")
	if err := s.Store.UndoMove(r.Context(), actor, id, move); err != nil {
		s.fail(w, r, err)
		return
	}
	h, err := s.Store.Hive(r.Context(), actor, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hiveOut(h))
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// moveConflictOut is a refused move or undo: reason is openHarvest,
// notLatest or sourceGone; harvestId names the unfinished harvest of
// openHarvest, which the caller reaches through the hive.
type moveConflictOut struct {
	apiError
	Reason    string `json:"reason"`
	HarvestID string `json:"harvestId,omitempty"`
}

func writeMoveConflict(w http.ResponseWriter, e *store.MoveError) {
	writeJSON(w, http.StatusConflict, moveConflictOut{
		apiError:  apiError{StatusCode: http.StatusConflict, Message: e.Msg, Error: http.StatusText(http.StatusConflict)},
		Reason:    e.Reason,
		HarvestID: e.HarvestID,
	})
}
