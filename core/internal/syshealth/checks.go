package syshealth

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vereinos/vereinos/core/internal/certs"
	"github.com/vereinos/vereinos/core/internal/modules"
)

// Thresholds of the checks (docs/systemzustand.md).
const (
	BackupWarnAge  = 48 * time.Hour
	BackupErrorAge = 7 * 24 * time.Hour

	CertWarnLeft  = 14 * 24 * time.Hour
	CertErrorLeft = 3 * 24 * time.Hour

	DiskWarnPercent  = 85
	DiskErrorPercent = 95
	DiskWarnFree     = 2 << 30
	DiskErrorFree    = 500 << 20
)

// Codes of the checks; the web UI has a text for each under
// system.code.<code>.
const (
	CodeOK                  = "ok"
	CodeBackupMissing       = "backup_missing"
	CodeBackupStale         = "backup_stale"
	CodeBackupFailed        = "backup_failed"
	CodeBackupUnreadable    = "backup_unreadable"
	CodeOffsiteOff          = "offsite_off"
	CodeOffsiteMissing      = "offsite_missing"
	CodeOffsiteStale        = "offsite_stale"
	CodeOffsiteFailed       = "offsite_failed"
	CodeTLSOff              = "tls_off"
	CodeTLSPending          = "tls_pending"
	CodeTLSPaused           = "tls_paused"
	CodeTLSExpiring         = "tls_expiring"
	CodeTLSUnreadable       = "tls_unreadable"
	CodeDiskLow             = "disk_low"
	CodeDiskUnreadable      = "disk_unreadable"
	CodeDiskUnsupported     = "disk_unsupported"
	CodeModuleDown          = "module_down"
	CodeModuleUpdate        = "module_update"
	CodeSupervisorDown      = "supervisor_unreachable"
	CodeSupervisorOff       = "supervisor_off"
	CodeUpdateNotConfigured = "update_not_configured"
	CodeUpdateAvailable     = "core_update_available"
	CodeUpdateCheckFailed   = "update_check_failed"
)

// BackupState is what a backup source knows. Configured is false while
// backups are not set up; a zero time means never.
type BackupState struct {
	Configured  bool
	LastSuccess time.Time
	LastFailure time.Time
	// FailureCode is a short code of the last failure, "" if unknown.
	FailureCode string
}

// BackupSource tells the state of the backups of the core.
type BackupSource interface {
	BackupState(ctx context.Context) (BackupState, error)
}

// OffsiteState is what the source of the off-site copy knows (the status
// file of vos-backup-offsite). Configured is false without its config; a
// zero time means never.
type OffsiteState struct {
	Configured bool
	LastRun    time.Time
	LastOK     time.Time
	// Failed tells that the last run failed, with the short code Code.
	Failed bool
	Code   string
}

// OffsiteSource tells the state of the copy of the backups off-site; an
// error means its status file could not be read.
type OffsiteSource interface {
	OffsiteState(ctx context.Context) (OffsiteState, error)
}

// CertSource lists the hosts of the certificate manager (certs.Status).
type CertSource func(ctx context.Context) ([]certs.HostStatus, error)

// ModuleSource is what the check asks the supervisor (*modules.Client).
type ModuleSource interface {
	Modules(ctx context.Context) ([]modules.Status, error)
	Catalog(ctx context.Context) ([]modules.CatalogModule, error)
}

// UpdateSource tells the newest version of the core newer than the
// running one ("" for none) and its kind (security or feature).
type UpdateSource interface {
	Latest(ctx context.Context) (version, kind string, err error)
}

// Disk is a folder whose file system is checked; Area names it in the
// answer ("data", "docker") instead of the path.
type Disk struct {
	Area string
	Path string
}

// Usage is the size of a file system in bytes; Free counts blocks
// reserved for root, Avail does not.
type Usage struct {
	Total, Free, Avail uint64
}

// ErrUnsupported is what Statfs returns where the system has no statfs.
var ErrUnsupported = errors.New("syshealth: statfs is not supported on this system")

// errKind is what the log says about a failed source: only the kind of
// failure, since error texts of sockets, files or URLs carry paths and
// hosts.
func errKind(err error) string {
	// *net.OpError and *net.DNSError, not net.Error: a bare syscall.Errno
	// is a net.Error too.
	var operr *net.OpError
	var dnserr *net.DNSError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED):
		return "unreachable"
	case errors.Is(err, fs.ErrPermission):
		return "permission"
	case errors.As(err, &operr), errors.As(err, &dnserr):
		return "network"
	}
	return "failed"
}

// errStatfsBusy means the statfs of the last run on that path has not
// returned yet.
var errStatfsBusy = errors.New("syshealth: statfs still running")

