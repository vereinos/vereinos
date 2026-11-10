package modules

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/backup"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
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
// checked. CreatedAt comes from the file name.
type Backup struct {
	Module    string
	File      string
	Size      int64
	CreatedAt time.Time
}

// Backups returns the module backups of the supervisor, newest first. The
// whole answer is refused (ErrInvalid) if one entry fails a check: a file
// name that is no backup of its module, a negative size, or more than
// MaxBackups entries. Other fields, such as a path, are never passed on.
func (c *Client) Backups(ctx context.Context) ([]Backup, error) {
	status, body, err := c.call(ctx, http.MethodGet, backupsURL, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var top struct {
		Backups *[]struct {
			Module string `json:"module"`
			File   string `json:"file"`
			Size   *int64 `json:"size"`
		} `json:"backups"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Backups == nil || len(*top.Backups) > MaxBackups {
		return nil, ErrInvalid
	}
	out := make([]Backup, 0, len(*top.Backups))
	for _, w := range *top.Backups {
		kind, at, ok := backup.ParseFileName(w.File)
		if !ok || !manifest.ValidID(w.Module) || kind != backup.ModuleKind(w.Module) || w.Size == nil || *w.Size < 0 {
			return nil, ErrInvalid
		}
		out = append(out, Backup{Module: w.Module, File: w.File, Size: *w.Size, CreatedAt: at})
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
func (h *handler) backups(w http.ResponseWriter, r *http.Request) {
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
