package supervisor

import (
	"cmp"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/backup"
)

// BackupsPath is the endpoint with the module backups in the backup
// directory.
const BackupsPath = "/v1/backups"

// MaxBackups is the most entries GET BackupsPath returns, the newest.
const MaxBackups = 200

// BackupInfo is one module backup as GET BackupsPath reports it: no path,
// no content, no checksum.
type BackupInfo struct {
	Module    string    `json:"module"`
	File      string    `json:"file"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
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
	writeStatusJSON(w, http.StatusOK, struct {
		Backups []BackupInfo `json:"backups"`
	}{list})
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
		out = append(out, BackupInfo{Module: id, File: e.Name(), Size: info.Size(), CreatedAt: at})
	}
	slices.SortFunc(out, func(a, b BackupInfo) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.File, b.File))
	})
	if len(out) > MaxBackups {
		out = out[:MaxBackups]
	}
	return out, nil
}
