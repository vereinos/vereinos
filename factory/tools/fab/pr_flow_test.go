package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeGH stands in for the GitHub CLI: state in files under $FAKE_GH,
// every call appended to $FAKE_GH/log. A file fail-<x> holding a part of
// the arguments makes the next matching call fail once. $FAKE_GH/prs has
// one pull request per line: number, state, branch, owner of the head
// repository, isCrossRepository, head (an open one of this repository
// reports the branch head in the bare repository, like GitHub). pr merge
// merges in the bare repository $FAKE_GH_REMOTE like GitHub would (a merge
// commit), and only the head it was given.
const fakeGH = `#!/bin/sh
set -eu
d=$FAKE_GH
printf '%s\n' "$*" >> "$d/log"
for f in "$d"/fail-*; do
  [ -f "$f" ] || continue
  case "$*" in *"$(cat "$f")"*) rm -f "$f"; echo "gh: simulated failure" >&2; exit 1 ;; esac
done
arg() {
  want=$1; shift
  while [ $# -gt 1 ]; do
    if [ "$1" = "$want" ]; then printf '%s' "$2"; return; fi
    shift
  done
}
case "$1 ${2:-}" in
  "auth status") exit "$(cat "$d/auth" 2>/dev/null || echo 0)" ;;
  "api "*)
    case $2 in
      */rules/branches/main) cat "$d/rules.json" ;;
      */check-runs)
        cat "$d/checkruns.json"
        [ ! -f "$d/checkruns-later.json" ] || mv "$d/checkruns-later.json" "$d/checkruns.json" ;;
      */statuses*)
        if [ -f "$d/statuses-broken" ]; then echo "gh: HTTP 502" >&2; exit 1; fi
        cat "$d/statuses.json" 2>/dev/null || echo '[]' ;;
      *) echo "gh: unknown api $2" >&2; exit 1 ;;
    esac ;;
  "pr list")
    head=$(arg --head "$@")
    printf '['
    sep=''
    if [ -f "$d/prs" ]; then
      while read -r n state br owner cross oid; do
        [ "$br" = "$head" ] || continue
        if [ "$state" = OPEN ] && [ "$cross" = false ]; then
          oid=$(git -C "$FAKE_GH_REMOTE" rev-parse "refs/heads/$br" 2>/dev/null || echo "$oid")
        fi
        printf '%s{"number":%s,"state":"%s","headRefOid":"%s","isCrossRepository":%s,"headRepositoryOwner":{"login":"%s"}}' "$sep" "$n" "$state" "$oid" "$cross" "$owner"
        sep=','
      done < "$d/prs"
    fi
    printf ']\n' ;;
  "pr create")
    head=$(arg --head "$@")
    n=1
    [ ! -f "$d/prs" ] || n=$(($(wc -l < "$d/prs") + 1))
    echo "$n OPEN $head vereinos-test false $(git -C "$FAKE_GH_REMOTE" rev-parse "refs/heads/$head")" >> "$d/prs"
    echo "https://github.com/$(arg --repo "$@")/pull/$n" ;;
  "pr merge")
    n=$3
    if [ -f "$d/merge-refused" ]; then echo "gh: refused" >&2; exit 1; fi
    sha=$(arg --match-head-commit "$@")
    br=$(awk -v n="$n" '$1 == n { print $3 }' "$d/prs")
    [ "$(git -C "$FAKE_GH_REMOTE" rev-parse "refs/heads/$br")" = "$sha" ] || { echo "gh: head moved" >&2; exit 1; }
    tmp=$(mktemp -d "$d/merge.XXXXXX")
    git clone -q -b main "$FAKE_GH_REMOTE" "$tmp/c"
    git -C "$tmp/c" merge -q --no-ff "origin/$br" -m "$(arg --subject "$@")" -m "$(arg --body "$@")"
    git -C "$tmp/c" push -q origin main
    rm -rf "$tmp"
    awk -v n="$n" -v s="$sha" '$1 == n { $2 = "MERGED"; $6 = s } { print }' "$d/prs" > "$d/prs.new"
    mv "$d/prs.new" "$d/prs"
    if [ -f "$d/merge-then-fail" ]; then rm -f "$d/merge-then-fail"; echo "gh: connection lost" >&2; exit 1; fi ;;
  *) echo "gh: unknown command $*" >&2; exit 1 ;;
esac
`

// rejectDelete refuses the deletion of a branch once, when $FAKE_GH/reject-delete exists.
const rejectDelete = `#!/bin/sh
while read -r old new ref; do
  case $new in
    0000000000000000000000000000000000000000)
      if [ -f "$FAKE_GH/reject-delete" ]; then rm -f "$FAKE_GH/reject-delete"; echo "deletion refused" >&2; exit 1; fi ;;
  esac
done
exit 0
`

