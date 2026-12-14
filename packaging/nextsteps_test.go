package packaging

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func needSh(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh")
	}
}

// fakeBin writes each program as a shell script into a new directory and
// returns it.
func fakeBin(t *testing.T, programs map[string]string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range programs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func runSh(t *testing.T, path, bin string, env []string, args ...string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("sh", append([]string{path}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, "VOS_INSTALL_SH=") })
	cmd.Env = append(cmd.Env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Env = append(cmd.Env, env...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %v: %v\nstdout:\n%s\nstderr:\n%s", filepath.Base(path), args, err, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String()
}

// TestPostinstNextSteps runs postinst configure of a first installation:
// it prints its "Next steps" only without install.sh, which prints its own.
func TestPostinstNextSteps(t *testing.T) {
	needSh(t)
	bin := fakeBin(t, map[string]string{
		"systemd-sysusers":   "exit 0",
		"systemd-tmpfiles":   "exit 0",
		"id":                 "echo 999",
		"usermod":            "exit 0",
		"vos-core":           "exit 0",
		"deb-systemd-helper": "exit 0",
		"deb-systemd-invoke": "exit 0",
		"systemctl":          "exit 3",
	})
	dir := t.TempDir()
	script := read(t, "maintscripts/postinst")
	for from, to := range map[string]string{
		"/etc/vereinos/core.json": filepath.Join(dir, "core.json"),
		"/etc/subuid":             filepath.Join(dir, "subuid"),
		"/etc/subgid":             filepath.Join(dir, "subgid"),
		"/run/systemd/system":     filepath.Join(dir, "no-systemd"),
	} {
		if !strings.Contains(script, from) {
			t.Fatalf("postinst does not name %s", from)
		}
		script = strings.ReplaceAll(script, from, to)
	}
	path := filepath.Join(dir, "postinst")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		env   []string
		args  []string
		steps bool
	}{
		{"by hand", nil, []string{"configure", ""}, true},
		{"from install.sh", []string{"VOS_INSTALL_SH=1"}, []string{"configure", ""}, false},
		{"update", nil, []string{"configure", "2026.10.0"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _ := runSh(t, path, bin, tc.env, tc.args...)
			if got := strings.Contains(stdout, "Next steps"); got != tc.steps {
				t.Errorf("Next steps shown = %v, want %v:\n%s", got, tc.steps, stdout)
			}
			if tc.steps && !strings.Contains(stdout, "sudo systemctl restart vos-core") {
				t.Errorf("restart names another unit:\n%s", stdout)
			}
		})
	}
}
