package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// ModulesPath is the only endpoint of serve.
const ModulesPath = "/v1/modules"

const (
	// cacheFor is how long serve answers from the last collection.
	cacheFor = 10 * time.Second
	// collectTimeout bounds one collection, below the WriteTimeout.
	collectTimeout = 12 * time.Second
	// maxSocketPath is the longest socket path that fits sun_path on Linux
	// and macOS.
	maxSocketPath = 103
)

// serve answers GET /v1/modules on a unix socket until ctx ends. It reads
// like list and changes nothing; it never listens on TCP.
func serve(ctx context.Context, args []string, env Env, log *slog.Logger) (err error) {
	fs := newFlags("serve")
	socket := fs.String("socket", "", "path of the unix socket")
	group := fs.String("socket-group", "", "group that may connect (the group of vos-core)")
	dirFlag := fs.String("dir", "", "state directory")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	switch {
	case *socket == "":
		return usagef("serve: --socket is required, e.g. --socket /run/vereinos-supervisor/supervisor.sock")
	case !filepath.IsAbs(*socket) || filepath.Clean(*socket) != *socket:
		return usagef("serve: --socket %q must be an absolute, clean path", *socket)
	case len(*socket) > maxSocketPath:
		return usagef("serve: --socket %q is longer than %d bytes, the limit of unix sockets", *socket, maxSocketPath)
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	// Checked, not created: serve only reads. A missing directory means no
	// module is installed yet.
	if _, err := existingPrivateDir(dir); err != nil {
		return err
	}
	if _, err := existingPrivateDir(modulesDir(dir)); err != nil {
		return err
	}
	ln, err := listenSocket(*socket, *group)
	if err != nil {
		return err
	}
	h := &statusHandler{
		ttl: cacheFor,
		now: env.Now,
		log: log,
		load: func(ctx context.Context) ([]byte, error) {
			mods, _, err := collect(ctx, env.Docker, dir, true, log)
			if err != nil {
				return nil, err
			}
			return json.Marshal(struct {
				Modules []ModuleStatus `json:"modules"`
			}{mods})
		},
	}
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	log.Info("serving the module state", "socket", *socket)
	select {
	case err = <-served:
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = srv.Shutdown(shutdown)
		<-served
	}
	// Closing the listener removes the socket; this covers a failed Serve.
	if rerr := removeSocket(*socket); rerr != nil {
		err = errors.Join(err, rerr)
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if err == nil {
		log.Info("stopped serving the module state")
	}
	return err
}

// listenSocket checks the directory of path, replaces a leftover socket
// (never another kind of file), listens and makes the socket 0660, owned
// by group if one is given.
func listenSocket(path, group string) (net.Listener, error) {
	if err := checkSocketDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	gid, err := socketGroup(group)
	if err != nil {
		return nil, err
	}
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("socket %s: %w", path, err)
	case fi.Mode()&os.ModeSocket == 0:
		return nil, usagef("%s exists and is not a socket; it was left alone. Remove it or choose another --socket", path)
	default:
		if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
			_ = c.Close()
			return nil, usagef("another process listens on %s (a second vos-supervisor serve?)", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("remove the old socket %s: %w", path, err)
		}
	}
	ln, err := listenPrivate(path)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", path, err)
	}
	if err := secureSocket(path, gid); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return ln, nil
}

// socketGroup returns the group ID for --socket-group: a name, or the
// numeric ID itself (a build without cgo only finds names in /etc/group,
// not those of LDAP or Active Directory). -1 means no group.
func socketGroup(group string) (int, error) {
	if group == "" {
		return -1, nil
	}
	if n, err := strconv.ParseUint(group, 10, 31); err == nil {
		return int(n), nil
	}
	g, err := user.LookupGroup(group)
	if err != nil {
		return -1, usagef("--socket-group %q: %v; the numeric group ID works as well", group, err)
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return -1, usagef("--socket-group %q: group ID %q is not a number", group, g.Gid)
	}
	return gid, nil
}

// removeSocket deletes path if it is still a socket.
func removeSocket(path string) error {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSocket == 0 {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove socket: %w", err)
	}
	return nil
}

// statusHandler answers GET /v1/modules from a result at most ttl old.
// The mutex keeps Docker from being asked twice at the same time: a
// request that waits for it gets the fresh result.
type statusHandler struct {
	ttl  time.Duration
	now  func() time.Time
	load func(context.Context) ([]byte, error)
	log  *slog.Logger

	mu   sync.Mutex
	at   time.Time
	body []byte
}

func (h *statusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Exact path only: no cleaning, so "/v1/../v1/modules" is 404, not a redirect.
	if r.URL.Path != ModulesPath || r.URL.RawPath != "" {
		writeStatusError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeStatusError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	body, err := h.get(r.Context())
	if err != nil {
		h.log.Error("reading the module state failed", "err", err)
		writeStatusError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (h *statusHandler) get(ctx context.Context) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.body != nil && h.now().Sub(h.at) < h.ttl {
		return h.body, nil
	}
	// A client that goes away must not cancel the collection the waiting
	// requests rely on.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectTimeout)
	defer cancel()
	body, err := h.load(ctx)
	if err != nil {
		return nil, err
	}
	h.body, h.at = append(bytes.TrimSpace(body), '\n'), h.now()
	return h.body, nil
}

func writeStatusError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "{\"error\":%q}\n", code)
}
