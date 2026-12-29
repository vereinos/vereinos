// Package erasure carries the final deletion of an account or a member
// into the modules and the files of the core (GDPR Art. 17,
// docs/datenschutz/loeschung.md).
//
// The deleting transaction calls EnqueueTx: one erasure with the part
// "core" (a WAL checkpoint) and one part per module that may hold data of
// the target. For an account these are the modules with a route now or
// with a route that went away without the data being deleted, each part
// holding the pairwise subject of the account at that module. For a
// member these are the modules that ever had core.memberships.read,
// core.register.read or an import list with a member field
// (erasure_member_modules), each part holding the
// pseudonym of the member at that module, called with subject_kind=member.
// A single worker (Run) works off the due parts: it calls POST
// /vos/erase of the module through modcall and retries a failure with a
// growing pause, without ever giving up. A part of a module without route
// waits until the module is back, or until ModulePurged reports that its
// data was deleted. A part of a module the core is saving an import into
// waits for the save (importgate), else its rows could bring the erased
// person back. A done part is deleted at once, subject and all, the
// erasure with its last part. Every step is recorded in the audit log as
// system/erasure, never with the subject.
package erasure

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/sdk/vosconform"
)

// Target types: what was deleted.
const (
	TargetAccount = "account"
	TargetMember  = "member"
)

// PartCore is the part of the core itself: a WAL checkpoint.
const PartCore = "core"

// Audit actions, actor and results.
const (
	ActionStart = "erasure.start"
	ActionPart  = "erasure.part"
	ActionDone  = "erasure.done"
	// ActorID is the id of the system actor of every entry.
	ActorID = "erasure"

	ResultErased  = "erased"
	ResultFailed  = "failed"
	ResultRemoved = "removed"
)

// Classes of a failure, the only error the queue and the audit log keep.
const (
	ErrUnreachable     = "unreachable"
	ErrTimeout         = "timeout"
	ErrStatus4xx       = "status_4xx"
	ErrStatus5xx       = "status_5xx"
	ErrInvalidResponse = "invalid_response"
	ErrCheckpointBusy  = "checkpoint_busy"
)

// Timing of the worker.
const (
	// FirstRetry is the pause after the first failure; it doubles with
	// every further one up to MaxRetry.
	FirstRetry = time.Minute
	MaxRetry   = 6 * time.Hour
	// Interval is how often the worker looks for due parts besides the
	// kick after an enqueue.
	Interval = time.Minute
	// BatchSize is the most parts one run works off.
	BatchSize = 50
	// CallTimeout bounds one call of /vos/erase.
	CallTimeout = 30 * time.Second
	// StuckAfter is how long a failed or waiting part stays open before
	// the desk shows it to the administration.
	StuckAfter = time.Hour
)

// maxRetainedKeys bounds the detail keys retained, retained_2, … of one
// entry, so it stays within the size of an audit entry; further ids are
// only counted in retained_more.
const maxRetainedKeys = 5

// Subjects returns the pairwise subject of an account and the pseudonym
// of a member at a module (oidc.Provider).
type Subjects interface {
	Subject(clientID, accountID string) string
	MemberPseudonym(moduleID, memberID string) string
}

// Caller calls /vos/erase of a module (modcall.Client); kind is
// modcall.SubjectAccount or modcall.SubjectMember.
type Caller interface {
	Erase(ctx context.Context, module, upstream, subject, kind string) (*modcall.Response, error)
}

// Target is the deleted account or member.
type Target struct {
	Type string
	ID   string
}

// Options configures New.
type Options struct {
	Store    *store.Store
	Audit    *audit.Log
	Subjects Subjects
	Caller   Caller
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Logger gets the lines of the worker, never a subject; nil means
	// slog.Default().
	Logger *slog.Logger
	// Interval overrides Interval (tests).
	Interval time.Duration
}

// Service queues erasures and works them off. It is safe for concurrent
// use; runs of the worker never overlap.
type Service struct {
	st       *store.Store
	log      *audit.Log
	subjects Subjects
	caller   Caller
	now      func() time.Time
	logger   *slog.Logger
	interval time.Duration
	kick     chan struct{}
	run      sync.Mutex
	// retryMu guards lastRetry, the time of the last Retry.
	retryMu   sync.Mutex
	lastRetry time.Time
}

