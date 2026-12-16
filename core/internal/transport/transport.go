// Package transport applies the module updates, role definitions and the
// club structure of a transport plan (docs/stand.md, "Transport
// anwenden"): the core plans the target stand against its own, a person
// with access.TransportApply releases exactly that plan, confirming the
// reach of every step that hands out roles through groups, the core
// applies the role and structure steps in one transaction under the
// escalation rules and guards of the services, and vos-supervisor runs the
// module updates as one job, a backup of every module first. The core
// records the release and the result in the audit log.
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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

// Endpoints, all for access.TransportApply.
const (
	Prefix    = "/api/v1/transport"
	PlanPath  = Prefix + "/plan"
	ApplyPath = Prefix + "/apply"
	// CoreUpdatePath starts (POST) and shows (GET) the update of the core
	// a plan with core_update needs; CoreUpdateAckPath confirms its result.
	CoreUpdatePath    = Prefix + "/core-update"
	CoreUpdateAckPath = CoreUpdatePath + "/ack"
)

// Refusals of a plan: why it cannot be applied here. "" means it can.
const (
	// RefusalBlocked: the plan has blockers.
	RefusalBlocked = "blocked"
	// RefusalCoreUpdate: the core must be updated first, through
	// CoreUpdatePath; its package brings the catalog with the module
	// versions.
	RefusalCoreUpdate = "core_update_required"
	// RefusalConfig: the plan changes keys of the configuration file. The
	// core never writes /etc/vereinos/core.json (ProtectSystem=strict) and
	// reads it only at start: a person sets them with sudo and restarts
	// the core.
	RefusalConfig = "config_by_hand"
	// RefusalInstall: a module is new; installing needs the consent to its
	// rights in Verwaltung → Module.
	RefusalInstall = "install_by_hand"
	// RefusalNothing: production has the versions and roles of the
	// target already.
	RefusalNothing = "nothing_to_transport"
	// RefusalUnknownRight: a role step adds a right the catalog of
	// production does not have, as its module is missing or older; the
	// module is updated first.
	RefusalUnknownRight = "unknown_right"
	// RefusalMissingRequirement: a role step leaves a right without one of
	// its prerequisites (docs/rollen.md, "Voraussetzungen"); the core does
	// not add them, the stand file is fixed instead. Only applying finds it.
	RefusalMissingRequirement = "missing_requirement"
	// RefusalConfirmationRequired is the answer to an apply without
	// confirm_structure for a plan with structure steps or without the
	// right confirm_reach for a step with a reach; it carries the reach of
	// each. Never a refusal of the plan itself.
	RefusalConfirmationRequired = "confirmation_required"
	// RefusalTooManyRoles: more than MaxRoleSteps role steps.
	RefusalTooManyRoles = "too_many_roles"
)

// MaxRoleSteps is the most role steps one transport has.
const MaxRoleSteps = 64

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
	// maxApplyBody bounds the body of apply: a stand, the plan ID and the
	// confirmations.
	maxApplyBody = stand.MaxSize + 64<<10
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
	// supervisor did not answer. Its departments and groups are replaced
	// by those of the transaction the plan is made in. Required.
	Current func(ctx context.Context) (stand.Stand, error)
	// Audit records release and result; required.
	Audit Auditor
	// Store runs the role and structure steps in one transaction;
	// required.
	Store *store.Store
	// Roles, Departments and Groups apply the role and structure steps
	// in that transaction; required.
	Roles       *roles.Service
	Departments *departments.Service
	Groups      *groups.Service
	// Confirmations opens the confirmation for apply from a web terminal;
	// nil means none can be asked for there.
	Confirmations Confirmations
	// CoreUpdate asks for an update of the core; nil answers
	// updater_missing.
	CoreUpdate CoreUpdater
	// Base ends the watchers of running jobs when the core stops; nil
	// means context.Background.
	Base context.Context
	// Refused, if set, gets the code of every refusal of a structure
	// step (structure_conflict, structure_invalid,
	// too_many_structure_steps) for the error list of the system state.
	Refused func(code string)
	// Poll is how often a watcher asks for its job; 0 means 5 s.
	Poll time.Duration
	// Logger nil means slog.Default().
	Logger *slog.Logger
}

// Handler serves PlanPath, ApplyPath and CoreUpdatePath (NewHandler).
type Handler struct {
	opts Options
	auth access.Authorizer
	log  *slog.Logger
	mux  *routes.Mux
	// watchers are the goroutines that wait for the end of a job.
	watchers sync.WaitGroup
}

