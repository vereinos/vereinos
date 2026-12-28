package packaging

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// installStubs are the programs install.sh calls, as shell scripts. Each
// logs its call into $VOS_TEST_LOG where the tests need it.
var installStubs = map[string]string{
	"id":       `[ "$1" = -u ] && echo 0`,
	"dpkg":     `echo amd64`,
	"dpkg-deb": `case $3 in Package) echo vereinos ;; Architecture) echo amd64 ;; Version) echo 2026.12.5 ;; esac`,
	"stat":     `echo cgroup2fs`,
	"dpkg-query": `for p; do :; done
if [ "$p" = vereinos ]; then
	[ -n "${VOS_TEST_INSTALLED:-}" ] || exit 1
	printf 'install ok installed %s' "$VOS_TEST_INSTALLED"
elif [ -z "${VOS_TEST_NO_DOCKER_IO:-}" ]; then printf 'install ok installed'
fi`,
	"docker":      `[ "$1" != ps ] || printf '%s' "${VOS_TEST_DOCKER_PS:-}"`,
	"timedatectl": `echo yes`,
	"sleep":       `exit 0`,
	"nginx":       `echo "nginx $*" >>"$VOS_TEST_LOG"`,
	"apache2ctl":  `echo "apache2ctl $*" >>"$VOS_TEST_LOG"`,
	"service":     `echo "service $*" >>"$VOS_TEST_LOG"`,
	"ss": `case $2 in
*:80) printf '%s\n' "${VOS_TEST_SS_80:-}" ;;
*:443) printf '%s\n' "${VOS_TEST_SS_443:-}" ;;
esac`,
	"systemctl": `echo "systemctl $*" >>"$VOS_TEST_LOG"
case $* in
"-q is-active vos-core"*) [ -z "${VOS_TEST_CORE_DOWN:-}" ] ;;
"-q is-enabled"* | "-q is-active"*) [ -n "${VOS_TEST_DOCKER:-}" ] ;;
show*) echo inv1 ;;
esac`,
	"apt-get": `echo "apt-get $*" >>"$VOS_TEST_LOG"
[ "$1" != install ] || touch "$VOS_TEST_CONFIG"`,
	"vos-core": `echo "vos-core $*" >>"$VOS_TEST_LOG"
[ "$1" = config ] || exit 0
f=$VOS_TEST_STATE/$3
case $2 in
get)
	if [ -f "$f" ]; then cat "$f"
	else case $3 in public_url) echo http://localhost:8300 ;; tls) echo off ;; addr) echo 127.0.0.1:8300 ;; tls_https_addr) echo :443 ;; *) echo ;; esac
	fi ;;
set) printf '%s\n' "$4" >"$f" ;;
esac`,
	"ip": `[ -z "${VOS_TEST_NOIP:-}" ] || exit 0
case "$*" in
"-o -4 addr show scope global") echo '2: eth0    inet 203.0.113.7/24 brd 203.0.113.255 scope global eth0\       valid_lft forever preferred_lft forever' ;;
esac`,
	"journalctl": `[ -z "${VOS_TEST_CORE_DOWN:-}" ] || exit 0
[ -z "${VOS_TEST_SET_UP:-}" ] || { echo 'level=INFO msg="vos-core listening"'; exit 0; }
echo 'level=INFO msg="vos-core: no administrator account yet, open /einrichten" code=ABCD-EFGH'`,
	// curl is the status of the sign-in of the running vos-core; without
	// VOS_TEST_STATUS it does not answer.
	"curl": `echo "curl $*" >>"$VOS_TEST_LOG"
[ -n "${VOS_TEST_STATUS:-}" ] || exit 7
echo "$VOS_TEST_STATUS"`,
	// getent answers from VOS_TEST_DNS (the domain) and VOS_TEST_DNS_WILD
	// (any name below it); rounds of the check are separated by |.
	"getent": `echo "getent $*" >>"$VOS_TEST_LOG"
[ "$1" = ahostsv4 ] || exit 2
n=$VOS_TEST_STATE/getent.round
if [ "$2" = "$VOS_TEST_DOMAIN" ]; then
	echo $(( $(cat "$n" 2>/dev/null || echo 0) + 1 )) >"$n"
	spec=${VOS_TEST_DNS:-}
else
	spec=${VOS_TEST_DNS_WILD-${VOS_TEST_DNS:-}}
fi
r=$(cat "$n")
fields=$(printf '%s\n' "$spec" | awk -F'|' '{ print NF }')
[ "$r" -le "$fields" ] || r=$fields
[ "$r" -ge 1 ] || exit 2
addrs=$(printf '%s\n' "$spec" | cut -d'|' -f"$r")
[ -n "$addrs" ] || exit 2
for a in $addrs; do echo "$a       STREAM $2"; done`,
}

// installRun describes one run of install.sh against stubs.
type installRun struct {
	args []string
	// answers is what the terminal gives, one line per question; nil means
	// no terminal (TTY cannot be read).
	answers *string
	// realTTY keeps TTY=/dev/tty; the run has no controlling terminal
	// (setsid), so /dev/tty cannot be opened.
	realTTY bool
	env     []string
	ss80    string // output of ss for port 80
	ss443   string
	dns     string // addresses of the domain for getent, rounds split by |
	dnsWild *string
	docker  bool // the system-wide Docker is active
	// noDockerIO: docker.io is not installed (a fresh server).
	noDockerIO bool
	dockerPS   string            // containers docker ps -aq shows
	config     map[string]string // vos-core is installed with these values
	noIP       bool              // no public address on the interfaces
	installed  string            // version of the package vereinos before the run
	setUp      bool              // there is an administrator: no one-time code
	coreDown   bool              // vos-core does not run after the installation
}

type installResult struct {
	out   string   // stdout and stderr
	code  int      // exit code
	calls []string // logged calls of the stubs
	dir   string   // the test directory (webserver/ holds the snippets)
}

