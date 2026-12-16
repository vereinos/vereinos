// Command vos-chat is the chat module of VereinOS: sign-in through the
// core, direct and group conversations, messages with files over a JSON
// API and Server-Sent Events, notifications and the unread counter of the
// top bar through the core, the web UI, the mandatory endpoints /vos/*
// and the retention.
// Configuration comes from the environment (modules/chat/README.md).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/api"
	"github.com/vereinos/vereinos/modules/chat/internal/config"
	"github.com/vereinos/vereinos/modules/chat/internal/counter"
	"github.com/vereinos/vereinos/modules/chat/internal/directory"
	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/files"
	"github.com/vereinos/vereinos/modules/chat/internal/login"
	"github.com/vereinos/vereinos/modules/chat/internal/notify"
	"github.com/vereinos/vereinos/modules/chat/internal/reconcile"
	"github.com/vereinos/vereinos/modules/chat/internal/retention"
	"github.com/vereinos/vereinos/modules/chat/internal/roles"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
	"github.com/vereinos/vereinos/modules/chat/internal/vos"
	"github.com/vereinos/vereinos/modules/chat/internal/webui"
	"github.com/vereinos/vereinos/sdk/vosauth"
)

// shutdownTimeout bounds the shutdown after SIGTERM; Docker kills after 10 s.
const shutdownTimeout = 8 * time.Second

// Loads of the JWKS and the discovery document of the core: a failed one
// is retried after keysRetry (the core may just be starting, and a minute
// without any key would be long), each takes at most keysTimeout.
const (
	keysRetry   = 5 * time.Second
	keysTimeout = 5 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(2)
	}
	if err := run(ctx, cfg, options{}); err != nil {
		slog.Error("vos-chat stopped", "err", err)
		os.Exit(1)
	}
}

// options are seams for tests; zero values are production behaviour.
type options struct {
	now            func() time.Time
	streamDuration time.Duration
	client         *http.Client
	listener       net.Listener
	ui             http.Handler    // nil: the embedded build
	notifyBackoff  []time.Duration // nil: notify.DefaultBackoff
	counterTick    time.Duration   // 0: counter.Interval
}

// app is the wired module.
type app struct {
	handler http.Handler
	store   *store.Store
	hub     *events.Hub
	files   *files.Dir
	notify  *notify.Sender    // nil without sign-in
	counter *counter.Reporter // nil without sign-in
	// reconcile keeps groups in step with the core; nil without sign-in.
	reconcile *reconcile.Reconciler
	roles     *roles.Directory // nil without sign-in
}

// close drops the queued notifications and counters and closes the
// database.
func (a *app) close() error {
	a.notify.Close()
	a.counter.Close()
	return a.store.Close()
}

