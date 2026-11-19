package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/roles"
	"codeberg.org/oerm/vereinos/core/internal/stand"
	"codeberg.org/oerm/vereinos/core/internal/terminal"
)

// stepJSON is a step of the plan. Role steps have role, name, add and
// remove, and a role_update that removes rights the number of holders of
// the role in production; a config_set has key, from and to.
type stepJSON struct {
	Kind    string   `json:"kind"`
	Module  string   `json:"module"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Role    string   `json:"role"`
	Name    string   `json:"name"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
	Holders *int     `json:"holders,omitempty"`
	Key     string   `json:"key"`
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
		out.Steps = append(out.Steps, stepJSON{Kind: s.Kind, Module: s.Module, From: s.From, To: s.To, Role: s.Role, Name: s.Name,
			Add: orEmpty(s.Add), Remove: orEmpty(s.Remove), Holders: holdersOf(s, holders), Key: s.Key})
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
	p, err := h.auth.Authorize(r, access.TransportApply)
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

// current plans target against the own stand; it answers on failure.
func (h *Handler) current(w http.ResponseWriter, r *http.Request, target stand.Stand) (Plan, bool) {
	cur, err := h.opts.Current(r.Context())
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
	return Compute(target, cur, h.known), true
}

// plan answers POST PlanPath: the body is the target stand, the answer
// its plan against the own stand. It changes nothing.
func (h *Handler) plan(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r); !ok {
		return
	}
	body, ok := readBody(w, r, stand.MaxSize)
	if !ok {
		return
	}
	target, err := stand.Decode(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_stand")
		return
	}
	p, ok := h.current(w, r, target)
	if !ok {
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

// apply answers POST ApplyPath with {"stand":{…},"plan_id":"…"}. A
// browser needs a fresh session and releases the plan at once; a web
// terminal is never fresh and only asks for a confirmation in the
// browser that opened it, which runs RunConfirmed.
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
	var in struct {
		Stand  json.RawMessage `json:"stand"`
		PlanID *string         `json:"plan_id"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.PlanID == nil || !planIDPattern.MatchString(*in.PlanID) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	target, err := stand.Decode(in.Stand)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_stand")
		return
	}
	plan, ok := h.current(w, r, target)
	if !ok {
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
	out := h.release(r.Context(), requester{p: p, via: ViaWeb}, target, plan)
	switch {
	case out.code != "" && out.rolesApplied:
		writeJSON(w, out.status, struct {
			Error        string `json:"error"`
			RolesApplied bool   `json:"roles_applied"`
		}{out.code, true})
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
	holders, err := h.holders(r.Context(), plan)
	if err != nil {
		h.log.ErrorContext(r.Context(), "transport: counting the holders of roles failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	a := terminal.Action{Action: terminal.ActionTransport, PlanID: plan.ID, Steps: plan.terminalSteps(), Roles: plan.terminalRoles(holders),
		Target: stand.Encode(target)}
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
	h.log.InfoContext(r.Context(), "transport: confirmation asked for in a terminal", "confirmation", c.ID, "plan", plan.ID, "updates", len(a.Steps), "roles", len(a.Roles))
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
// terminal.ActionTransport). The core plans once more: if its own stand
// changed since the request, the plan ID differs and nothing is done. A
// plan of role steps only has no job: the job ID is "" and the answer
// {"roles_applied":true,"verified":…}.
func (h *Handler) RunConfirmed(ctx context.Context, p access.Principal, session string, a terminal.Action) (string, any, int, string) {
	target, err := stand.Decode(a.Target)
	if err != nil {
		h.log.ErrorContext(ctx, "transport: the confirmed target is not a stand", "err", err)
		return "", nil, http.StatusInternalServerError, "internal"
	}
	cur, err := h.opts.Current(ctx)
	switch {
	case errors.Is(err, ErrSupervisor):
		h.log.WarnContext(ctx, "transport: the own stand is not known", "err", err)
		return "", nil, http.StatusServiceUnavailable, "supervisor_unavailable"
	case err != nil:
		h.log.ErrorContext(ctx, "transport: building the own stand failed", "err", err)
		return "", nil, http.StatusInternalServerError, "internal"
	}
	plan := Compute(target, cur, h.known)
	if status, code := h.check(plan, a.PlanID); code != "" {
		return "", nil, status, code
	}
	out := h.release(ctx, requester{p: p, via: ViaTerminal, terminal: session}, target, plan)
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
// the terminal session for ViaTerminal.
type requester struct {
	p             access.Principal
	via, terminal string
}

// outcome is what release did: the started job, whether the role steps
// were applied, whether a plan without job is verified, or the status
// and code of a refusal.
type outcome struct {
	job          *modules.Job
	rolesApplied bool
	verified     bool
	status       int
	code         string
}

// release runs plan: with module updates it first checks that the
// supervisor answers and runs no job; it records the release, applies
// all role steps in one transaction as the person who released them, and
// then starts the job and a watcher for its end. Without the entry in
// the audit log nothing changes; when a role step is refused none is
// applied and no job starts. If the job does not start, the roles stay
// applied.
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
	details := map[string]string{"plan_id": plan.ID, "via": rq.via, "target_core": target.Core.Version,
		"updates": strconv.Itoa(len(updates)), "roles": strconv.Itoa(len(plan.changes))}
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
	if len(plan.changes) > 0 {
		if err := h.opts.Roles.ApplyDefinitions(dctx, actor, plan.changes); err != nil {
			status, code := rolesRefusal(err)
			if status == http.StatusInternalServerError {
				h.log.ErrorContext(ctx, "transport: applying the role steps failed; none was applied", "plan", plan.ID, "err", err)
			} else {
				// The error names role ids only, never names or people.
				h.log.InfoContext(ctx, "transport: role steps refused; none was applied", "plan", plan.ID, "code", code, "err", err)
			}
			h.finished(dctx, actor, plan.ID, map[string]string{"result": modules.JobFailed, "code": code, "verified": "false", "roles_applied": "false"})
			return outcome{status: status, code: code}
		}
		out.rolesApplied = true
		h.log.InfoContext(ctx, "transport: role steps applied", "plan", plan.ID, "roles", len(plan.changes), "via", rq.via)
	}
	if len(updates) == 0 {
		out.verified = h.verify(dctx, target)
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

// rolesRefusal is the answer when the roles service refuses the role
// steps: the person may not grant or change these rights (403), a role
// is no longer as planned, a right left the catalog or a role would lack
// a prerequisite (409), or the file has a definition the service does not
// take (400).
func rolesRefusal(err error) (int, string) {
	var ve *roles.ValidationError
	switch {
	case errors.Is(err, access.ErrForbidden):
		return http.StatusForbidden, "roles_forbidden"
	case errors.Is(err, roles.ErrChanged):
		return http.StatusConflict, "plan_changed"
	case errors.As(err, &ve) && ve.Fields["rights"] == roles.CodeUnknownRight:
		return http.StatusConflict, RefusalUnknownRight
	case errors.As(err, &ve) && ve.Fields["rights"] == roles.CodeMissingRequirement:
		return http.StatusConflict, RefusalMissingRequirement
	case errors.As(err, &ve) && ve.Fields["rights"] == roles.CodeConfirmationRequired:
		return http.StatusConflict, RefusalConfirmationRequired
	case errors.As(err, &ve):
		return http.StatusBadRequest, "invalid_stand"
	}
	return http.StatusInternalServerError, "internal"
}

// verify plans target against the stand after the transport: an empty
// plan means it is verified.
func (h *Handler) verify(ctx context.Context, target stand.Stand) bool {
	cur, err := h.opts.Current(ctx)
	if err != nil {
		h.log.Warn("transport: the stand after the transport is not known; not verified", "err", err)
		return false
	}
	return Compute(target, cur, h.known).Refusal == RefusalNothing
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
	verified := job.State == modules.JobSucceeded && h.verify(ctx, w.target)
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
