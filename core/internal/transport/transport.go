// Package transport applies the module updates of a transport plan
// (docs/stand.md, "Transport anwenden"): the core plans the target stand
// against its own, a person with access.TransportApply releases exactly
// that plan, and vos-supervisor runs it as one job, a backup of every
// module first. The core records the release and the result in the
// audit log.
package transport

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/stand"
	"codeberg.org/oerm/vereinos/core/internal/terminal"
)

// Endpoints, both for access.TransportApply.
const (
	Prefix    = "/api/v1/transport"
	PlanPath  = Prefix + "/plan"
	ApplyPath = Prefix + "/apply"
)

// Refusals of a plan: why it cannot be applied here. "" means it can.
const (
	// RefusalBlocked: the plan has blockers.
	RefusalBlocked = "blocked"
	// RefusalCoreUpdate: the core must be updated by hand first; its
	// package brings the catalog with the module versions.
	RefusalCoreUpdate = "core_update_required"
	// RefusalInstall: a module is new; installing needs the consent to its
	// rights in Verwaltung → Module.
	RefusalInstall = "install_by_hand"
	// RefusalNothing: production has the versions of the target already.
	RefusalNothing = "nothing_to_transport"
)

// Audit actions; the target is "transport/<plan_id>".
const (
	ActionApply    = "transport.apply"
	ActionFinished = "transport.finished"
)

// Ways a transport was released.
const (
	ViaWeb      = "web"
	ViaTerminal = "terminal"
)

const (
	// jobTimeout and backupAllTimeout are the limits of vos-supervisor:
	// a transport job ends after backupAllTimeout + n·jobTimeout.
	jobTimeout       = 15 * time.Minute
	backupAllTimeout = 60 * time.Minute
	// defaultPoll is how often a watcher asks for the job.
	defaultPoll = 5 * time.Second
	// maxApplyBody bounds the body of apply: a stand and the plan ID.
	maxApplyBody = stand.MaxSize + 1<<10
	// detailsBudget and maxDetailKeys are what the audit log takes of the
	// details of one entry: their size as JSON and their number.
	detailsBudget = 1024
	maxDetailKeys = 16
)

// ErrSupervisor means the supervisor did not answer when the core built
// its own stand; Options.Current wraps it.
var ErrSupervisor = errors.New("transport: the supervisor did not answer")

var planIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Supervisor starts and lists the jobs of vos-supervisor; *modules.Client
// is one.
type Supervisor interface {
	StartJob(ctx context.Context, in modules.JobRequest) (modules.Job, error)
	Jobs(ctx context.Context) ([]modules.Job, error)
}

// Auditor records an entry in the audit log; *audit.Log is one.
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

// Confirmations opens a confirmation in the browser next to a web
// terminal; *terminal.Manager is one.
type Confirmations interface {
	Request(ctx context.Context, tid string, a terminal.Action) (terminal.Confirmation, error)
}

// Options configures NewHandler.
type Options struct {
	// Supervisor is nil without supervisor_socket: then nothing can be
	// applied.
	Supervisor Supervisor
	// Current returns the stand of this installation, as GET
	// /api/v1/stand does; an error wrapping ErrSupervisor means the
	// supervisor did not answer. Required.
	Current func(ctx context.Context) (stand.Stand, error)
	// Audit records release and result; required.
	Audit Auditor
	// Confirmations opens the confirmation for apply from a web terminal;
	// nil means none can be asked for there.
	Confirmations Confirmations
	// Base ends the watchers of running jobs when the core stops; nil
	// means context.Background.
	Base context.Context
	// Poll is how often a watcher asks for its job; 0 means 5 s.
	Poll time.Duration
	// Logger nil means slog.Default().
	Logger *slog.Logger
}

// Handler serves PlanPath and ApplyPath (NewHandler).
type Handler struct {
	opts Options
	auth access.Authorizer
	log  *slog.Logger
	mux  *http.ServeMux
	// watchers are the goroutines that wait for the end of a job.
	watchers sync.WaitGroup
}

