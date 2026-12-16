package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// Locking and deleting accounts. Safety comes before availability: the
// roles of an account go first (in their own transaction, through
// RoleManager), then its sign-in. If the second step fails, an account
// without roles and so without rights is left, and the call can be
// repeated. Migration 0009 backs this with triggers: a locked account gets
// neither a role nor a session, and an account with roles cannot be locked.
//
// When the administration locks an account, its roles are remembered in
// account_locked_roles first, so that unlocking can give them back. Before
// that, RoleManager.MayRemove checks the rules without changing anything, so
// a refused lock (403, 409 last_admin) remembers nothing; should
// RemovePrincipal still refuse, the rows this call added are dropped again.
// The step only adds rows, so a repeated lock after a partial failure keeps
// the list. A lock because the member left remembers nothing.

// Reasons an account is locked (accounts.disabled_reason).
const (
	// DisabledAdmin: locked by the administration; may be unlocked.
	DisabledAdmin = "admin"
	// DisabledMemberLeft: the member has left. The account stays locked
	// and is deleted once the member is erased. For a guest it means
	// "guest without host" (accounts.guest_ended_at): it stays locked and
	// is deleted 7 days after its last relation ended.
	DisabledMemberLeft = "member_left"
)

// Audit actions and reasons of account administration.
const (
	actionAccountLock         = "account.lock"
	actionAccountLockSkipped  = "account.lock_skipped"
	actionAccountUnlock       = "account.unlock"
	actionAccountDelete       = "account.delete"
	actionAccountMemberErased = "account.member_erased"
	actionAccountMemberLink   = "account.member_link"

	reasonAccountDisabled = "account_disabled"
	reasonLastAdmin       = "last_admin"
	reasonMemberErased    = "member_erased"

	// accountsActorID is the system actor of the tasks that lock and
	// delete accounts of members who left or were erased.
	accountsActorID = "accounts"

	// codeMemberLeaving (restore_roles): the member has a leaving date,
	// so the account gets no role back (as roles.CodeMemberLeaving).
	codeMemberLeaving = "member_leaving"

	// maxRestoreRoles limits restore_roles, so the account.unlock entry
	// stays within the size of an audit entry.
	maxRestoreRoles = 16
	// maxAuditValue is the longest audit detail value (audit package).
	maxAuditValue = 128
)

var (
	// ErrAccountDisabled means the account is locked (HTTP 401 at sign-in
	// and recovery; `vos-core recover` asks to unlock it first).
	ErrAccountDisabled = errors.New("auth: account is locked")
	// ErrSelf means the change would lock, unlock or delete the acting
	// account (HTTP 409).
	ErrSelf = errors.New("auth: cannot lock or delete the own account")
	// ErrLastAdmin means the account is the last one holding the admin
	// role, so its roles cannot be withdrawn (HTTP 409). RoleManager
	// returns it for the roles package's own error.
	ErrLastAdmin = errors.New("auth: last administrator account")
)

// RoleManager is what auth needs from the roles of an account
// (roles.Service, adapted in vos-core; package auth does not import package
// roles). Every change is recorded in the audit log by the roles package.
type RoleManager interface {
	// RemovePrincipal withdraws every role of the account. It returns
	// access.ErrForbidden if by may not withdraw one of them and
	// ErrLastAdmin if the account is the last administrator.
	RemovePrincipal(ctx context.Context, by audit.Actor, accountID string) error
	// MayRemove checks the rules of RemovePrincipal without changing
	// anything and returns the same errors.
	MayRemove(ctx context.Context, by audit.Actor, accountID string) error
	// RolesOf returns the ids of the roles assigned to the account itself,
	// not those through the groups of its member.
	RolesOf(ctx context.Context, accountID string) ([]string, error)
	// MayAssign returns access.ErrForbidden if by may not assign one of
	// the roles, without changing anything.
	MayAssign(ctx context.Context, by audit.Actor, roleIDs []string) error
	// AssignAs gives the account the role on behalf of by.
	AssignAs(ctx context.Context, by audit.Actor, accountID, roleID string) error
}

