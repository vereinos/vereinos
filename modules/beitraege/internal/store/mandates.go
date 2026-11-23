package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
)

// MandateRetainMonths is how many months after the later of its last
// collection and its end a mandate is kept (Prüfpunkt R6, approved
// 2026-11-23). MandateRetainUntil is the only place that uses it.
const MandateRetainMonths = 14

// MandateRetainUntil is the last day (YYYY-MM-DD) an ended mandate is
// kept: MandateRetainMonths after the later of lastCollected and endedOn,
// on the last day of the month when that month is shorter. It is the
// only way mandates.retain_until is set. Both nil is "".
func MandateRetainUntil(lastCollected, endedOn *time.Time) string {
	var from time.Time
	for _, d := range []*time.Time{lastCollected, endedOn} {
		if d != nil && d.After(from) {
			from = *d
		}
	}
	if from.IsZero() {
		return ""
	}
	return addMonthsClamped(from, MandateRetainMonths).Format(dateLayout)
}

// addMonthsClamped is d plus months, on the last day of the month when
// that month is shorter (2028-02-29 plus 12 is 2029-02-28).
func addMonthsClamped(d time.Time, months int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(day, last), 0, 0, 0, 0, time.UTC)
}

// MandateExpiryMonths is how many months a mandate stays valid without a
// collection (Prüfpunkt R1). MandateExpiresOn is the only place that uses
// it.
const MandateExpiryMonths = 36

// MandateExpiresOn is the last day a mandate is valid: MandateExpiryMonths
// after the later of signedOn and lastCollected, on the last day of the
// month when that month is shorter. The day after, it has expired.
func MandateExpiresOn(signedOn time.Time, lastCollected *time.Time) time.Time {
	from := signedOn
	if lastCollected != nil && lastCollected.After(from) {
		from = *lastCollected
	}
	return addMonthsClamped(from, MandateExpiryMonths)
}

// PrenoticePlanDraft marks the plan of due days on the mandate form as a
// draft while Prüfpunkt R2 is open.
const PrenoticePlanDraft = true

// Limits of a mandate.
const (
	MaxHolderNameLen   = 70
	MaxMandateMembers  = 20
	maxMandateRefLen   = 35
	mandateStatusAct   = "ACTIVE"
	mandateStatusRevok = "REVOKED"
	mandateStatusExp   = "EXPIRED"
)

var (
	// ErrSetupMissing means there is no mandate prefix yet.
	ErrSetupMissing = errors.New("store: setup missing")
	// ErrMandateEnded means the mandate has ended and takes no payers.
	ErrMandateEnded = errors.New("store: mandate ended")
	// ErrCollected means the mandate was collected and cannot be deleted.
	ErrCollected = errors.New("store: mandate collected")
)

// IBANExistsError means the IBAN is stored at another mandate already.
type IBANExistsError struct {
	// Reference is that of the mandate stored first.
	Reference string
}

func (e *IBANExistsError) Error() string { return "store: iban exists" }

// Mandate is a SEPA mandate as the API shows it: never the full IBAN.
type Mandate struct {
	ID           string  `json:"id"`
	Reference    string  `json:"reference"`
	HolderName   string  `json:"holder_name"`
	HolderMember *string `json:"holder_member"`
	// IBAN is masked: country and check digits, then the last four.
	IBAN     string  `json:"iban"`
	Status   string  `json:"status"`
	SignedOn string  `json:"signed_on"`
	EndedOn  *string `json:"ended_on"`
	// Payers are the members whose fees are collected through it.
	Payers []string `json:"payers"`
	// AmendPending is true while the next collection must report a new
	// IBAN or creditor ID.
	AmendPending  bool    `json:"amend_pending"`
	IBANChangedOn *string `json:"iban_changed_on"`
	// ExpiresOn is MandateExpiresOn of an active mandate, nil once it
	// has ended.
	ExpiresOn *string `json:"expires_on"`
}

