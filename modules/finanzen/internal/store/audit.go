package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The actions of audit_log; later jobs add theirs here.
const (
	AuditSettingsChanged = "SETTINGS_CHANGED"
	AuditYearOpened      = "YEAR_OPENED"
	AuditAccountChanged  = "ACCOUNT_CHANGED"
	AuditOpeningSet      = "OPENING_SET"
	// AuditCategoryChanged, AuditCostCenterChanged: object_id is the id.
	AuditCategoryChanged   = "CATEGORY_CHANGED"
	AuditCostCenterChanged = "COST_CENTER_CHANGED"
	// AuditTemplateApplied: object_id is the template, detail CREATED.
	AuditTemplateApplied = "TEMPLATE_APPLIED"
	AuditEntryBooked     = "ENTRY_BOOKED"
	AuditEntryReversed   = "ENTRY_REVERSED"
	// AuditRestoreAck: object settings, detail CONFIRMED.
	AuditRestoreAck = "RESTORE_ACK"
	// AuditRecordsPurged: object the year, detail DELETED.
	AuditRecordsPurged = "RECORDS_PURGED"
	// AuditAnchorSent: object the month YYYY-MM, detail SENT.
	AuditAnchorSent = "ANCHOR_SENT"
	// AuditCountSaved: object the count, detail TAKINGS, DIFFERENCE or
	// NO_ENTRY (F3a).
	AuditCountSaved = "COUNT_SAVED"
	// AuditScopeChanged: object the account whose sub cash roles changed,
	// detail UPDATED (F3b); the roles are not in the log.
	AuditScopeChanged = "SCOPE_CHANGED"
	// AuditYearClosed: object the year, detail CLOSED (F4a). The opening
	// balances it carries write OPENING_SET with detail CARRIED.
	AuditYearClosed = "YEAR_CLOSED"
	// AuditDraftChanged: object the audit draft, detail CREATED or
	// DISCARDED (F4b).
	AuditDraftChanged = "AUDIT_DRAFT"
	// AuditSigned: object the audit draft, detail SIGNED for a signature,
	// COMPLETED when the last one wrote the audit note (F4b). No names.
	AuditSigned = "AUDIT_SIGNED"
	// AuditReopenRequest: object the request to reopen a year, detail
	// REQUESTED, WITHDRAWN, DECLINED or EXPIRED (F4a-ii). No reason.
	AuditReopenRequest = "REOPEN_REQUEST"
	// AuditYearReopened: object the year, detail OPEN, written by the
	// confirmation of a request (F4a-ii).
	AuditYearReopened = "YEAR_REOPENED"
	// AuditBudgetChanged: object the budget version, detail CREATED,
	// CREATED_FROM_PREVIOUS (F5-iv), LINES_SET, ADOPTED or DISCARDED
	// (F5-i). No amounts, no texts, not the id of the source.
	AuditBudgetChanged = "BUDGET_CHANGED"
	// AuditReserveChanged: object the reserve for CREATED and DELETED,
	// the new move for MOVE_RECORDED and MOVE_REVERSED (F6-i). No
	// amounts, names, purpose, reference or reason.
	AuditReserveChanged = "RESERVE_CHANGED"
	// AuditApproval: object the approval, detail REQUESTED, CONFIRMED,
	// DECLINED, WITHDRAWN or EXPIRED (F4d). No payload, no reason.
	AuditApproval = "APPROVAL"
	// AuditReconciliationRecorded: object the year, detail RECORDED
	// (F8-iv-b). No verdict, no numbers.
	AuditReconciliationRecorded = "AUDIT_RECONCILIATION"
)

// The details of audit_log: no texts, amounts or names.
const (
	DetailCreated     = "CREATED"
	DetailUpdated     = "UPDATED"
	DetailDeactivated = "DEACTIVATED"
	DetailReactivated = "REACTIVATED"
	// The source of a booked entry, and a reversal.
	DetailManual   = "MANUAL"
	DetailImport   = "IMPORT"
	DetailReversed = "REVERSED"
	DetailCount    = "COUNT"
	// DetailCarryCorrection: the entry of a carry correction of a closing
	// (F4a-iii); no amount, no reason.
	DetailCarryCorrection = "CARRY_CORRECTION"
	// What a count booked: takings (OPEN_TILL), a difference (LEDGER) or
	// nothing.
	DetailTakings    = "TAKINGS"
	DetailDifference = "DIFFERENCE"
	DetailNoEntry    = "NO_ENTRY"
	// Restore, purge run and monthly anchor.
	DetailConfirmed = "CONFIRMED"
	DetailDeleted   = "DELETED"
	DetailSent      = "SENT"
	// The closing of a year and the opening balances it carries.
	DetailClosed  = "CLOSED"
	DetailCarried = "CARRIED"
	// The audit (F4b).
	DetailDiscarded = "DISCARDED"
	DetailSigned    = "SIGNED"
	DetailCompleted = "COMPLETED"
	// Reopening a year (F4a-ii).
	DetailRequested = "REQUESTED"
	DetailWithdrawn = "WITHDRAWN"
	DetailDeclined  = "DECLINED"
	DetailExpired   = "EXPIRED"
	DetailOpen      = "OPEN"
	// The budget (F5-i).
	DetailLinesSet = "LINES_SET"
	DetailAdopted  = "ADOPTED"
	// DetailCreatedFromPrevious: version 1 as a copy of the current
	// version of the year before (F5-iv).
	DetailCreatedFromPrevious = "CREATED_FROM_PREVIOUS"
	// The moves of a reserve (F6-i).
	DetailMoveRecorded = "MOVE_RECORDED"
	DetailMoveReversed = "MOVE_REVERSED"
	// Switching four eyes on and off (F4d), with SETTINGS_CHANGED.
	DetailFourEyesOn  = "FOUR_EYES_ON"
	DetailFourEyesOff = "FOUR_EYES_OFF"
	// DetailNotifyRole: a confirmed SETTING_CHANGE set notify_role
	// (F4d-ix), with SETTINGS_CHANGED; the detail names no role, as no
	// detail carries a value.
	DetailNotifyRole = "NOTIFY_ROLE"
	// Recording the state of the reconciliation (F8-iv-b).
	DetailRecorded = "RECORDED"
)

