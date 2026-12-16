package guests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
)

// relation is a row of helper_relations.
type relation struct {
	id       string
	hostID   string
	helperID string
}

// endRelationTx ends the relation rel in tx with reason and keeps the rule
// of the package: a guest without relation is locked with member_left,
// guest_ended_at set and its sessions and links gone (lockEndedTx), even
// if the administration had locked it already. If the guest keeps other
// hosts, only an open sign-in link that this host created goes. A member
// as helper stays as it is. deleting skips the lock: the account goes in
// the same transaction.
func (s *Service) endRelationTx(ctx context.Context, tx *sql.Tx, by audit.Actor, rel relation, reason string, deleting bool) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM helper_relations WHERE id = ?`, rel.id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrNotFound
	}
	if err := s.record(ctx, tx, by, ActionHelperRemove, memberTarget(rel.hostID),
		map[string]string{"relation": rel.id, "helper": rel.helperID, "reason": reason}); err != nil {
		return err
	}
	if deleting {
		return nil
	}
	var guest, hosted bool
	if err := tx.QueryRowContext(ctx, `SELECT kind = 'guest', EXISTS (SELECT 1 FROM helper_relations WHERE helper_account_id = ?1)
		FROM accounts WHERE id = ?1`, rel.helperID).Scan(&guest, &hosted); err != nil {
		return err
	}
	switch {
	case !guest:
		return nil
	case !hosted:
		return s.lockEndedTx(ctx, tx, by, rel.helperID, "")
	}
	var linkID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM guest_links WHERE account_id = ? AND host_member_id = ?`, rel.helperID, rel.hostID).Scan(&linkID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.revokeLinkTx(ctx, tx, by, rel.hostID, linkID, ReasonHost)
}