// NewMandate is what POST /api/mandates takes.
type NewMandate struct {
	HolderName   string
	HolderMember *string
	IBAN         string
	SignedOn     string
	Members      []string
	// AllowDuplicate stores the IBAN even if another mandate has it.
	AllowDuplicate bool
}

// maskIBAN is "DE89 •••• 1234".
func maskIBAN(head, last4 string) string { return head + " •••• " + last4 }

// ValidMembers checks 0–MaxMandateMembers distinct member pseudonyms.
func ValidMembers(members []string) error {
	if members == nil || len(members) > MaxMandateMembers {
		return invalid("members")
	}
	seen := map[string]bool{}
	for _, m := range members {
		if !ValidMember(m) || seen[m] {
			return invalid("members")
		}
		seen[m] = true
	}
	return nil
}

// Validate checks m against the rules of POST /api/mandates and puts the
// IBAN in its electronic form; no error holds the IBAN.
func (m *NewMandate) Validate(today time.Time) error {
	signed, okSigned := parseDate(m.SignedOn)
	switch {
	case !validHolderName(m.HolderName):
		return invalid("holder_name")
	case m.HolderMember != nil && !ValidMember(*m.HolderMember):
		return invalid("holder_member")
	case !okSigned || signed.Before(minDate) || signed.After(today):
		return invalid("signed_on")
	case len(m.Members) == 0:
		return invalid("members")
	}
	if err := ValidMembers(m.Members); err != nil {
		return err
	}
	iban, err := ValidIBAN(m.IBAN)
	if err != nil {
		return err
	}
	m.IBAN = iban
	return nil
}

// validHolderName is a name of up to MaxHolderNameLen characters.
func validHolderName(s string) bool { return validText(s, MaxHolderNameLen) }

const mandateColumns = `m.id, m.reference, m.holder_name, m.holder_member, m.iban_head, m.iban_last4, m.status, m.signed_on, m.ended_on,
	(SELECT coalesce(json_group_array(p.member), '[]') FROM (SELECT member FROM payers WHERE mandate_id = m.id ORDER BY member) p),
	m.amend_smnda = 1 OR m.amend_old_creditor_id IS NOT NULL, m.iban_changed_on, m.last_collected_on`

