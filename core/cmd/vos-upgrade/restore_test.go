package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/restoreproto"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

const testAccount = "11111111-1111-4111-8111-111111111111"

// restoreHost adds to fakeHost the backup unit and vos-core backup
// restore-staged.
type restoreHost struct {
	*fakeHost
	backupFails, stagedFails, stagedRollbackFails bool
	// healthyAfterRollback: the data from before starts fine.
	healthyAfterRollback bool
	// startPhases are the phases in state.json at each start of vos-core;
	// requestAtState whether request.json still existed when state.json
	// was first written.
	startPhases    []string
	requestAtState []bool
}

func newRestoreHost(t *testing.T) *restoreHost {
	t.Helper()
	h := &restoreHost{fakeHost: newFakeHost(t), healthyAfterRollback: true}
	h.s.stateDir = filepath.Join(filepath.Dir(h.s.stateDir), "vos-core-restore")
	h.s.recipients = filepath.Join(t.TempDir(), "backup-recipients.txt")
	writeFile(t, h.s.recipients, []byte("age1example\n"))
	writeFile(t, filepath.Join(h.s.dataDir, restoreproto.RequestDir, testID, restoreproto.StagedDir, "core.db"), []byte("staged"))
	h.s.exec = h.exec
	chown := h.s.chown
	h.s.chown = func(path string, uid, gid int) error {
		if strings.HasPrefix(filepath.Base(path), "."+updateproto.StateFile+".") {
			h.requestAtState = append(h.requestAtState, exists(filepath.Join(h.s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)))
		}
		return chown(path, uid, gid)
	}
	return h
}

func (h *restoreHost) exec(ctx context.Context, c command) outcome {
	args := strings.Join(c.args, " ")
	switch {
	case c.prog == progSystemctl && args == "start "+restoreproto.BackupUnit:
		h.calls = append(h.calls, c)
		if h.backupFails {
			return outcome{code: 1, stderr: []byte("Job for vos-core-backup.service failed.\n")}
		}
		return outcome{}
	case c.prog == progSystemctl && args == "start vos-core":
		var st restoreproto.State
		data, _ := os.ReadFile(filepath.Join(h.s.stateDir, updateproto.StateFile))
		_ = json.Unmarshal(data, &st)
		h.startPhases = append(h.startPhases, st.Phase)
	case c.prog == progRunuser && slices.Contains(c.args, "restore-staged"):
		h.calls = append(h.calls, c)
		if h.running {
			h.t.Error("restore-staged while vos-core runs")
		}
		if !slices.Equal(c.args[:7], []string{"-u", "vereinos", "--", progVosCore, "backup", "restore-staged", "--id"}) || c.args[7] != testID {
			h.t.Errorf("runuser %s", args)
		}
		if slices.Contains(c.args, "--rollback") {
			if h.stagedRollbackFails {
				return outcome{code: 1, stderr: []byte("move core.db back: disk full\n")}
			}
			if h.healthyAfterRollback {
				h.oldCore = coreHealthy
			}
			return outcome{stderr: []byte("the data from before the restore is back\n")}
		}
		if h.stagedFails {
			return outcome{code: 1, stderr: []byte("opening it failed\n")}
		}
		return outcome{stdout: []byte("2\n"), stderr: []byte("restored\n")}
	}
	return h.fakeHost.exec(ctx, c)
}

func (h *restoreHost) request(v any) {
	h.t.Helper()
	b, ok := v.([]byte)
	if !ok {
		b, _ = json.Marshal(v)
	}
	writeFile(h.t, filepath.Join(h.s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile), b)
}

func goodRestoreRequest() restoreproto.Request {
	return restoreproto.Request{V: 1, ID: testID, Account: testAccount}
}

func (h *restoreHost) restore() restoreproto.Result {
	h.t.Helper()
	if code := h.s.restore(context.Background()); code != 0 {
		h.t.Fatalf("restore: exit %d\n%s", code, h.s.stderr)
	}
	data, err := os.ReadFile(filepath.Join(h.s.stateDir, updateproto.ResultFile))
	if err != nil {
		h.t.Fatalf("result.json: %v", err)
	}
	var r restoreproto.Result
	if err := json.Unmarshal(data, &r); err != nil {
		h.t.Fatal(err)
	}
	for _, f := range []string{updateproto.StateFile, updateproto.InflightFile} {
		if exists(filepath.Join(h.s.stateDir, f)) {
			h.t.Errorf("%s stayed", f)
		}
	}
	if exists(filepath.Join(h.s.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)) {
		h.t.Error("request.json stayed")
	}
	return r
}

