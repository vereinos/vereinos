package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// Invitations give a member an account of their own: the administration
// creates a one-time link, and whoever redeems it gets an account with a
// passkey, linked to the member and without a role of its own. The account
// holds the roles bound to the member's groups at once, so creating and
// redeeming check them against the inviting account (SetGroupRoleCheck).
// Auth reads only id and left_on of members and does not import package
// members.

const (
	// InviteTTL is how long an invitation link is valid.
	InviteTTL = 7 * 24 * time.Hour
	// InvitePath is the page of the web UI that redeems an invitation; the
	// token follows in the fragment, so it reaches neither server logs nor
	// a Referer header.
	InvitePath = "/einladung"

	actionInviteCreate  = "invite.create"
	actionInviteRevoke  = "invite.revoke"
	actionAccountCreate = "account.create"

	// memberTargetType is the audit target type of package members.
	memberTargetType = "member"
)

// GroupRoleCheck fails with access.ErrForbidden unless by may assign every
// role the member memberID reaches through groups (rolereach.Checker,
// wired in vos-core). It runs in tx, the writing transaction.
type GroupRoleCheck func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error

// SetGroupRoleCheck sets the check of the roles a member reaches through
// groups, run when an invitation is created or redeemed (against the
// inviting account), an account is unlocked or bound to a member. Without
// it, nothing is checked. Call it before the service is used.
func (s *Service) SetGroupRoleCheck(check GroupRoleCheck) { s.groupRoles = check }

// checkGroupRoles runs the check of SetGroupRoleCheck, if any.
func (s *Service) checkGroupRoles(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error {
	if s.groupRoles == nil || memberID == "" {
		return nil
	}
	return s.groupRoles(ctx, tx, by, memberID)
}

var (
	// ErrInviteRightsChanged means the member of an invitation reaches a
	// role through groups that the inviting account may not assign (any
	// more), or that account is gone (HTTP 409 invite_rights_changed). No
	// account is created; a new invitation is needed.
	ErrInviteRightsChanged = errors.New("auth: the invitation would give roles its creator may not assign")
	// ErrMemberLeft means the member has left, so it gets no invitation
	// (HTTP 409).
	ErrMemberLeft = errors.New("auth: member has left")
	// ErrHasAccount means the member has an account already (HTTP 409).
	ErrHasAccount = errors.New("auth: member has an account")
)

// Invite is an open invitation, without its token.
type Invite struct {
	ID        string
	MemberID  string
	CreatedAt time.Time
	ExpiresAt time.Time
	// Roles are the roles the new account gets on redemption.
	Roles []InviteRole
}

// IssuedInvite is a new invitation with its link and the link as QR code.
// The link holds the token; it is handed out only this once.
type IssuedInvite struct {
	Invite
	Link string
	QR   QR
}

// Accounts returns all accounts with their remembered roles and, for
// guests, the number of hosts, oldest first.
func (s *Service) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.db.QueryContext(ctx, selectAccount+` ORDER BY created_at, rowid`)
	if err != nil {
		return nil, fmt.Errorf("auth: list accounts: %w", err)
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("auth: list accounts: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list accounts: %w", err)
	}
	locked, err := s.allLockedRoles(ctx, "")
	if err != nil {
		return nil, err
	}
	hosts, err := s.hostCounts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].HostCount = hosts[out[i].ID]
		// An active account shows none: rows left by a partial failure of
		// a lock wait for the repeated lock.
		out[i].LockedRoles = []string{}
		if out[i].Disabled() && locked[out[i].ID] != nil {
			out[i].LockedRoles = locked[out[i].ID]
		}
	}
	return out, nil
}

