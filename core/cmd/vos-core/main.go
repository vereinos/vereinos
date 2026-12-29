// vos-core serves the core API and the administration UI when started
// without arguments.
//
// `vos-core version` (or --version) prints the version, `vos-core help`
// (or -h, --help) a short usage. Any other unknown argument ends with exit
// code 2 before the configuration is loaded.
//
// `vos-core recover [--account <id>]` prints a one-time link for a new
// passkey, for an administrator who lost theirs (see recover.go).
//
// `vos-core oidc-client set|list|remove` registers modules for sign-in
// through the core (see oidc_client.go).
//
// `vos-core ingress set|list|remove` makes module surfaces reachable under
// <id>-<random part>.<host of public_url> (see ingress.go).
//
// `vos-core ai set|show|remove|test` sets up the AI provider of the
// assistants (see aicmd.go).
//
// `vos-core audit verify` checks the HMAC chain of the audit log (see
// auditverify.go).
//
// `vos-core inbox verify` checks the proof of the inbox: chain, document
// rows and PDFs (see inboxverify.go).
//
// `vos-core tls status|retry` shows and resets the certificates the core
// orders itself with tls "acme" (see tls.go).
//
// `vos-core config set|unset|get` changes one key of the configuration file
// (see configcmd.go).
//
// `vos-core --new-core-key` creates a new core.key after the old one is
// lost, with data loss (see newcorekey.go).
//
// `vos-core backup keygen|install-recipient|create|verify|restore` backs
// up and restores the core data, encrypted (see backup.go).
//
// `vos-core update snapshot|restore-snapshot` copies core.db before an
// update of the core and puts it back after a failed one; vos-upgrade
// runs them (see update.go).
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/addressdir"
	"vereinos.org/vereinos/core/internal/ai"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/auth"
	"vereinos.org/vereinos/core/internal/backchannel"
	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/backuprestore"
	"vereinos.org/vereinos/core/internal/backupstatus"
	"vereinos.org/vereinos/core/internal/broadcast"
	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/certs"
	"vereinos.org/vereinos/core/internal/clientaddr"
	"vereinos.org/vereinos/core/internal/club"
	"vereinos.org/vereinos/core/internal/config"
	"vereinos.org/vereinos/core/internal/coreupdate"
	"vereinos.org/vereinos/core/internal/counters"
	"vereinos.org/vereinos/core/internal/dataexport"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/erasure"
	"vereinos.org/vereinos/core/internal/groups"
	"vereinos.org/vereinos/core/internal/guests"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/inbox"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/invitemail"
	"vereinos.org/vereinos/core/internal/mail"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/mcp"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/modmail"
	"vereinos.org/vereinos/core/internal/modsetup"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/notify"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/push"
	"vereinos.org/vereinos/core/internal/restoreproto"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/ropa"
	"vereinos.org/vereinos/core/internal/server"
	"vereinos.org/vereinos/core/internal/setupdomain"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/syshealth"
	"vereinos.org/vereinos/core/internal/terminal"
	"vereinos.org/vereinos/core/internal/tiles"
	"vereinos.org/vereinos/core/internal/topbar"
	"vereinos.org/vereinos/core/internal/transport"
	"vereinos.org/vereinos/core/internal/version"
	"vereinos.org/vereinos/docs/hilfe"
)

const (
	// exitConfig is the exit code for an invalid configuration (see docs/konfiguration.md).
	exitConfig = 2
	// exitRuntime is the exit code for runtime errors, e.g. the database cannot be opened.
	exitRuntime = 1
	// exitUsage is the exit code for an unknown command; like exitConfig it
	// tells a service manager that a restart is pointless.
	exitUsage = 2

	purgeInterval = 24 * time.Hour
)

func main() {
	env := recoverEnv{environ: os.Environ(), stdout: os.Stdout, stderr: os.Stderr, euid: os.Geteuid, now: time.Now}
	if code, serve := dispatch(os.Args[1:], env); !serve {
		os.Exit(code)
	}
	cfg, err := config.Load(os.Environ())
	if err != nil {
		printConfigErrors(os.Stderr, err)
		os.Exit(exitConfig)
	}
	logStartup(slog.Default(), func(l slog.Level) { slog.SetLogLoggerLevel(l) }, cfg)

	if code := checkRestorePhase(restoreproto.StateDir, os.Stderr); code != 0 {
		os.Exit(code)
	}
	// Before core.key: a restore running at the same time may just be
	// moving it.
	unlock, code := lockDataDir(cfg.DataDir, os.Stderr)
	if code != 0 {
		os.Exit(code)
	}
	key, code := loadCoreKey(cfg.DataDir, os.Stderr)
	if code != 0 {
		os.Exit(code)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg, key)
	stop()
	_ = unlock()
	if err != nil {
		slog.Error("vos-core stopped", "err", err)
		os.Exit(exitRuntime)
	}
}

// coreUsage is the help of `vos-core help`; an unknown command prints it
// on stderr.
const coreUsage = `vos-core – VereinOS core

  vos-core                          start the server (without arguments)
  vos-core version                  show the version
  vos-core help                     show this help
  vos-core recover [--account <id>] print a one-time link for a new passkey
  vos-core --new-core-key           create a new core.key after losing it, with
                                    data loss (docs/backup.md); vos-core stopped
  vos-core oidc-client set|list|remove
                                    sign-in through the core for modules
  vos-core ingress set|list|remove  reach module surfaces under a subdomain
  vos-core module-health <id>       call /vos/health of a module with a call token
  vos-core external-login set|enable|disable|list|remove|identities
                                    sign-in through an external OpenID provider
  vos-core ai set|show|remove|test  the AI provider for assistants (off by default)
  vos-core audit verify             check the chain of the audit log
  vos-core inbox verify             check the proof of the inbox
  vos-core tls status|retry         certificates the core orders itself
  vos-core config set|unset|get     change one key of the configuration file
  vos-core backup keygen|install-recipient|create|verify|restore|restore-staged
                                    back up and restore the core data, encrypted
  vos-core update snapshot|restore-snapshot
                                    copy of core.db for an update of the core
                                    (run by vos-upgrade)

Settings of the server come from the environment and the configuration file
(docs/konfiguration.md), not from flags.

Exit codes: 0 success, 1 runtime error, 2 wrong usage, invalid configuration
or core.key (a restart does not help), 3 broken data (audit, inbox, backup).
`

// leavingMember reports whether err is the refusal of roles.Assign for an
// account whose member has a leaving date.
func leavingMember(err error) bool {
	var verr *roles.ValidationError
	return errors.As(err, &verr) && verr.Fields["principal"] == roles.CodeMemberLeaving
}

// isFlagHelp reports whether arg asks a subcommand for its help. A bare
// "help" is not one: after a subcommand it is an ordinary argument, e.g. a
// module ID.
func isFlagHelp(arg string) bool { return arg == "-h" || arg == "--help" }