func TestRestoreFlows(t *testing.T) {
	stagedCall := progRunuser + " -u vereinos -- " + progVosCore + " backup restore-staged --id " + testID
	for _, tc := range []struct {
		name    string
		prepare func(h *restoreHost)
		want    restoreproto.Result
		calls   []string
		running bool
		log     []string
	}{
		{"restored", func(*restoreHost) {},
			restoreproto.Result{Outcome: restoreproto.OutcomeRestored, Step: restoreproto.StepDone, Replays: 2},
			[]string{progSystemctl + " start vos-core-backup.service", progSystemctl + " stop vos-core", stagedCall + " --account " + testAccount, progSystemctl + " start vos-core"},
			true, []string{"2 erasure(s) queued again"}},
		{"without recipients", func(h *restoreHost) { _ = os.Remove(h.s.recipients) },
			restoreproto.Result{Outcome: restoreproto.OutcomeRestored, Step: restoreproto.StepDone, Replays: 2},
			[]string{progSystemctl + " stop vos-core", stagedCall + " --account " + testAccount, progSystemctl + " start vos-core"},
			true, []string{"no backup before the restore"}},
		{"backup failed", func(h *restoreHost) { h.backupFails = true },
			restoreproto.Result{Outcome: restoreproto.OutcomeRefused, Code: restoreproto.CodeBackupFailed, Step: restoreproto.StepPreBackup, Replays: -1},
			[]string{progSystemctl + " start vos-core-backup.service"},
			true, []string{"nothing was changed"}},
		{"restore-staged fails", func(h *restoreHost) { h.stagedFails = true },
			restoreproto.Result{Outcome: restoreproto.OutcomeRolledBack, Code: restoreproto.CodeRestoreFailed, Step: restoreproto.StepRestore, Replays: -1},
			[]string{progSystemctl + " start vos-core-backup.service", progSystemctl + " stop vos-core", stagedCall + " --account " + testAccount,
				progSystemctl + " stop vos-core", stagedCall + " --rollback", progSystemctl + " start vos-core"},
			true, []string{"opening it failed", "data from before the restore"}},
		{"health fails", func(h *restoreHost) { h.oldCore = coreFails },
			restoreproto.Result{Outcome: restoreproto.OutcomeRolledBack, Code: updateproto.CodeCoreFailed, Step: restoreproto.StepHealth, Replays: -1},
			[]string{progSystemctl + " start vos-core-backup.service", progSystemctl + " stop vos-core", stagedCall + " --account " + testAccount, progSystemctl + " start vos-core",
				progSystemctl + " stop vos-core", stagedCall + " --rollback", progSystemctl + " start vos-core"},
			true, nil},
		{"no started.json", func(h *restoreHost) { h.oldCore = coreSilent },
			restoreproto.Result{Outcome: restoreproto.OutcomeRolledBack, Code: updateproto.CodeHealthTimeout, Step: restoreproto.StepHealth, Replays: -1},
			nil, true, nil},
		{"rollback fails", func(h *restoreHost) { h.stagedFails, h.stagedRollbackFails = true, true },
			restoreproto.Result{Outcome: restoreproto.OutcomeRollbackFailed, Code: restoreproto.CodeRollbackPrefix + "restore", Step: restoreproto.StepRestore, Replays: -1},
			[]string{progSystemctl + " start vos-core-backup.service", progSystemctl + " stop vos-core", stagedCall + " --account " + testAccount,
				progSystemctl + " stop vos-core", stagedCall + " --rollback", progSystemctl + " stop vos-core"},
			false, []string{"vos-core stays stopped", "restore-staged --rollback --id " + testID, "systemctl start vos-core"}},
		{"data from before does not start", func(h *restoreHost) { h.oldCore, h.healthyAfterRollback = coreFails, false },
			restoreproto.Result{Outcome: restoreproto.OutcomeRollbackFailed, Code: restoreproto.CodeRollbackPrefix + "start", Step: restoreproto.StepHealth, Replays: -1},
			nil, false, []string{"vos-core stays stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRestoreHost(t)
			tc.prepare(h)
			h.request(goodRestoreRequest())
			r := h.restore()
			if r.ID != testID || r.Outcome != tc.want.Outcome || r.Code != tc.want.Code || r.Step != tc.want.Step || r.Replays != tc.want.Replays || r.StartedAt == "" || r.FinishedAt == "" {
				t.Fatalf("result %+v, want %+v", r, tc.want)
			}
			if tc.calls != nil && !slices.Equal(h.changing(), tc.calls) {
				t.Fatalf("calls\n%q\nwant\n%q", h.changing(), tc.calls)
			}
			if h.running != tc.running {
				t.Fatalf("vos-core running %v", h.running)
			}
			log := h.logText()
			for _, want := range tc.log {
				if !strings.Contains(log, want) {
					t.Errorf("log lacks %q:\n%s", want, log)
				}
			}
			// Only a rollback that failed while moving the data back blocks
			// the next start of vos-core.
			blocked := exists(filepath.Join(h.s.stateDir, restoreproto.BlockedFile))
			if want := tc.want.Code == restoreproto.CodeRollbackPrefix+"restore"; blocked != want {
				t.Errorf("blocked %v, want %v", blocked, want)
			}
			if blocked && !strings.Contains(log, "rm -f "+restoreproto.StateDir+"/"+restoreproto.BlockedFile) {
				t.Errorf("log does not name the marker:\n%s", log)
			}
			// vos-core refuses to start in these phases.
			for _, p := range h.startPhases {
				if p == restoreproto.PhaseRestoring || p == restoreproto.PhaseRollingBack {
					t.Errorf("vos-core started in phase %s", p)
				}
			}
			if len(h.requestAtState) == 0 || !h.requestAtState[0] {
				t.Errorf("request.json went before state.json: %v", h.requestAtState)
			}
			if strings.Contains(log, memberName) {
				t.Errorf("the log holds data of the core:\n%s", log)
			}
			if runtime.GOOS != "windows" {
				if fi, err := os.Stat(filepath.Join(h.s.stateDir, updateproto.ResultFile)); err != nil || fi.Mode().Perm() != 0o640 {
					t.Errorf("result.json: %v", err)
				}
			}
		})
	}
}