var systemAccounts = audit.Actor{Type: audit.ActorSystem, ID: accountsActorID}

// target finds the account id for an administrative change by the session
// sess: the session must be fresh, the account must exist and must not be
// the session's own. The checks run in this order.
func (s *Service) target(ctx context.Context, sess Session, id string) (Account, error) {
	if err := s.requireFresh(sess); err != nil {
		return Account{}, err
	}
	if !validUUID(id) {
		return Account{}, ErrNotFound
	}
	acc, err := s.Account(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if acc.ID == sess.AccountID {
		return Account{}, ErrSelf
	}
	if s.roles == nil {
		return Account{}, errNoRoles
	}
	return acc, nil
}

var errNoRoles = errors.New("auth: no RoleManager configured")

// Lock locks the account id on behalf of the session sess (reason
// DisabledAdmin): it remembers the account's roles, withdraws them, then
// ends its sessions, deletes its recovery link and records account.lock. A
// locked account is returned unchanged, without an entry. It fails with
// ErrReauthRequired, ErrNotFound, ErrSelf, access.ErrForbidden (a role of
// the account the actor may not withdraw) and ErrLastAdmin.
func (s *Service) Lock(ctx context.Context, sess Session, id string) (Account, error) {
	acc, err := s.target(ctx, sess, id)
	if err != nil {
		return Account{}, err
	}
	acc, err = s.lock(ctx, audit.Actor{Type: audit.ActorUser, ID: sess.AccountID}, acc, DisabledAdmin)
	if err != nil {
		return Account{}, err
	}
	if acc.LockedRoles, err = s.lockedRoles(ctx, acc.ID); err != nil {
		return Account{}, err
	}
	return acc, nil
}

// lock needs s.roles; the callers check it (target, LockLeftMembers).
func (s *Service) lock(ctx context.Context, by audit.Actor, acc Account, reason string) (Account, error) {
	switch {
	case acc.DisabledReason == "":
	case reason == DisabledMemberLeft && acc.DisabledReason == DisabledAdmin:
		return s.markLeft(ctx, by, acc)
	default:
		return acc, nil
	}
	var added []string
	if reason == DisabledAdmin {
		if err := s.roles.MayRemove(ctx, by, acc.ID); err != nil {
			return Account{}, removeErr(err)
		}
	}
	// The open guest links of a host go before its roles, so the audit log
	// names the lock or the leaving as the reason (not the lost right).
	if err := s.revokeHostLinks(ctx, by, acc, reason); err != nil {
		return Account{}, err
	}
	if reason == DisabledAdmin {
		if acc.memberErased {
			// The member is gone: the lock is final and the purge deletes
			// the account, so there is nothing to remember.
			reason = DisabledMemberLeft
		} else {
			var err error
			if added, err = s.rememberRoles(ctx, acc.ID); err != nil {
				return Account{}, err
			}
		}
	}
	if err := s.roles.RemovePrincipal(ctx, by, acc.ID); err != nil {
		err = removeErr(err)
		if errors.Is(err, ErrLastAdmin) || errors.Is(err, access.ErrForbidden) {
			// Refused, nothing withdrawn (roles changed since MayRemove).
			if ferr := s.forgetRoles(ctx, acc.ID, added); ferr != nil {
				return Account{}, errors.Join(err, ferr)
			}
		}
		return Account{}, err
	}
	now := s.now().UTC().Truncate(time.Second)
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		// member_erased_at is only kept on active accounts (migration 0010).
		res, err := tx.ExecContext(ctx, `UPDATE accounts SET disabled_at = ?, disabled_reason = ?, member_erased_at = NULL WHERE id = ? AND disabled_at IS NULL`,
			formatTime(now), reason, acc.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			// Locked or deleted in the meantime.
			return errUnchanged
		}
		res, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ?`, acc.ID)
		if err != nil {
			return err
		}
		ended, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_tokens WHERE account_id = ?`, acc.ID); err != nil {
			return err
		}
		if err := s.guestsLockedTx(ctx, tx, by, acc.ID, reason); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, accountEntry(by, actionAccountLock, acc.ID,
			map[string]string{"reason": reason, "sessions_ended": strconv.FormatInt(ended, 10)}))
		return err
	})
	if errors.Is(err, errUnchanged) {
		return s.Account(ctx, acc.ID)
	}
	if err != nil {
		return Account{}, fmt.Errorf("auth: lock account: %w", err)
	}
	acc.DisabledAt, acc.DisabledReason, acc.memberErased = now, reason, false
	return acc, nil
}

