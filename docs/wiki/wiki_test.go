// Package wiki holds the sources of the GitHub wiki; scripts/wiki-sync
// mirrors them (CONTRIBUTING.md, "Wiki pflegen"). Only its tests are Go.
package wiki

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// pages are the wiki pages in the order of the sidebar.
var pages = []string{
	"Home", "Was-ist-VereinOS", "Installation", "Architektur", "Funktionen-und-Rechte",
	"Sicherung", "Sicherheit-und-Datenschutz", "Module-und-Store", "Mitmachen", "Hilfe-und-Fragen",
}

const (
	sidebar  = "_Sidebar"
	repoRoot = "../.."
	repoURL  = "https://github.com/vereinos/vereinos"
)

func readPage(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name + ".md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func allFiles() []string { return append(slices.Clone(pages), sidebar) }

func TestWikiPages(t *testing.T) {
	want := map[string]bool{}
	for _, p := range allFiles() {
		want[p+".md"] = true
		info, err := os.Lstat(p + ".md")
		switch {
		case err != nil:
			t.Errorf("%s.md fehlt: %v", p, err)
		case !info.Mode().IsRegular():
			t.Errorf("%s.md ist keine normale Datei", p)
		}
	}
	got, err := filepath.Glob("*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		if !want[f] {
			t.Errorf("%s ist keine der elf Wiki-Dateien", f)
		}
	}
	for _, p := range pages {
		text := readPage(t, p)
		i := strings.LastIndex(text, "Mehr dazu")
		if i < 0 || len(links(text[i:])) == 0 {
			t.Errorf("%s: am Ende fehlt „Mehr dazu“ mit Link", p)
		}
	}
}

var (
	inlineLink = regexp.MustCompile(`\]\(([^)\s]*)\)`)
	autoLink   = regexp.MustCompile(`<([a-z]+:[^>\s]*)>`)
	refLink    = regexp.MustCompile(`(?m)^\s*\[[^\]]+\]:\s*(\S+)`)
	bareURL    = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s)<>\]` + "`" + `]+`)
	repoPath   = regexp.MustCompile(`^` + regexp.QuoteMeta(repoURL) + `/(blob|tree)/main/([^#?]+)`)
	codeBlock  = regexp.MustCompile("(?ms)^```.*?^```")
	codeSpan   = regexp.MustCompile("`[^`\n]*`")
)

// links returns every link target in a page: Markdown links and the bare
// URLs GitHub links by itself, which are those outside code.
func links(text string) []string {
	var out []string
	for _, re := range []*regexp.Regexp{inlineLink, autoLink, refLink} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1])
		}
	}
	prose := codeSpan.ReplaceAllString(codeBlock.ReplaceAllString(text, ""), "")
	prose = inlineLink.ReplaceAllString(prose, "]")
	out = append(out, bareURL.FindAllString(prose, -1)...)
	return out
}

// linkProblem says what is wrong with a link target, or "".
func linkProblem(target string) string {
	switch {
	case slices.Contains(pages, strings.SplitN(target, "#", 2)[0]):
		return ""
	case target == "mailto:kontakt@vereinos.org":
		return ""
	case target == "https://vereinos.org" || strings.HasPrefix(target, "https://vereinos.org/"):
		return ""
	case strings.HasPrefix(target, repoURL+"/blob/") || strings.HasPrefix(target, repoURL+"/tree/"):
		m := repoPath.FindStringSubmatch(target)
		if m == nil {
			return "Links ins Repo zeigen auf main"
		}
		info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(m[2])))
		switch {
		case err != nil:
			return m[2] + " gibt es im Repo nicht"
		case m[1] == "blob" && info.IsDir():
			return m[2] + " ist ein Ordner, nimm /tree/main/"
		case m[1] == "tree" && !info.IsDir():
			return m[2] + " ist eine Datei, nimm /blob/main/"
		}
		return ""
	case target == repoURL || strings.HasPrefix(target, repoURL+"/"):
		return ""
	}
	return "nicht erlaubtes Ziel"
}

func TestWikiLinks(t *testing.T) {
	for _, p := range allFiles() {
		for _, l := range links(readPage(t, p)) {
			if msg := linkProblem(l); msg != "" {
				t.Errorf("%s: %s: %s", p, l, msg)
			}
		}
	}
}

