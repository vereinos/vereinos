package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/manifest"
)

// Endpoints for access.ModulesManage below Prefix.
const (
	CatalogPath = Prefix + "/catalog"
	JobsPath    = Prefix + "/jobs"
)

// Audit actions of the jobs. The target is "module/<id>", for a backup of
// every module "modules/all".
const (
	ActionInstallRequested = "module.install_requested"
	ActionRemoveRequested  = "module.remove_requested"
	ActionStartRequested   = "module.start_requested"
	ActionStopRequested    = "module.stop_requested"
	ActionBackupRequested  = "module.backup_requested"
	ActionUpdateRequested  = "module.update_requested"
	ActionJobStarted       = "module.job_started"
	ActionJobFinished      = "module.job_finished"
)

// maxManageBody limits the body of install, update and remove.
const maxManageBody = 1 << 10

// maxPending bounds the jobs the core waits for; older ones are dropped.
const maxPending = 64

// pendingJobs are jobs this core started whose end it has not recorded
// yet. They live in memory only: after a restart of the core only their
// module.job_finished entry is missing.
type pendingJobs struct {
	mu   sync.Mutex
	jobs []pendingJob // oldest first
}

// pendingJob remembers who asked for the job: job_finished names them.
// rekeyed: the core stored a new client secret for the job. superseded:
// the supervisor accepted a newer job for the module; it runs one job at
// a time, so this one has ended, and cleaning up after it would undo the
// newer one. added is when the core took the job, after it dropped the
// route of a removed module.
type pendingJob struct {
	id, module, action, requestedBy string
	all, rekeyed, superseded        bool
	added                           time.Time
}

func (p *pendingJobs) add(j pendingJob) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.jobs = append(p.jobs, j)
	if len(p.jobs) > maxPending {
		p.jobs = p.jobs[len(p.jobs)-maxPending:]
	}
}

// supersede marks the jobs of module superseded: the supervisor just
// accepted a newer one.
func (p *pendingJobs) supersede(module string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.jobs {
		if p.jobs[i].module == module {
			p.jobs[i].superseded = true
		}
	}
}

// take removes job id and reports whether it was pending, so two
// requests never record the same end.
func (p *pendingJobs) take(id string) (pendingJob, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, j := range p.jobs {
		if j.id == id {
			p.jobs = append(p.jobs[:i:i], p.jobs[i+1:]...)
			return j, true
		}
	}
	return pendingJob{}, false
}

// manage runs next only for a principal with access.ModulesManage and,
// with fresh, a freshly confirmed session; both before the body is read.
func (h *Handler) manage(fresh bool, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Authorize(r, access.ModulesManage)
		switch {
		case err == nil:
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
			return
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		default:
			h.log.ErrorContext(r.Context(), "modules api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		if fresh && !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required")
			return
		}
		next(w, r, p)
	}
}

// supervisor returns the supervisor, or answers 503 supervisor_off.
func (h *Handler) supervisor(w http.ResponseWriter) Supervisor {
	if h.opts.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "supervisor_off")
	}
	return h.opts.Supervisor
}

func (h *Handler) unavailable(w http.ResponseWriter, r *http.Request, what string, err error) {
	h.log.WarnContext(r.Context(), "modules api: "+what+" failed", "err", err)
	writeError(w, http.StatusServiceUnavailable, "supervisor_unavailable")
}

