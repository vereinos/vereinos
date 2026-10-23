package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// CLICodeTTL is how long a sign-in code for the CLI is valid.
const CLICodeTTL = ceremonyTTL

// Audit action and details of the CLI sign-in.
const (
	actionCLICodeIssued = "auth.cli_code_issued"
	viaCLICode          = "cli_code"
	reasonCLICode       = "cli_code"
)

// errCLIAccount means the account of a CLI code is locked or gone.
var errCLIAccount = errors.New("auth: account of the cli code is locked or gone")

// errCLISession means the session that issued a CLI code has ended.
var errCLISession = errors.New("auth: session of the cli code has ended")

// CLICode is a new one-time code for `vos login`.
type CLICode struct {
	Code      string
	ExpiresAt time.Time
}

// IssueCLICode creates a one-time code with which the CLI signs in to the
// account of sess. Only a fresh session may issue one: the code is a way
// in, and the passkey stays the only way to sign in from scratch. The code
// lives for CLICodeTTL in memory only, as SHA-256; a new code for the same
// account replaces the old one. The code is bound to sess: once that
// session ends (logout, logout everywhere, revoked, account locked or
// recovered), the code is worthless. It is recorded as auth.cli_code_issued.
func (s *Service) IssueCLICode(ctx context.Context, sess Session) (CLICode, error) {
	if err := s.requireFresh(sess); err != nil {
		return CLICode{}, err
	}
	var raw [tokenBytes]byte
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	hash := sha256.Sum256(raw[:])
	now := s.now()
	if err := s.ceremonies.replace(cliKey(hash), ceremony{kind: kindCLI, accountID: sess.AccountID, tokenHash: hash, sessionID: sess.ID, verifiedAt: sess.VerifiedAt}, now); err != nil {
		return CLICode{}, err
	}
	if _, err := s.log.Append(ctx, userEntry(sess.AccountID, actionCLICodeIssued, nil)); err != nil {
		s.ceremonies.remove(cliKey(hash))
		return CLICode{}, fmt.Errorf("auth: cli code: %w", err)
	}
	return CLICode{Code: base64.RawURLEncoding.EncodeToString(raw[:]), ExpiresAt: now.Add(CLICodeTTL).UTC().Truncate(time.Second)}, nil
}

// cliKey is the ceremony ID of a CLI code: derived from its hash, so the
// code itself finds it and nothing else does.
func cliKey(hash [32]byte) string {
	return "cli:" + base64.RawURLEncoding.EncodeToString(hash[:])
}

// CLILogin redeems a code from IssueCLICode and signs its account in with
// a normal session whose token the CLI sends as Bearer. The session takes
// over the confirmation time of the issuing session, so a CLI session is
// never fresh for longer than that one. Any attempt uses the code up. An
// unknown, expired, used or replaced code, a code whose issuing session
// has ended and a locked account are ErrInvalidToken, recorded as
// auth.login_failed with reason cli_code (account_disabled for a locked
// account); success is auth.login with via=cli_code.
func (s *Service) CLILogin(ctx context.Context, code string) (SignIn, error) {
	hash, ok := hashToken(code)
	if !ok {
		return SignIn{}, s.loginFailed(ctx, reasonCLICode, ErrInvalidToken)
	}
	c, ok := s.ceremonies.take(cliKey(hash), kindCLI, s.now())
	if !ok || c.tokenHash != hash {
		return SignIn{}, s.loginFailed(ctx, reasonCLICode, ErrInvalidToken)
	}
	var in SignIn
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		acc, err := scanAccount(tx.QueryRowContext(ctx, selectAccount+` WHERE id = ? AND disabled_at IS NULL`, c.accountID))
		if errors.Is(err, sql.ErrNoRows) {
			return errCLIAccount
		}
		if err != nil {
			return err
		}
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM sessions WHERE id = ? AND account_id = ? AND expires_at > ?`,
			c.sessionID, acc.ID, formatTime(s.now())).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return errCLISession
		}
		if err != nil {
			return err
		}
		token, sess, err := s.issueVerified(ctx, tx, acc.ID, c.verifiedAt)
		if err != nil {
			return err
		}
		in = SignIn{Account: acc, Session: sess, Token: token}
		_, err = s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionLogin, map[string]string{"via": viaCLICode}))
		return err
	})
	if errors.Is(err, errCLIAccount) {
		// Locked since the code was issued, or deleted.
		return SignIn{}, s.loginFailed(ctx, reasonAccountDisabled, ErrInvalidToken)
	}
	if errors.Is(err, errCLISession) {
		// Logged out, logged out everywhere or revoked since the code was issued.
		return SignIn{}, s.loginFailed(ctx, reasonCLICode, ErrInvalidToken)
	}
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: cli login: %w", err)
	}
	return in, nil
}