// statfsWithin calls statfs but gives up when ctx ends: statfs on a hung
// mount cannot be cancelled and would otherwise hold every later run.
// At most one call per path is open, so a mount that hangs for good
// does not pile up one blocked thread per run.
func (s *Service) statfsWithin(ctx context.Context, path string) (Usage, error) {
	v, _ := s.statfsBusy.LoadOrStore(path, new(atomic.Bool))
	busy := v.(*atomic.Bool)
	if !busy.CompareAndSwap(false, true) {
		return Usage{}, errStatfsBusy
	}
	type result struct {
		u   Usage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		u, err := s.opts.Statfs(path)
		busy.Store(false)
		ch <- result{u, err}
	}()
	select {
	case r := <-ch:
		return r.u, r.err
	case <-ctx.Done():
		return Usage{}, ctx.Err()
	}
}

func one(id string, l Level, code string, detail map[string]string) []Check {
	return []Check{{ID: id, Level: l, Code: code, Detail: detail}}
}

func (s *Service) backup(ctx context.Context, now time.Time) []Check {
	if s.opts.Backup == nil {
		return one(CheckBackup, Unknown, CodeBackupUnreadable, nil)
	}
	st, err := s.opts.Backup.BackupState(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "syshealth: reading the state of the backups failed", "err", errKind(err))
		return one(CheckBackup, Unknown, CodeBackupUnreadable, nil)
	}
	return backupCheck(st, now)
}

func backupCheck(st BackupState, now time.Time) []Check {
	switch {
	case !st.LastFailure.IsZero() && st.LastFailure.After(st.LastSuccess):
		d := map[string]string{"code": st.FailureCode}
		if !st.LastSuccess.IsZero() {
			d["days"] = days(now.Sub(st.LastSuccess))
		}
		return one(CheckBackup, Error, CodeBackupFailed, d)
	case !st.Configured || st.LastSuccess.IsZero():
		return one(CheckBackup, Warn, CodeBackupMissing, nil)
	}
	age := now.Sub(st.LastSuccess)
	d := map[string]string{"days": days(age)}
	switch {
	case age > BackupErrorAge:
		return one(CheckBackup, Error, CodeBackupStale, d)
	case age > BackupWarnAge:
		return one(CheckBackup, Warn, CodeBackupStale, d)
	}
	return one(CheckBackup, OK, CodeOK, d)
}

func (s *Service) offsite(ctx context.Context, now time.Time) []Check {
	if s.opts.Offsite == nil {
		return one(CheckBackupOffsite, Unknown, CodeBackupUnreadable, nil)
	}
	st, err := s.opts.Offsite.OffsiteState(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "syshealth: reading the state of the off-site copy failed", "err", errKind(err))
		return one(CheckBackupOffsite, Unknown, CodeBackupUnreadable, nil)
	}
	return offsiteCheck(st, now)
}

// offsiteCheck judges the copy off-site with the thresholds of the
// backups; not set up is fine, as it is optional.
func offsiteCheck(st OffsiteState, now time.Time) []Check {
	switch {
	case !st.Configured:
		return one(CheckBackupOffsite, OK, CodeOffsiteOff, nil)
	case st.Failed && st.LastRun.After(st.LastOK):
		d := map[string]string{"code": st.Code}
		if !st.LastOK.IsZero() {
			d["days"] = days(now.Sub(st.LastOK))
		}
		return one(CheckBackupOffsite, Error, CodeOffsiteFailed, d)
	case st.LastOK.IsZero():
		return one(CheckBackupOffsite, Warn, CodeOffsiteMissing, nil)
	}
	age := now.Sub(st.LastOK)
	d := map[string]string{"days": days(age)}
	switch {
	case age > BackupErrorAge:
		return one(CheckBackupOffsite, Error, CodeOffsiteStale, d)
	case age > BackupWarnAge:
		return one(CheckBackupOffsite, Warn, CodeOffsiteStale, d)
	}
	return one(CheckBackupOffsite, OK, CodeOK, d)
}

func (s *Service) tls(ctx context.Context, now time.Time) []Check {
	if s.opts.TLSOff {
		return one(CheckTLS, OK, CodeTLSOff, nil)
	}
	if s.opts.Certs == nil {
		return one(CheckTLS, Unknown, CodeTLSUnreadable, nil)
	}
	hosts, err := s.opts.Certs(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "syshealth: reading the certificates failed", "err", errKind(err))
		return one(CheckTLS, Unknown, CodeTLSUnreadable, nil)
	}
	return tlsCheck(hosts, now)
}

// tlsCheck takes the worst host: paused, then the certificate that ends
// first, then one still pending. Hosts are never named.
func tlsCheck(hosts []certs.HostStatus, now time.Time) []Check {
	worst := one(CheckTLS, OK, CodeOK, nil)
	var soonest time.Duration
	found := false
	pending := false
	for _, h := range hosts {
		if h.State == "paused" {
			return one(CheckTLS, Error, CodeTLSPaused, nil)
		}
		if h.NotAfter.IsZero() {
			pending = pending || h.State == "pending"
			continue
		}
		if left := h.NotAfter.Sub(now); !found || left < soonest {
			soonest, found = left, true
		}
	}
	switch {
	case found && soonest < CertErrorLeft:
		return one(CheckTLS, Error, CodeTLSExpiring, map[string]string{"days": days(max(soonest, 0))})
	case found && soonest < CertWarnLeft:
		return one(CheckTLS, Warn, CodeTLSExpiring, map[string]string{"days": days(soonest)})
	case pending:
		return one(CheckTLS, OK, CodeTLSPending, nil)
	}
	return worst
}

