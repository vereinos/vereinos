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
	"time"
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
// and a chat module, so each copy is its own checkout with its own path.
func checkout(t *testing.T, name string) string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "browsercheck"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), name)
	for path, content := range map[string]string{
		"scripts/browsercheck":          string(script),
		"modules/imkerei/Dockerfile":    "FROM scratch\n",
		"modules/imkerei/module.json":   `{"memory_mb": 64, "cpu": 0.5}` + "\n",
		"modules/chat/Dockerfile":       "FROM scratch\n",
		"modules/chat/module.json":      `{"memory_mb": 96, "cpu": 0.5}` + "\n",
		"modules/beitraege/Dockerfile":  "FROM scratch\n",
		"modules/beitraege/module.json": `{"memory_mb": 64, "cpu": 0.5}` + "\n",
		"modules/spenden/Dockerfile":    "FROM scratch\n",
		"modules/spenden/module.json":   `{"memory_mb": 64, "cpu": 0.5}` + "\n",
		"modules/finanzen/Dockerfile":   "FROM scratch\n",
		"modules/finanzen/module.json":  `{"memory_mb": 64, "cpu": 0.5}` + "\n",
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

// stubDockerCore plays Docker for scripts/browsercheck --core: builds,
// network, volume, stop and exec work, as do the commands of an operator
// (run of oidc-client, ingress or backup keygen, which prints a fake
// identity, and the helper that makes the backup directory); "logs"
// prints $STUB_CORE_LOG as long as the container exists (not after "rm",
// nor when a core with --rm stopped); "logs -f" is slow to write, as under
// load, so a script that relies on it at the end loses the log. "ps"
// finds the running core while $STUB_CORE_UP is 1 ("ps -a" finds a
// stopped one never), the runner (run without -d) fails. A run with the
// data key or the restore marker of the fees notes the size of the key,
// the marker and both paths in $STUB_LOG.key, .restored and .paths.
const stubDockerCore = `#!/bin/sh
echo "$*" >>"$STUB_LOG"
case $1 in
info | build | network | volume | exec) exit 0 ;;
stop) [ ! -e "$STUB_LOG.autorm" ] || : >"$STUB_LOG.gone"; exit 0 ;;
rm) case "$*" in *-core) : >"$STUB_LOG.gone" ;; esac; exit 0 ;;
run)
	case " $* " in
	*" -d "*"-core "*)
		rm -f "$STUB_LOG.gone" "$STUB_LOG.autorm"
		case " $* " in *" --rm "*)
			: >"$STUB_LOG.autorm"
			[ "$STUB_CORE_UP" = 1 ] || : >"$STUB_LOG.gone" ;;
		esac ;;
	esac
	for a; do
		case $a in
		*:/run/secrets/data_key:ro) f=${a%%:/run/secrets/*}; echo "$f" >>"$STUB_LOG.paths"; wc -c <"$f" | tr -d ' ' >>"$STUB_LOG.key" ;;
		*:/run/secrets/restored_at:ro) f=${a%%:/run/secrets/*}; echo "$f" >>"$STUB_LOG.paths"; cat "$f" >>"$STUB_LOG.restored" ;;
		esac
	done
	case " $* " in
	*" -d "*) echo 0123abcd; exit 0 ;;
	*" oidc-client set "* | *" ingress set "* | *" --entrypoint install "*) exit 0 ;;
	*" backup keygen "*) echo "AGE-SECRET-KEY-PQ-1STUBIDENTITY"; exit 0 ;;
	esac
	exit 1 ;;
logs)
	case " $* " in *" -f "*) sleep 1 ;; esac
	[ ! -e "$STUB_LOG.gone" ] || { echo "No such container" >&2; exit 1; }
	cat "$STUB_CORE_LOG"; exit 0 ;;
ps) case " $* " in *" -aq "*) exit 0 ;; esac; [ "$STUB_CORE_UP" = 1 ] && echo 0123abcd; exit 0 ;;
*) exit 1 ;;
esac
`

type coreRun struct {
	calls []string
	// key, restored and paths: what the stub saw of the files of the fees.
	key, restored string
	paths         []string
	code          int
	coreLog       string
	report        string
}

func runBrowsercheckCore(t *testing.T, log string, up bool, args ...string) coreRun {
	t.Helper()
	root := checkout(t, "wt")
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, "docker"), []byte(stubDockerCore), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stub, "core.log"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	upFlag := "0"
	if up {
		upFlag = "1"
	}
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command("sh", append([]string{filepath.Join(root, "scripts", "browsercheck"), "--out", out}, args...)...)
	cmd.Env = append(os.Environ(),
		"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"),
		"STUB_LOG="+filepath.Join(stub, "log"),
		"STUB_CORE_LOG="+filepath.Join(stub, "core.log"),
		"STUB_CORE_UP="+upFlag,
	)
	err := cmd.Run()
	r := coreRun{}
	if ee, ok := err.(*exec.ExitError); ok {
		r.code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(stub, "log"))
	r.calls = strings.Split(strings.TrimSpace(string(calls)), "\n")
	key, _ := os.ReadFile(filepath.Join(stub, "log.key"))
	r.key = strings.TrimSpace(string(key))
	restored, _ := os.ReadFile(filepath.Join(stub, "log.restored"))
	r.restored = strings.TrimSpace(string(restored))
	paths, _ := os.ReadFile(filepath.Join(stub, "log.paths"))
	r.paths = strings.Fields(string(paths))
	coreLog, _ := os.ReadFile(filepath.Join(out, "core.log"))
	r.coreLog = string(coreLog)
	report, _ := os.ReadFile(filepath.Join(out, "report.md"))
	r.report = string(report)
	return r
}

