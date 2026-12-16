package main

import (
	"bytes"
	"context"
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

	"github.com/vereinos/vereinos/core/internal/restoreproto"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// restoreJob is one restore of a core backup the core staged: its request,
// log and the group that may read what it writes.
type restoreJob struct {
	s   *system
	ctx context.Context
	gid int
	st  restoreproto.State
	log *runLog
}

// restore handles an interrupted restore (inflight) or request.json below
// core-restore/, under the lock of the core update: both never run at the
// same time. A refused, rolled back or failed restore ends with exit 0:
// its result is in result.json.
func (s *system) restore(ctx context.Context) int {
	// A core update may have started between the check of the core and
	// request.json: wait for it a while, then refuse the request. Ending
	// with request.json in place would start the service again and again
	// until the path unit gives up for good.
	unlock, err := s.lock(s.lockPath)
	for waited := time.Duration(0); errors.Is(err, errLocked) && waited < restoreLockWait; waited += restoreLockRetry {
		s.sleep(restoreLockRetry)
		unlock, err = s.lock(s.lockPath)
	}
	if errors.Is(err, errLocked) {
		return s.refuseLocked(ctx)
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
		st, err := s.readRestoreState()
		if err != nil {
			// The ID is also the directory that holds before.json.
			ids := s.stagedWithBefore()
			if len(ids) != 1 {
				s.errorf("a restore was interrupted, but %s is unreadable (%v) and %d restore(s) left before.json.%s",
					s.statePath(updateproto.StateFile), err, len(ids), rollbackByHand(s.dataDir, "<id>"))
				_ = os.Remove(s.statePath(updateproto.InflightFile))
				return 1
			}
			st = restoreproto.State{ID: ids[0]}
		}
		j := s.newRestoreJob(ctx, gid, st)
		j.log.linef(restoreproto.StepRollback, "a restore was interrupted in phase %s (restart of the server or of vos-upgrade)", printable(st.Phase))
		j.rollback(restoreproto.CodeInterrupted, restorePhaseStep(st.Phase))
		return 0
	}
	raw, err := readBelow(restoreproto.MaxRequest, s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)
	if errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(s.statePath(updateproto.StateFile))
		return 0
	}
	req, perr := parseRestoreRequest(raw)
	if err == nil && perr == nil {
		perr = s.checkStaged(req.ID)
	}
	j := s.newRestoreJob(ctx, gid, restoreproto.State{ID: req.ID, Account: req.Account})
	valid := err == nil && perr == nil
	// state.json before the request goes: the core, missing request.json,
	// then sees the restore running and never records not_taken.
	if valid {
		if err := j.setPhase(restoreproto.PhaseChecking); err != nil {
			s.errorf("write the state: %v", err)
		}
	}
	// The request goes in any case: else the path unit would start the
	// service again and again.
	if rerr := removeBelow(s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile); rerr != nil {
		j.log.linef(restoreproto.StepRequest, "removing request.json failed: %v", rerr)
	}
	if !valid {
		j.log.linef(restoreproto.StepRequest, "request.json refused: %s", describeRequestError(err, perr))
		if !restoreproto.ValidID(req.ID) {
			j.st = restoreproto.State{}
		}
		j.finish(restoreproto.OutcomeRefused, restoreproto.CodeBadRequest, restoreproto.StepRequest, -1)
		return 0
	}
	j.log.linef(restoreproto.StepRequest, "restore of the staged backup %s requested", req.ID)
	j.restore()
	return 0
}

// How long vos-upgrade restore waits for the lock of a running core
// update, and how often it tries.
const (
	restoreLockWait  = 5 * time.Minute
	restoreLockRetry = 5 * time.Second
)

