// Package backupstatus tells whether the backups of this server are
// current (docs/backup.md, "Status in der Verwaltung"): per part, the core
// and each module with a database, the newest complete backup and the
// marker of the last run, and one level for the whole. It also serves the
// setup of the backup key in the web UI (handler.go). It only reads files
// and asks the supervisor; it keeps nothing.
package backupstatus

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/offsite"
)

// Levels of a report.
const (
	// LevelOK: every part has a complete backup younger than MaxAge and
	// its last run did not fail.
	LevelOK = "ok"
	// LevelWarning: a part has none younger than MaxAge, or its last run
	// failed; never within the grace period.
	LevelWarning = "warning"
	// LevelOff: the recipients file is not usable, so nothing is backed up.
	LevelOff = "off"
	// LevelUnknown: the supervisor did not answer; the core is judged
	// anyway and would give LevelWarning.
	LevelUnknown = "unknown"
)

// States of the supervisor in a report.
const (
	SupervisorOK          = modules.SupervisorOK
	SupervisorOff         = modules.SupervisorOff
	SupervisorUnavailable = modules.SupervisorUnavailable
)

// PartCore is the part of the core data.
const PartCore = "core"

// MaxAge is how old the newest backup of a part may be before it warns;
// it is also the grace period after a new recipients file.
const MaxAge = 48 * time.Hour

// Supervisor tells the installed modules and their backups;
// *modules.Client is one.
type Supervisor interface {
	Modules(ctx context.Context) ([]modules.Status, error)
	BackupOverview(ctx context.Context) (modules.BackupOverview, error)
}

// Options configures New.
type Options struct {
	// Recipients is the recipients file; empty means
	// backup.DefaultRecipients.
	Recipients string
	// CoreDir is the backup directory of the core (backup.OutDir with
	// VOS_BACKUP_DIR); required.
	CoreDir string
	// OffsiteConfig is the config of the copy off-site, only looked at
	// (never read); empty means offsite.DefaultConfig.
	OffsiteConfig string
	// OffsiteStatus is the status file of vos-backup-offsite; empty means
	// offsite.DefaultStatusDir/offsite.StatusFile.
	OffsiteStatus string
	// OffsiteTarget is the overview of the target (host, retention); empty
	// means offsite.DefaultTarget.
	OffsiteTarget string
	// OffsiteLock is the lock file that keeps the web UI from changing the
	// target, only looked at; empty means offsite.DefaultLock.
	OffsiteLock string
	// Supervisor is nil without supervisor_socket.
	Supervisor Supervisor
	// Now nil means time.Now.
	Now func() time.Time
	// Logger nil means slog.Default().
	Logger *slog.Logger
}

// Source reports the state of the backups (Report).
type Source struct {
	opts Options
	log  *slog.Logger
}

// New returns a source; it does no I/O.
func New(opts Options) (*Source, error) {
	if opts.CoreDir == "" {
		return nil, errors.New("backupstatus: needs the backup directory of the core")
	}
	opts.Recipients = cmp.Or(opts.Recipients, backup.DefaultRecipients)
	opts.OffsiteConfig = cmp.Or(opts.OffsiteConfig, offsite.DefaultConfig)
	opts.OffsiteStatus = cmp.Or(opts.OffsiteStatus, filepath.Join(offsite.DefaultStatusDir, offsite.StatusFile))
	opts.OffsiteTarget = cmp.Or(opts.OffsiteTarget, offsite.DefaultTarget)
	opts.OffsiteLock = cmp.Or(opts.OffsiteLock, offsite.DefaultLock)
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Source{opts: opts, log: cmp.Or(opts.Logger, slog.Default())}, nil
}

// Part is the state of the backups of one part: Part is PartCore or a
// module ID. LastOK is the time of the newest complete backup (with its
// checksum file), LastRun, Result and Code the marker of the last run;
// each nil or "" if there is none. AgeHours is the age of LastOK in whole
// hours. Warning tells whether this part makes the report warn.
type Part struct {
	Part     string     `json:"part"`
	LastOK   *time.Time `json:"last_ok"`
	LastRun  *time.Time `json:"last_run"`
	Result   string     `json:"result"`
	Code     string     `json:"code"`
	AgeHours *int       `json:"age_hours"`
	Warning  bool       `json:"warning"`
}

