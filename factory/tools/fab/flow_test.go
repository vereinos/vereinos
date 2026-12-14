package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// With this variable set, the test binary is fab itself: the shell tools
// get it as VOS_FAB, so the flow test needs neither Go nor Docker at run
// time (scripts/check runs the binary on the host, like TestReleaseSign).
const asFab = "VOS_FAB_TEST_AS_FAB"

func TestMain(m *testing.M) {
	if os.Getenv(asFab) == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// TestToolsFlow plays new-job → commit in the worktree → set-status →
// merge-job in a temporary Git repository.
func TestToolsFlow(t *testing.T) {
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
	env := append(os.Environ(),
		asFab+"=1", "VOS_FAB="+self,
		"HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org",
	)

	setup := func(t *testing.T) string {
		root := filepath.Join(t.TempDir(), "repo")
		files := map[string]string{
			".gitignore":             "/.worktrees/\n/factory/jobs/\n/factory/scan-private.txt\n",
			"scripts/check":          "#!/bin/sh\nexit 0\n",
			"factory/backlog.md":     "# Backlog\n\n## Nachträglich prüfen\n\n## Stapel 1\n\n- [ ] Mitglieder als CSV exportieren\n- [ ] Etwas anderes\n",
			"factory/scan-allow.txt": "# keine Ausnahmen\n",
		}
		for name, content := range files {
			p := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		git(t, env, root, "init", "-q", "-b", "main")
		git(t, env, root, "add", ".")
		git(t, env, root, "commit", "-q", "-m", "start")
		if err := os.WriteFile(filepath.Join(root, "factory/scan-private.txt"), []byte("erika beispiel\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	tool := func(t *testing.T, dir string, wantOK bool, name string, args ...string) string {
		t.Helper()
		cmd := exec.Command("sh", append([]string{filepath.Join(tools, name)}, args...)...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.Output()
		if (err == nil) != wantOK {
			stderr := ""
			if ee, ok := err.(*exec.ExitError); ok {
				stderr = string(ee.Stderr)
			}
			t.Fatalf("%s %v: err = %v, want ok %v\n%s%s", name, args, err, wantOK, out, stderr)
		}
		return strings.TrimSpace(string(out))
	}
	newJob := func(t *testing.T, root string) (id, wt string) {
		id = tool(t, root, true, "new-job", "CSV-Export für Mitglieder", "--match", "als CSV")
		if !strings.HasPrefix(id, "csv-export-fuer-mitglieder-") {
			t.Fatalf("id = %q", id)
		}
		wt = filepath.Join(root, ".worktrees", id)
		if err := os.MkdirAll(filepath.Join(wt, "feature"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wt, "feature/csv.txt"), []byte("csv\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, env, wt, "add", ".")
		git(t, env, wt, "commit", "-q", "-m", "add csv export")
		jobDir := filepath.Join(root, "factory/jobs", id)
		for name, content := range map[string]string{
			"spec.md":          "Spec, Rückfragen an user@corp.de und Erika Beispiel\n",
			"build.md":         "Build fertig\n",
			"review-code-1.md": "Urteil: ÄNDERUNGEN\n",
			"review-code-2.md": "Urteil: OK\n",
			"shot.png":         "png",
		} {
			if err := os.WriteFile(filepath.Join(jobDir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return id, wt
	}

	t.Run("merge", func(t *testing.T) {
		root := setup(t)
		id, wt := newJob(t, root)
		// set-status from inside the worktree finds ROOT by itself.
		tool(t, wt, true, "set-status", id, "approve", "round=2", "reviews.code=ok", "reviews.security=ok")
		tool(t, root, true, "merge-job", id, "--review", "Nutzerdaten")

		parents := git(t, env, root, "log", "-1", "--format=%P", "HEAD~1")
		if len(strings.Fields(parents)) != 2 {
			t.Errorf("merge commit has parents %q, want --no-ff", parents)
		}
		if subj := git(t, env, root, "log", "-1", "--format=%s", "HEAD~1"); subj != "factory: CSV-Export für Mitglieder ("+id+")" {
			t.Errorf("merge subject %q", subj)
		}
		if subj := git(t, env, root, "log", "-1", "--format=%s"); subj != "Backlog: CSV-Export für Mitglieder merged" {
			t.Errorf("last subject %q", subj)
		}
		if _, err := os.Stat(wt); !os.IsNotExist(err) {
			t.Error("worktree still there")
		}
		if out := git(t, env, root, "branch", "--list", "factory/"+id); out != "" {
			t.Errorf("branch still there: %q", out)
		}
		job := boardJob(t, root, id)
		mergeCommit := git(t, env, root, "rev-parse", "--short", "HEAD~1")
		if job["status"] != "merged" || job["merge_commit"] != mergeCommit || job["decision"] != "merge" {
			t.Errorf("board job = %v, merge commit %s", job, mergeCommit)
		}
		backlog, _ := os.ReadFile(filepath.Join(root, "factory/backlog.md"))
		for _, want := range []string{
			"- [x] Mitglieder als CSV exportieren (job " + id + ")",
			"## Nachträglich prüfen\n\n- [ ] CSV-Export für Mitglieder – " + mergeCommit + " – Nutzerdaten\n",
			"- [ ] Etwas anderes",
		} {
			if !strings.Contains(string(backlog), want) {
				t.Errorf("backlog lacks %q:\n%s", want, backlog)
			}
		}
		tracked := git(t, env, root, "ls-files", "factory")
		for _, want := range []string{"factory/board.json", "factory/jobs/" + id + "/spec.md", "factory/jobs/" + id + "/build.md", "factory/jobs/" + id + "/review-code-2.md"} {
			if !strings.Contains(tracked, want) {
				t.Errorf("%s not in Git:\n%s", want, tracked)
			}
		}
		for _, notWant := range []string{"review-code-1.md", "shot.png", "scan-private.txt"} {
			if strings.Contains(tracked, notWant) {
				t.Errorf("%s in Git", notWant)
			}
		}
		spec := git(t, env, root, "show", "HEAD:factory/jobs/"+id+"/spec.md")
		if strings.Contains(spec, "corp.de") || strings.Contains(strings.ToLower(spec), "erika") || !strings.Contains(spec, Placeholder) {
			t.Errorf("archived spec not redacted: %q", spec)
		}
		if st := git(t, env, root, "status", "--porcelain"); st != "" {
			t.Errorf("main not clean after merge-job: %q", st)
		}
	})

	t.Run("dirty main", func(t *testing.T) {
		root := setup(t)
		id, _ := newJob(t, root)
		if err := os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		head := git(t, env, root, "rev-parse", "HEAD")
		tool(t, root, false, "merge-job", id)
		if git(t, env, root, "rev-parse", "HEAD") != head {
			t.Error("main moved")
		}
		job := boardJob(t, root, id)
		if job["status"] != "needs-human" || job["note"] != "main nicht sauber" {
			t.Errorf("board job = %v", job)
		}
		if _, err := os.Stat(filepath.Join(root, ".worktrees", id)); err != nil {
			t.Error("worktree removed although the merge stopped")
		}
	})

	t.Run("not on main", func(t *testing.T) {
		root := setup(t)
		git(t, env, root, "switch", "-q", "-c", "other")
		tool(t, root, false, "new-job", "Etwas")
	})

	t.Run("archive needs the private list", func(t *testing.T) {
		root := setup(t)
		id, _ := newJob(t, root)
		if err := os.Remove(filepath.Join(root, "factory/scan-private.txt")); err != nil {
			t.Fatal(err)
		}
		tool(t, root, false, "archive", id)
		tool(t, root, false, "merge-job", id)
		if st := git(t, env, root, "status", "--porcelain"); strings.Contains(st, "factory/jobs") {
			t.Errorf("job files staged: %q", st)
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