func (s *Service) disk(ctx context.Context, _ time.Time) []Check {
	if len(s.opts.Disks) == 0 {
		return one(CheckDisk, Unknown, CodeDiskUnreadable, nil)
	}
	var usages []areaUsage
	for _, d := range s.opts.Disks {
		u, err := s.statfsWithin(ctx, d.Path)
		switch {
		case errors.Is(err, ErrUnsupported):
			return one(CheckDisk, Unknown, CodeDiskUnsupported, nil)
		case errors.Is(err, fs.ErrNotExist) && d.Area != "data":
			// No rootless Docker on this machine (development).
			continue
		case err != nil:
			// Not readable: unknown, never error; the path stays out of the log.
			s.log.WarnContext(ctx, "syshealth: statfs failed", "area", d.Area)
			return one(CheckDisk, Unknown, CodeDiskUnreadable, map[string]string{"area": d.Area})
		}
		usages = append(usages, areaUsage{d.Area, u})
	}
	return diskCheck(usages)
}

type areaUsage struct {
	area string
	u    Usage
}

// diskCheck takes the file system that is worst off.
func diskCheck(usages []areaUsage) []Check {
	var best []Check
	for _, a := range usages {
		l, d := diskLevel(a.u)
		d["area"] = a.area
		if best == nil || rank(l) > rank(best[0].Level) {
			code := CodeDiskLow
			if l == OK {
				code = CodeOK
			}
			best = one(CheckDisk, l, code, d)
		}
	}
	if best == nil {
		return one(CheckDisk, OK, CodeOK, nil)
	}
	return best
}

func diskLevel(u Usage) (Level, map[string]string) {
	used := u.Total - min(u.Free, u.Total)
	percent := 0
	if total := used + u.Avail; total > 0 {
		// Rounded up like df.
		percent = int((used*100 + total - 1) / total)
	}
	d := map[string]string{"percent": strconv.Itoa(percent), "free_mib": strconv.FormatUint(u.Avail>>20, 10)}
	switch {
	case percent >= DiskErrorPercent || u.Avail < DiskErrorFree:
		return Error, d
	case percent >= DiskWarnPercent || u.Avail < DiskWarnFree:
		return Warn, d
	}
	return OK, d
}

func (s *Service) modules(ctx context.Context, _ time.Time) []Check {
	if s.opts.Modules == nil {
		return one(CheckModules, Unknown, CodeSupervisorOff, nil)
	}
	mods, err := s.opts.Modules.Modules(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "syshealth: the supervisor did not answer", "err", errKind(err))
		return one(CheckModules, Error, CodeSupervisorDown, nil)
	}
	cat, err := s.opts.Modules.Catalog(ctx)
	if err != nil {
		// Without the catalog only the updates are missing.
		s.log.InfoContext(ctx, "syshealth: reading the catalog failed", "err", errKind(err))
		cat = nil
	}
	return moduleChecks(mods, cat)
}

// moduleChecks has one check per module that is down or has an update,
// or one ok check. A module in the middle of an update is left alone.
func moduleChecks(mods []modules.Status, cat []modules.CatalogModule) []Check {
	var out []Check
	down := map[string]bool{}
	for _, m := range mods {
		if m.Update != modules.UpdateNone {
			continue
		}
		switch modules.Normalize(m) {
		case modules.StateRunning, modules.StateStarting:
			continue
		}
		down[m.ID] = true
		out = append(out, Check{ID: CheckModules, Level: Error, Code: CodeModuleDown, Detail: map[string]string{"module": m.ID}})
	}
	for _, c := range cat {
		if c.Installed && c.UpdateAvailable && !down[c.ID] {
			out = append(out, Check{ID: CheckModules, Level: Warn, Code: CodeModuleUpdate, Detail: map[string]string{"module": c.ID, "version": c.Version}})
		}
	}
	if len(out) == 0 {
		return one(CheckModules, OK, CodeOK, nil)
	}
	return out
}

func (s *Service) coreUpdate(ctx context.Context, _ time.Time) []Check {
	if s.opts.Update == nil {
		return one(CheckCoreUpdate, Unknown, CodeUpdateNotConfigured, nil)
	}
	v, kind, err := s.opts.Update.Latest(ctx)
	switch {
	case err != nil:
		s.log.WarnContext(ctx, "syshealth: asking for updates of the core failed", "err", errKind(err))
		return one(CheckCoreUpdate, Unknown, CodeUpdateCheckFailed, nil)
	case v == "":
		return one(CheckCoreUpdate, OK, CodeOK, nil)
	case kind == "security":
		return one(CheckCoreUpdate, Error, CodeUpdateAvailable, map[string]string{"version": v, "kind": kind})
	}
	return one(CheckCoreUpdate, Warn, CodeUpdateAvailable, map[string]string{"version": v, "kind": kind})
}
