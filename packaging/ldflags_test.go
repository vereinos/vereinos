package packaging

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Go silently ignores -X for a symbol that does not exist, so a stale module
// path in the ldflags would ship a release that reports "dev" and make
// vos-upgrade compare the wrong versions.

// ldflagsFiles are the builds that stamp the version into vos-core.
var ldflagsFiles = []string{"../scripts/release", "../core/cmd/vos-core/Dockerfile.browsercheck"}

// modulePath reads the module line of a go.mod.
func modulePath(gomod []byte) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(gomod))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && f[0] == "module" {
			return f[1], nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", errors.New("no module line")
}

var xFlag = regexp.MustCompile(`-X\s+([^\s"']+)`)

// checkVersionLDFlags requires the -X for the version variable under module
// and no -X for any other symbol path.
func checkVersionLDFlags(module string, data []byte) error {
	want := module + "/core/internal/version.Version="
	found := false
	for _, m := range xFlag.FindAllSubmatch(data, -1) {
		arg := string(m[1])
		if !strings.HasPrefix(arg, want) {
			return fmt.Errorf("-X %s, want -X %s<version>", arg, want)
		}
		found = true
	}
	if !found {
		return fmt.Errorf("no -X %s<version>", want)
	}
	return nil
}

func TestVersionLDFlagsUseModulePath(t *testing.T) {
	gomod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	module, err := modulePath(gomod)
	if err != nil {
		t.Fatalf("go.mod: %v", err)
	}
	version, err := os.ReadFile("../core/internal/version/version.go")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^var Version = `).Match(version) {
		t.Fatal("core/internal/version has no package-level var Version for -X")
	}
	for _, name := range ldflagsFiles {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkVersionLDFlags(module, data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCheckVersionLDFlags(t *testing.T) {
	const mod = "github.com/vereinos/vereinos"
	for _, tc := range []struct {
		name, data string
		ok         bool
	}{
		{"current", `-ldflags "-s -w -X github.com/vereinos/vereinos/core/internal/version.Version=$VERSION"`, true},
		{"old path", `-ldflags "-s -w -X example.org/old/vereinos/core/internal/version.Version=$VERSION"`, false},
		{"one stale of two", "-X github.com/vereinos/vereinos/core/internal/version.Version=a\n-X example.org/old/vereinos/core/internal/version.Version=b", false},
		{"other package", `-X github.com/vereinos/vereinos/core/internal/build.Version=x`, false},
		{"missing", `-ldflags "-s -w -buildid="`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkVersionLDFlags(mod, []byte(tc.data)); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestModulePath(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"module github.com/vereinos/vereinos\n\ngo 1.27\n", "github.com/vereinos/vereinos"},
		{"// comment\nmodule example.com/x\n", "example.com/x"},
		{"go 1.27\n", ""},
	} {
		got, err := modulePath([]byte(tc.in))
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("modulePath(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}