// configSets returns the vos-core config set calls.
func (r installResult) configSets() []string {
	var sets []string
	for _, c := range r.calls {
		if strings.HasPrefix(c, "vos-core config set ") {
			sets = append(sets, c)
		}
	}
	return sets
}

func ptr(s string) *string { return &s }

// prepareInstallSh writes install.sh with its paths moved into a new
// directory, the stubs and the package; it returns the script, the
// environment and the package.
func prepareInstallSh(t *testing.T, run installRun) (script string, env []string, deb string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, d := range []string{"systemd", "containers", "state", "bin"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range installStubs {
		write(filepath.Join("bin", name), "#!/bin/sh\n"+body+"\n", 0o755)
	}
	tty := filepath.Join(dir, "no-terminal")
	if run.answers != nil {
		tty = write("answers", *run.answers, 0o644)
	}
	config := filepath.Join(dir, "core.json")
	if run.config != nil {
		write("core.json", "{}", 0o644)
		for k, v := range run.config {
			write(filepath.Join("state", k), v+"\n", 0o644)
		}
	}
	src := read(t, "install.sh")
	replace := []struct{ from, to string }{
		{"/etc/os-release", write("os-release", "ID=debian\nVERSION_ID=\"13\"\n", 0o644)},
		{"/proc/1/comm", write("comm", "systemd\n", 0o644)},
		{"/run/systemd/system", filepath.Join(dir, "systemd")},
		{"/proc/sys/user/max_user_namespaces", write("userns", "1000\n", 0o644)},
		{"/proc/sys/kernel/unprivileged_userns_clone", filepath.Join(dir, "missing")},
		{"/var/lib/docker/containers", filepath.Join(dir, "containers")},
		{"/proc/meminfo", write("meminfo", "MemTotal:        4000000 kB\n", 0o644)},
		{"CONFIG=/etc/vereinos/core.json", "CONFIG=" + config},
		{"WEBSERVER_DIR=/etc/vereinos/webserver", "WEBSERVER_DIR=" + filepath.Join(dir, "webserver")},
		{"CODE_WAIT=30", "CODE_WAIT=1"},
	}
	if !run.realTTY {
		replace = append(replace, struct{ from, to string }{"\nTTY=/dev/tty\n", "\nTTY=" + tty + "\n"})
	}
	for _, r := range replace {
		if !strings.Contains(src, r.from) {
			t.Fatalf("install.sh has no %q", r.from)
		}
		src = strings.ReplaceAll(src, r.from, r.to)
	}
	script = write("install.sh", src, 0o755)
	const pkg = "package 2026.12.5\n"
	deb = write("vereinos_2026.12.5_amd64.deb", pkg, 0o644)
	write("SHA256SUMS", fmt.Sprintf("%x  vereinos_2026.12.5_amd64.deb\n", sha256.Sum256([]byte(pkg))), 0o644)

	env = slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "VOS_") || strings.HasPrefix(e, "LANG=") || strings.HasPrefix(e, "LC_")
	})
	domain := "verein.example"
	for i, a := range run.args {
		if a == "--domain" && i+1 < len(run.args) {
			domain = run.args[i+1]
		}
	}
	env = append(env, "LC_ALL=C",
		"PATH="+filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"VOS_TEST_LOG="+filepath.Join(dir, "calls.log"),
		"VOS_TEST_STATE="+filepath.Join(dir, "state"),
		"VOS_TEST_CONFIG="+config,
		"VOS_TEST_SS_80="+run.ss80, "VOS_TEST_SS_443="+run.ss443,
		"VOS_TEST_DOMAIN="+domain, "VOS_TEST_DNS="+run.dns)
	if run.dnsWild != nil {
		env = append(env, "VOS_TEST_DNS_WILD="+*run.dnsWild)
	}
	if run.docker {
		env = append(env, "VOS_TEST_DOCKER=1")
	}
	if run.noDockerIO {
		env = append(env, "VOS_TEST_NO_DOCKER_IO=1")
	}
	env = append(env, "VOS_TEST_DOCKER_PS="+run.dockerPS)
	if run.noIP {
		env = append(env, "VOS_TEST_NOIP=1")
	}
	env = append(env, "VOS_TEST_INSTALLED="+run.installed)
	if run.setUp {
		env = append(env, "VOS_TEST_SET_UP=1")
	}
	if run.coreDown {
		env = append(env, "VOS_TEST_CORE_DOWN=1")
	}
	env = append(env, run.env...)
	return script, env, deb
}

// finishInstallRun collects the result of a run in dir.
func finishInstallRun(ctx context.Context, t *testing.T, dir string, out []byte, err error) installResult {
	t.Helper()
	if ctx.Err() != nil {
		t.Fatalf("install.sh did not end within the time limit (does it wait for input?)\n%s", out)
	}
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(dir, "calls.log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return installResult{out: string(out), code: code, calls: strings.Split(strings.TrimSpace(string(log)), "\n"), dir: dir}
}

// runInstallSh runs install.sh without a controlling terminal (setsid);
// questions come from run.answers.
func runInstallSh(t *testing.T, run installRun) installResult {
	t.Helper()
	needTools(t, "sh", "setsid")
	script, env, deb := prepareInstallSh(t, run)
	dir := filepath.Dir(script)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "setsid", append([]string{"sh", script, "--deb", deb}, run.args...)...)
	cmd.Env = env
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return finishInstallRun(ctx, t, dir, out.Bytes(), err)
}

func wantIn(t *testing.T, out string, want, not []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	for _, n := range not {
		if strings.Contains(out, n) {
			t.Errorf("has %q:\n%s", n, out)
		}
	}
}

const (
	domainQuestion = "Which web address (domain) should VereinOS use, e.g. club.example? It must be yours (bought from a domain provider). Leave empty to test first:"
	noDomain       = "No web address (domain) yet."
	proxyQuestion  = "Set up VereinOS behind nginx? [y/N]"
	dnsQuestion    = "Enter = check again, w = go on"
	nginxOn443     = `LISTEN 0      511          0.0.0.0:443       0.0.0.0:*    users:(("nginx",pid=812,fd=6),("nginx",pid=811,fd=6))`
	apacheOn80     = `LISTEN 0      511                *:80              *:*    users:(("apache2",pid=901,fd=4))`
)

