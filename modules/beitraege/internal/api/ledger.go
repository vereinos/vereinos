package api

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// The booking suggestions for the cash book (provides.ledger,
// sdk/pflicht-endpunkte.md "Buchungsvorschläge"): GET /vos/ledger and
// GET /vos/ledger/ids behind vosauth.CallGuard. Collections, returns,
// their bank fees and day totals of payments leave the module, never a
// member, a mandate or a reason code (store/ledger.go).

// Limits of vos-ledger.v1 and vos-ledger-ids.v1 (vosconform.MaxLedgerPage,
// MaxLedgerIDsPage, MaxLedgerSeq; a test keeps them equal). The module
// does not link vosconform, which embeds every schema.
const (
	maxLedgerPage    = 200
	maxLedgerIDsPage = 2000
	maxLedgerSeq     = 1<<53 - 1
	minLedgerYear    = 2000
	maxLedgerYear    = 2100
)

// ledgerParam reads the one value of name, digits only, from lo to hi.
func ledgerParam(q url.Values, name string, lo, hi int64) (int64, bool) {
	v := q[name]
	if len(v) != 1 || v[0] == "" || len(v[0]) > 16 {
		return 0, false
	}
	for _, c := range v[0] {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(v[0], 10, 64)
	return n, err == nil && n >= lo && n <= hi
}

// ledgerReady answers 503 unavailable while a restore waits for its
// confirmation: the cash book must not read seq rolled back under the
// old epoch. AckRestore sets a new one.
func (s *server) ledgerReady(w http.ResponseWriter, r *http.Request) bool {
	st, err := s.Store.Restore(r.Context())
	if err != nil {
		s.vosFail(w, r, err)
		return false
	}
	if st.Locked {
		apiError(w, http.StatusServiceUnavailable, "unavailable")
		return false
	}
	return true
}

// ledger is GET /vos/ledger?after=&limit= in vos-ledger.v1.
func (s *server) ledger(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	after, okAfter := ledgerParam(q, "after", 0, maxLedgerSeq)
	limit, okLimit := ledgerParam(q, "limit", 1, maxLedgerPage)
	if !okAfter || !okLimit {
		apiError(w, http.StatusBadRequest, "invalid")
		return
	}
	if !s.ledgerReady(w, r) {
		return
	}
	p, err := s.Store.Ledger(r.Context(), after, int(limit))
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string              `json:"contract"`
		Module   string              `json:"module"`
		Epoch    string              `json:"epoch"`
		Head     int64               `json:"head"`
		Entries  []store.LedgerEntry `json:"entries"`
	}{"vos-ledger.v1", s.ModuleID, p.Epoch, p.Head, p.Entries})
}

// ledgerIDs is GET /vos/ledger/ids?year=&after=&limit= in
// vos-ledger-ids.v1.
func (s *server) ledgerIDs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	year, okYear := ledgerParam(q, "year", minLedgerYear, maxLedgerYear)
	after, okAfter := ledgerParam(q, "after", 0, maxLedgerSeq)
	limit, okLimit := ledgerParam(q, "limit", 1, maxLedgerIDsPage)
	if !okYear || !okAfter || !okLimit {
		apiError(w, http.StatusBadRequest, "invalid")
		return
	}
	if !s.ledgerReady(w, r) {
		return
	}
	p, err := s.Store.LedgerIDs(r.Context(), int(year), after, int(limit))
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string           `json:"contract"`
		Module   string           `json:"module"`
		Epoch    string           `json:"epoch"`
		Year     int64            `json:"year"`
		IDs      []store.LedgerID `json:"ids"`
	}{"vos-ledger-ids.v1", s.ModuleID, p.Epoch, year, p.IDs})
}
