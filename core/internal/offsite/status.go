package offsite

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// Results of a run.
const (
	ResultOK     = "ok"
	ResultFailed = "failed"
)

// maxStatus is far more than a status file needs.
const maxStatus = 4 << 10

var statusCodePattern = regexp.MustCompile(`^[a-z][a-z_]{0,39}$`)

// Status is the result of the last run: when, ok or failed with its code,
// when the last run succeeded and how many backups it uploaded. No URL, no
// user, no path.
type Status struct {
	At       time.Time  `json:"at"`
	Result   string     `json:"result"`
	Code     string     `json:"code"`
	LastOK   *time.Time `json:"last_ok"`
	Uploaded int        `json:"uploaded"`
}

// Valid tells whether s can be a status of a run.
func (s Status) Valid() bool {
	switch {
	case s.At.IsZero() || s.Uploaded < 0:
		return false
	case s.Result == ResultOK:
		return s.Code == "" && s.LastOK != nil
	case s.Result == ResultFailed:
		return statusCodePattern.MatchString(s.Code)
	}
	return false
}

// NewStatus returns the status of a run at at that ended with err (nil
// for success), keeping LastOK of prev after a failure.
func NewStatus(at time.Time, err error, uploaded int, prev *Status) Status {
	at = at.UTC().Truncate(time.Second)
	s := Status{At: at, Uploaded: uploaded}
	if err == nil {
		s.Result, s.LastOK = ResultOK, &at
		return s
	}
	s.Result, s.Code = ResultFailed, CodeOf(err)
	if !slices.Contains(Codes, s.Code) {
		s.Code = CodeFailed
	}
	if prev != nil && prev.LastOK != nil {
		t := *prev.LastOK
		s.LastOK = &t
	}
	return s
}

// ReadStatus reads the status file at path; ok is false if there is none.
// A file that is no regular file, too large or invalid is an error.
func ReadStatus(path string) (s Status, ok bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Status{}, false, nil
	}
	if err != nil {
		return Status{}, false, fmt.Errorf("offsite: read status: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Status{}, false, errors.New("offsite: the status file is no regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return Status{}, false, fmt.Errorf("offsite: read status: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxStatus+1))
	if err != nil {
		return Status{}, false, fmt.Errorf("offsite: read status: %w", err)
	}
	if len(data) > maxStatus || json.Unmarshal(data, &s) != nil || !s.Valid() {
		return Status{}, false, errors.New("offsite: the status file is invalid")
	}
	return s, true, nil
}

// WriteStatus writes s as StatusFile in dir at once: mode 0644, so the
// core can read it, in a folder that must exist.
func WriteStatus(dir string, s Status) error {
	if !s.Valid() {
		return errors.New("offsite: invalid status")
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+StatusFile+".*")
	if err != nil {
		return fmt.Errorf("offsite: write status: %w", err)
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
		err = os.Rename(tmp.Name(), filepath.Join(dir, StatusFile))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("offsite: write status: %w", err)
	}
	syncDir(dir)
	return nil
}

// Configured tells whether the config file at path exists as a regular
// file. It only looks (Lstat) and never reads it: the core may not.
func Configured(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}