// TestInstallShDomainQuestion checks the question for the domain: an
// empty answer is the old run without a domain, a valid one the same as
// --domain, at most three tries.
func TestInstallShDomainQuestion(t *testing.T) {
	needSh(t)
	byOption := runInstallSh(t, installRun{args: []string{"--domain", "verein.example"}})
	if byOption.code != 0 {
		t.Fatalf("--domain: exit %d\n%s", byOption.code, byOption.out)
	}
	wantSets := []string{
		"vos-core config set public_url https://verein.example",
		"vos-core config set tls acme",
	}
	if !slices.Equal(byOption.configSets(), wantSets) {
		t.Fatalf("--domain: config set %q, want %q", byOption.configSets(), wantSets)
	}
	for _, tc := range []struct {
		name, answers string
		args          []string
		sets          []string // nil: none
		asked         int
		want, not     []string
	}{
		{name: "empty answer", answers: "\n", asked: 1, want: []string{noDomain}},
		{name: "end of input", answers: "", asked: 1, want: []string{noDomain}},
		{name: "valid", answers: "verein.example\n", sets: wantSets, asked: 1},
		{name: "upper case and dot", answers: "  Verein.Example.  \n", sets: wantSets, asked: 1},
		{name: "two invalid, then valid", answers: "verein example\nverein.example/mitglieder\nverein.example\n", sets: wantSets, asked: 3,
			want: []string{"verein?example is not a domain such as verein.example", "verein.example/mitglieder is not a domain",
				"Type it once more, or press Enter without text to set it up later."}},
		{name: "https:// and / removed", answers: "HTTPS://Verein.Example/\n", sets: wantSets, asked: 1},
		{name: "www: did you mean", answers: "www.verein.example\n\n", sets: wantSets, asked: 1,
			want: []string{"VereinOS uses the address without www. Did you mean verein.example? [Y/n]"}},
		{name: "www kept", answers: "http://www.verein.example\nn\n", asked: 1, sets: []string{
			"vos-core config set public_url https://www.verein.example", "vos-core config set tls acme"}},
		{name: "three invalid", answers: "verein\nlocalhost\n1.2.3\nverein.example\n", asked: 3,
			want: []string{"localhost gets no certificate", "Continuing without a web address", noDomain}},
		{name: "control characters are not shown", answers: "\x1b[31mred\n\n", asked: 2, not: []string{"\x1b[31m"}},
		{name: "--domain is not asked", answers: "other.example\n", args: []string{"--domain", "verein.example"}, sets: wantSets},
		{name: "-y is not asked", answers: "verein.example\n", args: []string{"-y"}, want: []string{noDomain}},
		{name: "--yes is not asked", answers: "verein.example\n", args: []string{"--yes"}, want: []string{noDomain}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, installRun{args: tc.args, answers: ptr(tc.answers)})
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			if !slices.Equal(r.configSets(), tc.sets) {
				t.Errorf("config set %q, want %q\n%s", r.configSets(), tc.sets, r.out)
			}
			if n := strings.Count(r.out, domainQuestion); n != tc.asked {
				t.Errorf("asked %d times, want %d\n%s", n, tc.asked, r.out)
			}
			wantIn(t, r.out, tc.want, tc.not)
		})
	}
}

// TestInstallShSecondRunURL checks a second run with a terminal: an https
// public_url that is a plain domain is taken without asking, one with a port
// is asked for instead of failing.
func TestInstallShSecondRunURL(t *testing.T) {
	needSh(t)
	r := runInstallSh(t, installRun{answers: ptr("\n"), config: map[string]string{"public_url": "https://verein.example", "tls": "acme"}})
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	wantIn(t, r.out, []string{"VereinOS uses the web address verein.example already."}, []string{domainQuestion})
	r = runInstallSh(t, installRun{answers: ptr("\n"), config: map[string]string{"public_url": "https://verein.example:8443"}})
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	wantIn(t, r.out, []string{domainQuestion}, []string{"is not a domain"})
}

