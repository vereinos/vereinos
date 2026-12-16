package supervisor

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/version"
)

// Backups of modules with database "sqlite" ("cold backup"): the module's
// service is stopped, docker cp reads its data volume as a tar, the
// module starts again. docs/backup.md explains why there is no online
// copy (no sqlite3 in distroless images, attachments next to the
// database, the supervisor opens no module database).
const (
	// volumeEntry is the data volume, as a tar, in the backup of a module
	// with database "sqlite".
	volumeEntry = "volume.tar"
	// volumeDir is where a module's data volume vos-mod-<id>-data is mounted.
	volumeDir = "/data"
	// volumeOwner owns every entry written into a data volume (moduleUser).
	volumeOwner = 65532
	// volumeTmpPattern names the plain copy of a volume in backup-tmp/.
	volumeTmpPattern = "volume-*"
	copyTimeout      = 30 * time.Minute
	// stopMarkPrefix names the marks in backup-tmp/: stopped-<id> says that
	// a backup stopped the running module id and has not started it yet.
	// A run killed in between (SIGKILL, power cut) leaves the mark; Docker
	// keeps the stopped container off (restart: unless-stopped), so the
	// next backup run and serve start the module (restartIfLeftStopped).
	stopMarkPrefix = "stopped-"
)

// stoppedStates are container states in which nothing writes to /data.
var stoppedStates = map[string]bool{"exited": true, "created": true, "dead": true}

// moduleContainer returns the container of module st's service; if it has
// none, ComposeCreate makes it without starting it.
func moduleContainer(ctx context.Context, env Env, dir string, st *State) (Container, error) {
	project, file := Project(st.ID), composePath(dir, st.ID)
	cs, err := env.Docker.ComposePS(ctx, project, file)
	if err != nil {
		return Container{}, err
	}
	if c := serviceState(cs, st.ID); c.State != "not created" {
		return c, nil
	}
	return createContainer(ctx, env, dir, st)
}

// createContainer runs ComposeCreate for module st and returns the
// container of its service.
func createContainer(ctx context.Context, env Env, dir string, st *State) (Container, error) {
	project, file := Project(st.ID), composePath(dir, st.ID)
	if st.Ingress {
		if err := ensureRelayDir(dir, st.ID); err != nil {
			return Container{}, err
		}
	}
	if err := env.Docker.ComposeCreate(ctx, project, file); err != nil {
		return Container{}, err
	}
	cs, err := env.Docker.ComposePS(ctx, project, file)
	if err != nil {
		return Container{}, err
	}
	c := serviceState(cs, st.ID)
	if c.State == "not created" || c.Name == "" {
		return Container{}, fmt.Errorf("module %s: docker compose created no container for it", st.ID)
	}
	return c, nil
}

// stopService stops the service of module id and waits until all its
// containers stopped: the state compose ps reports can lag behind
// compose stop. If the service still runs after half of the wait, it
// sends the stop once more.
func stopService(ctx context.Context, env Env, dir, id string) error {
	project, file := Project(id), composePath(dir, id)
	if err := env.Docker.ComposeStopService(ctx, project, file, id); err != nil {
		return err
	}
	timeout := orDefault(env.WaitTimeout, defaultWait)
	poll := orDefault(env.PollInterval, defaultPoll)
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	again := time.After(timeout / 2)
	last := Container{State: "unknown"}
	for {
		cs, err := env.Docker.ComposePS(wctx, project, file)
		if err != nil && wctx.Err() == nil {
			return err
		}
		if err == nil {
			c, stopped := serviceStopped(cs, id)
			if stopped {
				return nil
			}
			last = c
		}
		select {
		case <-wctx.Done():
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("module %s: wait for the stop: %w", id, err)
			}
			return notStopped(ctx, env, id, last, timeout)
		case <-again:
			again = nil
			if err := env.Docker.ComposeStopService(wctx, project, file, id); err != nil && wctx.Err() == nil {
				return err
			}
		case <-time.After(poll):
		}
	}
}

