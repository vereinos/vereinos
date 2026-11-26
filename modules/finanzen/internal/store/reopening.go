package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/retention"
)

// Reopening a closed fiscal year (F4a-ii, docs/finanzen-verfahren.md
// section 12, Prüfpunkte R4-q to R4-v): a request with a reason, made by
// finanzen.abschliessen, takes effect when another account confirms it.

// The states of a request to reopen.
const (
	ReopenPending   = "PENDING"
	ReopenConfirmed = "CONFIRMED"
	ReopenDeclined  = "DECLINED"
	ReopenWithdrawn = "WITHDRAWN"
	ReopenExpired   = "EXPIRED"
)

// MaxReopenReason bounds the reason of a request in characters.
const MaxReopenReason = 140

// The keys of reopen_blocked in GET /api/years/{year}/closing: why no
// request can be made now. Keys of the UI (F4c).
const (
	BlockedYearOpen       = "year_open"
	BlockedAudited        = "audited"
	BlockedNextYearClosed = "next_year_closed"
	BlockedPending        = "pending"
)

var (
	// ErrSamePerson means the account that made the request tries to
	// confirm it (R4-r).
	ErrSamePerson = errors.New("store: same person")
	// ErrNextYearClosed means year + 1 is closed: it is reopened first
	// (R4-s).
	ErrNextYearClosed = errors.New("store: next year closed")
	// ErrReopeningPending means the year has an open request already.
	ErrReopeningPending = errors.New("store: reopening pending")
	// ErrClosingChanged means the closing named is not the last one of
	// the year.
	ErrClosingChanged = errors.New("store: closing changed")
	// ErrReopeningClosed means the request is no longer PENDING.
	ErrReopeningClosed = errors.New("store: reopening closed")
	// ErrExpired means the request expired.
	ErrExpired = errors.New("store: reopening expired")
)

// Reopening is a request to reopen a year; the subs are not shown. Mine
// is set by the API for the session that made it.
type Reopening struct {
	ID          string  `json:"id"`
	Year        int     `json:"year"`
	ClosingID   string  `json:"closing_id"`
	State       string  `json:"state"`
	Reason      string  `json:"reason"`
	RequestedAt string  `json:"requested_at"`
	ExpiresAt   string  `json:"expires_at"`
	DecidedAt   *string `json:"decided_at"`
	Mine        bool    `json:"mine"`
	requestedBy string
}

// RequestedBy reports whether sub made the request.
func (r Reopening) RequestedBy(sub string) bool { return sub != "" && r.requestedBy == sub }

const reopeningColumns = `id, year, closing_id, state, reason, requested_at, expires_at, decided_at, coalesce(requested_by_sub, '')`

func scanReopening(row interface{ Scan(...any) error }) (Reopening, error) {
	var r Reopening
	err := row.Scan(&r.ID, &r.Year, &r.ClosingID, &r.State, &r.Reason, &r.RequestedAt, &r.ExpiresAt, &r.DecidedAt, &r.requestedBy)
	return r, err
}