// Reasons of guest.link_revoke when a host's account is locked
// (docs/konzept-gastkonten.md, section 9).
const (
	revokeHostLocked  = "host_locked"
	revokeHostLeaving = "host_leaving"
)

// revokeHostLinks revokes the open guest links of the member of acc before
// a lock with reason (Guests.RevokeHostLinks).
func (s *Service) revokeHostLinks(ctx context.Context, by audit.Actor, acc Account, reason string) error {
	if s.guests == nil || acc.MemberID == "" {
		return nil
	}
	why := revokeHostLocked
	if reason == DisabledMemberLeft {
		why = revokeHostLeaving
	}
	if err := s.guests.RevokeHostLinks(ctx, by, acc.ID, why); err != nil {
		return fmt.Errorf("auth: lock account: guest links: %w", err)
	}
	return nil
}

// guestsLockedTx runs Guests.AccountLockedTx in the transaction of a lock.
func (s *Service) guestsLockedTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, reason string) error {
	if s.guests == nil {
		return nil
	}
	return s.guests.AccountLockedTx(ctx, tx, by, accountID, reason)
}

// removeErr maps the last-admin error of RoleManager to ErrLastAdmin.
func removeErr(err error) error {
	if errors.Is(err, ErrLastAdmin) {
		return ErrLastAdmin
	}
	return err
}

