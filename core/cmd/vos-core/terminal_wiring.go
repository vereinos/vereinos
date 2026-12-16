package main

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

// terminalStopSlack is added to the cleanup budget of a terminal at
// shutdown, for the goroutines of the session and the log.
const terminalStopSlack = 5 * time.Second

// terminalStopWait bounds the wait for the terminals at shutdown: each one
// deletes its container, writes its end and sends the end message
// (Manager.CleanupBudget); they clean up side by side.
func terminalStopWait(m *terminal.Manager) time.Duration {
	return m.CleanupBudget() + terminalStopSlack
}

// newTerminal builds the web terminal (GET /api/v1/terminal). Without
// supervisor_socket every start answers 503 supervisor_off.
func newTerminal(c *core, authz access.Authorizer) (*terminal.Manager, error) {
	opts := terminal.Options{
		Origin:     c.auth.Origin(),
		Authorizer: authz,
		Sessions:   c.auth,
		Rights:     c.roles,
		Audit:      c.audit,
		Limits:     c.terminalLimits,
	}
	if c.supervisorSocket != "" {
		opts.Supervisor = terminal.NewClient(c.supervisorSocket)
		opts.Dir = filepath.Dir(c.supervisorSocket)
		opts.NewServer = func(h http.Handler) *http.Server { return newServer("", h) }
	}
	return terminal.NewManager(opts)
}

// stopTerminals ends every terminal and waits until each has cleaned up,
// so the audit log gets terminal.ended before the store closes.
func stopTerminals(m *terminal.Manager) {
	m.Shutdown()
	ctx, cancel := context.WithTimeout(context.Background(), terminalStopWait(m))
	defer cancel()
	if err := m.Wait(ctx); err != nil {
		slog.Warn("vos-core: terminals did not end in time at shutdown", "err", err)
	}
}