// readReopening reads the request id in q; ErrNotFound without it.
func readReopening(ctx context.Context, q querier, id string) (Reopening, error) {
	r, err := scanReopening(q.QueryRowContext(ctx, `SELECT `+reopeningColumns+` FROM year_reopenings WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Reopening{}, ErrNotFound
	}
	if err != nil {
		return Reopening{}, fmt.Errorf("store: reopening: %w", err)
	}
	return r, nil
}

// yearReopenings returns the requests of year, oldest first.
func yearReopenings(ctx context.Context, q querier, year int) ([]Reopening, error) {
	out := []Reopening{}
	err := each(ctx, q, `SELECT `+reopeningColumns+` FROM year_reopenings WHERE year = ? ORDER BY requested_at, id`, func(rows *sql.Rows) error {
		r, err := scanReopening(rows)
		if err != nil {
			return err
		}
		out = append(out, r)
		return nil
	}, year)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// reopenBlock is the one rule of when a year may be reopened (R4-q,
// R4-s): the year is closed (ErrYearOpen), has no audit note
// (ErrAudited) and year + 1 is not closed (ErrNextYearClosed). Unknown
// years are ErrYearNotFound. Requests and confirmations check it in the
// same transaction as their change; the trigger fiscal_years_state is
// the second line.
func reopenBlock(ctx context.Context, q querier, year int) error {
	state, err := yearState(ctx, q, year)
	if err != nil {
		return err
	}
	if state != YearClosed {
		return ErrYearOpen
	}
	var audited bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM audits WHERE year = ?)`, year).Scan(&audited); err != nil {
		return fmt.Errorf("store: reopen: %w", err)
	}
	if audited {
		return ErrAudited
	}
	next, err := yearState(ctx, q, year+1)
	if err != nil && !errors.Is(err, ErrYearNotFound) {
		return err
	}
	if next == YearClosed {
		return ErrNextYearClosed
	}
	return nil
}

// reopenBlocked is reopen_blocked of year: the key of reopenBlock, or
// BlockedPending with an open request; nil when a request is possible.
func reopenBlocked(ctx context.Context, q querier, year int, reopenings []Reopening) (*string, error) {
	key := ""
	switch err := reopenBlock(ctx, q, year); {
	case errors.Is(err, ErrYearOpen):
		key = BlockedYearOpen
	case errors.Is(err, ErrAudited):
		key = BlockedAudited
	case errors.Is(err, ErrNextYearClosed):
		key = BlockedNextYearClosed
	case err != nil:
		return nil, err
	}
	if key == "" && slices.ContainsFunc(reopenings, func(r Reopening) bool { return r.State == ReopenPending }) {
		key = BlockedPending
	}
	if key == "" {
		return nil, nil
	}
	return &key, nil
}

// expireDue sets every PENDING request past expires_at to EXPIRED and
// writes REOPEN_REQUEST/EXPIRED for each, without sub.
func (s *Store) expireDue(ctx context.Context, tx *sql.Tx) (int, error) {
	now := formatTime(s.now())
	var ids []string
	err := each(ctx, tx, `SELECT id FROM year_reopenings WHERE state = ? AND expires_at <= ? ORDER BY expires_at, id`, func(r *sql.Rows) error {
		var id string
		if err := r.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}, ReopenPending, now)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.decide(ctx, tx, id, ReopenExpired, ""); err != nil {
			return 0, err
		}
		if err := s.audit(ctx, tx, "", AuditReopenRequest, id, DetailExpired); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// decide moves the PENDING request id to state, decided now by sub (""
// for none). A request that did not take effect is kept
// retention.ReopenYears after today.
func (s *Store) decide(ctx context.Context, tx *sql.Tx, id, state, sub string) error {
	keep := retention.ReopenRetainUntil(s.Today()).Format(time.DateOnly)
	res, err := tx.ExecContext(ctx, `UPDATE year_reopenings SET state = ?, decided_by_sub = ?, decided_at = ?, retain_until = ?
		WHERE id = ? AND state = ?`, state, nullable(sub), formatTime(s.now()), keep, id, ReopenPending)
	if err != nil {
		return fmt.Errorf("store: decide reopening: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: decide reopening: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("store: decide reopening: %d rows", n)
	}
	return nil
}

// ExpireReopenings sets every PENDING request past expires_at to EXPIRED
// (REOPEN_REQUEST/EXPIRED) and returns how many; the daily run calls it.
func (s *Store) ExpireReopenings(ctx context.Context) (int, error) {
	var n int
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		n, err = s.expireDue(ctx, tx)
		return err
	})
	return n, err
}

// RequestReopen requests as sub to reopen year, whose last closing must
// be closingID, in one immediate transaction that first lets due
// requests expire: the reason 1–MaxReopenReason characters, no restore
// pending, the rule of reopenBlock, no other open request. It writes
// REOPEN_REQUEST/REQUESTED; the request expires after
// retention.ReopenDays.
//
// Errors: ErrInvalid, ErrYearNotFound, ErrYearOpen, ErrRestoreUnconfirmed,
// ErrAudited, ErrNextYearClosed, ErrReopeningPending, ErrClosingChanged.
func (s *Store) RequestReopen(ctx context.Context, year int, reason, closingID, sub string) (Reopening, error) {
	reason, ok := text(reason, 1, MaxReopenReason)
	if !ok {
		return Reopening{}, invalid("reason")
	}
	var out Reopening
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx); err != nil {
			return err
		}
		if err := reopenBlock(ctx, tx, year); err != nil {
			return err
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		var pending bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM year_reopenings WHERE year = ? AND state = ?)`, year, ReopenPending).
			Scan(&pending); err != nil {
			return fmt.Errorf("store: reopen: %w", err)
		}
		if pending {
			return ErrReopeningPending
		}
		last, err := lastClosing(ctx, tx, year)
		if err != nil {
			return err
		}
		if last == nil || last.ID != closingID {
			return ErrClosingChanged
		}
		now := s.now()
		out = Reopening{ID: s.newID(), Year: year, ClosingID: closingID, State: ReopenPending, Reason: reason, RequestedAt: formatTime(now),
			ExpiresAt: formatTime(now.AddDate(0, 0, retention.ReopenDays)), Mine: true, requestedBy: sub}
		_, err = tx.ExecContext(ctx, `INSERT INTO year_reopenings (id, year, closing_id, reason, requested_by_sub, requested_at, expires_at, state,
				retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, out.ID, year, closingID, reason, nullable(sub), out.RequestedAt, out.ExpiresAt,
			out.State, retention.RecordRetainUntil(year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: reopen: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditReopenRequest, out.ID, DetailRequested)
	})
	if err != nil {
		return Reopening{}, err
	}
	return out, nil
}

