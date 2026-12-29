package modules

import (
	"cmp"
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/certs"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/modsetup"
	"vereinos.org/vereinos/core/internal/routes"
	"vereinos.org/vereinos/core/internal/store"
)

// Prefix is where the API is mounted.
const Prefix = "/api/v1/modules"

// Connection to the supervisor, as the answer names it.
const (
	SupervisorOK          = "ok"
	SupervisorOff         = "off"
	SupervisorUnavailable = "unavailable"
)

// States of a module in the answer.
const (
	StateRunning  = "running"
	StateStarting = "starting"
	StateStopped  = "stopped"
	StateFailing  = "failing"
	StateUnknown  = "unknown"
)

// Supervisor tells the state of the installed modules, its catalog and
// its jobs, and starts jobs; *Client is one.
type Supervisor interface {
	Modules(ctx context.Context) ([]Status, error)
	// ModulesSlow is Modules with a longer limit, for background work.
	ModulesSlow(ctx context.Context) ([]Status, error)
	Catalog(ctx context.Context) ([]CatalogModule, error)
	// CatalogWithTooNew is Catalog with the entries left out because
	// they need a newer VereinOS.
	CatalogWithTooNew(ctx context.Context) ([]CatalogModule, []TooNewModule, error)
	// CatalogManifest returns the manifest of module id in the catalog,
	// checked, and its bytes (ManifestSHA256 is over them);
	// ErrNotInCatalog if it has none.
	CatalogManifest(ctx context.Context, id string) (*manifest.Manifest, []byte, error)
	// PreviousManifest returns the manifest of the version a rollback of
	// module id goes back to, checked, and its bytes; ErrNoRollback if
	// it has no way back.
	PreviousManifest(ctx context.Context, id string) (*manifest.Manifest, []byte, error)
	StartJob(ctx context.Context, in JobRequest) (Job, error)
	Jobs(ctx context.Context) ([]Job, error)
	// Backups returns the module backups, checked.
	Backups(ctx context.Context) ([]Backup, error)
}

// Provisioner sets up what the core keeps for a module it installs
// through the supervisor: address, OIDC client and upstream. vos-core
// implements it (modules_wiring.go).
type Provisioner interface {
	// Prepare makes the address of m if it has none and a new client
	// secret. It returns nil when the core sets up nothing for m (no
	// surface, or public_url without host name).
	Prepare(ctx context.Context, m *manifest.Manifest) (*SignIn, error)
	// Register stores client and upstream of m with s in one transaction,
	// recorded as by, and reloads the modules of the core.
	Register(ctx context.Context, by audit.Actor, m *manifest.Manifest, s SignIn) error
	// Abort deletes the address of module id if no client uses it, after
	// a job that did not start or a failed Register.
	Abort(ctx context.Context, id string) error
	// Unregister deletes the client of module id (with its upstream and
	// address) and its address if it had no client, recorded as by with
	// details, and reloads the modules of the core. A module without
	// client is no error.
	Unregister(ctx context.Context, by audit.Actor, id string, details map[string]string) error
	// UpdateManifest replaces the stored manifest of the client of m.ID
	// with m after a succeeded update, recorded as by, and reloads the
	// modules of the core; secret and redirect URIs stay. A module
	// without client is no error.
	UpdateManifest(ctx context.Context, by audit.Actor, m *manifest.Manifest) error
}

// Auditor records and reads entries of the audit log; *audit.Log is one.
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
	// AppendTx is Append in the transaction of the change it records.
	AppendTx(ctx context.Context, tx *sql.Tx, e audit.Entry) (int64, error)
	// List returns the matching records, newest first.
	List(ctx context.Context, f audit.Filter) ([]audit.Record, error)
}

// Registered is a module the core knows: an OIDC client.
type Registered struct {
	ID string
	// Name and Version come from its stored manifest; empty if that no
	// longer validates.
	Name    map[string]string
	Version string
	// Setup is provides.setup of its stored manifest; nil without a
	// valid one.
	Setup *manifest.Setup
	// Manifest is the stored manifest; nil without a valid one.
	Manifest *manifest.Manifest
	// TooNew: the stored manifest needs a newer VereinOS.
	TooNew bool
}