// Offsite is the state of the copy off-site (docs/backup.md, "Kopie außer
// Haus"): Configured tells that its config file exists; LastRun, Result
// and Code are the last run of vos-backup-offsite, LastOK its last
// success, each nil or "" if there is none. Unreadable tells that the
// status file exists but cannot be read. Target is the host and the
// retention of the target if the overview exists, Locked tells that the
// lock file keeps the web UI from changing it, Setup is the last request
// of the web UI since the start of the core (only the API fills it). It
// never affects Level: the copy off-site is optional and has its own
// check in the system state.
type Offsite struct {
	Configured bool           `json:"configured"`
	LastRun    *time.Time     `json:"last_run"`
	Result     string         `json:"result"`
	Code       string         `json:"code"`
	LastOK     *time.Time     `json:"last_ok"`
	Unreadable bool           `json:"unreadable"`
	Target     *OffsiteTarget `json:"target"`
	Locked     bool           `json:"locked"`
	Setup      *SetupState    `json:"setup"`
}

// OffsiteTarget is the target as the web UI shows it: no path, no user.
type OffsiteTarget struct {
	Host     string `json:"host"`
	KeepDays int    `json:"keep_days"`
}

// Report is the state of all backups. Key is backup.RecipientsState of
// the recipients file, Supervisor whether the module parts could be read.
// Grace tells that the recipients file is younger than MaxAge, so no part
// warns yet. Parts holds the core first, then the modules by ID. Only
// IDs, times and codes: no path, no key, no personal data.
type Report struct {
	Level      string  `json:"level"`
	Key        string  `json:"key"`
	Supervisor string  `json:"supervisor"`
	Grace      bool    `json:"grace"`
	Parts      []Part  `json:"parts"`
	Offsite    Offsite `json:"offsite"`
}

// Report reads the state now. It never fails: what cannot be read counts
// as missing, a supervisor that does not answer as SupervisorUnavailable.
func (s *Source) Report(ctx context.Context) Report {
	now := s.opts.Now()
	r := Report{Key: backup.RecipientsState(s.opts.Recipients), Supervisor: SupervisorOff}
	if r.Key == backup.RecipientsOK {
		if info, err := os.Stat(s.opts.Recipients); err == nil && now.Sub(info.ModTime()) < MaxAge {
			r.Grace = true
		}
	}
	r.Offsite, _ = s.Offsite(ctx)
	r.Parts = append(r.Parts, s.corePart(ctx))
	if s.opts.Supervisor != nil {
		mods, err := s.moduleParts(ctx)
		if err != nil {
			s.log.WarnContext(ctx, "backup status: the module backups are unavailable", "kind", errKind(err))
			r.Supervisor = SupervisorUnavailable
		} else {
			r.Supervisor = SupervisorOK
			r.Parts = append(r.Parts, mods...)
		}
	}
	warn := false
	for i := range r.Parts {
		p := &r.Parts[i]
		if p.LastOK != nil {
			h := max(0, int(now.Sub(*p.LastOK)/time.Hour))
			p.AgeHours = &h
		}
		p.Warning = r.Key == backup.RecipientsOK && !r.Grace &&
			(p.LastOK == nil || now.Sub(*p.LastOK) >= MaxAge || p.Result == backup.RunFailed)
		warn = warn || p.Warning
	}
	switch {
	case r.Key != backup.RecipientsOK:
		r.Level = LevelOff
	case warn:
		r.Level = LevelWarning
	case r.Supervisor == SupervisorUnavailable:
		r.Level = LevelUnknown
	default:
		r.Level = LevelOK
	}
	return r
}

// Offsite reads the state of the copy off-site; the error tells that the
// status file exists but cannot be read (Unreadable is set then).
func (s *Source) Offsite(ctx context.Context) (Offsite, error) {
	o := Offsite{Configured: offsite.Configured(s.opts.OffsiteConfig), Locked: offsite.Locked(s.opts.OffsiteLock)}
	if t, ok, err := offsite.ReadTarget(s.opts.OffsiteTarget); err != nil {
		s.log.WarnContext(ctx, "backup status: the overview of the off-site target is unreadable")
	} else if ok {
		o.Target = &OffsiteTarget{Host: t.Host, KeepDays: t.KeepDays}
	}
	st, ok, err := offsite.ReadStatus(s.opts.OffsiteStatus)
	if err != nil {
		s.log.WarnContext(ctx, "backup status: the status of the off-site copy is unreadable")
		o.Unreadable = true
		return o, err
	}
	if ok {
		at := st.At
		o.LastRun, o.Result, o.Code, o.LastOK = &at, st.Result, st.Code, st.LastOK
	}
	return o, nil
}