// dispatch runs the command in args (the arguments after the program name)
// and returns its exit code. serve is true only without arguments: then
// main starts the server. version and help load no configuration and log
// nothing.
func dispatch(args []string, env recoverEnv) (code int, serve bool) {
	if len(args) == 0 {
		return 0, true
	}
	ctx := context.Background()
	switch args[0] {
	case "recover":
		return runRecover(ctx, args[1:], env), false
	case "oidc-client":
		return runOIDCClient(ctx, args[1:], env), false
	case "audit":
		return runAudit(ctx, args[1:], env), false
	case "inbox":
		return runInbox(ctx, args[1:], env), false
	case "ingress":
		return runIngress(ctx, args[1:], env), false
	case "module-health":
		return runModuleHealth(ctx, args[1:], env, modcall.Options{}), false
	case "external-login":
		return runExternalLogin(ctx, args[1:], env), false
	case "ai":
		return runAI(ctx, args[1:], env), false
	case "tls":
		return runTLS(ctx, args[1:], env), false
	case "config":
		return runConfig(args[1:], env), false
	case "backup":
		return runBackupMain(args[1:], env), false
	case "update":
		return runUpdate(ctx, args[1:], env), false
	}
	switch {
	case len(args) == 1 && (args[0] == "version" || args[0] == "--version"):
		fmt.Fprintln(env.stdout, version.Version)
		return 0, false
	case len(args) == 1 && (args[0] == "help" || isFlagHelp(args[0])):
		fmt.Fprint(env.stdout, coreUsage)
		return 0, false
	case len(args) == 1 && args[0] == newCoreKeyArg:
		return runNewCoreKey(env), false
	}
	fmt.Fprintf(env.stderr, "vos-core: unknown command %q\n\n%s", args[0], coreUsage)
	return exitUsage, false
}

// loadCoreKey loads core.key for the server with auth.LoadKey. It returns
// an exit code other than 0 after a message on w: 2 for a missing key next
// to core.db and for an unusable key, where a restart does not help.
func loadCoreKey(dataDir string, w io.Writer) ([]byte, int) {
	key, err := auth.LoadKey(dataDir)
	switch kerr := (*auth.KeyError)(nil); {
	case err == nil:
		return key, 0
	case errors.Is(err, auth.ErrKeyMissingWithData):
		fmt.Fprintf(w, missingKeyHint, filepath.Join(dataDir, auth.KeyFile), filepath.Join(dataDir, "core.db"), newCoreKeyArg)
		return nil, exitConfig
	case errors.As(err, &kerr):
		fmt.Fprintf(w, "vos-core: %v\n", err)
		return nil, exitConfig
	default:
		fmt.Fprintf(w, "vos-core: %v\n", err)
		return nil, exitRuntime
	}
}

// missingKeyHint is printed when core.key is gone but core.db is there:
// paths of key and database, then the --new-core-key argument.
const missingKeyHint = `vos-core: %s is missing, but %s exists, so this is not the first start.
vos-core does not create a new key: without the old one, encrypted module data
(such as IBANs), TOTP, the audit chain and the sign-in to modules are lost.
Restore core.key from the core backup, see docs/backup.md, section
"core.key verloren oder ersetzt".
Only as a last resort, if no backup holds it: stop vos-core and run
  vos-core %s
as the owner of the data directory. It creates a new key; the data above is
then lost for good.
`

// lockDataDir creates data_dir if needed and holds <data_dir>/core.lock
// until unlock, so `vos-core backup restore` and a second vos-core cannot
// run on the same data at the same time. It returns an exit code other
// than 0 after a message on w.
func lockDataDir(dataDir string, w io.Writer) (unlock func() error, code int) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		fmt.Fprintf(w, "vos-core: create data directory: %v\n", err)
		return nil, exitRuntime
	}
	unlock, err := backup.TryLock(filepath.Join(dataDir, coreLockFile))
	if errors.Is(err, backup.ErrLocked) {
		fmt.Fprintf(w, "vos-core: %s is in use: another vos-core or `vos-core backup restore` runs on this data directory\n", filepath.Join(dataDir, coreLockFile))
		return nil, exitRuntime
	}
	if err != nil {
		fmt.Fprintf(w, "vos-core: %v\n", err)
		return nil, exitRuntime
	}
	return unlock, 0
}

// run opens the store, starts the purge loop and serves until ctx ends or
// the server fails. It returns after the server has shut down, the open
// counts of failed sign-ins are written, the background loops have ended
// and the store is closed.
func run(ctx context.Context, cfg config.Config, key []byte) error {
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "core.db"))
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			slog.Error("vos-core: closing the database failed", "err", err)
		}
	}()
	warnLog := setupCodeLogger(os.Stderr)
	c, err := newCore(st, cfg, key, warnLog)
	if err != nil {
		return err
	}
	defer c.ingress.Close()
	if err := warnNoAdmin(ctx, c, warnLog); err != nil {
		return err
	}
	if cfg.TLS == config.TLSACME {
		// Before the handler: the setup step "Domain" checks through it.
		if c.certMgr, err = newCertManager(st, cfg, key); err != nil {
			return err
		}
	}
	handler, back, err := newHandler(c)
	if err != nil {
		return err
	}
	// Before the store closes: a watcher may still record a job's end.
	defer c.stopTransport()
	defer c.coreUpdate.Close()
	// The result of an update of the core that ended while it was down.
	if err := c.coreUpdate.Ingest(ctx); err != nil {
		slog.ErrorContext(ctx, "vos-core: taking over the result of the core update failed", "err", err)
	}
	defer c.restore.Close()
	// Sessions of a restore end with a stop; the result of a restore is
	// recorded in the data now in place.
	c.restore.Start(ctx)
	// No ZIP of an access report outlives a restart.
	if err := c.exports.Prepare(); err != nil {
		return err
	}
	// After the servers on return: requests of modules still running
	// may use the store.
	if err := c.startBackchannel(back, nil); err != nil {
		return err
	}
	defer c.stopBackchannel()

	// The setup wizards of the modules are asked in the background; their
	// calls end before the store closes.
	defer c.setup.Close()
	if err := c.setup.RefreshAll(ctx); err != nil {
		slog.ErrorContext(ctx, "vos-core: asking the modules for their setup wizards failed; the desk asks again when it is read", "err", err)
	}

	// Before the first request: a module replaced by hand on the server, or
	// a restored core.db next to one, must not start with what a person
	// allowed the module of the catalog. The client of the supervisor
	// bounds the wait: 3 seconds, or twice that when a permission waits for
	// a job, which asks for the jobs first. On a slower server runOrigins
	// follows with more time.
	c.modulesAPI.ReconcileOrigins(ctx)

	// Deferred in this order, so on return: cancel, wait for the purge loop,
	// then close the store.
	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	wg.Go(func() {
		purgeLoop(ctx, purgeInterval, append(purgeJobs(c.members, c.auth, c.audit, c.oidc, c.notify, c.calendar, c.inbox, c.st), pushPurgeJob(c.push), guestsPurgeJob(c.guests), departmentsPurgeJob(c.departments), clubExportPurgeJob(c), clubImportPurgeJob(c), mcpPurgeJob(c.mcp), coreUpdatePurgeJob(c.coreUpdate), backupRestorePurgeJob(c.restore), broadcastPurgeJob(c.broadcast), modmailPurgeJob(c.modmail)))
	})
	// Hints and pushes committed before a crash go out with the first round.
	wg.Go(func() { c.inbox.RunOutbox(ctx) })
	if t, err := newTakeover(c.st, c.audit, c.supervisorSocket); err != nil {
		slog.ErrorContext(ctx, "vos-core: the list of published module digests is invalid; no takeover of the offline mode", "err", err)
	} else {
		wg.Go(func() { c.runTakeover(ctx, t) })
	}
	wg.Go(func() { c.push.Run(ctx) })
	wg.Go(func() { c.auth.RunFailCounter(ctx) })
	// Before the first run of the worker: erasures a restore brought back.
	if err := replayErasures(ctx, c.members, c.auth, c.erasure); err != nil {
		slog.ErrorContext(ctx, "vos-core: carrying out erasures again after a restore failed in part; the next start tries again", "err", err)
	}
	// Erasures left open before a stop go on with the first run.
	wg.Go(func() { c.erasure.Run(ctx) })
	wg.Go(func() { c.exports.Run(ctx) })
	// Updates whose end the core missed while it was down.
	wg.Go(func() { c.modulesAPI.SettleUpdates(ctx) })
	wg.Go(func() { c.runOrigins(ctx, originInterval) })
	wg.Go(func() { c.modulesAPI.RunCatalogFetch(ctx) })
	wg.Go(func() { c.health.Run(ctx) })
	wg.Go(func() { c.restore.Run(ctx) })
	// Runs left open by a stop go on with the first step.
	wg.Go(func() { c.broadcast.Run(ctx) })
	wg.Go(func() { c.modmail.Run(ctx) })
	// Invitation mails live in memory only; a stop records them as
	// interrupted before the store closes.
	wg.Go(func() { c.inviteMail.Run(ctx) })

	var servers []listener
	if cfg.TLS == config.TLSACME {
		servers, err = acmeServers(ctx, &wg, c.certMgr, cfg, handler)
		if err != nil {
			return err
		}
		slog.Info("vos-core listening", "http_addr", cfg.TLSHTTPAddr, "https_addr", cfg.TLSHTTPSAddr, "tls", cfg.TLS, "version", version.Version)
	} else {
		srv := newServer(cfg.Addr, handler)
		ln, err := listen("addr", cfg.Addr)
		if err != nil {
			return err
		}
		servers = []listener{{srv: srv, ln: ln}}
		slog.Info("vos-core listening", "addr", cfg.Addr, "version", version.Version)
	}
	// Event streams of modules would hold Shutdown up to its limit;
	// Shutdown does not know the hijacked WebSockets of terminals.
	for _, s := range servers {
		s.srv.RegisterOnShutdown(c.ingress.Close)
		s.srv.RegisterOnShutdown(c.terminal.Shutdown)
	}
	wg.Go(func() { c.terminal.RemoveOrphans(ctx) })
	// Migrated and listening: vos-upgrade waits for this after an update.
	if err := c.coreUpdate.WriteStarted(version.Version); err != nil {
		slog.ErrorContext(ctx, "vos-core: writing started.json failed; an update of the core counts as failed", "err", err)
	}
	err = serveAll(ctx, cancel, servers)
	stopTerminals(c.terminal)
	// No request can fail a sign-in any more: write the open counts.
	flush, cancelFlush := context.WithTimeout(context.Background(), 5*time.Second)
	c.auth.FlushFailures(flush)
	cancelFlush()
	return err
}