const (
	testSetupCode = "ABCDE-FGHIJ-KLMNO-PQRS7"
	codeLine      = `time=2026-11-04T12:00:00Z level=WARN msg="vos-core: no administrator account yet." url=http://localhost:8300/einrichten code=` + testSetupCode + "\n"
	listening     = "2026/11/04 12:00:00 INFO vos-core listening addr=127.0.0.1:8300 version=browsercheck\n"
)

// --core: the one-time code reaches the runner through the environment
// only, core.log has it blacked out, and every way out ends with exit 2,
// a clear message and the own containers and network removed.
func TestBrowsercheckCore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	for _, tc := range []struct {
		name    string
		log     string
		up      bool
		message string
		runner  bool
	}{
		{"core ready, runner writes no report", codeLine + listening, true, "keinen Bericht", true},
		{"no code in the log", listening, true, "Einmal-Code steht nicht im Log", false},
		{"core stopped", codeLine, false, "vos-core hat sich beendet", false},
	} {
		r := runBrowsercheckCore(t, tc.log, tc.up, "--core")
		if r.code != 2 {
			t.Errorf("%s: exit %d, want 2; calls %q", tc.name, r.code, r.calls)
		}
		if !strings.Contains(r.report, tc.message) {
			t.Errorf("%s: report.md %q lacks %q", tc.name, r.report, tc.message)
		}
		if !strings.Contains(r.report, "core.log") {
			t.Errorf("%s: report.md does not point to core.log", tc.name)
		}
		if strings.Contains(r.coreLog, testSetupCode) || strings.Contains(r.coreLog, strings.ReplaceAll(testSetupCode, "-", "")) {
			t.Errorf("%s: core.log holds the setup code: %q", tc.name, r.coreLog)
		}
		var runnerCall string
		removed, netRemoved, volRemoved := false, false, false
		// The route module is registered between the first start of the
		// core and the second, while it is stopped.
		var order []string
		for _, c := range r.calls {
			f := strings.Fields(c)
			switch {
			case len(f) > 1 && f[0] == "run" && f[1] == "-d" && strings.Contains(c, "-core "):
				order = append(order, "start")
			case len(f) > 0 && f[0] == "stop":
				order = append(order, "stop")
			case len(f) > 0 && f[0] == "run" && strings.Contains(c, " ingress set imkerei --upstream http://127.0.0.1:9"):
				order = append(order, "route")
			}
		}
		// The whole log of every start, with nothing but the code replaced.
		starts := strings.Count(strings.Join(order, ","), "start")
		if want := strings.Repeat(strings.ReplaceAll(tc.log, testSetupCode, "<geschwärzt>"), starts); starts == 0 || r.coreLog != want {
			t.Errorf("%s: core.log %q is not the blacked-out log of %d starts, want %q", tc.name, r.coreLog, starts, want)
		}
		if tc.runner && strings.Join(order, ",") != "start,stop,route,start" {
			t.Errorf("%s: core started and route set in the order %v", tc.name, order)
		}
		for _, c := range r.calls {
			if strings.Contains(c, testSetupCode) {
				t.Errorf("%s: the setup code is on a command line: %q", tc.name, c)
			}
			f := strings.Fields(c)
			switch {
			case len(f) > 1 && f[0] == "run" && strings.Contains(c, "VOS_E2E_MODE=core"):
				runnerCall = c
			case len(f) > 2 && f[0] == "rm" && f[1] == "-f":
				removed = strings.HasSuffix(c, "-core") && strings.Contains(c, "-runner ")
			case len(f) > 2 && f[0] == "network" && f[1] == "rm":
				netRemoved = true
			case len(f) > 2 && f[0] == "volume" && f[1] == "rm" && strings.HasSuffix(c, "-data"):
				volRemoved = true
			case strings.Contains(c, "prune") || (len(f) > 0 && (f[0] == "rmi" || f[0] == "image")):
				t.Errorf("%s: deletes images: %q", tc.name, c)
			}
		}
		if (runnerCall != "") != tc.runner {
			t.Errorf("%s: runner started %v, want %v", tc.name, runnerCall != "", tc.runner)
		}
		if tc.runner && !regexp.MustCompile(` -e VOS_E2E_SETUP_CODE( |$)`).MatchString(runnerCall) {
			t.Errorf("%s: runner gets no VOS_E2E_SETUP_CODE from the environment: %q", tc.name, runnerCall)
		}
		// The backup identities of the restore flow: from the environment too, never on a command line.
		if tc.runner && !regexp.MustCompile(` -e VOS_E2E_RESTORE_IDENTITY -e VOS_E2E_RESTORE_OTHER( |$)`).MatchString(runnerCall) {
			t.Errorf("%s: runner gets no backup identities from the environment: %q", tc.name, runnerCall)
		}
		for _, c := range r.calls {
			if strings.Contains(c, "STUBIDENTITY") {
				t.Errorf("%s: a backup identity is on a command line: %q", tc.name, c)
			}
			if f := strings.Fields(c); len(f) > 1 && f[0] == "run" && f[1] == "-d" && strings.Contains(c, "-core ") && !strings.Contains(c, " -e VOS_BACKUP_DIR=/data/backups ") {
				t.Errorf("%s: the core starts without the backup directory of the restore: %q", tc.name, c)
			}
		}
		if !removed || !netRemoved || !volRemoved {
			t.Errorf("%s: cleanup removed containers %v, network %v, volume %v; calls %q", tc.name, removed, netRemoved, volRemoved, r.calls)
		}
	}
}

