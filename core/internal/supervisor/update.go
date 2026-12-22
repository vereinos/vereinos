package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/manifest"
)

const (
	// updateMarkerName is modules/<id>/update.json: it exists from the
	// moment an update changes the module until it succeeded or was rolled
	// back, so a killed run is never mistaken for a finished one. A module
	// with a database keeps it after the rollback (phaseRestorePending)
	// until the backup from before the update is restored.
	updateMarkerName = "update.json"
	// phaseRestorePending marks a module with a database that is back at
	// its old version but still needs the backup from before the update:
	// the new version may have migrated its data.
	phaseRestorePending = "restore_pending"
	// previousName is modules/<id>/previous/, the files of the version
	// before the last update; it stays until the next update.
	previousName = "previous"

	defaultSettle = 10 * time.Second
)

// previousFiles are the files of the old version an update keeps, state.json
// last: a rollback that is cut off never leaves the old state.json next to
// the new compose.json.
var previousFiles = []string{manifestName, composeName, stateFile}

func updateMarkerPath(dir, id string) string {
	return filepath.Join(moduleDir(dir, id), updateMarkerName)
}
func previousDir(dir, id string) string { return filepath.Join(moduleDir(dir, id), previousName) }

// updateMarker is the content of update.json. It holds versions, digests
// and the path of the backup, nothing of the module's data.
type updateMarker struct {
	ID         string `json:"id"`
	From       string `json:"from"`
	To         string `json:"to"`
	FromDigest string `json:"from_digest"`
	ToDigest   string `json:"to_digest"`
	// Database is the module's database: "postgres", "sqlite" or "".
	Database string `json:"database"`
	// Backup is the backup made before the update, "" without database.
	Backup string `json:"backup"`
	// Snapshot is the kind of the local copy of the data from before the
	// update (snapshot.go): snapshotVolume, snapshotDatabase or "". A mark
	// of an older supervisor has none; its rollback awaits the restore.
	Snapshot string `json:"snapshot"`
	// SnapshotSHA256 is the checksum of snapshot/volume.tar.
	SnapshotSHA256 string    `json:"snapshot_sha256,omitempty"`
	StartedAt      time.Time `json:"started_at"`
	// Phase is "" while the update runs (or was cut off) and
	// phaseRestorePending once it is rolled back but awaits the restore.
	Phase string `json:"phase,omitempty"`
}

func (mk *updateMarker) restorePending() bool { return mk.Phase == phaseRestorePending }

// restoreCommand is the command that restores the backup from before the
// update, the identity pasted on stdin.
func (mk *updateMarker) restoreCommand() string {
	return fmt.Sprintf("vos-supervisor backup restore %s --identity - --yes", mk.Backup)
}

// updateInterrupted reports whether update.json of module id exists.
func updateInterrupted(dir, id string) (bool, error) {
	_, err := os.Lstat(updateMarkerPath(dir, id))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("update mark: %w", err)
	}
	return true, nil
}

// refuseWhileUpdating refuses (exit 2) to touch module id while an update
// of it is unfinished or its backup from before the update is not
// restored yet.
func refuseWhileUpdating(dir, id string) error {
	mk, err := readUpdateMarker(dir, id)
	switch {
	case err != nil:
		return err
	case mk == nil:
		return nil
	case mk.restorePending():
		return withCode(CodeUpdating, usagef("module %s: an update of it was rolled back, and the new version may have changed its data already; first restore the backup from before the update: %s", id, mk.restoreCommand()))
	}
	return withCode(CodeUpdating, usagef("module %s: an update of it was interrupted, so it may be half updated; first run vos-supervisor update %s --rollback", id, id))
}