// Options configures NewHandler.
type Options struct {
	// Supervisor is nil when supervisor_socket is not set ("off").
	Supervisor Supervisor
	// Registered lists the modules registered in the core; required.
	Registered func(ctx context.Context) ([]Registered, error)
	// URLs returns the addresses the ingress serves modules under, by ID;
	// nil means none.
	URLs func() map[string]string
	// TLS is tls of the configuration (TLSACME or TLSOff). With TLSACME a
	// new module address waits for its certificate: GET
	// Prefix/{id}/address asks CertState, and the catalog says
	// address_wait.
	TLS string
	// CertState returns the certificate status of host (certs.HostState);
	// false if the core does not know the host yet. Nil counts every
	// address as ready.
	CertState func(ctx context.Context, host string) (certs.HostStatus, bool, error)
	// Provisioner sets up address, sign-in and upstream of the modules
	// the handler installs; nil means the core sets up nothing.
	Provisioner Provisioner
	// DataKey derives the data key of module id from core.key; install
	// and update of a module with "data_key": true send it to the
	// supervisor. Nil sends none.
	DataKey func(id string) ([]byte, error)
	// Disturbed reports whether the circuit breaker of a module is open;
	// nil means never.
	Disturbed func(id string) bool
	// SetupState returns the state of the setup wizard of a module with
	// provides.setup from the cache of the core (modsetup), without
	// waiting for the module; Rights tells whether the account holds
	// provides.setup.right. Without both the answer has no setup.
	SetupState func(id string) string
	Rights     access.RightChecker
	// Succeeded is told when an install or update this core started has
	// succeeded, so the core asks the module for the state of its setup
	// wizard again. Nil means nobody listens.
	Succeeded func(action, module string)
	// Audit records the jobs that install and remove modules; required.
	Audit Auditor
	// Purged is told once a remove with purge that this core started has
	// succeeded at finished: the data of module id is gone. finished is
	// never before the core took the job and dropped the route. Nil
	// means nobody listens.
	Purged func(ctx context.Context, id string, finished time.Time) error
	// Confirmations opens the confirmation in the browser for start, stop
	// and backup asked for in a web terminal; nil means none can be asked
	// for there.
	Confirmations Confirmations
	// Roles are the roles of the core. With them the catalog shows the
	// suggested roles of the modules (provides.role_hints) and POST
	// Prefix/{id}/role-hints takes them over; nil shows none.
	Roles RoleService
	// InstalledManifest returns the manifest the core stores for module
	// id (manifest.ParseInstalled), ErrNotInstalled for a module it has
	// not registered; POST Prefix/{id}/role-hints reads the suggested
	// roles from it. Nil means none is installed.
	InstalledManifest func(ctx context.Context, id string) (*manifest.Manifest, error)
	// BackupRecipients is the recipients file of the backups
	// (backup.DefaultRecipients). The overview tells whether the core,
	// which reads the same file for its own backup, can read it, so the
	// update dialog warns before the backup of an update fails. Empty
	// leaves backup_key out.
	BackupRecipients string
	// QueueReplays queues again, in tx, the erasures of members and
	// accounts recorded in the audit log since since (erasure_replays),
	// recorded as by about module/<id>; RunReplays carries out the queued
	// ones at once. A rollback that brought back the data of a module
	// from since calls both once it succeeded (updates.go). Nil queues
	// nothing.
	QueueReplays func(ctx context.Context, tx *sql.Tx, by audit.Actor, module string, since time.Time) error
	RunReplays   func(ctx context.Context) error
	// Reload builds the ingress again after a capability was allowed or
	// switched off; nil means it changes with the next reload.
	Reload func(ctx context.Context)
	// Published are the digests of the four modules of the old list of
	// names the project published (capability.ParsePublished). They settle
	// the origin of a module for which the supervisor stored none
	// (shownOrigin). nil: such a module is ShownUnknown.
	Published map[string]map[string]bool
	// Store keeps the updates the core started until they are settled
	// (updates.go); required.
	Store *store.Store
	// Publishers keeps the keys and catalogs of the publishers the
	// administration subscribes to (PublishersPath); nil, like a nil
	// Supervisor, answers 503 supervisor_off.
	Publishers PublisherSupervisor
	// Notifier tells Managers about a publisher added or removed; both
	// nil notify nobody.
	Notifier Notifier
	// Managers returns the accounts that hold access.ModulesManage.
	Managers func(ctx context.Context) ([]string, error)
	// CatalogRoots are the roots the fetch of a catalog trusts, nil for
	// those of the system; CatalogAllowLoopback lets it reach loopback.
	// Both only for tests against httptest.
	CatalogRoots         *x509.CertPool
	CatalogAllowLoopback bool
	// Now nil means time.Now; tests set a fake clock.
	Now func() time.Time
	// Logger nil means slog.Default().
	Logger *slog.Logger
}