// --core excludes --module, --selftest, --break-secret and flows of modules.
func TestBrowsercheckCoreUsage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	for _, args := range [][]string{
		{"--core", "--module", "imkerei"},
		{"--core", "--selftest"},
		{"--core", "--break-secret"},
		{"--core", "--flow", "imkerei/planung"},
	} {
		r := runBrowsercheckCore(t, "", false, args...)
		if r.code != 2 || len(r.calls) > 1 || r.calls[0] != "" {
			t.Errorf("%v: exit %d with calls %q, want exit 2 before Docker", args, r.code, r.calls)
		}
	}
}

// --module chat: the test core starts without rights, the probe does not
// wait for the member directory, memory comes from module.json, and
// --break-secret is refused before Docker.
func TestBrowsercheckChat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	r := runBrowsercheckCore(t, "", true, "--module", "chat")
	if r.code != 2 || !strings.Contains(r.report, "keinen Bericht") {
		t.Fatalf("exit %d, report %q; want exit 2 after the runner", r.code, r.report)
	}
	var core, module, probe, runner string
	for _, c := range r.calls {
		switch {
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/testcore:"):
			core = c
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/chat:"):
			module = c
		case strings.HasPrefix(c, "exec ") && strings.Contains(c, " probe"):
			probe = c
		case strings.HasPrefix(c, "run --rm"):
			runner = c
		}
	}
	if !strings.Contains(core, "-rights  -selftest-socket") {
		t.Errorf("test core not started with empty -rights: %q", core)
	}
	// The menu group of the flow sdk/group, from the image (Dockerfile).
	if !strings.Contains(core, "-selftest-socket /tmp/selftest.sock -group /group") {
		t.Errorf("test core without the manifests of the menu group: %q", core)
	}
	// "For me" of the flow sdk/selfservice, from the image (Dockerfile).
	if !strings.Contains(core, " -selfservice /selfservice") {
		t.Errorf("test core without the manifests of \"For me\": %q", core)
	}
	if !strings.Contains(module, "--memory 96m") || !strings.Contains(module, "VOS_MODULE_ID=chat") {
		t.Errorf("chat container: %q", module)
	}
	if strings.Contains(module, "VOS_DATA_KEY_FILE") || strings.Contains(module, "VOS_RESTORED_AT_FILE") || r.key != "" {
		t.Errorf("chat container gets the files of the fees: %q", module)
	}
	if !strings.HasSuffix(probe, "probe -members-optional") {
		t.Errorf("probe: %q, want -members-optional", probe)
	}
	if !strings.Contains(runner, "VOS_E2E_MODULE=chat") {
		t.Errorf("runner: %q", runner)
	}

	r = runBrowsercheckCore(t, "", false, "--module", "chat", "--break-secret")
	if r.code != 2 || len(r.calls) > 1 || r.calls[0] != "" {
		t.Errorf("--break-secret: exit %d with calls %q, want exit 2 before Docker", r.code, r.calls)
	}
}

