package api

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// ScopeKind is the kind of notification of provides.notifications sent
// when the roles of a sub cash box change.
const ScopeKind = "finanzen.scope"

// scope is the set of accounts a request may see and change. The zero
// value is no account: a scope that is missing never means every one.
type scope struct {
	all      bool
	accounts map[string]bool
}

// everyAccount is the scope of a session with the right of the route.
var everyAccount = scope{all: true}

// has reports whether the account id is in the scope.
func (sc scope) has(id string) bool { return sc.all || sc.accounts[id] }

// ids are the accounts of a limited scope, sorted.
func (sc scope) ids() []string {
	out := make([]string, 0, len(sc.accounts))
	for id := range sc.accounts {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// subCashScope returns the accounts of the sub cash boxes of sess: those
// assigned to a role of the core whose holders include sess.Sub. Without
// finanzen.teilkasse it is empty and asks nobody. If the core does not
// tell the roles, it is errCoreUnavailable.
func (s *server) subCashScope(ctx context.Context, sess *session.Session) (scope, error) {
	if !sess.Has(RightSubCash) {
		return scope{}, nil
	}
	if s.Directory == nil {
		return scope{}, errCoreUnavailable
	}
	roles, err := s.Directory.RolesOf(ctx, sess.Sub)
	if err != nil {
		return scope{}, errCoreUnavailable
	}
	if len(roles) == 0 {
		return scope{}, nil
	}
	list, err := s.Store.SubCashes(ctx)
	if err != nil {
		return scope{}, err
	}
	sc := scope{accounts: map[string]bool{}}
	for _, a := range list {
		for _, role := range a.RoleIDs {
			if roles[role] {
				sc.accounts[a.AccountID] = true
			}
		}
	}
	return sc, nil
}

// subCashView is GET /api/sub-cash.
type subCashView struct {
	Assignments []store.SubCash `json:"assignments"`
}

func (s *server) listSubCash(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	list, err := s.Store.SubCashes(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, subCashView{Assignments: list})
}

// listRoles hands the UI the roles of the core with ID and name, to
// assign them to a sub cash box; never their holders. Nothing is kept or
// logged; without the core 503 core_unavailable.
func (s *server) listRoles(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	roles, err := s.Directory.Roles(r.Context())
	if err != nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": roles})
}

// putSubCash is PUT /api/accounts/{id}/sub-cash {"role_ids": […]}: it
// replaces the roles of the account, each checked at the core, and tells
// notify_role after the commit. A failed notification is logged without
// values and changes nothing. With four eyes on a change is 202 with the
// approval ACCOUNT_CHANGE (SUB_CASH), whose payload holds the roles before
// and after with their names at the core.
func (s *server) putSubCash(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		RoleIDs []string `json:"role_ids"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.RoleIDs == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if err := store.CheckRoleIDs(in.RoleIDs); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, role := range in.RoleIDs {
		if err := s.checkRole(r.Context(), role); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	acct, changed, err := s.Store.SetSubCash(r.Context(), r.PathValue("id"), in.RoleIDs, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) {
			names, err := s.roleNames(r.Context())
			if err != nil {
				return store.Approval{}, err
			}
			return s.Store.RequestSubCash(r.Context(), r.PathValue("id"), in.RoleIDs, names, sess.Sub)
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if changed {
		s.notifyScope(r, acct)
	}
	writeJSON(w, http.StatusOK, store.SubCash{AccountID: acct.ID, RoleIDs: slices.Sorted(slices.Values(in.RoleIDs))})
}

// roleNames are the names of the roles of the core by ID, for the payload
// of SUB_CASH; without the core errCoreUnavailable.
func (s *server) roleNames(ctx context.Context) (map[string]string, error) {
	if s.Directory == nil {
		return nil, errCoreUnavailable
	}
	roles, err := s.Directory.Roles(ctx)
	if err != nil {
		return nil, errCoreUnavailable
	}
	out := make(map[string]string, len(roles))
	for _, r := range roles {
		out[r.ID] = r.Name
	}
	return out, nil
}

// notifyScopeOf tells notify_role after a confirmed ACCOUNT_CHANGE of
// SUB_CASH that the roles of its account changed, as putSubCash does.
func (s *server) notifyScopeOf(r *http.Request, a store.Approval) {
	field, id := a.AccountChange()
	if a.State != store.ApprovalConfirmed || field != store.FieldSubCash {
		return
	}
	list, err := s.Store.Accounts(r.Context(), 0)
	if err != nil {
		s.log.WarnContext(r.Context(), "scope notification failed", "route", r.Pattern)
		return
	}
	for _, acct := range list {
		if acct.ID == id {
			s.notifyScope(r, acct.Account)
			return
		}
	}
}

// notifyScope tells notify_role that the roles of acct changed; the text
// names the account only.
func (s *server) notifyScope(r *http.Request, acct store.Account) {
	if s.Notifier == nil {
		return
	}
	ctx := r.Context()
	st, err := s.Store.Settings(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "scope notification failed", "route", r.Pattern)
		return
	}
	n := notify.Notification{
		Role: st.NotifyRole, Kind: ScopeKind, Importance: "normal",
		Title: notify.Text{"de": "Teilkasse geändert", "en": "Sub cash box changed"},
		Text: notify.Text{
			"de": "Die Funktionen, die die Kasse „" + acct.Name + "“ führen dürfen, wurden geändert.",
			"en": "The roles that may keep the cash box “" + acct.Name + "” were changed.",
		},
		// A new key per change: an account changed twice in 7 days is
		// told twice. No person in it.
		Key: "finanzen-scope-" + acct.ID + "-" + store.NewUUID(),
	}
	status, err := s.Notifier.Send(ctx, n)
	switch {
	case err != nil:
		s.log.WarnContext(ctx, "scope notification failed", "route", r.Pattern)
	case status != http.StatusAccepted:
		s.log.WarnContext(ctx, "scope notification refused", "route", r.Pattern, "status", status)
	}
}
