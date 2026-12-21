package modules

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/manifest"
)

// Endpoints of vos-supervisor serve; the host is not used.
const (
	catalogURL = "http://supervisor/v1/catalog"
	jobsURL    = "http://supervisor/v1/jobs"
)

// Actions, states and codes of a job, as vos-supervisor reports them.
const (
	ActionInstall = "install"
	ActionRemove  = "remove"
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionBackup  = "backup"
	// ActionTransport updates modules after a backup of every module
	// (package transport).
	ActionTransport = "transport"
	// ActionUpdate updates one module to the version of the catalog.
	ActionUpdate = "update"
	// ActionRollback takes back the last update of one module, to the
	// version the supervisor kept (docs/supervisor.md, "Rückbau").
	ActionRollback = "rollback"

	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
)

var (
	jobActions = map[string]bool{ActionInstall: true, ActionRemove: true, ActionStart: true, ActionStop: true, ActionBackup: true,
		ActionTransport: true, ActionUpdate: true, ActionRollback: true}
	jobStates  = map[string]bool{JobRunning: true, JobSucceeded: true, JobFailed: true}
	stepStates = map[string]bool{StepPending: true, StepRunning: true, StepSucceeded: true, StepFailed: true, StepSkipped: true}
	// jobCodes are the codes of a failed job (docs/supervisor.md).
	jobCodes = map[string]bool{
		"locked": true, "docker_unavailable": true, "rootful": true, "pull_failed": true, "image_not_found": true, "not_pinned": true,
		"digest_mismatch": true, "update_not_supported": true, "foreign_object": true, "start_timeout": true, "not_installed": true, "updating": true, "no_recipients": true, "recipients_unreadable": true, "interrupted": true, "failed": true,
		"catalog_differs": true, "not_newer": true, "consent_required": true, "update_unsupported": true, "publisher_differs": true, "data_key_changed": true,
		"no_rollback": true, "rollback_differs": true,
	}
	jobIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
	// publisherRe is the shape of the name of a publisher other than
	// PublisherVereinOS, as the supervisor checks it (validPublisher).
	// Keep it the same as there and in web/app/src/lib/modules.ts
	// (TestPublisherPatternCopies in the supervisor).
	publisherRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)
	// manifestHashRe is the shape of ManifestSHA256.
	manifestHashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// consentKinds are what an update may change that needs the consent
	// of the administration, as the catalog names them.
	consentKinds = map[string]bool{"image": true, "ingress": true, "permissions": true, "provides": true, "database": true, "egress": true, "browser_origins": true}
	// ConsentKinds are the changes an update request may agree to:
	// consentKinds without the database, which no update changes
	// (update_unsupported).
	ConsentKinds = []string{"browser_origins", "egress", "image", "ingress", "permissions", "provides"}
	// unsupportedKinds are what no update can change, even with consent.
	unsupportedKinds = map[string]bool{"database": true, "ingress": true}
	// permissionRe is the shape of a right or permission ("core.members.read").
	permissionRe = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9_-]*){1,4}$`)
)

// Bounds of catalog entries and job lists the core accepts.
const (
	maxPermissions = 32
	maxJobs        = 50
	// MaxSteps is the most updates one transport job has.
	MaxSteps = 32
)

// States of a step of a transport job.
const (
	StepPending   = "pending"
	StepRunning   = "running"
	StepSucceeded = "succeeded"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
)

// PublisherVereinOS publishes the modules of the VereinOS package and of
// its signed catalog; other publishers are those the administration
// trusts in /etc/vereinos/allowed_signers on the supervisor's host.
const PublisherVereinOS = "vereinos"

// validPublisher reports whether p is PublisherVereinOS or the name of
// another publisher: the shape of publisherRe, and nothing that starts
// like vereinos. A copy of the rule of the supervisor, whose packages the
// core does not import.
func validPublisher(p string) bool {
	return p == PublisherVereinOS || (publisherRe.MatchString(p) && !strings.HasPrefix(p, PublisherVereinOS))
}

// Errors of StartJob; the messages hold nothing from the answer.
var (
	ErrBusy            = errors.New("modules: the supervisor is running another job")
	ErrNotInCatalog    = errors.New("modules: the module is not in the catalog")
	ErrConfirmMismatch = errors.New("modules: the confirmation does not match the module")
	// ErrCatalogDiffers: the catalog no longer has the version and
	// manifest the request names.
	ErrCatalogDiffers = errors.New("modules: the catalog differs from the request")
	// ErrNoRollback: the module has no update to take back (any more).
	ErrNoRollback = errors.New("modules: the module has no update to take back")
	// ErrRollbackDiffers: the rollback goes back to another version than
	// the request names.
	ErrRollbackDiffers = errors.New("modules: the rollback goes back to another version")
)

// ManifestSHA256 is the SHA-256 (lowercase hex) of the manifest bytes raw
// as the catalog of the supervisor returns them; install and update name
// it, so they run with exactly the manifest shown.
func ManifestSHA256(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// CatalogModule is a module of the supervisor's catalog, checked.
type CatalogModule struct {
	ID          string
	Name        map[string]string
	Version     string
	Database    string
	Egress      bool
	Ingress     bool
	MemoryMB    int
	CPU         float64
	Permissions []string
	Installed   bool
	// Publisher is PublisherVereinOS or the publisher of the signed
	// catalog the entry comes from.
	Publisher string
	// ManifestSHA256 binds install and update to this entry.
	ManifestSHA256 string
	// InstalledVersion is "" unless Installed.
	InstalledVersion string
	// UpdateAvailable: installed, and the catalog has a newer version
	// the supervisor can pull.
	UpdateAvailable bool
	// Consent lists what that version changes that needs the consent of
	// the administration; empty unless installed.
	Consent []string
	// Image is the image name of the catalog version (no tag or digest).
	Image string
	// IngressPath is the path of its surface; "" without one.
	IngressPath string
	// Unsupported lists what that version changes that no update can do
	// (unsupportedKinds); empty unless installed.
	Unsupported []string
	// Previous is the installed version; nil exactly unless installed.
	Previous *CatalogPrevious
	// RoleHints are the suggested roles of the catalog version, checked
	// as a whole (manifest.ValidRoleHints); empty if they fail.
	RoleHints []CatalogRoleHint
	// GuestRights are provides.guest_rights of the catalog version, with
	// the names of those rights it has (manifest.ValidGuestRights).
	GuestRights     []string
	GuestRightNames map[string]map[string]string
	// Ledger are the kinds of provides.ledger of the catalog version, in
	// their order (manifest.ValidLedgerKinds); empty without.
	Ledger []CatalogLedgerKind
	// BrowserOrigins are browser_origins of the catalog version
	// (manifest.ValidBrowserOrigins); empty without.
	BrowserOrigins []string
	// Contract is the module contract of the catalog version, 1 from an
	// older supervisor; Capabilities its capabilities, empty without.
	Contract     int
	Capabilities []string
}

// CatalogLedgerKind is a kind of booking suggestions a catalog module
// offers the cash book; Personal marks single items of a person.
type CatalogLedgerKind struct {
	Kind     string
	Name     map[string]string
	Personal bool
}

// catalogLedger copies kinds of provides.ledger from the catalog of the
// supervisor that passed manifest.ValidLedgerKinds (so personal is
// set); never nil. An older supervisor sends none.
func catalogLedger(ws []manifest.LedgerKind) []CatalogLedgerKind {
	out := make([]CatalogLedgerKind, len(ws))
	for i, w := range ws {
		out[i] = CatalogLedgerKind{Kind: w.Kind, Name: maps.Clone(w.Name), Personal: *w.Personal}
	}
	return out
}

// CatalogRoleHint is a suggested role of a catalog module: ID, name and
// rights of the module, and the names of those rights it has.
type CatalogRoleHint struct {
	Role       string
	Name       map[string]string
	Rights     []string
	RightNames map[string]map[string]string
}

// wireRoleHint is a suggested role in the catalog of the supervisor.
type wireRoleHint struct {
	Role       string                       `json:"role"`
	Name       map[string]string            `json:"name"`
	Rights     []string                     `json:"rights"`
	RightNames map[string]map[string]string `json:"right_names"`
}

// catalogRoleHints checks the suggested roles of catalog module id; ok
// is false when they fail a check.
func catalogRoleHints(id string, ws []wireRoleHint) (out []CatalogRoleHint, ok bool) {
	if len(ws) == 0 {
		return []CatalogRoleHint{}, true
	}
	hints := make([]manifest.RoleHint, len(ws))
	names := map[string]map[string]string{}
	for i, w := range ws {
		hints[i] = manifest.RoleHint{Role: w.Role, Name: w.Name, Rights: w.Rights}
		for r, n := range w.RightNames {
			if !slices.Contains(w.Rights, r) {
				return []CatalogRoleHint{}, false
			}
			names[r] = n
		}
	}
	if !manifest.ValidRoleHints(id, hints, names) {
		return []CatalogRoleHint{}, false
	}
	out = make([]CatalogRoleHint, len(ws))
	for i, w := range ws {
		rn := make(map[string]map[string]string, len(w.RightNames))
		for r, n := range w.RightNames {
			rn[r] = maps.Clone(n)
		}
		out[i] = CatalogRoleHint{Role: w.Role, Name: maps.Clone(w.Name), Rights: slices.Clone(w.Rights), RightNames: rn}
	}
	return out, true
}

// CatalogPrevious is the installed version of a catalog module, to
// compare with the catalog version. Image is "" if the supervisor could
// not read the stored manifest (then it offers no update).
type CatalogPrevious struct {
	Version     string
	Image       string
	Egress      bool
	IngressPath string
	Permissions []string
	// GuestRights are provides.guest_rights of the installed version.
	GuestRights []string
	// Ledger are the kinds of provides.ledger of the installed version.
	Ledger []CatalogLedgerKind
	// BrowserOrigins are browser_origins of the installed version.
	BrowserOrigins []string
	// Contract and Capabilities of the installed version; 0 when the
	// supervisor could not read the stored manifest or is older.
	Contract     int
	Capabilities []string
}

// Job is an install, remove, start, stop, backup or transport the
// supervisor runs, checked. A backup of every module has All and no
// Module; a transport has no Module and its updates in Steps.
type Job struct {
	ID     string
	Action string
	Module string
	All    bool
	Purge  bool
	State  string
	// Code is the kind of failure of a failed job, "" otherwise.
	Code       string
	StartedAt  time.Time
	FinishedAt *time.Time
	Steps      []JobStep
}

// JobStep is one module update of a transport job, checked: From is ""
// until the supervisor read the installed version, Code is set only for
// a failed step.
type JobStep struct {
	Module string `json:"module"`
	From   string `json:"from"`
	To     string `json:"to"`
	State  string `json:"state"`
	Code   string `json:"code"`
}

// Update is one module update of a transport: module Module to version
// Version of the catalog.
type Update struct {
	Module  string `json:"module"`
	Version string `json:"version"`
}

// JobRequest asks the supervisor to install, remove, start, stop, back
// up or update a module. Confirm must be the module ID when Purge is set.
// SignIn, only for install, is what the module gets to sign members in.
// All, only for backup, means every module instead of Module. Updates,
// only for transport, are the module updates in their order, without
// Module. Version, ManifestSHA256 and Publisher, only and required for
// install and update, name the catalog entry the administration saw and
// who publishes it; the supervisor checks all three. Consent, only
// for update, is what the administration agreed the update may change
// (ConsentKinds); the supervisor runs it only if that is exactly what it
// changes. DataKey, only for install and update of a module with
// "data_key": true, is the module's key derived from core.key; it is
// never stored or logged. AddressConsent, only for install and update,
// is the tick of the person that the module may read postal addresses
// (core.register.address); it stays in the core. A rollback has only
// Version, the version it goes back to, which the supervisor checks.
type JobRequest struct {
	Action         string
	Module         string
	All            bool
	Purge          bool
	Confirm        string
	SignIn         *SignIn
	Updates        []Update
	Version        string
	ManifestSHA256 string
	Publisher      string
	Consent        []string
	DataKey        []byte
	AddressConsent bool
	// CapabilityConsent, only for install and update, are the
	// capabilities the person allowed in the dialog (package capability);
	// they stay in the core.
	CapabilityConsent []string
	// Rollback is the way back a rollback takes, as the supervisor
	// listed it, and fromVersion the version installed then; only for the
	// audit log and the stored row.
	Rollback    *Rollback
	fromVersion string
}

// SignIn is what the supervisor hands a module so that it can sign
// members in through the core: its address (without trailing slash), the
// issuer and its client secret. The secret goes to the supervisor only.
type SignIn struct {
	ModuleURL, Issuer, ClientSecret string
	// RelayPort is the port of the relay over TCP in development
	// (dev_relay_ports), 0 for the sockets.
	RelayPort int
}

// call sends one request to the supervisor and returns status and body,
// at most MaxAnswer bytes.
func (c *Client) call(ctx context.Context, method, url string, body []byte) (int, []byte, error) {
	return c.callType(ctx, method, url, "application/json", body)
}

// callType is call with the content type of body.
func (c *Client) callType(ctx context.Context, method, url, contentType string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, MaxAnswer+1))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: reading the answer failed", ErrUnreachable)
	}
	if len(out) > MaxAnswer {
		return 0, nil, ErrTooLarge
	}
	return resp.StatusCode, out, nil
}

// TooNewModule is an entry of the catalog of the supervisor that needs a
// newer VereinOS (a higher manifest contract): it cannot be installed.
type TooNewModule struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	Publisher string `json:"publisher"`
}

// Catalog returns the modules the supervisor may install. Entries that
// fail a check are left out and logged.
func (c *Client) Catalog(ctx context.Context) ([]CatalogModule, error) {
	mods, _, err := c.CatalogWithTooNew(ctx)
	return mods, err
}

// CatalogWithTooNew is Catalog together with the entries the supervisor
// left out because they need a newer VereinOS; a supervisor before
// 2026.12.6 names none.
func (c *Client) CatalogWithTooNew(ctx context.Context) ([]CatalogModule, []TooNewModule, error) {
	status, body, err := c.call(ctx, http.MethodGet, catalogURL, nil)
	if err != nil {
		return nil, nil, err
	}
	if status != http.StatusOK {
		return nil, nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var top struct {
		Modules *[]json.RawMessage `json:"modules"`
		TooNew  []json.RawMessage  `json:"too_new"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Modules == nil {
		return nil, nil, ErrInvalid
	}
	tooNew := []TooNewModule{}
	for _, raw := range top.TooNew {
		var m TooNewModule
		if err := json.Unmarshal(raw, &m); err != nil || !manifest.ValidID(m.ID) || !versionRe.MatchString(m.Version) || !validPublisher(m.Publisher) {
			c.drop(idOf(raw), "too_new malformed")
			continue
		}
		tooNew = append(tooNew, m)
	}
	out := []CatalogModule{}
	seen := map[string]bool{}
	for _, raw := range *top.Modules {
		var w struct {
			ID        string            `json:"id"`
			Name      map[string]string `json:"name"`
			Version   string            `json:"version"`
			Database  string            `json:"database"`
			Egress    bool              `json:"egress"`
			Ingress   bool              `json:"ingress"`
			Resources *struct {
				MemoryMB int     `json:"memory_mb"`
				CPU      float64 `json:"cpu"`
			} `json:"resources"`
			Permissions      []string `json:"permissions"`
			Installed        bool     `json:"installed"`
			Publisher        string   `json:"publisher"`
			ManifestSHA256   string   `json:"manifest_sha256"`
			InstalledVersion string   `json:"installed_version"`
			UpdateAvailable  bool     `json:"update_available"`
			Consent          []string `json:"consent"`
			Image            string   `json:"image"`
			IngressPath      string   `json:"ingress_path"`
			Unsupported      []string `json:"unsupported"`
			Previous         *struct {
				Version     string                `json:"version"`
				Image       string                `json:"image"`
				Egress      bool                  `json:"egress"`
				IngressPath string                `json:"ingress_path"`
				Permissions []string              `json:"permissions"`
				GuestRights []string              `json:"guest_rights"`
				Ledger      []manifest.LedgerKind `json:"ledger"`
				// BrowserOrigins: an older supervisor sends none.
				BrowserOrigins []string `json:"browser_origins"`
				Contract       int      `json:"contract"`
				Capabilities   []string `json:"capabilities"`
			} `json:"previous"`
			RoleHints       []wireRoleHint               `json:"role_hints"`
			GuestRights     []string                     `json:"guest_rights"`
			GuestRightNames map[string]map[string]string `json:"guest_right_names"`
			Ledger          []manifest.LedgerKind        `json:"ledger"`
			BrowserOrigins  []string                     `json:"browser_origins"`
			// Contract and Capabilities: an older supervisor sends none.
			Contract     int      `json:"contract"`
			Capabilities []string `json:"capabilities"`
		}
		if err := json.Unmarshal(raw, &w); err != nil {
			c.drop(idOf(raw), "malformed")
			continue
		}
		problem := ""
		switch {
		case !manifest.ValidID(w.ID):
			problem = "id"
		case !versionRe.MatchString(w.Version):
			problem = "version"
		case !validNames(w.Name) || w.Name["en"] == "":
			problem = "name"
		case w.Database != "" && w.Database != "postgres" && w.Database != "sqlite":
			problem = "database"
		case w.Resources == nil || w.Resources.MemoryMB <= 0 || w.Resources.MemoryMB > maxMemoryMB ||
			!inRange(w.Resources.CPU, maxCPU) || w.Resources.CPU == 0:
			problem = "resources"
		case !validPermissions(w.Permissions):
			problem = "permissions"
		case !validPublisher(w.Publisher):
			problem = "publisher"
		case !manifestHashRe.MatchString(w.ManifestSHA256):
			problem = "manifest_sha256"
		case w.Installed != (w.InstalledVersion != ""), w.InstalledVersion != "" && !versionRe.MatchString(w.InstalledVersion),
			w.UpdateAvailable && !w.Installed:
			problem = "installed_version"
		case !validConsent(w.Consent, w.Installed):
			problem = "consent"
		case !manifest.ValidImage(w.Image):
			problem = "image"
		case w.Ingress != (w.IngressPath != ""), w.IngressPath != "" && !manifest.ValidIngressPath(w.IngressPath):
			problem = "ingress_path"
		case !validKinds(w.Unsupported, unsupportedKinds, w.Installed):
			problem = "unsupported"
		case w.Installed != (w.Previous != nil):
			problem = "previous"
		case w.Previous != nil && (w.Previous.Version != w.InstalledVersion ||
			w.Previous.Image != "" && !manifest.ValidImage(w.Previous.Image) ||
			w.Previous.IngressPath != "" && !manifest.ValidIngressPath(w.Previous.IngressPath) ||
			!validPermissions(w.Previous.Permissions) || !manifest.ValidGuestRights(w.ID, w.Previous.GuestRights)):
			problem = "previous"
		case !manifest.ValidGuestRights(w.ID, w.GuestRights) || !validGuestRightNames(w.GuestRights, w.GuestRightNames):
			problem = "guest_rights"
		case !manifest.ValidLedgerKinds(w.Ledger), w.Previous != nil && !manifest.ValidLedgerKinds(w.Previous.Ledger):
			problem = "ledger"
		case !manifest.ValidBrowserOrigins(w.BrowserOrigins), w.Previous != nil && !manifest.ValidBrowserOrigins(w.Previous.BrowserOrigins):
			problem = "browser_origins"
		case !validCapabilities(max(w.Contract, 1), w.Capabilities),
			w.Previous != nil && !validCapabilities(max(w.Previous.Contract, 1), w.Previous.Capabilities):
			problem = "capabilities"
		case seen[w.ID]:
			problem = "duplicate"
		}
		if problem != "" {
			c.drop(w.ID, problem)
			continue
		}
		seen[w.ID] = true
		hints, ok := catalogRoleHints(w.ID, w.RoleHints)
		if !ok {
			c.log.Warn("modules: left out the suggested roles of a catalog entry", "module", w.ID, "problem", "role_hints")
		}
		perms := append([]string{}, w.Permissions...)
		out = append(out, CatalogModule{
			ID: w.ID, Name: w.Name, Version: w.Version, Database: w.Database, Egress: w.Egress, Ingress: w.Ingress,
			MemoryMB: w.Resources.MemoryMB, CPU: w.Resources.CPU, Permissions: perms, Installed: w.Installed, Publisher: w.Publisher,
			ManifestSHA256: w.ManifestSHA256, InstalledVersion: w.InstalledVersion, UpdateAvailable: w.UpdateAvailable,
			Consent: append([]string{}, w.Consent...), Image: w.Image, IngressPath: w.IngressPath,
			Unsupported: append([]string{}, w.Unsupported...), RoleHints: hints,
			GuestRights: append([]string{}, w.GuestRights...), GuestRightNames: cloneNames(w.GuestRightNames), Ledger: catalogLedger(w.Ledger),
			BrowserOrigins: append([]string{}, w.BrowserOrigins...), Contract: max(w.Contract, 1), Capabilities: append([]string{}, w.Capabilities...),
		})
		if p := w.Previous; p != nil {
			out[len(out)-1].Previous = &CatalogPrevious{Version: p.Version, Image: p.Image, Egress: p.Egress,
				IngressPath: p.IngressPath, Permissions: append([]string{}, p.Permissions...), GuestRights: append([]string{}, p.GuestRights...),
				Ledger: catalogLedger(p.Ledger), BrowserOrigins: append([]string{}, p.BrowserOrigins...),
				Contract: p.Contract, Capabilities: append([]string{}, p.Capabilities...)}
		}
	}
	return out, tooNew, nil
}

