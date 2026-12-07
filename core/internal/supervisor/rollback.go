package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// A succeeded update keeps the way back for rollbackWindow: the files of
// the old version in previous/, the snapshot of its data and
// modules/<id>/rollback.json, which names both. Within the window
// update --rollback (and the job rollback) puts the old version back
// with the data from before the update, the way an interrupted update is
// rolled back: it writes update.json from the mark and runs
// rollbackUpdate (docs/supervisor.md, "Rückbau").
const (
	rollbackMarkerName = "rollback.json"
	rollbackWindow     = 7 * 24 * time.Hour
)

// Kinds of ModuleRollback.
const (
	RollbackInterrupted = "interrupted"
	RollbackCompleted   = "completed"
)

func rollbackMarkerPath(dir, id string) string {
	return filepath.Join(moduleDir(dir, id), rollbackMarkerName)
}

// rollbackMarker is the content of rollback.json: versions, digests,
// the kind and checksum of the snapshot and the path of the backup from
// before the update, the same as update.json held. No data of the module.
type rollbackMarker struct {
	ID             string    `json:"id"`
	From           string    `json:"from"`
	To             string    `json:"to"`
	FromDigest     string    `json:"from_digest"`
	ToDigest       string    `json:"to_digest"`
	Database       string    `json:"database"`
	Backup         string    `json:"backup"`
	Snapshot       string    `json:"snapshot"`
	SnapshotSHA256 string    `json:"snapshot_sha256,omitempty"`
	StartedAt      time.Time `json:"started_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

func (r *rollbackMarker) expired(now time.Time) bool { return !now.Before(r.ExpiresAt) }

// updateMarker is the mark of the rollback of r: update.json as it stood
// while the update ran.
func (r *rollbackMarker) updateMarker() updateMarker {
	return updateMarker{ID: r.ID, From: r.From, To: r.To, FromDigest: r.FromDigest, ToDigest: r.ToDigest, Database: r.Database,
		Backup: r.Backup, Snapshot: r.Snapshot, SnapshotSHA256: r.SnapshotSHA256, StartedAt: r.StartedAt}
}

func newRollbackMarker(mk updateMarker, done time.Time) rollbackMarker {
	return rollbackMarker{ID: mk.ID, From: mk.From, To: mk.To, FromDigest: mk.FromDigest, ToDigest: mk.ToDigest, Database: mk.Database,
		Backup: mk.Backup, Snapshot: mk.Snapshot, SnapshotSHA256: mk.SnapshotSHA256, StartedAt: mk.StartedAt,
		ExpiresAt: done.UTC().Truncate(time.Second).Add(rollbackWindow)}
}

func writeRollbackMarker(dir string, r rollbackMarker) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(rollbackMarkerPath(dir, r.ID), append(data, '\n'))
}

// errRollbackDamaged: rollback.json cannot be read as a mark of the module.
var errRollbackDamaged = errors.New("rollback.json is damaged")

// readRollbackMarker returns rollback.json of module id, nil without one.
func readRollbackMarker(dir, id string) (*rollbackMarker, error) {
	data, err := os.ReadFile(rollbackMarkerPath(dir, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("rollback mark: %w", err)
	}
	var r rollbackMarker
	if err := json.Unmarshal(data, &r); err != nil || r.ID != id || r.From == "" || r.To == "" || r.ExpiresAt.IsZero() {
		return nil, errRollbackDamaged
	}
	return &r, nil
}

func removeRollbackMarker(dir, id string) error {
	if err := os.Remove(rollbackMarkerPath(dir, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// activeRollback returns the mark of the way back of module id if it
// still holds at now: not expired, the module runs its To and previous/
// holds its From, both with their digests. Anything else is no way back.
func activeRollback(dir, id string, now time.Time) *rollbackMarker {
	r, err := readRollbackMarker(dir, id)
	if err != nil || r == nil || r.expired(now) {
		return nil
	}
	st, err := readState(moduleDir(dir, id))
	if err != nil || st == nil || st.Version != r.To || st.Digest != r.ToDigest {
		return nil
	}
	prev, err := readState(previousDir(dir, id))
	if err != nil || prev == nil || prev.Version != r.From || prev.Digest != r.FromDigest {
		return nil
	}
	return r
}

// keptRollback reports whether the snapshot of module id stands for a
// way back that has not expired at now. A mark that cannot be read keeps
// nothing.
func keptRollback(dir, id string, now time.Time) bool {
	r, err := readRollbackMarker(dir, id)
	return err == nil && r != nil && !r.expired(now)
}

// ModuleRollback is the way back of a module in GET /v1/modules: an
// interrupted update to roll back, or a succeeded one within
// rollbackWindow. Version is the old version it goes back to; WithData
// tells whether the data goes back to the start of the update (Since).
// Until is when a completed one expires, "" for an interrupted one.
type ModuleRollback struct {
	Kind     string `json:"kind"`
	Version  string `json:"version"`
	WithData bool   `json:"with_data"`
	Since    string `json:"since"`
	Until    string `json:"until"`
}

// rollbackStatus returns the way back of module id at now, nil without
// one: none during restore_pending or with a mark that cannot be read.
func rollbackStatus(dir, id string, now time.Time) *ModuleRollback {
	mk, err := readUpdateMarker(dir, id)
	switch {
	case err != nil:
		return nil
	case mk != nil && mk.restorePending():
		return nil
	case mk != nil:
		return &ModuleRollback{Kind: RollbackInterrupted, Version: mk.From, WithData: mk.Database != "",
			Since: mk.StartedAt.UTC().Format(time.RFC3339), Until: ""}
	}
	r := activeRollback(dir, id, now)
	if r == nil {
		return nil
	}
	return &ModuleRollback{Kind: RollbackCompleted, Version: r.From, WithData: r.Snapshot != "",
		Since: r.StartedAt.UTC().Format(time.RFC3339), Until: r.ExpiresAt.UTC().Format(time.RFC3339)}
}

// errNoRollback and errRollbackDiffers are the codes of a rollback that
// has nothing to go back to, or not to the version asked for.
func errNoRollback(id string) error {
	return withCode(CodeNoRollback, usagef("module %s: there is no update to roll back (none interrupted, and none succeeded within the last 7 days); nothing was changed", id))
}

func errRollbackDiffers(id, want, have string) error {
	return withCode(CodeRollbackDiffers, usagef("module %s: the rollback goes back to version %s, not %s; nothing was changed", id, have, want))
}

// rollbackModule rolls module id back: an interrupted update like update
// --rollback, a completed one within rollbackWindow to the version and
// data before it. version, if set, must be the version it goes back to;
// confirmed must be true for a completed one, whose data since the update
// is lost (the CLI asks for --yes). The caller holds the lock.
func rollbackModule(ctx context.Context, env Env, log *slog.Logger, dir, id, version string, confirmed bool) error {
	mk, err := readUpdateMarker(dir, id)
	if err != nil {
		return err
	}
	if mk != nil {
		if mk.restorePending() && version != "" {
			return errNoRollback(id)
		}
		if version != "" && mk.From != version {
			return errRollbackDiffers(id, version, mk.From)
		}
		return rollbackUpdate(context.WithoutCancel(ctx), env, log, dir, mk, false)
	}
	r := activeRollback(dir, id, env.Now())
	switch {
	case r == nil:
		return errNoRollback(id)
	case version != "" && r.From != version:
		return errRollbackDiffers(id, version, r.From)
	case !confirmed:
		return usagef("%s", completedRollbackWarning(r))
	}
	// update.json first: a run cut off from here on is an interrupted
	// update, which the next rollback finishes.
	um := r.updateMarker()
	if err := writeUpdateMarker(dir, um); err != nil {
		return fmt.Errorf("module %s: starting the rollback failed; nothing was changed: %w", id, err)
	}
	if err := removeRollbackMarker(dir, id); err != nil {
		return fmt.Errorf("module %s: starting the rollback failed; run vos-supervisor update %s --rollback again: %w", id, id, err)
	}
	log.Info("rolling back a succeeded update", "module", id, "from", r.To, "to", r.From, "digest", r.FromDigest, "snapshot", r.Snapshot)
	return rollbackUpdate(context.WithoutCancel(ctx), env, log, dir, &um, false)
}

// completedRollbackWarning tells what the rollback of the succeeded
// update r loses, with times in the local zone of the server.
func completedRollbackWarning(r *rollbackMarker) string {
	started := localTime(r.StartedAt)
	data := "The module has no data of its own, so nothing else changes."
	if r.Snapshot != "" {
		data = fmt.Sprintf("Its data goes back to the state of %s, when the update began: everything entered or changed in the module since then is lost, and what was deleted in it since then comes back. "+
			"Members and accounts deleted since then are not deleted in it again this way (the browser does that); do it as after a restore (docs/backup.md).", started)
	}
	return fmt.Sprintf("update %s --rollback takes back the succeeded update from %s to %s: version %s runs again. %s Nothing was changed; add --yes to go ahead (possible until %s)",
		r.ID, r.From, r.To, r.From, data, localTime(r.ExpiresAt))
}

// localTime formats t for a person at the server.
func localTime(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04 MST")
}