// notStopped is the error of a service that did not stop within timeout.
// The restart count tells a container Docker started again from one
// whose stop never took effect; without it the message is shorter.
func notStopped(ctx context.Context, env Env, id string, c Container, timeout time.Duration) error {
	msg := fmt.Sprintf("module %s did not stop (state: %s)", id, c.State)
	if c.Name == "" {
		return fmt.Errorf("%s after %s", msg, timeout)
	}
	if n, err := env.Docker.RestartCount(ctx, c.Name); err == nil {
		return fmt.Errorf("%s: container %s after %s, restart count %d", msg, c.Name, timeout, n)
	}
	return fmt.Errorf("%s: container %s after %s", msg, c.Name, timeout)
}

// serviceStopped reports whether every container of service in cs is in
// one of stoppedStates; no container counts as stopped. Otherwise it
// returns the first container that is not.
func serviceStopped(cs []Container, service string) (Container, bool) {
	for _, c := range cs {
		if c.Service == service && !stoppedStates[c.State] {
			return c, false
		}
	}
	return Container{}, true
}

// startService starts the service of module id again after stopService
// and waits like start. Only what stopService stopped: the relay kept
// running, and its socket directory under /run is read-only for the
// nightly backup unit.
func startService(ctx context.Context, env Env, dir, id string) error {
	project, file := Project(id), composePath(dir, id)
	if err := env.Docker.ComposeUpService(ctx, project, file, id); err != nil {
		return err
	}
	if err := waitRunning(ctx, env, project, file, id, false, false); err != nil {
		return fmt.Errorf("%w; see docker compose -p %s -f %s logs", err, project, file)
	}
	return nil
}

func stopMarkPath(dir, id string) string {
	return filepath.Join(backupTmpDir(dir), stopMarkPrefix+id)
}