func newApp(ctx context.Context, cfg config.Config, o options) (*app, error) {
	if o.now == nil {
		o.now = time.Now
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, store.FileName))
	if err != nil {
		return nil, err
	}
	dir, err := files.Open(cfg.DataDir)
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	hub := events.NewHub(events.Options{StreamDuration: o.streamDuration, Now: o.now})
	// Without VOS_CORE_URL there are no keys, and /vos/* refuses every call.
	var keys vosauth.Keys
	var issuer *vosauth.Issuer
	if cfg.CoreURL != "" {
		keys = vosauth.NewCacheWith(cfg.CoreURL+"/oidc/jwks", o.client, vosauth.CacheOptions{
			Now: o.now, Refetch: vosauth.RefetchInterval, RetryAfterError: keysRetry, Timeout: keysTimeout,
			OnError: func(err error) { slog.Warn("loading the JWKS of the core failed", "err", err) },
		})
		issuer = vosauth.NewIssuer(cfg.CoreURL+"/.well-known/openid-configuration", o.client, vosauth.IssuerOptions{
			Now: o.now, Static: cfg.Issuer, RetryAfterError: keysRetry, Timeout: keysTimeout,
		})
	}

	a := &app{store: st, hub: hub, files: dir}
	if cfg.SignIn() {
		a.counter = counter.New(counter.Options{
			CoreURL: cfg.CoreURL, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Store: st, Client: o.client, Now: o.now,
			Interval: o.counterTick,
		})
	}
	vh := &vos.Handler{Store: st, Hub: hub, Keys: keys, Issuer: issuer, ModuleID: cfg.ModuleID, Files: dir, Now: o.now, RetentionDays: cfg.RetentionDays, Counter: a.counter}
	var people *directory.Directory
	var held *roles.Directory
	if cfg.SignIn() {
		people = directory.New(directory.Options{
			CoreURL: cfg.CoreURL, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Client: o.client, Now: o.now,
		})
		held = roles.New(roles.Options{
			CoreURL: cfg.CoreURL, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Client: o.client, Now: o.now,
		})
		vh.Directory, vh.Roles = people, held
		a.roles = held
	}
	mux := http.NewServeMux()
	vh.Register(mux)
	if cfg.SignIn() {
		lg := login.New(login.Settings{
			ModuleURL: cfg.ModuleURL, Issuer: cfg.Issuer, ClientID: cfg.ClientID,
			ClientSecret: cfg.ClientSecret, CoreURL: cfg.CoreURL,
		}, st, keys, o.client, o.now)
		lg.Register(mux)
		a.notify = notify.New(notify.Options{
			CoreURL: cfg.CoreURL, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Client: o.client, Now: o.now,
			Backoff: o.notifyBackoff,
		})
		api.New(st, hub, lg, api.Options{
			ModuleURL: cfg.ModuleURL, CoreURL: cfg.Issuer, Directory: people, Roles: held, Now: o.now,
			Files: dir, MaxFileBytes: cfg.MaxFileBytes, QuotaBytes: cfg.QuotaBytes, Notify: a.notify, Counter: a.counter,
		}).Register(mux)
		a.reconcile = reconcile.New(reconcile.Options{
			Store: st, Hub: hub, Files: dir, People: people, Roles: held, Counter: a.counter, Now: o.now,
		})
		ui := o.ui
		if ui == nil {
			ui = webui.Handler()
		}
		// Every other path: the UI, which answers 404 for what is not its.
		mux.Handle("/", ui)
	} else {
		notConfigured := func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusServiceUnavailable, "sign_in_not_configured")
		}
		for _, p := range []string{"/login", "/callback", "/logout", "/{$}", "/api/"} {
			mux.HandleFunc(p, notConfigured)
		}
		mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "not_found") })
	}
	a.handler = mux
	return a, nil
}

func run(ctx context.Context, cfg config.Config, o options) error {
	if o.now == nil {
		o.now = time.Now
	}
	a, err := newApp(ctx, cfg, o)
	if err != nil {
		return err
	}
	defer a.close()
	if !cfg.SignIn() {
		slog.Warn("sign-in is not configured: only /vos/* answers")
	}
	if cfg.CoreURL == "" {
		slog.Warn("VOS_CORE_URL is missing: call tokens cannot be checked, /vos/* refuses every call")
	}

	srv := &http.Server{
		Handler:           a.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}
	srv.RegisterOnShutdown(a.hub.Close)

	ln := o.listener
	if ln == nil {
		if ln, err = net.Listen("tcp", cfg.Addr); err != nil {
			return fmt.Errorf("listen: %w", err)
		}
	}
	wctx, stopWorkers := context.WithCancel(ctx)
	retentionDone := make(chan struct{})
	go func() {
		defer close(retentionDone)
		retention.Run(wctx, a.store, a.hub, a.files, cfg.RetentionDays, o.now, a.counter.Full)
	}()

	reconcileDone := make(chan struct{})
	go func() {
		defer close(reconcileDone)
		if a.reconcile != nil {
			a.reconcile.Run(wctx)
		}
	}()

	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	slog.Info("vos-chat listening", "addr", ln.Addr().String(), "sign_in", cfg.SignIn())

	select {
	case err = <-served:
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		err = srv.Shutdown(sctx)
		cancel()
		<-served
	}
	stopWorkers()
	<-retentionDone
	<-reconcileDone
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if err == nil {
		slog.Info("vos-chat stopped")
	}
	return err
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":"`+code+`"}`+"\n")
}