// validCapabilities checks the capabilities of a catalog entry like the
// manifest does: known, each once, only with a contract that has them.
func validCapabilities(contract int, caps []string) bool {
	if len(caps) > 0 && contract < manifest.CapabilitiesContract || contract > manifest.MaxContract {
		return false
	}
	for i, c := range caps {
		if !manifest.ValidCapability(c) || slices.Contains(caps[:i], c) {
			return false
		}
	}
	return true
}

// validGuestRightNames checks the names of the guest rights of a catalog
// entry: only for rights of guest, each in de and en like a right name of
// a manifest. An older supervisor sends none.
func validGuestRightNames(guest []string, names map[string]map[string]string) bool {
	for r, n := range names {
		if !slices.Contains(guest, r) || !manifest.ValidRightName(n) {
			return false
		}
	}
	return true
}

// cloneNames copies names by right and language; never nil.
func cloneNames(names map[string]map[string]string) map[string]map[string]string {
	out := make(map[string]map[string]string, len(names))
	for r, n := range names {
		out[r] = maps.Clone(n)
	}
	return out
}

// validConsent checks the consent list of a catalog entry: known kinds,
// each once, none for a module that is not installed.
func validConsent(cs []string, installed bool) bool { return validKinds(cs, consentKinds, installed) }

