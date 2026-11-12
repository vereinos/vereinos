package main

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const coreUpdateID = "0123456789abcdef"

var coreUpdatePlan = planAnswer("core_update_required", step("backup", "", "", ""),
	step("core_update", "", "2026.11.1", "2026.11.2"), step("module_update", "imkerei", "2026.10.0", "2026.11.0"), step("verify", "", "", ""))

// coreState is an answer of GET coreUpdatePath; update nil means none yet.
func coreState(phase, step string, update map[string]any) map[string]any {
	st := map[string]any{"phase": phase, "step": step, "available": true, "no_backup_recipients": false, "update": nil, "log": ""}
	if update != nil {
		st["update"] = update
	}
	return st
}

func coreUpdateRow(outcome, code, step string, replays int) map[string]any {
	return map[string]any{"id": coreUpdateID, "from": "2026.11.1", "to": "2026.11.2", "outcome": outcome, "code": code, "step": step,
		"replays": replays, "requested_at": "2026-11-12T10:00:00Z", "finished_at": "", "acknowledged_at": ""}
}

func finished(outcome, code, step string, replays int, log string) map[string]any {
	st := coreState("finished", "", coreUpdateRow(outcome, code, step, replays))
	st["log"] = log
	return st
}

// handlers answers with the handlers in turn; the last one stays.
func handlers(hs ...http.HandlerFunc) http.HandlerFunc {
	var mu sync.Mutex
	n := 0
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		h := hs[min(n, len(hs)-1)]
		n++
		mu.Unlock()
		h(w, r)
	}
}

var coreReleased = reply(http.StatusAccepted, map[string]string{"id": coreUpdateID})