// NewHandler serves POST PlanPath and POST ApplyPath.
func NewHandler(opts Options, auth access.Authorizer) (*Handler, error) {
	switch {
	case auth == nil:
		return nil, errors.New("transport: handler needs an authorizer")
	case opts.Current == nil:
		return nil, errors.New("transport: handler needs the own stand")
	case opts.Audit == nil:
		return nil, errors.New("transport: handler needs the audit log")
	}
	if opts.Base == nil {
		opts.Base = context.Background()
	}
	opts.Poll = cmp.Or(opts.Poll, defaultPoll)
	h := &Handler{opts: opts, auth: auth, log: cmp.Or(opts.Logger, slog.Default()), mux: http.NewServeMux()}
	h.mux.HandleFunc("POST "+PlanPath, h.plan)
	h.mux.HandleFunc("POST "+ApplyPath, h.apply)
	return h, nil
}

// Wait returns when every watcher has ended; call it after Base ended.
func (h *Handler) Wait() { h.watchers.Wait() }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// Plan is the plan from the target stand to the own one, with its ID and
// the reason why it cannot be applied ("" if it can).
type Plan struct {
	ID      string
	Refusal string
	stand.Result
}

// Compute plans target against current (stand.Plan) and decides whether
// the plan can be applied: only module updates can.
func Compute(target, current stand.Stand) Plan {
	p := Plan{Result: stand.Plan(target, current)}
	p.ID = planID(p.Steps)
	switch {
	case len(p.Blockers) > 0:
		p.Refusal = RefusalBlocked
	case hasStep(p.Steps, stand.StepCoreUpdate):
		p.Refusal = RefusalCoreUpdate
	case hasStep(p.Steps, stand.StepModuleInstall):
		p.Refusal = RefusalInstall
	case len(p.Steps) == 0:
		p.Refusal = RefusalNothing
	}
	return p
}

func hasStep(steps []stand.Step, kind string) bool {
	for _, s := range steps {
		if s.Kind == kind {
			return true
		}
	}
	return false
}

// planID is SHA-256 over the steps, each as kind, module, from and to.
// The plan of an empty list has an ID too.
func planID(steps []stand.Step) string {
	h := sha256.New()
	for _, s := range steps {
		// Plan validates ids and versions: none has a NUL or a newline.
		_, _ = h.Write([]byte(s.Kind + "\x00" + s.Module + "\x00" + s.From + "\x00" + s.To + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// updates are the module updates of p, in the order of the plan.
func (p Plan) updates() []modules.Update {
	var out []modules.Update
	for _, s := range p.Steps {
		if s.Kind == stand.StepModuleUpdate {
			out = append(out, modules.Update{Module: s.Module, Version: s.To})
		}
	}
	return out
}

// terminalSteps are the module updates of p as a confirmation shows them.
func (p Plan) terminalSteps() []terminal.Step {
	var out []terminal.Step
	for _, s := range p.Steps {
		if s.Kind == stand.StepModuleUpdate {
			out = append(out, terminal.Step{Module: s.Module, From: s.From, To: s.To})
		}
	}
	return out
}

// timeout is the time limit of the supervisor's job for n updates.
func timeout(n int) time.Duration { return backupAllTimeout + time.Duration(n)*jobTimeout }

// stepList joins the module updates of p for the audit log, without
// anything but IDs and versions.
func stepList(p Plan) []string {
	var out []string
	for _, u := range p.terminalSteps() {
		out = append(out, u.Module+" "+u.From+"→"+u.To)
	}
	return out
}

// split puts items, joined with ",", into details under key, key_2, …,
// each at most audit.MaxDetailValue characters, as long as the details
// stay within what the audit log takes. Items that do not fit are only
// counted, in key_omitted; the plan ID binds them all the same.
func split(details map[string]string, key string, items []string) {
	n, cur := 1, ""
	for i, it := range items {
		k, v := chunkKey(key, n), it
		if cur != "" {
			v = cur + "," + it
			if utf8.RuneCountInString(v) > audit.MaxDetailValue {
				n++
				k, v = chunkKey(key, n), it
			}
		}
		// Room for the count, in case a later item does not fit.
		trial := maps.Clone(details)
		trial[k], trial[key+"_omitted"] = v, strconv.Itoa(len(items))
		if b, _ := json.Marshal(trial); len(b) > detailsBudget || len(trial) > maxDetailKeys {
			details[key+"_omitted"] = strconv.Itoa(len(items) - i)
			return
		}
		details[k], cur = v, v
	}
}

func chunkKey(key string, n int) string {
	if n == 1 {
		return key
	}
	return key + "_" + strconv.Itoa(n)
}