// refuseLocked ends a run that never got the lock: a request is refused
// with busy (nothing changed), an interrupted restore is left for the
// next start of the path unit.
func (s *system) refuseLocked(ctx context.Context) int {
	if _, err := os.Lstat(s.statePath(updateproto.InflightFile)); err == nil {
		s.errorf("a restore was interrupted, but another run holds %s; it goes back once that ended (systemctl restart vos-core-restore.path)", s.lockPath)
		return 1
	}
	raw, err := readBelow(restoreproto.MaxRequest, s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	gid, gerr := s.group()
	if gerr == nil {
		gerr = s.prepareStateDir(gid)
	}
	if gerr != nil {
		s.errorf("%v", gerr)
		return 1
	}
	req, _ := parseRestoreRequest(raw)
	j := s.newRestoreJob(ctx, gid, restoreproto.State{ID: req.ID})
	if rerr := removeBelow(s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile); rerr != nil {
		j.log.linef(restoreproto.StepRequest, "removing request.json failed: %v", rerr)
	}
	j.log.linef(restoreproto.StepRequest, "another run (a core update) held %s for %s; nothing was changed, ask again later", s.lockPath, restoreLockWait)
	j.finish(restoreproto.OutcomeRefused, restoreproto.CodeBusy, restoreproto.StepRequest, -1)
	return 0
}

// stagedWithBefore returns the IDs below core-restore/ with a before.json:
// restores that moved data.
func (s *system) stagedWithBefore() []string {
	entries, err := os.ReadDir(filepath.Join(s.dataDir, restoreproto.RequestDir))
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		if !restoreproto.ValidID(e.Name()) {
			continue
		}
		if _, err := readBelow(restoreproto.MaxInfo, s.dataDir, restoreproto.RequestDir, e.Name(), restoreproto.BeforeFile); err == nil {
			ids = append(ids, e.Name())
		}
	}
	return ids
}

// parseRestoreRequest decodes request.json strictly. It returns what it
// could read even on an error, so the result can name the ID.
func parseRestoreRequest(raw []byte) (restoreproto.Request, error) {
	var req restoreproto.Request
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		var loose restoreproto.Request
		_ = json.Unmarshal(raw, &loose)
		return restoreproto.Request{ID: loose.ID}, errors.New("not the JSON of a request")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return restoreproto.Request{ID: req.ID}, errors.New("data after the request")
	}
	switch {
	case !restoreproto.ValidID(req.ID):
		return restoreproto.Request{}, errors.New("id is not 16 hex digits")
	case req.V != restoreproto.Version:
		return restoreproto.Request{ID: req.ID}, fmt.Errorf("version %d, not %d", req.V, restoreproto.Version)
	case !restoreproto.ValidAccount(req.Account):
		return restoreproto.Request{ID: req.ID}, errors.New("account is not the ID of an account")
	}
	return req, nil
}

// checkStaged requires core-restore/<id>/staged to be a directory below
// data_dir, without a symbolic link on the way.
func (s *system) checkStaged(id string) error {
	if err := dirBelow(s.dataDir, restoreproto.RequestDir, id, restoreproto.StagedDir); err != nil {
		return fmt.Errorf("no staged backup %s: %v", id, err)
	}
	return nil
}

func (s *system) newRestoreJob(ctx context.Context, gid int, st restoreproto.State) *restoreJob {
	if st.StartedAt == "" {
		st.StartedAt = s.now().UTC().Format(time.RFC3339)
	}
	return &restoreJob{s: s, ctx: ctx, gid: gid, st: st, log: &runLog{now: s.now}}
}

func (j *restoreJob) run(step string, c command, output bool) outcome {
	return j.s.runLogged(j.ctx, j.log, step, c, output)
}

// vosCore runs vos-core backup restore-staged as vereinos with args.
func (j *restoreJob) vosCore(step string, args ...string) outcome {
	full := append([]string{"-u", "vereinos", "--", progVosCore, "backup", "restore-staged", "--id", j.st.ID}, args...)
	return j.run(step, command{prog: progRunuser, args: full, env: baseEnv}, true)
}

