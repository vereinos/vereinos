package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/vereinos/vereinos/core/internal/jws"
	"github.com/vereinos/vereinos/core/internal/store"
)

// vapidKeyInfo is the HKDF label of the key that encrypts the VAPID key.
// It must never change: another label makes the stored key unreadable.
const vapidKeyInfo = "vereinos push vapid key v1"

// coreKeySize is the length of the core key (auth.KeySize).
const coreKeySize = 32

// tokenTTL is how long a VAPID token holds (RFC 8292 allows 24 hours).
const tokenTTL = 12 * time.Hour

// vapidAAD binds the sealed key to its table.
var vapidAAD = []byte("push_vapid_keys")

var b64 = base64.RawURLEncoding

func vapidCipher(coreKey []byte) (cipher.AEAD, error) {
	if len(coreKey) != coreKeySize {
		return nil, fmt.Errorf("push: core key must be %d bytes", coreKeySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, vapidKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("push: derive key: %w", err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("push: vapid key cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// loadVAPID returns the VAPID key. Without one it creates it; if it does
// not decrypt, it replaces it and deletes every subscription (and with
// them the queue) in the same transaction. Two processes starting at once
// serialise on the write transaction, so only one key is created.
func loadVAPID(ctx context.Context, st *store.Store, coreKey []byte, now time.Time, logger *slog.Logger) (*ecdsa.PrivateKey, error) {
	aead, err := vapidCipher(coreKey)
	if err != nil {
		return nil, err
	}
	var key *ecdsa.PrivateKey
	err = st.Tx(ctx, func(tx *sql.Tx) error {
		var sealed []byte
		err := tx.QueryRowContext(ctx, `SELECT private_enc FROM push_vapid_keys WHERE id = 1`).Scan(&sealed)
		switch {
		case err == nil:
			if key, err = openKey(aead, sealed); err == nil {
				return nil
			}
			res, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions`)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			logger.WarnContext(ctx, "push: the VAPID key does not decrypt with core.key; creating a new one, the devices have to subscribe again", "devices", n)
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		raw, err := priv.Bytes()
		if err != nil {
			return err
		}
		nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(raw)+aead.Overhead())
		_, _ = rand.Read(nonce) // never fails; crashes the program if the OS has no randomness
		sealed = aead.Seal(nonce, nonce, raw, vapidAAD)
		if _, err := tx.ExecContext(ctx, `INSERT INTO push_vapid_keys (id, private_enc, created_at) VALUES (1, ?, ?)
			ON CONFLICT (id) DO UPDATE SET private_enc = excluded.private_enc, created_at = excluded.created_at`, sealed, formatTime(now)); err != nil {
			return err
		}
		key = priv
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("push: vapid key: %w", err)
	}
	return key, nil
}

func openKey(aead cipher.AEAD, sealed []byte) (*ecdsa.PrivateKey, error) {
	n := aead.NonceSize()
	if len(sealed) < n+aead.Overhead() {
		return nil, errors.New("sealed key too short")
	}
	raw, err := aead.Open(nil, sealed[:n], sealed[n:], vapidAAD)
	if err != nil {
		return nil, err
	}
	return ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
}

// PublicKey returns the public VAPID key, base64url of the uncompressed
// point: the applicationServerKey of the browsers.
func (s *Service) PublicKey() string { return b64.EncodeToString(s.pub) }

// vapidClaims are the claims of a VAPID token (RFC 8292 §2).
type vapidClaims struct {
	Aud string `json:"aud"`
	Exp int64  `json:"exp"`
	Sub string `json:"sub"`
}

// authorization returns the Authorization header for a push to the
// service at origin (scheme://host of the endpoint).
func (s *Service) authorization(origin string) (string, error) {
	tok, err := jws.SignES256(s.key, "", vapidClaims{Aud: origin, Exp: s.now().Add(tokenTTL).Unix(), Sub: s.sub})
	if err != nil {
		return "", fmt.Errorf("push: vapid token: %w", err)
	}
	return "vapid t=" + tok + ", k=" + s.PublicKey(), nil
}
