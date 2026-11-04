package erasure

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/ingress"
)

// The protocol of the erasures for the administration: the open erasures
// with the state of each part, the history from the audit log, a retry
// of the open parts now, and the replays a restore of the core leaves
// (docs/datenschutz/loeschung.md). None of it ever shows a subject.

// States of an open part.
const (
	// StateDue: the worker tries it with its next run, or once the pause
	// of a failed part of the same module ends.
	StateDue = "due"
	// StateFailing: it failed and waits for its pause to end.
	StateFailing = "failing"
	// StateWaiting: its module has no route; it waits until the module is
	// installed again or removed with its data.
	StateWaiting = "waiting"
)

// Audit actions of the protocol.
const (
	ActionRetry         = "erasure.retry"
	ActionReplayQueued  = "erasure.replay_queued"
	actionPrefix        = "erasure."
	maxOpenErasures     = 200
	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 200
)

// RetryEvery is how often Retry may run.
const RetryEvery = time.Minute

// ErrTooSoon means the last Retry was less than RetryEvery ago.
var ErrTooSoon = errors.New("erasure: retried too recently")

// Open is an open erasure.
type Open struct {
	ID        string
	Target    Target
	Reason    string
	CreatedAt time.Time
	Parts     []OpenPart
}

// OpenPart is one open part of an erasure, without its subject.
type OpenPart struct {
	Part          string
	State         string
	Attempts      int
	LastError     string
	NextAttemptAt time.Time
}