func TestStandApplyCoreUpdate(t *testing.T) {
	restarting := reply(http.StatusBadGateway, nil)
	cases := []struct {
		name    string
		args    []string
		routes  map[string]http.HandlerFunc
		code    int
		stdout  []string
		without []string
		stderr  string
	}{
		{"updated over the restart", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath: handlers(reply(http.StatusOK, coreState("", "", nil)),
				reply(http.StatusOK, coreState("downloading", "", coreUpdateRow("", "", "", -1))),
				reply(http.StatusOK, coreState("running", "installing", coreUpdateRow("", "", "", -1))),
				restarting, restarting,
				reply(http.StatusOK, finished("updated", "", "done", -1, "log line\n"))),
			"POST " + coreUpdatePath: coreReleased,
		}, 0, []string{"updated: the core runs 2026.11.2 now.\nRun vos stand apply again"}, []string{"log line"},
			"The core restarts …"},
		{"rolled back, with the log", []string{"--log"}, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath: handlers(reply(http.StatusOK, coreState("", "", nil)),
				reply(http.StatusOK, finished("rolled_back", "health_timeout", "health", 2, "2026-11-12T10:01:00Z health: no start\x1b[2J\n"))),
			"POST " + coreUpdatePath: coreReleased,
		}, 1, []string{"rolled back (health_timeout in step health): the new core did not report its start within 2 minutes.\nThe core runs 2026.11.1 again",
			"2 erasure(s) of members and accounts", "documents deleted since then must be deleted again by hand", "Log of vos-upgrade:\n2026-11-12T10:01:00Z health: no start?[2J\n"},
			[]string{"\x1b"}, ""},
		{"rollback failed", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath:  handlers(reply(http.StatusOK, coreState("", "", nil)), reply(http.StatusOK, finished("rollback_failed", "rollback_restore", "health", -1, ""))),
			"POST " + coreUpdatePath: coreReleased,
		}, 1, []string{"the rollback failed too: the step restore of the rollback failed", "vos-core is stopped", "vos-upgrade status"}, nil, ""},
		{"refused by vos-upgrade", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath:  handlers(reply(http.StatusOK, coreState("", "", nil)), reply(http.StatusOK, finished("refused", "backup_failed", "install", -1, ""))),
			"POST " + coreUpdatePath: coreReleased,
		}, 2, []string{"refused (backup_failed): the backup before the update failed", "nothing was changed, the core runs 2026.11.1"}, nil, ""},
		{"signature invalid", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath:  reply(http.StatusOK, coreState("", "", nil)),
			"POST " + coreUpdatePath: reply(http.StatusUnprocessableEntity, map[string]string{"error": "signature_invalid"}),
		}, 2, []string{"refused: the release 2026.11.2 is not signed by a key of this installation"}, nil, ""},
		{"release unavailable", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath:  reply(http.StatusOK, coreState("", "", nil)),
			"POST " + coreUpdatePath: reply(http.StatusUnprocessableEntity, map[string]string{"error": "release_unavailable"}),
		}, 2, []string{"could not be downloaded from release_url"}, nil, ""},
		{"running already", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath:  reply(http.StatusOK, coreState("", "", nil)),
			"POST " + coreUpdatePath: reply(http.StatusConflict, map[string]string{"error": "core_update_running"}),
		}, 1, nil, nil, "an update of the core is running already"},
		{"no vos-upgrade", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath: reply(http.StatusOK, map[string]any{"phase": "", "step": "", "available": false, "update": nil, "log": ""}),
		}, 3, []string{"cannot update its core by itself"}, []string{"[y/N]"}, ""},
		{"core gone for too long", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath:  handlers(reply(http.StatusOK, coreState("", "", nil)), restarting),
			"POST " + coreUpdatePath: coreReleased,
		}, 1, nil, nil, "has not answered for"},
		{"invalid answer", nil, map[string]http.HandlerFunc{
			"GET " + coreUpdatePath: handlers(reply(http.StatusOK, coreState("", "", nil)),
				reply(http.StatusOK, finished("rolled_back", "x\x1b[2J", "health", 0, ""))),
			"POST " + coreUpdatePath: coreReleased,
		}, 1, nil, []string{"\x1b"}, "unexpected answer from the core"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			fastPoll(t)
			old := coreUpdateUnreachable
			coreUpdateUnreachable = 200 * time.Millisecond
			t.Cleanup(func() { coreUpdateUnreachable = old })
			tc.routes["POST "+transportPlanPath] = reply(http.StatusOK, coreUpdatePlan)
			f := newFakeCore(t, tc.routes)
			r := runCLI(t, signIn(t, f), "y\n", append(append([]string{"stand", "apply"}, tc.args...), targetFile)...)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d, want %d\nstdout %q\nstderr %q", r.code, tc.code, r.stdout, r.stderr)
			}
			for _, s := range tc.stdout {
				if !strings.Contains(r.stdout, s) {
					t.Errorf("stdout %q lacks %q", r.stdout, s)
				}
			}
			for _, s := range tc.without {
				if strings.Contains(r.stdout+r.stderr, s) {
					t.Errorf("output has %q", s)
				}
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, b := range f.bodies["POST "+coreUpdatePath] {
				if len(b) != 2 || b["plan_id"] != testPlanID || b["stand"] == nil {
					t.Fatalf("core update body %v", b)
				}
			}
			if len(f.bodies["POST "+transportApplyPath]) != 0 {
				t.Fatal("the modules were applied in the same run")
			}
		})
	}
}

func TestStandCoreUpdateStatus(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		state  map[string]any
		stdout []string
	}{
		{"none", nil, coreState("", "", nil), []string{"No update of the core yet."}},
		{"running", nil, coreState("running", "health", coreUpdateRow("", "", "", -1)), []string{"2026.11.1 -> 2026.11.2: The new core starts; vos-upgrade watches it"}},
		{"finished with log", []string{"--log"}, finished("rolled_back", "core_failed", "health", 0, "line one\nline two\n"),
			[]string{"finished", "rolled back (core_failed in step health)", "Erasures: none", "Log of vos-upgrade:\nline one\nline two\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			f := newFakeCore(t, map[string]http.HandlerFunc{"GET " + coreUpdatePath: reply(http.StatusOK, tc.state)})
			r := runCLI(t, signIn(t, f), "", append([]string{"stand", "core-update", "status"}, tc.args...)...)
			if r.code != 0 {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			for _, s := range tc.stdout {
				if !strings.Contains(r.stdout, s) {
					t.Errorf("stdout %q lacks %q", r.stdout, s)
				}
			}
		})
	}
	if r := runCLI(t, nil, "", "stand", "core-update", "start"); r.code != 2 {
		t.Fatalf("exit %d", r.code)
	}
}