// restore runs the steps of a checked request: the backup before, stop,
// restore-staged, start and the health check; from inflight on a failure
// leads back.
func (j *restoreJob) restore() {
	if hasContent(j.s.recipients) {
		if err := j.setPhase(restoreproto.PhasePreBackup); err != nil {
			j.log.linef(restoreproto.StepPreBackup, "writing the state failed: %v", err)
		}
		if !j.run(restoreproto.StepPreBackup, command{prog: progSystemctl, args: []string{"start", restoreproto.BackupUnit}, env: baseEnv}, true).ok() {
			j.log.linef(restoreproto.StepPreBackup, "the backup before the restore failed (journalctl -u %s); nothing was changed", restoreproto.BackupUnit)
			j.finish(restoreproto.OutcomeRefused, restoreproto.CodeBackupFailed, restoreproto.StepPreBackup, -1)
			return
		}
	} else {
		j.log.linef(restoreproto.StepPreBackup, "no recipients in %s: no backup before the restore", j.s.recipients)
	}
	if err := j.setPhase(restoreproto.PhaseStopping); err != nil {
		j.log.linef(restoreproto.StepStop, "writing the state failed: %v", err)
	}
	if !j.run(restoreproto.StepStop, command{prog: progSystemctl, args: []string{"stop", coreUnit}, env: baseEnv}, false).ok() {
		j.startAgain()
		j.finish(restoreproto.OutcomeRefused, restoreproto.CodeCoreFailed, restoreproto.StepStop, -1)
		return
	}
	if err := j.setPhase(restoreproto.PhaseRestoring); err != nil {
		j.log.linef(restoreproto.StepRestore, "writing the state failed: %v", err)
	}
	// Without inflight a restart of the server would not lead back.
	if err := j.s.writeShared(j.s.statePath(updateproto.InflightFile), nil, j.gid); err != nil {
		j.log.linef(restoreproto.StepRestore, "writing inflight failed: %v; nothing was changed", err)
		j.startAgain()
		j.finish(restoreproto.OutcomeRefused, restoreproto.CodeCoreFailed, restoreproto.StepRestore, -1)
		return
	}
	accountArgs := []string{}
	if restoreproto.ValidAccount(j.st.Account) {
		accountArgs = []string{"--account", j.st.Account}
	}
	out := j.vosCore(restoreproto.StepRestore, accountArgs...)
	replays, err := strconv.Atoi(strings.TrimSpace(string(out.stdout)))
	if !out.ok() || err != nil || replays < 0 {
		j.rollback(restoreproto.CodeRestoreFailed, restoreproto.StepRestore)
		return
	}
	if err := j.setPhase(restoreproto.PhaseStarting); err != nil {
		j.log.linef(restoreproto.StepStart, "writing the state failed: %v", err)
	}
	if code, step := j.startAndCheck(); code != "" {
		j.rollback(code, step)
		return
	}
	_ = os.Remove(j.s.statePath(updateproto.InflightFile))
	j.log.linef(restoreproto.StepDone, "vos-core runs with the restored data; %d erasure(s) queued again", replays)
	j.finish(restoreproto.OutcomeRestored, "", restoreproto.StepDone, replays)
}

// startAgain starts the core after a refusal that stopped it.
func (j *restoreJob) startAgain() {
	j.run(restoreproto.StepStart, command{prog: progSystemctl, args: []string{"reset-failed", coreUnit}, env: baseEnv}, false)
	j.run(restoreproto.StepStart, command{prog: progSystemctl, args: []string{"start", coreUnit}, env: baseEnv}, false)
}

// startAndCheck starts the core and waits until it is healthy: started.json
// must be written after the start.
func (j *restoreJob) startAndCheck() (string, string) {
	since := j.s.now().UTC().Truncate(time.Second)
	return j.s.startHealthy(j.ctx, j.log, "vos-core", func() {
		if err := j.setPhase(restoreproto.PhaseHealth); err != nil {
			j.log.linef(restoreproto.StepHealth, "writing the state failed: %v", err)
		}
	}, func() bool { return j.s.startedSince(since) })
}

// startedSince reports whether started.json was written at or after t.
func (s *system) startedSince(t time.Time) bool {
	data, err := readBelow(updateproto.MaxStarted, s.dataDir, updateproto.RequestDir, updateproto.StartedFile)
	if err != nil {
		return false
	}
	var st updateproto.Started
	if json.Unmarshal(data, &st) != nil {
		return false
	}
	at, err := time.Parse(time.RFC3339, st.StartedAt)
	return err == nil && !at.Before(t)
}

