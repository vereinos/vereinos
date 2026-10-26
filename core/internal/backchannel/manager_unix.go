//go:build unix

package backchannel

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// maxSocketPath is the longest socket path every Unix accepts (sun_path).
const maxSocketPath = 103

// Manager keeps the sockets of the back channel: one listener with its
// own HTTP server for each module of the last Sync whose directory
// exists. It is safe for concurrent use.
type Manager struct {
	dir     string
	handler http.Handler
	log     *slog.Logger
	now     func() time.Time

	mu     sync.Mutex
	want   map[string]bool
	mods   map[string]*module
	closed bool
	stop   chan struct{}
	// loop is the goroutine of the regular check, ends the shutdowns of
	// servers of modules that went.
	loop, ends sync.WaitGroup
}

// module is the state of one module; srv is nil while the Manager does
// not listen for it.
type module struct {
	guard *guard
	srv   *http.Server
	ln    net.Listener
	// file is the socket the Manager created; only that one it removes.
	file os.FileInfo
	// problem is what was logged last, so the regular check does not
	// repeat it every 5 seconds.
	problem string
}

// New returns a Manager that serves no module until Sync.
func New(opts Options) (*Manager, error) {
	if !filepath.IsAbs(opts.Dir) || opts.Handler == nil {
		return nil, errors.New("backchannel: an absolute directory and a handler are required")
	}
	m := &Manager{dir: filepath.Clean(opts.Dir), handler: opts.Handler, log: opts.Logger, now: opts.Now,
		want: map[string]bool{}, mods: map[string]*module{}, stop: make(chan struct{})}
	if m.log == nil {
		m.log = slog.Default()
	}
	if m.now == nil {
		m.now = time.Now
	}
	tick := opts.Tick
	var ticker *time.Ticker
	if tick == nil {
		ticker = time.NewTicker(CheckInterval)
		tick = ticker.C
	}
	m.loop.Go(func() {
		if ticker != nil {
			defer ticker.Stop()
		}
		for {
			select {
			case <-m.stop:
				return
			case <-tick:
				m.mu.Lock()
				if !m.closed {
					m.check()
				}
				m.mu.Unlock()
			}
		}
	})
	return m, nil
}

// Sync makes the Manager serve exactly the modules ids and checks their
// sockets at once. Modules that went stop at once: their socket goes,
// open requests get 5 seconds.
func (m *Manager) Sync(ids []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	m.want = want
	m.check()
}

// Close stops all servers, removes the sockets the Manager created and
// returns when open requests are done (5 seconds at most).
func (m *Manager) Close() error {
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		close(m.stop)
		for id, mod := range m.mods {
			m.stopServer(id, mod, true)
		}
		m.mods = nil
	}
	m.mu.Unlock()
	m.loop.Wait()
	m.ends.Wait()
	return nil
}

// check runs with m.mu held.
func (m *Manager) check() {
	for id, mod := range m.mods {
		if !m.want[id] {
			m.stopServer(id, mod, true)
			delete(m.mods, id)
			m.log.Info("backchannel: stopped", "module", id)
		}
	}
	for id := range m.want {
		mod := m.mods[id]
		if mod == nil {
			mod = &module{guard: newGuard(id, m.handler, m.log, m.now)}
			m.mods[id] = mod
		}
		m.checkModule(id, mod)
	}
}

func (m *Manager) path(id string) string { return filepath.Join(m.dir, id, SocketName) }

// checkModule listens for module id unless it does already on the file
// that is still there.
func (m *Manager) checkModule(id string, mod *module) {
	path := m.path(id)
	if !manifest.ValidID(id) || len(path) > maxSocketPath {
		m.problem(mod, slog.LevelWarn, "backchannel: no socket for a module whose ID or socket path does not fit", id, nil)
		return
	}
	if mod.srv != nil {
		if fi, err := os.Lstat(path); err == nil && os.SameFile(fi, mod.file) {
			return
		}
		// Removed or replaced by someone else: serve anew, leave the
		// path alone.
		m.stopServer(id, mod, false)
		m.log.Warn("backchannel: the socket of a module was removed or replaced; listening again", "module", id)
	}
	if fi, err := os.Lstat(filepath.Dir(path)); err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		// The supervisor makes it; after a reboot that can take a while.
		m.problem(mod, slog.LevelInfo, "backchannel: waiting for the socket directory of a module", id, err)
		return
	}
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		m.problem(mod, slog.LevelWarn, "backchannel: cannot check the socket of a module", id, err)
		return
	case fi.Mode()&os.ModeSocket != 0 && ownFile(fi):
		// Left by an earlier vos-core.
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			m.problem(mod, slog.LevelWarn, "backchannel: cannot remove the old socket of a module", id, err)
			return
		}
	default:
		m.problem(mod, slog.LevelWarn, "backchannel: a file the core did not create is where the socket of a module belongs; it was left alone", id, nil)
		return
	}
	ln, file, err := listen(path)
	if err != nil {
		m.problem(mod, slog.LevelWarn, "backchannel: cannot listen for a module", id, err)
		return
	}
	srv := m.newServer(id, mod.guard)
	mod.srv, mod.ln, mod.file, mod.problem = srv, ln, file, ""
	m.ends.Go(func() { _ = srv.Serve(limitListener(ln, MaxConns)) })
	m.log.Info("backchannel: listening", "module", id)
}

