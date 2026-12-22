// Package modules shows the modules of the club with their state and
// resource usage (GET /api/v1/modules). The state comes from
// vos-supervisor serve over a unix socket; the core never talks to Docker
// and does not import the supervisor package. Answers of the supervisor
// are not trusted: size, time and every value are checked
// (docs/supervisor.md, "Schnittstelle für den Kern").
package modules

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"regexp"
	"time"
	"unicode"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/manifest"
)

// Limits of a call to the supervisor.
const (
	// Timeout bounds the whole call, connecting included.
	Timeout = 3 * time.Second
	// SlowTimeout bounds ModulesSlow: longer than one collection of the
	// supervisor, which asks docker stats and takes up to 12 seconds.
	SlowTimeout = 15 * time.Second
	// MaxAnswer is the largest answer the core reads.
	MaxAnswer = 256 << 10
)

// modulesURL is the endpoint of vos-supervisor serve; the host is not
// used, the transport always dials the socket.
const modulesURL = "http://supervisor/v1/modules"

// Container states and health values vos-supervisor reports.
var (
	containerStates = map[string]bool{
		"created": true, "running": true, "paused": true, "restarting": true, "removing": true,
		"exited": true, "dead": true, "not created": true, "unknown": true,
	}
	healthStates = map[string]bool{"": true, "healthy": true, "unhealthy": true, "starting": true}
	versionRe    = regexp.MustCompile(`^\d{4}\.\d{1,2}\.\d+$`)
	digestRe     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	langRe       = regexp.MustCompile(`^[a-z]{2}$`)
)

// Bounds of the values the core accepts.
const (
	maxNames      = 8
	maxNameLen    = 100
	maxMemoryMB   = 1 << 20
	maxCPU        = 1024
	maxCPUPercent = 100 * maxCPU
)

// Status is one installed module as the supervisor reports it, checked.
type Status struct {
	ID      string
	Name    map[string]string
	Version string
	// Digest is the digest of the module's image ("sha256:…"), "" when
	// the supervisor does not know it.
	Digest string
	// Publisher is the publisher the supervisor binds the module to,
	// "vereinos" also for a module installed by hand; "" from an older
	// supervisor, which counts as vereinos.
	Publisher string
	// Origin is OriginCatalog, OriginManual, OriginUnverified or "" for a
	// module whose origin the supervisor did not store, also from an older
	// supervisor. An unknown one counts as OriginUnverified.
	Origin      string
	InstalledAt time.Time
	// Database is "postgres" for a module with its own db service.
	Database string
	// State and Health are those of the module's container, DBState and
	// DBHealth those of its db container ("" without one).
	State, Health, DBState, DBHealth string
	MemoryLimitMB                    int64
	CPULimit                         float64
	// MemoryUsedBytes and CPUPercent are nil when unknown. CPUPercent is
	// relative to one CPU core.
	MemoryUsedBytes *int64
	CPUPercent      *float64
	// Update is the phase of an unfinished update: "", "updating" or
	// "restore_pending". An unknown phase counts as "updating".
	Update string
	// Rollback is the way back to the version before the last update,
	// nil without one.
	Rollback *Rollback
}

// Kinds of Rollback.
const (
	RollbackInterrupted = "interrupted"
	RollbackCompleted   = "completed"
)

// Rollback is the way back of a module as the supervisor reports it,
// checked: an interrupted update, or a completed one until Until. Version
// is the version it goes back to; with WithData the data of the module
// goes back to Since, when the update began. Until is zero for an
// interrupted one.
type Rollback struct {
	Kind     string
	Version  string
	WithData bool
	Since    time.Time
	Until    time.Time
}

// Phases of an unfinished update (Status.Update).
const (
	UpdateNone           = ""
	UpdateRunning        = "updating"
	UpdateRestorePending = "restore_pending"
)

// updatePhase returns the phase the core shows for the supervisor's u:
// one it does not know blocks like an unfinished update.
func updatePhase(u string) string {
	switch u {
	case UpdateNone, UpdateRestorePending:
		return u
	}
	return UpdateRunning
}