type catalogJSON struct {
	ID          string            `json:"id"`
	Name        map[string]string `json:"name"`
	Version     string            `json:"version"`
	Database    string            `json:"database"`
	Egress      bool              `json:"egress"`
	Ingress     bool              `json:"ingress"`
	Resources   catalogResources  `json:"resources"`
	Permissions []string          `json:"permissions"`
	Installed   bool              `json:"installed"`
	// Publisher, ManifestSHA256 and Version go back with install and
	// update.
	Publisher        string   `json:"publisher"`
	ManifestSHA256   string   `json:"manifest_sha256"`
	InstalledVersion string   `json:"installed_version"`
	UpdateAvailable  bool     `json:"update_available"`
	Consent          []string `json:"consent"`
	// AddressConsented: the module may read postal addresses
	// (core.register.address) already; without, install and update of a
	// version with the permission need "address_consent": true.
	AddressConsented bool `json:"address_consented"`
	// Image, IngressPath, Unsupported and Previous let the administration
	// compare the installed version with the offered one.
	Image       string               `json:"image"`
	IngressPath string               `json:"ingress_path"`
	Unsupported []string             `json:"unsupported"`
	Previous    *catalogPreviousJSON `json:"previous"`
	// RoleHints are the suggested roles of the catalog version, as they
	// stand for the person asking (roleHintJSON).
	RoleHints []roleHintJSON `json:"role_hints"`
	// GuestRights and their names let the administration confirm what
	// hosts may pass on to their guests.
	GuestRights     []string                     `json:"guest_rights"`
	GuestRightNames map[string]map[string]string `json:"guest_right_names"`
	// Ledger are the booking suggestions the module offers the cash book
	// (provides.ledger), so the administration sees them before it agrees.
	Ledger []ledgerKindJSON `json:"ledger"`
	// BrowserOrigins are where the surface of the catalog version loads
	// from in the browser besides the module and the core (browser_origins).
	BrowserOrigins []string `json:"browser_origins"`
	// Contract is the module contract of the catalog version;
	// Capabilities what it asks for (capability.Requested) and
	// CapabilitiesGranted what the module has allowed for the publisher of
	// the entry already: the dialogs ask only for the rest.
	Contract            int      `json:"contract"`
	Capabilities        []string `json:"capabilities"`
	CapabilitiesGranted []string `json:"capabilities_granted"`
}

type ledgerKindJSON struct {
	Kind     string            `json:"kind"`
	Name     map[string]string `json:"name"`
	Personal bool              `json:"personal"`
}

// ledgerJSON is kinds for the catalog; never nil.
func ledgerJSON(kinds []CatalogLedgerKind) []ledgerKindJSON {
	out := make([]ledgerKindJSON, len(kinds))
	for i, k := range kinds {
		out[i] = ledgerKindJSON(k)
	}
	return out
}

type catalogPreviousJSON struct {
	Version        string           `json:"version"`
	Image          string           `json:"image"`
	Egress         bool             `json:"egress"`
	IngressPath    string           `json:"ingress_path"`
	Permissions    []string         `json:"permissions"`
	GuestRights    []string         `json:"guest_rights"`
	Ledger         []ledgerKindJSON `json:"ledger"`
	BrowserOrigins []string         `json:"browser_origins"`
	// Contract (0 when unknown) and the capabilities the installed
	// version asks for.
	Contract     int      `json:"contract"`
	Capabilities []string `json:"capabilities"`
}

type catalogResources struct {
	MemoryMB int     `json:"memory_mb"`
	CPU      float64 `json:"cpu"`
}

