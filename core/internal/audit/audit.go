package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Retention bounds. The lower bound matches the delete trigger in
// migration 0003_audit_log.sql.
const (
	DefaultRetention = 365 * 24 * time.Hour
	MinRetention     = 90 * 24 * time.Hour
	MaxRetention     = 3 * 365 * 24 * time.Hour
)

// Actor types.
const (
	ActorUser   = "user"
	ActorModule = "module"
	ActorSystem = "system"
)

// List limits.
const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

// Entry limits.
const (
	maxIDLen         = 64
	maxActionLen     = 64
	maxDetailKeys    = 16
	maxDetailsJSON   = 1024
	actionPurge      = "audit.purge"
	purgeActorID     = "audit"
	purgeDetailCount = "count"
)

// MaxDetailValue is the most characters one detail value may have.
const MaxDetailValue = 128

// ErrInvalidEntry wraps every validation error of Append and AppendTx.
var ErrInvalidEntry = errors.New("audit: invalid entry")

var (
	actionPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	detailKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
)

// Options configures a Log.
type Options struct {
	// Retention is how long entries are kept; zero means DefaultRetention.
	Retention time.Duration
	// Key is the core key (KeySize bytes, core.key). The package derives
	// the MAC key of the chain from it (HKDF-SHA256). Required.
	Key []byte
}

// Actor is who triggered an action. Type is ActorUser, ActorModule or
// ActorSystem; ID is an opaque, never reused identifier.
type Actor struct {
	Type string
	ID   string
}

// Target is what an action concerns. Both fields are empty or both set.
type Target struct {
	Type string
	ID   string
}

// Entry is what a caller records. Details hold field names, counts and IDs,
// never plain personal data (see package doc).
type Entry struct {
	Actor   Actor
	Action  string
	Target  Target
	Details map[string]string
}

// Record is a stored entry.
type Record struct {
	Seq int64
	At  time.Time
	Entry
}

// Filter selects records for List. Zero fields do not filter. Since is
// inclusive, Until exclusive; entries carry whole seconds. BeforeSeq > 0
// returns only records older than that sequence number (paging).
// ActionPrefix selects the actions that start with it, e.g. "erasure.".
type Filter struct {
	ActorID      string
	TargetType   string
	TargetID     string
	Action       string
	ActionPrefix string
	Since        time.Time
	Until        time.Time
	BeforeSeq    int64
	Limit        int
}

// Log is the audit log. It is safe for concurrent use.
type Log struct {
	store     *store.Store
	db        *sql.DB
	retention time.Duration
	key       []byte // MAC key of the chain, derived from Options.Key
	now       func() time.Time
}

// New returns a Log on s. The retention must lie within MinRetention and
// MaxRetention; the key must be KeySize bytes.
func New(s *store.Store, opts Options) (*Log, error) {
	if s == nil {
		return nil, errors.New("audit: store is nil")
	}
	r := opts.Retention
	if r == 0 {
		r = DefaultRetention
	}
	if r < MinRetention || r > MaxRetention {
		return nil, fmt.Errorf("audit: retention %s outside %s to %s", r, MinRetention, MaxRetention)
	}
	key, err := chainKey(opts.Key)
	if err != nil {
		return nil, err
	}
	return &Log{store: s, db: s.DB(), retention: r, key: key, now: time.Now}, nil
}

// Append validates e and stores it with the current time. It returns the
// entry's sequence number.
func (l *Log) Append(ctx context.Context, e Entry) (int64, error) {
	if _, err := validate(e); err != nil {
		return 0, err
	}
	var seq int64
	// Reading the predecessor and writing the entry must be atomic.
	err := l.store.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		seq, err = l.insert(ctx, tx, e)
		return err
	})
	if err != nil {
		return 0, err
	}
	return seq, nil
}

// AppendTx is Append inside the caller's transaction: the entry is stored
// if and only if tx commits. tx must come from the store (a write
// transaction, BEGIN IMMEDIATE), so no other entry can come in between.
func (l *Log) AppendTx(ctx context.Context, tx *sql.Tx, e Entry) (int64, error) {
	if tx == nil {
		return 0, errors.New("audit: transaction is nil")
	}
	return l.insert(ctx, tx, e)
}