// Client asks vos-supervisor serve over its unix socket.
type Client struct {
	hc  *http.Client
	log *slog.Logger
}

// NewClient returns a client for the socket at path; logger nil means
// slog.Default().
func NewClient(path string, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	dialer := &net.Dialer{Timeout: Timeout}
	tr := &http.Transport{
		// Never a proxy from the environment: the socket is local.
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", path)
		},
		MaxIdleConns:           1,
		IdleConnTimeout:        30 * time.Second,
		ResponseHeaderTimeout:  SlowTimeout,
		MaxResponseHeaderBytes: 16 << 10,
	}
	return &Client{
		hc: &http.Client{
			Transport: tr,
			// Every call sets its own, shorter or equal limit.
			Timeout:       SlowTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		log: logger,
	}
}

// Errors of Modules; the messages hold nothing from the answer.
var (
	ErrUnreachable = errors.New("modules: the supervisor did not answer")
	ErrStatus      = errors.New("modules: the supervisor answered with an error status")
	ErrTooLarge    = fmt.Errorf("modules: the answer of the supervisor is larger than %d bytes", MaxAnswer)
	ErrInvalid     = errors.New("modules: the answer of the supervisor is not the expected JSON")
)

// Modules returns the installed modules. Entries that fail a check are
// left out and logged with their ID (if valid) and the kind of problem.
func (c *Client) Modules(ctx context.Context) ([]Status, error) {
	return c.modules(ctx, Timeout)
}

// ModulesSlow is Modules for background work nobody waits for: it gives a
// slow server SlowTimeout.
func (c *Client) ModulesSlow(ctx context.Context) ([]Status, error) {
	return c.modules(ctx, SlowTimeout)
}

func (c *Client) modules(ctx context.Context, limit time.Duration) ([]Status, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modulesURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w %d", ErrStatus, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxAnswer+1))
	if err != nil {
		return nil, fmt.Errorf("%w: reading the answer failed", ErrUnreachable)
	}
	if len(body) > MaxAnswer {
		return nil, ErrTooLarge
	}
	return c.parse(body)
}

// wireModule is one entry of the supervisor's answer. Unknown fields are
// ignored, so the supervisor may add some.
type wireModule struct {
	ID          string            `json:"id"`
	Name        map[string]string `json:"name"`
	Version     string            `json:"version"`
	Digest      string            `json:"digest"`
	Publisher   string            `json:"publisher"`
	Origin      string            `json:"origin"`
	InstalledAt time.Time         `json:"installed_at"`
	Database    string            `json:"database"`
	State       string            `json:"state"`
	Health      string            `json:"health"`
	DBState     string            `json:"db_state"`
	DBHealth    string            `json:"db_health"`
	Resources   *struct {
		MemoryLimitMB   int64    `json:"memory_limit_mb"`
		CPULimit        float64  `json:"cpu_limit"`
		MemoryUsedBytes *int64   `json:"memory_used_bytes"`
		CPUPercent      *float64 `json:"cpu_percent"`
	} `json:"resources"`
	Update   string        `json:"update"`
	Rollback *wireRollback `json:"rollback"`
}

type wireRollback struct {
	Kind     string `json:"kind"`
	Version  string `json:"version"`
	WithData bool   `json:"with_data"`
	Since    string `json:"since"`
	Until    string `json:"until"`
}

// rollback returns the checked way back, ok false if it is malformed.
func (w *wireRollback) rollback() (*Rollback, bool) {
	if w == nil {
		return nil, true
	}
	r := &Rollback{Kind: w.Kind, Version: w.Version, WithData: w.WithData}
	var err error
	if r.Since, err = time.Parse(time.RFC3339, w.Since); err != nil || !versionRe.MatchString(w.Version) {
		return nil, false
	}
	switch w.Kind {
	case RollbackInterrupted:
		if w.Until != "" {
			return nil, false
		}
	case RollbackCompleted:
		if r.Until, err = time.Parse(time.RFC3339, w.Until); err != nil || !r.Until.After(r.Since) {
			return nil, false
		}
	default:
		return nil, false
	}
	return r, true
}