// --module beitraege: the test person holds every right of the module,
// the probe does not wait for the register, and --break-secret is refused
// before Docker.
func TestBrowsercheckBeitraege(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	r := runBrowsercheckCore(t, "", true, "--module", "beitraege")
	if r.code != 2 || !strings.Contains(r.report, "keinen Bericht") {
		t.Fatalf("exit %d, report %q; want exit 2 after the runner", r.code, r.report)
	}
	var core, module, probe, runner string
	for _, c := range r.calls {
		switch {
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/testcore:"):
			core = c
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/beitraege:"):
			module = c
		case strings.HasPrefix(c, "exec ") && strings.Contains(c, " probe"):
			probe = c
		case strings.HasPrefix(c, "run --rm"):
			runner = c
		}
	}
	if !strings.Contains(core, "-rights beitraege.lesen,beitraege.verwalten,beitraege.einziehen,beitraege.einrichten -selftest-socket") {
		t.Errorf("test core not started with the four rights: %q", core)
	}
	if !strings.Contains(module, "--memory 64m") || !strings.Contains(module, "VOS_MODULE_ID=beitraege") {
		t.Errorf("beitraege container: %q", module)
	}
	// A fresh data key and a restore marker, both deleted at the end.
	for _, want := range []string{":/run/secrets/data_key:ro", ":/run/secrets/restored_at:ro",
		"VOS_DATA_KEY_FILE=/run/secrets/data_key", "VOS_RESTORED_AT_FILE=/run/secrets/restored_at"} {
		if !strings.Contains(module, want) {
			t.Errorf("beitraege container lacks %q: %q", want, module)
		}
	}
	if r.key != "32" {
		t.Errorf("data key of %q bytes, want 32", r.key)
	}
	if at, err := time.Parse(time.RFC3339, r.restored); err != nil || time.Since(at) > time.Hour || at.Location() != time.UTC {
		t.Errorf("restore marker %q: %v", r.restored, err)
	}
	if len(r.paths) != 2 {
		t.Errorf("paths of the files %q", r.paths)
	}
	for _, p := range r.paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there after the run: %v", p, err)
		}
	}
	if !strings.HasSuffix(probe, "probe -members-optional") {
		t.Errorf("probe: %q, want -members-optional", probe)
	}
	if !strings.Contains(runner, "VOS_E2E_MODULE=beitraege") {
		t.Errorf("runner: %q", runner)
	}

	r = runBrowsercheckCore(t, "", false, "--module", "beitraege", "--break-secret")
	if r.code != 2 || len(r.calls) > 1 || r.calls[0] != "" {
		t.Errorf("--break-secret: exit %d with calls %q, want exit 2 before Docker", r.code, r.calls)
	}
}

