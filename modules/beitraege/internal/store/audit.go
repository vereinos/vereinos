package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// AuditRetainYears is how long a row of the audit log is kept (Prüfpunkt
// R7 in docs/datenschutz/beitraege.md). The trigger against an early
// DELETE (auditTrigger), the daily purge (PurgeMandates) and /vos/records
// read it; changing it is this one line.
const AuditRetainYears = 2

// The actions of the audit log; later jobs add theirs here, the table
// takes any [A-Z_]{1,32}.
const (
	// AuditIBANShown: the full IBAN of a mandate was shown.
	AuditIBANShown = "IBAN_SHOWN"
	// AuditMandateChanged: a mandate was created, deleted, assigned,
	// changed, ended, revoked, expired or made invalid by a return
	// (detail).
	AuditMandateChanged = "MANDATE_CHANGED"
	// AuditCreditorChanged: the creditor data of the club were set
	// (CREATED) or changed (CHANGED).
	AuditCreditorChanged = "CREDITOR_CHANGED"
	// AuditStateChanged: a collection was created (detail CREATED) or
	// changed its state (detail OLD_NEW, as CREATED_SUBMITTED).
	AuditStateChanged = "STATE_CHANGED"
	// AuditFileDownloaded: the file of a collection was downloaded.
	AuditFileDownloaded = "FILE_DOWNLOADED"
	// AuditCreditorConfirmed: a collection was created after the
	// creditor data changed, with their change confirmed.
	AuditCreditorConfirmed = "CREDITOR_CONFIRMED"
	// AuditRestoreAck: the collections since a restore were confirmed as
	// checked against the bank statement.
	AuditRestoreAck = "RESTORE_ACK"
	// AuditReturnBooked: an item of a collection was returned (detail:
	// the reason code as a word, returnReasons).
	AuditReturnBooked = "RETURN_BOOKED"
)

// The details of AuditMandateChanged.
const (
	detailCreated = "CREATED"
	detailDeleted = "DELETED"
	detailPayers  = "PAYERS"
	detailEnded   = "ENDED"
	detailRevoked = "REVOKED"
	detailExpired = "EXPIRED"
	detailName    = "NAME"
	detailIBAN    = "IBAN"
	// detailCreditor: the creditor ID changed while the mandate was
	// active (amend_old_creditor_id).
	detailCreditor = "CREDITOR"
	detailChanged  = "CHANGED"
	// The details of AuditIBANShown: the printed mandate form and the
	// report for the account holder; none is POST …/iban.
	detailForm         = "FORM"
	detailHolderReport = "HOLDER_REPORT"
)

var auditActions = map[string]bool{AuditIBANShown: true, AuditMandateChanged: true, AuditCreditorChanged: true,
	AuditStateChanged: true, AuditFileDownloaded: true, AuditCreditorConfirmed: true, AuditRestoreAck: true,
	AuditReturnBooked: true}

// auditModifier is the SQLite date modifier of AuditRetainYears.
func auditModifier() string { return fmt.Sprintf("-%d years", AuditRetainYears) }

// auditTrigger stops a DELETE of a row of the audit log younger than
// AuditRetainYears by the clock of the database.
func auditTrigger() string {
	return `CREATE TRIGGER audit_retained BEFORE DELETE ON audit
WHEN date(OLD.at) >= date('now', '` + auditModifier() + `')
BEGIN
	SELECT RAISE(ABORT, 'audit is retained');
END`
}

// ensureAuditTrigger writes auditTrigger unless it is there as it is: a
// migration cannot read AuditRetainYears.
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

// audit writes a row of the audit log in tx; sub nil is the core (an
// erasure). If it fails, the caller's transaction must fail with it.
func (s *Store) audit(ctx context.Context, tx *sql.Tx, sub *string, action, objectID, detail string) error {
	if !auditActions[action] {
		return fmt.Errorf("store: unknown audit action %q", action)
	}
	var d, obj *string
	if detail != "" {
		d = &detail
	}
	if objectID != "" {
		obj = &objectID
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit (id, at, sub, action, object_id, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		s.newID(), formatTime(s.now()), sub, action, obj, d)
	if err != nil {
		return fmt.Errorf("store: audit: %w", err)
	}
	return nil
}

// AuditEntry is a row of the audit log.
type AuditEntry struct {
	At       string  `json:"at"`
	Action   string  `json:"action"`
	ObjectID *string `json:"object_id"`
	Detail   *string `json:"detail"`
}

// PurgedMandates counts what PurgeMandates deleted.
type PurgedMandates struct {
	Mandates, Audit int
}

// PurgeMandates deletes the mandates past retain_until and the rows of
// the audit log older than AuditRetainYears, by the earlier of the clock
// of the store and that of the database (as PurgeCharges). payers that
// still name a deleted mandate lose the reference (ON DELETE SET NULL).
func (s *Store) PurgeMandates(ctx context.Context) (PurgedMandates, error) {
	var out PurgedMandates
	today := s.now().UTC().Format(dateLayout)
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		n, err := count(tx.ExecContext(ctx, `DELETE FROM mandates WHERE retain_until IS NOT NULL AND retain_until < min(?, date('now'))`, today))
		if err != nil {
			return fmt.Errorf("store: purge mandates: %w", err)
		}
		out.Mandates = n
		if n, err = count(tx.ExecContext(ctx, `DELETE FROM audit WHERE date(at) < date(min(?, date('now')), ?)`, today, auditModifier())); err != nil {
			return fmt.Errorf("store: purge audit: %w", err)
		}
		out.Audit = n
		return nil
	})
	if err != nil {
		return PurgedMandates{}, err
	}
	return out, nil
}