func (h *Handler) catalog(w http.ResponseWriter, r *http.Request, p access.Principal) {
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	mods, tooNew, err := sup.CatalogWithTooNew(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the catalog", err)
		return
	}
	if tooNew == nil {
		tooNew = []TooNewModule{}
	}
	view := h.loadRoleView(r.Context(), p)
	consented, err := h.addressConsents(r.Context())
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: reading the address consents failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	grants, err := capability.Grants(r.Context(), h.opts.Store.DB())
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: reading the capabilities failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	out := make([]catalogJSON, 0, len(mods))
	for _, m := range mods {
		c := catalogJSON{ID: m.ID, Name: m.Name, Version: m.Version, Database: m.Database, Egress: m.Egress,
			Ingress: m.Ingress, Resources: catalogResources{MemoryMB: m.MemoryMB, CPU: m.CPU}, Permissions: m.Permissions, Installed: m.Installed,
			Publisher: m.Publisher, ManifestSHA256: m.ManifestSHA256, InstalledVersion: m.InstalledVersion, UpdateAvailable: m.UpdateAvailable, Consent: nonNil(m.Consent),
			Image: m.Image, IngressPath: m.IngressPath, Unsupported: nonNil(m.Unsupported), RoleHints: []roleHintJSON{},
			GuestRights: nonNil(m.GuestRights), GuestRightNames: m.GuestRightNames, AddressConsented: consented[m.ID],
			Ledger: ledgerJSON(m.Ledger), BrowserOrigins: nonNil(m.BrowserOrigins), Contract: m.Contract,
			Capabilities:        capability.Requested(&manifest.Manifest{ID: m.ID, Contract: m.Contract, Capabilities: m.Capabilities}),
			CapabilitiesGranted: grantsFor(grants[m.ID], m.Publisher)}
		if c.GuestRightNames == nil {
			c.GuestRightNames = map[string]map[string]string{}
		}
		// Only a module with a surface is registered in the core, so only
		// its rights can be granted (InstalledManifest).
		if m.Ingress {
			c.RoleHints = view.hints(m.RoleHints)
		}
		if p := m.Previous; p != nil {
			c.Previous = &catalogPreviousJSON{Version: p.Version, Image: p.Image, Egress: p.Egress, IngressPath: p.IngressPath,
				Permissions: nonNil(p.Permissions), GuestRights: nonNil(p.GuestRights), Ledger: ledgerJSON(p.Ledger),
				BrowserOrigins: nonNil(p.BrowserOrigins), Contract: p.Contract, Capabilities: []string{}}
			if p.Contract > 0 {
				c.Previous.Capabilities = capability.Requested(&manifest.Manifest{ID: m.ID, Contract: p.Contract, Capabilities: p.Capabilities})
			}
		}
		out = append(out, c)
	}
	writeJSON(w, http.StatusOK, struct {
		Modules []catalogJSON  `json:"modules"`
		TooNew  []TooNewModule `json:"too_new"`
		// AddressWait: the page of a module added now needs a few minutes
		// for its certificate (tls "acme").
		AddressWait bool `json:"address_wait"`
	}{out, tooNew, h.addressWait()})
}

