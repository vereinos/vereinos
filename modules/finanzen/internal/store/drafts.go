package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

const (
	// MaxDrafts bounds the open drafts of the club.
	MaxDrafts = 200
	// MaxDraftPayload bounds the payload of a draft in bytes.
	MaxDraftPayload = 16 << 10
	// DraftReminderDays: a draft of a bank account shows a reminder from
	// this many days after the day it was saved.
	DraftReminderDays = 3
)

var (
	// ErrDraftNotFound means there is no such draft, or it is past its
	// period.
	ErrDraftNotFound = errors.New("store: draft not found")
	// ErrTooManyDrafts means the club has MaxDrafts open drafts.
	ErrTooManyDrafts = errors.New("store: too many drafts")
)

// Draft is an entry not booked yet. The module checks nothing in its
// payload (the body of POST /api/entries) but the form; it may be
// incomplete. ExpiresOn is the last day it is kept; Reminder is true for
// a bank account from DraftReminderDays after the day it was saved.
type Draft struct {
	ID        string          `json:"id"`
	AccountID string          `json:"account_id"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
	ExpiresOn string          `json:"expires_on"`
	Reminder  bool            `json:"reminder"`
}

// compactPayload checks that p is a JSON object of at most
// MaxDraftPayload bytes and returns it compacted.
func compactPayload(p json.RawMessage) (string, error) {
	var b bytes.Buffer
	if err := json.Compact(&b, p); err != nil || b.Len() > MaxDraftPayload || b.Len() < 2 || b.Bytes()[0] != '{' {
		return "", invalid("payload")
	}
	return b.String(), nil
}

// draftRetainUntil is the last day of a draft created at createdAt on an
// account of kind.
func draftRetainUntil(createdAt, kind string) (string, error) {
	at, err := time.Parse(timeLayout, createdAt)
	if err != nil {
		return "", fmt.Errorf("store: draft created_at: %w", err)
	}
	return retention.DraftRetainUntil(retention.Today(at), kind == KindCash).Format(time.DateOnly), nil
}

// draftDay is payload.booked_on of a draft when it is an ISO day: the
// day decides the fiscal year of a draft (F4a). An incomplete draft has
// none.
func draftDay(payload string) (time.Time, bool) {
	var p struct {
		BookedOn json.RawMessage `json:"booked_on"`
	}
	var day string
	if json.Unmarshal([]byte(payload), &p) != nil || json.Unmarshal(p.BookedOn, &day) != nil {
		return time.Time{}, false
	}
	return parseDay(day)
}

// checkDraftYear is ErrYearClosed for a draft whose day lies in a closed
// fiscal year (R4-k).
func checkDraftYear(ctx context.Context, q querier, payload string) error {
	day, ok := draftDay(payload)
	if !ok {
		return nil
	}
	state, err := yearState(ctx, q, day.Year())
	switch {
	case errors.Is(err, ErrYearNotFound):
		return nil
	case err != nil:
		return err
	case state == YearClosed:
		return ErrYearClosed
	}
	return nil
}

// accountKind returns the kind of the account id, or ErrUnknownAccount.
func accountKind(ctx context.Context, q querier, id string) (string, error) {
	a, err := readAccount(ctx, q, id)
	if errors.Is(err, ErrNotFound) {
		return "", ErrUnknownAccount
	}
	return a.Kind, err
}

// CreateDraft saves a draft on the account accountID as sub. No audit
// row: a draft is no record. A day in a closed year is ErrYearClosed.
func (s *Store) CreateDraft(ctx context.Context, accountID string, payload json.RawMessage, sub string) (Draft, error) {
	body, err := compactPayload(payload)
	if err != nil {
		return Draft{}, err
	}
	id := s.newID()
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		kind, err := accountKind(ctx, tx, accountID)
		if err != nil {
			return err
		}
		if err := checkDraftYear(ctx, tx, body); err != nil {
			return err
		}
		var open int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM drafts WHERE retain_until >= ?`, s.Today().Format(time.DateOnly)).Scan(&open); err != nil {
			return fmt.Errorf("store: drafts: %w", err)
		}
		if open >= MaxDrafts {
			return ErrTooManyDrafts
		}
		now := formatTime(s.now())
		until, err := draftRetainUntil(now, kind)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO drafts (id, account_id, payload, created_by_sub, created_at, updated_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, accountID, body, nullable(sub), now, now, until)
		if err != nil {
			return fmt.Errorf("store: create draft: %w", err)
		}
		return nil
	})
	if err != nil {
		return Draft{}, err
	}
	return s.Draft(ctx, id)
}

// AnyAccount lets UpdateDraft, DeleteDraft and BookDraft act on a draft
// on every account.
func AnyAccount(string) bool { return true }

// readDraftWithin reads the open draft id in q; one on an account within
// does not take (nil takes none) is ErrDraftNotFound. Checked in the
// transaction that changes the draft, a move to another account in
// between cannot slip through.
func (s *Store) readDraftWithin(ctx context.Context, q querier, id string, within func(accountID string) bool) (Draft, error) {
	d, err := s.readDraft(ctx, q, id)
	if err != nil {
		return Draft{}, err
	}
	if within == nil || !within(d.AccountID) {
		return Draft{}, ErrDraftNotFound
	}
	return d, nil
}

