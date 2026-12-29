package clubimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/sdk/vosconform"
)

// Audit actions of an import into a list, target module/<id>; details kind
// and rows. A start without an end means the result is unclear.
const (
	// ActionModuleStarted is recorded before the rows go out.
	ActionModuleStarted = "import.module_started"
	// ActionModule is recorded after the answer: outcome (saved, changed,
	// not_sent, unclear) and, unless it is unclear, count_created and
	// count_existing.
	ActionModule = "import.module"
)

// ModuleCaller calls the import endpoints of a module (modcall.Client).
type ModuleCaller interface {
	ImportCheck(ctx context.Context, call modcall.ImportCall) (*vosconform.ImportCheckAnswer, error)
	ImportSave(ctx context.Context, call modcall.ImportCall) modcall.ImportSaveResult
}

// Subjects returns the pairwise subject of an account and the pseudonym of
// a member at a module (oidc.Provider).
type Subjects interface {
	Subject(clientID, accountID string) string
	MemberPseudonym(moduleID, memberID string) string
}

// listCall are the checked rows for a check or, with save and the state of
// the check before, a save.
type listCall struct {
	account string
	access  listAccess
	check   *listCheck
	state   string
	save    bool
}

// listResult holds check for a check and save for a save that stored.
type listResult struct {
	check *vosconform.ImportCheckAnswer
	save  modcall.ImportSaveResult
}

// callModule is the only way to a module for an import: the one place that
// makes pseudonyms for it and calls ImportCheck and ImportSave
// (TestOneWayToModule). Right before, it asks the supervisor for the
// publisher and origin the consent must belong to and reads in one
// transaction whether the account still has its rights, the list its
// consent, the module this list and the core every member found; any doubt, an error
// included, sends nothing. A check ends with ErrBusy while the module is
// locked. A save also takes the lock of the module and its
// audit entry in that transaction.
func (s *Service) callModule(ctx context.Context, c listCall) (listResult, error) {
	module := c.access.Module
	call := modcall.ImportCall{Module: module, Upstream: c.access.Upstream}
	var lock *importgate.Lock
	from := s.source(ctx, module, c.access.Kind.Kind)
	prepare := func(tx *sql.Tx) error {
		now, err := s.openList(ctx, tx, c.account, module, c.access.Kind.Kind, from, true)
		if err != nil {
			if errors.Is(err, errListUnknown) {
				return errListChanged
			}
			return err
		}
		if now.fingerprint() != c.access.fingerprint() {
			return errListChanged
		}
		pseudonyms, err := s.pseudonyms(ctx, tx, now, c.check)
		if err != nil {
			return err
		}
		call.Subject = s.lists.Subjects.Subject(module, c.account)
		call.Request = c.request(now, pseudonyms)
		if err := checkSize(call.Request); err != nil {
			return err
		}
		if !c.save {
			// While a save may be running, rows that are still new prove nothing.
			if s.lists.Locks.Locked(module) {
				return importgate.ErrBusy
			}
			return nil
		}
		if lock, err = s.lists.Locks.LockTx(ctx, tx, module, s.now()); err != nil {
			return err
		}
		return s.recordImport(ctx, tx, ActionModuleStarted, c, nil)
	}
	if !c.save {
		if err := s.st.ReadTx(ctx, prepare); err != nil {
			return listResult{}, err
		}
		a, err := s.lists.Caller.ImportCheck(ctx, call)
		if err != nil {
			s.log.WarnContext(ctx, "clubimport: a module did not check the rows of an import", "module", module, "kind", c.access.Kind.Kind, "status", statusOf(err))
			return listResult{}, errModuleUnavailable
		}
		return listResult{check: a}, nil
	}

	if err := s.st.Tx(ctx, prepare); err != nil {
		s.lists.Locks.Release(lock)
		return listResult{}, err
	}
	// Never beyond the lock: after it the module may be asked to erase.
	sendCtx, cancel := context.WithDeadline(ctx, lock.Until)
	defer cancel()
	res := s.lists.Caller.ImportSave(sendCtx, call)
	s.endSave(ctx, c, lock, res)
	switch res.Outcome {
	case modcall.ImportSaved:
		return listResult{save: res}, nil
	case modcall.ImportChanged:
		return listResult{}, errListChanged
	case modcall.ImportNotSent:
		return listResult{}, errModuleUnavailable
	}
	return listResult{}, errUnclear
}