// newServer returns a server with the time limits of vos-core.
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
}

// listener is a server with its open socket; TLS servers have a TLSConfig.
type listener struct {
	srv *http.Server
	ln  net.Listener
}

// listen opens addr, the value of the setting key. A port below 1024
// without the capability and a port in use get a message that says what
// to do.
func listen(key, addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, listenError(key, addr, err)
	}
	return ln, nil
}

func listenError(key, addr string, err error) error {
	port := addr
	if _, p, err := net.SplitHostPort(addr); err == nil {
		port = p
	}
	switch {
	case errors.Is(err, syscall.EACCES):
		return fmt.Errorf("listen on %s (%s): permission denied. The service may not open port %s: on Linux only root may open ports below 1024, or a program with the capability (a single special right) CAP_NET_BIND_SERVICE. Run vos-core as its own user (not root) with AmbientCapabilities=CAP_NET_BIND_SERVICE in the systemd unit, see docs/konfiguration.md: %w", addr, key, port, err)
	case errors.Is(err, syscall.EADDRINUSE):
		return fmt.Errorf("listen on %s (%s): port %s is already in use, often by another web server such as Apache or nginx. Show which program: ss -ltnp 'sport = :%s'. Stop it for good (e.g. systemctl disable --now apache2 or nginx) or set another %s, see docs/tls.md#fehlersuche: %w", addr, key, port, port, key, err)
	}
	return fmt.Errorf("listen on %s (%s): %w", addr, key, err)
}

// serveAll serves on all listeners until ctx ends or one server fails,
// then shuts all of them down. It returns after open requests are done,
// so the store can close afterwards.
func serveAll(ctx context.Context, cancel context.CancelFunc, servers []listener) error {
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var wg sync.WaitGroup
		for _, s := range servers {
			wg.Go(func() { _ = s.srv.Shutdown(shutdown) })
		}
		wg.Wait()
	}()
	errc := make(chan error, len(servers))
	for _, s := range servers {
		go func() {
			if s.srv.TLSConfig != nil {
				errc <- s.srv.ServeTLS(s.ln, "", "")
			} else {
				errc <- s.srv.Serve(s.ln)
			}
		}()
	}
	var first error
	for range servers {
		err := <-errc
		// Serve returns as soon as Shutdown starts; the first return ends
		// all servers.
		cancel()
		if first == nil && err != nil && !errors.Is(err, http.ErrServerClosed) {
			first = err
		}
	}
	<-shutdownDone
	return first
}

// newCertManager returns the certificate manager for tls "acme"; it does
// no I/O yet.
func newCertManager(st *store.Store, cfg config.Config, key []byte) (*certs.Manager, error) {
	staging := ""
	if cfg.ACMEDirectoryURL == config.LetsEncryptURL {
		staging = config.LetsEncryptStagingURL
	}
	opts := certs.Options{
		Store: st, Key: key, DirectoryURL: cfg.ACMEDirectoryURL, StagingURL: staging,
		Hosts: func(ctx context.Context) ([]string, error) { return ingress.Hosts(ctx, st, cfg.PublicURL) },
	}
	if certTestOptions != nil {
		certTestOptions(&opts)
	}
	return certs.New(opts)
}

// acmeServers starts the certificate manager and returns the port 80
// server (ACME challenges, redirects) and the https server with HSTS.
func acmeServers(ctx context.Context, wg *sync.WaitGroup, mgr *certs.Manager, cfg config.Config, handler http.Handler) ([]listener, error) {
	// Certificates from earlier runs are served from the first handshake.
	if err := mgr.Sync(ctx); err != nil {
		return nil, err
	}
	httpSrv := newServer(cfg.TLSHTTPAddr, mgr.HTTPHandler())
	httpsSrv := newServer(cfg.TLSHTTPSAddr, hsts(handler))
	httpsSrv.TLSConfig = &tls.Config{GetCertificate: mgr.GetCertificate, MinVersion: tls.VersionTLS12}
	httpSrv.ErrorLog, httpsSrv.ErrorLog = connErrorLog(slog.Default()), connErrorLog(slog.Default())
	lnHTTP, err := listen("tls_http_addr", cfg.TLSHTTPAddr)
	if err != nil {
		return nil, err
	}
	lnHTTPS, err := listen("tls_https_addr", cfg.TLSHTTPSAddr)
	if err != nil {
		_ = lnHTTP.Close()
		return nil, err
	}
	wg.Go(func() { mgr.Run(ctx) })
	return []listener{{srv: httpSrv, ln: lnHTTP}, {srv: httpsSrv, ln: lnHTTPS}}, nil
}

// certTestOptions lets tests point resolver, dialer and ACME client of
// the certificate manager at fakes; nil in production.
var certTestOptions func(*certs.Options)

// hstsValue tells browsers to use https for a year; without
// includeSubDomains (module hosts get their own) and without preload.
const hstsValue = "max-age=31536000"

