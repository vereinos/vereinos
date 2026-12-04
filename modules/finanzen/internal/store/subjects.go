package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// AccountRef is an account an account of the core created, as
// /vos/export shows it.
type AccountRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

// OpeningRef is an opening balance an account of the core set, without
// the amount: balances belong to the club.
type OpeningRef struct {
	AccountID string `json:"account_id"`
	Year      int    `json:"year"`
	SetAt     string `json:"set_at"`
}

// CategoryRef is a category an account of the core created.
type CategoryRef struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// CostCenterRef is a cost centre an account of the core created, without
// its name.
type CostCenterRef struct {
	ID string `json:"id"`
}

// EntryRef is an entry an account of the core booked, as /vos/export
// shows it: no text, no amount.
type EntryRef struct {
	ID    string `json:"id"`
	DocNo string `json:"doc_no"`
}

// DraftRef is a draft an account of the core saved: no payload.
type DraftRef struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
}

// FloorRef is a lower bound of numbers an account of the core set when it
// confirmed a restore.
type FloorRef struct {
	AccountID string `json:"account_id"`
	Year      int    `json:"year"`
	Floor     int    `json:"floor"`
	SetAt     string `json:"set_at"`
}

// CountRef is a count an account of the core saved: no amounts.
type CountRef struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	CountedOn string `json:"counted_on"`
}

// ClosingRef is a closing of a fiscal year an account of the core made:
// no balances.
type ClosingRef struct {
	Year     int    `json:"year"`
	ClosedAt string `json:"closed_at"`
}

// AuditSignatureRef is a signature an account of the core gave to a
// draft of an audit note, with the name typed.
type AuditSignatureRef struct {
	Year        int    `json:"year"`
	SignedAt    string `json:"signed_at"`
	DisplayName string `json:"display_name"`
}

// AuditDraftRef is a draft of an audit note an account of the core
// opened: no facts, no findings.
type AuditDraftRef struct {
	ID        string `json:"id"`
	Year      int    `json:"year"`
	CreatedAt string `json:"created_at"`
	State     string `json:"state"`
}

// ReopenRequestRef is a request to reopen a year an account of the core
// made, with its own reason.
type ReopenRequestRef struct {
	ID          string `json:"id"`
	Year        int    `json:"year"`
	RequestedAt string `json:"requested_at"`
	State       string `json:"state"`
	Reason      string `json:"reason"`
}

// ReopenDecisionRef is a request to reopen an account of the core
// confirmed, declined or withdrew: without the reason of another person.
type ReopenDecisionRef struct {
	ID        string `json:"id"`
	Year      int    `json:"year"`
	DecidedAt string `json:"decided_at"`
	State     string `json:"state"`
}

// CarryCorrectionRef is a carry correction an account of the core booked
// with a closing: the closed year and when, no amounts, no reason.
type CarryCorrectionRef struct {
	Year      int    `json:"year"`
	CreatedAt string `json:"created_at"`
}

// BudgetRef is a version of a budget an account of the core created or
// adopted: no amounts, no reference of the decision.
type BudgetRef struct {
	ID      string `json:"id"`
	Year    int    `json:"year"`
	Version int    `json:"version"`
	State   string `json:"state"`
}

// ReserveRef is a reserve an account of the core created: its year of
// creation and kind, no amounts, no texts.
type ReserveRef struct {
	ID   string `json:"id"`
	Year int    `json:"year"`
	Kind string `json:"kind"`
}

// ReserveMoveRef is a move of a reserve an account of the core recorded:
// its year and kind, no amounts, no texts.
type ReserveMoveRef struct {
	ID   string `json:"id"`
	Year int    `json:"year"`
	Kind string `json:"kind"`
}

// ApprovalRef is an approval an account of the core requested or
// decided, with its payload (F4d).
type ApprovalRef struct {
	ID          string          `json:"id"`
	Action      string          `json:"action"`
	ObjectID    string          `json:"object_id"`
	Payload     json.RawMessage `json:"payload"`
	State       string          `json:"state"`
	RequestedAt string          `json:"requested_at"`
	DecidedAt   *string         `json:"decided_at"`
	Requested   bool            `json:"requested"`
	Decided     bool            `json:"decided"`
}

