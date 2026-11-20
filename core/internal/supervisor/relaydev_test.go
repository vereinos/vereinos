package supervisor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// devWarn is the one warning of the development flags.
const devWarn = "development only: the relays of the modules use TCP"

// otherStaticELF is a static ELF whose SHA-256 differs from fakeELF's.
func otherStaticELF(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(fakeELF(t, false))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "vos-supervisor-linux")
	if err := os.WriteFile(path, append(data, " built for linux"...), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// devIngressDir returns <ingress_dir> below a new private parent; over
// TCP it must stay absent.
func devIngressDir(t *testing.T) string { return filepath.Join(privateDir(t), "ingress") }

func countWarn(log string) int {
	n := 0
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "level=WARN") && strings.Contains(line, devWarn) {
			n++
		}
	}
	return n
}

// Acceptance 1 and 2: the development flags need --allow-rootful, a base
// in range and a static Linux binary; otherwise exit 2 before anything
// happens.
func TestDevFlagsRefused(t *testing.T) {
	notELF := filepath.Join(t.TempDir(), "vos-supervisor.exe")
	if err := os.WriteFile(notELF, []byte("MZ not an ELF file"), 0o755); err != nil {
		t.Fatal(err)
	}
	static, dynamic := otherStaticELF(t), fakeELF(t, true)
	manifest := writeManifest(t, imkereiIngress(t))
	install := map[string][]string{
		"port without rootful":   {"--dev-relay-port", "18400"},
		"binary without rootful": {"--relay-binary", static},
		"negative port":          {"--dev-relay-port", "-1", "--allow-rootful"},
		"privileged port":        {"--dev-relay-port", "80", "--allow-rootful"},
		"no port for the core":   {"--dev-relay-port", "65535", "--allow-rootful"},
		"binary not ELF":         {"--relay-binary", notELF, "--allow-rootful"},
		"binary dynamic":         {"--relay-binary", dynamic, "--allow-rootful"},
		"binary missing":         {"--relay-binary", filepath.Join(t.TempDir(), "nope"), "--allow-rootful"},
	}
	for name, extra := range install {
		t.Run("install "+name, func(t *testing.T) {
			d := newFake()
			idir := devIngressDir(t)
			r := runMain(t, d, append([]string{"install", "--manifest", manifest, "--dir", privateDir(t), "--ingress-dir", idir}, extra...)...)
			if r.code != 2 || d.ups != 0 || len(d.pulls) != 0 || exists(idir) {
				t.Fatalf("exit %d, ups %d: %s", r.code, d.ups, r.stderr)
			}
			if strings.Contains(name, "binary not ELF") && !strings.Contains(r.stderr, "GOOS=linux CGO_ENABLED=0 go build") {
				t.Errorf("no build hint: %s", r.stderr)
			}
		})
	}
	// A module without surface has no relay to put on a port.
	t.Run("install without ingress", func(t *testing.T) {
		d := newFake()
		r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", privateDir(t), "--dev-relay-port", "18400", "--allow-rootful")
		if r.code != 2 || d.ups != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
	serve := map[string][]string{
		"ports without rootful":  {"--dev-relay-ports", "18400"},
		"binary without rootful": {"--relay-binary", static},
		"base too small":         {"--dev-relay-ports", "1023", "--allow-rootful"},
		"base too large":         {"--dev-relay-ports", "65337", "--allow-rootful"},
		"base negative":          {"--dev-relay-ports", "-2", "--allow-rootful"},
		"binary not ELF":         {"--relay-binary", notELF, "--allow-rootful"},
		"binary dynamic":         {"--relay-binary", dynamic, "--allow-rootful"},
	}
	for name, extra := range serve {
		t.Run("serve "+name, func(t *testing.T) {
			socket := filepath.Join(socketDir(t), "s.sock")
			r := runServe(t, append([]string{"--socket", socket, "--dir", privateDir(t)}, extra...)...)
			if r.code != 2 || exists(socket) {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
		})
	}
}

// Acceptance 1: valid development flags give exactly one warning.
func TestDevFlagsWarnOnce(t *testing.T) {
	static := otherStaticELF(t)
	for _, extra := range [][]string{
		{"--dev-relay-ports", "18400"},
		{"--dev-relay-ports", "1024", "--relay-binary", static},
		{"--dev-relay-ports", "65336"},
		{"--relay-binary", static},
	} {
		s := startServe(t, newFake(), filepath.Join(privateDir(t), "state"), newClock().now, append(extra, "--allow-rootful")...)
		if res := s.stop(); res.code != 0 || countWarn(res.stderr) != 1 {
			t.Errorf("serve %v: exit %d, %d warnings:\n%s", extra, res.code, countWarn(res.stderr), res.stderr)
		}
	}
	// Without them none, --allow-rootful alone has its own.
	s := startServe(t, newFake(), filepath.Join(privateDir(t), "state"), newClock().now, "--allow-rootful")
	if res := s.stop(); countWarn(res.stderr) != 0 {
		t.Errorf("serve without development flags warns:\n%s", res.stderr)
	}
	r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t),
		"--ingress-dir", devIngressDir(t), "--allow-rootful", "--dev-relay-port", "18400", "--relay-binary", static)
	if r.code != 0 || countWarn(r.stderr) != 1 {
		t.Fatalf("install: exit %d, %d warnings:\n%s", r.code, countWarn(r.stderr), r.stderr)
	}
}

// Acceptance 2: the relay image comes from the file of --relay-binary,
// tagged with its SHA-256; without the flag from the own binary.
func TestRelayBinaryFlag(t *testing.T) {
	static := otherStaticELF(t)
	data, err := os.ReadFile(static)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := "vos-relay:" + hex.EncodeToString(sum[:])[:12]
	d := newFake()
	r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t),
		"--ingress-dir", devIngressDir(t), "--allow-rootful", "--relay-binary", static)
	if r.code != 0 || len(d.imports) != 1 || !strings.HasPrefix(d.imports[0], want+" ") {
		t.Fatalf("exit %d, imports %v, want %s: %s", r.code, d.imports, want, r.stderr)
	}
	d = newFake()
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t), "--ingress-dir", devIngressDir(t)); r.code != 0 ||
		len(d.imports) != 1 || strings.HasPrefix(d.imports[0], want+" ") {
		t.Fatalf("without the flag: exit %d, imports %v", r.code, d.imports)
	}
}

