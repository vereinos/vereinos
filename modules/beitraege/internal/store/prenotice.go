package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/sepa"
)

// PrenoticeList is the source of a pre-notification written by the list
// for serial letters (POST /api/prenotices/list).
const PrenoticeList = "LIST"

// The reasons of a PrenoticeWarning: the first that applies wins.
const (
	// PrenoticeMissing: the mandate has no pre-notification.
	PrenoticeMissing = "missing"
	// PrenoticeDate: none is for the day of the collection.
	PrenoticeDate = "date"
	// PrenoticeAmount: none for that day has the amount collected.
	PrenoticeAmount = "amount"
	// PrenoticeIBANChanged: every one that fits is older than the last
	// change of the IBAN.
	PrenoticeIBANChanged = "iban_changed"
	// PrenoticeTooLate: every one that fits was written less than
	// prenotice_days before the collection.
	PrenoticeTooLate = "too_late"
)

// PrenoticeWarning is a mandate of a collection without a fitting
// pre-notification. It blocks nothing.
type PrenoticeWarning struct {
	MandateID        string `json:"mandate_id"`
	MandateReference string `json:"mandate_reference"`
	Reason           string `json:"reason"`
}

// PrenoticeLine is a mandate on the list of pre-notifications: what the
// account holder is told. IBAN is masked.
type PrenoticeLine struct {
	Reference, HolderName, IBAN string
	AmountCents                 int64
}

// PrenoticeListing is the list of pre-notifications of a collection on
// CollectionDate, by mandate reference.
type PrenoticeListing struct {
	CreditorName, CreditorID string
	CollectionDate           string
	Lines                    []PrenoticeLine
	Today                    time.Time
}

// PrenoticeListFor selects the mandates of a collection on date ("" the
// earliest day) as PreviewCollection does, with the returned items
// recollect taken again, and calls render in one
// transaction with one prenotices row (LIST, due_on the day of the
// collection) per mandate: if render fails, nothing stays. Without a
// creditor ID it is ErrCreditorMissing. No IBAN is opened.
func (s *Store) PrenoticeListFor(ctx context.Context, date, sub string, render func(PrenoticeListing) error, recollect ...string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := creditor(ctx, tx)
		if err != nil {
			return err
		}
		if c == nil {
			return ErrCreditorMissing
		}
		d, _, err := s.collectionDate(ctx, tx, date)
		if err != nil {
			return err
		}
		sel, err := selectCharges(ctx, tx, d, recollect)
		if err != nil {
			return err
		}
		l := PrenoticeListing{CreditorName: c.name, CreditorID: c.id, CollectionDate: d.Format(dateLayout), Lines: []PrenoticeLine{}, Today: s.today()}
		at := s.now()
		for _, m := range sel.mandates {
			var head string
			if err := tx.QueryRowContext(ctx, `SELECT iban_head FROM mandates WHERE id = ?`, m.id).Scan(&head); err != nil {
				return fmt.Errorf("store: mandate: %w", err)
			}
			l.Lines = append(l.Lines, PrenoticeLine{Reference: m.reference, HolderName: m.holderName, IBAN: maskIBAN(head, m.ibanLast4),
				AmountCents: m.amount})
			if err := s.writePrenotice(ctx, tx, m.id, sub, m.amount, l.CollectionDate, PrenoticeList, at); err != nil {
				return err
			}
		}
		return render(l)
	})
}

// writePrenotice writes a pre-notification at the time at. One of the
// same mandate, source and due day written on the same day (time zone of
// the club) is replaced: printing twice a day leaves the latest only,
// older days stay as proof.
func (s *Store) writePrenotice(ctx context.Context, tx *sql.Tx, mandateID, sub string, cents int64, dueOn, source string, at time.Time) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, created_at FROM prenotices WHERE mandate_id = ? AND source = ? AND due_on = ?`,
		mandateID, source, dueOn)
	if err != nil {
		return fmt.Errorf("store: prenotice: %w", err)
	}
	var same []string
	day := at.In(s.loc).Format(dateLayout)
	for rows.Next() {
		var id, created string
		if err := rows.Scan(&id, &created); err != nil {
			rows.Close()
			return fmt.Errorf("store: prenotice: %w", err)
		}
		if t, err := time.Parse(time.RFC3339Nano, created); err == nil && t.In(s.loc).Format(dateLayout) == day {
			same = append(same, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: prenotice: %w", err)
	}
	for _, id := range same {
		if _, err := tx.ExecContext(ctx, `DELETE FROM prenotices WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: prenotice: %w", err)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO prenotices (id, mandate_id, created_at, created_by_sub, amount_cents, due_on, source)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, s.newID(), mandateID, formatTime(at), sub, cents, dueOn, source)
	if err != nil {
		return fmt.Errorf("store: prenotice: %w", err)
	}
	return nil
}

