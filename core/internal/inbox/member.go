package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// MaxList is how many documents the inbox of a member lists, newest first.
const MaxList = 500

// Document is a delivery as the member or the board sees it.
type Document struct {
	// ID is the ID of the delivery.
	ID          string
	DocumentID  string
	MemberID    string
	Source      string
	Kind        string
	Title       map[string]string
	Filename    string
	Size        int64
	Way         string
	Reason      string
	DeliveredAt time.Time
	HintAt      *time.Time
	OpenedAt    *time.Time
	ListedAt    *time.Time
	PostalAt    *time.Time

	sha    string
	retain string
}

const documentColumns = `d.id, d.document_id, d.member_id, doc.source, doc.kind, doc.title, doc.filename, doc.size, d.way, d.reason,
	d.delivered_at, d.hint_at, d.opened_at, d.print_listed_at, d.postal_at, doc.sha256, doc.retain_until`

const documentFrom = ` FROM inbox_deliveries d JOIN inbox_documents doc ON doc.id = d.document_id`

// scanDocument reads documentColumns and then extra.
func scanDocument(sc interface{ Scan(...any) error }, extra ...any) (Document, error) {
	var d Document
	var title, delivered string
	var hint, opened, listed, postal sql.NullString
	dest := append([]any{&d.ID, &d.DocumentID, &d.MemberID, &d.Source, &d.Kind, &title, &d.Filename, &d.Size, &d.Way, &d.Reason,
		&delivered, &hint, &opened, &listed, &postal, &d.sha, &d.retain}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return Document{}, err
	}
	if err := json.Unmarshal([]byte(title), &d.Title); err != nil {
		return Document{}, fmt.Errorf("title: %w", err)
	}
	d.DeliveredAt = parseTime(delivered)
	d.HintAt, d.OpenedAt, d.ListedAt, d.PostalAt = optTime(hint), optTime(opened), optTime(listed), optTime(postal)
	return d, nil
}

func optTime(s sql.NullString) *time.Time {
	if !s.Valid {
		return nil
	}
	t := parseTime(s.String)
	return &t
}

func (s *Service) documents(ctx context.Context, query string, args ...any) ([]Document, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+documentColumns+documentFrom+` `+query, args...)
	if err != nil {
		return nil, fmt.Errorf("inbox: list: %w", err)
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, fmt.Errorf("inbox: list: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inbox: list: %w", err)
	}
	return out, nil
}

