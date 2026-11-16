package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"rsc.io/qr"
)

// MaxPasskeys is how many passkeys one account may hold.
const MaxPasskeys = 20

// Factors says how an account can sign in and confirm.
type Factors struct {
	Passkeys int
	TOTP     bool
}

// Passkey is a passkey of an account, without key material.
type Passkey struct {
	ID         []byte
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time // zero until the first use
	Synced     bool
}

// TOTPSetup is what TOTPBegin hands to the browser, once.
type TOTPSetup struct {
	Ceremony string
	Secret   string // base32 without padding
	URI      string
	QR       QR
}

// QR is a QR code as a square matrix of modules (without quiet zone),
// row by row, 1 = dark, packed into bytes with the first module in the
// most significant bit and encoded as standard base64.
type QR struct {
	Size    int    `json:"size"`
	Modules string `json:"modules"`
}

// Factors returns the factors of an account. It is for the core only
// (e.g. to require a second factor); modules never see factors.
func (s *Service) Factors(ctx context.Context, accountID string) (Factors, error) {
	var f Factors
	err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM passkeys WHERE account_id = ?1), EXISTS (SELECT 1 FROM totp WHERE account_id = ?1)`,
		accountID).Scan(&f.Passkeys, &f.TOTP)
	if err != nil {
		return Factors{}, fmt.Errorf("auth: factors: %w", err)
	}
	return f, nil
}

// fresh reports whether sess was confirmed within ReauthWindow. A session
// of an account without a factor is never fresh: an external provider
// does not replace a factor of its own.
func (s *Service) fresh(sess Session) bool {
	return !sess.factors.none && s.withinWindow(sess)
}

func (s *Service) withinWindow(sess Session) bool {
	return s.now().Before(sess.VerifiedAt.Add(ReauthWindow))
}

func (s *Service) requireFresh(sess Session) error {
	if !s.fresh(sess) {
		return ErrReauthRequired
	}
	return nil
}

// requireSetupFresh is the check for adding a factor: like requireFresh,
// but for an account without a factor the external sign-in counts as
// fresh for ReauthWindow, so the first factor can be set up. For a guest
// without a passkey that is the redemption of its guest link: only accept
// and a confirmation with a passkey set verified_at, so the window never
// opens again for a stolen session.
func (s *Service) requireSetupFresh(sess Session) error {
	if !s.withinWindow(sess) {
		return ErrReauthRequired
	}
	return nil
}

// credentials loads the passkeys of an account for WebAuthn.
func (s *Service) credentials(ctx context.Context, q querier, accountID string) ([]webauthn.Credential, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT credential_id, public_key, sign_count, transports, backup_eligible FROM passkeys WHERE account_id = ? ORDER BY created_at, rowid`,
		accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []webauthn.Credential
	for rows.Next() {
		var c webauthn.Credential
		var signCount int64
		var ts string
		var be int
		if err := rows.Scan(&c.ID, &c.PublicKey, &signCount, &ts, &be); err != nil {
			return nil, err
		}
		c.Authenticator.SignCount = uint32(signCount)
		c.Flags.BackupEligible = be == 1
		_ = json.Unmarshal([]byte(ts), &c.Transport)
		out = append(out, c)
	}
	return out, rows.Err()
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// insertPasskey stores a verified new passkey.
func insertPasskey(ctx context.Context, tx *sql.Tx, accountID string, cred *webauthn.Credential, name string, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, transports, backup_eligible, created_at, name)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		cred.ID, accountID, cred.PublicKey, int64(cred.Authenticator.SignCount), transports(cred.Transport),
		boolInt(cred.Flags.BackupEligible), formatTime(now), name)
	return err
}

