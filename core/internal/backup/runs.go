package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// StatusDir is the directory in a backup directory that holds the marker
// of the last run of each kind: <kind>.json.
const StatusDir = ".status"

// Results of a run.
const (
	RunOK     = "ok"
	RunFailed = "failed"
)

// Codes of a failed run that the core sets itself; the supervisor uses
// the codes of its jobs.
const (
	CodeNoRecipients         = "no_recipients"
	CodeRecipientsUnreadable = "recipients_unreadable"
	CodeLocked               = "locked"
	CodeInterrupted          = "interrupted"
	CodeFailed               = "failed"
)

// maxRunFile limits a marker; real ones have about 80 bytes.
const maxRunFile = 1 << 10

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Run is the marker of the last backup attempt of one kind: no path, no
// message, only time, result and, for RunFailed, a code.
type Run struct {
	At     time.Time `json:"at"`
	Result string    `json:"result"`
	Code   string    `json:"code"`
}

// Valid reports whether r is a marker as WriteRun writes it.
func (r Run) Valid() bool {
	switch {
	case r.At.IsZero():
		return false
	case r.Result == RunOK:
		return r.Code == ""
	case r.Result == RunFailed:
		return codePattern.MatchString(r.Code)
	}
	return false
}

// OKRun and FailedRun return the marker of a run at at.
func OKRun(at time.Time) Run { return Run{At: at.UTC().Truncate(time.Second), Result: RunOK} }

// FailedRun returns the marker of a failed run with code; an invalid code
// becomes CodeFailed.
func FailedRun(at time.Time, code string) Run {
	if !codePattern.MatchString(code) {
		code = CodeFailed
	}
	return Run{At: at.UTC().Truncate(time.Second), Result: RunFailed, Code: code}
}

// WriteRun writes the marker of kind into StatusDir of the backup
// directory dir (mode 0700, created if needed), as a file of mode 0600
// that replaces the old one at once.
func WriteRun(dir, kind string, r Run) error {
	if !ValidKind(kind) || !r.Valid() {
		return fmt.Errorf("backup: invalid run marker for %q", kind)
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	sd := filepath.Join(dir, StatusDir)
	if err := os.Mkdir(sd, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("backup: run marker: %w", err)
	}
	if info, err := os.Lstat(sd); err != nil || !info.IsDir() {
		return fmt.Errorf("backup: run marker: %s is no directory", StatusDir)
	}
	tmp, err := os.CreateTemp(sd, "."+kind+".*")
	if err != nil {
		return fmt.Errorf("backup: run marker: %w", err)
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(sd, kind+".json"))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("backup: run marker: %w", err)
	}
	return nil
}

// ReadRuns returns the valid markers in StatusDir of dir by kind. Missing
// directories are no markers; a marker that is no regular file, too large
// or invalid is left out.
func ReadRuns(dir string) (map[string]Run, error) {
	out := map[string]Run{}
	sd := filepath.Join(dir, StatusDir)
	if info, err := os.Lstat(sd); errors.Is(err, fs.ErrNotExist) {
		return out, nil
	} else if err != nil {
		return nil, err
	} else if !info.IsDir() {
		return out, nil
	}
	entries, err := os.ReadDir(sd)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		kind, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !ValidKind(kind) || !e.Type().IsRegular() {
			continue
		}
		if r, ok := readRun(filepath.Join(sd, e.Name())); ok {
			out[kind] = r
		}
	}
	return out, nil
}

func readRun(path string) (Run, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Run{}, false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxRunFile {
		return Run{}, false
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(f); err != nil {
		return Run{}, false
	}
	var r Run
	dec := json.NewDecoder(&buf)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil || !r.Valid() {
		return Run{}, false
	}
	return r, true
}

// NewestComplete returns the time of the newest backup of kind in dir
// whose checksum file is there too, from the file names; ok is false if
// there is none. Symlinks and other files are never followed.
func NewestComplete(dir, kind string) (at time.Time, ok bool, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	names := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.Type().IsRegular() {
			names[e.Name()] = true
		}
	}
	for name := range names {
		k, t, valid := ParseFileName(name)
		if valid && k == kind && names[name+SumSuffix] && (!ok || t.After(at)) {
			at, ok = t, true
		}
	}
	return at, ok, nil
}