// settingsObject is the object_id of AuditSettingsChanged.
const settingsObject = "settings"

var (
	auditActions = map[string]bool{AuditSettingsChanged: true, AuditYearOpened: true, AuditAccountChanged: true, AuditOpeningSet: true,
		AuditCategoryChanged: true, AuditCostCenterChanged: true, AuditTemplateApplied: true, AuditEntryBooked: true, AuditEntryReversed: true,
		AuditRestoreAck: true, AuditRecordsPurged: true, AuditAnchorSent: true, AuditCountSaved: true, AuditScopeChanged: true,
		AuditYearClosed: true, AuditDraftChanged: true, AuditSigned: true, AuditReopenRequest: true, AuditYearReopened: true,
		AuditBudgetChanged: true, AuditReserveChanged: true, AuditApproval: true,
		AuditInboxSource: true, AuditInboxFetched: true, AuditInboxConflict: true, AuditInboxDecided: true,
		AuditReconciliationRecorded: true, AuditImportDone: true}
	auditDetails = map[string]bool{DetailCreated: true, DetailUpdated: true, DetailDeactivated: true, DetailReactivated: true,
		DetailManual: true, DetailImport: true, DetailReversed: true, DetailCount: true, DetailCarryCorrection: true,
		DetailTakings: true, DetailDifference: true, DetailNoEntry: true,
		DetailConfirmed: true, DetailDeleted: true, DetailSent: true, DetailClosed: true, DetailCarried: true,
		DetailDiscarded: true, DetailSigned: true, DetailCompleted: true,
		DetailRequested: true, DetailWithdrawn: true, DetailDeclined: true, DetailExpired: true, DetailOpen: true,
		DetailLinesSet: true, DetailAdopted: true, DetailCreatedFromPrevious: true,
		DetailMoveRecorded: true, DetailMoveReversed: true, DetailFourEyesOn: true, DetailFourEyesOff: true, DetailNotifyRole: true,
		DetailConnected: true, DetailReset: true, DetailStored: true, DetailConflict: true,
		DetailBooked: true, DetailMatched: true, DetailIgnored: true, DetailConflictKept: true, DetailConflictIgnored: true, DetailLedger: true,
		DetailCutoff: true, DetailReopened: true, DetailUnlinked: true, DetailRecorded: true, DetailDisconnected: true}
)

// auditTrigger stops a DELETE of a row of audit_log younger than
// retention.AuditYears by the clock of the database. SQLite's
// '-10 years' from a 29 February is 1 March, as AddMonths of
// retention.AuditRetainUntil gives 28 February: the row of 2018-02-28 may
// go on 2028-02-29, not earlier.
func auditTrigger() string {
	return fmt.Sprintf(`CREATE TRIGGER audit_log_retained BEFORE DELETE ON audit_log
WHEN date(OLD.at) >= date('now', '-%d years')
BEGIN
	SELECT RAISE(ABORT, 'audit_log is retained');
END`, retention.AuditYears)
}

// ensureAuditTrigger writes auditTrigger unless it is there as it is: a
// migration cannot read retention.AuditYears.
func ensureAuditTrigger(ctx context.Context, db *sql.DB) error {
	want := auditTrigger()
	var have string
	err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'audit_log_retained'`).Scan(&have)
	if err == nil && have == want {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: audit trigger: %w", err)
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS audit_log_retained`); err != nil {
			return fmt.Errorf("store: audit trigger: %w", err)
		}
		if _, err := tx.ExecContext(ctx, want); err != nil {
			return fmt.Errorf("store: audit trigger: %w", err)
		}
		return nil
	})
}

// audit writes a row of audit_log in tx. If it fails, the caller's
// transaction must fail with it.
func (s *Store) audit(ctx context.Context, tx *sql.Tx, sub, action, objectID, detail string) error {
	if !auditActions[action] || !auditDetails[detail] {
		return fmt.Errorf("store: unknown audit action %q or detail %q", action, detail)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_log (id, at, sub, action, object_id, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		s.newID(), formatTime(s.now()), nullable(sub), action, objectID, detail)
	if err != nil {
		return fmt.Errorf("store: audit: %w", err)
	}
	return nil
}

// nullable is nil for "" (no subject, e.g. a call of the core).
func nullable(sub string) *string {
	if sub == "" {
		return nil
	}
	return &sub
}

// AuditEntry is a row of audit_log as /vos/export shows it.
type AuditEntry struct {
	At       string `json:"at"`
	Action   string `json:"action"`
	ObjectID string `json:"object_id"`
	Detail   string `json:"detail"`
}

// PurgeAudit deletes the rows of audit_log past
// retention.AuditRetainUntil, by the earlier of the day of the store and
// that of the database (the trigger counts by the latter).
func (s *Store) PurgeAudit(ctx context.Context) (int, error) {
	before := retention.AuditPurgeBefore(s.Today()).Format(time.DateOnly)
	return rowsAffected(s.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM audit_log WHERE date(at) < min(?, date('now', '-%d years'))`, retention.AuditYears), before))
}

// rowsAffected is the count of an Exec.
func rowsAffected(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, fmt.Errorf("store: delete: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: delete: %w", err)
	}
	return int(n), nil
}