// lockEndedTx locks the guest accountID because it has no host left:
// disabled_reason member_left (also over a lock by the administration),
// guest_ended_at now, sessions, links and recovery tokens gone, and
// account.lock with reason guest_ended (detail repair from the purge). A
// guest whose end is recorded already stays as it is.
func (s *Service) lockEndedTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, detail string) error {
	now := formatTime(s.stamp())
	res, err := tx.ExecContext(ctx, `UPDATE accounts SET disabled_at = coalesce(disabled_at, ?1), disabled_reason = 'member_left', guest_ended_at = ?1
		WHERE id = ?2 AND kind = 'guest' AND guest_ended_at IS NULL`, now, accountID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	res, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ?`, accountID)
	if err != nil {
		return err
	}
	ended, err := res.RowsAffected()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM guest_links WHERE account_id = ?`,
		`DELETE FROM recovery_tokens WHERE account_id = ?`,
		`DELETE FROM account_locked_roles WHERE account_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, accountID); err != nil {
			return err
		}
	}
	details := map[string]string{"reason": ReasonGuestEnded, "sessions_ended": strconv.FormatInt(ended, 10)}
	if detail != "" {
		details["detail"] = detail
	}
	return s.record(ctx, tx, by, actionAccountLock, principalTarget(accountID), details)
}

// Helper is one entry of "Meine Helfer".
type Helper struct {
	// ID is the relation; the host acts on it.
	ID string
	// Name is the display name of the helper's account.
	Name string
	// Note is the reminder of the host.
	Note string
	// Kind is KindGuest or KindRegular.
	Kind  string
	Since time.Time
	// The rest is for guests only.
	Devices []Device
	Passkey bool
	// Primary: the host is the primary host of the guest.
	Primary bool
	// PrimaryHost is the display name of the primary host, "" if it is
	// the host itself.
	PrimaryHost string
	// LinkExpiresAt is the end of the open sign-in link, zero without one.
	LinkExpiresAt time.Time
}

// Device is a session of a guest as its hosts see it: the coarse label
// and since when, no last use, no address.
type Device struct {
	Name  string
	Since time.Time
}

// Invite is an open invitation, without its token.
type Invite struct {
	ID        string
	Label     string
	ExpiresAt time.Time
}

// Helpers returns the helpers of the member of accountID and its open
// invitations. An account without member has none.
func (s *Service) Helpers(ctx context.Context, accountID string) ([]Helper, []Invite, error) {
	h, err := hostOf(ctx, s.db, accountID)
	if errors.Is(err, ErrNoMember) {
		return []Helper{}, []Invite{}, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("guests: helpers: %w", err)
	}
	helpers, err := s.helpersOf(ctx, s.db, h.memberID)
	if err != nil {
		return nil, nil, fmt.Errorf("guests: helpers: %w", err)
	}
	invites, err := s.invitesOf(ctx, h.memberID)
	if err != nil {
		return nil, nil, fmt.Errorf("guests: helpers: %w", err)
	}
	return helpers, invites, nil
}

func (s *Service) helpersOf(ctx context.Context, q querier, memberID string) ([]Helper, error) {
	rows, err := q.QueryContext(ctx, `SELECT r.id, a.id, a.display_name, r.note, a.kind, r.created_at,
			EXISTS (SELECT 1 FROM passkeys p WHERE p.account_id = a.id),
			(SELECT p.id FROM helper_relations p WHERE p.helper_account_id = a.id ORDER BY p.created_at, p.id LIMIT 1),
			coalesce((SELECT ha.display_name FROM helper_relations p JOIN accounts ha ON ha.member_id = p.host_member_id
				WHERE p.helper_account_id = a.id ORDER BY p.created_at, p.id LIMIT 1), ''),
			coalesce((SELECT l.expires_at FROM guest_links l WHERE l.account_id = a.id AND l.expires_at > ?2), '')
		FROM helper_relations r JOIN accounts a ON a.id = r.helper_account_id
		WHERE r.host_member_id = ?1 ORDER BY r.created_at, r.id`, memberID, formatTime(s.now()))
	if err != nil {
		return nil, err
	}
	type row struct {
		Helper
		accountID, primaryID string
	}
	var list []row
	for rows.Next() {
		var r row
		var since, link string
		if err := rows.Scan(&r.ID, &r.accountID, &r.Name, &r.Note, &r.Kind, &since, &r.Passkey, &r.primaryID, &r.PrimaryHost, &link); err != nil {
			rows.Close()
			return nil, err
		}
		if r.Since, err = parseTime(since); err != nil {
			rows.Close()
			return nil, err
		}
		if link != "" {
			if r.LinkExpiresAt, err = parseTime(link); err != nil {
				rows.Close()
				return nil, err
			}
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Helper, 0, len(list))
	for _, r := range list {
		h := r.Helper
		if h.Kind != KindGuest {
			h.Passkey, h.PrimaryHost, h.LinkExpiresAt = false, "", time.Time{}
			out = append(out, h)
			continue
		}
		h.Primary = r.primaryID == r.ID
		if h.Primary {
			h.PrimaryHost = ""
		}
		if h.Devices, err = s.devicesOf(ctx, r.accountID); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
}

// devicesOf returns the valid sessions of a guest, oldest first.
func (s *Service) devicesOf(ctx context.Context, accountID string) ([]Device, error) {
	sessions, err := s.auth.ListSessions(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(sessions))
	for i := len(sessions) - 1; i >= 0; i-- {
		out = append(out, Device{Name: sessions[i].DeviceName, Since: sessions[i].CreatedAt})
	}
	return out, nil
}

func (s *Service) invitesOf(ctx context.Context, memberID string) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, label, expires_at FROM guest_links
		WHERE host_member_id = ? AND account_id IS NULL AND expires_at > ? ORDER BY created_at, id`, memberID, formatTime(s.now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		var in Invite
		var expires string
		if err := rows.Scan(&in.ID, &in.Label, &expires); err != nil {
			return nil, err
		}
		if in.ExpiresAt, err = parseTime(expires); err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

// helperOf returns the relation id of the member of accountID, bound to
// that member: ErrNotFound for a relation of another member.
func helperOf(ctx context.Context, tx *sql.Tx, accountID, id string) (relation, host, error) {
	h, err := hostOf(ctx, tx, accountID)
	if errors.Is(err, ErrNoMember) {
		return relation{}, host{}, ErrNotFound
	}
	if err != nil {
		return relation{}, host{}, err
	}
	if !validUUID(id) {
		return relation{}, host{}, ErrNotFound
	}
	rel := relation{id: id, hostID: h.memberID}
	err = tx.QueryRowContext(ctx, `SELECT helper_account_id FROM helper_relations WHERE id = ? AND host_member_id = ?`, id, h.memberID).Scan(&rel.helperID)
	if errors.Is(err, sql.ErrNoRows) {
		return relation{}, host{}, ErrNotFound
	}
	return rel, h, err
}

// RemoveHelper ends the relation id of the member of accountID ("Zugang
// beenden"): the last host of a guest locks it. ErrNotFound for a
// relation of another member.
func (s *Service) RemoveHelper(ctx context.Context, accountID, id string) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rel, _, err := helperOf(ctx, tx, accountID, id)
		if err != nil {
			return err
		}
		return s.endRelationTx(ctx, tx, user(accountID), rel, ReasonHost, false)
	})
	return wrap("remove helper", err)
}

