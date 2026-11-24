package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// AuditReport is what the auditors of the books check: the mandates and
// creditor data created or changed since Since (nil: everything the
// audit log keeps). No IBAN, no names.
type AuditReport struct {
	Since   *string            `json:"since"`
	Entries []AuditReportEntry `json:"entries"`
	// Created counts the entries with detail CREATED, Changed the others.
	Created int `json:"created"`
	Changed int `json:"changed"`
}

// AuditReportEntry is a row MANDATE_CHANGED or CREDITOR_CHANGED of the
// audit log. MandateID and MandateReference are set for a mandate only;
// the reference is nil when the mandate is gone.
type AuditReportEntry struct {
	At               string  `json:"at"`
	Sub              *string `json:"sub"`
	Action           string  `json:"action"`
	MandateID        *string `json:"mandate_id"`
	MandateReference *string `json:"mandate_reference"`
	Detail           *string `json:"detail"`
}

// AuditReportSince returns the report from since on, an RFC 3339 time;
// without it after the creation of the latest collection neither
// discarded nor rejected (a change in the same millisecond went into
// that collection), without one from the start of the audit log.
func (s *Store) AuditReportSince(ctx context.Context, since string) (AuditReport, error) {
	out := AuditReport{Entries: []AuditReportEntry{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		inclusive := true
		if since != "" {
			t, err := time.Parse(time.RFC3339Nano, since)
			if err != nil {
				return invalid("since")
			}
			at := formatTime(t)
			out.Since = &at
		} else {
			var latest sql.NullString
			if err := tx.QueryRowContext(ctx, `SELECT max(created_at) FROM collections WHERE state NOT IN ('DISCARDED', 'REJECTED')`).
				Scan(&latest); err != nil {
				return fmt.Errorf("store: last collection: %w", err)
			}
			if latest.Valid {
				out.Since, inclusive = &latest.String, false
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT a.at, a.sub, a.action, a.object_id, m.reference, a.detail
			FROM audit a LEFT JOIN mandates m ON m.id = a.object_id AND a.action = ?
			WHERE a.action IN (?, ?) AND (? IS NULL OR a.at > ? OR ? AND a.at = ?)
			ORDER BY a.at, a.rowid`, AuditMandateChanged, AuditMandateChanged, AuditCreditorChanged, out.Since, out.Since, inclusive, out.Since)
		if err != nil {
			return fmt.Errorf("store: audit report: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var e AuditReportEntry
			if err := rows.Scan(&e.At, &e.Sub, &e.Action, &e.MandateID, &e.MandateReference, &e.Detail); err != nil {
				return fmt.Errorf("store: audit report: %w", err)
			}
			if e.Action != AuditMandateChanged {
				e.MandateID = nil
			}
			if e.Detail != nil && *e.Detail == detailCreated {
				out.Created++
			} else {
				out.Changed++
			}
			out.Entries = append(out.Entries, e)
		}
		return rows.Err()
	})
	if err != nil {
		return AuditReport{}, err
	}
	return out, nil
}
