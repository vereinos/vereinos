package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// Four eyes (F4d-i, F4d-ii, F4d-viii, docs/finanzen-verfahren.md section
// 16): with settings.four_eyes on, a reversal, switching four eyes off,
// closing a year and opening or closing a cash box are approvals that
// take effect when another account confirms exactly their stored
// content; so do the changes of an account of accountchange.go (F4d-vi),
// a count with a difference of countapproval.go (F4d-vii) and a change of
// notify_role of settings.go (F4d-ix). The helpers at the end serve
// approvals and year_reopenings alike.

// The states of an approval, those of a request to reopen.
const (
	ApprovalPending   = "PENDING"
	ApprovalConfirmed = "CONFIRMED"
	ApprovalDeclined  = "DECLINED"
	ApprovalWithdrawn = "WITHDRAWN"
	ApprovalExpired   = "EXPIRED"
)

// ApprovalStates are the states of an approval, in the order of a filter.
var ApprovalStates = []string{ApprovalPending, ApprovalConfirmed, ApprovalDeclined, ApprovalWithdrawn, ApprovalExpired}

// The actions of an approval.
const (
	// ActionReverse reverses an entry (object_id the entry).
	ActionReverse = "REVERSE"
	// ActionFourEyesOff switches four eyes off (object_id "settings").
	ActionFourEyesOff = "FOUR_EYES_OFF"
	// ActionCloseYear closes a fiscal year (object_id the year).
	ActionCloseYear = "CLOSE_YEAR"
	// ActionOpenCashBox opens a cash box with open till (object_id the
	// code of the new account).
	ActionOpenCashBox = "OPEN_CASH_BOX"
	// ActionCloseCashBox closes a cash box (object_id the account).
	ActionCloseCashBox = "CLOSE_CASH_BOX"
)

// MaxApprovalPayload bounds the payload of an approval in bytes, as the
// CHECK of approvals does.
const MaxApprovalPayload = 16384

var (
	// ErrFourEyes means four eyes is on: the change needs an approval.
	ErrFourEyes = errors.New("store: four eyes")
	// ErrApprovalPending means the object has an open approval of the
	// action already.
	ErrApprovalPending = errors.New("store: approval pending")
	// ErrApprovalClosed means the approval is no longer PENDING.
	ErrApprovalClosed = errors.New("store: approval closed")
	// ErrPayloadMismatch means the confirmation names another content
	// than the one stored.
	ErrPayloadMismatch = errors.New("store: payload mismatch")
)

// Approval is a change waiting for, or decided by, a second person; the
// subs are not shown. Mine is set by the API for the session that
// requested it.
type Approval struct {
	ID            string          `json:"id"`
	Action        string          `json:"action"`
	ObjectID      string          `json:"object_id"`
	Payload       json.RawMessage `json:"payload"`
	PayloadSHA256 string          `json:"payload_sha256"`
	State         string          `json:"state"`
	RequestedAt   string          `json:"requested_at"`
	ExpiresAt     string          `json:"expires_at"`
	DecidedAt     *string         `json:"decided_at"`
	Mine          bool            `json:"mine"`
	// CashBox is the code of the cash box an OPEN_CASH_BOX,
	// CLOSE_CASH_BOX or COUNT_DIFFERENCE works on; empty for other
	// actions.
	CashBox string `json:"cash_box,omitempty"`
	// Categories are the names of the categories of the lines of a
	// COUNT_DIFFERENCE by id.
	Categories  map[string]CategoryName `json:"categories,omitempty"`
	requestedBy string
	accounts    []string
}

// RequestedBy reports whether sub requested the approval.
func (a Approval) RequestedBy(sub string) bool { return sub != "" && a.requestedBy == sub }

// Accounts are the accounts the object touches (both of a transfer),
// sorted; a sub cash box sees an approval only on its own accounts.
func (a Approval) Accounts() []string { return a.accounts }

func (a Approval) requestState() string { return a.State }