// pendingReopening reads the request id after expireDue in tx: ErrExpired
// for an expired one (expired is true, so that the caller commits the
// expiry), ErrReopeningClosed for one decided otherwise.
func pendingReopening(ctx context.Context, tx *sql.Tx, id string) (r Reopening, expired bool, err error) {
	if r, err = readReopening(ctx, tx, id); err != nil {
		return Reopening{}, false, err
	}
	switch r.State {
	case ReopenPending:
		return r, false, nil
	case ReopenExpired:
		return r, true, ErrExpired
	}
	return r, false, ErrReopeningClosed
}

// ConfirmReopen confirms the request id as sub and so reopens its year
// (ReopenYear), in one immediate transaction that first lets due
// requests expire. sub must not be the account that made the request
// (R4-r); the CHECK of year_reopenings holds it as well. The rights are
// the caller's.
//
// Errors: ErrNotFound, ErrExpired (the request is EXPIRED, also when
// this call expired it), ErrReopeningClosed, ErrSamePerson,
// ErrRestoreUnconfirmed and those of ReopenYear.
func (s *Store) ConfirmReopen(ctx context.Context, id, sub string) (Reopening, error) {
	return s.onPending(ctx, id, func(tx *sql.Tx, r *Reopening) error {
		if r.RequestedBy(sub) || sub == "" {
			return ErrSamePerson
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		return s.reopenYear(ctx, tx, r, sub)
	})
}

// CancelReopen ends the request id as sub: WITHDRAWN when sub made it,
// DECLINED otherwise (REOPEN_REQUEST with that detail). The year stays
// closed. Errors: ErrNotFound, ErrExpired, ErrReopeningClosed.
func (s *Store) CancelReopen(ctx context.Context, id, sub string) (Reopening, error) {
	return s.onPending(ctx, id, func(tx *sql.Tx, r *Reopening) error {
		state, detail := ReopenDeclined, DetailDeclined
		if r.RequestedBy(sub) {
			state, detail = ReopenWithdrawn, DetailWithdrawn
		}
		if err := s.decide(ctx, tx, r.ID, state, sub); err != nil {
			return err
		}
		return s.audit(ctx, tx, sub, AuditReopenRequest, r.ID, detail)
	})
}

// ReopenYear is the effect of a confirmed request without any check of
// rights (for approvals, F4d): the request reopeningID of year, PENDING
// and not expired, is confirmed by sub, which must be another account
// than the requesting one, as in ConfirmReopen.
//
// Errors: ErrNotFound (also for a request of another year), ErrExpired,
// ErrReopeningClosed, ErrSamePerson and those of reopenYear.
func (s *Store) ReopenYear(ctx context.Context, year int, reopeningID, sub string) (Reopening, error) {
	return s.onPending(ctx, reopeningID, func(tx *sql.Tx, r *Reopening) error {
		if r.Year != year {
			return ErrNotFound
		}
		if r.RequestedBy(sub) || sub == "" {
			return ErrSamePerson
		}
		return s.reopenYear(ctx, tx, r, sub)
	})
}

// onPending runs fn on the PENDING request id in one immediate
// transaction after expireDue and returns the request as read again. An
// expired request commits its expiry and answers ErrExpired.
func (s *Store) onPending(ctx context.Context, id string, fn func(tx *sql.Tx, r *Reopening) error) (Reopening, error) {
	var out Reopening
	var result error
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx); err != nil {
			return err
		}
		r, expired, err := pendingReopening(ctx, tx, id)
		if expired {
			result = err
			return nil
		}
		if err != nil {
			return err
		}
		if err := fn(tx, &r); err != nil {
			return err
		}
		out, err = readReopening(ctx, tx, id)
		return err
	})
	if err != nil {
		return Reopening{}, err
	}
	if result != nil {
		return Reopening{}, result
	}
	return out, nil
}