// A restart of the server in the middle: inflight leads back.
func TestRestoreInterrupted(t *testing.T) {
	for _, phase := range []string{restoreproto.PhaseRestoring, restoreproto.PhaseHealth} {
		t.Run(phase, func(t *testing.T) {
			h := newRestoreHost(t)
			h.running = false
			st, _ := json.Marshal(restoreproto.State{ID: testID, Account: testAccount, Phase: phase, StartedAt: "2026-12-01T09:59:00Z"})
			writeFile(t, filepath.Join(h.s.stateDir, updateproto.StateFile), st)
			writeFile(t, filepath.Join(h.s.stateDir, updateproto.InflightFile), nil)
			r := h.restore()
			if r.Outcome != restoreproto.OutcomeRolledBack || r.Code != restoreproto.CodeInterrupted || r.Step != restorePhaseStep(phase) || r.StartedAt != "2026-12-01T09:59:00Z" {
				t.Fatalf("result %+v", r)
			}
			want := []string{progSystemctl + " stop vos-core", progRunuser + " -u vereinos -- " + progVosCore + " backup restore-staged --id " + testID + " --rollback", progSystemctl + " start vos-core"}
			if !slices.Equal(h.changing(), want) || !h.running {
				t.Fatalf("calls %q running %v", h.changing(), h.running)
			}
		})
	}
}

func TestRestoreBadRequest(t *testing.T) {
	good := goodRestoreRequest()
	for _, tc := range []struct {
		name    string
		req     any
		prepare func(h *restoreHost)
		id      string
	}{
		{"not JSON", []byte("{"), nil, ""},
		{"unknown field", []byte(`{"v":1,"id":"` + testID + `","account":"` + testAccount + `","x":1}`), nil, testID},
		{"other version", restoreproto.Request{V: 2, ID: testID, Account: testAccount}, nil, testID},
		{"bad id", restoreproto.Request{V: 1, ID: "../../etc", Account: testAccount}, nil, ""},
		{"bad account", restoreproto.Request{V: 1, ID: testID, Account: "root"}, nil, testID},
		{"too large", []byte(`{"v":1,"id":"` + testID + `","account":"` + testAccount + `"}` + strings.Repeat(" ", restoreproto.MaxRequest)), nil, ""},
		{"nothing staged", good, func(h *restoreHost) {
			_ = os.RemoveAll(filepath.Join(h.s.dataDir, restoreproto.RequestDir, testID))
		}, testID},
		{"staged is a link", good, func(h *restoreHost) {
			dir := filepath.Join(h.s.dataDir, restoreproto.RequestDir, testID)
			_ = os.RemoveAll(dir)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			symlink(t, t.TempDir(), filepath.Join(dir, restoreproto.StagedDir))
		}, testID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRestoreHost(t)
			if tc.prepare != nil {
				tc.prepare(h)
			}
			h.request(tc.req)
			r := h.restore()
			if r.Outcome != restoreproto.OutcomeRefused || r.Code != restoreproto.CodeBadRequest || r.Step != restoreproto.StepRequest || r.ID != tc.id {
				t.Fatalf("result %+v", r)
			}
			if c := h.changing(); len(c) != 0 || !h.running {
				t.Fatalf("calls %q", c)
			}
		})
	}
}

