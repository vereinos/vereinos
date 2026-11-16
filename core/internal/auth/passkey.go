package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// user adapts an account to webauthn.User. The user handle is the account
// ID: random, stable and free of personal data.
type user struct {
	id    string
	name  string
	creds []webauthn.Credential
}

func (u *user) WebAuthnID() []byte                         { return []byte(u.id) }
func (u *user) WebAuthnName() string                       { return u.name }
func (u *user) WebAuthnDisplayName() string                { return u.name }
func (u *user) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// Begin is what a begin step hands to the browser: the ceremony ID for the
// finish step and the options for navigator.credentials (JSON form, as
// PublicKeyCredential.parse…OptionsFromJSON expects it).
type Begin struct {
	Ceremony string `json:"ceremony"`
	Options  any    `json:"options"`
}

// SignIn is the result of a successful setup or sign-in: the account and
// the new session with its token for the cookie.
type SignIn struct {
	Account Account
	Session Session
	Token   string
}

// SetupBegin checks the setup code and starts the registration of the
// first account's passkey.
func (s *Service) SetupBegin(ctx context.Context, code, displayName string) (Begin, error) {
	if exists, err := s.hasAccount(ctx); err != nil {
		return Begin{}, err
	} else if exists {
		return Begin{}, ErrSetupDone
	}
	name, verr := checkDisplayName(displayName)
	if verr != nil {
		return Begin{}, verr
	}
	ok, locked := s.boot.check(code, s.now())
	if locked {
		if _, err := s.log.Append(ctx, systemEntry(actionBootstrapLocked, map[string]string{"failures": strconv.Itoa(maxBootstrapFailures)})); err != nil {
			slog.ErrorContext(ctx, "auth: recording the locked setup code failed", "err", err)
		}
		slog.WarnContext(ctx, "auth: setup code locked after too many wrong attempts; restart vos-core for a new code")
	}
	if !ok {
		return Begin{}, s.unusableCode(ctx)
	}
	u := &user{id: newID(), name: name}
	creation, session, err := s.wa.BeginRegistration(u,
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation))
	if err != nil {
		return Begin{}, fmt.Errorf("auth: begin registration: %w", err)
	}
	id, err := s.ceremonies.add(ceremony{kind: kindSetup, session: *session, accountID: u.id, displayName: name}, s.now())
	if err != nil {
		return Begin{}, err
	}
	return Begin{Ceremony: id, Options: creation.Response}, nil
}