// --module spenden: every right of the module, a fresh data key and a
// restore marker of now (the flow bestaetigung confirms it), both deleted
// at the end; the probe does not wait for the register, and
// --break-secret is refused before Docker.
func TestBrowsercheckSpenden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	r := runBrowsercheckCore(t, "", true, "--module", "spenden")
	if r.code != 2 || !strings.Contains(r.report, "keinen Bericht") {
		t.Fatalf("exit %d, report %q; want exit 2 after the runner", r.code, r.report)
	}
	var core, module, probe string
	for _, c := range r.calls {
		switch {
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/testcore:"):
			core = c
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/spenden:"):
			module = c
		case strings.HasPrefix(c, "exec ") && strings.Contains(c, " probe"):
			probe = c
		}
	}
	if !strings.Contains(core, "-rights spenden.lesen,spenden.verwalten,spenden.bestaetigen,spenden.einrichten -selftest-socket") {
		t.Errorf("test core not started with the four rights: %q", core)
	}
	// Kai, Lea, Ina, Ole and Vera hold nothing outside the treasury.
	if !strings.Contains(core, "-partial-rights  -mixed-rights  -auditor-rights  -co-auditor-rights  -confirm-rights  -selfservice") {
		t.Errorf("test core not started without Kai's, Lea's, Ina's, Ole's and Vera's rights: %q", core)
	}
	for _, want := range []string{":/run/secrets/data_key:ro", ":/run/secrets/restored_at:ro",
		"VOS_DATA_KEY_FILE=/run/secrets/data_key", "VOS_RESTORED_AT_FILE=/run/secrets/restored_at"} {
		if !strings.Contains(module, want) {
			t.Errorf("spenden container lacks %q: %q", want, module)
		}
	}
	if at, err := time.Parse(time.RFC3339, r.restored); err != nil || time.Since(at) > time.Hour || at.Location() != time.UTC {
		t.Errorf("restore marker %q: %v", r.restored, err)
	}
	if r.key != "32" || len(r.paths) != 2 {
		t.Errorf("data key of %q bytes, paths %q", r.key, r.paths)
	}
	for _, p := range r.paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there after the run: %v", p, err)
		}
	}
	if !strings.HasSuffix(probe, "probe -members-optional") {
		t.Errorf("probe: %q, want -members-optional", probe)
	}
	r = runBrowsercheckCore(t, "", false, "--module", "spenden", "--break-secret")
	if r.code != 2 || len(r.calls) > 1 || r.calls[0] != "" {
		t.Errorf("--break-secret: exit %d with calls %q, want exit 2 before Docker", r.code, r.calls)
	}
}

// --module finanzen: all six rights of the module, a fresh data key and a
// restore marker of now (the flow wiederherstellung confirms it), both
// deleted at the end; the probe does not wait for the register, and
// --break-secret is refused before Docker.
func TestBrowsercheckFinanzen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	r := runBrowsercheckCore(t, "", true, "--module", "finanzen")
	if r.code != 2 || !strings.Contains(r.report, "keinen Bericht") {
		t.Fatalf("exit %d, report %q; want exit 2 after the runner", r.code, r.report)
	}
	var core, module, probe string
	for _, c := range r.calls {
		switch {
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/testcore:"):
			core = c
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/finanzen:"):
			module = c
		case strings.HasPrefix(c, "exec ") && strings.Contains(c, " probe"):
			probe = c
		}
	}
	if !strings.Contains(core, "-rights finanzen.lesen,finanzen.buchen,finanzen.bestaetigen,finanzen.abschliessen,finanzen.pruefen,finanzen.einrichten -selftest-socket") {
		t.Errorf("test core not started with the six rights: %q", core)
	}
	if !strings.Contains(core, "-group /group -partial-rights finanzen.teilkasse") {
		t.Errorf("test core not started with Kai's sub cash box: %q", core)
	}
	if !strings.Contains(core, "-mixed-rights finanzen.lesen,finanzen.teilkasse -auditor-rights") {
		t.Errorf("test core not started with Lea's rights: %q", core)
	}
	if !strings.Contains(core, "-auditor-rights finanzen.lesen,finanzen.pruefen -co-auditor-rights finanzen.lesen,finanzen.pruefen,finanzen.bestaetigen -confirm-rights finanzen.bestaetigen -selfservice") {
		t.Errorf("test core not started with Ina's and Ole's rights: %q", core)
	}
	for _, want := range []string{":/run/secrets/data_key:ro", ":/run/secrets/restored_at:ro",
		"VOS_DATA_KEY_FILE=/run/secrets/data_key", "VOS_RESTORED_AT_FILE=/run/secrets/restored_at"} {
		if !strings.Contains(module, want) {
			t.Errorf("finanzen container lacks %q: %q", want, module)
		}
	}
	if at, err := time.Parse(time.RFC3339, r.restored); err != nil || time.Since(at) > time.Hour || at.Location() != time.UTC {
		t.Errorf("restore marker %q: %v", r.restored, err)
	}
	if r.key != "32" || len(r.paths) != 2 {
		t.Errorf("data key of %q bytes, paths %q", r.key, r.paths)
	}
	for _, p := range r.paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there after the run: %v", p, err)
		}
	}
	if !strings.HasSuffix(probe, "probe -members-optional") {
		t.Errorf("probe: %q, want -members-optional", probe)
	}
	r = runBrowsercheckCore(t, "", false, "--module", "finanzen", "--break-secret")
	if r.code != 2 || len(r.calls) > 1 || r.calls[0] != "" {
		t.Errorf("--break-secret: exit %d with calls %q, want exit 2 before Docker", r.code, r.calls)
	}
}

