package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// ModulesPath is the endpoint with the state of the installed modules.
const ModulesPath = "/v1/modules"

// PreviousSuffix follows ModulesPath/{id}: the manifest of the version a
// rollback of the module goes back to.
const PreviousSuffix = "/previous"

const (
	// cacheFor is how long serve answers from the last collection.
	cacheFor = 10 * time.Second
	// collectTimeout bounds one collection, below the WriteTimeout.
	collectTimeout = 12 * time.Second
	// maxSocketPath is the longest socket path that fits sun_path on Linux
	// and macOS.
	maxSocketPath = 103
)

// serveOptions are the flags of serve.
type serveOptions struct {
	socket, group, dir, catalog string
	signers, publisherSigners   string
	noPull, allowRootful        bool
	allowUnverifiedPeer         bool
	// devRelayPorts is the base of the ports of the relays over TCP
	// (development), 0 for sockets; relayBinary the binary they run.
	devRelayPorts int
	relayBinary   string
}

// serve answers on a unix socket until ctx ends, never on TCP: the state
// of the modules, the list of their backups, the catalog, and jobs that install a module of the
// catalog or remove one (docs/supervisor.md, "Schnittstelle für den Kern").
func serve(ctx context.Context, args []string, env Env, log *slog.Logger) (err error) {
	var o serveOptions
	fs := newFlags("serve")
	fs.StringVar(&o.socket, "socket", "", "path of the unix socket")
	fs.StringVar(&o.group, "socket-group", "", "group that may connect (the group of vos-core)")
	fs.StringVar(&o.dir, "dir", "", "state directory")
	fs.StringVar(&o.catalog, "catalog", DefaultCatalog, "directory of the module catalog")
	fs.StringVar(&o.signers, "signers", DefaultSigners, "allowed_signers file of the signed catalog of vereinos")
	fs.StringVar(&o.publisherSigners, "publisher-signers", DefaultPublisherSigners, "allowed_signers file of the catalogs of other publishers")
	fs.BoolVar(&o.noPull, "no-pull", false, "jobs use the local image, do not pull (development only)")
	fs.BoolVar(&o.allowRootful, "allow-rootful", false, "jobs accept a Docker daemon running as root (development only)")
	fs.BoolVar(&o.allowUnverifiedPeer, "allow-unverified-peer", false, "accept jobs without knowing the peer (only without SO_PEERCRED, development only)")
	fs.IntVar(&o.devRelayPorts, "dev-relay-ports", 0, "relays use TCP on 127.0.0.1, ports from this base (development only)")
	fs.StringVar(&o.relayBinary, "relay-binary", "", "static Linux binary for the relays instead of the own one (development only)")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	switch {
	case o.socket == "":
		return usagef("serve: --socket is required, e.g. --socket /run/vereinos-supervisor/supervisor.sock")
	case !filepath.IsAbs(o.socket) || filepath.Clean(o.socket) != o.socket:
		return usagef("serve: --socket %q must be an absolute, clean path", o.socket)
	case len(o.socket) > maxSocketPath:
		return usagef("serve: --socket %q is longer than %d bytes, the limit of unix sockets", o.socket, maxSocketPath)
	case o.allowUnverifiedPeer && peerCheck:
		return usagef("serve: --allow-unverified-peer is only for systems that cannot tell the peer of a socket; this one checks it with SO_PEERCRED")
	case (o.devRelayPorts != 0 || o.relayBinary != "") && !o.allowRootful:
		return usagef("serve: --dev-relay-ports and --relay-binary are for development only and need --allow-rootful")
	case o.devRelayPorts != 0 && (o.devRelayPorts < minDevRelayBase || o.devRelayPorts > maxDevRelayBase):
		return usagef("serve: --dev-relay-ports %d: a base from %d to %d expected (it reserves %d ports)", o.devRelayPorts, minDevRelayBase, maxDevRelayBase, 2*devRelayPairs)
	}
	if o.relayBinary != "" {
		if err := useRelayBinary(&env, o.relayBinary); err != nil {
			return err
		}
	}
	dir, err := stateDir(o.dir, env)
	if err != nil {
		return err
	}
	catalog, err := filepath.Abs(o.catalog)
	if err != nil {
		return usagef("--catalog %q: %v", o.catalog, err)
	}
	// Checked, not created: a missing directory means no module is
	// installed yet; the first install job creates it.
	if _, err := existingPrivateDir(dir); err != nil {
		return err
	}
	if _, err := existingPrivateDir(modulesDir(dir)); err != nil {
		return err
	}
	// The directory backup create uses without --out-dir.
	backupsDir, err := backup.OutDir("", env.Getenv, backup.DefaultModulesDir)
	if err != nil {
		return fromBackup(err)
	}
	gid, err := socketGroup(o.group)
	if err != nil {
		return err
	}
	ln, err := listenSocket(o.socket, gid)
	if err != nil {
		return err
	}
	if o.allowRootful {
		log.Warn("jobs accept a Docker daemon running as root (--allow-rootful); use this only for development")
	}
	if o.allowUnverifiedPeer {
		log.Warn("jobs are accepted from every process that can open the socket (--allow-unverified-peer); use this only for development")
	}
	if o.devRelayPorts != 0 || o.relayBinary != "" {
		warnDevelopment(log, "dev_relay_ports", o.devRelayPorts, "relay_binary", o.relayBinary != "")
	}
	status := &statusHandler{
		ttl: cacheFor,
		now: env.Now,
		log: log,
		load: func(ctx context.Context) ([]byte, error) {
			mods, _, err := collect(ctx, env.Docker, dir, true, env.Now(), log)
			if err != nil {
				return nil, err
			}
			return json.Marshal(struct {
				Modules []ModuleStatus `json:"modules"`
			}{mods})
		},
	}
	runner := &jobRunner{base: ctx, now: env.Now, log: log, finished: status.invalidate}
	// Jobs write nothing to the terminal of serve and never ask.
	jobEnv := env
	jobEnv.Stdout, jobEnv.Stdin, jobEnv.Interactive = io.Discard, nil, false
	src := newCatalogSource(catalog, dir, o.signers, o.publisherSigners)
	api := &serveAPI{
		status: status,
		jobs: &jobsHandler{runner: runner, catalog: src, dir: dir, ingressDir: serveIngressDir(o.socket), noPull: o.noPull,
			allowRootful: o.allowRootful, devRelayPorts: o.devRelayPorts, recipients: backup.DefaultRecipients, env: jobEnv, log: log},
		publishers: newPublishersHandler(src, env.Now, log),
		backups:    &backupsHandler{dir: backupsDir, log: log},
		peers:      peerPolicy{verify: peerCheck, allowUnverified: o.allowUnverifiedPeer, ownUID: os.Getuid(), socketGID: gid},
		log:        log,
	}
	var terms *terminalManager
	if d, ok := env.Docker.(terminalDocker); ok {
		terms = newTerminalManager(d, serveTerminalRoot(o.socket), env, log)
	}
	api.terminals = &terminalsHandler{m: terms, log: log}
	srv := newServer(api, log)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	restored := make(chan struct{})
	go func() {
		defer close(restored)
		rctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		removeExpiredSnapshots(rctx, env, dir, log)
		// First the modules, so that restoreRelays sees them running.
		restartLeftStopped(rctx, env, dir, log)
		restoreRelays(rctx, env, dir, log)
	}()
	defer func() { <-restored }()
	if terms != nil {
		swept := make(chan struct{})
		go func() {
			defer close(swept)
			terms.run(ctx)
		}()
		defer func() { <-swept }()
	}
	log.Info("serving the module state and jobs", "socket", o.socket, "catalog", catalog)
	select {
	case err = <-served:
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = srv.Shutdown(shutdown)
		<-served
	}
	// A running job ends with ctx (code interrupted) and releases its lock.
	runner.wait()
	// Closing the listener removes the socket; this covers a failed Serve.
	if rerr := removeSocket(o.socket); rerr != nil {
		err = errors.Join(err, rerr)
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if err == nil {
		log.Info("stopped serving")
	}
	return err
}

// newServer returns the HTTP server of serve. ConnContext records the
// credentials of each connecting process for the peer check.
func newServer(h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		// POST /v1/jobs answers at once; the job runs on.
		WriteTimeout:   15 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 8 << 10,
		ErrorLog:       slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			if p, ok := peerOf(c); ok {
				return context.WithValue(ctx, peerKey{}, p)
			}
			return ctx
		},
	}
}