// SetupFinish verifies the new passkey, creates account and passkey in one
// transaction, runs the FirstAccountHook and signs the account in. If the
// hook fails, the account is deleted again and the setup code stays valid.
func (s *Service) SetupFinish(ctx context.Context, ceremonyID string, credential json.RawMessage) (SignIn, error) {
	if exists, err := s.hasAccount(ctx); err != nil {
		return SignIn{}, err
	} else if exists {
		return SignIn{}, ErrSetupDone
	}
	c, ok := s.ceremonies.take(ceremonyID, kindSetup, s.now())
	if !ok {
		return SignIn{}, ErrCeremony
	}
	if !s.boot.usable(s.now()) {
		return SignIn{}, s.unusableCode(ctx)
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return SignIn{}, ErrVerification
	}
	u := &user{id: c.accountID, name: c.displayName}
	cred, err := s.wa.CreateCredential(u, c.session, parsed)
	if err != nil {
		return SignIn{}, ErrVerification
	}

	now := s.now().UTC().Truncate(time.Second)
	acc := Account{ID: c.accountID, DisplayName: c.displayName, CreatedAt: now, Kind: KindRegular}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		// Under the write lock: of two parallel setups only one gets here
		// without an account.
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrSetupDone
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, ?)`,
			acc.ID, acc.DisplayName, formatTime(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, transports, backup_eligible, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			cred.ID, acc.ID, cred.PublicKey, int64(cred.Authenticator.SignCount), transports(cred.Transport),
			boolInt(cred.Flags.BackupEligible), formatTime(now)); err != nil {
			return err
		}
		if _, err := s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionSetup, nil)); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionPasskeyAdd, nil))
		return err
	})
	if err != nil {
		if errors.Is(err, ErrSetupDone) {
			return SignIn{}, ErrSetupDone
		}
		return SignIn{}, fmt.Errorf("auth: setup: %w", err)
	}

	if s.hook != nil {
		if herr := s.hook(ctx, acc.ID); herr != nil {
			if err := s.revertSetup(ctx, acc.ID); err != nil {
				return SignIn{}, fmt.Errorf("auth: setup: first account hook: %w (reverting the account failed: %v)", herr, err)
			}
			return SignIn{}, fmt.Errorf("auth: setup: first account hook: %w", herr)
		}
	}
	s.boot.consume()

	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		token, sess, err := s.issue(ctx, tx, acc.ID)
		in = SignIn{Account: acc, Session: sess, Token: token}
		return err
	})
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: setup: session: %w", err)
	}
	return in, nil
}

// unusableCode is the error for a setup code that is wrong or no longer
// usable. A parallel setup may have finished since the first hasAccount
// check: it consumes the code only after its account is committed and its
// hook succeeded, so an account now means ErrSetupDone.
func (s *Service) unusableCode(ctx context.Context) error {
	exists, err := s.hasAccount(ctx)
	switch {
	case err != nil:
		return err
	case exists:
		return ErrSetupDone
	}
	return ErrInvalidCode
}

// revertSetup deletes an account (passkey and sessions follow by cascade)
// and records why, so the log does not claim an account that is gone.
func (s *Service) revertSetup(ctx context.Context, accountID string) error {
	// Not the request context: the revert must happen even if the client
	// went away in the meantime.
	ctx = context.WithoutCancel(ctx)
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, accountID); err != nil {
			return err
		}
		e := systemEntry(actionSetupReverted, map[string]string{"reason": "first_account_hook"})
		e.Target.Type, e.Target.ID = targetType, accountID
		_, err := s.log.AppendTx(ctx, tx, e)
		return err
	})
}

// LoginBegin starts a sign-in with a discoverable passkey: the browser
// offers the passkeys it has for this site, no user name is needed.
func (s *Service) LoginBegin(ctx context.Context) (Begin, error) {
	assertion, session, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return Begin{}, fmt.Errorf("auth: begin login: %w", err)
	}
	id, err := s.ceremonies.add(ceremony{kind: kindLogin, session: *session}, s.now())
	if err != nil {
		return Begin{}, err
	}
	return Begin{Ceremony: id, Options: assertion.Response}, nil
}

// errUnknownCredential marks a credential ID that is not stored or does
// not belong to the user handle.
var errUnknownCredential = errors.New("unknown credential")

// LoginOptions are the choices of a passkey sign-in beyond the passkey.
type LoginOptions struct {
	// Remember asks for a device session (see DeviceIdleTimeout).
	Remember bool
	// UserAgent of the request; only the label of deviceName is kept.
	UserAgent string
	// PreviousToken is the session cookie the browser sent along, "" for
	// none. Its session ends; the sign-in never takes it over.
	PreviousToken string
}

// LoginFinish verifies the passkey response and signs the account in with
// a new session. Every failure returns ErrCeremony or ErrVerification and
// is recorded as auth.login_failed with a reason.
func (s *Service) LoginFinish(ctx context.Context, ceremonyID string, credential json.RawMessage, opts LoginOptions) (SignIn, error) {
	c, ok := s.ceremonies.take(ceremonyID, kindLogin, s.now())
	if !ok {
		return SignIn{}, s.loginFailed(ctx, reasonCeremony, ErrCeremony)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return SignIn{}, s.loginFailed(ctx, reasonMalformed, ErrVerification)
	}
	var acc Account
	var disabled bool
	lookup := func(rawID, userHandle []byte) (webauthn.User, error) {
		var cred webauthn.Credential
		var accountID, ts, created string
		var signCount int64
		var be int
		err := s.db.QueryRowContext(ctx,
			`SELECT p.account_id, p.public_key, p.sign_count, p.transports, p.backup_eligible, a.display_name, a.created_at, a.disabled_at IS NOT NULL, a.kind
			 FROM passkeys p JOIN accounts a ON a.id = p.account_id WHERE p.credential_id = ?`, rawID,
		).Scan(&accountID, &cred.PublicKey, &signCount, &ts, &be, &acc.DisplayName, &created, &disabled, &acc.Kind)
		if errors.Is(err, sql.ErrNoRows) || err == nil && accountID != string(userHandle) {
			return nil, errUnknownCredential
		}
		if err != nil {
			return nil, err
		}
		if acc.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, err
		}
		acc.ID = accountID
		cred.ID = rawID
		cred.Authenticator.SignCount = uint32(signCount)
		cred.Flags.BackupEligible = be == 1
		_ = json.Unmarshal([]byte(ts), &cred.Transport)
		return &user{id: accountID, name: acc.DisplayName, creds: []webauthn.Credential{cred}}, nil
	}
	_, cred, err := s.wa.ValidatePasskeyLogin(lookup, c.session, parsed)
	if err != nil {
		if errors.Is(err, errUnknownCredential) {
			return SignIn{}, s.loginFailed(ctx, reasonUnknownCredential, ErrVerification)
		}
		return SignIn{}, s.loginFailed(ctx, reasonVerification, ErrVerification)
	}
	// A counter that did not grow hints at a cloned authenticator. Synced
	// passkeys always report 0 and pass.
	if cred.Authenticator.CloneWarning {
		return SignIn{}, s.loginFailed(ctx, reasonSignCount, ErrVerification)
	}
	// Checked only after the signature, so the entry names a real passkey.
	// The client gets the same answer as for an unknown passkey.
	if disabled {
		return SignIn{}, s.loginFailed(ctx, reasonAccountDisabled, ErrVerification)
	}

	now := s.now()
	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE passkeys SET sign_count = ?, last_used_at = ? WHERE credential_id = ?`,
			int64(cred.Authenticator.SignCount), formatTime(now), cred.ID); err != nil {
			return err
		}
		if err := s.endPrevious(ctx, tx, opts.PreviousToken); err != nil {
			return err
		}
		var token string
		var sess Session
		var err error
		if opts.Remember {
			token, sess, err = s.issueDevice(ctx, tx, acc.ID, deviceName(opts.UserAgent))
		} else {
			token, sess, err = s.issue(ctx, tx, acc.ID)
		}
		if err != nil {
			return err
		}
		in = SignIn{Session: sess, Token: token}
		_, err = s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionLogin, map[string]string{"remember": strconv.FormatBool(opts.Remember)}))
		return err
	})
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: login: %w", err)
	}
	in.Account = acc
	return in, nil
}

// endPrevious ends the session of token (current or previous token of a
// device session) inside tx, so that a cookie planted before the sign-in
// never becomes a signed-in session (session fixation). Nothing happens
// for "" or an unknown token.
func (s *Service) endPrevious(ctx context.Context, tx *sql.Tx, token string) error {
	hash, ok := hashToken(token)
	if !ok {
		return nil
	}
	var id, accountID string
	err := tx.QueryRowContext(ctx, `SELECT id, account_id FROM sessions WHERE token_hash = ?1 OR prev_token_hash = ?1`, hash[:]).Scan(&id, &accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id); err != nil {
		return err
	}
	_, err = s.log.AppendTx(ctx, tx, userEntry(accountID, actionLogout, map[string]string{"reason": "new_sign_in"}))
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
