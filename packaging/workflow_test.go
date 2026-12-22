package packaging

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The GitHub workflows run code from strangers' pull requests. These line
// tests (no YAML library) keep them on the safe side: no trigger that runs
// fork code with write access or secrets, read-only permissions, actions
// only by full commit SHA, no path filters that would let a pull request
// skip the required check "check".

var (
	wfTrigger    = regexp.MustCompile(`\b(pull_request_target|workflow_run)\b`)
	wfWrite      = regexp.MustCompile(`(?i)[:,{]\s*["']?write(-all)?["']?\s*([,}]|$)`)
	wfUses       = regexp.MustCompile(`^\s*(?:-\s+)?uses:\s*["']?([^"'\s]+)`)
	wfUsesPinned = regexp.MustCompile(`@[0-9a-f]{40}$`)
	wfSecrets    = regexp.MustCompile(`\bsecrets\s*[.\[)}:]`)
	wfPaths      = regexp.MustCompile(`^\s*(?:-\s+)?(paths|paths-ignore):`)
	wfCheckJob   = regexp.MustCompile(`^  check:\s*$`)
)

// stripComment drops a YAML comment: a whole-line one or one after " #".
func stripComment(line string) string {
	if strings.HasPrefix(strings.TrimSpace(line), "#") {
		return ""
	}
	if i := strings.Index(line, " #"); i >= 0 {
		return line[:i]
	}
	return line
}

// workflowProblems returns what a workflow must not contain.
func workflowProblems(content string) []string {
	var bad []string
	topPermissions := false
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(stripComment(raw), " \t\r")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "permissions:") {
			topPermissions = true
		}
		if m := wfTrigger.FindString(line); m != "" {
			bad = append(bad, "trigger "+m)
		}
		if wfWrite.MatchString(line) {
			bad = append(bad, "write permission: "+strings.TrimSpace(line))
		}
		if m := wfUses.FindStringSubmatch(line); m != nil && !wfUsesPinned.MatchString(m[1]) {
			bad = append(bad, "action without full commit SHA: "+m[1])
		}
		if wfSecrets.MatchString(line) {
			bad = append(bad, "uses a secret in "+strings.TrimSpace(line))
		}
		if m := wfPaths.FindStringSubmatch(line); m != nil {
			bad = append(bad, "path filter "+m[1])
		}
	}
	if !topPermissions {
		bad = append(bad, "no top-level permissions")
	}
	return bad
}

// hasCheckJob reports whether the workflow has a job with the key check.
func hasCheckJob(content string) bool {
	inJobs := false
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(stripComment(raw), " \t\r")
		switch {
		case line == "":
		case !strings.HasPrefix(line, " "):
			inJobs = line == "jobs:"
		case inJobs && wfCheckJob.MatchString(line):
			return true
		}
	}
	return false
}