func (s *Source) corePart(ctx context.Context) Part {
	p := Part{Part: PartCore}
	at, ok, err := backup.NewestComplete(s.opts.CoreDir, backup.KindCore)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.log.WarnContext(ctx, "backup status: the backup directory of the core is unreadable", "kind", errKind(err))
	}
	if ok {
		p.LastOK = &at
	}
	runs, err := backup.ReadRuns(s.opts.CoreDir)
	if err != nil {
		s.log.WarnContext(ctx, "backup status: the run marker of the core is unreadable", "kind", errKind(err))
	}
	if run, ok := runs[backup.KindCore]; ok {
		p.setRun(run)
	}
	return p
}

func (p *Part) setRun(r backup.Run) {
	at := r.At
	p.LastRun, p.Result, p.Code = &at, r.Result, r.Code
}

// moduleParts returns a part for each installed module with a database:
// postgres as the supervisor names it, any other (sqlite) once it has a
// backup or a run marker. A removed module with old backups has none.
func (s *Source) moduleParts(ctx context.Context) ([]Part, error) {
	mods, err := s.opts.Supervisor.Modules(ctx)
	if err != nil {
		return nil, err
	}
	ov, err := s.opts.Supervisor.BackupOverview(ctx)
	if err != nil {
		return nil, err
	}
	parts := map[string]*Part{}
	installed := map[string]bool{}
	for _, m := range mods {
		installed[m.ID] = true
		if m.Database != "" {
			parts[m.ID] = &Part{Part: m.ID}
		}
	}
	part := func(id string) *Part {
		if !installed[id] {
			return nil
		}
		if parts[id] == nil {
			parts[id] = &Part{Part: id}
		}
		return parts[id]
	}
	for _, b := range ov.Backups {
		if p := part(b.Module); p != nil && b.Checksum && (p.LastOK == nil || b.CreatedAt.After(*p.LastOK)) {
			at := b.CreatedAt
			p.LastOK = &at
		}
	}
	for _, r := range ov.LastRuns {
		if p := part(r.Module); p != nil {
			p.setRun(r.Run)
		}
	}
	out := make([]Part, 0, len(parts))
	for _, p := range parts {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Part) int { return cmp.Compare(a.Part, b.Part) })
	return out, nil
}

// Summary is the report in the few values an overview of the system needs:
// Configured is a usable recipients file; LastSuccess the newest complete
// backup of the part whose newest is oldest (zero if a part has none);
// LastFailure and FailureCode the newest failed last run of any part
// (zero and "" if none failed).
type Summary struct {
	Configured  bool
	LastSuccess time.Time
	LastFailure time.Time
	FailureCode string
}

// Summary sums the report up.
func (r Report) Summary() Summary {
	s := Summary{Configured: r.Key == backup.RecipientsOK}
	complete := len(r.Parts) > 0
	for _, p := range r.Parts {
		switch {
		case p.LastOK == nil:
			complete = false
		case s.LastSuccess.IsZero() || p.LastOK.Before(s.LastSuccess):
			s.LastSuccess = *p.LastOK
		}
		if p.Result == backup.RunFailed && p.LastRun.After(s.LastFailure) {
			s.LastFailure, s.FailureCode = *p.LastRun, p.Code
		}
	}
	if !complete {
		s.LastSuccess = time.Time{}
	}
	return s
}

// errKind is what the log says about a failure: only its kind, since
// error texts of files and sockets carry paths (as errKind of syshealth).
func errKind(err error) string {
	// *net.OpError and *net.DNSError, not net.Error: syscall.Errno is a
	// net.Error too.
	var operr *net.OpError
	var dnserr *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, fs.ErrNotExist):
		return "not_found"
	case errors.Is(err, fs.ErrPermission):
		return "permission"
	case errors.Is(err, syscall.ECONNREFUSED), errors.As(err, &operr), errors.As(err, &dnserr):
		return "unreachable"
	}
	return "failed"
}
