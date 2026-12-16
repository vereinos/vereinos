package api

import (
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The setup wizard (provides.setup in module.json): its state for the
// core at GET /vos/setup, for the UI at GET/PUT /api/setup. The progress
// comes from the data of the module, without a call to the core.

type stepsAnswer struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// vosSetup is GET /vos/setup in vos-setup.v1: no texts, no URL.
func (s *server) vosSetup(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.Setup(r.Context())
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string      `json:"contract"`
		Module   string      `json:"module"`
		State    string      `json:"state"`
		Steps    stepsAnswer `json:"steps"`
	}{"vos-setup.v1", s.ModuleID, st.State, stepsAnswer{st.Steps.Done(), store.SetupTotal}})
}

// getSetup is GET /api/setup: the state, each step done or not and the
// latest open fiscal year.
func (s *server) getSetup(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	st, err := s.Store.Setup(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// putSetup is PUT /api/setup {state}: later, dismissed or done. Nothing
// goes to the log beyond the request line, and no row to the audit log.
func (s *server) putSetup(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	var in struct {
		State *string `json:"state"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.State == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	st, err := s.Store.PutSetupState(r.Context(), *in.State)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