// TestInstallShUpdate checks the end of a run on a server that has VereinOS
// already: short when it is set up and gets no new address, else as after the
// first installation.
func TestInstallShUpdate(t *testing.T) {
	needSh(t)
	german := []string{"LC_ALL=", "LANG=de_DE.UTF-8"}
	withAddress := map[string]string{"public_url": "https://verein.example", "tls": "acme"}
	behindNginx := map[string]string{"public_url": "https://verein.example", "tls": "off", "trusted_proxies": "127.0.0.1,::1"}
	local := map[string]string{"public_url": "http://localhost:8300"}
	// Only for the first installation, or for the setup of an address.
	long := []string{noDomain, "Without a web address", "ssh -L", "No one-time code", "one-time code", "DNS records", dnsQuestion, "Next steps:",
		"Noch keine Internetadresse", "Ohne Internetadresse", "Einmal-Code", "DNS-Einträge", "Nächste Schritte:"}
	for _, tc := range []struct {
		name      string
		run       installRun
		sets      []string
		want, not []string
	}{
		{name: "address, --yes", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.4", setUp: true},
			want: []string{"Updated to 2026.12.5.\nOpen VereinOS in the browser as usual: https://verein.example\n"}, not: long},
		{name: "address, --yes, German", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.4", setUp: true, env: german},
			want: []string{"Aktualisiert auf 2026.12.5.\nÖffne VereinOS wie gewohnt im Browser: https://verein.example\n"}, not: long},
		{name: "address, console", run: installRun{answers: ptr(""), config: withAddress, installed: "2026.12.4", setUp: true},
			want: []string{"Updated to 2026.12.5.\nOpen VereinOS in the browser as usual: https://verein.example\n"}, not: long},
		{name: "same address with --domain", run: installRun{args: []string{"--domain", "verein.example"}, config: withAddress, installed: "2026.12.4", setUp: true},
			want: []string{"Updated to 2026.12.5."}, not: long},
		{name: "behind nginx, --yes", run: installRun{args: []string{"--yes"}, ss443: nginxOn443, config: behindNginx, installed: "2026.12.4", setUp: true},
			want: []string{"Updated to 2026.12.5."}, not: long},
		{name: "same version", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.5", setUp: true},
			want: []string{"VereinOS 2026.12.5 is installed already.\nOpen VereinOS"}, not: append([]string{"Updated to"}, long...)},
		{name: "same version, German", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.5", setUp: true, env: german},
			want: []string{"VereinOS 2026.12.5 ist schon installiert.\n"}, not: append([]string{"Aktualisiert"}, long...)},
		{name: "no address", run: installRun{args: []string{"--yes"}, config: local, installed: "2026.12.4", setUp: true},
			want: []string{"Updated to 2026.12.5.\nOpen VereinOS in the browser as usual.\n"}, not: append([]string{"localhost"}, long...)},
		{name: "no address, German", run: installRun{args: []string{"--yes"}, config: local, installed: "2026.12.4", setUp: true, env: german},
			want: []string{"Aktualisiert auf 2026.12.5.\nÖffne VereinOS wie gewohnt im Browser.\n"}, not: append([]string{"localhost"}, long...)},
		{name: "new address", run: installRun{args: []string{"--domain", "verein.example"}, config: local, installed: "2026.12.4", setUp: true},
			sets: []string{"vos-core config set public_url https://verein.example", "vos-core config set tls acme"},
			want: []string{"DNS records at your domain provider", "Next steps:"}, not: []string{"Updated to"}},
		{name: "not set up yet", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.4"},
			want: []string{"Enter this one-time code (valid 60 minutes, once): ABCD-EFGH"}, not: []string{"Updated to"}},
		{name: "not set up yet, German", run: installRun{args: []string{"--yes"}, config: local, installed: "2026.12.4", env: german},
			want: []string{"Gib diesen Einmal-Code ein (60 Minuten gültig, einmal): ABCD-EFGH"}, not: []string{"Aktualisiert auf"}},
		{name: "vos-core down", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.4", setUp: true, coreDown: true},
			want: []string{"vos-core is not running. The reason shows: sudo journalctl -u vos-core"}, not: append([]string{"Updated to", "as usual"}, long...)},
		{name: "vos-core down, German", run: installRun{args: []string{"--yes"}, config: withAddress, installed: "2026.12.5", setUp: true, coreDown: true, env: german},
			want: []string{"vos-core läuft nicht. Den Grund zeigt: sudo journalctl -u vos-core"}, not: append([]string{"Aktualisiert auf", "schon installiert", "wie gewohnt"}, long...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, tc.run)
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			if !slices.Equal(r.configSets(), tc.sets) {
				t.Errorf("config set %q, want %q", r.configSets(), tc.sets)
			}
			wantIn(t, r.out, tc.want, tc.not)
		})
	}
}

// TestInstallShUsedCode runs the installed version once more on a server
// where vos-core has not restarted since the setup: its journal still shows
// the used one-time code, so the running vos-core decides.
func TestInstallShUsedCode(t *testing.T) {
	needSh(t)
	const (
		done  = `VOS_TEST_STATUS={"setup_required":false,"public_origin":"https://verein.example","authenticated":false}`
		open  = `VOS_TEST_STATUS={"setup_required":true,"public_origin":"https://verein.example","authenticated":false}`
		https = "--connect-to ::127.0.0.1:443 https://verein.example/api/v1/auth/status"
	)
	acme := map[string]string{"public_url": "https://verein.example", "tls": "acme"}
	nginx := map[string]string{"public_url": "https://verein.example", "tls": "off", "trusted_proxies": "127.0.0.1,::1"}
	local := map[string]string{"public_url": "http://localhost:8300"}
	german := []string{"LC_ALL=", "LANG=de_DE.UTF-8"}
	long := []string{"ABCD-EFGH", "one-time code", "Einmal-Code", "ssh -L", "DNS records", "DNS-Einträge", "Next steps:", "Nächste Schritte:"}
	code := []string{"Enter this one-time code (valid 60 minutes, once): ABCD-EFGH", "Next steps:"}
	for _, tc := range []struct {
		name      string
		config    map[string]string
		env       []string
		asks      string // end of the call of curl
		want, not []string
	}{
		{name: "used", config: acme, env: []string{done}, asks: https,
			want: []string{"VereinOS 2026.12.5 is installed already.\nOpen VereinOS in the browser as usual: https://verein.example\n"}, not: long},
		{name: "used, German", config: acme, env: append([]string{done}, german...), asks: https,
			want: []string{"VereinOS 2026.12.5 ist schon installiert.\nÖffne VereinOS wie gewohnt im Browser: https://verein.example\n"}, not: long},
		{name: "used, behind nginx", config: nginx, env: []string{done}, asks: "--connect-to ::127.0.0.1:8300 http://verein.example/api/v1/auth/status",
			want: []string{"VereinOS 2026.12.5 is installed already."}, not: long},
		{name: "used, no address", config: local, env: []string{done}, asks: "--connect-to ::127.0.0.1:8300 http://localhost:8300/api/v1/auth/status",
			want: []string{"VereinOS 2026.12.5 is installed already.\nOpen VereinOS in the browser as usual.\n"}, not: long},
		{name: "still open", config: acme, env: []string{open}, asks: https, want: code, not: []string{"installed already"}},
		{name: "no answer", config: acme, asks: https, want: code, not: []string{"installed already"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, installRun{args: []string{"--yes"}, config: tc.config, installed: "2026.12.5", env: tc.env})
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			wantIn(t, r.out, tc.want, tc.not)
			if sets := r.configSets(); len(sets) != 0 {
				t.Errorf("config set %q", sets)
			}
			asked := false
			for _, c := range r.calls {
				asked = asked || strings.HasPrefix(c, "curl ") && strings.HasSuffix(c, tc.asks)
				if strings.HasPrefix(c, "systemctl ") && strings.Contains(c, "restart") {
					t.Errorf("restarts a service: %s", c)
				}
			}
			if !asked {
				t.Errorf("no curl call ends with %q: %q", tc.asks, r.calls)
			}
		})
	}
}

