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

// exportDetails are the keys of an event's details the access report
// keeps; anything else could name others or be free text.
var exportDetails = []string{"way", "reason", "by"}

// Export is what the inbox stores about a person, for the access report
// (Art. 15 GDPR, docs/datenschutz/auskunft.md).
type Export struct {
	Deliveries []ExportDelivery `json:"deliveries"`
	// Consent is nil without a consent to digital delivery.
	Consent       *ExportConsent `json:"consent"`
	ConsentEvents []ExportStep   `json:"consent_events"`
	// Prompt is what the account chose in the consent wizard, nil without
	// an account or a choice.
	Prompt *ExportPrompt `json:"prompt"`
}

// ExportDelivery is one delivery with its document and its steps.
type ExportDelivery struct {
	ID            string            `json:"id"`
	DocumentID    string            `json:"document_id"`
	Source        string            `json:"source"`
	Kind          string            `json:"kind"`
	Title         map[string]string `json:"title"`
	Filename      string            `json:"filename"`
	Size          int64             `json:"size"`
	Way           string            `json:"way"`
	Reason        string            `json:"reason,omitempty"`
	DeliveredAt   time.Time         `json:"delivered_at"`
	HintAt        *time.Time        `json:"hint_at"`
	OpenedAt      *time.Time        `json:"opened_at"`
	PrintListedAt *time.Time        `json:"print_listed_at"`
	PostalAt      *time.Time        `json:"postal_at"`
	RetainUntil   string            `json:"retain_until"`
	Steps         []ExportStep      `json:"steps"`
}

// ExportStep is one event of the chain without its proof values.
type ExportStep struct {
	At      time.Time         `json:"at"`
	Event   string            `json:"event"`
	Details map[string]string `json:"details,omitempty"`
}

// ExportConsent is the consent to digital delivery.
type ExportConsent struct {
	Since      time.Time `json:"since"`
	RecordedBy string    `json:"recorded_by"`
}

// ExportPrompt is the choice in the consent wizard.
type ExportPrompt struct {
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Counts are the numbers the access report shows.
func (e Export) Counts() map[string]int {
	return map[string]int{"deliveries": len(e.Deliveries), "consent_events": len(e.ConsentEvents)}
}

// ExportOf reads everything the inbox stores about the member and, with
// accountID, the account: every delivery to memberID (no MaxList limit)
// with its steps, the consent with its events and the choice in the
// wizard. It only reads: no opened_at, no event, no audit entry.
func (s *Service) ExportOf(ctx context.Context, memberID, accountID string) (Export, error) {
	out := Export{Deliveries: []ExportDelivery{}, ConsentEvents: []ExportStep{}}
	if memberID != "" {
		docs, err := s.documents(ctx, `WHERE d.member_id = ? ORDER BY d.delivered_at, d.id`, memberID)
		if err != nil {
			return Export{}, fmt.Errorf("inbox: export: %w", err)
		}
		steps, err := s.exportSteps(ctx, `SELECT delivery_id, at, event, details FROM inbox_events
			WHERE delivery_id IN (SELECT id FROM inbox_deliveries WHERE member_id = ?) ORDER BY seq`, memberID)
		if err != nil {
			return Export{}, err
		}
		for _, d := range docs {
			ed := ExportDelivery{ID: d.ID, DocumentID: d.DocumentID, Source: d.Source, Kind: d.Kind, Title: d.Title, Filename: d.Filename,
				Size: d.Size, Way: d.Way, Reason: d.Reason, DeliveredAt: d.DeliveredAt, HintAt: d.HintAt, OpenedAt: d.OpenedAt,
				PrintListedAt: d.ListedAt, PostalAt: d.PostalAt, RetainUntil: d.retain, Steps: steps[d.ID]}
			if ed.Steps == nil {
				ed.Steps = []ExportStep{}
			}
			out.Deliveries = append(out.Deliveries, ed)
		}
		consent, err := s.exportSteps(ctx, `SELECT delivery_id, at, event, details FROM inbox_events
			WHERE member_id = ? AND delivery_id = '' AND event IN (?, ?) ORDER BY seq`, memberID, EventConsentGiven, EventConsentWithdrawn)
		if err != nil {
			return Export{}, err
		}
		if c := consent[""]; c != nil {
			out.ConsentEvents = c
		}
		var since, by string
		err = s.db.QueryRowContext(ctx, `SELECT since, recorded_by FROM inbox_consents WHERE member_id = ?`, memberID).Scan(&since, &by)
		switch {
		case err == nil:
			out.Consent = &ExportConsent{Since: parseTime(since), RecordedBy: by}
		case !errors.Is(err, sql.ErrNoRows):
			return Export{}, fmt.Errorf("inbox: export consent: %w", err)
		}
	}
	if accountID != "" {
		var state, updated string
		err := s.db.QueryRowContext(ctx, `SELECT state, updated_at FROM inbox_prompts WHERE account_id = ?`, accountID).Scan(&state, &updated)
		switch {
		case err == nil:
			out.Prompt = &ExportPrompt{State: state, UpdatedAt: parseTime(updated)}
		case !errors.Is(err, sql.ErrNoRows):
			return Export{}, fmt.Errorf("inbox: export prompt: %w", err)
		}
	}
	return out, nil
}

// exportSteps runs query (delivery_id, at, event, details) and returns
// the steps by delivery, with only the details in exportDetails.
func (s *Service) exportSteps(ctx context.Context, query string, args ...any) (map[string][]ExportStep, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("inbox: export events: %w", err)
	}
	defer rows.Close()
	out := map[string][]ExportStep{}
	for rows.Next() {
		var delivery, at, raw string
		var st ExportStep
		if err := rows.Scan(&delivery, &at, &st.Event, &raw); err != nil {
			return nil, fmt.Errorf("inbox: export events: %w", err)
		}
		st.At = parseTime(at)
		var details map[string]any
		if err := json.Unmarshal([]byte(raw), &details); err != nil {
			return nil, fmt.Errorf("inbox: export events: %w", err)
		}
		for _, k := range exportDetails {
			if v, ok := details[k].(string); ok {
				if st.Details == nil {
					st.Details = map[string]string{}
				}
				st.Details[k] = v
			}
		}
		out[delivery] = append(out[delivery], st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inbox: export events: %w", err)
	}
	return out, nil
}

// OpenForExport opens the PDF of a delivery for the access report after
// the same check as every other download (SHA-256 and size; ErrFileCorrupt
// otherwise). It changes nothing: reading for the report is no opening by
// the member, so the proof of delivery stays as it is. The caller closes
// the file.
func (s *Service) OpenForExport(ctx context.Context, deliveryID string) (*os.File, error) {
	d, err := s.delivery(ctx, `WHERE d.id = ?`, deliveryID)
	if err != nil {
		return nil, err
	}
	return s.openVerified(ctx, d.DocumentID, d.sha, d.Size)
}