// reversePayload is the payload of REVERSE. The order of the fields is
// fixed, so that encoding/json writes the same bytes for the same
// content.
type reversePayload struct {
	Action   string `json:"action"`
	EntryID  string `json:"entry_id"`
	BookedOn string `json:"booked_on"`
	Reason   string `json:"reason"`
}

// errOtherObject means a stored payload names another object than its
// approval; the CHECK of approvals prevents it.
var errOtherObject = errors.New("store: approval payload names another object")

// approvalTable is the table approvals for the helpers below; retain_until
// stays as set at the request.
var approvalTable = requestTable{name: "approvals", action: AuditApproval, closed: ErrApprovalClosed}

const approvalColumns = `id, action, object_id, payload, payload_sha256, state, requested_at, expires_at, decided_at, coalesce(requested_by_sub, '')`

func scanApproval(row interface{ Scan(...any) error }) (Approval, error) {
	var a Approval
	var payload string
	err := row.Scan(&a.ID, &a.Action, &a.ObjectID, &payload, &a.PayloadSHA256, &a.State, &a.RequestedAt, &a.ExpiresAt, &a.DecidedAt, &a.requestedBy)
	a.Payload = json.RawMessage(payload)
	return a, err
}

// withAccounts sets the accounts of a's object; only a reversal and a
// count have any. It also sets CashBox and Categories.
func withAccounts(ctx context.Context, q querier, a *Approval) error {
	switch a.Action {
	case ActionCountDifference:
		return withCountView(ctx, q, a)
	case ActionOpenCashBox:
		a.CashBox = a.ObjectID
		return nil
	case ActionCloseCashBox:
		err := q.QueryRowContext(ctx, `SELECT code FROM accounts WHERE id = ?`, a.ObjectID).Scan(&a.CashBox)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: approval: %w", err)
		}
		return nil
	case ActionReverse:
	default:
		return nil
	}
	list, err := entryAccounts(ctx, q, a.ObjectID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	a.accounts = list
	return nil
}

// readApproval reads the approval id in q; ErrNotFound without it.
func readApproval(ctx context.Context, q querier, id string) (Approval, error) {
	a, err := scanApproval(q.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM approvals WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Approval{}, ErrNotFound
	}
	if err != nil {
		return Approval{}, fmt.Errorf("store: approval: %w", err)
	}
	if err := withAccounts(ctx, q, &a); err != nil {
		return Approval{}, err
	}
	return a, nil
}

// RequestReverse asks for the reversal of the entry id on bookedOn with
// reason, as sub, in one immediate transaction that first lets due
// approvals expire. It checks what ReverseEntry checks before booking
// (checkReverse, same errors), then that no approval of the entry (or of
// the other half of its transfer) is open (ErrApprovalPending). Nothing
// is booked and no number used. The approval names the entry, of a
// transfer its TRANSFER_OUT half, and expires after
// retention.ApprovalDays; it writes APPROVAL/REQUESTED. It does not
// read settings.four_eyes: the caller asks only when four eyes is on.
func (s *Store) RequestReverse(ctx context.Context, id, bookedOn, reason, sub string) (Approval, error) {
	reason, ok := text(reason, 1, MaxEntryText)
	if !ok {
		return Approval{}, invalid("reason")
	}
	if _, ok := parseDay(bookedOn); !ok {
		return Approval{}, invalid("booked_on")
	}
	var out Approval
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		originals, err := s.checkReverse(ctx, tx, id, bookedOn)
		if err != nil {
			return err
		}
		object := originals[0]
		for _, o := range originals {
			if o.Kind == KindTransferOut {
				object = o
			}
		}
		out, err = s.insertApproval(ctx, tx, ActionReverse, object.ID,
			reversePayload{Action: ActionReverse, EntryID: object.ID, BookedOn: bookedOn, Reason: reason}, sub)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return out, nil
}