// UpdateDraft changes account and payload of the open draft id on an
// account within takes. Its period stays on the day it was created; only
// the kind of the account may change it (a bank draft moved to a cash
// box after its first day ends at once). A day in a closed year is
// ErrYearClosed.
func (s *Store) UpdateDraft(ctx context.Context, id, accountID string, payload json.RawMessage, within func(accountID string) bool) (Draft, error) {
	body, err := compactPayload(payload)
	if err != nil {
		return Draft{}, err
	}
	var d Draft
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		d, err = s.readDraftWithin(ctx, tx, id, within)
		if err != nil {
			return err
		}
		kind, err := accountKind(ctx, tx, accountID)
		if err != nil {
			return err
		}
		if err := checkDraftYear(ctx, tx, body); err != nil {
			return err
		}
		until, err := draftRetainUntil(d.CreatedAt, kind)
		if err != nil {
			return err
		}
		d.AccountID, d.Payload, d.UpdatedAt, d.ExpiresOn = accountID, json.RawMessage(body), formatTime(s.now()), until
		if d.Reminder, err = s.reminder(d.CreatedAt, kind); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE drafts SET account_id = ?, payload = ?, updated_at = ?, retain_until = ? WHERE id = ?`,
			d.AccountID, body, d.UpdatedAt, d.ExpiresOn, id)
		if err != nil {
			return fmt.Errorf("store: update draft: %w", err)
		}
		return nil
	})
	if err != nil {
		return Draft{}, err
	}
	return d, nil
}

// reminder reports whether a draft created at createdAt on an account of
// kind shows a reminder today.
func (s *Store) reminder(createdAt, kind string) (bool, error) {
	at, err := time.Parse(timeLayout, createdAt)
	if err != nil {
		return false, fmt.Errorf("store: draft created_at: %w", err)
	}
	return kind == KindBank && !s.Today().Before(retention.Today(at).AddDate(0, 0, DraftReminderDays)), nil
}

const draftColumns = `d.id, d.account_id, d.payload, d.created_at, d.updated_at, d.retain_until, a.kind`

// queryDrafts returns the open drafts matching where (on alias d), oldest
// first.
func (s *Store) queryDrafts(ctx context.Context, q querier, where string, args ...any) ([]Draft, error) {
	args = append([]any{s.Today().Format(time.DateOnly)}, args...)
	rows, err := q.QueryContext(ctx, `SELECT `+draftColumns+` FROM drafts d JOIN accounts a ON a.id = d.account_id
		WHERE d.retain_until >= ? `+where+` ORDER BY d.created_at, d.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: drafts: %w", err)
	}
	defer rows.Close()
	out := []Draft{}
	for rows.Next() {
		var d Draft
		var payload, kind string
		if err := rows.Scan(&d.ID, &d.AccountID, &payload, &d.CreatedAt, &d.UpdatedAt, &d.ExpiresOn, &kind); err != nil {
			return nil, fmt.Errorf("store: drafts: %w", err)
		}
		d.Payload = json.RawMessage(payload)
		if d.Reminder, err = s.reminder(d.CreatedAt, kind); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: drafts: %w", err)
	}
	return out, nil
}

func (s *Store) readDraft(ctx context.Context, q querier, id string) (Draft, error) {
	list, err := s.queryDrafts(ctx, q, `AND d.id = ?`, id)
	if err != nil {
		return Draft{}, err
	}
	if len(list) == 0 {
		return Draft{}, ErrDraftNotFound
	}
	return list[0], nil
}

// Drafts returns every open draft, oldest first.
func (s *Store) Drafts(ctx context.Context) ([]Draft, error) { return s.queryDrafts(ctx, s.db, "") }

// Draft returns the open draft id; one past its period is
// ErrDraftNotFound before the purge run deletes it.
func (s *Store) Draft(ctx context.Context, id string) (Draft, error) {
	return s.readDraft(ctx, s.db, id)
}

// DeleteDraft deletes the open draft id on an account within takes.
func (s *Store) DeleteDraft(ctx context.Context, id string, within func(accountID string) bool) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.readDraftWithin(ctx, tx, id, within); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete draft: %w", err)
		}
		return nil
	})
}

// BookDraft books in as sub and deletes the open draft draftID on an
// account within takes in the same transaction (as BookEntries with a
// manual source); if the booking fails, the draft stays.
func (s *Store) BookDraft(ctx context.Context, draftID string, in NewEntry, sub string, within func(accountID string) bool) ([]Entry, error) {
	var out []Entry
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		if _, err := s.readDraftWithin(ctx, tx, draftID, within); err != nil {
			return err
		}
		// in is not compared with the draft (account, payload): the draft
		// is only a template, what is booked is in, checked as any entry.
		var err error
		if out, err = s.book(ctx, tx, []NewEntry{in}, Source{Kind: SourceManual}, sub); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE id = ?`, draftID); err != nil {
			return fmt.Errorf("store: delete draft: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PurgeDrafts deletes the drafts past retain_until.
func (s *Store) PurgeDrafts(ctx context.Context) (int, error) {
	return rowsAffected(s.db.ExecContext(ctx, `DELETE FROM drafts WHERE retain_until < ?`, s.Today().Format(time.DateOnly)))
}