// hsts sets Strict-Transport-Security on every answer of the https
// server, core and module hosts alike. The ingress drops the header of
// modules, so this one stays.
func hsts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", hstsValue)
		next.ServeHTTP(w, r)
	})
}

// connErrorLog is the ErrorLog of the servers with tls "acme". Failed
// handshakes (scanners, unknown names) and lines that quote bytes of a
// request are dropped; every IP address in other lines (IPv4 or IPv6, with
// or without brackets and port) is replaced, whatever word comes before
// it: client addresses must not reach the log.
func connErrorLog(l *slog.Logger) *log.Logger {
	return log.New(connLogWriter{l}, "", 0)
}

type connLogWriter struct{ l *slog.Logger }

// droppedLines mark lines of net/http and its HTTP/2 server that are
// noise from scanners or carry bytes a client sent ("bogus greeting").
var droppedLines = []string{"TLS handshake error", "error reading preface", "bogus greeting"}

func (w connLogWriter) Write(p []byte) (int, error) {
	line := strings.TrimSpace(string(p))
	for _, d := range droppedLines {
		if strings.Contains(line, d) {
			return len(p), nil
		}
	}
	w.l.Warn("vos-core: http server", "line", scrubAddrs(line))
	return len(p), nil
}

// addrCandidate matches runs that may hold an IP address: bracketed, or
// hex digits, dots and colons with at least one dot or colon.
var addrCandidate = regexp.MustCompile(`\[[0-9A-Za-z:.%_-]+\](:[0-9]+)?|[0-9A-Fa-f:.]*[:.][0-9A-Fa-f:.]*(%[0-9A-Za-z_.-]+)?`)

// maxAddrRun bounds the runs scrubAddrs takes apart; a longer one is
// replaced as a whole. The longest address with zone and port is shorter.
const maxAddrRun = 80

// scrubAddrs replaces every IP address in s, with port if there is one,
// by <client>. Runs that only look like addresses ("http2:", "1.2") stay.
func scrubAddrs(s string) string {
	return addrCandidate.ReplaceAllStringFunc(s, scrubRun)
}

func scrubRun(run string) string {
	if len(run) > maxAddrRun {
		return "<client>"
	}
	for i := range len(run) {
		for j := len(run); j > i; j-- {
			if isAddr(run[i:j]) {
				return run[:i] + "<client>" + scrubRun(run[j:])
			}
		}
	}
	return run
}