func readUpdateMarker(dir, id string) (*updateMarker, error) {
	data, err := os.ReadFile(updateMarkerPath(dir, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("update mark: %w", err)
	}
	var mk updateMarker
	if err := json.Unmarshal(data, &mk); err != nil || mk.ID != id {
		return nil, fmt.Errorf("update mark %s is damaged; check modules/%s/previous/ and restore by hand", updateMarkerPath(dir, id), id)
	}
	return &mk, nil
}

func writeUpdateMarker(dir string, mk updateMarker) error {
	data, err := json.MarshalIndent(mk, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(updateMarkerPath(dir, mk.ID), append(data, '\n'))
}

// updateOptions are the flags of update.
type updateOptions struct {
	catalog              catalogSource
	recipients, outDir   string
	noPull, allowRootful bool
	// ownCatalog: see the function ownCatalog; never set by serve.
	ownCatalog bool
	rollback   bool
	// abandonSnapshot gives up the snapshot of a sqlite module in a
	// rollback (abandonable): the module waits for the backup instead.
	abandonSnapshot bool
	// version, if set, is the version the caller checked in the catalog;
	// a catalog that offers another one by now refuses the update. So
	// does manifestSHA256, if set, for another manifest (manifestSHA256).
	version, manifestSHA256 string
	// consent is what the administration agreed the update may change
	// (consentKinds), only from the core over the socket; it must be
	// exactly what the update changes.
	consent []string
	// dataKey is the data key the core derived for a module with
	// "data_key": true; nil from the command line and in a transport,
	// which keep the file there is.
	dataKey []byte
}

// update brings an installed module to the version of the catalog: an
// encrypted backup first (modules with a database), the files of the old
// version into previous/, then the new version; if it does not keep
// running, back to the old files (docs/supervisor.md, "Update").
func update(ctx context.Context, args []string, env Env, log *slog.Logger) (err error) {
	var o updateOptions
	fs := newFlags("update")
	catalogFlag := fs.String("catalog", DefaultCatalog, "directory of the module catalog")
	signers := signerFlags(fs)
	fs.BoolVar(&o.noPull, "no-pull", false, "use the local image, do not pull (development only)")
	fs.BoolVar(&o.allowRootful, "allow-rootful", false, "accept a Docker daemon running as root (development only)")
	fs.StringVar(&o.recipients, "recipients", backup.DefaultRecipients, "recipients file of the backup before the update")
	fs.StringVar(&o.outDir, "out-dir", "", "directory of the backup before the update")
	fs.BoolVar(&o.rollback, "rollback", false, "go back to the version before an interrupted update, or before one that succeeded within the last 7 days (that one with --yes)")
	fs.BoolVar(&o.abandonSnapshot, "abandon-snapshot", false, "with --rollback: delete the local copy of the data instead of putting it back; the module then needs the backup from before the update")
	yes := fs.Bool("yes", false, "confirm --abandon-snapshot, or --rollback of a succeeded update")
	dirFlag := fs.String("dir", "", "state directory")
	id, err := parseWithID(fs, args)
	if err != nil {
		return err
	}
	switch {
	case o.abandonSnapshot && !o.rollback:
		return usagef("update --abandon-snapshot: only with --rollback")
	case *yes && !o.rollback:
		return usagef("update --yes: only with --rollback")
	case o.abandonSnapshot && !*yes:
		return usagef("update %s --rollback --abandon-snapshot deletes the local copy of the data of module %s from before the update instead of putting it back. The module then stays stopped until the encrypted backup from before the update is restored, which needs the backup identity. Nothing was changed; add --yes to go ahead", id, id)
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	pkg, err := absDir("--catalog", *catalogFlag)
	if err != nil {
		return err
	}
	o.catalog = newCatalogSource(pkg, dir, signers.vereinos, signers.publishers)
	o.ownCatalog = ownCatalog(*catalogFlag, signers)
	exists, unlock, err := lockModule(dir, id)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	var st *State
	if exists {
		if st, err = readState(moduleDir(dir, id)); err != nil {
			return err
		}
	}
	var mk *updateMarker
	if exists {
		if mk, err = readUpdateMarker(dir, id); err != nil {
			return err
		}
	}
	if o.rollback {
		if mk == nil {
			if o.abandonSnapshot {
				return usagef("update --abandon-snapshot: module %s has no interrupted update", id)
			}
			if !exists {
				return usagef("update --rollback: module %s is not installed", id)
			}
			return rollbackModule(ctx, env, log, dir, id, "", *yes)
		}
		if o.abandonSnapshot {
			if err := abandonable(mk); err != nil {
				return err
			}
		}
		return rollbackUpdate(context.WithoutCancel(ctx), env, log, dir, mk, o.abandonSnapshot)
	}
	if st == nil {
		return usagef("module %s is not installed (installed modules: vos-supervisor list); install it with vos-supervisor install --catalog-id %s", id, id)
	}
	if mk != nil {
		return refuseWhileUpdating(dir, id)
	}
	return updateModule(ctx, env, log, dir, o.catalog, st, o)
}

// updateModule runs the steps of update for the installed module st; the
// caller holds the lock.
func updateModule(ctx context.Context, env Env, log *slog.Logger, dir string, catalog catalogSource, st *State, o updateOptions) error {
	id := st.ID
	// Even an update that is refused or finds nothing new ends an expired
	// way back.
	if _, err := os.Lstat(rollbackMarkerPath(dir, id)); err == nil {
		removeOrphanSnapshot(ctx, env, log, dir, st, false)
	}
	entry, ok := findCatalog(readCatalog(catalog, log), id)
	if !ok {
		return usagef("update: module %s is not in the catalog %s (or its entry was left out, see the log)", id, catalog)
	}
	if entry.publisherName() != st.publisherName() {
		return publisherDiffers(st, entry)
	}
	nm := entry.m
	if o.version != "" && nm.Version != o.version {
		return withCode(CodeCatalogDiffers, usagef("module %s: the catalog offers version %s now instead of %s; nothing was changed", id, nm.Version, o.version))
	}
	if o.manifestSHA256 != "" && manifestSHA256(entry.raw) != o.manifestSHA256 {
		return withCode(CodeCatalogDiffers, usagef("module %s: the manifest of version %s in the catalog changed since it was shown; nothing was changed", id, nm.Version))
	}
	if entry.pin == nil && !o.noPull {
		return withCode(CodeNotPinned, usagef("module %s: the catalog has no image.json for it, so its image is not pinned to a digest and is not pulled. Only for development with a locally built image: --no-pull", id))
	}
	c, err := compareVersions(st.Version, nm.Version)
	if err != nil {
		return usagef("update: %v", err)
	}
	upToDate := func() error {
		log.Info("module up to date", "module", id, "version", st.Version, "digest", st.Digest)
		fmt.Fprintf(env.Stdout, "Module %s %s is up to date.\n", id, st.Version)
		return nil
	}
	sameVersion := func(digest string) error {
		return usagef("module %s %s is installed with image %s, but the catalog has the same version with image %s; an update needs a new version", id, st.Version, st.Digest, digest)
	}
	if c > 0 {
		return usagef("module %s %s is installed; the catalog has the older version %s, and update never goes back to an older version", id, st.Version, nm.Version)
	}
	oldRaw, err := os.ReadFile(manifestPath(dir, id))
	if err != nil {
		return fmt.Errorf("module %s: the stored module.json is unreadable: %w", id, err)
	}
	old, _, err := manifest.ParseInstalled(oldRaw)
	if err != nil {
		return fmt.Errorf("module %s: the stored module.json does not validate: %w", id, err)
	}
	// Before "up to date": the core applies the manifest of a succeeded
	// job, so the same version must not succeed with another manifest.
	if c == 0 && !bytes.Equal(oldRaw, entry.raw) {
		return withCode(CodeNotNewer, usagef("module %s %s is installed with another module.json than the catalog has for the same version; an update needs a new version, nothing was changed", id, st.Version))
	}
	if err := checkChanges(old, nm, st.Version, o.consent); err != nil {
		return err
	}
	switch {
	case c == 0 && entry.pin != nil && entry.pin.Digest == st.Digest:
		return upToDate()
	case c == 0 && entry.pin != nil:
		return sameVersion(entry.pin.Digest)
	}
	kind := old.Database
	var t backupTarget
	if kind != "" {
		// Before Docker: without recipients there is no update at all.
		if t, err = newBackupTarget(dir, o.outDir, o.recipients, env); err != nil {
			return err
		}
	}
	if kind == "postgres" {
		if _, _, _, err := snapshotNames(id); err != nil {
			return err
		}
	}
	oldCompose, err := os.ReadFile(composePath(dir, id))
	if err != nil {
		return fmt.Errorf("module %s: %w", id, err)
	}
	var keys *DataKeyFiles
	if nm.DataKey {
		// Before Docker and the backup: a key that differs changes nothing.
		if keys, err = updateDataKey(dir, id, oldCompose, o.dataKey); err != nil {
			return err
		}
	}

	info, err := env.Docker.Info(ctx)
	if err != nil {
		return withCode(CodeDockerUnavailable, fmt.Errorf("%w\nIs Docker installed and running? DOCKER_HOST selects the daemon, e.g. the rootless socket (docs/supervisor.md)", err))
	}
	if !info.Rootless() {
		if !o.allowRootful {
			return withCode(CodeRootful, usagef("the Docker daemon runs as root; the supervisor needs rootless Docker (docs/supervisor.md). For development only: --allow-rootful"))
		}
		log.Warn("Docker daemon runs as root; allowed by --allow-rootful, use this only for development")
	}
	want := ""
	if entry.pin != nil {
		want = entry.pin.Digest
	}
	ref, digest, err := fetchImage(ctx, env, log, nm, want, want != "", o.noPull)
	if err != nil {
		return err
	}
	if c == 0 {
		// Only without image.json (development): the digest is known now.
		if digest == st.Digest {
			return upToDate()
		}
		return sameVersion(digest)
	}
	newCompose, stale, err := updatedCompose(oldCompose, nm, ref, keys)
	if err != nil {
		return fmt.Errorf("module %s: %w", id, err)
	}
	if stale != nil {
		log.Warn("hardening not refreshed: the module keeps the container settings of its compose.json", "module", id,
			"code", codeHardeningNotRefreshed, "err", stale)
		fmt.Fprintf(env.Stdout, "The container settings (hardening) of module %s are not refreshed by this update, it keeps those of version %s: %v\n", id, st.Version, stale)
	}

	mk := updateMarker{ID: id, From: st.Version, To: nm.Version, FromDigest: st.Digest, ToDigest: digest,
		Database: kind, StartedAt: env.Now().UTC().Truncate(time.Second)}
	log.Info("updating module", "module", id, "from", st.Version, "to", nm.Version, "digest", digest, "source", entry.source, "publisher", entry.publisherName())
	start := time.Now()
	removeOrphanSnapshot(ctx, env, log, dir, st, false)
	// The way back of the update before ends here: its snapshot and
	// previous/ are replaced from now on.
	if err := removeRollbackMarker(dir, id); err != nil {
		return fmt.Errorf("module %s: deleting the way back of the last update failed; nothing was changed: %w", id, err)
	}
	if kind != "" {
		if err := backupBeforeUpdate(ctx, env, log, t, st, kind, &mk); err != nil {
			return err
		}
	}
	if err := keepPrevious(dir, id); err == nil {
		err = writeUpdateMarker(dir, mk)
	}
	if err != nil {
		// The module the backup or snapshot stopped runs again in its old version.
		cctx := context.WithoutCancel(ctx)
		discardSnapshot(cctx, env, log, dir, id, mk.Snapshot != "", kind)
		return errors.Join(fmt.Errorf("module %s: preparing the update failed; nothing was changed: %w", id, err),
			restartIfLeftStopped(cctx, env, log, dir, id))
	}
	// From here on the mark of the update stands for the stopped module.
	if err := clearStopMark(dir, id); err != nil {
		log.Warn("the mark of the stopped module stays", "module", id, "err", err)
	}

	if err := applyUpdate(ctx, env, dir, st, nm, entry.raw, oldCompose, newCompose); err != nil {
		log.Error("update failed; rolling back", "module", id, "from", st.Version, "to", nm.Version, "err", err)
		// Even after SIGTERM: the module must not stay half updated.
		rerr := rollbackUpdate(context.WithoutCancel(ctx), env, log, dir, &mk, false)
		// Exit 1 in any case, so not wrapped: a usage error inside must not make it 2.
		msg := fmt.Sprintf("update of module %s to %s failed: %v", id, nm.Version, err)
		if rerr != nil {
			return errors.Join(errors.New(msg), rerr)
		}
		return errors.New(msg)
	}
	next := *st
	next.Version, next.Image, next.Digest, next.UpdatedAt = nm.Version, ref, digest, env.Now().UTC().Truncate(time.Second)
	next.Origin = catalogOrigin(entry.pin, o.noPull, o.ownCatalog)
	if err := writeState(moduleDir(dir, id), next); err != nil {
		return err
	}
	// The way back before the mark goes: snapshot and previous/ stay with it.
	back := newRollbackMarker(mk, env.Now())
	kept := true
	if err := writeRollbackMarker(dir, back); err != nil {
		kept = false
		log.Warn("the way back of the update is not kept", "module", id, "err", err)
		if mk.Snapshot != "" {
			if _, err := dropSnapshot(context.WithoutCancel(ctx), env, dir, id, kind); err != nil {
				log.Warn("the snapshot from before the update stays; the next update or backup run deletes it", "module", id, "err", err)
			}
		}
	}
	if err := os.Remove(updateMarkerPath(dir, id)); err != nil {
		return fmt.Errorf("module %s is updated, but its update mark stays: %w", id, err)
	}
	attrs := []any{"module", id, "from", st.Version, "to", nm.Version, "digest", digest, "duration", time.Since(start).Round(time.Millisecond).String()}
	if kept {
		attrs = append(attrs, "rollback_until", back.ExpiresAt.Format(time.RFC3339))
	}
	log.Info("module updated", attrs...)
	fmt.Fprintf(env.Stdout, "Module %s updated from %s to %s.\n", id, st.Version, nm.Version)
	if kept {
		fmt.Fprintf(env.Stdout, "Until %s, vos-supervisor update %s --rollback --yes takes it back to %s.\n", localTime(back.ExpiresAt), id, st.Version)
	}
	return nil
}

// publisherDiffers refuses entry of the catalog for the installed module
// st: it comes from another publisher than the one st is bound to.
func publisherDiffers(st *State, entry catalogEntry) error {
	return withCode(CodePublisherDiffers, usagef("module %s is installed from publisher %s, but the catalog offers it from %s; an update never changes the publisher, nothing was changed",
		st.ID, st.publisherName(), entry.publisherName()))
}

// checkChanges refuses an update from old (version from) to nm that
// changes what no update can (unsupportedChanges, CodeUpdateUnsupported),
// or whose consentChanges are not exactly consent (CodeConsentRequired):
// consent to something that does not change is refused as well.
func checkChanges(old, nm *manifest.Manifest, from string, consent []string) error {
	if bad := unsupportedChanges(old, nm); len(bad) > 0 {
		return withCode(CodeUpdateUnsupported, usagef("module %s %s changes %s compared to %s, which no update can do; version %s stays as it is", nm.ID, nm.Version, strings.Join(bad, ", "), from, from))
	}
	changed := consentChanges(old, nm)
	if slices.Equal(slices.Sorted(slices.Values(changed)), slices.Sorted(slices.Values(consent))) {
		return nil
	}
	if len(consent) == 0 {
		return withCode(CodeConsentRequired, usagef("module %s %s changes %s compared to %s. Such an update needs the consent of the administration, which only the core asks for; until then version %s stays as it is (vos-supervisor update may change only name and resources)", nm.ID, nm.Version, strings.Join(changed, ", "), from, from))
	}
	return withCode(CodeConsentRequired, usagef("module %s %s changes %s compared to %s, but the administration agreed to %s; version %s stays as it is", nm.ID, nm.Version, orNothing(changed), from, orNothing(consent), from))
}

func orNothing(s []string) string {
	if len(s) == 0 {
		return "nothing"
	}
	return strings.Join(s, ", ")
}

// unsupportedChanges lists what nm changes compared to old that an update
// cannot do even with consent: another database would need a migration
// of the data, a surface that comes or goes a new client (Prepare) or its
// removal.
func unsupportedChanges(old, nm *manifest.Manifest) []string {
	var out []string
	if old.Database != nm.Database {
		out = append(out, "database")
	}
	if (old.Ingress == nil) != (nm.Ingress == nil) {
		out = append(out, "ingress")
	}
	return out
}

// consentChanges lists what the new manifest nm changes compared to old
// beyond version, name and resources: such a change needs the consent of
// the administration in the core, which update cannot ask for.
func consentChanges(old, nm *manifest.Manifest) []string {
	var out []string
	if old.Image != nm.Image {
		out = append(out, "image")
	}
	if (old.Ingress == nil) != (nm.Ingress == nil) || old.Ingress != nil && *old.Ingress != *nm.Ingress {
		out = append(out, "ingress")
	}
	if !slices.Equal(slices.Sorted(slices.Values(old.Permissions)), slices.Sorted(slices.Values(nm.Permissions))) {
		out = append(out, "permissions")
	}
	if !sameProvides(old.Provides, nm.Provides) {
		out = append(out, "provides")
	}
	if old.Database != nm.Database {
		out = append(out, "database")
	}
	if old.Egress != nm.Egress {
		out = append(out, "egress")
	}
	if !slices.Equal(slices.Sorted(slices.Values(old.BrowserOrigins)), slices.Sorted(slices.Values(nm.BrowserOrigins))) {
		out = append(out, "browser_origins")
	}
	return out
}

// sameProvides compares provides, an empty list like a missing one.
func sameProvides(a, b manifest.Provides) bool {
	norm := func(p manifest.Provides) []byte {
		if len(p.Rights) == 0 {
			p.Rights = nil
		}
		data, _ := json.Marshal(p)
		return data
	}
	return bytes.Equal(norm(a), norm(b))
}

// codeHardeningNotRefreshed is the code in the log when an update keeps
// the container settings of the installed version (updatedCompose).
const codeHardeningNotRefreshed = "hardening_not_refreshed"

// updatedCompose returns the Compose file of version nm with image, as
// Compose writes it: an update also brings the hardening of this
// supervisor to a module installed by an older one. Database files, relay
// and sign-in come from raw, the file of the installed version
// (composeInputs); so does the image of db, so an update never changes
// PostgreSQL. If raw does not give them, stale says why, and the file is
// derived from raw as before (derivedCompose).
func updatedCompose(raw []byte, nm *manifest.Manifest, image string, keys *DataKeyFiles) (out []byte, stale, err error) {
	if !pinned(image) {
		return nil, nil, fmt.Errorf("image %q is not pinned to a digest", image)
	}
	if out, stale = refreshedCompose(raw, nm, image, keys); stale == nil {
		return out, nil, nil
	}
	out, err = derivedCompose(raw, nm, image, keys)
	return out, stale, err
}

// refreshedCompose is the file of Compose for nm with the inputs from raw.
// The files of the data key are keys, or nil for those in raw; a module
// without "data_key" gets none.
func refreshedCompose(raw []byte, nm *manifest.Manifest, image string, keys *DataKeyFiles) ([]byte, error) {
	db, ing, kept, err := composeInputs(raw, nm.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case !nm.DataKey:
		keys = nil
	case keys == nil:
		keys = kept
	}
	out, err := Compose(nm, image, db, ing, keys)
	if err != nil {
		return nil, err
	}
	var old composeFile
	if err := json.Unmarshal(raw, &old); err != nil {
		return nil, err
	}
	was, ok := old.Services[dbService]
	if !ok || was.Image == PostgresImage {
		return out, nil
	}
	var f composeFile
	if err := json.Unmarshal(out, &f); err != nil {
		return nil, err
	}
	svc := f.Services[dbService]
	svc.Image = was.Image
	f.Services[dbService] = svc
	if out, err = json.MarshalIndent(f, "", "  "); err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// composeInputs reads from the Compose file raw of module id what Compose
// needs besides manifest and image: the files of the database, and the
// relay (image, socket directory or port) with the sign-in (secret file,
// URLs, revision), and the files of the data key.
func composeInputs(raw []byte, id string) (DBFiles, *Ingress, *DataKeyFiles, error) {
	var f composeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return DBFiles{}, nil, nil, fmt.Errorf("its compose.json cannot be read: %w", err)
	}
	svc, ok := f.Services[id]
	if !ok {
		return DBFiles{}, nil, nil, errors.New("its compose.json has no service of the module")
	}
	var keys *DataKeyFiles
	if k, ok := f.Secrets[dataKeyName]; ok {
		keys = &DataKeyFiles{DataKey: plainPath(k.File), RestoredAt: plainPath(f.Secrets[restoredAtName].File)}
		if keys.DataKey == "" || keys.RestoredAt == "" {
			return DBFiles{}, nil, nil, errors.New("its compose.json has an incomplete data key")
		}
	}
	var db DBFiles
	if _, ok := f.Services[dbService]; ok {
		db = DBFiles{AdminPassword: plainPath(f.Secrets[adminPasswordName].File), Password: plainPath(f.Secrets[passwordName].File),
			InitScript: plainPath(f.Configs["initdb"].File)}
		if db.AdminPassword == "" || db.Password == "" || db.InitScript == "" {
			return DBFiles{}, nil, nil, errors.New("its compose.json lacks a file of the database")
		}
	}
	rel, ok := f.Services[relayService]
	if !ok {
		return db, nil, keys, nil
	}
	ing := &Ingress{RelayImage: rel.Image}
	if len(rel.Ports) > 0 {
		p, err := strconv.Atoi(rel.Ports[0].Published)
		if err != nil {
			return DBFiles{}, nil, nil, errors.New("its compose.json has a relay port that is no number")
		}
		ing.Port = p
	} else {
		i := slices.IndexFunc(rel.Volumes, func(v composeMount) bool { return v.Type == "bind" && v.Target == relayMount })
		if i < 0 {
			return DBFiles{}, nil, nil, errors.New("its compose.json has a relay without its socket directory")
		}
		ing.Dir = plainPath(rel.Volumes[i].Source)
	}
	if s, ok := f.Secrets[oidcSecretName]; ok {
		ing.SignIn = &SignInFiles{ModuleURL: svc.Environment["VOS_MODULE_URL"], Issuer: svc.Environment["VOS_OIDC_ISSUER"],
			SecretFile: plainPath(s.File), Rev: svc.Labels["org.vereinos.sign-in"]}
		if ing.SignIn.ModuleURL == "" || ing.SignIn.Issuer == "" || ing.SignIn.Rev == "" {
			return DBFiles{}, nil, nil, errors.New("its compose.json has an incomplete sign-in")
		}
	}
	return db, ing, keys, nil
}

// plainPath undoes composeLiteral.
func plainPath(s string) string { return strings.ReplaceAll(s, "$$", "$") }

// derivedCompose returns the Compose file raw of the installed version
// with the image, limits and version of nm, the internet access of its
// network (egress) and the port of the module its relay forwards to
// (ingress.port). Everything else stays as it was, the container
// settings included.
func derivedCompose(raw []byte, nm *manifest.Manifest, image string, keys *DataKeyFiles) ([]byte, error) {
	var f composeFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("its compose.json cannot be read for the update: %w", err)
	}
	svc, ok := f.Services[nm.ID]
	if !ok {
		return nil, errors.New("its compose.json has no service of the module")
	}
	mem := int64(nm.Resources.MemoryMB) * 1024 * 1024
	svc.Image, svc.MemLimit, svc.MemswapLimit, svc.CPUs = image, mem, mem, nm.Resources.CPU
	if nm.DataKey && keys != nil {
		if err := addDataKey(&f, &svc, nm.ID, keys); err != nil {
			return nil, err
		}
	}
	f.Services[nm.ID] = svc
	net, ok := f.Networks[Network(nm.ID)]
	if !ok {
		return nil, errors.New("its compose.json has no network of the module")
	}
	net.Internal = !nm.Egress
	f.Networks[Network(nm.ID)] = net
	if rel, ok := f.Services[relayService]; ok {
		if nm.Ingress == nil {
			return nil, errors.New("its compose.json has a relay, the new version no surface")
		}
		i := slices.Index(rel.Command, "--to")
		if i < 0 || i+1 >= len(rel.Command) {
			return nil, errors.New("its compose.json has a relay without --to")
		}
		rel.Command = slices.Clone(rel.Command)
		rel.Command[i+1] = nm.ID + ":" + strconv.Itoa(nm.Ingress.Port)
		f.Services[relayService] = rel
	}
	for name, s := range f.Services {
		if _, ok := s.Labels["org.vereinos.version"]; ok {
			s.Labels["org.vereinos.version"] = nm.Version
		}
		if _, ok := s.Environment["VOS_MODULE_VERSION"]; ok {
			s.Environment["VOS_MODULE_VERSION"] = nm.Version
		}
		f.Services[name] = s
	}
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// updateDataKey makes sure module id has the data key and restore mark
// version nm needs and returns the files for its Compose file: those of
// oldCompose, if it has them. With key (from the core) it writes the key
// unless the same is there; without, the file there must be kept.
func updateDataKey(dir, id string, oldCompose, key []byte) (*DataKeyFiles, error) {
	if key == nil {
		if err := checkKeptDataKey(dir, id); err != nil {
			return nil, err
		}
	} else {
		for _, d := range []string{secretsDir(dir), moduleSecretsDir(dir, id)} {
			if err := ensurePrivateDir(d); err != nil {
				return nil, err
			}
		}
		if err := writeDataKey(dir, id, key); err != nil {
			return nil, err
		}
	}
	if err := ensureRestoredAt(dir, id); err != nil {
		return nil, err
	}
	if _, _, kept, err := composeInputs(oldCompose, id); err == nil && kept != nil {
		return kept, nil
	}
	return dataKeyFiles(dir, id), nil
}

// backupBeforeUpdate writes the backup of module st (database kind),
// nothing rotated, and takes the snapshot of its data; it records both in
// mk. The module stays stopped and marked after it, so no change after the
// snapshot is lost. On an error nothing is changed, a snapshot taken is
// gone and the module runs again.
func backupBeforeUpdate(ctx context.Context, env Env, log *slog.Logger, t backupTarget, st *State, kind string, mk *updateMarker) error {
	id := st.ID
	// A module stopped by this run or by an earlier one cut off runs again.
	failed := func(what string, err error) error {
		return errors.Join(fmt.Errorf("module %s: the %s before the update failed; nothing was changed: %w", id, what, err),
			restartIfLeftStopped(context.WithoutCancel(ctx), env, log, t.dir, id))
	}
	if err := removeStaleDumps(t.dir); err != nil {
		return failed("backup", err)
	}
	if kind == "sqlite" {
		res, sum, err := backupVolume(ctx, env, log, t, st, keepStopped, snapshotFile(t.dir, id))
		if res.Path == "" {
			return failed("backup", err)
		}
		fmt.Fprintf(env.Stdout, "Backup before the update: %s\n", res.Path)
		mk.Backup = res.Path
		if err != nil {
			discardSnapshot(context.WithoutCancel(ctx), env, log, t.dir, id, true, kind)
			return failed("snapshot", err)
		}
		mk.Snapshot, mk.SnapshotSHA256 = snapshotVolume, sum
		return nil
	}
	res, err := dumpDatabase(ctx, env, log, t, st)
	if err != nil {
		return failed("backup", err)
	}
	fmt.Fprintf(env.Stdout, "Backup before the update: %s\n", res.Path)
	mk.Backup = res.Path
	if err := takeDatabaseSnapshot(ctx, env, log, t.dir, st); err != nil {
		return failed("snapshot", err)
	}
	mk.Snapshot = snapshotDatabase
	return nil
}

// discardSnapshot deletes the snapshot of an update that did not begin;
// a failure goes to the log, removeOrphanSnapshot tries again.
func discardSnapshot(ctx context.Context, env Env, log *slog.Logger, dir, id string, taken bool, kind string) {
	if !taken {
		return
	}
	if _, err := dropSnapshot(ctx, env, dir, id, kind); err != nil {
		log.Warn("the snapshot of the update that did not begin stays; the next update or backup run deletes it", "module", id, "err", err)
	}
}

// keepPrevious copies the files of the installed version into previous/.
func keepPrevious(dir, id string) error {
	prev := previousDir(dir, id)
	if err := ensurePrivateDir(prev); err != nil {
		return err
	}
	for _, name := range previousFiles {
		data, err := os.ReadFile(filepath.Join(moduleDir(dir, id), name))
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(prev, name), data); err != nil {
			return err
		}
	}
	return nil
}

// applyUpdate writes the files of the new version nm, starts it and waits
// like install; then it must keep running for SettleTime without a
// restart. oldCompose is the Compose file of the installed version.
func applyUpdate(ctx context.Context, env Env, dir string, st *State, nm *manifest.Manifest, raw, oldCompose, compose []byte) error {
	id := st.ID
	if err := recreateNetworkIfChanged(ctx, env, dir, id, oldCompose, compose); err != nil {
		return err
	}
	if err := writeFileAtomic(manifestPath(dir, id), raw); err != nil {
		return err
	}
	file := composePath(dir, id)
	if err := writeFileAtomic(file, compose); err != nil {
		return err
	}
	if st.Ingress {
		if err := ensureRelayDir(dir, id); err != nil {
			return err
		}
	}
	project := Project(id)
	if err := env.Docker.ComposeUp(ctx, project, file); err != nil {
		return err
	}
	if err := waitRunning(ctx, env, project, file, id, st.Database == "postgres", st.Ingress); err != nil {
		return err
	}
	return checkSettled(ctx, env, project, file, id)
}

// recreateNetworkIfChanged removes the containers and the network of
// module id in dir (compose down with its compose.json, which names the
// same network before and after) when the internet access of the network
// differs between the Compose files before and after, or before cannot
// be read. Compose versions differ in whether up recreates a network
// whose internal flag changed; an older one would keep the network, and
// a module that lost egress would still reach the internet. Volumes stay.
func recreateNetworkIfChanged(ctx context.Context, env Env, dir, id string, before, after []byte) error {
	now, err := composeInternal(after, id)
	if err != nil {
		return err
	}
	if was, err := composeInternal(before, id); err == nil && was == now {
		return nil
	}
	if err := env.Docker.ComposeDown(ctx, Project(id), composePath(dir, id)); err != nil {
		return fmt.Errorf("recreating the network of module %s failed: %w", id, err)
	}
	return nil
}

// composeInternal reports whether the network of module id in the
// Compose file raw has no internet access.
func composeInternal(raw []byte, id string) (bool, error) {
	var f composeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return false, fmt.Errorf("module %s: its compose.json cannot be read: %w", id, err)
	}
	net, ok := f.Networks[Network(id)]
	if !ok {
		return false, fmt.Errorf("module %s: its compose.json has no network of the module", id)
	}
	return net.Internal, nil
}

// checkSettled watches the running container of module id for
// SettleTime: a module that crashes right after its start is restarted by
// Docker and may look running at a single glance.
func checkSettled(ctx context.Context, env Env, project, file, id string) error {
	cs, err := env.Docker.ComposePS(ctx, project, file)
	if err != nil {
		return err
	}
	c := serviceState(cs, id)
	if c.Name == "" {
		return fmt.Errorf("module %s: docker compose names no container for it", id)
	}
	before, err := env.Docker.RestartCount(ctx, c.Name)
	if err != nil {
		return err
	}
	settle := orDefault(env.SettleTime, defaultSettle)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(settle):
	}
	if cs, err = env.Docker.ComposePS(ctx, project, file); err != nil {
		return err
	}
	if c = serviceState(cs, id); c.State != "running" {
		return fmt.Errorf("the module did not keep running for %s (state: %s)", settle, c.State)
	}
	after, err := env.Docker.RestartCount(ctx, c.Name)
	if err != nil {
		return err
	}
	if after > before {
		return fmt.Errorf("the module restarted %d times within %s after its start", after-before, settle)
	}
	return nil
}