func queryMandates(ctx context.Context, q querier, where string, args ...any) ([]Mandate, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+mandateColumns+` FROM mandates m `+where+` ORDER BY m.created_at, m.rowid`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: mandates: %w", err)
	}
	defer rows.Close()
	out := []Mandate{}
	for rows.Next() {
		var m Mandate
		var head, last4, payers string
		var last *string
		if err := rows.Scan(&m.ID, &m.Reference, &m.HolderName, &m.HolderMember, &head, &last4, &m.Status, &m.SignedOn, &m.EndedOn, &payers,
			&m.AmendPending, &m.IBANChangedOn, &last); err != nil {
			return nil, fmt.Errorf("store: mandates: %w", err)
		}
		m.IBAN = maskIBAN(head, last4)
		if m.EndedOn == nil {
			exp, err := expiresOn(m.SignedOn, last)
			if err != nil {
				return nil, err
			}
			e := exp.Format(dateLayout)
			m.ExpiresOn = &e
		}
		if err := json.Unmarshal([]byte(payers), &m.Payers); err != nil {
			return nil, fmt.Errorf("store: mandates: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Mandates returns every mandate in the order they were created.
func (s *Store) Mandates(ctx context.Context) ([]Mandate, error) {
	return queryMandates(ctx, s.db, ``)
}

// Mandate returns the mandate id.
func (s *Store) Mandate(ctx context.Context, id string) (Mandate, error) {
	return mandate(ctx, s.db, id)
}

func mandate(ctx context.Context, q querier, id string) (Mandate, error) {
	ms, err := queryMandates(ctx, q, `WHERE m.id = ?`, id)
	if err != nil {
		return Mandate{}, err
	}
	if len(ms) == 0 {
		return Mandate{}, ErrNotFound
	}
	return ms[0], nil
}

// checkNotHeld is ErrMemberHeld if one of members was erased and is held.
func checkNotHeld(ctx context.Context, tx *sql.Tx, members []string) error {
	raw, err := json.Marshal(members)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	held, err := exists(ctx, tx, `SELECT 1 FROM member_holds WHERE member IN (SELECT value FROM json_each(?)) LIMIT 1`, string(raw))
	if err != nil {
		return err
	}
	if held {
		return ErrMemberHeld
	}
	return nil
}

// assignPayers makes mandateID the mandate of members: their payer row
// becomes DEBIT with this mandate, payer_member stays.
func assignPayers(ctx context.Context, tx *sql.Tx, mandateID string, members []string, sub string) error {
	for _, m := range members {
		_, err := tx.ExecContext(ctx, `INSERT INTO payers (member, payer_member, method, mandate_id, updated_by_sub) VALUES (?, NULL, 'DEBIT', ?, ?)
			ON CONFLICT (member) DO UPDATE SET method = 'DEBIT', mandate_id = excluded.mandate_id, updated_by_sub = excluded.updated_by_sub`,
			m, mandateID, sub)
		if err != nil {
			return fmt.Errorf("store: assign payer: %w", err)
		}
	}
	return nil
}

// CreateMandate stores a new mandate with the next reference, assigns
// members to it and writes MANDATE_CHANGED CREATED. A mandate those
// members leave without payers ends (endOrphanedMandates).
func (s *Store) CreateMandate(ctx context.Context, in NewMandate, sub string) (Mandate, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return Mandate{}, err
	}
	if err := in.Validate(s.today()); err != nil {
		return Mandate{}, err
	}
	var out Mandate
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var prefix sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT mandate_prefix FROM settings WHERE id = 1`).Scan(&prefix)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !prefix.Valid {
			return ErrSetupMissing
		}
		if err != nil {
			return fmt.Errorf("store: settings: %w", err)
		}
		people := slices.Clone(in.Members)
		if in.HolderMember != nil {
			people = append(people, *in.HolderMember)
		}
		if err := checkNotHeld(ctx, tx, people); err != nil {
			return err
		}
		hmac := s.keys.IBANHMAC(in.IBAN)
		if !in.AllowDuplicate {
			if err := checkIBANFree(ctx, tx, hmac, ""); err != nil {
				return err
			}
		}
		var seq int64
		if err := tx.QueryRowContext(ctx, `UPDATE settings SET mandate_seq = mandate_seq + 1 WHERE id = 1 RETURNING mandate_seq`).Scan(&seq); err != nil {
			return fmt.Errorf("store: mandate number: %w", err)
		}
		ref := prefix.String + "-" + strconv.FormatInt(seq, 10)
		if len(ref) > maxMandateRefLen {
			return invalid("reference")
		}
		id := s.newID()
		at := formatTime(s.now())
		_, err = tx.ExecContext(ctx, `INSERT INTO mandates (id, reference, holder_name, holder_member, iban_enc, iban_hmac, iban_head, iban_last4,
				signed_on, status, created_by_sub, updated_by_sub, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', ?, ?, ?, ?)`,
			id, ref, in.HolderName, in.HolderMember, s.keys.Seal(id, in.IBAN), hmac, in.IBAN[:4], in.IBAN[len(in.IBAN)-4:],
			in.SignedOn, sub, sub, at, at)
		if err != nil {
			return fmt.Errorf("store: create mandate: %w", err)
		}
		if err := assignPayers(ctx, tx, id, in.Members, sub); err != nil {
			return err
		}
		if _, err := s.endOrphanedMandates(ctx, tx, &sub, false); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailCreated); err != nil {
			return err
		}
		out, err = mandate(ctx, tx, id)
		return err
	})
	return out, err
}

