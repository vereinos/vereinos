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

// needTools skips the test when a tool is missing, or fails it when
// scripts/check runs it on the host (VOS_TEST_RELEASE_SIGN).
func needTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("VOS_TEST_RELEASE_SIGN") != "" {
				t.Fatal("no " + tool)
			}
			t.Skip("no " + tool)
		}
	}
}

// guideBlock returns the first ```sh block after heading in the guide that
// sets the version (v=<version> or v=2026.12.5), with that line set to
// version. Blocks before it (such as installing missing programs) are
// skipped.
func guideBlock(t *testing.T, guide, heading, version string) string {
	t.Helper()
	_, after, ok := strings.Cut(guide, "\n"+heading+"\n")
	if !ok {
		t.Fatalf("docs/installation.md has no heading %q", heading)
	}
	placeholder := regexp.MustCompile(`(?m)^v=(<[^>]*>|[0-9]+\.[0-9]+\.[0-9]+)$`)
	for {
		_, after, ok = strings.Cut(after, "```sh\n")
		if !ok {
			t.Fatalf("no sh block setting v= after %q", heading)
		}
		var block string
		block, after, ok = strings.Cut(after, "\n```")
		if !ok {
			t.Fatalf("sh block after %q is not closed", heading)
		}
		switch n := len(placeholder.FindAllString(block, -1)); n {
		case 0:
			continue
		case 1:
			return placeholder.ReplaceAllString(block, "v="+version)
		default:
			t.Fatalf("block after %q has %d lines v=…, want 1", heading, n)
		}
	}
}

// checkShortWayFirst checks that the guide leads with the short way and that
// its get.sh command names the same release as the detailed block.
func checkShortWayFirst(t *testing.T, guide string) {
	t.Helper()
	short := strings.Index(guide, "\n## Kurzer Weg\n")
	detailed := strings.Index(guide, "\n## Selbst prüfen (ausführlicher Weg)\n")
	if short < 0 || detailed < 0 || short > detailed {
		t.Fatalf("want ## Kurzer Weg before ## Selbst prüfen (ausführlicher Weg), at %d and %d", short, detailed)
	}
	v := regexp.MustCompile(`(?m)^v=([0-9]+\.[0-9]+\.[0-9]+)$`).FindStringSubmatch(guide[detailed:])
	if v == nil {
		t.Fatal("the detailed block names no version v=YYYY.M.N")
	}
	getSh := regexp.MustCompile(`https://github\.com/vereinos/vereinos/releases/download/v([^/\s]+)/get\.sh`).FindAllStringSubmatch(guide[short:detailed], -1)
	if len(getSh) == 0 {
		t.Fatal("the short way has no get.sh command")
	}
	for _, m := range getSh {
		if m[1] != v[1] {
			t.Errorf("the short way loads get.sh of %s, the detailed block installs %s", m[1], v[1])
		}
	}
}

const curlStub = `#!/bin/sh
# Serves the last path element of the URL from $VOS_TEST_SERVER like
# curl -f: a missing file is an error and writes nothing.
out= url=
while [ $# -gt 0 ]; do
	case $1 in
	-o) out=$2; shift 2 ;;
	-*) shift ;;
	*) url=$1; shift ;;
	esac
done
printf '%s\n' "$url" >>"$VOS_TEST_LOG.curl"
[ -n "$out" ] || out=${url##*/}
src=$VOS_TEST_SERVER/${url##*/}
[ -f "$src" ] || { echo "curl: (22) The requested URL returned error: 404" >&2; exit 22; }
cp "$src" "$out"
`

const sudoStub = `#!/bin/sh
printf '%s\n' "$*" >>"$VOS_TEST_LOG"
`

