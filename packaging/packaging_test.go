// Package packaging holds the Debian package (build-deb, maintainer
// scripts, systemd units, install.sh). These tests check what can be
// checked without root, systemd or Docker; scripts/release runs
// systemd-analyze (check-units) and lintian on the built package.
package packaging

import (
	"bufio"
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

const recipients = "/etc/vereinos/backup-recipients.txt"

// unit returns the directives of a unit file as "Section.Key" → values,
// in order; comments and blank lines are left out.
func unit(t *testing.T, name string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("systemd", name))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	section := ""
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			section = strings.Trim(line, "[]")
		default:
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				t.Fatalf("%s: no key=value: %q", name, line)
			}
			out[section+"."+k] = append(out[section+"."+k], v)
		}
	}
	return out
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBackupUnits(t *testing.T) {
	common := map[string]string{
		"Service.Type":                    "oneshot",
		"Service.Environment":             "VOS_BACKUP_KEEP_DAYS=14",
		"Service.CapabilityBoundingSet":   "",
		"Service.NoNewPrivileges":         "yes",
		"Service.ProtectSystem":           "strict",
		"Service.PrivateNetwork":          "yes",
		"Service.IPAddressDeny":           "any",
		"Service.RestrictAddressFamilies": "AF_UNIX",
		"Service.Nice":                    "10",
		"Service.IOSchedulingClass":       "idle",
		"Service.CPUWeight":               "20",
		"Service.UMask":                   "0077",
	}
	for _, tc := range []struct {
		name, user, start, timeout string
		writable                   []string
		docker                     bool
	}{
		{"vos-core-backup.service", "vereinos", "/usr/bin/vos-core backup create --keep-days ${VOS_BACKUP_KEEP_DAYS}", "1h",
			[]string{"/var/lib/vereinos", "/var/backups/vereinos/core"}, false},
		{"vos-supervisor-backup.service", "vereinos-supervisor", "/usr/bin/vos-supervisor backup create --all --keep-days ${VOS_BACKUP_KEEP_DAYS}", "3h",
			[]string{"/var/lib/vereinos-supervisor", "/var/cache/vereinos-supervisor", "/var/backups/vereinos/modules"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := unit(t, tc.name)
			for k, v := range common {
				if !slices.Contains(u[k], v) {
					t.Errorf("%s=%s missing, have %q", k, v, u[k])
				}
			}
			if got := u["Service.User"]; !slices.Equal(got, []string{tc.user}) {
				t.Errorf("User=%q", got)
			}
			if got := u["Service.ExecStart"]; !slices.Equal(got, []string{tc.start}) {
				t.Errorf("ExecStart=%q", got)
			}
			if got := u["Service.TimeoutStartSec"]; !slices.Equal(got, []string{tc.timeout}) {
				t.Errorf("TimeoutStartSec=%q", got)
			}
			if got := strings.Fields(strings.Join(u["Service.ReadWritePaths"], " ")); !slices.Equal(got, tc.writable) {
				t.Errorf("ReadWritePaths=%q, want %q (without -)", got, tc.writable)
			}
			for _, k := range []string{"Service.AmbientCapabilities", "Install.WantedBy", "Unit.Wants", "Unit.Requires"} {
				if len(u[k]) > 0 {
					t.Errorf("%s=%q", k, u[k])
				}
			}
			if tc.docker {
				// The same Docker as vos-supervisor, never started for a backup.
				sup := unit(t, "vos-supervisor.service")
				for _, env := range sup["Service.Environment"] {
					if !slices.Contains(u["Service.Environment"], env) {
						t.Errorf("Environment=%s of vos-supervisor.service missing", env)
					}
				}
				if !slices.Equal(u["Unit.Requisite"], []string{"vos-docker.service"}) || !slices.Equal(u["Unit.After"], []string{"vos-docker.service"}) {
					t.Errorf("Requisite=%q After=%q", u["Unit.Requisite"], u["Unit.After"])
				}
			}
			conds := u["Service.ExecCondition"]
			if len(conds) != 1 {
				t.Fatalf("ExecCondition=%q", conds)
			}
			testCondition(t, conds[0])
		})
	}
}

