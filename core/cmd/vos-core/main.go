// vos-core serves the core API and the administration UI.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

const (
	// exitConfig is the exit code for an invalid configuration (see docs/konfiguration.md).
	exitConfig = 2
	// exitRuntime is the exit code for runtime errors, e.g. the database cannot be opened.
	exitRuntime = 1

	purgeInterval = 24 * time.Hour
)

func main() {
	cfg, err := config.Load(os.Environ())
	if err != nil {
		printConfigErrors(os.Stderr, err)
		os.Exit(exitConfig)
	}
	logStartup(slog.Default(), func(l slog.Level) { slog.SetLogLoggerLevel(l) }, cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg)
	stop()
	if err != nil {
		slog.Error("vos-core stopped", "err", err)
		os.Exit(exitRuntime)
	}
}

// run opens the store, starts the purge loop and serves until ctx ends or
// the server fails. It returns after the server has shut down, the purge
// loop has ended and the store is closed.
func run(ctx context.Context, cfg config.Config) error {
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "core.db"))
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			slog.Error("vos-core: closing the database failed", "err", err)
		}
	}()
	svc, err := members.New(st, cfg.MemberRetentionYears)
	if err != nil {
		return err
	}
	handler, err := newHandler(cfg, st)
	if err != nil {
		return err
	}

	// Deferred in this order, so on return: cancel, wait for the purge loop,
	// then close the store.
	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	wg.Go(func() { purgeLoop(ctx, svc, purgeInterval) })

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	slog.Info("vos-core listening", "addr", cfg.Addr, "version", version.Version)
	err = srv.ListenAndServe()
	cancel()
	// ListenAndServe returns as soon as Shutdown starts; wait until open
	// requests are done before the store closes.
	<-shutdownDone
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHandler builds the HTTP surface of vos-core. Until login (#5) and
// roles (#4) exist, access.DenyAll refuses every member API request.
func newHandler(cfg config.Config, st *store.Store) (http.Handler, error) {
	svc, err := members.New(st, cfg.MemberRetentionYears)
	if err != nil {
		return nil, err
	}
	api, err := members.NewHandler(svc, access.DenyAll{})
	if err != nil {
		return nil, err
	}
	return server.NewHandler(version.Version, server.WithAPI(members.Prefix, api)), nil
}

type purger interface {
	PurgeExpired(ctx context.Context) (int, error)
}

// purgeLoop erases expired members at once and then every interval until
// ctx ends. A failed run is logged and retried with the next tick.
func purgeLoop(ctx context.Context, p purger, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if _, err := p.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "members purge failed", "err", err)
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
	if !cfg.LoopbackOnly() {
		l.Warn("vos-core is reachable from the network; securing it (TLS via reverse proxy, firewall, access restrictions) is the administrator's responsibility", "addr", cfg.Addr)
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
	l.Info("vos-core configuration", "addr", cfg.Addr, "data_dir", cfg.DataDir, "log_level", cfg.LogLevel,
		"member_retention_years", cfg.MemberRetentionYears, "config_file", file)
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