const (
	runsGreen   = `{"total_count":1,"check_runs":[{"id":1,"name":"check","status":"completed","conclusion":"success"}]}`
	runsRed     = `{"total_count":1,"check_runs":[{"id":1,"name":"check","status":"completed","conclusion":"failure"}]}`
	runsRunning = `{"total_count":1,"check_runs":[{"id":1,"name":"check","status":"in_progress","conclusion":null}]}`
	rulesCheck  = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"check"}]}}]`
	testRepo    = "vereinos-test/vereinos"
	// Long enough for git to see a rename when the file moves.
	toolContent = "#!/bin/sh\necho one\necho two\necho three\necho four\n"
)

// newPRFixture adds the bare repository <tmp>/vereinos-test/vereinos.git as
// remote "github" and the fake gh to a fixture. The required check
// "check" comes from the rule and is green.
func newPRFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	base := t.TempDir()
	f.remote = filepath.Join(base, "vereinos-test", "vereinos.git")
	f.git(f.root, "init", "-q", "--bare", "-b", "main", f.remote)
	if err := os.WriteFile(filepath.Join(f.remote, "hooks", "pre-receive"), []byte(rejectDelete), 0o755); err != nil {
		t.Fatal(err)
	}
	f.git(f.root, "remote", "add", "github", f.remote)
	f.git(f.root, "push", "-q", "github", "main")
	f.git(f.root, "fetch", "-q", "github")
	f.gh = filepath.Join(base, "gh")
	bin := filepath.Join(base, "bin")
	write(t, filepath.Join(bin, "gh"), fakeGH)
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.env = append(f.env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_GH="+f.gh, "FAKE_GH_REMOTE="+f.remote)
	f.state("rules.json", rulesCheck)
	f.state("checkruns.json", runsGreen)
	return f
}

// state writes a file of the fake gh.
func (f *fixture) state(name, content string) { write(f.t, filepath.Join(f.gh, name), content) }

func (f *fixture) ghLog() string {
	data, _ := os.ReadFile(filepath.Join(f.gh, "log"))
	return string(data)
}

// remoteHas tells whether the bare repository has the branch.
func (f *fixture) remoteHas(branch string) bool {
	cmd := exec.Command("git", "-C", f.remote, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	cmd.Env = f.env
	return cmd.Run() == nil
}

// mergeInRemote merges a branch into main of the bare repository, as a
// human does in the browser.
func (f *fixture) mergeInRemote(branch string) {
	clone := filepath.Join(f.t.TempDir(), "c")
	f.git(f.root, "clone", "-q", "-b", "main", f.remote, clone)
	f.git(clone, "merge", "-q", "--no-ff", "origin/"+branch, "-m", "Merge pull request #1")
	f.git(clone, "push", "-q", "origin", "main")
}

// approved makes a job ready to merge.
func (f *fixture) approved() (id, wt string) {
	id, wt = f.newJob()
	f.tool(wt, true, "set-status", id, "approve", "round=2", "reviews.code=ok", "reviews.security=ok")
	return id, wt
}

// assertMerged checks the end state of a merged job (acceptance 1).
func (f *fixture) assertMerged(id, review string) {
	t := f.t
	t.Helper()
	root := f.root
	if local, remote := f.git(root, "rev-parse", "HEAD"), f.git(f.remote, "rev-parse", "main"); local != remote {
		t.Fatalf("local main %s, remote main %s: want a fast-forward", local, remote)
	}
	if parents := strings.Fields(f.git(root, "log", "-1", "--format=%P")); len(parents) != 2 {
		t.Fatalf("main is no merge commit: parents %v", parents)
	}
	if subj := f.git(root, "log", "-1", "--format=%s"); subj != "factory: CSV-Export für Mitglieder ("+id+")" {
		t.Errorf("merge subject %q", subj)
	}
	if subj := f.git(root, "log", "-1", "--format=%s", "HEAD^2"); subj != "factory: wrap up "+id {
		t.Errorf("branch head %q, want the wrap-up commit", subj)
	}
	head := f.git(root, "rev-parse", "HEAD^2")
	if !strings.Contains(f.ghLog(), " --repo "+testRepo+" --merge --match-head-commit "+head+" ") {
		t.Errorf("no merge of the checked head %s:\n%s", head, f.ghLog())
	}
	if n := strings.Count(f.ghLog(), "--head factory/"+id+" --title"); n != 1 {
		t.Errorf("%d pull requests created", n)
	}
	assertNoForbiddenGH(t, f.ghLog())

	backlog := f.git(root, "show", "HEAD:factory/backlog.md")
	reviewed := f.git(root, "rev-parse", "--short", "HEAD^2^")
	for _, want := range []string{"- [x] Mitglieder als CSV exportieren (job " + id + ")", "] Etwas anderes"} {
		if !strings.Contains(backlog, want) {
			t.Errorf("backlog lacks %q:\n%s", want, backlog)
		}
	}
	if review != "" {
		line := "- [ ] CSV-Export für Mitglieder – " + reviewed + " – " + review
		if n := strings.Count(backlog, line); n != 1 {
			t.Errorf("%d review lines %q:\n%s", n, line, backlog)
		}
	}
	tracked := f.git(root, "ls-files", "factory")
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
	spec := f.git(root, "show", "HEAD:factory/jobs/"+id+"/spec.md")
	if strings.Contains(spec, "corp.de") || strings.Contains(strings.ToLower(spec), "erika") || !strings.Contains(spec, Placeholder) {
		t.Errorf("archived spec not redacted: %q", spec)
	}
	if job := boardJobIn(t, []byte(f.git(root, "show", "HEAD:factory/board.json")), id); job["status"] != "merged" || job["decision"] != "merge" {
		t.Errorf("board in the branch: %v", job)
	}
	job := boardJob(t, root, id)
	if mc := f.git(root, "rev-parse", "--short", "HEAD"); job["status"] != "merged" || job["merge_commit"] != mc || job["note"] != "" {
		t.Errorf("local board job = %v, merge commit %s", job, mc)
	}
	if _, err := os.Stat(filepath.Join(root, ".worktrees", id)); !os.IsNotExist(err) {
		t.Error("worktree still there")
	}
	if out := f.git(root, "branch", "--list", "factory/"+id); out != "" {
		t.Errorf("branch still there: %q", out)
	}
	if f.remoteHas("factory/" + id) {
		t.Error("branch still on the remote")
	}
	for _, l := range strings.Split(f.git(root, "status", "--porcelain"), "\n") {
		if l = strings.TrimSpace(l); l != "" && l != "M factory/board.json" {
			t.Errorf("main not clean: %q", l)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(root, ".cache")); len(entries) != 0 {
		t.Errorf("temporary files left: %v", entries)
	}
}

func assertNoForbiddenGH(t *testing.T, log string) {
	t.Helper()
	for _, bad := range []string{"--squash", "--rebase", "--auto", "--admin", "auth token"} {
		if strings.Contains(log, bad) {
			t.Errorf("gh called with %q:\n%s", bad, log)
		}
	}
}

var (
	noGHOnce sync.Once
	noGHPath string
	noGHErr  error
)

// pathWithoutGH is PATH with every program but gh, linked into one folder.
func pathWithoutGH(t *testing.T) string {
	noGHOnce.Do(func() {
		dir, err := os.MkdirTemp("", "vos-nogh-")
		if err != nil {
			noGHErr = err
			return
		}
		for _, p := range filepath.SplitList(os.Getenv("PATH")) {
			entries, _ := os.ReadDir(p)
			for _, e := range entries {
				if e.Name() == "gh" || e.Name() == "gh.exe" {
					continue
				}
				_ = os.Symlink(filepath.Join(p, e.Name()), filepath.Join(dir, e.Name()))
			}
		}
		noGHPath = dir
	})
	if noGHErr != nil {
		t.Fatal(noGHErr)
	}
	return noGHPath
}

// TestPRFlow plays merge-job and land against a local bare repository and
// a fake gh: GitHub is never contacted.
func TestPRFlow(t *testing.T) {
	t.Run("merge", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		code, out := f.run(f.root, "merge-job", id, "--review", "Nutzerdaten", "--closes", "7")
		if code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		f.assertMerged(id, "Nutzerdaten")
		if body := f.git(f.root, "log", "-1", "--format=%b"); !strings.Contains(body, "Closes #7") || !strings.Contains(body, "Factory job: "+id) {
			t.Errorf("merge body %q", body)
		}
		if strings.Contains(out, f.remote) || strings.Contains(out, f.root) {
			t.Errorf("output names a local path:\n%s", out)
		}
	})

	t.Run("check name from the rule, vos.prCheck first", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("rules.json", `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"ci"}]}}]`)
		// "ci" from the rule is red, "check" green: the configured name decides.
		f.state("checkruns.json", `{"check_runs":[{"id":1,"name":"check","status":"completed","conclusion":"success"},{"id":2,"name":"ci","status":"completed","conclusion":"failure"}]}`)
		f.git(f.root, "config", "vos.prCheck", "check")
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		f.assertMerged(id, "")

		g := newPRFixture(t)
		id, _ = g.approved()
		g.state("rules.json", `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"ci"}]}}]`)
		g.state("checkruns.json", `{"check_runs":[{"id":2,"name":"ci","status":"completed","conclusion":"success"}]}`)
		if code, out := g.run(g.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if !strings.Contains(g.ghLog(), "check_name=ci") {
			t.Errorf("rule name not asked for:\n%s", g.ghLog())
		}
	})

	t.Run("no required check", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("rules.json", `[{"type":"deletion"},{"type":"pull_request","parameters":{"required_approving_review_count":0}}]`)
		code, out := f.run(f.root, "merge-job", id)
		if code != 2 || !strings.Contains(out, "vos.prCheck") {
			t.Fatalf("exit %d, want 2 with a hint\n%s", code, out)
		}
		if strings.Contains(f.ghLog(), "pr merge") || f.remoteHas("factory/"+id) {
			t.Errorf("merged or pushed without a check name:\n%s", f.ghLog())
		}
	})

	t.Run("red check", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("checkruns.json", runsRed)
		if code, out := f.run(f.root, "merge-job", id); code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		if strings.Contains(f.ghLog(), "pr merge") {
			t.Error("merged on red")
		}
		if job := boardJob(t, f.root, id); job["status"] != "needs-human" || !strings.HasPrefix(job["note"].(string), "Check rot: check") {
			t.Errorf("board job = %v", job)
		}
	})

	t.Run("check still running, then green", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("checkruns.json", runsRunning)
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		if strings.Contains(f.ghLog(), "pr merge") {
			t.Error("merged while the check runs")
		}
		// Not merged yet: ROOT keeps the job open, so no other pull request
		// takes a [x] or a review line of it to main.
		if local, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md")); strings.Contains(string(local), "[x]") || strings.Contains(string(local), "Zugang") {
			t.Errorf("local backlog marked before the merge:\n%s", local)
		}
		f.state("checkruns.json", runsGreen)
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
			t.Fatalf("second run: exit %d\n%s", code, out)
		}
		f.assertMerged(id, "Zugang")
	})

	// check needs the parts of the CI, so GitHub creates its run only when
	// they are done; until then the answer has no run of that name.
	t.Run("waits for a check that does not exist yet", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("checkruns.json", `{"total_count":0,"check_runs":[]}`)
		f.state("checkruns-later.json", runsGreen)
		f.env = append(f.env, "VOS_PR_POLL=1", "VOS_PR_WAIT=60")
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if n := strings.Count(f.ghLog(), "/check-runs "); n < 2 {
			t.Errorf("asked %d times, want at least twice:\n%s", n, f.ghLog())
		}
		f.assertMerged(id, "Zugang")
	})

	t.Run("waits until VOS_PR_WAIT runs out", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("checkruns.json", runsRunning)
		f.env = append(f.env, "VOS_PR_POLL=1", "VOS_PR_WAIT=2")
		if code, out := f.run(f.root, "merge-job", id); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		if n := strings.Count(f.ghLog(), "/check-runs "); n < 2 {
			t.Errorf("asked %d times, want a poll every second for 2 s:\n%s", n, f.ghLog())
		}
	})

	// A private term stops everything before the first push.
	for _, tc := range []struct {
		name  string
		setup func(f *fixture, id, wt string) []string
	}{
		{"private term in a factory file", func(f *fixture, id, wt string) []string {
			write(f.t, filepath.Join(wt, "factory/notiz.md"), "Gesprochen mit Erika Beispiel\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "note")
			return nil
		}},
		{"private term in code", func(f *fixture, id, wt string) []string {
			write(f.t, filepath.Join(wt, "feature/x.go"), "// ERIKA BEISPIEL fragen\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "note")
			return nil
		}},
		{"private term in a commit", func(f *fixture, id, wt string) []string {
			write(f.t, filepath.Join(wt, "feature/notes.txt"), "getestet auf nebelhorn-lab\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "add notes")
			write(f.t, filepath.Join(wt, "feature/notes.txt"), "getestet auf der Test-VM\n")
			f.git(wt, "commit", "-q", "-am", "neutral wording")
			return nil
		}},
		{"private term in the issue of --closes", func(f *fixture, id, wt string) []string {
			return []string{"--closes", "Erika Beispiel"}
		}},
		{"private term in the backlog of main", func(f *fixture, id, wt string) []string {
			fh, err := os.OpenFile(filepath.Join(f.root, "factory/backlog.md"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				f.t.Fatal(err)
			}
			fh.WriteString("- [ ] Rückfrage an Erika Beispiel\n")
			fh.Close()
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPRFixture(t)
			id, wt := f.approved()
			args := append([]string{id}, tc.setup(f, id, wt)...)
			head := f.git(f.root, "rev-parse", "HEAD")
			if code, out := f.run(f.root, "merge-job", args...); code != 1 {
				t.Fatalf("exit %d, want 1\n%s", code, out)
			}
			if f.remoteHas("factory/" + id) {
				t.Error("branch pushed")
			}
			if strings.Contains(f.ghLog(), "pr create") {
				t.Error("pull request opened")
			}
			if f.git(f.root, "rev-parse", "HEAD") != head || f.git(f.remote, "rev-parse", "main") != head {
				t.Error("main moved")
			}
			if job := boardJob(t, f.root, id); job["status"] != "needs-human" || !strings.Contains(job["note"].(string), "Privates") {
				t.Errorf("board job = %v", job)
			}
		})
	}

	// What a push publishes is the history of the branch, not only its end state.
	for _, tc := range []struct {
		name    string
		commits func(f *fixture, wt string)
	}{
		{"history: private term in a commit message", func(f *fixture, wt string) {
			write(f.t, filepath.Join(wt, "feature/notes.txt"), "harmlos\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "Add notes (tested on Nebelhorn-Lab)")
		}},
		{"history: private term in a binary file, deleted later", func(f *fixture, wt string) {
			write(f.t, filepath.Join(wt, "feature/data.bin"), "x\x00y nebelhorn-lab\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "add fixture")
			f.git(wt, "rm", "-q", "feature/data.bin")
			f.git(wt, "commit", "-q", "-m", "drop fixture")
		}},
		{"history: private term with umlaut in a file name, renamed later", func(f *fixture, wt string) {
			write(f.t, filepath.Join(wt, "docs/setup-jürgenhof.md"), "harmlos\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "add setup page")
			f.git(wt, "mv", "docs/setup-jürgenhof.md", "docs/setup.md")
			f.git(wt, "commit", "-q", "-m", "rename setup page")
		}},
		{"history: private term in the committer", func(f *fixture, wt string) {
			write(f.t, filepath.Join(wt, "feature/notes.txt"), "harmlos\n")
			f.git(wt, "add", ".")
			git(f.t, append(append([]string(nil), f.env...), "GIT_COMMITTER_EMAIL=me@nebelhorn-lab.example"), wt, "commit", "-q", "-m", "add notes")
		}},
		{"history: private term only in a conflict resolution", func(f *fixture, wt string) {
			b := filepath.Join(wt, "feature/b.txt")
			write(f.t, b, "a\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "add b")
			for _, side := range []string{"side1", "side2"} {
				f.git(wt, "branch", side)
			}
			// Two side branches change b.txt; each merge conflicts. The first
			// resolution brings the term in, the second takes it out again.
			job := f.git(wt, "symbolic-ref", "--short", "HEAD")
			for i, side := range []string{"side1", "side2"} {
				f.git(wt, "switch", "-q", side)
				write(f.t, b, side+"\n")
				f.git(wt, "commit", "-q", "-am", "change b on "+side)
				f.git(wt, "switch", "-q", job)
				if i == 0 {
					write(f.t, b, "job\n")
					f.git(wt, "commit", "-q", "-am", "change b on the job")
				}
				cmd := exec.Command("git", "merge", "-q", side)
				cmd.Dir, cmd.Env = wt, f.env
				if err := cmd.Run(); err == nil {
					f.t.Fatalf("merge of %s did not conflict", side)
				}
				write(f.t, b, []string{"nebelhorn-lab\n", "sauber\n"}[i])
				f.git(wt, "add", ".")
				f.git(wt, "commit", "-q", "--no-edit")
				f.git(wt, "branch", "-q", "-D", side)
			}
		}},
		{"history: private term in a file name", func(f *fixture, wt string) {
			write(f.t, filepath.Join(wt, "docs/setup-nebelhorn-lab.md"), "harmlos\n")
			f.git(wt, "add", ".")
			f.git(wt, "commit", "-q", "-m", "add setup page")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPRFixture(t)
			id, wt := f.approved()
			tc.commits(f, wt)
			code, out := f.run(f.root, "merge-job", id)
			if code != 1 {
				t.Fatalf("exit %d, want 1\n%s", code, out)
			}
			if !strings.Contains(out, "nie umschreiben") {
				t.Errorf("no hint how to clean the history:\n%s", out)
			}
			if f.remoteHas("factory/" + id) {
				t.Error("branch pushed")
			}
			if job := boardJob(t, f.root, id); job["status"] != "needs-human" || !strings.Contains(job["note"].(string), "Geschichte") {
				t.Errorf("board job = %v", job)
			}
			if entries, _ := os.ReadDir(filepath.Join(f.root, ".cache")); len(entries) != 0 {
				t.Errorf("temporary files left: %v", entries)
			}
		})
	}

	t.Run("caller's private list is ignored", func(t *testing.T) {
		f := newPRFixture(t)
		decoy := filepath.Join(t.TempDir(), "decoy.txt")
		write(t, decoy, "nichts-passendes\n")
		id, wt := f.approved()
		write(t, filepath.Join(wt, "factory/notiz.md"), "Gesprochen mit Erika Beispiel\n")
		f.git(wt, "add", ".")
		f.git(wt, "commit", "-q", "-m", "note")
		f.env = append(f.env, "VOS_SCAN_PRIVATE="+decoy)
		if code, out := f.run(f.root, "merge-job", id); code != 1 {
			t.Fatalf("merge-job with the caller's list: exit %d\n%s", code, out)
		}
		if f.remoteHas("factory/" + id) {
			t.Error("branch pushed")
		}
	})

	t.Run("dirty main", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		write(t, filepath.Join(f.root, "stray.txt"), "x")
		if code, _ := f.run(f.root, "merge-job", id); code != 1 {
			t.Fatalf("exit %d", code)
		}
		if job := boardJob(t, f.root, id); job["status"] != "needs-human" || job["note"] != "main nicht sauber" {
			t.Errorf("board job = %v", job)
		}
		if _, err := os.Stat(filepath.Join(f.root, ".worktrees", id)); err != nil {
			t.Error("worktree removed although the merge stopped")
		}
	})

	t.Run("local commits on main", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		write(t, filepath.Join(f.root, "factory/stand.md"), "lokal\n")
		f.git(f.root, "commit", "-q", "-am", "local note")
		code, out := f.run(f.root, "merge-job", id)
		if code != 2 || !strings.Contains(out, "factory/tools/land") {
			t.Fatalf("exit %d, want 2 with a hint at land\n%s", code, out)
		}
		if f.remoteHas("factory/" + id) {
			t.Error("branch pushed")
		}
	})

	t.Run("main behind the remote is fast-forwarded first", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		clone := filepath.Join(t.TempDir(), "c")
		f.git(f.root, "clone", "-q", "-b", "main", f.remote, clone)
		write(t, filepath.Join(clone, "other.txt"), "von anderswo\n")
		f.git(clone, "add", ".")
		f.git(clone, "commit", "-q", "-m", "other change")
		f.git(clone, "push", "-q", "origin", "main")
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		f.assertMerged(id, "")
		if _, err := os.Stat(filepath.Join(f.root, "other.txt")); err != nil {
			t.Error("change of the remote missing")
		}
	})

	t.Run("umlaut file name in the end state", func(t *testing.T) {
		f := newPRFixture(t)
		id, wt := f.approved()
		write(t, filepath.Join(wt, "docs/Übersicht.md"), "harmlos\n")
		f.git(wt, "add", ".")
		f.git(wt, "commit", "-q", "-m", "add overview")
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
	})

	for _, tc := range []struct {
		name  string
		block func(f *fixture)
	}{
		{"without gh", func(f *fixture) {
			f.env = append(f.env, "PATH="+pathWithoutGH(f.t))
		}},
		{"gh not logged in", func(f *fixture) { f.state("auth", "1") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPRFixture(t)
			id, _ := f.approved()
			saved := append([]string(nil), f.env...)
			tc.block(f)
			code, out := f.run(f.root, "merge-job", id, "--review", "Zugang")
			if code != 3 {
				t.Fatalf("exit %d, want 3\n%s", code, out)
			}
			url := "https://github.com/" + testRepo + "/pull/new/factory/" + id
			if !strings.Contains(out, url) {
				t.Errorf("no address to open the pull request:\n%s", out)
			}
			if strings.Contains(out, f.remote) || strings.Contains(out, f.root) || strings.Contains(out, os.TempDir()) {
				t.Errorf("output names a local path:\n%s", out)
			}
			if !f.remoteHas("factory/" + id) {
				t.Fatal("branch not pushed")
			}
			if job := boardJob(t, f.root, id); job["status"] != "needs-human" || job["note"] != "PR im Browser mit „Create a merge commit“ mergen: "+url {
				t.Errorf("board job = %v", job)
			}
			if log := f.ghLog(); strings.Contains(log, "pr ") || strings.Contains(log, "api ") {
				t.Errorf("gh used without a login:\n%s", log)
			}
			// Still open: the next call waits again.
			if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 3 {
				t.Fatalf("second run before the merge: exit %d\n%s", code, out)
			}
			f.mergeInRemote("factory/" + id)
			if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
				t.Fatalf("run after the merge: exit %d\n%s", code, out)
			}
			f.env = saved
			if f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") {
				t.Error("main not fast-forwarded")
			}
			if f.remoteHas("factory/"+id) || f.git(f.root, "branch", "--list", "factory/"+id) != "" {
				t.Error("branch left")
			}
			if job := boardJob(t, f.root, id); job["status"] != "merged" || job["note"] != "" || job["merge_commit"] != f.git(f.root, "rev-parse", "--short", "HEAD") {
				t.Errorf("board job = %v", job)
			}
			backlog := f.git(f.root, "show", "HEAD:factory/backlog.md")
			if n := strings.Count(backlog, "– Zugang"); n != 1 {
				t.Errorf("%d review lines:\n%s", n, backlog)
			}
		})
	}

	t.Run("merge refused", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("merge-refused", "")
		code, out := f.run(f.root, "merge-job", id)
		if code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		url := "https://github.com/" + testRepo + "/pull/1"
		if job := boardJob(t, f.root, id); job["status"] != "needs-human" || job["note"] != "PR im Browser mit „Create a merge commit“ mergen: "+url {
			t.Errorf("board job = %v", job)
		}
		f.mergeInRemote("factory/" + id)
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("run after the merge: exit %d\n%s", code, out)
		}
		if f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") || f.remoteHas("factory/"+id) {
			t.Error("not finished")
		}
		assertNoForbiddenGH(t, f.ghLog())
	})

	// Stopped after each step, a second call finishes like a run without a stop.
	for _, tc := range []struct {
		name, file, content string
		code                int
	}{
		{"stop after the push", "fail-1", "pr list", 1},
		{"stop after opening the pull request", "fail-1", "check-runs", 3},
		{"stop after the merge", "merge-then-fail", "", 0},
		{"stop after the fast-forward", "reject-delete", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPRFixture(t)
			id, _ := f.approved()
			f.state(tc.file, tc.content)
			code, out := f.run(f.root, "merge-job", id, "--review", "Zugang")
			if code == 0 && tc.code != 0 {
				t.Fatalf("first run passed\n%s", out)
			}
			if tc.code != 0 && code != tc.code {
				t.Errorf("first run: exit %d, want %d\n%s", code, tc.code, out)
			}
			if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
				t.Fatalf("second run: exit %d\n%s", code, out)
			}
			f.assertMerged(id, "Zugang")
			local, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md"))
			if n := strings.Count(string(local), "– Zugang"); n != 1 {
				t.Errorf("%d review lines in the local backlog:\n%s", n, local)
			}
		})
	}

	t.Run("wrap-up fails, second run finishes", func(t *testing.T) {
		f := newPRFixture(t)
		id, wt := f.approved()
		backlog := filepath.Join(f.root, "factory/backlog.md")
		data, _ := os.ReadFile(backlog)
		// Without the heading the review line cannot be written.
		write(t, backlog, strings.Replace(string(data), "## Nachträglich prüfen\n\n", "", 1))
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		if st := f.git(wt, "status", "--porcelain"); st != "" || f.remoteHas("factory/"+id) {
			t.Fatalf("worktree %q or pushed after the failure", st)
		}
		data, _ = os.ReadFile(backlog)
		write(t, backlog, strings.Replace(string(data), "## Stapel 1", "## Nachträglich prüfen\n\n## Stapel 1", 1))
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
			t.Fatalf("second run: exit %d\n%s", code, out)
		}
		f.assertMerged(id, "Zugang")
	})

	t.Run("board change of another job survives the fast-forward", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("checkruns.json", runsRunning)
		if code, out := f.run(f.root, "merge-job", id); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		// Written while the first job waits: not in its branch.
		f.tool(f.root, true, "set-status", id, "approve")
		other := f.tool(f.root, true, "new-job", "Etwas anderes", "--match", "Etwas anderes")
		f.state("checkruns.json", runsGreen)
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("second run: exit %d\n%s", code, out)
		}
		if job := boardJob(t, f.root, other); job["status"] != "spec" {
			t.Errorf("other job = %v", job)
		}
		if strings.Contains(f.git(f.root, "show", "HEAD:factory/board.json"), other) {
			t.Error("other job in the merged board, want only locally")
		}
		local, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md"))
		if !strings.Contains(string(local), "- [~] Etwas anderes (job "+other+")") {
			t.Errorf("backlog mark of the other job lost:\n%s", local)
		}
		if job := boardJob(t, f.root, id); job["status"] != "merged" {
			t.Errorf("job = %v", job)
		}
	})

	t.Run("land files", func(t *testing.T) {
		f := newPRFixture(t)
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nNeu gemergt.\n")
		code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand nach dem Merge")
		if code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") {
			t.Fatal("main not fast-forwarded")
		}
		if subj := f.git(f.root, "log", "-1", "--format=%s", "HEAD^2"); subj != "Stand nach dem Merge" {
			t.Errorf("landed commit %q", subj)
		}
		if subj := f.git(f.root, "log", "-1", "--format=%s"); subj != "Stand nach dem Merge" {
			t.Errorf("merge subject %q", subj)
		}
		if st := f.git(f.root, "status", "--porcelain"); st != "" {
			t.Errorf("main not clean: %q", st)
		}
		if br := f.git(f.root, "branch", "--list", "land/*"); br != "" {
			t.Errorf("branch left: %s", br)
		}
		if wts := f.git(f.root, "worktree", "list"); strings.Count(wts, "\n") != 0 {
			t.Errorf("worktree left: %s", wts)
		}
		if refs := f.git(f.remote, "for-each-ref", "refs/heads/land"); refs != "" {
			t.Errorf("remote branch left: %s", refs)
		}
		if n := strings.Count(f.ghLog(), "pr create "); n != 1 {
			t.Errorf("%d pull requests", n)
		}
		assertNoForbiddenGH(t, f.ghLog())
		// Again: nothing left to do.
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand nach dem Merge"); code != 0 {
			t.Errorf("second run: exit %d\n%s", code, out)
		}
	})

	t.Run("land files with a private term", func(t *testing.T) {
		f := newPRFixture(t)
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nMit Erika Beispiel gesprochen.\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		if refs := f.git(f.remote, "for-each-ref", "refs/heads/land"); refs != "" {
			t.Errorf("pushed: %s", refs)
		}
	})

	// Notes under factory/ skip the local scripts/check, everything else
	// is checked before the push.
	for _, tc := range []struct {
		name   string
		files  map[string]string // "" deletes the file
		code   int
		output string
	}{
		{"land notes: no local check", map[string]string{"factory/stand.md": "# Stand\n\nNeu.\n"}, 0, "entfällt lokal"},
		{"land notes in subfolders: no local check", map[string]string{"factory/stand.md": "# Stand\n\nNeu.\n", "factory/entwurf/plan.md": "# Plan\n"}, 0, "entfällt lokal"},
		{"land notes with a private term", map[string]string{"factory/stand.md": "# Stand\n\nMit Erika Beispiel gesprochen.\n"}, 1, "Privates"},
		{"land notes and a file outside factory", map[string]string{"factory/stand.md": "# Stand\n\nNeu.\n", "docs/a.md": "neu\n"}, 1, "Prüfungen rot"},
		{"land another file type under factory", map[string]string{"factory/scan-allow.txt": "# leer\n"}, 1, "Prüfungen rot"},
		{"land a script moved to a note", map[string]string{"scripts/tool": "", "factory/tool.md": toolContent}, 1, "Prüfungen rot"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPRFixture(t)
			write(t, filepath.Join(f.root, "scripts/check"), "#!/bin/sh\nexit 1\n")
			write(t, filepath.Join(f.root, "scripts/tool"), toolContent)
			f.git(f.root, "add", ".")
			f.git(f.root, "commit", "-q", "-m", "Break the check")
			f.git(f.root, "push", "-q", "github", "main")
			args := []string{"--files"}
			for p, content := range tc.files {
				if content == "" {
					if err := os.Remove(filepath.Join(f.root, p)); err != nil {
						t.Fatal(err)
					}
				} else {
					write(t, filepath.Join(f.root, p), content)
				}
				args = append(args, p)
			}
			code, out := f.run(f.root, "land", append(args, "-m", "Stand")...)
			if code != tc.code || !strings.Contains(out, tc.output) {
				t.Fatalf("exit %d, want %d with %q\n%s", code, tc.code, tc.output, out)
			}
			if tc.code == 0 {
				if f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") || !strings.Contains(f.ghLog(), "pr merge ") {
					t.Error("not merged")
				}
				return
			}
			if refs := f.git(f.remote, "for-each-ref", "refs/heads/land"); refs != "" || strings.Contains(f.ghLog(), "pr create") {
				t.Errorf("pushed: %s\n%s", refs, f.ghLog())
			}
		})
	}

	// The second call names only a note, the pushed branch holds more.
	t.Run("land notes on a pushed branch that holds more is checked", func(t *testing.T) {
		f := newPRFixture(t)
		write(t, filepath.Join(f.root, "scripts/check"), "#!/bin/sh\n[ ! -f \"$FAKE_GH/check-red\" ]\n")
		f.git(f.root, "add", "scripts/check")
		f.git(f.root, "commit", "-q", "-m", "Let the test turn the check red")
		f.git(f.root, "push", "-q", "github", "main")
		f.state("checkruns.json", runsRunning)
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nEins.\n")
		write(t, filepath.Join(f.root, "docs/a.md"), "neu\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "docs/a.md", "-m", "Stand"); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		pushed := f.git(f.remote, "for-each-ref", "refs/heads/land")
		if pushed == "" {
			t.Fatal("first run pushed no branch")
		}
		f.state("check-red", "")
		f.state("checkruns.json", runsGreen)
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nZwei.\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 1 || !strings.Contains(out, "Prüfungen rot") {
			t.Fatalf("exit %d, want 1 from the check\n%s", code, out)
		}
		if refs := f.git(f.remote, "for-each-ref", "refs/heads/land"); refs != pushed || strings.Contains(f.ghLog(), "pr merge ") {
			t.Errorf("pushed or merged: %s, want %s\n%s", refs, pushed, f.ghLog())
		}
	})

	t.Run("land a branch with notes only is checked", func(t *testing.T) {
		f := newPRFixture(t)
		f.git(f.root, "switch", "-q", "-c", "notes")
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nNeu.\n")
		write(t, filepath.Join(f.root, "scripts/check"), "#!/bin/sh\nexit 1\n")
		f.git(f.root, "add", "scripts/check")
		f.git(f.root, "commit", "-q", "-m", "Break the check")
		f.git(f.root, "push", "-q", "github", "notes:main")
		f.git(f.root, "add", ".")
		f.git(f.root, "commit", "-q", "-m", "Update notes")
		f.git(f.root, "switch", "-q", "main")
		if code, out := f.run(f.root, "land", "notes"); code != 1 || !strings.Contains(out, "Prüfungen rot") {
			t.Fatalf("exit %d, want 1 from the check\n%s", code, out)
		}
		if f.remoteHas("notes") {
			t.Error("pushed")
		}
	})

	t.Run("land a branch", func(t *testing.T) {
		f := newPRFixture(t)
		f.git(f.root, "switch", "-q", "-c", "fix-typo")
		write(t, filepath.Join(f.root, "docs/a.md"), "korrigiert\n")
		f.git(f.root, "add", ".")
		f.git(f.root, "commit", "-q", "-m", "Fix a typo")
		tip := f.git(f.root, "rev-parse", "HEAD")
		f.git(f.root, "switch", "-q", "main")
		f.state("checkruns.json", runsRunning)
		if code, out := f.run(f.root, "land", "fix-typo"); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		f.state("checkruns.json", runsGreen)
		if code, out := f.run(f.root, "land", "fix-typo"); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if f.git(f.root, "rev-parse", "HEAD^2") != tip || f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") {
			t.Error("branch not merged with a merge commit")
		}
		if f.remoteHas("fix-typo") || f.git(f.root, "branch", "--list", "fix-typo") != "" {
			t.Error("branch left")
		}
		if n := strings.Count(f.ghLog(), "pr create "); n != 1 {
			t.Errorf("%d pull requests", n)
		}
	})

	t.Run("land refuses factory branches", func(t *testing.T) {
		f := newPRFixture(t)
		if code, _ := f.run(f.root, "land", "factory/x"); code != 2 {
			t.Errorf("exit %d, want 2", code)
		}
		if f.ghLog() != "" {
			t.Errorf("gh called: %s", f.ghLog())
		}
	})

	t.Run("backlog of the remote survives the fast-forward", func(t *testing.T) {
		f := newPRFixture(t)
		f.pushToRemote("factory/backlog.md", "factory/backlog.md\n- [ ] Notiz von anderswo\n")
		// Unchanged locally: the fast-forward brings the remote state.
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nNeu.\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 0 {
			t.Fatalf("land: exit %d\n%s", code, out)
		}
		if st := f.git(f.root, "status", "--porcelain"); st != "" {
			t.Errorf("main not clean after land: %q", st)
		}
		// Changed locally (the job's mark): both stay.
		f.pushToRemote("factory/backlog.md", "factory/backlog.md\n- [ ] Zweite Notiz\n")
		id, _ := f.approved()
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
			t.Fatalf("merge-job: exit %d\n%s", code, out)
		}
		f.assertMerged(id, "Zugang")
		local, _ := os.ReadFile(filepath.Join(f.root, "factory/backlog.md"))
		for _, want := range []string{"Notiz von anderswo", "Zweite Notiz", "- [x] Mitglieder als CSV exportieren (job " + id + ")"} {
			if !strings.Contains(string(local), want) {
				t.Errorf("local backlog lacks %q:\n%s", want, local)
			}
		}
	})

	t.Run("land a file in a dot folder while main is behind", func(t *testing.T) {
		f := newPRFixture(t)
		f.pushToRemote("other.txt", "von anderswo\n")
		write(t, filepath.Join(f.root, ".claude/notiz.md"), "lokal geändert\n")
		if code, out := f.run(f.root, "land", "--files", ".claude/notiz.md", "-m", "Notiz"); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if got := f.git(f.root, "show", "HEAD:.claude/notiz.md"); got != "lokal geändert" {
			t.Errorf("landed %q", got)
		}
		if st := f.git(f.root, "status", "--porcelain"); st != "" {
			t.Errorf("main not clean: %q", st)
		}
	})

	t.Run("land the same message twice a day", func(t *testing.T) {
		f := newPRFixture(t)
		for i, text := range []string{"erste Fassung", "zweite Fassung"} {
			write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\n"+text+"\n")
			if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 0 {
				t.Fatalf("run %d: exit %d\n%s", i+1, code, out)
			}
			if got := f.git(f.root, "show", "HEAD:factory/stand.md"); !strings.Contains(got, text) {
				t.Errorf("run %d: main has %q", i+1, got)
			}
		}
		if n := strings.Count(f.ghLog(), "pr create "); n != 2 {
			t.Errorf("%d pull requests, want a new one for the second run", n)
		}
	})

	t.Run("a fork's pull request with the same branch name", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("prs", "9 OPEN factory/"+id+" fremd true 1111111111111111111111111111111111111111\n")
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if log := f.ghLog(); strings.Contains(log, "pr merge 9") || !strings.Contains(log, "pr create ") {
			t.Errorf("fork's pull request used:\n%s", log)
		}
	})

	t.Run("main moved while a job waits", func(t *testing.T) {
		f := newPRFixture(t)
		a, _ := f.approved()
		f.state("checkruns.json", runsRunning)
		if code, out := f.run(f.root, "merge-job", a, "--review", "Zugang"); code != 3 {
			t.Fatalf("job a: exit %d, want 3\n%s", code, out)
		}
		// Job b changes the line next to a's in the backlog and the board.
		b := f.tool(f.root, true, "new-job", "Etwas anderes", "--match", "Etwas anderes")
		bwt := filepath.Join(f.root, ".worktrees", b)
		write(t, filepath.Join(bwt, "feature/other.txt"), "other\n")
		f.git(bwt, "add", ".")
		f.git(bwt, "commit", "-q", "-m", "add other")
		write(t, filepath.Join(f.root, "factory/jobs", b, "spec.md"), "Spec\n")
		f.tool(f.root, true, "set-status", b, "approve")
		f.state("checkruns.json", runsGreen)
		if code, out := f.run(f.root, "merge-job", b); code != 0 {
			t.Fatalf("job b: exit %d\n%s", code, out)
		}
		if code, out := f.run(f.root, "merge-job", a, "--review", "Zugang"); code != 0 {
			t.Fatalf("job a again: exit %d\n%s", code, out)
		}
		f.assertMerged(a, "Zugang")
		if err := exec.Command("git", "-C", f.root, "merge-base", "--is-ancestor", "HEAD^", "HEAD^2").Run(); err != nil {
			t.Error("job a merged without main of the remote")
		}
		backlog := f.git(f.root, "show", "HEAD:factory/backlog.md")
		if !strings.Contains(backlog, "- [x] Etwas anderes (job "+b+")") {
			t.Errorf("mark of job b lost:\n%s", backlog)
		}
		if job := boardJobIn(t, []byte(f.git(f.root, "show", "HEAD:factory/board.json")), b); job["status"] != "merged" {
			t.Errorf("job b in the merged board: %v", job)
		}
	})

	t.Run("land files: a corrected file replaces the commit", func(t *testing.T) {
		f := newPRFixture(t)
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nMit Erika Beispiel gesprochen.\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nAbgestimmt.\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 0 {
			t.Fatalf("after the fix: exit %d\n%s", code, out)
		}
		if log := strings.ToLower(f.git(f.root, "log", "-p", "main")); strings.Contains(log, "erika") {
			t.Error("the first version is in the history")
		}
	})

	t.Run("land files after the push: a new commit", func(t *testing.T) {
		f := newPRFixture(t)
		f.state("checkruns.json", runsRunning)
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nEins.\n")
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		write(t, filepath.Join(f.root, "factory/stand.md"), "# Stand\n\nZwei.\n")
		f.state("checkruns.json", runsGreen)
		if code, out := f.run(f.root, "land", "--files", "factory/stand.md", "-m", "Stand"); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if got := f.git(f.root, "show", "HEAD:factory/stand.md"); !strings.Contains(got, "Zwei.") {
			t.Errorf("main has %q", got)
		}
		if n := strings.Count(f.ghLog(), "pr create "); n != 1 {
			t.Errorf("%d pull requests", n)
		}
	})

	t.Run("statuses not readable", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("statuses-broken", "")
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		f.assertMerged(id, "")
	})

	t.Run("land a branch behind the remote", func(t *testing.T) {
		f := newPRFixture(t)
		f.git(f.root, "switch", "-q", "-c", "fix-typo")
		write(t, filepath.Join(f.root, "docs/a.md"), "korrigiert\n")
		f.git(f.root, "add", ".")
		f.git(f.root, "commit", "-q", "-m", "Fix a typo")
		f.git(f.root, "switch", "-q", "main")
		f.pushToRemote("other.txt", "von anderswo\n")
		if code, out := f.run(f.root, "land", "fix-typo"); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if got := f.git(f.root, "show", "HEAD^2:other.txt"); got != "von anderswo" {
			t.Errorf("checked branch without main of the remote: %q", got)
		}
		if subj := f.git(f.root, "log", "-1", "--format=%s"); subj != "Fix a typo" {
			t.Errorf("merge subject %q", subj)
		}
	})

	t.Run("what is pushed is what was committed", func(t *testing.T) {
		f := newPRFixture(t)
		id, wt := f.approved()
		f.state("checkruns.json", runsRunning)
		if code, out := f.run(f.root, "merge-job", id); code != 3 {
			t.Fatalf("exit %d, want 3\n%s", code, out)
		}
		pushed := f.git(f.remote, "rev-parse", "factory/"+id)
		write(t, filepath.Join(wt, "factory/notiz.md"), "Antwort an jemand@firma-intern.de\n")
		f.git(wt, "add", ".")
		f.git(wt, "commit", "-q", "-m", "note")
		if code, out := f.run(f.root, "merge-job", id); code != 1 {
			t.Fatalf("with the address: exit %d, want 1\n%s", code, out)
		}
		// Fixed in the worktree, not committed: the commit still holds it.
		write(t, filepath.Join(wt, "factory/notiz.md"), "Antwort geschickt\n")
		if code, out := f.run(f.root, "merge-job", id); code != 1 {
			t.Fatalf("fixed only in the worktree: exit %d, want 1\n%s", code, out)
		}
		if got := f.git(f.remote, "rev-parse", "factory/"+id); got != pushed {
			t.Error("pushed the commit with the address")
		}
	})

	t.Run("a fix after a red check gets a new wrap-up", func(t *testing.T) {
		f := newPRFixture(t)
		id, wt := f.approved()
		f.state("checkruns.json", runsRed)
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 1 {
			t.Fatalf("exit %d, want 1\n%s", code, out)
		}
		pushed := f.git(f.remote, "rev-parse", "factory/"+id)
		// A fix that breaks the local check: it has to run again.
		if err := os.WriteFile(filepath.Join(wt, "scripts/check"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.git(wt, "commit", "-q", "-am", "fix, but red")
		f.state("checkruns.json", runsGreen)
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 1 || !strings.Contains(out, "Prüfungen") {
			t.Fatalf("red local check: exit %d, want 1\n%s", code, out)
		}
		if got := f.git(f.remote, "rev-parse", "factory/"+id); got != pushed {
			t.Error("pushed after a red local check")
		}
		if err := os.WriteFile(filepath.Join(wt, "scripts/check"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.git(wt, "commit", "-q", "-am", "fix")
		write(t, filepath.Join(f.root, "factory/jobs", id, "build.md"), "Build Runde 3\n")
		if code, out := f.run(f.root, "merge-job", id, "--review", "Zugang"); code != 0 {
			t.Fatalf("after the fix: exit %d\n%s", code, out)
		}
		f.assertMerged(id, "Zugang")
		if subj := f.git(f.root, "log", "-1", "--format=%s", "HEAD^2^"); subj != "fix" {
			t.Errorf("review line names %q, want the fix", subj)
		}
		if got := f.git(f.root, "show", "HEAD:factory/jobs/"+id+"/build.md"); got != "Build Runde 3" {
			t.Errorf("archived build.md %q", got)
		}
	})

	t.Run("land a binary file", func(t *testing.T) {
		f := newPRFixture(t)
		write(t, filepath.Join(f.root, "docs/logo.png"), "png\x00\x01binär\n")
		for i := 1; i <= 2; i++ {
			if code, out := f.run(f.root, "land", "--files", "docs/logo.png", "-m", "Logo"); code != 0 {
				t.Fatalf("run %d: exit %d\n%s", i, code, out)
			}
			if f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") {
				t.Fatalf("run %d: main not fast-forwarded", i)
			}
			if st := f.git(f.root, "status", "--porcelain"); st != "" {
				t.Errorf("run %d: main not clean: %q", i, st)
			}
		}
	})

	t.Run("an open backlog line with the job title is no review line", func(t *testing.T) {
		f := newPRFixture(t)
		backlog := filepath.Join(f.root, "factory/backlog.md")
		data, _ := os.ReadFile(backlog)
		line := "- [ ] CSV-Export für Mitglieder – auch mit Adressen"
		write(t, backlog, string(data)+line+"\n")
		f.git(f.root, "commit", "-q", "-am", "note")
		f.git(f.root, "push", "-q", "github", "main")
		id, _ := f.approved()
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		f.assertMerged(id, "")
		local, _ := os.ReadFile(backlog)
		if n := strings.Count(string(local), "Mitglieder – "); n != 1 || !strings.Contains(string(local), line+"\n") {
			t.Errorf("open line changed:\n%s", local)
		}
	})

	t.Run("pull requests: a high limit, a hint on a failed create", func(t *testing.T) {
		f := newPRFixture(t)
		id, _ := f.approved()
		f.state("fail-1", "pr create")
		code, out := f.run(f.root, "merge-job", id)
		if code != 1 || !strings.Contains(out, "Fork-PRs") {
			t.Fatalf("exit %d, want 1 with a hint\n%s", code, out)
		}
		if !strings.Contains(f.ghLog(), "--state all --limit 200 ") {
			t.Errorf("gh pr list without a limit:\n%s", f.ghLog())
		}
		if code, out := f.run(f.root, "merge-job", id); code != 0 {
			t.Fatalf("second run: exit %d\n%s", code, out)
		}
		if job := boardJob(t, f.root, id); job["status"] != "merged" || f.git(f.root, "rev-parse", "HEAD") != f.git(f.remote, "rev-parse", "main") {
			t.Errorf("not merged: %v", job)
		}
	})
}

// pushToRemote commits a file to main of the bare repository from another
// clone. A content starting with "<path>\n" appends to that file of main.
func (f *fixture) pushToRemote(path, content string) {
	clone := filepath.Join(f.t.TempDir(), "c")
	f.git(f.root, "clone", "-q", "-b", "main", f.remote, clone)
	if rest, ok := strings.CutPrefix(content, path+"\n"); ok {
		old, _ := os.ReadFile(filepath.Join(clone, path))
		content = string(old) + rest
	}
	write(f.t, filepath.Join(clone, path), content)
	f.git(clone, "add", ".")
	f.git(clone, "commit", "-q", "-m", "change from elsewhere")
	f.git(clone, "push", "-q", "origin", "main")
}
