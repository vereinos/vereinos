package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/sshsig"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// system is what vos-upgrade needs of the machine; tests replace the
// programs, the clock and the paths.
type system struct {
	dataDir, stateDir, lockPath, signers string
	// recipients is the recipients file of the backups (restore only):
	// with content, the core is backed up before a restore.
	recipients string

	exec  func(ctx context.Context, c command) outcome
	now   func() time.Time
	sleep func(time.Duration)
	// freeSpace returns the free bytes of the file system of dir and its
	// device.
	freeSpace func(dir string) (free, dev uint64, err error)
	lock      func(path string) (func(), error)
	group     func() (int, error)
	chown     func(path string, uid, gid int) error
	bootID    func() string
	stderr    io.Writer

	// health is how long the new core has to start, stable how long it
	// then runs without a restart, poll how often vos-upgrade looks.
	health, stable, poll time.Duration
}

// Steps of an update, as result.json and the log name them.
const (
	stepRequest  = "request"
	stepCheck    = "check"
	stepStop     = "stop"
	stepSnapshot = "snapshot"
	stepInstall  = "install"
	stepStart    = "start"
	stepHealth   = "health"
	stepRollback = "rollback"
	stepDone     = "done"
)

// The unit of the core.
const coreUnit = "vos-core"

// job is one update: its request, log and the group that may read what
// it writes.
type job struct {
	s       *system
	ctx     context.Context
	gid     int
	st      updateproto.State
	log     *runLog
	started time.Time
	// sizes are the sizes checkSpace counted, by version/name: the most
	// copyRelease copies, so a file the core enlarges in between is refused.
	sizes map[string]int64
}

func (s *system) errorf(format string, a ...any) {
	fmt.Fprintf(s.stderr, "vos-upgrade: "+format+"\n", a...)
}

// run handles an interrupted update (inflight) or request.json, under the
// lock. A refused, rolled back or failed update ends with exit 0: its
// result is in result.json.
func (s *system) run(ctx context.Context) int {
	unlock, err := s.lock(s.lockPath)
	if errors.Is(err, errLocked) {
		s.errorf("another run is active; nothing to do")
		return 0
	}
	if err != nil {
		s.errorf("%v", err)
		return 1
	}
	defer unlock()
	gid, err := s.group()
	if err != nil {
		s.errorf("%v", err)
		return 1
	}
	if err := s.prepareStateDir(gid); err != nil {
		s.errorf("%v", err)
		return 1
	}
	if _, err := os.Lstat(s.statePath(updateproto.InflightFile)); err == nil {
		st, err := s.readState()
		if err != nil {
			// Without the state there is no snapshot hash and no package
			// to go back to: only a person can sort it out.
			s.errorf("an update was interrupted, but %s is unreadable (%v); see docs/installation.md#update", s.statePath(updateproto.StateFile), err)
			_ = os.Remove(s.statePath(updateproto.InflightFile))
			return 1
		}
		j := s.newJob(ctx, gid, st)
		j.log.linef(stepRollback, "an update was interrupted in phase %s (restart of the server or of vos-upgrade)", printable(st.Phase))
		j.rollback(updateproto.CodeInterrupted, phaseStep(st.Phase))
		return 0
	}
	raw, err := s.takeRequest()
	if errors.Is(err, fs.ErrNotExist) {
		s.dropLeftovers()
		return 0
	}
	req, perr := parseRequest(raw)
	j := s.newJob(ctx, gid, updateproto.State{ID: req.ID, From: req.From, To: req.To, Arch: req.Arch})
	if err != nil || perr != nil {
		_ = removeBelow(s.dataDir, updateproto.RequestDir, updateproto.RequestFile)
		s.dropLeftovers()
		j.log.linef(stepRequest, "request.json refused: %s", describeRequestError(err, perr))
		if !updateproto.ValidID(req.ID) {
			j.st = updateproto.State{}
		}
		j.finish(updateproto.OutcomeRefused, updateproto.CodeBadRequest, stepRequest, -1)
		return 0
	}
	j.log.linef(stepRequest, "update %s -> %s (%s) requested", req.From, req.To, req.Arch)
	if err := j.setPhase(updateproto.PhaseChecking); err != nil {
		s.errorf("write the state: %v", err)
	}
	if err := removeBelow(s.dataDir, updateproto.RequestDir, updateproto.RequestFile); err != nil {
		j.log.linef(stepRequest, "removing request.json failed: %v", err)
	}
	j.update()
	return 0
}

