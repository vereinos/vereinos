package api

import (
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// approvalView is the answer of a request with four eyes on; notified
// is whether the core took the notification finanzen.approval.
type approvalView struct {
	Approval store.Approval `json:"approval"`
	Notified bool           `json:"notified"`
}

// approvalsView is GET /api/approvals.
type approvalsView struct {
	Approvals []store.Approval `json:"approvals"`
}

// requestReverse answers POST /api/entries/{id}/reverse with four eyes
// on: 202 with the PENDING approval, nothing booked. The scope was
// checked by reverseEntry.
func (s *server) requestReverse(w http.ResponseWriter, r *http.Request, sess *session.Session, bookedOn, reason string) {
	a, err := s.Store.RequestReverse(r.Context(), r.PathValue("id"), bookedOn, reason, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, approvalView{Approval: a, Notified: s.notifyApproval(r, a)})
}

// approvalRights open the routes of approvals; mayDecide then decides by
// action.
var approvalRights = []string{RightBook, RightConfirm, RightClose, RightSetup}

// mayDecide reports whether sess may confirm or decline an approval of
// action (docs/finanzen-verfahren.md section 16): it holds every right
// of one of the groups of the action. A reversal buchen or bestaetigen,
// switching four eyes off bestaetigen or einrichten (not buchen: those it
// controls do not switch it off for each other), closing a year
// abschliessen or bestaetigen (as reopening it, E15), opening or closing
// a cash box bestaetigen or einrichten and buchen together (who may do it
// alone without four eyes, R3-j), a change of an account bestaetigen or
// einrichten (who may make it without four eyes, F4d-vi), a count with a
// difference buchen or bestaetigen (who may count, F4d-vii; a sub cash
// box never), a change of notify_role bestaetigen or einrichten (F4d-ix;
// a sub cash box never sees it, it has no account). An unknown action
// nobody. The UI has the same table
// (lib/rights.ts).
func mayDecide(action string, sess *session.Session) bool {
	var groups [][]string
	switch action {
	case store.ActionReverse, store.ActionCountDifference:
		groups = [][]string{{RightBook}, {RightConfirm}}
	case store.ActionFourEyesOff:
		groups = [][]string{{RightConfirm}, {RightSetup}}
	case store.ActionCloseYear:
		groups = [][]string{{RightClose}, {RightConfirm}}
	case store.ActionOpenCashBox, store.ActionCloseCashBox:
		groups = [][]string{{RightConfirm}, {RightSetup, RightBook}}
	case store.ActionAccountChange, store.ActionSettingChange:
		groups = [][]string{{RightConfirm}, {RightSetup}}
	}
	return slices.ContainsFunc(groups, func(rights []string) bool {
		return !slices.ContainsFunc(rights, func(r string) bool { return !sess.Has(r) })
	})
}

// approvalVisible reports whether sess sees a in sc: a sub cash box those
// on its accounts (inApprovalScope), every other session those it may
// decide or requested itself.
func approvalVisible(sess *session.Session, sc scope, a store.Approval) bool {
	if !sc.all {
		return inApprovalScope(sc, a)
	}
	return a.RequestedBy(sess.Sub) || mayDecide(a.Action, sess)
}

// inApprovalScope reports whether every account a touches is in sc; an
// approval without accounts is only in the scope of every account.
func inApprovalScope(sc scope, a store.Approval) bool {
	if sc.all {
		return true
	}
	accounts := a.Accounts()
	return len(accounts) > 0 && !slices.ContainsFunc(accounts, func(id string) bool { return !sc.has(id) })
}

// listApprovals is GET /api/approvals[?state=]: every approval the
// session sees (approvalVisible), or those in one state, oldest first.
func (s *server) listApprovals(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	q := r.URL.Query()
	if len(q["state"]) > 1 {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	list, err := s.Store.Approvals(r.Context(), q.Get("state"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []store.Approval{}
	for _, a := range list {
		if approvalVisible(sess, sc, a) {
			a.Mine = a.RequestedBy(sess.Sub)
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, approvalsView{Approvals: out})
}

// visibleApproval reads the approval of the path; one the session does
// not see (approvalVisible) does not exist (404).
func (s *server) visibleApproval(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) (store.Approval, bool) {
	a, err := s.Store.Approval(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return store.Approval{}, false
	}
	if !approvalVisible(sess, sc, a) {
		apiError(w, http.StatusNotFound, "not_found")
		return store.Approval{}, false
	}
	return a, true
}

// getApproval is GET /api/approvals/{id}.
func (s *server) getApproval(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	a, ok := s.visibleApproval(w, r, sess, sc)
	if !ok {
		return
	}
	a.Mine = a.RequestedBy(sess.Sub)
	writeJSON(w, http.StatusOK, a)
}

// confirmApprovalInput is POST /api/approvals/{id}/confirm.
type confirmApprovalInput struct {
	Confirm       bool    `json:"confirm"`
	PayloadSHA256 *string `json:"payload_sha256"`
}

// mayAct answers 403 forbidden unless sess requested the approval of the
// path or may decide it (mayDecide); a missing one is 404. It returns the
// approval as read. The action of an approval never changes, so the check
// holds for the store call that follows.
func (s *server) mayAct(w http.ResponseWriter, r *http.Request, sess *session.Session) (store.Approval, bool) {
	a, err := s.Store.Approval(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return store.Approval{}, false
	}
	if !a.RequestedBy(sess.Sub) && !mayDecide(a.Action, sess) {
		apiError(w, http.StatusForbidden, "forbidden")
		return store.Approval{}, false
	}
	return a, true
}

// confirmApproval is POST /api/approvals/{id}/confirm: another account
// than the requesting one, with a right of mayDecide for the action,
// confirms the payload it was shown (payload_sha256; missing or another
// is 409 payload_mismatch); the effect runs from the stored payload. The
// requesting account gets 403 same_person from the store. A change of
// notify_role to a role asks the core again whether the club has it (422
// unknown_role, 503 core_unavailable; F4d-ix): the approval stays
// PENDING. A confirmed change of a sub cash box tells notify_role as
// putSubCash does.
func (s *server) confirmApproval(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in confirmApprovalInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	a, ok := s.mayAct(w, r, sess)
	if !ok {
		return
	}
	sum := ""
	if in.PayloadSHA256 != nil {
		sum = *in.PayloadSHA256
	}
	// Only a confirmation that could take effect asks the core: the
	// requesting account and a stale hash get their answer from the store.
	if role, ok := store.RequestedNotifyRole(a); ok && role != nil && a.State == store.ApprovalPending && !a.RequestedBy(sess.Sub) &&
		sum == a.PayloadSHA256 {
		if err := s.checkRole(r.Context(), *role); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	a, err := s.Store.ConfirmApproval(r.Context(), r.PathValue("id"), sum, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.notifyScopeOf(r, a)
	a.Mine = a.RequestedBy(sess.Sub)
	writeJSON(w, http.StatusOK, a)
}

// cancelApproval is POST /api/approvals/{id}/cancel: WITHDRAWN for the
// requesting account, DECLINED for another with a right of mayDecide for
// the action (403 otherwise). A sub cash box withdraws only its own
// approvals on its accounts: one outside its scope does not exist (404),
// one of another account is 403.
func (s *server) cancelApproval(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	var in decisionInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	if !sc.all {
		a, ok := s.visibleApproval(w, r, sess, sc)
		if !ok {
			return
		}
		if !a.RequestedBy(sess.Sub) {
			apiError(w, http.StatusForbidden, "forbidden")
			return
		}
	} else if _, ok := s.mayAct(w, r, sess); !ok {
		return
	}
	a, err := s.Store.CancelApproval(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	a.Mine = a.RequestedBy(sess.Sub)
	writeJSON(w, http.StatusOK, a)
}