// rememberRoles adds the current roles of the account to
// account_locked_roles and returns those it added. It never deletes rows
// that were there before: after a partial failure the roles are gone
// already, and a repeated lock keeps the list.
func (s *Service) rememberRoles(ctx context.Context, accountID string) ([]string, error) {
	held, err := s.roles.RolesOf(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("auth: lock account: roles: %w", err)
	}
	if len(held) == 0 {
		return nil, nil
	}
	var added []string
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		for _, r := range held {
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO account_locked_roles (account_id, role_id) VALUES (?, ?)`, accountID, r)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil {
				return err
			} else if n > 0 {
				added = append(added, r)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("auth: lock account: remember roles: %w", err)
	}
	return added, nil
}

// forgetRoles drops the remembered roles of an active account that a
// refused lock had just added.
func (s *Service) forgetRoles(ctx context.Context, accountID string, roles []string) error {
	if len(roles) == 0 {
		return nil
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		for _, r := range roles {
			if _, err := tx.ExecContext(ctx, `DELETE FROM account_locked_roles WHERE account_id = ? AND role_id = ?
				AND EXISTS (SELECT 1 FROM accounts WHERE id = ? AND disabled_at IS NULL)`, accountID, r, accountID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("auth: lock account: forget roles: %w", err)
	}
	return nil
}

// markLeft turns a lock by the administration into one because the member
// left: the account can no longer be unlocked, and the remembered roles
// are dropped, since the roles end for good with leaving.
func (s *Service) markLeft(ctx context.Context, by audit.Actor, acc Account) (Account, error) {
	if err := s.revokeHostLinks(ctx, by, acc, DisabledMemberLeft); err != nil {
		return Account{}, err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE accounts SET disabled_reason = ? WHERE id = ? AND disabled_reason = ?`,
			DisabledMemberLeft, acc.ID, DisabledAdmin)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return errUnchanged
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM account_locked_roles WHERE account_id = ?`, acc.ID); err != nil {
			return err
		}
		if err := s.guestsLockedTx(ctx, tx, by, acc.ID, DisabledMemberLeft); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, accountEntry(by, actionAccountLock, acc.ID,
			map[string]string{"reason": DisabledMemberLeft, "sessions_ended": "0"}))
		return err
	})
	if errors.Is(err, errUnchanged) {
		return s.Account(ctx, acc.ID)
	}
	if err != nil {
		return Account{}, fmt.Errorf("auth: lock account: %w", err)
	}
	acc.DisabledReason = DisabledMemberLeft
	return acc, nil
}

// errUnchanged ends a transaction that found nothing to change.
var errUnchanged = errors.New("unchanged")

// lockedRoles returns the remembered roles of an account, sorted.
func (s *Service) lockedRoles(ctx context.Context, accountID string) ([]string, error) {
	all, err := s.allLockedRoles(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if all[accountID] == nil {
		return []string{}, nil
	}
	return all[accountID], nil
}

// allLockedRoles returns the remembered roles per account, of one account
// if accountID is set.
func (s *Service) allLockedRoles(ctx context.Context, accountID string) (map[string][]string, error) {
	q, args := `SELECT account_id, role_id FROM account_locked_roles`, []any{}
	if accountID != "" {
		q += ` WHERE account_id = ?`
		args = append(args, accountID)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY account_id, role_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("auth: locked roles: %w", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var acc, role string
		if err := rows.Scan(&acc, &role); err != nil {
			return nil, fmt.Errorf("auth: locked roles: %w", err)
		}
		out[acc] = append(out[acc], role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: locked roles: %w", err)
	}
	return out, nil
}

// Unlock unlocks the account id on behalf of the session sess and gives it
// those of its remembered roles listed in restore back, assigned as the
// session's account. In this order it (1) checks that every role in
// restore is remembered (a ValidationError with restore_roles=not_locked
// otherwise) and may be assigned by the actor (access.ErrForbidden; the
// account stays locked), (2) unlocks the account and records
// account.unlock with the requested roles, (3) assigns the roles and (4)
// forgets the remembered roles. If (3) fails, the account is active with
// fewer rights than requested, the list stays and the error is returned.
// If the member has a leaving date in the future, restore must be empty
// (a ValidationError with restore_roles=member_leaving after the rights
// check, the account stays locked): its roles would end on that day
// without a further check (migration 0026). An active account is returned unchanged, without an entry. An account
// locked because its member left, or whose member has left, stays locked
// (ErrMemberLeft); a guest without host stays locked as well
// (ErrGuestWithoutHost). It fails like Lock with ErrReauthRequired,
// ErrNotFound and ErrSelf.
func (s *Service) Unlock(ctx context.Context, sess Session, id string, restore []string) (Account, error) {
	restore = slices.Clone(restore)
	slices.Sort(restore)
	restore = slices.Compact(restore)
	acc, err := s.target(ctx, sess, id)
	if err != nil {
		return Account{}, err
	}
	if len(restore) > maxRestoreRoles {
		return Account{}, &ValidationError{Fields: map[string]string{"restore_roles": "too_many"}}
	}
	if acc.Guest() {
		// member_left of a guest means "guest without host": it stays locked
		// and goes 7 days after its last relation.
		hosted, err := s.hasHost(ctx, acc.ID)
		if err != nil {
			return Account{}, fmt.Errorf("auth: unlock account: %w", err)
		}
		if !hosted {
			return Account{}, ErrGuestWithoutHost
		}
	}
	if acc.DisabledReason == DisabledMemberLeft {
		return Account{}, ErrMemberLeft
	}
	var leaving bool
	if acc.MemberID != "" {
		leftOn, err := s.memberLeftOn(ctx, acc.MemberID)
		if err != nil {
			return Account{}, fmt.Errorf("auth: unlock account: %w", err)
		}
		if s.hasLeft(leftOn) {
			return Account{}, ErrMemberLeft
		}
		leaving = leftOn.Valid
	}
	locked, err := s.lockedRoles(ctx, acc.ID)
	if err != nil {
		return Account{}, err
	}
	for _, r := range restore {
		if !slices.Contains(locked, r) {
			return Account{}, &ValidationError{Fields: map[string]string{"restore_roles": "not_locked"}}
		}
	}
	if acc.DisabledReason == "" {
		acc.LockedRoles = []string{}
		return acc, nil
	}
	by := audit.Actor{Type: audit.ActorUser, ID: sess.AccountID}
	if err := s.roles.MayAssign(ctx, by, restore); err != nil {
		return Account{}, err
	}
	if leaving && len(restore) > 0 {
		return Account{}, &ValidationError{Fields: map[string]string{"restore_roles": codeMemberLeaving}}
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		// Active again, the account holds the roles of its member's groups.
		if err := s.checkGroupRoles(ctx, tx, by, acc.MemberID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE accounts SET disabled_at = NULL, disabled_reason = NULL WHERE id = ? AND disabled_reason = ?`,
			acc.ID, DisabledAdmin)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return errUnchanged
		}
		_, err = s.log.AppendTx(ctx, tx, accountEntry(by, actionAccountUnlock, acc.ID, rolesDetails(restore)))
		return err
	})
	if errors.Is(err, errUnchanged) {
		acc, err := s.Account(ctx, acc.ID)
		if err == nil && acc.DisabledReason == DisabledMemberLeft {
			return Account{}, ErrMemberLeft
		}
		if err == nil {
			acc.LockedRoles = []string{}
			if acc.Disabled() {
				acc.LockedRoles, err = s.lockedRoles(ctx, acc.ID)
			}
		}
		return acc, err
	}
	if errors.Is(err, access.ErrForbidden) {
		return Account{}, err
	}
	if err != nil {
		return Account{}, fmt.Errorf("auth: unlock account: %w", err)
	}
	for _, r := range restore {
		if err := s.roles.AssignAs(ctx, by, acc.ID, r); err != nil {
			return Account{}, fmt.Errorf("auth: unlock account: restore role: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM account_locked_roles WHERE account_id = ?`, acc.ID); err != nil {
		return Account{}, fmt.Errorf("auth: unlock account: forget roles: %w", err)
	}
	acc.DisabledAt, acc.DisabledReason, acc.LockedRoles = time.Time{}, "", []string{}
	return acc, nil
}

// hasHost reports whether the guest accountID has a relation to a member
// (helper_relations, package guests).
func (s *Service) hasHost(ctx context.Context, accountID string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM helper_relations WHERE helper_account_id = ?)`, accountID).Scan(&ok)
	return ok, err
}

// memberLeftOn returns the leaving date of the member, invalid without one
// or for an unknown member. It reads only left_on of members.
func (s *Service) memberLeftOn(ctx context.Context, memberID string) (sql.NullString, error) {
	var leftOn sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT left_on FROM members WHERE id = ?`, memberID).Scan(&leftOn)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullString{}, nil
	}
	return leftOn, err
}

