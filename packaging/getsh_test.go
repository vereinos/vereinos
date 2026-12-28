package packaging

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// releaseGetShLine returns the line of scripts/release that builds the
// version into get.sh.
func releaseGetShLine(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../scripts/release")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, `sed "s/^VOS_VERSION=@VERSION@`) {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("scripts/release has %d sed lines for VOS_VERSION=@VERSION@, want 1", len(lines))
	}
	return lines[0]
}

// buildGetSh runs the sed line of scripts/release on packaging/get.sh, as a
// release build does, and returns the path of the result.
func buildGetSh(t *testing.T, version string) string {
	t.Helper()
	tmpl, err := os.ReadFile("get.sh")
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, "src", "packaging"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "src", "packaging", "get.sh"), tmpl, 0o644); err != nil {
		t.Fatal(err)
	}
	// The line reads $work and $version of scripts/release.
	cmd := exec.Command("sh", "-euc", `work=$1; version=$2; `+releaseGetShLine(t), "sh", work, version)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sed of scripts/release: %v\n%s", err, out)
	}
	return filepath.Join(work, "src", ".get.sh")
}

// TestGetShRelease checks that scripts/release builds the version into
// get.sh, ships it and lists it in SHA256SUMS.
func TestGetShRelease(t *testing.T) {
	needTools(t, "sh", "sed")
	data, err := os.ReadFile("../scripts/release")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	if !strings.Contains(script, "install -m 0755 .get.sh .dist/get.sh\n") {
		t.Error("scripts/release does not install .get.sh as .dist/get.sh (0755)")
	}
	sums := regexp.MustCompile(`(?m)^\s*sha256sum .*>SHA256SUMS'?$`).FindString(script)
	if !slices.Contains(strings.Fields(sums), "get.sh") {
		t.Errorf("get.sh is not in the sha256sum line of scripts/release: %q", sums)
	}
	tmpl, err := os.ReadFile("get.sh")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(tmpl), "@VERSION@"); n != 1 {
		t.Errorf("packaging/get.sh has @VERSION@ %d times, want once (in VOS_VERSION=@VERSION@)", n)
	}
	if n := len(regexp.MustCompile(`(?m)^VOS_VERSION=@VERSION@$`).FindAllString(string(tmpl), -1)); n != 1 {
		t.Errorf("packaging/get.sh has %d lines VOS_VERSION=@VERSION@, want 1", n)
	}
	built, err := os.ReadFile(buildGetSh(t, "2026.12.5"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(built), "@VERSION@") {
		t.Error("@VERSION@ left after the sed of scripts/release")
	}
	if !regexp.MustCompile(`(?m)^VOS_VERSION=2026\.12\.5$`).Match(built) {
		t.Error("no line VOS_VERSION=2026.12.5 after the sed of scripts/release")
	}
}

