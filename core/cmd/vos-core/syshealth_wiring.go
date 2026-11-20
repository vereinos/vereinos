package main

import (
	"context"
	"log/slog"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/backupstatus"
	"codeberg.org/oerm/vereinos/core/internal/certs"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/offsite"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/syshealth"
)

// dockerDataDir is the data root of the rootless Docker of the package
// (packaging/systemd/vos-docker.service, --data-root); a test keeps both
// in step. On a machine without it the disk check leaves it out.
const dockerDataDir = "/var/lib/vereinos-docker"

// sysHealthTestOptions lets tests replace sources; nil in production.
var sysHealthTestOptions func(*syshealth.Options)

// backupStatus is the backup state of the check from the backup status
// of Administration → Backup (backupstatus).
type backupStatus struct {
	src *backupstatus.Source
}

func (b backupStatus) BackupState(ctx context.Context) (syshealth.BackupState, error) {
	s := b.src.Report(ctx).Summary()
	return syshealth.BackupState{Configured: s.Configured, LastSuccess: s.LastSuccess, LastFailure: s.LastFailure, FailureCode: s.FailureCode}, nil
}

// offsiteStatus is the state of the copy off-site from the same source.
type offsiteStatus struct {
	src *backupstatus.Source
}

func (o offsiteStatus) OffsiteState(ctx context.Context) (syshealth.OffsiteState, error) {
	r, err := o.src.Offsite(ctx)
	if err != nil {
		return syshealth.OffsiteState{}, err
	}
	st := syshealth.OffsiteState{Configured: r.Configured, Failed: r.Result == offsite.ResultFailed, Code: r.Code}
	if r.LastRun != nil {
		st.LastRun = *r.LastRun
	}
	if r.LastOK != nil {
		st.LastOK = *r.LastOK
	}
	return st, nil
}

// newSysHealth builds the checks of Administration → System
// (docs/systemzustand.md): backups and their copy off-site from the backup status, certificates
// of the core, disk space of the data folder and of Docker, modules from
// the supervisor; the notifications go to admin.
func newSysHealth(c *core) (*syshealth.Service, error) {
	backups, err := newBackupStatus(c)
	if err != nil {
		return nil, err
	}
	opts := syshealth.Options{
		Backup:  backupStatus{src: backups},
		Offsite: offsiteStatus{src: backups},
		TLSOff:  c.tlsMode != config.TLSACME,
		Certs:   func(ctx context.Context) ([]certs.HostStatus, error) { return certs.Status(ctx, c.st) },
		Disks: []syshealth.Disk{
			{Area: "data", Path: c.cfg.DataDir},
			{Area: "docker", Path: dockerDataDir},
		},
		Statfs:   syshealth.Statfs,
		Notifier: c.notify,
	}
	if c.supervisorSocket != "" {
		opts.Modules = modules.NewClient(c.supervisorSocket, slog.Default())
	}
	if sysHealthTestOptions != nil {
		sysHealthTestOptions(&opts)
	}
	return syshealth.New(opts)
}

// wireSysHealth serves GET /api/v1/system/health for core.system.read.
func wireSysHealth(c *core, authz access.Authorizer) ([]server.Option, error) {
	h, err := syshealth.NewHandler(c.health, authz)
	if err != nil {
		return nil, err
	}
	return []server.Option{server.WithAPI(syshealth.Prefix, h)}, nil
}
