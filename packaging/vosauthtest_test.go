package packaging

import (
	"bufio"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The test keys of sdk/vosauth/vosauthtest stay out of every program and
// image build. The guard reads the programs and build contexts of the root
// module, so it lives here and not in the SDK module.

// repoRoot is the root of the repository.
const repoRoot = ".."

const (
	testKeys = "vereinos.org/vereinos/sdk/vosauth/vosauthtest"
	// fakeCore is the end of the path of a module's fake core
	// (modules/chat/internal/fakecore).
	fakeCore = "/internal/fakecore"
)

// shippedPrograms returns the directories of every program that ships: the core's
// and each module's. core/cmd/vos-testcore is the core of the browser
// check and ships nowhere.
func shippedPrograms(t *testing.T) []string {
	t.Helper()
	var dirs []string
	for _, pattern := range []string{"core/cmd/*", "modules/*/cmd/*"} {
		found, err := filepath.Glob(filepath.Join(repoRoot, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range found {
			if filepath.Base(d) == "vos-testcore" {
				continue
			}
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				rel, err := filepath.Rel(repoRoot, d)
				if err != nil {
					t.Fatal(err)
				}
				dirs = append(dirs, "./"+filepath.ToSlash(rel))
			}
		}
	}
	for _, want := range []string{"./core/cmd/vos-core", "./core/cmd/vos", "./modules/chat/cmd/vos-chat", "./modules/imkerei/cmd/imkerei"} {
		if !slices.Contains(dirs, want) {
			t.Fatalf("programs %v lack %s", dirs, want)
		}
	}
	return dirs
}

// TestTestKeysNotInPrograms: no program links the test keys or a fake core, so
// they never sign anything in production.
func TestTestKeysNotInPrograms(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the guard needs the go command: %v", err)
	}
	for _, prog := range shippedPrograms(t) {
		cmd := exec.Command(gobin, "list", "-deps", prog)
		cmd.Dir = repoRoot
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list -deps %s: %v", prog, err)
		}
		for _, pkg := range strings.Fields(string(out)) {
			if pkg == testKeys || strings.HasPrefix(pkg, testKeys+"/") || strings.HasSuffix(pkg, fakeCore) {
				t.Errorf("%s links %s; only tests may import it", prog, pkg)
			}
		}
	}
}

// TestTestKeysNotInBuildContexts: the allowlist !sdk/vosauth of a module's image
// build would take the test keys along, and !modules/<id> its fake core;
// each Dockerfile.dockerignore has to leave them out.
func TestTestKeysNotInBuildContexts(t *testing.T) {
	ignores, err := filepath.Glob(filepath.Join(repoRoot, "modules/*/Dockerfile.dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ignores) < 2 {
		t.Fatalf("only %d Dockerfile.dockerignore found", len(ignores))
	}
	for _, file := range ignores {
		lines := ignoreLines(t, file)
		want := []string{"sdk/vosauth/vosauthtest"}
		module := filepath.Base(filepath.Dir(file))
		if _, err := os.Stat(filepath.Join(repoRoot, "modules", module, "internal/fakecore")); err == nil {
			want = append(want, "modules/"+module+"/internal/fakecore")
		}
		for _, problem := range ignoreExcluded(lines, want) {
			t.Errorf("%s: %s", file, problem)
		}
	}
}

// ignoreExcluded returns what keeps each path of want in the build context of
// a .dockerignore of lines: a missing line of its own, or a later !
// pattern that takes it, a directory above or a path below it back in;
// the last matching pattern wins.
func ignoreExcluded(lines, want []string) []string {
	var problems []string
	for _, w := range want {
		at := -1
		for i, l := range lines {
			if l == w {
				at = i
			}
		}
		if at < 0 {
			problems = append(problems, "lacks the line "+w)
			continue
		}
		for _, l := range lines[at+1:] {
			if p, ok := strings.CutPrefix(l, "!"); ok && reincludes(strings.Trim(p, "/"), w) {
				problems = append(problems, l+" after "+w+" takes it back in")
			}
		}
	}
	return problems
}

// reincludes reports whether the pattern p of a ! line takes w, a path
// below w or a directory above w back in.
func reincludes(p, w string) bool {
	if strings.HasPrefix(p, w+"/") {
		return true
	}
	for d := w; d != "."; d = path.Dir(d) {
		if ok, _ := path.Match(p, d); ok {
			return true
		}
	}
	return false
}

// TestIgnoreExcluded: the guard of the build contexts finds a missing line and
// a later ! pattern that takes the excluded path back in.
func TestIgnoreExcluded(t *testing.T) {
	const keys, fake = "sdk/vosauth/vosauthtest", "modules/chat/internal/fakecore"
	want := []string{keys, fake}
	for _, tc := range []struct {
		name  string
		lines []string
		// fails is the number of problems.
		fails int
	}{
		{"excluded after the allowlist", []string{"*", "!sdk/vosauth", "!modules/chat", keys, fake, "!modules/chat/internal/webui/static/.gitkeep"}, 0},
		{"! before the exclusion", []string{"*", keys, "!sdk/vosauth/vosauthtest", keys, fake}, 0},
		{"line missing", []string{"*", "!sdk/vosauth", keys}, 1},
		{"same path again", []string{keys, "!sdk/vosauth/vosauthtest", fake}, 1},
		{"directory above", []string{keys, fake, "!sdk/vosauth"}, 1},
		{"directory above with a slash", []string{keys, fake, "!/sdk/vosauth/"}, 1},
		{"path below", []string{keys, "!sdk/vosauth/vosauthtest/keys.go", fake}, 1},
		{"module again", []string{keys, fake, "!modules/chat"}, 1},
		{"wildcard", []string{keys, fake, "!modules/*"}, 1},
		{"other path", []string{keys, fake, "!sdk/vosauthx", "!modules/chat/internal/webui"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ignoreExcluded(tc.lines, want); len(got) != tc.fails {
				t.Errorf("ignoreExcluded = %q, want %d problems", got, tc.fails)
			}
		})
	}
}

// ignoreLines returns the patterns of a .dockerignore, without comments
// and blanks.
func ignoreLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		if l := strings.TrimSpace(s.Text()); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}
