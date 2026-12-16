package transport

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

// stepJSON is a step of the plan. Role steps have role, name, add and
// remove, and a role_update that removes rights the number of holders of
// the role in production; a config_set has key, from and to. Structure
// steps name keys: department (and fee_type), group, parent, group_kind
// and rule of a new group, the new rule of a group_update. A step that
// hands out roles through a group has reach and confirm.
type stepJSON struct {
	Kind       string     `json:"kind"`
	Module     string     `json:"module"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Role       string     `json:"role"`
	Name       string     `json:"name"`
	Add        []string   `json:"add"`
	Remove     []string   `json:"remove"`
	Holders    *int       `json:"holders,omitempty"`
	Key        string     `json:"key"`
	Department string     `json:"department,omitempty"`
	FeeType    string     `json:"fee_type,omitempty"`
	Group      string     `json:"group,omitempty"`
	Parent     string     `json:"parent,omitempty"`
	GroupKind  string     `json:"group_kind,omitempty"`
	Rule       []ruleJSON `json:"rule,omitempty"`
	Reach      *int       `json:"reach,omitempty"`
	Confirm    string     `json:"confirm,omitempty"`
}

// ruleJSON is a line of a rule, by keys.
type ruleJSON struct {
	Department string `json:"department"`
	Subtree    bool   `json:"subtree"`
	FeeType    string `json:"fee_type"`
}

type blockerJSON struct {
	Code   string `json:"code"`
	Module string `json:"module"`
	Side   string `json:"side"`
	From   string `json:"from"`
	To     string `json:"to"`
	Key    string `json:"key"`
}

type noteJSON struct {
	Code string `json:"code"`
	Path string `json:"path"`
}

type planJSON struct {
	PlanID     string        `json:"plan_id"`
	Applicable bool          `json:"applicable"`
	Refusal    string        `json:"refusal"`
	Steps      []stepJSON    `json:"steps"`
	Blockers   []blockerJSON `json:"blockers"`
	Notes      []noteJSON    `json:"notes"`
}

func toPlanJSON(p Plan, holders map[string]int) planJSON {
	out := planJSON{PlanID: p.ID, Applicable: p.Refusal == "", Refusal: p.Refusal,
		Steps: []stepJSON{}, Blockers: []blockerJSON{}, Notes: []noteJSON{}}
	for _, s := range p.Steps {
		js := stepJSON{Kind: s.Kind, Module: s.Module, From: s.From, To: s.To, Role: s.Role, Name: s.Name,
			Add: orEmpty(s.Add), Remove: orEmpty(s.Remove), Holders: holdersOf(s, holders), Key: s.Key,
			Department: s.Department, FeeType: s.FeeType, Group: s.Group, Parent: s.Parent, GroupKind: s.GroupKind,
			Reach: s.Reach, Confirm: s.Confirm}
		for _, l := range s.Rule {
			js.Rule = append(js.Rule, ruleJSON(l))
		}
		out.Steps = append(out.Steps, js)
	}
	for _, b := range p.Blockers {
		out.Blockers = append(out.Blockers, blockerJSON(b))
	}
	for _, n := range p.Notes {
		out.Notes = append(out.Notes, noteJSON(n))
	}
	return out
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// holders counts the holders of the roles when a step of p removes
// rights; nil otherwise.
func (h *Handler) holders(ctx context.Context, p Plan) (map[string]int, error) {
	if !slices.ContainsFunc(p.Steps, func(s stand.Step) bool { return holdersOf(s, nil) != nil }) {
		return nil, nil
	}
	return h.opts.Roles.HolderCounts(ctx)
}

// known reports whether right is in the catalog of this core.
func (h *Handler) known(right string) bool { return h.opts.Roles.Catalog().Has(access.Right(right)) }

// authorize answers unless the request has access.TransportApply.
func (h *Handler) authorize(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	return h.authorizeRight(w, r, access.TransportApply)
}

// mayReadStructure answers unless the request may see what plan tells
// about the departments and groups of production: their keys, kinds,
// bindings and reach need access.GroupsRead, as GET /api/v1/stand does.
func (h *Handler) mayReadStructure(w http.ResponseWriter, r *http.Request, plan Plan) bool {
	if !plan.showsStructure() {
		return true
	}
	_, ok := h.authorizeRight(w, r, access.GroupsRead)
	return ok
}

// authorizeRight answers unless the request has right.
func (h *Handler) authorizeRight(w http.ResponseWriter, r *http.Request, right access.Right) (access.Principal, bool) {
	p, err := h.auth.Authorize(r, right)
	switch {
	case err == nil:
		return p, true
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	default:
		h.log.ErrorContext(r.Context(), "transport: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
	return access.Principal{}, false
}

// readBody reads at most limit bytes; it answers 413 for more.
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

// planIn plans target against cur with the departments and groups read in
// q, and adds the reach of its steps.
func (h *Handler) planIn(ctx context.Context, q Querier, target, cur stand.Stand, opts stand.Options) (Plan, error) {
	c, err := readClub(ctx, q)
	if err != nil {
		return Plan{}, err
	}
	cur.Departments, cur.Groups = c.stand()
	p := Compute(target, cur, h.known, opts)
	if len(p.Blockers) == 0 {
		if err := h.addReach(ctx, q, &p, c); err != nil {
			return Plan{}, err
		}
	}
	return p, nil
}

// planned plans target against the own stand in a read transaction: the
// structure and the reach come from one snapshot, and no writer of the
// core waits for the plan. release plans again in its write transaction.
func (h *Handler) planned(ctx context.Context, target stand.Stand, opts stand.Options) (Plan, error) {
	cur, err := h.opts.Current(ctx)
	if err != nil {
		return Plan{}, err
	}
	var p Plan
	err = h.opts.Store.ReadTx(ctx, func(tx *sql.Tx) error {
		var err error
		p, err = h.planIn(ctx, tx, target, cur, opts)
		return err
	})
	if err != nil {
		return Plan{}, err
	}
	return p, nil
}

// current plans target against the own stand; it answers on failure.
func (h *Handler) current(w http.ResponseWriter, r *http.Request, target stand.Stand, opts stand.Options) (Plan, bool) {
	p, err := h.planned(r.Context(), target, opts)
	switch {
	case errors.Is(err, ErrSupervisor):
		h.log.WarnContext(r.Context(), "transport: the own stand is not known", "err", err)
		writeError(w, http.StatusServiceUnavailable, "supervisor_unavailable")
		return Plan{}, false
	case err != nil:
		h.log.ErrorContext(r.Context(), "transport: building the own stand failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return Plan{}, false
	}
	return p, true
}

// readPlanBody reads the body of plan: a stand, or
// {"stand":{…},"with_departments":true}.
func readPlanBody(body []byte) (stand.Stand, stand.Options, bool) {
	var probe struct {
		Stand json.RawMessage `json:"stand"`
	}
	if json.Unmarshal(body, &probe) != nil {
		return stand.Stand{}, stand.Options{}, false
	}
	var opts stand.Options
	if probe.Stand != nil {
		var in struct {
			Stand           json.RawMessage `json:"stand"`
			WithDepartments bool            `json:"with_departments"`
		}
		if !decodeStrict(body, &in) {
			return stand.Stand{}, stand.Options{}, false
		}
		body, opts.WithDepartments = in.Stand, in.WithDepartments
	}
	target, err := stand.Decode(body)
	return target, opts, err == nil
}

// decodeStrict decodes one JSON value without unknown fields and without
// anything after it.
func decodeStrict(body []byte, v any) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return false
	}
	_, err := dec.Token()
	return errors.Is(err, io.EOF)
}

// plan answers POST PlanPath: the body is the target stand (or an object
// with it and with_departments), the answer its plan against the own
// stand with the reach of its steps. It changes nothing.
func (h *Handler) plan(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r); !ok {
		return
	}
	body, ok := readBody(w, r, stand.MaxSize+1<<10)
	if !ok {
		return
	}
	target, opts, ok := readPlanBody(body)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_stand")
		return
	}
	p, ok := h.current(w, r, target, opts)
	if !ok || !h.mayReadStructure(w, r, p) {
		return
	}
	holders, err := h.holders(r.Context(), p)
	if err != nil {
		h.log.ErrorContext(r.Context(), "transport: counting the holders of roles failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, toPlanJSON(p, holders))
}

// applyRequest is the body of apply.
type applyRequest struct {
	Stand            json.RawMessage `json:"stand"`
	PlanID           *string         `json:"plan_id"`
	WithDepartments  bool            `json:"with_departments"`
	ConfirmStructure bool            `json:"confirm_structure"`
	ConfirmReach     map[string]int  `json:"confirm_reach"`
}

// confirmationJSON is the answer 409 confirmation_required: the reach of
// every step that needs a confirmation, by its confirm key.
type confirmationJSON struct {
	Error string         `json:"error"`
	Reach map[string]int `json:"reach"`
}

// apply answers POST ApplyPath with {"stand":{…},"plan_id":"…"} and, for
// a plan with structure steps, "confirm_structure":true and
// "confirm_reach":{"<confirm>":N} for every step with a reach;
// "with_departments" as for plan. A browser needs a fresh session and
// releases the plan at once; a web terminal is never fresh and only asks
// for a confirmation in the browser that opened it, which shows the
// structure steps with their reach and runs RunConfirmed.
func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r)
	if !ok {
		return
	}
	tid, viaTerminal := auth.TerminalOf(r.Context())
	if !viaTerminal && !p.Fresh {
		writeError(w, http.StatusForbidden, "reauth_required")
		return
	}
	body, ok := readBody(w, r, maxApplyBody)
	if !ok {
		return
	}
	var in applyRequest
	if !decodeStrict(body, &in) || in.PlanID == nil || !planIDPattern.MatchString(*in.PlanID) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	target, err := stand.Decode(in.Stand)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_stand")
		return
	}
	plan, ok := h.current(w, r, target, stand.Options{WithDepartments: in.WithDepartments})
	if !ok || !h.mayReadStructure(w, r, plan) {
		return
	}
	if status, code := h.check(plan, *in.PlanID); code != "" {
		writeError(w, status, code)
		return
	}
	if viaTerminal {
		h.ask(w, r, tid, target, plan)
		return
	}
	conf := confirmation{structure: in.ConfirmStructure, reach: in.ConfirmReach}
	if !plan.confirmed(conf.structure, conf.reach) {
		writeJSON(w, http.StatusConflict, confirmationJSON{RefusalConfirmationRequired, plan.reaches()})
		return
	}
	out := h.release(r.Context(), requester{p: p, via: ViaWeb, confirm: conf}, target, plan)
	switch {
	case out.code != "" && out.rolesApplied:
		writeJSON(w, out.status, struct {
			Error        string `json:"error"`
			RolesApplied bool   `json:"roles_applied"`
		}{out.code, true})
	case out.code == RefusalConfirmationRequired:
		// The reach changed between the check and the transaction.
		writeJSON(w, out.status, confirmationJSON{out.code, out.reach})
	case out.code != "" && len(out.rights) > 0:
		writeJSON(w, out.status, struct {
			Error  string         `json:"error"`
			Rights []access.Right `json:"rights"`
		}{out.code, out.rights})
	case out.code != "":
		writeError(w, out.status, out.code)
	case out.job != nil:
		writeJSON(w, http.StatusAccepted, struct {
			Job          any  `json:"job"`
			RolesApplied bool `json:"roles_applied"`
		}{modules.ToJobJSON(*out.job), out.rolesApplied})
	default:
		writeJSON(w, http.StatusOK, rolesOnlyJSON{RolesApplied: true, Verified: out.verified})
	}
}

// rolesOnlyJSON is the answer to a plan of role steps only.
type rolesOnlyJSON struct {
	RolesApplied bool `json:"roles_applied"`
	Verified     bool `json:"verified"`
}

// check refuses plan unless it is the plan with ID id and can be applied
// here: module updates need the supervisor.
func (h *Handler) check(plan Plan, id string) (int, string) {
	switch {
	case plan.ID != id:
		return http.StatusConflict, "plan_changed"
	case plan.Refusal != "":
		return http.StatusConflict, plan.Refusal
	case len(plan.updates()) > modules.MaxSteps:
		return http.StatusConflict, "too_many_updates"
	case len(plan.updates()) > 0 && h.opts.Supervisor == nil:
		return http.StatusServiceUnavailable, "supervisor_off"
	}
	return 0, ""
}

// ask opens the confirmation of plan in the browser next to terminal tid.
func (h *Handler) ask(w http.ResponseWriter, r *http.Request, tid string, target stand.Stand, plan Plan) {
	if h.opts.Confirmations == nil {
		writeError(w, http.StatusServiceUnavailable, "terminal_unavailable")
		return
	}
	structure := plan.terminalStructure(target)
	if len(structure) > terminal.MaxStructureSteps {
		h.refused(CodeTooManyStructureSteps)
		writeError(w, http.StatusConflict, CodeTooManyStructureSteps)
		return
	}
	holders, err := h.holders(r.Context(), plan)
	if err != nil {
		h.log.ErrorContext(r.Context(), "transport: counting the holders of roles failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	a := terminal.Action{Action: terminal.ActionTransport, PlanID: plan.ID, Steps: plan.terminalSteps(), Roles: plan.terminalRoles(holders),
		Structure: structure, WithDepartments: plan.opts.WithDepartments, Target: stand.Encode(target)}
	c, err := h.opts.Confirmations.Request(r.Context(), tid, a)
	switch {
	case errors.Is(err, terminal.ErrConfirmationPending):
		writeError(w, http.StatusConflict, "confirmation_pending")
		return
	case errors.Is(err, terminal.ErrTooSoon):
		writeError(w, http.StatusTooManyRequests, "too_many_requests")
		return
	case errors.Is(err, terminal.ErrNoTerminal):
		writeError(w, http.StatusNotFound, "not_found")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "transport: asking for a confirmation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.log.InfoContext(r.Context(), "transport: confirmation asked for in a terminal", "confirmation", c.ID, "plan", plan.ID, "updates", len(a.Steps), "roles", len(a.Roles), "structure", len(a.Structure))
	writeJSON(w, http.StatusAccepted, struct {
		Confirmation any `json:"confirmation"`
	}{struct {
		ID        string `json:"id"`
		Action    string `json:"action"`
		PlanID    string `json:"plan_id"`
		ExpiresAt string `json:"expires_at"`
	}{c.ID, a.Action, plan.ID, c.ExpiresAt.UTC().Format(time.RFC3339)}})
}

// CodeRolesAppliedOnly is the code of a transport confirmed in the
// browser for a web terminal whose role steps were applied but whose job
// did not start (the supervisor was busy or did not answer).
const CodeRolesAppliedOnly = "roles_applied_only"

// RunConfirmed applies the transport a person confirmed in the browser
// for terminal session session, as p (terminal.RunFunc for
// terminal.ActionTransport). The core plans once more, with the
// departments if the request had them: if its own stand changed since the
// request, the plan ID differs and nothing is done. The browser must
// confirm the structure steps and the reach of every step that has one,
// as the new plan has them (409 confirmation_required); release checks
// both once more in its write transaction. A plan of role steps only has
// no job: the job ID is "" and the answer
// {"roles_applied":true,"verified":…}.
func (h *Handler) RunConfirmed(ctx context.Context, p access.Principal, session string, a terminal.Action) (string, any, int, string) {
	target, err := stand.Decode(a.Target)
	if err != nil {
		h.log.ErrorContext(ctx, "transport: the confirmed target is not a stand", "err", err)
		return "", nil, http.StatusInternalServerError, "internal"
	}
	plan, err := h.planned(ctx, target, stand.Options{WithDepartments: a.WithDepartments})
	switch {
	case errors.Is(err, ErrSupervisor):
		h.log.WarnContext(ctx, "transport: the own stand is not known", "err", err)
		return "", nil, http.StatusServiceUnavailable, "supervisor_unavailable"
	case err != nil:
		h.log.ErrorContext(ctx, "transport: building the own stand failed", "err", err)
		return "", nil, http.StatusInternalServerError, "internal"
	}
	if status, code := h.check(plan, a.PlanID); code != "" {
		return "", nil, status, code
	}
	conf := confirmation{structure: a.ConfirmStructure, reach: a.ConfirmReach}
	if !plan.confirmed(conf.structure, conf.reach) {
		return "", nil, http.StatusConflict, RefusalConfirmationRequired
	}
	out := h.release(ctx, requester{p: p, via: ViaTerminal, terminal: session, confirm: conf}, target, plan)
	switch {
	case out.code != "" && out.rolesApplied:
		return "", nil, out.status, CodeRolesAppliedOnly
	case out.code != "":
		return "", nil, out.status, out.code
	case out.job != nil:
		return out.job.ID, modules.ToJobJSON(*out.job), 0, ""
	}
	return "", rolesOnlyJSON{RolesApplied: true, Verified: out.verified}, 0, ""
}

// requester is who released a transport and how; terminal is the ID of
// the terminal session for ViaTerminal, confirm what the person confirmed.
type requester struct {
	p             access.Principal
	via, terminal string
	confirm       confirmation
}

// confirmation is what a release confirms: confirm_structure and the
// reach by confirm key.
type confirmation struct {
	structure bool
	reach     map[string]int
}

// errNotConfirmed means the plan in the write transaction needs a
// confirmation the release does not give (409 confirmation_required).
var errNotConfirmed = errors.New("transport: the release does not confirm the plan")

// outcome is what release did: the started job, whether the role steps
// were applied, whether a plan without job is verified, or the status
// and code of a refusal.
type outcome struct {
	job          *modules.Job
	rolesApplied bool
	verified     bool
	status       int
	code         string
	// rights are the missing rights of a structure step for
	// roles_forbidden; none for the rules against privilege escalation.
	rights []access.Right
	// reach is the reach of the plan for confirmation_required.
	reach map[string]int
}

// release runs plan: with module updates it first checks that the
// supervisor answers and runs no job; it records the release, plans once
// more and applies all role and structure steps in one transaction as the
// person who released them, and then starts the job and a watcher for
// its end. Without the entry in the audit log nothing changes; when the
// plan changed or a step is refused none is applied and no job starts.
// If the job does not start, the roles and the structure stay applied.
func (h *Handler) release(ctx context.Context, rq requester, target stand.Stand, plan Plan) outcome {
	updates := plan.updates()
	if len(updates) > 0 {
		jobs, err := h.opts.Supervisor.Jobs(ctx)
		if err != nil {
			h.log.WarnContext(ctx, "transport: asking the supervisor for its jobs failed; nothing was done", "plan", plan.ID, "err", err)
			return outcome{status: http.StatusServiceUnavailable, code: "supervisor_unavailable"}
		}
		if slices.ContainsFunc(jobs, func(j modules.Job) bool { return j.State == modules.JobRunning }) {
			return outcome{status: http.StatusConflict, code: "busy"}
		}
	}
	actor := audit.Actor{Type: audit.ActorUser, ID: rq.p.ID}
	tgt := audit.Target{Type: "transport", ID: plan.ID}
	depts, fees, grps, binds := plan.counts()
	details := map[string]string{"plan_id": plan.ID, "via": rq.via, "target_core": target.Core.Version,
		"updates": strconv.Itoa(len(updates)), "roles": strconv.Itoa(len(plan.changes)),
		"departments": strconv.Itoa(depts), "fee_types": strconv.Itoa(fees), "groups": strconv.Itoa(grps), "bindings": strconv.Itoa(binds)}
	if rq.via == ViaTerminal {
		details["terminal"] = rq.terminal
	}
	split(details, "steps", stepList(plan))
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: actor, Action: ActionApply, Target: tgt, Details: details}); err != nil {
		h.log.ErrorContext(ctx, "transport: recording the release failed; nothing was done", "plan", plan.ID, "err", err)
		return outcome{status: http.StatusInternalServerError, code: "internal"}
	}
	dctx := context.WithoutCancel(ctx)
	var out outcome
	if len(plan.changes) > 0 || plan.hasStructure() {
		err := h.opts.Store.Tx(dctx, func(tx *sql.Tx) error {
			again, err := h.planIn(dctx, tx, target, plan.current, plan.opts)
			switch {
			case err != nil:
				return err
			case again.ID != plan.ID:
				return errPlanChanged
			case !again.confirmed(rq.confirm.structure, rq.confirm.reach):
				return errNotConfirmed
			}
			return h.applyIn(dctx, tx, actor, again)
		})
		if err != nil {
			status, code := applyRefusal(err)
			h.refused(code)
			if status == http.StatusInternalServerError {
				h.log.ErrorContext(ctx, "transport: applying the role and structure steps failed; none was applied", "plan", plan.ID, "err", err)
			} else {
				// The error names ids, keys and fields only, never names or people.
				h.log.InfoContext(ctx, "transport: role and structure steps refused; none was applied", "plan", plan.ID, "code", code, "err", err)
			}
			h.finished(dctx, actor, plan.ID, map[string]string{"result": modules.JobFailed, "code": code, "verified": "false", "roles_applied": "false"})
			var fe *access.ForbiddenError
			if !errors.As(err, &fe) {
				fe = &access.ForbiddenError{}
			}
			out := outcome{status: status, code: code, rights: fe.Rights}
			if code == RefusalConfirmationRequired {
				out.reach = plan.reaches()
			}
			return out
		}
		out.rolesApplied = true
		h.log.InfoContext(ctx, "transport: role and structure steps applied", "plan", plan.ID, "roles", len(plan.changes),
			"departments", depts, "fee_types", fees, "groups", grps, "bindings", binds, "via", rq.via)
	}
	if len(updates) == 0 {
		out.verified = h.verify(dctx, target, plan.opts)
		h.finished(dctx, actor, plan.ID, map[string]string{"result": modules.JobSucceeded, "code": "",
			"verified": strconv.FormatBool(out.verified), "roles_applied": "true"})
		return out
	}
	job, err := h.opts.Supervisor.StartJob(dctx, modules.JobRequest{Action: modules.ActionTransport, Updates: updates})
	if err != nil {
		out.status, out.code = http.StatusServiceUnavailable, "supervisor_unavailable"
		if errors.Is(err, modules.ErrBusy) {
			out.status, out.code = http.StatusConflict, "busy"
		} else {
			h.log.WarnContext(ctx, "transport: starting the job failed", "plan", plan.ID, "err", err)
		}
		h.finished(dctx, actor, plan.ID, map[string]string{"result": modules.JobFailed, "code": out.code, "verified": "false",
			"roles_applied": strconv.FormatBool(out.rolesApplied)})
		return out
	}
	h.log.InfoContext(ctx, "transport: job started", "job", job.ID, "plan", plan.ID, "updates", len(job.Steps), "via", rq.via)
	h.watch(job, watched{actor: actor, target: target, plan: plan, rolesApplied: out.rolesApplied})
	out.job = &job
	return out
}

// applyRefusal is the answer when the role and structure steps are not
// applied: the person may not grant or change these rights, assign a
// role or write the structure (403), production is no longer as planned
// (409 plan_changed), a right left the catalog or a role would lack a
// prerequisite (409), a name is taken or a limit of production is reached
// (409 structure_conflict, structure_invalid), or the file has a
// definition the service does not take (400).
func applyRefusal(err error) (int, string) {
	var (
		ve   *roles.ValidationError
		ce   *roles.ConfirmationError
		dve  *departments.ValidationError
		dce  *departments.ConflictError
		gve  *groups.ValidationError
		gce  *groups.ConflictError
		dIn  *departments.InUseError
		code string
	)
	switch {
	case errors.Is(err, access.ErrForbidden), errors.Is(err, roles.ErrAdminNotAllowed):
		return http.StatusForbidden, "roles_forbidden"
	case errors.Is(err, errNotConfirmed):
		return http.StatusConflict, RefusalConfirmationRequired
	case errors.Is(err, errPlanChanged), errors.Is(err, roles.ErrChanged), errors.As(err, &ce),
		errors.Is(err, roles.ErrNotFound), errors.Is(err, roles.ErrGroupNotFound),
		errors.Is(err, departments.ErrNotFound), errors.Is(err, groups.ErrNotFound):
		return http.StatusConflict, "plan_changed"
	case errors.As(err, &ve) && ve.Fields["rights"] == roles.CodeUnknownRight:
		return http.StatusConflict, RefusalUnknownRight
	case errors.As(err, &ve) && ve.Fields["rights"] == roles.CodeMissingRequirement:
		return http.StatusConflict, RefusalMissingRequirement
	case errors.As(err, &ve) && ve.Fields["rights"] == roles.CodeConfirmationRequired:
		return http.StatusConflict, RefusalConfirmationRequired
	case errors.As(err, &ve) && ve.Fields["group"] != "":
		code = CodeStructureInvalid
	case errors.As(err, &ve):
		return http.StatusBadRequest, "invalid_stand"
	case errors.As(err, &dce), errors.As(err, &gce):
		code = CodeStructureConflict
	case errors.As(err, &dve), errors.As(err, &gve), errors.As(err, &dIn):
		code = CodeStructureInvalid
	default:
		return http.StatusInternalServerError, "internal"
	}
	return http.StatusConflict, code
}

// Codes of apply when the services refuse a structure step.
const (
	// CodeStructureConflict: a name or key is taken in production, such
	// as a department of the same name under the same parent with another
	// key.
	CodeStructureConflict = "structure_conflict"
	// CodeStructureInvalid: production refuses a structure step, such as
	// a name with characters it does not take or a limit reached.
	CodeStructureInvalid = "structure_invalid"
	// CodeTooManyStructureSteps: from a web terminal, a plan with more
	// structure steps than the confirmation next to it shows
	// (terminal.MaxStructureSteps); the transport page applies it.
	CodeTooManyStructureSteps = "too_many_structure_steps"
)

// verify plans target against the stand after the transport: an empty
// plan means it is verified.
func (h *Handler) verify(ctx context.Context, target stand.Stand, opts stand.Options) bool {
	p, err := h.planned(ctx, target, opts)
	if err != nil {
		h.log.Warn("transport: the stand after the transport is not known; not verified", "err", err)
		return false
	}
	return p.Refusal == RefusalNothing
}

// finished records transport.finished for the plan with ID planID with
// details and the plan ID.
func (h *Handler) finished(ctx context.Context, actor audit.Actor, planID string, details map[string]string) {
	details["plan_id"], details["reported_by"] = planID, audit.ActorSystem
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: actor, Action: ActionFinished,
		Target: audit.Target{Type: "transport", ID: planID}, Details: details}); err != nil {
		h.log.Error("transport: recording the end of the transport failed", "plan", planID, "err", err)
	}
}

// watched is what the watcher of a job needs to record its end.
type watched struct {
	actor        audit.Actor
	target       stand.Stand
	plan         Plan
	rolesApplied bool
}

// watch asks for job every Poll until it ends, at most its time limit and
// a minute, and then records transport.finished. If the core stops
// first, the entry is missing; the log of the supervisor has the result.
func (h *Handler) watch(job modules.Job, w watched) {
	h.watchers.Add(1)
	go func() {
		defer h.watchers.Done()
		base := h.opts.Base
		deadline := time.Now().Add(timeout(len(job.Steps)) + time.Minute)
		t := time.NewTicker(h.opts.Poll)
		defer t.Stop()
		for {
			select {
			case <-base.Done():
				h.log.Warn("transport: the core stops before the job ended; transport.finished is not recorded", "job", job.ID)
				return
			case <-t.C:
			}
			if time.Now().After(deadline) {
				h.log.Warn("transport: the job did not end in time; transport.finished is not recorded", "job", job.ID)
				return
			}
			jobs, err := h.opts.Supervisor.Jobs(base)
			if err != nil {
				h.log.Warn("transport: asking for the job failed; trying again", "job", job.ID, "err", err)
				continue
			}
			i := indexOf(jobs, job.ID)
			switch {
			case i < 0:
				h.log.Warn("transport: the supervisor no longer knows the job; transport.finished is not recorded", "job", job.ID)
				return
			case jobs[i].State == modules.JobRunning:
				continue
			}
			h.finish(base, jobs[i], w)
			return
		}
	}()
}

func indexOf(jobs []modules.Job, id string) int {
	for i, j := range jobs {
		if j.ID == id && j.Action == modules.ActionTransport {
			return i
		}
	}
	return -1
}

// finish records the end of job: after success the core plans the target
// against its new stand, and an empty plan means the transport is
// verified.
func (h *Handler) finish(ctx context.Context, job modules.Job, w watched) {
	verified := job.State == modules.JobSucceeded && h.verify(ctx, w.target, w.plan.opts)
	// plan_id and reported_by first: split keeps room for them.
	details := map[string]string{"plan_id": w.plan.ID, "job": job.ID, "result": job.State, "code": job.Code,
		"verified": strconv.FormatBool(verified), "roles_applied": strconv.FormatBool(w.rolesApplied), "reported_by": audit.ActorSystem}
	states := make([]string, 0, len(job.Steps))
	for _, s := range job.Steps {
		st := s.Module + "=" + s.State
		if s.Code != "" {
			st += ":" + s.Code
		}
		states = append(states, st)
	}
	split(details, "steps", states)
	h.finished(ctx, w.actor, w.plan.ID, details)
	h.log.Info("transport: job ended", "job", job.ID, "result", job.State, "code", job.Code, "verified", verified)
}

type errorJSON struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorJSON{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