func isAddr(s string) bool {
	if _, err := netip.ParseAddrPort(s); err == nil {
		return true
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	_, err := netip.ParseAddr(s)
	return err == nil
}

// The sign-in service is what tells roles who made a request.
var _ access.Identifier = (*auth.Service)(nil)

// fittingModules returns the modules whose rights roles.NewCatalog takes
// together with the core rights, in order. A module the catalog refuses
// (for example a right longer than the catalog allows) is left out with a
// warning, so a stored registration cannot stop the core; `vos-core
// oidc-client set` refuses such manifests up front.
func fittingModules(modules []*manifest.Manifest, logger *slog.Logger) []*manifest.Manifest {
	var ok []*manifest.Manifest
	for _, m := range modules {
		if _, err := roles.NewCatalog(append(slices.Clip(ok), m)...); err != nil {
			logger.Warn("oidc: the rights of a module do not fit the rights catalog; they are missing. Fix the manifest and run `vos-core oidc-client set` again.", "client", m.ID, "err", err)
			continue
		}
		ok = append(ok, m)
	}
	return ok
}

// core holds the services of vos-core on one store.
type core struct {
	st      *store.Store
	members *members.Service
	// departments is the club structure: departments, fee types and the
	// memberships of members in them.
	departments *departments.Service
	// groups are groups of members, by hand or by a rule over departments.
	groups *groups.Service
	audit  *audit.Log
	roles  *roles.Service
	auth   *auth.Service
	// club holds name and colour of the club and the setup wizard.
	club *club.Service
	// mail is the mailbox of the club (SMTP sender).
	mail *mail.Service
	// broadcast sends club mail to departments and groups
	// (broadcast_wiring.go).
	broadcast *broadcast.Service
	// modmail sends mail of modules to members (modmail_wiring.go).
	modmail *modmail.Service
	// inviteMail sends invitation mails in the background.
	inviteMail *invitemail.Mailer
	// ai is the AI provider of the assistants and its setup.
	ai *ai.Service
	// clients finds the client address of requests (trusted_proxies).
	clients *clientaddr.Resolver
	// ingress serves the surfaces of modules under <id>-<random part>.<host>.
	ingress *ingress.Proxy
	// oidc signs accounts in to modules.
	oidc *oidc.Provider
	// notify keeps the notifications of the accounts.
	notify *notify.Service
	// push sends the notifications to the devices (push_wiring.go).
	push *push.Service
	// inbox keeps the documents with proof of delivery.
	inbox *inbox.Service
	// erasure carries final deletions into the modules (erasure_wiring.go).
	erasure *erasure.Service
	// importLocks are the modules an import is being saved into; erasures
	// wait for them.
	importLocks *importgate.Locks
	// guests keeps relations and guest links (guests_wiring.go).
	guests *guests.Service
	// exports builds the access reports (Art. 15 GDPR).
	exports *dataexport.Manager
	// records builds the record of processing activities (Art. 30 GDPR).
	records *ropa.Builder
	// moduleCalls calls /vos/* of the modules for the club export.
	moduleCalls *modcall.Client
	// setup keeps the state of the setup wizards of the modules
	// (modsetup_wiring.go).
	setup *modsetup.Cache
	// controller holds the details of the controller for its head.
	controller *ropa.ControllerService
	// calendar keeps the events of the modules; wireCalendar sets it in
	// newHandler, before the purge loop starts.
	calendar *calendar.Service
	// mods are the modules the ingress serves, with the app grid of the
	// top bar and their addresses; reloadModules swaps them.
	mods *moduleState
	// publicURL and tlsMode are public_url and tls of the configuration.
	publicURL, tlsMode string
	// supervisorSocket is supervisor_socket of the configuration; empty
	// means the core does not ask vos-supervisor.
	supervisorSocket string
	// certMgr orders the certificates with tls "acme"; nil with tls "off".
	// run sets it before newHandler.
	certMgr *certs.Manager
	// back listens for the modules on the back channel; nil without
	// supervisor_socket. Set under mods.mu (startBackchannel).
	back *backchannel.Manager
	// devRelayPorts is dev_relay_ports: the relays use TCP (development);
	// then backTCP is the back channel instead of back.
	devRelayPorts int
	backTCP       *backchannel.TCP
	// cfg is the configuration the core started with, for the stand.
	cfg config.Config
	// terminal serves the web terminal; newHandler sets it.
	terminal *terminal.Manager
	// mcp is the MCP gateway for AI applications (mcp_wiring.go).
	mcp *mcp.Service
	// terminalLimits are the time limits of terminals; zero values take
	// the defaults (tests shorten them).
	terminalLimits terminal.Limits
	// stopTransport ends the watchers of transport jobs and waits for
	// them; newHandler sets it.
	stopTransport func()
	// modulesAPI is /api/v1/modules; newHandler sets it.
	modulesAPI *modules.Handler
	// coreUpdate asks vos-upgrade for updates of the core
	// (coreupdate_wiring.go).
	coreUpdate *coreupdate.Manager
	// health runs the checks of Administration → System
	// (syshealth_wiring.go).
	health *syshealth.Service
	// backups is the state of the backups for the backup API and health.
	backups *backupstatus.Source
	// restore restores a core backup in the browser
	// (backuprestore_wiring.go).
	restore *backuprestore.Manager
	// moduleDataKey derives the data key of a module from core.key
	// (oidc.ModuleDataKey); install and update jobs hand it on.
	moduleDataKey func(id string) ([]byte, error)
}

// newCore builds the services on st. The roles catalog holds the core
// rights and those of the modules registered as OIDC clients; rights of a
// module registered later with the CLI count from the next start, those of
// a module installed through the core at once (reloadModules). The first account
// becomes admin; if that fails, auth takes the account back. An account
// recovered while no account holds admin becomes admin as well, unless its
// member has a leaving date by then. setupLog receives the one-time setup
// code while no account exists; key is the core key (see auth.LoadKey).
func newCore(st *store.Store, cfg config.Config, key []byte, setupLog *slog.Logger) (*core, error) {
	proxies, err := config.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("trusted_proxies: %w", err)
	}
	auditLog, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		return nil, err
	}
	membersSvc, err := members.New(st, auditLog, cfg.MemberRetentionYears)
	if err != nil {
		return nil, err
	}
	departmentsSvc, err := newDepartments(st, auditLog, cfg.MemberRetentionYears, membersSvc)
	if err != nil {
		return nil, err
	}
	groupsSvc, err := newGroups(st, auditLog, membersSvc)
	if err != nil {
		return nil, err
	}
	modules, err := oidc.ClientManifests(context.Background(), st, setupLog)
	if err != nil {
		return nil, err
	}
	cat, err := roles.NewCatalog(fittingModules(modules, setupLog)...)
	if err != nil {
		return nil, err
	}
	rolesSvc, err := roles.New(st, auditLog, cat)
	if err != nil {
		return nil, err
	}
	reach, err := wireRoleGroups(rolesSvc)
	if err != nil {
		return nil, err
	}
	// Push comes before auth: ending every session of an account also
	// deletes its push devices.
	pushSvc, err := newPush(st, key, cfg.PublicURL)
	if err != nil {
		return nil, err
	}
	authSvc, err := auth.New(st, auditLog, auth.Options{
		PublicURL: cfg.PublicURL,
		Key:       key,
		FirstAccountHook: func(ctx context.Context, accountID string) error {
			return rolesSvc.Assign(ctx, accountID, roles.AdminRole)
		},
		RecoveredHook: func(ctx context.Context, accountID string) error {
			// A failure must not stop the recovery; like auth, the log
			// line leaves out the account.
			if err := forgetDevices(pushSvc)(ctx, accountID); err != nil {
				slog.WarnContext(ctx, "vos-core: recovered an account, but deleting its push devices failed; remove them in the device list", "err", err)
			}
			missing, err := adminMissing(ctx, st, rolesSvc)
			if err != nil || !missing {
				return err
			}
			err = rolesSvc.Assign(ctx, accountID, roles.AdminRole)
			if leavingMember(err) {
				// A leaving entered after the link was issued: the person is
				// signed in, admin stays with no one.
				slog.WarnContext(ctx, "vos-core: recovered an account, but it cannot become admin: its member has a leaving date; run `vos-core recover --account <id>` for another account")
				return nil
			}
			return err
		},
		LoggedOutAllHook: forgetDevices(pushSvc),
		Roles:            accountRoles{rolesSvc},
		Logger:           setupLog,
	})
	if err != nil {
		return nil, err
	}
	// Only someone who may withdraw the roles of the member's account
	// records a leaving. A member who leaves today loses access at once;
	// for a later date the daily purge locks the account.
	membersSvc.SetLeaveGuard(leaveGuard(authSvc, rolesSvc))
	membersSvc.SetLeaveCheckTx(reach.CheckLeave)
	authSvc.SetGroupRoleCheck(reach.CheckMember)
	authSvc.SetInviteRoles(inviteRoles{rolesSvc})
	membersSvc.SetAfterLeave(func(ctx context.Context, _ string) error {
		_, err := authSvc.LockLeftMembers(ctx)
		return err
	})
	membersSvc.SetLinkAccount(linkAccount(authSvc))
	clubSvc, err := club.New(st, auditLog)
	if err != nil {
		return nil, err
	}
	mailSvc, err := mail.New(st, auditLog, mail.Options{Key: key})
	if err != nil {
		return nil, err
	}
	// One pace for all mail of the core, as the mailbox allows it.
	mailPacer := mail.NewPacer(mailSvc.Limits, nil)
	// Its worker starts in run.
	inviteMailer, err := invitemail.New(invitemail.Options{Addresses: membersSvc, Mailbox: mailSvc, Invites: authSvc, Pacer: mailPacer,
		ClubName: func(ctx context.Context) (string, error) {
			cl, err := clubSvc.Get(ctx)
			return cl.Name, err
		}})
	if err != nil {
		return nil, err
	}
	authSvc.SetInviteMailer(inviteMailer)
	authSvc.SetAddressFromScope(membersSvc.AddressFromScope)
	broadcastSvc, err := newBroadcast(st, auditLog, key, cfg.PublicURL, membersSvc, mailSvc, clubSvc, mailPacer)
	if err != nil {
		return nil, err
	}
	oidcProvider, err := oidc.New(context.Background(), st, auditLog, oidc.Options{
		Issuer:   cfg.PublicURL,
		Key:      key,
		Sessions: authSvc,
		Guests:   authSvc.GuestIdentifier(),
		Accounts: oidcAccounts{authSvc},
		Rights:   rolesSvc,
		Logger:   setupLog,
	})
	if err != nil {
		return nil, err
	}
	if err := startTakeover(context.Background(), st, auditLog); err != nil {
		return nil, err
	}
	// Entries the CLI sets later count from the next start; modules the
	// core installs itself come with reloadModules.
	ingressModules, err := ingress.Load(context.Background(), st, setupLog)
	if err != nil {
		return nil, err
	}
	ingressProxy, err := ingress.New(nil, ingress.Options{PublicURL: cfg.PublicURL})
	if err != nil {
		return nil, err
	}
	snap, err := buildSnapshot(ingressProxy, ingressModules, nil, cfg.PublicURL, setupLog)
	if err != nil {
		return nil, err
	}
	mods := &moduleState{}
	mods.store(snap)
	ingressProxy.Use(mods.routes)
	notifySvc, err := newNotify(st, rolesSvc, mods.urls, pushSvc)
	if err != nil {
		return nil, err
	}
	inboxSvc, err := newInbox(st, auditLog, key, cfg.DataDir, cfg.InboxQuotaMB, notifySvc)
	if err != nil {
		return nil, err
	}
	importLocks, err := importgate.NewLocks(context.Background(), st, time.Now())
	if err != nil {
		return nil, err
	}
	erasureSvc, err := newErasure(context.Background(), st, auditLog, oidcProvider, cfg.PublicURL, key, importLocks, modcall.Options{})
	if err != nil {
		return nil, err
	}
	guestsSvc, err := newGuests(st, auditLog, authSvc, rolesSvc, membersSvc, notifySvc, cfg.PublicURL)
	if err != nil {
		return nil, err
	}
	wireReachGuards(reach, departmentsSvc, groupsSvc, guestsSvc)
	wireScopedRoles(rolesSvc, departmentsSvc)
	membersSvc.SetBeforeErase(withGuestsErase(guestsSvc, eraseHooks(authSvc, inboxSvc, erasureSvc)))
	membersSvc.SetPrepareEraseNow(prepareEraseNow(authSvc))
	membersSvc.SetBeforeEraseNow(withGuestsEraseNow(guestsSvc, eraseNowHook(authSvc, inboxSvc, erasureSvc)))
	membersSvc.SetErasePreview(erasePreview(authSvc, erasureSvc))
	authSvc.SetBeforeAccountDelete(withGuestsDelete(guestsSvc, accountDeleteHook(erasureSvc)))
	modmailSvc, err := newModmail(st, auditLog, oidcProvider, membersSvc, mailSvc, clubSvc, mailPacer)
	if err != nil {
		return nil, err
	}
	exportsSvc, err := newDataExport(st, configView{publicURL: cfg.PublicURL, dataDir: cfg.DataDir}, key, authSvc, membersSvc, rolesSvc, clubSvc, mailSvc, inboxSvc, departmentsSvc, groupsSvc, broadcastSvc, modmailSvc, oidcProvider, auditLog)
	if err != nil {
		return nil, err
	}
	controllerSvc, err := ropa.NewControllerService(st, auditLog)
	if err != nil {
		return nil, err
	}
	aiSvc, err := ai.New(st, auditLog, ai.Options{Key: key})
	if err != nil {
		return nil, err
	}
	recordsSvc, err := newRecords(st, cfg.PublicURL, key, clubSvc, controllerSvc, aiSvc, membersSvc)
	if err != nil {
		return nil, err
	}
	moduleCalls, err := newModuleCaller(st, cfg.PublicURL, key)
	if err != nil {
		return nil, err
	}
	c := &core{st: st, moduleDataKey: func(id string) ([]byte, error) { return oidc.ModuleDataKey(key, id) }, members: membersSvc, departments: departmentsSvc, groups: groupsSvc, audit: auditLog, roles: rolesSvc, auth: authSvc, club: clubSvc, mail: mailSvc, broadcast: broadcastSvc, modmail: modmailSvc, inviteMail: inviteMailer, ai: aiSvc, clients: clientaddr.New(proxies), oidc: oidcProvider, ingress: ingressProxy,
		notify: notifySvc, push: pushSvc, inbox: inboxSvc, guests: guestsSvc, erasure: erasureSvc, importLocks: importLocks, exports: exportsSvc, records: recordsSvc, moduleCalls: moduleCalls, controller: controllerSvc, mods: mods, publicURL: cfg.PublicURL, tlsMode: cfg.TLS,
		supervisorSocket: cfg.SupervisorSocket, devRelayPorts: cfg.DevRelayPorts, cfg: cfg}
	c.setup = newModSetup(c)
	// The MCP gateway lists the events of the calendar (my_events).
	if c.calendar, err = newCalendar(st, auditLog, rolesSvc, mods.urls, cfg.PublicURL); err != nil {
		return nil, err
	}
	if c.mcp, err = newMCP(c); err != nil {
		return nil, err
	}
	if c.coreUpdate, err = newCoreUpdate(c); err != nil {
		return nil, err
	}
	if c.backups, err = newBackupStatus(c); err != nil {
		return nil, err
	}
	if c.restore, err = newBackupRestore(c, key); err != nil {
		return nil, err
	}
	if c.health, err = newSysHealth(c); err != nil {
		return nil, err
	}
	return c, nil
}

