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

// TestInstallShNextSteps runs the part of install.sh after the
// installation: the DNS records only with --domain, without it no
// placeholder but the way to set the domain later.
func TestInstallShNextSteps(t *testing.T) {
	needSh(t)
	src := read(t, "install.sh")
	const marker = "# --- Next steps ---"
	i := strings.Index(src, marker)
	if i < 0 {
		t.Fatalf("install.sh has no %q", marker)
	}
	bin := fakeBin(t, map[string]string{
		"ip": `case "$*" in
"-o -4 addr show scope global") echo '2: eth0    inet 203.0.113.7/24 brd 203.0.113.255 scope global eth0\       valid_lft forever preferred_lft forever' ;;
esac`,
		"systemctl":  "exit 0",
		"journalctl": "exit 0",
	})
	for _, tc := range []struct {
		name, domain string
		want, not    []string
	}{
		{"with domain", "verein.example",
			[]string{"DNS records at your domain provider", "verein.example               A     203.0.113.7", "*.verein.example", "https://verein.example/einrichten"},
			[]string{"<your domain>", "ssh -L"}},
		{"without domain", "",
			[]string{"No domain yet", "Club →\nDomain and certificates", "--domain <domain>", "ssh -L 8300:localhost:8300", "http://localhost:8300/einrichten", "sudo vos-core backup keygen"},
			[]string{"<your domain>", "DNS records at", "203.0.113.7"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			head := "set -eu\nCODE_WAIT=0\nname=vereinos_2026.11.0_amd64.deb\ndomain='" + tc.domain + "'\n"
			path := filepath.Join(t.TempDir(), "next.sh")
			if err := os.WriteFile(path, []byte(head+src[i:]), 0o755); err != nil {
				t.Fatal(err)
			}
			stdout, _ := runSh(t, path, bin, nil)
			for _, w := range tc.want {
				if !strings.Contains(stdout, w) {
					t.Errorf("missing %q:\n%s", w, stdout)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(stdout, n) {
					t.Errorf("has %q:\n%s", n, stdout)
				}
			}
		})
	}
}

// TestInstallShDomainOverLocalPublicURL runs the --domain check of
// install.sh against an existing public_url: a local test address
// (localhost or <name>.localhost) may give way to the domain, another
// domain may not.
func TestInstallShDomainOverLocalPublicURL(t *testing.T) {
	needSh(t)
	src := read(t, "install.sh")
	start := strings.Index(src, "if [ -n \"$domain\" ]; then")
	end := strings.Index(src, "# The system-wide Docker daemon")
	if start < 0 || end < start {
		t.Fatal("install.sh has no --domain check before the Docker part")
	}
	cfg := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(cfg, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	check := strings.ReplaceAll(src[start:end], "/etc/vereinos/core.json", cfg)
	for _, tc := range []struct {
		current string
		ok      bool
	}{
		{"http://localhost:8300", true},
		{"http://verein.localhost:8300", true},
		{"http://a.b.localhost", true},
		{"https://verein.example", true},
		{"https://other.example", false},
	} {
		t.Run(tc.current, func(t *testing.T) {
			bin := fakeBin(t, map[string]string{"vos-core": "echo '" + tc.current + "'"})
			script := "set -eu\nfail() { printf 'install.sh: %s\\n' \"$*\" >&2; exit 2; }\ndomain='verein.example'\n" + check
			path := filepath.Join(t.TempDir(), "domain.sh")
			if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			cmd := exec.Command("sh", path)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.Stderr = &stderr
			err := cmd.Run()
			if tc.ok && err != nil {
				t.Fatalf("refused: %v\n%s", err, stderr.String())
			}
			if !tc.ok && (err == nil || !strings.Contains(stderr.String(), "public_url is already "+tc.current)) {
				t.Fatalf("not refused: %v\n%s", err, stderr.String())
			}
		})
	}
}