// TestInstallShNoTerminal runs install.sh with the real /dev/tty but no
// controlling terminal: it asks nothing and does not wait.
func TestInstallShNoTerminal(t *testing.T) {
	needSh(t)
	r := runInstallSh(t, installRun{realTTY: true})
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	wantIn(t, r.out, []string{noDomain}, []string{domainQuestion, "[Y/n]"})
	if sets := r.configSets(); len(sets) != 0 {
		t.Errorf("config set %q without a domain", sets)
	}
}

// TestInstallShLanguage checks the choice of the language: the first of
// LC_ALL, LC_MESSAGES and LANG that is set.
func TestInstallShLanguage(t *testing.T) {
	needSh(t)
	for _, tc := range []struct {
		name string
		env  []string
		de   bool
	}{
		{"LANG=de", []string{"LC_ALL=", "LANG=de_DE.UTF-8"}, true},
		{"LC_MESSAGES=de", []string{"LC_ALL=", "LC_MESSAGES=de_AT.UTF-8", "LANG=en_US.UTF-8"}, true},
		{"LC_ALL=C before LANG=de", []string{"LC_ALL=C", "LANG=de_DE.UTF-8"}, false},
		{"LC_MESSAGES=en before LANG=de", []string{"LC_ALL=", "LC_MESSAGES=en_GB.UTF-8", "LANG=de_DE.UTF-8"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, installRun{answers: ptr("\n"), env: tc.env})
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			german := []string{
				"Unter welcher Internetadresse (Domain) soll VereinOS erreichbar sein, z. B. verein.example? Sie muss dir gehören (z. B. bei einem Domain-Anbieter gekauft). Leer lassen, wenn du erst testen willst:",
				"Noch keine Internetadresse (Domain).", "(nicht hier) in einem Terminal eingeben (Windows: PowerShell):", "Nächste Schritte:",
				"Später, in Ruhe: Richte im Browser die Backups ein (Verwaltung → Backup, „Backup einrichten“).",
				"Gib diesen Einmal-Code ein (60 Minuten gültig, einmal): ABCD-EFGH",
			}
			english := []string{domainQuestion, noDomain, "(not here), type in a terminal (Windows: PowerShell):", "Next steps:"}
			if tc.de {
				wantIn(t, r.out, german, english)
			} else {
				wantIn(t, r.out, english, german)
			}
		})
	}
	t.Run("failure in German", func(t *testing.T) {
		r := runInstallSh(t, installRun{args: []string{"--domain", "localhost"}, env: []string{"LC_ALL=", "LANG=de_DE.UTF-8"}})
		if r.code != 2 {
			t.Fatalf("exit %d\n%s", r.code, r.out)
		}
		wantIn(t, r.out, []string{"localhost bekommt kein Zertifikat", "Es wurde nichts geändert."}, []string{"Nothing was changed."})
	})
}

// foreignServiceCalls returns the calls that would change a web server:
// nginx, apache2ctl, service, or systemctl reload/restart of anything but
// vos-core.
func foreignServiceCalls(calls []string) []string {
	var bad []string
	for _, c := range calls {
		f := strings.Fields(c)
		switch {
		case len(f) == 0:
		case f[0] == "nginx", f[0] == "apache2ctl", f[0] == "service":
			bad = append(bad, c)
		case f[0] == "systemctl" && slices.ContainsFunc(f, func(w string) bool { return strings.Contains(w, "reload") || strings.Contains(w, "restart") }) &&
			c != "systemctl restart vos-core.service":
			bad = append(bad, c)
		}
	}
	return bad
}

