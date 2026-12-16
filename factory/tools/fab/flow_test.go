package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// With this variable set, the test binary is fab itself: the shell tools
// get it as VOS_FAB, so the flow tests need neither Go nor Docker at run
// time (scripts/check runs the binary on the host, like TestReleaseSign).
const asFab = "VOS_FAB_TEST_AS_FAB"

func TestMain(m *testing.M) {
	if os.Getenv(asFab) == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// fixture is a temporary repository with the factory tools of this
// checkout. With a remote (newPRFixture) it also has a bare repository as
// remote "github" and a fake gh first in PATH.
type fixture struct {
	t      *testing.T
	tools  string
	env    []string
	root   string
	remote string // bare repository, "" without remote
	gh     string // state folder of the fake gh
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	for _, tool := range []string{"git", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s fehlt", tool)
		}
	}
	tools, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	f := &fixture{t: t, tools: tools}
	f.env = append(os.Environ(),
		asFab+"=1", "VOS_FAB="+self, "VOS_SCAN_PRIVATE=",
		"HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org",
		// Never the caller's GitHub login or settings of the PR flow.
		"GH_TOKEN=", "GITHUB_TOKEN=", "GH_CONFIG_DIR="+filepath.Join(home, "gh-config"),
		"VOS_PR_REMOTE=", "VOS_PR_REPO=", "VOS_PR_CHECK=", "VOS_PR_POLL=0", "VOS_PR_WAIT=0",
	)
	f.root = filepath.Join(t.TempDir(), "repo")
	for name, content := range map[string]string{
		".gitignore":             "/.cache/\n/.worktrees/\n/factory/jobs/\n/factory/scan-private.txt\n",
		"scripts/check":          "#!/bin/sh\nexit 0\n",
		"factory/backlog.md":     "# Backlog\n\n## Nachträglich prüfen\n\n## Stapel 1\n\n- [ ] Mitglieder als CSV exportieren\n- [ ] Etwas anderes\n",
		"factory/stand.md":       "# Stand\n\nAlles ruhig.\n",
		"factory/scan-allow.txt": "# keine Ausnahmen\n",
	} {
		p := filepath.Join(f.root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.git(f.root, "init", "-q", "-b", "main")
	f.git(f.root, "add", ".")
	f.git(f.root, "commit", "-q", "-m", "start")
	write(t, filepath.Join(f.root, "factory/scan-private.txt"), "erika beispiel\nnebelhorn-lab\njürgenhof\n")
	return f
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	return git(f.t, f.env, dir, args...)
}

// run calls a tool and returns its exit code and combined output.
func (f *fixture) run(dir, name string, args ...string) (int, string) {
	f.t.Helper()
	cmd := exec.Command("sh", append([]string{filepath.Join(f.tools, name)}, args...)...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), string(out)
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return 0, string(out)
}

// tool calls a tool, wants the exit code and returns its standard output.
func (f *fixture) tool(dir string, wantOK bool, name string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command("sh", append([]string{filepath.Join(f.tools, name)}, args...)...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.Output()
	if (err == nil) != wantOK {
		stderr := ""
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			stderr = string(ee.Stderr)
		}
		f.t.Fatalf("%s %v: err = %v, want ok %v\n%s%s", name, args, err, wantOK, out, stderr)
	}
	return strings.TrimSpace(string(out))
}

// newJob makes a job with one commit and reports in its folder.
func (f *fixture) newJob() (id, wt string) {
	t := f.t
	t.Helper()
	id = f.tool(f.root, true, "new-job", "CSV-Export für Mitglieder", "--match", "als CSV")
	if !strings.HasPrefix(id, "csv-export-fuer-mitglieder-") {
		t.Fatalf("id = %q", id)
	}
	wt = filepath.Join(f.root, ".worktrees", id)
	write(t, filepath.Join(wt, "feature/csv.txt"), "csv\n")
	f.git(wt, "add", ".")
	f.git(wt, "commit", "-q", "-m", "add csv export")
	jobDir := filepath.Join(f.root, "factory/jobs", id)
	for name, content := range map[string]string{
		"spec.md":          "Spec, Rückfragen an user@corp.de und Erika Beispiel\n",
		"build.md":         "Build fertig\n",
		"review-code-1.md": "Urteil: ÄNDERUNGEN\n",
		"review-code-2.md": "Urteil: OK\n",
		"shot.png":         "png",
	} {
		write(t, filepath.Join(jobDir, name), content)
	}
	return id, wt
}

// TestToolsFlow plays new-job, set-status and archive in a temporary Git
// repository; merge-job and land are in TestPRFlow.
func TestToolsFlow(t *testing.T) {
	t.Run("set-status from the worktree", func(t *testing.T) {
		f := newFixture(t)
		id, wt := f.newJob()
		// set-status from inside the worktree finds ROOT by itself.
		f.tool(wt, true, "set-status", id, "approve", "round=2", "reviews.code=ok")
		if job := boardJob(t, f.root, id); job["status"] != "approve" || job["round"] != float64(2) {
			t.Errorf("board job = %v", job)
		}
		backlog, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md"))
		if !strings.Contains(string(backlog), "- [~] Mitglieder als CSV exportieren (job "+id+")") {
			t.Errorf("backlog line not marked:\n%s", backlog)
		}
	})

	t.Run("not on main", func(t *testing.T) {
		f := newFixture(t)
		f.git(f.root, "switch", "-q", "-c", "other")
		f.tool(f.root, false, "new-job", "Etwas")
	})

	t.Run("archive needs the private list", func(t *testing.T) {
		f := newFixture(t)
		id, _ := f.newJob()
		if err := os.Remove(filepath.Join(f.root, "factory/scan-private.txt")); err != nil {
			t.Fatal(err)
		}
		f.tool(f.root, false, "archive", id)
		f.tool(f.root, false, "merge-job", id)
		if st := f.git(f.root, "status", "--porcelain"); strings.Contains(st, "factory/jobs") {
			t.Errorf("job files staged: %q", st)
		}
		// An empty list is no list.
		write(t, filepath.Join(f.root, "factory/scan-private.txt"), "# leer\n")
		for _, name := range []string{"archive", "merge-job"} {
			if code, out := f.run(f.root, name, id); code != 2 {
				t.Errorf("%s with empty list: exit %d\n%s", name, code, out)
			}
		}
	})

	t.Run("archive into a worktree", func(t *testing.T) {
		f := newFixture(t)
		id, wt := f.newJob()
		f.tool(f.root, true, "set-status", id, "approve")
		f.tool(f.root, true, "archive", id, "--into", ".worktrees/"+id)
		staged := f.git(wt, "diff", "--cached", "--name-only")
		for _, want := range []string{"factory/board.json", "factory/jobs/" + id + "/spec.md", "factory/jobs/" + id + "/review-code-2.md"} {
			if !strings.Contains(staged, want) {
				t.Errorf("%s not staged in the worktree:\n%s", want, staged)
			}
		}
		if strings.Contains(staged, "review-code-1.md") || strings.Contains(staged, "shot.png") {
			t.Errorf("older round or image staged:\n%s", staged)
		}
		spec := f.git(wt, "show", ":factory/jobs/"+id+"/spec.md")
		if strings.Contains(spec, "corp.de") || !strings.Contains(spec, Placeholder) {
			t.Errorf("copy not redacted: %q", spec)
		}
		orig, _ := os.ReadFile(filepath.Join(f.root, "factory/jobs", id, "spec.md"))
		if !strings.Contains(string(orig), "corp.de") {
			t.Error("original redacted, want only the copy")
		}
		if st := f.git(f.root, "status", "--porcelain"); strings.Contains(st, "factory/jobs") {
			t.Errorf("job files staged in ROOT: %q", st)
		}
		for _, bad := range [][]string{{id, "--into"}, {"--all", "--into", ".worktrees/" + id}, {id, "--into", "/tmp"}, {id, "--into", "../x"}} {
			if code, _ := f.run(f.root, "archive", bad...); code != 2 {
				t.Errorf("archive %v: exit %d, want 2", bad, code)
			}
		}
	})

	t.Run("new-job stops on a backlog error", func(t *testing.T) {
		f := newFixture(t)
		backlog := filepath.Join(f.root, "factory/backlog.md")
		if err := os.Remove(backlog); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(backlog, 0o755); err != nil {
			t.Fatal(err)
		}
		f.tool(f.root, false, "new-job", "CSV-Export für Mitglieder", "--match", "als CSV")
		if br := f.git(f.root, "branch", "--list", "factory/*"); br != "" {
			t.Errorf("branch left: %s", br)
		}
		if _, err := os.Stat(filepath.Join(f.root, "factory/board.json")); !os.IsNotExist(err) {
			t.Error("board entry written although the backlog failed")
		}
	})

	t.Run("new-job cleans up when it stops", func(t *testing.T) {
		f := newFixture(t)
		write(t, filepath.Join(f.root, "factory/board.json"), "{kaputt")
		before, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md"))
		f.tool(f.root, false, "new-job", "CSV-Export für Mitglieder", "--match", "als CSV")
		after, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md"))
		if string(after) != string(before) {
			t.Errorf("backlog not restored:\n%s", after)
		}
		if wts := f.git(f.root, "worktree", "list"); strings.Count(wts, "\n") != 0 {
			t.Errorf("worktree left: %s", wts)
		}
		if br := f.git(f.root, "branch", "--list", "factory/*"); br != "" {
			t.Errorf("branch left: %s", br)
		}
		if entries, _ := os.ReadDir(filepath.Join(f.root, "factory/jobs")); len(entries) != 0 {
			t.Errorf("job folder left: %v", entries)
		}
	})

	t.Run("archive dry run passes errors on", func(t *testing.T) {
		f := newFixture(t)
		id, _ := f.newJob()
		if code, out := f.run(f.root, "archive", id, "--dry-run"); code != 0 {
			t.Errorf("dry run with findings: exit %d\n%s", code, out)
		}
		write(t, filepath.Join(f.root, "factory/scan-allow.txt"), "email a@corp.de\n")
		if code, _ := f.run(f.root, "archive", id, "--dry-run"); code != 2 {
			t.Errorf("dry run with an invalid allow list: exit %d", code)
		}
	})
}

func git(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func boardJob(t *testing.T, root, id string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "factory/board.json"))
	if err != nil {
		t.Fatal(err)
	}
	return boardJobIn(t, data, id)
}

func boardJobIn(t *testing.T, data []byte, id string) map[string]any {
	t.Helper()
	var b struct{ Jobs []map[string]any }
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	for _, j := range b.Jobs {
		if j["id"] == id {
			return j
		}
	}
	t.Fatalf("job %s not on the board", id)
	return nil
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
