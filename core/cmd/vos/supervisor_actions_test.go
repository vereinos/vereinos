package main

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const confirmID = "0123456789abcdef0123456789abcdef"

// sequence answers each request with the next answer; the last one stays.
func sequence(answers ...any) http.HandlerFunc {
	var mu sync.Mutex
	n := 0
	return func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		a := answers[min(n, len(answers)-1)]
		n++
		mu.Unlock()
		writeJSONResponse(w, http.StatusOK, a)
	}
}

func confirmState(state string, extra ...string) map[string]any {
	m := map[string]any{"id": confirmID, "action": "stop", "module": "imkerei", "all": false, "expires_at": "2026-11-10T14:32:00Z", "state": state}
	for i := 0; i+1 < len(extra); i += 2 {
		m[extra[i]] = extra[i+1]
	}
	return m
}

func jobsWith(state, code string) map[string]any {
	return map[string]any{"jobs": []any{map[string]any{"id": "job1", "action": "stop", "module": "imkerei", "all": false, "purge": false, "state": state, "code": code,
		"started_at": "2026-11-10T14:31:00Z", "finished_at": nil}}}
}

var requested = reply(http.StatusAccepted, map[string]any{"confirmation": map[string]any{"id": confirmID, "action": "stop", "module": "imkerei", "all": false, "expires_at": "2026-11-10T14:32:00Z"}})

func fastPoll(t *testing.T) {
	old := confirmPoll
	confirmPoll = 5 * time.Millisecond
	t.Cleanup(func() { confirmPoll = old })
}

func TestSupervisorActions(t *testing.T) {
	statePath := "GET " + confirmationPath + confirmID
	cases := []struct {
		name   string
		args   []string
		post   string
		routes map[string]http.HandlerFunc
		code   int
		stdout string
		stderr string
		body   map[string]any
	}{
		{"stop: pending, confirmed, done", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			statePath:                  sequence(confirmState("pending"), confirmState("confirmed"), confirmState("confirmed", "job", "job1")),
			"GET /api/v1/modules/jobs": sequence(jobsWith("running", ""), jobsWith("succeeded", "")),
		}, 0, "Module imkerei is stopped.\n", "Please confirm in the browser next to the terminal (until 14:32 UTC)", nil},
		{"start", []string{"start", "imkerei"}, "POST /api/v1/modules/imkerei/start", map[string]http.HandlerFunc{
			statePath:                  sequence(confirmState("confirmed", "job", "job1")),
			"GET /api/v1/modules/jobs": sequence(jobsWith("succeeded", "")),
		}, 0, "Module imkerei is running.\n", "", nil},
		{"backup create", []string{"backup", "create", "imkerei"}, "POST /api/v1/modules/backups", map[string]http.HandlerFunc{
			statePath:                  sequence(confirmState("confirmed", "job", "job1")),
			"GET /api/v1/modules/jobs": sequence(jobsWith("succeeded", "")),
		}, 0, "Module imkerei is backed up.\n", "", map[string]any{"module": "imkerei"}},
		{"backup create --all", []string{"backup", "create", "--all"}, "POST /api/v1/modules/backups", map[string]http.HandlerFunc{
			statePath:                  sequence(confirmState("confirmed", "job", "job1")),
			"GET /api/v1/modules/jobs": sequence(jobsWith("succeeded", "")),
		}, 0, "Every module with a database of its own is backed up.\n", "", map[string]any{"all": true}},
		{"rejected", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			statePath: sequence(confirmState("pending"), confirmState("rejected")),
		}, 1, "", "rejected in the browser; nothing was done", nil},
		{"expired", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			statePath: sequence(confirmState("expired")),
		}, 1, "", "nobody confirmed in time", nil},
		{"supervisor busy", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			statePath: sequence(confirmState("failed", "code", "busy")),
		}, 1, "", "the supervisor is running another job", nil},
		{"job not installed", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			statePath:                  sequence(confirmState("confirmed", "job", "job1")),
			"GET /api/v1/modules/jobs": sequence(jobsWith("failed", "not_installed")),
		}, 1, "", "failed: module imkerei is not installed", nil},
		{"job amid an update", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			statePath:                  sequence(confirmState("confirmed", "job", "job1")),
			"GET /api/v1/modules/jobs": sequence(jobsWith("failed", "updating")),
		}, 1, "", "an update of the module is unfinished", nil},
		{"one open already", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			"POST /api/v1/modules/imkerei/stop": reply(http.StatusConflict, map[string]string{"error": "confirmation_pending"}),
		}, 1, "", "a request waits for its confirmation in the browser already", nil},
		{"too fast", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			"POST /api/v1/modules/imkerei/stop": reply(http.StatusTooManyRequests, map[string]string{"error": "too_many_requests"}),
		}, 1, "", "requests come too fast", nil},
		{"not installed", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			"POST /api/v1/modules/imkerei/stop": reply(http.StatusNotFound, map[string]string{"error": "not_installed"}),
		}, 1, "", "module imkerei is not installed", nil},
		{"outside the web terminal", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			"POST /api/v1/modules/imkerei/stop": reply(http.StatusForbidden, map[string]string{"error": "reauth_required"}),
		}, 1, "", "work only in the web terminal", nil},
		{"without the right", []string{"stop", "imkerei"}, "POST /api/v1/modules/imkerei/stop", map[string]http.HandlerFunc{
			"POST /api/v1/modules/imkerei/stop": reply(http.StatusForbidden, map[string]any{"error": "forbidden", "rights": []string{"core.modules.manage"}}),
		}, 1, "", "not allowed: this needs the right core.modules.manage; ask an administrator", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			fastPoll(t)
			routes := map[string]http.HandlerFunc{tc.post: requested}
			for k, v := range tc.routes {
				routes[k] = v
			}
			f := newFakeCore(t, routes)
			r := runAs(t, signIn(t, f), "vos-supervisor", tc.args...)
			if r.code != tc.code || r.stdout != tc.stdout || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d, want %d\nstdout %q\nstderr %q", r.code, tc.code, r.stdout, r.stderr)
			}
			calls := f.callList()
			if len(calls) == 0 || calls[0] != tc.post {
				t.Fatalf("requests %v", calls)
			}
			f.mu.Lock()
			bodies := f.bodies[tc.post]
			f.mu.Unlock()
			if tc.body == nil && len(bodies) != 0 || tc.body != nil && (len(bodies) != 1 || len(bodies[0]) != len(tc.body) || bodies[0]["module"] != tc.body["module"] || bodies[0]["all"] != tc.body["all"]) {
				t.Fatalf("body %v, want %v", bodies, tc.body)
			}
			for _, c := range calls {
				if strings.HasPrefix(c, "DELETE") {
					t.Fatalf("a DELETE without Ctrl-C: %v", calls)
				}
			}
		})
	}
}