// TestInstallShProxy checks a web server on port 80/443: without a domain
// only a hint, with a domain the offer to run behind it.
func TestInstallShProxy(t *testing.T) {
	needSh(t)
	proxySets := []string{
		"vos-core config set public_url https://verein.example",
		"vos-core config set tls off",
		"vos-core config set trusted_proxies 127.0.0.1,::1",
	}
	domain := []string{"--domain", "verein.example"}
	for _, tc := range []struct {
		name          string
		run           installRun
		exit          int
		sets          []string
		files         []string // snippets written
		asked         bool     // the proxy question was asked
		want, not     []string
		nginx, apache []string // in the snippet
		noRestart     bool     // vos-core keeps running
	}{
		{name: "no", run: installRun{args: domain, answers: ptr("n\n"), ss443: nginxOn443}, exit: 2, asked: true,
			want: []string{"Port 443 is used by nginx already. VereinOS can run behind nginx (reverse proxy), but that is work for someone who knows nginx",
				"you need certificates for verein.example and *.verein.example (wildcard)",
				"install.sh: cancelled. VereinOS needs ports 80 and 443 for itself: use a fresh server, or switch off nginx (systemctl stop nginx, then systemctl disable nginx) and run the command again.",
				"Nothing was changed."}},
		{name: "Enter is no", run: installRun{args: domain, answers: ptr("\n"), ss443: nginxOn443}, exit: 2, asked: true,
			want: []string{"cancelled. VereinOS needs ports 80 and 443"}},
		{name: "end of input", run: installRun{args: domain, answers: ptr(""), ss443: nginxOn443}, exit: 2, asked: true,
			want: []string{"Nothing was changed."}},
		{name: "yes", run: installRun{args: domain, answers: ptr("j\n"), ss443: nginxOn443}, sets: proxySets, files: []string{"nginx.conf"}, asked: true,
			want: []string{"Set up nginx: first get the certificates for verein.example and *.verein.example", "ingress.md#zertifikate",
				"/webserver/nginx.conf /etc/nginx/sites-available/vereinos\n", "     nginx -t && systemctl reload nginx\n",
				"Show the file: cat ", "Open in the browser: https://verein.example/einrichten"},
			// The lines are in the file only: the one-time code stays on the screen.
			not: []string{"server_name", "proxy_pass"}},
		{name: "--proxy without terminal", run: installRun{args: append([]string{"--proxy"}, domain...), ss443: nginxOn443},
			sets: proxySets, files: []string{"nginx.conf"},
			nginx: []string{"proxy_set_header Host $host;", "server_name verein.example *.verein.example;",
				"proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;", "client_max_body_size 0;",
				"proxy_pass http://127.0.0.1:8300;", "ssl_certificate     /etc/letsencrypt/live/verein.example/fullchain.pem;",
				"listen [::]:443 ssl;", "return 301 https://$host$request_uri;", "proxy_http_version 1.1;\n        proxy_request_buffering off;",
				`add_header Strict-Transport-Security "max-age=31536000" always;`}},
		{name: "-p without terminal", run: installRun{args: append([]string{"-p"}, domain...), ss443: nginxOn443}, sets: proxySets, files: []string{"nginx.conf"}},
		{name: "no terminal, no --proxy", run: installRun{args: domain, ss443: nginxOn443}, exit: 2,
			want: []string{"port 443 is used by nginx already", "add -p", "use a fresh server, or switch off nginx", "Nothing was changed."}},
		{name: "unknown program, no", run: installRun{args: domain, answers: ptr("n\n"), ss80: "LISTEN 0 4096 *:80 *:*"}, exit: 2,
			want: []string{"Port 80 is used by another program already", "switch off the program (ss -ltnp shows it)"}},
		{name: "-y does not answer it", run: installRun{args: append([]string{"-y"}, domain...), ss443: nginxOn443}, exit: 2,
			want: []string{"add -p"}},
		{name: "-p without domain only a hint", run: installRun{args: []string{"-p"}, ss443: nginxOn443},
			want: []string{"Note: port 443 is used by nginx."}},
		{name: "without domain only a hint", run: installRun{answers: ptr("\n"), ss443: nginxOn443},
			want: []string{"Note: port 443 is used by nginx. Without a web address this does not matter", noDomain}},
		{name: "apache", run: installRun{args: domain, answers: ptr("ja\n"), ss80: apacheOn80}, sets: proxySets, files: []string{"apache.conf"}, asked: true,
			want: []string{"Port 80 is used by apache2 already", "     a2enmod proxy proxy_http ssl rewrite headers\n", "/webserver/apache.conf /etc/apache2/sites-available/vereinos.conf\n"},
			apache: []string{"ProxyPreserveHost On", "ServerAlias *.verein.example", "ServerName verein.example", "a2enmod proxy proxy_http ssl rewrite headers", `Header always set Strict-Transport-Security "max-age=31536000"`,
				"ProxyPass        / http://127.0.0.1:8300/", "ProxyPassReverse / http://127.0.0.1:8300/", "LimitRequestBody 0",
				"SSLCertificateFile    /etc/letsencrypt/live/verein.example/fullchain.pem"}},
		{name: "both ports, unknown program", run: installRun{args: append([]string{"-p"}, domain...), ss80: "LISTEN 0 4096 *:80 *:*", ss443: "LISTEN 0 4096 *:443 *:*"},
			sets: proxySets, files: []string{"apache.conf", "nginx.conf"}},
		{name: "second run asks nothing", run: installRun{answers: ptr(""), ss443: nginxOn443, config: map[string]string{
			"public_url": "https://verein.example", "tls": "off", "trusted_proxies": "127.0.0.1,::1"}},
			sets: []string{"vos-core config set tls off"}, noRestart: true,
			files: []string{"nginx.conf"}, want: []string{"VereinOS uses the web address verein.example already."},
			not: []string{domainQuestion}},
		{name: "vos-core itself on the ports", run: installRun{args: domain, ss443: `LISTEN 0 4096 *:443 *:* users:(("vos-core",pid=5,fd=9))`},
			sets: []string{"vos-core config set public_url https://verein.example", "vos-core config set tls acme"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, tc.run)
			if r.code != tc.exit {
				t.Fatalf("exit %d, want %d\n%s", r.code, tc.exit, r.out)
			}
			if !slices.Equal(r.configSets(), tc.sets) {
				t.Errorf("config set %q, want %q\n%s", r.configSets(), tc.sets, r.out)
			}
			if tc.noRestart && slices.Contains(r.calls, "systemctl restart vos-core.service") {
				t.Errorf("vos-core restarted although nothing changed")
			}
			if bad := foreignServiceCalls(r.calls); len(bad) != 0 {
				t.Errorf("touches a foreign service: %q", bad)
			}
			if asked := strings.Contains(r.out, proxyQuestion) || strings.Contains(r.out, "Set up VereinOS behind apache2? [y/N]"); asked != tc.asked {
				t.Errorf("asked %v, want %v\n%s", asked, tc.asked, r.out)
			}
			if tc.exit == 2 && slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "apt-get") }) {
				t.Errorf("exit 2 after apt-get: %q", r.calls)
			}
			wantIn(t, r.out, tc.want, tc.not)
			entries, _ := os.ReadDir(filepath.Join(r.dir, "webserver"))
			var files []string
			for _, e := range entries {
				files = append(files, e.Name())
				info, err := e.Info()
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0o644 {
					t.Errorf("%s has mode %v, want 0644", e.Name(), info.Mode().Perm())
				}
			}
			if !slices.Equal(files, tc.files) {
				t.Errorf("snippets %q, want %q", files, tc.files)
			}
			for name, want := range map[string][]string{"nginx.conf": tc.nginx, "apache.conf": tc.apache} {
				if len(want) == 0 {
					continue
				}
				data, err := os.ReadFile(filepath.Join(r.dir, "webserver", name))
				if err != nil {
					t.Fatal(err)
				}
				wantIn(t, string(data), want, nil)
			}
		})
	}
}