// rolesDetails lists role ids for an audit entry: "roles" holds as many
// comma-separated ids as fit into one value, "roles_2" and on the rest.
func rolesDetails(ids []string) map[string]string {
	d := map[string]string{"roles": ""}
	key, n := "roles", 1
	for _, id := range ids {
		v := d[key]
		if v != "" && utf8.RuneCountInString(v)+1+utf8.RuneCountInString(id) > maxAuditValue {
			n++
			key = "roles_" + strconv.Itoa(n)
			v = ""
		}
		if v != "" {
			v += ","
		}
		d[key] = v + id
	}
	if d["roles"] == "" {
		return nil
	}
	return d
}

// DeleteAccount deletes the account id on behalf of the session sess: it
// withdraws all roles of the account, deletes the account with its
// passkeys, TOTP, sessions, recovery link and remembered roles (by
// cascade) and records account.delete. The hook set with
// SetBeforeAccountDelete runs in the same transaction (vos-core queues the
// erasure of the account's data in the modules and the WAL checkpoint).
// Its member, if any, can be invited again. It fails like Lock.
func (s *Service) DeleteAccount(ctx context.Context, sess Session, id string) error {
	acc, err := s.target(ctx, sess, id)
	if err != nil {
		return err
	}
	// The administration deleting an account, even one of an active
	// member, erases its data in the modules as well: with the account
	// goes the pairwise subject, so nobody could reach that data later.
	// The hook of SetBeforeAccountDelete does that for every reason.
	return s.deleteAccount(ctx, audit.Actor{Type: audit.ActorUser, ID: sess.AccountID}, acc.ID, DisabledAdmin)
}