// hostCounts returns the number of hosts per guest that has one
// (helper_relations, package guests).
func (s *Service) hostCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.helper_account_id, COUNT(*) FROM helper_relations r
		JOIN accounts a ON a.id = r.helper_account_id WHERE a.kind = 'guest' GROUP BY r.helper_account_id`)
	if err != nil {
		return nil, fmt.Errorf("auth: host counts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("auth: host counts: %w", err)
		}
		out[id] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: host counts: %w", err)
	}
	return out, nil
}

// ListInvites returns the invitations that are still valid, oldest first.
func (s *Service) ListInvites(ctx context.Context) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, member_id, created_at, expires_at FROM invitations WHERE expires_at > ? ORDER BY created_at, rowid`,
		formatTime(s.now()))
	if err != nil {
		return nil, fmt.Errorf("auth: list invites: %w", err)
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		var in Invite
		var created, expires string
		if err := rows.Scan(&in.ID, &in.MemberID, &created, &expires); err != nil {
			return nil, fmt.Errorf("auth: list invites: %w", err)
		}
		if in.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("auth: list invites: created_at: %w", err)
		}
		if in.ExpiresAt, err = time.Parse(time.RFC3339, expires); err != nil {
			return nil, fmt.Errorf("auth: list invites: expires_at: %w", err)
		}
		out = append(out, in)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list invites: %w", err)
	}
	rows.Close()
	roles, err := openInviteRoles(ctx, s.db, s.now())
	if err != nil {
		return nil, fmt.Errorf("auth: list invites: roles: %w", err)
	}
	for i := range out {
		if r, ok := roles[out[i].ID]; ok {
			out[i].Roles = r
		} else {
			out[i].Roles = []InviteRole{}
		}
	}
	return out, nil
}

// CreateInvite creates an invitation for a member, valid for InviteTTL,
// and returns it with its link under the public URL. The session sess of
// the inviting account must be fresh: the link creates a lasting way in.
// An open invitation of the same member is replaced (audit invite.revoke
// with reason=replaced). It fails with a ValidationError for a malformed
// or unknown member, ErrMemberLeft, ErrHasAccount and access.ErrForbidden
// if the member reaches a role through groups the inviting account may not
// assign.
func (s *Service) CreateInvite(ctx context.Context, sess Session, memberID string) (IssuedInvite, error) {
	return s.CreateInviteWithRoles(ctx, sess, memberID, nil)
}

// CreateInviteWithRoles is CreateInvite for an invitation that gives the
// new account roles (at most MaxInviteRoles). The inviting account must be
// allowed to assign each of them now (InviteRoles.CheckTx, else
// access.ErrForbidden or a ValidationError for field roles); the caller
// checks access.RolesWrite. Without roles it is CreateInvite.
func (s *Service) CreateInviteWithRoles(ctx context.Context, sess Session, memberID string, roles []InviteRole) (IssuedInvite, error) {
	roles, err := normInviteRoles(roles)
	if err != nil {
		return IssuedInvite{}, err
	}
	switch {
	case memberID == "":
		return IssuedInvite{}, &ValidationError{Fields: map[string]string{"member_id": "required"}}
	case !validUUID(memberID):
		return IssuedInvite{}, &ValidationError{Fields: map[string]string{"member_id": "invalid"}}
	}
	if err := s.requireFresh(sess); err != nil {
		return IssuedInvite{}, err
	}
	var raw [tokenBytes]byte
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	hash := sha256.Sum256(raw[:])
	now := s.now().UTC().Truncate(time.Second)
	in := Invite{ID: newID(), MemberID: memberID, CreatedAt: now, ExpiresAt: now.Add(InviteTTL), Roles: roles}
	by := audit.Actor{Type: audit.ActorUser, ID: sess.AccountID}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.checkMember(ctx, tx, memberID); err != nil {
			return err
		}
		if err := s.checkGroupRoles(ctx, tx, by, memberID); err != nil {
			return err
		}
		if err := s.checkInviteRoles(ctx, tx, by, roles); err != nil {
			return err
		}
		var old string
		var expires string
		err := tx.QueryRowContext(ctx, `SELECT id, expires_at FROM invitations WHERE member_id = ?`, memberID).Scan(&old, &expires)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE id = ?`, old); err != nil {
				return err
			}
			// An expired invitation goes silently, as the purge would take it.
			if expires > formatTime(now) {
				if err := s.recordInvite(ctx, tx, by, actionInviteRevoke, memberID, old, "replaced"); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at, invited_by) VALUES (?, ?, ?, ?, ?, ?)`,
			in.ID, hash[:], memberID, formatTime(in.CreatedAt), formatTime(in.ExpiresAt), sess.AccountID); err != nil {
			return err
		}
		if err := storeInviteRoles(ctx, tx, in.ID, roles); err != nil {
			return err
		}
		return s.recordInviteRoles(ctx, tx, by, actionInviteCreate, memberID, in.ID, "", roles)
	})
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		return IssuedInvite{}, verr
	case errors.Is(err, ErrMemberLeft), errors.Is(err, ErrHasAccount), errors.Is(err, access.ErrForbidden):
		return IssuedInvite{}, err
	case err != nil:
		return IssuedInvite{}, fmt.Errorf("auth: create invite: %w", err)
	}
	link := strings.TrimSuffix(s.origin, "/") + InvitePath + "#" + base64.RawURLEncoding.EncodeToString(raw[:])
	code, err := qrCode(link)
	if err != nil {
		return IssuedInvite{}, fmt.Errorf("auth: invite qr code: %w", err)
	}
	return IssuedInvite{Invite: in, Link: link, QR: code}, nil
}

