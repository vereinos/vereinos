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
	"syscall"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

// exitConfig is the exit code for an invalid configuration (see docs/konfiguration.md).
const exitConfig = 2

func main() {
	cfg, err := config.Load(os.Environ())
	if err != nil {
		printConfigErrors(os.Stderr, err)
		os.Exit(exitConfig)
	}
	logStartup(slog.Default(), func(l slog.Level) { slog.SetLogLoggerLevel(l) }, cfg)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.NewHandler(version.Version),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	slog.Info("vos-core listening", "addr", cfg.Addr, "version", version.Version)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("vos-core stopped", "err", err)
		os.Exit(1)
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
	l.Info("vos-core configuration", "addr", cfg.Addr, "data_dir", cfg.DataDir, "log_level", cfg.LogLevel, "config_file", file)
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