// dropLeftovers removes, without inflight and without a usable request,
// what a run left that ended before it changed anything (power cut
// between the snapshot and inflight): state.json and the snapshot of
// core.db. A failed rollback leaves the snapshot for the work by hand;
// then the core deletes it after updateproto.SnapshotDays.
func (s *system) dropLeftovers() {
	_ = os.Remove(s.statePath(updateproto.StateFile))
	if s.lastOutcome() == updateproto.OutcomeRollbackFailed {
		return
	}
	if err := removeBelow(s.dataDir, updateproto.SnapshotDir); err != nil {
		s.errorf("removing the snapshot failed: %v", err)
	}
}

// lastOutcome is the outcome in result.json, or "".
func (s *system) lastOutcome() string {
	data, err := readBelow(updateproto.MaxRequest, s.stateDir, updateproto.ResultFile)
	if err != nil {
		return ""
	}
	var r updateproto.Result
	if json.Unmarshal(data, &r) != nil {
		return ""
	}
	return r.Outcome
}

func (s *system) newJob(ctx context.Context, gid int, st updateproto.State) *job {
	now := s.now()
	if st.StartedAt == "" {
		st.StartedAt = now.UTC().Format(time.RFC3339)
	}
	return &job{s: s, ctx: ctx, gid: gid, st: st, log: &runLog{now: s.now}, started: now}
}

func (s *system) statePath(name string) string { return filepath.Join(s.stateDir, name) }

func (j *job) workDir() string { return filepath.Join(j.s.stateDir, updateproto.WorkDir, j.st.ID) }

func (j *job) deb(version string) string {
	return filepath.Join(j.workDir(), version, updateproto.DebName(version, j.st.Arch))
}

// prepareStateDir makes the state directory 0750 root:vereinos, as
// tmpfiles does, so the core can read state, result and log. systemd gives
// the StateDirectory and everything in it to root:root at every start of
// the service; the group goes back here, for the files the core reads.
func (s *system) prepareStateDir(gid int) error {
	if err := os.MkdirAll(s.stateDir, 0o750); err != nil {
		return err
	}
	if err := os.Chmod(s.stateDir, 0o750); err != nil {
		return err
	}
	if err := s.chown(s.stateDir, 0, gid); err != nil {
		return err
	}
	shared := []string{updateproto.ResultFile, updateproto.StateFile, updateproto.InflightFile, updateproto.LogDir}
	if entries, err := os.ReadDir(filepath.Join(s.stateDir, updateproto.LogDir)); err == nil {
		for _, e := range entries {
			shared = append(shared, filepath.Join(updateproto.LogDir, e.Name()))
		}
	}
	for _, name := range shared {
		p := filepath.Join(s.stateDir, name)
		fi, err := os.Lstat(p)
		if err != nil || !(fi.Mode().IsRegular() || fi.IsDir()) {
			continue
		}
		if err := s.chown(p, 0, gid); err != nil {
			return err
		}
	}
	return nil
}

// takeRequest reads request.json: a regular file of at most
// updateproto.MaxRequest bytes, not a symbolic link.
func (s *system) takeRequest() ([]byte, error) {
	data, err := readBelow(updateproto.MaxRequest, s.dataDir, updateproto.RequestDir, updateproto.RequestFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		// Unusable (a link, too large): remove it all the same.
		_ = removeBelow(s.dataDir, updateproto.RequestDir, updateproto.RequestFile)
	}
	return data, err
}

// errUnusable means a file exists but is a link, no regular file or too
// large.
var errUnusable = errors.New("not usable")

// readBelow reads base/parts… with openBelow, at most limit bytes.
func readBelow(limit int64, base string, parts ...string) ([]byte, error) {
	f, err := openBelow(base, parts...)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", errUnusable, err)
	}
	defer f.Close()
	return readLimited(f, limit)
}

func readLimited(f *os.File, limit int64) ([]byte, error) {
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular file", errUnusable, f.Name())
	}
	if fi.Size() > limit {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", errUnusable, f.Name(), limit)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", errUnusable, f.Name(), limit)
	}
	return data, nil
}