// markStopped writes the mark of module id before a backup stops it; the
// caller made backup-tmp/.
func markStopped(dir, id string, now time.Time) error {
	if err := os.WriteFile(stopMarkPath(dir, id), []byte(now.UTC().Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

// stopMarked reports whether the mark of module id is there.
func stopMarked(dir, id string) (bool, error) {
	if exists, err := existingPrivateDir(backupTmpDir(dir)); err != nil || !exists {
		return false, err
	}
	_, err := os.Lstat(stopMarkPath(dir, id))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("backup: %w", err)
	}
	return true, nil
}

// clearStopMark deletes the mark of module id, if there is one.
func clearStopMark(dir, id string) error {
	if exists, err := existingPrivateDir(backupTmpDir(dir)); err != nil || !exists {
		return err
	}
	if err := os.Remove(stopMarkPath(dir, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

// restartIfLeftStopped starts module id again if a backup run that was
// killed left its mark, and deletes the mark. The caller holds the lock.
func restartIfLeftStopped(ctx context.Context, env Env, log *slog.Logger, dir, id string) error {
	marked, err := stopMarked(dir, id)
	if err != nil || !marked {
		return err
	}
	project, file := Project(id), composePath(dir, id)
	cs, err := env.Docker.ComposePS(ctx, project, file)
	if err != nil {
		return fmt.Errorf("module %s: an interrupted backup left it stopped, and its state is unknown: %w", id, err)
	}
	if serviceState(cs, id).State != "running" {
		log.Warn("an interrupted backup left the module stopped; starting it again", "module", id)
		if err := startService(ctx, env, dir, id); err != nil {
			return fmt.Errorf("module %s: an interrupted backup left it stopped, and it did not start again (vos-supervisor start %s): %w", id, id, err)
		}
		log.Info("module started again", "module", id)
	}
	return clearStopMark(dir, id)
}

// restartLeftStopped runs restartIfLeftStopped for every mark, at the
// start of serve: after a reboot no backup may run for a day. Modules
// that are no longer installed only lose their mark.
func restartLeftStopped(ctx context.Context, env Env, dir string, log *slog.Logger) {
	tmp := backupTmpDir(dir)
	if exists, err := existingPrivateDir(tmp); err != nil || !exists {
		if err != nil {
			log.Error("starting modules an interrupted backup left stopped failed", "err", err)
		}
		return
	}
	marks, err := filepath.Glob(filepath.Join(tmp, stopMarkPrefix+"*"))
	if err != nil || len(marks) == 0 {
		return
	}
	unlock, err := lock(dir)
	if err != nil {
		log.Warn("starting modules an interrupted backup left stopped skipped; the next backup run or vos-supervisor start <id> starts them", "err", err)
		return
	}
	defer func() {
		if err := unlock(); err != nil {
			log.Error("remove lock", "err", err)
		}
	}()
	for _, m := range marks {
		id := strings.TrimPrefix(filepath.Base(m), stopMarkPrefix)
		if !manifest.ValidID(id) {
			continue
		}
		st, err := readState(moduleDir(dir, id))
		var updating bool
		if err == nil {
			updating, err = updateInterrupted(dir, id)
		}
		switch {
		case err != nil:
		case st == nil:
			err = clearStopMark(dir, id)
		case updating:
			log.Warn("an unfinished update left the module stopped; it stays stopped, vos-supervisor start <id> says what it needs", "module", id)
		default:
			err = restartIfLeftStopped(ctx, env, log, dir, id)
		}
		if err != nil {
			log.Error("starting a module an interrupted backup left stopped failed", "module", id, "err", err)
		}
	}
}

// afterCopy says what backupVolume does with a module it stopped for the copy.
type afterCopy int

const (
	// startAfterCopy starts it again right after the copy, before the
	// encryption (backup create).
	startAfterCopy afterCopy = iota
	// keepStopped leaves it stopped and marked (stopMarkPrefix) once the
	// backup is written, since the caller changes it next (update,
	// restore); after a failure it starts again.
	keepStopped
	// neverStart neither marks nor starts it, not even after a failure: a
	// module whose rolled back update awaits its restore must not run.
	neverStart
)

// backupVolume writes a backup of the data volume of the sqlite module st
// into t.outDir. A running module is stopped for the copy; after deals
// with it then. If only the start of startAfterCopy fails, the backup is
// written: res is set and err says "did not start". With snapshot set the
// plain copy is not deleted but moved there, and sum is its SHA-256; if
// only that move fails, res is set and the module stays stopped and
// marked. The caller holds the lock and rotates.
func backupVolume(ctx context.Context, env Env, log *slog.Logger, t backupTarget, st *State, after afterCopy, snapshot string) (res backup.Result, sum string, err error) {
	id := st.ID
	c, err := moduleContainer(ctx, env, t.dir, st)
	if err != nil {
		return backup.Result{}, "", err
	}
	tmp := backupTmpDir(t.dir)
	if err := ensurePrivateDir(tmp); err != nil {
		return backup.Result{}, "", err
	}
	f, err := os.CreateTemp(tmp, volumeTmpPattern)
	if err != nil {
		return backup.Result{}, "", fmt.Errorf("backup: %w", err)
	}
	defer func() {
		_ = f.Close()
		if rerr := os.Remove(f.Name()); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove the plain copy %s: %w", f.Name(), rerr))
		}
	}()

	running := !stoppedStates[c.State]
	var down time.Time
	// started turns false once the module is marked and about to stop.
	started := true
	// startAgain runs even if ctx ended (SIGTERM): the module must not stay
	// off because of a backup.
	startAgain := func() error {
		if started {
			return nil
		}
		started = true
		if err := startService(context.WithoutCancel(ctx), env, t.dir, id); err != nil {
			// The mark stays: the next run tries again.
			return err
		}
		log.Info("module started again", "module", id, "downtime", time.Since(down).Round(time.Millisecond).String())
		if err := clearStopMark(t.dir, id); err != nil {
			// The next run sees the module running and deletes it.
			log.Warn("the mark of the stopped module stays", "module", id, "err", err)
		}
		return nil
	}
	defer func() {
		if err != nil && res.Path == "" {
			if serr := startAgain(); serr != nil {
				err = errors.Join(err, fmt.Errorf("module %s did not start again: %w", id, serr))
			}
		}
	}()

	start := time.Now()
	createdAt := env.Now()
	if running {
		if after != neverStart {
			if err := markStopped(t.dir, id, createdAt); err != nil {
				return backup.Result{}, "", err
			}
			started = false
		}
		log.Info("stopping module for the backup", "module", id)
		down = time.Now()
		if err := stopService(ctx, env, t.dir, id); err != nil {
			return backup.Result{}, "", err
		}
	}
	var w io.Writer = f
	h := sha256.New()
	if snapshot != "" {
		w = io.MultiWriter(f, h)
	}
	skipped, err := copyVolume(ctx, env.Docker, c.Name, w)
	if err == nil {
		err = f.Close()
	}
	var startErr error
	if after == startAfterCopy {
		startErr = startAgain()
	}
	if err != nil {
		return backup.Result{}, "", fmt.Errorf("module %s: copying its data volume failed: %w", id, err)
	}
	if skipped > 0 {
		log.Warn("left out entries of the data volume that are neither directories nor regular files (symlinks, devices)", "module", id, "skipped", skipped)
	}
	m := backup.Manifest{Kind: backup.ModuleKind(id), CreatedAt: createdAt, Program: version.Version,
		ID: id, Version: st.Version, Digest: st.Digest}
	res, err = backup.Create(t.outDir, t.recipients, m, []backup.Entry{{Name: volumeEntry, Path: f.Name()}})
	if err != nil {
		return backup.Result{}, "", fromBackup(err)
	}
	log.Info("backup written", "module", id, "file", filepath.Base(res.Path), "size", res.Size,
		"duration", time.Since(start).Round(time.Millisecond).String())
	if startErr != nil {
		return res, "", fmt.Errorf("the backup of module %s is written, but the module did not start: %w", id, startErr)
	}
	if snapshot != "" {
		size, err := keepVolumeSnapshot(f.Name(), snapshot)
		if err != nil {
			return res, "", fmt.Errorf("module %s: keeping the snapshot of its data volume failed: %w", id, err)
		}
		log.Info("snapshot taken", "module", id, "kind", snapshotVolume, "size", size)
		return res, hex.EncodeToString(h.Sum(nil)), nil
	}
	return res, "", nil
}

// copyVolume writes the data volume of container to w as a tar that
// filterVolume made safe.
func copyVolume(ctx context.Context, d Docker, container string, w io.Writer) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := d.CopyFrom(ctx, container, volumeDir, pw, copyTimeout)
		pw.CloseWithError(err)
		done <- err
	}()
	src := &errReader{r: pr}
	skipped, ferr := filterVolume(src, w, tarFromDocker)
	if ferr != nil {
		cancel()
		pr.CloseWithError(ferr)
	}
	cerr := <-done
	// A failing docker cp shows up in the filter as a read error; its own
	// error says more.
	if cerr != nil && (ferr == nil || src.err != nil) {
		return skipped, cerr
	}
	return skipped, ferr
}

// copyIntoVolume unpacks the volume.tar r of a backup, made safe again by
// filterVolume, into the data volume of container.
func copyIntoVolume(ctx context.Context, d Docker, container string, r io.Reader) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := d.CopyTo(ctx, container, volumeDir, pr, copyTimeout)
		if err != nil {
			pr.CloseWithError(err)
		} else {
			pr.CloseWithError(errors.New("docker cp ended before the end of the archive"))
		}
		done <- err
	}()
	_, ferr := filterVolume(r, pw, tarFromBackup)
	pw.CloseWithError(ferr)
	if ferr != nil {
		cancel()
	}
	cerr := <-done
	var we *writeError
	if cerr != nil && (ferr == nil || errors.As(ferr, &we)) {
		return cerr
	}
	return ferr
}