// stubDockerPasses plays Docker for the two passes of the treasury: as
// stubDockerCore, but the runner (run without -d) writes a report into the
// folder of its VOS_E2E_OUT with the exit code $STUB_CODE_<mode>, and in
// the mode vorjahr the report of both passes to the top with
// $STUB_CODE_TOP. The probe answers $STUB_PROBE_<n> at its n-th call (0
// without one). A run with the data key notes its checksum in
// $STUB_LOG.keysum.
const stubDockerPasses = `#!/bin/sh
echo "$*" >>"$STUB_LOG"
case $1 in
info | build | network | volume | stop | rm) exit 0 ;;
exec)
	n=$(($(cat "$STUB_LOG.probes" 2>/dev/null || echo 0) + 1))
	echo "$n" >"$STUB_LOG.probes"
	eval "rc=\${STUB_PROBE_$n:-0}"
	exit "$rc" ;;
run)
	host="" mode="" dir="" top=""
	prev=""
	for a; do
		case $prev in
		-v) case $a in *:/out) host=${a%:/out} ;; esac ;;
		-e) case $a in VOS_E2E_MODE=*) mode=${a#*=} ;; VOS_E2E_OUT=*) dir=${a#VOS_E2E_OUT=/out} ;; VOS_E2E_TOP=*) top=1 ;; esac ;;
		esac
		case $a in *:/run/secrets/data_key:ro) cksum <"${a%%:/run/secrets/*}" >>"$STUB_LOG.keysum" ;; esac
		prev=$a
	done
	case " $* " in *" -d "*) echo 0123abcd; exit 0 ;; esac
	[ -n "$host" ] || exit 1
	mkdir -p "$host$dir"
	eval "code=\${STUB_CODE_$mode:-0}"
	echo "$code" >"$host$dir/exit-code"
	echo "# stub $mode" >"$host$dir/report.md"
	echo "{}" >"$host$dir/report.json"
	if [ -n "$top" ]; then
		echo "$STUB_CODE_TOP" >"$host/exit-code"
		echo "# stub both" >"$host/report.md"
	fi
	exit 0 ;;
logs) exit 0 ;;
ps) case " $* " in *" -aq "*) exit 0 ;; esac; echo 0123abcd; exit 0 ;;
*) exit 1 ;;
esac
`

type passesRun struct {
	calls   []string
	keysums []string
	code    int
	out     string
}

func runBrowsercheckPasses(t *testing.T, env []string, args ...string) passesRun {
	t.Helper()
	root := checkout(t, "wt")
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, "docker"), []byte(stubDockerPasses), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command("sh", append([]string{filepath.Join(root, "scripts", "browsercheck"), "--out", out}, args...)...)
	cmd.Env = append(append(os.Environ(),
		"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"),
		"STUB_LOG="+filepath.Join(stub, "log"),
	), env...)
	err := cmd.Run()
	r := passesRun{out: out}
	if ee, ok := err.(*exec.ExitError); ok {
		r.code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(stub, "log"))
	r.calls = strings.Split(strings.TrimSpace(string(calls)), "\n")
	sums, _ := os.ReadFile(filepath.Join(stub, "log.keysum"))
	r.keysums = strings.Split(strings.TrimSpace(string(sums)), "\n")
	return r
}

