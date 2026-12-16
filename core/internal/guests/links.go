package guests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
)

// Link is a new guest link; its URL holds the token and is handed out
// only this once.
type Link struct {
	ID        string
	Label     string
	ExpiresAt time.Time
	URL       string
	QR        auth.QR
}

// Inviter is the account that creates a guest link: its principal from an
// authorizer that checked core.guests.invite.
type Inviter = access.Principal

// creator checks what creating a link needs besides the right (checked by
// the caller): guests allowed, a fresh session, an active member and the
// daily limit. It returns the member.
func (s *Service) creator(ctx context.Context, tx *sql.Tx, p Inviter) (host, error) {
	on, err := enabled(ctx, tx)
	if err != nil {
		return host{}, err
	}
	if !on {
		return host{}, auth.ErrGuestsDisabled
	}
	if !p.Fresh {
		return host{}, ErrReauthRequired
	}
	h, err := hostOf(ctx, tx, p.ID)
	if err != nil {
		return host{}, err
	}
	if h.leaving {
		return host{}, ErrMemberLeaving
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM guest_link_issues WHERE host_member_id = ? AND issued_at > ?`,
		h.memberID, formatTime(s.now().Add(-LinkWindow))).Scan(&n); err != nil {
		return host{}, err
	}
	if n >= MaxLinksPerDay {
		return host{}, auth.ErrGuestLimit
	}
	return h, nil
}

// issueTx stores a new link of the member h (accountID "" for an
// invitation) and counts it for the daily limit.
func (s *Service) issueTx(ctx context.Context, tx *sql.Tx, by audit.Actor, h host, accountID, label string, ttl time.Duration) (Link, error) {
	token, hash := newToken()
	now := s.stamp()
	l := Link{ID: newID(), Label: label, ExpiresAt: now.Add(ttl)}
	var account any
	kind := auth.GuestLinkInvite
	if accountID != "" {
		account, kind = accountID, auth.GuestLinkSignIn
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO guest_links (id, token_hash, host_member_id, account_id, label, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, l.ID, hash[:], h.memberID, account, label, formatTime(now), formatTime(l.ExpiresAt)); err != nil {
		return Link{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO guest_link_issues (host_member_id, issued_at) VALUES (?, ?)`, h.memberID, formatTime(now)); err != nil {
		return Link{}, err
	}
	details := map[string]string{"link": l.ID, "kind": kind}
	if accountID != "" {
		details["account"] = accountID
	}
	if err := s.record(ctx, tx, by, ActionLinkCreate, memberTarget(h.memberID), details); err != nil {
		return Link{}, err
	}
	l.URL = s.origin + PagePath + "#" + token
	return l, nil
}

// withQR adds the QR code of the URL.
func withQR(l Link, err error) (Link, error) {
	if err != nil {
		return Link{}, err
	}
	if l.QR, err = auth.NewQR(l.URL); err != nil {
		return Link{}, fmt.Errorf("guests: qr code: %w", err)
	}
	return l, nil
}

// CreateInvite creates an invitation of the member of p, valid for
// InviteTTL. label is a reminder for the host only. It fails with
// auth.ErrGuestsDisabled, ErrReauthRequired, ErrNoMember,
// ErrMemberLeaving, auth.ErrGuestLimit (MaxOpenInvites, MaxRelations,
// MaxLinksPerDay) and a ValidationError for the label.
func (s *Service) CreateInvite(ctx context.Context, p Inviter, label string) (Link, error) {
	label, err := checkLabel(label)
	if err != nil {
		return Link{}, err
	}
	var l Link
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		h, err := s.creator(ctx, tx, p)
		if err != nil {
			return err
		}
		var open, rels int
		if err := tx.QueryRowContext(ctx, `SELECT
			(SELECT COUNT(*) FROM guest_links WHERE host_member_id = ?1 AND account_id IS NULL AND expires_at > ?2),
			(SELECT COUNT(*) FROM helper_relations WHERE host_member_id = ?1)`, h.memberID, formatTime(s.now())).Scan(&open, &rels); err != nil {
			return err
		}
		if open >= MaxOpenInvites || rels >= MaxRelations {
			return auth.ErrGuestLimit
		}
		l, err = s.issueTx(ctx, tx, user(p.ID), h, "", label, InviteTTL)
		return err
	})
	if err != nil {
		return Link{}, wrap("create invite", err)
	}
	return withQR(l, nil)
}