// passkeyExists reports whether a credential ID is stored for any account.
func passkeyExists(ctx context.Context, q querier, id []byte) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM passkeys WHERE credential_id = ?)`, id).Scan(&n)
	return n == 1, err
}

// ListPasskeys returns the passkeys of an account, oldest first.
func (s *Service) ListPasskeys(ctx context.Context, accountID string) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT credential_id, name, created_at, last_used_at, backup_eligible FROM passkeys WHERE account_id = ? ORDER BY created_at, rowid`,
		accountID)
	if err != nil {
		return nil, fmt.Errorf("auth: list passkeys: %w", err)
	}
	defer rows.Close()
	out := []Passkey{}
	for rows.Next() {
		var p Passkey
		var created string
		var used sql.NullString
		var be int
		if err := rows.Scan(&p.ID, &p.Name, &created, &used, &be); err != nil {
			return nil, fmt.Errorf("auth: list passkeys: %w", err)
		}
		if p.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("auth: list passkeys: created_at: %w", err)
		}
		if used.Valid {
			if p.LastUsedAt, err = time.Parse(time.RFC3339, used.String); err != nil {
				return nil, fmt.Errorf("auth: list passkeys: last_used_at: %w", err)
			}
		}
		p.Synced = be == 1
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list passkeys: %w", err)
	}
	return out, nil
}

// AddPasskeyBegin starts the registration of another passkey for the
// account of sess. The account's passkeys are excluded, so an
// authenticator does not register twice.
func (s *Service) AddPasskeyBegin(ctx context.Context, sess Session) (Begin, error) {
	if err := s.requireSetupFresh(sess); err != nil {
		return Begin{}, err
	}
	acc, err := s.Account(ctx, sess.AccountID)
	if err != nil {
		return Begin{}, err
	}
	creds, err := s.credentials(ctx, s.db, acc.ID)
	if err != nil {
		return Begin{}, fmt.Errorf("auth: add passkey: %w", err)
	}
	if len(creds) >= MaxPasskeys {
		return Begin{}, ErrTooManyPasskeys
	}
	return s.beginRegistration(acc, creds, ceremony{kind: kindAddPasskey, accountID: acc.ID})
}

func (s *Service) beginRegistration(acc Account, creds []webauthn.Credential, c ceremony) (Begin, error) {
	u := &user{id: acc.ID, name: acc.DisplayName, creds: creds}
	creation, session, err := s.wa.BeginRegistration(u,
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		webauthn.WithExclusions(webauthn.Credentials(creds).CredentialDescriptors()))
	if err != nil {
		return Begin{}, fmt.Errorf("auth: begin registration: %w", err)
	}
	c.session = *session
	id, err := s.ceremonies.add(c, s.now())
	if err != nil {
		return Begin{}, err
	}
	return Begin{Ceremony: id, Options: creation.Response}, nil
}

