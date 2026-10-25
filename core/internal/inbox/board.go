package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// BoardSource is the source of documents the board delivers in the web UI.
// It is no module ID (those have no dot), so no module can use it, and its
// keys live in a namespace of their own.
const BoardSource = "core.board"

// ActionBoardDelivered is the audit action of a document the board
// delivered; its details are the counts digital and print only.
const ActionBoardDelivered = "inbox.board_delivered"

// MaxDocuments bounds the list of documents for the board.
const MaxDocuments = 200

// Preview counts whom a delivery to the members of in would reach, and
// how: digitally, or by post for want of an account or of a consent.
type Preview struct {
	Digital   int
	NoAccount int
	NoConsent int
}

// Preview counts the recipients of in as Deliver would find them now:
// the same query and the same choice of the way.
func (s *Service) Preview(ctx context.Context, in Input) (Preview, error) {
	recipients, err := s.recipients(ctx, s.db, in)
	if err != nil {
		return Preview{}, fmt.Errorf("inbox: preview: %w", err)
	}
	var p Preview
	for _, r := range recipients {
		switch _, reason := r.way(); reason {
		case ReasonNoAccount:
			p.NoAccount++
		case ReasonNoConsent:
			p.NoConsent++
		default:
			p.Digital++
		}
	}
	return p, nil
}

// Summary is a document with the counts of its deliveries.
type Summary struct {
	ID        string
	Source    string
	Kind      string
	Title     map[string]string
	CreatedAt time.Time
	// Recipients is the number of deliveries, Digital and Print by way.
	Recipients int
	Digital    int
	Print      int
	// Opened counts the deliveries the member opened.
	Opened int
	// PostalOpen counts the open entries of the print list.
	PostalOpen int
}

// Documents returns the newest MaxDocuments documents with their counts.
// It first puts the deliveries due by now on the print list, so that
// PostalOpen matches PrintList.
func (s *Service) Documents(ctx context.Context) ([]Summary, error) {
	if _, err := s.ListUnopened(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT doc.id, doc.source, doc.kind, doc.title, doc.created_at,
		coalesce(c.recipients, 0), coalesce(c.digital, 0), coalesce(c.print, 0), coalesce(c.opened, 0), coalesce(c.postal_open, 0)
		FROM inbox_documents doc LEFT JOIN (
			SELECT document_id, count(*) AS recipients,
				sum(way = 'digital') AS digital,
				sum(way = 'print') AS print,
				sum(opened_at IS NOT NULL) AS opened,
				sum(postal_at IS NULL AND print_listed_at IS NOT NULL AND (way = 'print' OR opened_at IS NULL)) AS postal_open
			FROM inbox_deliveries GROUP BY document_id
		) c ON c.document_id = doc.id
		ORDER BY doc.created_at DESC, doc.id DESC LIMIT ?`, MaxDocuments)
	if err != nil {
		return nil, fmt.Errorf("inbox: documents: %w", err)
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var d Summary
		var title, created string
		if err := rows.Scan(&d.ID, &d.Source, &d.Kind, &title, &created, &d.Recipients, &d.Digital, &d.Print, &d.Opened,
			&d.PostalOpen); err != nil {
			return nil, fmt.Errorf("inbox: documents: %w", err)
		}
		if err := json.Unmarshal([]byte(title), &d.Title); err != nil {
			return nil, fmt.Errorf("inbox: documents: %w", err)
		}
		d.CreatedAt = parseTime(created)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inbox: documents: %w", err)
	}
	return out, nil
}

// Counts returns how many deliveries of a document went digitally and
// how many by post.
func (s *Service) Counts(ctx context.Context, documentID string) (digital, print int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(sum(way = 'digital'), 0), coalesce(sum(way = 'print'), 0)
		FROM inbox_deliveries WHERE document_id = ?`, documentID).Scan(&digital, &print)
	if err != nil {
		return 0, 0, fmt.Errorf("inbox: counts: %w", err)
	}
	return digital, print, nil
}

// MemberConsentState returns the consent of a member as the board sees it;
// ErrNotFound for an unknown member.
func (s *Service) MemberConsentState(ctx context.Context, memberID string) (MemberConsent, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM members WHERE id = ?`, memberID).Scan(&n); err != nil {
		return MemberConsent{}, fmt.Errorf("inbox: member: %w", err)
	}
	if n == 0 {
		return MemberConsent{}, ErrNotFound
	}
	return s.memberConsent(ctx, memberID)
}

func (s *Service) memberConsent(ctx context.Context, memberID string) (MemberConsent, error) {
	var c MemberConsent
	var since string
	err := s.db.QueryRowContext(ctx, `SELECT since, recorded_by FROM inbox_consents WHERE member_id = ?`, memberID).Scan(&since, &c.By)
	switch {
	case err == nil:
		c.Given, c.Since = true, parseTime(since)
	case !errors.Is(err, sql.ErrNoRows):
		return MemberConsent{}, fmt.Errorf("inbox: consent: %w", err)
	}
	return c, nil
}
