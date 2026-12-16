package supervisor

import (
	"cmp"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// BackupsPath is the endpoint with the module backups in the backup
// directory.
const BackupsPath = "/v1/backups"

// MaxBackups is the most entries GET BackupsPath returns, the newest.
const MaxBackups = 200

// BackupInfo is one module backup as GET BackupsPath reports it: no path,
// no content, no checksum. Checksum tells whether its .sha256 file is
// there, i.e. the backup is complete.
type BackupInfo struct {
	Module    string    `json:"module"`
	File      string    `json:"file"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
	Checksum  bool      `json:"checksum"`
}

// RunInfo is the marker of the last backup attempt of a module
// (backup.Run) as GET BackupsPath reports it.
type RunInfo struct {
	Module string    `json:"module"`
	At     time.Time `json:"at"`
	Result string    `json:"result"`
	Code   string    `json:"code"`
}

// backupsHandler answers GET BackupsPath from dir, the directory backup
// create uses without --out-dir.
type backupsHandler struct {
	dir string
	log *slog.Logger
}

func (h *backupsHandler) list(w http.ResponseWriter, _ *http.Request) {
	list, err := readBackups(h.dir)
	if err != nil {
		// The error names the path; the log does not.
		h.log.Error("reading the backup directory failed", "problem", backupsProblem(err))
		writeStatusError(w, http.StatusServiceUnavailable, "backups_unavailable")
		return
	}
	runs, err := readRuns(h.dir)
	if err != nil {
		h.log.Error("reading the run markers failed", "problem", backupsProblem(err))
		writeStatusError(w, http.StatusServiceUnavailable, "backups_unavailable")
		return
	}
	writeStatusJSON(w, http.StatusOK, struct {
		Backups  []BackupInfo `json:"backups"`
		LastRuns []RunInfo    `json:"last_runs"`
	}{list, runs})
}

// readRuns returns the run markers of the modules in dir, sorted by
// module; a missing dir has none.
func readRuns(dir string) ([]RunInfo, error) {
	out := []RunInfo{}
	if fi, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return out, nil
	} else if err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, errBackupsDir
	}
	runs, err := backup.ReadRuns(dir)
	if err != nil {
		return nil, err
	}
	for kind, r := range runs {
		if id, ok := backup.ModuleID(kind); ok {
			out = append(out, RunInfo{Module: id, At: r.At, Result: r.Result, Code: r.Code})
		}
	}
	slices.SortFunc(out, func(a, b RunInfo) int { return cmp.Compare(a.Module, b.Module) })
	if len(out) > MaxBackups {
		out = out[:MaxBackups]
	}
	return out, nil
}

// errBackupsDir means the backup directory is no directory or a symlink.
var errBackupsDir = errors.New("not a directory")

// backupsProblem names the kind of err without its path.
func backupsProblem(err error) string {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, errBackupsDir):
		return errBackupsDir.Error()
	}
	return "unreadable"
}

// readBackups returns the module backups in dir, newest first, at most
// MaxBackups. It opens no file and follows no symlink: only regular files
// whose name backup.ParseFileName takes as module-<id>, so no .part or
// .sha256 files. A missing dir is an empty list.
func readBackups(dir string) ([]BackupInfo, error) {
	out := []BackupInfo{}
	fi, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, errBackupsDir
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	sums := map[string]bool{}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), backup.SumSuffix) {
			sums[e.Name()] = true
		}
	}
	for _, e := range entries {
		kind, at, ok := backup.ParseFileName(e.Name())
		if !ok || !e.Type().IsRegular() {
			continue
		}
		id, ok := backup.ModuleID(kind)
		if !ok {
			continue
		}
		// Info is Lstat: a file replaced by a symlink meanwhile drops out.
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, BackupInfo{Module: id, File: e.Name(), Size: info.Size(), CreatedAt: at, Checksum: sums[e.Name()+backup.SumSuffix]})
	}
	slices.SortFunc(out, func(a, b BackupInfo) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.File, b.File))
	})
	if len(out) > MaxBackups {
		out = out[:MaxBackups]
	}
	return out, nil
}