type jobJSON struct {
	ID         string  `json:"id"`
	Action     string  `json:"action"`
	Module     string  `json:"module"`
	All        bool    `json:"all"`
	Purge      bool    `json:"purge"`
	State      string  `json:"state"`
	Code       string  `json:"code"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
	// Steps are those of a transport, without for any other job.
	Steps []JobStep `json:"steps,omitempty"`
}

// ToJobJSON is the answer for job j, as GET JobsPath lists it.
func ToJobJSON(j Job) any { return toJobJSON(j) }

func toJobJSON(j Job) jobJSON {
	out := jobJSON{ID: j.ID, Action: j.Action, Module: j.Module, All: j.All, Purge: j.Purge, State: j.State, Code: j.Code,
		StartedAt: j.StartedAt.UTC().Format(time.RFC3339), Steps: j.Steps}
	if j.FinishedAt != nil {
		f := j.FinishedAt.UTC().Format(time.RFC3339)
		out.FinishedAt = &f
	}
	return out
}

// jobs lists the jobs of the supervisor and records the end of each job
// this core started, once.
func (h *Handler) jobs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	jobs, err := sup.Jobs(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the jobs", err)
		return
	}
	out := make([]jobJSON, 0, len(jobs))
	ended := false
	for _, j := range jobs {
		if j.State != JobRunning && h.recordEnd(r, j) {
			ended = true
		}
		out = append(out, toJobJSON(j))
	}
	// After recordEnd: an update that ended, or one whose end the core
	// missed (a restart), gives its module the rights agreed to now.
	h.settleUpdates(r.Context(), jobs)
	if ended {
		h.ReconcileOrigins(r.Context())
	}
	writeJSON(w, http.StatusOK, struct {
		Jobs []jobJSON `json:"jobs"`
	}{out})
}

// recordEnd records the end of job j once if this core started it, and
// settles what came with it; it reports whether it did.
func (h *Handler) recordEnd(r *http.Request, j Job) bool {
	p, ok := h.pending.take(j.ID)
	if !ok || p.module != j.Module || p.all != j.All || p.action != j.Action {
		if ok {
			h.log.WarnContext(r.Context(), "modules api: the supervisor reports another job under a known ID", "job", j.ID)
		}
		return false
	}
	details := map[string]string{"job": j.ID, "action": j.Action, "result": j.State, "code": j.Code, "reported_by": audit.ActorSystem}
	switch j.Action {
	case ActionInstall, ActionRemove:
		details["purge"] = strconv.FormatBool(j.Purge)
	case ActionBackup:
		details["all"] = strconv.FormatBool(j.All)
	}
	if _, err := h.opts.Audit.Append(r.Context(), audit.Entry{Actor: p.actor(), Action: ActionJobFinished,
		Target: jobTarget(j.Module, j.All), Details: details}); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: recording the end of a job failed; trying again on the next request", "job", j.ID, "err", err)
		h.pending.add(p)
		return false
	}
	if (j.Action == ActionInstall || j.Action == ActionUpdate || j.Action == ActionRollback) && j.State == JobSucceeded && h.opts.Succeeded != nil {
		h.opts.Succeeded(j.Action, j.Module)
	}
	// An update or rollback settles its consent with its manifest
	// (settleLocked).
	if j.Action == ActionInstall {
		h.settleAddressConsent(r.Context(), j.Module, j.ID, j.State == JobSucceeded)
		h.settleCapabilityGrants(r.Context(), j.Module, j.ID, j.State == JobSucceeded)
	}
	if j.Action == ActionInstall && j.State == JobFailed && !p.superseded && h.opts.Provisioner != nil {
		h.cleanUpFailedInstall(context.WithoutCancel(r.Context()), j, p)
	}
	// Even a superseded job has deleted the data once it succeeded.
	if j.Action == ActionRemove && j.Purge && j.State == JobSucceeded && j.FinishedAt != nil && h.opts.Purged != nil {
		// A job that ends before the core drops the route, or a supervisor
		// clock behind ours, would report a time before the route went
		// away; the data is gone either way, so the later time counts.
		finished := *j.FinishedAt
		if p.added.After(finished) {
			finished = p.added
		}
		if err := h.opts.Purged(context.WithoutCancel(r.Context()), j.Module, finished); err != nil {
			h.log.ErrorContext(r.Context(), "modules api: closing the erasures of a purged module failed; they wait until the module is installed again", "module", j.Module, "err", err)
		}
	}
	return true
}

// cleanUpFailedInstall removes client and address of a module whose
// install failed. A module the supervisor still runs (an earlier install
// of the same version) keeps them only if the job left its client as it
// was: after a new secret nobody knows whether the module got it, so the
// overview says "not set up" and "Set up" makes a new one. Without an
// answer of the supervisor an unchanged client stays until the next
// install or remove of the module.
func (h *Handler) cleanUpFailedInstall(ctx context.Context, j Job, p pendingJob) {
	if !p.rekeyed {
		mods, err := h.opts.Supervisor.Modules(ctx)
		if err != nil {
			h.log.WarnContext(ctx, "modules api: a failed install left sign-in and address of the module; the next install or remove cleans them up", "module", j.Module, "err", err)
			return
		}
		if slices.ContainsFunc(mods, func(s Status) bool { return s.ID == j.Module }) {
			return
		}
	}
	details := map[string]string{"job": j.ID, "reported_by": audit.ActorSystem}
	if err := h.opts.Provisioner.Unregister(ctx, p.actor(), j.Module, details); err != nil {
		h.log.ErrorContext(ctx, "modules api: removing sign-in and address after a failed install failed; the next install or remove cleans them up", "module", j.Module, "err", err)
	}
}

// actor is the account that asked for the job. What the core records
// after the supervisor did the work carries it, with reported_by=system:
// so an access request (Art. 15 GDPR) of the account finds the end of
// its job.
func (p pendingJob) actor() audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: p.requestedBy} }

// nonNil returns s, or an empty list for nil.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (h *Handler) install(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.boundJob(w, r, p, ActionInstall)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request, p access.Principal) {
	h.boundJob(w, r, p, ActionUpdate)
}

// boundJob starts an install or update of module {id} with the body
// {"version","manifest_sha256","publisher"}: the catalog entry the page
// showed and the publisher the person saw. An
// update may add "consent": what the administration agreed it changes
// (ConsentKinds, each once); consent to another database is refused with
// 409 update_unsupported, since no update can change it. Both may add
// "address_consent": true, the tick that the module may read postal
// addresses; a version with core.register.address needs it unless the
// module has the consent already (409 consent_required).
func (h *Handler) boundJob(w http.ResponseWriter, r *http.Request, p access.Principal, action string) {
	id := r.PathValue("id")
	if !manifest.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Version           string    `json:"version"`
		ManifestSHA256    string    `json:"manifest_sha256"`
		Publisher         string    `json:"publisher"`
		Consent           *[]string `json:"consent"`
		AddressConsent    bool      `json:"address_consent"`
		CapabilityConsent []string  `json:"capability_consent"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || !versionRe.MatchString(in.Version) || !manifestHashRe.MatchString(in.ManifestSHA256) ||
		!validPublisher(in.Publisher) || (in.Consent != nil && action != ActionUpdate) || !checkCapabilityConsent(in.CapabilityConsent) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var consent []string
	if in.Consent != nil {
		consent = *in.Consent
	}
	if status, code := checkConsent(consent); code != "" {
		writeError(w, status, code)
		return
	}
	h.start(w, r, p, JobRequest{Action: action, Module: id, Version: in.Version, ManifestSHA256: in.ManifestSHA256,
		Publisher: in.Publisher, Consent: consent, AddressConsent: in.AddressConsent, CapabilityConsent: in.CapabilityConsent})
}