// abandonable refuses (exit 2) --abandon-snapshot for the mark mk unless
// it holds the snapshot of a sqlite module and the rollback has not
// finished: a postgres snapshot is a database next to the module's, and
// whatever keeps it from coming back would stop the restore as well.
func abandonable(mk *updateMarker) error {
	id := mk.ID
	switch {
	case mk.restorePending():
		return usagef("update --abandon-snapshot: module %s is rolled back already and has no snapshot any more; restore the backup from before the update: %s", id, mk.restoreCommand())
	case mk.Snapshot == "":
		return usagef("update --abandon-snapshot: the update of module %s has no snapshot; run vos-supervisor update %s --rollback", id, id)
	case mk.Snapshot == snapshotDatabase:
		return usagef("update --abandon-snapshot: module %s keeps its snapshot as a database; fix the database first; backup restore needs it too. Then run vos-supervisor update %s --rollback", id, id)
	case mk.Snapshot != snapshotVolume:
		return usagef("update --abandon-snapshot: module %s has a snapshot of the unknown kind %q", id, mk.Snapshot)
	}
	return nil
}

// rollbackUpdate stops the module of the unfinished update mk and puts the
// files of the old version back. Without a database the old version
// starts again (its image is still there, pinned by digest). With one it
// puts the snapshot from before the update back and starts the old
// version on it (rollbackWithData); if that fails while the snapshot may
// be intact, snapshot and mark stay for update --rollback. Without a
// usable snapshot (missing or damaged) the module
// stays off: the new version may have migrated the data, so it needs the
// backup first, which only the administration can decrypt. The mark goes
// once the module runs again, otherwise it turns into
// phaseRestorePending, which backup restore clears; on an error it stays
// for the next update --rollback. Run again while the restore is pending,
// it starts the database (postgres) and repeats the restore command.
// abandon (--abandon-snapshot, checked by abandonable) treats the
// snapshot as unusable without trying it, for a failure that does not
// pass.
func rollbackUpdate(ctx context.Context, env Env, log *slog.Logger, dir string, mk *updateMarker, abandon bool) error {
	id := mk.ID
	project, file := Project(id), composePath(dir, id)
	if mk.restorePending() {
		startDBForRestore(ctx, env, log, dir, mk)
		writeRestoreHint(env.Stdout, mk)
		return nil
	}
	retry := fmt.Sprintf("run vos-supervisor update %s --rollback again", id)
	log.Warn("rolling back the update", "module", id, "from", mk.To, "to", mk.From)
	if err := env.Docker.ComposeStop(ctx, project, file); err != nil {
		return fmt.Errorf("roll back module %s: stopping it failed, nothing was restored; once Docker works, %s: %w", id, retry, err)
	}
	for _, name := range previousFiles {
		data, err := os.ReadFile(filepath.Join(previousDir(dir, id), name))
		if err == nil {
			err = writeFileAtomic(filepath.Join(moduleDir(dir, id), name), data)
		}
		if err != nil {
			return fmt.Errorf("roll back module %s: putting back %s of version %s failed; %s: %w", id, name, mk.From, retry, err)
		}
	}
	// Always down, not only when egress changed: after a failed down the
	// files are already back, and a second rollback could no longer tell
	// that the network was made by the new version. Volumes stay.
	if err := env.Docker.ComposeDown(ctx, project, file); err != nil {
		return fmt.Errorf("roll back module %s: the files of version %s are back, but its network was not recreated; %s: %w", id, mk.From, retry, err)
	}
	st, err := readState(moduleDir(dir, id))
	if err == nil && st == nil {
		err = errors.New("state.json is missing")
	}
	if err != nil {
		return fmt.Errorf("roll back module %s: %w", id, err)
	}
	if mk.Database == "" {
		if err := startModule(ctx, env, dir, st); err != nil {
			return fmt.Errorf("roll back module %s: the files of version %s are back, but it did not start; %s: %w", id, mk.From, retry, err)
		}
		if err := os.Remove(updateMarkerPath(dir, id)); err != nil {
			return fmt.Errorf("module %s is rolled back to %s, but its update mark stays: %w", id, mk.From, err)
		}
		log.Info("update rolled back", "module", id, "version", mk.From)
		fmt.Fprintf(env.Stdout, "Module %s rolled back to %s; it is running.\n", id, mk.From)
		return nil
	}
	if mk.Snapshot != "" {
		err := errSnapshotAbandoned
		if !abandon {
			err = restoreSnapshot(ctx, env, dir, st, mk)
		}
		if err == nil {
			return rollbackWithData(ctx, env, log, dir, st, mk, retry)
		}
		if !snapshotUnusable(err) {
			// Docker or db failed, the snapshot may well be intact: it
			// stays, and so does the mark without restore_pending.
			way := ""
			if mk.Snapshot == snapshotVolume {
				way = fmt.Sprintf("; if it keeps failing: vos-supervisor update %s --rollback --abandon-snapshot --yes (needs the backup identity)", id)
			}
			log.Warn("restoring the snapshot from before the update failed; it stays for the next rollback", "module", id, "snapshot", mk.Snapshot, "err", err)
			return fmt.Errorf("roll back module %s: the files of version %s are back, but putting back its data from the snapshot failed; the snapshot stays and the module stays stopped; %s%s: %w", id, mk.From, retry, way, err)
		}
		if abandon {
			log.Warn("the snapshot from before the update is abandoned; the module needs the backup from before the update", "module", id, "snapshot", "abandoned")
		} else {
			log.Warn("the snapshot from before the update could not be restored; the module needs the backup from before the update", "module", id, "snapshot", mk.Snapshot, "err", err)
		}
		fmt.Fprintf(env.Stdout, "Module %s: the snapshot of its data from before the update could not be restored (%v).\n", id, err)
		if _, err := dropSnapshot(ctx, env, dir, id, mk.Database); err != nil {
			log.Warn("the snapshot from before the update stays; the next backup run after the restore deletes it", "module", id, "err", err)
		}
	}
	pending := *mk
	// The snapshot is gone or of no use any more.
	pending.Phase, pending.Snapshot, pending.SnapshotSHA256 = phaseRestorePending, "", ""
	if err := writeUpdateMarker(dir, pending); err != nil {
		return fmt.Errorf("module %s is back at version %s, but its update mark could not record that the restore is pending; %s: %w", id, mk.From, retry, err)
	}
	startDBForRestore(ctx, env, log, dir, &pending)
	log.Warn("update rolled back; the module stays stopped until its backup is restored", "module", id, "version", mk.From, "backup", filepath.Base(mk.Backup))
	writeRestoreHint(env.Stdout, &pending)
	return nil
}