// checkIBANFree is an IBANExistsError when an active mandate other than
// except has the IBAN of hmac; an ended one does not count.
func checkIBANFree(ctx context.Context, tx *sql.Tx, hmac, except string) error {
	var ref string
	err := tx.QueryRowContext(ctx, `SELECT reference FROM mandates WHERE iban_hmac = ? AND ended_on IS NULL AND id <> ?
		ORDER BY created_at, id LIMIT 1`, hmac, except).Scan(&ref)
	if err == nil {
		return &IBANExistsError{Reference: ref}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: iban exists: %w", err)
	}
	return nil
}

// expiresOn is MandateExpiresOn of the stored dates.
func expiresOn(signedOn string, lastCollected *string) (time.Time, error) {
	signed, ok := parseDate(signedOn)
	if !ok {
		return time.Time{}, errors.New("store: mandate: signed_on is not a date")
	}
	var last *time.Time
	if lastCollected != nil {
		d, ok := parseDate(*lastCollected)
		if !ok {
			return time.Time{}, errors.New("store: mandate: last_collected_on is not a date")
		}
		last = &d
	}
	return MandateExpiresOn(signed, last), nil
}

// SetMandatePayers makes members (possibly none) the payers of the
// mandate id: the others lose the reference. Without payers the mandate
// ends. ErrMandateEnded if it has ended already.
func (s *Store) SetMandatePayers(ctx context.Context, id string, members []string, sub string) (Mandate, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return Mandate{}, err
	}
	if err := ValidMembers(members); err != nil {
		return Mandate{}, err
	}
	var out Mandate
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var ended bool
		err := tx.QueryRowContext(ctx, `SELECT ended_on IS NOT NULL FROM mandates WHERE id = ?`, id).Scan(&ended)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if ended {
			return ErrMandateEnded
		}
		if err := checkNotHeld(ctx, tx, members); err != nil {
			return err
		}
		raw, err := json.Marshal(members)
		if err != nil {
			return fmt.Errorf("store: %w", err)
		}
		_, err = tx.ExecContext(ctx, `UPDATE payers SET mandate_id = NULL, updated_by_sub = ?
			WHERE mandate_id = ? AND member NOT IN (SELECT value FROM json_each(?))`, sub, id, string(raw))
		if err != nil {
			return fmt.Errorf("store: release payers: %w", err)
		}
		if err := assignPayers(ctx, tx, id, members, sub); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE mandates SET updated_by_sub = ?, updated_at = ? WHERE id = ?`, sub, formatTime(s.now()), id); err != nil {
			return fmt.Errorf("store: update mandate: %w", err)
		}
		if err := s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailPayers); err != nil {
			return err
		}
		if _, err := s.endOrphanedMandates(ctx, tx, &sub, false); err != nil {
			return err
		}
		out, err = mandate(ctx, tx, id)
		return err
	})
	return out, err
}

// ShowIBAN returns the full IBAN of the mandate id and writes IBAN_SHOWN
// in the same transaction: without the row there is no IBAN. An IBAN
// that does not open marks the key as changed (ErrKeyChanged).
func (s *Store) ShowIBAN(ctx context.Context, id, sub string) (string, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return "", err
	}
	var iban string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var sealed []byte
		err := tx.QueryRowContext(ctx, `SELECT iban_enc FROM mandates WHERE id = ?`, id).Scan(&sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if iban, err = s.keys.Open(id, sealed); err != nil {
			s.keyChanged()
			return ErrKeyChanged
		}
		return s.audit(ctx, tx, &sub, AuditIBANShown, id, "")
	})
	if err != nil {
		return "", err
	}
	return iban, nil
}

// DeleteMandate deletes a mandate entered by mistake: only one never
// collected (ErrCollected). Its payers keep DEBIT without a mandate. It
// writes MANDATE_CHANGED DELETED.
func (s *Store) DeleteMandate(ctx context.Context, id, sub string) error {
	if err := s.CheckKey(KeyForMandateWrite); err != nil {
		return err
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		var collected bool
		err := tx.QueryRowContext(ctx, `SELECT last_collected_on IS NOT NULL FROM mandates WHERE id = ?`, id).Scan(&collected)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: mandate: %w", err)
		}
		if collected {
			return ErrCollected
		}
		if err := affected(tx.ExecContext(ctx, `DELETE FROM mandates WHERE id = ?`, id)); err != nil {
			return err
		}
		return s.audit(ctx, tx, &sub, AuditMandateChanged, id, detailDeleted)
	})
}

// orphans counts what endOrphanedMandates did.
type orphans struct {
	ended, deleted, revoked int
}

// endOrphanedMandates ends every active mandate without a payer left:
// ended_on is today, retain_until MandateRetainUntil. Every way that takes
// payers from a mandate calls it in its transaction. For an erasure
// (/vos/erase) a mandate not collected within MandateRetainMonths is
// deleted instead, any other is REVOKED. sub nil is the core.
func (s *Store) endOrphanedMandates(ctx context.Context, tx *sql.Tx, sub *string, erase bool) (orphans, error) {
	var out orphans
	rows, err := tx.QueryContext(ctx, `SELECT id, last_collected_on FROM mandates m
		WHERE ended_on IS NULL AND NOT EXISTS (SELECT 1 FROM payers p WHERE p.mandate_id = m.id) ORDER BY id`)
	if err != nil {
		return out, fmt.Errorf("store: orphaned mandates: %w", err)
	}
	type orphan struct {
		id   string
		last *time.Time
	}
	var list []orphan
	for rows.Next() {
		var o orphan
		var last sql.NullString
		if err := rows.Scan(&o.id, &last); err != nil {
			rows.Close()
			return out, fmt.Errorf("store: orphaned mandates: %w", err)
		}
		if last.Valid {
			d, ok := parseDate(last.String)
			if !ok {
				rows.Close()
				return out, errors.New("store: orphaned mandate: last_collected_on is not a date")
			}
			o.last = &d
		}
		list = append(list, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("store: orphaned mandates: %w", err)
	}
	today := s.today()
	todayS := today.Format(dateLayout)
	for _, o := range list {
		if erase && (o.last == nil || MandateRetainUntil(o.last, nil) < todayS) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM mandates WHERE id = ?`, o.id); err != nil {
				return out, fmt.Errorf("store: delete mandate: %w", err)
			}
			out.deleted++
			if err := s.audit(ctx, tx, sub, AuditMandateChanged, o.id, detailDeleted); err != nil {
				return out, err
			}
			continue
		}
		status, detail := mandateStatusAct, detailEnded
		if erase {
			status, detail = mandateStatusRevok, detailRevoked
			out.revoked++
		} else {
			out.ended++
		}
		_, err := tx.ExecContext(ctx, `UPDATE mandates SET status = ?, ended_on = ?, retain_until = ?, updated_by_sub = coalesce(?, updated_by_sub), updated_at = ?
			WHERE id = ?`, status, todayS, MandateRetainUntil(o.last, &today), sub, formatTime(s.now()), o.id)
		if err != nil {
			return out, fmt.Errorf("store: end mandate: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditMandateChanged, o.id, detail); err != nil {
			return out, err
		}
	}
	return out, nil
}