// insertApproval requests action on objectID with payload (a struct
// with a fixed order of fields) as sub in tx: ErrApprovalPending when
// the object has an open approval of the action, ErrInvalid when the
// payload is longer than MaxApprovalPayload. The approval expires after
// retention.ApprovalDays; it writes APPROVAL/REQUESTED.
func (s *Store) insertApproval(ctx context.Context, tx *sql.Tx, action, objectID string, payload any, sub string) (Approval, error) {
	var pending bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM approvals WHERE action = ? AND object_id = ? AND state = ?)`,
		action, objectID, ApprovalPending).Scan(&pending); err != nil {
		return Approval{}, fmt.Errorf("store: request approval: %w", err)
	}
	if pending {
		return Approval{}, ErrApprovalPending
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Approval{}, fmt.Errorf("store: request approval: %w", err)
	}
	if len(body) > MaxApprovalPayload {
		return Approval{}, invalid("payload")
	}
	sum := sha256.Sum256(body)
	now := s.now()
	out := Approval{ID: s.newID(), Action: action, ObjectID: objectID, Payload: body, PayloadSHA256: hex.EncodeToString(sum[:]),
		State: ApprovalPending, RequestedAt: formatTime(now), ExpiresAt: formatTime(now.AddDate(0, 0, retention.ApprovalDays)), Mine: true,
		requestedBy: sub}
	_, err = tx.ExecContext(ctx, `INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at,
			state, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, out.ID, out.Action, out.ObjectID, string(body), out.PayloadSHA256,
		nullable(sub), out.RequestedAt, out.ExpiresAt, out.State, retention.ApprovalRetainUntil(s.Today()).Format(time.DateOnly))
	if err != nil {
		return Approval{}, fmt.Errorf("store: request approval: %w", err)
	}
	if err := withAccounts(ctx, tx, &out); err != nil {
		return Approval{}, err
	}
	if err := s.audit(ctx, tx, sub, AuditApproval, out.ID, DetailRequested); err != nil {
		return Approval{}, err
	}
	return out, nil
}

