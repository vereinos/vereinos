// vos-core serves the core API and the administration UI.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

func main() {
	addr := os.Getenv("VOS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8300"
	}
	srv := &http.Server{
		Addr:              addr,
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

	slog.Info("vos-core listening", "addr", addr, "version", version.Version)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("vos-core stopped", "err", err)
		os.Exit(1)
	}
}