func (c *Client) parse(body []byte) ([]Status, error) {
	var top struct {
		Modules *[]json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Modules == nil {
		return nil, ErrInvalid
	}
	out := []Status{}
	seen := map[string]bool{}
	for _, raw := range *top.Modules {
		var w wireModule
		if err := json.Unmarshal(raw, &w); err != nil {
			// The ID only if it is one; never the raw entry.
			var id struct{ ID string }
			_ = json.Unmarshal(raw, &id)
			c.drop(id.ID, "malformed")
			continue
		}
		if problem := check(w); problem != "" {
			c.drop(w.ID, problem)
			continue
		}
		if seen[w.ID] {
			c.drop(w.ID, "duplicate")
			continue
		}
		seen[w.ID] = true
		// A way back that fails its check is left out, not the module.
		rb, ok := w.Rollback.rollback()
		if !ok || rb != nil && rb.Version == w.Version {
			c.log.Warn("modules: left out the way back of an entry of the supervisor's answer", "module", w.ID)
			rb = nil
		}
		r := w.Resources
		out = append(out, Status{
			ID: w.ID, Name: w.Name, Version: w.Version, Digest: w.Digest, Publisher: cmp.Or(w.Publisher, PublisherVereinOS), Origin: storedOrigin(w.Origin), InstalledAt: w.InstalledAt, Database: w.Database,
			State: w.State, Health: w.Health, DBState: w.DBState, DBHealth: w.DBHealth,
			MemoryLimitMB: r.MemoryLimitMB, CPULimit: r.CPULimit, MemoryUsedBytes: r.MemoryUsedBytes, CPUPercent: r.CPUPercent,
			Update: updatePhase(w.Update), Rollback: rb,
		})
	}
	return out, nil
}

func (c *Client) drop(id, problem string) {
	if !manifest.ValidID(id) {
		id = ""
	}
	c.log.Warn("modules: left out an entry of the supervisor's answer", "module", id, "problem", problem)
}

// check returns the kind of problem of w, or "" if it may be shown.
func check(w wireModule) string {
	switch {
	case !manifest.ValidID(w.ID):
		return "id"
	case !versionRe.MatchString(w.Version):
		return "version"
	case w.Digest != "" && !digestRe.MatchString(w.Digest):
		return "digest"
	case w.Publisher != "" && !validPublisher(w.Publisher):
		return "publisher"
	case !validNames(w.Name):
		return "name"
	case w.Database != "" && w.Database != "postgres":
		return "database"
	case !containerStates[w.State] || !healthStates[w.Health]:
		return "state"
	case w.Database == "postgres" && !containerStates[w.DBState],
		w.Database == "" && w.DBState != "",
		!healthStates[w.DBHealth]:
		return "db_state"
	case w.Resources == nil:
		return "resources"
	}

	r := w.Resources
	switch {
	case r.MemoryLimitMB < 0 || r.MemoryLimitMB > maxMemoryMB,
		!inRange(r.CPULimit, maxCPU),
		r.MemoryUsedBytes != nil && *r.MemoryUsedBytes < 0,
		r.CPUPercent != nil && !inRange(*r.CPUPercent, maxCPUPercent):
		return "resources"
	}
	return ""
}

func inRange(f, limit float64) bool {
	return !math.IsNaN(f) && f >= 0 && f <= limit
}

// validNames accepts up to maxNames names, each under a two-letter
// language code, with 1 to maxNameLen characters and no control
// characters. No names at all is fine.
func validNames(names map[string]string) bool {
	if len(names) > maxNames {
		return false
	}
	for lang, n := range names {
		if !langRe.MatchString(lang) || n == "" || !utf8.ValidString(n) || utf8.RuneCountInString(n) > maxNameLen {
			return false
		}
		for _, r := range n {
			if unicode.IsControl(r) {
				return false
			}
		}
	}
	return true
}
