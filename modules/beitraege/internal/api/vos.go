package api

import (
	"context"
	"net/http"
	"time"
)

// The endpoints /vos/* for the core. They run behind vosauth.CallGuard:
// nothing here is reached without a valid call token. Export, erase,
// records and their errors have the forms of sdk/contracts (vos-*.v1,
// records vos-records.v2; sdk/pflicht-endpunkte.md). The module knows
// members without an account (core.register.read), so export and erase
// take subject_kind=member.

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

// export is GET /vos/export?subject=[&subject_kind=member]. A member gets
// their reductions, their payer row (whether another member pays, never
// who), for how many members they pay, their charges and payments
// without who wrote them and their mandates (the full IBAN only as
// account holder); an account the payer rows it changed last, the
// charges and payments it wrote, without the members, the mandates it
// wrote and its audit rows. An unknown subject gets the same form, empty.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	sub, kind, ok := subject(w, r)
	if !ok {
		return
	}
	var data any
	var err error
	if kind == kindMember {
		data, err = s.Store.ExportMember(r.Context(), sub)
	} else {
		data, err = s.Store.ExportAccount(r.Context(), sub)
	}
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Contract    string `json:"contract"`
		Module      string `json:"module"`
		SubjectKind string `json:"subject_kind"`
		Data        any    `json:"data"`
	}{"vos-export.v1", s.ModuleID, kind, data})
}

// erase is POST /vos/erase?subject=[&subject_kind=member]. A member loses
// their reductions and payer row and stops being the payer of others and
// the account holder of mandates; mandates left without payers go, or are
// revoked if collected within the retention (retained names mandates);
// their charges and payments are receipts and stay until retain_until,
// the member is held (retained names them). An account is cleared as
// updated_by_sub and created_by_sub, its sessions end, its rows of the
// audit log stay (retained names audit). It is idempotent.
func (s *server) erase(w http.ResponseWriter, r *http.Request) {
	sub, kind, ok := subject(w, r)
	if !ok {
		return
	}
	retained := []string{}
	if kind == kindMember {
		// The cache goes first: a confirmation from before the erasure
		// must not let an open form write the pseudonym again.
		if s.Directory != nil {
			s.Directory.ForgetMember(sub)
		}
		e, err := s.Store.EraseMember(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		retained = e.Retained()
		s.log.InfoContext(r.Context(), "erased", "subject_kind", kind, "rows", e.Rows, "held", e.Held,
			"mandates_deleted", e.MandatesDeleted, "mandates_revoked", e.MandatesRevoked)
	} else {
		// Sessions go first: an open tab must not write after the erasure.
		if s.Sessions != nil {
			s.Sessions.DropSubject(sub)
		}
		n, audit, err := s.Store.EraseAccount(r.Context(), sub)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		if audit {
			retained = []string{"audit"}
		}
		s.log.InfoContext(r.Context(), "erased", "subject_kind", kind, "rows", n, "audit_kept", audit)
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