// validate checks e and returns its details as JSON. Error messages never
// contain the offending values, which might be personal data.
func validate(e Entry) (string, error) {
	switch e.Actor.Type {
	case ActorUser, ActorModule, ActorSystem:
	default:
		return "", fmt.Errorf("%w: unknown actor type", ErrInvalidEntry)
	}
	if err := checkID("actor id", e.Actor.ID); err != nil {
		return "", err
	}
	if len(e.Action) > maxActionLen || !actionPattern.MatchString(e.Action) {
		return "", fmt.Errorf("%w: action must look like \"member.create\" (at most %d characters)", ErrInvalidEntry, maxActionLen)
	}
	if e.Target != (Target{}) {
		if err := checkID("target type", e.Target.Type); err != nil {
			return "", err
		}
		if err := checkID("target id", e.Target.ID); err != nil {
			return "", err
		}
	}
	if len(e.Details) > maxDetailKeys {
		return "", fmt.Errorf("%w: %d detail keys, at most %d", ErrInvalidEntry, len(e.Details), maxDetailKeys)
	}
	for k, v := range e.Details {
		if !detailKeyPattern.MatchString(k) {
			return "", fmt.Errorf("%w: detail key must match %s", ErrInvalidEntry, detailKeyPattern)
		}
		if !utf8.ValidString(v) || utf8.RuneCountInString(v) > MaxDetailValue {
			return "", fmt.Errorf("%w: detail %q must be valid UTF-8 of at most %d characters", ErrInvalidEntry, k, MaxDetailValue)
		}
	}
	if len(e.Details) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(e.Details)
	if err != nil {
		return "", fmt.Errorf("%w: details: %w", ErrInvalidEntry, err)
	}
	if len(b) > maxDetailsJSON {
		return "", fmt.Errorf("%w: details take %d bytes as JSON, at most %d", ErrInvalidEntry, len(b), maxDetailsJSON)
	}
	return string(b), nil
}