// parseRequest decodes request.json strictly. It returns what it could
// read even on an error, so the result can name the ID.
func parseRequest(raw []byte) (updateproto.Request, error) {
	var req updateproto.Request
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		var loose updateproto.Request
		_ = json.Unmarshal(raw, &loose)
		return updateproto.Request{ID: loose.ID}, errors.New("not the JSON of a request")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return updateproto.Request{ID: req.ID}, errors.New("data after the request")
	}
	switch {
	case !updateproto.ValidID(req.ID):
		return updateproto.Request{}, errors.New("id is not 16 hex digits")
	case !updateproto.ValidVersion(req.From) || !updateproto.ValidVersion(req.To):
		return updateproto.Request{ID: req.ID}, errors.New("from or to is not a version YYYY.M.N")
	case !updateproto.ValidArch(req.Arch):
		return updateproto.Request{ID: req.ID}, errors.New("arch is not an architecture")
	}
	return req, nil
}

func describeRequestError(read, parse error) string {
	if read != nil {
		return read.Error()
	}
	return parse.Error()
}

// update runs the steps of a checked request.
func (j *job) update() {
	if code := j.check(); code != "" {
		_ = os.RemoveAll(j.workDir())
		j.finish(updateproto.OutcomeRefused, code, stepCheck, -1)
		return
	}
	if !j.run(stepStop, command{prog: progSystemctl, args: []string{"stop", coreUnit}, env: baseEnv}, false).ok() {
		j.startOld()
		_ = os.RemoveAll(j.workDir())
		j.finish(updateproto.OutcomeRefused, updateproto.CodeCoreFailed, stepStop, -1)
		return
	}
	if err := j.setPhase(updateproto.PhaseSnapshot); err != nil {
		j.log.linef(stepSnapshot, "writing the state failed: %v", err)
	}
	snap := j.run(stepSnapshot, command{prog: progRunuser, args: []string{"-u", "vereinos", "--", progVosCore, "update", "snapshot", "--id", j.st.ID}, env: baseEnv}, false)
	hash := strings.TrimSpace(string(snap.stdout))
	if !snap.ok() || !updateproto.ValidSHA256(hash) {
		j.log.linef(stepSnapshot, "vos-core update snapshot failed; nothing was changed")
		j.abortBeforeInstall()
		return
	}
	j.st.SnapshotSHA256 = hash
	// From here on a restart of the server leads back (interrupted).
	if err := j.setPhase(updateproto.PhaseInstalling); err != nil {
		j.log.linef(stepInstall, "writing the state failed: %v", err)
		j.abortBeforeInstall()
		return
	}
	// Without inflight a restart of the server would not lead back.
	if err := j.s.writeShared(j.s.statePath(updateproto.InflightFile), nil, j.gid); err != nil {
		j.log.linef(stepInstall, "writing inflight failed: %v", err)
		j.abortBeforeInstall()
		return
	}
	inst := j.run(stepInstall, command{prog: progAptGet, args: aptInstall(j.deb(j.st.To)), env: baseEnv}, true)
	if !inst.ok() {
		if j.unchanged() && preinstFailed(inst) {
			j.log.linef(stepInstall, "the backup before the update failed (preinst); nothing was changed")
			_ = os.Remove(j.s.statePath(updateproto.InflightFile))
			j.removeSnapshot()
			j.startOld()
			_ = os.RemoveAll(j.workDir())
			j.finish(updateproto.OutcomeRefused, updateproto.CodeBackupFailed, stepInstall, -1)
			return
		}
		j.rollback(updateproto.CodeInstallFailed, stepInstall)
		return
	}
	if err := j.setPhase(updateproto.PhaseStarting); err != nil {
		j.log.linef(stepStart, "writing the state failed: %v", err)
	}
	if code, step := j.startAndCheck(j.st.To); code != "" {
		j.rollback(code, step)
		return
	}
	j.removeSnapshot()
	_ = os.RemoveAll(j.workDir())
	_ = os.Remove(j.s.statePath(updateproto.InflightFile))
	j.log.linef(stepDone, "vos-core %s runs", j.st.To)
	j.finish(updateproto.OutcomeUpdated, "", stepDone, -1)
}

