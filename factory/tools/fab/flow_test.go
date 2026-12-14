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
		asFab+"=1", "VOS_FAB="+self, "VOS_SCAN_PRIVATE=",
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
		if err := os.WriteFile(filepath.Join(root, "factory/scan-private.txt"), []byte("erika beispiel\nnebelhorn-lab\njürgenhof\n"), 0o644); err != nil {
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
	toolCode := func(t *testing.T, dir, name string, args ...string) int {
		t.Helper()
		cmd := exec.Command("sh", append([]string{filepath.Join(tools, name)}, args...)...)
		cmd.Dir = dir
		cmd.Env = env
		err := cmd.Run()
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0
	}
	withRemote := func(t *testing.T, root string) string {
		remote := filepath.Join(t.TempDir(), "remote.git")
		git(t, env, root, "init", "-q", "--bare", remote)
		git(t, env, root, "remote", "add", "origin", remote)
		git(t, env, root, "push", "-q", "-u", "origin", "main")
		return remote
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
		// An empty list is no list.
		if err := os.WriteFile(filepath.Join(root, "factory/scan-private.txt"), []byte("# leer\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := toolCode(t, root, "archive", id); code != 2 {
			t.Errorf("archive with empty list: exit %d", code)
		}
		if code := toolCode(t, root, "merge-job", id); code != 2 {
			t.Errorf("merge-job with empty list: exit %d", code)
		}
	})

	// A private term the branch brings stops the merge before anything is
	// merged: in a factory file (full scan) and in code (private terms only).
	for _, tc := range []struct{ name, file, content string }{
		{"private term in a factory file of the branch", "factory/notiz.md", "Gesprochen mit Erika Beispiel\n"},
		{"private term in code of the branch", "feature/x.go", "// ERIKA BEISPIEL fragen\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setup(t)
			id, wt := newJob(t, root)
			p := filepath.Join(wt, tc.file)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "note")
			head := git(t, env, root, "rev-parse", "HEAD")
			tool(t, root, false, "merge-job", id, "--push")
			if git(t, env, root, "rev-parse", "HEAD") != head {
				t.Error("main moved")
			}
			job := boardJob(t, root, id)
			if job["status"] != "needs-human" || !strings.Contains(job["note"].(string), "Privates") {
				t.Errorf("board job = %v", job)
			}
		})
	}

	// What a merge and a push publish is the history of the branch, not
	// only its end state.
	for _, tc := range []struct {
		name    string
		commits func(t *testing.T, wt string)
	}{
		{"private term in an intermediate commit", func(t *testing.T, wt string) {
			write(t, filepath.Join(wt, "feature/notes.txt"), "getestet auf nebelhorn-lab\n")
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "add notes")
			write(t, filepath.Join(wt, "feature/notes.txt"), "getestet auf der Test-VM\n")
			git(t, env, wt, "commit", "-q", "-am", "neutral wording")
		}},
		{"private term in a commit message", func(t *testing.T, wt string) {
			write(t, filepath.Join(wt, "feature/notes.txt"), "harmlos\n")
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "Add notes (tested on Nebelhorn-Lab)")
		}},
		{"private term in a binary file, deleted later", func(t *testing.T, wt string) {
			write(t, filepath.Join(wt, "feature/data.bin"), "x\x00y nebelhorn-lab\n")
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "add fixture")
			git(t, env, wt, "rm", "-q", "feature/data.bin")
			git(t, env, wt, "commit", "-q", "-m", "drop fixture")
		}},
		{"private term with umlaut in a file name, renamed later", func(t *testing.T, wt string) {
			write(t, filepath.Join(wt, "docs/setup-jürgenhof.md"), "harmlos\n")
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "add setup page")
			git(t, env, wt, "mv", "docs/setup-jürgenhof.md", "docs/setup.md")
			git(t, env, wt, "commit", "-q", "-m", "rename setup page")
		}},
		{"private term in the committer", func(t *testing.T, wt string) {
			write(t, filepath.Join(wt, "feature/notes.txt"), "harmlos\n")
			git(t, env, wt, "add", ".")
			git(t, append(append([]string(nil), env...), "GIT_COMMITTER_EMAIL=me@nebelhorn-lab.example"), wt, "commit", "-q", "-m", "add notes")
		}},
		{"private term only in a conflict resolution", func(t *testing.T, wt string) {
			b := filepath.Join(wt, "feature/b.txt")
			write(t, b, "a\n")
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "add b")
			for _, side := range []string{"side1", "side2"} {
				git(t, env, wt, "branch", side)
			}
			// Two side branches change b.txt; each merge conflicts. The first
			// resolution brings the term in, the second takes it out again.
			job := git(t, env, wt, "symbolic-ref", "--short", "HEAD")
			for i, side := range []string{"side1", "side2"} {
				git(t, env, wt, "switch", "-q", side)
				write(t, b, side+"\n")
				git(t, env, wt, "commit", "-q", "-am", "change b on "+side)
				git(t, env, wt, "switch", "-q", job)
				if i == 0 {
					write(t, b, "job\n")
					git(t, env, wt, "commit", "-q", "-am", "change b on the job")
				}
				cmd := exec.Command("git", "merge", "-q", side)
				cmd.Dir, cmd.Env = wt, env
				if err := cmd.Run(); err == nil {
					t.Fatalf("merge of %s did not conflict", side)
				}
				resolved := []string{"nebelhorn-lab\n", "sauber\n"}[i]
				write(t, b, resolved)
				git(t, env, wt, "add", ".")
				git(t, env, wt, "commit", "-q", "--no-edit")
				git(t, env, wt, "branch", "-q", "-D", side)
			}
		}},
		{"private term in a file name", func(t *testing.T, wt string) {
			write(t, filepath.Join(wt, "docs/setup-nebelhorn-lab.md"), "harmlos\n")
			git(t, env, wt, "add", ".")
			git(t, env, wt, "commit", "-q", "-m", "add setup page")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := setup(t)
			remote := withRemote(t, root)
			id, wt := newJob(t, root)
			tc.commits(t, wt)
			head := git(t, env, root, "rev-parse", "HEAD")
			cmd := exec.Command("sh", filepath.Join(tools, "merge-job"), id, "--push")
			cmd.Dir, cmd.Env = root, env
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("merge-job passed:\n%s", out)
			}
			if !strings.Contains(string(out), "nie umschreiben") {
				t.Errorf("no hint how to clean the history:\n%s", out)
			}
			if git(t, env, root, "rev-parse", "HEAD") != head || git(t, env, remote, "rev-parse", "main") != head {
				t.Error("main moved or was pushed")
			}
			if job := boardJob(t, root, id); job["status"] != "needs-human" || !strings.Contains(job["note"].(string), "Geschichte") {
				t.Errorf("board job = %v", job)
			}
			if entries, _ := os.ReadDir(filepath.Join(root, ".cache")); len(entries) != 0 {
				t.Errorf("temporary files left: %v", entries)
			}
		})
	}

	// The caller's VOS_SCAN_PRIVATE does not replace the list of ROOT.
	t.Run("caller's private list is ignored", func(t *testing.T) {
		root := setup(t)
		decoy := filepath.Join(t.TempDir(), "decoy.txt")
		write(t, decoy, "nichts-passendes\n")
		id, wt := newJob(t, root)
		write(t, filepath.Join(wt, "factory/notiz.md"), "Gesprochen mit Erika Beispiel\n")
		git(t, env, wt, "add", ".")
		git(t, env, wt, "commit", "-q", "-m", "note")
		head := git(t, env, root, "rev-parse", "HEAD")
		cmd := exec.Command("sh", filepath.Join(tools, "merge-job"), id)
		cmd.Dir = root
		cmd.Env = append(append([]string(nil), env...), "VOS_SCAN_PRIVATE="+decoy)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("merge-job passed with the caller's list:\n%s", out)
		}
		if git(t, env, root, "rev-parse", "HEAD") != head {
			t.Error("main moved")
		}
	})

	t.Run("new-job stops on a backlog error", func(t *testing.T) {
		root := setup(t)
		backlog := filepath.Join(root, "factory/backlog.md")
		if err := os.Remove(backlog); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(backlog, 0o755); err != nil {
			t.Fatal(err)
		}
		tool(t, root, false, "new-job", "CSV-Export für Mitglieder", "--match", "als CSV")
		if br := git(t, env, root, "branch", "--list", "factory/*"); br != "" {
			t.Errorf("branch left: %s", br)
		}
		if _, err := os.Stat(filepath.Join(root, "factory/board.json")); !os.IsNotExist(err) {
			t.Error("board entry written although the backlog failed")
		}
	})

	// A clean file with an umlaut in its name is scanned and merged, not
	// refused because git quoted its name.
	t.Run("umlaut file name in the end state", func(t *testing.T) {
		root := setup(t)
		id, wt := newJob(t, root)
		write(t, filepath.Join(wt, "docs/Übersicht.md"), "harmlos\n")
		git(t, env, wt, "add", ".")
		git(t, env, wt, "commit", "-q", "-m", "add overview")
		tool(t, root, true, "merge-job", id)
	})

	t.Run("push", func(t *testing.T) {
		root := setup(t)
		remote := withRemote(t, root)
		id, _ := newJob(t, root)
		tool(t, root, true, "merge-job", id, "--push")
		if got, want := git(t, env, remote, "rev-parse", "main"), git(t, env, root, "rev-parse", "HEAD"); got != want {
			t.Errorf("remote main %s, local %s", got, want)
		}
	})

	t.Run("private term in the backlog of main", func(t *testing.T) {
		root := setup(t)
		id, _ := newJob(t, root)
		f, err := os.OpenFile(filepath.Join(root, "factory/backlog.md"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString("- [ ] Rückfrage an Erika Beispiel\n")
		f.Close()
		head := git(t, env, root, "rev-parse", "HEAD")
		tool(t, root, false, "merge-job", id)
		if git(t, env, root, "rev-parse", "HEAD") != head {
			t.Error("main moved")
		}
	})

	t.Run("new-job cleans up when it stops", func(t *testing.T) {
		root := setup(t)
		if err := os.WriteFile(filepath.Join(root, "factory/board.json"), []byte("{kaputt"), 0o644); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(filepath.Join(root, "factory/backlog.md"))
		tool(t, root, false, "new-job", "CSV-Export für Mitglieder", "--match", "als CSV")
		after, _ := os.ReadFile(filepath.Join(root, "factory/backlog.md"))
		if string(after) != string(before) {
			t.Errorf("backlog not restored:\n%s", after)
		}
		if wts := git(t, env, root, "worktree", "list"); strings.Count(wts, "\n") != 0 {
			t.Errorf("worktree left: %s", wts)
		}
		if br := git(t, env, root, "branch", "--list", "factory/*"); br != "" {
			t.Errorf("branch left: %s", br)
		}
		if entries, _ := os.ReadDir(filepath.Join(root, "factory/jobs")); len(entries) != 0 {
			t.Errorf("job folder left: %v", entries)
		}
	})

	t.Run("archive dry run passes errors on", func(t *testing.T) {
		root := setup(t)
		id, _ := newJob(t, root)
		if code := toolCode(t, root, "archive", id, "--dry-run"); code != 0 {
			t.Errorf("dry run with findings: exit %d", code)
		}
		if err := os.WriteFile(filepath.Join(root, "factory/scan-allow.txt"), []byte("email a@corp.de\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := toolCode(t, root, "archive", id, "--dry-run"); code != 2 {
			t.Errorf("dry run with an invalid allow list: exit %d", code)
		}
	})

	t.Run("merge-job finishes after a failure behind the merge", func(t *testing.T) {
		root := setup(t)
		id, _ := newJob(t, root)
		backlog := filepath.Join(root, "factory/backlog.md")
		data, _ := os.ReadFile(backlog)
		// Without the heading the review line cannot be written: the run stops after the merge.
		if err := os.WriteFile(backlog, []byte(strings.Replace(string(data), "## Nachträglich prüfen\n\n", "", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		tool(t, root, false, "merge-job", id, "--review", "Zugang")
		job := boardJob(t, root, id)
		if job["status"] != "needs-human" || job["merge_commit"] == nil || !strings.HasPrefix(job["note"].(string), "gemergt (") {
			t.Fatalf("after the failure: %v", job)
		}
		data, _ = os.ReadFile(backlog)
		if err := os.WriteFile(backlog, []byte(strings.Replace(string(data), "## Stapel 1", "## Nachträglich prüfen\n\n## Stapel 1", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		tool(t, root, true, "merge-job", id, "--review", "Zugang")
		tool(t, root, true, "merge-job", id, "--review", "Zugang")
		job = boardJob(t, root, id)
		if job["status"] != "merged" || job["note"] != "" {
			t.Errorf("after the second run: %v", job)
		}
		data, _ = os.ReadFile(backlog)
		if n := strings.Count(string(data), "– Zugang"); n != 1 {
			t.Errorf("%d review lines:\n%s", n, data)
		}
		if _, err := os.Stat(filepath.Join(root, ".worktrees", id)); !os.IsNotExist(err) {
			t.Error("worktree still there")
		}
		if st := git(t, env, root, "status", "--porcelain"); st != "" {
			t.Errorf("main not clean: %q", st)
		}
		if subj := git(t, env, root, "log", "-1", "--format=%s"); subj != "Backlog: CSV-Export für Mitglieder merged" {
			t.Errorf("last subject %q", subj)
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

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