func TestRestoreNothingToDo(t *testing.T) {
	h := newRestoreHost(t)
	if code := h.s.restore(context.Background()); code != 0 || len(h.calls) != 0 {
		t.Fatalf("exit %d calls %v", code, h.calls)
	}
	if exists(filepath.Join(h.s.stateDir, updateproto.ResultFile)) {
		t.Fatal("result without request")
	}
}

// vos-upgrade restore uses its own state directory and the recipients of
// the package.
func TestForRestore(t *testing.T) {
	s := newFakeHost(t).s
	r := s.forRestore()
	if r.stateDir != restoreproto.StateDir || r.recipients != restoreproto.Recipients || r.dataDir != s.dataDir || r.lockPath != s.lockPath {
		t.Fatalf("%+v", r)
	}
}

// A core update holds the lock: vos-upgrade restore waits, then refuses
// the request and removes it, so the path unit does not start it again
// and again.
func TestRestoreLocked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tries int // the lock is taken for that many tries
		want  string
	}{
		{"free after a while", 3, restoreproto.OutcomeRestored},
		{"taken throughout", 1 << 30, restoreproto.OutcomeRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRestoreHost(t)
			n := 0
			h.s.lock = func(string) (func(), error) {
				if n++; n <= tc.tries {
					return nil, errLocked
				}
				return func() {}, nil
			}
			h.request(goodRestoreRequest())
			start := h.now
			r := h.restore()
			if r.Outcome != tc.want {
				t.Fatalf("result %+v", r)
			}
			if tc.want == restoreproto.OutcomeRefused {
				if r.Code != restoreproto.CodeBusy || r.ID != testID || len(h.changing()) != 0 || h.now.Sub(start) < restoreLockWait {
					t.Fatalf("result %+v calls %q waited %s", r, h.changing(), h.now.Sub(start))
				}
			}
		})
	}
	// An interrupted restore is never refused: it waits for the next run.
	h := newRestoreHost(t)
	h.s.lock = func(string) (func(), error) { return nil, errLocked }
	writeFile(t, filepath.Join(h.s.stateDir, updateproto.InflightFile), nil)
	if code := h.s.restore(context.Background()); code != 1 || !exists(filepath.Join(h.s.stateDir, updateproto.InflightFile)) {
		t.Fatalf("exit %d", code)
	}
}

// inflight with an unreadable state.json: the ID comes from the one
// before.json; without exactly one, the commands go to stderr.
func TestRestoreInterruptedWithoutState(t *testing.T) {
	h := newRestoreHost(t)
	h.running = false
	writeFile(t, filepath.Join(h.s.stateDir, updateproto.StateFile), []byte("{"))
	writeFile(t, filepath.Join(h.s.stateDir, updateproto.InflightFile), nil)
	writeFile(t, filepath.Join(h.s.dataDir, restoreproto.RequestDir, testID, restoreproto.BeforeFile), []byte(`{}`))
	r := h.restore()
	if r.ID != testID || r.Outcome != restoreproto.OutcomeRolledBack || r.Code != restoreproto.CodeInterrupted || !h.running {
		t.Fatalf("result %+v running %v", r, h.running)
	}

	h = newRestoreHost(t)
	writeFile(t, filepath.Join(h.s.stateDir, updateproto.StateFile), []byte("{"))
	writeFile(t, filepath.Join(h.s.stateDir, updateproto.InflightFile), nil)
	if code := h.s.restore(context.Background()); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if msg := h.s.stderr.(*bytes.Buffer).String(); !strings.Contains(msg, "restore-staged --rollback --id <id>") || !strings.Contains(msg, "systemctl start vos-core") {
		t.Fatalf("stderr %s", msg)
	}
}