// MandateExport is a mandate in the export of a member: the reference and
// the last four characters of the IBAN; everything else only for the
// account holder.
type MandateExport struct {
	Reference string `json:"reference"`
	IBAN      string `json:"iban_masked"`
	// PaysThrough is true when the member's fees are collected through
	// it.
	PaysThrough bool `json:"pays_through"`
	// AccountHolder is set when the member holds the account.
	AccountHolder *MandateHolderExport `json:"account_holder"`
	// Held is true when the member was erased and the mandate keeps
	// data of them until it goes (mandate_holds).
	Held bool `json:"held"`
}

// MandateHolderExport is what the account holder of a mandate gets.
type MandateHolderExport struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	SignedOn string  `json:"signed_on"`
	EndedOn  *string `json:"ended_on"`
	// IBAN is nil and IBANUnreadable true when the data key is missing
	// or changed.
	IBAN           *string `json:"iban"`
	IBANUnreadable bool    `json:"iban_unreadable"`
	// OldIBAN is the IBAN replaced by a change not yet collected; nil
	// without one or when unreadable.
	OldIBAN       *string `json:"old_iban"`
	IBANChangedOn *string `json:"iban_changed_on"`
	// Prenotices are what the account holder was told would be
	// collected.
	Prenotices []Prenotice `json:"prenotices"`
}

