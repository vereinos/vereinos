package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

const (
	// KeyFile is the name of the core key in the data directory.
	KeyFile = "core.key"
	// KeySize is the length of the core key in bytes.
	KeySize = 32

	totpKeyInfo     = "vereinos totp v1"
	externalKeyInfo = "vereinos external client secret v1"
)

// KeyError means core.key exists but cannot be used: wrong size, too
// open permissions or unreadable. vos-core then refuses to start (exit
// code 2), because a new key would make every TOTP secret useless.
type KeyError struct {
	Path    string
	Problem string
}

func (e *KeyError) Error() string { return fmt.Sprintf("%s: %s", e.Path, e.Problem) }

// ErrKeyMissingWithData means core.key is missing although core.db exists.
// LoadKey then creates no key: a new one would make the encrypted module
// fields, TOTP secrets, the audit chain, the OIDC signature and the
// pairwise subjects useless without a word. vos-core refuses to start
// (exit code 2) and points to the backup and to `vos-core --new-core-key`.
var ErrKeyMissingWithData = errors.New("core.key is missing, but core.db exists")

// ErrKeyExists means CreateKey found a core.key and changed nothing.
var ErrKeyExists = errors.New("core.key exists")

// dbFile is the core database next to core.key. Its presence tells LoadKey
// that this is not the first start.
const dbFile = "core.db"

// LoadKey reads <dataDir>/core.key. If the file does not exist and neither
// does <dataDir>/core.db (first start), it creates one like CreateKey. If
// core.db exists, it creates nothing and returns an error wrapping
// ErrKeyMissingWithData. The key never reaches a log.
func LoadKey(dataDir string) ([]byte, error) {
	path := filepath.Join(dataDir, KeyFile)
	key, err := readKey(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	dbPath := filepath.Join(dataDir, dbFile)
	switch _, err := os.Lstat(dbPath); {
	case err == nil:
		return nil, fmt.Errorf("auth: %s: %w", path, ErrKeyMissingWithData)
	case !errors.Is(err, fs.ErrNotExist):
		// Fail safe: without knowing whether there is data, create nothing.
		return nil, fmt.Errorf("auth: check %s: %w", dbPath, err)
	}
	key, err = createKey(dataDir, path)
	if errors.Is(err, fs.ErrExist) {
		// Another start created it in between.
		return readKey(path)
	}
	return key, err
}

// CreateKey creates <dataDir>/core.key with KeySize random bytes and mode
// 0600, for `vos-core --new-core-key`. It never replaces an existing file:
// then it changes nothing and returns an error wrapping ErrKeyExists.
func CreateKey(dataDir string) error {
	path := filepath.Join(dataDir, KeyFile)
	_, err := createKey(dataDir, path)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("auth: %s: %w", path, ErrKeyExists)
	}
	return err
}

// createKey writes a new key to path (O_EXCL, so two callers at once cannot
// each write their own). If path exists, the error wraps fs.ErrExist.
func createKey(dataDir, path string) ([]byte, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("auth: create data directory: %w", err)
	}
	key := make([]byte, KeySize)
	_, _ = rand.Read(key) // never fails; crashes the program if the OS has no randomness
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("auth: create %s: %w", path, err)
	}
	_, werr := f.Write(key)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("auth: write %s: %w", path, werr)
	}
	return key, nil
}

// ReadKey reads <dataDir>/core.key like LoadKey but never creates one, for
// commands that work on an existing data directory (vos-core recover,
// vos-core audit verify). Without the file the error wraps fs.ErrNotExist.
func ReadKey(dataDir string) ([]byte, error) {
	key, err := readKey(filepath.Join(dataDir, KeyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("auth: %w", err)
	}
	return key, err
}

// readKey reads and checks an existing key file. It returns an error
// wrapping fs.ErrNotExist if there is none.
func readKey(path string) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil {
		return nil, &KeyError{Path: path, Problem: fmt.Sprintf("cannot be opened: %v", unwrapPath(err))}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, &KeyError{Path: path, Problem: fmt.Sprintf("cannot be read: %v", unwrapPath(err))}
	}
	if !info.Mode().IsRegular() {
		return nil, &KeyError{Path: path, Problem: "is not a regular file"}
	}
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm&^0o600 != 0 {
		return nil, &KeyError{Path: path, Problem: fmt.Sprintf("is accessible by others (mode %04o), allow only the owner (chmod 600)", perm)}
	}
	key, err := io.ReadAll(io.LimitReader(f, KeySize+1))
	if err != nil {
		return nil, &KeyError{Path: path, Problem: fmt.Sprintf("cannot be read: %v", unwrapPath(err))}
	}
	if len(key) != KeySize {
		return nil, &KeyError{Path: path, Problem: fmt.Sprintf("must hold exactly %d bytes; restore it from the backup, or delete it and set up TOTP again", KeySize)}
	}
	return key, nil
}

func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// newTOTPCipher derives the key for TOTP secrets from the core key.
func newTOTPCipher(coreKey []byte) (cipher.AEAD, error) {
	return deriveCipher(coreKey, totpKeyInfo)
}

// newExternalCipher derives the key for the client secrets of external
// providers from the core key, with a label of its own.
func newExternalCipher(coreKey []byte) (cipher.AEAD, error) {
	return deriveCipher(coreKey, externalKeyInfo)
}

func deriveCipher(coreKey []byte, info string) (cipher.AEAD, error) {
	if len(coreKey) != KeySize {
		return nil, fmt.Errorf("auth: core key must be %d bytes", KeySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, info, 32)
	if err != nil {
		return nil, fmt.Errorf("auth: derive key %q: %w", info, err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("auth: key %q: %w", info, err)
	}
	return cipher.NewGCM(block)
}

// sealSecret encrypts a TOTP secret; the account ID is bound as additional
// data, so a row copied to another account does not decrypt.
func sealSecret(aead cipher.AEAD, accountID string, secret []byte) []byte {
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(secret)+aead.Overhead())
	_, _ = rand.Read(nonce) // never fails; crashes the program if the OS has no randomness
	return aead.Seal(nonce, nonce, secret, []byte(accountID))
}

func openSecret(aead cipher.AEAD, accountID string, sealed []byte) ([]byte, error) {
	n := aead.NonceSize()
	if len(sealed) < n+aead.Overhead() {
		return nil, errors.New("sealed secret too short")
	}
	return aead.Open(nil, sealed[:n], sealed[n:], []byte(accountID))
}
