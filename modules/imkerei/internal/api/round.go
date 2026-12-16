package api

import (
	"net/http"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Levels of a hive in the round (hiveStatusLevelSchema of Stockkarte);
// "alert" needs alerts, which the module does not have yet.
const (
	levelOK   = "ok"
	levelWarn = "warn"
)

// roundLastJSON is roundObservationsSchema of Stockkarte with the date of
// the inspection.
type roundLastJSON struct {
	Date         string  `json:"date"`
	QueenSeen    *bool   `json:"queenSeen"`
	Eggs         *bool   `json:"eggs"`
	QueenCells   *bool   `json:"queenCells"`
	Temperament  *string `json:"temperament"`
	BroodFrames  *int    `json:"broodFrames"`
	StoresFrames *int    `json:"storesFrames"`
}

// roundHiveJSON is roundHiveSchema of Stockkarte; alerts come with later
// stages.
type roundHiveJSON struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Status           string         `json:"status"`
	Alerts           []string       `json:"alerts"`
	Last             *roundLastJSON `json:"last"`
	LastFeeding      *string        `json:"lastFeeding"`
	LastTreatment    *string        `json:"lastTreatment"`
	OpenInspectionID *string        `json:"openInspectionId"`
	DoneInspectionID *string        `json:"doneInspectionId"`
	// ActiveQueen is the queen to look for, null without one.
	ActiveQueen *activeQueenJSON `json:"activeQueen"`
}

type roundJSON struct {
	Apiary struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"apiary"`
	Hives []roundHiveJSON `json:"hives"`
}

func roundOut(r store.Round) roundJSON {
	var out roundJSON
	out.Apiary.ID, out.Apiary.Name = r.ApiaryID, r.ApiaryName
	out.Hives = make([]roundHiveJSON, 0, len(r.Hives))
	for _, h := range r.Hives {
		rh := roundHiveJSON{
			ID: h.ID, Name: h.Name, Status: levelOK, Alerts: []string{},
			OpenInspectionID: h.OpenInspection, DoneInspectionID: h.DoneInspection, ActiveQueen: activeQueenOut(h.ActiveQueen),
		}
		if h.Warn {
			rh.Status = levelWarn
		}
		if h.Last != nil {
			o := h.Last.RoundObservations
			rh.Last = &roundLastJSON{
				Date: store.FormatTime(h.Last.Date), QueenSeen: o.QueenSeen, Eggs: o.Eggs, QueenCells: o.QueenCells,
				Temperament: o.Temperament, BroodFrames: o.BroodFrames, StoresFrames: o.StoresFrames,
			}
		}
		if h.LastFeeding != nil {
			t := store.FormatTime(*h.LastFeeding)
			rh.LastFeeding = &t
		}
		if h.LastTreatment != nil {
			t := store.FormatTime(*h.LastTreatment)
			rh.LastTreatment = &t
		}
		out.Hives = append(out.Hives, rh)
	}
	return out
}

// round is GET /api/today/round/{apiaryId}: the active hives of the apiary
// with what the round prefills (getRound of Stockkarte).
func (s *server) round(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := uuidField("apiaryId", r.PathValue("apiaryId"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	round, err := s.Store.Round(r.Context(), s.actor(r, sess), apiary)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, roundOut(round))
}
