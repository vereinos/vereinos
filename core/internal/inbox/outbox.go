package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/notify"
)

// Outbox timing.
const (
	// OutboxInterval is how often RunOutbox looks for due hints when
	// nothing wakes it.
	OutboxInterval = 30 * time.Second
	// outboxBatch is how many hints one round sends at most.
	outboxBatch = 100
	// maxBackoff bounds the wait after failed attempts.
	maxBackoff = 6 * time.Hour
)

// hintTitle is the title of the hint; the title of the document is its
// text.
var hintTitle = map[string]string{
	"de": "Neues Dokument im Postfach",
	"en": "New document in your inbox",
}

// Wake tells RunOutbox that a hint waits; it never blocks.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// RunOutbox sends the waiting hints at once, then whenever Wake is called
// and every OutboxInterval, until ctx ends. Unopened digital deliveries go
// on the print list in the same rounds. Hints that were committed but not
// sent before a restart go out with the first round.
func (s *Service) RunOutbox(ctx context.Context) {
	t := time.NewTicker(OutboxInterval)
	defer t.Stop()
	for {
		if _, err := s.SendHints(ctx); err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "inbox: outbox failed", "err", err)
		}
		if _, err := s.ListUnopened(ctx); err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "inbox: print list failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

// due is a hint to send.
type due struct {
	deliveryID, documentID, memberID, sha, retain, title string
	attempts                                             int
}

// SendHints sends the due hints of the outbox: per delivery one
// notification to the account of the member (source core.inbox, kind
// document, key = delivery ID, so a repeat after a crash between sending
// and recording stores nothing twice), then hint_sent and the row goes. A
// failed send waits with doubling backoff. A member who has no account
// that is not locked any more gets no hint and no hint_sent; the delivery
// then goes on the print list once print_after_days passed. It returns
// how many hints went out.
func (s *Service) SendHints(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.delivery_id, d.document_id, d.member_id, doc.sha256, doc.retain_until, doc.title, o.attempts
		FROM inbox_outbox o JOIN inbox_deliveries d ON d.id = o.delivery_id JOIN inbox_documents doc ON doc.id = d.document_id
		WHERE o.next_at <= ? ORDER BY o.next_at LIMIT ?`, formatTime(s.now()), outboxBatch)
	if err != nil {
		return 0, fmt.Errorf("inbox: outbox: %w", err)
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.deliveryID, &d.documentID, &d.memberID, &d.sha, &d.retain, &d.title, &d.attempts); err != nil {
			rows.Close()
			return 0, fmt.Errorf("inbox: outbox: %w", err)
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("inbox: outbox: %w", err)
	}
	sent, failed, dropped := 0, 0, 0
	for _, d := range list {
		if ctx.Err() != nil {
			break
		}
		ok, err := s.sendHint(ctx, d)
		switch {
		case err != nil && ctx.Err() != nil:
			// Shutting down is no failed attempt: the row stays as it
			// is and goes after the next start (the key keeps it once).
			return sent, nil
		case err != nil:
			failed++
			s.log.WarnContext(ctx, "inbox: hint failed, will retry", "attempts", d.attempts+1, "err", err)
			if err := s.retryLater(ctx, d); err != nil {
				return sent, err
			}
		case ok:
			sent++
		default:
			dropped++
		}
	}
	if sent+failed+dropped > 0 {
		s.log.InfoContext(ctx, "inbox: hints", "sent", sent, "failed", failed, "no_account", dropped)
	}
	return sent, nil
}

// sendHint sends one hint and records it. It reports false if the member
// has no usable account any more (the row went without a hint).
func (s *Service) sendHint(ctx context.Context, d due) (bool, error) {
	var accounts int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM accounts WHERE member_id = ? AND disabled_at IS NULL`, d.memberID).Scan(&accounts); err != nil {
		return false, fmt.Errorf("inbox: hint: %w", err)
	}
	if accounts == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM inbox_outbox WHERE delivery_id = ?`, d.deliveryID)
		if err != nil {
			return false, fmt.Errorf("inbox: hint: %w", err)
		}
		return false, nil
	}
	var title map[string]string
	if err := json.Unmarshal([]byte(d.title), &title); err != nil {
		return false, fmt.Errorf("inbox: hint: title: %w", err)
	}
	err := s.sender.Send(ctx, notify.Notification{
		To:     notify.Recipient{MemberID: d.memberID},
		Source: Source, Kind: NotifyKind, Importance: notify.High,
		Title: hintTitle, Text: title,
		URL: PagePath + "/" + d.deliveryID,
		Key: d.deliveryID,
	})
	if err != nil {
		return false, err
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM inbox_outbox WHERE delivery_id = ?`, d.deliveryID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err // another round recorded it
		}
		ts := formatTime(s.now())
		res, err = tx.ExecContext(ctx, `UPDATE inbox_deliveries SET hint_at = ? WHERE id = ? AND hint_at IS NULL`, ts, d.deliveryID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return s.appendEvent(ctx, tx, newEvent{at: ts, event: EventHintSent, documentID: d.documentID, deliveryID: d.deliveryID,
			memberID: d.memberID, retain: d.retain, docSHA: d.sha})
	})
	if err != nil {
		return false, fmt.Errorf("inbox: record hint: %w", err)
	}
	return true, nil
}

// retryLater counts a failed attempt and schedules the next one.
func (s *Service) retryLater(ctx context.Context, d due) error {
	wait := time.Minute << min(d.attempts, 20)
	wait = min(wait, maxBackoff)
	_, err := s.db.ExecContext(ctx, `UPDATE inbox_outbox SET attempts = attempts + 1, next_at = ? WHERE delivery_id = ?`,
		formatTime(s.now().Add(wait)), d.deliveryID)
	if err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("inbox: outbox: %w", err)
	}
	return nil
}