// reopenYear confirms r as sub in tx: the rule of reopenBlock, r still on
// the last closing (ErrClosingChanged). In this order, which the trigger
// fiscal_years_state needs: r becomes CONFIRMED, an open audit draft of
// the year DISCARDED (its signatures stay; AUDIT_DRAFT/DISCARDED), the
// year OPEN (YEAR_REOPENED/OPEN). The closing, the carried opening
// balances of year + 1 and their lock stay as they are (R4-t, R4-u).
func (s *Store) reopenYear(ctx context.Context, tx *sql.Tx, r *Reopening, sub string) error {
	if err := reopenBlock(ctx, tx, r.Year); err != nil {
		return err
	}
	last, err := lastClosing(ctx, tx, r.Year)
	if err != nil {
		return err
	}
	if last == nil || last.ID != r.ClosingID {
		return ErrClosingChanged
	}
	var draftID *string
	err = tx.QueryRowContext(ctx, `SELECT id FROM audit_drafts WHERE year = ? AND state = ?`, r.Year, AuditDraftOpen).Scan(&draftID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: reopen: %w", err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE year_reopenings SET state = ?, decided_by_sub = ?, decided_at = ?, discarded_draft_id = ?, retain_until = ?
		WHERE id = ? AND state = ?`, ReopenConfirmed, nullable(sub), formatTime(s.now()), draftID,
		retention.RecordRetainUntil(r.Year).Format(time.DateOnly), r.ID, ReopenPending)
	if err != nil {
		return fmt.Errorf("store: reopen: %w", err)
	}
	if draftID != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE audit_drafts SET state = ? WHERE id = ?`, AuditDraftDiscarded, *draftID); err != nil {
			return fmt.Errorf("store: reopen: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditDraftChanged, *draftID, DetailDiscarded); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE fiscal_years SET state = ? WHERE year = ?`, YearOpen, r.Year); err != nil {
		return fmt.Errorf("store: reopen: %w", err)
	}
	return s.audit(ctx, tx, sub, AuditYearReopened, strconv.Itoa(r.Year), DetailOpen)
}

// ReopeningsBy reports whether sub made or confirmed a request that took
// effect: /vos/erase names year_reopenings in retained then.
func (s *Store) ReopeningsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM year_reopenings WHERE state = ?1 AND (requested_by_sub = ?2 OR decided_by_sub = ?2))`,
		ReopenConfirmed, sub).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("store: reopenings by: %w", err)
	}
	return found, nil
}

// eraseReopenings is the part of EraseAccount for year_reopenings in tx:
// the open requests of sub become WITHDRAWN (REOPEN_REQUEST/WITHDRAWN
// without sub), and sub is cleared from every request that did not take
// effect. Confirmed ones keep it (ReopeningsBy).
func (s *Store) eraseReopenings(ctx context.Context, tx *sql.Tx, sub string) (int64, error) {
	var ids []string
	err := each(ctx, tx, `SELECT id FROM year_reopenings WHERE state = ? AND requested_by_sub = ? ORDER BY id`, func(r *sql.Rows) error {
		var id string
		if err := r.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}, ReopenPending, sub)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.decide(ctx, tx, id, ReopenWithdrawn, ""); err != nil {
			return 0, err
		}
		if err := s.audit(ctx, tx, "", AuditReopenRequest, id, DetailWithdrawn); err != nil {
			return 0, err
		}
	}
	var rows int64
	for _, q := range []string{
		`UPDATE year_reopenings SET requested_by_sub = NULL WHERE requested_by_sub = ? AND state <> 'CONFIRMED'`,
		`UPDATE year_reopenings SET decided_by_sub = NULL WHERE decided_by_sub = ? AND state <> 'CONFIRMED'`,
	} {
		res, err := tx.ExecContext(ctx, q, sub)
		if err != nil {
			return 0, fmt.Errorf("store: erase reopenings: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: erase reopenings: %w", err)
		}
		rows += n
	}
	return rows, nil
}
