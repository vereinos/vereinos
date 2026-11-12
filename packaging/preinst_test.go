package packaging

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fakeSystemctl logs each call to $LOG and answers is-active vos-docker
// with $DOCKER_RC and the two backup starts with $CORE_RC and $SUP_RC.
const fakeSystemctl = `#!/bin/sh
echo "$*" >>"$LOG"
case "$*" in
"-q is-active vos-docker.service") exit "${DOCKER_RC:-0}" ;;
"start vos-core-backup.service") exit "${CORE_RC:-0}" ;;
"start vos-supervisor-backup.service") exit "${SUP_RC:-0}" ;;
esac
echo "fake systemctl: unexpected call: $*" >&2
exit 99
`

// TestPreinst runs preinst with sh against a test directory: the paths of
// systemd, the recipients file and policy-rc.d are rewritten in the script,
// and a fake systemctl in PATH records the calls.
func TestPreinst(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh")
	}
	const (
		core   = "start vos-core-backup.service"
		active = "-q is-active vos-docker.service"
		sup    = "start vos-supervisor-backup.service"
	)
	const override = "sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install ./<deb>"
	key := new("age1pq1example\n")
	for _, tc := range []struct {
		name string
		args []string
		// recipients is the content of the recipients file; nil: none.
		recipients *string
		noSystemd  bool
		// policy is the exit code of policy-rc.d; -1: there is none.
		policy int
		env    []string
		code   int
		calls  []string
		// stdout and stderr must contain these.
		stdout, stderr []string
	}{
		{name: "install", args: []string{"install"}, recipients: key, policy: -1},
		{name: "install over config files", args: []string{"install", "2026.10.0"}, recipients: key, policy: -1},
		{name: "abort-upgrade", args: []string{"abort-upgrade", "2026.11.0"}, recipients: key, policy: -1},
		{name: "no recipients", args: []string{"upgrade", "2026.10.0"}, policy: -1,
			stderr: []string{"updating without a backup", "sudo vos-core backup keygen"}},
		{name: "empty recipients", args: []string{"upgrade", "2026.10.0"}, recipients: new(""), policy: -1,
			stderr: []string{"updating without a backup", "sudo vos-core backup keygen"}},
		{name: "with recipients", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: -1,
			calls: []string{core, active, sup}, stdout: []string{"vereinos: backing up before the update …"}},
		{name: "vos-docker not running", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: -1, env: []string{"DOCKER_RC=3"},
			calls: []string{core, active}, stdout: []string{"vereinos: backing up before the update …"},
			stderr: []string{"modules not backed up: vos-docker is not running"}},
		{name: "core backup fails", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: -1, env: []string{"CORE_RC=1"},
			code: 1, calls: []string{core}, stderr: []string{"journalctl -u vos-core-backup.service", override}},
		{name: "module backup fails", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: -1, env: []string{"SUP_RC=1"},
			code: 1, calls: []string{core, active, sup}, stderr: []string{"journalctl -u vos-supervisor-backup.service", override}},
		{name: "override", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: -1, env: []string{"VOS_UPGRADE_WITHOUT_BACKUP=1"},
			stderr: []string{"VOS_UPGRADE_WITHOUT_BACKUP=1: updating without a backup"}},
		{name: "override needs 1", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: -1, env: []string{"VOS_UPGRADE_WITHOUT_BACKUP=yes"},
			calls: []string{core, active, sup}},
		{name: "policy-rc.d forbids", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: 101,
			stderr: []string{"policy-rc.d does not allow starting vos-core-backup.service", "policy-rc.d does not allow starting vos-supervisor-backup.service",
				"no backup unit was started; updating without a backup"}},
		{name: "policy-rc.d allows", args: []string{"upgrade", "2026.10.0"}, recipients: key, policy: 0,
			calls: []string{core, active, sup}},
		{name: "no systemd", args: []string{"upgrade", "2026.10.0"}, recipients: key, noSystemd: true, policy: -1,
			stderr: []string{"systemd is not running", "updating without a backup"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			systemd := filepath.Join(dir, "run-systemd-system")
			recipientsFile := filepath.Join(dir, "backup-recipients.txt")
			policy := filepath.Join(dir, "policy-rc.d")
			log := filepath.Join(dir, "calls.log")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte(fakeSystemctl), 0o755); err != nil {
				t.Fatal(err)
			}
			if !tc.noSystemd {
				if err := os.Mkdir(systemd, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if tc.recipients != nil {
				if err := os.WriteFile(recipientsFile, []byte(*tc.recipients), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.policy >= 0 {
				script := "#!/bin/sh\necho \"$*\" >>\"$LOG.policy\"\nexit " + strconv.Itoa(tc.policy) + "\n"
				if err := os.WriteFile(policy, []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			script := read(t, "maintscripts/preinst")
			for from, to := range map[string]string{"/run/systemd/system": systemd, recipients: recipientsFile, "/usr/sbin/policy-rc.d": policy} {
				if !strings.Contains(script, from) {
					t.Fatalf("preinst does not name %s", from)
				}
				script = strings.ReplaceAll(script, from, to)
			}
			path := filepath.Join(dir, "preinst")
			if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			cmd := exec.Command("sh", append([]string{path}, tc.args...)...)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+log)
			cmd.Env = slices.DeleteFunc(cmd.Env, func(e string) bool { return strings.HasPrefix(e, "VOS_UPGRADE_WITHOUT_BACKUP=") })
			cmd.Env = append(cmd.Env, tc.env...)
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			var calls []string
			if data, err := os.ReadFile(log); err == nil {
				calls = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if code != tc.code || !slices.Equal(calls, tc.calls) {
				t.Errorf("exit %d, want %d; systemctl calls %q, want %q\nstdout: %s\nstderr: %s", code, tc.code, calls, tc.calls, stdout.String(), stderr.String())
			}
			for _, want := range tc.stdout {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("stdout lacks %q:\n%s", want, stdout.String())
				}
			}
			for _, want := range tc.stderr {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr lacks %q:\n%s", want, stderr.String())
				}
			}
			if !slices.ContainsFunc(tc.calls, func(c string) bool { return strings.HasPrefix(c, "start ") }) && stdout.Len() > 0 {
				t.Errorf("stdout without a backup: %s", stdout.String())
			}
			if tc.args[0] != "upgrade" && stderr.Len() > 0 {
				t.Errorf("stderr on %s: %s", tc.args[0], stderr.String())
			}
			if tc.policy >= 0 {
				data, err := os.ReadFile(log + ".policy")
				if err != nil || !strings.Contains(string(data), "vos-core-backup.service start\n") {
					t.Errorf("policy-rc.d not asked about vos-core-backup.service start: %q %v", data, err)
				}
			}
		})
	}
}
