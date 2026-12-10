package backuprestore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/backup"
)

// LocalBackup is a core backup in the backup directory.
type LocalBackup struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	Size      int64     `json:"size"`
	// Checksum: the .sha256 file lies next to it.
	Checksum bool `json:"checksum"`
}

// Progress is how far an upload or a check got, in bytes.
type Progress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// SessionView is the session as the browser sees it.
type SessionView struct {
	ID       string   `json:"id"`
	State    string   `json:"state"`
	Source   string   `json:"source"`
	Name     string   `json:"name,omitempty"`
	Progress Progress `json:"progress"`
	Code     string   `json:"code,omitempty"`
	Preview  *Preview `json:"preview,omitempty"`
}

// RunView is a restore vos-upgrade is working on.
type RunView struct {
	ID    string `json:"id"`
	Phase string `json:"phase"`
}

// ResultView is the last result of vos-upgrade restore with its log.
type ResultView struct {
	ID         string `json:"id"`
	Outcome    string `json:"outcome"`
	Code       string `json:"code"`
	Step       string `json:"step"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	Replays    int    `json:"replays"`
	Log        string `json:"log"`
}

// Status is the answer of GET Prefix.
type Status struct {
	// Available is false without vos-upgrade (development): a request is
	// then never taken (not_taken).
	Available bool          `json:"available"`
	UploadMax int64         `json:"upload_max"`
	PreBackup string        `json:"pre_backup"`
	Backups   []LocalBackup `json:"backups"`
	Session   *SessionView  `json:"session"`
	Run       *RunView      `json:"run"`
	Result    *ResultView   `json:"result"`
}

// Status returns the state of the restore for the account by: the
// session, a running restore, the last result and the core backups.
func (m *Manager) Status(ctx context.Context, by string) Status {
	if err := m.Ingest(ctx); err != nil {
		m.log.WarnContext(ctx, "backup restore: taking over result.json failed", "err", err)
	}
	m.sweep()
	st := Status{Available: m.Available(), UploadMax: m.opts.UploadMax, PreBackup: PreBackupOff, Backups: m.listBackups()}
	if backup.RecipientsState(m.opts.Recipients) == backup.RecipientsOK {
		st.PreBackup = PreBackupOK
	}
	m.mu.Lock()
	if s := m.s; s != nil {
		v := &SessionView{ID: s.id, State: s.state, Source: s.source, Name: s.name, Progress: Progress{Done: s.done, Total: s.total}, Code: s.code}
		if s.preview != nil {
			p := *s.preview
			p.YouExist = s.holders[by]
			v.Preview = &p
		}
		st.Session = v
	}
	m.mu.Unlock()
	if rs, ok := m.runState(); ok {
		st.Run = &RunView{ID: rs.ID, Phase: rs.Phase}
	}
	if r, err := m.readResult(); err == nil {
		st.Result = &ResultView{ID: r.ID, Outcome: r.Outcome, Code: r.Code, Step: r.Step, StartedAt: r.StartedAt,
			FinishedAt: r.FinishedAt, Replays: r.Replays, Log: m.readLog(r.ID)}
	}
	return st
}

// listBackups returns the core backups in the backup directory, newest
// first: regular files with a name as backup create writes it.
func (m *Manager) listBackups() []LocalBackup {
	out := []LocalBackup{}
	entries, err := os.ReadDir(m.opts.BackupDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		kind, at, ok := backup.ParseFileName(e.Name())
		if !ok || kind != backup.KindCore || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		sum, err := os.Lstat(filepath.Join(m.opts.BackupDir, e.Name()+backup.SumSuffix))
		out = append(out, LocalBackup{Name: e.Name(), CreatedAt: at, Size: info.Size(), Checksum: err == nil && sum.Mode().IsRegular()})
	}
	slices.SortFunc(out, func(a, b LocalBackup) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}