// List returns the documents delivered to the member of accountID, newest
// first: digital and print ones alike, it is their document. An account
// without member, or a locked one, has none.
func (s *Service) List(ctx context.Context, accountID string) ([]Document, error) {
	member, err := s.memberOf(ctx, accountID)
	if errors.Is(err, ErrNoMember) {
		return []Document{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.documents(ctx, `WHERE d.member_id = ? ORDER BY d.delivered_at DESC, d.id LIMIT ?`, member, MaxList)
}

// Unopened returns at most limit unopened documents of the member of
// accountID, newest first.
func (s *Service) Unopened(ctx context.Context, accountID string, limit int) ([]Document, error) {
	member, err := s.memberOf(ctx, accountID)
	if errors.Is(err, ErrNoMember) {
		return []Document{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.documents(ctx, `WHERE d.member_id = ? AND d.opened_at IS NULL ORDER BY d.delivered_at DESC, d.id LIMIT ?`, member, limit)
}

// UnopenedCount is the number of unopened documents of the member of
// accountID: the counter of the top bar.
func (s *Service) UnopenedCount(ctx context.Context, accountID string) (int, error) {
	member, err := s.memberOf(ctx, accountID)
	if errors.Is(err, ErrNoMember) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM inbox_deliveries WHERE member_id = ? AND opened_at IS NULL`, member).Scan(&n); err != nil {
		return 0, fmt.Errorf("inbox: count: %w", err)
	}
	return n, nil
}

// own returns the delivery if it belongs to the member of accountID, else
// ErrNotFound: the same for a foreign and an unknown one.
func (s *Service) own(ctx context.Context, accountID, deliveryID string) (Document, error) {
	member, err := s.memberOf(ctx, accountID)
	if errors.Is(err, ErrNoMember) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, err
	}
	return s.delivery(ctx, `WHERE d.id = ? AND d.member_id = ?`, deliveryID, member)
}

func (s *Service) delivery(ctx context.Context, where string, args ...any) (Document, error) {
	d, err := scanDocument(s.db.QueryRowContext(ctx, `SELECT `+documentColumns+documentFrom+` `+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, fmt.Errorf("inbox: delivery: %w", err)
	}
	return d, nil
}

// OpenOwn opens the PDF of a delivery to the member of accountID after
// checking its hash. The caller closes the file and calls MarkOpened once
// all bytes went out.
func (s *Service) OpenOwn(ctx context.Context, accountID, deliveryID string) (*os.File, Document, error) {
	d, err := s.own(ctx, accountID, deliveryID)
	if err != nil {
		return nil, Document{}, err
	}
	f, err := s.openVerified(ctx, d.DocumentID, d.sha, d.Size)
	if err != nil {
		return nil, Document{}, err
	}
	return f, d, nil
}

// MarkOpened records the first complete download of a delivery by the
// member's own account; later ones change nothing.
func (s *Service) MarkOpened(ctx context.Context, d Document) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		ts := formatTime(s.now())
		res, err := tx.ExecContext(ctx, `UPDATE inbox_deliveries SET opened_at = ? WHERE id = ? AND opened_at IS NULL`, ts, d.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return s.appendEvent(ctx, tx, newEvent{at: ts, event: EventOpened, documentID: d.DocumentID, deliveryID: d.ID,
			memberID: d.MemberID, retain: d.retain, docSHA: d.sha})
	})
	if err != nil {
		return fmt.Errorf("inbox: opened: %w", err)
	}
	return nil
}

// Step is one event of the protocol of a delivery.
type Step struct {
	Event   string
	At      time.Time
	Details map[string]string
}

// Protocol returns the events of a delivery to the member of accountID,
// oldest first.
func (s *Service) Protocol(ctx context.Context, accountID, deliveryID string) (Document, []Step, error) {
	d, err := s.own(ctx, accountID, deliveryID)
	if err != nil {
		return Document{}, nil, err
	}
	steps, err := s.steps(ctx, d.ID)
	return d, steps, err
}

func (s *Service) steps(ctx context.Context, deliveryID string) ([]Step, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT event, at, details FROM inbox_events WHERE delivery_id = ? ORDER BY seq`, deliveryID)
	if err != nil {
		return nil, fmt.Errorf("inbox: protocol: %w", err)
	}
	defer rows.Close()
	out := []Step{}
	for rows.Next() {
		var st Step
		var at, details string
		if err := rows.Scan(&st.Event, &at, &details); err != nil {
			return nil, fmt.Errorf("inbox: protocol: %w", err)
		}
		st.At = parseTime(at)
		if err := json.Unmarshal([]byte(details), &st.Details); err != nil {
			return nil, fmt.Errorf("inbox: protocol: %w", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inbox: protocol: %w", err)
	}
	return out, nil
}

// Consent is the state of digital delivery for an account.
type Consent struct {
	// Member: the account belongs to an active member, who may consent.
	Member bool
	Given  bool
	Since  time.Time
	// By is RecordedSelf or RecordedAdmin.
	By string
	// Prompt is PromptOpen, PromptLater or PromptDismissed.
	Prompt string
}

// ConsentState returns the consent of the member of accountID and what
// the account chose in the wizard.
func (s *Service) ConsentState(ctx context.Context, accountID string) (Consent, error) {
	c := Consent{Prompt: PromptOpen}
	var prompt string
	err := s.db.QueryRowContext(ctx, `SELECT state FROM inbox_prompts WHERE account_id = ?`, accountID).Scan(&prompt)
	switch {
	case err == nil:
		c.Prompt = prompt
	case !errors.Is(err, sql.ErrNoRows):
		return Consent{}, fmt.Errorf("inbox: prompt: %w", err)
	}
	member, err := s.activeMember(ctx, accountID)
	if errors.Is(err, ErrNoMember) {
		return c, nil
	}
	if err != nil {
		return Consent{}, err
	}
	c.Member = true
	var since string
	err = s.db.QueryRowContext(ctx, `SELECT since, recorded_by FROM inbox_consents WHERE member_id = ?`, member).Scan(&since, &c.By)
	switch {
	case err == nil:
		c.Given, c.Since = true, parseTime(since)
	case !errors.Is(err, sql.ErrNoRows):
		return Consent{}, fmt.Errorf("inbox: consent: %w", err)
	}
	return c, nil
}

// SetConsent gives or withdraws the consent of the member of accountID
// in the portal. ErrNoMember if the account has no active member.
func (s *Service) SetConsent(ctx context.Context, accountID string, give bool) (Consent, error) {
	member, err := s.activeMember(ctx, accountID)
	if err != nil {
		return Consent{}, err
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		_, err := s.setConsentTx(ctx, tx, member, give, RecordedSelf)
		return err
	})
	if err != nil {
		return Consent{}, fmt.Errorf("inbox: consent: %w", err)
	}
	return s.ConsentState(ctx, accountID)
}

// setConsentTx stores or deletes the consent of member with its event.
// It reports whether anything changed: giving it twice keeps the first.
func (s *Service) setConsentTx(ctx context.Context, tx *sql.Tx, member string, give bool, by string) (bool, error) {
	ts := formatTime(s.now())
	var res sql.Result
	var err error
	ev := EventConsentWithdrawn
	if give {
		ev = EventConsentGiven
		res, err = tx.ExecContext(ctx, `INSERT INTO inbox_consents (member_id, since, recorded_by) VALUES (?, ?, ?)
			ON CONFLICT (member_id) DO NOTHING`, member, ts, by)
	} else {
		res, err = tx.ExecContext(ctx, `DELETE FROM inbox_consents WHERE member_id = ?`, member)
	}
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	return true, s.appendEvent(ctx, tx, newEvent{at: ts, event: ev, memberID: member, details: map[string]string{"by": by},
		retain: retainUntil(s.now(), consentRetainYears)})
}

// SetPrompt stores what the account chose in the wizard: PromptLater
// reminds on the desk, PromptDismissed gives no more hints, PromptOpen
// starts it again.
func (s *Service) SetPrompt(ctx context.Context, accountID, state string) (Consent, error) {
	var err error
	switch state {
	case PromptOpen:
		_, err = s.db.ExecContext(ctx, `DELETE FROM inbox_prompts WHERE account_id = ?`, accountID)
	case PromptLater, PromptDismissed:
		_, err = s.db.ExecContext(ctx, `INSERT INTO inbox_prompts (account_id, state, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (account_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
			accountID, state, formatTime(s.now()))
	default:
		return Consent{}, &ValidationError{Fields: map[string]string{"prompt": "invalid"}}
	}
	if err != nil {
		return Consent{}, fmt.Errorf("inbox: prompt: %w", err)
	}
	return s.ConsentState(ctx, accountID)
}

// MemberErasedTx deletes the consent of a member the purge erases, in its
// transaction (members.SetBeforeErase). The deliveries and events stay
// until their retain_until.
func (s *Service) MemberErasedTx(ctx context.Context, tx *sql.Tx, memberID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM inbox_consents WHERE member_id = ?`, memberID); err != nil {
		return fmt.Errorf("inbox: member erased: %w", err)
	}
	return nil
}