// abortBeforeInstall ends a run that changed nothing but the snapshot:
// the old core starts again (snapshot_failed).
func (j *job) abortBeforeInstall() {
	j.removeSnapshot()
	j.startOld()
	_ = os.RemoveAll(j.workDir())
	j.finish(updateproto.OutcomeRefused, updateproto.CodeSnapshotFailed, stepSnapshot, -1)
}

// aptInstall are the arguments of apt-get to install the package deb.
// Not --no-download: apt then looks for a local package in its archive
// directory and stops ("Pathname to install is not absolute"). The
// service has no network, so a missing new dependency fails the download
// before dpkg changes anything (install_failed); no retries.
func aptInstall(deb string, extra ...string) []string {
	return append(append([]string{"install", "-y"}, extra...), "-o", "Acquire::Retries=0", "-o", "Dpkg::Options::=--force-confold", deb)
}

// run runs c in step and logs it, with its output if output.
func (j *job) run(step string, c command, output bool) outcome {
	return j.s.runLogged(j.ctx, j.log, step, c, output)
}

// runLogged runs c in step and records it in log, with its output if
// output.
func (s *system) runLogged(ctx context.Context, log *runLog, step string, c command, output bool) outcome {
	o := s.exec(ctx, c)
	log.program(step, c, o, output)
	return o
}

// check is steps 1 and 2: the request against the installed package, the
// copies of both releases against the signature, and the free space. It
// changes nothing but the work directory, and returns a code if the
// update is refused.
func (j *job) check() string {
	st := j.st
	if updateproto.CompareVersions(st.To, st.From) <= 0 {
		j.log.linef(stepCheck, "%s is not newer than %s", st.To, st.From)
		return updateproto.CodeNotNewer
	}
	if err := j.makeWork(); err != nil {
		j.log.linef(stepCheck, "work directory: %v", err)
		return updateproto.CodeNoSpace
	}
	if code := j.checkSpace(); code != "" {
		return code
	}
	for _, v := range []string{st.To, st.From} {
		if code := j.copyRelease(v); code != "" {
			return code
		}
	}
	signers, err := readSigners(j.s.signers)
	if err != nil {
		j.log.linef(stepCheck, "allowed_signers: %v", err)
		return updateproto.CodeSignatureInvalid
	}
	for _, v := range []string{st.To, st.From} {
		if code := j.verifyRelease(v, signers); code != "" {
			return code
		}
	}
	q := j.run(stepCheck, command{prog: progDpkgQuery, args: []string{"-W", "-f", "${Status}\t${Version}", "vereinos"}, env: baseEnv}, false)
	if status, version, _ := strings.Cut(string(q.stdout), "\t"); !q.ok() || status != "install ok installed" || version != st.From {
		j.log.linef(stepCheck, "the installed package is not vereinos %s", st.From)
		return updateproto.CodeVersionMismatch
	}
	a := j.run(stepCheck, command{prog: progDpkg, args: []string{"--print-architecture"}, env: baseEnv}, false)
	if !a.ok() || strings.TrimSpace(string(a.stdout)) != st.Arch {
		j.log.linef(stepCheck, "this system is not %s", st.Arch)
		return updateproto.CodeBadRequest
	}
	for _, v := range []string{st.To, st.From} {
		f := j.run(stepCheck, command{prog: progDpkgDeb, args: []string{"-f", j.deb(v), "Package", "Version", "Architecture"}, env: baseEnv}, false)
		fields := controlFields(f.stdout)
		if !f.ok() || fields["Package"] != "vereinos" || fields["Version"] != v || fields["Architecture"] != st.Arch {
			j.log.linef(stepCheck, "%s is not the package vereinos %s for %s", updateproto.DebName(v, st.Arch), v, st.Arch)
			return updateproto.CodePackageMismatch
		}
	}
	return ""
}

func (j *job) makeWork() error {
	all := filepath.Join(j.s.stateDir, updateproto.WorkDir)
	// Old work directories are of updates that ended.
	if err := os.RemoveAll(all); err != nil {
		return err
	}
	if err := os.MkdirAll(all, 0o700); err != nil {
		return err
	}
	for _, v := range []string{j.st.To, j.st.From} {
		if err := os.MkdirAll(filepath.Join(j.workDir(), v), 0o700); err != nil {
			return err
		}
	}
	return os.Chmod(j.workDir(), 0o700)
}

