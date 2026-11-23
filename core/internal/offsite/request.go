package offsite

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Setting up the copy in the web UI (docs/backup.md, "Kopie außer Haus"):
// the core writes a request into its runtime directory, the root service
// vos-backup-offsite-setup.service (started by its path unit) takes it
// with InstallRequest, removes it in any case and leaves a result file.
const (
	// RequestDirName is the folder of the request in the runtime directory
	// of the core (/run/vereinos).
	RequestDirName = "offsite-setup"
	// RequestFile is the name of the request in it.
	RequestFile = "request.json"
	// DefaultRequest is where the path unit looks.
	DefaultRequest = "/run/vereinos/" + RequestDirName + "/" + RequestFile
	// DefaultResultDir is the runtime directory of the root service.
	DefaultResultDir = "/run/vos-backup-offsite-setup"
	// ResultFile is the name of the result in it.
	ResultFile = "result.json"
	// DefaultTarget is the overview of the target for the core: host and
	// retention only, no path, no user, no password.
	DefaultTarget = "/etc/vereinos/backup-offsite.target.json"
	// DefaultLock makes the root service refuse every request of the web UI.
	DefaultLock = "/etc/vereinos/backup-offsite.lock"
	// MaxRequest is the largest request InstallRequest reads.
	MaxRequest = 8 << 10
)

// Actions of a request.
const (
	ActionSet = "set"
	ActionOff = "off"
)

// Codes of the result of a request.
const (
	SetupOK      = "ok"
	SetupInvalid = "invalid"
	SetupExists  = "exists"
	SetupLocked  = "locked"
	SetupFailed  = "failed"
)

// requestVersion is the only version of the request format.
const requestVersion = 1

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// NewRequestID returns 128 random bits in hex.
func NewRequestID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("offsite: request id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// Request is what the web UI asks root to do: set a target (with its
// access data) or switch the copy off.
type Request struct {
	V        int    `json:"v"`
	ID       string `json:"id"`
	Action   string `json:"action"`
	URL      string `json:"url,omitempty"`
	User     string `json:"user,omitempty"`
	Password Secret `json:"password,omitempty"`
	KeepDays int    `json:"keep_days,omitempty"`
	Replace  bool   `json:"replace,omitempty"`
}

// Config is the config a set request asks for.
func (r Request) Config() Config {
	return Config{Type: TypeWebDAV, URL: r.URL, User: r.User, Password: r.Password, KeepDays: r.KeepDays}
}

// Check validates r; an off request carries nothing but its id.
func (r Request) Check() error {
	switch {
	case r.V != requestVersion:
		return configErrorf("v must be %d", requestVersion)
	case !idPattern.MatchString(r.ID):
		return configErrorf("id must be 32 hex digits")
	}
	switch r.Action {
	case ActionSet:
		return r.Config().Check()
	case ActionOff:
		if r.URL != "" || r.User != "" || r.Password != "" || r.KeepDays != 0 || r.Replace {
			return configErrorf("an off request carries no target")
		}
		return nil
	}
	return configErrorf("action must be %q or %q", ActionSet, ActionOff)
}

// ParseRequest reads a request strictly: one JSON object, no unknown
// field, at most MaxRequest bytes. Errors never carry the content.
func ParseRequest(data []byte) (Request, error) {
	if len(data) > MaxRequest {
		return Request{}, configErrorf("request is larger than %d bytes", MaxRequest)
	}
	var r Request
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Request{}, configErrorf("request is not a JSON object with v, id, action and the target")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Request{}, configErrorf("request is not a single JSON object")
	}
	if err := r.Check(); err != nil {
		return Request{}, err
	}
	return r, nil
}

// ErrRequestPending means a request is there already.
var ErrRequestPending = errors.New("offsite: a request is pending")

// WriteRequest writes r as RequestFile into dir (made with mode 0700 if
// missing, never through a symlink), mode 0600. The file appears at once
// and complete: a temporary file gets the name by link(2), which fails if
// the name exists in any form (ErrRequestPending), as O_EXCL|O_NOFOLLOW
// would, without the path unit ever seeing half a file.
func WriteRequest(dir string, r Request) error {
	if err := r.Check(); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(data) > MaxRequest {
		return configErrorf("request is larger than %d bytes", MaxRequest)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("offsite: write request: %w", err)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.New("offsite: write request: the request directory is no directory")
	}
	if err := cleanRequests(dir, time.Now().Add(-staleRequestAge)); err != nil {
		return fmt.Errorf("offsite: write request: %w", err)
	}
	tmp, err := os.CreateTemp(dir, requestTempPrefix+"*")
	if err != nil {
		return fmt.Errorf("offsite: write request: %w", err)
	}
	defer os.Remove(tmp.Name())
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
	if err != nil {
		return fmt.Errorf("offsite: write request: %w", err)
	}
	if err := os.Link(tmp.Name(), filepath.Join(dir, RequestFile)); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrRequestPending
		}
		return fmt.Errorf("offsite: write request: %w", err)
	}
	return nil
}