// MandateAccountExport is a mandate in the export of an account that
// created or last changed it.
type MandateAccountExport struct {
	Reference   string `json:"reference"`
	Status      string `json:"status"`
	Created     bool   `json:"created"`
	LastChanged bool   `json:"last_changed"`
}

func (s *Store) mandatesOfMember(ctx context.Context, member string) ([]MandateExport, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, reference, iban_last4, holder_member IS ?1, holder_name, status, signed_on, ended_on, iban_enc,
			old_iban_enc, iban_changed_on,
			EXISTS (SELECT 1 FROM payers p WHERE p.mandate_id = m.id AND p.member = ?1),
			EXISTS (SELECT 1 FROM mandate_holds h WHERE h.mandate_id = m.id AND h.member = ?1)
		FROM mandates m WHERE holder_member = ?1 OR id IN (SELECT mandate_id FROM payers WHERE member = ?1)
			OR id IN (SELECT mandate_id FROM mandate_holds WHERE member = ?1)
		ORDER BY created_at, rowid`, member)
	if err != nil {
		return nil, fmt.Errorf("store: export mandates: %w", err)
	}
	type holder struct {
		id     string
		export *MandateHolderExport
	}
	var holders []holder
	out := []MandateExport{}
	for rows.Next() {
		var id, last4 string
		var isHolder bool
		var h MandateHolderExport
		var sealed, oldSealed []byte
		e := MandateExport{}
		if err := rows.Scan(&id, &e.Reference, &last4, &isHolder, &h.Name, &h.Status, &h.SignedOn, &h.EndedOn, &sealed, &oldSealed,
			&h.IBANChangedOn, &e.PaysThrough, &e.Held); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: export mandates: %w", err)
		}
		e.IBAN = "••••" + last4
		if isHolder {
			h.IBANUnreadable = true
			if s.KeyState() == KeyOK {
				iban, err := s.keys.Open(id, sealed)
				var old string
				if err == nil && oldSealed != nil {
					old, err = s.keys.OpenOld(id, oldSealed)
				}
				if err == nil {
					h.IBAN, h.IBANUnreadable = &iban, false
					if oldSealed != nil {
						h.OldIBAN = &old
					}
				} else {
					s.keyChanged()
				}
			}
			e.AccountHolder = &h
			holders = append(holders, holder{id, &h})
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: export mandates: %w", err)
	}
	for _, h := range holders {
		if h.export.Prenotices, err = prenotices(ctx, s.db, h.id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func mandatesWrittenBy(ctx context.Context, q querier, sub string) ([]MandateAccountExport, error) {
	rows, err := q.QueryContext(ctx, `SELECT reference, status, created_by_sub IS ?, updated_by_sub IS ? FROM mandates
		WHERE created_by_sub = ? OR updated_by_sub = ? ORDER BY created_at, rowid`, sub, sub, sub, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export account mandates: %w", err)
	}
	defer rows.Close()
	out := []MandateAccountExport{}
	for rows.Next() {
		var e MandateAccountExport
		if err := rows.Scan(&e.Reference, &e.Status, &e.Created, &e.LastChanged); err != nil {
			return nil, fmt.Errorf("store: export account mandates: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func auditOf(ctx context.Context, q querier, sub string) ([]AuditEntry, error) {
	rows, err := q.QueryContext(ctx, `SELECT at, action, object_id, detail FROM audit WHERE sub = ? ORDER BY at, rowid`, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export audit: %w", err)
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.At, &e.Action, &e.ObjectID, &e.Detail); err != nil {
			return nil, fmt.Errorf("store: export audit: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