// TestInstallShDocker checks the question before switching off the
// system-wide Docker: yes is the default, no ends with exit 2.
func TestInstallShDocker(t *testing.T) {
	needSh(t)
	const question = "Docker is set up on this server already. VereinOS brings its own, secured Docker and switches off the existing one. There are no containers in it (checked), nothing is lost. Switch it off and go on? [Y/n]"
	off := "systemctl disable --now docker.socket docker.service"
	for _, tc := range []struct {
		name    string
		answers *string
		args    []string
		exit    int
		asked   int
		want    []string
		fresh   bool   // docker.io is not installed and not running
		ps      string // containers outside /var/lib/docker
	}{
		{name: "Enter", answers: ptr("\n\n"), asked: 1},
		{name: "fresh server, nothing to ask", fresh: true},
		{name: "containers outside the default data-root", answers: ptr("\n\n"), ps: "4f2a9c1e0b7d\n", exit: 2,
			want: []string{"the system-wide Docker daemon has containers", "docker ps -a shows them"}},
		{name: "j", answers: ptr("\nj\n"), asked: 1},
		{name: "yes", answers: ptr("\nyes\n"), asked: 1},
		{name: "n", answers: ptr("\nn\n"), exit: 2, asked: 1, want: []string{"install.sh: cancelled", "Nothing was changed."}},
		{name: "nein", answers: ptr("\nnein\n"), exit: 2, asked: 1},
		{name: "unclear, then no", answers: ptr("\nvielleicht\nno\n"), exit: 2, asked: 2, want: []string{"Please answer y (yes) or n (no)."}},
		{name: "no terminal", exit: 2,
			want: []string{"Without keyboard input I cannot ask: start the command in a console or add -y.", "Nothing was changed."}},
		{name: "no terminal, -y", args: []string{"-y"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, installRun{answers: tc.answers, args: tc.args, docker: !tc.fresh, noDockerIO: tc.fresh, dockerPS: tc.ps})
			if r.code != tc.exit {
				t.Fatalf("exit %d, want %d\n%s", r.code, tc.exit, r.out)
			}
			if n := strings.Count(r.out, question); n != tc.asked {
				t.Errorf("asked %d times, want %d\n%s", n, tc.asked, r.out)
			}
			if switched := slices.Contains(r.calls, off); switched != (tc.exit == 0) {
				t.Errorf("switched off %v\n%q", switched, r.calls)
			}
			wantIn(t, r.out, tc.want, nil)
		})
	}
}

// TestInstallShDNS checks the comparison of the DNS records with the own
// public address (203.0.113.7 from the ip stub).
func TestInstallShDNS(t *testing.T) {
	needSh(t)
	domain := []string{"--domain", "verein.example"}
	row := func(name, state string) string { return fmt.Sprintf("  %-28s %s\n", name, state) }
	const step1 = "1. Enter the DNS records above at your domain provider"
	for _, tc := range []struct {
		name      string
		run       installRun
		asked     int
		want, not []string
	}{
		{name: "correct", run: installRun{args: domain, dns: "203.0.113.7", answers: ptr("")},
			want: []string{row("verein.example", "correct"), row("*.verein.example", "correct"), "1. Open in the browser: https://verein.example/einrichten"},
			not:  []string{step1}},
		{name: "another address", run: installRun{args: domain, dns: "198.51.100.1 203.0.113.7"},
			want: []string{row("verein.example", "points to another address (198.51.100.1)"), step1}},
		{name: "missing", run: installRun{args: domain},
			want: []string{row("verein.example", "missing"), row("*.verein.example", "missing"), step1}},
		{name: "wildcard missing", run: installRun{args: domain, dns: "203.0.113.7", dnsWild: ptr("")},
			want: []string{row("verein.example", "correct"), row("*.verein.example", "missing"), step1}},
		{name: "check again, then correct", run: installRun{args: domain, dns: "|203.0.113.7", answers: ptr("\n")}, asked: 1,
			want: []string{row("verein.example", "missing"), row("verein.example", "correct")}, not: []string{step1}},
		{name: "w goes on", run: installRun{args: domain, answers: ptr("w\n\n\n")}, asked: 1,
			want: []string{row("verein.example", "missing"), step1}},
		{name: "end of input goes on", run: installRun{args: domain, answers: ptr("")}, asked: 1,
			want: []string{step1}},
		{name: "NAT shows the answer", run: installRun{args: domain, dns: "198.51.100.1", noIP: true, answers: ptr("")},
			want: []string{row("verein.example", "→ 198.51.100.1"), "no public address found on the interfaces"}},
		{name: "German", run: installRun{args: domain, dns: "198.51.100.1", env: []string{"LC_ALL=", "LANG=de_DE.UTF-8"}, answers: ptr("w\n")}, asked: 0,
			want: []string{row("verein.example", "zeigt auf eine andere Adresse (198.51.100.1)"),
				"Trag die Einträge jetzt beim Anbieter deiner Domain ein (siehe oben). Enter = noch einmal prüfen, w = weiter (das kann einige Minuten dauern)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, tc.run)
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			if n := strings.Count(r.out, dnsQuestion); n != tc.asked {
				t.Errorf("asked %d times, want %d\n%s", n, tc.asked, r.out)
			}
			wantIn(t, r.out, tc.want, tc.not)
			if !slices.ContainsFunc(r.calls, func(c string) bool {
				return regexp.MustCompile(`^getent ahostsv4 [a-z0-9]{12}\.verein\.example$`).MatchString(c)
			}) {
				t.Errorf("no getent for a random name below the domain: %q", r.calls)
			}
		})
	}
}