// rollbackWithData finishes the rollback of mk once the data of the
// module st is back from the snapshot: the old version starts, then the
// mark goes, then the snapshot. In this order a run cut off anywhere
// still has the mark with the snapshot, or the module is back and only
// an orphaned snapshot is left (removeOrphanSnapshot).
func rollbackWithData(ctx context.Context, env Env, log *slog.Logger, dir string, st *State, mk *updateMarker, retry string) error {
	id := mk.ID
	// The data is that of the start of the update.
	if err := markRestored(dir, id, mk.StartedAt); err != nil {
		return markedRestored(id, retry, err)
	}
	if err := startModule(ctx, env, dir, st); err != nil {
		return fmt.Errorf("roll back module %s: the files and data of version %s are back, but it did not start; %s: %w", id, mk.From, retry, err)
	}
	if err := os.Remove(updateMarkerPath(dir, id)); err != nil {
		return fmt.Errorf("module %s is rolled back to %s with its data, but its update mark stays: %w", id, mk.From, err)
	}
	if _, err := dropSnapshot(ctx, env, dir, id, mk.Database); err != nil {
		log.Warn("the snapshot from before the update stays; the next update or backup run deletes it", "module", id, "err", err)
	}
	// The new version may have run since the update began, also long
	// after a run cut off, and done erasures the snapshot undoes.
	started := mk.StartedAt.UTC().Format(time.RFC3339)
	log.Info("update rolled back with the data from before it", "module", id, "version", mk.From, "snapshot", mk.Snapshot)
	log.Warn("erasures done in the module since the update began are undone; do them again", "module", id, "since", started)
	fmt.Fprintf(env.Stdout, "Module %s rolled back to %s with its data from before the update; it is running. The changes made by version %s are lost.\n", id, mk.From, mk.To)
	fmt.Fprintf(env.Stdout, "Everything changed or deleted in the module after %s is missing. Delete again what was deleted since then (docs/backup.md).\n", started)
	return nil
}