// NewHandler serves POST PlanPath, POST ApplyPath and CoreUpdatePath.
func NewHandler(opts Options, auth access.Authorizer) (*Handler, error) {
	switch {
	case auth == nil:
		return nil, errors.New("transport: handler needs an authorizer")
	case opts.Current == nil:
		return nil, errors.New("transport: handler needs the own stand")
	case opts.Audit == nil:
		return nil, errors.New("transport: handler needs the audit log")
	case opts.Store == nil || opts.Roles == nil || opts.Departments == nil || opts.Groups == nil:
		return nil, errors.New("transport: handler needs the store and the services of roles, departments and groups")
	}
	if opts.Base == nil {
		opts.Base = context.Background()
	}
	opts.Poll = cmp.Or(opts.Poll, defaultPoll)
	h := &Handler{opts: opts, auth: auth, log: cmp.Or(opts.Logger, slog.Default()), mux: routes.NewMux()}
	h.mux.HandleFunc("POST "+PlanPath, h.plan)
	h.mux.HandleFunc("POST "+ApplyPath, h.apply)
	h.mux.HandleFunc("POST "+CoreUpdatePath, h.coreUpdate)
	h.mux.HandleFunc("GET "+CoreUpdatePath, h.coreUpdateStatus)
	h.mux.HandleFunc("POST "+CoreUpdateAckPath, h.coreUpdateAck)
	return h, nil
}

// refused hands code to Options.Refused if it is a structure code.
func (h *Handler) refused(code string) {
	switch code {
	case CodeStructureConflict, CodeStructureInvalid, CodeTooManyStructureSteps:
		if h.opts.Refused != nil {
			h.opts.Refused(code)
		}
	}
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
	// changes are the role steps as the roles service applies them.
	changes []roles.Change
	// opts and current are what the plan was made with, so that apply can
	// make it again in its transaction.
	opts    stand.Options
	current stand.Stand
}