// tarSource tells filterVolume where a tar stream comes from.
type tarSource int

const (
	// tarFromDocker is the output of docker cp <c>:/data -: every entry lies
	// below data/; entries that are neither directories nor regular files
	// are left out and counted.
	tarFromDocker tarSource = iota
	// tarFromBackup is volume.tar of a backup: entries relative to /data, any
	// other type is damage (ErrCorrupt).
	tarFromBackup
)

// writeError is a failure to write the filtered stream, not damage.
type writeError struct{ err error }

func (e *writeError) Error() string { return "write the data volume: " + e.err.Error() }
func (e *writeError) Unwrap() error { return e.err }

// filterVolume reads the tar stream src and writes it to dst (nil: only
// check) as a new tar of directories and regular files with clean
// relative names, each directory before what it holds, owner 65532:65532
// and permission bits without setuid, setgid or sticky. Since an age backup
// is not authenticated, restore writes only what this function wrote, so
// docker cp cannot place anything outside /data. Messages name entries by
// number only: names in a volume are personal data.
func filterVolume(src io.Reader, dst io.Writer, from tarSource) (skipped int, err error) {
	tr := tar.NewReader(src)
	var tw *tar.Writer
	ew := &errWriter{w: dst}
	if dst != nil {
		tw = tar.NewWriter(ew)
	}
	bad := func(i int, format string, args ...any) error {
		msg := fmt.Sprintf("entry %d of %s: %s", i, volumeEntry, fmt.Sprintf(format, args...))
		if from == tarFromBackup {
			return fmt.Errorf("%w: %s", backup.ErrCorrupt, msg)
		}
		return errors.New("docker cp: " + msg)
	}
	// wrote tells a failed write from damaged input.
	wrote := func() error {
		if ew.err != nil {
			return &writeError{err: ew.err}
		}
		return nil
	}
	kinds := map[string]byte{}
	for i := 1; ; i++ {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			if from == tarFromDocker && i == 1 {
				return skipped, errors.New("docker cp delivered no /data")
			}
			break
		}
		if err != nil {
			if from == tarFromBackup {
				return skipped, fmt.Errorf("%w: entry %d of %s: %w", backup.ErrCorrupt, i, volumeEntry, err)
			}
			return skipped, fmt.Errorf("docker cp: entry %d: %w", i, err)
		}
		name := hdr.Name
		if from == tarFromDocker {
			// docker cp names the entries after the base of the path it copies.
			if i == 1 {
				if name != "data/" && name != "data" || hdr.Typeflag != tar.TypeDir {
					return skipped, bad(i, "is not the directory /data")
				}
				continue
			}
			rest, ok := strings.CutPrefix(name, "data/")
			if !ok {
				return skipped, bad(i, "lies outside of /data")
			}
			name = rest
		}
		if hdr.Typeflag != tar.TypeDir && hdr.Typeflag != tar.TypeReg {
			if from == tarFromDocker {
				skipped++
				continue
			}
			return skipped, bad(i, "type %q is neither a directory nor a regular file", hdr.Typeflag)
		}
		for k := range hdr.PAXRecords {
			if strings.HasPrefix(k, "GNU.sparse.") {
				return skipped, bad(i, "is a sparse file")
			}
		}
		clean := strings.TrimSuffix(name, "/")
		switch {
		case !fs.ValidPath(clean) || clean == "." || hdr.Typeflag == tar.TypeReg && clean != name:
			return skipped, bad(i, "has an invalid name")
		case hdr.Size < 0:
			return skipped, bad(i, "has a negative size")
		}
		if _, dup := kinds[clean]; dup {
			return skipped, bad(i, "appears twice")
		}
		if parent := path.Dir(clean); parent != "." {
			switch kinds[parent] {
			case tar.TypeDir:
			case tar.TypeReg:
				return skipped, bad(i, "lies below a file")
			default:
				return skipped, bad(i, "comes before its directory")
			}
		}
		kinds[clean] = hdr.Typeflag
		if tw == nil {
			continue
		}
		out := &tar.Header{Typeflag: hdr.Typeflag, Name: clean, Mode: hdr.Mode & 0o777,
			Uid: volumeOwner, Gid: volumeOwner, ModTime: hdr.ModTime}
		if hdr.Typeflag == tar.TypeDir {
			out.Name += "/"
		} else {
			out.Size = hdr.Size
		}
		if err := tw.WriteHeader(out); err != nil {
			if werr := wrote(); werr != nil {
				return skipped, werr
			}
			return skipped, bad(i, "%v", err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := io.Copy(tw, tr); err != nil {
				if werr := wrote(); werr != nil {
					return skipped, werr
				}
				if from == tarFromBackup {
					return skipped, fmt.Errorf("%w: entry %d of %s: %w", backup.ErrCorrupt, i, volumeEntry, err)
				}
				return skipped, fmt.Errorf("docker cp: entry %d: %w", i, err)
			}
		}
	}
	if tw != nil {
		if err := tw.Close(); err != nil {
			if werr := wrote(); werr != nil {
				return skipped, werr
			}
			return skipped, err
		}
	}
	if from == tarFromDocker {
		// docker may pad the archive after its end marker.
		if _, err := io.Copy(io.Discard, src); err != nil {
			return skipped, fmt.Errorf("docker cp: %w", err)
		}
	}
	return skipped, nil
}

