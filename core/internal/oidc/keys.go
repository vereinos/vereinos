package oidc

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/store"
)

// keySize is the length of the core key (auth.KeySize).
const keySize = 32

// HKDF labels for the keys derived from core.key. They must never change:
// another label means other pairwise subjects and an unreadable signing key.
const (
	pairwiseInfo   = "vereinos oidc pairwise v1"
	signingKeyInfo = "vereinos oidc signing key v1"
	// moduleDataInfo is followed by 0x00 and the module ID; another label
	// would make the data a module encrypted unreadable.
	moduleDataInfo = "vereinos module data v1"
)

// ModuleDataKey returns the 32-byte data key of module moduleID, derived
// from coreKey: the same for the same core.key and ID, different for every
// module (sdk/datenschluessel.md).
func ModuleDataKey(coreKey []byte, moduleID string) ([]byte, error) {
	if !manifest.ValidID(moduleID) {
		return nil, fmt.Errorf("oidc: %q is not a module ID", moduleID)
	}
	return deriveKey(coreKey, moduleDataInfo+"\x00"+moduleID)
}

func deriveKey(coreKey []byte, info string) ([]byte, error) {
	if len(coreKey) != keySize {
		return nil, fmt.Errorf("oidc: core key must be %d bytes", keySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, info, 32)
	if err != nil {
		return nil, fmt.Errorf("oidc: derive key: %w", err)
	}
	return k, nil
}

// pairwise computes the subject of accountID for clientID (OIDC Core
// §8.1): base64url(HMAC-SHA256(k, client_id ‖ 0x00 ‖ account_id)). It is
// stable per client and says nothing about the account to anyone without
// core.key. Module IDs contain no 0x00, so the input is unambiguous.
func pairwise(k []byte, clientID, accountID string) string {
	m := hmac.New(sha256.New, k)
	m.Write([]byte(clientID))
	m.Write([]byte{0})
	m.Write([]byte(accountID))
	return b64.EncodeToString(m.Sum(nil))
}

func newKeyCipher(coreKey []byte) (cipher.AEAD, error) {
	k, err := deriveKey(coreKey, signingKeyInfo)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("oidc: signing key cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// newestKeyQuery selects the active signing key.
const newestKeyQuery = `SELECT kid, private_enc FROM oidc_signing_keys ORDER BY created_at DESC, kid LIMIT 1`

// loadSigningKey returns the newest signing key. Without one, or if it
// does not decrypt (core.key was replaced), it creates a new key; modules
// then fetch it from the JWKS. Two processes starting at once serialise on
// the write transaction, so only one key is created.
func loadSigningKey(ctx context.Context, st *store.Store, aead cipher.AEAD, now time.Time, logger *slog.Logger) (*signingKey, error) {
	var key *signingKey
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		var kid string
		var sealed []byte
		err := tx.QueryRowContext(ctx, newestKeyQuery).Scan(&kid, &sealed)
		switch {
		case err == nil:
			priv, err := openKey(aead, kid, sealed)
			if err == nil {
				key = &signingKey{kid: kid, priv: priv}
				return nil
			}
			logger.WarnContext(ctx, "oidc: the signing key does not decrypt with core.key; creating a new one", "kid", kid)
			if _, err := tx.ExecContext(ctx, `DELETE FROM oidc_signing_keys`); err != nil {
				return err
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		kid, err = thumbprint(&priv.PublicKey)
		if err != nil {
			return err
		}
		raw, err := priv.Bytes()
		if err != nil {
			return err
		}
		nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(raw)+aead.Overhead())
		_, _ = rand.Read(nonce) // never fails; crashes the program if the OS has no randomness
		sealed = aead.Seal(nonce, nonce, raw, []byte(kid))
		if _, err := tx.ExecContext(ctx, `INSERT INTO oidc_signing_keys (kid, private_enc, created_at) VALUES (?, ?, ?)`,
			kid, sealed, formatTime(now)); err != nil {
			return err
		}
		key = &signingKey{kid: kid, priv: priv}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("oidc: signing key: %w", err)
	}
	return key, nil
}

// openKey decrypts a sealed private key; the kid is bound as additional
// data.
func openKey(aead cipher.AEAD, kid string, sealed []byte) (*ecdsa.PrivateKey, error) {
	n := aead.NonceSize()
	if len(sealed) < n+aead.Overhead() {
		return nil, errors.New("sealed key too short")
	}
	raw, err := aead.Open(nil, sealed[:n], sealed[n:], []byte(kid))
	if err != nil {
		return nil, err
	}
	return ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