// checkConsent checks the consent of an update request: ConsentKinds,
// each once. "database" is no mistake of the page but an update the
// supervisor cannot run (update_unsupported).
func checkConsent(consent []string) (int, string) {
	seen := map[string]bool{}
	unsupported := false
	for _, c := range consent {
		switch {
		case seen[c]:
			return http.StatusBadRequest, "invalid_request"
		case c == "database":
			unsupported = true
		case !slices.Contains(ConsentKinds, c):
			return http.StatusBadRequest, "invalid_request"
		}
		seen[c] = true
	}
	if unsupported {
		return http.StatusConflict, "update_unsupported"
	}
	return 0, ""
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id := r.PathValue("id")
	if !manifest.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Purge   *bool  `json:"purge"`
		Confirm string `json:"confirm"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Purge == nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if *in.Purge && in.Confirm != id {
		writeError(w, http.StatusBadRequest, "confirm_mismatch")
		return
	}
	h.start(w, r, p, JobRequest{Action: ActionRemove, Module: id, Purge: *in.Purge, Confirm: in.Confirm})
}

// readManageBody reads at most maxManageBody bytes; ok is false after an
// error answer.
func readManageBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	return readBody(w, r, maxManageBody)
}

// readBody reads at most limit bytes; ok is false after an error answer.
func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_request")
		}
		return nil, false
	}
	return body, true
}

// Ways a job request reached the core, in the details of *_requested.
const (
	ViaWeb      = "web"
	ViaTerminal = "terminal"
)

// requester is who asked for a job and how: via is ViaWeb or
// ViaTerminal, terminal the ID of the terminal session (terminal.started)
// for ViaTerminal.
type requester struct {
	p             access.Principal
	via, terminal string
}

// requestedActions are the audit actions of the job requests.
var requestedActions = map[string]string{
	ActionInstall: ActionInstallRequested, ActionRemove: ActionRemoveRequested, ActionStart: ActionStartRequested,
	ActionStop: ActionStopRequested, ActionBackup: ActionBackupRequested, ActionUpdate: ActionUpdateRequested,
	ActionRollback: ActionRollbackRequested,
}

// jobTarget is the audit target of a job: module/<id>, or modules/all
// for a backup of every module.
func jobTarget(module string, all bool) audit.Target {
	if all {
		return audit.Target{Type: "modules", ID: "all"}
	}
	return audit.Target{Type: "module", ID: module}
}

// startedJob is the answer to a started job.
type startedJob struct {
	Job jobJSON `json:"job"`
	// SignInFailed: the module installs, but the core could not store
	// its sign-in; installing it again sets it up.
	SignInFailed bool `json:"sign_in_failed,omitempty"`
}

// start answers a job request of the browser: startJob.
func (h *Handler) start(w http.ResponseWriter, r *http.Request, p access.Principal, in JobRequest) {
	res, status, code := h.startJob(r.Context(), requester{p: p, via: ViaWeb}, in)
	if code != "" {
		writeError(w, status, code)
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

// startJob records the request in the audit log, asks the supervisor for
// the job, records its ID and remembers the job to record its end.
// Without the request entry the supervisor is not called: no job runs
// unrecorded, and one that the supervisor accepted after the client gave
// up still has it. On failure it returns the status and code of the
// answer.
func (h *Handler) startJob(ctx context.Context, rq requester, in JobRequest) (startedJob, int, string) {
	sup := h.opts.Supervisor
	if sup == nil {
		return startedJob{}, http.StatusServiceUnavailable, "supervisor_off"
	}
	actor := audit.Actor{Type: audit.ActorUser, ID: rq.p.ID}
	target := jobTarget(in.Module, in.All)
	purge := strconv.FormatBool(in.Purge)
	details := map[string]string{"via": rq.via}
	switch in.Action {
	case ActionInstall:
		// Which manifest's rights the person agreed to, and from whom.
		details["purge"] = purge
		details["version"], details["manifest_sha256"], details["publisher"] = in.Version, in.ManifestSHA256, in.Publisher
	case ActionRemove:
		details["purge"] = purge
	case ActionBackup:
		details["all"] = strconv.FormatBool(in.All)
	case ActionUpdate:
		details["version"], details["manifest_sha256"], details["publisher"] = in.Version, in.ManifestSHA256, in.Publisher
		details["consent"] = consentChanges(in.Consent)
	case ActionRollback:
		details["version"], details["kind"] = in.Version, in.Rollback.Kind
		details["with_data"] = strconv.FormatBool(in.Rollback.WithData)
	}
	if in.AddressConsent {
		details["address_consent"] = "true"
	}
	if len(in.CapabilityConsent) > 0 {
		details["capability_consent"] = strings.Join(in.CapabilityConsent, ",")
	}
	if rq.via == ViaTerminal {
		details["terminal"] = rq.terminal
	}
	seq, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: actor, Action: requestedActions[in.Action], Target: target, Details: details})
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: recording a job request failed; the job was not started", "module", in.Module, "action", in.Action, "err", err)
		return startedJob{}, http.StatusInternalServerError, "internal"
	}
	if in.Action == ActionRollback {
		// Unlocked right after the job ID is stored below.
		if status, code := h.reserveRollback(ctx, rq, in); code != "" {
			return startedJob{}, status, code
		}
	}
	prov := h.opts.Provisioner
	var m *manifest.Manifest
	// newAddressConsent: the person ticked the box for a module without
	// consent; stored once the job runs.
	newAddressConsent := false
	if in.Action == ActionInstall || in.Action == ActionUpdate {
		// The manifest the page showed, and no other: what Prepare and
		// Register set up, and an update applies once it succeeded,
		// follows its rights.
		var raw []byte
		if m, raw, err = sup.CatalogManifest(ctx, in.Module); errors.Is(err, ErrNotInCatalog) {
			return startedJob{}, http.StatusNotFound, "not_in_catalog"
		} else if err != nil {
			return h.unavailableJob(ctx, "reading the manifest of the module", err)
		}
		if m.Version != in.Version || ManifestSHA256(raw) != in.ManifestSHA256 {
			h.log.WarnContext(ctx, "modules api: the catalog differs from the request; the job was not started", "module", in.Module,
				"action", in.Action, "version", in.Version, "manifest_sha256", in.ManifestSHA256)
			return startedJob{}, http.StatusConflict, "catalog_differs"
		}
		for _, c := range in.CapabilityConsent {
			if !slices.Contains(capability.Requested(m), c) {
				h.log.WarnContext(ctx, "modules api: consent to a capability the module does not ask for; the job was not started", "module", in.Module, "capability", c)
				return startedJob{}, http.StatusBadRequest, "invalid_request"
			}
		}
		if needsAddress(m) {
			has, err := h.addressConsented(ctx, in.Module)
			if err != nil {
				h.log.ErrorContext(ctx, "modules api: reading the address consent failed; the job was not started", "module", in.Module, "err", err)
				return startedJob{}, http.StatusInternalServerError, "internal"
			}
			if !has && !in.AddressConsent {
				h.log.WarnContext(ctx, "modules api: the module reads postal addresses and has no consent; the job was not started", "module", in.Module, "action", in.Action)
				return startedJob{}, http.StatusConflict, "consent_required"
			}
			newAddressConsent = !has
		}
		if m.DataKey && h.opts.DataKey != nil {
			if in.DataKey, err = h.opts.DataKey(m.ID); err != nil {
				h.log.ErrorContext(ctx, "modules api: deriving the data key of a module failed; the job was not started", "module", in.Module, "err", err)
				return startedJob{}, http.StatusInternalServerError, "internal"
			}
		}
		if in.Action == ActionUpdate {
			from, status, code := h.installedVersion(ctx, in)
			if code != "" {
				return startedJob{}, status, code
			}
			// Unlocked right after the job ID is stored below: no settling
			// between the row and its job.
			h.updates.Lock()
			if status, code := h.reserveUpdate(ctx, rq, in, raw, from); code != "" {
				h.updates.Unlock()
				return startedJob{}, status, code
			}
		}
	}
	if in.Action == ActionInstall && prov != nil {
		if in.SignIn, err = prov.Prepare(ctx, m); err != nil {
			h.log.ErrorContext(ctx, "modules api: preparing the address of a module failed; the job was not started", "module", in.Module, "err", err)
			h.abort(ctx, in.Module)
			return startedJob{}, http.StatusInternalServerError, "internal"
		}
	}
	// From here on the job may run: what the core records and keeps of
	// it follows, even if the client goes away. The client of the
	// supervisor still gives up after its own time limit.
	dctx := context.WithoutCancel(ctx)
	j, err := sup.StartJob(dctx, in)
	if err != nil && in.SignIn != nil {
		h.abort(ctx, in.Module)
	}
	switch {
	case in.Action == ActionUpdate, in.Action == ActionRollback:
		if err != nil {
			h.dropUpdate(dctx, in.Module)
		} else if err := h.setUpdateJob(dctx, in.Module, j.ID); err != nil {
			// The row stays; the version of the module settles it.
			h.log.ErrorContext(dctx, "modules api: storing the job of an update failed", "job", j.ID, "module", in.Module, "err", err)
		}
		h.updates.Unlock()
	case err == nil && (in.Action == ActionInstall || in.Action == ActionRemove):
		// An update of the module before must not overwrite the manifest
		// of the module installed now with the one agreed to back then.
		h.updates.Lock()
		h.dropUpdate(dctx, in.Module)
		h.updates.Unlock()
	}
	switch {
	case errors.Is(err, ErrBusy):
		return startedJob{}, http.StatusConflict, "busy"
	case errors.Is(err, ErrNotInCatalog):
		return startedJob{}, http.StatusNotFound, "not_in_catalog"
	case errors.Is(err, ErrConfirmMismatch):
		return startedJob{}, http.StatusBadRequest, "confirm_mismatch"
	case errors.Is(err, ErrCatalogDiffers):
		return startedJob{}, http.StatusConflict, "catalog_differs"
	case errors.Is(err, ErrNoRollback):
		return startedJob{}, http.StatusConflict, "no_rollback"
	case errors.Is(err, ErrRollbackDiffers):
		return startedJob{}, http.StatusConflict, "rollback_differs"
	case err != nil:
		return h.unavailableJob(ctx, "starting a job", err)
	}
	// Before anything else: a request for the jobs must not clean up
	// after an older job of the module what this one sets up.
	h.pending.supersede(j.Module)
	// The job runs already: a failed entry is logged, the answer stays 202.
	started := map[string]string{"job": j.ID, "action": in.Action, "request": strconv.FormatInt(seq, 10)}
	if in.Action == ActionInstall || in.Action == ActionRemove {
		started["purge"] = purge
	}
	if _, err := h.opts.Audit.Append(dctx, audit.Entry{Actor: actor, Action: ActionJobStarted, Target: target, Details: started}); err != nil {
		h.log.ErrorContext(dctx, "modules api: recording a started job failed", "job", j.ID, "module", in.Module, "action", in.Action, "err", err)
	}
	if in.Action == ActionInstall || in.Action == ActionUpdate {
		// Before the sign-in is registered, which builds the ingress: the
		// module starts with what the person allowed.
		h.grantCapabilities(dctx, actor, in, j.ID)
	}
	signInFailed := false
	switch {
	case in.SignIn != nil:
		if err := prov.Register(dctx, actor, m, *in.SignIn); err != nil {
			h.log.ErrorContext(dctx, "modules api: storing sign-in and upstream of a module failed; install it again to set them up", "module", in.Module, "err", err)
			signInFailed = true
			h.abort(ctx, in.Module)
		}
	case in.Action == ActionRemove && prov != nil:
		if err := prov.Unregister(dctx, actor, in.Module, nil); err != nil {
			h.log.ErrorContext(dctx, "modules api: removing sign-in and address of a module failed", "module", in.Module, "err", err)
		}
	}
	switch {
	case newAddressConsent && signInFailed:
		// Without a sign-in the module is not set up: no consent for it.
	case newAddressConsent:
		// After the job started: a consent that fails to be stored leaves
		// the module without addresses (403), never the other way round.
		if err := h.storeAddressConsent(dctx, actor, in.Module, j.ID, map[string]string{"job": j.ID, "version": in.Version, "manifest_sha256": in.ManifestSHA256}); err != nil {
			h.log.ErrorContext(dctx, "modules api: storing the address consent failed; the module reads no addresses until it gets one", "module", in.Module, "err", err)
		}
	case in.Action == ActionRemove, in.Action == ActionInstall && !needsAddress(m):
		// An update drops it once its manifest is taken over (applyUpdate).
		h.dropAddressConsent(dctx, in.Module)
	}
	h.pending.add(pendingJob{id: j.ID, module: j.Module, all: j.All, action: j.Action, requestedBy: rq.p.ID,
		rekeyed: in.SignIn != nil && !signInFailed, added: time.Now()})
	h.log.InfoContext(ctx, "modules api: job started", "job", j.ID, "module", in.Module, "all", in.All, "action", in.Action, "purge", in.Purge, "via", rq.via)
	return startedJob{Job: toJobJSON(j), SignInFailed: signInFailed}, 0, ""
}

// installedVersion returns the version of the module of the update in.
// A module the supervisor does not list answers 409 not_installed, and an
// update to the version already installed 409 not_newer: the core takes
// over the manifest of an update whose job it no longer knows by the
// version the module runs, which must therefore change from a known one.
func (h *Handler) installedVersion(ctx context.Context, in JobRequest) (string, int, string) {
	mods, err := h.opts.Supervisor.Modules(ctx)
	if err != nil {
		_, status, code := h.unavailableJob(ctx, "reading the installed modules", err)
		return "", status, code
	}
	i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == in.Module })
	if i < 0 {
		h.log.WarnContext(ctx, "modules api: the module of the update is not installed; the job was not started", "module", in.Module)
		return "", http.StatusConflict, "not_installed"
	}
	if mods[i].Version == in.Version {
		h.log.WarnContext(ctx, "modules api: the module already runs the version of the update; the job was not started", "module", in.Module, "version", in.Version)
		return "", http.StatusConflict, "not_newer"
	}
	return mods[i].Version, 0, ""
}

func (h *Handler) unavailableJob(ctx context.Context, what string, err error) (startedJob, int, string) {
	h.log.WarnContext(ctx, "modules api: "+what+" failed", "err", err)
	return startedJob{}, http.StatusServiceUnavailable, "supervisor_unavailable"
}

// abort drops the address made for module id if nothing uses it.
func (h *Handler) abort(ctx context.Context, id string) {
	if err := h.opts.Provisioner.Abort(context.WithoutCancel(ctx), id); err != nil {
		h.log.ErrorContext(ctx, "modules api: deleting an unused module address failed", "module", id, "err", err)
	}
}