// Handler serves the modules API (NewHandler).
type Handler struct {
	opts    Options
	auth    access.Authorizer
	log     *slog.Logger
	mux     *routes.Mux
	pending pendingJobs
	// updates serializes the settling of updates with the start of one,
	// so a row is never settled between its insert and its job ID.
	updates sync.Mutex
	// applyFailed holds, per module, the manifest_sha256 of the pending
	// update whose manifest could not be taken over and was logged as an
	// error: settling every poll of the jobs logs it only once. Guarded
	// by updates.
	applyFailed map[string]string
	// originsFailed: ReconcileOrigins logged that the supervisor does not
	// answer. Guarded by updates.
	originsFailed bool
	// replaying runs the queued erasures one at a time, outside updates
	// (replayErasures); replays waits for them in tests.
	replaying sync.Mutex
	replays   sync.WaitGroup
	// fetcher fetches the catalogs of publishers; fetchMu lets one fetch
	// run at a time.
	fetcher *catalogFetcher
	fetchMu sync.Mutex
	// fetchCalls holds the fetch started for a publisher and address that
	// has not ended yet, so asking again waits for it instead of queueing
	// another. Guarded by callsMu.
	fetchCalls map[string]*fetchCall
	callsMu    sync.Mutex
	// refreshed holds when refreshPublishers last started the fetch of a
	// publisher. Guarded by callsMu.
	refreshed map[string]time.Time
	// after and jitter are time.After and the random start of
	// RunCatalogFetch; tests replace them.
	after  func(time.Duration) <-chan time.Time
	jitter func() time.Duration
}

// NewHandler serves GET Prefix and GET BackupsPath for access.SystemRead
// or access.ModulesManage, which only read, and the catalog, the jobs of
// the supervisor and whether the address of a module is ready for
// access.ModulesManage (manage.go, actions.go, addresswait.go).
func NewHandler(opts Options, auth access.Authorizer) (*Handler, error) {
	if auth == nil {
		return nil, errors.New("modules: handler needs an authorizer")
	}
	if opts.Registered == nil {
		return nil, errors.New("modules: handler needs the registered modules")
	}
	if opts.Audit == nil {
		return nil, errors.New("modules: handler needs the audit log")
	}
	if opts.Store == nil {
		return nil, errors.New("modules: handler needs the store")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.URLs == nil {
		opts.URLs = func() map[string]string { return nil }
	}
	h := &Handler{opts: opts, auth: auth, log: cmp.Or(opts.Logger, slog.Default()), mux: routes.NewMux(), applyFailed: map[string]string{},
		fetcher: newCatalogFetcher(opts.CatalogRoots, opts.CatalogAllowLoopback), after: time.After, jitter: defaultJitter}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("GET "+BackupsPath, h.backups)
	h.mux.HandleFunc("GET "+CatalogPath, h.manage(false, h.catalog))
	h.mux.HandleFunc("GET "+JobsPath, h.readJobs)
	h.mux.HandleFunc("GET "+Prefix+"/{id}/address", h.manage(false, h.moduleAddress))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/install", h.manage(true, h.install))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/update", h.manage(true, h.update))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/remove", h.manage(true, h.remove))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/rollback", h.manage(true, h.rollback))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/role-hints", h.manage(true, h.roleHints))
	h.mux.HandleFunc("PUT "+Prefix+"/{id}/capabilities/{capability}", h.manage(true, h.setCapability))
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}/capabilities/{capability}", h.manage(true, h.deleteCapability))
	h.mux.HandleFunc("PUT "+Prefix+"/{id}/import-consents/{kind}", h.manage(true, h.setImportConsent))
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}/import-consents/{kind}", h.manage(true, h.deleteImportConsent))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/start", h.manage(false, h.moduleJob(ActionStart)))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/stop", h.manage(false, h.moduleJob(ActionStop)))
	h.mux.HandleFunc("POST "+BackupsPath, h.manage(false, h.backupJob))
	h.mux.HandleFunc("GET "+PublishersPath, h.manage(false, h.listPublishers))
	h.mux.HandleFunc("POST "+PublishersPath, h.managePublishers(h.addPublisher))
	h.mux.HandleFunc("DELETE "+PublishersPath+"/{publisher}", h.managePublishers(h.removePublisher))
	h.mux.HandleFunc("POST "+PublishersPath+"/{publisher}/fetch", h.manage(false, h.fetchPublisher))
	h.mux.HandleFunc("POST "+PublishersPath+"/refresh", h.manage(false, h.refreshPublishers))
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// States change; a cached answer would mislead.
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type resourcesJSON struct {
	MemoryLimitMB   int64    `json:"memory_limit_mb"`
	CPULimit        float64  `json:"cpu_limit"`
	MemoryUsedBytes *int64   `json:"memory_used_bytes"`
	CPUPercent      *float64 `json:"cpu_percent"`
}