// decodePayload reads the stored payload of a strictly into v.
func decodePayload(a *Approval, v any) error {
	dec := json.NewDecoder(bytes.NewReader(a.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("store: approval payload: %w", err)
	}
	return nil
}

// ConfirmApproval confirms the approval id as sub, who names the
// payload_sha256 shown, and runs its effect from the stored payload in
// one immediate transaction that first lets due approvals expire. sub
// must not be the account that requested it (ErrSamePerson; the CHECK of
// approvals holds it as well). Each effect runs as the requesting
// account: a REVERSE books with the checks of ReverseEntry, a
// FOUR_EYES_OFF sets four_eyes to 0 (SETTINGS_CHANGED/FOUR_EYES_OFF; none
// when it is 0 already), a CLOSE_YEAR closes the year with the checks of
// CloseYear (closeYear), an OPEN_CASH_BOX opens the cash box with the
// checks of OpenFestkasse, a CLOSE_CASH_BOX first compares the last count
// and the balance on the day with the payload (ErrCashBoxChanged) and
// then closes with the checks of CloseCashBox, an ACCOUNT_CHANGE first
// compares the account with the check value of the payload
// (ErrAccountChanged) and then changes it with the checks of its route,
// a COUNT_DIFFERENCE first compares the cash box with the check value of
// the payload (ErrCountChanged) and then saves the count with the checks
// of SaveCount, a SETTING_CHANGE first compares the effective role stored
// with the check value before (ErrSettingChanged) and then sets
// notify_role (SETTINGS_CHANGED/NOTIFY_ROLE). Any error of the effect
// rolls back and leaves the approval PENDING. It writes
// APPROVAL/CONFIRMED as sub. The rights are the caller's.
//
// Errors: ErrNotFound, ErrExpired (also when this call expired it),
// ErrApprovalClosed, ErrSamePerson, ErrPayloadMismatch, ErrCashBoxChanged,
// ErrAccountChanged, ErrCountChanged, ErrSettingChanged and those of
// ReverseEntry, CloseYear, OpenFestkasse, CloseCashBox, SaveCount or the
// routes of an account.
func (s *Store) ConfirmApproval(ctx context.Context, id, payloadSHA256, sub string) (Approval, error) {
	return onPending(ctx, s, approvalTable, id, readApproval, func(tx *sql.Tx, a *Approval) error {
		if a.RequestedBy(sub) || sub == "" {
			return ErrSamePerson
		}
		if payloadSHA256 != a.PayloadSHA256 {
			return ErrPayloadMismatch
		}
		if sum := sha256.Sum256(a.Payload); hex.EncodeToString(sum[:]) != a.PayloadSHA256 {
			return fmt.Errorf("store: approval: stored payload does not match its hash")
		}
		switch a.Action {
		case ActionReverse:
			var p reversePayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || p.EntryID != a.ObjectID {
				return errOtherObject
			}
			if _, err := s.reverse(ctx, tx, p.EntryID, p.BookedOn, p.Reason, a.requestedBy); err != nil {
				return err
			}
		case ActionFourEyesOff:
			var p fourEyesOffPayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || a.ObjectID != settingsObject {
				return errOtherObject
			}
			if err := s.fourEyesOff(ctx, tx, a.requestedBy); err != nil {
				return err
			}
		case ActionCloseYear:
			var p closeYearPayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || strconv.Itoa(p.Year) != a.ObjectID {
				return errOtherObject
			}
			if _, err := s.closeYear(ctx, tx, p.Year, p.input(), a.requestedBy); err != nil {
				return err
			}
		case ActionOpenCashBox:
			var p openCashBoxPayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || p.Code != a.ObjectID {
				return errOtherObject
			}
			if _, err := s.openFestkasse(ctx, tx, p, a.requestedBy); err != nil {
				return err
			}
		case ActionCloseCashBox:
			var p closeCashBoxPayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || p.AccountID != a.ObjectID {
				return errOtherObject
			}
			// The check value comes before closeCashBox's checkClosing, so an
			// inactive box or a closed year may answer ErrCashBoxChanged or
			// a balance error first; both are a 409 and leave it pending.
			countID, cents, err := s.cashBoxState(ctx, tx, p.AccountID, p.Day)
			if err != nil {
				return err
			}
			if countID != p.CountID || cents != p.AmountCents {
				return ErrCashBoxChanged
			}
			if _, err := s.closeCashBox(ctx, tx, p.AccountID, p.ToAccountID, p.Day, a.requestedBy); err != nil {
				return err
			}
		case ActionAccountChange:
			var p accountChangePayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || p.Code != a.ObjectID {
				return errOtherObject
			}
			if err := s.applyAccountChange(ctx, tx, p, a.requestedBy); err != nil {
				return err
			}
		case ActionSettingChange:
			var p settingChangePayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || p.Field != a.ObjectID {
				return errOtherObject
			}
			if err := s.applySettingChange(ctx, tx, p, a.requestedBy); err != nil {
				return err
			}
		case ActionCountDifference:
			var p countDifferencePayload
			if err := decodePayload(a, &p); err != nil {
				return err
			}
			if p.Action != a.Action || p.AccountID != a.ObjectID {
				return errOtherObject
			}
			if err := s.applyCountDifference(ctx, tx, p, a.requestedBy); err != nil {
				return err
			}
		default:
			return fmt.Errorf("store: approval: unknown action")
		}
		if err := s.decide(ctx, tx, approvalTable, a.ID, ApprovalConfirmed, sub); err != nil {
			return err
		}
		return s.audit(ctx, tx, sub, AuditApproval, a.ID, DetailConfirmed)
	})
}

// CancelApproval ends the approval id as sub: WITHDRAWN when sub
// requested it, DECLINED otherwise (APPROVAL with that detail). Nothing
// is booked. Who may decline is the caller's to check. Errors:
// ErrNotFound, ErrExpired, ErrApprovalClosed.
func (s *Store) CancelApproval(ctx context.Context, id, sub string) (Approval, error) {
	return onPending(ctx, s, approvalTable, id, readApproval, func(tx *sql.Tx, a *Approval) error {
		state, detail := ApprovalDeclined, DetailDeclined
		if a.RequestedBy(sub) {
			state, detail = ApprovalWithdrawn, DetailWithdrawn
		}
		if err := s.decide(ctx, tx, approvalTable, a.ID, state, sub); err != nil {
			return err
		}
		return s.audit(ctx, tx, sub, AuditApproval, a.ID, detail)
	})
}

// ExpireApprovals sets every PENDING approval past expires_at to EXPIRED
// (APPROVAL/EXPIRED) and returns how many; the daily run calls it.
func (s *Store) ExpireApprovals(ctx context.Context) (int, error) {
	var n int
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		n, err = s.expireDue(ctx, tx, approvalTable)
		return err
	})
	return n, err
}