// TestGetShText checks get.sh as text: no address but the three GitHub
// prefixes, and no variable it does not set itself, so nothing from the
// environment chooses an address, version or key. The only exceptions are
// LC_ALL, LC_MESSAGES and LANG: they choose the language of the texts.
func TestGetShText(t *testing.T) {
	data, err := os.ReadFile("get.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	prefixes := []string{
		"https://github.com/vereinos/vereinos/releases/download/v",
		"https://raw.githubusercontent.com/vereinos/vereinos/v",
		// Only shown as help, never downloaded.
		"https://github.com/vereinos/vereinos/blob/v",
	}
	for _, url := range regexp.MustCompile(`[a-z][a-z0-9+.-]*://[^\s"']*`).FindAllString(script, -1) {
		if !slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(url, p) }) {
			t.Errorf("get.sh has the address %s", url)
		}
	}
	if !strings.Contains(script, "curl -fsSL --proto =https --tlsv1.2 ") {
		t.Error("get.sh does not download with curl -fsSL --proto =https --tlsv1.2")
	}
	if n := len(regexp.MustCompile(`(?m)^\s*curl `).FindAllString(script, -1)); n != 1 {
		t.Errorf("get.sh runs curl in %d places, want 1 (fetch)", n)
	}
	set := map[string]bool{"LC_ALL": true, "LC_MESSAGES": true, "LANG": true}
	for _, re := range []string{`(?m)(?:^|[\s;(])([A-Za-z_][A-Za-z0-9_]*)=`, `read -r ([A-Za-z_][A-Za-z0-9_]*)`, `for ([A-Za-z_][A-Za-z0-9_]*) in `} {
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(script, -1) {
			set[m[1]] = true
		}
	}
	for _, m := range regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`).FindAllStringSubmatch(script, -1) {
		if !set[m[1]] {
			t.Errorf("get.sh reads $%s, which it does not set itself", m[1])
		}
	}
	lines := strings.Split(strings.TrimRight(script, "\n"), "\n")
	if last := lines[len(lines)-1]; last != `main "$@"` {
		t.Errorf("last line of get.sh is %q, want main \"$@\"", last)
	}
}

const getShIDStub = `#!/bin/sh
[ "$1" = -u ] && { echo "$VOS_TEST_UID"; exit 0; }
exec "$VOS_TEST_ID" "$@"
`

const getShDpkgStub = `#!/bin/sh
[ "$1" = --print-architecture ] && { echo "$VOS_TEST_ARCH"; exit 0; }
exit 1
`

// getShInstallStub is the install.sh of the test release: it logs its
// arguments and whether stdin is the terminal-less /dev/null.
const getShInstallStub = `#!/bin/sh
printf '%s\n' "$*" >>"$VOS_TEST_LOG"
exit "${VOS_TEST_INSTALL_EXIT:-0}"
`

// getShAptStub logs its arguments; "install" fails with
// VOS_TEST_APT_FAIL, else it puts the real ssh-keygen and the curl stub
// into the PATH as asked.
const getShAptStub = `#!/bin/sh
printf '%s\n' "$*" >>"$VOS_TEST_LOG.apt"
[ "$1" = install ] || exit 0
[ -z "$VOS_TEST_APT_FAIL" ] || { echo "E: Unable to locate package" >&2; exit 100; }
for p in "$@"; do
	case $p in
	openssh-client) ln -s "$VOS_TEST_SSH_KEYGEN" "$VOS_TEST_EXTRA/ssh-keygen" ;;
	curl) ln -s "$VOS_TEST_CURL" "$VOS_TEST_EXTRA/curl" ;;
	esac
