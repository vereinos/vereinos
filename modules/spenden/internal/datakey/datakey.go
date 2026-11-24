// Package datakey is a stand-in for sdk/vosdatakey (job X1a) until that
// package is on main: Load, New and Check with the same signatures and
// the same results (HKDF-SHA256 without salt per info, HMAC-SHA256, hex).
// Once X1a is merged, the module imports
// codeberg.org/oerm/vereinos/sdk/vosdatakey instead and this package goes;
// TestCheckVector holds the value both must give.
package datakey

import (
	"bytes"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

// KeySize is the size of the data key in its file, raw bytes.
const KeySize = 32

// ErrKey means the data key file is missing or not KeySize bytes.
var ErrKey = errors.New("vosdatakey: data key unavailable")

// Key is the data key of the module.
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

// Check is HMAC-SHA256 of text with the key of the purpose info, in hex.
func (k *Key) Check(info, text string) string {
	sub, err := hkdf.Key(sha256.New, k.raw, nil, info, KeySize)
	if err != nil {
		panic(fmt.Sprintf("vosdatakey: derive key: %v", err))
	}
	h := hmac.New(sha256.New, sub)
	h.Write([]byte(text))
	return hex.EncodeToString(h.Sum(nil))
}