// testCondition runs the shell of ExecCondition against a recipients file
// in a temporary directory: exit 0 only for a file with content, exit 1
// (systemd: skipped, not failed) with the keygen hint otherwise.
func testCondition(t *testing.T, cond string) {
	t.Helper()
	script, ok := strings.CutPrefix(cond, "/bin/sh -c '")
	script, ok2 := strings.CutSuffix(script, "'")
	if !ok || !ok2 || strings.Contains(script, "'") || strings.ContainsAny(script, "$%\\") {
		t.Fatalf("ExecCondition is not /bin/sh -c '<script without quotes, $, %% or \\>': %s", cond)
	}
	if !strings.Contains(script, "backups are off: no recipients in "+recipients+"; set them up with: sudo vos-core backup keygen (docs/backup.md)") {
		t.Errorf("hint missing: %s", script)
	}
	if runtime.GOOS == "windows" {
		return
	}
	file := filepath.Join(t.TempDir(), "recipients.txt")
	script = strings.ReplaceAll(script, recipients, file)
	for _, tc := range []struct {
		name    string
		content *string
		code    int
	}{
		{"missing", nil, 1},
		{"empty", new(""), 1},
		{"with a key", new("age1pq1example\n"), 0},
	} {
		_ = os.Remove(file)
		if tc.content != nil {
			if err := os.WriteFile(file, []byte(*tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var stderr bytes.Buffer
		cmd := exec.Command("sh", "-c", script)
		cmd.Stderr = &stderr
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if code != tc.code || (code != 0) != strings.Contains(stderr.String(), "sudo vos-core backup keygen") {
			t.Errorf("%s: exit %d, want %d; stderr %q", tc.name, code, tc.code, stderr.String())
		}
	}
}

func TestBackupTimers(t *testing.T) {
	for name, at := range map[string]string{"vos-core-backup.timer": "*-*-* 03:00", "vos-supervisor-backup.timer": "*-*-* 03:30"} {
		u := unit(t, name)
		want := map[string]string{
			"Timer.OnCalendar":         at,
			"Timer.RandomizedDelaySec": "1h",
			"Timer.FixedRandomDelay":   "yes",
			"Timer.Persistent":         "true",
			"Timer.AccuracySec":        "1min",
			"Install.WantedBy":         "timers.target",
		}
		for k, v := range want {
			if !slices.Equal(u[k], []string{v}) {
				t.Errorf("%s: %s=%q, want %s", name, k, u[k], v)
			}
		}
		if len(u["Timer.Unit"]) > 0 {
			t.Errorf("%s: Unit=%q; the service of the same name is meant", name, u["Timer.Unit"])
		}
	}
}

// vos-core writes only its state, its backups and, for the back channel
// of the modules, below the runtime directory of vos-supervisor, which
// tmpfiles makes with the group of vos-core. Each with "-": the start
// does not depend on them.
func TestCoreUnitPaths(t *testing.T) {
	u := unit(t, "vos-core.service")
	if got := u["Service.ReadWritePaths"]; !slices.Equal(got, []string{"-/var/backups/vereinos/core", "-/run/vereinos-supervisor"}) {
		t.Errorf("ReadWritePaths=%q", got)
	}
	if !slices.Equal(u["Service.ProtectSystem"], []string{"strict"}) || !slices.Equal(u["Service.RestrictSUIDSGID"], []string{"yes"}) {
		t.Errorf("ProtectSystem=%q RestrictSUIDSGID=%q", u["Service.ProtectSystem"], u["Service.RestrictSUIDSGID"])
	}
	if !strings.Contains(read(t, "tmpfiles.conf"), "d /run/vereinos-supervisor 2750 vereinos-supervisor vereinos -") {
		t.Error("tmpfiles.conf: /run/vereinos-supervisor is not 2750 with group vereinos")
	}
	if !strings.Contains(read(t, "systemd/vos-supervisor.service"), "--socket /run/vereinos-supervisor/supervisor.sock") {
		t.Error("vos-supervisor.service: the socket is no longer in /run/vereinos-supervisor")
	}
}

// Every unit in systemd/ goes into the package and into the maintainer
// scripts.
func TestUnitsInPackage(t *testing.T) {
	files, err := filepath.Glob("systemd/*")
	if err != nil || len(files) != 7 {
		t.Fatalf("units: %v %v", files, err)
	}
	buildDeb, postinst, prerm, postrm := read(t, "build-deb"), read(t, "maintscripts/postinst"), read(t, "maintscripts/prerm"), read(t, "maintscripts/postrm")
	for _, f := range files {
		name := filepath.Base(f)
		for script, content := range map[string]string{"build-deb": buildDeb, "postinst": postinst, "prerm": prerm, "postrm": postrm} {
			if !strings.Contains(content, name) {
				t.Errorf("%s does not name %s", script, name)
			}
		}
	}
	if !strings.Contains(postinst, "deb-systemd-invoke start vos-core-backup.timer vos-supervisor-backup.timer") {
		t.Error("postinst does not start the timers")
	}
}

// build-deb puts allowed_signers where vos-supervisor looks for the trust
// anchor of the signed module catalog (DefaultSigners), mode 0644; dpkg-deb
// --root-owner-group makes it root's.
func TestAllowedSignersInPackage(t *testing.T) {
	const path = "/usr/share/vereinos/allowed_signers"
	line := regexp.MustCompile(`(?m)^install -D -m 0644 "\$here/allowed_signers" "\$pkg` + regexp.QuoteMeta(path) + `"$`)
	if !line.MatchString(read(t, "build-deb")) {
		t.Errorf("build-deb does not install allowed_signers as %s with mode 0644", path)
	}
	if !strings.Contains(read(t, "../core/internal/supervisor/signedcatalog.go"), `DefaultSigners = "`+path+`"`) {
		t.Errorf("vos-supervisor does not read %s by default", path)
	}
}

// install.sh looks into the package (dpkg-deb) only after the checksum
// matched, and tells postinst that it handles the system-wide Docker.
func TestInstallShOrder(t *testing.T) {
	var code []string
	for _, line := range strings.Split(read(t, "install.sh"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	first := func(s string) int {
		i := slices.IndexFunc(code, func(l string) bool { return strings.Contains(l, s) })
		if i < 0 {
			t.Fatalf("install.sh has no %q", s)
		}
		return i
	}
	if sum, deb := first(`sha256sum "$deb"`), first("dpkg-deb"); sum > deb {
		t.Errorf("checksum in line %d, dpkg-deb already in line %d", sum+1, deb+1)
	}
	if first("export VOS_INSTALL_SH=1") > first(`apt-get install -y -q "$deb"`) {
		t.Error("VOS_INSTALL_SH is exported after apt-get install")
	}
}

// Maintainer scripts start, stop and enable units only through
// deb-systemd-helper and deb-systemd-invoke (policy-rc.d, disabled units).
// systemctl is allowed for daemon-reload and the read-only query of the
// system-wide Docker; lintian-overrides relies on this. A call is systemctl
// as a command: at the start of a line, after an operator, in $(…) or
// backticks, after a shell keyword or exec, also as /bin/systemctl and the
// like. Text after echo or in a heredoc is not run and does not count.
var systemctlCall = regexp.MustCompile("(^|[;&|!({`]|\\b(if|then|elif|else|do|while|until|exec))\\s*((/usr)?/s?bin/)?systemctl\\s")

// shellComment is a comment: # at the start of a line or after a blank.
var shellComment = regexp.MustCompile(`(^|\s)#.*`)

// callsSystemctl reports whether a line of a maintainer script runs
// systemctl.
func callsSystemctl(line string) bool {
	return systemctlCall.MatchString(shellComment.ReplaceAllString(line, ""))
}

func TestCallsSystemctl(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"systemctl --system daemon-reload >/dev/null || true", true},
		{"\t\tsystemctl -q is-active docker.service docker.socket 2>/dev/null; then", true},
		{"x=$(systemctl is-enabled foo)", true},
		{`x="$(systemctl is-enabled foo)"`, true},
		{"x=`systemctl start foo`", true},
		{"/bin/systemctl start foo", true},
		{"/usr/bin/systemctl stop foo", true},
		{"/sbin/systemctl stop foo", true},
		{"/usr/sbin/systemctl restart foo", true},
		{"if systemctl is-active foo; then", true},
		{"if ! /bin/systemctl is-active foo; then", true},
		{"true && systemctl start foo", true},
		{"false || systemctl start foo", true},
		{"elif systemctl is-active foo; then", true},
		{"exec systemctl start foo", true},
		{"{ systemctl start foo; }", true},
		{`echo "vereinos: a service did not start; see: systemctl status vos-docker vos-supervisor vos-core" >&2`, false},
		{"  sudo systemctl disable --now docker.socket docker.service", false},
		{"# systemctl start foo", false},
		{"\t# then systemctl start foo", false},
		{"deb-systemd-invoke start vos-core.service # not systemctl start", false},
		{"deb-systemd-helper enable vos-core.service", false},
		{"mysystemctl start foo", false},
		{"systemctl", false},
	} {
		if got := callsSystemctl(tc.line); got != tc.want {
			t.Errorf("callsSystemctl(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestMaintainerScriptsSystemctl(t *testing.T) {
	for _, name := range []string{"postinst", "prerm", "postrm"} {
		for i, line := range strings.Split(read(t, filepath.Join("maintscripts", name)), "\n") {
			if !callsSystemctl(line) {
				continue
			}
			if !strings.Contains(line, "systemctl --system daemon-reload") && !strings.Contains(line, "systemctl -q is-active docker.service docker.socket") {
				t.Errorf("%s:%d: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// unitPrograms maps every program the units run in Exec*= to the Debian
// package that ships it. "" is an Essential package (no Depends needed),
// "vereinos" this package itself.
var unitPrograms = map[string]string{
	"/bin/sh":                 "", // dash, Essential
	"/bin/kill":               "procps",
	"/usr/bin/vos-core":       "vereinos",
	"/usr/bin/vos-supervisor": "vereinos",
}

// Every program a unit runs comes from an Essential package, from this
// package or from a package in Depends of build-deb. Programs behind
// /bin/sh -c are not resolved.
func TestUnitProgramsInDepends(t *testing.T) {
	m := regexp.MustCompile(`(?m)^depends="([^"]*)"$`).FindStringSubmatch(read(t, "build-deb"))
	if m == nil {
		t.Fatal("build-deb: no depends")
	}
	var depends []string
	for _, d := range strings.Split(m[1], ",") {
		if f := strings.Fields(d); len(f) > 0 {
			depends = append(depends, f[0])
		}
	}
	files, err := filepath.Glob("systemd/*")
	if err != nil || len(files) == 0 {
		t.Fatalf("units: %v %v", files, err)
	}
	for _, f := range files {
		name := filepath.Base(f)
		for k, values := range unit(t, name) {
			_, key, _ := strings.Cut(k, ".")
			if !strings.HasPrefix(key, "Exec") {
				continue
			}
			for _, v := range values {
				fields := strings.Fields(strings.TrimLeft(v, "+-@!:"))
				if len(fields) == 0 {
					t.Errorf("%s: %s= without program", name, key)
					continue
				}
				prog := fields[0]
				pkg, ok := unitPrograms[prog]
				switch {
				case !strings.HasPrefix(prog, "/"):
					t.Errorf("%s: %s=%s: program is not an absolute path", name, key, prog)
				case !ok:
					t.Errorf("%s: %s=%s: add the program and its Debian package to unitPrograms", name, key, prog)
				case pkg != "" && pkg != "vereinos" && !slices.Contains(depends, pkg):
					t.Errorf("%s: %s=%s: package %s is not in depends of build-deb", name, key, prog, pkg)
				}
			}
		}
	}
}

// The development modes never get into the package: no unit and no
// script that writes the first core.json (postinst) or installs (install.sh)
// names them (docs/supervisor.md, "Entwicklung mit Docker Desktop").
func TestNoDevelopmentFlags(t *testing.T) {
	units, err := filepath.Glob("systemd/*")
	if err != nil || len(units) == 0 {
		t.Fatalf("units: %v %v", units, err)
	}
	files := append(units, "maintscripts/postinst", "maintscripts/prerm", "maintscripts/postrm", "build-deb", "install.sh", "tmpfiles.conf")
	for _, f := range files {
		content := read(t, f)
		for _, flag := range []string{"--allow-rootful", "--allow-unverified-peer", "--dev-relay-", "--relay-binary", "dev_relay_ports", "VOS_DEV_RELAY_PORTS"} {
			if strings.Contains(content, flag) {
				t.Errorf("%s names %s", f, flag)
			}
		}
	}
}

// The test core of the browser check (core/cmd/vos-testcore) signs anyone
// in without asking; it is never built by scripts/release nor packed by
// build-deb (docs/browserpruefung.md).
func TestTestCoreNotReleased(t *testing.T) {
	want := []string{"vos", "vos-core", "vos-supervisor"}
	for _, tc := range []struct {
		file    string
		pattern *regexp.Regexp
	}{
		{filepath.Join("..", "scripts", "release"), regexp.MustCompile(`(?m)^PROGRAMS="([^"]*)"$`)},
		{"build-deb", regexp.MustCompile(`(?m)^for p in ([a-z -]+); do$`)},
	} {
		content := read(t, tc.file)
		m := tc.pattern.FindStringSubmatch(content)
		if m == nil {
			t.Fatalf("%s: no list of programs", tc.file)
		}
		got := strings.Fields(m[1])
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s builds or packs %v, want %v", tc.file, got, want)
		}
		if strings.Contains(content, "vos-testcore") {
			t.Errorf("%s names vos-testcore", tc.file)
		}
	}
}

// usesBrowsercheckImage reports whether a build script names the image of
// the browser check of the core pages (core/cmd/vos-core/Dockerfile.browsercheck)
// or one of its tags.
func usesBrowsercheckImage(script string) bool {
	return strings.Contains(script, "Dockerfile.browsercheck") || strings.Contains(script, "vereinos-browsercheck/")
}

// The image of the browser check of the core pages is a test tool: neither
// scripts/release nor build-deb builds or packs it (docs/browserpruefung.md,
// "Kern-Seiten").
func TestBrowsercheckCoreImageNotReleased(t *testing.T) {
	for _, tc := range []struct {
		script string
		want   bool
	}{
		{"docker build -f core/cmd/vos-core/Dockerfile.browsercheck .", true},
		{"docker run vereinos-browsercheck/core:abc", true},
		{"go build -o /src/.bin/amd64/vos-core ./core/cmd/vos-core", false},
	} {
		if got := usesBrowsercheckImage(tc.script); got != tc.want {
			t.Errorf("usesBrowsercheckImage(%q) = %v, want %v", tc.script, got, tc.want)
		}
	}
	for _, f := range []string{filepath.Join("..", "scripts", "release"), "build-deb"} {
		if usesBrowsercheckImage(read(t, f)) {
			t.Errorf("%s uses the browser check image of the core (Dockerfile.browsercheck)", f)
		}
	}
}