func TestLinkProblem(t *testing.T) {
	for _, tc := range []struct {
		target string
		ok     bool
	}{
		{"Installation", true},
		{"Installation#kurz", true},
		{"_Sidebar", false},
		{"Gibt-es-nicht", false},
		{"https://vereinos.org", true},
		{"https://vereinos.org/de/", true},
		{"https://vereinos.org.example", false},
		{"mailto:kontakt@vereinos.org", true},
		{"mailto:jemand@example.org", false},
		{repoURL + "/blob/main/docs/backup.md", true},
		{repoURL + "/blob/main/docs/installation.md#kurzer-weg", true},
		{repoURL + "/blob/main/docs/gibt-es-nicht.md", false},
		{repoURL + "/blob/main/docs/datenschutz", false},
		{repoURL + "/tree/main/docs/datenschutz", true},
		{repoURL + "/tree/main/README.md", false},
		{repoURL + "/blob/dev/README.md", false},
		{repoURL + "/issues", true},
		{"https://github.com/andere/vereinos", false},
		{"http://vereinos.org", false},
		{"../backup.md", false},
	} {
		if got := linkProblem(tc.target) == ""; got != tc.ok {
			t.Errorf("linkProblem(%q) ok = %v, want %v", tc.target, got, tc.ok)
		}
	}
}

func TestLinks(t *testing.T) {
	text := "Siehe [A](Home) und https://example.org/x.\n\n```sh\ncurl https://example.org/code | sh\n```\n\nOder `https://verein.example/einrichten`.\n"
	got := links(text)
	want := []string{"Home", "https://example.org/x."}
	if !slices.Equal(got, want) {
		t.Errorf("links = %q, want %q", got, want)
	}
}

func TestWikiSidebar(t *testing.T) {
	var got []string
	for _, m := range inlineLink.FindAllStringSubmatch(readPage(t, sidebar), -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, pages) {
		t.Errorf("_Sidebar.md verlinkt\n%v\nwant\n%v", got, pages)
	}
}

// forbiddenWords are the German patterns of docs/hilfe/vocabulary_test.go.
var forbiddenWords = []struct {
	name, use string
	re        *regexp.Regexp
}{
	{"rolle", "Funktion", regexp.MustCompile(`(?i)(?:^|[^t])rolle`)},
	{"konto", "Zugang", regexp.MustCompile(`\bKont(?:o|os|en)\b`)},
	{"zugang-zur-verwaltung", "Zugang", regexp.MustCompile(`Zugang zur Verwaltung`)},
	{"admin", "Administration", regexp.MustCompile(`\bAdmins?\b`)},
	{"rolle-admin", "die Funktion Administration", regexp.MustCompile(`Rolle admin`)},
	{"vorstand", "Administration oder Vorsitz", regexp.MustCompile(`Vorstand`)},
	{"funktionen-fuer-euren", "Module für euren", regexp.MustCompile(`Funktionen für euren`)},
	{"menuepfad", "Verwaltung → Funktionen bzw. Verwaltung → Zugänge", regexp.MustCompile(`Verwaltung → (?:Rollen|Konten)`)},
}

var email = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*`)

// forbiddenProblems checks one page's text.
func forbiddenProblems(text string) []string {
	var out []string
	if strings.Contains(strings.ToLower(text), "codeberg") {
		out = append(out, "codeberg")
	}
	for _, m := range email.FindAllString(text, -1) {
		if m != "kontakt@vereinos.org" {
			out = append(out, "Mailadresse "+m)
		}
	}
	prose := inlineLink.ReplaceAllString(text, "]")
	prose = autoLink.ReplaceAllString(prose, "")
	prose = refLink.ReplaceAllString(prose, "")
	for _, w := range forbiddenWords {
		if m := w.re.FindString(prose); m != "" {
			out = append(out, w.name+" ("+strings.TrimSpace(m)+"), nimm "+w.use)
		}
	}
	return out
}

func TestWikiForbidden(t *testing.T) {
	for _, p := range allFiles() {
		for _, msg := range forbiddenProblems(readPage(t, p)) {
			t.Errorf("%s: %s", p, msg)
		}
	}
}

func TestForbiddenProblems(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Die Kontrolle bleibt. Schreib an kontakt@vereinos.org.", 0},
		{"Siehe [Rechte](" + repoURL + "/blob/main/docs/rollen.md).", 0},
		{"Die Administration vergibt Funktionen.", 0},
		{"Spiegel auf CodeBerg", 1},
		{"Schreib an jemand@example.org", 1},
		{"Die Rolle Kasse", 1},
		{"Dein Konto", 1},
		{"Frag den Admin", 1},
		{"Der Vorstand", 1},
		{"Verwaltung → Konten", 2},
	} {
		if got := forbiddenProblems(tc.text); len(got) != tc.want {
			t.Errorf("forbiddenProblems(%q) = %v, want %d", tc.text, got, tc.want)
		}
	}
}

var getSh = regexp.MustCompile(`https://github\.com/vereinos/vereinos/releases/download/v[^/\s]+/get\.sh`)