// TestInstallGuide runs the install and update blocks of
// docs/installation.md with stubbed curl and sudo, a throwaway release key
// and the real ssh-keygen and sha256sum: only a signed SHA256SUMS of this
// version with matching lines for the downloaded files lets them install.
func TestInstallGuide(t *testing.T) {
	needTools(t, "sh", "ssh-keygen", "sha256sum", "grep")
	data, err := os.ReadFile("../docs/installation.md")
	if err != nil {
		t.Fatal(err)
	}
	const (
		version = "2026.11.0"
		old     = "2026.10.0"
		deb     = "vereinos_" + version + "_amd64.deb"
		oldDeb  = "vereinos_" + old + "_amd64.deb"
		signers = "https://raw.githubusercontent.com/vereinos/vereinos/v" + version + "/packaging/allowed_signers"
	)
	install := guideBlock(t, string(data), "## Selbst prüfen (ausführlicher Weg)", version)
	if strings.Contains(install, "domain") {
		t.Fatal("the install block handles the domain itself; install.sh asks for it")
	}
	checkShortWayFirst(t, string(data))
	blocks := []struct {
		name, block string
		sudo        string // "" means it must never install
	}{
		{"install", install, "sh install.sh --deb " + deb},
		{"update", guideBlock(t, string(data), "## Update", version), "apt-get install ./" + deb},
	}

	tmp := t.TempDir()
	// arch must not come from the environment of the test.
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "arch=")
	})
	env = append(env, "HOME="+tmp, "SSH_AUTH_SOCK=", "LC_ALL=C")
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

	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"curl": curlStub, "sudo": sudoStub} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	sum := func(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }
	const (
		installSh = "#!/bin/sh\necho install\n"
		pkg       = "package " + version + "\n"
	)

	// served is what the release server has.
	type served struct {
		files map[string]string // served files besides SHA256SUMS(.sig)
		sums  string            // content of SHA256SUMS; "" serves none
		key   string            // key that signs sums; "" serves no .sig
	}
	good := func() served {
		return served{
			files: map[string]string{"install.sh": installSh, deb: pkg, "allowed_signers": allowed},
			sums:  sum(installSh) + "  install.sh\n" + sum(pkg) + "  " + deb + "\n" + sum("x") + "  LICENSE-3RD-PARTY\n",
			key:   releaseKey,
		}
	}

	tests := []struct {
		name    string
		release func() served
		// existing creates the folder of the version before the block runs.
		existing bool
		install  bool
	}{
		{name: "installs", release: good, install: true},
		{name: "changed package", release: func() served {
			r := good()
			r.files[deb] = "tampered\n"
			return r
		}},
		{name: "signed SHA256SUMS of an older version", release: func() served {
			r := good()
			r.files[deb] = "tampered\n"
			r.sums = sum(installSh) + "  install.sh\n" + sum("old package\n") + "  " + oldDeb + "\n"
			return r
		}},
		{name: "package line missing", release: func() served {
			r := good()
			r.sums = sum(installSh) + "  install.sh\n"
			return r
		}},
		{name: "foreign key", release: func() served {
			r := good()
			r.key = foreign
			return r
		}},
		{name: "no signature", release: func() served {
			r := good()
			r.key = ""
			return r
		}},
		{name: "no SHA256SUMS", release: func() served {
			r := good()
			r.sums = ""
			return r
		}},
		{name: "no allowed_signers", release: func() served {
			r := good()
			delete(r.files, "allowed_signers")
			return r
		}},
		{name: "folder of the version exists", release: good, existing: true},
	}
	for _, b := range blocks {
		for i, tt := range tests {
			t.Run(b.name+"/"+tt.name, func(t *testing.T) {
				dir := filepath.Join(tmp, fmt.Sprintf("%s-%d", b.name, i))
				server := filepath.Join(dir, "server")
				work := filepath.Join(dir, "home")
				for _, d := range []string{server, work} {
					if err := os.MkdirAll(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				r := tt.release()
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
				if tt.existing {
					// Leftovers of an earlier attempt must not be checked or installed.
					stale := filepath.Join(work, "vereinos-"+version)
					if err := os.Mkdir(stale, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(stale, deb), []byte("stale\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}

				log := filepath.Join(dir, "sudo.log")
				cmd := exec.Command("sh", "-c", b.block+"\necho shell-still-open\n")
				cmd.Dir = work
				cmd.Env = append(env, "VOS_TEST_SERVER="+server, "VOS_TEST_LOG="+log)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("shell ended: %v\n%s", err, out)
				}
				if !strings.HasSuffix(string(out), "shell-still-open\n") {
					t.Errorf("the block ended the shell:\n%s", out)
				}
				got, err := os.ReadFile(log)
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if !tt.install || b.sudo == "" {
					if len(got) != 0 {
						t.Fatalf("installed although the check should fail: %s\noutput:\n%s", got, out)
					}
					return
				}
				if string(got) != b.sudo+"\n" {
					t.Fatalf("sudo %q, want %q\noutput:\n%s", got, b.sudo, out)
				}
				urls, err := os.ReadFile(log + ".curl")
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(strings.Fields(string(urls)), signers) {
					t.Errorf("allowed_signers not loaded from the Git tag %s; URLs:\n%s", signers, urls)
				}
				if _, err := os.Stat(filepath.Join(work, "vereinos-"+version, deb)); err != nil {
					t.Errorf("package not in the folder of the version: %v", err)
				}
			})
		}
	}
}