// Reset is what ResetAccess ended.
type Reset struct {
	Sessions, Passkeys int
}

// ResetAccess ends every session and deletes every passkey and the open
// sign-in link of the guest of relation id ("Zugang zurücksetzen", every
// host): the guest needs a new link from its primary host. The relation
// stays. ErrNotFound for a relation of another member or a member as
// helper.
func (s *Service) ResetAccess(ctx context.Context, accountID, id string) (Reset, error) {
	var out Reset
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rel, h, err := helperOf(ctx, tx, accountID, id)
		if err != nil {
			return err
		}
		var guest bool
		if err := tx.QueryRowContext(ctx, `SELECT kind = 'guest' FROM accounts WHERE id = ?`, rel.helperID).Scan(&guest); err != nil {
			return err
		}
		if !guest {
			return ErrNotFound
		}
		if out.Sessions, out.Passkeys, err = clearAccessTx(ctx, tx, rel.helperID); err != nil {
			return err
		}
		var linkID, linkHost string
		err = tx.QueryRowContext(ctx, `SELECT id, host_member_id FROM guest_links WHERE account_id = ?`, rel.helperID).Scan(&linkID, &linkHost)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			if err := s.revokeLinkTx(ctx, tx, user(accountID), linkHost, linkID, ReasonHost); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, user(accountID), ActionAccessReset, principalTarget(rel.helperID), map[string]string{
			"host": h.memberID, "sessions": strconv.Itoa(out.Sessions), "passkeys": strconv.Itoa(out.Passkeys)})
	})
	return out, wrap("reset access", err)
}