// checkMember fails unless the member exists, has not left by today and
// has no account.
func (s *Service) checkMember(ctx context.Context, q querier, memberID string) error {
	var leftOn sql.NullString
	err := q.QueryRowContext(ctx, `SELECT left_on FROM members WHERE id = ?`, memberID).Scan(&leftOn)
	if errors.Is(err, sql.ErrNoRows) {
		return &ValidationError{Fields: map[string]string{"member_id": "unknown_member"}}
	}
	if err != nil {
		return err
	}
	if s.hasLeft(leftOn) {
		return ErrMemberLeft
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE member_id = ?)`, memberID).Scan(&n); err != nil {
		return err
	}
	if n == 1 {
		return ErrHasAccount
	}
	return nil
}

// hasLeft applies the rule of members.Service.Status: a member has left
// from the leaving date on, in the server's time zone.
func (s *Service) hasLeft(leftOn sql.NullString) bool {
	return leftOn.Valid && leftOn.String <= s.now().Format(time.DateOnly)
}

// RevokeInvite deletes a valid invitation; its link stops working. by is
// the revoking account. An unknown or expired invitation is ErrNotFound.
func (s *Service) RevokeInvite(ctx context.Context, by, id string) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var memberID string
		err := tx.QueryRowContext(ctx, `SELECT member_id FROM invitations WHERE id = ? AND expires_at > ?`, id, formatTime(s.now())).Scan(&memberID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE id = ?`, id); err != nil {
			return err
		}
		return s.recordInvite(ctx, tx, audit.Actor{Type: audit.ActorUser, ID: by}, actionInviteRevoke, memberID, id, "")
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("auth: revoke invite: %w", err)
	}
	return nil
}

func (s *Service) recordInvite(ctx context.Context, tx *sql.Tx, by audit.Actor, action, memberID, inviteID, reason string) error {
	return s.recordInviteRoles(ctx, tx, by, action, memberID, inviteID, reason, nil)
}

// recordInviteRoles is recordInvite with the detail roles (ids only) if
// there are any.
func (s *Service) recordInviteRoles(ctx context.Context, tx *sql.Tx, by audit.Actor, action, memberID, inviteID, reason string, roles []InviteRole) error {
	details := map[string]string{"invite": inviteID}
	if reason != "" {
		details["reason"] = reason
	}
	if len(roles) > 0 {
		details["roles"] = inviteRolesDetail(roles)
	}
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{
		Actor:   by,
		Action:  action,
		Target:  audit.Target{Type: memberTargetType, ID: memberID},
		Details: details,
	})
	return err
}

