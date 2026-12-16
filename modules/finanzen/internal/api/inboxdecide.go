package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The decisions of the ledger inbox (F8-ii): the proposal of a row, and
// book, match, ignore and decide a conflict. Every refusal answers with
// a code; the entries named in an answer are ones GET /api/entries shows
// to the same session.

// inboxN is the row of the path; false for anything but a positive
// number.
func inboxN(r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	return n, err == nil && n > 0
}

// decideFail answers the refusals of a decision, then those of fail.
func (s *server) decideFail(w http.ResponseWriter, r *http.Request, err error) {
	var first *store.ReverseFirstError
	var known *store.LineKeyKnownError
	var dup *store.DuplicateError
	switch {
	case errors.Is(err, store.ErrInboxDecided):
		apiError(w, http.StatusConflict, "inbox_decided")
	case errors.Is(err, store.ErrInboxConflict):
		apiError(w, http.StatusConflict, "inbox_conflict")
	case errors.Is(err, store.ErrConflictMismatch):
		apiError(w, http.StatusConflict, "conflict_mismatch")
	case errors.Is(err, store.ErrUseMatch):
		apiError(w, http.StatusConflict, "use_match")
	case errors.Is(err, store.ErrAmountMismatch):
		apiError(w, http.StatusBadRequest, "amount_mismatch")
	case errors.Is(err, store.ErrEntryMismatch):
		apiError(w, http.StatusConflict, "entry_mismatch")
	case errors.Is(err, store.ErrEntryLinked):
		apiError(w, http.StatusConflict, "entry_linked")
	case errors.As(err, &first):
		body := map[string]any{"error": "reverse_first", "entry_id": first.EntryID}
		if first.ApprovalID != nil {
			body["approval_id"] = *first.ApprovalID
		}
		writeJSON(w, http.StatusConflict, body)
	case errors.As(err, &known):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "line_key_known", "entry_id": known.EntryID})
	case errors.As(err, &dup):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "possible_duplicate", "duplicates": dup.Entries})
	default:
		s.fail(w, r, err)
	}
}

// getInboxProposal is GET /api/inbox/{n}: the id of an open approval
// REVERSE only for a session that may decide it, approval_pending for
// every reader.
func (s *server) getInboxProposal(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	p, err := s.Store.InboxProposal(r.Context(), n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if rv := p.Proposal.Reverse; rv != nil && !mayDecide(store.ActionReverse, sess) {
		rv.ApprovalID = nil
	}
	writeJSON(w, http.StatusOK, p)
}

// bookInbox is POST /api/inbox/{n}/book: area and category_id are
// required on each line, booked_on and text default to the row's.
func (s *server) bookInbox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		PayloadSHA256    string      `json:"payload_sha256"`
		AccountID        string      `json:"account_id"`
		BookedOn         *string     `json:"booked_on"`
		Text             *string     `json:"text"`
		Lines            []lineInput `json:"lines"`
		ConfirmDuplicate bool        `json:"confirm_duplicate"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	// An explicit empty day or text is not the default.
	if in.AccountID == "" || (in.BookedOn != nil && *in.BookedOn == "") || (in.Text != nil && *in.Text == "") {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	bi := store.BookInboxInput{PayloadSHA256: in.PayloadSHA256, AccountID: in.AccountID, ConfirmDuplicate: in.ConfirmDuplicate}
	if in.BookedOn != nil {
		bi.BookedOn = *in.BookedOn
	}
	if in.Text != nil {
		bi.Text = *in.Text
	}
	for _, l := range in.Lines {
		bi.Lines = append(bi.Lines, store.NewLine(l))
	}
	out, err := s.Store.BookInbox(r.Context(), n, bi, sess.Sub)
	if err != nil {
		s.decideFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// matchInbox is POST /api/inbox/{n}/match.
func (s *server) matchInbox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		PayloadSHA256 string `json:"payload_sha256"`
		EntryID       string `json:"entry_id"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.MatchInbox(r.Context(), n, in.PayloadSHA256, in.EntryID, sess.Sub)
	if err != nil {
		s.decideFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// getInboxCandidates is GET /api/inbox/{n}/candidates?from=&to=&q=&limit=:
// the entries the row can be matched with (store.InboxCandidates). q is
// never logged; an unknown parameter or one given twice is invalid.
func (s *server) getInboxCandidates(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	params := r.URL.Query()
	q := store.CandidateQuery{Limit: store.CandidatesDefault}
	for k, v := range params {
		if len(v) != 1 {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		switch k {
		case "from":
			q.From = v[0]
		case "to":
			q.To = v[0]
		case "q":
			q.Q = strings.TrimSpace(v[0])
		case "limit":
			l, err := strconv.Atoi(v[0])
			if err != nil {
				s.fail(w, r, store.ErrInvalid)
				return
			}
			q.Limit = l
		default:
			s.fail(w, r, store.ErrInvalid)
			return
		}
	}
	out, err := s.Store.InboxCandidates(r.Context(), n, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ignoreInbox is POST /api/inbox/{n}/ignore.
func (s *server) ignoreInbox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		PayloadSHA256 string `json:"payload_sha256"`
		Reason        string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.IgnoreInbox(r.Context(), n, in.PayloadSHA256, in.Reason, sess.Sub)
	if err != nil {
		s.decideFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// decideInboxConflict is POST /api/inbox/{n}/conflict.
func (s *server) decideInboxConflict(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		ConflictSHA256 string `json:"conflict_sha256"`
		Decision       string `json:"decision"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.DecideInboxConflict(r.Context(), n, in.ConflictSHA256, in.Decision, sess.Sub)
	if err != nil {
		s.decideFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// reopenFail answers the refusals of taking back an ignore, then those of
// fail.
func (s *server) reopenFail(w http.ResponseWriter, r *http.Request, err error) {
	var refused *store.ReopenError
	switch {
	case errors.As(err, &refused) && errors.Is(err, store.ErrNotIgnored):
		body := map[string]any{"error": "not_ignored"}
		if refused.Why != "" {
			body["why"] = refused.Why
		}
		writeJSON(w, http.StatusConflict, body)
	case errors.As(err, &refused):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "not_reopenable", "why": refused.Why})
	default:
		s.fail(w, r, err)
	}
}

// reopenInbox is POST /api/inbox/{n}/reopen; its JSON body is not read.
func (s *server) reopenInbox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	out, err := s.Store.ReopenInbox(r.Context(), n, sess.Sub)
	if err != nil {
		s.reopenFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// unlinkFail answers the refusals of taking back a link, then those of
// fail.
func (s *server) unlinkFail(w http.ResponseWriter, r *http.Request, err error) {
	var refused *store.UnlinkError
	switch {
	case errors.As(err, &refused) && errors.Is(err, store.ErrNotMatched):
		apiError(w, http.StatusConflict, "not_matched")
	case errors.As(err, &refused):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "not_unlinkable", "why": refused.Why})
	default:
		s.fail(w, r, err)
	}
}

// unlinkInbox is POST /api/inbox/{n}/unlink; its JSON body is not read.
func (s *server) unlinkInbox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	n, ok := inboxN(r)
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	out, err := s.Store.UnlinkInbox(r.Context(), n, sess.Sub)
	if err != nil {
		s.unlinkFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