// The calls of one kind in the order of the run: module starts, removals
// of the module, runners.
func passCalls(calls []string) (modules, removals, runners []string) {
	for _, c := range calls {
		switch {
		case strings.HasPrefix(c, "run -d") && strings.Contains(c, "/finanzen:"):
			modules = append(modules, c)
		case strings.HasPrefix(c, "rm -f ") && strings.HasSuffix(c, "-finanzen"):
			removals = append(removals, c)
		case strings.HasPrefix(c, "run --rm --name") && strings.Contains(c, "-runner "):
			runners = append(runners, c)
		}
	}
	return modules, removals, runners
}

// --module finanzen: after the flows the module starts anew with the same
// flags, an empty /data and a new data key, then the runner of the pass
// "Vorjahr"; the exit is the worse of both passes.
func TestBrowsercheckFinanzenVorjahr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	for _, tc := range []struct {
		name                string
		flows, vorjahr, top string
		code                int
	}{
		{"both green", "0", "0", "0", 0},
		{"second red", "0", "1", "1", 1},
		{"first red, report of both says green", "1", "0", "0", 1},
		{"second could not run", "1", "2", "2", 2},
	} {
		r := runBrowsercheckPasses(t, []string{"STUB_CODE_flows=" + tc.flows, "STUB_CODE_vorjahr=" + tc.vorjahr, "STUB_CODE_TOP=" + tc.top}, "--module", "finanzen")
		if r.code != tc.code {
			t.Errorf("%s: exit %d, want %d; calls %q", tc.name, r.code, tc.code, r.calls)
		}
		modules, removals, runners := passCalls(r.calls)
		if len(modules) != 2 || len(removals) != 1 || len(runners) != 2 {
			t.Fatalf("%s: %d module starts, %d removals, %d runners; calls %q", tc.name, len(modules), len(removals), len(runners), r.calls)
		}
		if modules[0] != modules[1] {
			t.Errorf("%s: the module starts differ:\n%s\n%s", tc.name, modules[0], modules[1])
		}
		for _, want := range []string{"--read-only", "--cap-drop ALL", "--security-opt no-new-privileges", "--memory 64m", "--cpus 0.5",
			"--tmpfs /data:size=64m,uid=65532,gid=65532,mode=0700", "VOS_MODULE_URL=http://finanzen-test2345.localhost:8399"} {
			if !strings.Contains(modules[1], want) {
				t.Errorf("%s: second start lacks %q: %q", tc.name, want, modules[1])
			}
		}
		if len(r.keysums) != 2 || r.keysums[0] == r.keysums[1] {
			t.Errorf("%s: data keys %q, want two different", tc.name, r.keysums)
		}
		// Removed between the starts, before the second runner.
		order := []string{}
		for _, c := range r.calls {
			switch {
			case c == modules[0] && len(order) == 0:
				order = append(order, "start")
			case c == removals[0]:
				order = append(order, "rm")
			case c == runners[0]:
				order = append(order, "flows")
			case c == runners[1]:
				order = append(order, "vorjahr")
			case c == modules[1] && len(order) > 0:
				order = append(order, "start")
			}
		}
		if got := strings.Join(order[:5], ","); got != "start,flows,rm,start,vorjahr" {
			t.Errorf("%s: order %s", tc.name, got)
		}
		for _, want := range []string{"VOS_E2E_MODE=vorjahr", "VOS_E2E_OUT=/out/vorjahr", "VOS_E2E_TOP=/out", "VOS_E2E_FIRST=/out/report.json", "VOS_E2E_MODULE=finanzen"} {
			if !strings.Contains(runners[1], want) {
				t.Errorf("%s: second runner lacks %q: %q", tc.name, want, runners[1])
			}
		}
		if !strings.Contains(runners[0], "VOS_E2E_MODE=flows") || strings.Contains(runners[0], "VOS_E2E_TOP") {
			t.Errorf("%s: first runner %q", tc.name, runners[0])
		}
		if _, err := os.Stat(filepath.Join(r.out, "module-vorjahr.log")); err != nil {
			t.Errorf("%s: module-vorjahr.log: %v", tc.name, err)
		}
	}
}