// AccountExport is what the module holds about an account of the core
// (/vos/export): its *_by_sub references and its rows of audit_log.
type AccountExport struct {
	SettingsUpdatedAt  *string              `json:"settings_updated_at"`
	YearsOpened        []int                `json:"years_opened"`
	AccountsCreated    []AccountRef         `json:"accounts_created"`
	OpeningsSet        []OpeningRef         `json:"openings_set"`
	CategoriesCreated  []CategoryRef        `json:"categories_created"`
	CostCentersCreated []CostCenterRef      `json:"cost_centers_created"`
	EntriesBooked      []EntryRef           `json:"entries_booked"`
	Drafts             []DraftRef           `json:"drafts"`
	NumberFloorsSet    []FloorRef           `json:"number_floors_set"`
	CashCounts         []CountRef           `json:"cash_counts"`
	YearClosings       []ClosingRef         `json:"year_closings"`
	AuditSignatures    []AuditSignatureRef  `json:"audit_signatures"`
	AuditDrafts        []AuditDraftRef      `json:"audit_drafts"`
	ReopenRequests     []ReopenRequestRef   `json:"reopen_requests"`
	ReopenDecisions    []ReopenDecisionRef  `json:"reopen_decisions"`
	CarryCorrections   []CarryCorrectionRef `json:"carry_corrections"`
	Budgets            []BudgetRef          `json:"budgets"`
	Reserves           []ReserveRef         `json:"reserves"`
	ReserveMoves       []ReserveMoveRef     `json:"reserve_moves"`
	Approvals          []ApprovalRef        `json:"approvals"`
	LedgerSources      []LedgerSourceRef    `json:"ledger_sources"`
	// LedgerSourcesDisconnected: sources the account disconnected, while
	// they stay disconnected (F8-ii-d).
	LedgerSourcesDisconnected []LedgerSourceDisconnectedRef `json:"ledger_sources_disconnected"`
	// InboxDecisions and InboxConflictDecisions: rows of the ledger inbox
	// the account decided (F8-ii).
	InboxDecisions         []InboxDecisionRef         `json:"inbox_decisions"`
	InboxConflictDecisions []InboxConflictDecisionRef `json:"inbox_conflict_decisions"`
	// Imports are the imports of old records the account took over (F1c):
	// no file, no counts.
	Imports  []ImportExportRef `json:"imports"`
	AuditLog []AuditEntry      `json:"audit_log"`
}

// ImportExportRef is an import an account of the core took over.
type ImportExportRef struct {
	ID        string `json:"id"`
	Year      int    `json:"year"`
	CreatedAt string `json:"created_at"`
}

// collect appends every row of q with args, scanned by scan, to out.
func collect[T any](ctx context.Context, tx *sql.Tx, out *[]T, q string, scan func(*sql.Rows) (T, error), args ...any) error {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("store: read: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return fmt.Errorf("store: read: %w", err)
		}
		*out = append(*out, v)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read: %w", err)
	}
	return nil
}