// AddPasskeyFinish verifies and stores the new passkey under name.
func (s *Service) AddPasskeyFinish(ctx context.Context, sess Session, ceremonyID string, credential json.RawMessage, name string) error {
	if err := s.requireSetupFresh(sess); err != nil {
		return err
	}
	name, verr := checkPasskeyName(name)
	if verr != nil {
		return verr
	}
	c, ok := s.ceremonies.take(ceremonyID, kindAddPasskey, s.now())
	if !ok || c.accountID != sess.AccountID {
		return ErrCeremony
	}
	acc, err := s.Account(ctx, sess.AccountID)
	if err != nil {
		return err
	}
	cred, err := s.createCredential(acc, c, credential)
	if err != nil {
		return err
	}
	now := s.now()
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		// A reset of the access or a new sign-in link may have ended the
		// session while the signature was checked; the passkey must not
		// outlive it.
		var alive int
		switch err := tx.QueryRowContext(ctx, `SELECT 1 FROM sessions WHERE id = ? AND account_id = ?`, sess.ID, acc.ID).Scan(&alive); {
		case errors.Is(err, sql.ErrNoRows):
			return ErrSessionEnded
		case err != nil:
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM passkeys WHERE account_id = ?`, acc.ID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxPasskeys {
			return ErrTooManyPasskeys
		}
		if exists, err := passkeyExists(ctx, tx, cred.ID); err != nil {
			return err
		} else if exists {
			return ErrPasskeyExists
		}
		if err := insertPasskey(ctx, tx, acc.ID, cred, name, now); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionPasskeyAdd, nil))
		return err
	})
	if err != nil {
		for _, e := range []error{ErrSessionEnded, ErrTooManyPasskeys, ErrPasskeyExists} {
			if errors.Is(err, e) {
				return e
			}
		}
		return fmt.Errorf("auth: add passkey: %w", err)
	}
	if acc.Guest() && s.guests != nil {
		s.guests.PasskeyAdded(ctx, acc.ID, sess.DeviceName)
	}
	return nil
}

// createCredential verifies a registration response for the ceremony c.
func (s *Service) createCredential(acc Account, c ceremony, credential json.RawMessage) (*webauthn.Credential, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return nil, ErrVerification
	}
	cred, err := s.wa.CreateCredential(&user{id: acc.ID, name: acc.DisplayName}, c.session, parsed)
	if err != nil {
		return nil, ErrVerification
	}
	return cred, nil
}

// RenamePasskey gives a passkey of the account a new name; an empty name
// is allowed. Renaming is not recorded in the audit log.
func (s *Service) RenamePasskey(ctx context.Context, accountID string, id []byte, name string) error {
	name, verr := checkPasskeyName(name)
	if verr != nil {
		return verr
	}
	res, err := s.db.ExecContext(ctx, `UPDATE passkeys SET name = ? WHERE credential_id = ? AND account_id = ?`, name, id, accountID)
	if err != nil {
		return fmt.Errorf("auth: rename passkey: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("auth: rename passkey: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RemovePasskey deletes a passkey of the account of sess, unless it is
// the last one (see canRemove).
func (s *Service) RemovePasskey(ctx context.Context, sess Session, id []byte) error {
	if err := s.requireFresh(sess); err != nil {
		return err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM passkeys WHERE credential_id = ? AND account_id = ?`, id, sess.AccountID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if err := canRemove(ctx, tx, sess.AccountID, removePasskey); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM passkeys WHERE credential_id = ? AND account_id = ?`, id, sess.AccountID); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionPasskeyRemove, nil))
		return err
	})
	if err != nil {
		for _, e := range []error{ErrNotFound, ErrLastPasskey} {
			if errors.Is(err, e) {
				return e
			}
		}
		return fmt.Errorf("auth: remove passkey: %w", err)
	}
	return nil
}

// Factors canRemove is asked about.
const (
	removePasskey = iota + 1
	removeTOTP
)

// canRemove is the one rule against locking oneself out, asked before one
// passkey or the authenticator app goes: an account without an external
// identity keeps at least one passkey, its only way to sign in; and an
// account that has a factor keeps at least one (passkey or app), because
// an external provider never replaces it. A guest may remove its last
// passkey: its way back is a new sign-in link from its primary host.
func canRemove(ctx context.Context, tx *sql.Tx, accountID string, what int) error {
	var passkeys, identities int
	var totp, guest bool
	if err := tx.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM passkeys WHERE account_id = ?1),
		        EXISTS (SELECT 1 FROM totp WHERE account_id = ?1),
		        (SELECT COUNT(*) FROM external_identities WHERE account_id = ?1),
		        EXISTS (SELECT 1 FROM accounts WHERE id = ?1 AND kind = 'guest')`, accountID).Scan(&passkeys, &totp, &identities, &guest); err != nil {
		return err
	}
	if guest {
		return nil
	}
	switch what {
	case removePasskey:
		if passkeys <= 1 && (identities == 0 || !totp) {
			return ErrLastPasskey
		}
	case removeTOTP:
		if passkeys == 0 {
			return ErrLastFactor
		}
	}
	return nil
}

// ReauthBegin starts a confirmation with one of the account's own
// passkeys; ErrNoPasskey if it has none (a guest without passkey, an
// account with the authenticator app only).
func (s *Service) ReauthBegin(ctx context.Context, sess Session) (Begin, error) {
	creds, err := s.credentials(ctx, s.db, sess.AccountID)
	if err != nil {
		return Begin{}, fmt.Errorf("auth: reauth: %w", err)
	}
	if len(creds) == 0 {
		return Begin{}, ErrNoPasskey
	}
	u := &user{id: sess.AccountID, creds: creds}
	assertion, session, err := s.wa.BeginLogin(u, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return Begin{}, fmt.Errorf("auth: begin reauth: %w", err)
	}
	id, err := s.ceremonies.add(ceremony{kind: kindReauth, session: *session, accountID: sess.AccountID}, s.now())
	if err != nil {
		return Begin{}, err
	}
	return Begin{Ceremony: id, Options: assertion.Response}, nil
}

