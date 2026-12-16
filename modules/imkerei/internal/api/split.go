package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of a split.
const (
	maxSplitBoxes   = 20
	maxSplitFrames  = 1000
	maxFollowUpDays = 365
)

// splitInput is splitHiveSchema of Stockkarte.
type splitInput struct {
	Date        opt[string] `json:"date"`
	NewHiveName opt[string] `json:"newHiveName"`
	ApiaryID    opt[string] `json:"apiaryId"`
	FramesMoved opt[[]struct {
		BoxID *string  `json:"boxId"`
		Count *float64 `json:"count"`
	}] `json:"framesMoved"`
	QueenDisposition opt[string]  `json:"queenDisposition"`
	QueenID          opt[string]  `json:"queenId"`
	FollowUpDays     opt[float64] `json:"followUpDays"`
	Notes            opt[string]  `json:"notes"`
}

// split validates in. followUpDays is checked and dropped: the reminder
// comes with the calendar or the notifications of the core. Errors name
// fields, never values.
func (in splitInput) split() (store.SplitInput, error) {
	var out store.SplitInput
	switch {
	case !in.Date.Set:
		return out, badRequest("date is required")
	case !in.NewHiveName.Set:
		return out, badRequest("newHiveName is required")
	case !in.FramesMoved.Set:
		return out, badRequest("framesMoved is required")
	case !in.QueenDisposition.Set:
		return out, badRequest("queenDisposition is required")
	}
	if in.QueenID.Set && !in.QueenID.Null {
		id := strings.ToLower(in.QueenID.V)
		if !store.IsUUID(id) {
			return out, badRequest("queenId must be a UUID")
		}
		out.QueenID = id
	}
	date, err := in.Date.value("date")
	if err != nil {
		return out, err
	}
	if out.Date, err = parseDate(date); err != nil {
		return out, badRequest("date must be an ISO 8601 date-time")
	}
	name, err := in.NewHiveName.value("newHiveName")
	if err != nil {
		return out, err
	}
	if out.NewName, err = text("newHiveName", name, maxNameLen, true); err != nil {
		return out, err
	}
	if in.ApiaryID.Set {
		id, err := in.ApiaryID.value("apiaryId")
		if err != nil {
			return out, err
		}
		if out.ApiaryID = strings.ToLower(id); !store.IsUUID(out.ApiaryID) {
			return out, badRequest("apiaryId must be a UUID")
		}
	}
	moves, err := in.FramesMoved.value("framesMoved")
	if err != nil {
		return out, err
	}
	if len(moves) < 1 || len(moves) > maxSplitBoxes {
		return out, badRequest("framesMoved must have from 1 to " + strconv.Itoa(maxSplitBoxes) + " entries")
	}
	total := 0
	for i, m := range moves {
		field := "framesMoved[" + strconv.Itoa(i) + "]."
		if m.BoxID == nil || !store.IsUUID(strings.ToLower(*m.BoxID)) {
			return out, badRequest(field + "boxId must be a UUID")
		}
		box := strings.ToLower(*m.BoxID)
		if m.Count == nil || !wholeNumber(*m.Count, 1, maxSplitFrames) {
			return out, badRequest(field + "count must be a whole number from 1 to " + strconv.Itoa(maxSplitFrames))
		}
		if slices.ContainsFunc(out.Frames, func(f store.FramesMove) bool { return f.BoxID == box }) {
			return out, badRequest("framesMoved must not name a box twice")
		}
		out.Frames = append(out.Frames, store.FramesMove{BoxID: box, Count: int(*m.Count)})
		total += int(*m.Count)
	}
	if total > maxSplitFrames {
		return out, badRequest("framesMoved must move at most " + strconv.Itoa(maxSplitFrames) + " frames")
	}
	disposition, err := in.QueenDisposition.value("queenDisposition")
	if err != nil {
		return out, err
	}
	if !slices.Contains(store.QueenDispositions, disposition) {
		return out, badRequest("queenDisposition must be one of " + strings.Join(store.QueenDispositions, ", "))
	}
	out.QueenDisposition = disposition
	if in.FollowUpDays.Set && !in.FollowUpDays.Null && !wholeNumber(in.FollowUpDays.V, 0, maxFollowUpDays) {
		return out, badRequest("followUpDays must be a whole number from 0 to " + strconv.Itoa(maxFollowUpDays))
	}
	if in.Notes.Set {
		notes, err := in.Notes.value("notes")
		if err != nil {
			return out, err
		}
		if utf8.RuneCountInString(notes) > maxNotesLen {
			return out, badRequest("notes is too long")
		}
		if notes != "" {
			out.Notes = &notes
		}
	}
	return out, nil
}

// splitHive is POST /api/hives/{id}/split (split.service.ts of
// Stockkarte): the daughter, its brood box, the frames taken from the
// mother and the two SPLIT actions in one transaction.
func (s *server) splitHive(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in splitInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	split, err := in.split()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	res, err := s.Store.SplitHive(r.Context(), s.actor(r, sess), r.PathValue("id"), split)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		SplitID      string `json:"splitId"`
		SourceHiveID string `json:"sourceHiveId"`
		NewHiveID    string `json:"newHiveId"`
	}{res.SplitID, res.SourceHiveID, res.NewHiveID})
}

// undoSplit is DELETE /api/hives/{id}/splits/{splitId}; force=true also
// deletes what the daughter holds (only the owner may).
func (s *server) undoSplit(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	split := strings.ToLower(r.PathValue("splitId"))
	if !store.IsUUID(split) {
		writeError(w, http.StatusNotFound, "Split not found")
		return
	}
	force := r.URL.Query().Get("force") == "true"
	if err := s.Store.UndoSplit(r.Context(), s.actor(r, sess), r.PathValue("id"), split, force); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// splitConflictOut is the 409 of an undo: the usual error and why, as
// fixed reasons (store.Reason*) the UI words itself.
type splitConflictOut struct {
	apiError
	Reasons []string `json:"reasons"`
	// DaughterChangedAt is the last change of the daughter, only with
	// the reason daughterChanged.
	DaughterChangedAt string `json:"daughterChangedAt,omitempty"`
}

func writeSplitConflict(w http.ResponseWriter, e *store.SplitError) {
	out := splitConflictOut{
		apiError: apiError{StatusCode: http.StatusConflict, Message: e.Msg, Error: http.StatusText(http.StatusConflict)},
		Reasons:  e.Reasons,
	}
	if out.Reasons == nil {
		out.Reasons = []string{}
	}
	if !e.ChangedAt.IsZero() {
		out.DaughterChangedAt = store.FormatTime(e.ChangedAt)
	}
	writeJSON(w, http.StatusConflict, out)
}