// copyRelease copies the three files of version from the directory of
// the core into the work directory: only the copies are checked and
// installed, so the core cannot change them afterwards.
func (j *job) copyRelease(version string) string {
	for _, f := range j.releaseFiles(version) {
		err := copyBelow(j.sizes[filepath.Join(version, f.name)], filepath.Join(j.workDir(), version, f.name), j.s.dataDir, updateproto.RequestDir, version, f.name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			j.log.linef(stepCheck, "%s/%s is missing", version, f.name)
			return updateproto.CodeFilesMissing
		case errors.Is(err, errUnusable):
			j.log.linef(stepCheck, "%s/%s: %v", version, f.name, err)
			return updateproto.CodeBadRequest
		case err != nil:
			j.log.linef(stepCheck, "copying %s/%s failed: %v", version, f.name, err)
			return updateproto.CodeNoSpace
		}
	}
	return ""
}

// releaseFile is a file of a release and the most bytes it may have.
type releaseFile struct {
	name  string
	limit int64
}

func (j *job) releaseFiles(version string) []releaseFile {
	return []releaseFile{
		{updateproto.SumsFile, updateproto.MaxSums},
		{updateproto.SigFile, updateproto.MaxSig},
		{updateproto.DebName(version, j.st.Arch), updateproto.MaxDeb},
	}
}