// firstBankDayFrom is d itself when it is a TARGET2 business day, else
// the next one.
func firstBankDayFrom(d time.Time) time.Time {
	for !sepa.IsBankDay(d) {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// prenoticeFits tells whether a pre-notification for dueOn from source
// announces a collection on d: the same day, or for the plan of the
// mandate form also the first business day from its due day.
func prenoticeFits(dueOn, source string, d time.Time) bool {
	if dueOn == d.Format(dateLayout) {
		return true
	}
	if source != PrenoticeForm {
		return false
	}
	due, ok := parseDate(dueOn)
	return ok && firstBankDayFrom(due).Equal(d)
}

// ibanChangedAt is when the IBAN of the mandate id last changed: the
// latest MANDATE_CHANGED IBAN in the audit log, else iban_changed_at
// (booking clears it, the audit log keeps it); nil when never.
func ibanChangedAt(ctx context.Context, q querier, id string) (*time.Time, error) {
	var at sql.NullString
	err := q.QueryRowContext(ctx, `SELECT coalesce(
			(SELECT max(at) FROM audit WHERE action = ? AND object_id = ? AND detail = ?),
			(SELECT iban_changed_at FROM mandates WHERE id = ?))`, AuditMandateChanged, id, detailIBAN, id).Scan(&at)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("store: iban changed: %w", err)
	}
	if !at.Valid {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, at.String)
	if err != nil {
		return nil, fmt.Errorf("store: iban changed: %w", err)
	}
	return &t, nil
}

// prenoticeWarnings checks each mandate of sel, collected on d, against
// its pre-notifications; see the reasons above. A mandate that fits has
// no entry.
func (s *Store) prenoticeWarnings(ctx context.Context, q querier, sel selection, d time.Time) ([]PrenoticeWarning, error) {
	out := []PrenoticeWarning{}
	if len(sel.mandates) == 0 {
		return out, nil
	}
	set, err := settings(ctx, q)
	if err != nil {
		return nil, err
	}
	latestDay := d.AddDate(0, 0, -set.PrenoticeDays).Format(dateLayout)
	for _, m := range sel.mandates {
		pns, err := prenotices(ctx, q, m.id)
		if err != nil {
			return nil, err
		}
		changed, err := ibanChangedAt(ctx, q, m.id)
		if err != nil {
			return nil, err
		}
		reason := PrenoticeMissing
		if len(pns) > 0 {
			reason = PrenoticeDate
		}
		for _, p := range pns {
			if !prenoticeFits(p.DueOn, p.Source, d) {
				continue
			}
			if p.AmountCents != m.amount {
				reason = later(reason, PrenoticeAmount)
				continue
			}
			created, err := time.Parse(time.RFC3339Nano, p.CreatedAt)
			if err != nil {
				return nil, fmt.Errorf("store: prenotice created: %w", err)
			}
			if changed != nil && created.Before(*changed) {
				reason = later(reason, PrenoticeIBANChanged)
				continue
			}
			if created.In(s.loc).Format(dateLayout) > latestDay {
				reason = later(reason, PrenoticeTooLate)
				continue
			}
			reason = ""
			break
		}
		if reason != "" {
			out = append(out, PrenoticeWarning{MandateID: m.id, MandateReference: m.reference, Reason: reason})
		}
	}
	return out, nil
}

// prenoticeStages orders the reasons: a pre-notification that passes more
// checks names the reason of the later stage.
var prenoticeStages = map[string]int{PrenoticeMissing: 0, PrenoticeDate: 1, PrenoticeAmount: 2, PrenoticeIBANChanged: 3, PrenoticeTooLate: 4}

func later(a, b string) string {
	if prenoticeStages[b] > prenoticeStages[a] {
		return b
	}
	return a
}
