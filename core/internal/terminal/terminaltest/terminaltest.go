// Package terminaltest has fakes of vos-supervisor serve and of the agent
// in a terminal container, for tests of the web terminal in the core. The
// fake supervisor answers /v1/terminals and /v1/backups on a real unix
// socket; each POST starts an Agent on <dir>/terminal/<id>/pty.sock that
// speaks the frames of package termframe.
package terminaltest

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/termframe"
)

// Supervisor is a fake of /v1/terminals of vos-supervisor serve; GET
// /v1/backups lists one backup of imkerei.
type Supervisor struct {
	// Socket is the path of the socket, Dir its directory.
	Socket, Dir string
	// Echo makes new agents send every input back as output.
	Echo bool
	// BeforeAnswer, if set, runs after the agent of a new terminal
	// listens and before POST answers, with the directory of the
	// terminal. Set it before the first POST.
	BeforeAnswer func(dir string)
	// KeepDirs leaves the directory of a terminal after DELETE.
	KeepDirs bool
	// CreateDelay holds every POST back this long before it answers, as
	// the import of the image after an update does. Set it before the
	// first POST.
	CreateDelay time.Duration

	t        testing.TB
	mu       sync.Mutex
	failCode string
	failHTTP int
	requests int
	posts    int
	deletes  map[string]int
	agents   map[string]*Agent
	order    []string
	orphans  []string
}

// NewSupervisor serves the fake on a unix socket in a new directory with
// a short path; it stops with the test.
func NewSupervisor(t testing.TB) *Supervisor {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "vt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	s := &Supervisor{Socket: filepath.Join(dir, "s.sock"), Dir: dir, Echo: true, t: t,
		deletes: map[string]int{}, agents: map[string]*Agent{}}
	ln, err := net.Listen("unix", s.Socket)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: s}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, a := range s.agents {
			a.stop()
		}
	})
	return s
}

// FailCreate makes POST answer status with error code instead of starting
// a terminal; status 0 starts terminals again.
func (s *Supervisor) FailCreate(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failHTTP, s.failCode = status, code
}

// AddOrphan lists tid in GET without an agent, as a terminal left from
// before a start of the core.
func (s *Supervisor) AddOrphan(tid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orphans = append(s.orphans, tid)
}

// Posts is the number of POST requests.
func (s *Supervisor) Posts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.posts
}

// Requests is the number of requests of any kind.
func (s *Supervisor) Requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

// Deletes is the number of DELETE requests for tid.
func (s *Supervisor) Deletes(tid string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deletes[tid]
}

// AllDeletes is the number of DELETE requests per terminal.
func (s *Supervisor) AllDeletes() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for k, v := range s.deletes {
		out[k] = v
	}
	return out
}

// Agent waits until the n-th terminal (from 1) was started and returns
// its agent.
func (s *Supervisor) Agent(n int) *Agent {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		if len(s.order) >= n {
			a := s.agents[s.order[n-1]]
			s.mu.Unlock()
			return a
		}
		s.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	s.t.Fatalf("terminal %d was not started", n)
	return nil
}

func (s *Supervisor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	const prefix = "/v1/terminals"
	switch {
	case r.URL.Path == prefix && r.Method == http.MethodPost:
		s.create(w)
	case r.URL.Path == prefix && r.Method == http.MethodGet:
		s.mu.Lock()
		type entry struct {
			ID        string    `json:"id"`
			StartedAt time.Time `json:"started_at"`
		}
		list := []entry{}
		for _, tid := range append(append([]string{}, s.orphans...), s.order...) {
			if a, ok := s.agents[tid]; ok && a.removed() {
				continue
			}
			list = append(list, entry{tid, time.Now().UTC()})
		}
		s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"terminals": list})
	case r.URL.Path == "/v1/backups" && r.Method == http.MethodGet:
		_, _ = w.Write([]byte(`{"backups":[{"module":"imkerei","file":"vereinos-module-imkerei-20261110T031500Z.tar.age","size":1024,"created_at":"2026-11-10T03:15:00Z"}]}`))
	case strings.HasPrefix(r.URL.Path, prefix+"/") && r.Method == http.MethodDelete:
		tid := strings.TrimPrefix(r.URL.Path, prefix+"/")
		s.mu.Lock()
		s.deletes[tid]++
		a, known := s.agents[tid]
		orphan := false
		for i, o := range s.orphans {
			if o == tid {
				s.orphans = append(s.orphans[:i], s.orphans[i+1:]...)
				orphan = true
				break
			}
		}
		s.mu.Unlock()
		if orphan {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !known || a.removed() {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not_found"}`))
			return
		}
		a.stop()
		if !s.KeepDirs {
			_ = os.RemoveAll(a.Dir)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}
}

