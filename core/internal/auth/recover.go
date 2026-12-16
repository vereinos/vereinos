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

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/store"
)

const (
	// RecoveryTTL is how long a recovery link is valid.
	RecoveryTTL = 30 * time.Minute
	// RecoveryPath is the page of the web UI that redeems a recovery link;
	// the token follows in the fragment, so it reaches neither server logs
	// nor a Referer header.
	RecoveryPath = "/wiederherstellen"

	cliActorID = "cli"
)

// AccountInfo is an account with its factors, for `vos-core recover`.
// DisabledReason member_left of a guest (Kind) means "guest without
// host"; a guest gets no recovery link at all.
type AccountInfo struct {
	Account
	Factors
}

// ListAccounts returns all accounts with their factors, oldest first.
func ListAccounts(ctx context.Context, st *store.Store) ([]AccountInfo, error) {
	rows, err := st.DB().QueryContext(ctx,
		`SELECT accounts.id, accounts.display_name, accounts.created_at, accounts.member_id, accounts.disabled_at, accounts.disabled_reason, accounts.kind,
		        `+selectMemberLeftOn+`,
		        (SELECT COUNT(*) FROM passkeys p WHERE p.account_id = accounts.id),
		        EXISTS (SELECT 1 FROM totp t WHERE t.account_id = accounts.id)
		 FROM accounts ORDER BY accounts.created_at, accounts.id`)
	if err != nil {
		return nil, fmt.Errorf("auth: list accounts: %w", err)
	}
	defer rows.Close()
	var out []AccountInfo
	for rows.Next() {
		var a AccountInfo
		var created string
		var member, disabledAt, reason, leftOn sql.NullString
		if err := rows.Scan(&a.ID, &a.DisplayName, &created, &member, &disabledAt, &reason, &a.Kind, &leftOn, &a.Passkeys, &a.TOTP); err != nil {
			return nil, fmt.Errorf("auth: list accounts: %w", err)
		}
		a.MemberID = member.String
		a.MemberLeftOn = leftOn.String
		a.DisabledReason = reason.String
		if a.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("auth: list accounts: created_at: %w", err)
		}
		if disabledAt.Valid {
			if a.DisabledAt, err = time.Parse(time.RFC3339, disabledAt.String); err != nil {
				return nil, fmt.Errorf("auth: list accounts: disabled_at: %w", err)
			}
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list accounts: %w", err)
	}
	return out, nil
}