// composeServices returns the services of a Compose file as raw JSON.
func composeServices(t *testing.T, out []byte) (map[string]json.RawMessage, map[string]any) {
	t.Helper()
	var raw struct{ Services map[string]json.RawMessage }
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatal(err)
	}
	var f map[string]any
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatal(err)
	}
	return raw.Services, f
}

// Acceptance 4: over TCP only the relay differs, in exactly the listed
// ways; the module service stays byte for byte.
func TestComposeRelayTCP(t *testing.T) {
	m := parseManifest(t, imkereiIngress(t))
	image := m.Image + "@" + testDigest
	tcp, err := Compose(m, image, DBFiles{}, &Ingress{RelayImage: otherDigest, Port: 18400}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/compose-relay-tcp.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(tcp, want) {
		t.Errorf("testdata/compose-relay-tcp.golden.json differs:\n%s", tcp)
	}
	sockIng := &Ingress{RelayImage: otherDigest, Dir: filepath.Join(t.TempDir(), "ingress", "imkerei")}
	sock, err := Compose(m, image, DBFiles{}, sockIng, nil)
	if err != nil {
		t.Fatal(err)
	}
	tcpRaw, tcpF := composeServices(t, tcp)
	sockRaw, sockF := composeServices(t, sock)
	if !bytes.Equal(tcpRaw["imkerei"], sockRaw["imkerei"]) {
		t.Fatalf("module service differs:\n%s\n%s", tcpRaw["imkerei"], sockRaw["imkerei"])
	}
	tcpRel := tcpF["services"].(map[string]any)["vos_relay"].(map[string]any)
	sockRel := sockF["services"].(map[string]any)["vos_relay"].(map[string]any)
	changed := map[string]any{
		"networks":    map[string]any{"vos-mod-imkerei": map[string]any{"aliases": []any{"core"}}, "vos-relay-imkerei": map[string]any{}},
		"ports":       []any{map[string]any{"target": float64(8081), "host_ip": "127.0.0.1", "published": "18400"}},
		"extra_hosts": []any{"host.docker.internal:host-gateway"},
		"command": []any{"relay", "--listen-tcp", ":8081", "--to", "imkerei:3000",
			"--core-listen", ":8080", "--core-to-tcp", "host.docker.internal:18401"},
	}
	wantRel := maps.Clone(sockRel)
	delete(wantRel, "volumes")
	maps.Copy(wantRel, changed)
	if !reflect.DeepEqual(tcpRel, wantRel) {
		got, _ := json.MarshalIndent(tcpRel, "", " ")
		t.Fatalf("relay over TCP:\n%s", got)
	}
	wantNets := maps.Clone(sockF["networks"].(map[string]any))
	wantNets["vos-relay-imkerei"] = map[string]any{"name": "vos-relay-imkerei", "internal": false}
	if !reflect.DeepEqual(tcpF["networks"], wantNets) {
		t.Fatalf("networks: %v", tcpF["networks"])
	}
	for _, k := range []string{"volumes", "secrets", "configs", "name"} {
		if !reflect.DeepEqual(tcpF[k], sockF[k]) {
			t.Errorf("%s differs: %v %v", k, tcpF[k], sockF[k])
		}
	}
	// compose.json survives a round trip, and the relay is known as one
	// without directory.
	var cf composeFile
	if err := json.Unmarshal(tcp, &cf); err != nil {
		t.Fatal(err)
	}
	again, err := json.MarshalIndent(cf, "", "  ")
	if err != nil || !bytes.Equal(append(again, '\n'), tcp) {
		t.Fatalf("round trip: %v\n%s", err, again)
	}
	for _, bad := range []*Ingress{
		{RelayImage: otherDigest, Port: 18400, Dir: sockIng.Dir},
		{RelayImage: otherDigest, Port: 1023},
		{RelayImage: otherDigest, Port: 65535},
	} {
		if _, err := Compose(m, image, DBFiles{}, bad, nil); err == nil {
			t.Errorf("%+v: want error", bad)
		}
	}
}

// serveTCP runs serve with --dev-relay-ports 18400 and a catalog of
// imkerei (with surface) and kasse (without).
func serveTCP(t *testing.T, d *fakeDocker, extra ...string) (served, string) {
	t.Helper()
	dir := filepath.Join(privateDir(t), "state")
	args := append([]string{"--catalog", pinnedCatalogDir(t, imkereiIngress(t), withID(t, "kasse")), "--allow-rootful"}, extra...)
	return startServe(t, d, dir, newClock().now, args...), dir
}

func installBody(module string, port any) string {
	req := map[string]any{"action": "install", "module": module}
	if port != nil {
		req["relay_port"] = port
	}
	out, _ := json.Marshal(req)
	return string(out)
}

// Acceptance 5.
func TestServeJobRelayPort(t *testing.T) {
	d := newFake()
	s, dir := serveTCP(t, d, "--dev-relay-ports", "18400")
	for name, body := range map[string]string{
		"missing":         s.bind(t, installBody("imkerei", nil)),
		"odd":             s.bind(t, installBody("imkerei", 18401)),
		"too large":       s.bind(t, installBody("imkerei", 18600)),
		"too small":       s.bind(t, installBody("imkerei", 18398)),
		"negative":        s.bind(t, installBody("imkerei", -18400)),
		"not a number":    s.bind(t, installBody("imkerei", "18400")),
		"fraction":        `{"action":"install","module":"imkerei","relay_port":18400.5}`,
		"without surface": s.bind(t, installBody("kasse", 18400)),
		"remove":          `{"action":"remove","module":"imkerei","purge":false,"relay_port":18400}`,
	} {
		if code, out := s.post(t, JobsPath, body); code != http.StatusBadRequest || !strings.Contains(string(out), "invalid_request") {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	if d.ups != 0 || len(d.pulls) != 0 {
		t.Fatalf("refused requests started work: ups %d, pulls %v", d.ups, d.pulls)
	}
	// Without surface the module needs no port.
	if j, _ := s.waitJob(t, s.startJob(t, s.bind(t, installBody("kasse", nil))).ID); j.State != JobSucceeded {
		t.Fatalf("kasse: %+v", j)
	}
	j := s.startJob(t, s.bind(t, installBody("imkerei", 18598)))
	if done, _ := s.waitJob(t, j.ID); done.State != JobSucceeded {
		t.Fatalf("imkerei: %+v", done)
	}
	raw, err := os.ReadFile(composePath(dir, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	rel := f.Services[relayService]
	if !reflect.DeepEqual(rel.Ports, []composePort{{Target: 8081, HostIP: "127.0.0.1", Published: "18598"}}) ||
		!slices.Contains(rel.Command, "host.docker.internal:18599") || len(rel.Volumes) != 0 {
		t.Fatalf("relay: %+v", rel)
	}
	// Over TCP no socket directory.
	if exists(filepath.Join(filepath.Dir(s.socket), "ingress")) {
		t.Fatal("serve made a socket directory for a relay over TCP")
	}
	s.stop()

	// Without --dev-relay-ports a relay_port is refused.
	s, _ = serveTCP(t, newFake())
	if code, out := s.post(t, JobsPath, s.bind(t, installBody("imkerei", 18400))); code != http.StatusBadRequest {
		t.Fatalf("without the flag: %d %s", code, out)
	}
}

// installTCP installs imkerei with its relay on 18400 through the CLI.
func installTCP(t *testing.T, d *fakeDocker) (dir, idir string) {
	t.Helper()
	dir, idir = privateDir(t), devIngressDir(t)
	r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", dir, "--ingress-dir", idir,
		"--allow-rootful", "--dev-relay-port", "18400")
	if r.code != 0 {
		t.Fatalf("install: exit %d: %s", r.code, r.stderr)
	}
	return dir, idir
}

// Acceptance 6.
func TestRelayTCPLifecycle(t *testing.T) {
	t.Run("install", func(t *testing.T) {
		d := newFake()
		dir, idir := installTCP(t, d)
		if exists(idir) {
			t.Fatal("install over TCP made the socket directory")
		}
		if !slices.Contains(d.objectCalls, "network vos-relay-imkerei") {
			t.Fatalf("relay network not checked: %v", d.objectCalls)
		}
		st, err := readState(moduleDir(dir, "imkerei"))
		if err != nil || st == nil || !st.Ingress {
			t.Fatalf("state: %+v %v", st, err)
		}
		if p, err := relayDirOf(dir, "imkerei"); err != nil || p != "" {
			t.Fatalf("relayDirOf: %q %v", p, err)
		}
		// start needs no directory either.
		if r := runMain(t, d, "start", "imkerei", "--dir", dir); r.code != 0 || exists(idir) {
			t.Fatalf("start: exit %d: %s", r.code, r.stderr)
		}
	})
	// The socket mode does not look at the relay network.
	t.Run("socket mode", func(t *testing.T) {
		d := newFake()
		if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t), "--ingress-dir", devIngressDir(t)); r.code != 0 ||
			slices.Contains(d.objectCalls, "network vos-relay-imkerei") {
			t.Fatalf("exit %d, calls %v", r.code, d.objectCalls)
		}
	})
	t.Run("foreign relay network", func(t *testing.T) {
		d := newFake()
		d.objects = map[string]string{"network vos-relay-imkerei": ""}
		r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t), "--ingress-dir", devIngressDir(t),
			"--allow-rootful", "--dev-relay-port", "18400")
		if r.code != 2 || d.ups != 0 || !strings.Contains(r.stderr, "vos-relay-imkerei") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})
	t.Run("serve restarts the relay", func(t *testing.T) {
		d := newFake()
		dir, idir := installTCP(t, d)
		d.serviceStates = map[string]string{relayService: "exited"}
		s := startServe(t, d, dir, newClock().now)
		up := "up " + Project("imkerei") + " " + composePath(dir, "imkerei") + " " + relayService
		deadline := time.Now().Add(5 * time.Second)
		for {
			d.mu.Lock()
			called := slices.Contains(d.calls, up)
			d.mu.Unlock()
			if called {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("relay not started: %v\n%s", d.calls, s.stop().stderr)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if res := s.stop(); !strings.Contains(res.stderr, "relay started again") || strings.Contains(res.stderr, "failed") || exists(idir) {
			t.Fatalf("log: %s", res.stderr)
		}
	})
	t.Run("remove without compose.json", func(t *testing.T) {
		d := newFake()
		dir, _ := installTCP(t, d)
		if err := os.Remove(composePath(dir, "imkerei")); err != nil {
			t.Fatal(err)
		}
		if r := runMain(t, d, "remove", "imkerei", "--dir", dir); r.code != 0 || len(d.downFiles) != 1 {
			t.Fatalf("remove: exit %d: %s", r.code, r.stderr)
		}
		assertDownStub(t, d.downFiles[0])
		if !strings.Contains(d.downFiles[0], `"vos-relay-imkerei"`) {
			t.Fatalf("stub without the relay network:\n%s", d.downFiles[0])
		}
	})
}

// The hint after install names the TCP upstream.
func TestInstallTCPHint(t *testing.T) {
	d := newFake()
	r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiIngress(t)), "--dir", privateDir(t), "--ingress-dir", devIngressDir(t),
		"--allow-rootful", "--dev-relay-port", "18400")
	if r.code != 0 || !strings.Contains(r.stderr, "vos-core ingress set imkerei --upstream http://127.0.0.1:"+strconv.Itoa(18400)) {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

func TestCheckRelayPort(t *testing.T) {
	p := func(n int) *int { return &n }
	for _, tc := range []struct {
		base    int
		ingress bool
		port    *int
		want    bool
	}{
		{0, true, nil, true},
		{0, true, p(18400), false},
		{0, false, nil, true},
		{18400, false, nil, true},
		{18400, false, p(18400), false},
		{18400, true, nil, false},
		{18400, true, p(18400), true},
		{18400, true, p(18402), true},
		{18400, true, p(18598), true},
		{18400, true, p(18600), false},
		{18400, true, p(18401), false},
		{18400, true, p(18398), false},
	} {
		if got := checkRelayPort(tc.base, tc.ingress, tc.port); got != tc.want {
			port := "nil"
			if tc.port != nil {
				port = strconv.Itoa(*tc.port)
			}
			t.Errorf("base %d ingress %v port %s: %v", tc.base, tc.ingress, port, got)
		}
	}
}