// deleteAccount withdraws the roles of the account id on behalf of by,
// then deletes it with the hook of SetBeforeAccountDelete and records
// account.delete with reason. It returns ErrLastAdmin,
// access.ErrForbidden and ErrNotFound. It needs s.roles.
func (s *Service) deleteAccount(ctx context.Context, by audit.Actor, id, reason string) error {
	if err := s.roles.RemovePrincipal(ctx, by, id); err != nil {
		return removeErr(err)
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.beforeDeleteTx(ctx, tx, id, reason); err != nil {
			return err
		}
		return s.deleteAccountTx(ctx, tx, by, id, reason)
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("auth: delete account: %w", err)
	}
	return nil
}

// DeleteAccountAs deletes the account id as the system actor by, with
// reason, like DeleteAccount but without a session: vos-core erases again
// after a restore what the replaced database had deleted. The last account
// holding admin stays (ErrLastAdmin); ErrNotFound if there is none.
func (s *Service) DeleteAccountAs(ctx context.Context, by audit.Actor, id, reason string) error {
	if by.Type != audit.ActorSystem {
		return errors.New("auth: delete account as: only the system")
	}
	if !validUUID(id) {
		return ErrNotFound
	}
	if s.roles == nil {
		return errNoRoles
	}
	if _, err := s.Account(ctx, id); err != nil {
		return err
	}
	return s.deleteAccount(ctx, by, id, reason)
}