// errWriter keeps the first error of w, so a failed write can be told
// from a damaged input.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) Write(p []byte) (int, error) {
	n, err := e.w.Write(p)
	if err != nil && e.err == nil {
		e.err = err
	}
	return n, err
}

// errReader keeps the first error of r other than io.EOF.
type errReader struct {
	r   io.Reader
	err error
}

func (e *errReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && e.err == nil {
		e.err = err
	}
	return n, err
}

// checkModuleEntry is the handler of the first, checking pass over the
// backup of a module with database kind: volume.tar must be what
// filterVolume accepts; a backup of the other kind does not fit (exit 2).
func checkModuleEntry(id, kind string) func(string, int64, io.Reader) error {
	return func(n string, _ int64, r io.Reader) error {
		switch {
		case n == volumeEntry && kind == "sqlite":
			_, err := filterVolume(r, nil, tarFromBackup)
			return err
		case n == dumpEntry && kind == "postgres":
			return nil
		case n == dumpEntry:
			return usagef("module %s keeps its data in a volume (database sqlite), but this is the backup of a PostgreSQL database; nothing was changed", id)
		case n == volumeEntry:
			return usagef("module %s has a PostgreSQL database, but this is the backup of a data volume (database sqlite); nothing was changed", id)
		}
		return fmt.Errorf("%w: unexpected entry %q in a module backup", backup.ErrCorrupt, n)
	}
}

