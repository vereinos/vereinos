package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// BackupsPath lists the module backups of the supervisor, for the same
// rights as GET Prefix.
const BackupsPath = Prefix + "/backups"

// backupsURL is the endpoint of vos-supervisor serve; the host is not used.
const backupsURL = "http://supervisor/v1/backups"

// MaxBackups is the most backups the core accepts in one answer; the
// supervisor sends at most that many.
const MaxBackups = 200

// Backup is one module backup in the backup directory of the supervisor,
// checked. CreatedAt comes from the file name; Checksum tells whether its
// checksum file is there.
type Backup struct {
	Module    string
	File      string
	Size      int64
	CreatedAt time.Time
	Checksum  bool
}

// BackupRun is the marker of the last backup attempt of a module, checked
// (backup.Run).
type BackupRun struct {
	Module string
	backup.Run
}

// BackupOverview is the answer of GET /v1/backups of the supervisor.
type BackupOverview struct {
	Backups  []Backup
	LastRuns []BackupRun
}

// Backups returns the module backups of the supervisor, newest first
// (BackupOverview).
func (c *Client) Backups(ctx context.Context) ([]Backup, error) {
	o, err := c.BackupOverview(ctx)
	return o.Backups, err
}

// BackupOverview returns the module backups of the supervisor, newest
// first, and the markers of the last runs. The whole answer is refused
// (ErrInvalid) if one entry fails a check: a file name that is no backup
// of its module, a negative size, a marker of an invalid module, result,
// code or time, two markers of one module, or more than MaxBackups
// entries of either. Other fields, such as a path, are never passed on.
// An answer without last_runs has no markers.
func (c *Client) BackupOverview(ctx context.Context) (BackupOverview, error) {
	status, body, err := c.call(ctx, http.MethodGet, backupsURL, nil)
	if err != nil {
		return BackupOverview{}, err
	}
	if status != http.StatusOK {
		return BackupOverview{}, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var top struct {
		Backups *[]struct {
			Module   string `json:"module"`
			File     string `json:"file"`
			Size     *int64 `json:"size"`
			Checksum bool   `json:"checksum"`
		} `json:"backups"`
		LastRuns []struct {
			Module string    `json:"module"`
			At     time.Time `json:"at"`
			Result string    `json:"result"`
			Code   string    `json:"code"`
		} `json:"last_runs"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Backups == nil || len(*top.Backups) > MaxBackups || len(top.LastRuns) > MaxBackups {
		return BackupOverview{}, ErrInvalid
	}
	out := BackupOverview{Backups: make([]Backup, 0, len(*top.Backups)), LastRuns: make([]BackupRun, 0, len(top.LastRuns))}
	for _, w := range *top.Backups {
		kind, at, ok := backup.ParseFileName(w.File)
		if !ok || !manifest.ValidID(w.Module) || kind != backup.ModuleKind(w.Module) || w.Size == nil || *w.Size < 0 {
			return BackupOverview{}, ErrInvalid
		}
		out.Backups = append(out.Backups, Backup{Module: w.Module, File: w.File, Size: *w.Size, CreatedAt: at, Checksum: w.Checksum})
	}
	seen := map[string]bool{}
	for _, w := range top.LastRuns {
		r := backup.Run{At: w.At, Result: w.Result, Code: w.Code}
		if !manifest.ValidID(w.Module) || seen[w.Module] || !r.Valid() {
			return BackupOverview{}, ErrInvalid
		}
		seen[w.Module] = true
		out.LastRuns = append(out.LastRuns, BackupRun{Module: w.Module, Run: r})
	}
	return out, nil
}

type backupJSON struct {
	Module    string `json:"module"`
	File      string `json:"file"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

// backups lists the module backups, all or those of ?module=<id>. It only
// reads, so it records nothing in the audit log, like list.
func (h *Handler) backups(w http.ResponseWriter, r *http.Request) {
	if !h.mayRead(w, r) {
		return
	}
	q := r.URL.Query()
	module := q.Get("module")
	if q.Has("module") && !manifest.ValidID(module) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	list, err := sup.Backups(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the backups", err)
		return
	}
	out := make([]backupJSON, 0, len(list))
	for _, b := range list {
		if module != "" && b.Module != module {
			continue
		}
		out = append(out, backupJSON{Module: b.Module, File: b.File, Size: b.Size, CreatedAt: b.CreatedAt.UTC().Format(time.RFC3339)})
	}
	writeJSON(w, http.StatusOK, struct {
		Backups []backupJSON `json:"backups"`
	}{out})
}
