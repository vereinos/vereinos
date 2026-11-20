package offsite

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// SetupError is a request InstallRequest did not carry out, with its code.
// Its text names the reason, never a value of the request.
type SetupError struct {
	Code string
	err  error
}

func (e *SetupError) Error() string { return fmt.Sprintf("offsite: request %s: %v", e.Code, e.err) }

// Unwrap gives errors.Is the cause.
func (e *SetupError) Unwrap() error { return e.err }

func setupErr(code string, err error) error { return &SetupError{Code: code, err: err} }

// InstallPaths are the files InstallRequest reads and writes.
type InstallPaths struct {
	// Request is the request of the core; it is removed in any case.
	Request string
	// Config is the root config (WriteConfig), Lock the lock file, Target
	// the overview (WriteTarget).
	Config, Lock, Target string
	// ResultDir gets ResultFile; StatusDir holds the StatusFile of the
	// copy, which a new or no target makes stale.
	ResultDir, StatusDir string
}

// InstallRequest is the root part of setting up the copy in the web UI
// (vos-backup-offsite-setup.service). It takes the request only from a
// regular file, no symlink, at most MaxRequest bytes, in a directory, both
// owned by uid owner (the service user of the core), checks it like input
// from a stranger and removes it in any case. With a lock file it refuses
// (SetupLocked). Set writes the config (an existing one only with replace,
// else SetupExists) and the overview; off removes both. Either removes the
// status file, which belongs to the old target. The result, with the id
// of the request if it could be read, goes to ResultDir.
func InstallRequest(p InstallPaths, owner int, now time.Time) (res SetupResult, err error) {
	res = SetupResult{At: now.UTC().Truncate(time.Second), Result: ResultFailed, Code: SetupFailed}
	defer func() {
		if err == nil {
			res.Result, res.Code = ResultOK, SetupOK
		} else {
			var se *SetupError
			if errors.As(err, &se) {
				res.Code = se.Code
			}
		}
		if werr := WriteSetupResult(p.ResultDir, res); werr != nil {
			err = errors.Join(err, werr)
		}
	}()

	data, err := takeRequest(p.Request, owner)
	if err != nil {
		return res, err
	}
	res.ID = requestID(data)
	req, err := ParseRequest(data)
	if err != nil {
		return res, setupErr(SetupInvalid, err)
	}
	res.Action = req.Action
	if Locked(p.Lock) {
		return res, setupErr(SetupLocked, errors.New("the lock file exists"))
	}
	switch req.Action {
	case ActionSet:
		cfg := req.Config()
		if err := WriteConfig(p.Config, cfg, req.Replace); err != nil {
			if errors.Is(err, ErrConfigExists) {
				return res, setupErr(SetupExists, err)
			}
			return res, setupErr(SetupFailed, err)
		}
		t, err := TargetOf(cfg, now)
		if err == nil {
			err = WriteTarget(p.Target, t)
		}
		if err != nil {
			return res, setupErr(SetupFailed, err)
		}
	case ActionOff:
		for _, f := range []string{p.Config, p.Target} {
			if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return res, setupErr(SetupFailed, err)
			}
		}
	}
	if err := os.Remove(filepath.Join(p.StatusDir, StatusFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, setupErr(SetupFailed, err)
	}
	return res, nil
}

// requestID returns the id of a request that may be invalid otherwise, so
// the core learns of the refusal; "" if there is none.
func requestID(data []byte) string {
	var v struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(data, &v) != nil || !idPattern.MatchString(v.ID) {
		return ""
	}
	return v.ID
}

// takeRequest reads the request and removes it, whatever it is. The
// directory is opened as an os.Root: nothing outside it is read or
// removed, whatever the core puts in it.
func takeRequest(request string, owner int) (data []byte, err error) {
	dir, name := filepath.Split(filepath.Clean(request))
	if name == "" || name == "." || name == ".." {
		return nil, setupErr(SetupInvalid, errors.New("the request path names no file"))
	}
	dir = filepath.Clean(dir)
	checked, err := os.Lstat(dir)
	if err != nil {
		return nil, setupErr(SetupInvalid, err)
	}
	if !checked.IsDir() || !ownedBy(checked, owner) {
		return nil, setupErr(SetupInvalid, errors.New("the request directory is no directory of the service user"))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, setupErr(SetupInvalid, err)
	}
	defer root.Close()
	// Replaced between the check and the opening: nothing in it is touched.
	if di, err := root.Stat("."); err != nil || !os.SameFile(checked, di) {
		return nil, setupErr(SetupInvalid, errors.New("the request directory changed while it was read"))
	}
	defer func() {
		if rerr := root.Remove(name); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("offsite: remove the request: %w", rerr))
		}
	}()
	info, err := root.Lstat(name)
	switch {
	case err != nil:
		return nil, setupErr(SetupInvalid, err)
	case info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular():
		return nil, setupErr(SetupInvalid, errors.New("the request is no regular file"))
	case !ownedBy(info, owner):
		return nil, setupErr(SetupInvalid, errors.New("the request does not belong to the service user"))
	case info.Size() > MaxRequest:
		return nil, setupErr(SetupInvalid, fmt.Errorf("the request is larger than %d bytes", MaxRequest))
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, setupErr(SetupInvalid, err)
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, setupErr(SetupInvalid, errors.New("the request changed while it was read"))
	}
	data, err = io.ReadAll(io.LimitReader(f, MaxRequest+1))
	if err != nil {
		return nil, setupErr(SetupInvalid, err)
	}
	if len(data) > MaxRequest {
		return nil, setupErr(SetupInvalid, fmt.Errorf("the request is larger than %d bytes", MaxRequest))
	}
	return data, nil
}

// ownedBy reports whether info belongs to uid; true where files have no
// owner (Windows).
func ownedBy(info fs.FileInfo, uid int) bool {
	got, ok := fileUID(info)
	return !ok || got == uid
}