// startDBForRestore starts the database of a postgres module, which
// backup restore needs; the module itself stays off.
func startDBForRestore(ctx context.Context, env Env, log *slog.Logger, dir string, mk *updateMarker) {
	if mk.Database != "postgres" {
		return
	}
	if err := env.Docker.ComposeUpService(ctx, Project(mk.ID), composePath(dir, mk.ID), dbService); err != nil {
		log.Warn("the database of the module did not start; start it before the restore", "module", mk.ID, "err", err)
	}
}

func writeRestoreHint(w io.Writer, mk *updateMarker) {
	fmt.Fprintf(w, "Module %s is back at version %s, but stopped: version %s may have changed its data already.\n", mk.ID, mk.From, mk.To)
	fmt.Fprintf(w, "Until the backup made before the update is restored, start, update and backup create refuse the module.\n")
	fmt.Fprintf(w, "Restore it (paste the identity on stdin); the restore starts the module again:\n")
	fmt.Fprintf(w, "  %s\n", mk.restoreCommand())
}

// checkPendingRestore refuses (exit 2) to restore module mk.ID from the
// backup at path, created at created, while the backup from before the
// rolled back update is pending: only that one, or an older one, holds
// data the old version can read for sure.
func checkPendingRestore(mk *updateMarker, path string, created time.Time) error {
	if created.Before(mk.StartedAt) {
		return nil
	}
	a, aerr := os.Stat(path)
	b, berr := os.Stat(mk.Backup)
	if aerr == nil && berr == nil && os.SameFile(a, b) {
		return nil
	}
	return usagef("module %s: this backup was made after its update to %s began and may hold data of that version; restore the backup from before the update: %s", mk.ID, mk.To, mk.restoreCommand())
}

// clearPendingRestore removes the mark of module id after its backup was
// restored.
func clearPendingRestore(dir, id string, mk *updateMarker) error {
	if mk == nil {
		return nil
	}
	if err := os.Remove(updateMarkerPath(dir, id)); err != nil {
		return fmt.Errorf("module %s is restored, but the mark of the rolled back update stays, so start and update still refuse it; delete %s by hand: %w", id, updateMarkerPath(dir, id), err)
	}
	return nil
}