// TestInstallShNextSteps checks the steps at the end: with a domain the
// browser address, without it the SSH tunnel in plain words.
func TestInstallShNextSteps(t *testing.T) {
	needSh(t)
	for _, tc := range []struct {
		name      string
		run       installRun
		want, not []string
	}{
		{"with domain", installRun{args: []string{"--domain", "verein.example"}},
			[]string{"DNS records at your domain provider", "verein.example               A     203.0.113.7", "*.verein.example",
				"Open in the browser: https://verein.example/einrichten", "Enter this one-time code (valid 60 minutes, once): ABCD-EFGH",
				"Type A = address with dots (IPv4), type AAAA = with colons (IPv6)",
				`Later, in peace: set up backups in the browser (Administration → Backup, "Set up backup").`},
			[]string{"<your domain>", "ssh -L", "localhost:8300", "keygen"}},
		{"without domain", installRun{},
			[]string{noDomain, "Start the same command again", "(Administration → Club → Domain and certificates)",
				"(not here), type in a terminal (Windows: PowerShell):\n  ssh -L 8300:localhost:8300 root@203.0.113.7\n",
				"http://localhost:8300/einrichten", "Then create a user here for the test (adduser verein) with a long password (16 characters",
				"Remove it after the test: userdel -r verein",
				"a passkey (sign-in without a password, by fingerprint, face or security key)",
				"For good use, set up the domain first.", "Enter this one-time code (valid 60 minutes, once): ABCD-EFGH",
				"set up backups in the browser"},
			[]string{"<your domain>", "DNS records at", "<server>", "keygen"}},
		{"without domain and address", installRun{noIP: true},
			[]string{"ssh -L 8300:localhost:8300 root@YOUR-SERVER-ADDRESS\n", "(the address your provider shows for the server)"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallSh(t, tc.run)
			if r.code != 0 {
				t.Fatalf("exit %d\n%s", r.code, r.out)
			}
			wantIn(t, r.out, tc.want, tc.not)
		})
	}
}

// TestInstallShDomainOverLocalPublicURL runs the --domain check of
// install.sh against an existing public_url: a local test address
// (localhost or <name>.localhost) may give way to the domain, another
// domain may not.
func TestInstallShDomainOverLocalPublicURL(t *testing.T) {
	needSh(t)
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
			r := runInstallSh(t, installRun{args: []string{"--domain", "verein.example"}, config: map[string]string{"public_url": tc.current}})
			if tc.ok && r.code != 0 {
				t.Fatalf("refused: %d\n%s", r.code, r.out)
			}
			if !tc.ok && (r.code != 2 || !strings.Contains(r.out, "public_url is already "+tc.current)) {
				t.Fatalf("not refused: %d\n%s", r.code, r.out)
			}
		})
	}
}

// promptLine matches the call of a question or of a text for people in
// install.sh and get.sh and its continuation line.
var promptLine = regexp.MustCompile(`(?:\b(?:say|msg|ask|confirm|next)\s+"|^\s+"[^"]*")`)

// TestInstallTextsNoDoubleDash checks that no question and no text for
// people asks to type an option with "--": hard to type on a console
// without copy and paste. Snippets and the usage are left out.
func TestInstallTextsNoDoubleDash(t *testing.T) {
	for _, file := range []string{"install.sh", "get.sh"} {
		inHeredoc := false
		for i, line := range strings.Split(read(t, file), "\n") {
			if strings.Contains(line, "<<") {
				inHeredoc = true
			}
			if inHeredoc {
				inHeredoc = line != "EOF"
				continue
			}
			loc := promptLine.FindStringIndex(line)
			if strings.HasPrefix(strings.TrimSpace(line), "#") || loc == nil {
				continue
			}
			// From the text on: code before it, such as dpkg-deb --field, is no text.
			if text := line[loc[0]:]; strings.Contains(text, " --") {
				t.Errorf("%s:%d asks for an option with --: %s", file, i+1, text)
			}
		}
	}
	// What people see in a run with questions, in both languages.
	needSh(t)
	for _, env := range [][]string{nil, {"LC_ALL=", "LANG=de_DE.UTF-8"}} {
		for _, run := range []installRun{
			{answers: ptr("\n\n"), ss443: nginxOn443, docker: true},
			{answers: ptr("verein.example\nj\n\nw\n"), ss443: nginxOn443, docker: true},
			{args: []string{"--domain", "verein.example"}, docker: true},
			{args: []string{"--domain", "verein.example"}, ss443: nginxOn443},
		} {
			run.env = env
			r := runInstallSh(t, run)
			// The snippets are printed indented by four blanks.
			for _, line := range strings.Split(r.out, "\n") {
				if strings.Contains(line, " --") && !strings.HasPrefix(line, "    ") {
					t.Errorf("output asks for an option with --: %q", line)
				}
			}
		}
	}
}

// TestInstallShTerminal answers the questions on a real pseudo terminal
// (script from util-linux), as with curl | sh at a console: the answers
// come from /dev/tty, not from stdin.
func TestInstallShTerminal(t *testing.T) {
	needSh(t)
	needTools(t, "script")
	if out, err := exec.Command("script", "--version").CombinedOutput(); err != nil || !strings.Contains(string(out), "util-linux") {
		t.Skip("needs script of util-linux")
	}
	script, env, deb := prepareInstallSh(t, installRun{realTTY: true, ss443: nginxOn443, docker: true, dns: "203.0.113.7"})
	dir := filepath.Dir(script)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// stdin of install.sh is /dev/null: only the terminal can answer.
	cmd := exec.CommandContext(ctx, "script", "-qec", "sh "+script+" --deb "+deb+" </dev/null", "/dev/null")
	cmd.Env = env
	cmd.Dir = dir
	// Domain twice (first invalid), proxy yes, Docker Enter.
	cmd.Stdin = strings.NewReader("verein example\nverein.example\nj\n\n")
	out, err := cmd.CombinedOutput()
	r := finishInstallRun(ctx, t, dir, out, err)
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}
	wantSets := []string{
		"vos-core config set public_url https://verein.example",
		"vos-core config set tls off",
		"vos-core config set trusted_proxies 127.0.0.1,::1",
	}
	if !slices.Equal(r.configSets(), wantSets) {
		t.Errorf("config set %q, want %q\n%s", r.configSets(), wantSets, r.out)
	}
	wantIn(t, r.out, []string{domainQuestion, "is not a domain such as", proxyQuestion, "Switch it off and go on? [Y/n]",
		"Open in the browser: https://verein.example/einrichten"}, nil)
	if !slices.Contains(r.calls, "systemctl disable --now docker.socket docker.service") {
		t.Errorf("Docker not switched off: %q", r.calls)
	}
}
