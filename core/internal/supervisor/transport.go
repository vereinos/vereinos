package supervisor

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// States of a step of a transport job.
const (
	StepPending   = "pending"
	StepRunning   = "running"
	StepSucceeded = "succeeded"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
)

// maxTransportUpdates bounds the updates of one transport job.
const maxTransportUpdates = 32

// releasePattern is a calendar version YYYY.M.N as a release has it, the
// same as stand.IsRelease (the supervisor imports no core package).
var releasePattern = regexp.MustCompile(`^(20[0-9]{2})\.([1-9]|1[0-2])\.(0|[1-9][0-9]{0,8})$`)

// TransportUpdate is one entry of a transport request: module Module to
// version Version of the catalog.
type TransportUpdate struct {
	Module  string `json:"module"`
	Version string `json:"version"`
}

// JobStep is one module update of a transport job. From is "" until the
// check before the job read the installed version. Code is one of
// JobCodes for a failed step, "" otherwise; like Job it holds no message
// and no path.
type JobStep struct {
	Module string `json:"module"`
	From   string `json:"from"`
	To     string `json:"to"`
	State  string `json:"state"`
	Code   string `json:"code"`
}

// checkTransport checks a transport request: 1 to maxTransportUpdates
// updates, each a module ID and a calendar version, no module twice, and
// no other field. It returns the error code, "" if fine.
func checkTransport(in jobRequest) string {
	if in.Module != "" || in.All != nil || in.Purge != nil || in.Confirm != nil || in.ModuleURL != nil || in.Issuer != nil ||
		in.ClientSecret != nil || in.RelayPort != nil || in.Updates == nil || in.bound() {
		return "invalid_request"
	}
	ups := *in.Updates
	if len(ups) == 0 || len(ups) > maxTransportUpdates {
		return "invalid_request"
	}
	seen := map[string]bool{}
	for _, u := range ups {
		switch {
		case !manifest.ValidID(u.Module):
			return "invalid_module"
		case !releasePattern.MatchString(u.Version):
			return "invalid_version"
		case seen[u.Module]:
			return "invalid_request"
		}
		seen[u.Module] = true
	}
	return ""
}

// transport is one transport job: a backup of every module, then the
// updates in the order of the request, each like vos-supervisor update.
// The first failure ends it; the module that failed is rolled back by
// updateModule, the updates before it stay.
type transport struct {
	env                  Env
	log                  *slog.Logger
	dir                  string
	catalog              catalogSource
	recipients           string
	noPull, allowRootful bool
	updates              []TransportUpdate
}

func (t *transport) initialSteps() []JobStep {
	steps := make([]JobStep, len(t.updates))
	for i, u := range t.updates {
		steps[i] = JobStep{Module: u.Module, To: u.Version, State: StepPending}
	}
	return steps
}

// run runs the transport under ctx; progress gets the steps after every
// change.
func (t *transport) run(ctx context.Context, progress func([]JobStep)) error {
	steps := t.initialSteps()
	// fail marks step i failed with the code of err and every pending
	// step skipped; i < 0 fails none.
	fail := func(i int, err error) error {
		if i >= 0 {
			steps[i].State, steps[i].Code = StepFailed, jobCode(ctx, err)
		}
		for j := range steps {
			if steps[j].State == StepPending {
				steps[j].State = StepSkipped
			}
		}
		progress(steps)
		return err
	}

	// Before anything changes: every update must be possible now.
	entries := readCatalog(t.catalog, t.log)
	for i, u := range t.updates {
		from, err := t.check(entries, u)
		steps[i].From = from
		if err != nil {
			t.log.Warn("transport refused", "module", u.Module, "version", u.Version, "code", jobCode(ctx, err))
			return fail(i, err)
		}
	}
	progress(steps)

	t.log.Info("transport: backing up every module first", "updates", len(t.updates))
	if err := createBackups(ctx, t.env, t.log, t.dir, "", true, backupOptions{keepDays: backup.DefaultKeepDays, recipients: t.recipients}); err != nil {
		return fail(-1, fmt.Errorf("transport: the backup of every module failed; nothing was updated: %w", err))
	}

	for i, u := range t.updates {
		steps[i].State = StepRunning
		progress(steps)
		if err := t.update(ctx, u); err != nil {
			return fail(i, fmt.Errorf("transport: module %s: %w", u.Module, err))
		}
		steps[i].State = StepSucceeded
		progress(steps)
	}
	return nil
}

// check takes the lock and checks update u without changing anything; it
// returns the installed version, "" if there is none.
func (t *transport) check(entries []catalogEntry, u TransportUpdate) (from string, err error) {
	st, unlock, err := lockInstalled(t.dir, u.Module, true)
	if err != nil {
		return "", err
	}
	defer releaseLock(unlock, &err)
	return st.Version, checkUpdatable(t.dir, entries, st, u)
}

// update brings module u.Module to u.Version under the lock, checking it
// once more against the catalog as it is now.
func (t *transport) update(ctx context.Context, u TransportUpdate) (err error) {
	st, unlock, err := lockInstalled(t.dir, u.Module, true)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	if err := checkUpdatable(t.dir, readCatalog(t.catalog, t.log), st, u); err != nil {
		return err
	}
	return updateModule(ctx, t.env, t.log, t.dir, t.catalog, st,
		updateOptions{catalog: t.catalog, recipients: t.recipients, noPull: t.noPull, allowRootful: t.allowRootful, version: u.Version})
}

// checkUpdatable checks that the installed module st can go to u.Version
// by update: the catalog has exactly that version, pinned to a digest, it
// is newer than the installed one, and the manifest changes nothing that
// needs the consent of the administration.
func checkUpdatable(dir string, entries []catalogEntry, st *State, u TransportUpdate) error {
	id := st.ID
	entry, ok := findCatalog(entries, id)
	if ok && entry.publisherName() != st.publisherName() {
		return publisherDiffers(st, entry)
	}
	if !ok || entry.m.Version != u.Version {
		return withCode(CodeCatalogDiffers, usagef("module %s: the catalog does not offer version %s (vos-supervisor list and the catalog of the installed package tell the versions)", id, u.Version))
	}
	if entry.pin == nil {
		return withCode(CodeNotPinned, usagef("module %s: the catalog has no image.json for it, so its image is not pinned to a digest", id))
	}
	c, err := compareVersions(st.Version, u.Version)
	if err != nil {
		return usagef("module %s: %v", id, err)
	}
	if c >= 0 {
		return withCode(CodeNotNewer, usagef("module %s %s is installed; version %s is not newer", id, st.Version, u.Version))
	}
	oldRaw, err := os.ReadFile(manifestPath(dir, id))
	if err != nil {
		return fmt.Errorf("module %s: the stored module.json is unreadable: %w", id, err)
	}
	old, _, err := manifest.ParseInstalled(oldRaw)
	if err != nil {
		return fmt.Errorf("module %s: the stored module.json does not validate: %w", id, err)
	}
	if changed := consentChanges(old, entry.m); len(changed) > 0 {
		return withCode(CodeConsentRequired, usagef("module %s %s changes %s compared to %s, which needs the approval of the administration", id, u.Version, strings.Join(changed, ", "), st.Version))
	}
	return nil
}