// requestTempPrefix starts the temporary files of WriteRequest.
const requestTempPrefix = "." + RequestFile + "."

// staleRequestAge is how old a temporary file of WriteRequest must be
// before WriteRequest removes it; writing one takes milliseconds.
const staleRequestAge = 60 * time.Second

// CleanStaleRequests removes the temporary files WriteRequest leaves when
// the core stops while writing: regular files named like them, directly
// in dir; never symlinks, never RequestFile. A missing dir is no error.
// The core calls it once at its start, when no request is being written.
func CleanStaleRequests(dir string) error {
	return cleanRequests(dir, time.Time{})
}

// cleanRequests removes the temporary request files in dir last modified
// before before; the zero time removes all.
func cleanRequests(dir string, before time.Time) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("offsite: the request directory is no directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), requestTempPrefix) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() || (!before.IsZero() && !info.ModTime().Before(before)) {
			continue
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SetupResult is what the root service did with a request: ID and Action
// of the request (empty if it could not be read), when, ResultOK or
// ResultFailed and one of the Setup… codes.
type SetupResult struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Result string    `json:"result"`
	Code   string    `json:"code"`
}

// Valid tells whether r can be a result.
func (r SetupResult) Valid() bool {
	if r.At.IsZero() || (r.ID != "" && !idPattern.MatchString(r.ID)) {
		return false
	}
	if r.Action != "" && r.Action != ActionSet && r.Action != ActionOff {
		return false
	}
	switch r.Result {
	case ResultOK:
		return r.Code == SetupOK
	case ResultFailed:
		return r.Code == SetupInvalid || r.Code == SetupExists || r.Code == SetupLocked || r.Code == SetupFailed
	}
	return false
}

// maxSmall bounds the result and the target overview.
const maxSmall = 4 << 10

// WriteSetupResult writes r as ResultFile in dir at once, mode 0644: the
// core reads it.
func WriteSetupResult(dir string, r SetupResult) error {
	if !r.Valid() {
		return errors.New("offsite: invalid setup result")
	}
	return writePublic(dir, ResultFile, r)
}

// ReadSetupResult reads the result at path; ok is false if there is none.
func ReadSetupResult(path string) (r SetupResult, ok bool, err error) {
	ok, err = readSmall(path, &r)
	if err == nil && ok && !r.Valid() {
		return SetupResult{}, false, errors.New("offsite: the setup result is invalid")
	}
	return r, ok, err
}

// Target is the overview of the target for the core and the web UI: the
// host (with port), the retention and when it was set. Never a path, a
// user or a password: the user name may be personal data.
type Target struct {
	Host     string    `json:"host"`
	KeepDays int       `json:"keep_days"`
	At       time.Time `json:"at"`
}

// TargetOf returns the overview of c at at.
func TargetOf(c Config, at time.Time) (Target, error) {
	u, err := CheckURL(c.URL)
	if err != nil {
		return Target{}, err
	}
	return Target{Host: u.Host, KeepDays: c.KeepDays, At: at.UTC().Truncate(time.Second)}, nil
}

// Valid tells whether t can be an overview.
func (t Target) Valid() bool {
	u, err := url.Parse("https://" + t.Host + "/")
	return t.Host != "" && len(t.Host) <= 300 && !strings.ContainsFunc(t.Host, unicode.IsSpace) && err == nil &&
		u.Host == t.Host && u.User == nil && CheckKeepDays(t.KeepDays) == nil && !t.At.IsZero()
}

// WriteTarget writes t to path at once, mode 0644.
func WriteTarget(path string, t Target) error {
	if !t.Valid() {
		return errors.New("offsite: invalid target overview")
	}
	return writePublic(filepath.Dir(path), filepath.Base(path), t)
}

// ReadTarget reads the overview at path; ok is false if there is none.
func ReadTarget(path string) (t Target, ok bool, err error) {
	ok, err = readSmall(path, &t)
	if err == nil && ok && !t.Valid() {
		return Target{}, false, errors.New("offsite: the target overview is invalid")
	}
	return t, ok, err
}

// Locked tells whether the lock file at path exists, in any form. It only
// looks (Lstat).
func Locked(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// writePublic writes v as JSON to dir/name at once, mode 0644.
func writePublic(dir, name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return fmt.Errorf("offsite: write %s: %w", name, err)
	}
	_, err = tmp.Write(append(data, '\n'))
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, name))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("offsite: write %s: %w", name, err)
	}
	syncDir(dir)
	return nil
}

// readSmall reads a regular file of at most maxSmall bytes as JSON into
// v; ok is false if there is none.
func readSmall(path string, v any) (ok bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("offsite: read %s: %w", filepath.Base(path), err)
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("offsite: %s is no regular file", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("offsite: read %s: %w", filepath.Base(path), err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSmall+1))
	if err != nil {
		return false, fmt.Errorf("offsite: read %s: %w", filepath.Base(path), err)
	}
	if len(data) > maxSmall || json.Unmarshal(data, v) != nil {
		return false, fmt.Errorf("offsite: %s is invalid", filepath.Base(path))
	}
	return true, nil
}