// OpenErasures returns the oldest open erasures, at most maxOpenErasures,
// with their parts, and the number of all open erasures.
func (s *Service) OpenErasures(ctx context.Context) ([]Open, int, error) {
	routes, err := ingress.List(ctx, s.st)
	if err != nil {
		return nil, 0, fmt.Errorf("erasure: open: %w", err)
	}
	routed := map[string]bool{}
	for _, r := range routes {
		routed[r.ModuleID] = true
	}
	var total int
	if err := s.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM erasures`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("erasure: open: %w", err)
	}
	rows, err := s.st.DB().QueryContext(ctx, `SELECT e.id, e.target_type, e.target_id, e.reason, e.created_at,
			p.part, p.attempts, coalesce(p.last_error, ''), p.next_attempt_at
		FROM (SELECT * FROM erasures ORDER BY created_at, id LIMIT ?) e
		JOIN erasure_parts p ON p.erasure_id = e.id
		ORDER BY e.created_at, e.id, p.part = 'core', p.part`, maxOpenErasures)
	if err != nil {
		return nil, 0, fmt.Errorf("erasure: open: %w", err)
	}
	defer rows.Close()
	out := []Open{}
	for rows.Next() {
		var o Open
		var p OpenPart
		var created, next string
		if err := rows.Scan(&o.ID, &o.Target.Type, &o.Target.ID, &o.Reason, &created, &p.Part, &p.Attempts, &p.LastError, &next); err != nil {
			return nil, 0, fmt.Errorf("erasure: open: %w", err)
		}
		if o.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, 0, fmt.Errorf("erasure: open: %w", err)
		}
		if p.NextAttemptAt, err = time.Parse(time.RFC3339, next); err != nil {
			return nil, 0, fmt.Errorf("erasure: open: %w", err)
		}
		switch {
		case p.Part != PartCore && !routed[p.Part]:
			p.State = StateWaiting
		case p.LastError != "":
			p.State = StateFailing
		default:
			p.State = StateDue
		}
		if n := len(out); n == 0 || out[n-1].ID != o.ID {
			out = append(out, o)
		}
		out[len(out)-1].Parts = append(out[len(out)-1].Parts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("erasure: open: %w", err)
	}
	return out, total, nil
}

// History returns the audit entries erasure.*, newest first: at most
// limit (DefaultHistoryLimit for 0, at most MaxHistoryLimit), older than
// beforeSeq if it is above 0.
func (s *Service) History(ctx context.Context, beforeSeq int64, limit int) ([]audit.Record, error) {
	switch {
	case limit <= 0:
		limit = DefaultHistoryLimit
	case limit > MaxHistoryLimit:
		limit = MaxHistoryLimit
	}
	recs, err := s.log.List(ctx, audit.Filter{ActionPrefix: actionPrefix, BeforeSeq: beforeSeq, Limit: limit})
	if err != nil {
		return nil, fmt.Errorf("erasure: history: %w", err)
	}
	return recs, nil
}

// Retry makes every open part of the core and of a module with a route
// due now and wakes the worker; a part of a module without route keeps
// waiting. The attempts stay, so the pause after the next failure grows
// on. It records erasure.retry with the number of parts as by and returns
// that number. Within RetryEvery of the last Retry it returns ErrTooSoon
// and changes nothing.
func (s *Service) Retry(ctx context.Context, by audit.Actor) (int, error) {
	s.retryMu.Lock()
	defer s.retryMu.Unlock()
	now := s.now()
	if !s.lastRetry.IsZero() && now.Sub(s.lastRetry) < RetryEvery && !now.Before(s.lastRetry) {
		return 0, ErrTooSoon
	}
	var n int64
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		routes, err := ingress.ListTx(ctx, tx)
		if err != nil {
			return err
		}
		ids := []string{}
		for _, r := range routes {
			ids = append(ids, r.ModuleID)
		}
		routed, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		at := formatTime(now)
		res, err := tx.ExecContext(ctx, `UPDATE erasure_parts SET next_attempt_at = min(next_attempt_at, ?)
			WHERE part = 'core' OR part IN (SELECT value FROM json_each(?))`, at, string(routed))
		if err != nil {
			return err
		}
		if n, err = res.RowsAffected(); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionRetry, Details: map[string]string{"parts": strconv.FormatInt(n, 10)}})
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("erasure: retry: %w", err)
	}
	s.lastRetry = now
	s.Kick()
	return int(n), nil
}

// Replays returns the targets a restore left to erase again
// (erasure_replays), the accounts first: erasing a member also deletes
// its account, which would otherwise be queued a second time.
func (s *Service) Replays(ctx context.Context) ([]Target, error) {
	rows, err := s.st.DB().QueryContext(ctx, `SELECT target_type, target_id FROM erasure_replays
		ORDER BY target_type = 'member', deleted_at, target_id`)
	if err != nil {
		return nil, fmt.Errorf("erasure: replays: %w", err)
	}
	defer rows.Close()
	var out []Target
	for rows.Next() {
		var t Target
		if err := rows.Scan(&t.Type, &t.ID); err != nil {
			return nil, fmt.Errorf("erasure: replays: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erasure: replays: %w", err)
	}
	return out, nil
}

// DropReplay deletes the replay of t without an erasure: the target is
// gone already. EnqueueTx drops it with the erasure.
func (s *Service) DropReplay(ctx context.Context, t Target) error {
	if _, err := s.st.DB().ExecContext(ctx, `DELETE FROM erasure_replays WHERE target_type = ? AND target_id = ?`, t.Type, t.ID); err != nil {
		return fmt.Errorf("erasure: drop replay: %w", err)
	}
	return nil
}

// Enqueue queues the erasure of t in a transaction of its own, for a
// target that is already gone from the core (a replayed account): the
// modules still erase it.
func (s *Service) Enqueue(ctx context.Context, t Target, reason string) (string, error) {
	var id string
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = s.EnqueueTx(ctx, tx, t, reason)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("erasure: enqueue: %w", err)
	}
	return id, nil
}

// QueueReplaysTx adds the targets to erasure_replays in tx, keeping a row
// that is there already, and records erasure.replay_queued with their
// number as by about target (the backup). vos-core backup restore calls
// it with the deletions the replaced database recorded after the backup.
func QueueReplaysTx(ctx context.Context, tx *sql.Tx, log *audit.Log, by audit.Actor, target audit.Target, deleted map[Target]time.Time) error {
	for t, at := range deleted {
		if err := t.check(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO erasure_replays (target_type, target_id, deleted_at) VALUES (?, ?, ?)
			ON CONFLICT (target_type, target_id) DO NOTHING`, t.Type, t.ID, formatTime(at)); err != nil {
			return fmt.Errorf("erasure: queue replays: %w", err)
		}
	}
	if _, err := log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionReplayQueued, Target: target,
		Details: map[string]string{"count": strconv.Itoa(len(deleted))}}); err != nil {
		return fmt.Errorf("erasure: queue replays: %w", err)
	}
	return nil
}