// CreateSignInLink creates a sign-in link for the guest of relation id,
// valid for SignInTTL; it replaces an open one of the guest. Only the
// primary host may (ErrNotPrimary); a member as helper is ErrNotFound.
// Otherwise it fails like CreateInvite. The other hosts get a
// notification.
func (s *Service) CreateSignInLink(ctx context.Context, p Inviter, id string) (Link, error) {
	var l Link
	var rel relation
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		h, err := s.creator(ctx, tx, p)
		if err != nil {
			return err
		}
		if rel, _, err = helperOf(ctx, tx, p.ID, id); err != nil {
			return err
		}
		var guest bool
		var primary string
		if err := tx.QueryRowContext(ctx, `SELECT a.kind = 'guest',
			(SELECT r.id FROM helper_relations r WHERE r.helper_account_id = a.id ORDER BY r.created_at, r.id LIMIT 1)
			FROM accounts a WHERE a.id = ?`, rel.helperID).Scan(&guest, &primary); err != nil {
			return err
		}
		if !guest {
			return ErrNotFound
		}
		if primary != rel.id {
			return ErrNotPrimary
		}
		var old, oldHost string
		err = tx.QueryRowContext(ctx, `SELECT id, host_member_id FROM guest_links WHERE account_id = ?`, rel.helperID).Scan(&old, &oldHost)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			if err := s.revokeLinkTx(ctx, tx, user(p.ID), oldHost, old, ReasonReplaced); err != nil {
				return err
			}
		}
		l, err = s.issueTx(ctx, tx, user(p.ID), h, rel.helperID, "", SignInTTL)
		return err
	})
	if err != nil {
		return Link{}, wrap("create sign-in link", err)
	}
	s.notifyHosts(ctx, rel.helperID, rel.hostID, kindLinkCreated, "")
	return withQR(l, nil)
}

// RevokeInvite deletes an open invitation of the member of accountID.
// ErrNotFound for one of another member.
func (s *Service) RevokeInvite(ctx context.Context, accountID, id string) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		h, err := hostOf(ctx, tx, accountID)
		if errors.Is(err, ErrNoMember) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !validUUID(id) {
			return ErrNotFound
		}
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM guest_links WHERE id = ? AND host_member_id = ? AND account_id IS NULL`, id, h.memberID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return s.revokeLinkTx(ctx, tx, user(accountID), h.memberID, id, ReasonHost)
	})
	return wrap("revoke invite", err)
}

// revokeLinkTx deletes the link id of the member hostID and records
// guest.link_revoke with reason.
func (s *Service) revokeLinkTx(ctx context.Context, tx *sql.Tx, by audit.Actor, hostID, id, reason string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM guest_links WHERE id = ?`, id); err != nil {
		return err
	}
	return s.record(ctx, tx, by, ActionLinkRevoke, memberTarget(hostID), map[string]string{"link": id, "reason": reason})
}