// rollback puts the data from before the restore back after a failure in
// step (code) and starts the core. If a step fails, vos-core stays
// stopped.
func (j *restoreJob) rollback(code, step string) {
	j.log.linef(restoreproto.StepRollback, "going back to the data from before the restore (%s in step %s)", code, step)
	if err := j.setPhase(restoreproto.PhaseRollingBack); err != nil {
		j.log.linef(restoreproto.StepRollback, "writing the state failed: %v", err)
	}
	failed := func(what string) {
		j.run(restoreproto.StepRollback, command{prog: progSystemctl, args: []string{"stop", coreUnit}, env: baseEnv}, false)
		j.log.write(j.byHand())
		_ = os.Remove(j.s.statePath(updateproto.InflightFile))
		j.finish(restoreproto.OutcomeRollbackFailed, restoreproto.CodeRollbackPrefix+what, step, -1)
	}
	if !j.run(restoreproto.StepRollback, command{prog: progSystemctl, args: []string{"stop", coreUnit}, env: baseEnv}, false).ok() {
		failed("stop")
		return
	}
	if !j.vosCore(restoreproto.StepRollback, "--rollback").ok() {
		// data_dir may be half exchanged: without inflight only this
		// marker keeps vos-core from starting on it after a reboot.
		if err := j.s.writeShared(j.s.statePath(restoreproto.BlockedFile), nil, j.gid); err != nil {
			j.log.linef(restoreproto.StepRollback, "writing %s failed: %v; vos-core may start on the half exchanged data after a reboot", restoreproto.BlockedFile, err)
		}
		failed("restore")
		return
	}
	// vos-core refuses to start in phase rolling_back.
	if err := j.setPhase(restoreproto.PhaseStarting); err != nil {
		j.log.linef(restoreproto.StepRollback, "writing the state failed: %v", err)
	}
	if code, _ := j.startAndCheck(); code != "" {
		failed("start")
		return
	}
	_ = os.Remove(j.s.statePath(updateproto.InflightFile))
	j.log.linef(restoreproto.StepDone, "vos-core runs again with the data from before the restore")
	j.finish(restoreproto.OutcomeRolledBack, code, step, -1)
}

// byHand are the commands for the person who has to finish a failed
// rollback.
func (j *restoreJob) byHand() string {
	return "\nThe automatic rollback failed; vos-core stays stopped." + rollbackByHand(j.s.dataDir, j.st.ID)
}

// rollbackByHand are the commands that put the data from before a restore
// back.
func rollbackByHand(dataDir, id string) string {
	return fmt.Sprintf(`
The data from before the restore is in %s/%s<time>/ (see %s/%s/<id>/%s).
By hand, as root:
  runuser -u vereinos -- vos-core backup restore-staged --rollback --id %s
  rm -f %s/%s
  systemctl start vos-core
What the core logged: journalctl -u vos-core
See docs/backup.md.
`, dataDir, restoreproto.BeforeRestorePrefix, dataDir, restoreproto.RequestDir, restoreproto.BeforeFile, id, restoreproto.StateDir, restoreproto.BlockedFile)
}

// restorePhaseStep is the step a phase of state.json belongs to.
func restorePhaseStep(phase string) string {
	switch phase {
	case restoreproto.PhaseStarting:
		return restoreproto.StepStart
	case restoreproto.PhaseHealth:
		return restoreproto.StepHealth
	case restoreproto.PhaseRollingBack:
		return restoreproto.StepRollback
	}
	return restoreproto.StepRestore
}

// setPhase writes state.json with phase.
func (j *restoreJob) setPhase(phase string) error {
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

// readRestoreState reads state.json of a restore.
func (s *system) readRestoreState() (restoreproto.State, error) {
	var st restoreproto.State
	data, err := readBelow(restoreproto.MaxRequest, s.stateDir, updateproto.StateFile)
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, err
	}
	if !restoreproto.ValidID(st.ID) {
		return st, errors.New("state.json is incomplete")
	}
	return st, nil
}

// finish writes result.json and the log, then removes state.json.
func (j *restoreJob) finish(outcome, code, step string, replays int) {
	r := restoreproto.Result{ID: j.st.ID, Outcome: outcome, Code: code, Step: step,
		StartedAt: j.st.StartedAt, FinishedAt: j.s.now().UTC().Format(time.RFC3339), Replays: replays}
	j.log.linef(restoreproto.StepDone, "result: %s %s", outcome, code)
	data, err := json.Marshal(r)
	if err == nil {
		err = j.s.writeShared(j.s.statePath(updateproto.ResultFile), data, j.gid)
	}
	if err != nil {
		j.s.errorf("writing the result failed: %v", err)
	}
	if restoreproto.ValidID(r.ID) {
		if err := j.s.saveLog(r.ID, j.log.b.String(), j.gid); err != nil {
			j.s.errorf("writing the log failed: %v", err)
		}
	}
	// After result.json: the core always sees one of the two.
	_ = os.Remove(j.s.statePath(updateproto.StateFile))
	fmt.Fprintf(j.s.stderr, "vos-upgrade restore: %s: %s %s (step %s)\n", r.ID, outcome, code, step)
}

// hasContent reports whether path is a regular file with content.
func hasContent(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() > 0
}