// --flow picks the pass: finanzen-vorjahr/<flow> only the second (one
// start of the module, no first report), finanzen/<flow> only the first;
// other modules have no pass "Vorjahr".
func TestBrowsercheckFinanzenVorjahrFlow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	codes := []string{"STUB_CODE_TOP=0"}
	r := runBrowsercheckPasses(t, codes, "--module", "finanzen", "--flow", "finanzen-vorjahr/abschluss")
	modules, removals, runners := passCalls(r.calls)
	if r.code != 0 || len(modules) != 1 || len(removals) != 0 || len(runners) != 1 {
		t.Fatalf("finanzen-vorjahr/abschluss: exit %d, %d starts, %d removals, %d runners; calls %q", r.code, len(modules), len(removals), len(runners), r.calls)
	}
	if !strings.Contains(runners[0], "VOS_E2E_MODE=vorjahr") || !strings.Contains(runners[0], "VOS_E2E_FLOW=finanzen-vorjahr/abschluss") || strings.Contains(runners[0], "VOS_E2E_FIRST") {
		t.Errorf("runner %q", runners[0])
	}
	if _, err := os.Stat(filepath.Join(r.out, "module-vorjahr.log")); err != nil {
		t.Errorf("module-vorjahr.log: %v", err)
	}

	r = runBrowsercheckPasses(t, codes, "--module", "finanzen", "--flow", "finanzen/zaehlen")
	modules, _, runners = passCalls(r.calls)
	if r.code != 0 || len(modules) != 1 || len(runners) != 1 || !strings.Contains(runners[0], "VOS_E2E_MODE=flows") || !strings.Contains(runners[0], "VOS_E2E_FLOW=finanzen/zaehlen") {
		t.Errorf("finanzen/zaehlen: exit %d, starts %d, runners %q", r.code, len(modules), runners)
	}

	for _, args := range [][]string{
		{"--module", "imkerei", "--flow", "finanzen-vorjahr/abschluss"},
		{"--module", "finanzen", "--selftest", "--flow", "finanzen-vorjahr"},
		{"--module", "finanzen", "--flow", "finanzen-vorjahr/a/b"},
	} {
		r := runBrowsercheckPasses(t, nil, args...)
		if r.code != 2 || len(r.calls) > 1 || r.calls[0] != "" {
			t.Errorf("%v: exit %d with calls %q, want exit 2 before Docker", args, r.code, r.calls)
		}
	}
}

// A module that does not come up again in the pass "Vorjahr" ends the
// check with exit 2 and says so; the report of the first pass stays.
func TestBrowsercheckFinanzenVorjahrHealth(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	r := runBrowsercheckPasses(t, []string{"STUB_CODE_flows=1", "STUB_PROBE_2=3"}, "--module", "finanzen")
	_, _, runners := passCalls(r.calls)
	if r.code != 2 || len(runners) != 1 {
		t.Fatalf("exit %d with %d runners, want 2 after the first; calls %q", r.code, len(runners), r.calls)
	}
	report, _ := os.ReadFile(filepath.Join(r.out, "report.md"))
	for _, want := range []string{"Durchgang Vorjahr: Das Modul finanzen meldet sich mit einem falschen Secret", "Erster Durchgang (Abläufe): Exit 1, Bericht report-ablaeufe.md", "module-vorjahr.log"} {
		if !strings.Contains(string(report), want) {
			t.Errorf("report.md lacks %q: %q", want, report)
		}
	}
	if first, err := os.ReadFile(filepath.Join(r.out, "report-ablaeufe.md")); err != nil || !strings.Contains(string(first), "stub flows") {
		t.Errorf("report-ablaeufe.md %q: %v", first, err)
	}
	removed := false
	for _, c := range r.calls {
		if strings.HasPrefix(c, "rm -f ") && strings.Contains(c, "-runner ") && strings.HasSuffix(c, "-core") {
			removed = true
		}
	}
	if !removed {
		t.Errorf("cleanup did not remove the containers: %q", r.calls)
	}
}