func TestWorkflowFixtures(t *testing.T) {
	const good = `name: check
on:
  push:
    branches: [main]
  pull_request:
permissions:
  contents: read
jobs:
  check:
    name: check
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@0123456789abcdef0123456789abcdef01234567 # v9.9.9
      - run: ./scripts/ci # secrets.X in a comment is fine
`
	tests := []struct {
		name, in string
		bad      int
		check    bool
	}{
		{"good", good, 0, true},
		{"pull_request_target", strings.Replace(good, "  pull_request:", "  pull_request_target:", 1), 1, true},
		{"workflow_run", strings.Replace(good, "  pull_request:", "  workflow_run:\n    workflows: [x]", 1), 1, true},
		{"action by tag", strings.Replace(good, "@0123456789abcdef0123456789abcdef01234567", "@v4", 1), 1, true},
		{"action by short sha", strings.Replace(good, "0123456789abcdef0123456789abcdef01234567", "0123456", 1), 1, true},
		{"permissions write-all", strings.Replace(good, "permissions:\n  contents: read", "permissions: write-all", 1), 1, true},
		{"permissions write", strings.Replace(good, "contents: read", "contents: write", 1), 1, true},
		{"permissions write in flow style", strings.Replace(good, "permissions:\n  contents: read", "permissions: { contents: write }", 1), 1, true},
		{"permissions write in flow list", strings.Replace(good, "permissions:\n  contents: read", "permissions: {contents: write, issues: read}", 1), 1, true},
		{"write only in a command", strings.Replace(good, "run: ./scripts/ci", "run: echo write", 1), 0, true},
		{"job permissions write", strings.Replace(good, "    name: check\n", "    name: check\n    permissions:\n      pull-requests: write\n", 1), 1, true},
		{"no permissions", strings.Replace(good, "permissions:\n  contents: read\n", "", 1), 1, true},
		{"job permissions only", strings.Replace(strings.Replace(good, "permissions:\n  contents: read\n", "", 1), "    name: check\n", "    name: check\n    permissions:\n      contents: read\n", 1), 1, true},
		{"secret", strings.Replace(good, "run: ./scripts/ci", "run: ./scripts/ci ${{ secrets.X }}", 1), 1, true},
		{"secret by index", strings.Replace(good, "run: ./scripts/ci", "run: echo ${{ secrets['X'] }}", 1), 1, true},
		{"all secrets", strings.Replace(good, "run: ./scripts/ci", "run: echo '${{ toJSON(secrets) }}'", 1), 1, true},
		{"secrets inherit", strings.Replace(good, "    runs-on: ubuntu-24.04\n", "    secrets: inherit\n", 1), 1, true},
		{"paths", strings.Replace(good, "    branches: [main]", "    branches: [main]\n    paths: ['core/**']", 1), 1, true},
		{"paths-ignore", strings.Replace(good, "  pull_request:", "  pull_request:\n    paths-ignore:\n      - docs/**", 1), 1, true},
		{"other job", strings.Replace(good, "  check:", "  go:", 1), 0, false},
		{"check only as name", strings.Replace(good, "  check:\n", "  build:\n", 1), 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := workflowProblems(tc.in); len(got) != tc.bad {
				t.Errorf("problems = %q, want %d", got, tc.bad)
			}
			if got := hasCheckJob(tc.in); got != tc.check {
				t.Errorf("hasCheckJob = %v, want %v", got, tc.check)
			}
		})
	}
}

// workflowFiles returns the workflows GitHub runs: *.yml and *.yaml.
func workflowFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, ext := range []string{"*.yml", "*.yaml"} {
		m, err := filepath.Glob(filepath.Join("..", ".github", "workflows", ext))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	return files
}

// TestWorkflows checks the real workflows.
func TestWorkflows(t *testing.T) {
	files := workflowFiles(t)
	if len(files) == 0 {
		t.Fatal("no workflows")
	}
	check := false
	for _, f := range files {
		c := read(t, f)
		for _, b := range workflowProblems(c) {
			t.Errorf("%s: %s", f, b)
		}
		check = check || hasCheckJob(c)
	}
	if !check {
		t.Error("no workflow has the job check, which the ruleset requires")
	}
}

// The parts of scripts/ci run as jobs of their own in check.yml, and the
// job check sums them up. GitHub counts a skipped required check as passed,
// so a part that is missing or skipped somewhere must not go unnoticed.

var (
	wfJobKey   = regexp.MustCompile(`^  ([A-Za-z0-9_-]+):$`)
	wfNeeds    = regexp.MustCompile(`(?m)^    needs: \[([^\]]*)\]$`)
	wfAlways   = regexp.MustCompile(`(?m)^    if: always\(\)$`)
	wfSkips    = regexp.MustCompile(`(?m)^\s*(?:- )?["']?(if|continue-on-error)["']?\s*:`)
	wfGateRun  = regexp.MustCompile(`(?m)^        run: \|\n((?:          .*\n?)+)`)
	wfGateEnv  = regexp.MustCompile(`(?m)^          RESULTS: \$\{\{ join\(needs\.\*\.result, ' '\) \}\}$`)
	wfHistory  = regexp.MustCompile(`(?m)^        run: git fetch -q --filter=blob:none --unshallow origin$`)
	wfRequire  = regexp.MustCompile(`(?m)^        env:\n          VOS_REQUIRE_GIT_HISTORY: "1"\n        run: \./scripts/ci extras$`)
	wfJobName  = regexp.MustCompile(`(?m)^    ["']?name["']?\s*:`)
	wfFloorTag = regexp.MustCompile(`(?m)^          git fetch -q --depth 1 origin "refs/tags/v\$floor:refs/tags/v\$floor"$`)
)