// listen creates the socket at path with mode 0666 (the relay runs as a
// user the host does not know; <ingress_dir> keeps other local users
// out) and returns it with its file. Closing the listener leaves the file;
// stopServer removes it only while it is still this one.
func listen(path string) (net.Listener, os.FileInfo, error) {
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, nil, err
	}
	ln.SetUnlinkOnClose(false)
	fi, err := os.Lstat(path)
	if err == nil && fi.Mode()&os.ModeSocket == 0 {
		err = errors.New("not a socket")
	}
	if err == nil {
		err = os.Chmod(path, 0o666)
	}
	if err != nil {
		_ = ln.Close()
		if fi != nil {
			removeIfSame(path, fi)
		}
		return nil, nil, err
	}
	return ln, fi, nil
}

// stopServer stops serving mod: no new connections, open requests get
// shutdownTimeout in the background. With remove it deletes the socket
// file if it is still the one the Manager created.
func (m *Manager) stopServer(id string, mod *module, remove bool) {
	if mod.srv == nil {
		return
	}
	if remove {
		removeIfSame(m.path(id), mod.file)
	}
	srv, ln := mod.srv, mod.ln
	mod.srv, mod.ln, mod.file = nil, nil, nil
	_ = ln.Close()
	m.ends.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
	})
}

func removeIfSame(path string, file os.FileInfo) {
	if fi, err := os.Lstat(path); err == nil && os.SameFile(fi, file) {
		_ = os.Remove(path)
	}
}

// problem logs msg for module id once until another problem comes up or
// the module is served.
func (m *Manager) problem(mod *module, level slog.Level, msg, id string, err error) {
	key := msg
	if err != nil {
		key += ": " + errKind(err)
	}
	if mod.problem == key {
		return
	}
	mod.problem = key
	attrs := []any{"module", id}
	if err != nil {
		attrs = append(attrs, "err", errKind(err))
	}
	m.log.Log(context.Background(), level, msg, attrs...)
}

// newServer returns the HTTP/1.1 server of module id with the limits of
// the back channel.
func (m *Manager) newServer(id string, h http.Handler) *http.Server {
	var p http.Protocols
	p.SetHTTP1(true)
	return &http.Server{
		Handler:           h,
		Protocols:         &p,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(serverLog{m.log, id}, "", 0),
	}
}

// serverLog takes the lines of net/http without their content, which may
// quote what a module sent.
type serverLog struct {
	l  *slog.Logger
	id string
}

func (s serverLog) Write(p []byte) (int, error) {
	s.l.Warn("backchannel: the HTTP server of a module reported an error", "module", s.id)
	return len(p), nil
}

func ownFile(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// errKind describes err without the path its message holds.
func errKind(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno.Error()
	}
	if errors.Is(err, os.ErrNotExist) {
		return "not found"
	}
	return "failed"
}

// limitListener accepts at most n connections at once; the next waits in
// the backlog of the socket until one is closed.
type limitedListener struct {
	net.Listener
	slots chan struct{}
	done  chan struct{}
	once  sync.Once
}

func limitListener(ln net.Listener, n int) net.Listener {
	return &limitedListener{Listener: ln, slots: make(chan struct{}, n), done: make(chan struct{})}
}

func (l *limitedListener) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.done:
		return nil, net.ErrClosed
	}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	return &limitedConn{Conn: c, release: sync.OnceFunc(func() { <-l.slots })}, nil
}

func (l *limitedListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Listener.Close()
}

type limitedConn struct {
	net.Conn
	release func()
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.release()
	return err
}