done
`

// TestGetSh runs get.sh with the version built in by scripts/release,
// stubbed curl, id and dpkg, a throwaway release key and the real
// ssh-keygen and sha256sum, without a terminal (setsid): only a signed
// SHA256SUMS of this version with matching lines lets it run install.sh.
func TestGetSh(t *testing.T) {
	needTools(t, "sh", "sed", "setsid", "ssh-keygen", "sha256sum", "grep", "mktemp")
	const (
		version = "2026.12.5"
		signers = "https://raw.githubusercontent.com/vereinos/vereinos/v" + version + "/packaging/allowed_signers"
	)
	getSh := buildGetSh(t, version)
	tmpl, err := filepath.Abs("get.sh")
	if err != nil {
		t.Fatal(err)
	}
	full, err := os.ReadFile(getSh)
	if err != nil {
		t.Fatal(err)
	}
	half := filepath.Join(t.TempDir(), "half.sh")
	if err := os.WriteFile(half, full[:len(full)/2], 0o644); err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	env := append(os.Environ(), "HOME="+tmp, "SSH_AUTH_SOCK=", "LC_ALL=C")
	newKey := func(name string) (key, pub string) {
		key = filepath.Join(tmp, name)
		out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", key).CombinedOutput()
		if err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
		data, err := os.ReadFile(key + ".pub")
		if err != nil {
			t.Fatal(err)
		}
		return key, strings.TrimSpace(string(data))
	}
	releaseKey, releasePub := newKey("release")
	foreign, _ := newKey("foreign")
	allowed := "release@vereinos namespaces=\"vereinos-release\" " + releasePub + "\n"
	fp, err := exec.Command("ssh-keygen", "-lf", releaseKey+".pub").Output()
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := strings.Fields(string(fp))[1]

	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// noCurlBin has the same stubs but curl, which lies in curlDir.
	noCurlBin := filepath.Join(tmp, "nocurl")
	curlDir := filepath.Join(tmp, "curl")
	for _, d := range []string{noCurlBin, curlDir} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{"curl": curlStub, "id": getShIDStub, "dpkg": getShDpkgStub, "apt-get": getShAptStub} {
		for _, d := range []string{bin, noCurlBin} {
			if d == noCurlBin && name == "curl" {
				d = curlDir
			}
			if err := os.WriteFile(filepath.Join(d, name), []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	realID, err := exec.LookPath("id")
	if err != nil {
		t.Fatal(err)
	}
	path := "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
	// minimal has the tools get.sh and the stubs use, but no ssh-keygen,
	// as on a fresh Debian 13.
	minimal := filepath.Join(tmp, "minimal")
	if err := os.Mkdir(minimal, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"sh", "grep", "head", "mktemp", "chmod", "rm", "cat", "cp", "sha256sum", "ln"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p, filepath.Join(minimal, tool)); err != nil {
			t.Fatal(err)
		}
	}
	sshKeygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Fatal(err)
	}
	// minimalSSH is minimal with ssh-keygen: only curl is missing.
	minimalSSH := filepath.Join(tmp, "minimal-ssh")
	if err := os.Mkdir(minimalSSH, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sshKeygen, filepath.Join(minimalSSH, "ssh-keygen")); err != nil {
		t.Fatal(err)
	}

	sum := func(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }
	deb := func(arch string) string { return "vereinos_" + version + "_" + arch + ".deb" }
	pkg := func(arch string) string { return "package " + version + " " + arch + "\n" }

	type served struct {
		files map[string]string // served files besides SHA256SUMS(.sig)
		sums  string            // content of SHA256SUMS; "" serves none
		key   string            // key that signs sums; "" serves no .sig
	}
	good := func() served {
		return served{
			files: map[string]string{
				"install.sh": getShInstallStub, deb("amd64"): pkg("amd64"), deb("arm64"): pkg("arm64"),
				"allowed_signers": allowed,
			},
			sums: sum(getShInstallStub) + "  install.sh\n" + sum(pkg("amd64")) + "  " + deb("amd64") + "\n" +
				sum(pkg("arm64")) + "  " + deb("arm64") + "\n",
			key: releaseKey,
		}
	}

	tests := []struct {
		name    string
		script  string // default: get.sh with the version built in
		args    []string
		release func() served
		uid     string // default 0
		arch    string // default amd64
		exit    int
		install string // arguments of install.sh; "" means not run
		curl    bool   // whether curl may run when install.sh does not
		// noSSH runs without ssh-keygen in the PATH, noCurl without curl;
		// apt-get installs them unless aptFail.
		noSSH, noCurl, aptFail bool
		anyExit                bool     // any exit code will do
		env                    []string // added to the environment
		output                 string   // part of the output
		publicURL              string   // public_url of an installed vos-core
	}{
		{name: "no options", exit: 0, install: "--deb " + deb("amd64")},
		{name: "proxy and yes passed on", args: []string{"-p", "-y"}, exit: 0,
			install: "--deb " + deb("amd64") + " --yes --proxy"},
		{name: "--proxy passed on", args: []string{"--proxy", "--domain", "verein.example"}, exit: 0,
			install: "--deb " + deb("amd64") + " --domain verein.example --proxy"},
		{name: "German", args: []string{"--bogus"}, exit: 2, env: []string{"LC_ALL=", "LANG=de_DE.UTF-8"},
			output: "Es wurde nichts geändert."},
		{name: "LC_ALL=C before LANG", args: []string{"--bogus"}, exit: 2, env: []string{"LANG=de_DE.UTF-8"},
			output: "Nothing was changed."},
		{name: "only curl missing, installed with apt-get", noCurl: true, exit: 0, install: "--deb " + deb("amd64")},
		{name: "ok", args: []string{"--domain", "verein.example"}, exit: 0,
			install: "--deb " + deb("amd64") + " --domain verein.example"},
		{name: "arm64", args: []string{"--domain=verein.example"}, arch: "arm64", exit: 0,
			install: "--deb " + deb("arm64") + " --domain verein.example"},
		{name: "no domain without terminal, --yes", args: []string{"--yes"}, exit: 0,
			install: "--deb " + deb("amd64") + " --yes"},
		{name: "update with a web address, --yes", args: []string{"--yes"}, exit: 0, publicURL: "https://verein.example",
			install: "--deb " + deb("amd64") + " --yes"},
		{name: "update without a web address, --yes", args: []string{"--yes"}, exit: 0, publicURL: "http://localhost:8300",
			install: "--deb " + deb("amd64") + " --yes", output: "no domain yet"},
		{name: "update without a web address, German", args: []string{"--yes"}, exit: 0, publicURL: "http://localhost:8300",
			env: []string{"LC_ALL=", "LANG=de_DE.UTF-8"}, install: "--deb " + deb("amd64") + " --yes", output: "noch keine Domain"},
		{name: "exit code of install.sh", args: []string{"--domain", "verein.example", "--yes"}, exit: 1,
			install: "--deb " + deb("amd64") + " --domain verein.example --yes"},
		{name: "ssh-keygen missing, installed with apt-get", args: []string{"--domain", "verein.example"}, noSSH: true, exit: 0,
			install: "--deb " + deb("amd64") + " --domain verein.example"},
		{name: "ssh-keygen missing, apt-get fails", args: []string{"--domain", "verein.example"}, noSSH: true, aptFail: true, exit: 2},
		{name: "foreign key", release: func() served {
			r := good()
			r.key = foreign
			return r
		}, exit: 2, curl: true, output: "This is not your fault: wait a while and run the command again. If it stays, report it as a security problem. Help: https://github.com/vereinos/vereinos/blob/v" + version + "/docs/installation.md#fehlersuche"},
		{name: "no SHA256SUMS.sig", release: func() served {
			r := good()
			r.key = ""
			return r
		}, exit: 2, curl: true},
		{name: "no allowed_signers", release: func() served {
			r := good()
			delete(r.files, "allowed_signers")
			return r
		}, exit: 2, curl: true},
		{name: "package line missing", release: func() served {
			r := good()
			r.sums = sum(getShInstallStub) + "  install.sh\n" + sum(pkg("arm64")) + "  " + deb("arm64") + "\n"
			return r
		}, exit: 2, curl: true},
		{name: "changed package", release: func() served {
			r := good()
			r.files[deb("amd64")] = "tampered\n"
			return r
		}, exit: 2, curl: true},
		{name: "changed install.sh", release: func() served {
			r := good()
			r.files["install.sh"] = getShInstallStub + "echo tampered\n"
			return r
		}, exit: 2, curl: true},
		{name: "no package", release: func() served {
			r := good()
			delete(r.files, deb("amd64"))
			return r
		}, exit: 2, curl: true, output: "Check that the server reaches the internet (ping -c 1 github.com) and run the command again."},
		{name: "not root", uid: "1000", exit: 2},
		{name: "architecture i386", arch: "i386", exit: 2},
		{name: "unknown option", args: []string{"--version", "2026.1.0"}, exit: 2},
		{name: "domain with leading dash", args: []string{"--domain", "-x"}, exit: 2},
		{name: "domain with space", args: []string{"--domain", "verein example"}, exit: 2},
		{name: "template of the repository", script: tmpl, args: []string{"--domain", "verein.example"}, exit: 2},
		{name: "first half of a download", script: half, args: []string{"--domain", "verein.example"}, anyExit: true},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(tmp, fmt.Sprintf("run-%d", i))
			server := filepath.Join(dir, "server")
			tmpdir := filepath.Join(dir, "tmp")
			work := filepath.Join(dir, "home")
			for _, d := range []string{server, tmpdir, work} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			release := tt.release
			if release == nil {
				release = good
			}
			r := release()
			for name, content := range r.files {
				if err := os.WriteFile(filepath.Join(server, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if r.sums != "" {
				sums := filepath.Join(server, "SHA256SUMS")
				if err := os.WriteFile(sums, []byte(r.sums), 0o644); err != nil {
					t.Fatal(err)
				}
				if r.key != "" {
					cmd := exec.Command("ssh-keygen", "-Y", "sign", "-q", "-f", r.key, "-n", "vereinos-release", sums)
					cmd.Env = env
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("sign: %v\n%s", err, out)
					}
				}
			}
			script := tt.script
			if script == "" {
				script = getSh
			}
			uid, arch := tt.uid, tt.arch
			if uid == "" {
				uid = "0"
			}
			if arch == "" {
				arch = "amd64"
			}
			installExit := "0"
			if tt.exit != 0 && tt.install != "" {
				installExit = fmt.Sprint(tt.exit)
			}
			log := filepath.Join(dir, "install.log")
			extra := filepath.Join(dir, "extra")
			if err := os.Mkdir(extra, 0o755); err != nil {
				t.Fatal(err)
			}
			runPath := path
			if tt.noSSH {
				runPath = "PATH=" + strings.Join([]string{bin, extra, minimal}, string(os.PathListSeparator))
			}
			if tt.noCurl {
				runPath = "PATH=" + strings.Join([]string{noCurlBin, extra, minimal, minimalSSH}, string(os.PathListSeparator))
			}
			if tt.publicURL != "" {
				stub := "#!/bin/sh\n[ \"$*\" = 'config get public_url' ] && echo '" + tt.publicURL + "'\n"
				if err := os.WriteFile(filepath.Join(extra, "vos-core"), []byte(stub), 0o755); err != nil {
					t.Fatal(err)
				}
				runPath = "PATH=" + extra + string(os.PathListSeparator) + strings.TrimPrefix(runPath, "PATH=")
			}
			aptFail := ""
			if tt.aptFail {
				aptFail = "1"
			}
			// setsid: no controlling terminal, so /dev/tty cannot be opened;
			// stdin is the script as with curl | sh.
			f, err := os.Open(script)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			cmd := exec.Command("setsid", append([]string{"sh", "-s", "--"}, tt.args...)...)
			cmd.Stdin = f
			cmd.Dir = work
			cmd.Env = append(env, runPath, "VOS_TEST_EXTRA="+extra, "VOS_TEST_SSH_KEYGEN="+sshKeygen, "VOS_TEST_APT_FAIL="+aptFail,
				"VOS_TEST_ID="+realID, "VOS_TEST_CURL="+filepath.Join(curlDir, "curl"),
				"VOS_TEST_SERVER="+server, "VOS_TEST_LOG="+log, "TMPDIR="+tmpdir,
				"VOS_TEST_UID="+uid, "VOS_TEST_ARCH="+arch, "VOS_TEST_INSTALL_EXIT="+installExit)
			cmd.Env = append(cmd.Env, tt.env...)
			out, err := cmd.CombinedOutput()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if !tt.anyExit && code != tt.exit {
				t.Errorf("exit code %d, want %d\noutput:\n%s", code, tt.exit, out)
			}
			got, err := os.ReadFile(log)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			urls, err := os.ReadFile(log + ".curl")
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			apt, err := os.ReadFile(log + ".apt")
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			wantApt := ""
			if tt.noSSH {
				wantApt = "update -q\ninstall -y -q openssh-client ca-certificates\n"
			}
			if tt.noCurl {
				wantApt = "update -q\ninstall -y -q curl ca-certificates\n"
			}
			if !strings.Contains(string(out), tt.output) {
				t.Errorf("no %q\noutput:\n%s", tt.output, out)
			}
			if string(apt) != wantApt {
				t.Errorf("apt-get %q, want %q\noutput:\n%s", apt, wantApt, out)
			}
			left, err := os.ReadDir(tmpdir)
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 0 {
				t.Errorf("temporary folder left behind: %v", left)
			}
			if tt.install == "" {
				if len(got) != 0 {
					t.Fatalf("install.sh ran although it should not: %s\noutput:\n%s", got, out)
				}
				if !tt.curl && len(urls) != 0 {
					t.Errorf("curl ran:\n%s\noutput:\n%s", urls, out)
				}
				want := "Nothing was changed."
				if len(tt.env) > 0 {
					want = tt.output
				}
				if tt.aptFail {
					want = "get.sh: apt-get could not install openssh-client ca-certificates"
				}
				if tt.exit == 2 && !strings.Contains(string(out), want) {
					t.Errorf("no %q\noutput:\n%s", want, out)
				}
				return
			}
			if string(got) != tt.install+"\n" {
				t.Fatalf("install.sh %q, want %q\noutput:\n%s", got, tt.install, out)
			}
			if !slices.Contains(strings.Fields(string(urls)), signers) {
				t.Errorf("allowed_signers not loaded from the Git tag %s; URLs:\n%s", signers, urls)
			}
			if !strings.Contains(string(out), fingerprint) {
				t.Errorf("fingerprint %s of the release key not shown\noutput:\n%s", fingerprint, out)
			}
			// Without a terminal install.sh could not ask for the domain.
			want := tt.exit == 0 && !strings.Contains(tt.install, "--domain") && !strings.HasPrefix(tt.publicURL, "https:")
			if shown := strings.Contains(string(out), "no domain yet") || strings.Contains(string(out), "noch keine Domain"); shown != want {
				t.Errorf("hint on the domain shown %v, want %v\noutput:\n%s", shown, want, out)
			}
		})
	}
}
