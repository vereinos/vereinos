package packaging

import (
	"path/filepath"
	"regexp"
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

// The check loads the history for the published module digests and
// fails without it (core/internal/capability, scripts/check).
func TestCheckWorkflowHistory(t *testing.T) {
	c := read(t, filepath.Join("..", ".github", "workflows", "check.yml"))
	for _, want := range []string{"git fetch -q --filter=blob:none --unshallow origin", `VOS_REQUIRE_GIT_HISTORY: "1"`} {
		if !strings.Contains(c, want) {
			t.Errorf("check.yml lacks %q", want)
		}
	}
	if strings.Index(c, "--unshallow") > strings.Index(c, "run: ./scripts/ci") {
		t.Error("check.yml loads the history after scripts/ci")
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