// InviteBegin checks an invitation token and the chosen display name and
// starts the registration of the new account's passkey. The token stays
// valid until InviteFinish. A token that is unknown, expired, used,
// revoked, or whose member has left or has an account is ErrInvalidToken.
func (s *Service) InviteBegin(ctx context.Context, token, displayName string) (Begin, error) {
	hash, ok := hashToken(token)
	if !ok {
		return Begin{}, ErrInvalidToken
	}
	var memberID string
	var leftOn sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT i.member_id, m.left_on FROM invitations i JOIN members m ON m.id = i.member_id
		 WHERE i.token_hash = ? AND i.expires_at > ?
		   AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.member_id = i.member_id)`,
		hash[:], formatTime(s.now())).Scan(&memberID, &leftOn)
	if errors.Is(err, sql.ErrNoRows) {
		return Begin{}, ErrInvalidToken
	}
	if err != nil {
		return Begin{}, fmt.Errorf("auth: invite: %w", err)
	}
	if s.hasLeft(leftOn) {
		return Begin{}, ErrInvalidToken
	}
	name, verr := checkDisplayName(displayName)
	if verr != nil {
		return Begin{}, verr
	}
	acc := Account{ID: newID(), DisplayName: name}
	return s.beginRegistration(acc, nil, ceremony{kind: kindInvite, accountID: acc.ID, displayName: name, tokenHash: hash})
}

// InviteFinish verifies the new passkey and, in one transaction, uses up
// the invitation, checks that its member still exists and has not left,
// creates the account linked to the member, stores the passkey and signs
// the account in with a fresh session. The account gets no role of its
// own besides those of the invitation (InviteRoles.GrantTx). If the member
// reaches a role through groups, or the invitation gives a role, that the
// inviting account may not assign (any more), or that account is gone, it
// fails with ErrInviteRightsChanged and creates nothing: groups and rights
// may have changed since the invitation. Of two parallel calls with the
// same token only one creates an account.
func (s *Service) InviteFinish(ctx context.Context, ceremonyID string, credential json.RawMessage) (SignIn, error) {
	c, ok := s.ceremonies.take(ceremonyID, kindInvite, s.now())
	if !ok {
		return SignIn{}, ErrCeremony
	}
	now := s.now().UTC().Truncate(time.Second)
	acc := Account{ID: c.accountID, DisplayName: c.displayName, CreatedAt: now, Kind: KindRegular}
	cred, err := s.createCredential(acc, c, credential)
	if err != nil {
		return SignIn{}, err
	}
	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		var inviteID string
		var invitedBy sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT id, member_id, invited_by FROM invitations WHERE token_hash = ? AND expires_at > ?`,
			c.tokenHash[:], formatTime(now)).Scan(&inviteID, &acc.MemberID, &invitedBy)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		// Read before the invitation goes: deleting it deletes its roles.
		roles, err := inviteRolesOf(ctx, tx, inviteID)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE id = ?`, inviteID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrInvalidToken
		}
		var verr *ValidationError
		if err := s.checkMember(ctx, tx, acc.MemberID); errors.As(err, &verr) || errors.Is(err, ErrMemberLeft) || errors.Is(err, ErrHasAccount) {
			return ErrInvalidToken
		} else if err != nil {
			return err
		}
		// Without an inviting account (deleted, or an invitation from before
		// migration 0044) the actor has no id and may assign no role.
		inviter := audit.Actor{Type: audit.ActorUser, ID: invitedBy.String}
		if err := s.checkGroupRoles(ctx, tx, inviter, acc.MemberID); errors.Is(err, access.ErrForbidden) {
			return ErrInviteRightsChanged
		} else if err != nil {
			return err
		}
		if exists, err := passkeyExists(ctx, tx, cred.ID); err != nil {
			return err
		} else if exists {
			return ErrPasskeyExists
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, ?, ?, ?)`,
			acc.ID, acc.DisplayName, formatTime(now), acc.MemberID); err != nil {
			return err
		}
		if err := insertPasskey(ctx, tx, acc.ID, cred, "", now); err != nil {
			return err
		}
		if err := s.grantInviteRoles(ctx, tx, inviter, acc.ID, inviteID, roles); err != nil {
			return err
		}
		token, sess, err := s.issue(ctx, tx, acc.ID)
		if err != nil {
			return err
		}
		in = SignIn{Account: acc, Session: sess, Token: token}
		if _, err := s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionAccountCreate, map[string]string{"invite": inviteID, "member": acc.MemberID})); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionPasskeyAdd, nil))
		return err
	})
	for _, e := range []error{ErrInvalidToken, ErrPasskeyExists, ErrInviteRightsChanged} {
		if errors.Is(err, e) {
			return SignIn{}, e
		}
	}
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: invite: %w", err)
	}
	return in, nil
}

// validUUID checks the shape of a UUID as the core creates them (lower-case
// hex), so malformed IDs are answered without a query.
func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
				return false
			}
		}
	}
	return true
}