// Ctrl-C before the confirmation withdraws the request (DELETE, exit
// 130); after it the command only stops waiting.
func TestSupervisorActionInterrupted(t *testing.T) {
	for _, tc := range []struct {
		name      string
		confirmed bool
		want      string
	}{
		{"before the confirmation", false, "cancelled; nothing was done"},
		{"after the confirmation", true, "the job continues"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			fastPoll(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			state := confirmState("pending")
			if tc.confirmed {
				state = confirmState("confirmed", "job", "job1")
			}
			var once sync.Once
			f := newFakeCore(t, map[string]http.HandlerFunc{
				"POST /api/v1/modules/imkerei/stop": requested,
				"GET " + confirmationPath + confirmID: func(w http.ResponseWriter, _ *http.Request) {
					if !tc.confirmed {
						once.Do(cancel)
					}
					writeJSONResponse(w, http.StatusOK, state)
				},
				"DELETE " + confirmationPath + confirmID: reply(http.StatusOK, confirmState("cancelled")),
				"GET /api/v1/modules/jobs": func(w http.ResponseWriter, _ *http.Request) {
					once.Do(cancel)
					writeJSONResponse(w, http.StatusOK, jobsWith("running", ""))
				},
			})
			env := signIn(t, f)
			var out, errOut bytes.Buffer
			code := runArgv(ctx, []string{"vos-supervisor", "stop", "imkerei"}, strings.NewReader(""), &out, &errOut, func(k string) string { return env[k] })
			if code != 130 || !strings.Contains(errOut.String(), tc.want) {
				t.Fatalf("exit %d: %s", code, errOut.String())
			}
			deleted := false
			for _, c := range f.callList() {
				deleted = deleted || c == "DELETE "+confirmationPath+confirmID
			}
			if deleted == tc.confirmed {
				t.Fatalf("DELETE sent: %v, requests %v", deleted, f.callList())
			}
		})
	}
}