// topbarModules returns the app grid entries of the modules the ingress
// serves: none when public_url is an IP address (no subdomains).
func topbarModules(mods []ingress.Module, publicURL string) ([]topbar.Module, error) {
	if ip, err := ingress.PublicIP(publicURL); err != nil || ip {
		return nil, err
	}
	out := make([]topbar.Module, 0, len(mods))
	for _, m := range mods {
		u, err := ingress.ModuleURL(publicURL, m.Label)
		if err != nil {
			return nil, err
		}
		out = append(out, topbar.Module{ID: m.ID, Name: m.Name, URL: u, Rights: m.Rights, GuestRights: m.GuestRights, Group: m.Group, SelfService: m.SelfService})
	}
	return out, nil
}

// topbarAccounts tells the top bar display name and language of an
// account, without topbar importing auth.
type topbarAccounts struct{ a *auth.Service }

var _ topbar.Accounts = topbarAccounts{}

func (t topbarAccounts) Account(ctx context.Context, id string) (topbar.Account, error) {
	acc, err := t.a.Account(ctx, id)
	if errors.Is(err, auth.ErrNotFound) {
		return topbar.Account{}, access.ErrUnauthenticated
	}
	if err != nil {
		return topbar.Account{}, err
	}
	return topbar.Account{DisplayName: acc.DisplayName, Language: acc.Language}, nil
}

// oidcAccounts tells the OIDC provider display name and lock state of an
// account, without oidc importing auth.
type oidcAccounts struct{ a *auth.Service }

var _ oidc.Accounts = oidcAccounts{}

func (o oidcAccounts) Account(ctx context.Context, id string) (oidc.Account, error) {
	acc, err := o.a.Account(ctx, id)
	if errors.Is(err, auth.ErrNotFound) {
		return oidc.Account{}, oidc.ErrNoAccount
	}
	if err != nil {
		return oidc.Account{}, err
	}
	return oidc.Account{Name: acc.DisplayName, Language: acc.Language, Active: !acc.Disabled()}, nil
}

// The roles service tells the OIDC provider the module rights of an account.
var _ oidc.Rights = (*roles.Service)(nil)

// accountRoles lets auth withdraw the roles of an account it locks or
// deletes and give remembered roles back on unlock, without auth importing
// roles.
type accountRoles struct{ r *roles.Service }

var _ auth.RoleManager = accountRoles{}

func (a accountRoles) RemovePrincipal(ctx context.Context, by audit.Actor, accountID string) error {
	return lastAdmin(a.r.RemovePrincipal(ctx, by, accountID))
}

func (a accountRoles) MayRemove(ctx context.Context, by audit.Actor, accountID string) error {
	return lastAdmin(a.r.MayRemove(ctx, by, accountID))
}

// lastAdmin maps roles.ErrLastAdmin to auth.ErrLastAdmin.
func lastAdmin(err error) error {
	if errors.Is(err, roles.ErrLastAdmin) {
		return auth.ErrLastAdmin
	}
	return err
}