// revokeHostTx revokes every open link of the member memberID with reason.
func (s *Service) revokeHostTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM guest_links WHERE host_member_id = ? ORDER BY created_at, id`, memberID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.revokeLinkTx(ctx, tx, by, memberID, id, reason); err != nil {
			return err
		}
	}
	return nil
}

// RevokeHostLinks revokes the open links of the member of the account
// accountID with reason, before a lock withdraws its roles (auth.Guests).
func (s *Service) RevokeHostLinks(ctx context.Context, by audit.Actor, accountID, reason string) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		h, err := hostOf(ctx, tx, accountID)
		if errors.Is(err, ErrNoMember) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.revokeHostTx(ctx, tx, by, h.memberID, reason)
	})
	if err != nil {
		return fmt.Errorf("guests: revoke host links: %w", err)
	}
	return nil
}

// RightsChangedTx revokes the open links of every member whose account no
// longer holds core.guests.invite (reason right_revoked), in the
// transaction of the change of roles (roles.Service.SetAfterChange).
func (s *Service) RightsChangedTx(ctx context.Context, tx *sql.Tx, by audit.Actor) error {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT l.host_member_id, coalesce(a.id, '') FROM guest_links l
		LEFT JOIN accounts a ON a.member_id = l.host_member_id ORDER BY l.host_member_id`)
	if err != nil {
		return fmt.Errorf("guests: rights changed: %w", err)
	}
	type hostAccount struct{ member, account string }
	var hosts []hostAccount
	for rows.Next() {
		var h hostAccount
		if err := rows.Scan(&h.member, &h.account); err != nil {
			rows.Close()
			return fmt.Errorf("guests: rights changed: %w", err)
		}
		hosts = append(hosts, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("guests: rights changed: %w", err)
	}
	for _, h := range hosts {
		ok := false
		if h.account != "" {
			if ok, err = s.rights.HasRightTx(ctx, tx, h.account, access.GuestsInvite); err != nil {
				return fmt.Errorf("guests: rights changed: %w", err)
			}
		}
		if !ok {
			if err := s.revokeHostTx(ctx, tx, by, h.member, ReasonRightRevoked); err != nil {
				return fmt.Errorf("guests: rights changed: %w", err)
			}
		}
	}
	return nil
}

// link is a valid guest link as redemption sees it.
type link struct {
	id      string
	hostID  string
	account string // "" for an invitation
	label   string
}

// findLinkTx finds the valid link of tokenHash and checks it again: guests
// allowed (else auth.ErrGuestsDisabled), not expired, the host may still
// host and, for a sign-in link, the relation exists and the guest is
// active. Everything else is auth.ErrInvalidToken.
func (s *Service) findLinkTx(ctx context.Context, tx *sql.Tx, tokenHash [32]byte) (link, error) {
	on, err := enabled(ctx, tx)
	if err != nil {
		return link{}, err
	}
	if !on {
		return link{}, auth.ErrGuestsDisabled
	}
	var l link
	var account sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, host_member_id, account_id, label FROM guest_links WHERE token_hash = ? AND expires_at > ?`,
		tokenHash[:], formatTime(s.now())).Scan(&l.id, &l.hostID, &account, &l.label)
	if errors.Is(err, sql.ErrNoRows) {
		return link{}, auth.ErrInvalidToken
	}
	if err != nil {
		return link{}, err
	}
	l.account = account.String
	if _, ok, err := s.mayHost(ctx, tx, l.hostID); err != nil {
		return link{}, err
	} else if !ok {
		return link{}, auth.ErrInvalidToken
	}
	if l.account == "" {
		return l, nil
	}
	var valid bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM helper_relations r JOIN accounts a ON a.id = r.helper_account_id
		WHERE r.host_member_id = ? AND r.helper_account_id = ? AND a.disabled_at IS NULL AND a.kind = 'guest')`, l.hostID, l.account).Scan(&valid); err != nil {
		return link{}, err
	}
	if !valid {
		return link{}, auth.ErrInvalidToken
	}
	return l, nil
}

// useTx uses the link up: of two parallel redemptions only one deletes it.
func useTx(ctx context.Context, tx *sql.Tx, id string) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM guest_links WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return auth.ErrInvalidToken
	}
	return nil
}

