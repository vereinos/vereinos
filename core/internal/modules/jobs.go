package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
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

	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
)

var (
	jobActions = map[string]bool{ActionInstall: true, ActionRemove: true, ActionStart: true, ActionStop: true, ActionBackup: true, ActionTransport: true}
	jobStates  = map[string]bool{JobRunning: true, JobSucceeded: true, JobFailed: true}
	stepStates = map[string]bool{StepPending: true, StepRunning: true, StepSucceeded: true, StepFailed: true, StepSkipped: true}
	// jobCodes are the codes of a failed job (docs/supervisor.md).
	jobCodes = map[string]bool{
		"locked": true, "docker_unavailable": true, "rootful": true, "pull_failed": true, "image_not_found": true, "not_pinned": true,
		"digest_mismatch": true, "update_not_supported": true, "foreign_object": true, "start_timeout": true, "not_installed": true, "updating": true, "no_recipients": true, "interrupted": true, "failed": true,
		"catalog_differs": true, "not_newer": true, "consent_required": true,
	}
	jobIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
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

// Errors of StartJob; the messages hold nothing from the answer.
var (
	ErrBusy            = errors.New("modules: the supervisor is running another job")
	ErrNotInCatalog    = errors.New("modules: the module is not in the catalog")
	ErrConfirmMismatch = errors.New("modules: the confirmation does not match the module")
)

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

// JobRequest asks the supervisor to install, remove, start, stop or back
// up a module. Confirm must be the module ID when Purge is set. SignIn,
// only for install, is what the module gets to sign members in. All, only
// for backup, means every module instead of Module. Updates, only for
// transport, are the module updates in their order, without Module.
type JobRequest struct {
	Action  string
	Module  string
	All     bool
	Purge   bool
	Confirm string
	SignIn  *SignIn
	Updates []Update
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
		req.Header.Set("Content-Type", "application/json")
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

// Catalog returns the modules the supervisor may install. Entries that
// fail a check are left out and logged.
func (c *Client) Catalog(ctx context.Context) ([]CatalogModule, error) {
	status, body, err := c.call(ctx, http.MethodGet, catalogURL, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var top struct {
		Modules *[]json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.Modules == nil {
		return nil, ErrInvalid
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
			Permissions []string `json:"permissions"`
			Installed   bool     `json:"installed"`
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
		case seen[w.ID]:
			problem = "duplicate"
		}
		if problem != "" {
			c.drop(w.ID, problem)
			continue
		}
		seen[w.ID] = true
		perms := append([]string{}, w.Permissions...)
		out = append(out, CatalogModule{
			ID: w.ID, Name: w.Name, Version: w.Version, Database: w.Database, Egress: w.Egress, Ingress: w.Ingress,
			MemoryMB: w.Resources.MemoryMB, CPU: w.Resources.CPU, Permissions: perms, Installed: w.Installed,
		})
	}
	return out, nil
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
// ErrNotInCatalog or ErrConfirmMismatch for those answers.
func (c *Client) StartJob(ctx context.Context, in JobRequest) (Job, error) {
	req := map[string]any{"action": in.Action, "module": in.Module}
	switch {
	case in.All:
		req = map[string]any{"action": in.Action, "all": true}
	case in.Action == ActionTransport:
		req = map[string]any{"action": in.Action, "updates": in.Updates}
	}
	if in.Action == ActionRemove {
		req["purge"] = in.Purge
		if in.Purge {
			req["confirm"] = in.Confirm
		}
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
// checked like any answer: it must validate and name id.
func (c *Client) CatalogManifest(ctx context.Context, id string) (*manifest.Manifest, error) {
	if !manifest.ValidID(id) {
		return nil, ErrNotInCatalog
	}
	status, body, err := c.call(ctx, http.MethodGet, catalogURL+"/"+id, nil)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error == "not_in_catalog" {
			return nil, ErrNotInCatalog
		}
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	default:
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var res struct {
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.Manifest) == 0 || len(res.Manifest) > maxManifest {
		return nil, ErrInvalid
	}
	m, err := manifest.Parse(res.Manifest)
	if err != nil || m.ID != id {
		c.drop(id, "catalog manifest")
		return nil, ErrInvalid
	}
	return m, nil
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
