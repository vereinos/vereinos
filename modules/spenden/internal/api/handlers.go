package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/exemption"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
)

// settingsView is GET /api/settings: the club data, the state of the
// data key, whether a restore waits for confirmation, the time of the
// data after the last restore and the next number of every year.
type settingsView struct {
	store.Settings
	KeyState       store.KeyState `json:"key_state"`
	RestorePending bool           `json:"restore_pending"`
	RestoredAt     *string        `json:"restored_at"`
	NextNumbers    map[string]int `json:"next_numbers"`
}

func (s *server) settingsView(ctx context.Context, st store.Settings) (settingsView, error) {
	pending, err := s.Store.RestoreLocked(ctx)
	if err != nil {
		return settingsView{}, err
	}
	next, err := s.Store.NextNumbers(ctx)
	if err != nil {
		return settingsView{}, err
	}
	view := settingsView{Settings: st, KeyState: s.Store.KeyState(), RestorePending: pending, RestoredAt: s.Store.RestoredAt(),
		NextNumbers: make(map[string]int, len(next))}
	for year, n := range next {
		view.NextNumbers[strconv.Itoa(year)] = n
	}
	return view, nil
}

// confirmBackup is POST /api/settings/backup-confirmed {confirm: true}:
// a backup of the core with core.key is set up.
func (s *server) confirmBackup(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	st, err := s.Store.ConfirmBackup(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.settingsView(r.Context(), st)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// mailCounts is GET /api/settings/mail: the mails "receipt ready" per
// state, only counts.
func (s *server) mailCounts(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	c, err := s.Store.MailCounts(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// coreClub is GET /api/settings/core-club: the name of the club at the
// core, for the setup wizard to fill an empty field and for a hint when
// the saved name differs; null when the core has none, does not answer
// (at most coredir.ClubTimeout) or sign-in is not configured. Always 200,
// apart from GET /api/settings, so that neither waits for or fails on the
// core.
func (s *server) coreClub(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	var name *string
	if s.Directory != nil {
		if n := strings.TrimSpace(s.Directory.ClubName(r.Context())); n != "" {
			name = &n
		}
	}
	writeJSON(w, http.StatusOK, map[string]*string{"name": name})
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	st, err := s.Store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.settingsView(r.Context(), st)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// putSettings saves the club data. A notify_role must be a role of the
// club (422 unknown_role); the core is asked only then.
func (s *server) putSettings(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in store.SettingsInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in, err := in.Validate()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.NotifyRole != nil {
		if err := s.checkRole(r.Context(), *in.NotifyRole); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	st, err := s.Store.PutSettings(r.Context(), in, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.settingsView(r.Context(), st)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *server) checkRole(ctx context.Context, role string) error {
	if s.Directory == nil {
		return errCoreUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	known, err := s.Directory.RoleKnown(ctx, role)
	switch {
	case err != nil:
		return errCoreUnavailable
	case !known:
		return errUnknownRole
	}
	return nil
}

func (s *server) listExemptions(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	list, err := s.Store.Exemptions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// statusView is GET /api/exemptions/status; the days are null when the
// state is missing.
type statusView struct {
	State      string  `json:"state"`
	ValidUntil *string `json:"valid_until"`
	WarnFrom   *string `json:"warn_from"`
	BasisID    *string `json:"basis_id"`
}

func (s *server) exemptionStatus(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	res, err := s.Store.ExemptionStatus(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view := statusView{State: res.State}
	if res.State != exemption.Missing {
		until, warn, id := res.ValidUntil.Format(time.DateOnly), res.WarnFrom.Format(time.DateOnly), res.BasisID
		view.ValidUntil, view.WarnFrom, view.BasisID = &until, &warn, &id
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *server) createExemption(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in store.ExemptionInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	e, err := s.Store.CreateExemption(r.Context(), in, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *server) deleteExemption(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteExemption(r.Context(), r.PathValue("id"), sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
