package api

import (
	"context"
	"net/http"
	"time"
)

// The endpoints /vos/* for the core. They run behind vosauth.CallGuard:
// nothing here is reached without a valid call token. Export, erase,
// records and their errors have the forms of sdk/contracts (vos-*.v1,
// records vos-records.v2; sdk/pflicht-endpunkte.md). The module holds no
// data of members without an account: subject_kind=member has none.

const (
	// maxSubjectLen bounds the subject of export and erase.
	maxSubjectLen = 256
	// healthTimeout bounds the database check of /vos/health.
	healthTimeout = 2 * time.Second

	kindAccount = "account"
	kindMember  = "member"
)

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()
	status, code := "ok", http.StatusOK
	if err := s.Store.Ping(ctx); err != nil {
		s.log.ErrorContext(r.Context(), "health: database does not answer", "err", err)
		status, code = "unavailable", http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]string{"status": status, "version": s.Version})
}

// vosMethod lets only method through to h; any other gets 405 with Allow.
func vosMethod(method string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			apiError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h(w, r)
	}
}

// subject returns the one query parameter subject and subject_kind
// (account without it), or false after a 400.
func subject(w http.ResponseWriter, r *http.Request) (sub, kind string, ok bool) {
	q := r.URL.Query()
	values := q["subject"]
	if len(values) != 1 || values[0] == "" || len(values[0]) > maxSubjectLen {
		apiError(w, http.StatusBadRequest, "subject_required")
		return "", "", false
	}
	switch kinds := q["subject_kind"]; {
	case len(kinds) == 0:
		kind = kindAccount
	case len(kinds) == 1 && (kinds[0] == kindAccount || kinds[0] == kindMember):
		kind = kinds[0]
	default:
		apiError(w, http.StatusBadRequest, "invalid")
		return "", "", false
	}
	return values[0], kind, true
}

func (s *server) vosFail(w http.ResponseWriter, r *http.Request, err error) {
	s.log.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "err", err)
	apiError(w, http.StatusInternalServerError, "internal")
}

// memberExport is the export of a member: nothing.
type memberExport struct{}

// export is GET /vos/export?subject=[&subject_kind=member]. An account
// gets its *_by_sub references (no amounts, no names), the entries it
// booked (id, doc_no), the cash counts it saved (id, account, day), the
// years it closed (year, time), its signatures of audits (year, time,
// name), the audit drafts it opened, the requests to reopen a year it
// made (with its reason) or decided (without), the budget versions it
// created or adopted (id, year, version, state), the reserves it created
// and the moves of reserves it recorded (id, year, kind), the approvals it
// requested or decided (with their payload), the sources of the ledger
// inbox it connected (module, cutoff, time), the imports it took over
// (id, year, time) and its rows of audit_log. An
// unknown subject gets the same form, empty.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	sub, kind, ok := subject(w, r)
	if !ok {
		return
	}
	var data any = memberExport{}
	if kind == kindAccount {
		var err error
		if data, err = s.Store.ExportAccount(r.Context(), sub); err != nil {
			s.vosFail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Contract    string `json:"contract"`
		Module      string `json:"module"`
		SubjectKind string `json:"subject_kind"`
		Data        any    `json:"data"`
	}{"vos-export.v1", s.ModuleID, kind, data})
}

// erase is POST /vos/erase?subject=[&subject_kind=member]. An account is
// cleared in every *_by_sub column (audit_drafts.created_by_sub too),
// its sessions end, its rows of audit_log, its entries, its cash counts,
// its closings, its carry corrections and its signatures of audits stay
// (retained names audit_log, entries, cash_counts, year_closings,
// carry_corrections, audit_signatures and audits; all are records of the
// club, lit. c and f). Its open requests
// to reopen a year are withdrawn, its sub leaves every request that did
// not take effect; confirmed ones keep it (retained names
// year_reopenings). created_by_sub of its budget drafts is cleared;
// adopted budgets keep both subs (retained names budgets). created_by_sub
// of every reserve is cleared; moves keep recorded_by_sub (retained names
// reserve_moves). Its open approvals are withdrawn, its sub leaves every
// approval that did not take effect; confirmed ones keep it (retained
// names approvals). connected_by_sub and disconnected_by_sub of the
// ledger inbox are cleared, as
// is decided_by_sub but on booked and matched proposals (retained names
// ledger_inbox_decided_by) and conflict_decided_by_sub. The imports it
// took over keep created_by_sub, as its entries (retained names imports).
// A member has
// nothing to erase. It is idempotent.
func (s *server) erase(w http.ResponseWriter, r *http.Request) {
	sub, kind, ok := subject(w, r)
	if !ok {
		return
	}
	retained := []string{}
	if kind == kindAccount {
		// Sessions go first: an open tab must not write after the erasure.
		if s.Sessions != nil {
			s.Sessions.DropSubject(sub)
		}
		n, audit, err := s.Store.EraseAccount(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		booked, err := s.Store.EntriesBookedBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		counted, err := s.Store.CountsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		closed, err := s.Store.ClosingsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		signed, err := s.Store.AuditsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		reopened, err := s.Store.ReopeningsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		corrected, err := s.Store.CarryCorrectionsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		budgeted, err := s.Store.BudgetsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		approved, err := s.Store.ApprovalsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		if audit {
			retained = append(retained, recordAuditLog)
		}
		if booked {
			retained = append(retained, recordEntries)
		}
		if counted {
			retained = append(retained, recordCashCounts)
		}
		if closed {
			retained = append(retained, recordYearClosings)
		}
		if signed {
			retained = append(retained, recordAuditSignatures, recordAudits)
		}
		if reopened {
			retained = append(retained, recordYearReopenings)
		}
		if corrected {
			retained = append(retained, recordCarryCorrections)
		}
		if budgeted {
			retained = append(retained, recordBudgets)
		}
		moved, err := s.Store.ReserveMovesBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		if moved {
			retained = append(retained, recordReserveMoves)
		}
		if approved {
			retained = append(retained, recordApprovals)
		}
		decided, err := s.Store.InboxDecisionsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		if decided {
			retained = append(retained, recordLedgerInboxDecidedBy)
		}
		imported, err := s.Store.ImportsBy(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		if imported {
			retained = append(retained, recordImports)
		}
		s.log.InfoContext(r.Context(), "erased", "subject_kind", kind, "rows", n, "audit_kept", audit)
	} else {
		s.log.InfoContext(r.Context(), "erased", "subject_kind", kind, "rows", 0)
	}
	writeJSON(w, http.StatusOK, struct {
		Contract    string   `json:"contract"`
		Module      string   `json:"module"`
		SubjectKind string   `json:"subject_kind"`
		Status      string   `json:"status"`
		Retained    []string `json:"retained"`
	}{"vos-erase.v1", s.ModuleID, kind, "erased", retained})
}

// records is GET /vos/records in vos-records.v2.
func (s *server) records(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Contract string   `json:"contract"`
		Module   string   `json:"module"`
		TOMs     []i18n   `json:"toms"`
		Records  []record `json:"records"`
	}{"vos-records.v2", s.ModuleID, toms, processing})
}
