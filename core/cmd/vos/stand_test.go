package main

import (
	"flag"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/stand"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func TestStandDiffGolden(t *testing.T) {
	r := runCLI(t, nil, "", "stand", "diff", "testdata/stand-test.json", "testdata/stand-prod.json")
	golden := filepath.Join("testdata", "stand-diff.golden")
	if *update {
		if err := os.WriteFile(golden, []byte(r.stdout), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if r.code != 1 || r.stderr != "" || r.stdout != string(want) {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.code, r.stderr, r.stdout, want)
	}
}

func TestStandDiffExitCodes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	test := filepath.Join("testdata", "stand-test.json")
	data, err := os.ReadFile(test)
	if err != nil {
		t.Fatal(err)
	}
	// The same stand, sorted and without indentation.
	s, err := stand.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	same := write("same.json", strings.Join(strings.Fields(string(stand.Encode(s))), ""))
	other := write("other.json", strings.Replace(string(data), "2026.11.1", "2026.11.2", 1))
	format := write("format.json", strings.Replace(string(data), "vereinos-stand/1", "vereinos-stand/9", 1))
	unknown := write("unknown.json", strings.Replace(string(data), `"schema": 37`, `"schema": 37, "hostname": "srv1"`, 1))
	large := write("large.json", string(data)+strings.Repeat(" ", stand.MaxSize))

	cases := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{"same", []string{test, same}, 0, test + " -> " + same + "\nno differences\n", ""},
		{"different", []string{test, other}, 1, test + " -> " + other + "\n" + `~ core.version: "2026.11.1" -> "2026.11.2"` + "\n", ""},
		{"one file", []string{test}, 2, "", "want 2 argument(s), got 1"},
		{"three files", []string{test, same, other}, 2, "", "want 2 argument(s), got 3"},
		{"missing file", []string{test, filepath.Join(dir, "none.json")}, 2, "", "none.json"},
		{"other format", []string{format, test}, 2, "", "stand diff: " + format + ": not a vereinos-stand/2 file"},
		{"unknown field", []string{test, unknown}, 2, "", "unknown field"},
		{"too large", []string{large, test}, 2, "", "larger than"},
		{"unknown flag", []string{"--url", "https://x.example", test, same}, 2, "", "flag provided but not defined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runCLI(t, nil, "", append([]string{"stand", "diff"}, tc.args...)...)
			if r.code != tc.code || r.stdout != tc.stdout || !strings.Contains(r.stderr, tc.stderr) || (tc.stderr == "" && r.stderr != "") {
				t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestStandShow(t *testing.T) {
	configDir(t)
	data, err := os.ReadFile(filepath.Join("testdata", "stand-prod.json"))
	if err != nil {
		t.Fatal(err)
	}
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"GET " + standPath: func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+testToken {
				t.Error("no session token")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(data)
		},
	})
	env := signIn(t, f)

	r := runCLI(t, env, "", "stand", "show")
	if r.code != 0 || r.stdout != string(data) || r.stderr != "" {
		t.Fatalf("stdout: %+v", r)
	}

	out := filepath.Join(t.TempDir(), "prod.json")
	r = runCLI(t, env, "", "stand", "show", "--out", out)
	if r.code != 0 || r.stdout != "" || !strings.Contains(r.stderr, "Saved to") {
		t.Fatalf("--out: %+v", r)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != string(data) {
		t.Fatalf("file = %q %v", got, err)
	}
	if fi, err := os.Stat(out); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("mode = %v %v", fi.Mode(), err)
	}
	// An existing file stays as it is; the core is not asked.
	if err := os.WriteFile(out, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(f.callList())
	r = runCLI(t, env, "", "stand", "show", "--out", out)
	if r.code != 1 || !strings.Contains(r.stderr, "exists already") {
		t.Fatalf("existing file: %+v", r)
	}
	if again, _ := os.ReadFile(out); string(again) != "mine" || len(f.callList()) != before {
		t.Fatalf("file changed or core asked: %q %v", again, f.callList())
	}
	if r = runCLI(t, env, "", "stand", "show", "--out="); r.code != 2 || !strings.Contains(r.stderr, "--out needs a file name") {
		t.Fatalf("empty --out: %+v", r)
	}
}

func TestStandShowRefusals(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		stderr string
	}{
		{"one right missing", http.StatusForbidden, `{"error":"forbidden","rights":["core.roles.read"]}`, "vos: not allowed: this needs the right core.roles.read; ask an administrator\n"},
		{"both rights missing", http.StatusForbidden, `{"error":"forbidden","rights":["core.roles.read","core.system.read"]}`, "vos: not allowed: this needs the rights core.roles.read and core.system.read; ask an administrator\n"},
		{"not allowed without rights", http.StatusForbidden, `{"error":"forbidden"}`, "not allowed: your roles do not permit this"},
		{"reauth required", http.StatusForbidden, `{"error":"reauth_required"}`, "this command needs a fresh confirmation"},
		{"foreign origin", http.StatusForbidden, `{"error":"forbidden_origin"}`, "the core refused the request's origin"},
		{"supervisor down", http.StatusServiceUnavailable, `{"error":"supervisor_unavailable"}`, "cannot reach vos-supervisor"},
		{"not a stand", http.StatusOK, `{"format":"other"}`, "unexpected answer from the core"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configDir(t)
			f := newFakeCore(t, map[string]http.HandlerFunc{
				"GET " + standPath: func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				},
			})
			env := signIn(t, f)
			out := filepath.Join(t.TempDir(), "s.json")
			r := runCLI(t, env, "", "stand", "show", "--out", out)
			if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("%+v", r)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("file left behind: %v", err)
			}
		})
	}
}