func checkID(what, s string) error {
	if s == "" {
		return fmt.Errorf("%w: %s is empty", ErrInvalidEntry, what)
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxIDLen {
		return fmt.Errorf("%w: %s must be valid UTF-8 of at most %d characters", ErrInvalidEntry, what, maxIDLen)
	}
	return nil
}

// List returns matching records, newest first.
func (l *Log) List(ctx context.Context, f Filter) ([]Record, error) {
	var where []string
	var args []any
	add := func(cond string, arg any) {
		where = append(where, cond)
		args = append(args, arg)
	}
	if f.ActorID != "" {
		add("actor_id = ?", f.ActorID)
	}
	if f.TargetType != "" {
		add("target_type = ?", f.TargetType)
	}
	if f.TargetID != "" {
		add("target_id = ?", f.TargetID)
	}
	if f.Action != "" {
		add("action = ?", f.Action)
	}
	if f.ActionPrefix != "" {
		where = append(where, "substr(action, 1, ?) = ?")
		args = append(args, utf8.RuneCountInString(f.ActionPrefix), f.ActionPrefix)
	}
	if !f.Since.IsZero() {
		add("at >= ?", formatTime(ceilSecond(f.Since)))
	}
	if !f.Until.IsZero() {
		add("at < ?", formatTime(ceilSecond(f.Until)))
	}
	if f.BeforeSeq > 0 {
		add("seq < ?", f.BeforeSeq)
	}
	query := `SELECT seq, at, actor_type, actor_id, action, target_type, target_id, details FROM audit_log`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY seq DESC LIMIT ?"
	args = append(args, normLimit(f.Limit))
	return l.query(ctx, query, args...)
}

// ListBySubject returns records in which id is the actor or the target,
// newest first. It is the basis for access requests (GDPR Art. 15), which
// must be complete: page with beforeSeq set to the last returned Seq until
// fewer than limit records come back. beforeSeq 0 starts with the newest.
func (l *Log) ListBySubject(ctx context.Context, id string, beforeSeq int64, limit int) ([]Record, error) {
	if id == "" {
		return nil, errors.New("audit: subject id is empty")
	}
	if beforeSeq <= 0 {
		beforeSeq = math.MaxInt64
	}
	return l.query(ctx, listBySubjectQuery, id, id, beforeSeq, normLimit(limit))
}

// listBySubjectQuery uses the indexes audit_log_actor and
// audit_log_target_id instead of reading the whole table.
const listBySubjectQuery = `SELECT seq, at, actor_type, actor_id, action, target_type, target_id, details FROM audit_log
	WHERE (actor_id = ? OR target_id = ?) AND seq < ? ORDER BY seq DESC LIMIT ?`

func (l *Log) query(ctx context.Context, query string, args ...any) ([]Record, error) {
	rows, err := l.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("audit: list: %w", err)
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		var at, details string
		if err := rows.Scan(&r.Seq, &at, &r.Actor.Type, &r.Actor.ID, &r.Action, &r.Target.Type, &r.Target.ID, &details); err != nil {
			return nil, fmt.Errorf("audit: list: %w", err)
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, fmt.Errorf("audit: list: entry %d: %w", r.Seq, err)
		}
		r.At = t.UTC()
		if err := json.Unmarshal([]byte(details), &r.Details); err != nil {
			return nil, fmt.Errorf("audit: list: entry %d: %w", r.Seq, err)
		}
		if len(r.Details) == 0 {
			r.Details = nil
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("audit: list: %w", err)
	}
	return out, nil
}

// Purge deletes the entries older than the retention, records an
// "audit.purge" entry in the same transaction and checkpoints the WAL so
// the deleted rows leave the database files. It returns the number of
// deleted entries. If only the checkpoint fails, the deletion is already
// committed: Purge then returns that number together with the error.
//
// Only a contiguous start of the log goes: everything before the oldest
// entry still within the retention. After the clock went back, an old
// entry behind a young one stays until a later purge, so the chain never
// gets a hole. If entries were deleted, the purge entry records the new
// head of the chain (first_seq, the oldest remaining entry or the purge
// entry itself) and prev, the MAC of the last deleted entry (genesis if it
// had none). Verify starts from there.
func (l *Log) Purge(ctx context.Context) (int64, error) {
	cutoff := formatTime(ceilSecond(l.now().Add(-l.retention)))
	var n int64
	err := l.store.Tx(ctx, func(tx *sql.Tx) error {
		var young sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT min(seq) FROM audit_log WHERE at >= ?`, cutoff).Scan(&young); err != nil {
			return err
		}
		bound := int64(math.MaxInt64)
		if young.Valid {
			bound = young.Int64
		}
		var lastMAC string
		err := tx.QueryRowContext(ctx, `SELECT mac FROM audit_log WHERE seq < ? ORDER BY seq DESC LIMIT 1`, bound).Scan(&lastMAC)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if lastMAC == "" {
			lastMAC = genesis
		}
		// Taken before the delete: if nothing stays, the purge entry still
		// follows the last deleted entry.
		seq, prev, err := nextSeq(ctx, tx)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM audit_log WHERE seq < ?`, bound)
		if err != nil {
			return err
		}
		if n, err = res.RowsAffected(); err != nil {
			return err
		}
		e := Entry{
			Actor:   Actor{Type: ActorSystem, ID: purgeActorID},
			Action:  actionPurge,
			Details: map[string]string{purgeDetailCount: strconv.FormatInt(n, 10)},
		}
		if n > 0 {
			e.Details[purgeDetailFirstSeq] = strconv.FormatInt(min(bound, seq), 10)
			e.Details[purgeDetailPrev] = lastMAC
		}
		details, err := validate(e)
		if err != nil {
			return err
		}
		_, err = l.write(ctx, tx, e, details, seq, prev)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("audit: purge: %w", err)
	}
	slog.InfoContext(ctx, "audit log purged", "deleted", n, "retention_days", int(l.retention/(24*time.Hour)))
	// See store/doc.go: without a checkpoint the deleted rows stay in the WAL.
	if err := l.store.Checkpoint(ctx); errors.Is(err, store.ErrCheckpointBusy) {
		slog.WarnContext(ctx, "audit purge: WAL checkpoint incomplete, readers busy; deleted rows leave the WAL with a later checkpoint")
	} else if err != nil {
		return n, fmt.Errorf("audit: purge: %w", err)
	}
	return n, nil
}

func normLimit(n int) int {
	switch {
	case n <= 0:
		return DefaultLimit
	case n > MaxLimit:
		return MaxLimit
	}
	return n
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ceilSecond rounds t up to a whole second, so that comparisons with
// second-precision entries are exact.
func ceilSecond(t time.Time) time.Time {
	if s := t.Truncate(time.Second); !s.Equal(t) {
		return s.Add(time.Second)
	}
	return t
}
