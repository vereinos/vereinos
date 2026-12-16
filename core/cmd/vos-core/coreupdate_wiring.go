package main

import (
	"context"
	"errors"
	"runtime"

	"github.com/vereinos/vereinos/core/internal/coreupdate"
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

// coreUpdatePurgeJob deletes after 7 days the data a rollback set aside
// and a copy of core.db an update left.
func coreUpdatePurgeJob(m *coreupdate.Manager) purgeJob {
	return purgeJob{"copies of core.db from updates of the core", func(ctx context.Context) error {
		_, err1 := m.PurgeBeforeRollback(ctx)
		_, err2 := m.PurgeSnapshot(ctx)
		return errors.Join(err1, err2)
	}}
}