// pseudonyms returns the pseudonym at the module of every member of check,
// or errListChanged if one was erased, has left or is no longer in what the
// account sees.
func (s *Service) pseudonyms(ctx context.Context, tx *sql.Tx, a listAccess, check *listCheck) (map[string]string, error) {
	out := map[string]string{}
	for _, r := range check.rows {
		for _, cell := range r.cells {
			if cell.member != "" {
				out[cell.member] = ""
			}
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	active, err := s.members.ActiveIn(ctx, tx, a.scope)
	if err != nil {
		return nil, err
	}
	for _, m := range active {
		if _, ok := out[m.ID]; ok {
			out[m.ID] = s.lists.Subjects.MemberPseudonym(a.Module, m.ID)
		}
	}
	for _, p := range out {
		if p == "" {
			return nil, errListChanged
		}
	}
	return out, nil
}

func (c listCall) request(a listAccess, pseudonyms map[string]string) vosconform.ImportRequest {
	req := vosconform.ImportRequest{Contract: vosconform.ImportRows, Kind: a.Kind.Kind, Rights: a.held, State: c.state,
		Rows: make([]vosconform.ImportRow, 0, len(c.check.rows))}
	for _, f := range c.check.fields {
		req.Columns = append(req.Columns, f.Key)
	}
	for _, r := range c.check.rows {
		row := vosconform.ImportRow{Row: r.line}
		for _, cell := range r.cells {
			if cell.member != "" {
				p := pseudonyms[cell.member]
				cell.text = &p
			}
			row.Cells = append(row.Cells, cell.text)
		}
		req.Rows = append(req.Rows, row)
	}
	return req
}

// maxState is the most characters of a state (vos-import-check.v1).
const maxState = 128

// checkSize refuses a request over the limit of the contract. A check is
// measured with the longest state, so the save after it fits as well.
func checkSize(req vosconform.ImportRequest) error {
	if req.State == "" {
		req.State = strings.Repeat("x", maxState)
	}
	b, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("clubimport: encode the request: %w", err)
	}
	if len(b) > vosconform.MaxImportRequest {
		return errTooLargeForModule
	}
	return nil
}

// endSave records how a save ended. A clear result ends the lock in the
// same transaction and the "Later" state of a done import; an unclear one
// keeps the lock until it runs out, since the module may still be at work.
// The module has decided by now: a failure here is logged, the lock then
// runs out on its own.
func (s *Service) endSave(ctx context.Context, c listCall, lock *importgate.Lock, res modcall.ImportSaveResult) {
	module, kind := c.access.Module, c.access.Kind.Kind
	unclear := res.Outcome != modcall.ImportSaved && res.Outcome != modcall.ImportChanged && res.Outcome != modcall.ImportNotSent
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if !unclear {
			if err := importgate.UnlockTx(ctx, tx, lock); err != nil {
				return err
			}
		}
		return s.recordImport(ctx, tx, ActionModule, c, &res)
	})
	if err != nil {
		s.log.ErrorContext(ctx, "clubimport: recording the end of an import into a module failed", "module", module, "kind", kind, "outcome", res.Outcome, "err", err)
	} else if !unclear {
		s.lists.Locks.Release(lock)
	}
	if res.Outcome == modcall.ImportSaved {
		if err := s.DeleteListWizard(ctx, c.account, module, kind); err != nil {
			// The reminder ends after 90 days anyway.
			s.log.WarnContext(ctx, "clubimport: wizard state of a list not deleted after the import", "err", err)
		}
	}
	s.log.InfoContext(ctx, "clubimport: import into a module ended", "module", module, "kind", kind, "outcome", res.Outcome, "rows", len(c.check.rows),
		"created", res.Created, "existing", res.Existing, "status", statusOf(res.Err))
}

func (s *Service) recordImport(ctx context.Context, tx *sql.Tx, action string, c listCall, res *modcall.ImportSaveResult) error {
	details := map[string]string{"kind": c.access.Kind.Kind, "rows": strconv.Itoa(len(c.check.rows))}
	if res != nil {
		details["outcome"] = string(res.Outcome)
		if res.Outcome != modcall.ImportUnclear {
			details["count_created"], details["count_existing"] = strconv.Itoa(res.Created), strconv.Itoa(res.Existing)
		}
	}
	if _, err := s.lists.Audit.AppendTx(ctx, tx, audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: c.account}, Action: action,
		Target: audit.Target{Type: "module", ID: c.access.Module}, Details: details}); err != nil {
		return fmt.Errorf("clubimport: record %s: %w", action, err)
	}
	return nil
}

// statusOf is the HTTP status of the answer behind err for the log, 0
// without one. The error itself stays out of the log: nothing of the
// module or the rows belongs there.
func statusOf(err error) int {
	if se := (*modcall.StatusError)(nil); errors.As(err, &se) {
		return se.Status
	}
	return 0
}

// addModuleErrors adds the errors of the module with the cell they are
// about.
func (c *listCheck) addModuleErrors(errs []vosconform.ImportRowError) {
	for _, e := range errs {
		le := ListError{Line: e.Row, Code: CodeModule, Message: e.Message}
		if e.Column != nil {
			le.Field, le.Value = *e.Column, cutText(c.values[e.Row][*e.Column])
		}
		c.errors = append(c.errors, le)
	}
}
