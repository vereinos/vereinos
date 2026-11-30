package api

import (
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// approvalView is the answer of a reversal with four eyes on.
type approvalView struct {
	Approval store.Approval `json:"approval"`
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
	writeJSON(w, http.StatusAccepted, approvalView{Approval: a})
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

// listApprovals is GET /api/approvals[?state=]: every approval, or those
// in one state, oldest first; a sub cash box sees those on its accounts.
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
		if inApprovalScope(sc, a) {
			a.Mine = a.RequestedBy(sess.Sub)
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, approvalsView{Approvals: out})
}

// approvalInScope reads the approval of the path; one outside sc does not
// exist (404).
func (s *server) approvalInScope(w http.ResponseWriter, r *http.Request, sc scope) (store.Approval, bool) {
	a, err := s.Store.Approval(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return store.Approval{}, false
	}
	if !inApprovalScope(sc, a) {
		apiError(w, http.StatusNotFound, "not_found")
		return store.Approval{}, false
	}
	return a, true
}

// getApproval is GET /api/approvals/{id}.
func (s *server) getApproval(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	a, ok := s.approvalInScope(w, r, sc)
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

// confirmApproval is POST /api/approvals/{id}/confirm: another account
// than the requesting one, with finanzen.bestaetigen or finanzen.buchen,
// confirms the payload it was shown (payload_sha256; missing or another
// is 409 payload_mismatch); the effect runs from the stored payload.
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
	sum := ""
	if in.PayloadSHA256 != nil {
		sum = *in.PayloadSHA256
	}
	a, err := s.Store.ConfirmApproval(r.Context(), r.PathValue("id"), sum, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	a.Mine = a.RequestedBy(sess.Sub)
	writeJSON(w, http.StatusOK, a)
}

// cancelApproval is POST /api/approvals/{id}/cancel: WITHDRAWN for the
// requesting account, DECLINED for another with finanzen.bestaetigen or
// finanzen.buchen. A sub cash box withdraws only its own approvals on its
// accounts: one outside its scope does not exist (404), one of another
// account is 403.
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
		a, ok := s.approvalInScope(w, r, sc)
		if !ok {
			return
		}
		if !a.RequestedBy(sess.Sub) {
			apiError(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	a, err := s.Store.CancelApproval(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	a.Mine = a.RequestedBy(sess.Sub)
	writeJSON(w, http.StatusOK, a)
}