// RolesOf returns the roles assigned to the account itself: a lock
// remembers only those, roles through groups end and come back with the
// account being active.
func (a accountRoles) RolesOf(ctx context.Context, accountID string) ([]string, error) {
	rs, err := a.r.DirectRolesOf(ctx, accountID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rs))
	for _, r := range rs {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

func (a accountRoles) MayAssign(ctx context.Context, by audit.Actor, roleIDs []string) error {
	return a.r.MayAssign(ctx, by, roleIDs)
}

func (a accountRoles) AssignAs(ctx context.Context, by audit.Actor, accountID, roleID string) error {
	return a.r.AssignAs(ctx, by, accountID, roleID)
}

// adminMissing reports whether accounts exist but none of them holds the
// admin role (admin may still be assigned to principals without an
// account). Then nobody can manage roles, and only `vos-core recover`
// leads back in.
func adminMissing(ctx context.Context, st *store.Store, r *roles.Service) (bool, error) {
	accounts, err := auth.ListAccounts(ctx, st)
	if err != nil || len(accounts) == 0 {
		return false, err
	}
	admins, err := r.Principals(ctx, roles.AdminRole)
	if err != nil {
		return false, err
	}
	for _, a := range accounts {
		if slices.Contains(admins, a.ID) {
			return false, nil
		}
	}
	return true, nil
}

// warnNoAdmin warns on l (which logs warnings whatever log_level says) if
// no account holds the admin role, or else if accounts hold it but none is
// an effective administrator (view effective_admins): a database from
// before migration 0036 whose last admin has a leaving date or an erased
// member. The core starts either way; the lines name no account.
func warnNoAdmin(ctx context.Context, c *core, l *slog.Logger) error {
	missing, err := adminMissing(ctx, c.st, c.roles)
	if err != nil {
		return fmt.Errorf("check for an admin account: %w", err)
	}
	if missing {
		l.Warn("vos-core: no account holds the admin role, so nobody can manage roles and rights. Run `vos-core recover` on the server as the service user: the link it prints creates a new passkey, and the account becomes admin when the link is used.")
		return nil
	}
	var accounts, effective int
	if err := c.st.DB().QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM accounts), (SELECT COUNT(*) FROM effective_admins)`).Scan(&accounts, &effective); err != nil {
		return fmt.Errorf("check for an effective administrator: %w", err)
	}
	if accounts > 0 && effective == 0 {
		l.Warn("vos-core: no effective administrator; run `vos-core recover`, then cancel the leaving date or give admin to another account")
	}
	return nil
}

// newHandler builds the HTTP surface of vos-core. Member, role and account
// API ask the roles of the signed-in account. Every request first gets its
// client address (see clientaddr). back is the surface of the back
// channel: the allowlist of what modules reach under manifest.CoreURL,
// with the same handlers (backchannel.go).
func newHandler(c *core) (h, back http.Handler, err error) {
	authz := roles.NewAuthorizer(c.auth, c.roles)
	membersAPI, err := members.NewHandler(c.members, authz)
	if err != nil {
		return nil, nil, err
	}
	rolesAPI, err := roles.NewHandler(c.roles, authz)
	if err != nil {
		return nil, nil, err
	}
	roleTemplatesAPI, err := roles.NewTemplatesHandler(c.roles, authz)
	if err != nil {
		return nil, nil, err
	}
	accountsAPI, err := auth.NewAccountsHandler(c.auth, authz)
	if err != nil {
		return nil, nil, err
	}
	clubAPI, err := club.NewHandler(c.club, authz)
	if err != nil {
		return nil, nil, err
	}
	mailAPI, err := mail.NewHandler(c.mail, authz)
	if err != nil {
		return nil, nil, err
	}
	aiAPI, err := ai.NewHandler(c.ai, authz)
	if err != nil {
		return nil, nil, err
	}
	domainOpts := setupdomain.Options{
		PublicURL: c.publicURL, TLS: c.tlsMode,
		Status: func(ctx context.Context) ([]certs.HostStatus, error) { return certs.Status(ctx, c.st) },
	}
	if c.certMgr != nil {
		domainOpts.Checker = c.certMgr
	}
	domainAPI, err := setupdomain.NewHandler(domainOpts, authz)
	if err != nil {
		return nil, nil, err
	}
	topbarAPI, err := topbar.NewHandler(topbar.Options{
		CoreURL: c.publicURL, AdminURL: strings.TrimSuffix(c.publicURL, "/") + AdminPath,
		Current:    c.mods.bar,
		Identifier: c.auth.GuestIdentifier(), Accounts: topbarAccounts{c.auth}, Rights: c.roles,
	})
	if err != nil {
		return nil, nil, err
	}
	meRightsAPI, err := roles.NewMeHandler(c.roles, c.auth)
	if err != nil {
		return nil, nil, err
	}
	topbarAPI.Register(newNotifyCounter(c.notify, c.publicURL))
	deskAPI, err := newDesk(c)
	if err != nil {
		return nil, nil, err
	}
	notifyAPI, err := notify.NewHandler(c.notify, c.auth)
	if err != nil {
		return nil, nil, err
	}
	moduleNotifyAPI, err := notify.NewModuleHandler(c.notify, c.oidc)
	if err != nil {
		return nil, nil, err
	}
	oidcAPI := c.oidc.Handler()
	calendarAPIs, moduleCalendarAPI, err := wireCalendar(c, deskAPI)
	if err != nil {
		return nil, nil, err
	}
	inboxAPIs, moduleInboxAPI, err := wireInbox(c, authz, deskAPI, topbarAPI)
	if err != nil {
		return nil, nil, err
	}
	pushAPIs, err := wirePush(c)
	if err != nil {
		return nil, nil, err
	}
	clubExportAPIs, err := wireClubExport(c, authz)
	if err != nil {
		return nil, nil, err
	}
	clubImportAPIs, err := wireClubImport(c, authz)
	if err != nil {
		return nil, nil, err
	}
	departmentsAPIs, err := wireDepartments(c.departments, authz)
	if err != nil {
		return nil, nil, err
	}
	groupsAPIs, err := wireGroups(c.groups, authz)
	if err != nil {
		return nil, nil, err
	}
	broadcastAPIs, err := wireBroadcast(c.broadcast, authz, c.auth)
	if err != nil {
		return nil, nil, err
	}
	guestsAPIs, err := guestsAPI(c, authz)
	if err != nil {
		return nil, nil, err
	}
	// The own access report is on the guest allowlist (auth.GuestRoutes).
	exportsAPI, err := dataexport.NewHandler(c.exports, c.auth.GuestIdentifier(), authz)
	if err != nil {
		return nil, nil, err
	}
	erasuresAPI, err := erasure.NewHandler(c.erasure, authz)
	if err != nil {
		return nil, nil, err
	}
	recordsAPI, err := ropa.NewHandler(c.records, authz, c.audit)
	if err != nil {
		return nil, nil, err
	}
	controllerAPI, err := ropa.NewControllerHandler(c.controller, authz, slog.Default())
	if err != nil {
		return nil, nil, err
	}
	if c.terminal, err = newTerminal(c, authz); err != nil {
		return nil, nil, err
	}
	modulesAPI, err := newModulesAPI(c, authz)
	if err != nil {
		return nil, nil, err
	}
	c.modulesAPI = modulesAPI
	transportAPI, err := newTransportAPI(c, authz)
	if err != nil {
		return nil, nil, err
	}
	healthAPIs, err := wireSysHealth(c, authz)
	if err != nil {
		return nil, nil, err
	}
	backupAPI, err := newBackupAPI(c, authz)
	if err != nil {
		return nil, nil, err
	}
	restoreAPI, err := newBackupRestoreAPI(c, authz)
	if err != nil {
		return nil, nil, err
	}
	// The shell asks for start, stop, backup and a transport; the browser
	// confirms them and the modules or the transport API runs them.
	c.terminal.SetRunner(confirmedRunner(modulesAPI, transportAPI))
	moduleTilesAPI := newTiles(c, deskAPI)
	addressAPI := newAddressDir(c)
	moduleCountersAPI := newCounters(c, topbarAPI)
	back = newBackHandler(backRoutes{oidc: oidcAPI, notify: moduleNotifyAPI, tiles: moduleTilesAPI, calendar: moduleCalendarAPI, inbox: moduleInboxAPI,
		counters: moduleCountersAPI, members: newMemberDir(c), roles: newRoleDir(c), helpers: newHelperDir(c),
		structure: newStructDir(c), addresses: addressAPI, mail: newModmailAPI(c), ledger: newLedgerFwd(c), club: newClubModule(c)})
	// The ingress wraps the core handler, so the security headers of the
	// core UI never land on module answers. RotateCookies lets a device
	// session hand out its new token with any answer of the core.
	h = c.clients.Middleware(c.ingress.Wrap(c.auth.RotateCookies(server.NewHandler(version.Version, append([]server.Option{
		server.WithAPI(members.Prefix, membersAPI),
		server.WithAPI(roles.Prefix, rolesAPI),
		server.WithAPI(roles.TemplatesPrefix, roleTemplatesAPI),
		server.WithAPI(roles.MeRightsPath, meRightsAPI),
		server.WithAPI(auth.Prefix, auth.NewHandler(c.auth)),
		server.WithAPI(auth.LanguagePath, auth.NewLanguageHandler(c.auth)),
		server.WithAPI(auth.AccountsPrefix, accountsAPI),
		server.WithAPI(club.Prefix, clubAPI),
		server.WithAPI(mail.Prefix, mailAPI),
		server.WithAPI(ai.Prefix, aiAPI),
		server.WithAPI(setupdomain.Prefix, domainAPI),
		server.WithAPI(modules.Prefix, modulesAPI),
		// Only to answer 404 instead of the 405 of the UI to a POST: the
		// handler serves modules over the back channel alone.
		server.WithAPI(addressdir.Path, addressAPI),
		server.WithAPI(transport.Prefix, transportAPI),
		server.WithAPI(backupstatus.Prefix, backupAPI),
		server.WithAPI(backuprestore.Prefix, restoreAPI),
		server.WithAPI(dataexport.Prefix, exportsAPI),
		server.WithAPI(erasure.Prefix, erasuresAPI),
		server.WithAPI(ropa.Prefix, recordsAPI),
		server.WithAPI(ropa.ControllerPrefix, controllerAPI),
		server.WithAPI(topbar.Prefix, topbarAPI),
		server.WithAPI(desk.Prefix, deskAPI),
		server.WithAPI(notify.Prefix, notifyAPI),
		server.WithAPI(notify.ModulePath, moduleNotifyAPI),
		server.WithAPI(tiles.ModulePath, moduleTilesAPI),
		server.WithAPI(counters.ModulePath, moduleCountersAPI),
		server.WithAPI(oidc.Prefix, oidcAPI),
		server.WithAPI(oidc.DiscoveryPath, oidcAPI),
		server.WithAPI(hilfe.Prefix, hilfe.Handler()),
		server.WithAPI(terminal.Path, c.terminal),
		server.WithCanonicalHost(c.publicURL, c.clients.TrustedPeer),
	}, slices.Concat(calendarAPIs, inboxAPIs, pushAPIs, clubExportAPIs, clubImportAPIs, departmentsAPIs, groupsAPIs, broadcastAPIs, guestsAPIs, wireStand(c, authz), mcpAPIs(c.mcp), healthAPIs)...)...))))
	c.terminal.SetCoreHandler(h)
	return h, back, nil
}

// setupCodeLogger is where the one-time setup code and the missing admin
// warning go. It logs warnings whatever log_level says: without them
// nobody can set up or manage the core.
func setupCodeLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

// purgeJob is one retention task of the daily purge.
type purgeJob struct {
	name string
	run  func(ctx context.Context) error
}

// purgeJobs lists what the daily purge does: lock the accounts of members
// who left, erase members past their retention, then expired sessions,
// recovery tokens and invitations and the accounts of erased members (in
// the same run as their member), expired OIDC codes and tokens, and audit
// entries past their retention, notifications and their idempotency
// keys past theirs, calendar events past theirs or of removed modules,
// tile data past its end, inbox documents and events past their
// retain_until with the PDFs nobody names any more, and counters of the
// top bar past their end.
func purgeJobs(m *members.Service, a *auth.Service, l *audit.Log, o *oidc.Provider, n *notify.Service, cal *calendar.Service, ib *inbox.Service, st *store.Store) []purgeJob {
	return []purgeJob{
		{"accounts of members who left", func(ctx context.Context) error { _, err := a.LockLeftMembers(ctx); return err }},
		{"members", func(ctx context.Context) error { _, err := m.PurgeExpired(ctx); return err }},
		{"sessions, recovery tokens, invitations and accounts of erased members", func(ctx context.Context) error { _, err := a.PurgeExpired(ctx); return err }},
		{"oidc codes and tokens", func(ctx context.Context) error { _, err := o.PurgeExpired(ctx); return err }},
		{"audit log", func(ctx context.Context) error { _, err := l.Purge(ctx); return err }},
		{"notifications", func(ctx context.Context) error { _, err := n.Purge(ctx); return err }},
		{"calendar", func(ctx context.Context) error { _, err := cal.Purge(ctx); return err }},
		{"tile data", func(ctx context.Context) error { _, err := tiles.Purge(ctx, st, time.Now()); return err }},
		{"inbox", func(ctx context.Context) error { _, err := ib.Purge(ctx); return err }},
		{"counters", func(ctx context.Context) error { _, err := counters.Purge(ctx, st, time.Now()); return err }},
	}
}

// purgeLoop runs all jobs at once and then every interval until ctx ends.
// A failed job is logged and retried with the next tick; the others run
// anyway.
func purgeLoop(ctx context.Context, interval time.Duration, jobs []purgeJob) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		for _, j := range jobs {
			if err := j.run(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "purge failed", "job", j.name, "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// logStartup writes the startup lines to l. The warnings come before setLevel
// applies the configured log_level, so they appear even with log_level=error:
// a core reachable from the network or a mistyped VOS_ variable must never go
// unnoticed. The configuration summary follows the configured level.
func logStartup(l *slog.Logger, setLevel func(slog.Level), cfg config.Config) {
	if cfg.TLS != config.TLSACME && !cfg.LoopbackOnly() {
		l.Warn("vos-core is reachable from the network; securing it (TLS via reverse proxy, firewall, access restrictions) is the administrator's responsibility", "addr", cfg.Addr)
	}
	if cfg.DevRelayPorts != 0 {
		logDevRelay(l, cfg.DevRelayPorts)
	}
	if len(cfg.UnknownEnv) > 0 {
		// Names only: values could be anything and must not end up in logs.
		l.Warn("unknown VOS_ environment variables, not used by vos-core", "names", cfg.UnknownEnv)
	}
	setLevel(cfg.SlogLevel())
	file := cfg.File
	if file == "" {
		file = "none"
	}
	if cfg.TLS == config.TLSACME {
		// addr is not used then; with tls "off" the line stays as it was.
		l.Info("vos-core configuration", "tls", cfg.TLS, "tls_http_addr", cfg.TLSHTTPAddr, "tls_https_addr", cfg.TLSHTTPSAddr, "acme_directory_url", cfg.ACMEDirectoryURL,
			"data_dir", cfg.DataDir, "log_level", cfg.LogLevel, "member_retention_years", cfg.MemberRetentionYears, "public_url", cfg.PublicURL,
			"trusted_proxies", cfg.TrustedProxies, "supervisor_socket", cfg.SupervisorSocket, "config_file", file)
		return
	}
	l.Info("vos-core configuration", "addr", cfg.Addr, "data_dir", cfg.DataDir, "log_level", cfg.LogLevel,
		"member_retention_years", cfg.MemberRetentionYears, "public_url", cfg.PublicURL, "trusted_proxies", cfg.TrustedProxies,
		"supervisor_socket", cfg.SupervisorSocket, "config_file", file)
}

// printConfigErrors writes one line per problem so operators can fix all of them in one pass.
func printConfigErrors(w io.Writer, err error) {
	fmt.Fprintln(w, "vos-core: invalid configuration:")
	for _, e := range flatten(err) {
		fmt.Fprintf(w, "  - %v\n", e)
	}
}

// flatten expands errors.Join trees into their leaves.
func flatten(err error) []error {
	if err == nil {
		return nil
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var out []error
	for _, e := range joined.Unwrap() {
		out = append(out, flatten(e)...)
	}
	return out
}