// ReauthFinish verifies the passkey response and marks sess as confirmed.
// A failure returns ErrCeremony or ErrVerification and is recorded as
// auth.reauth_failed.
func (s *Service) ReauthFinish(ctx context.Context, sess Session, ceremonyID string, credential json.RawMessage) error {
	c, ok := s.ceremonies.take(ceremonyID, kindReauth, s.now())
	if !ok || c.accountID != sess.AccountID {
		return ErrCeremony
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return s.reauthFailed(ctx, sess.AccountID, reasonVerification, ErrVerification)
	}
	creds, err := s.credentials(ctx, s.db, sess.AccountID)
	if err != nil {
		return fmt.Errorf("auth: reauth: %w", err)
	}
	cred, err := s.wa.ValidateLogin(&user{id: sess.AccountID, creds: creds}, c.session, parsed)
	if err != nil || cred.Authenticator.CloneWarning {
		return s.reauthFailed(ctx, sess.AccountID, reasonVerification, ErrVerification)
	}
	now := s.now()
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE passkeys SET sign_count = ?, last_used_at = ? WHERE credential_id = ?`,
			int64(cred.Authenticator.SignCount), formatTime(now), cred.ID); err != nil {
			return err
		}
		return s.confirm(ctx, tx, sess, now, "passkey")
	})
	if err != nil {
		return fmt.Errorf("auth: reauth: %w", err)
	}
	return nil
}

// ReauthTOTP confirms sess with a code of the authenticator app.
func (s *Service) ReauthTOTP(ctx context.Context, sess Session, code string) error {
	now := s.now()
	if !s.totpLimit.attempt(sess.AccountID, now) {
		return s.reauthFailed(ctx, sess.AccountID, reasonTOTPLocked, ErrTOTPLocked)
	}
	outcome := totpReleased
	defer func() { s.totpLimit.done(sess.AccountID, now, outcome) }()
	var sealed []byte
	err := s.db.QueryRowContext(ctx, `SELECT secret_enc FROM totp WHERE account_id = ?`, sess.AccountID).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoTOTP
	}
	if err != nil {
		return fmt.Errorf("auth: reauth totp: %w", err)
	}
	secret, err := openSecret(s.totpAEAD, sess.AccountID, sealed)
	if err != nil {
		s.undecryptable.Do(func() {
			slog.WarnContext(ctx, "auth: a TOTP secret cannot be decrypted, so its codes are refused; was core.key replaced? Restore it from the backup or remove TOTP and set it up again")
		})
		return s.reauthFailed(ctx, sess.AccountID, reasonTOTPInvalid, ErrTOTPInvalid)
	}
	step, ok := matchTOTP(secret, code, now)
	if !ok {
		outcome = totpFailed
		return s.reauthFailed(ctx, sess.AccountID, reasonTOTPInvalid, ErrTOTPInvalid)
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		// Atomic: of two requests with the same code only one moves
		// last_step.
		res, err := tx.ExecContext(ctx, `UPDATE totp SET last_step = ?, last_used_at = ? WHERE account_id = ? AND last_step < ?`,
			step, formatTime(now), sess.AccountID, step)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrTOTPReplay
		}
		return s.confirm(ctx, tx, sess, now, "totp")
	})
	if errors.Is(err, ErrTOTPReplay) {
		return s.reauthFailed(ctx, sess.AccountID, reasonTOTPReplay, ErrTOTPReplay)
	}
	if err != nil {
		return fmt.Errorf("auth: reauth totp: %w", err)
	}
	outcome = totpSucceeded
	return nil
}

// confirm sets verified_at of sess and records auth.reauth. A device
// session also gets DeviceMaxSinceConfirm from now.
func (s *Service) confirm(ctx context.Context, tx *sql.Tx, sess Session, now time.Time, method string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET verified_at = ?1,
		expires_at = CASE WHEN remember = 1 THEN ?2 ELSE expires_at END WHERE id = ?3`,
		formatTime(now), formatTime(now.Add(DeviceMaxSinceConfirm)), sess.ID); err != nil {
		return err
	}
	_, err := s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionReauth, map[string]string{"method": method}))
	return err
}