// IssueRecovery creates a recovery token for an account, valid for
// RecoveryTTL, and returns the link to redeem it under publicURL. A locked
// account gets no link (ErrAccountDisabled): unlock it first. Nor does a
// guest (ErrGuestAccount): its primary host sends a new sign-in link. A new
// token replaces an open one of the same account. Only the hash is
// stored; the link must go to the operator only (never to a log). The
// audit log records auth.recover_issued with the actor system/cli.
func IssueRecovery(ctx context.Context, st *store.Store, log *audit.Log, publicURL, accountID string, now time.Time) (string, error) {
	u, err := config.ParsePublicURL(publicURL)
	if err != nil {
		return "", fmt.Errorf("auth: public_url %q %w", publicURL, err)
	}
	var raw [tokenBytes]byte
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	hash := sha256.Sum256(raw[:])
	now = now.UTC().Truncate(time.Second)
	err = st.Tx(ctx, func(tx *sql.Tx) error {
		var disabled, guest bool
		err := tx.QueryRowContext(ctx, `SELECT disabled_at IS NOT NULL, kind = 'guest' FROM accounts WHERE id = ?`, accountID).Scan(&disabled, &guest)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case guest:
			return ErrGuestAccount
		case disabled:
			return ErrAccountDisabled
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_tokens WHERE account_id = ?`, accountID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_tokens (token_hash, account_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
			hash[:], accountID, formatTime(now), formatTime(now.Add(RecoveryTTL))); err != nil {
			return err
		}
		_, err = log.AppendTx(ctx, tx, audit.Entry{
			Actor:  audit.Actor{Type: audit.ActorSystem, ID: cliActorID},
			Action: actionRecoverIssued,
			Target: audit.Target{Type: targetType, ID: accountID},
		})
		return err
	})
	for _, e := range []error{ErrNotFound, ErrAccountDisabled, ErrGuestAccount} {
		if errors.Is(err, e) {
			return "", e
		}
	}
	if err != nil {
		return "", fmt.Errorf("auth: issue recovery: %w", err)
	}
	return strings.TrimSuffix(u.String(), "/") + RecoveryPath + "#" + base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// recoveryAccount returns the account of a valid recovery token.
func (s *Service) recoveryAccount(ctx context.Context, token string) (string, [32]byte, error) {
	hash, ok := hashToken(token)
	if !ok {
		return "", hash, ErrInvalidToken
	}
	var accountID string
	err := s.db.QueryRowContext(ctx, `SELECT account_id FROM recovery_tokens WHERE token_hash = ? AND expires_at > ?
		 AND account_id IN (SELECT id FROM accounts WHERE disabled_at IS NULL)`,
		hash[:], formatTime(s.now())).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", hash, ErrInvalidToken
	}
	if err != nil {
		return "", hash, fmt.Errorf("auth: recover: %w", err)
	}
	return accountID, hash, nil
}

// RecoverBegin checks a recovery token and starts the registration of a
// new passkey for its account. The token stays valid until RecoverFinish.
func (s *Service) RecoverBegin(ctx context.Context, token string) (Begin, error) {
	accountID, hash, err := s.recoveryAccount(ctx, token)
	if err != nil {
		return Begin{}, err
	}
	acc, err := s.Account(ctx, accountID)
	if err != nil {
		return Begin{}, err
	}
	creds, err := s.credentials(ctx, s.db, accountID)
	if err != nil {
		return Begin{}, fmt.Errorf("auth: recover: %w", err)
	}
	return s.beginRegistration(acc, creds, ceremony{kind: kindRecover, accountID: accountID, tokenHash: hash})
}

// RecoverFinish verifies the new passkey and, in one transaction, uses up
// the token, stores the passkey, ends every session of the account and
// signs it in with a fresh session. Then RecoveredHook runs.
func (s *Service) RecoverFinish(ctx context.Context, ceremonyID string, credential json.RawMessage, name string) (SignIn, error) {
	name, verr := checkPasskeyName(name)
	if verr != nil {
		return SignIn{}, verr
	}
	c, ok := s.ceremonies.take(ceremonyID, kindRecover, s.now())
	if !ok {
		return SignIn{}, ErrCeremony
	}
	acc, err := s.Account(ctx, c.accountID)
	if errors.Is(err, ErrNotFound) {
		return SignIn{}, ErrInvalidToken
	}
	if err != nil {
		return SignIn{}, err
	}
	if acc.Disabled() {
		return SignIn{}, ErrInvalidToken
	}
	cred, err := s.createCredential(acc, c, credential)
	if err != nil {
		return SignIn{}, err
	}
	now := s.now()
	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM recovery_tokens WHERE token_hash = ? AND account_id = ? AND expires_at > ?`,
			c.tokenHash[:], acc.ID, formatTime(now))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrInvalidToken
		}
		if exists, err := passkeyExists(ctx, tx, cred.ID); err != nil {
			return err
		} else if exists {
			return ErrPasskeyExists
		}
		if err := insertPasskey(ctx, tx, acc.ID, cred, name, now); err != nil {
			return err
		}
		res, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ?`, acc.ID)
		if err != nil {
			return err
		}
		ended, err := res.RowsAffected()
		if err != nil {
			return err
		}
		token, sess, err := s.issue(ctx, tx, acc.ID)
		if err != nil {
			return err
		}
		in = SignIn{Account: acc, Session: sess, Token: token}
		if _, err := s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionRecoverUsed, map[string]string{"sessions_ended": fmt.Sprint(ended)})); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionPasskeyAdd, nil))
		return err
	})
	for _, e := range []error{ErrInvalidToken, ErrPasskeyExists} {
		if errors.Is(err, e) {
			return SignIn{}, e
		}
	}
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: recover: %w", err)
	}
	if s.recovered != nil {
		if err := s.recovered(ctx, acc.ID); err != nil {
			// The passkey is stored. The error reaches the log, and a new
			// link runs the hook again.
			return SignIn{}, fmt.Errorf("auth: recover: recovered hook: %w", err)
		}
	}
	return in, nil
}
