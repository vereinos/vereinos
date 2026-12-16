package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// settingsView is GET /api/settings: the settings, the state of the data
// key and whether a restore waits for confirmation.
type settingsView struct {
	store.Settings
	KeyState       store.KeyState `json:"key_state"`
	RestorePending bool           `json:"restore_pending"`
}

// settingsRequested is PUT /api/settings that requested FOUR_EYES_OFF
// or a SETTING_CHANGE of notify_role (202): the settings saved, the approval and whether the core took the
// notification finanzen.approval.
type settingsRequested struct {
	Settings settingsView   `json:"settings"`
	Approval store.Approval `json:"approval"`
	Notified bool           `json:"notified"`
}

func (s *server) settingsView(ctx context.Context, st store.Settings) (settingsView, error) {
	pending, err := s.Store.RestorePending(ctx)
	if err != nil {
		return settingsView{}, err
	}
	return settingsView{Settings: st, KeyState: s.Store.KeyState(), RestorePending: pending}, nil
}

func (s *server) writeSettings(w http.ResponseWriter, r *http.Request, st store.Settings) {
	v, err := s.settingsView(r.Context(), st)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	st, err := s.Store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeSettings(w, r, st)
}

// putSettings saves the settings. A notify_role must be a role of the
// club (422 unknown_role); the core is asked only then. With four eyes on,
// four_eyes false and a notify_role with another effective role each save
// the other fields and answer 202 with the approval FOUR_EYES_OFF or
// SETTING_CHANGE (409 approval_pending while one of its kind is open; both
// in one call 400 invalid). The notification of a SETTING_CHANGE goes to
// the role as it is, before the change.
func (s *server) putSettings(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in store.SettingsInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.NotifyRole != nil {
		if err := s.checkRole(r.Context(), *in.NotifyRole); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	st, a, err := s.Store.PutSettings(r.Context(), in, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a == nil {
		s.writeSettings(w, r, st)
		return
	}
	v, err := s.settingsView(r.Context(), st)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, settingsRequested{Settings: v, Approval: *a, Notified: s.notifyApproval(r, *a)})
}

func (s *server) checkRole(ctx context.Context, role string) error {
	if s.Directory == nil {
		return errCoreUnavailable
	}
	known, err := s.Directory.RoleKnown(ctx, role)
	switch {
	case err != nil:
		return errCoreUnavailable
	case !known:
		return errUnknownRole
	}
	return nil
}

func (s *server) listYears(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	years, err := s.Store.Years(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, years)
}

func (s *server) openYear(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		Year *int `json:"year"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Year == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	y, err := s.Store.OpenYear(r.Context(), *in.Year, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, y)
}

// yearPattern is a year in a path or query: four digits, no sign.
var yearPattern = regexp.MustCompile(`^[0-9]{4}$`)

func parseYear(v string) (int, bool) {
	if !yearPattern.MatchString(v) {
		return 0, false
	}
	y, err := strconv.Atoi(v)
	return y, err == nil
}

// accountsView is GET /api/accounts: year is null without ?year=, and so
// is every opening_cents then.
type accountsView struct {
	Year     *int                       `json:"year"`
	Accounts []store.AccountWithOpening `json:"accounts"`
}

func (s *server) listAccounts(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	var view accountsView
	year := 0
	if values, ok := r.URL.Query()["year"]; ok {
		y, valid := 0, len(values) == 1
		if valid {
			y, valid = parseYear(values[0])
		}
		if !valid {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		year, view.Year = y, &y
	}
	list, err := s.Store.Accounts(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view.Accounts = slices.DeleteFunc(list, func(a store.AccountWithOpening) bool { return !sc.has(a.ID) })
	writeJSON(w, http.StatusOK, view)
}

// createAccount is POST /api/accounts; with four eyes on 202 with the
// approval ACCOUNT_CHANGE (CREATE), nothing created.
func (s *server) createAccount(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in store.AccountInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Store.CreateAccount(r.Context(), in, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) { return s.Store.RequestCreateAccount(r.Context(), in, sess.Sub) })
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// patchAccount changes name, default_area, cash_mode, iban_last4 or
// active; code, kind and any other field are unknown to the decoder and
// answer 400 invalid. With four eyes on, deactivating or another cash
// mode is 202 with the approval ACCOUNT_CHANGE, nothing changed.
func (s *server) patchAccount(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var p store.AccountPatch
	if err := decode(r, &p); err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Store.PatchAccount(r.Context(), r.PathValue("id"), p, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) {
			return s.Store.RequestPatchAccount(r.Context(), r.PathValue("id"), p, sess.Sub)
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// putOpening is PUT /api/accounts/{id}/opening/{year}; with four eyes on
// a change is 202 with the approval ACCOUNT_CHANGE (OPENING).
func (s *server) putOpening(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	var in struct {
		AmountCents *int64 `json:"amount_cents"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.AmountCents == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	o, err := s.Store.SetOpening(r.Context(), r.PathValue("id"), year, *in.AmountCents, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) {
			return s.Store.RequestOpening(r.Context(), r.PathValue("id"), year, *in.AmountCents, sess.Sub)
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}