type moduleJSON struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
	// Version is "" when unknown.
	Version string `json:"version"`
	// Managed says whether the supervisor runs the module; without it the
	// state is unknown and there are no resources.
	Managed     bool           `json:"managed"`
	InstalledAt *string        `json:"installed_at"`
	State       string         `json:"state"`
	SignIn      bool           `json:"sign_in"`
	URL         string         `json:"url,omitempty"`
	Disturbed   bool           `json:"disturbed"`
	Resources   *resourcesJSON `json:"resources"`
	// Update is the phase of an unfinished update ("", "updating",
	// "restore_pending"); always "" for a module the supervisor does not run.
	Update string `json:"update"`
	// Rollback is the way back to the version before the last update,
	// null without one or for a module the supervisor does not run.
	Rollback *rollbackJSON `json:"rollback"`
	// Setup is there for a module with provides.setup.
	Setup *setupJSON `json:"setup,omitempty"`
	// Publisher is the publisher the supervisor binds the module to; ""
	// for a module it does not run.
	Publisher string `json:"publisher"`
	// Origin is ShownProject, ShownPublisher, ShownManual or ShownUnknown:
	// what the pages may say about where the module comes from.
	Origin string `json:"origin"`
	// TooNew: the stored manifest needs a newer VereinOS.
	TooNew bool `json:"too_new"`
	// Capabilities are what the module asks for, has allowed and has
	// effective now (package capability).
	Capabilities capabilitiesJSON `json:"capabilities"`
	// OfflineHint says why offline is not effective although asked for:
	// "grace" while the grace period of the takeover runs (it still is),
	// "lapsed" after it without the takeover, "not_from_catalog" for one
	// of the four modules whose origin is not ShownProject and that the
	// takeover left out or that lost it since (ReconcileOrigins), unless
	// the administration switched it off; "" otherwise.
	OfflineHint string `json:"offline_hint"`
	// ImportConsents are the lists of provides.imports with a field of type
	// member and whether the administration allowed them pseudonyms.
	ImportConsents []importConsentJSON `json:"import_consents"`
}

type capabilitiesJSON struct {
	Requested []string `json:"requested"`
	Granted   []string `json:"granted"`
	Effective []string `json:"effective"`
}

// graceJSON is the grace period of the takeover while it matters: until
// when it runs and whether it ended without the takeover.
type graceJSON struct {
	Until   string   `json:"until"`
	Expired bool     `json:"expired"`
	Modules []string `json:"modules"`
}

// rollbackJSON is Rollback for the page; Until is "" for an
// interrupted update.
type rollbackJSON struct {
	Kind     string `json:"kind"`
	Version  string `json:"version"`
	WithData bool   `json:"with_data"`
	Since    string `json:"since"`
	Until    string `json:"until"`
}