// workflowJobs returns the lines of every job by its key, without comments
// and empty lines.
func workflowJobs(content string) map[string]string {
	jobs := map[string]string{}
	inJobs, job := false, ""
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(stripComment(raw), " \t\r")
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			inJobs, job = line == "jobs:", ""
			continue
		}
		if !inJobs {
			continue
		}
		if m := wfJobKey.FindStringSubmatch(line); m != nil {
			job = m[1]
			jobs[job] = ""
			continue
		}
		jobs[job] += line + "\n"
	}
	return jobs
}

// checkWorkflowProblems returns where check.yml does not run every part of
// scripts/ci or where its job check could be green without one of them.
func checkWorkflowProblems(content string, parts []string) []string {
	var bad []string
	jobs := workflowJobs(content)
	needs := []string{}
	if m := wfNeeds.FindStringSubmatch(jobs["check"]); m != nil {
		for _, n := range strings.Split(m[1], ",") {
			needs = append(needs, strings.TrimSpace(n))
		}
	}
	for _, part := range parts {
		job, ok := jobs[part]
		if !ok {
			bad = append(bad, "no job "+part)
			continue
		}
		if !slices.Contains(needs, part) {
			bad = append(bad, "check does not need "+part)
		}
		if m := wfSkips.FindStringSubmatch(job); m != nil {
			bad = append(bad, part+" has "+m[1])
		}
		// The rules of main and merge-job look for the check by its name. A
		// part called check would be green before the job check exists.
		if wfJobName.MatchString(job) {
			bad = append(bad, part+" has a name of its own")
		}
		run := strings.Index(job, "\n        run: ./scripts/ci "+part+"\n")
		if run < 0 {
			bad = append(bad, part+" does not run its part")
			continue
		}
		// before: the step is there and comes before scripts/ci.
		before := func(re *regexp.Regexp) bool {
			at := re.FindStringIndex(job)
			return at != nil && at[0] < run
		}
		if (part == "go" || part == "extras") && !before(wfFloorTag) {
			bad = append(bad, part+" does not load the tag of catalog-floor before scripts/ci")
		}
		// The published module digests are checked against the history and
		// fail without it (core/internal/capability, scripts/check).
		if part == "extras" {
			if !before(wfHistory) {
				bad = append(bad, "extras does not load the history before scripts/ci")
			}
			// On the step that runs scripts/ci: elsewhere it does not reach it.
			if !wfRequire.MatchString(job) {
				bad = append(bad, "extras does not require the history")
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(jobs)) {
		if name != "check" && !slices.Contains(parts, name) {
			bad = append(bad, "job "+name+" is no part of scripts/ci")
		}
	}
	check := jobs["check"]
	if !wfAlways.MatchString(check) {
		bad = append(bad, "check without if: always()")
	}
	if len(wfSkips.FindAllString(check, -1)) > 1 {
		bad = append(bad, "check has a second condition or continue-on-error")
	}
	if !wfGateEnv.MatchString(check) {
		bad = append(bad, "check does not read the results of its needs")
	}
	return bad
}

// ciVar returns the words of a line name="…" of scripts/ci.
func ciVar(t *testing.T, name string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + name + `="([^"]*)"$`).FindStringSubmatch(read(t, filepath.Join("..", "scripts", "ci")))
	if m == nil {
		t.Fatalf("scripts/ci has no line %s=\"…\"", name)
	}
	return strings.Fields(m[1])
}

func checkYML(t *testing.T) string {
	t.Helper()
	return strings.ReplaceAll(read(t, filepath.Join("..", ".github", "workflows", "check.yml")), "\r\n", "\n")
}

// TestCheckWorkflowParts checks the real check.yml, then that each way to
// lose a part is found.
func TestCheckWorkflowParts(t *testing.T) {
	parts := ciVar(t, "parts")
	content := checkYML(t)
	for _, b := range checkWorkflowProblems(content, parts) {
		t.Errorf("check.yml: %s", b)
	}

	const (
		history = "        run: git fetch -q --filter=blob:none --unshallow origin\n"
		require = "          VOS_REQUIRE_GIT_HISTORY: \"1\"\n"
		tag     = "          git fetch -q --depth 1 origin \"refs/tags/v$floor:refs/tags/v$floor\"\n"
		always  = "    if: always()\n"
		runGo   = "        run: ./scripts/ci go\n"
		runEx   = "        run: ./scripts/ci extras\n"
		runApp  = "        run: ./scripts/ci web-app\n"
	)
	tests := []struct {
		name, old, new, want string
	}{
		{"part without a job", "\n  windows:\n", "\n  win:\n", "no job windows"},
		{"job of no part", "\n  windows:\n", "\n  win:\n", "job win is no part of scripts/ci"},
		{"part not in needs", "needs: [go, extras, windows, ", "needs: [go, extras, ", "check does not need windows"},
		{"no needs", "    needs: [", "    wants: [", "check does not need go"},
		{"job runs another part", runApp, "        run: ./scripts/ci web-module\n", "web-app does not run its part"},
		{"failure of a part ignored", runGo, "        run: ./scripts/ci go || true\n", "go does not run its part"},
		{"part skipped", "\n  web-app:\n", "\n  web-app:\n    if: false\n", "web-app has if"},
		{"step skipped", "      - name: ci\n" + runApp, "      - name: ci\n        if: false\n" + runApp, "web-app has if"},
		{"step skipped, if first", "      - name: ci\n" + runApp, "      - if: false\n" + runApp, "web-app has if"},
		{"red part counts as success", "\n  go:\n", "\n  go:\n    continue-on-error: true\n", "go has continue-on-error"},
		{"no always", always, "", "check without if: always()"},
		{"always only as a comment", always, "    # if: always()\n", "check without if: always()"},
		{"another condition", always, "    if: success()\n", "check without if: always()"},
		{"always only on a step", always, "    steps:\n      - if: always()\n", "check without if: always()"},
		{"gate step skipped", "      - name: every part succeeded\n", "      - name: every part succeeded\n        if: false\n", "check has a second condition or continue-on-error"},
		{"results not read", "join(needs.*.result, ' ')", "needs.go.result", "check does not read the results of its needs"},
		{"no history", history, "", "extras does not load the history before scripts/ci"},
		{"history after scripts/ci", history, runEx + history, "extras does not load the history before scripts/ci"},
		{"history as a comment", history, "        # " + strings.TrimSpace(history) + "\n", "extras does not load the history before scripts/ci"},
		{"history not required", require, "", "extras does not require the history"},
		{"history required on another step", history + "      - name: ci\n        env:\n" + require, "        env:\n" + require + history + "      - name: ci\n", "extras does not require the history"},
		{"part named check", "\n  windows:\n", "\n  windows:\n    name: check\n", "windows has a name of its own"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Count(content, tc.old) != 1 {
				t.Fatalf("check.yml has %q %d times, want once", tc.old, strings.Count(content, tc.old))
			}
			got := checkWorkflowProblems(strings.Replace(content, tc.old, tc.new, 1), parts)
			if !slices.Contains(got, tc.want) {
				t.Errorf("problems = %q, want %q", got, tc.want)
			}
		})
	}
	// The step in another job does not help extras, nor the tag in one job the other.
	t.Run("history in another job", func(t *testing.T) {
		moved := strings.Replace(content, history, "", 1)
		moved = strings.Replace(moved, runGo, history+runGo, 1)
		if got := checkWorkflowProblems(moved, parts); !slices.Contains(got, "extras does not load the history before scripts/ci") {
			t.Errorf("problems = %q", got)
		}
	})
	for i, part := range []string{"go", "extras"} {
		t.Run("no tag in "+part, func(t *testing.T) {
			pieces := strings.Split(content, tag)
			if len(pieces) != 3 {
				t.Fatalf("the tag is loaded %d times, want twice", len(pieces)-1)
			}
			seps := []string{tag, tag}
			seps[i] = ""
			got := checkWorkflowProblems(pieces[0]+seps[0]+pieces[1]+seps[1]+pieces[2], parts)
			if want := []string{part + " does not load the tag of catalog-floor before scripts/ci"}; !slices.Equal(got, want) {
				t.Errorf("problems = %q, want %q", got, want)
			}
		})
	}
	t.Run("new part in scripts/ci only", func(t *testing.T) {
		if got := checkWorkflowProblems(content, append(slices.Clone(parts), "docs")); !slices.Equal(got, []string{"no job docs"}) {
			t.Errorf("problems = %q", got)
		}
	})
}