// Peek checks a guest link without using it up (auth.Guests).
func (s *Service) Peek(ctx context.Context, tokenHash [32]byte) (auth.GuestLinkInfo, error) {
	var info auth.GuestLinkInfo
	// A transaction, so the checks see one state; it changes nothing.
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		l, err := s.findLinkTx(ctx, tx, tokenHash)
		if err != nil {
			return err
		}
		info.Kind = auth.GuestLinkInvite
		if err := tx.QueryRowContext(ctx, `SELECT c.name, a.display_name FROM club c, accounts a WHERE c.id = 1 AND a.member_id = ?`, l.hostID).
			Scan(&info.Club, &info.Host); err != nil {
			return err
		}
		if l.account != "" {
			info.Kind = auth.GuestLinkSignIn
			return tx.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id = ?`, l.account).Scan(&info.Guest)
		}
		return nil
	})
	if err != nil {
		return auth.GuestLinkInfo{}, wrap("peek", err)
	}
	return info, nil
}

// accepted is what Accepted needs for the notifications.
type accepted struct {
	kind   string
	hostID string
	label  string
	name   string
}

// AcceptTx redeems a guest link in tx (auth.Guests): an invitation creates
// a guest without role or factor and one relation with the label as note;
// a sign-in link deletes every session and passkey of the guest.
func (s *Service) AcceptTx(ctx context.Context, tx *sql.Tx, tokenHash [32]byte, displayName string) (auth.GuestAcceptance, error) {
	l, err := s.findLinkTx(ctx, tx, tokenHash)
	if err != nil {
		return auth.GuestAcceptance{}, err
	}
	if l.account != "" {
		return s.signInTx(ctx, tx, l)
	}
	name, verr := auth.CheckDisplayName(displayName)
	if verr != nil {
		return auth.GuestAcceptance{}, verr
	}
	if err := useTx(ctx, tx, l.id); err != nil {
		return auth.GuestAcceptance{}, err
	}
	var rels int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM helper_relations WHERE host_member_id = ?`, l.hostID).Scan(&rels); err != nil {
		return auth.GuestAcceptance{}, err
	}
	if rels >= MaxRelations {
		return auth.GuestAcceptance{}, auth.ErrGuestLimit
	}
	id := newID()
	now := formatTime(s.stamp())
	if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, ?, ?, 'guest')`, id, name, now); err != nil {
		return auth.GuestAcceptance{}, err
	}
	by := user(id)
	if err := s.record(ctx, tx, by, actionAccountCreate, principalTarget(id), map[string]string{"kind": KindGuest, "link": l.id}); err != nil {
		return auth.GuestAcceptance{}, err
	}
	rel, err := s.addRelationTx(ctx, tx, by, l, id)
	if err != nil {
		return auth.GuestAcceptance{}, err
	}
	if err := s.record(ctx, tx, by, ActionAccept, memberTarget(l.hostID), map[string]string{"link": l.id, "relation": rel}); err != nil {
		return auth.GuestAcceptance{}, err
	}
	return auth.GuestAcceptance{AccountID: id, Event: accepted{kind: auth.GuestLinkInvite, hostID: l.hostID, label: l.label, name: name}}, nil
}

// addRelationTx adds the relation of the link's host with the helper
// accountID, with the link's label as note.
func (s *Service) addRelationTx(ctx context.Context, tx *sql.Tx, by audit.Actor, l link, accountID string) (string, error) {
	id := newID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO helper_relations (id, host_member_id, helper_account_id, note, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, l.hostID, accountID, l.label, formatTime(s.stamp())); err != nil {
		return "", err
	}
	return id, s.record(ctx, tx, by, ActionHelperAdd, memberTarget(l.hostID), map[string]string{"relation": id, "helper": accountID})
}

// signInTx redeems the sign-in link l: every session and passkey of the
// guest goes, so the link binds exactly the new device.
func (s *Service) signInTx(ctx context.Context, tx *sql.Tx, l link) (auth.GuestAcceptance, error) {
	if err := useTx(ctx, tx, l.id); err != nil {
		return auth.GuestAcceptance{}, err
	}
	sessions, passkeys, err := clearAccessTx(ctx, tx, l.account)
	if err != nil {
		return auth.GuestAcceptance{}, err
	}
	if err := s.record(ctx, tx, user(l.account), ActionSignIn, principalTarget(l.account), map[string]string{
		"link": l.id, "host": l.hostID, "sessions": fmt.Sprint(sessions), "passkeys": fmt.Sprint(passkeys)}); err != nil {
		return auth.GuestAcceptance{}, err
	}
	return auth.GuestAcceptance{AccountID: l.account, Event: accepted{kind: auth.GuestLinkSignIn, hostID: l.hostID}}, nil
}

// Accepted sends the notifications of a redemption (auth.Guests): to the
// host for an invitation, to every host of the guest for a sign-in link.
func (s *Service) Accepted(ctx context.Context, a auth.GuestAcceptance, device string) {
	ev, ok := a.Event.(accepted)
	if !ok {
		return
	}
	if ev.kind == auth.GuestLinkSignIn {
		s.notifyHosts(ctx, a.AccountID, ev.hostID, kindSignedIn, device)
		return
	}
	s.notifyAccepted(ctx, ev.hostID, ev.label, ev.name, device)
}

// PasskeyAdded tells every host of the guest about its new passkey
// (auth.Guests).
func (s *Service) PasskeyAdded(ctx context.Context, accountID, device string) {
	s.notifyHosts(ctx, accountID, "", kindPasskey, device)
}

// AcceptSignedIn adds the relation of an invitation to the signed-in
// account p ("Annehmen als …", POST /api/v1/me/hosts); device is the
// label of its device for the notification. An account with a factor
// needs a fresh session (ErrReauthRequired); a guest without passkey
// confirms by the button. It fails with auth.ErrInvalidToken (also for a
// sign-in link), auth.ErrGuestsDisabled, ErrSelf, ErrExists and
// auth.ErrGuestLimit.
func (s *Service) AcceptSignedIn(ctx context.Context, p access.Principal, token, device string) (Host, error) {
	hash, ok := hashToken(token)
	if !ok {
		return Host{}, auth.ErrInvalidToken
	}
	if !p.Fresh {
		f, err := s.auth.Factors(ctx, p.ID)
		if err != nil {
			return Host{}, fmt.Errorf("guests: accept: %w", err)
		}
		if f.Passkeys > 0 || f.TOTP {
			return Host{}, ErrReauthRequired
		}
	}
	var out Host
	var ev accepted
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		l, err := s.findLinkTx(ctx, tx, hash)
		if err != nil {
			return err
		}
		if l.account != "" {
			return auth.ErrInvalidToken
		}
		var self, exists bool
		var hosts int
		if err := tx.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM accounts WHERE id = ?1 AND member_id = ?2),
			EXISTS (SELECT 1 FROM helper_relations WHERE helper_account_id = ?1 AND host_member_id = ?2),
			(SELECT COUNT(*) FROM helper_relations WHERE helper_account_id = ?1)`, p.ID, l.hostID).Scan(&self, &exists, &hosts); err != nil {
			return err
		}
		switch {
		case self:
			return ErrSelf
		case exists:
			return ErrExists
		case hosts >= MaxHosts:
			return auth.ErrGuestLimit
		}
		var rels int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM helper_relations WHERE host_member_id = ?`, l.hostID).Scan(&rels); err != nil {
			return err
		}
		if rels >= MaxRelations {
			return auth.ErrGuestLimit
		}
		if err := useTx(ctx, tx, l.id); err != nil {
			return err
		}
		by := user(p.ID)
		if out.ID, err = s.addRelationTx(ctx, tx, by, l, p.ID); err != nil {
			return err
		}
		if err := s.record(ctx, tx, by, ActionAccept, memberTarget(l.hostID), map[string]string{"link": l.id, "relation": out.ID}); err != nil {
			return err
		}
		out.Since = s.stamp()
		ev = accepted{hostID: l.hostID, label: l.label}
		if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT display_name FROM accounts WHERE member_id = ?), '')`, l.hostID).Scan(&out.Name); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id = ?`, p.ID).Scan(&ev.name)
	})
	if err != nil {
		return Host{}, wrap("accept", err)
	}
	s.notifyAccepted(ctx, ev.hostID, ev.label, ev.name, device)
	return out, nil
}
