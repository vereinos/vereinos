package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/version"
)

// runAs runs the CLI as argv0 with args.
func runAs(t *testing.T, env map[string]string, argv0 string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runArgv(context.Background(), append([]string{argv0}, args...), strings.NewReader(""), &out, &errOut, func(k string) string { return env[k] })
	return result{code, out.String(), errOut.String()}
}

var modulesAnswerJSON = map[string]any{
	"supervisor": "ok",
	"modules": []any{
		map[string]any{"id": "chat", "name": map[string]string{"de": "Plaudern"}, "version": "2026.11.0", "managed": true,
			"installed_at": "2026-11-01T08:00:00Z", "state": "stopped", "sign_in": false, "disturbed": false,
			"resources": map[string]any{"memory_limit_mb": 128, "cpu_limit": 0.5, "memory_used_bytes": nil, "cpu_percent": nil}},
		map[string]any{"id": "imkerei", "name": map[string]string{"de": "Imkerei", "en": "Beekeeping"}, "version": "2026.10.0", "managed": true,
			"installed_at": "2026-10-23T10:00:00Z", "state": "running", "sign_in": true, "url": "https://imkerei-x.verein.example",
			"disturbed": true, "resources": map[string]any{"memory_limit_mb": 384, "cpu_limit": 1, "memory_used_bytes": 64 << 20, "cpu_percent": 1.5}},
	},
}

var backupsAnswerJSON = map[string]any{"backups": []any{
	map[string]any{"module": "imkerei", "file": "vereinos-module-imkerei-20261110T031500Z.tar.age", "size": 1536, "created_at": "2026-11-10T03:15:00Z"},
	map[string]any{"module": "chat", "file": "vereinos-module-chat-20261109T031500Z.tar.age", "size": 3 << 20, "created_at": "2026-11-09T03:15:00Z"},
}}

