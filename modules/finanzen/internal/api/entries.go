package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// defaultListLimit is the page of GET /api/entries without limit.
const defaultListLimit = 100

// lineInput is a line of POST /api/entries.
type lineInput struct {
	Area         string  `json:"area"`
	CategoryID   string  `json:"category_id"`
	CostCenterID *string `json:"cost_center_id"`
	AmountCents  int64   `json:"amount_cents"`
}

// entryInput is POST /api/entries. amount_cents is for TRANSFER only; an
// income or expense is the sum of its lines.
type entryInput struct {
	Kind        string      `json:"kind"`
	AccountID   string      `json:"account_id"`
	ToAccountID *string     `json:"to_account_id"`
	BookedOn    string      `json:"booked_on"`
	Text        string      `json:"text"`
	AmountCents *int64      `json:"amount_cents"`
	Lines       []lineInput `json:"lines"`
}

// bookInput is POST /api/entries: a booking, from the draft draft_id
// when it is set.
type bookInput struct {
	entryInput
	DraftID *string `json:"draft_id"`
}

// newEntry turns in into a booking, or ErrInvalid.
func (in entryInput) newEntry() (store.NewEntry, error) {
	ne := store.NewEntry{Kind: in.Kind, AccountID: in.AccountID, ToAccountID: in.ToAccountID, BookedOn: in.BookedOn, Text: in.Text}
	if in.AmountCents != nil {
		if in.Kind != store.BookTransfer {
			return store.NewEntry{}, store.ErrInvalid
		}
		ne.AmountCents = *in.AmountCents
	}
	for _, l := range in.Lines {
		ne.Lines = append(ne.Lines, store.NewLine(l))
	}
	return ne, nil
}

// entriesView is the answer of booking and reversing.
type entriesView struct {
	Entries []store.Entry `json:"entries"`
}

// inScope clears pair_account_id where the other half of a transfer lies
// outside sc: a sub cash box never learns the ID of an account it does
// not keep. Every answer with entries goes through it.
func inScope(sc scope, list ...store.Entry) []store.Entry {
	for i := range list {
		if p := list[i].PairAccountID; p != nil && !sc.has(*p) {
			list[i].PairAccountID = nil
		}
	}
	return list
}

// bookEntry is POST /api/entries. A sub cash box books on its accounts
// only (403; both of a transfer) and from its own drafts (404, checked
// by the store in the transaction that books).
func (s *server) bookEntry(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	var in bookInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	ne, err := in.newEntry()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !sc.has(in.AccountID) || (in.ToAccountID != nil && !sc.has(*in.ToAccountID)) {
		apiError(w, http.StatusForbidden, "forbidden")
		return
	}
	var list []store.Entry
	if in.DraftID != nil {
		list, err = s.Store.BookDraft(r.Context(), *in.DraftID, ne, sess.Sub, sc.has)
	} else {
		list, err = s.Store.BookEntries(r.Context(), []store.NewEntry{ne}, store.Source{Kind: store.SourceManual}, sess.Sub)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, entriesView{Entries: inScope(sc, list...)})
}

// reverseEntry is POST /api/entries/{id}/reverse. For a sub cash box an
// entry on another account, or a transfer with a half there, does not
// exist (404). With four eyes on it books nothing and answers 202 with
// the approval (requestReverse).
func (s *server) reverseEntry(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	if !sc.all {
		accounts, err := s.Store.EntryAccounts(r.Context(), r.PathValue("id"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if slices.ContainsFunc(accounts, func(id string) bool { return !sc.has(id) }) {
			apiError(w, http.StatusNotFound, "not_found")
			return
		}
	}
	var in struct {
		BookedOn *string `json:"booked_on"`
		Reason   *string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.BookedOn == nil || in.Reason == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	list, err := s.Store.ReverseEntry(r.Context(), r.PathValue("id"), *in.BookedOn, *in.Reason, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requestReverse(w, r, sess, *in.BookedOn, *in.Reason)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, entriesView{Entries: inScope(sc, list...)})
}

// listView is GET /api/entries; more says a further page follows after
// the number of the last entry.
type listView struct {
	Entries []store.Entry `json:"entries"`
	More    bool          `json:"more"`
}

// listEntries is GET /api/entries?account_id=&year=[&after=][&limit=]:
// account_id and year are required, each parameter at most once.
func (s *server) listEntries(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	q := r.URL.Query()
	one := func(name string, required bool) (string, bool) {
		v, ok := q[name]
		switch {
		case !ok:
			return "", !required
		case len(v) != 1:
			return "", false
		}
		return v[0], true
	}
	account, ok1 := one("account_id", true)
	yearText, ok2 := one("year", true)
	afterText, ok3 := one("after", false)
	limitText, ok4 := one("limit", false)
	year, ok5 := parseYear(yearText)
	after, ok6 := number(afterText, 0)
	limit, ok7 := number(limitText, defaultListLimit)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 || account == "" {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !sc.has(account) {
		apiError(w, http.StatusForbidden, "forbidden")
		return
	}
	list, more, err := s.Store.Entries(r.Context(), account, year, after, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listView{Entries: inScope(sc, list...), More: more})
}

// number parses a decimal of at most 9 digits; "" is def.
func number(v string, def int) (int, bool) {
	if v == "" {
		return def, true
	}
	if len(v) > 9 {
		return 0, false
	}
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(v)
	return n, err == nil
}

func (s *server) getEntry(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	e, err := s.Store.Entry(r.Context(), r.PathValue("id"))
	if err == nil && !sc.has(e.AccountID) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inScope(sc, e)[0])
}

func (s *server) verifyChain(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	res, err := s.Store.VerifyChain(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
