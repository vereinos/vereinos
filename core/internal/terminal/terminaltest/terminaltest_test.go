package terminaltest

import (
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/termframe"
)

// fatalTB records Fatal instead of ending the test.
type fatalTB struct {
	testing.TB
	mu     sync.Mutex
	failed bool
}

func (f *fatalTB) Helper() {}

func (f *fatalTB) Fatal(...any) {
	f.mu.Lock()
	f.failed = true
	f.mu.Unlock()
}

// connect starts an agent and connects to its pty.sock like the core.
func connect(t *testing.T) (*Agent, net.Conn) {
	t.Helper()
	dir := t.TempDir()
	a, err := startAgent(dir, "t1", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.stop)
	conn, err := net.Dial("unix", filepath.Join(dir, "pty.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	a.WaitConnected(t)
	return a, conn
}

// WaitInit waits for the init frame, not only for the connection.
func TestWaitInitLateFrame(t *testing.T) {
	a, conn := connect(t)
	go func() {
		time.Sleep(200 * time.Millisecond)
		w := &termframe.Writer{W: conn, Timeout: 5 * time.Second}
		_ = w.Write(termframe.Init, termframe.InitPayload("tok-t1"))
	}()
	typ, token := a.WaitInit(t)
	if typ != termframe.Init || token != "tok-t1" {
		t.Fatalf("first frame %#x token %q", typ, token)
	}
}

func TestWaitInitTimeout(t *testing.T) {
	a, _ := connect(t)
	ft := &fatalTB{TB: t}
	typ, token := a.waitInit(ft, 100*time.Millisecond)
	if !ft.failed || typ != 0 || token != "" {
		t.Fatalf("failed %t, frame %#x token %q", ft.failed, typ, token)
	}
}