// Approvals returns the approvals in state ("" for every state), oldest
// first, after due ones expired. An unknown state is ErrInvalid.
func (s *Store) Approvals(ctx context.Context, state string) ([]Approval, error) {
	if state != "" && !slices.Contains(ApprovalStates, state) {
		return nil, invalid("state")
	}
	out := []Approval{}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		err := each(ctx, tx, `SELECT `+approvalColumns+` FROM approvals WHERE ?1 = '' OR state = ?1 ORDER BY requested_at, id`, func(rows *sql.Rows) error {
			a, err := scanApproval(rows)
			if err != nil {
				return err
			}
			out = append(out, a)
			return nil
		}, state)
		if err != nil {
			return err
		}
		for i := range out {
			if err := withAccounts(ctx, tx, &out[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Approval returns the approval id after due ones expired; ErrNotFound
// without it.
func (s *Store) Approval(ctx context.Context, id string) (Approval, error) {
	var out Approval
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		var err error
		out, err = readApproval(ctx, tx, id)
		return err
	})
	return out, err
}

// ApprovalsBy reports whether sub requested or confirmed an approval that
// took effect: /vos/erase names approvals in retained then.
func (s *Store) ApprovalsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM approvals WHERE state = ?1 AND (requested_by_sub = ?2 OR decided_by_sub = ?2))`,
		ApprovalConfirmed, sub).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("store: approvals by: %w", err)
	}
	return found, nil
}

// eraseApprovals is the part of EraseAccount for approvals in tx: the
// open approvals of sub become WITHDRAWN (APPROVAL/WITHDRAWN without
// sub), and sub is cleared from every approval that did not take effect.
// Confirmed ones keep it (ApprovalsBy).
func (s *Store) eraseApprovals(ctx context.Context, tx *sql.Tx, sub string) (int64, error) {
	return s.eraseRequests(ctx, tx, approvalTable, sub)
}

// PurgeApprovals deletes the approvals past retain_until, by the earlier
// of the day of the store and that of the database (the trigger counts
// by the latter), and writes RECORDS_PURGED with the object approvals
// when it deleted any.
func (s *Store) PurgeApprovals(ctx context.Context) (int, error) {
	var n int
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		n, err = rowsAffected(tx.ExecContext(ctx, `DELETE FROM approvals WHERE retain_until < min(?, date('now'))`, s.Today().Format(time.DateOnly)))
		if err != nil || n == 0 {
			return err
		}
		return s.audit(ctx, tx, "", AuditRecordsPurged, approvalTable.name, DetailDeleted)
	})
	return n, err
}

// requestTable is a table of requests a second person decides
// (year_reopenings, approvals): the states of ApprovalStates, decided_at
// and decided_by_sub set once with the decision, *_sub cleared by
// /vos/erase. Its name is a constant, never input.
type requestTable struct {
	name string
	// action is the action of audit_log for its changes of state.
	action string
	// closed is the error for a request no longer PENDING.
	closed error
	// retainOnDecide, when set, gives retain_until of a request decided
	// on today without effect; nil keeps retain_until.
	retainOnDecide func(today time.Time) string
}

// request is a row of a requestTable.
type request interface {
	requestState() string
}

// expireDue sets every PENDING request of t past expires_at to EXPIRED
// and writes t.action/EXPIRED for each, without sub.
func (s *Store) expireDue(ctx context.Context, tx *sql.Tx, t requestTable) (int, error) {
	var ids []string
	err := each(ctx, tx, `SELECT id FROM `+t.name+` WHERE state = ? AND expires_at <= ? ORDER BY expires_at, id`, func(r *sql.Rows) error {
		var id string
		if err := r.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}, ApprovalPending, formatTime(s.now()))
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.decide(ctx, tx, t, id, ApprovalExpired, ""); err != nil {
			return 0, err
		}
		if err := s.audit(ctx, tx, "", t.action, id, DetailExpired); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// decide moves the PENDING request id of t to state, decided now by sub
// ("" for none), with t.retainOnDecide.
func (s *Store) decide(ctx context.Context, tx *sql.Tx, t requestTable, id, state, sub string) error {
	q := `UPDATE ` + t.name + ` SET state = ?, decided_by_sub = ?, decided_at = ?`
	args := []any{state, nullable(sub), formatTime(s.now())}
	if t.retainOnDecide != nil {
		q += `, retain_until = ?`
		args = append(args, t.retainOnDecide(s.Today()))
	}
	res, err := tx.ExecContext(ctx, q+` WHERE id = ? AND state = ?`, append(args, id, ApprovalPending)...)
	if err != nil {
		return fmt.Errorf("store: decide %s: %w", t.name, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: decide %s: %w", t.name, err)
	}
	if n != 1 {
		return fmt.Errorf("store: decide %s: %d rows", t.name, n)
	}
	return nil
}

// onPending runs fn on the PENDING request id of t, read by read, in one
// immediate transaction after expireDue, and returns the request as read
// again. An expired request commits its expiry and answers ErrExpired; one
// decided otherwise is t.closed.
func onPending[T request](ctx context.Context, s *Store, t requestTable, id string, read func(context.Context, querier, string) (T, error),
	fn func(tx *sql.Tx, r *T) error) (T, error) {
	var out, zero T
	var result error
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, t); err != nil {
			return err
		}
		r, err := read(ctx, tx, id)
		if err != nil {
			return err
		}
		switch r.requestState() {
		case ApprovalPending:
		case ApprovalExpired:
			result = ErrExpired
			return nil
		default:
			return t.closed
		}
		if err := fn(tx, &r); err != nil {
			return err
		}
		out, err = read(ctx, tx, id)
		return err
	})
	if err != nil {
		return zero, err
	}
	if result != nil {
		return zero, result
	}
	return out, nil
}

// eraseRequests is the part of EraseAccount for t in tx: the open
// requests of sub become WITHDRAWN (t.action/WITHDRAWN without sub), and
// sub is cleared from every request that did not take effect. Confirmed
// ones keep it.
func (s *Store) eraseRequests(ctx context.Context, tx *sql.Tx, t requestTable, sub string) (int64, error) {
	var ids []string
	err := each(ctx, tx, `SELECT id FROM `+t.name+` WHERE state = ? AND requested_by_sub = ? ORDER BY id`, func(r *sql.Rows) error {
		var id string
		if err := r.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}, ApprovalPending, sub)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.decide(ctx, tx, t, id, ApprovalWithdrawn, ""); err != nil {
			return 0, err
		}
		if err := s.audit(ctx, tx, "", t.action, id, DetailWithdrawn); err != nil {
			return 0, err
		}
	}
	var rows int64
	for _, q := range []string{
		`UPDATE ` + t.name + ` SET requested_by_sub = NULL WHERE requested_by_sub = ? AND state <> 'CONFIRMED'`,
		`UPDATE ` + t.name + ` SET decided_by_sub = NULL WHERE decided_by_sub = ? AND state <> 'CONFIRMED'`,
	} {
		res, err := tx.ExecContext(ctx, q, sub)
		if err != nil {
			return 0, fmt.Errorf("store: erase %s: %w", t.name, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: erase %s: %w", t.name, err)
		}
		rows += n
	}
	return rows, nil
}
