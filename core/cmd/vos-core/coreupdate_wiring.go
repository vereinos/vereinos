package main

import (
	"context"
	"runtime"

	"codeberg.org/oerm/vereinos/core/internal/coreupdate"
)

// coreUpdateTestOptions lets tests point the update of the core at their
// own paths and downloads; nil in production.
var coreUpdateTestOptions func(*coreupdate.Options)

// newCoreUpdate returns the part of the core in an update of the core
// (docs/installation.md, "Update"): the paths of the package, release_url
// of the configuration, the architecture of this program.
func newCoreUpdate(c *core) (*coreupdate.Manager, error) {
	opts := coreupdate.Options{Store: c.st, Audit: c.audit, DataDir: c.cfg.DataDir, ReleaseURL: c.cfg.ReleaseURL, Arch: runtime.GOARCH}
	if coreUpdateTestOptions != nil {
		coreUpdateTestOptions(&opts)
	}
	return coreupdate.New(opts)
}

// coreUpdatePurgeJob deletes the data a rollback set aside after 7 days.
func coreUpdatePurgeJob(m *coreupdate.Manager) purgeJob {
	return purgeJob{"data from before a rollback of the core", func(ctx context.Context) error {
		_, err := m.PurgeBeforeRollback(ctx)
		return err
	}}
}
