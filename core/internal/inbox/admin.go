package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// ListUnopened puts every digital delivery that stayed unopened for the
// print_after_days of its document on the print list (print_listed). It
// returns how many it put there.
func (s *Service) ListUnopened(ctx context.Context) (int, error) {
	// Read first, so the rounds of RunOutbox take the write lock only when
	// something is due.
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.document_id, d.member_id, doc.sha256, doc.retain_until
		FROM inbox_deliveries d JOIN inbox_documents doc ON doc.id = d.document_id
		WHERE d.way = 'digital' AND d.opened_at IS NULL AND d.print_listed_at IS NULL
		AND strftime('%Y-%m-%dT%H:%M:%SZ', d.delivered_at, '+' || doc.print_after_days || ' days') <= ?`, formatTime(s.now()))
	if err != nil {
		return 0, fmt.Errorf("inbox: list unopened: %w", err)
	}
	var list []newEvent
	for rows.Next() {
		e := newEvent{event: EventPrintListed, details: map[string]string{"reason": ReasonUnopened}}
		if err := rows.Scan(&e.deliveryID, &e.documentID, &e.memberID, &e.docSHA, &e.retain); err != nil {
			rows.Close()
			return 0, fmt.Errorf("inbox: list unopened: %w", err)
		}
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return 0, err
	}
	n := 0
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		ts := formatTime(s.now())
		for _, e := range list {
			// Opened or listed in between: nothing to do.
			res, err := tx.ExecContext(ctx, `UPDATE inbox_deliveries SET print_listed_at = ?
				WHERE id = ? AND print_listed_at IS NULL AND opened_at IS NULL`, ts, e.deliveryID)
			if err != nil {
				return err
			}
			if k, err := res.RowsAffected(); err != nil || k == 0 {
				if err != nil {
					return err
				}
				continue
			}
			e.at = ts
			if err := s.appendEvent(ctx, tx, e); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("inbox: list unopened: %w", err)
	}
	if n > 0 {
		s.log.InfoContext(ctx, "inbox: unopened deliveries on the print list", "count", n)
	}
	return n, nil
}

// PrintItem is an open entry of the print list.
type PrintItem struct {
	Document
	// GivenName and FamilyName are empty if the member was erased.
	GivenName  string
	FamilyName string
	// Why is ReasonNoAccount, ReasonNoConsent or ReasonUnopened.
	Why string
}

// PrintList returns the open entries of the print list, oldest first:
// print deliveries and unopened digital ones not sent by post yet. It
// first puts the deliveries due by now on it.
func (s *Service) PrintList(ctx context.Context) ([]PrintItem, error) {
	if _, err := s.ListUnopened(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+documentColumns+`, coalesce(m.given_name, ''), coalesce(m.family_name, '')`+documentFrom+`
		LEFT JOIN members m ON m.id = d.member_id
		WHERE d.postal_at IS NULL AND d.print_listed_at IS NOT NULL AND (d.way = 'print' OR d.opened_at IS NULL)
		ORDER BY d.print_listed_at, doc.created_at, m.family_name, m.given_name, d.id`)
	if err != nil {
		return nil, fmt.Errorf("inbox: print list: %w", err)
	}
	defer rows.Close()
	out := []PrintItem{}
	for rows.Next() {
		var it PrintItem
		var err error
		if it.Document, err = scanDocument(rows, &it.GivenName, &it.FamilyName); err != nil {
			return nil, fmt.Errorf("inbox: print list: %w", err)
		}
		it.Why = it.Reason
		if it.Way == WayDigital {
			it.Why = ReasonUnopened
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inbox: print list: %w", err)
	}
	return out, nil
}

// Postal records that the board sent a delivery of the print list by
// post (postal_sent), with an audit entry. A second call changes nothing.
// ErrNotFound for an unknown delivery, ErrNotListed for one that is not
// on the print list.
func (s *Service) Postal(ctx context.Context, by audit.Actor, deliveryID string) (Document, error) {
	d, err := s.delivery(ctx, `WHERE d.id = ?`, deliveryID)
	if err != nil {
		return Document{}, err
	}
	if d.ListedAt == nil {
		return Document{}, ErrNotListed
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		ts := formatTime(s.now())
		res, err := tx.ExecContext(ctx, `UPDATE inbox_deliveries SET postal_at = ? WHERE id = ? AND postal_at IS NULL`, ts, d.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		if err := s.appendEvent(ctx, tx, newEvent{at: ts, event: EventPostalSent, documentID: d.DocumentID, deliveryID: d.ID,
			memberID: d.MemberID, retain: d.retain, docSHA: d.sha}); err != nil {
			return err
		}
		_, err = s.audit.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionPostalSent,
			Target: audit.Target{Type: TargetDelivery, ID: d.ID}, Details: map[string]string{"document": d.DocumentID}})
		return err
	})
	if err != nil {
		return Document{}, fmt.Errorf("inbox: postal: %w", err)
	}
	return s.delivery(ctx, `WHERE d.id = ?`, deliveryID)
}

// Info is a document as stored.
type Info struct {
	ID          string
	SHA256      string
	Size        int64
	Source      string
	Kind        string
	Title       map[string]string
	Filename    string
	PrintAfter  int
	CreatedAt   time.Time
	RetainUntil string
}

// Recipient is a delivery of a document with the name of the member
// (empty once the member was erased).
type Recipient struct {
	Document
	GivenName  string
	FamilyName string
}

func (s *Service) info(ctx context.Context, documentID string) (Info, error) {
	var in Info
	var title, created string
	err := s.db.QueryRowContext(ctx, `SELECT id, sha256, size, source, kind, title, filename, print_after_days, created_at, retain_until
		FROM inbox_documents WHERE id = ?`, documentID).Scan(&in.ID, &in.SHA256, &in.Size, &in.Source, &in.Kind, &title, &in.Filename,
		&in.PrintAfter, &created, &in.RetainUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return Info{}, ErrNotFound
	}
	if err != nil {
		return Info{}, fmt.Errorf("inbox: document: %w", err)
	}
	if err := json.Unmarshal([]byte(title), &in.Title); err != nil {
		return Info{}, fmt.Errorf("inbox: document: %w", err)
	}
	in.CreatedAt = parseTime(created)
	return in, nil
}

// DocumentProtocol returns a document with all its deliveries, for the
// board (proof, requests for access): who got it which way and when.
func (s *Service) DocumentProtocol(ctx context.Context, documentID string) (Info, []Recipient, error) {
	in, err := s.info(ctx, documentID)
	if err != nil {
		return Info{}, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+documentColumns+`, coalesce(m.given_name, ''), coalesce(m.family_name, '')`+documentFrom+`
		LEFT JOIN members m ON m.id = d.member_id WHERE d.document_id = ? ORDER BY m.family_name, m.given_name, d.id`, documentID)
	if err != nil {
		return Info{}, nil, fmt.Errorf("inbox: protocol: %w", err)
	}
	defer rows.Close()
	out := []Recipient{}
	for rows.Next() {
		var r Recipient
		var err error
		if r.Document, err = scanDocument(rows, &r.GivenName, &r.FamilyName); err != nil {
			return Info{}, nil, fmt.Errorf("inbox: protocol: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return Info{}, nil, fmt.Errorf("inbox: protocol: %w", err)
	}
	return in, out, nil
}

// OpenForBoard opens the PDF of a document for the board after checking
// its hash, and records inbox.document_read in the audit log first. It
// never counts as opened.
func (s *Service) OpenForBoard(ctx context.Context, by audit.Actor, documentID string) (*os.File, Info, error) {
	in, err := s.info(ctx, documentID)
	if err != nil {
		return nil, Info{}, err
	}
	f, err := s.openVerified(ctx, in.ID, in.SHA256, in.Size)
	if err != nil {
		return nil, Info{}, err
	}
	if _, err := s.audit.Append(ctx, audit.Entry{Actor: by, Action: ActionDocumentRead,
		Target: audit.Target{Type: TargetDocument, ID: in.ID}}); err != nil {
		_ = f.Close()
		return nil, Info{}, fmt.Errorf("inbox: audit: %w", err)
	}
	return f, in, nil
}

// MemberConsent is the consent of a member as the board sees it.
type MemberConsent struct {
	Given bool
	Since time.Time
	By    string
}

// SetMemberConsent records the consent of a member from a paper form, or
// its withdrawal, with an audit entry. Giving it needs an active member;
// ErrNotFound for an unknown member or giving to one who left.
func (s *Service) SetMemberConsent(ctx context.Context, by audit.Actor, memberID string, give bool) (MemberConsent, error) {
	var leftOn sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT left_on FROM members WHERE id = ?`, memberID).Scan(&leftOn)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && give && leftOn.Valid && leftOn.String <= s.today()) {
		return MemberConsent{}, ErrNotFound
	}
	if err != nil {
		return MemberConsent{}, fmt.Errorf("inbox: member: %w", err)
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		changed, err := s.setConsentTx(ctx, tx, memberID, give, RecordedAdmin)
		if err != nil || !changed {
			return err
		}
		state := "withdrawn"
		if give {
			state = "given"
		}
		_, err = s.audit.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionConsentSet,
			Target: audit.Target{Type: "member", ID: memberID}, Details: map[string]string{"consent": state}})
		return err
	})
	if err != nil {
		return MemberConsent{}, fmt.Errorf("inbox: consent: %w", err)
	}
	var c MemberConsent
	var since string
	err = s.db.QueryRowContext(ctx, `SELECT since, recorded_by FROM inbox_consents WHERE member_id = ?`, memberID).Scan(&since, &c.By)
	switch {
	case err == nil:
		c.Given, c.Since = true, parseTime(since)
	case !errors.Is(err, sql.ErrNoRows):
		return MemberConsent{}, fmt.Errorf("inbox: consent: %w", err)
	}
	return c, nil
}