// Compute plans target against current (stand.PlanWith) and decides
// whether the plan can be applied: module updates, role and structure
// steps can. known reports whether a right is in the catalog of
// production; nil skips that check. The steps have no reach yet, the ID
// covers them without.
func Compute(target, current stand.Stand, known func(right string) bool, opts stand.Options) Plan {
	p := Plan{Result: stand.PlanWith(target, current, opts), opts: opts, current: current}
	p.ID = planID(p.Steps)
	p.changes = changesOf(p.Steps, target, current)
	switch {
	case len(p.Blockers) > 0:
		p.Refusal = RefusalBlocked
	case hasStep(p.Steps, stand.StepCoreUpdate):
		p.Refusal = RefusalCoreUpdate
	case hasStep(p.Steps, stand.StepConfigSet):
		p.Refusal = RefusalConfig
	case hasStep(p.Steps, stand.StepModuleInstall):
		p.Refusal = RefusalInstall
	case len(p.Steps) == 0:
		p.Refusal = RefusalNothing
	case len(p.changes) > MaxRoleSteps:
		p.Refusal = RefusalTooManyRoles
	case known != nil && slices.ContainsFunc(p.Steps, func(s stand.Step) bool {
		return slices.ContainsFunc(s.Add, func(r string) bool { return !known(r) })
	}):
		p.Refusal = RefusalUnknownRight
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

func isRoleStep(s stand.Step) bool {
	return s.Kind == stand.StepRoleCreate || s.Kind == stand.StepRoleUpdate
}

// changesOf are the role steps of steps as the roles service applies
// them: the whole definition of the target and, for an update, the one
// of current the plan saw.
func changesOf(steps []stand.Step, target, current stand.Stand) []roles.Change {
	want, have := rolesByID(target), rolesByID(current)
	var out []roles.Change
	for _, s := range steps {
		if !isRoleStep(s) {
			continue
		}
		t := want[s.Role]
		c := roles.Change{ID: s.Role, Create: s.Kind == stand.StepRoleCreate, Name: t.Name, Rights: toRights(t.Rights)}
		if cur, ok := have[s.Role]; ok && !c.Create {
			c.FromName, c.FromRights = cur.Name, toRights(cur.Rights)
		}
		out = append(out, c)
	}
	return out
}

func rolesByID(s stand.Stand) map[string]stand.Role {
	m := make(map[string]stand.Role, len(s.Roles))
	for _, r := range s.Roles {
		m[r.ID] = r
	}
	return m
}

func toRights(list []string) []access.Right {
	out := make([]access.Right, 0, len(list))
	for _, r := range list {
		out = append(out, access.Right(r))
	}
	return out
}

// planID is SHA-256 over the steps, each as kind, module, from, to, role,
// the quoted name, the rights to add and to remove, the key, the keys of
// department, fee type, group and parent, the kind and the rule of a
// group, the reach and the confirm key. The plan of an empty list has an
// ID too.
func planID(steps []stand.Step) string {
	h := sha256.New()
	for _, s := range steps {
		// Plan validates ids, keys, versions, values and rights: none has a
		// NUL, a comma, a slash or a newline. The name may have anything;
		// quoted it has neither.
		reach := "-"
		if s.Reach != nil {
			reach = strconv.Itoa(*s.Reach)
		}
		rule := make([]string, 0, len(s.Rule))
		for _, l := range s.Rule {
			rule = append(rule, l.Department+"/"+l.FeeType+"/"+strconv.FormatBool(l.Subtree))
		}
		_, _ = h.Write([]byte(s.Kind + "\x00" + s.Module + "\x00" + s.From + "\x00" + s.To + "\x00" + s.Role + "\x00" +
			strconv.Quote(s.Name) + "\x00" + strings.Join(s.Add, ",") + "\x00" + strings.Join(s.Remove, ",") + "\x00" + s.Key + "\x00" +
			s.Department + "\x00" + s.FeeType + "\x00" + s.Group + "\x00" + s.Parent + "\x00" + s.GroupKind + "\x00" +
			strings.Join(rule, ",") + "\x00" + reach + "\x00" + s.Confirm + "\n"))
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

// terminalRoles are the role steps of p as a confirmation shows them,
// with the number of holders of every role that loses rights.
func (p Plan) terminalRoles(holders map[string]int) []terminal.RoleStep {
	var out []terminal.RoleStep
	for _, s := range p.Steps {
		if isRoleStep(s) {
			out = append(out, terminal.RoleStep{Kind: s.Kind, Role: s.Role, Name: s.Name, Add: s.Add, Remove: s.Remove, Holders: holdersOf(s, holders),
				Reach: s.Reach, Confirm: s.Confirm})
		}
	}
	return out
}

// terminalStructure are the structure steps of p as a confirmation shows
// them: keys, names from the file, rules and the reach with its confirm
// key, and the sensitive rights of the role a binding hands out, as
// target or else production defines it; never a member or an account.
func (p Plan) terminalStructure(target stand.Stand) []terminal.StructureStep {
	var out []terminal.StructureStep
	for _, s := range p.Steps {
		if !s.IsStructure() {
			continue
		}
		ts := terminal.StructureStep{Kind: s.Kind, Department: s.Department, FeeType: s.FeeType, Group: s.Group, Parent: s.Parent,
			GroupKind: s.GroupKind, Role: s.Role, Name: s.Name, Reach: s.Reach, Confirm: s.Confirm}
		for _, l := range s.Rule {
			ts.Rule = append(ts.Rule, terminal.RuleLine(l))
		}
		if s.Kind == stand.StepRoleGroupBind {
			ts.Sensitive = sensitiveOf(s.Role, target, p.current)
		}
		out = append(out, ts)
	}
	return out
}

// sensitiveOf returns the sensitive rights (roles.Sensitive) of role as
// the first of stands that has it defines them.
func sensitiveOf(role string, stands ...stand.Stand) []string {
	for _, st := range stands {
		for _, r := range st.Roles {
			if r.ID != role {
				continue
			}
			var out []string
			for _, right := range r.Rights {
				if roles.Sensitive(access.Right(right)) {
					out = append(out, right)
				}
			}
			return out
		}
	}
	return nil
}

// holdersOf is the number of holders shown for s: only a role_update
// that removes rights has one, nil otherwise.
func holdersOf(s stand.Step, holders map[string]int) *int {
	if s.Kind != stand.StepRoleUpdate || len(s.Remove) == 0 {
		return nil
	}
	n := holders[s.Role]
	return &n
}

// timeout is the time limit of the supervisor's job for n updates.
func timeout(n int) time.Duration { return backupAllTimeout + time.Duration(n)*jobTimeout }

// stepList joins the module updates, the role and the structure steps of
// p for the audit log, without anything but IDs, keys and versions:
// "kasse 2026.10.1→2026.11.0", "role kassenwart", "group jugend", "bind
// kassenwart@jugend". Names, rights and rules are in the entries of the
// services.
func stepList(p Plan) []string {
	var out []string
	for _, u := range p.terminalSteps() {
		out = append(out, u.Module+" "+u.From+"→"+u.To)
	}
	for _, c := range p.changes {
		out = append(out, "role "+c.ID)
	}
	for _, s := range p.Steps {
		if s.IsStructure() {
			out = append(out, stepSubject(s))
		}
	}
	return out
}

// stepSubject names structure step s by its keys: "department tennis",
// "fee_type tennis/voll", "group aktive", "bind trainer@aktive".
func stepSubject(s stand.Step) string {
	switch s.Kind {
	case stand.StepDepartmentCreate, stand.StepDepartmentUpdate:
		return "department " + s.Department
	case stand.StepFeeTypeCreate, stand.StepFeeTypeUpdate:
		return "fee_type " + s.Department + "/" + s.FeeType
	case stand.StepGroupCreate, stand.StepGroupUpdate:
		return "group " + s.Group
	case stand.StepRoleGroupBind:
		return "bind " + s.Role + "@" + s.Group
	}
	return s.Kind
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