func TestStandUsage(t *testing.T) {
	if r := runCLI(t, nil, "", "stand"); r.code != 2 || !strings.Contains(r.stderr, `missing subcommand for "stand"`) {
		t.Fatalf("stand: %+v", r)
	}
	if r := runCLI(t, nil, "", "stand", "apply"); r.code != 2 || !strings.Contains(r.stderr, "want 1 argument(s), got 0") {
		t.Fatalf("stand apply: %+v", r)
	}
	if r := runCLI(t, nil, "", "stand", "undo"); r.code != 2 || !strings.Contains(r.stderr, `unknown command "stand undo"`) {
		t.Fatalf("stand undo: %+v", r)
	}
	if r := runCLI(t, nil, "", "stand", "--help"); r.code != 0 || !strings.Contains(r.stderr, "vos stand diff <a.json> <b.json>") {
		t.Fatalf("stand --help: %+v", r)
	}
}

func TestStandPlanGolden(t *testing.T) {
	cases := []struct {
		golden string
		args   []string
		code   int
	}{
		{"stand-plan.golden", []string{"testdata/stand-test.json", "testdata/stand-prod.json"}, 1},
		{"stand-plan-blocked.golden", []string{"testdata/stand-prod.json", "testdata/stand-test.json"}, 3},
		// Every kind of structure step and note.
		{"stand-plan-structure.golden", []string{"--with-departments", "testdata/stand-struct-test.json", "testdata/stand-struct-prod.json"}, 1},
		// Without departments, rules on new ones are key_missing.
		{"stand-plan-structure-without.golden", []string{"testdata/stand-struct-test.json", "testdata/stand-struct-prod.json"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.golden, func(t *testing.T) {
			r := runCLI(t, nil, "", append([]string{"stand", "plan"}, tc.args...)...)
			golden := filepath.Join("testdata", tc.golden)
			if *update {
				if err := os.WriteFile(golden, []byte(r.stdout), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if r.code != tc.code || r.stderr != "" || r.stdout != string(want) {
				t.Fatalf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", r.code, r.stderr, r.stdout, want)
			}
			if strings.Contains(r.stdout, "vos-supervisor remove") {
				t.Fatal("a plan never removes modules")
			}
			// There is no APT repository yet; the core comes as a checked .deb.
			if strings.Contains(r.stdout, "apt install vereinos=") {
				t.Fatal("a plan must not install the core from a repository")
			}
			// No path of the call in a step or command: only the head line names the files.
			if body := strings.SplitN(r.stdout, "\n", 2)[1]; strings.Contains(body, "testdata") || strings.Contains(body, ".json") && !strings.Contains(body, "NEW.json") {
				t.Fatalf("a path of the call in the plan:\n%s", body)
			}
			for _, line := range strings.Split(r.stdout, "\n") {
				if len(line) > 100 && !strings.Contains(line, ". role_") && !strings.Contains(line, ". group_") && !strings.HasPrefix(line, "note: ") {
					t.Errorf("long line: %s", line)
				}
				// Role names from the file never go into a command.
				if strings.HasPrefix(line, "   ") && (strings.Contains(line, "Kasse") || strings.Contains(line, "Jugend")) {
					t.Errorf("a role name in a command: %s", line)
				}
			}
		})
	}
}

func TestStandPlanExitCodes(t *testing.T) {
	dir := t.TempDir()
	test := filepath.Join("testdata", "stand-test.json")
	data, err := os.ReadFile(test)
	if err != nil {
		t.Fatal(err)
	}
	// write saves the test stand with each pair of replace applied once.
	write := func(name string, replace ...string) string {
		content := string(data)
		for i := 0; i < len(replace); i += 2 {
			if !strings.Contains(content, replace[i]) {
				t.Fatalf("%s: %q not in the test stand", name, replace[i])
			}
			content = strings.Replace(content, replace[i], replace[i+1], 1)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	imkerei := `"id": "imkerei",
      "version": "2026.11.0"`
	config := write("config.json", `"log_level": "debug"`, `"log_level": "info"`)
	roleName := write("role-name.json", `"name": "Kasse"`, `"name": "Kasse‮\u001b[2J\n; rm -rf /"`)
	moduleUpdate := write("module.json", imkerei, `"id": "imkerei",
      "version": "2026.11.5"`)
	coreDown := write("core-down.json", `"version": "2026.11.1"`, `"version": "2026.11.0"`)
	moduleDown := write("module-down.json", imkerei, `"id": "imkerei",
      "version": "2026.10.9"`)
	digest := write("digest.json", imkerei, `"id": "imkerei",
      "version": "2026.11.5"`, "sha256:2222", "sha256:4444")
	schema := write("schema.json", `"schema": 37`, `"schema": 38`)
	dev := write("dev.json", `"version": "2026.11.1"`, `"version": "dev+abc"`)
	shell := write("shell.json", imkerei, `"id": "imkerei",
      "version": "2026.11.5; curl x | sh"`)
	null := write("null.json", `"modules": [
    {
      "id": "chat",
      "version": "2026.11.0",
      "digest": "sha256:1111111111111111111111111111111111111111111111111111111111111111"
    },
    {
      "id": "imkerei",
      "version": "2026.11.0",
      "digest": "sha256:2222222222222222222222222222222222222222222222222222222222222222"
    }
  ]`, `"modules": null`)
	invalid := write("invalid.json", `"format": "vereinos-stand/1"`, `"format": "vereinos-stand/9"`)
	retention := `"member_retention_years": "2"`
	longer := write("longer.json", retention, `"member_retention_years": "4"`)
	shellValue := write("shell-value.json", retention, `"member_retention_years": "2; rm -rf /"`)
	leadingZero := write("leading-zero.json", retention, `"member_retention_years": "02"`)
	shorterBlocked := write("shorter-blocked.json", retention, `"member_retention_years": "1"`, `"version": "2026.11.1"`, `"version": "dev+abc"`)
	zero := write("zero.json", retention, `"member_retention_years": "0"`)

	cases := []struct {
		name    string
		args    []string
		code    int
		stdout  []string
		without []string
		stderr  string
	}{
		{"same", []string{test, test}, 0, []string{"nothing to transport\n"}, []string{"blocked:", "note:", "1. "}, ""},
		{"config only", []string{config, test}, 0,
			[]string{"nothing to transport\n", "note: config.log_level: instance value; not transported\n"},
			[]string{"debug", "role"}, ""},
		{"longer retention", []string{longer, test}, 1,
			[]string{"1. backup:", "2. config_set: member_retention_years 2 -> 4, by hand; the core reads the file only at start\n" +
				"   sudo vos-core config set member_retention_years 4 &&\n   sudo systemctl restart vos-core\n3. verify:"},
			[]string{"warning", "core_update"}, ""},
		{"shorter retention, blocked", []string{shorterBlocked, test}, 3,
			[]string{"blocked: not_a_release: core:", "\nwarning: after the restart the core at once erases members whose shorter period has ended\nwarning: back up the core first with sudo -u vereinos vos-core backup create\n"},
			[]string{"1. ", "config set", "note: config.member_retention_years"}, ""},
		{"retention of zero years", []string{zero, test}, 1,
			[]string{"2. config_set: member_retention_years 2 -> 0, by hand; the core reads the file only at start\n" +
				"   sudo -u vereinos vos-core backup create &&\n   sudo vos-core config set member_retention_years 0 &&\n   sudo systemctl restart vos-core\n" +
				"   warning: after the restart the core at once erases all members who have left\n   warning: back up the core first with sudo -u vereinos vos-core backup create\n3. verify:"},
			[]string{"shorter period"}, ""},
		{"shell characters in a value", []string{shellValue, test}, 3,
			[]string{"blocked: invalid_config_value: member_retention_years: the target value is not a whole number from 0 to 10\n"},
			[]string{"1. ", "sudo", "rm -rf"}, ""},
		{"leading zero", []string{leadingZero, test}, 3,
			[]string{"blocked: invalid_config_value: member_retention_years: the target value is not a whole number from 0 to 10\n"},
			[]string{"1. ", "sudo"}, ""},
		{"role name with control characters", []string{roleName, test}, 1,
			[]string{`1. role_update: kasse: name "Kasse" -> "Kasse\u202e\u001b[2J\n; rm -rf /"` + "\n   no command by hand: vos stand apply TARGET.json, confirmed in the browser\n",
				"2. verify:"},
			[]string{"‮", "\x1b", "\n; rm", "backup", "sudo -u vereinos vos-core"}, ""},
		{"module update without core", []string{moduleUpdate, test}, 1,
			[]string{"1. backup:", "2. module_update: imkerei 2026.11.0 -> 2026.11.5\n   sudo -u vereinos-supervisor vos-supervisor update imkerei\n", "3. verify:"},
			[]string{"core_update", "apt-get", "vereinos_"}, ""},
		{"core downgrade", []string{coreDown, test}, 3, []string{"blocked: downgrade: core: the target 2026.11.0 is older than the current 2026.11.1\n"}, []string{"1. ", "sudo"}, ""},
		{"module downgrade", []string{moduleDown, test}, 3, []string{"blocked: downgrade: module imkerei: the target 2026.10.9 is older than the current 2026.11.0\n"}, []string{"1. ", "sudo"}, ""},
		{"digest differs", []string{digest, moduleUpdate}, 3, []string{"blocked: digest_differs: module imkerei: same version 2026.11.5, other image\n"}, []string{"1. ", "sudo"}, ""},
		{"schema differs", []string{schema, test}, 3, []string{"blocked: schema_differs: core: same version 2026.11.1, other database schema\n"}, []string{"1. ", "sudo"}, ""},
		{"not a release", []string{dev, test}, 3, []string{"blocked: not_a_release: core: the target version is not a release YYYY.M.N\n"}, []string{"1. ", "sudo", "dev+abc"}, ""},
		{"shell characters in a version", []string{shell, test}, 3, []string{"blocked: not_a_release: module imkerei: the target version is not a release YYYY.M.N\n"}, []string{"1. ", "sudo", "curl", "2026.11.5"}, ""},
		{"modules unknown", []string{test, null}, 3, []string{"blocked: modules_unknown: the current stand does not know its modules (core without supervisor)\n"}, []string{"1. ", "sudo"}, ""},
		{"one file", []string{test}, 2, nil, nil, "want 2 argument(s), got 1"},
		{"three files", []string{test, test, test}, 2, nil, nil, "want 2 argument(s), got 3"},
		{"missing file", []string{test, filepath.Join(dir, "none.json")}, 2, nil, nil, "stand plan: "},
		{"invalid file", []string{invalid, test}, 2, nil, nil, "stand plan: " + invalid + ": not a vereinos-stand/2 file"},
		{"unknown flag", []string{"--url", "https://x.example", test, test}, 2, nil, nil, "flag provided but not defined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runCLI(t, nil, "", append([]string{"stand", "plan"}, tc.args...)...)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.stderr) || (tc.stderr == "" && r.stderr != "") {
				t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
			}
			if tc.code == 2 {
				if r.stdout != "" {
					t.Fatalf("stdout %q", r.stdout)
				}
				return
			}
			if head := tc.args[0] + " -> " + tc.args[1] + "\n"; !strings.HasPrefix(r.stdout, head) {
				t.Fatalf("stdout %q, want the head line %q", r.stdout, head)
			}
			for _, s := range tc.stdout {
				if !strings.Contains(r.stdout, s) {
					t.Errorf("stdout %q lacks %q", r.stdout, s)
				}
			}
			body := strings.SplitN(r.stdout, "\n", 2)[1]
			for _, s := range append(tc.without, "vos-supervisor remove") {
				if strings.Contains(body, s) {
					t.Errorf("stdout %q has %q", r.stdout, s)
				}
			}
		})
	}
}

func TestAffects(t *testing.T) {
	for n, want := range map[int]string{0: "affects nobody yet", 1: "affects 1 person", 2: "affects 2 people", 40: "affects 40 people"} {
		if got := affects(n); got != want {
			t.Errorf("affects(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestMissingKey(t *testing.T) {
	cases := []struct {
		path      string
		withDepts bool
		want      string
	}{
		{"groups.tennis.rule.tennis", false, "production has no department tennis; --with-departments brings it, or create it in Administration → Structure"},
		{"groups.jugend.rule.fussball.familie", false, "production has no fee type familie of department fussball; --with-departments brings it"},
		{"groups.tennis.rule.tennis", true, "neither production nor the stand file has the department tennis; fix the rule in the test installation"},
	}
	for _, tc := range cases {
		if got := missingKey(tc.path, tc.withDepts); !strings.HasPrefix(got, tc.want) {
			t.Errorf("missingKey(%q, %v) = %q, want %q", tc.path, tc.withDepts, got, tc.want)
		}
		if got := missingKey(tc.path, tc.withDepts); tc.withDepts && strings.Contains(got, "--with-departments") {
			t.Errorf("missingKey with the flag recommends it: %q", got)
		}
	}
}
