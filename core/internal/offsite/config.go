// Package offsite copies the encrypted backups to storage outside the
// server (docs/backup.md, "Kopie außer Haus"). The first and only target
// type is WebDAV (Nextcloud, Hetzner Storage Box, NAS), spoken with
// net/http and encoding/xml. The access data live only in a root file that
// systemd hands to the upload service as a credential; never in the
// database, the core process, arguments, the environment, logs or the
// status file.
package offsite

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Default paths of the package (packaging/systemd/vos-backup-offsite.service).
const (
	// DefaultConfig is the root file with the target and its access data.
	DefaultConfig = "/etc/vereinos/backup-offsite.json"
	// CredentialName is the name of the credential (LoadCredential=) that
	// holds DefaultConfig in the service.
	CredentialName = "offsite"
	// DefaultStatusDir is the state directory of the service.
	DefaultStatusDir = "/var/lib/vereinos-offsite"
	// StatusFile is the name of the status file in it.
	StatusFile = "status.json"
)

// TypeWebDAV is the only target type so far.
const TypeWebDAV = "webdav"

// Retention of the copies on the target, as backup.Rotate does it locally.
const (
	DefaultKeepDays = 30
	MaxKeepDays     = 3650
)

// maxConfig is far more than a config needs; a larger file is refused.
const maxConfig = 16 << 10

// Secret is a password. It prints as "[redacted]" with %v, %s and %#v and
// in slog, so it cannot get into a log or an error text by mistake; JSON
// has the value.
type Secret string

func (Secret) String() string   { return "[redacted]" }
func (Secret) GoString() string { return "[redacted]" }

// Config is the target of the copies.
type Config struct {
	Type     string `json:"type"`
	URL      string `json:"url"`
	User     string `json:"user"`
	Password Secret `json:"password"`
	KeepDays int    `json:"keep_days"`
}

// ErrConfig means the configuration is invalid; the message names the
// field, never a value.
var ErrConfig = errors.New("offsite: invalid configuration")

func configErrorf(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrConfig}, a...)...)
}

// CheckURL tells whether u may be a target: https, a host, no user or
// password, no query and no fragment. It returns the URL with a path that
// ends in "/", the folder the backups go into.
func CheckURL(raw string) (*url.URL, error) {
	if raw == "" || strings.ContainsFunc(raw, unicode.IsSpace) || strings.ContainsFunc(raw, unicode.IsControl) {
		return nil, configErrorf("url is empty or contains spaces")
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, configErrorf("url cannot be parsed")
	case u.Scheme != "https":
		return nil, configErrorf("url must start with https://")
	case u.Host == "" || u.Hostname() == "":
		return nil, configErrorf("url has no host")
	case u.User != nil:
		return nil, configErrorf("url must not contain a user or password; use --user and --password-stdin")
	case u.RawQuery != "" || u.ForceQuery:
		return nil, configErrorf("url must not contain a query (?…)")
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return nil, configErrorf("url must not contain a fragment (#…)")
	case u.Opaque != "":
		return nil, configErrorf("url cannot be parsed")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
		if u.RawPath != "" {
			u.RawPath += "/"
		}
	}
	return u, nil
}

// CheckUser tells whether name may be the user of HTTP basic
// authentication: not empty, no colon, no control characters.
func CheckUser(name string) error {
	if name == "" || len(name) > 256 || strings.Contains(name, ":") || strings.ContainsFunc(name, unicode.IsControl) {
		return configErrorf("user is empty, too long or contains a colon or control characters")
	}
	return nil
}

// CheckPassword tells whether p may be the password: not empty, no
// control characters, at most 1 KiB.
func CheckPassword(p Secret) error {
	if p == "" || len(p) > 1024 || strings.ContainsFunc(string(p), unicode.IsControl) {
		return configErrorf("password is empty, too long or contains control characters")
	}
	return nil
}

// CheckKeepDays tells whether n is a valid retention in days.
func CheckKeepDays(n int) error {
	if n < 1 || n > MaxKeepDays {
		return configErrorf("keep_days must be between 1 and %d", MaxKeepDays)
	}
	return nil
}

// Check validates c as a whole.
func (c Config) Check() error {
	if c.Type != TypeWebDAV {
		return configErrorf("type must be %q", TypeWebDAV)
	}
	if _, err := CheckURL(c.URL); err != nil {
		return err
	}
	if err := CheckUser(c.User); err != nil {
		return err
	}
	if err := CheckPassword(c.Password); err != nil {
		return err
	}
	return CheckKeepDays(c.KeepDays)
}

// ParseConfig reads a config and checks it. Errors never carry the
// content of the file.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, configErrorf("not a JSON object with type, url, user, password and keep_days")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Config{}, configErrorf("not a single JSON object")
	}
	if err := c.Check(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// ReadConfig reads and checks the config file at path. A file that
// cannot be read is CodeConfigInvalid too.
func ReadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, &Error{Op: "read config", Code: CodeConfigInvalid, err: err}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil {
		return Config{}, &Error{Op: "read config", Code: CodeConfigInvalid, err: err}
	}
	if len(data) > maxConfig {
		return Config{}, configErrorf("file is larger than %d bytes", maxConfig)
	}
	return ParseConfig(data)
}

// ErrConfigExists means WriteConfig found a config and was not asked to
// replace it.
var ErrConfigExists = errors.New("offsite: config exists")

// WriteConfig writes c to path at once, mode 0600: into a temporary file
// in the same folder that then gets the name. Without replace an existing
// file stays as it is (ErrConfigExists).
func WriteConfig(path string, c Config, replace bool) error {
	if err := c.Check(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("offsite: write config: %w", err)
	}
	// Mode first, content after: the secret is never in a readable file.
	err = tmp.Chmod(0o600)
	if err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if replace {
			err = os.Rename(tmp.Name(), path)
		} else {
			// A link fails if path exists, so a file made meanwhile stays too.
			err = os.Link(tmp.Name(), path)
			if errors.Is(err, fs.ErrExist) {
				_ = os.Remove(tmp.Name())
				return ErrConfigExists
			}
		}
	}
	_ = os.Remove(tmp.Name())
	if err != nil {
		return fmt.Errorf("offsite: write config: %w", err)
	}
	syncDir(filepath.Dir(path))
	return nil
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