// TestCheckWorkflowGate runs the script of the job check with the results
// GitHub may hand it: only success of every part is green.
func TestCheckWorkflowGate(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	m := wfGateRun.FindStringSubmatch(workflowJobs(checkYML(t))["check"])
	if m == nil {
		t.Fatal("the job check has no script")
	}
	results := func(last string) string {
		r := slices.Repeat([]string{"success"}, len(ciVar(t, "parts")))
		r[len(r)-1] = last
		return strings.Join(r, " ")
	}
	for _, tc := range []struct {
		name, results string
		green         bool
	}{
		{"all succeeded", results("success"), true},
		{"one failed", results("failure"), false},
		{"one skipped", results("skipped"), false},
		{"one cancelled", results("cancelled"), false},
		{"one missing", strings.TrimSpace(results("")), false},
		{"none", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(sh, "-e", "-c", m[1])
			cmd.Env = append(os.Environ(), "NEEDS={}", "RESULTS="+tc.results)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if (err == nil) != tc.green {
				t.Errorf("RESULTS=%q: %v, want green %v\n%s", tc.results, err, tc.green, out)
			}
		})
	}
}

// An unknown part must not pass as an empty run.
func TestUnknownPart(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	for _, args := range [][]string{{"ci", "nope"}, {"ci", ""}, {"ci", "go", "extras"}, {"check", "nope"}, {"check", ""}, {"check", "go", "extras"}} {
		var exit *exec.ExitError
		out, err := exec.Command(sh, append([]string{filepath.Join("..", "scripts", args[0])}, args[1:]...)...).CombinedOutput()
		if !errors.As(err, &exit) || exit.ExitCode() != 2 {
			t.Errorf("scripts/%q: %v, want exit 2\n%s", args, err, out)
		}
	}
}