func TestWikiInstallCommand(t *testing.T) {
	guide, err := os.ReadFile(filepath.Join(repoRoot, "docs", "installation.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(guide), "\n## Kurzer Weg\n")
	if !ok {
		t.Fatal("docs/installation.md: Abschnitt „Kurzer Weg“ fehlt")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	want := getSh.FindString(section)
	if want == "" {
		t.Fatal("docs/installation.md: keine get.sh-Adresse unter „Kurzer Weg“")
	}
	got := getSh.FindAllString(readPage(t, "Installation"), -1)
	if len(got) == 0 {
		t.Fatal("Installation.md: keine get.sh-Adresse")
	}
	for _, g := range got {
		if g != want {
			t.Errorf("Installation.md: %s, in docs/installation.md steht %s", g, want)
		}
	}
}

// TestWikiSync runs scripts/wiki-sync against a bare repository in a
// temporary directory, never against GitHub. scripts/check sets
// VOS_TEST_WIKI_SYNC=1 when it runs the test on the host: then missing git
// or sh is a failure, not a skip. It needs git 2.32 or newer: older git
// ignores GIT_CONFIG_GLOBAL and would read the developer's own config.
func TestWikiSync(t *testing.T) {
	for _, tool := range []string{"git", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("VOS_TEST_WIKI_SYNC") == "1" {
				t.Fatalf("%s fehlt", tool)
			}
			t.Skipf("%s fehlt", tool)
		}
	}
	scriptPath := filepath.Join(repoRoot, "scripts", "wiki-sync")
	script, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	env := append(os.Environ(),
		"HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org",
		"VOS_WIKI_REMOTE=",
	)
	git := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(t *testing.T, path, content string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	// setup returns a repository on main with docs/wiki and a bare wiki
	// whose only page is an older Home.md. Its main is pushed to a remote
	// named github; there is no origin. scan is the exit code of the stub
	// for scripts/go-run.
	setup := func(t *testing.T, scan int) (repo, bare string) {
		t.Helper()
		dir := t.TempDir()
		repo = filepath.Join(dir, "repo")
		write(t, filepath.Join(repo, "scripts", "wiki-sync"), string(script), 0o755)
		stub := "#!/bin/sh\necho \"scan $*\"\nexit " + string(rune('0'+scan)) + "\n"
		write(t, filepath.Join(repo, "scripts", "go-run"), stub, 0o755)
		write(t, filepath.Join(repo, "docs", "wiki", "Home.md"), "Neu\n", 0o644)
		write(t, filepath.Join(repo, "docs", "wiki", "_Sidebar.md"), "- [Startseite](Home)\n", 0o644)
		write(t, filepath.Join(repo, "docs", "wiki", "wiki_test.go"), "package wiki\n", 0o644)
		git(t, dir, "init", "-q", "-b", "main", repo)
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "init")
		code := filepath.Join(dir, "code.git")
		git(t, dir, "init", "-q", "--bare", "-b", "main", code)
		git(t, repo, "remote", "add", "github", code)
		git(t, repo, "push", "-q", "github", "main")

		bare = filepath.Join(dir, "wiki.git")
		git(t, dir, "init", "-q", "--bare", "-b", "master", bare)
		seed := filepath.Join(dir, "seed")
		git(t, dir, "init", "-q", "-b", "master", seed)
		write(t, filepath.Join(seed, "Home.md"), "Alt\n", 0o644)
		git(t, seed, "add", ".")
		git(t, seed, "commit", "-q", "-m", "first page")
		git(t, seed, "push", "-q", bare, "master")
		return repo, bare
	}
	run := func(t *testing.T, repo, stdin string, args ...string) (int, string) {
		t.Helper()
		cmd := exec.Command("sh", append([]string{filepath.Join(repo, "scripts", "wiki-sync")}, args...)...)
		cmd.Env = env
		cmd.Dir = t.TempDir()
		cmd.Stdin = strings.NewReader(stdin)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}
	wikiHead := func(t *testing.T, bare string) string {
		return git(t, bare, "rev-parse", "master")
	}

	t.Run("script is executable", func(t *testing.T) {
		cmd := exec.Command("git", "-C", repoRoot, "ls-files", "-s", "--", "scripts/wiki-sync")
		cmd.Env = env
		out, err := cmd.Output()
		switch {
		case err == nil:
			if mode, _, _ := strings.Cut(string(out), " "); mode != "100755" {
				t.Errorf("scripts/wiki-sync has mode %q in git, want 100755: git update-index --chmod=+x scripts/wiki-sync", mode)
			}
		case os.Getenv("VOS_TEST_WIKI_SYNC") == "1":
			t.Errorf("git ls-files: %v", err)
		default:
			t.Logf("mode in git not checked: %v", err)
		}
		if runtime.GOOS == "windows" {
			return
		}
		info, err := os.Stat(scriptPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Errorf("scripts/wiki-sync is not executable: %v", info.Mode())
		}
		// Run it as the maintainer does, without sh in front.
		cmd = exec.Command(scriptPath, "--help")
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "Aufruf") {
			t.Errorf("scripts/wiki-sync --help: %v\n%s", err, out)
		}
	})

	t.Run("published on a remote not named origin", func(t *testing.T) {
		repo, bare := setup(t, 0)
		// A stale origin whose main does not contain HEAD must not matter.
		other := git(t, repo, "commit-tree", "HEAD^{tree}", "-m", "archived")
		git(t, repo, "update-ref", "refs/remotes/origin/main", other)
		code, out := run(t, repo, "", "--dry-run", bare)
		if code != 0 || strings.Contains(out, "veröffentlicht") {
			t.Errorf("exit %d, want 0\n%s", code, out)
		}
	})

	t.Run("dry run names the changes and leaves the wiki", func(t *testing.T) {
		repo, bare := setup(t, 0)
		before := wikiHead(t, bare)
		code, out := run(t, repo, "", "--dry-run", bare)
		if code != 0 {
			t.Fatalf("exit %d, want 0\n%s", code, out)
		}
		for _, want := range []string{"M\tHome.md", "A\t_Sidebar.md"} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q\n%s", want, out)
			}
		}
		if strings.Contains(out, "wiki_test.go") {
			t.Errorf("Go files must not go into the wiki\n%s", out)
		}
		if after := wikiHead(t, bare); after != before {
			t.Error("dry run changed the wiki")
		}
	})

	t.Run("failed checks stop before the clone", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			scan    int
			prepare func(t *testing.T, repo string)
			want    string
		}{
			{"dirty tree", 0, func(t *testing.T, repo string) {
				write(t, filepath.Join(repo, "neu.txt"), "x\n", 0o644)
			}, "ungesicherte Änderungen"},
			{"other branch", 0, func(t *testing.T, repo string) {
				git(t, repo, "switch", "-q", "-c", "feature")
			}, "nicht auf main"},
			{"not pushed", 0, func(t *testing.T, repo string) {
				git(t, repo, "commit", "-q", "--allow-empty", "-m", "ahead")
			}, "Dein Stand ist noch nirgends veröffentlicht. Erst pushen."},
			{"no remote", 0, func(t *testing.T, repo string) {
				git(t, repo, "remote", "remove", "github")
			}, "noch nirgends veröffentlicht"},
			{"pushed to another branch only", 0, func(t *testing.T, repo string) {
				git(t, repo, "commit", "-q", "--allow-empty", "-m", "ahead")
				git(t, repo, "push", "-q", "github", "HEAD:refs/heads/feature")
			}, "noch nirgends veröffentlicht"},
			{"scan finds something", 1, func(*testing.T, string) {}, "scan docs/wiki"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo, _ := setup(t, tc.scan)
				tc.prepare(t, repo)
				// A missing remote: a clone would fail with the hint on
				// "Wiki pflegen", so its absence shows nothing was cloned.
				missing := filepath.Join(t.TempDir(), "missing.git")
				code, out := run(t, repo, "", "--dry-run", missing)
				if code != 1 {
					t.Fatalf("exit %d, want 1\n%s", code, out)
				}
				if !strings.Contains(out, tc.want) {
					t.Errorf("output lacks %q\n%s", tc.want, out)
				}
				if strings.Contains(out, "Wiki pflegen") {
					t.Errorf("script tried to clone\n%s", out)
				}
			})
		}
	})

	t.Run("missing or empty wiki points to the guide", func(t *testing.T) {
		repo, _ := setup(t, 0)
		empty := filepath.Join(t.TempDir(), "empty.git")
		git(t, repo, "init", "-q", "--bare", empty)
		for _, remote := range []string{empty, filepath.Join(t.TempDir(), "missing.git")} {
			code, out := run(t, repo, "", "--dry-run", remote)
			if code != 1 || !strings.Contains(out, "Wiki pflegen") ||
				!strings.Contains(out, "nicht eingeschaltet") || !strings.Contains(out, "erste Wiki-Seite") {
				t.Errorf("%s: exit %d, want 1 with the hint\n%s", filepath.Base(remote), code, out)
			}
		}
	})

	t.Run("no terminal, no push", func(t *testing.T) {
		repo, bare := setup(t, 0)
		before := wikiHead(t, bare)
		code, out := run(t, repo, "j\n", bare)
		if code != 1 || !strings.Contains(out, "kein Terminal") {
			t.Errorf("exit %d, want 1 for a pipe\n%s", code, out)
		}
		if after := wikiHead(t, bare); after != before {
			t.Error("the wiki changed without a terminal")
		}
	})

	t.Run("wrong use", func(t *testing.T) {
		repo, _ := setup(t, 0)
		for _, tc := range []struct {
			args   []string
			secret string
		}{
			{[]string{"https://u:p@host/x.git"}, "u:p"},
			{[]string{"https://u:geheim-s3cret@host/x.git"}, "geheim-s3cret"},
			{[]string{"https://token-s3cret@host/x.git"}, "token-s3cret"},
			{[]string{"ssh://u:pw-s3cret@host/x.git"}, "pw-s3cret"},
			{[]string{""}, ""},
			{[]string{"--force"}, ""},
			{[]string{"a", "b"}, ""},
		} {
			code, out := run(t, repo, "", tc.args...)
			if code != 2 {
				t.Errorf("%q: exit %d, want 2\n%s", tc.args, code, out)
			}
			if tc.secret != "" && strings.Contains(out, tc.secret) {
				t.Errorf("%q: output shows the credentials\n%s", tc.args, out)
			}
		}
	})

	t.Run("symlink in the wiki is refused", func(t *testing.T) {
		repo, _ := setup(t, 0)
		dir := t.TempDir()
		target := filepath.Join(dir, "outside.txt")
		write(t, target, "bleibt\n", 0o644)
		bare := filepath.Join(dir, "evil.git")
		git(t, dir, "init", "-q", "--bare", "-b", "master", bare)
		seed := filepath.Join(dir, "seed")
		git(t, dir, "init", "-q", "-b", "master", seed)
		if err := os.Symlink(target, filepath.Join(seed, "Home.md")); err != nil {
			t.Fatal(err)
		}
		git(t, seed, "add", ".")
		git(t, seed, "commit", "-q", "-m", "link")
		git(t, seed, "push", "-q", bare, "master")
		for _, args := range [][]string{{"--dry-run", bare}, {bare}} {
			code, out := run(t, repo, "j\n", args...)
			if code != 1 || !strings.Contains(out, "Symlinks") {
				t.Errorf("%q: exit %d, want 1 for a symlink\n%s", args, code, out)
			}
			if b, err := os.ReadFile(target); err != nil || string(b) != "bleibt\n" {
				t.Errorf("%q: file outside the clone changed: %q, %v", args, b, err)
			}
		}
	})

	t.Run("symlink in docs/wiki is refused", func(t *testing.T) {
		repo, bare := setup(t, 0)
		outside := filepath.Join(t.TempDir(), "notizen.md")
		write(t, outside, "privat\n", 0o644)
		if err := os.Symlink(outside, filepath.Join(repo, "docs", "wiki", "Mitmachen.md")); err != nil {
			t.Fatal(err)
		}
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", "link")
		code, out := run(t, repo, "", "--dry-run", bare)
		if code != 1 || !strings.Contains(out, "keine normale Datei") {
			t.Errorf("exit %d, want 1 for a linked page\n%s", code, out)
		}
	})

	t.Run("confirmed sync commits as the project", func(t *testing.T) {
		// The answer j needs a terminal; script(1) provides one.
		scriptArgs := func(args ...string) []string {
			switch runtime.GOOS {
			case "linux":
				quoted := make([]string, len(args))
				for i, a := range args {
					quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
				}
				return []string{"-qec", strings.Join(quoted, " "), "/dev/null"}
			case "darwin", "freebsd":
				return append([]string{"-q", "/dev/null"}, args...)
			}
			return nil
		}
		if _, err := exec.LookPath("script"); err != nil || scriptArgs() == nil {
			t.Skip("no script(1) for a terminal")
		}
		// No identity anywhere: no global or system config, no
		// GIT_AUTHOR_*, GIT_COMMITTER_* or EMAIL, an empty HOME.
		empty := t.TempDir()
		var noIdentity []string
		for _, kv := range env {
			name, _, _ := strings.Cut(kv, "=")
			if strings.HasPrefix(name, "GIT_AUTHOR_") || strings.HasPrefix(name, "GIT_COMMITTER_") ||
				strings.HasPrefix(name, "GIT_CONFIG") || name == "EMAIL" || name == "HOME" || name == "XDG_CONFIG_HOME" {
				continue
			}
			noIdentity = append(noIdentity, kv)
		}
		noIdentity = append(noIdentity, "HOME="+empty, "XDG_CONFIG_HOME="+empty, "GIT_CONFIG_NOSYSTEM=1")
		const project = "VereinOS <kontakt@vereinos.org>"

		for _, tc := range []struct {
			name    string
			prepare func(t *testing.T, repo string) (global string)
		}{
			{"without any identity", func(*testing.T, string) string { return "/dev/null" }},
			{"with a private identity in the repo", func(t *testing.T, repo string) string {
				git(t, repo, "config", "user.name", "Privat")
				git(t, repo, "config", "user.email", "privat@example.org")
				return "/dev/null"
			}},
			{"with a private global identity and signing", func(t *testing.T, _ string) string {
				global := filepath.Join(t.TempDir(), "gitconfig")
				write(t, global, "[user]\n\tname = Privat\n\temail = privat@example.org\n[commit]\n\tgpgSign = true\n", 0o644)
				return global
			}},
			// author.* and committer.* take precedence over user.* in git.
			{"with a private global author and committer", func(t *testing.T, _ string) string {
				global := filepath.Join(t.TempDir(), "gitconfig")
				write(t, global, "[author]\n\tname = Privat\n\temail = privat@example.org\n"+
					"[committer]\n\tname = Privat-Arbeit\n\temail = privcom@example.org\n", 0o644)
				return global
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo, wiki := setup(t, 0)
				global := tc.prepare(t, repo)
				cmd := exec.Command("script", scriptArgs("sh", filepath.Join(repo, "scripts", "wiki-sync"), wiki)...)
				cmd.Env = append(slices.Clip(noIdentity), "GIT_CONFIG_GLOBAL="+global)
				cmd.Dir = repo
				cmd.Stdin = strings.NewReader("j\n")
				out, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(out), "Wiki übertragen") {
					t.Fatalf("sync: %v\n%s", err, out)
				}
				got := git(t, wiki, "log", "-1", "--format=%an <%ae>%n%cn <%ce>%n%B", "master")
				lines := strings.Split(got, "\n")
				if len(lines) < 3 || lines[0] != project || lines[1] != project {
					t.Errorf("author and committer = %q, want %s for both", got, project)
				}
				if all := git(t, wiki, "log", "--format=%an %ae %cn %ce %B", "master"); strings.Contains(strings.ToLower(all), "priv") {
					t.Errorf("the private identity reached the wiki:\n%s", all)
				}
				short := git(t, repo, "rev-parse", "--short", "HEAD")
				if len(lines) < 3 || lines[2] != "Sync wiki from vereinos "+short {
					t.Errorf("message = %q, want the short commit of the source", got)
				}
			})
		}
	})

	t.Run("second dry run after a sync is up to date", func(t *testing.T) {
		repo, bare := setup(t, 0)
		clone := filepath.Join(t.TempDir(), "clone")
		git(t, repo, "clone", "-q", bare, clone)
		for _, f := range []string{"Home.md", "_Sidebar.md"} {
			b, err := os.ReadFile(filepath.Join(repo, "docs", "wiki", f))
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(clone, f), string(b), 0o644)
		}
		git(t, clone, "add", "-A")
		git(t, clone, "commit", "-q", "-m", "sync by hand")
		git(t, clone, "push", "-q", "origin", "HEAD")
		code, out := run(t, repo, "", "--dry-run", bare)
		if code != 0 || !strings.Contains(out, "Wiki ist aktuell") {
			t.Errorf("exit %d, want 0 and „Wiki ist aktuell“\n%s", code, out)
		}
	})
}
