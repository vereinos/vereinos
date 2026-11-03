package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// stubDocker logs every call to $STUB_LOG. "build" fails with $STUB_MSG
// until call number $STUB_OK; everything but "info" and "build" fails, so
// the script stops after the builds and runs its cleanup.
const stubDocker = `#!/bin/sh
echo "$*" >>"$STUB_LOG"
case $1 in
info) exit 0 ;;
build)
	n=$(($(cat "$STUB_COUNT" 2>/dev/null || echo 0) + 1))
	echo "$n" >"$STUB_COUNT"
	[ "$n" -ge "$STUB_OK" ] && exit 0
	echo "ERROR: failed to solve: $STUB_MSG"
	exit 1 ;;
*) exit 1 ;;
esac
`

// checkout copies scripts/browsercheck into a fresh tree with an imkerei
// module, so each copy is its own checkout with its own path.
func checkout(t *testing.T, name string) string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "browsercheck"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), name)
	for path, content := range map[string]string{
		"scripts/browsercheck":        string(script),
		"modules/imkerei/Dockerfile":  "FROM scratch\n",
		"modules/imkerei/module.json": `{"memory_mb": 64, "cpu": 0.5}` + "\n",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type stubRun struct {
	calls  []string
	builds int
	log    string // build.log of the run
	code   int
}

func runBrowsercheck(t *testing.T, root string, okAt int, msg string) stubRun {
	t.Helper()
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, "docker"), []byte(stubDocker), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command("sh", filepath.Join(root, "scripts", "browsercheck"), "--out", out)
	cmd.Env = append(os.Environ(),
		"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"),
		"STUB_LOG="+filepath.Join(stub, "log"),
		"STUB_COUNT="+filepath.Join(stub, "count"),
		"STUB_OK="+strconv.Itoa(okAt),
		"STUB_MSG="+msg,
	)
	err := cmd.Run()
	r := stubRun{}
	if ee, ok := err.(*exec.ExitError); ok {
		r.code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(stub, "log"))
	r.calls = strings.Split(strings.TrimSpace(string(calls)), "\n")
	for _, c := range r.calls {
		if strings.HasPrefix(c, "build ") {
			r.builds++
		}
	}
	log, _ := os.ReadFile(filepath.Join(out, "build.log"))
	r.log = string(log)
	return r
}

// Parallel runs from two worktrees use their own image tags, container
// and network names, and each run removes only its own (docs/browserpruefung.md).
func TestBrowsercheckNamesPerCheckout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	tagOf := regexp.MustCompile(` -t vereinos-browsercheck/(imkerei|testcore|runner):([a-z0-9-]+) `)
	ids := map[string]string{}
	for _, name := range []string{"wt-a", "wt-b"} {
		r := runBrowsercheck(t, checkout(t, name), 1, "")
		if r.code != 2 || r.builds != 3 {
			t.Fatalf("%s: exit %d with %d builds, want exit 2 after 3 builds; calls %q", name, r.code, r.builds, r.calls)
		}
		id := ""
		for _, c := range r.calls {
			if m := tagOf.FindStringSubmatch(c + " "); m != nil {
				if id != "" && m[2] != id {
					t.Errorf("%s: tags %q and %q differ within one run", name, id, m[2])
				}
				id = m[2]
			}
		}
		if !regexp.MustCompile(`^[0-9a-f]{8}-` + name + `$`).MatchString(id) {
			t.Fatalf("%s: tag %q, want <hash>-%s", name, id, name)
		}
		ids[name] = id
		own := "vos-bc-" + id[:8] + "-"
		removed := 0
		for _, c := range r.calls {
			f := strings.Fields(c)
			switch {
			case len(f) > 2 && f[0] == "rm" && f[1] == "-f":
				for _, n := range f[2:] {
					removed++
					if !strings.HasPrefix(n, own) {
						t.Errorf("%s: removes container %q, not its own (%s…)", name, n, own)
					}
				}
			case len(f) > 2 && f[0] == "network" && (f[1] == "rm" || f[1] == "create"):
				if n := f[len(f)-1]; !strings.HasPrefix(n, own) {
					t.Errorf("%s: network %q, not its own (%s…)", name, n, own)
				}
			case len(f) > 1 && f[0] == "image", len(f) > 1 && f[0] == "rmi", strings.Contains(c, "prune"):
				t.Errorf("%s: deletes images: %q", name, c)
			}
		}
		if removed != 3 {
			t.Errorf("%s: cleanup removed %d containers, want 3", name, removed)
		}
	}
	if ids["wt-a"][:8] == ids["wt-b"][:8] {
		t.Errorf("both checkouts hash to %s", ids["wt-a"][:8])
	}
}

// Only BuildKit's lost snapshot is retried, and only once.
func TestBrowsercheckBuildRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	const snapshot = "parent snapshot sha256:0123 does not exist: not found"
	for _, tc := range []struct {
		name    string
		okAt    int
		msg     string
		builds  int
		retried bool
		built   bool // all three images built, the script stopped later
	}{
		{"first try", 1, snapshot, 3, false, true},
		{"snapshot once", 2, snapshot, 4, true, true},
		{"snapshot twice", 3, snapshot, 2, true, false},
		{"other error", 2, "go build failed", 1, false, false},
	} {
		r := runBrowsercheck(t, checkout(t, "wt"), tc.okAt, tc.msg)
		retried := strings.Contains(r.log, "wird einmal wiederholt")
		built := strings.Contains(strings.Join(r.calls, "\n"), "network create")
		if r.code != 2 || r.builds != tc.builds || retried != tc.retried || built != tc.built {
			t.Errorf("%s: exit %d, %d builds, retried %v, built %v; want exit 2, %d, %v, %v",
				tc.name, r.code, r.builds, retried, built, tc.builds, tc.retried, tc.built)
		}
	}
}
