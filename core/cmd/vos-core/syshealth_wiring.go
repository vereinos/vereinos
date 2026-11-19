package main

import (
	"context"
	"log/slog"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/certs"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/syshealth"
)

// dockerDataDir is the data root of the rootless Docker of the package
// (packaging/systemd/vos-docker.service, --data-root); a test keeps both
// in step. On a machine without it the disk check leaves it out.
const dockerDataDir = "/var/lib/vereinos-docker"

// sysHealthTestOptions lets tests replace sources; nil in production.
var sysHealthTestOptions func(*syshealth.Options)

// newSysHealth builds the checks of Administration → System
// (docs/systemzustand.md): backups from the audit log until K1 brings its
// own source, certificates of the core, disk space of the data folder and
// of Docker, modules from the supervisor; the notifications go to admin.
func newSysHealth(c *core) (*syshealth.Service, error) {
	opts := syshealth.Options{
		Backup: syshealth.AuditBackups{Log: c.audit},
		TLSOff: c.tlsMode != config.TLSACME,
		Certs:  func(ctx context.Context) ([]certs.HostStatus, error) { return certs.Status(ctx, c.st) },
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