// ExportAccount returns the data of the account sub; an unknown sub gets
// the same form, empty.
func (s *Store) ExportAccount(ctx context.Context, sub string) (AccountExport, error) {
	out := AccountExport{YearsOpened: []int{}, AccountsCreated: []AccountRef{}, OpeningsSet: []OpeningRef{},
		CategoriesCreated: []CategoryRef{}, CostCentersCreated: []CostCenterRef{}, EntriesBooked: []EntryRef{},
		Drafts: []DraftRef{}, NumberFloorsSet: []FloorRef{}, CashCounts: []CountRef{}, YearClosings: []ClosingRef{},
		AuditSignatures: []AuditSignatureRef{}, AuditDrafts: []AuditDraftRef{}, ReopenRequests: []ReopenRequestRef{},
		ReopenDecisions: []ReopenDecisionRef{}, CarryCorrections: []CarryCorrectionRef{}, Budgets: []BudgetRef{}, Reserves: []ReserveRef{},
		ReserveMoves: []ReserveMoveRef{}, Approvals: []ApprovalRef{}, LedgerSources: []LedgerSourceRef{}, LedgerSourcesDisconnected: []LedgerSourceDisconnectedRef{},
		InboxDecisions: []InboxDecisionRef{}, InboxConflictDecisions: []InboxConflictDecisionRef{}, Imports: []ImportExportRef{}, AuditLog: []AuditEntry{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT updated_at FROM settings WHERE id = 1 AND updated_by_sub = ?`, sub).Scan(&out.SettingsUpdatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: export settings: %w", err)
		}
		if err := collect(ctx, tx, &out.YearsOpened, `SELECT year FROM fiscal_years WHERE opened_by_sub = ? ORDER BY year`,
			func(r *sql.Rows) (y int, err error) { err = r.Scan(&y); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.AccountsCreated, `SELECT id, code FROM accounts WHERE created_by_sub = ? ORDER BY code`,
			func(r *sql.Rows) (a AccountRef, err error) { err = r.Scan(&a.ID, &a.Code); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.OpeningsSet, `SELECT account_id, year, set_at FROM opening_balances WHERE set_by_sub = ? ORDER BY year, account_id`,
			func(r *sql.Rows) (o OpeningRef, err error) { err = r.Scan(&o.AccountID, &o.Year, &o.SetAt); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.CategoriesCreated, `SELECT id, key FROM categories WHERE created_by_sub = ? ORDER BY key`,
			func(r *sql.Rows) (c CategoryRef, err error) { err = r.Scan(&c.ID, &c.Key); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.CostCentersCreated, `SELECT id FROM cost_centers WHERE created_by_sub = ? ORDER BY id`,
			func(r *sql.Rows) (c CostCenterRef, err error) { err = r.Scan(&c.ID); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.EntriesBooked, `SELECT id, doc_no FROM entries WHERE created_by_sub = ? ORDER BY year, chain_seq`,
			func(r *sql.Rows) (e EntryRef, err error) { err = r.Scan(&e.ID, &e.DocNo); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.Drafts, `SELECT id, created_at FROM drafts WHERE created_by_sub = ? ORDER BY created_at, id`,
			func(r *sql.Rows) (d DraftRef, err error) { err = r.Scan(&d.ID, &d.CreatedAt); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.NumberFloorsSet, `SELECT account_id, year, floor, set_at FROM number_floors WHERE set_by_sub = ? ORDER BY set_at, year, account_id`,
			func(r *sql.Rows) (f FloorRef, err error) {
				err = r.Scan(&f.AccountID, &f.Year, &f.Floor, &f.SetAt)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.CashCounts, `SELECT id, account_id, counted_on FROM cash_counts WHERE counted_by_sub = ? ORDER BY counted_on, created_at, id`,
			func(r *sql.Rows) (c CountRef, err error) {
				err = r.Scan(&c.ID, &c.AccountID, &c.CountedOn)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.YearClosings, `SELECT year, closed_at FROM year_closings WHERE closed_by_sub = ? ORDER BY closed_at, id`,
			func(r *sql.Rows) (c ClosingRef, err error) {
				err = r.Scan(&c.Year, &c.ClosedAt)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.AuditSignatures, `SELECT d.year, s.signed_at, s.display_name FROM audit_signatures s
				JOIN audit_drafts d ON d.id = s.audit_draft_id WHERE s.sub = ? ORDER BY s.signed_at, d.id`,
			func(r *sql.Rows) (a AuditSignatureRef, err error) {
				err = r.Scan(&a.Year, &a.SignedAt, &a.DisplayName)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.AuditDrafts, `SELECT id, year, created_at, state FROM audit_drafts WHERE created_by_sub = ? ORDER BY created_at, id`,
			func(r *sql.Rows) (a AuditDraftRef, err error) {
				err = r.Scan(&a.ID, &a.Year, &a.CreatedAt, &a.State)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.ReopenRequests, `SELECT id, year, requested_at, state, reason FROM year_reopenings
				WHERE requested_by_sub = ? ORDER BY requested_at, id`,
			func(r *sql.Rows) (v ReopenRequestRef, err error) {
				err = r.Scan(&v.ID, &v.Year, &v.RequestedAt, &v.State, &v.Reason)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.ReopenDecisions, `SELECT id, year, decided_at, state FROM year_reopenings
				WHERE decided_by_sub = ? ORDER BY decided_at, id`,
			func(r *sql.Rows) (v ReopenDecisionRef, err error) {
				err = r.Scan(&v.ID, &v.Year, &v.DecidedAt, &v.State)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.CarryCorrections, `SELECT year, created_at FROM carry_corrections WHERE created_by_sub = ?
				ORDER BY created_at, id`,
			func(r *sql.Rows) (v CarryCorrectionRef, err error) {
				err = r.Scan(&v.Year, &v.CreatedAt)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.Budgets, `SELECT id, year, version, state FROM budgets WHERE created_by_sub = ?1 OR adopted_by_sub = ?1
				ORDER BY year, version`,
			func(r *sql.Rows) (v BudgetRef, err error) {
				err = r.Scan(&v.ID, &v.Year, &v.Version, &v.State)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.Reserves, `SELECT id, created_year, kind FROM reserves WHERE created_by_sub = ? ORDER BY created_at, id`,
			func(r *sql.Rows) (v ReserveRef, err error) {
				err = r.Scan(&v.ID, &v.Year, &v.Kind)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.ReserveMoves, `SELECT id, year, kind FROM reserve_moves WHERE recorded_by_sub = ? ORDER BY recorded_at, id`,
			func(r *sql.Rows) (v ReserveMoveRef, err error) {
				err = r.Scan(&v.ID, &v.Year, &v.Kind)
				return
			}, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.Approvals, `SELECT id, action, object_id, payload, state, requested_at, decided_at,
				coalesce(requested_by_sub = ?1, 0), coalesce(decided_by_sub = ?1, 0) FROM approvals
				WHERE requested_by_sub = ?1 OR decided_by_sub = ?1 ORDER BY requested_at, id`,
			func(r *sql.Rows) (v ApprovalRef, err error) {
				var payload string
				err = r.Scan(&v.ID, &v.Action, &v.ObjectID, &payload, &v.State, &v.RequestedAt, &v.DecidedAt, &v.Requested, &v.Decided)
				v.Payload = json.RawMessage(payload)
				return
			}, sub); err != nil {
			return err
		}
		if out.LedgerSourcesDisconnected, err = ledgerSourcesDisconnectedBy(ctx, tx, sub); err != nil {
			return err
		}
		if out.LedgerSources, err = s.ledgerSourcesBy(ctx, tx, sub); err != nil {
			return err
		}
		if out.InboxDecisions, out.InboxConflictDecisions, err = inboxDecisionsBy(ctx, tx, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.Imports, `SELECT id, year, created_at FROM imports WHERE created_by_sub = ? ORDER BY created_at, id`,
			func(r *sql.Rows) (v ImportExportRef, err error) {
				err = r.Scan(&v.ID, &v.Year, &v.CreatedAt)
				return
			}, sub); err != nil {
			return err
		}
		return collect(ctx, tx, &out.AuditLog, `SELECT at, action, object_id, detail FROM audit_log WHERE sub = ? ORDER BY at, id`,
			func(r *sql.Rows) (a AuditEntry, err error) {
				err = r.Scan(&a.At, &a.Action, &a.ObjectID, &a.Detail)
				return
			}, sub)
	})
	if err != nil {
		return AccountExport{}, err
	}
	return out, nil
}

// EraseAccount clears sub in every *_by_sub column outside audit_log,
// entries, cash_counts, year_closings and carry_corrections, audit_drafts.created_by_sub
// and created_by_sub of budget drafts and of every reserve included, deletes the drafts of sub, withdraws its open requests to
// reopen a year and clears it from every request that did not take
// effect (eraseReopenings), does the same for approvals (eraseApprovals),
// clears decided_by_sub of the ledger inbox but on BOOKED and MATCHED rows
// and conflict_decided_by_sub everywhere, and returns the rows changed.
// Entries, counts, closings and carry corrections keep their sub as part
// of the record (lit. c), adopted budgets both subs and moves of reserves
// recorded_by_sub (lit. f, BudgetsBy, ReserveMovesBy),
// the signatures of an audit its sub and name
// (lit. f); confirmed requests to reopen and confirmed approvals keep
// both subs (lit. c and f);
// EntriesBookedBy, CountsBy, ClosingsBy, CarryCorrectionsBy, AuditsBy and
// ReopeningsBy, ApprovalsBy, InboxDecisionsBy tell whether there are any. Its rows of audit_log stay until
// retention.AuditYears (audit true when there are any).
func (s *Store) EraseAccount(ctx context.Context, sub string) (rows int64, audit bool, err error) {
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		n, err := s.eraseReopenings(ctx, tx, sub)
		if err != nil {
			return err
		}
		rows += n
		if n, err = s.eraseApprovals(ctx, tx, sub); err != nil {
			return err
		}
		rows += n
		for _, q := range []string{
			`UPDATE settings SET updated_by_sub = NULL WHERE updated_by_sub = ?`,
			`UPDATE fiscal_years SET opened_by_sub = NULL WHERE opened_by_sub = ?`,
			`UPDATE accounts SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE opening_balances SET set_by_sub = NULL WHERE set_by_sub = ?`,
			`UPDATE categories SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE cost_centers SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE number_floors SET set_by_sub = NULL WHERE set_by_sub = ?`,
			`DELETE FROM drafts WHERE created_by_sub = ?`,
			`UPDATE audit_drafts SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE budgets SET created_by_sub = NULL WHERE created_by_sub = ? AND state = 'DRAFT'`,
			`UPDATE reserves SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE ledger_sources SET connected_by_sub = NULL WHERE connected_by_sub = ?`,
			`UPDATE ledger_sources SET disconnected_by_sub = NULL WHERE disconnected_by_sub = ?`,
			`UPDATE ledger_inbox SET decided_by_sub = NULL WHERE decided_by_sub = ? AND state NOT IN ('BOOKED', 'MATCHED')`,
			`UPDATE ledger_inbox SET conflict_decided_by_sub = NULL WHERE conflict_decided_by_sub = ?`,
		} {
			res, err := tx.ExecContext(ctx, q, sub)
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			rows += n
		}
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM audit_log WHERE sub = ? LIMIT 1`, sub).Scan(&one)
		switch {
		case err == nil:
			audit = true
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: erase account: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return rows, audit, nil
}

// EntriesBookedBy reports whether sub booked any entry that is still
// kept: /vos/erase names entries in retained then.
func (s *Store) EntriesBookedBy(ctx context.Context, sub string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM entries WHERE created_by_sub = ? LIMIT 1`, sub).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: entries booked by: %w", err)
	}
	return true, nil
}