// ciStubs stand in for what scripts/ci starts. Each call becomes a line of
// $CALLS; the call number $FAIL_AT fails. The stub of docker runs the script
// meant for the Node container, with functions for the commands in it.
var ciStubs = map[string]string{
	"scripts/check":  "#!/bin/sh\n" + ciRecord + `record "check $*"` + "\n",
	"scripts/go-run": "#!/bin/sh\n" + ciRecord + `record "GOOS=${GOOS:-} $*"` + "\n",
	"bin/docker": `#!/bin/sh
while [ "$1" != sh ]; do shift; done
flags=$2 script=$3
shift 3
exec sh "$flags" '` + ciRecord + `
mkdir() { :; }
corepack() { :; }
pnpm() { record "pnpm $*"; }
'"$script" "$@"
`,
}

const ciRecord = `record() { echo "$1" >>"$CALLS"; [ "$(wc -l <"$CALLS")" -ne "$FAIL_AT" ]; }
`

// TestPartCalls runs scripts/ci with stubs: each part starts exactly its own
// checks, all parts together the same, and every failing check makes it red.
func TestPartCalls(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	files := maps.Clone(ciStubs)
	files["scripts/ci"] = read(t, filepath.Join("..", "scripts", "ci"))
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	calls := filepath.Join(dir, "calls")
	run := func(failAt int, args ...string) ([]string, error) {
		t.Helper()
		if err := os.WriteFile(calls, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(sh, append([]string{filepath.Join(dir, "scripts", "ci")}, args...)...)
		cmd.Env = append(os.Environ(), "GOOS=", "CALLS="+calls, fmt.Sprintf("FAIL_AT=%d", failAt),
			"PATH="+filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatalf("%v\n%s", err, out)
		}
		return strings.Split(strings.TrimSpace(read(t, calls)), "\n"), err
	}

	// TestWebParts holds the package lists to the workspace.
	web := func(packages, unit, build []string) []string {
		filters := "pnpm --filter " + strings.Join(packages, " --filter ")
		want := []string{"pnpm install --frozen-lockfile --store-dir /src/.cache/pnpm-store", filters + " typecheck", filters + " test"}
		for _, p := range unit {
			want = append(want, "pnpm --filter "+p+" --fail-if-no-match unit")
		}
		for _, p := range build {
			want = append(want, "pnpm --filter "+p+" --fail-if-no-match build")
		}
		return want
	}
	module := ciVar(t, "web_module")
	var all []string
	for _, tc := range []struct {
		part string
		want []string
	}{
		{"go", []string{"check go"}},
		{"extras", []string{"check extras"}},
		{"windows", []string{
			"GOOS=windows go vet ./...",
			"GOOS=windows go -C sdk vet ./...",
			"GOOS=windows go -C templates/module vet ./...",
			"GOOS=windows go build -o /dev/null ./core/cmd/...",
		}},
		{"web-app", web(ciVar(t, "web_app"), []string{"@vereinos/e2e"}, ciVar(t, "web_app_build"))},
		{"web-module", web(module, nil, module)},
	} {
		all = append(all, tc.want...)
		if got, err := run(0, tc.part); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("scripts/ci %s: %v, calls\n%s\nwant\n%s", tc.part, err, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
	if got, err := run(0); err != nil || !slices.Equal(got, all) {
		t.Errorf("scripts/ci: %v, calls\n%s\nwant\n%s", err, strings.Join(got, "\n"), strings.Join(all, "\n"))
	}
	for i, call := range all {
		if _, err := run(i + 1); err == nil {
			t.Errorf("scripts/ci is green although this failed: %s", call)
		}
	}
}

// webPartProblems returns which packages are not in exactly one of the two
// web parts of scripts/ci and which packages with a build are not built.
func webPartProblems(packages, built, app, appBuild, module, moduleBuild []string) []string {
	var bad []string
	count := func(list []string, p string) (n int) {
		for _, x := range list {
			if x == p {
				n++
			}
		}
		return n
	}
	for _, p := range packages {
		if n := count(app, p) + count(module, p); n != 1 {
			bad = append(bad, fmt.Sprintf("%s is in %d web parts", p, n))
		}
		want := 0
		if slices.Contains(built, p) {
			want = 1
		}
		if n := count(appBuild, p) + count(moduleBuild, p); n != want {
			bad = append(bad, fmt.Sprintf("%s is built %d times, want %d", p, n, want))
		}
	}
	for _, p := range slices.Concat(app, appBuild, module, moduleBuild) {
		if !slices.Contains(packages, p) {
			bad = append(bad, p+" is not in the workspace")
		}
	}
	return bad
}

// TestWebParts: every package of the workspace is checked in one part.
func TestWebParts(t *testing.T) {
	var packages, built []string
	for _, line := range strings.Split(read(t, filepath.Join("..", "web", "pnpm-workspace.yaml")), "\n") {
		dir, ok := strings.CutPrefix(strings.TrimSpace(stripComment(line)), "- ")
		if !ok {
			continue
		}
		var pkg struct {
			Name    string
			Scripts map[string]string
		}
		if err := json.Unmarshal([]byte(read(t, filepath.Join("..", "web", filepath.FromSlash(dir), "package.json"))), &pkg); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		packages = append(packages, pkg.Name)
		if pkg.Scripts["build"] != "" {
			built = append(built, pkg.Name)
		}
	}
	if len(packages) < 9 {
		t.Fatalf("packages of the workspace = %q, want at least 9", packages)
	}
	app, appBuild, module := ciVar(t, "web_app"), ciVar(t, "web_app_build"), ciVar(t, "web_module")
	if got := ciVar(t, "web_module_build"); !slices.Equal(got, []string{"$web_module"}) {
		t.Fatalf("web_module_build = %q; read it here if it is a list of its own", got)
	}
	for _, b := range webPartProblems(packages, built, app, appBuild, module, module) {
		t.Errorf("scripts/ci: %s", b)
	}

	for _, tc := range []struct {
		name                  string
		app, appBuild, module []string
		want                  string
	}{
		{"package in no part", app, appBuild, module[1:], module[0] + " is in 0 web parts"},
		{"package in both parts", append(slices.Clone(app), module[0]), appBuild, module, module[0] + " is in 2 web parts"},
		{"package without its build", app, appBuild[1:], module, appBuild[0] + " is built 0 times, want 1"},
		{"unknown package", append(slices.Clone(app), "@vereinos/nope"), appBuild, module, "@vereinos/nope is not in the workspace"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := webPartProblems(packages, built, tc.app, tc.appBuild, tc.module, tc.module); !slices.Contains(got, tc.want) {
				t.Errorf("problems = %q, want %q", got, tc.want)
			}
		})
	}
}

// issueFormProblems returns what an issue form lacks: its top-level keys
// and the warning against personal data and secrets.
func issueFormProblems(content string) []string {
	var bad []string
	for _, key := range []string{"name:", "description:", "body:"} {
		found := false
		for _, line := range strings.Split(content, "\n") {
			if strings.HasPrefix(line, key) {
				found = true
				break
			}
		}
		if !found {
			bad = append(bad, "no top-level "+key)
		}
	}
	for _, word := range []string{"Passwörter", "Mitgliederdaten"} {
		if !strings.Contains(content, word) {
			bad = append(bad, "no warning: "+word)
		}
	}
	return bad
}

// issueConfigProblems returns what config.yml lacks.
func issueConfigProblems(content string) []string {
	var bad []string
	if !regexp.MustCompile(`(?m)^blank_issues_enabled:\s*false\s*$`).MatchString(content) {
		bad = append(bad, "blank issues not disabled")
	}
	if !strings.Contains(content, "SECURITY.md") {
		bad = append(bad, "no link to SECURITY.md")
	}
	return bad
}

func TestIssueTemplateFixtures(t *testing.T) {
	const form = "name: Fehler\ndescription: x\nbody:\n  - type: markdown\n    attributes:\n      value: Keine Mitgliederdaten, Passwörter.\n"
	forms := []struct {
		name, in string
		bad      int
	}{
		{"good", form, 0},
		{"no name", strings.Replace(form, "name: Fehler\n", "", 1), 1},
		{"indented description only", strings.Replace(form, "description: x\n", "", 1) + "  description: y\n", 1},
		{"no body", strings.Replace(form, "body:", "fields:", 1), 1},
		{"no warning", strings.Replace(form, "Keine Mitgliederdaten, Passwörter.", "Danke!", 1), 2},
	}
	for _, tc := range forms {
		t.Run(tc.name, func(t *testing.T) {
			if got := issueFormProblems(tc.in); len(got) != tc.bad {
				t.Errorf("problems = %q, want %d", got, tc.bad)
			}
		})
	}
	const config = "blank_issues_enabled: false\ncontact_links:\n  - url: https://github.com/vereinos/vereinos/blob/main/SECURITY.md\n"
	configs := []struct {
		name, in string
		bad      int
	}{
		{"good", config, 0},
		{"blank issues on", strings.Replace(config, "false", "true", 1), 1},
		{"no security link", strings.Replace(config, "SECURITY.md", "README.md", 1), 1},
	}
	for _, tc := range configs {
		t.Run("config "+tc.name, func(t *testing.T) {
			if got := issueConfigProblems(tc.in); len(got) != tc.bad {
				t.Errorf("problems = %q, want %d", got, tc.bad)
			}
		})
	}
}

// TestIssueTemplates checks the real issue forms.
func TestIssueTemplates(t *testing.T) {
	dir := filepath.Join("..", ".github", "ISSUE_TEMPLATE")
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	forms := 0
	for _, f := range files {
		if filepath.Base(f) == "config.yml" {
			continue
		}
		forms++
		for _, b := range issueFormProblems(read(t, f)) {
			t.Errorf("%s: %s", f, b)
		}
	}
	if forms < 2 {
		t.Errorf("found %d issue forms, want at least 2 (fehler, wunsch)", forms)
	}
	for _, b := range issueConfigProblems(read(t, filepath.Join(dir, "config.yml"))) {
		t.Errorf("config.yml: %s", b)
	}
}
