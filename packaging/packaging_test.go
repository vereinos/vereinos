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
	for name, at := range map[string]string{"vos-core-backup.timer": "*-*-* 03:00", "vos-supervisor-backup.timer": "*-*-* 03:30", offsiteTimer: "*-*-* 05:00"} {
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
	// The supervisor may not set the setgid bit (RestrictSUIDSGID=); without
	// it <tid>/ and <id>/ do not get the group vereinos and vos-core cannot
	// create core.sock in them (Codeberg #46).
	lines := strings.Split(read(t, "tmpfiles.conf"), "\n")
	for _, want := range []string{
		"d /run/vereinos-supervisor/ingress 2750 vereinos-supervisor vereinos -",
		"d /run/vereinos-supervisor/terminal 2750 vereinos-supervisor vereinos -",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("tmpfiles.conf: no line %q", want)
		}
	}
	if !strings.Contains(read(t, "systemd/vos-supervisor.service"), "--socket /run/vereinos-supervisor/supervisor.sock") {
		t.Error("vos-supervisor.service: the socket is no longer in /run/vereinos-supervisor")
	}
}

// Every unit in systemd/ goes into the package and into the maintainer
// scripts; the services of the core update, the core restore, the backup
// key and the off-site setup only into prerm (on remove), as their path
// units start them.
func TestUnitsInPackage(t *testing.T) {
	files, err := filepath.Glob("systemd/*")
	if err != nil || len(files) != 17 {
		t.Fatalf("units: %v %v", files, err)
	}
	buildDeb, postinst, prerm, postrm := read(t, "build-deb"), read(t, "maintscripts/postinst"), read(t, "maintscripts/prerm"), read(t, "maintscripts/postrm")
	for _, f := range files {
		name := filepath.Base(f)
		for script, content := range map[string]string{"build-deb": buildDeb, "postinst": postinst, "prerm": prerm, "postrm": postrm} {
			if (name == upgradeService || name == restoreService || name == backupKeyService || name == offsiteSetupService) && (script == "postinst" || script == "postrm") {
				continue
			}
			if !strings.Contains(content, name) {
				t.Errorf("%s does not name %s", script, name)
			}
		}
	}
	if !strings.Contains(postinst, "deb-systemd-invoke start vos-core-backup.timer vos-supervisor-backup.timer vos-backup-offsite.timer vos-core-upgrade.path vos-core-restore.path vos-backup-key.path vos-backup-offsite-setup.path") {
		t.Error("postinst does not start the timers and path units")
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
// backticks, after a case pattern, a shell keyword or exec, behind command
// or env (with options and VAR=value), behind timeout, nohup, nice and
// setsid (with their options and arguments, such as the duration), in
// sh|bash|dash -c '…' or "…", also nested and as /bin/systemctl and the
// like. Text after echo or in a heredoc is not run and does not count. A
// wrapper takes any word before systemctl as its argument: a call found
// wrongly is better than one missed.
var systemctlCall = regexp.MustCompile("(?:^|[;&|!(){`]|\\b(?:if|then|elif|else|do|while|until|exec))\\s*" +
	"(?:(?:command(?:\\s+-p)?|(?:env|timeout|nohup|nice|setsid)(?:\\s+[^\\s;&|()`]+)*?)\\s+|" +
	"(?:(?:/usr)?/bin/)?(?:sh|bash|dash)\\s+-c\\s+['\"]\\s*)*" +
	"(?:(?:/usr)?/s?bin/)?(?P<cmd>systemctl)\\s")

// allowedSystemctl are the only systemctl calls maintainer scripts may make.
var allowedSystemctl = []string{
	"systemctl --system daemon-reload",
	"systemctl -q is-active docker.service docker.socket",
}

// preinstSystemctl are allowed in preinst only: the backup before an update
// starts the two static backup services, which deb-systemd-invoke does not
// start ("is a disabled or a static unit"), and the one of the modules
// only while vos-docker runs (Requisite=).
var preinstSystemctl = []string{
	"systemctl start vos-core-backup.service",
	"systemctl start vos-supervisor-backup.service",
	"systemctl -q is-active vos-docker.service",
}

// shellComment is a comment: # at the start of a line or after a blank.
var shellComment = regexp.MustCompile(`(^|\s)#.*`)

// systemctlCalls returns each systemctl call in a line of a maintainer
// script, from the word systemctl to the end of the line.
func systemctlCalls(line string) []string {
	code := shellComment.ReplaceAllString(line, "")
	cmd := 2 * systemctlCall.SubexpIndex("cmd")
	var calls []string
	for _, m := range systemctlCall.FindAllStringSubmatchIndex(code, -1) {
		calls = append(calls, code[m[cmd]:])
	}
	return calls
}

// callEnd is what may follow an allowed call: nothing, an operator or a
// redirection, never another argument such as a second unit.
var callEnd = regexp.MustCompile("^(?:[ \t]*$|[ \t]*[;&|)`]|[ \t]*[0-9]*[<>])")

// startEnd is what may follow an allowed systemctl start: as callEnd, but
// neither & (in the background a failed backup would not stop the update)
// nor a pipe (it would hide the exit code).
var startEnd = regexp.MustCompile("^(?:[ \t]*$|[ \t]*(?:&&|\\|\\||[;)`])|[ \t]*[0-9]*[<>])")

// forbiddenSystemctl returns the systemctl calls in a line of the
// maintainer script named script that are not one of allowedSystemctl, nor
// in preinst one of preinstSystemctl.
func forbiddenSystemctl(script, line string) []string {
	allowed := allowedSystemctl
	if script == "preinst" {
		allowed = slices.Concat(allowedSystemctl, preinstSystemctl)
	}
	var bad []string
	for _, call := range systemctlCalls(line) {
		if !slices.ContainsFunc(allowed, func(a string) bool {
			rest, ok := strings.CutPrefix(call, a)
			if strings.HasPrefix(a, "systemctl start ") {
				return ok && startEnd.MatchString(rest)
			}
			return ok && callEnd.MatchString(rest)
		}) {
			bad = append(bad, call)
		}
	}
	return bad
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
		{"abort-upgrade) systemctl start vos-core ;;", true},
		{"\tabort-upgrade | abort-remove)systemctl start vos-core ;;", true},
		{"env -u X systemctl start vos-core", true},
		{"env FOO=1 /bin/systemctl start vos-core", true},
		{"command systemctl start vos-core", true},
		{"command -p systemctl start vos-core", true},
		{"timeout 10 systemctl start foo", true},
		{"timeout -k 5 10s systemctl start foo", true},
		{"timeout --signal=KILL --kill-after=5 1m systemctl start foo", true},
		{"nohup systemctl start foo &", true},
		{"nice -n 10 systemctl start foo", true},
		{"setsid -f systemctl start foo", true},
		{"sh -c 'systemctl start foo'", true},
		{`bash -c "systemctl restart foo"`, true},
		{"dash -c ' systemctl stop foo'", true},
		{"/bin/sh -c 'systemctl start foo'", true},
		{"nohup timeout 5 nice systemctl start foo", true},
		{"true && setsid sh -c 'systemctl start foo'", true},
		{`echo "use timeout 5 systemctl start foo"`, false},
		{"echo nohup systemctl start foo", false},
		{"# timeout 5 systemctl start foo", false},
		{`echo "sh -c 'systemctl start foo'"`, false},
		{"sh -c 'echo systemctl start foo'", false},
		{"nohup mysystemctl start foo", false},
		{"timeout 5 mysystemctl start foo", false},
		{`echo "vereinos: a service did not start; see: systemctl status vos-docker vos-supervisor vos-core" >&2`, false},
		{"  sudo systemctl disable --now docker.socket docker.service", false},
		{"# systemctl start foo", false},
		{"\t# then systemctl start foo", false},
		{"deb-systemd-invoke start vos-core.service # not systemctl start", false},
		{"deb-systemd-helper enable vos-core.service", false},
		{"mysystemctl start foo", false},
		{"env FOO=1 mysystemctl start foo", false},
		{"command -v systemctl >/dev/null", false},
		{"systemctl", false},
	} {
		if got := len(systemctlCalls(tc.line)) > 0; got != tc.want {
			t.Errorf("systemctlCalls(%q) found a call = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestForbiddenSystemctl(t *testing.T) {
	for _, tc := range []struct {
		script, line string
		want         int
	}{
		{"", "\t\tsystemctl --system daemon-reload >/dev/null || true", 0},
		{"", "\tif [ -S /var/run/docker.sock ] ||\n\t\tsystemctl -q is-active docker.service docker.socket 2>/dev/null; then", 0},
		{"", "systemctl --system daemon-reload", 0},
		{"", "/bin/systemctl --system daemon-reload; true", 0},
		{"", "systemctl --system daemon-reload && systemctl restart vos-core.service", 1},
		{"", "systemctl restart vos-core.service; systemctl --system daemon-reload", 1},
		{"", "systemctl --system daemon-reloaded", 1},
		{"", "systemctl start foo && systemctl stop bar", 2},
		{"", "abort-upgrade) systemctl start vos-core ;;", 1},
		{"", "env -u X systemctl start vos-core", 1},
		{"", "command systemctl start vos-core", 1},
		{"", "timeout 5 systemctl start vos-core", 1},
		{"", "sh -c 'systemctl --system daemon-reload'", 1},
		{"", "nohup systemctl restart vos-core &", 1},
		{"", "timeout 30 systemctl --system daemon-reload || true", 0},
		{"preinst", "nohup systemctl start vos-core-backup.service &", 1},
		{"preinst", "\t\t\tsystemctl start vos-core-backup.service || failed vos-core-backup.service", 0},
		{"preinst", "\t\t\t\tsystemctl start vos-supervisor-backup.service || failed vos-supervisor-backup.service", 0},
		{"preinst", "\t\t\tif systemctl -q is-active vos-docker.service; then", 0},
		{"preinst", "systemctl start vos-core-backup.service; systemctl start vos-core.service", 1},
		{"preinst", "systemctl start vos-core-backup.service.d", 1},
		{"preinst", "systemctl start vos-core-backup.service vos-core.service", 1},
		{"preinst", "systemctl start vos-supervisor-backup.service 2>/dev/null", 0},
		{"preinst", "systemctl start vos-supervisor-backup.service >/dev/null 2>&1 || failed x", 0},
		{"preinst", "systemctl start vos-core-backup.service && echo done", 0},
		{"preinst", "systemctl start vos-core-backup.service &", 1},
		{"preinst", "systemctl start vos-core-backup.service & wait", 1},
		{"preinst", "systemctl start vos-supervisor-backup.service | cat", 1},
		{"", "systemctl --system daemon-reload vos-core.service", 1},
		{"preinst", "systemctl start vos-core-backup.timer", 1},
		{"preinst", "systemctl restart vos-core-backup.service", 1},
		{"preinst", "systemctl start vos-docker.service", 1},
		{"postinst", "systemctl start vos-core-backup.service", 1},
		{"postinst", "\tsystemctl start vos-supervisor-backup.service || true", 1},
		{"postinst", "if systemctl -q is-active vos-docker.service; then", 1},
		{"prerm", "systemctl start vos-core-backup.service", 1},
		{"postrm", "systemctl start vos-supervisor-backup.service", 1},
	} {
		if got := forbiddenSystemctl(tc.script, tc.line); len(got) != tc.want {
			t.Errorf("forbiddenSystemctl(%q, %q) = %q, want %d calls", tc.script, tc.line, got, tc.want)
		}
	}
}

// maintainerScripts are the scripts in maintscripts/, in the order dpkg runs
// them on an update.
var maintainerScripts = []string{"preinst", "postinst", "prerm", "postrm"}

// build-deb installs every maintainer script with mode 0755, and there is
// none in maintscripts/ it leaves out.
func TestMaintainerScriptsInPackage(t *testing.T) {
	files, err := filepath.Glob("maintscripts/*")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if !slices.Equal(slices.Sorted(slices.Values(names)), slices.Sorted(slices.Values(maintainerScripts))) {
		t.Fatalf("maintscripts/ holds %q, want %q", names, maintainerScripts)
	}
	buildDeb := read(t, "build-deb")
	m := regexp.MustCompile(`(?m)^for script in ([a-z ]+); do\n\tinstall -m 0755 "\$here/maintscripts/\$script" "\$pkg/DEBIAN/\$script"\ndone$`).FindStringSubmatch(buildDeb)
	if m == nil || !slices.Equal(strings.Fields(m[1]), maintainerScripts) {
		t.Fatalf("build-deb does not install %q with mode 0755", maintainerScripts)
	}
	if runtime.GOOS == "windows" {
		return
	}
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.Mode().Perm()&0o111 == 0 {
			t.Errorf("%s is not executable: %v %v", f, fi.Mode(), err)
		}
	}
}

// postrm of the new version gets abort-upgrade when its preinst stopped
// the update (failed backup): it does nothing, so the old version stays as
// it was.
func TestPostrmAbortUpgrade(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("sh", "maintscripts/postrm", "abort-upgrade", "2026.10.0")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil || stdout.Len() > 0 || stderr.Len() > 0 {
		t.Fatalf("postrm abort-upgrade: %v, stdout %q, stderr %q", err, stdout.String(), stderr.String())
	}
}

func TestMaintainerScriptsSystemctl(t *testing.T) {
	for _, name := range maintainerScripts {
		for i, line := range strings.Split(read(t, filepath.Join("maintscripts", name)), "\n") {
			for _, call := range forbiddenSystemctl(name, line) {
				t.Errorf("%s:%d: %s", name, i+1, strings.TrimSpace(call))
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
	// The root service of the core update.
	"/usr/lib/vereinos/vos-upgrade": "vereinos",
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
	files := append(units, "maintscripts/preinst", "maintscripts/postinst", "maintscripts/prerm", "maintscripts/postrm", "build-deb", "install.sh", "tmpfiles.conf")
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
	want := []string{"vos", "vos-core", "vos-supervisor", "vos-upgrade"}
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

// upgradeService is the root service of the core update.
const upgradeService = "vos-core-upgrade.service"

// vos-core-upgrade.path starts the service on a request of vos-core and on
// an interrupted update; the service runs vos-upgrade as root, oneshot,
// with the sandbox that apt and dpkg allow.
func TestUpgradeUnits(t *testing.T) {
	p := unit(t, "vos-core-upgrade.path")
	if got := p["Path.PathExists"]; !slices.Equal(got, []string{"/var/lib/vereinos/core-update/request.json", "/var/lib/vos-core-upgrade/inflight"}) {
		t.Errorf("PathExists=%q", got)
	}
	if !slices.Equal(p["Path.Unit"], []string{upgradeService}) || !slices.Equal(p["Install.WantedBy"], []string{"multi-user.target"}) {
		t.Errorf("Unit=%q WantedBy=%q", p["Path.Unit"], p["Install.WantedBy"])
	}
	u := unit(t, upgradeService)
	for k, v := range map[string]string{
		"Service.Type": "oneshot", "Service.ExecStart": "/usr/lib/vereinos/vos-upgrade run", "Service.TimeoutStartSec": "3h",
		"Service.StateDirectory": "vos-core-upgrade", "Service.StateDirectoryMode": "0750",
		"Service.PrivateNetwork": "yes", "Service.IPAddressDeny": "any", "Service.RestrictAddressFamilies": "AF_UNIX",
		"Service.ProtectHome": "yes", "Service.PrivateTmp": "yes", "Service.ProtectKernelTunables": "yes",
		"Service.ProtectKernelModules": "yes", "Service.ProtectKernelLogs": "yes", "Service.ProtectClock": "yes",
		"Service.ProtectHostname": "yes", "Service.RestrictRealtime": "yes", "Service.LockPersonality": "yes",
		"Service.SystemCallArchitectures": "native",
	} {
		if !slices.Equal(u[k], []string{v}) {
			t.Errorf("%s=%q, want %s", k, u[k], v)
		}
	}
	// root without User= or Group=: with Group=vereinos, dpkg and apt
	// would create their files with the group of the core.
	for _, k := range []string{"Service.User", "Service.Group", "Service.ProtectSystem", "Install.WantedBy"} {
		if len(u[k]) > 0 {
			t.Errorf("%s=%q", k, u[k])
		}
	}
	if !strings.Contains(read(t, "tmpfiles.conf"), "d /var/lib/vos-core-upgrade     0750 root                vereinos            -") {
		t.Error("tmpfiles.conf: /var/lib/vos-core-upgrade is not 0750 root:vereinos")
	}
}

// No maintainer script stops, starts or restarts the service of the core
// update but prerm on remove: during an update the running one finishes
// the update and, if needed, the rollback.
func TestUpgradeServiceOnlyOnRemove(t *testing.T) {
	for _, name := range maintainerScripts {
		inRemove := false
		for i, line := range strings.Split(read(t, filepath.Join("maintscripts", name)), "\n") {
			code := shellComment.ReplaceAllString(line, "")
			switch {
			case strings.HasPrefix(code, `if [ "$1" = remove ]`):
				inRemove = true
			case code == "fi":
				inRemove = false
			}
			for _, svc := range []string{upgradeService, restoreService} {
				if strings.Contains(code, svc) && !(name == "prerm" && inRemove) {
					t.Errorf("%s:%d names %s: %s", name, i+1, svc, strings.TrimSpace(line))
				}
			}
		}
	}
	if !strings.Contains(read(t, "maintscripts/prerm"), upgradeService) || !strings.Contains(read(t, "maintscripts/prerm"), restoreService) {
		t.Error("prerm does not stop the services of the core update and restore on remove")
	}
}

// restoreService is the root service of the restore of a core backup.
const restoreService = "vos-core-restore.service"

// vos-core-restore.path starts the service on a request of vos-core and on
// an interrupted restore; the service runs vos-upgrade restore as root,
// oneshot, without network, with only the data of the core and the lock
// writable.
func TestRestoreUnits(t *testing.T) {
	p := unit(t, "vos-core-restore.path")
	if got := p["Path.PathExists"]; !slices.Equal(got, []string{"/var/lib/vereinos/core-restore/request.json", "/var/lib/vos-core-restore/inflight"}) {
		t.Errorf("PathExists=%q", got)
	}
	if !slices.Equal(p["Path.Unit"], []string{restoreService}) || !slices.Equal(p["Install.WantedBy"], []string{"multi-user.target"}) {
		t.Errorf("Unit=%q WantedBy=%q", p["Path.Unit"], p["Install.WantedBy"])
	}
	// The core and vos-upgrade use the paths of the units.
	proto := read(t, "../core/internal/restoreproto/restoreproto.go")
	for _, want := range []string{`StateDir = "/var/lib/vos-core-restore"`, `RequestDir  = "core-restore"`, `RequestFile = "request.json"`, `BackupUnit = "vos-core-backup.service"`} {
		if !strings.Contains(proto, want) {
			t.Errorf("restoreproto lacks %s", want)
		}
	}
	if !strings.Contains(read(t, "../core/cmd/vos-upgrade/main.go"), `lockPath:  "/run/vos-core-upgrade.lock"`) {
		t.Error("vos-upgrade locks elsewhere")
	}
	u := unit(t, restoreService)
	for k, v := range map[string]string{
		"Service.Type": "oneshot", "Service.ExecStart": "/usr/lib/vereinos/vos-upgrade restore", "Service.TimeoutStartSec": "1h",
		"Service.StateDirectory": "vos-core-restore", "Service.StateDirectoryMode": "0750", "Service.UMask": "0027",
		"Service.ProtectSystem": "strict", "Service.ReadWritePaths": "/var/lib/vereinos -/run/vos-core-upgrade.lock",
		"Service.CapabilityBoundingSet": "CAP_CHOWN CAP_DAC_OVERRIDE CAP_SETUID CAP_SETGID", "Service.NoNewPrivileges": "yes",
		"Service.PrivateNetwork": "yes", "Service.IPAddressDeny": "any", "Service.RestrictAddressFamilies": "AF_UNIX",
		"Service.ProtectHome": "yes", "Service.PrivateTmp": "yes", "Service.PrivateDevices": "yes", "Service.ProtectKernelTunables": "yes",
		"Service.ProtectKernelModules": "yes", "Service.ProtectKernelLogs": "yes", "Service.ProtectControlGroups": "yes",
		"Service.ProtectClock": "yes", "Service.ProtectHostname": "yes", "Service.RestrictNamespaces": "yes",
		"Service.RestrictSUIDSGID": "yes", "Service.RestrictRealtime": "yes", "Service.LockPersonality": "yes",
		"Service.MemoryDenyWriteExecute": "yes", "Service.SystemCallArchitectures": "native", "Service.SystemCallFilter": "@system-service",
	} {
		if !slices.Equal(u[k], []string{v}) {
			t.Errorf("%s=%q, want %s", k, u[k], v)
		}
	}
	// root: it stops vos-core and drops to vereinos with runuser.
	for _, k := range []string{"Service.User", "Service.Group", "Service.ProcSubset", "Install.WantedBy"} {
		if len(u[k]) > 0 {
			t.Errorf("%s=%q", k, u[k])
		}
	}
	tmpfiles := read(t, "tmpfiles.conf")
	for _, line := range []string{"d /var/lib/vos-core-restore     0750 root                vereinos            -",
		"f /run/vos-core-upgrade.lock    0600 root                root                -"} {
		if !strings.Contains(tmpfiles, line) {
			t.Errorf("tmpfiles.conf lacks %q", line)
		}
	}
	if !strings.Contains(read(t, "check-units"), restoreService) || !strings.Contains(read(t, "maintscripts/postrm"), "/var/lib/vos-core-restore") {
		t.Error("check-units or postrm do not know the restore")
	}
}

// Every line check-units looks for in the installed tmpfiles.conf is
// there: the file aligns its columns with several spaces, so a pattern
// with single spaces would stop scripts/release.
func TestCheckUnitsFindsTmpfiles(t *testing.T) {
	tmpfiles := read(t, "tmpfiles.conf")
	patterns := regexp.MustCompile(`grep -E?q '([^']+)' /usr/lib/tmpfiles\.d/vereinos\.conf`).FindAllStringSubmatch(read(t, "check-units"), -1)
	if len(patterns) < 2 {
		t.Fatalf("check-units looks for %d lines of tmpfiles.conf, want at least 2", len(patterns))
	}
	for _, p := range patterns {
		if !regexp.MustCompile("(?m)" + p[1]).MatchString(tmpfiles) {
			t.Errorf("check-units looks for %q, which tmpfiles.conf lacks", p[1])
		}
	}
}

// build-deb installs vos-upgrade outside PATH with mode 0755.
func TestUpgradeProgramInPackage(t *testing.T) {
	line := regexp.MustCompile(`(?m)^install -D -m 0755 "\$bindir/vos-upgrade" "\$pkg/usr/lib/vereinos/vos-upgrade"$`)
	if !line.MatchString(read(t, "build-deb")) {
		t.Error("build-deb does not install /usr/lib/vereinos/vos-upgrade with mode 0755")
	}
	if !strings.Contains(read(t, "../core/internal/updateproto/updateproto.go"), `Updater = "/usr/lib/vereinos/vos-upgrade"`) {
		t.Error("the core looks for vos-upgrade elsewhere")
	}
}

// backupKeyService is the root service that writes the public key of the
// web UI to the recipients file.
const backupKeyService = "vos-backup-key.service"

// vos-backup-key.path starts the service when vos-core leaves a public
// key; the service runs install-recipient as root, oneshot, without
// network, with only the request directory and /etc/vereinos writable.
func TestBackupKeyUnits(t *testing.T) {
	p := unit(t, "vos-backup-key.path")
	if got := p["Path.PathExists"]; !slices.Equal(got, []string{"/var/lib/vereinos/backup-key/request.txt"}) {
		t.Errorf("PathExists=%q", got)
	}
	if !slices.Equal(p["Path.Unit"], []string{backupKeyService}) || !slices.Equal(p["Install.WantedBy"], []string{"multi-user.target"}) {
		t.Errorf("Unit=%q WantedBy=%q", p["Path.Unit"], p["Install.WantedBy"])
	}
	// The core writes the request where the path unit looks.
	if !strings.Contains(read(t, "../core/internal/backupstatus/handler.go"), `RequestDir  = "backup-key"`) ||
		!strings.Contains(read(t, "../core/internal/backupstatus/handler.go"), `RequestFile = "request.txt"`) {
		t.Error("the core writes the key request elsewhere")
	}
	u := unit(t, backupKeyService)
	for k, v := range map[string]string{
		"Service.Type":                    "oneshot",
		"Service.ExecStart":               "/usr/bin/vos-core backup install-recipient --request /var/lib/vereinos/backup-key/request.txt",
		"Service.ProtectSystem":           "strict",
		"Service.ReadWritePaths":          "/etc/vereinos /var/lib/vereinos/backup-key",
		"Service.CapabilityBoundingSet":   "CAP_DAC_OVERRIDE",
		"Service.NoNewPrivileges":         "yes",
		"Service.PrivateNetwork":          "yes",
		"Service.IPAddressDeny":           "any",
		"Service.RestrictAddressFamilies": "AF_UNIX",
		"Service.ProtectHome":             "yes",
		"Service.PrivateTmp":              "yes",
		"Service.PrivateDevices":          "yes",
		"Service.ProtectKernelTunables":   "yes",
		"Service.ProtectKernelModules":    "yes",
		"Service.ProtectKernelLogs":       "yes",
		"Service.ProtectClock":            "yes",
		"Service.ProtectHostname":         "yes",
		"Service.RestrictRealtime":        "yes",
		"Service.LockPersonality":         "yes",
		"Service.SystemCallArchitectures": "native",
		"Service.UMask":                   "0022",
	} {
		if !slices.Equal(u[k], []string{v}) {
			t.Errorf("%s=%q, want %s", k, u[k], v)
		}
	}
	// root: the backups refuse a recipients file of another owner.
	for _, k := range []string{"Service.User", "Service.Group", "Install.WantedBy"} {
		if len(u[k]) > 0 {
			t.Errorf("%s=%q", k, u[k])
		}
	}
	// The path unit is enabled and started like that of the core update,
	// its service is stopped on remove only.
	postinst := read(t, "maintscripts/postinst")
	if !strings.Contains(postinst, "vos-core-upgrade.path vos-core-restore.path vos-backup-key.path vos-backup-offsite-setup.path; do") {
		t.Error("postinst does not enable vos-backup-key.path")
	}
	if !strings.Contains(read(t, "maintscripts/prerm"), backupKeyService) || !strings.Contains(read(t, "check-units"), backupKeyService) {
		t.Error("prerm or check-units do not name the service of the backup key")
	}
}

// The copy off-site (docs/backup.md, "Kopie außer Haus").
const (
	offsiteService = "vos-backup-offsite.service"
	offsiteTimer   = "vos-backup-offsite.timer"
	offsiteConfig  = "/etc/vereinos/backup-offsite.json"
)

// vos-backup-offsite.service runs as its own user with one capability,
// gets the access data only as a credential and sees nothing but the
// backups, its state, CA certificates and name resolution.
func TestOffsiteUnit(t *testing.T) {
	u := unit(t, offsiteService)
	want := map[string]string{
		"Unit.ConditionPathExists":        offsiteConfig,
		"Service.Type":                    "oneshot",
		"Service.User":                    "vereinos-offsite",
		"Service.Group":                   "vereinos-offsite",
		"Service.AmbientCapabilities":     "CAP_DAC_READ_SEARCH",
		"Service.CapabilityBoundingSet":   "CAP_DAC_READ_SEARCH",
		"Service.LoadCredential":          "offsite:" + offsiteConfig,
		"Service.ExecStart":               "/usr/bin/vos-core backup offsite push",
		"Service.TimeoutStartSec":         "6h",
		"Service.Nice":                    "10",
		"Service.IOSchedulingClass":       "idle",
		"Service.RestrictAddressFamilies": "AF_UNIX AF_INET AF_INET6",
		"Service.IPAddressDeny":           "link-local multicast",
		"Service.StateDirectory":          "vereinos-offsite",
		"Service.StateDirectoryMode":      "0755",
		"Service.TemporaryFileSystem":     "/var:ro",
		"Service.BindReadOnlyPaths":       "/var/backups/vereinos/core /var/backups/vereinos/modules",
		"Service.BindPaths":               "/var/lib/vereinos-offsite",
		"Service.NoNewPrivileges":         "yes",
		"Service.ProtectSystem":           "strict",
		"Service.ProtectHome":             "yes",
		"Service.PrivateTmp":              "yes",
		"Service.PrivateDevices":          "yes",
		"Service.ProtectProc":             "invisible",
	}
	for k, v := range want {
		if !slices.Equal(u[k], []string{v}) {
			t.Errorf("%s=%q, want %s", k, u[k], v)
		}
	}
	// PrivateUsers= would take the capability its effect on the files of
	// vereinos; ReadWritePaths= is not needed beside the state directory.
	// IPAddressAllow= is not needed: loopback stays open for a local
	// resolver, and vos-core refuses it for HTTPS at connect time.
	for _, k := range []string{"Service.PrivateUsers", "Service.ReadWritePaths", "Service.ReadOnlyPaths", "Service.Environment", "Install.WantedBy", "Service.SetCredential", "Service.IPAddressAllow"} {
		if len(u[k]) > 0 {
			t.Errorf("%s=%q", k, u[k])
		}
	}
	// The constants of the core name the same paths.
	src := read(t, "../core/internal/offsite/config.go")
	for _, s := range []string{`DefaultConfig = "` + offsiteConfig + `"`, `CredentialName = "offsite"`, `DefaultStatusDir = "/var/lib/vereinos-offsite"`} {
		if !strings.Contains(src, s) {
			t.Errorf("core/internal/offsite/config.go lacks %s", s)
		}
	}
	if !regexp.MustCompile(`(?m)^u vereinos-offsite +- "[^"]+" +/var/lib/vereinos-offsite +/usr/sbin/nologin$`).MatchString(read(t, "sysusers.conf")) {
		t.Error("sysusers.conf lacks the user vereinos-offsite")
	}

	var hidden []string
	for _, v := range u["Service.InaccessiblePaths"] {
		for _, p := range strings.Fields(v) {
			hidden = append(hidden, strings.TrimPrefix(p, "-"))
		}
	}
	binds := strings.Fields(strings.Join(append(slices.Clone(u["Service.BindReadOnlyPaths"]), u["Service.BindPaths"]...), " "))
	under := func(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }
	visible := func(p string) bool {
		for _, h := range hidden {
			if under(p, h) {
				return false
			}
		}
		if under(p, "/home") || under(p, "/root") || under(p, "/run/user") {
			return false // ProtectHome=yes
		}
		if under(p, "/var") {
			for _, b := range binds {
				if under(p, b) {
					return true
				}
			}
			return false // TemporaryFileSystem=/var:ro
		}
		return true
	}
	for p, want := range map[string]bool{
		"/var/lib/vereinos/core.db":                                    false,
		"/var/lib/vereinos/core.key":                                   false,
		"/var/lib/vereinos-supervisor/secrets/chat":                    false,
		"/var/lib/vereinos-docker/volumes":                             false,
		"/var/cache/vereinos-supervisor/docker/config.json":            false,
		"/var/lib/vos-core-upgrade/state.json":                         false,
		"/etc/shadow":                                                  false,
		"/etc/gshadow":                                                 false,
		"/etc/ssh/ssh_host_ed25519_key":                                false,
		"/etc/ssl/private/key.pem":                                     false,
		offsiteConfig:                                                  false,
		"/etc/vereinos/core.json":                                      false,
		"/home/admin/.ssh/id_ed25519":                                  false,
		"/root/.bash_history":                                          false,
		"/run/vereinos-supervisor/supervisor.sock":                     false,
		"/var/backups/vereinos/core/vereinos-core-x.tar.age":           true,
		"/var/backups/vereinos/modules/vereinos-module-chat-x.tar.age": true,
		"/var/lib/vereinos-offsite/status.json":                        true,
		"/etc/ssl/certs/ca-certificates.crt":                           true,
		"/etc/resolv.conf":                                             true,
		"/etc/hosts":                                                   true,
	} {
		if visible(p) != want {
			t.Errorf("%s visible: %v, want %v", p, visible(p), want)
		}
	}

	conds := u["Service.ExecCondition"]
	if len(conds) != 1 {
		t.Fatalf("ExecCondition=%q", conds)
	}
	testOffsiteCondition(t, conds[0])
}

// testOffsiteCondition runs the shell of ExecCondition against a
// credentials directory (%d): exit 0 only for a credential with content,
// exit 1 (skipped) with the setup hint otherwise.
func testOffsiteCondition(t *testing.T, cond string) {
	t.Helper()
	script, ok := strings.CutPrefix(cond, "/bin/sh -c '")
	script, ok2 := strings.CutSuffix(script, "'")
	if !ok || !ok2 || strings.Contains(script, "'") || strings.ContainsAny(script, "$\\") || strings.Count(script, "%") != 1 || !strings.Contains(script, "test -s %d/offsite") {
		t.Fatalf("ExecCondition is not /bin/sh -c 'test -s %%d/offsite …' without other specifiers: %s", cond)
	}
	if !strings.Contains(script, "sudo vos-core backup offsite setup (docs/backup.md)") {
		t.Errorf("hint missing: %s", script)
	}
	if runtime.GOOS == "windows" {
		return
	}
	dir := t.TempDir()
	script = strings.ReplaceAll(script, "%d", dir)
	for _, tc := range []struct {
		name    string
		content *string
		code    int
	}{
		{"missing", nil, 1},
		{"empty", new(""), 1},
		{"with a config", new(`{"type":"webdav"}`), 0},
	} {
		file := filepath.Join(dir, "offsite")
		_ = os.Remove(file)
		if tc.content != nil {
			if err := os.WriteFile(file, []byte(*tc.content), 0o600); err != nil {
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
		if code != tc.code || (code != 0) != strings.Contains(stderr.String(), "offsite setup") {
			t.Errorf("%s: exit %d, want %d; stderr %q", tc.name, code, tc.code, stderr.String())
		}
	}
}

// The timer is switched on like those of the backups, and every script
// names the new units.
func TestOffsiteInPackage(t *testing.T) {
	postinst := read(t, "maintscripts/postinst")
	for _, s := range []string{"deb-systemd-helper unmask vos-backup-offsite.service", "vos-supervisor-backup.timer vos-backup-offsite.timer vos-core-upgrade.path vos-core-restore.path vos-backup-key.path vos-backup-offsite-setup.path; do"} {
		if !strings.Contains(postinst, s) {
			t.Errorf("postinst lacks %q", s)
		}
	}
	if !strings.Contains(read(t, "check-units"), offsiteService) {
		t.Error("check-units does not check " + offsiteService)
	}
}

// offsiteSetupService is the root service that carries out the setup of
// the copy off-site from the web UI.
const offsiteSetupService = "vos-backup-offsite-setup.service"

// vos-backup-offsite-setup.path starts the service when vos-core leaves a
// request in its RAM runtime directory; the service runs install-request
// as root, oneshot, without network, with one capability and only the
// request, /etc/vereinos and the state of the copy writable.
func TestOffsiteSetupUnits(t *testing.T) {
	const request = "/run/vereinos/offsite-setup/request.json"
	p := unit(t, "vos-backup-offsite-setup.path")
	if got := p["Path.PathExists"]; !slices.Equal(got, []string{request}) {
		t.Errorf("PathExists=%q", got)
	}
	if !slices.Equal(p["Path.Unit"], []string{offsiteSetupService}) || !slices.Equal(p["Install.WantedBy"], []string{"multi-user.target"}) {
		t.Errorf("Unit=%q WantedBy=%q", p["Path.Unit"], p["Install.WantedBy"])
	}
	// The core and the root service name the same paths.
	src := read(t, "../core/internal/offsite/request.go")
	for _, s := range []string{`RequestDirName = "offsite-setup"`, `RequestFile = "request.json"`, `DefaultRequest = "/run/vereinos/" + RequestDirName + "/" + RequestFile`,
		`DefaultResultDir = "/run/vos-backup-offsite-setup"`, `ResultFile = "result.json"`, `DefaultTarget = "/etc/vereinos/backup-offsite.target.json"`, `DefaultLock = "/etc/vereinos/backup-offsite.lock"`} {
		if !strings.Contains(src, s) {
			t.Errorf("core/internal/offsite/request.go lacks %s", s)
		}
	}
	u := unit(t, offsiteSetupService)
	for k, v := range map[string]string{
		"Service.Type":                     "oneshot",
		"Service.ExecStart":                "/usr/bin/vos-core backup offsite install-request --request " + request,
		"Service.ProtectSystem":            "strict",
		"Service.ReadWritePaths":           "/etc/vereinos /run/vereinos/offsite-setup -/var/lib/vereinos-offsite",
		"Service.CapabilityBoundingSet":    "CAP_DAC_OVERRIDE",
		"Service.RuntimeDirectory":         "vos-backup-offsite-setup",
		"Service.RuntimeDirectoryMode":     "0755",
		"Service.RuntimeDirectoryPreserve": "yes",
		"Service.NoNewPrivileges":          "yes",
		"Service.PrivateNetwork":           "yes",
		"Service.IPAddressDeny":            "any",
		"Service.RestrictAddressFamilies":  "AF_UNIX",
		"Service.ProtectHome":              "yes",
		"Service.PrivateTmp":               "yes",
		"Service.PrivateDevices":           "yes",
		"Service.ProtectKernelTunables":    "yes",
		"Service.ProtectKernelModules":     "yes",
		"Service.ProtectKernelLogs":        "yes",
		"Service.ProtectClock":             "yes",
		"Service.ProtectHostname":          "yes",
		"Service.RestrictRealtime":         "yes",
		"Service.LockPersonality":          "yes",
		"Service.MemoryDenyWriteExecute":   "yes",
		"Service.SystemCallArchitectures":  "native",
		"Service.UMask":                    "0022",
	} {
		if !slices.Equal(u[k], []string{v}) {
			t.Errorf("%s=%q, want %s", k, u[k], v)
		}
	}
	// root, without ambient capabilities or credentials.
	for _, k := range []string{"Service.User", "Service.Group", "Install.WantedBy", "Service.AmbientCapabilities", "Service.LoadCredential", "Service.ReadOnlyPaths"} {
		if len(u[k]) > 0 {
			t.Errorf("%s=%q", k, u[k])
		}
	}
	// The core keeps the request in RAM, readable by itself only.
	c := unit(t, "vos-core.service")
	if !slices.Equal(c["Service.RuntimeDirectory"], []string{"vereinos"}) || !slices.Equal(c["Service.RuntimeDirectoryMode"], []string{"0700"}) {
		t.Errorf("vos-core.service RuntimeDirectory=%q mode %q", c["Service.RuntimeDirectory"], c["Service.RuntimeDirectoryMode"])
	}
	if !strings.Contains(read(t, "maintscripts/prerm"), offsiteSetupService) || !strings.Contains(read(t, "check-units"), offsiteSetupService) {
		t.Error("prerm or check-units do not name the service of the off-site setup")
	}
}
