package push

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

// Message encryption for web push (RFC 8291) in the content coding
// aes128gcm (RFC 8188): one record of recordSize bytes, padding delimiter
// 0x02, no further padding.
const (
	recordSize = 4096
	saltLen    = 16
	authLen    = 16
	pointLen   = 65
	// headerLen is salt ‖ rs ‖ idlen ‖ keyid (the sender's public key).
	headerLen = saltLen + 4 + 1 + pointLen
	tagLen    = 16
	// MaxPlaintext keeps the whole body within the 4096 bytes every push
	// service accepts.
	MaxPlaintext = recordSize - headerLen - 1 - tagLen
)

// ErrTooLarge means the plaintext exceeds MaxPlaintext.
var ErrTooLarge = errors.New("push: payload too large")

// encrypt encrypts plaintext for the browser key uaPublic (uncompressed
// P-256 point) and its auth secret with a fresh sender key and salt.
func encrypt(plaintext, uaPublic, authSecret []byte) ([]byte, error) {
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("push: sender key: %w", err)
	}
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt) // never fails; crashes the program if the OS has no randomness
	return encryptWith(plaintext, uaPublic, authSecret, asPriv, salt)
}

// encryptWith is encrypt with a given sender key and salt (RFC 8291 §3.4,
// §4; the test vectors of appendix A use fixed ones).
func encryptWith(plaintext, uaPublic, authSecret []byte, asPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(plaintext) > MaxPlaintext {
		return nil, ErrTooLarge
	}
	if len(authSecret) != authLen || len(salt) != saltLen {
		return nil, errors.New("push: auth secret and salt must be 16 bytes")
	}
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, fmt.Errorf("push: browser key: %w", err)
	}
	secret, err := asPriv.ECDH(ua)
	if err != nil {
		return nil, fmt.Errorf("push: ecdh: %w", err)
	}
	asPublic := asPriv.PublicKey().Bytes()
	cek, nonce, err := deriveKeys(secret, authSecret, salt, uaPublic, asPublic)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("push: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("push: cipher: %w", err)
	}
	out := make([]byte, headerLen, headerLen+len(plaintext)+1+tagLen)
	copy(out, salt)
	binary.BigEndian.PutUint32(out[saltLen:], recordSize)
	out[saltLen+4] = pointLen
	copy(out[saltLen+5:], asPublic)
	// A single record: the sequence number is 0, so the nonce is used as is.
	record := append(append(make([]byte, 0, len(plaintext)+1), plaintext...), 0x02)
	return gcm.Seal(out, nonce, record, nil), nil
}

// deriveKeys returns the content encryption key and the nonce (RFC 8291
// §3.3, §3.4 and RFC 8188 §2.2, §2.3).
func deriveKeys(ecdhSecret, authSecret, salt, uaPublic, asPublic []byte) (cek, nonce []byte, err error) {
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPublic...), asPublic...)
	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, nil, fmt.Errorf("push: derive ikm: %w", err)
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, nil, fmt.Errorf("push: derive prk: %w", err)
	}
	if cek, err = hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16); err != nil {
		return nil, nil, fmt.Errorf("push: derive cek: %w", err)
	}
	if nonce, err = hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12); err != nil {
		return nil, nil, fmt.Errorf("push: derive nonce: %w", err)
	}
	return cek, nonce, nil
}