func TestSupervisorReads(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		route      string
		answer     any
		code       int
		stdout     []string
		stderr     string
		query      string
		jsonOutput bool
	}{
		{"list", []string{"list"}, "GET /api/v1/modules", modulesAnswerJSON, 0,
			[]string{"ID       VERSION    STATE", "chat     2026.11.0  stopped", "imkerei  2026.10.0  running"}, "", "", false},
		{"list --json", []string{"list", "--json"}, "GET /api/v1/modules", modulesAnswerJSON, 0, []string{`"supervisor": "ok"`, `"id": "imkerei"`}, "", "", true},
		{"list without supervisor", []string{"list"}, "GET /api/v1/modules",
			map[string]any{"supervisor": "off", "modules": []any{map[string]any{"id": "alt", "name": map[string]string{}, "version": "", "state": "unknown"}}}, 0,
			[]string{"alt  -        unknown"}, "runs without the supervisor", "", false},
		{"list, supervisor unavailable", []string{"list"}, "GET /api/v1/modules", map[string]any{"supervisor": "unavailable", "modules": []any{}}, 0,
			[]string{"ID  VERSION  STATE"}, "cannot reach the supervisor", "", false},
		{"no modules", []string{"list"}, "GET /api/v1/modules", map[string]any{"supervisor": "ok", "modules": []any{}}, 0,
			[]string{"ID  VERSION  STATE"}, "vos-supervisor: no modules installed.\n", "", false},
		{"no modules --json", []string{"list", "--json"}, "GET /api/v1/modules", map[string]any{"supervisor": "ok", "modules": []any{}}, 0,
			[]string{`"modules": []`}, "", "", true},
		{"status", []string{"status", "imkerei"}, "GET /api/v1/modules", modulesAnswerJSON, 0, []string{
			"ID:         imkerei", "Name:       Beekeeping", "Version:    2026.10.0", "State:      running", "Installed:  2026-10-23 10:00 UTC",
			"URL:        https://imkerei-x.verein.example", "Sign-in:    yes", "Disturbed:  yes", "Memory:     64.0 MiB of 384 MiB",
			"CPU:        1.5 % of one core, limit 1 CPU"}, "", "", false},
		{"status, German name, no usage", []string{"status", "chat"}, "GET /api/v1/modules", modulesAnswerJSON, 0, []string{
			"Name:       Plaudern", "Sign-in:    no", "Memory:     ? of 128 MiB", "CPU:        ? of one core, limit 0.5 CPU"}, "", "", false},
		{"status --json", []string{"status", "--json", "imkerei"}, "GET /api/v1/modules", modulesAnswerJSON, 0, []string{`"id": "imkerei"`, `"cpu_percent": 1.5`}, "", "", true},
		{"status of an unknown module", []string{"status", "kasse"}, "GET /api/v1/modules", modulesAnswerJSON, 1, nil, "vos-supervisor: module kasse is not installed\n", "", false},
		{"backup list", []string{"backup", "list"}, "GET /api/v1/modules/backups", backupsAnswerJSON, 0, []string{
			"MODULE   FILE                                              SIZE     CREATED",
			"imkerei  vereinos-module-imkerei-20261110T031500Z.tar.age  1.5 KiB  2026-11-10 03:15 UTC",
			"chat     vereinos-module-chat-20261109T031500Z.tar.age     3.0 MiB  2026-11-09 03:15 UTC"}, "", "", false},
		{"backup list of one module", []string{"backup", "list", "imkerei"}, "GET /api/v1/modules/backups", backupsAnswerJSON, 0, nil, "", "module=imkerei", false},
		{"backup list --json", []string{"backup", "list", "--json"}, "GET /api/v1/modules/backups", backupsAnswerJSON, 0, []string{`"backups": [`, `"size": 1536`}, "", "", true},
		{"no backups", []string{"backup", "list"}, "GET /api/v1/modules/backups", map[string]any{"backups": []any{}}, 0, []string{"MODULE  FILE  SIZE  CREATED"}, "no module backups found", "", false},
		{"backups without supervisor", []string{"backup", "list"}, "GET /api/v1/modules/backups", map[string]any{"error": "supervisor_off"}, 1, nil, "runs without the supervisor", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			var query string
			f := newFakeCore(t, map[string]http.HandlerFunc{tc.route: func(w http.ResponseWriter, r *http.Request) {
				query = r.URL.RawQuery
				status := http.StatusOK
				if m, ok := tc.answer.(map[string]any); ok && m["error"] != nil {
					status = http.StatusServiceUnavailable
				}
				writeJSONResponse(w, status, tc.answer)
			}})
			r := runAs(t, signIn(t, f), "/usr/bin/vos-supervisor", tc.args...)
			if r.code != tc.code {
				t.Fatalf("exit %d, want %d\n%s%s", r.code, tc.code, r.stdout, r.stderr)
			}
			for _, line := range tc.stdout {
				if !tc.jsonOutput {
					line += "\n"
				}
				if !strings.Contains(r.stdout, line) {
					t.Errorf("stdout lacks %q:\n%s", line, r.stdout)
				}
			}
			if !strings.Contains(r.stderr, tc.stderr) || tc.stderr == "" && r.stderr != "" {
				t.Errorf("stderr %q, want %q", r.stderr, tc.stderr)
			}
			if tc.jsonOutput && !json.Valid([]byte(r.stdout)) {
				t.Errorf("no JSON: %s", r.stdout)
			}
			if query != tc.query {
				t.Errorf("query %q, want %q", query, tc.query)
			}
			if calls := f.callList(); len(calls) != 1 || calls[0] != tc.route {
				t.Errorf("requests %v", calls)
			}
		})
	}
}