// reauthFailed records a failed confirmation and returns err.
func (s *Service) reauthFailed(ctx context.Context, accountID, reason string, err error) error {
	if _, aerr := s.log.Append(ctx, userEntry(accountID, actionReauthFailed, map[string]string{"reason": reason})); aerr != nil {
		slog.ErrorContext(ctx, "auth: recording a failed confirmation failed", "err", aerr)
	}
	return err
}

// TOTPBegin creates a new secret for the account of sess and returns it
// with URI and QR code. Only TOTPFinish with a matching code stores it.
func (s *Service) TOTPBegin(ctx context.Context, sess Session) (TOTPSetup, error) {
	if err := s.requireSetupFresh(sess); err != nil {
		return TOTPSetup{}, err
	}
	f, err := s.Factors(ctx, sess.AccountID)
	if err != nil {
		return TOTPSetup{}, err
	}
	if f.TOTP {
		return TOTPSetup{}, ErrTOTPExists
	}
	acc, err := s.Account(ctx, sess.AccountID)
	if err != nil {
		return TOTPSetup{}, err
	}
	secret := newTOTPSecret()
	uri := totpURI(s.host, acc.DisplayName, secret)
	code, err := qrCode(uri)
	if err != nil {
		return TOTPSetup{}, fmt.Errorf("auth: totp qr code: %w", err)
	}
	id, err := s.ceremonies.add(ceremony{kind: kindTOTP, accountID: acc.ID, secret: secret}, s.now())
	if err != nil {
		return TOTPSetup{}, err
	}
	return TOTPSetup{Ceremony: id, Secret: totpBase32.EncodeToString(secret), URI: uri, QR: code}, nil
}

// TOTPFinish stores the secret of the ceremony once code matches it. A
// wrong code keeps the ceremony, so the person can try again.
func (s *Service) TOTPFinish(ctx context.Context, sess Session, ceremonyID, code string) error {
	now := s.now()
	c, ok := s.ceremonies.get(ceremonyID, kindTOTP, now)
	if !ok || c.accountID != sess.AccountID {
		return ErrCeremony
	}
	if !s.totpLimit.attempt(sess.AccountID, now) {
		return ErrTOTPLocked
	}
	outcome := totpReleased
	defer func() { s.totpLimit.done(sess.AccountID, now, outcome) }()
	step, ok := matchTOTP(c.secret, code, now)
	if !ok {
		outcome = totpFailed
		return ErrTOTPInvalid
	}
	s.ceremonies.remove(ceremonyID)
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO totp (account_id, secret_enc, last_step, created_at, last_used_at) VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT (account_id) DO NOTHING`,
			sess.AccountID, sealSecret(s.totpAEAD, sess.AccountID, c.secret), step, formatTime(now), formatTime(now))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrTOTPExists
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionTOTPAdd, nil))
		return err
	})
	if errors.Is(err, ErrTOTPExists) {
		return ErrTOTPExists
	}
	if err != nil {
		return fmt.Errorf("auth: totp finish: %w", err)
	}
	outcome = totpSucceeded
	return nil
}

// RemoveTOTP deletes the authenticator app of the account of sess, unless
// it is the account's last factor (see canRemove).
func (s *Service) RemoveTOTP(ctx context.Context, sess Session) error {
	if err := s.requireFresh(sess); err != nil {
		return err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM totp WHERE account_id = ?`, sess.AccountID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if err := canRemove(ctx, tx, sess.AccountID, removeTOTP); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM totp WHERE account_id = ?`, sess.AccountID); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionTOTPRemove, nil))
		return err
	})
	for _, e := range []error{ErrNotFound, ErrLastFactor} {
		if errors.Is(err, e) {
			return e
		}
	}
	if err != nil {
		return fmt.Errorf("auth: remove totp: %w", err)
	}
	return nil
}

// qrCode encodes text as a QR code with medium error correction.
func qrCode(text string) (QR, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return QR{}, err
	}
	bits := make([]byte, (c.Size*c.Size+7)/8)
	for y := range c.Size {
		for x := range c.Size {
			if c.Black(x, y) {
				i := y*c.Size + x
				bits[i/8] |= 0x80 >> (i % 8)
			}
		}
	}
	return QR{Size: c.Size, Modules: base64.StdEncoding.EncodeToString(bits)}, nil
}
