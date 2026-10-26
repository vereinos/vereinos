package backchannel

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type tcpLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *tcpLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *tcpLog) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type testTCP struct {
	*TCP
	tick chan time.Time
	logs *tcpLog
}

func newTestTCP(t *testing.T) *testTCP {
	t.Helper()
	tt := &testTCP{tick: make(chan time.Time), logs: &tcpLog{}}
	m, err := NewTCP(Options{Handler: echo, Tick: tt.tick, Logger: slog.New(slog.NewTextHandler(tt.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	tt.TCP = m
	t.Cleanup(func() { _ = m.Close() })
	return tt
}

// freePort returns a port of 127.0.0.1 that was free a moment ago.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// getPort sends GET / to 127.0.0.1:port and returns the module the
// handler saw, "" if nobody answers.
func getPort(t *testing.T, port int, header map[string]string) string {
	t.Helper()
	req, err := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(port)+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	for _, h := range res.Header.Values("X-Got") {
		if h == "Cookie" || strings.HasPrefix(h, "X-Forwarded") {
			return "passed " + h
		}
	}
	return res.Header.Get("X-Module")
}

func listening(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// Acceptance 8: one port per module on exactly 127.0.0.1; the port names
// the module; a module that goes closes its port.
func TestTCPServesModules(t *testing.T) {
	tt := newTestTCP(t)
	a, b := freePort(t), freePort(t)
	tt.Sync(map[string]int{"imkerei": a, "kasse": b})
	for id, port := range map[string]int{"imkerei": a, "kasse": b} {
		addr, ok := tt.Addr(id).(*net.TCPAddr)
		if !ok || addr.IP.String() != "127.0.0.1" || addr.Port != port {
			t.Fatalf("%s: address %v", id, tt.Addr(id))
		}
		// The guard is in front: no cookie, no proxy headers.
		if got := getPort(t, port, map[string]string{"Cookie": "vos_session=x", "X-Forwarded-For": "1.2.3.4"}); got != id {
			t.Fatalf("%s on %d: %q", id, port, got)
		}
	}
	// Another port for kasse: the old one closes.
	c := freePort(t)
	tt.Sync(map[string]int{"imkerei": a, "kasse": c})
	if listening(b) || getPort(t, c, nil) != "kasse" || getPort(t, a, nil) != "imkerei" {
		t.Fatal("port change not followed")
	}
	tt.Sync(map[string]int{"imkerei": a})
	if listening(c) || tt.Addr("kasse") != nil || getPort(t, a, nil) != "imkerei" {
		t.Fatal("kasse still served after it went")
	}
	if err := tt.Close(); err != nil || listening(a) {
		t.Fatalf("after Close: %v", err)
	}
	tt.Sync(map[string]int{"imkerei": a})
	if listening(a) {
		t.Fatal("Sync after Close listens")
	}
}

// Acceptance 8: a port in use is logged once with module and port; the
// next check listens once it is free.
func TestTCPPortInUse(t *testing.T) {
	tt := newTestTCP(t)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := busy.Addr().(*net.TCPAddr).Port
	tt.Sync(map[string]int{"imkerei": port})
	tt.tick <- time.Now()
	tt.tick <- time.Now()
	log := tt.logs.String()
	if strings.Count(log, "level=WARN") != 1 || !strings.Contains(log, "module=imkerei") || !strings.Contains(log, "port="+strconv.Itoa(port)) {
		t.Fatalf("log: %s", log)
	}
	if tt.Addr("imkerei") != nil {
		t.Fatal("served while the port is in use")
	}
	_ = busy.Close()
	tt.tick <- time.Now()
	deadline := time.Now().Add(5 * time.Second)
	for tt.Addr("imkerei") == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if getPort(t, port, nil) != "imkerei" {
		t.Fatalf("not listening after the port came free: %s", tt.logs.String())
	}
}

func TestTCPRefusesBadEntries(t *testing.T) {
	if _, err := NewTCP(Options{}); err == nil {
		t.Fatal("no handler: want error")
	}
	tt := newTestTCP(t)
	tt.Sync(map[string]int{"core": freePort(t), "imkerei": 0, "kasse": 70000})
	for _, id := range []string{"core", "imkerei", "kasse"} {
		if tt.Addr(id) != nil {
			t.Errorf("%s served", id)
		}
	}
	if n := strings.Count(tt.logs.String(), "does not fit"); n != 3 {
		t.Fatalf("%d warnings: %s", n, tt.logs.String())
	}
}

// Acceptance 8 (-race): Sync, checks and requests at the same time.
func TestTCPConcurrentSync(t *testing.T) {
	tt := newTestTCP(t)
	ports := map[string]int{}
	for i := range 4 {
		ports[fmt.Sprintf("modul-%d", i)] = freePort(t)
	}
	tt.Sync(ports)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for id, port := range ports {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if got := getPort(t, port, nil); got != "" && got != id {
					t.Errorf("port of %s answered as %q", id, got)
				}
			}
		})
	}
	wg.Go(func() {
		for range 50 {
			tt.tick <- time.Now()
		}
	})
	for i := range 50 {
		sub := map[string]int{}
		for id, port := range ports {
			if i%2 == 0 || id != "modul-0" {
				sub[id] = port
			}
		}
		tt.Sync(sub)
		_ = tt.Addr("modul-0")
	}
	tt.Sync(ports)
	close(stop)
	wg.Wait()
	for id, port := range ports {
		if got := getPort(t, port, nil); got != id {
			t.Errorf("%s: %q", id, got)
		}
	}
}
