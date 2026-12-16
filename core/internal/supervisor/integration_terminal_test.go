//go:build linux

package supervisor

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/termframe"
)

// TestIntegrationTerminal starts terminals through the API of serve with
// the real docker CLI, checks the boundary from inside the shell and the
// hardening with docker inspect, and removes them. It needs a reachable
// Docker daemon, the go command (it builds static vos-supervisor and vos)
// and a static /bin/busybox (busybox-static); it is skipped with -short.
// It touches only containers with its own scope label. Paths must be the
// same for the daemon: run it on the host.
func TestIntegrationTerminal(t *testing.T) {
	ctx := requireDocker(t)
	if err := staticELF(DefaultBusybox); err != nil {
		t.Skipf("no static BusyBox: %v", err)
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is needed to build vos-supervisor and vos")
	}
	bin := t.TempDir()
	for _, p := range []string{"vos-supervisor", "vos"} {
		cmd := exec.CommandContext(ctx, gobin, "build", "-o", filepath.Join(bin, p), "github.com/vereinos/vereinos/core/cmd/"+p)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", p, err, msg)
		}
	}

	scope := testID()
	run := socketDir(t)
	var logBuf lockedBuffer
	log := slog.New(slog.NewTextHandler(&logBuf, nil))
	m := newTerminalManager(&CLI{}, filepath.Join(run, "terminal"), Env{Now: time.Now,
		Executable: func() (string, error) { return filepath.Join(bin, "vos-supervisor"), nil }}, log)
	m.scope = scope
	api := &serveAPI{terminals: &terminalsHandler{m: m, log: log}, peers: peerPolicy{allowUnverified: true}, log: log}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		ids, _ := dockerRun(ctx, "", "ps", "-aq", "--filter", "label="+labelScope+"="+scope)
		for _, id := range strings.Fields(ids) {
			_, _ = dockerRun(ctx, "", "rm", "--force", id)
		}
		if m.imgTag != "" {
			_, _ = dockerRun(ctx, "", "image", "rm", m.imgTag)
		}
		t.Logf("log of the supervisor:\n%s", logBuf.String())
	})
	do := func(method, path string) (int, []byte) {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, "http://supervisor"+path, nil).WithContext(ctx))
		return rec.Code, rec.Body.Bytes()
	}
	create := func() string {
		t.Helper()
		code, body := do(http.MethodPost, TerminalsPath)
		var out struct{ ID, Socket string }
		if err := json.Unmarshal(body, &out); code != http.StatusCreated || err != nil {
			t.Fatalf("POST: %d %s", code, body)
		}
		if out.Socket != "terminal/"+out.ID+"/"+PTYSocketName {
			t.Fatalf("socket %q", out.Socket)
		}
		return out.ID
	}
	containers := func(tid string) string {
		t.Helper()
		out, err := dockerRun(ctx, "", "ps", "-a", "--filter", "label="+labelScope+"="+scope, "--filter", "name=^"+terminalName(tid)+"$", "--format", "{{.Names}}")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	// A terminal container a former serve left without its directory
	// goes at the start.
	stale := "00000000" + scope[len(scope)-8:]
	if _, err := dockerRun(ctx, "", "run", "-d", "--name", terminalName(stale), "--label", labelRole+"="+roleTerminal,
		"--label", labelTerminal+"="+stale, "--label", labelScope+"="+scope, "--network", "none", "busybox", "sleep", "300"); err != nil {
		t.Skipf("cannot run busybox: %v", err)
	}
	m.sweep(ctx, true)
	if out := containers(stale); out != "" {
		t.Errorf("stale terminal still there: %q", out)
	}

	a := create()
	dirA := filepath.Join(m.root, a)
	conn, err := net.Dial("unix", filepath.Join(dirA, PTYSocketName))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write(termframe.Append(nil, termframe.Init, []byte(`{"token":"SECRET-TEST"}`))); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	endCode := -100
	read := func(until *regexp.Regexp) string {
		t.Helper()
		start := out.Len()
		_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
		for !until.Match(out.Bytes()[start:]) && endCode == -100 {
			typ, p, err := termframe.Read(conn)
			if err != nil {
				t.Fatalf("read: %v; output %q", err, out.String())
			}
			switch typ {
			case termframe.Output:
				out.Write(p)
			case termframe.End:
				endCode = int(int32(binary.BigEndian.Uint32(p)))
			}
		}
		return out.String()[start:]
	}
	defer func() {
		if t.Failed() || testing.Verbose() {
			t.Logf("terminal:\n%s", out.String())
		}
	}()
	n := 0
	// sh runs line and returns its output and exit code.
	sh := func(line string) (string, int) {
		t.Helper()
		n++
		marker := regexp.MustCompile(fmt.Sprintf(`END%d=([0-9]+)\r\n`, n))
		if _, err := conn.Write(termframe.Append(nil, termframe.Input, []byte(fmt.Sprintf("%s; echo END%d=$?\n", line, n)))); err != nil {
			t.Fatal(err)
		}
		got := read(marker)
		mm := marker.FindStringSubmatch(got)
		if mm == nil {
			t.Fatalf("%s: no end marker in %q", line, got)
		}
		code, _ := strconv.Atoi(mm[1])
		return got, code
	}

	if got, _ := sh("id -u"); !strings.Contains(got, "\r\n65532\r\n") {
		t.Errorf("id -u: %q", got)
	}
	for _, line := range []string{
		"ls /var/run/docker.sock /var/lib /etc/vereinos /run/vereinos-supervisor",
		"touch /x",
		"echo x > /x",
		"echo x > /run/vos-terminal/x",
		// BusyBox of busybox-static runs every applet it has by name
		// (FEATURE_SH_STANDALONE), linked or not. Acceptance criterion 3
		// (maintainer, 2026-11-10): wget and nc fail for want of a network
		// other than the core.
		"wget -T 2 -q -O- http://1.1.1.1/",
		"nc -w 2 1.1.1.1 53 </dev/null",
		"busybox wget -T 2 -q -O- http://127.0.0.1:9/",
	} {
		if got, code := sh(line); code == 0 {
			t.Errorf("%s succeeded: %q", line, got)
		}
	}
	want := append([]string{"busybox"}, terminalApplets...)
	slices.Sort(want)
	got, code := sh("ls -1 /bin")
	var names []string
	for _, l := range strings.Split(got, "\r\n") {
		// Skip the echoed command, the prompt and the end marker.
		if l = strings.TrimPrefix(l, "$ "); l != "" && !strings.ContainsAny(l, " =") {
			names = append(names, l)
		}
	}
	slices.Sort(names)
	if code != 0 || !slices.Equal(names, want) {
		t.Errorf("/bin: %q", names)
	}
	// /usr/bin/vos-supervisor is vos; the agent /vos-supervisor stays
	// outside PATH.
	if got, code := sh("command -v vos-supervisor"); code != 0 || !strings.Contains(got, "\r\n/usr/bin/vos-supervisor\r\n") {
		t.Errorf("command -v vos-supervisor: %d %q", code, got)
	}
	if got, code := sh("ls -l /usr/bin"); code != 0 || !regexp.MustCompile(`vos-supervisor -> vos\r\n`).MatchString(got) {
		t.Errorf("/usr/bin: %q", got)
	}
	if got, code := sh("vos-supervisor install x"); code != 2 || !strings.Contains(got, "not available in the web terminal") {
		t.Errorf("vos-supervisor install x: %d %q", code, got)
	}
	if got, code := sh(`case ":$PATH:" in *::*|*:/:*|*:.:*) false;; esac`); code != 0 {
		t.Errorf("/ in PATH: %q", got)
	}
	if got, code := sh("cat /proc/net/dev"); code != 0 || !regexp.MustCompile(`\n\s*lo:`).MatchString(got) || len(regexp.MustCompile(`\n\s*[a-z0-9]+:`).FindAllString(got, -1)) != 1 {
		t.Errorf("network devices: %q", got)
	}
	if got, code := sh("vos version"); code != 0 || !strings.Contains(got, "dev") {
		t.Errorf("vos version: %d %q", code, got)
	}
	if got, code := sh("cat ~/.config/vereinos/session.json"); code != 0 || !strings.Contains(got, `"url":"http://127.0.0.1:8300"`) {
		t.Errorf("session: %q", got)
	}

	// docker inspect shows the hardening.
	raw, err := dockerRun(ctx, "", "inspect", "--format", "{{json .}}", terminalName(a))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Config struct {
			User   string
			Labels map[string]string
		}
		HostConfig struct {
			NetworkMode    string
			ReadonlyRootfs bool
			CapDrop        []string
			SecurityOpt    []string
			Init           *bool
			PidsLimit      int64
			Memory         int64
			MemorySwap     int64
			NanoCpus       int64
			Tmpfs          map[string]string
			LogConfig      struct{ Type string }
			AutoRemove     bool
			Privileged     bool
		}
		Mounts []struct {
			Type, Source, Destination string
			RW                        bool
		}
	}
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	h := c.HostConfig
	if c.Config.User != terminalUser || c.Config.Labels[labelRole] != roleTerminal || c.Config.Labels[labelTerminal] != a {
		t.Errorf("config: %+v", c.Config)
	}
	if h.NetworkMode != "none" || !h.ReadonlyRootfs || !slices.Equal(h.CapDrop, []string{"ALL"}) || h.Privileged ||
		!slices.Contains(h.SecurityOpt, "no-new-privileges:true") || h.Init == nil || !*h.Init || !h.AutoRemove {
		t.Errorf("host config: %+v", h)
	}
	if h.PidsLimit != 64 || h.Memory != 64<<20 || h.MemorySwap != 64<<20 || h.NanoCpus != 500_000_000 || h.LogConfig.Type != "none" {
		t.Errorf("limits: %+v", h)
	}
	if h.Tmpfs["/tmp"] != "size=16m,noexec,nosuid,nodev" || h.Tmpfs["/home"] != "size=8m,noexec,nosuid,nodev,uid=65532" || len(h.Tmpfs) != 2 {
		t.Errorf("tmpfs: %v", h.Tmpfs)
	}
	if len(c.Mounts) != 1 || c.Mounts[0].Type != "bind" || c.Mounts[0].Source != dirA || c.Mounts[0].Destination != terminalMount {
		t.Errorf("mounts: %+v", c.Mounts)
	}

	// At most two at once; DELETE removes container and directory.
	b := create()
	if code, body := do(http.MethodPost, TerminalsPath); code != http.StatusConflict || errorCode(body) != "terminal_limit" {
		t.Errorf("third POST: %d %s", code, body)
	}
	if code, body := do(http.MethodDelete, TerminalsPath+"/"+b); code != http.StatusNoContent {
		t.Fatalf("DELETE: %d %s", code, body)
	}
	if out := containers(b); out != "" {
		t.Errorf("container after DELETE: %q", out)
	}
	if _, err := os.Lstat(filepath.Join(m.root, b)); !os.IsNotExist(err) {
		t.Errorf("directory after DELETE: %v", err)
	}

	// exit ends the agent; --rm removes the container.
	if _, err := conn.Write(termframe.Append(nil, termframe.Input, []byte("exit 4\n"))); err != nil {
		t.Fatal(err)
	}
	read(regexp.MustCompile(`a^`))
	if endCode != 4 {
		t.Errorf("end frame: %d", endCode)
	}
	deadline := time.Now().Add(15 * time.Second)
	for containers(a) != "" {
		if time.Now().After(deadline) {
			t.Fatal("container still there after the shell ended")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if code, body := do(http.MethodGet, TerminalsPath); code != http.StatusOK || !strings.Contains(string(body), `"terminals":[]`) {
		t.Errorf("GET at the end: %d %s", code, body)
	}
	if _, err := os.Lstat(dirA); !os.IsNotExist(err) {
		t.Errorf("directory of the ended terminal: %v", err)
	}
	if strings.Contains(logBuf.String(), "SECRET-TEST") {
		t.Error("the log of the supervisor names the token")
	}
}
