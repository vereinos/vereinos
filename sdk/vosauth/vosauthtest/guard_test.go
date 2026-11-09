package vosauthtest_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// root is the root of the repository.
const root = "../../.."

const (
	testKeys = "codeberg.org/oerm/vereinos/sdk/vosauth/vosauthtest"
	// fakeCore is the end of the path of a module's fake core
	// (modules/chat/internal/fakecore).
	fakeCore = "/internal/fakecore"
)

// programs returns the directories of every program that ships: the core's
// and each module's. core/cmd/vos-testcore is the core of the browser
// check and ships nowhere.
func programs(t *testing.T) []string {
	t.Helper()
	var dirs []string
	for _, pattern := range []string{"core/cmd/*", "modules/*/cmd/*"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range found {
			if filepath.Base(d) == "vos-testcore" {
				continue
			}
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				rel, err := filepath.Rel(root, d)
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

// TestNotInPrograms: no program links the test keys or a fake core, so
// they never sign anything in production.
func TestNotInPrograms(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the guard needs the go command: %v", err)
	}
	for _, prog := range programs(t) {
		cmd := exec.Command(gobin, "list", "-deps", prog)
		cmd.Dir = root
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

// TestNotInBuildContexts: the allowlist !sdk/vosauth of a module's image
// build would take the test keys along, and !modules/<id> its fake core;
// each Dockerfile.dockerignore has to leave them out.
func TestNotInBuildContexts(t *testing.T) {
	ignores, err := filepath.Glob(filepath.Join(root, "modules/*/Dockerfile.dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ignores) < 2 {
		t.Fatalf("only %d Dockerfile.dockerignore found", len(ignores))
	}
	for _, path := range ignores {
		lines := ignoreLines(t, path)
		want := []string{"sdk/vosauth/vosauthtest"}
		module := filepath.Base(filepath.Dir(path))
		if _, err := os.Stat(filepath.Join(root, "modules", module, "internal/fakecore")); err == nil {
			want = append(want, "modules/"+module+"/internal/fakecore")
		}
		for _, w := range want {
			if !slices.Contains(lines, w) {
				t.Errorf("%s lacks the line %s", path, w)
			}
		}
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
