// Package erasure carries the final deletion of an account or a member
// into the modules and the files of the core (GDPR Art. 17,
// docs/datenschutz/loeschung.md).
//
// The deleting transaction calls EnqueueTx: one erasure with the part
// "core" (a WAL checkpoint) and, for an account, one part per module with
// a route, holding the pairwise subject of the account at that module. A
// single worker (Run) works off the due parts: it calls POST /vos/erase of
// the module through modcall and retries a failure with a growing pause,
// without giving up while the module has a route. A done part is deleted
// at once, subject and all, the erasure with its last part. Every step is
// recorded in the audit log as system/erasure, never with the subject.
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
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/ingress"
	"codeberg.org/oerm/vereinos/core/internal/modcall"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/sdk/vosconform"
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
	// StuckAfter is how long a failed part stays open before the desk
	// shows it to the administration.
	StuckAfter = time.Hour
)

// maxRetainedKeys bounds the detail keys retained, retained_2, … of one
// entry, so it stays within the size of an audit entry; further ids are
// only counted in retained_more.
const maxRetainedKeys = 5

// Subjects returns the pairwise subject of an account at a module
// (oidc.Provider).
type Subjects interface {
	Subject(clientID, accountID string) string
}

// Caller calls /vos/erase of a module (modcall.Client).
type Caller interface {
	Erase(ctx context.Context, module, upstream, subject string) (*modcall.Response, error)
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
// the part core and, for an account, one part per module with a route,
// read in tx, with the pairwise subject. It records erasure.start with
// reason and the number of modules, and wakes the worker. An error must
// abort tx, so nothing is deleted without its erasure.
func (s *Service) EnqueueTx(ctx context.Context, tx *sql.Tx, t Target, reason string) error {
	if (t.Type != TargetAccount && t.Type != TargetMember) || t.ID == "" {
		return errTarget
	}
	var routes []ingress.Route
	if t.Type == TargetAccount {
		var err error
		if routes, err = ingress.ListTx(ctx, tx); err != nil {
			return fmt.Errorf("erasure: enqueue: %w", err)
		}
	}
	id, now := newID(), formatTime(s.now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO erasures (id, target_type, target_id, reason, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, t.Type, t.ID, reason, now); err != nil {
		return fmt.Errorf("erasure: enqueue: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO erasure_parts (erasure_id, part, next_attempt_at) VALUES (?, ?, ?)`, id, PartCore, now); err != nil {
		return fmt.Errorf("erasure: enqueue: %w", err)
	}
	for _, r := range routes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO erasure_parts (erasure_id, part, subject, next_attempt_at) VALUES (?, ?, ?, ?)`,
			id, r.ModuleID, s.subjects.Subject(r.ModuleID, t.ID), now); err != nil {
			return fmt.Errorf("erasure: enqueue: %w", err)
		}
	}
	if _, err := s.log.AppendTx(ctx, tx, entry(ActionStart, t, map[string]string{"reason": reason, "modules": strconv.Itoa(len(routes))})); err != nil {
		return fmt.Errorf("erasure: enqueue: %w", err)
	}
	s.Kick()
	return nil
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
// core of an erasure after its modules. After a failure the other parts
// of the same module wait for the next run. It returns how many parts it
// finished; once none is open any more, it checkpoints the WAL.
func (s *Service) RunOnce(ctx context.Context) (int, error) {
	s.run.Lock()
	defer s.run.Unlock()
	now := s.now()
	parts, err := s.due(ctx, now)
	if err != nil || len(parts) == 0 {
		return 0, err
	}
	routes, err := ingress.List(ctx, s.st)
	if err != nil {
		return 0, fmt.Errorf("erasure: %w", err)
	}
	upstream := map[string]string{}
	for _, r := range routes {
		upstream[r.ModuleID] = r.Upstream
	}
	broken := map[string]bool{}
	done := 0
	var errs []error
	for _, p := range parts {
		if ctx.Err() != nil {
			break
		}
		if broken[p.part] {
			continue
		}
		var o outcome
		switch up, ok := upstream[p.part]; {
		case p.part == PartCore:
			o = s.checkpoint(ctx)
		case !ok:
			o = outcome{result: ResultRemoved}
		default:
			o = s.call(ctx, p, up)
		}
		if ctx.Err() != nil {
			// Shutting down: the attempt does not count.
			break
		}
		if o.result == ResultFailed {
			broken[p.part] = true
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
	}
	if done > 0 {
		s.logger.InfoContext(ctx, "erasure: parts done", "count", done)
		if err := s.checkpointIfEmpty(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return done, errors.Join(errs...)
}

// due reads the due parts in a write transaction: a deletion that kicked
// the worker before its commit holds the write lock, so this waits for it
// and sees its parts.
func (s *Service) due(ctx context.Context, now time.Time) ([]part, error) {
	var parts []part
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT p.erasure_id, p.part, coalesce(p.subject, ''), p.attempts, p.first_failed_at IS NOT NULL,
				e.target_type, e.target_id
			FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id
			WHERE p.next_attempt_at <= ?
			ORDER BY p.next_attempt_at, e.created_at, p.erasure_id, p.part = 'core', p.part
			LIMIT ?`, formatTime(now), BatchSize)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p part
			if err := rows.Scan(&p.erasure, &p.part, &p.subject, &p.attempts, &p.failedBefore, &p.target.Type, &p.target.ID); err != nil {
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
// vos-erase.v1 of this module counts.
func (s *Service) call(ctx context.Context, p part, upstream string) outcome {
	cctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	res, err := s.caller.Erase(cctx, p.part, upstream, p.subject)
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
		Module   string   `json:"module"`
		Retained []string `json:"retained"`
	}
	if err := json.Unmarshal(res.Body, &doc); err != nil || doc.Module != p.part {
		return failed(ErrInvalidResponse)
	}
	return outcome{result: ResultErased, retained: doc.Retained}
}

func failed(class string) outcome { return outcome{result: ResultFailed, class: class} }

// fail keeps the part open: one more attempt, the next after the pause.
// Only the first failure of a part is recorded.
func (s *Service) fail(ctx context.Context, p part, class string, now time.Time) error {
	attempts := p.attempts + 1
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE erasure_parts SET attempts = ?, next_attempt_at = ?, last_error = ?,
				first_failed_at = coalesce(first_failed_at, ?)
			WHERE erasure_id = ? AND part = ?`,
			attempts, formatTime(now.Add(Backoff(attempts))), class, formatTime(now), p.erasure, p.part)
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
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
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
	})
	if err != nil {
		return fmt.Errorf("erasure: finish %s: %w", p.part, err)
	}
	return nil
}

// checkpointIfEmpty lets the deleted parts with their subjects leave the
// WAL once nothing is open; a busy checkpoint is left to a later one.
func (s *Service) checkpointIfEmpty(ctx context.Context) error {
	var open int
	if err := s.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM erasure_parts`).Scan(&open); err != nil {
		return fmt.Errorf("erasure: %w", err)
	}
	if open > 0 {
		return nil
	}
	if err := s.st.Checkpoint(ctx); errors.Is(err, store.ErrCheckpointBusy) {
		s.logger.WarnContext(ctx, "erasure: WAL checkpoint incomplete, readers busy; a later checkpoint removes the done parts")
	} else if err != nil {
		return fmt.Errorf("erasure: %w", err)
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
// open for longer than StuckAfter that has failed at least once.
type Stuck struct {
	// Erasures is the number of such erasures.
	Erasures int
	// Parts are the ids of their failing parts (modules, or core), sorted.
	Parts []string
}

// Stuck returns the stuck erasures at now.
func (s *Service) Stuck(ctx context.Context, now time.Time) (Stuck, error) {
	rows, err := s.st.DB().QueryContext(ctx, `SELECT p.erasure_id, p.part FROM erasure_parts p JOIN erasures e ON e.id = p.erasure_id
		WHERE p.attempts >= 1 AND e.created_at < ?`, formatTime(now.Add(-StuckAfter)))
	if err != nil {
		return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
	}
	defer rows.Close()
	erasures := map[string]bool{}
	var out Stuck
	for rows.Next() {
		var id, p string
		if err := rows.Scan(&id, &p); err != nil {
			return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
		}
		erasures[id] = true
		if !slices.Contains(out.Parts, p) {
			out.Parts = append(out.Parts, p)
		}
	}
	if err := rows.Err(); err != nil {
		return Stuck{}, fmt.Errorf("erasure: stuck: %w", err)
	}
	out.Erasures = len(erasures)
	slices.Sort(out.Parts)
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