// WithdrawMemberAccount prepares the erasure of the member memberID on
// behalf of by (members.Service.SetPrepareEraseNow): if the member has an
// account, it checks the rules of DeleteAccount and withdraws the
// account's roles. It returns ErrSelf for the actor's own account,
// access.ErrForbidden for a role by may not withdraw (held or, for a
// locked account, remembered) and ErrLastAdmin for
// the last account holding admin, in each case without changing anything.
// A member without account passes. The fresh session is the caller's
// check. DeleteMemberAccountTx then deletes the account.
func (s *Service) WithdrawMemberAccount(ctx context.Context, by audit.Actor, memberID string) error {
	acc, err := s.AccountOfMember(ctx, memberID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if by.Type == audit.ActorUser && by.ID == acc.ID {
		return ErrSelf
	}
	if s.roles == nil {
		return errNoRoles
	}
	if err := s.roles.MayRemove(ctx, by, acc.ID); err != nil {
		return removeErr(err)
	}
	if by.Type != audit.ActorSystem {
		// A locked account keeps its roles only as remembered roles,
		// which MayRemove does not see; erasing drops them for good.
		locked, err := s.lockedRoles(ctx, acc.ID)
		if err != nil {
			return err
		}
		if len(locked) > 0 {
			if err := s.roles.MayAssign(ctx, by, locked); err != nil {
				return err
			}
		}
	}
	if err := s.roles.RemovePrincipal(ctx, by, acc.ID); err != nil {
		return removeErr(err)
	}
	return nil
}

// DeleteMemberAccountTx deletes the account of the member memberID, if it
// has one, in tx, the transaction that erases the member: it runs the hook
// of SetBeforeAccountDelete and records account.delete with reason and by
// as actor. WithdrawMemberAccount must have withdrawn its roles before.
func (s *Service) DeleteMemberAccountTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) error {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE member_id = ?`, memberID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("auth: delete member account: %w", err)
	}
	if err := s.beforeDeleteTx(ctx, tx, id, reason); err != nil {
		return err
	}
	if err := s.deleteAccountTx(ctx, tx, by, id, reason); err != nil {
		return fmt.Errorf("auth: delete member account: %w", err)
	}
	return nil
}

// SetBeforeAccountDelete sets a hook that runs in the transaction of every
// final deletion of an account (DeleteAccount, DeleteAccountAs,
// DeleteMemberAccountTx, and PurgeExpired for the accounts of erased
// members) before the row is deleted, with the reason
// of the account.delete entry. An error keeps the account and writes no
// entry. Call it before the service is used.
func (s *Service) SetBeforeAccountDelete(hook func(ctx context.Context, tx *sql.Tx, accountID, reason string) error) {
	s.beforeDelete = hook
}

// beforeDeleteTx runs the hook set with SetBeforeAccountDelete, if any.
func (s *Service) beforeDeleteTx(ctx context.Context, tx *sql.Tx, id, reason string) error {
	if s.beforeDelete == nil {
		return nil
	}
	if err := s.beforeDelete(ctx, tx, id, reason); err != nil {
		return fmt.Errorf("before delete: %w", err)
	}
	return nil
}

// deleteAccountTx deletes the account and records account.delete with
// reason in tx. It returns ErrNotFound if there is no account id.
func (s *Service) deleteAccountTx(ctx context.Context, tx *sql.Tx, by audit.Actor, id, reason string) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	_, err = s.log.AppendTx(ctx, tx, accountEntry(by, actionAccountDelete, id, map[string]string{"reason": reason}))
	return err
}

// LockLeftMembers locks every account whose member has left by today
// (left_on <= today in the server's time zone, as in
// members.Service.Status), as system/accounts with reason
// DisabledMemberLeft, and returns how many. Active accounts whose member
// was erased (see MemberErasedTx) are locked the same way; the lock clears
// member_erased_at, and the next PurgeExpired deletes them. An account the
// administration had locked already is marked as locked because the member
// left. A guest never belongs to a member and is left out; it is locked
// with member_left when its last relation ends (package guests). The last
// account holding admin stays active: account.lock_skipped with
// reason last_admin is recorded and the next run tries again. It reads only
// id and left_on of members. An error with one account does not stop the
// others; all errors are joined.
func (s *Service) LockLeftMembers(ctx context.Context) (int, error) {
	if s.roles == nil {
		return 0, errNoRoles
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id FROM accounts a LEFT JOIN members m ON m.id = a.member_id
		 WHERE a.kind = 'regular' AND (a.disabled_reason IS NULL OR a.disabled_reason = ?)
		   AND ((m.left_on IS NOT NULL AND m.left_on <= ?) OR (a.disabled_at IS NULL AND a.member_erased_at IS NOT NULL))
		 ORDER BY a.created_at, a.id`,
		DisabledAdmin, s.now().Format(time.DateOnly))
	if err != nil {
		return 0, fmt.Errorf("auth: lock left members: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, fmt.Errorf("auth: lock left members: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("auth: lock left members: %w", err)
	}
	var locked, skipped int
	var errs []error
	for _, id := range ids {
		acc, err := s.Account(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err == nil {
			_, err = s.lock(ctx, systemAccounts, acc, DisabledMemberLeft)
		}
		switch {
		case err == nil:
			locked++
		case errors.Is(err, ErrLastAdmin):
			skipped++
			if _, err := s.log.Append(ctx, accountEntry(systemAccounts, actionAccountLockSkipped, id, map[string]string{"reason": reasonLastAdmin})); err != nil {
				errs = append(errs, fmt.Errorf("auth: lock left members: %w", err))
			}
		default:
			errs = append(errs, fmt.Errorf("auth: lock left members: %w", err))
		}
	}
	if skipped > 0 {
		// No account ID: the log is no place for who left.
		slog.WarnContext(ctx, "auth: the last account holding admin belongs to a member who has left and stays active; give admin to another account", "skipped", skipped)
	}
	if locked > 0 || len(errs) > 0 {
		slog.InfoContext(ctx, "auth: accounts of members who left locked", "locked", locked, "failed", len(errs))
	}
	return locked, errors.Join(errs...)
}

// MemberErasedTx marks the active account of the member memberID, if
// there is one, as having lost its member: it sets member_erased_at and
// records account.member_erased (reason last_admin) in tx. Only the last
// account holding admin stays active after its member left (see
// LockLeftMembers), so that is the reason. A locked account is left as it
// is; PurgeExpired deletes it once the erasure has set member_id to NULL.
// vos-core runs it from members.Service.PurgeExpired before the member's
// row is deleted (members.Service.SetBeforeErase).
func (s *Service) MemberErasedTx(ctx context.Context, tx *sql.Tx, memberID string) error {
	var id string
	err := tx.QueryRowContext(ctx, `UPDATE accounts SET member_erased_at = ?
		WHERE member_id = ? AND disabled_at IS NULL RETURNING id`,
		formatTime(s.now()), memberID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("auth: member erased: %w", err)
	}
	if _, err := s.log.AppendTx(ctx, tx, accountEntry(systemAccounts, actionAccountMemberErased, id,
		map[string]string{"reason": reasonLastAdmin})); err != nil {
		return fmt.Errorf("auth: member erased: %w", err)
	}
	return nil
}

// ErrMemberLinked means LinkMemberTx found no account to bind: it belongs
// to a member already, is locked, lost its member, is a guest or is gone.
var ErrMemberLinked = errors.New("auth: the account has a member already")

// LinkMemberTx binds the active account accountID without a member to
// the member memberID in tx and records account.member_link with the
// member's ID (no names). It returns ErrMemberLinked if the account has a
// member, is locked, its member was erased or it is a guest (which never
// belongs to a member, migration 0042), and access.ErrForbidden if the
// member reaches a role through groups that by may not assign. vos-core runs it from
// members.Service.CreateSelf (SetLinkAccount), in the transaction that
// creates the member.
func (s *Service) LinkMemberTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, memberID string) error {
	res, err := tx.ExecContext(ctx, `UPDATE accounts SET member_id = ?
		WHERE id = ? AND member_id IS NULL AND disabled_at IS NULL AND member_erased_at IS NULL AND kind = 'regular'`,
		memberID, accountID)
	if err != nil {
		return fmt.Errorf("auth: link member: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("auth: link member: %w", err)
	} else if n == 0 {
		return ErrMemberLinked
	}
	if err := s.checkGroupRoles(ctx, tx, by, memberID); err != nil {
		return err
	}
	if _, err := s.log.AppendTx(ctx, tx, accountEntry(by, actionAccountMemberLink, accountID,
		map[string]string{"member": memberID})); err != nil {
		return fmt.Errorf("auth: link member: %w", err)
	}
	return nil
}

func accountEntry(by audit.Actor, action, accountID string, details map[string]string) audit.Entry {
	return audit.Entry{
		Actor:   by,
		Action:  action,
		Target:  audit.Target{Type: targetType, ID: accountID},
		Details: details,
	}
}