func (s *Supervisor) create(w http.ResponseWriter) {
	s.mu.Lock()
	s.posts++
	status, code := s.failHTTP, s.failCode
	s.mu.Unlock()
	time.Sleep(s.CreateDelay)
	if status != 0 {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
		return
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	tid := hex.EncodeToString(b[:])
	a, err := startAgent(filepath.Join(s.Dir, "terminal", tid), tid, s.Echo)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "internal"})
		return
	}
	s.mu.Lock()
	s.agents[tid] = a
	s.order = append(s.order, tid)
	s.mu.Unlock()
	if s.BeforeAnswer != nil {
		s.BeforeAnswer(a.Dir)
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"id": tid, "socket": "terminal/" + tid + "/pty.sock"})
}

// Agent is a fake of the agent in a terminal container: it takes one
// connection on pty.sock, reads the init frame first and records input
// and sizes.
type Agent struct {
	Dir, TID string

	echo bool
	ln   net.Listener
	mu   sync.Mutex
	conn net.Conn
	w    *termframe.Writer
	// first is the type of the first frame, token its token.
	first     byte
	token     string
	input     bytes.Buffer
	sizes     [][2]uint16
	frameErr  error
	gone      bool
	connected chan struct{}
	// initDone is closed once the first frame was read, or reading it
	// failed.
	initDone chan struct{}
}

func startAgent(dir, tid string, echo bool) (*Agent, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "pty.sock"))
	if err != nil {
		return nil, err
	}
	a := &Agent{Dir: dir, TID: tid, echo: echo, ln: ln, connected: make(chan struct{}), initDone: make(chan struct{})}
	go a.serve()
	return a, nil
}

func (a *Agent) serve() {
	conn, err := a.ln.Accept()
	_ = a.ln.Close()
	if err != nil {
		close(a.initDone)
		return
	}
	a.mu.Lock()
	a.conn = conn
	a.w = &termframe.Writer{W: conn, Timeout: 5 * time.Second}
	a.mu.Unlock()
	close(a.connected)
	typ, p, err := termframe.Read(conn)
	if err != nil {
		close(a.initDone)
		return
	}
	a.mu.Lock()
	a.first = typ
	if typ == termframe.Init {
		a.token, a.frameErr = termframe.ParseInit(p)
	}
	a.mu.Unlock()
	close(a.initDone)
	for {
		typ, p, err := termframe.Read(conn)
		if err != nil {
			return
		}
		a.mu.Lock()
		switch typ {
		case termframe.Input:
			a.input.Write(p)
		case termframe.Resize:
			if len(p) == 4 {
				a.sizes = append(a.sizes, [2]uint16{uint16(p[0])<<8 | uint16(p[1]), uint16(p[2])<<8 | uint16(p[3])})
			}
		default:
			a.frameErr = fmt.Errorf("frame %#x from the core", typ)
		}
		a.mu.Unlock()
		if typ == termframe.Input && a.echo {
			if err := a.w.Write(termframe.Output, p); err != nil {
				return
			}
		}
	}
}

// Init returns the type of the first frame and the token of the init,
// zero values if that frame was not read yet; WaitInit waits for it.
func (a *Agent) Init() (byte, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.first, a.token, a.frameErr
}

// Input returns all input so far.
func (a *Agent) Input() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.input.String()
}

// Sizes returns all sizes so far.
func (a *Agent) Sizes() [][2]uint16 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([][2]uint16(nil), a.sizes...)
}

// WaitConnected waits until the core connected.
func (a *Agent) WaitConnected(t testing.TB) {
	t.Helper()
	select {
	case <-a.connected:
	case <-time.After(10 * time.Second):
		t.Fatal("the core did not connect to pty.sock")
	}
}

// WaitInit waits until the first frame from the core was read and
// returns its type and the token of the init. The core connects before it
// writes that frame, so WaitConnected alone does not suffice.
func (a *Agent) WaitInit(t testing.TB) (byte, string) {
	t.Helper()
	return a.waitInit(t, 10*time.Second)
}

func (a *Agent) waitInit(t testing.TB, timeout time.Duration) (byte, string) {
	t.Helper()
	select {
	case <-a.initDone:
	case <-time.After(timeout):
		t.Fatal("the core sent no init frame on pty.sock")
		return 0, ""
	}
	typ, token, _ := a.Init()
	return typ, token
}

// Send sends a frame to the core.
func (a *Agent) Send(t testing.TB, typ byte, p []byte) {
	t.Helper()
	a.WaitConnected(t)
	if err := a.w.Write(typ, p); err != nil {
		t.Fatalf("agent: %v", err)
	}
}

// Exit sends the end frame with code and closes the connection.
func (a *Agent) Exit(t testing.TB, code int) {
	t.Helper()
	a.Send(t, termframe.End, termframe.EndPayload(code))
	a.Close()
}

// Close closes the connection without end frame.
func (a *Agent) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn != nil {
		_ = a.conn.Close()
	}
}

func (a *Agent) stop() {
	a.mu.Lock()
	a.gone = true
	a.mu.Unlock()
	_ = a.ln.Close()
	a.Close()
}

func (a *Agent) removed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.gone
}