// New returns a Service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Audit == nil || opts.Subjects == nil || opts.Caller == nil {
		return nil, errors.New("erasure: store, audit log, subjects and caller are required")
	}
	s := &Service{
		st: opts.Store, log: opts.Audit, subjects: opts.Subjects, caller: opts.Caller,
		now: opts.Now, logger: opts.Logger, interval: opts.Interval, kick: make(chan struct{}, 1),
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.interval <= 0 {
		s.interval = Interval
	}
	return s, nil
}

var errTarget = errors.New("erasure: invalid target")

// EnqueueTx adds the erasure of t in tx, the transaction that deletes it:
// the part core and one part per module that may hold its data, read in
// tx: for an account with the pairwise subject (modulesWithDataTx), for a
// member with its pseudonym (memberModulesTx). A member with an account is
// two erasures: its account is erased on its own. It records
// erasure.start with reason and the number of modules, and wakes the
// worker. An error must abort tx, so nothing is deleted without its
// erasure. A replay of t left by a restore (erasure_replays) is done with
// it and goes. It returns the id of the erasure.
func (s *Service) EnqueueTx(ctx context.Context, tx *sql.Tx, t Target, reason string) (string, error) {
	if err := t.check(); err != nil {
		return "", err
	}
	var modules []string
	var err error
	subject, kind := s.subjects.Subject, modcall.SubjectAccount
	if t.Type == TargetMember {
		subject, kind = s.subjects.MemberPseudonym, modcall.SubjectMember
		modules, err = memberModulesTx(ctx, tx)
	} else {
		modules, err = modulesWithDataTx(ctx, tx)
	}
	if err != nil {
		return "", fmt.Errorf("erasure: enqueue: %w", err)
	}
	id, now := newID(), formatTime(s.now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO erasures (id, target_type, target_id, reason, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, t.Type, t.ID, reason, now); err != nil {
		return "", fmt.Errorf("erasure: enqueue: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO erasure_parts (erasure_id, part, next_attempt_at) VALUES (?, ?, ?)`, id, PartCore, now); err != nil {
		return "", fmt.Errorf("erasure: enqueue: %w", err)
	}
	for _, m := range modules {
		if _, err := tx.ExecContext(ctx, `INSERT INTO erasure_parts (erasure_id, part, subject, subject_kind, next_attempt_at) VALUES (?, ?, ?, ?, ?)`,
			id, m, subject(m, t.ID), kind, now); err != nil {
			return "", fmt.Errorf("erasure: enqueue: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM erasure_replays WHERE target_type = ? AND target_id = ?`, t.Type, t.ID); err != nil {
		return "", fmt.Errorf("erasure: enqueue: %w", err)
	}
	if _, err := s.log.AppendTx(ctx, tx, entry(ActionStart, t, map[string]string{"reason": reason, "modules": strconv.Itoa(len(modules))})); err != nil {
		return "", fmt.Errorf("erasure: enqueue: %w", err)
	}
	s.Kick()
	return id, nil
}

func (t Target) check() error {
	if (t.Type != TargetAccount && t.Type != TargetMember) || t.ID == "" {
		return errTarget
	}
	return nil
}

// ModulesWithData returns, sorted, the modules an erasure of an account
// queued now would get a part for: those with a route and those whose
// route went away without their data being deleted.
func (s *Service) ModulesWithData(ctx context.Context) ([]string, error) {
	var out []string
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = modulesWithDataTx(ctx, tx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("erasure: modules with data: %w", err)
	}
	return out, nil
}

// MemberModules returns, sorted, the modules an erasure of a member queued
// now would get a part for: those that ever had core.memberships.read,
// core.register.read or an import list with a member field and were not removed with their data since.
func (s *Service) MemberModules(ctx context.Context) ([]string, error) {
	return ListMemberModules(ctx, s.st)
}

// ListMemberModules is Service.MemberModules for the access report, which
// is built before the erasure service.
func ListMemberModules(ctx context.Context, st *store.Store) ([]string, error) {
	var out []string
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = memberModulesTx(ctx, tx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("erasure: member modules: %w", err)
	}
	return out, nil
}

// memberModulesTx returns, sorted, the modules in erasure_member_modules
// (filled by a trigger on the manifests of the clients).
func memberModulesTx(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT module_id FROM erasure_member_modules ORDER BY module_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// modulesWithDataTx returns, sorted, the modules that may hold data of an
// account: those with a route and those whose route went away without
// their data being deleted (erasure_kept_modules, filled by a trigger).
// A sign-in client without a route is no module the core can erase at.
func modulesWithDataTx(ctx context.Context, tx *sql.Tx) ([]string, error) {
	routes, err := ingress.ListTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range routes {
		out = append(out, r.ModuleID)
	}
	rows, err := tx.QueryContext(ctx, `SELECT module_id FROM erasure_kept_modules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// Kick wakes the worker. It never blocks. A run started by it before tx
// commits waits for the commit, since it reads the due parts in a write
// transaction.
func (s *Service) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Run works off the due parts at once, after every kick and every
// interval until ctx ends. A panic of one run is logged and the next run
// goes on.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		s.safeRun(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.kick:
		}
	}
}

func (s *Service) safeRun(ctx context.Context) {
	defer func() {
		if p := recover(); p != nil {
			// The type only: a value might carry a subject.
			s.logger.ErrorContext(ctx, "erasure: the worker panicked; it goes on with the next run", "panic", fmt.Sprintf("%T", p))
		}
	}()
	if _, err := s.RunOnce(ctx); err != nil && ctx.Err() == nil {
		s.logger.ErrorContext(ctx, "erasure: run failed", "err", err)
	}
}

// part is one due part with its erasure.
type part struct {
	erasure      string
	part         string
	subject      string
	kind         string
	attempts     int
	failedBefore bool
	target       Target
}

// outcome is what one attempt at a part came to.
type outcome struct {
	result   string // ResultErased, ResultRemoved, or ResultFailed with class
	class    string
	retained []string
}

// RunOnce works off at most BatchSize due parts, oldest first, the part
// core of an erasure after its modules. Parts of a module without route
// wait. After a failure the other parts of the same module wait until
// the pause of the failed one ends, so a broken module never fills the
// batch. It returns how many parts it finished. After a module part is
// done it checkpoints the WAL, so its subject leaves the file; a busy
// checkpoint is left to a later one.
func (s *Service) RunOnce(ctx context.Context) (int, error) {
	s.run.Lock()
	defer s.run.Unlock()
	now := s.now()
	routes, err := ingress.List(ctx, s.st)
	if err != nil {
		return 0, fmt.Errorf("erasure: %w", err)
	}
	upstream := map[string]string{}
	for _, r := range routes {
		upstream[r.ModuleID] = r.Upstream
	}
	parts, err := s.due(ctx, now, slices.Collect(maps.Keys(upstream)))
	if err != nil || len(parts) == 0 {
		return 0, err
	}
	broken := map[string]bool{}
	done := 0
	checkpointBusy := false
	var errs []error
	for _, p := range parts {
		if ctx.Err() != nil {
			break
		}
		if broken[p.part] {
			continue
		}
		var o outcome
		up, ok := upstream[p.part]
		switch {
		case p.part == PartCore:
			o = s.checkpoint(ctx)
		case !ok:
			continue // due selects only modules with a route
		default:
			// Again right before the call: a save may have started since due
			// read the parts. One that starts later no longer finds the
			// deleted person, so it cannot bring it back.
			locked, err := importgate.Locked(ctx, s.st.DB(), s.now())
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if locked[p.part] {
				continue
			}
			o = s.call(ctx, p, up)
		}
		if ctx.Err() != nil {
			// Shutting down: the attempt does not count.
			break
		}
		if o.result == ResultFailed {
			broken[p.part] = true
			checkpointBusy = checkpointBusy || p.part == PartCore
			if err := s.fail(ctx, p, o.class, now); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if err := s.finish(ctx, p, o); err != nil {
			errs = append(errs, err)
			continue
		}
		done++
		if p.part != PartCore && !checkpointBusy {
			var err error
			if checkpointBusy, err = s.checkpointDone(ctx); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if done > 0 {
		s.logger.InfoContext(ctx, "erasure: parts done", "count", done)
	}
	return done, errors.Join(errs...)
}

// due reads the due parts of the core and of the modules with a route
// (routed) in a write transaction: a deletion that kicked the worker
// before its commit holds the write lock, so this waits for it and sees
// its parts. A part whose module (or core) has a failed part in its
// pause is not due: one failed part at a time tests a broken module. Nor
// is one of a module an import is being saved into.
func (s *Service) due(ctx context.Context, now time.Time, routed []string) ([]part, error) {
	at := formatTime(now)
	var parts []part
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		locked, err := importgate.Locked(ctx, tx, s.now())
		if err != nil {
			return err
		}
		ids, err := json.Marshal(slices.DeleteFunc(append([]string{}, routed...), func(id string) bool { return locked[id] }))
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT p.erasure_id, p.part, coalesce(p.subject, ''), p.subject_kind, p.attempts, p.first_failed_at IS NOT NULL,
				e.target_type, e.target_id
			FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id
			WHERE p.next_attempt_at <= ?
				AND (p.part = 'core' OR p.part IN (SELECT value FROM json_each(?)))
				AND NOT EXISTS (SELECT 1 FROM erasure_parts q
					WHERE q.part = p.part AND q.last_error IS NOT NULL AND q.next_attempt_at > ?)
			ORDER BY p.next_attempt_at, e.created_at, p.erasure_id, p.part = 'core', p.part
			LIMIT ?`, at, string(ids), at, BatchSize)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p part
			if err := rows.Scan(&p.erasure, &p.part, &p.subject, &p.kind, &p.attempts, &p.failedBefore, &p.target.Type, &p.target.ID); err != nil {
				return err
			}
			parts = append(parts, p)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("erasure: due parts: %w", err)
	}
	return parts, nil
}

func (s *Service) checkpoint(ctx context.Context) outcome {
	err := s.st.Checkpoint(ctx)
	switch {
	case err == nil:
		return outcome{result: ResultErased}
	case errors.Is(err, store.ErrCheckpointBusy):
	default:
		s.logger.WarnContext(ctx, "erasure: checkpoint failed", "err", err)
	}
	return outcome{result: ResultFailed, class: ErrCheckpointBusy}
}

// call asks the module to erase the subject. Only 200 with a valid
// vos-erase.v1 of this module counts, for a member only one that reports
// subject_kind member: a module that took the pseudonym for a subject of
// an account would report an erasure without erasing anything.
func (s *Service) call(ctx context.Context, p part, upstream string) outcome {
	cctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	res, err := s.caller.Erase(cctx, p.part, upstream, p.subject, p.kind)
	if err != nil {
		var ne net.Error
		switch {
		case errors.Is(err, modcall.ErrTooLarge):
			return failed(ErrInvalidResponse)
		case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
			return failed(ErrTimeout)
		}
		return failed(ErrUnreachable)
	}
	switch {
	case res.Status >= 400 && res.Status < 500:
		return failed(ErrStatus4xx)
	case res.Status >= 500 && res.Status < 600:
		return failed(ErrStatus5xx)
	case res.Status != http.StatusOK:
		return failed(ErrInvalidResponse)
	}
	if err := vosconform.Validate(vosconform.Erase, res.Body); err != nil {
		return failed(ErrInvalidResponse)
	}
	var doc struct {
		Module      string   `json:"module"`
		SubjectKind string   `json:"subject_kind"`
		Retained    []string `json:"retained"`
	}
	if err := json.Unmarshal(res.Body, &doc); err != nil || doc.Module != p.part || !modcall.KindReported(p.kind, doc.SubjectKind) {
		return failed(ErrInvalidResponse)
	}
	return outcome{result: ResultErased, retained: doc.Retained}
}

func failed(class string) outcome { return outcome{result: ResultFailed, class: class} }

// fail keeps the part open: one more attempt, the next after the pause.
// The pause grows with the most attempts of any part of the module, not
// only of this one: one failed part at a time tests a broken module (due),
// so its pause doubles with each test whichever part made it. Only the
// first failure of a part is recorded.
func (s *Service) fail(ctx context.Context, p part, class string, now time.Time) error {
	attempts := p.attempts + 1
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var most int
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(attempts), 0) FROM erasure_parts WHERE part = ?`, p.part).Scan(&most); err != nil {
			return err
		}
		pause := Backoff(most + 1)
		res, err := tx.ExecContext(ctx, `UPDATE erasure_parts SET attempts = ?, next_attempt_at = ?, last_error = ?,
				first_failed_at = coalesce(first_failed_at, ?)
			WHERE erasure_id = ? AND part = ?`,
			attempts, formatTime(now.Add(pause)), class, formatTime(now), p.erasure, p.part)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 || p.failedBefore {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, entry(ActionPart, p.target, map[string]string{"part": p.part, "result": ResultFailed, "error": class}))
		return err
	})
	if err != nil {
		return fmt.Errorf("erasure: record failure of %s: %w", p.part, err)
	}
	if p.failedBefore {
		s.logger.DebugContext(ctx, "erasure: part failed again", "part", p.part, "error", class, "attempts", attempts)
	} else {
		s.logger.WarnContext(ctx, "erasure: part failed, retrying later", "part", p.part, "error", class)
	}
	return nil
}

// finish deletes the part with its subject and records the result; with
// the last part the erasure goes as well, recorded as erasure.done.
func (s *Service) finish(ctx context.Context, p part, o outcome) error {
	if err := s.st.Tx(ctx, func(tx *sql.Tx) error { return s.finishTx(ctx, tx, p, o) }); err != nil {
		return fmt.Errorf("erasure: finish %s: %w", p.part, err)
	}
	return nil
}

func (s *Service) finishTx(ctx context.Context, tx *sql.Tx, p part, o outcome) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM erasure_parts WHERE erasure_id = ? AND part = ?`, p.erasure, p.part)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	details := map[string]string{"part": p.part, "result": o.result}
	if p.part != PartCore && o.result == ResultErased {
		addRetained(details, o.retained)
	}
	if _, err := s.log.AppendTx(ctx, tx, entry(ActionPart, p.target, details)); err != nil {
		return err
	}
	var open int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM erasure_parts WHERE erasure_id = ?`, p.erasure).Scan(&open); err != nil || open > 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM erasures WHERE id = ?`, p.erasure); err != nil {
		return err
	}
	_, err = s.log.AppendTx(ctx, tx, entry(ActionDone, p.target, nil))
	return err
}

// checkpointDone lets deleted parts with their subjects leave the WAL. A
// busy checkpoint is left to a later one; busy tells the caller not to
// try again in this run, since each try waits for the busy timeout.
func (s *Service) checkpointDone(ctx context.Context) (busy bool, err error) {
	switch err := s.st.Checkpoint(ctx); {
	case errors.Is(err, store.ErrCheckpointBusy):
		s.logger.InfoContext(ctx, "erasure: WAL checkpoint incomplete, readers busy; a later checkpoint removes the done parts")
		return true, nil
	case err != nil:
		return true, fmt.Errorf("erasure: %w", err)
	}
	return false, nil
}

// ModulePurged closes the open parts of module that were queued until
// finished, when the core learned that a remove with purge finished: the
// data of the module is gone, so each part ends as removed. A part queued
// later belongs to a new install of the module and stays. The module
// leaves erasure_kept_modules unless its route went away after finished,
// and erasure_member_modules unless a manifest with a member permission
// was stored after finished.
func (s *Service) ModulePurged(ctx context.Context, module string, finished time.Time) error {
	if module == PartCore || module == "" {
		return errTarget
	}
	// No lock of the worker: it never calls a module without route, and
	// a part closed here is gone for finish and fail (RowsAffected).
	closed := 0
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT p.erasure_id, e.target_type, e.target_id
			FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id
			WHERE p.part = ? AND e.created_at <= ?
			ORDER BY e.created_at, p.erasure_id`, module, formatTime(finished))
		if err != nil {
			return err
		}
		var parts []part
		for rows.Next() {
			p := part{part: module}
			if err := rows.Scan(&p.erasure, &p.target.Type, &p.target.ID); err != nil {
				rows.Close()
				return err
			}
			parts = append(parts, p)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		for _, p := range parts {
			if err := s.finishTx(ctx, tx, p, outcome{result: ResultRemoved}); err != nil {
				return err
			}
		}
		closed = len(parts)
		if _, err := tx.ExecContext(ctx, `DELETE FROM erasure_kept_modules WHERE module_id = ? AND since <= ?`, module, formatTime(finished)); err != nil {
			return err
		}
		// Strictly before: since has whole seconds, and a reinstall in the
		// second the purge finished must keep its row. A row kept too long
		// costs only a waiting part.
		_, err = tx.ExecContext(ctx, `DELETE FROM erasure_member_modules WHERE module_id = ? AND since < ?`, module, formatTime(finished))
		return err
	})
	if err != nil {
		return fmt.Errorf("erasure: purged %s: %w", module, err)
	}
	if closed > 0 {
		s.logger.InfoContext(ctx, "erasure: parts of a purged module closed", "part", module, "count", closed)
		if _, err := s.checkpointDone(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Backoff is the pause after the attempts-th failure: FirstRetry,
// doubled with every further failure, at most MaxRetry.
func Backoff(attempts int) time.Duration {
	d := FirstRetry
	for i := 1; i < attempts && d < MaxRetry; i++ {
		d *= 2
	}
	return min(d, MaxRetry)
}

// Stuck is what the administration should look at: erasures with a part
// open for longer than StuckAfter, either failing or waiting for a module
// without route.
type Stuck struct {
	// Erasures is the number of erasures with a failing part: one that
	// has failed, or waits behind a failed part of the same module.
	Erasures int
	// Parts are the ids of the failing parts (modules, or core), sorted.
	Parts []string
	// Waiting is the number of erasures with a part of a module without
	// route.
	Waiting int
	// WaitingModules are the ids of those modules, sorted.
	WaitingModules []string
}

// Stuck returns the stuck erasures at now.
func (s *Service) Stuck(ctx context.Context, now time.Time) (Stuck, error) {
	routes, err := ingress.List(ctx, s.st)
	if err != nil {
		return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
	}
	routed := map[string]bool{}
	for _, r := range routes {
		routed[r.ModuleID] = true
	}
	// Parts are made with their erasure, so its created_at is when the
	// part opened. first_failed_at would miss a part that never ran
	// because a failed part of its module was in its pause.
	rows, err := s.st.DB().QueryContext(ctx, `SELECT p.erasure_id, p.part,
			EXISTS (SELECT 1 FROM erasure_parts q WHERE q.part = p.part AND q.attempts >= 1)
		FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id
		WHERE e.created_at < ?`, formatTime(now.Add(-StuckAfter)))
	if err != nil {
		return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
	}
	defer rows.Close()
	failing, waiting := map[string]bool{}, map[string]bool{}
	var out Stuck
	for rows.Next() {
		var id, p string
		var failed bool
		if err := rows.Scan(&id, &p, &failed); err != nil {
			return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
		}
		switch {
		case p != PartCore && !routed[p]:
			waiting[id] = true
			if !slices.Contains(out.WaitingModules, p) {
				out.WaitingModules = append(out.WaitingModules, p)
			}
		case failed:
			failing[id] = true
			if !slices.Contains(out.Parts, p) {
				out.Parts = append(out.Parts, p)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
	}
	out.Erasures, out.Waiting = len(failing), len(waiting)
	slices.Sort(out.Parts)
	slices.Sort(out.WaitingModules)
	return out, nil
}

// addRetained puts the ids that stay, joined by commas, into retained and,
// for a long list, retained_2 … retained_5; ids beyond that are counted in
// retained_more.
func addRetained(d map[string]string, ids []string) {
	key, n, cur := "retained", 1, ""
	for i, id := range ids {
		if cur != "" && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(id) > audit.MaxDetailValue {
			d[key] = cur
			if n == maxRetainedKeys {
				d["retained_more"] = strconv.Itoa(len(ids) - i)
				return
			}
			n++
			key, cur = "retained_"+strconv.Itoa(n), ""
		}
		if cur != "" {
			cur += ","
		}
		cur += id
	}
	d[key] = cur
}

func entry(action string, t Target, details map[string]string) audit.Entry {
	return audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorSystem, ID: ActorID},
		Action:  action,
		Target:  audit.Target{Type: t.Type, ID: t.ID},
		Details: details,
	}
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails; crashes the program if the OS has no randomness
	return hex.EncodeToString(b)
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// The real implementations.
var _ Caller = (*modcall.Client)(nil)