// copyBelow copies base/parts… (openBelow, a regular file of at most
// limit bytes) to the new file dst.
func copyBelow(limit int64, dst, base string, parts ...string) error {
	f, err := openBelow(base, parts...)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return fmt.Errorf("%w: %v", errUnusable, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: not a regular file", errUnusable)
	}
	if fi.Size() > limit {
		return fmt.Errorf("%w: larger than %d bytes", errUnusable, limit)
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(f, limit+1))
	if err == nil && n > limit {
		err = fmt.Errorf("%w: larger than %d bytes", errUnusable, limit)
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func readSigners(path string) ([]sshsig.Signer, error) {
	f, err := openBelow(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := readLimited(f, sshsig.MaxSignersFile)
	if err != nil {
		return nil, err
	}
	signers, _ := sshsig.ParseAllowedSigners(data)
	if len(signers) == 0 {
		return nil, errors.New("no usable key")
	}
	return signers, nil
}

// verifyRelease checks the copies of version: the signature of
// SHA256SUMS and the checksum of the package.
func (j *job) verifyRelease(version string, signers []sshsig.Signer) string {
	dir := filepath.Join(j.workDir(), version)
	sums, err1 := os.ReadFile(filepath.Join(dir, updateproto.SumsFile))
	sig, err2 := os.ReadFile(filepath.Join(dir, updateproto.SigFile))
	if err := errors.Join(err1, err2); err != nil {
		j.log.linef(stepCheck, "reading the copies of %s failed: %v", version, err)
		return updateproto.CodeFilesMissing
	}
	fp, err := sshsig.Verify(signers, updateproto.Principal, updateproto.Namespace, sums, sig)
	if err != nil {
		j.log.linef(stepCheck, "%s/%s: %v", version, updateproto.SigFile, err)
		return updateproto.CodeSignatureInvalid
	}
	j.log.linef(stepCheck, "%s/%s: good signature by %s", version, updateproto.SumsFile, fp)
	name := updateproto.DebName(version, j.st.Arch)
	want, err := updateproto.SumOf(sums, name)
	if err != nil {
		j.log.linef(stepCheck, "%s/%s: no single line for %s", version, updateproto.SumsFile, name)
		return updateproto.CodeChecksumMismatch
	}
	got, err := sha256File(filepath.Join(dir, name))
	if err != nil || got != want {
		j.log.linef(stepCheck, "%s/%s: the SHA-256 does not match SHA256SUMS", version, name)
		return updateproto.CodeChecksumMismatch
	}
	return ""
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// controlFields reads the output of dpkg-deb -f: "Name: value" lines.
func controlFields(out []byte) map[string]string {
	fields := map[string]string{}
	for line := range strings.SplitSeq(string(out), "\n") {
		if k, v, ok := strings.Cut(line, ": "); ok {
			fields[k] = strings.TrimSpace(v)
		}
	}
	return fields
}

// checkSpace runs before the copies, from the sizes of the files the core
// put there (each capped at its limit; copyRelease copies no more than
// counted here), so root never fills a file system the running core and
// the modules still write to. The state directory needs room for the copies;
// data_dir for the snapshot and the database the new version migrates
// (twice core.db) and for unpacking a package (twice the larger one: the
// new one, or the old one on the way back). Both usually share one file
// system; then it needs room for all of it.
func (j *job) checkSpace() string {
	var copies, deb int64
	j.sizes = map[string]int64{}
	for _, v := range []string{j.st.To, j.st.From} {
		for _, f := range j.releaseFiles(v) {
			n := min(sizeBelow(j.s.dataDir, updateproto.RequestDir, v, f.name), f.limit)
			j.sizes[filepath.Join(v, f.name)] = n
			copies += n
			if f.limit == updateproto.MaxDeb {
				deb = max(deb, n)
			}
		}
	}
	data := uint64(2*sizeBelow(j.s.dataDir, "core.db") + 2*deb)
	freeState, devState, err1 := j.s.freeSpace(j.s.stateDir)
	freeData, devData, err2 := j.s.freeSpace(j.s.dataDir)
	if err := errors.Join(err1, err2); err != nil {
		j.log.linef(stepCheck, "free space: %v", err)
		return updateproto.CodeNoSpace
	}
	needState := uint64(copies)
	if devState == devData {
		needState += data
	}
	if freeState < needState || freeData < data {
		j.log.linef(stepCheck, "not enough free space: %d bytes needed in %s (%d free), %d in %s (%d free)",
			needState, j.s.stateDir, freeState, data, j.s.dataDir, freeData)
		return updateproto.CodeNoSpace
	}
	return ""
}

// sizeBelow is the size of the regular file base/parts…, or 0.
func sizeBelow(base string, parts ...string) int64 {
	f, err := openBelow(base, parts...)
	if err != nil {
		return 0
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return 0
	}
	return fi.Size()
}

// unchanged reports whether vereinos from is still installed as it was.
func (j *job) unchanged() bool {
	q := j.run(stepInstall, command{prog: progDpkgQuery, args: []string{"-W", "-f", "${Status}\t${Version}", "vereinos"}, env: baseEnv}, false)
	status, version, _ := strings.Cut(string(q.stdout), "\t")
	return q.ok() && status == "install ok installed" && version == j.st.From
}

// preinstFailed reports whether apt-get stopped because preinst of the
// new package failed: the backup before the update (#20d).
func preinstFailed(o outcome) bool {
	out := string(o.stdout) + string(o.stderr)
	return strings.Contains(out, "pre-installation script") || strings.Contains(out, "the backup before the update failed")
}

// startOld starts the core again after a refusal that stopped it.
func (j *job) startOld() {
	_ = removeBelow(j.s.dataDir, updateproto.RequestDir, updateproto.StartedFile)
	j.run(stepStart, command{prog: progSystemctl, args: []string{"reset-failed", coreUnit}, env: baseEnv}, false)
	j.run(stepStart, command{prog: progSystemctl, args: []string{"start", coreUnit}, env: baseEnv}, false)
}

// startAndCheck starts the core and waits until it is healthy with
// version (startHealthy).
func (j *job) startAndCheck(version string) (string, string) {
	return j.s.startHealthy(j.ctx, j.log, "vos-core "+version, func() {
		if err := j.setPhase(updateproto.PhaseHealth); err != nil {
			j.log.linef(stepHealth, "writing the state failed: %v", err)
		}
	}, func() bool { return j.startedVersion() == version })
}

// startHealthy starts the core and waits until it is healthy: within
// health the unit is active and started reports its start, then for
// stable it does not restart. It returns a code and the step otherwise.
// starting runs once the unit was started.
func (s *system) startHealthy(ctx context.Context, log *runLog, what string, starting func(), started func() bool) (string, string) {
	if err := removeBelow(s.dataDir, updateproto.RequestDir, updateproto.StartedFile); err != nil {
		log.linef(stepStart, "removing started.json failed: %v", err)
	}
	// A core that failed is held by the start limit of systemd; after a
	// rollback the old one must start at once.
	s.runLogged(ctx, log, stepStart, command{prog: progSystemctl, args: []string{"reset-failed", coreUnit}, env: baseEnv}, false)
	s.runLogged(ctx, log, stepStart, command{prog: progSystemctl, args: []string{"start", coreUnit}, env: baseEnv}, false)
	starting()
	deadline := s.now().Add(s.health)
	var restarts string
	for {
		state, n := s.unitState(ctx)
		if state == "failed" {
			log.linef(stepHealth, "the unit vos-core failed (journalctl -u vos-core)")
			return updateproto.CodeCoreFailed, stepHealth
		}
		if state == "active" && started() {
			restarts = n
			break
		}
		if !s.now().Before(deadline) {
			log.linef(stepHealth, "%s did not report its start within %s (journalctl -u vos-core)", what, s.health)
			return updateproto.CodeHealthTimeout, stepHealth
		}
		s.sleep(s.poll)
	}
	log.linef(stepHealth, "%s started; watching it for %s", what, s.stable)
	until := s.now().Add(s.stable)
	for s.now().Before(until) {
		s.sleep(s.poll)
		state, n := s.unitState(ctx)
		if state != "active" || n != restarts {
			log.linef(stepHealth, "vos-core restarted or stopped (state %s, restarts %s -> %s; journalctl -u vos-core)", printable(state), printable(restarts), printable(n))
			return updateproto.CodeCoreFailed, stepHealth
		}
	}
	return "", ""
}

// unitState returns ActiveState and NRestarts of vos-core.
func (s *system) unitState(ctx context.Context) (string, string) {
	o := s.exec(ctx, command{prog: progSystemctl, args: []string{"show", "-p", "ActiveState", "-p", "NRestarts", coreUnit}, env: baseEnv})
	f := map[string]string{}
	for line := range strings.SplitSeq(string(o.stdout), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			f[k] = strings.TrimSpace(v)
		}
	}
	return f["ActiveState"], f["NRestarts"]
}

// startedVersion is the version started.json names, or "".
func (j *job) startedVersion() string {
	data, err := readBelow(updateproto.MaxStarted, j.s.dataDir, updateproto.RequestDir, updateproto.StartedFile)
	if err != nil {
		return ""
	}
	var s updateproto.Started
	if json.Unmarshal(data, &s) != nil {
		return ""
	}
	return s.Version
}

func (j *job) removeSnapshot() {
	if err := removeBelow(j.s.dataDir, updateproto.SnapshotDir); err != nil {
		j.log.linef(stepDone, "removing the snapshot failed: %v", err)
	}
}

// rollback goes back to vereinos from after a failure in step (code): the
// old package without a backup, the snapshot of core.db, the old core.
// If a step fails, vos-core stays stopped and the snapshot stays.
func (j *job) rollback(code, step string) {
	j.log.linef(stepRollback, "going back to %s (%s in step %s)", j.st.From, code, step)
	if err := j.setPhase(updateproto.PhaseRollingBack); err != nil {
		j.log.linef(stepRollback, "writing the state failed: %v", err)
	}
	failed := func(what string) {
		j.run(stepRollback, command{prog: progSystemctl, args: []string{"stop", coreUnit}, env: baseEnv}, false)
		j.log.write(j.byHand())
		_ = os.Remove(j.s.statePath(updateproto.InflightFile))
		j.finish(updateproto.OutcomeRollbackFailed, updateproto.CodeRollbackPrefix+what, step, -1)
	}
	if !j.run(stepRollback, command{prog: progSystemctl, args: []string{"stop", coreUnit}, env: baseEnv}, false).ok() {
		failed("stop")
		return
	}
	if !j.unchanged() {
		env := append(baseEnv[:len(baseEnv):len(baseEnv)], withoutBackup)
		c := command{prog: progAptGet, args: aptInstall(j.deb(j.st.From), "--allow-downgrades"), env: env}
		if !j.run(stepRollback, c, true).ok() || !j.unchanged() {
			failed("install")
			return
		}
	}
	if !updateproto.ValidSHA256(j.st.SnapshotSHA256) {
		j.log.linef(stepRollback, "no snapshot hash in the state")
		failed("restore")
		return
	}
	restore := j.run(stepRollback, command{prog: progRunuser, args: []string{"-u", "vereinos", "--", progVosCore, "update", "restore-snapshot",
		"--sha256", j.st.SnapshotSHA256, "--id", j.st.ID}, env: baseEnv}, false)
	replays, err := strconv.Atoi(strings.TrimSpace(string(restore.stdout)))
	if !restore.ok() || err != nil || replays < 0 {
		failed("restore")
		return
	}
	if code, _ := j.startAndCheck(j.st.From); code != "" {
		failed("start")
		return
	}
	_ = os.RemoveAll(j.workDir())
	_ = os.Remove(j.s.statePath(updateproto.InflightFile))
	j.log.linef(stepDone, "vos-core %s runs again with the data from before the update; %d erasure(s) queued again", j.st.From, replays)
	j.finish(updateproto.OutcomeRolledBack, code, step, replays)
}

// byHand are the commands for the person who has to finish a failed
// rollback.
func (j *job) byHand() string {
	return fmt.Sprintf(`
The automatic rollback failed; vos-core stays stopped and the snapshot of
core.db stays in %s; the core deletes it after %d days.
By hand, as root:
  dpkg --configure -a   (only if dpkg reports an interrupted run)
  VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install -y --allow-downgrades %s
  runuser -u vereinos -- vos-core update restore-snapshot --sha256 %s
  systemctl start vos-core
The core may have erased members, accounts or documents after the
snapshot; restore-snapshot queues the erasures of members and accounts
again, documents deleted since then must be deleted again by hand.
What the core logged: journalctl -u vos-core
See docs/installation.md#update.
`, filepath.Join(j.s.dataDir, updateproto.SnapshotDir), updateproto.SnapshotDays, j.deb(j.st.From), j.st.SnapshotSHA256)
}

// phaseStep is the step a phase of state.json belongs to.
func phaseStep(phase string) string {
	switch phase {
	case updateproto.PhaseInstalling:
		return stepInstall
	case updateproto.PhaseStarting:
		return stepStart
	case updateproto.PhaseHealth:
		return stepHealth
	case updateproto.PhaseRollingBack:
		return stepRollback
	}
	return stepSnapshot
}

// setPhase writes state.json with phase.
func (j *job) setPhase(phase string) error {
	j.st.Phase = phase
	j.st.UpdatedAt = j.s.now().UTC().Format(time.RFC3339)
	if j.s.bootID != nil {
		j.st.BootID = j.s.bootID()
	}
	data, err := json.Marshal(j.st)
	if err != nil {
		return err
	}
	return j.s.writeShared(j.s.statePath(updateproto.StateFile), data, j.gid)
}

// readState reads state.json.
func (s *system) readState() (updateproto.State, error) {
	var st updateproto.State
	data, err := readBelow(updateproto.MaxRequest, s.stateDir, updateproto.StateFile)
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, err
	}
	if !updateproto.ValidID(st.ID) || !updateproto.ValidVersion(st.From) || !updateproto.ValidVersion(st.To) || !updateproto.ValidArch(st.Arch) {
		return st, errors.New("state.json is incomplete")
	}
	return st, nil
}

// finish writes result.json and the log, then removes state.json.
func (j *job) finish(result, code, step string, replays int) {
	r := updateproto.Result{ID: j.st.ID, From: j.st.From, To: j.st.To, Outcome: result, Code: code, Step: step,
		StartedAt: j.st.StartedAt, FinishedAt: j.s.now().UTC().Format(time.RFC3339), Replays: replays}
	j.log.linef(stepDone, "result: %s %s", result, code)
	data, err := json.Marshal(r)
	if err == nil {
		err = j.s.writeShared(j.s.statePath(updateproto.ResultFile), data, j.gid)
	}
	if err != nil {
		j.s.errorf("writing the result failed: %v", err)
	}
	if updateproto.ValidID(r.ID) {
		if err := j.s.saveLog(r.ID, j.log.b.String(), j.gid); err != nil {
			j.s.errorf("writing the log failed: %v", err)
		}
	}
	// After result.json: the core always sees one of the two.
	_ = os.Remove(j.s.statePath(updateproto.StateFile))
	fmt.Fprintf(j.s.stderr, "vos-upgrade: %s %s -> %s: %s %s (step %s)\n", r.ID, r.From, r.To, result, code, step)
}

// writeShared writes path atomically with mode 0640 and the group gid.
func (s *system) writeShared(path string, data []byte, gid int) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o640)
	}
	if err == nil {
		err = s.chown(tmp.Name(), 0, gid)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