// validKinds checks a list of kinds of change of a catalog entry: known
// kinds, each once, none for a module that is not installed.
func validKinds(cs []string, known map[string]bool, installed bool) bool {
	if !installed && len(cs) > 0 {
		return false
	}
	seen := map[string]bool{}
	for _, c := range cs {
		if !known[c] || seen[c] {
			return false
		}
		seen[c] = true
	}
	return true
}

func validPermissions(ps []string) bool {
	if len(ps) > maxPermissions {
		return false
	}
	for _, p := range ps {
		if len(p) > 128 || !permissionRe.MatchString(p) {
			return false
		}
	}
	return true
}

// StartJob asks the supervisor to start a job. It returns ErrBusy,
// ErrNotInCatalog, ErrConfirmMismatch or ErrCatalogDiffers for those
// answers.
func (c *Client) StartJob(ctx context.Context, in JobRequest) (Job, error) {
	req := map[string]any{"action": in.Action, "module": in.Module}
	switch {
	case in.All:
		req = map[string]any{"action": in.Action, "all": true}
	case in.Action == ActionTransport:
		req = map[string]any{"action": in.Action, "updates": in.Updates}
	}
	if in.Action == ActionInstall || in.Action == ActionUpdate {
		req["version"], req["manifest_sha256"], req["publisher"] = in.Version, in.ManifestSHA256, in.Publisher
	}
	if in.Action == ActionRollback {
		req["version"] = in.Version
	}
	if in.Action == ActionUpdate && len(in.Consent) > 0 {
		req["consent"] = in.Consent
	}
	if in.Action == ActionRemove {
		req["purge"] = in.Purge
		if in.Purge {
			req["confirm"] = in.Confirm
		}
	}
	if (in.Action == ActionInstall || in.Action == ActionUpdate) && in.DataKey != nil {
		req["data_key"] = base64.RawURLEncoding.EncodeToString(in.DataKey)
	}
	if in.Action == ActionInstall && in.SignIn != nil {
		req["module_url"], req["issuer"], req["client_secret"] = in.SignIn.ModuleURL, in.SignIn.Issuer, in.SignIn.ClientSecret
		if in.SignIn.RelayPort != 0 {
			req["relay_port"] = in.SignIn.RelayPort
		}
	}
	body, err := json.Marshal(req)
	if err != nil {
		return Job{}, err
	}
	status, out, err := c.call(ctx, http.MethodPost, jobsURL, body)
	if err != nil {
		return Job{}, err
	}
	var e struct {
		Error string `json:"error"`
	}
	switch status {
	case http.StatusAccepted:
	case http.StatusConflict:
		if json.Unmarshal(out, &e) == nil {
			switch e.Error {
			case "catalog_differs":
				return Job{}, ErrCatalogDiffers
			case "no_rollback":
				return Job{}, ErrNoRollback
			case "rollback_differs":
				return Job{}, ErrRollbackDiffers
			}
		}
		return Job{}, ErrBusy
	case http.StatusNotFound:
		if json.Unmarshal(out, &e) == nil && e.Error == "not_in_catalog" {
			return Job{}, ErrNotInCatalog
		}
		return Job{}, fmt.Errorf("%w %d", ErrStatus, status)
	case http.StatusBadRequest:
		if json.Unmarshal(out, &e) == nil && e.Error == "confirm_mismatch" {
			return Job{}, ErrConfirmMismatch
		}
		return Job{}, fmt.Errorf("%w %d", ErrStatus, status)
	default:
		return Job{}, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var res struct {
		Job *wireJob `json:"job"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.Job == nil {
		return Job{}, ErrInvalid
	}
	j, problem := res.Job.check()
	if problem != "" || j.Action != in.Action || j.Module != in.Module || j.All != in.All || !sameUpdates(j.Steps, in.Updates) {
		return Job{}, ErrInvalid
	}
	return j, nil
}

// maxManifest is the largest manifest of the catalog the core takes, as
// the supervisor reads it.
const maxManifest = 64 << 10

// CatalogManifest returns the manifest of module id in the catalog,
// checked like any answer: it must validate and name id. raw are its
// bytes as the supervisor sent them, which ManifestSHA256 is over.
func (c *Client) CatalogManifest(ctx context.Context, id string) (m *manifest.Manifest, raw []byte, err error) {
	if !manifest.ValidID(id) {
		return nil, nil, ErrNotInCatalog
	}
	status, body, err := c.call(ctx, http.MethodGet, catalogURL+"/"+id, nil)
	if err != nil {
		return nil, nil, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error == "not_in_catalog" {
			return nil, nil, ErrNotInCatalog
		}
		return nil, nil, fmt.Errorf("%w %d", ErrStatus, status)
	default:
		return nil, nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	// RawMessage keeps the bytes of the manifest as they came, which the
	// hash is over.
	var res struct {
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.Manifest) == 0 || len(res.Manifest) > maxManifest {
		return nil, nil, ErrInvalid
	}
	m, err = manifest.Parse(res.Manifest)
	if err != nil || m.ID != id {
		c.drop(id, "catalog manifest")
		return nil, nil, ErrInvalid
	}
	return m, res.Manifest, nil
}

// previousURL is GET /v1/modules/{id}/previous of the supervisor.
func previousURL(id string) string { return modulesURL + "/" + id + "/previous" }

// PreviousManifest returns the manifest of the version a rollback of
// module id goes back to, checked like CatalogManifest, and its bytes;
// ErrNoRollback if the module has no way back.
func (c *Client) PreviousManifest(ctx context.Context, id string) (m *manifest.Manifest, raw []byte, err error) {
	if !manifest.ValidID(id) {
		return nil, nil, ErrNoRollback
	}
	status, body, err := c.call(ctx, http.MethodGet, previousURL(id), nil)
	if err != nil {
		return nil, nil, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error == "no_rollback" {
			return nil, nil, ErrNoRollback
		}
		return nil, nil, fmt.Errorf("%w %d", ErrStatus, status)
	default:
		return nil, nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var res struct {
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.Manifest) == 0 || len(res.Manifest) > maxManifest {
		return nil, nil, ErrInvalid
	}
	m, err = manifest.Parse(res.Manifest)
	if err != nil || m.ID != id {
		c.drop(id, "previous manifest")
		return nil, nil, ErrInvalid
	}
	return m, res.Manifest, nil
}

// Jobs returns the last jobs of the supervisor, newest first. Entries that
// fail a check are left out and logged.
func (c *Client) Jobs(ctx context.Context) ([]Job, error) {
	status, body, err := c.call(ctx, http.MethodGet, jobsURL, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var top struct {
		Jobs *[]json.RawMessage `json:"jobs"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Jobs == nil {
		return nil, ErrInvalid
	}
	out := []Job{}
	for _, raw := range *top.Jobs {
		if len(out) == maxJobs {
			break
		}
		var w wireJob
		if err := json.Unmarshal(raw, &w); err != nil {
			c.drop("", "malformed job")
			continue
		}
		j, problem := w.check()
		if problem != "" {
			c.drop(w.Module, "job "+problem)
			continue
		}
		out = append(out, j)
	}
	return out, nil
}

type wireJob struct {
	ID         string     `json:"id"`
	Action     string     `json:"action"`
	Module     string     `json:"module"`
	All        bool       `json:"all"`
	Purge      bool       `json:"purge"`
	State      string     `json:"state"`
	Code       string     `json:"code"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Steps      []JobStep  `json:"steps"`
}

func (w wireJob) check() (Job, string) {
	transport := w.Action == ActionTransport
	switch {
	case !jobIDRe.MatchString(w.ID):
		return Job{}, "id"
	case !jobActions[w.Action]:
		return Job{}, "action"
	case w.All && (w.Action != ActionBackup || w.Module != ""):
		return Job{}, "all"
	case transport && (w.Module != "" || w.All):
		return Job{}, "module"
	case !transport && !w.All && !manifest.ValidID(w.Module):
		return Job{}, "module"
	case transport != (len(w.Steps) > 0), len(w.Steps) > MaxSteps, !validSteps(w.Steps):
		return Job{}, "steps"
	case w.Purge && w.Action != ActionRemove:
		return Job{}, "purge"
	case !jobStates[w.State]:
		return Job{}, "state"
	case w.State == JobFailed && !jobCodes[w.Code], w.State != JobFailed && w.Code != "":
		return Job{}, "code"
	case w.StartedAt.IsZero(), (w.State == JobRunning) != (w.FinishedAt == nil):
		return Job{}, "time"
	}
	return Job(w), ""
}

// validSteps checks the steps of a transport: module IDs, each once,
// calendar versions (From "" until it is read), known states and codes.
func validSteps(steps []JobStep) bool {
	seen := map[string]bool{}
	for _, s := range steps {
		switch {
		case !manifest.ValidID(s.Module), seen[s.Module]:
			return false
		case s.From != "" && !versionRe.MatchString(s.From), !versionRe.MatchString(s.To):
			return false
		case !stepStates[s.State]:
			return false
		case s.State == StepFailed && !jobCodes[s.Code], s.State != StepFailed && s.Code != "":
			return false
		}
		seen[s.Module] = true
	}
	return true
}

// sameUpdates reports whether the steps of a new job are the updates
// asked for, in order.
func sameUpdates(steps []JobStep, updates []Update) bool {
	if len(steps) != len(updates) {
		return false
	}
	for i, u := range updates {
		if steps[i].Module != u.Module || steps[i].To != u.Version {
			return false
		}
	}
	return true
}

// idOf returns the "id" of a raw entry, for the log only.
func idOf(raw []byte) string {
	var id struct{ ID string }
	_ = json.Unmarshal(raw, &id)
	return id.ID
}
