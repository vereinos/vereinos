package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
)

// The actions of the audit log; later jobs add theirs here, the table
// takes any [A-Z_]{1,32}.
const (
	// AuditExemptionChanged: a notice was entered (CREATED) or deleted
	// (DELETED).
	AuditExemptionChanged = "EXEMPTION_CHANGED"
	// AuditSettingsChanged: the club data were saved for the first time
	// (CREATED) or again (CHANGED).
	AuditSettingsChanged = "SETTINGS_CHANGED"
	// AuditDonorChanged: a donor was entered (CREATED), changed (CHANGED),
	// deleted (DELETED) or blocked after an erasure (BLOCKED).
	AuditDonorChanged = "DONOR_CHANGED"
	// AuditDonationChanged: a donation was entered (CREATED) or cancelled
	// (CANCELLED); the object is the donation entered or cancelled.
	AuditDonationChanged = "DONATION_CHANGED"
	// AuditAddressShown: the full address of an external donor was shown;
	// no detail.
	AuditAddressShown = "ADDRESS_SHOWN"
	// AuditDonationsImported: a CSV file was imported; the object is the
	// import, no detail. Each donation and donor has its own row besides.
	AuditDonationsImported = "DONATIONS_IMPORTED"
	// AuditReceiptIssued: a receipt was issued; the object is the
	// receipt, the detail its kind (SINGLE_MONEY, COLLECTIVE, …).
	AuditReceiptIssued = "RECEIPT_ISSUED"
	// AuditRestoreAck: the numbers after a restore were confirmed; the
	// object is settings, the old and new numbers are in number_floors.
	AuditRestoreAck = "RESTORE_ACK"
	// AuditAddressReadCore: one request read addresses of members from
	// the core (K-A); the object is core, the detail how many members it
	// asked for. Which members, and their addresses, are not kept.
	AuditAddressReadCore = "ADDRESS_READ_CORE"
	// AuditReceiptPrinted and AuditReceiptReprinted: the page of a receipt
	// went out as original or as second copy; the object is the receipt.
	AuditReceiptPrinted   = "RECEIPT_PRINTED"
	AuditReceiptReprinted = "RECEIPT_REPRINTED"
	// AuditReceiptRevoked: a receipt was revoked; the reason is not in the
	// log.
	AuditReceiptRevoked = "RECEIPT_REVOKED"
	// AuditProofIssued and AuditProofReprinted: a simplified proof was
	// issued or printed again; the object is the proof.
	AuditProofIssued    = "SIMPLE_PROOF_ISSUED"
	AuditProofReprinted = "SIMPLE_PROOF_REPRINTED"
	// AuditReceiptSelfViewed: a member opened the copy of their own
	// receipt ("Meine Spenden"); the object is the receipt, no detail. It
	// is no print: receipt_prints stays as it is.
	AuditReceiptSelfViewed = "RECEIPT_SELF_VIEWED"
	// AuditReceiptMailQueued: the core took the mail "receipt ready" for
	// a member (S5-ii); the object is the receipt, no account, no detail.
	AuditReceiptMailQueued = "RECEIPT_MAIL_QUEUED"
)

// The details of the audit log.
const (
	detailCreated   = "CREATED"
	detailChanged   = "CHANGED"
	detailDeleted   = "DELETED"
	detailBlocked   = "BLOCKED"
	detailCancelled = "CANCELLED"
	// detailBackupConfirmed goes with AuditSettingsChanged.
	detailBackupConfirmed = "BACKUP_CONFIRMED"
)

// settingsObject is the object_id of AuditSettingsChanged.
const settingsObject = "settings"

var auditActions = map[string]bool{AuditExemptionChanged: true, AuditSettingsChanged: true,
	AuditDonorChanged: true, AuditDonationChanged: true, AuditAddressShown: true, AuditDonationsImported: true,
	AuditReceiptIssued: true, AuditRestoreAck: true, AuditAddressReadCore: true, AuditReceiptPrinted: true, AuditReceiptReprinted: true,
	AuditReceiptRevoked: true, AuditProofIssued: true, AuditProofReprinted: true,
	AuditReceiptSelfViewed: true, AuditReceiptMailQueued: true}

// auditTrigger stops a DELETE of a row of the audit log younger than
// retention.AuditYears by the clock of the database. SQLite's
// '-2 years' from a 29 February is 1 March, as retention.AuditPurgeBefore.
func auditTrigger() string {
	return fmt.Sprintf(`CREATE TRIGGER audit_retained BEFORE DELETE ON audit
WHEN date(OLD.at) >= date('now', '-%d years')
BEGIN
	SELECT RAISE(ABORT, 'audit is retained');
END`, retention.AuditYears)
}

// ensureAuditTrigger writes auditTrigger unless it is there as it is: a
// migration cannot read retention.AuditYears.
func ensureAuditTrigger(ctx context.Context, db *sql.DB) error {
	want := auditTrigger()
	var have string
	err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'audit_retained'`).Scan(&have)
	if err == nil && have == want {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: audit trigger: %w", err)
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS audit_retained`); err != nil {
			return fmt.Errorf("store: audit trigger: %w", err)
		}
		if _, err := tx.ExecContext(ctx, want); err != nil {
			return fmt.Errorf("store: audit trigger: %w", err)
		}
		return nil
	})
}

// audit writes a row of the audit log in tx; detail "" is none. If it fails, the caller's
// transaction must fail with it.
func (s *Store) audit(ctx context.Context, tx *sql.Tx, sub, action, objectID, detail string) error {
	if !auditActions[action] {
		return fmt.Errorf("store: unknown audit action %q", action)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit (id, at, sub, action, object_id, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		s.newID(), formatTime(s.now()), nullable(sub), action, objectID, nullable(detail))
	if err != nil {
		return fmt.Errorf("store: audit: %w", err)
	}
	return nil
}

// AuditEntry is a row of the audit log.
type AuditEntry struct {
	At       string  `json:"at"`
	Action   string  `json:"action"`
	ObjectID string  `json:"object_id"`
	Detail   *string `json:"detail"`
}

// PurgeAudit deletes the rows of the audit log past
// retention.AuditRetainUntil, by the earlier of the clock of the store
// and that of the database (the trigger counts by the latter).
func (s *Store) PurgeAudit(ctx context.Context) (int, error) {
	before := retention.AuditPurgeBefore(s.Today()).Format(time.DateOnly)
	res, err := s.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM audit WHERE date(at) < min(?, date('now', '-%d years'))`, retention.AuditYears), before)
	if err != nil {
		return 0, fmt.Errorf("store: purge audit: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: purge audit: %w", err)
	}
	return int(n), nil
}