func toRollbackJSON(r *Rollback) *rollbackJSON {
	if r == nil {
		return nil
	}
	out := &rollbackJSON{Kind: r.Kind, Version: r.Version, WithData: r.WithData, Since: r.Since.UTC().Format(time.RFC3339)}
	if !r.Until.IsZero() {
		out.Until = r.Until.UTC().Format(time.RFC3339)
	}
	return out
}

// setupJSON is the setup wizard of a module: its state (modsetup), and
// whether the account holds provides.setup.right; only then the address
// of the wizard.
type setupJSON struct {
	State   string `json:"state"`
	URL     string `json:"url,omitempty"`
	Allowed bool   `json:"allowed"`
}

type listJSON struct {
	Supervisor string `json:"supervisor"`
	// BackupKey is backup.RecipientsState of the recipients file: only
	// the state, never the content or the path.
	BackupKey string       `json:"backup_key,omitempty"`
	Modules   []moduleJSON `json:"modules"`
	// CapabilityGrace is the grace period of the takeover of the offline
	// mode, null when it does not matter (none, or the takeover is done).
	CapabilityGrace *graceJSON `json:"capability_grace"`
	// Grandfathered are the modules whose offline mode the takeover kept.
	Grandfathered []string `json:"grandfathered"`
}

// readJobs answers GET JobsPath for access.ModulesManage or
// access.TransportApply: who applies a transport follows its job here.
func (h *Handler) readJobs(w http.ResponseWriter, r *http.Request) {
	p, err := h.auth.Authorize(r, access.ModulesManage)
	if errors.Is(err, access.ErrForbidden) {
		p, err = h.auth.Authorize(r, access.TransportApply)
		if errors.Is(err, access.ErrForbidden) {
			err = access.ForbiddenAny(access.ModulesManage, access.TransportApply)
		}
	}
	switch {
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
		return
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "modules api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.jobs(w, r, p)
}

// mayRead reports whether the principal of r may see the modules: with
// access.SystemRead or access.ModulesManage. Otherwise it answers.
func (h *Handler) mayRead(w http.ResponseWriter, r *http.Request) bool {
	_, ok := h.reader(w, r)
	return ok
}

// reader is mayRead with the principal of r.
func (h *Handler) reader(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	p, err := h.auth.Authorize(r, access.SystemRead)
	if errors.Is(err, access.ErrForbidden) {
		// Who manages the modules may see them.
		p, err = h.auth.Authorize(r, access.ModulesManage)
		if errors.Is(err, access.ErrForbidden) {
			err = access.ForbiddenAny(access.SystemRead, access.ModulesManage)
		}
	}
	switch {
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
		return access.Principal{}, false
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return access.Principal{}, false
	case err != nil:
		h.log.ErrorContext(r.Context(), "modules api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return access.Principal{}, false
	}
	return p, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, ok := h.reader(w, r)
	if !ok {
		return
	}
	registered, err := h.opts.Registered(r.Context())
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: listing the registered modules failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	out := listJSON{Supervisor: SupervisorOff}
	if h.opts.BackupRecipients != "" {
		out.BackupKey = backup.RecipientsState(h.opts.BackupRecipients)
	}
	var installed []Status
	if h.opts.Supervisor != nil {
		// A slow or missing supervisor never fails the request.
		if installed, err = h.opts.Supervisor.Modules(r.Context()); err != nil {
			h.log.WarnContext(r.Context(), "modules api: the state of the modules is unavailable", "err", err)
			out.Supervisor, installed = SupervisorUnavailable, nil
		} else {
			out.Supervisor = SupervisorOK
			if h.originsDiffer(r.Context(), installed) {
				h.ReconcileOrigins(r.Context())
			}
		}
	}
	urls := h.opts.URLs()
	out.Modules = h.merge(installed, registered, urls)
	h.addSetup(r.Context(), p, out.Modules, registered, urls)
	if err := h.addCapabilities(r.Context(), &out, installed, registered); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: reading the capabilities failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := h.addImportConsents(r.Context(), &out, installed, registered); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: reading the consents for import lists failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// merge joins the modules of the supervisor with those registered in the
// core, sorted by ID.
func (h *Handler) merge(installed []Status, registered []Registered, urls map[string]string) []moduleJSON {
	reg := make(map[string]Registered, len(registered))
	for _, m := range registered {
		reg[m.ID] = m
	}
	out := make([]moduleJSON, 0, len(installed)+len(registered))
	seen := map[string]bool{}
	for _, s := range installed {
		seen[s.ID] = true
		m := h.module(s.ID, reg, urls)
		m.Managed = true
		if len(s.Name) > 0 {
			m.Name = s.Name
		}
		m.Version = s.Version
		m.State = Normalize(s)
		if !s.InstalledAt.IsZero() {
			t := s.InstalledAt.UTC().Format(time.RFC3339)
			m.InstalledAt = &t
		}
		m.Resources = &resourcesJSON{MemoryLimitMB: s.MemoryLimitMB, CPULimit: s.CPULimit, MemoryUsedBytes: s.MemoryUsedBytes, CPUPercent: s.CPUPercent}
		m.Update = s.Update
		m.Rollback = toRollbackJSON(s.Rollback)
		m.Publisher = s.Publisher
		out = append(out, m)
	}
	for _, r := range registered {
		if !seen[r.ID] {
			out = append(out, h.module(r.ID, reg, urls))
		}
	}
	slices.SortFunc(out, func(a, b moduleJSON) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// module returns what the core itself knows about module id.
func (h *Handler) module(id string, reg map[string]Registered, urls map[string]string) moduleJSON {
	m := moduleJSON{ID: id, Name: map[string]string{}, State: StateUnknown, URL: urls[id]}
	if r, ok := reg[id]; ok {
		m.SignIn = true
		m.Version = r.Version
		if len(r.Name) > 0 {
			m.Name = r.Name
		}
	}
	if h.opts.Disturbed != nil {
		m.Disturbed = h.opts.Disturbed(id)
	}
	return m
}

// addSetup gives each module with provides.setup its setup wizard: the
// state from the cache and, for an account holding its right, where it
// opens (modsetup.URL). A failed check of the right counts as without.
func (h *Handler) addSetup(ctx context.Context, p access.Principal, mods []moduleJSON, registered []Registered, urls map[string]string) {
	if h.opts.SetupState == nil || h.opts.Rights == nil {
		return
	}
	setups := make(map[string]*manifest.Setup, len(registered))
	for _, r := range registered {
		setups[r.ID] = r.Setup
	}
	for i := range mods {
		s := setups[mods[i].ID]
		if s == nil {
			continue
		}
		allowed, err := h.opts.Rights.HasRight(ctx, p.ID, access.Right(s.Right))
		if err != nil {
			h.log.WarnContext(ctx, "modules api: checking the right of a setup wizard failed", "module", mods[i].ID, "err", err)
			allowed = false
		}
		sj := &setupJSON{State: h.opts.SetupState(mods[i].ID), Allowed: allowed}
		if base := urls[mods[i].ID]; allowed && base != "" {
			sj.URL = modsetup.URL(base, *s)
		}
		mods[i].Setup = sj
	}
}

// Normalize maps the container states of a module to one of the states
// of the answer. A module with a database is only running when its
// database runs and is healthy too.
func Normalize(s Status) string {
	mod := containerState(s.State, s.Health)
	if s.Database == "" {
		return mod
	}
	db := containerState(s.DBState, s.DBHealth)
	switch {
	case mod == StateStopped || mod == StateUnknown || mod == StateFailing:
		return mod
	case db == StateFailing || db == StateStopped:
		return StateFailing
	case db == StateUnknown:
		return StateUnknown
	case mod == StateStarting || db == StateStarting:
		return StateStarting
	}
	return StateRunning
}

func containerState(state, health string) string {
	switch state {
	case "running":
		switch health {
		case "unhealthy":
			return StateFailing
		case "starting":
			return StateStarting
		}
		return StateRunning
	case "created":
		return StateStarting
	// restarting: the container keeps crashing (restart policy unless-stopped).
	case "restarting", "dead":
		return StateFailing
	case "exited", "paused", "removing", "not created":
		return StateStopped
	}
	return StateUnknown
}

type errorJSON struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorJSON{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