// peerCred is who connected to the socket, as the kernel tells it.
type peerCred struct{ UID, GID, PID int }

type peerKey struct{}

// peerPolicy decides which processes serve answers.
type peerPolicy struct {
	// verify: the system tells the peer (Linux); every request needs an
	// allowed one. Without it GET is open and POST needs allowUnverified.
	verify          bool
	allowUnverified bool
	ownUID          int
	// socketGID is the group of --socket-group, -1 without.
	socketGID int
}

// peerAllowed reports whether a process with p may use serve: one of the
// supervisor's own user or, with --socket-group, one whose effective group
// is that group (the core).
func peerAllowed(p peerCred, ownUID, socketGID int) bool {
	return p.UID == ownUID || (socketGID >= 0 && p.GID == socketGID)
}

// serveAPI routes the requests of serve. Paths must match exactly: no
// cleaning, so "/v1/../v1/modules" is 404, not a redirect.
type serveAPI struct {
	status     *statusHandler
	jobs       *jobsHandler
	publishers *publishersHandler
	terminals  *terminalsHandler
	backups    *backupsHandler
	peers      peerPolicy
	log        *slog.Logger
}

// mayChange reports whether serve may take a request that changes
// something; without knowing the peer only with --allow-unverified-peer.
func (a *serveAPI) mayChange(w http.ResponseWriter) bool {
	if !a.peers.verify && !a.peers.allowUnverified {
		a.log.Warn("request refused: this system cannot tell who connected; see --allow-unverified-peer")
		writeStatusError(w, http.StatusForbidden, "peer_unverified")
		return false
	}
	return true
}

