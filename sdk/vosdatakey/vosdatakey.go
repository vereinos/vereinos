package vosdatakey

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

// KeySize is the size of the data key in its file, raw bytes, and of every
// key derived from it.
const KeySize = 32

var (
	// ErrKey means the data key file is missing or not KeySize bytes.
	ErrKey = errors.New("vosdatakey: data key unavailable")
	// ErrOpen means a sealed value does not open with this key and
	// additional data.
	ErrOpen = errors.New("vosdatakey: value does not open")
)

// Key is the data key of a module.
type Key struct {
	raw []byte
}

// Load reads the data key from path (VOS_DATA_KEY_FILE). Its content
// never appears in an error.
func Load(path string) (*Key, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: no file", ErrKey)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return nil, fmt.Errorf("%w: %w", ErrKey, err)
	}
	return New(raw)
}

// New takes a copy of a data key of KeySize bytes.
func New(raw []byte) (*Key, error) {
	if len(raw) != KeySize {
		return nil, fmt.Errorf("%w: %d bytes, want %d", ErrKey, len(raw), KeySize)
	}
	return &Key{raw: bytes.Clone(raw)}, nil
}

// derive is HKDF-SHA256 without salt. With a key of KeySize bytes and
// KeySize bytes out it cannot fail; an error is a bug.
func (k *Key) derive(info string) []byte {
	sub, err := hkdf.Key(sha256.New, k.raw, nil, info, KeySize)
	if err != nil {
		panic(fmt.Sprintf("vosdatakey: derive key: %v", err))
	}
	return sub
}

// Sub is the key of one purpose with AES-256-GCM.
type Sub struct {
	key  []byte
	aead cipher.AEAD
}

// Derive returns the key of the purpose info.
func (k *Key) Derive(info string) *Sub {
	key := k.derive(info)
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(fmt.Sprintf("vosdatakey: cipher: %v", err))
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(fmt.Sprintf("vosdatakey: gcm: %v", err))
	}
	return &Sub{key: key, aead: aead}
}

// Seal encrypts plain with a random nonce and returns
// nonce‖ciphertext‖tag. ad is additional data: the value opens only with
// the same ad. The error is always nil; it is there for a future source of
// nonces that can fail.
func (s *Sub) Seal(plain, ad []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	nonce := make([]byte, n, n+len(plain)+s.aead.Overhead())
	_, _ = rand.Read(nonce) // crypto/rand.Read never fails
	return s.aead.Seal(nonce, nonce, plain, ad), nil
}

// Open decrypts what Seal returned; ErrOpen and nil if the value, ad or
// the key differ.
func (s *Sub) Open(sealed, ad []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return nil, ErrOpen
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], ad)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}

// Bytes is a copy of the derived key, for a use other than AES-GCM (e.g.
// the IDs of a SEPA file).
func (s *Sub) Bytes() []byte { return bytes.Clone(s.key) }

// HMAC is HMAC-SHA256 of msg with the key of the purpose info, raw.
func (k *Key) HMAC(info string, msg []byte) []byte {
	h := hmac.New(sha256.New, k.derive(info))
	h.Write(msg)
	return h.Sum(nil)
}

// Check is HMAC(info, text) in hex. A module stores it (key_check) and
// compares it at start to notice a changed data key.
func (k *Key) Check(info, text string) string {
	return hex.EncodeToString(k.HMAC(info, []byte(text)))
}