// restoreVolume restores the data volume of the sqlite module st from the
// backup at path, after a backup of the current data (not rotated). The
// caller holds the lock and checked the version. mk is the mark of a rolled
// back update awaiting this restore, or nil; with it a failure never starts
// the module.
func restoreVolume(ctx context.Context, env Env, log *slog.Logger, t backupTarget, st *State, path string, ids []age.Identity, m backup.Manifest, mk *updateMarker) error {
	id := st.ID
	log.Info("checking backup", "module", id, "file", filepath.Base(path))
	_, sums, err := backup.ReadFile(path, ids, backup.Handler{Entry: checkModuleEntry(id, "sqlite")})
	if err != nil {
		return fromBackup(err)
	}
	want, ok := sums[volumeEntry]
	if !ok {
		return fmt.Errorf("%w: the backup holds no data volume", backup.ErrCorrupt)
	}

	log.Info("backing up the current data before the restore", "module", id)
	start := time.Now()
	after := keepStopped
	if mk != nil {
		after = neverStart
	}
	before, _, err := backupVolume(ctx, env, log, t, st, after, "")
	if err != nil {
		return fmt.Errorf("restore of module %s stopped before any change: backing up its current data failed: %w", id, err)
	}
	// The mark is there if the module ran before (or an interrupted backup
	// stopped it): only then does it start again after a failure here. It
	// goes before compose down, so that a run killed after the volume is
	// removed does not lead to a start with empty data.
	wasRunning, err := stopMarked(t.dir, id)
	if err == nil {
		err = clearStopMark(t.dir, id)
	}
	if err == nil {
		err = env.Docker.ComposeDown(ctx, Project(id), composePath(t.dir, id))
	}
	if err != nil {
		err = fmt.Errorf("restore of module %s failed; its data is unchanged: %w", id, err)
		if mk != nil {
			// The unchanged data may be of the rolled back version.
			return fmt.Errorf("%w. The module stays stopped until the backup from before the update is restored: %s", err, mk.restoreCommand())
		}
		if !wasRunning {
			return fmt.Errorf("%w; the module was stopped before and stays stopped", err)
		}
		return errors.Join(err, startModule(context.WithoutCancel(ctx), env, t.dir, st))
	}
	if err := replaceVolume(ctx, env, t.dir, st, func(container string) error {
		return unpackBackup(ctx, env, container, path, ids, want)
	}); err != nil {
		// %v, not %w: whatever the cause, the module now needs a restore
		// (exit 1), even if the backup turned out damaged on this pass.
		if mk != nil {
			// The data from before this restore is of the rolled back
			// version; only the backup from before the update fits.
			return fmt.Errorf("restore of module %s failed after its data volume was removed (%v). The module stays stopped until the backup from before the update is restored: %s",
				id, err, mk.restoreCommand())
		}
		return fmt.Errorf("restore of module %s failed after its data volume was removed (%v). The module stays stopped, so it does not start with empty data. Running the same restore again is safe; to go back to the data from before instead: vos-supervisor backup restore %s --identity <file>",
			id, err, before.Path)
	}
	if err := markRestored(t.dir, id, m.CreatedAt); err != nil {
		return markedRestored(id, "run the same restore again", err)
	}
	if err := startModule(ctx, env, t.dir, st); err != nil {
		return fmt.Errorf("the data of module %s is restored, but the module did not start: %w", id, err)
	}
	created := m.CreatedAt.UTC().Format(time.RFC3339)
	log.Info("module restored", "module", id, "file", filepath.Base(path), "duration", time.Since(start).Round(time.Millisecond).String())
	fmt.Fprintf(env.Stdout, "Module %s restored from the backup of %s; it is running.\n", id, created)
	fmt.Fprintf(env.Stdout, "Everything changed or deleted in the module after %s is missing. Delete again what was deleted since then (docs/backup.md).\n", created)
	if t.rotated {
		fmt.Fprintf(env.Stdout, "The data from before the restore is in %s; it goes with the other backups after --keep-days.\n", before.Path)
	} else {
		fmt.Fprintf(env.Stdout, "The data from before the restore is in %s. The nightly backups do not delete anything in that directory: delete the file once you no longer need it.\n", before.Path)
	}
	return nil
}

// replaceVolume removes the data volume of module st, lets Compose create
// it again (filled from the image like at install) and has fill unpack
// the data into the new container.
func replaceVolume(ctx context.Context, env Env, dir string, st *State, fill func(container string) error) error {
	if err := env.Docker.VolumeRemove(ctx, Volume(st.ID)); err != nil {
		return err
	}
	c, err := createContainer(ctx, env, dir, st)
	if err != nil {
		return err
	}
	return fill(c.Name)
}

// unpackBackup unpacks volume.tar of the backup at path into the data
// volume of container, straight from the decrypted stream; want is its
// SHA-256 from the first, checking pass.
func unpackBackup(ctx context.Context, env Env, container, path string, ids []age.Identity, want string) error {
	_, _, err := backup.ReadFile(path, ids, backup.Handler{Entry: func(n string, _ int64, r io.Reader) error {
		if n != volumeEntry {
			return errors.New("the backup changed while it was restored")
		}
		h := sha256.New()
		if err := copyIntoVolume(ctx, env.Docker, container, io.TeeReader(r, h)); err != nil {
			return err
		}
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != want {
			return errors.New("the backup changed while it was restored")
		}
		return nil
	}})
	return err
}
