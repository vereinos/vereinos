package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// me is GET /api/me: the rights of the session and where the UI loads the
// top bar from. No name, no subject.
func (s *server) me(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rights := sess.Rights
	if rights == nil {
		rights = []string{}
	}
	writeJSON(w, http.StatusOK, struct {
		Rights []string `json:"rights"`
		// CoreURL is where the UI loads the top bar from (sdk/topbar.md).
		CoreURL string `json:"coreUrl"`
		// Today is the day in the time zone of the club, for the bounds
		// of the dates the UI checks before sending.
		Today string `json:"today"`
	}{rights, s.CorePublicURL, s.Store.Today().Format(time.DateOnly)})
}

// feeTypeOut is a fee type of the core with the rate that applies today
// (null without one).
type feeTypeOut struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	DepartmentID   string         `json:"department_id"`
	DepartmentName string         `json:"department_name"`
	CurrentRate    *store.FeeRate `json:"current_rate"`
}

// feeTypes is GET /api/fee-types: the fee types of the core by
// department, each with the rate of today.
func (s *server) feeTypes(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	fts, err := s.Directory.FeeTypes(r.Context())
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: %w", errCoreUnavailable, err))
		return
	}
	rates, err := s.Store.CurrentRates(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]feeTypeOut, 0, len(fts))
	for _, ft := range fts {
		o := feeTypeOut{ID: ft.ID, Name: ft.Name, DepartmentID: ft.DepartmentID, DepartmentName: ft.DepartmentName}
		if rate, ok := rates[ft.ID]; ok {
			o.CurrentRate = &rate
		}
		out = append(out, o)
	}
	writeJSON(w, http.StatusOK, out)
}

// members is GET /api/members: pseudonym, names and member number of the
// register, live from the cache of the back channel (E2). Nothing of it is
// stored or logged.
func (s *server) members(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	out, err := s.Directory.Members(r.Context())
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: %w", errCoreUnavailable, err))
		return
	}
	writeJSON(w, http.StatusOK, out)
}
