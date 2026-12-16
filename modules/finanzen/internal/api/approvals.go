package api

import (
	"maps"
	"net/http"
	"slices"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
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

// deciderGroups are the groups of rights of which one, held whole,
// decides an approval of action (docs/finanzen-verfahren.md section 16),
// finanzen.lesen not counted (mayDecide adds it). A reversal buchen or
// bestaetigen, switching four eyes off bestaetigen or einrichten (not
// buchen: those it controls do not switch it off for each other), closing
// a year abschliessen or bestaetigen (as reopening it, E15), opening or
// closing a cash box bestaetigen or einrichten and buchen together (who
// may do it alone without four eyes, R3-j), a change of an account
// bestaetigen or einrichten (who may make it without four eyes, F4d-vi),
// a count with a difference buchen or bestaetigen (who may count,
// F4d-vii; a sub cash box never), a change of notify_role bestaetigen or
// einrichten (F4d-ix; a sub cash box never sees it, it has no account).
// An unknown action none.
func deciderGroups(action string) [][]string {
	switch action {
	case store.ActionReverse, store.ActionCountDifference:
		return [][]string{{RightBook}, {RightConfirm}}
	case store.ActionFourEyesOff, store.ActionAccountChange, store.ActionSettingChange:
		return [][]string{{RightConfirm}, {RightSetup}}
	case store.ActionCloseYear:
		return [][]string{{RightClose}, {RightConfirm}}
	case store.ActionOpenCashBox, store.ActionCloseCashBox:
		return [][]string{{RightConfirm}, {RightSetup, RightBook}}
	}
	return nil
}

// inDeciderGroup reports whether sess holds every right of one group of
// deciderGroups for action.
func inDeciderGroup(action string, sess *session.Session) bool {
	return slices.ContainsFunc(deciderGroups(action), func(rights []string) bool {
		return !slices.ContainsFunc(rights, func(r string) bool { return !sess.Has(r) })
	})
}

// mayDecide reports whether sess may confirm or decline an approval of
// action: finanzen.lesen with a group of deciderGroups. Who decides sees
// what is decided (balances, amounts, reasons, names); without lesen
// nobody does. The UI has the same table (lib/rights.ts).
func mayDecide(action string, sess *session.Session) bool {
	return sess.Has(RightRead) && inDeciderGroup(action, sess)
}

// refusal is the error code for sess that may not decide an approval of
// action: read_required when only finanzen.lesen is missing, forbidden
// otherwise; "" when it may.
func refusal(action string, sess *session.Session) string {
	switch {
	case mayDecide(action, sess):
		return ""
	case inDeciderGroup(action, sess):
		return "read_required"
	}
	return "forbidden"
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

// waitingView is GET /api/approvals/waiting: counts only, never an ID,
// an amount, an account, a name or a sub.
type waitingView struct {
	Waiting []waitingCount `json:"waiting"`
	Mine    int            `json:"mine"`
}

// waitingCount is the number of waiting approvals of one action.
type waitingCount struct {
	Action string `json:"action"`
	Count  int    `json:"count"`
}

// waitingApprovals is GET /api/approvals/waiting: how many PENDING
// approvals not yet expired wait, by action, among those of other
// accounts a group of deciderGroups could decide without finanzen.lesen,
// and how many the session requested itself (mine). It tells a session
// without lesen that something waits for it, not what (MissingReadPage).
func (s *server) waitingApprovals(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	list, err := s.Store.Approvals(r.Context(), store.ApprovalPending)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	counts := map[string]int{}
	out := waitingView{Waiting: []waitingCount{}}
	for _, a := range list {
		switch {
		case a.RequestedBy(sess.Sub):
			out.Mine++
		case inDeciderGroup(a.Action, sess):
			counts[a.Action]++
		}
	}
	for _, action := range slices.Sorted(maps.Keys(counts)) {
		out.Waiting = append(out.Waiting, waitingCount{Action: action, Count: counts[action]})
	}
	writeJSON(w, http.StatusOK, out)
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

// mayAct answers 403 unless sess requested the approval of the path or
// may decide it (mayDecide), with the code of refusal; a missing one is
// 404. It returns the
// approval as read. The action of an approval never changes, so the check
// holds for the store call that follows.
func (s *server) mayAct(w http.ResponseWriter, r *http.Request, sess *session.Session) (store.Approval, bool) {
	a, err := s.Store.Approval(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return store.Approval{}, false
	}
	if code := refusal(a.Action, sess); code != "" && !a.RequestedBy(sess.Sub) {
		apiError(w, http.StatusForbidden, code)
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