func (a *serveAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.peers.verify {
		p, ok := r.Context().Value(peerKey{}).(peerCred)
		if !ok || !peerAllowed(p, a.peers.ownUID, a.peers.socketGID) {
			if !ok {
				p = peerCred{UID: -1, GID: -1, PID: -1}
			}
			a.log.Warn("request refused: the connecting process may not use the supervisor", "uid", p.UID, "gid", p.GID, "pid", p.PID)
			writeStatusError(w, http.StatusForbidden, "peer_not_allowed")
			return
		}
	}
	if !fromCore(r) {
		a.log.Warn("request refused: not addressed to the supervisor or forwarded by a proxy")
		writeStatusError(w, http.StatusForbidden, "not_for_supervisor")
		return
	}
	if r.URL.RawPath != "" {
		writeStatusError(w, http.StatusNotFound, "not_found")
		return
	}
	switch r.URL.Path {
	case ModulesPath:
		if allowMethods(w, r, http.MethodGet) {
			a.status.ServeHTTP(w, r)
		}
	case BackupsPath:
		if allowMethods(w, r, http.MethodGet) {
			a.backups.list(w, r)
		}
	case CatalogPath:
		if allowMethods(w, r, http.MethodGet) {
			a.jobs.catalogList(w, r)
		}
	case JobsPath:
		if !allowMethods(w, r, http.MethodGet, http.MethodPost) {
			return
		}
		if r.Method == http.MethodGet {
			a.jobs.list(w, r)
			return
		}
		if a.mayChange(w) {
			a.jobs.create(w, r)
		}
	case TerminalsPath:
		if !allowMethods(w, r, http.MethodGet, http.MethodPost) {
			return
		}
		if r.Method == http.MethodGet {
			a.terminals.list(w, r)
		} else if a.mayChange(w) {
			a.terminals.create(w, r)
		}
	case PublishersPath:
		if !allowMethods(w, r, http.MethodGet, http.MethodPost) {
			return
		}
		if r.Method == http.MethodGet {
			a.publishers.list(w, r)
		} else if a.mayChange(w) {
			a.publishers.add(w, r)
		}
	default:
		if p, ok := strings.CutPrefix(r.URL.Path, PublishersPath+"/"); ok {
			if allowMethods(w, r, http.MethodDelete) && a.mayChange(w) {
				a.publishers.remove(w, p)
			}
			return
		}
		if p, ok := strings.CutPrefix(r.URL.Path, CatalogsPath+"/"); ok {
			if allowMethods(w, r, http.MethodPost) && a.mayChange(w) {
				a.publishers.importCatalog(w, r, p)
			}
			return
		}
		if tid, ok := strings.CutPrefix(r.URL.Path, TerminalsPath+"/"); ok {
			if allowMethods(w, r, http.MethodDelete) && a.mayChange(w) {
				a.terminals.remove(w, r, tid)
			}
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, ModulesPath+"/"); ok {
			id, ok := strings.CutSuffix(rest, PreviousSuffix)
			if !ok || strings.Contains(id, "/") {
				writeStatusError(w, http.StatusNotFound, "not_found")
				return
			}
			if allowMethods(w, r, http.MethodGet) {
				a.jobs.previousManifest(w, id)
			}
			return
		}
		id, ok := strings.CutPrefix(r.URL.Path, CatalogPath+"/")
		if !ok {
			writeStatusError(w, http.StatusNotFound, "not_found")
			return
		}
		if allowMethods(w, r, http.MethodGet) {
			a.jobs.catalogEntry(w, id)
		}
	}
}

// Host is the host every client of serve names; the core uses
// http://supervisor/… and so do the examples in the docs.
const Host = "supervisor"

// fromCore reports whether r looks like a call of the core and not like a
// request of the core's ingress that reached this socket instead of a
// module's (a symlink swapped in by a taken-over relay): the ingress keeps
// the visitor's host and always sets X-Forwarded-Proto and -Host.
func fromCore(r *http.Request) bool {
	_, proto := r.Header["X-Forwarded-Proto"]
	_, host := r.Header["X-Forwarded-Host"]
	return r.Host == Host && !proto && !host
}

// allowMethods answers 405 with Allow unless r uses one of methods.
func allowMethods(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	if slices.Contains(methods, r.Method) {
		return true
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeStatusError(w, http.StatusMethodNotAllowed, "method_not_allowed")
	return false
}

// listenSocket checks the directory of path, replaces a leftover socket
// (never another kind of file), listens and makes the socket 0660, owned
// by group gid if it is not -1.
func listenSocket(path string, gid int) (net.Listener, error) {
	if err := checkSocketDir(filepath.Dir(path)); err != nil {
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

// invalidate drops the cached answer, e.g. after a job changed modules.
func (h *statusHandler) invalidate() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.body = nil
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
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "{\"error\":%q}\n", code)
}