// Everything outside the list of commands ends with exit 2 before any
// request.
func TestSupervisorRefuses(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"start"}, "want 1 argument(s), got 0"},
		{[]string{"stop", "a", "b"}, "want 1 argument(s), got 2"},
		{[]string{"stop", "../x"}, `"../x" is not a module ID`},
		{[]string{"stop", "imkerei", "--dir", "x"}, "flag provided but not defined: -dir"},
		{[]string{"backup", "create"}, "a module ID or --all expected"},
		{[]string{"backup", "create", "x", "--all"}, "either --all or one module ID, not both"},
		{[]string{"backup", "create", "--out-dir", "d", "x"}, "flag provided but not defined: -out-dir"},
		{[]string{"backup", "create", "--keep-days", "3", "x"}, "flag provided but not defined: -keep-days"},
		{[]string{"backup", "create", "--recipients", "r.txt", "x"}, "flag provided but not defined: -recipients"},
		{[]string{"backup", "create", "Bad"}, `"Bad" is not a module ID`},
		{[]string{"start", "x_y"}, `start: "x_y" is not a module ID`},
		{[]string{"backup", "create", "x_y"}, `backup create: "x_y" is not a module ID`},
		{[]string{"install", "x"}, "install is not available in the web terminal; use the browser or SSH on the server"},
		{[]string{"update", "imkerei"}, "update is not available in the web terminal;"},
		{[]string{"remove", "imkerei", "--purge"}, "remove is not available in the web terminal;"},
		{[]string{"backup", "restore", "x.tar.age"}, "backup restore is not available in the web terminal;"},
		{[]string{"backup", "verify", "x.tar.age"}, "backup verify is not available in the web terminal;"},
		{[]string{"logs", "imkerei"}, "logs is not available in the web terminal;"},
		{[]string{"serve"}, "serve is not available in the web terminal;"},
		{[]string{"relay"}, "relay is not available in the web terminal;"},
		{[]string{"terminal-agent"}, "terminal-agent is not available in the web terminal;"},
		{[]string{"--dir", "x", "list"}, `unknown option "--dir"`},
		{[]string{"list", "--dir", "x"}, "flag provided but not defined: -dir"},
		{[]string{"backup", "list", "--out-dir", "/tmp"}, "flag provided but not defined: -out-dir"},
		{[]string{"backup", "list", "--recipients", "r.txt"}, "flag provided but not defined: -recipients"},
		{[]string{"status"}, "want 1 argument(s), got 0"},
		{[]string{"status", "../x"}, `"../x" is not a module ID`},
		{[]string{"backup", "list", "a", "b"}, "want 0 to 1 argument(s), got 2"},
		{[]string{"backup", "list", "Bad"}, `"Bad" is not a module ID`},
		{[]string{"status", "x_y"}, `status: "x_y" is not a module ID`},
		{[]string{"backup", "list", "x_y"}, `backup list: "x_y" is not a module ID`},
		{[]string{"backup"}, `missing subcommand for "backup"`},
		{[]string{"backup", "delete"}, `unknown command "backup delete"`},
		{[]string{"members", "list"}, `unknown command "members"`},
		{[]string{"version"}, `unknown command "version"`},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			configDir(t)
			f := newFakeCore(t, nil)
			r := runAs(t, signIn(t, f), "vos-supervisor", tc.args...)
			if r.code != 2 || !strings.HasPrefix(r.stderr, "vos-supervisor: ") || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit %d: %s", r.code, r.stderr)
			}
			if calls := f.callList(); len(calls) != 0 {
				t.Errorf("requests %v", calls)
			}
		})
	}
}

func TestSupervisorHelp(t *testing.T) {
	cases := []struct {
		args         []string
		code         int
		stdout, help bool
	}{
		{[]string{"help"}, 0, true, true},
		{[]string{"-h"}, 0, true, true},
		{[]string{"--help"}, 0, true, true},
		{[]string{"list", "--help"}, 0, false, true},
		{nil, 2, false, true},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			r := runAs(t, nil, "vos-supervisor", tc.args...)
			out := r.stderr
			if tc.stdout {
				out = r.stdout
			}
			if r.code != tc.code || !strings.HasPrefix(out, "vos-supervisor – the modules") {
				t.Errorf("exit %d\nstdout %s\nstderr %s", r.code, r.stdout, r.stderr)
			}
		})
	}
}

// Under any other name vos stays vos.
func TestVosNameUnchanged(t *testing.T) {
	cases := []struct {
		argv0 string
		args  []string
		code  int
		want  string
	}{
		{"vos", []string{"help"}, 0, "vos – VereinOS administration"},
		{"/usr/bin/vos", []string{"list"}, 2, `vos: unknown command "list"`},
		{"/usr/bin/vos", []string{"version"}, 0, version.Version},
		{"vos-supervisor.sh", []string{"list"}, 2, `vos: unknown command "list"`},
	}
	for _, tc := range cases {
		t.Run(tc.argv0+" "+strings.Join(tc.args, " "), func(t *testing.T) {
			r := runAs(t, nil, tc.argv0, tc.args...)
			if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.want) {
				t.Errorf("exit %d\nstdout %s\nstderr %s", r.code, r.stdout, r.stderr)
			}
		})
	}
	if r := runAs(t, nil, "vos", "help"); !strings.Contains(r.stdout, "vos-supervisor list, status <id> and backup list") || !strings.Contains(r.stdout, "start, stop and backup create") {
		t.Errorf("vos help does not name vos-supervisor:\n%s", r.stdout)
	}
}

func TestHumanSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0 B"}, {1023, "1023 B"}, {1024, "1.0 KiB"}, {1536, "1.5 KiB"}, {5 << 20, "5.0 MiB"}, {3 << 30, "3.0 GiB"}, {1 << 62, "4.0 EiB"},
	}
	for _, tc := range cases {
		if got := humanSize(tc.n); got != tc.want {
			t.Errorf("%d: %q, want %q", tc.n, got, tc.want)
		}
	}
}