// clearAccessTx deletes every session and passkey of the guest and returns
// how many.
func clearAccessTx(ctx context.Context, tx *sql.Tx, accountID string) (sessions, passkeys int, err error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ?`, accountID)
	if err != nil {
		return 0, 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, err
	}
	res, err = tx.ExecContext(ctx, `DELETE FROM passkeys WHERE account_id = ?`, accountID)
	if err != nil {
		return 0, 0, err
	}
	m, err := res.RowsAffected()
	if err != nil {
		return 0, 0, err
	}
	return int(n), int(m), nil
}

// Host is one host of a helper ("Meine Gastgeber").
type Host struct {
	// ID is the relation; the helper leaves through it.
	ID string
	// Name is the display name of the host's account, "" without one.
	Name  string
	Since time.Time
}

// Hosts returns the hosts of the account accountID, oldest first (the
// first is the primary host of a guest).
func (s *Service) Hosts(ctx context.Context, accountID string) ([]Host, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, coalesce(a.display_name, ''), r.created_at FROM helper_relations r
		LEFT JOIN accounts a ON a.member_id = r.host_member_id
		WHERE r.helper_account_id = ? ORDER BY r.created_at, r.id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("guests: hosts: %w", err)
	}
	defer rows.Close()
	out := []Host{}
	for rows.Next() {
		var h Host
		var since string
		if err := rows.Scan(&h.ID, &h.Name, &since); err != nil {
			return nil, fmt.Errorf("guests: hosts: %w", err)
		}
		if h.Since, err = parseTime(since); err != nil {
			return nil, fmt.Errorf("guests: hosts: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("guests: hosts: %w", err)
	}
	return out, nil
}

// LeaveHost ends the relation id of the helper accountID ("Verlassen"):
// leaving the last host locks a guest. ErrNotFound for a relation of
// another account.
func (s *Service) LeaveHost(ctx context.Context, accountID, id string) error {
	if !validUUID(id) {
		return ErrNotFound
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rel := relation{id: id, helperID: accountID}
		err := tx.QueryRowContext(ctx, `SELECT host_member_id FROM helper_relations WHERE id = ? AND helper_account_id = ?`, id, accountID).Scan(&rel.hostID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return s.endRelationTx(ctx, tx, user(accountID), rel, ReasonHelper, false)
	})
	return wrap("leave host", err)
}

// endHostTx ends every relation of the member memberID as host with
// reason and revokes its open links with linkReason.
func (s *Service) endHostTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason, linkReason string) error {
	rels, err := relationsWhere(ctx, tx, `host_member_id = ?`, memberID)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if err := s.endRelationTx(ctx, tx, by, rel, reason, false); err != nil {
			return err
		}
	}
	return s.revokeHostTx(ctx, tx, by, memberID, linkReason)
}

// relationsWhere returns the relations matching where, oldest first.
func relationsWhere(ctx context.Context, q querier, where string, args ...any) ([]relation, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, host_member_id, helper_account_id FROM helper_relations WHERE `+where+` ORDER BY created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []relation
	for rows.Next() {
		var r relation
		if err := rows.Scan(&r.id, &r.hostID, &r.helperID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MemberErasedTx ends every relation of the member memberID as host
// (reason host_erased) and revokes its links, in the transaction that
// erases the member, before its row goes (members.Service.SetBeforeErase
// and SetBeforeEraseNow). by is the actor of the erasure.
func (s *Service) MemberErasedTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error {
	if err := s.endHostTx(ctx, tx, by, memberID, ReasonHostErased, ReasonHostErased); err != nil {
		return fmt.Errorf("guests: member erased: %w", err)
	}
	return nil
}

// MemberLeavingTx revokes the open links of the member memberID in the
// transaction that records its leaving date (members.Service.SetLeaveTx).
// The relations stay until the member has left.
func (s *Service) MemberLeavingTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error {
	if err := s.revokeHostTx(ctx, tx, by, memberID, ReasonHostLeaving); err != nil {
		return fmt.Errorf("guests: member leaving: %w", err)
	}
	return nil
}

// AccountDeletedTx ends the relations of the account accountID as helper
// (reason account_deleted) in the transaction that deletes it
// (auth.Service.SetBeforeAccountDelete).
func (s *Service) AccountDeletedTx(ctx context.Context, tx *sql.Tx, accountID string) error {
	rels, err := relationsWhere(ctx, tx, `helper_account_id = ?`, accountID)
	if err != nil {
		return fmt.Errorf("guests: account deleted: %w", err)
	}
	for _, rel := range rels {
		if err := s.endRelationTx(ctx, tx, systemActor, rel, ReasonAccountDeleted, true); err != nil {
			return fmt.Errorf("guests: account deleted: %w", err)
		}
	}
	return nil
}

// AccountLockedTx runs in the transaction that locks an account
// (auth.Guests): a member who left ends every relation as host (reason
// host_left) and its open links go (host_leaving); a lock by the
// administration revokes the open links (host_locked). The relations of a
// locked host stay; they work again once it is unlocked.
func (s *Service) AccountLockedTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, reason string) error {
	h, err := hostOf(ctx, tx, accountID)
	if errors.Is(err, ErrNoMember) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("guests: account locked: %w", err)
	}
	if reason == "member_left" {
		err = s.endHostTx(ctx, tx, by, h.memberID, ReasonHostLeft, ReasonHostLeaving)
	} else {
		err = s.revokeHostTx(ctx, tx, by, h.memberID, ReasonHostLocked)
	}
	if err != nil {
		return fmt.Errorf("guests: account locked: %w", err)
	}
	return nil
}

// wrap maps the errors callers tell apart and wraps the rest.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	for _, e := range []error{ErrNotFound, ErrNoMember, ErrMemberLeaving, ErrSelf, ErrExists, ErrNotPrimary, ErrReauthRequired,
		auth.ErrGuestsDisabled, auth.ErrGuestLimit, auth.ErrInvalidToken} {
		if errors.Is(err, e) {
			return e
		}
	}
	var verr *ValidationError
	if errors.As(err, &verr) {
		return verr
	}
	return fmt.Errorf("guests: %s: %w", op, err)
}
