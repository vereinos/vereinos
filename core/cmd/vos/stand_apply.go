package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/stand"
)

const (
	transportPlanPath  = "/api/v1/transport/plan"
	transportApplyPath = "/api/v1/transport/apply"
	// maxTransportSteps is the most module updates one transport has.
	maxTransportSteps = 32
	// maxRoleSteps is the most role steps one transport has.
	maxRoleSteps = 64
	// maxStructureSteps is the most structure steps the confirmation next
	// to the web terminal shows (terminal.MaxStructureSteps).
	maxStructureSteps = 200
)

var planIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// withDepartmentsHelp is the help of --with-departments of plan and apply.
const withDepartmentsHelp = "also transport departments and fee types (off by default: many clubs maintain them in production)"

// corePlan is the answer of POST transportPlanPath.
type corePlan struct {
	PlanID     string     `json:"plan_id"`
	Applicable bool       `json:"applicable"`
	Refusal    string     `json:"refusal"`
	Steps      []planStep `json:"steps"`
	Blockers   []struct {
		Code, Module, Side, From, To, Key string
	} `json:"blockers"`
	Notes []struct {
		Code, Path string
	} `json:"notes"`
}

// planStep is a step of the core's plan; role steps have role, name, add
// and remove, and holders when the role loses rights; a config_set has
// key, from and to; structure steps have the keys of what they change,
// and reach and confirm when they hand out roles through a group.
type planStep struct {
	Kind, Module, From, To, Role, Name, Key string
	Add, Remove                             []string
	Holders                                 *int
	Department                              string           `json:"department"`
	FeeType                                 string           `json:"fee_type"`
	Group                                   string           `json:"group"`
	Parent                                  string           `json:"parent"`
	GroupKind                               string           `json:"group_kind"`
	Rule                                    []stand.RuleLine `json:"rule"`
	Reach                                   *int             `json:"reach"`
	Confirm                                 string           `json:"confirm"`
}

func (s planStep) step() stand.Step {
	return stand.Step{Kind: s.Kind, Module: s.Module, From: s.From, To: s.To, Role: s.Role, Name: s.Name, Add: s.Add, Remove: s.Remove, Key: s.Key,
		Department: s.Department, FeeType: s.FeeType, Group: s.Group, Parent: s.Parent, GroupKind: s.GroupKind, Rule: s.Rule,
		Reach: s.Reach, Confirm: s.Confirm}
}

// check refuses an answer whose ids or versions do not look like ones: a
// line of the plan must never carry anything else to the terminal.
func (p corePlan) check() error {
	ok := planIDPattern.MatchString(p.PlanID) && p.Applicable == (p.Refusal == "")
	for _, s := range p.Steps {
		ok = ok && validStep(s.step()) && (s.Holders == nil || *s.Holders >= 0)
	}
	valid := func(module, from, to string) bool {
		return (module == "" || stand.IsID(module)) && (from == "" || stand.IsRelease(from)) && (to == "" || stand.IsRelease(to))
	}
	for _, b := range p.Blockers {
		ok = ok && valid(b.Module, b.From, b.To) && stand.IsID(b.Code) && (b.Side == "" || b.Side == stand.SideTarget || b.Side == stand.SideCurrent) &&
			(b.Key == "" || transportableKey(b.Key))
	}
	for _, n := range p.Notes {
		ok = ok && stand.IsID(n.Code) && n.Path == printable(n.Path)
	}
	if !ok {
		return errors.New("unexpected answer from the core")
	}
	return nil
}

func transportableKey(key string) bool {
	return slices.ContainsFunc(stand.TransportableConfig(), func(r stand.ConfigRange) bool { return r.Key == key })
}

// updates counts the module updates of p.
func (p corePlan) updates() int {
	n := 0
	for _, s := range p.Steps {
		if s.Kind == stand.StepModuleUpdate {
			n++
		}
	}
	return n
}

// roles counts the role steps of p.
func (p corePlan) roles() int {
	n := 0
	for _, s := range p.Steps {
		if s.Kind == stand.StepRoleCreate || s.Kind == stand.StepRoleUpdate {
			n++
		}
	}
	return n
}

// hasStructure reports whether p has a step of the club structure.
func (p corePlan) hasStructure() bool {
	return slices.ContainsFunc(p.Steps, func(s planStep) bool { return s.step().IsStructure() })
}

// releasedLine tells what happens after the release of plan p with a
// job.
func releasedLine(p corePlan) string {
	switch {
	case p.hasStructure():
		return "Released; the role and structure steps are applied, the supervisor backs up every module, then updates them one after the other …"
	case p.roles() > 0:
		return "Released; the role steps are applied, the supervisor backs up every module, then updates them one after the other …"
	}
	return "Released; the supervisor backs up every module, then updates them one after the other …"
}

// applyStepLine describes step s of the core's plan in one line.
func applyStepLine(s planStep) string {
	kind, module, from, to := s.Kind, s.Module, s.From, s.To
	switch kind {
	case stand.StepRoleCreate, stand.StepRoleUpdate:
		return roleLine(s.step(), "", s.Holders)
	case stand.StepDepartmentCreate, stand.StepDepartmentUpdate, stand.StepFeeTypeCreate, stand.StepFeeTypeUpdate,
		stand.StepGroupCreate, stand.StepGroupUpdate, stand.StepRoleGroupBind:
		return structureLine(s.step(), "")
	case stand.StepBackup:
		return "backup: the supervisor backs up every module first"
	case stand.StepCoreUpdate:
		return fmt.Sprintf("core_update: core %s -> %s, first and on its own; back to %s if the new core does not start", from, to, from)
	case stand.StepConfigSet:
		return configLine(s.step())
	case stand.StepModuleUpdate:
		return fmt.Sprintf("module_update: %s %s -> %s", module, from, to)
	case stand.StepModuleInstall:
		return fmt.Sprintf("module_install: %s %s, by hand in Administration → Modules", module, to)
	case stand.StepVerify:
		return "verify: the core plans again with its new stand; the plan must be empty"
	}
	return printable(kind)
}

// refusalLines explain why the core does not apply a plan, with the next
// step.
func refusalLines(code string) string {
	switch code {
	case "blocked":
		return "refused: the plan is blocked (lines above); nothing was done"
	case "core_update_required":
		return "the core must be updated first: its package brings the module catalog. vos stand apply updates it\n(with a fresh vos login, not in the web terminal); then run vos stand apply again for the rest."
	case "config_by_hand":
		return "refused: the plan changes settings of the configuration file; the core never writes it and reads it only at start.\nRun the commands of the config_set steps on the server, then run vos stand apply again."
	case "install_by_hand":
		return "refused: a module is new; install it in the web interface under Administration → Modules, where you consent to its rights.\nThen run vos stand apply again."
	case "too_many_updates":
		return fmt.Sprintf("refused: the plan has more than %d module updates; update some by hand (vos-supervisor update <id>) and run vos stand apply again", maxTransportSteps)
	case "unknown_right":
		return "refused: a role gets a right this installation does not know, as its module is missing or older.\nUpdate the module first in the web interface under Administration → Modules, then run vos stand apply again."
	case "missing_requirement":
		return "refused: a role of the stand file lacks a right another of its rights needs, such as \"read members\" for \"change members\" (docs/rollen.md).\nAdd the missing right to the role in the other installation, take the stand file again and run vos stand apply again; nothing was done."
	case "too_many_roles":
		return fmt.Sprintf("refused: the plan has more than %d role steps; change some roles by hand in Administration → Roles and run vos stand apply again", maxRoleSteps)
	case "confirmation_required":
		return "refused: the plan creates or changes departments, fee types or groups, or hands out roles through groups.\n" +
			"Each such step needs a confirmation with the number of people it affects: run vos stand apply in the web terminal\n" +
			"and tick every step in the confirmation in the browser next to it; nothing was done"
	case "too_many_structure_steps":
		return fmt.Sprintf("refused: the plan has more than %d structure steps, more than the confirmation next to the web terminal shows;\n", maxStructureSteps) +
			"release it on the transport page in " + adminTransport + "; nothing was done"
	case "structure_conflict":
		return "refused: production has a department, fee type or group of the same name under another key; rename one of them and run vos stand apply again;\n" +
			"Administration → System lists the refusal with its time; the log of the core names the step; nothing was done"
	case "structure_invalid":
		return "refused: production does not take a step of the club structure, such as a name it does not allow or one entry too many;\n" +
			"Administration → System lists the refusal with its time; the log of the core names the step; nothing was done"
	}
	return fmt.Sprintf("refused (%s); nothing was done", printable(code))
}

// transportJob is a transport job as GET /api/v1/modules/jobs lists it.
type transportJob struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	State  string `json:"state"`
	Code   string `json:"code"`
	Steps  []struct {
		Module, From, To, State, Code string
	} `json:"steps"`
}

// standApply shows the core's plan from its own stand to the target and,
// if the core can apply it, releases exactly that plan: exit 0 done or
// nothing to do, 1 the job failed, 2 wrong usage or an invalid file, 3
// refused, 130 Ctrl-C (docs/stand.md, "Transport anwenden").
func (c *cli) standApply(args []string) error {
	set, flagURL := flags("stand apply")
	withLog := set.Bool("log", false, "after an update of the core, print the log of vos-upgrade")
	withDepts := set.Bool("with-departments", false, withDepartmentsHelp)
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	target, err := readStand("stand apply", pos[0])
	if err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	body := json.RawMessage(stand.Encode(target))
	var planBody any = body
	if *withDepts {
		planBody = struct {
			Stand           json.RawMessage `json:"stand"`
			WithDepartments bool            `json:"with_departments"`
		}{body, true}
	}
	var p corePlan
	if err := cl.do(c.ctx, http.MethodPost, transportPlanPath, planBody, &p); err != nil {
		return transportAPIError(err)
	}
	if err := p.check(); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s -> production (plan of the core)\n", pos[0])
	notes := make([]stand.Note, 0, len(p.Notes))
	for _, n := range p.Notes {
		notes = append(notes, stand.Note{Code: n.Code, Path: n.Path})
	}
	shorter := hasNote(notes, stand.NoteRetentionShorter)
	for i, s := range p.Steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, applyStepLine(s))
		if rights := sensitiveRights(s.step(), stand.Stand{}, target); len(rights) > 0 {
			fmt.Fprintf(&b, "   warning: everyone in group %s gets the sensitive %s\n", s.Group, strings.Join(rights, ", "))
		}
		if s.Kind == stand.StepConfigSet {
			for _, l := range configCommands(s.step(), shorter) {
				fmt.Fprintf(&b, "   %s\n", l)
			}
			if retentionStep(s.step()) && shorter {
				for _, l := range retentionWarning(s.To) {
					fmt.Fprintf(&b, "   %s\n", l)
				}
			}
		}
	}
	for _, bl := range p.Blockers {
		fmt.Fprintf(&b, "blocked: %s\n", blockerLine(stand.Blocker{Code: bl.Code, Module: bl.Module, Side: bl.Side, From: bl.From, To: bl.To, Key: bl.Key}))
	}
	writeNotes(&b, notes, len(p.Steps) > 0, *withDepts)
	switch {
	case p.Refusal == "nothing_to_transport":
		b.WriteString("nothing to transport\n")
	case p.Refusal != "":
		b.WriteString(refusalLines(p.Refusal) + "\n")
	}
	if _, err := fmt.Fprint(c.stdout, b.String()); err != nil {
		return err
	}
	switch p.Refusal {
	case "":
	case "nothing_to_transport":
		return nil
	case "core_update_required":
		return c.updateCore(cl, body, p, *withLog, *withDepts)
	default:
		return exitBlocked
	}

	var ans struct {
		Confirmation *confirmationInfo `json:"confirmation"`
		Job          *transportJob     `json:"job"`
		RolesApplied bool              `json:"roles_applied"`
	}
	in := struct {
		Stand           json.RawMessage `json:"stand"`
		PlanID          string          `json:"plan_id"`
		WithDepartments bool            `json:"with_departments,omitempty"`
	}{body, p.PlanID, *withDepts}
	if err := cl.do(c.ctx, http.MethodPost, transportApplyPath, in, &ans); err != nil {
		return c.applyRefused(err)
	}
	jobID := ""
	switch {
	case ans.Confirmation != nil && validHex(ans.Confirmation.ID):
		until := "?"
		if t, err := time.Parse(time.RFC3339, ans.Confirmation.ExpiresAt); err == nil {
			until = t.UTC().Format("15:04")
		}
		fmt.Fprintf(c.stderr, "Please confirm the plan in the browser next to the terminal (until %s UTC) …\n", until)
		if jobID, err = c.waitConfirmation(cl, ans.Confirmation.ID); err != nil {
			return err
		}
	case ans.Job != nil && validHex(ans.Job.ID):
		jobID = ans.Job.ID
	case ans.RolesApplied:
	default:
		return errors.New("unexpected answer from the core")
	}
	switch {
	case jobID != "":
		fmt.Fprintln(c.stderr, releasedLine(p))
		if err := c.waitTransport(cl, jobID, p.updates()); err != nil {
			return err
		}
	case p.updates() > 0:
		return errors.New("unexpected answer from the core")
	case p.hasStructure():
		fmt.Fprintln(c.stdout, "Role and structure steps applied.")
	default:
		fmt.Fprintln(c.stdout, "Role steps applied.")
	}
	// The core checks the same in its audit log entry; this tells it here.
	var after corePlan
	if err := cl.do(c.ctx, http.MethodPost, transportPlanPath, planBody, &after); err != nil {
		return fmt.Errorf("the transport is done, but the check afterwards failed: %s", describe(transportAPIError(err)))
	}
	if after.Refusal != "nothing_to_transport" {
		return fmt.Errorf("the transport is done, but the plan of the core is not empty yet (%s); run vos stand apply %s again to see it", printable(after.Refusal), printable(pos[0]))
	}
	fmt.Fprintln(c.stdout, "verified: production has the versions, roles and structure of the target")
	return nil
}

// applyRefused explains a refused release; a refusal of the plan ends
// with exit 3.
func (c *cli) applyRefused(err error) error {
	for _, code := range []string{"blocked", "core_update_required", "config_by_hand", "install_by_hand", "nothing_to_transport", "too_many_updates", "unknown_right", "missing_requirement", "too_many_roles",
		"confirmation_required", "too_many_structure_steps", "structure_conflict", "structure_invalid"} {
		if isAPIError(err, http.StatusConflict, code) {
			fmt.Fprintln(c.stdout, refusalLines(code))
			return exitBlocked
		}
	}
	switch {
	case isAPIError(err, http.StatusForbidden, "roles_forbidden"):
		return rolesForbidden(err)
	case isAPIError(err, http.StatusConflict, "plan_changed"):
		return errors.New("the stand of production changed while the plan was shown; nothing was done, run vos stand apply again")
	case isAPIError(err, http.StatusConflict, "busy"):
		return errors.New("the supervisor is running another job; nothing was done, try again when it is done")
	case isAPIError(err, http.StatusConflict, "confirmation_pending"):
		return errors.New("a request waits for its confirmation in the browser already; confirm or reject it there, or wait 2 minutes")
	case isAPIError(err, http.StatusTooManyRequests, "too_many_requests"):
		return errors.New("requests come too fast; wait a moment and run the command again")
	case isAPIError(err, http.StatusForbidden, "reauth_required"), isAPIError(err, http.StatusNotFound, "not_found"),
		isAPIError(err, http.StatusServiceUnavailable, "terminal_unavailable"):
		return errors.New("vos stand apply works only in the web terminal, with a confirmation in the browser next to it")
	}
	return transportAPIError(err)
}

// rolesForbidden explains 403 roles_forbidden: the missing rights for the
// structure when the core names them, else the rules against privilege
// escalation.
func rolesForbidden(err error) error {
	var ae *apiError
	var rights []string
	if errors.As(err, &ae) {
		rights = slices.DeleteFunc(slices.Clone(ae.rights), func(r string) bool { return !stand.IsRight(r) })
	}
	if len(rights) > 0 {
		return fmt.Errorf("refused: the structure steps need the right %s, which you do not have; ask an administrator; nothing was done", listRights(rights, "and"))
	}
	return errors.New("refused: you may not grant rights you do not hold yourself or hand out a role you may not assign (docs/rollen.md); nothing was done")
}

func transportAPIError(err error) error {
	switch {
	case isAPIError(err, http.StatusServiceUnavailable, "supervisor_off"):
		return errors.New("the core runs without the supervisor (supervisor_socket is not set), so it cannot update modules")
	case isAPIError(err, http.StatusServiceUnavailable, "supervisor_unavailable"):
		return errors.New("the core cannot reach the supervisor right now, so it does not know its modules; try again later")
	case isAPIError(err, http.StatusBadRequest, "invalid_stand"):
		return errors.New("the core does not accept the stand file")
	}
	return err
}

// waitTransport follows transport job id and prints a line for every
// step that ended. Ctrl-C only stops the waiting.
func (c *cli) waitTransport(cl *client, id string, updates int) error {
	deadline := time.Now().Add(backupAllTimeout + time.Duration(updates)*jobTimeout + time.Minute)
	t := time.NewTicker(confirmPoll)
	defer t.Stop()
	printed := map[string]bool{}
	for {
		select {
		case <-c.ctx.Done():
			return &interruptedError{"stopped waiting; the transport continues on the server (vos-supervisor list shows the modules)"}
		case <-t.C:
		}
		var out struct {
			Jobs []transportJob `json:"jobs"`
		}
		if err := cl.do(c.ctx, http.MethodGet, modulesJobsPath, nil, &out); err != nil {
			if c.ctx.Err() != nil {
				continue
			}
			return fmt.Errorf("%s; the transport continues", describe(supervisorAPIError(err)))
		}
		var job *transportJob
		for i := range out.Jobs {
			if out.Jobs[i].ID == id && out.Jobs[i].Action == "transport" {
				job = &out.Jobs[i]
			}
		}
		if job == nil {
			return errors.New("the supervisor no longer knows the transport (restarted?); vos-supervisor list shows the modules")
		}
		for _, s := range job.Steps {
			if printed[s.Module] || s.State == "pending" || s.State == "running" {
				continue
			}
			printed[s.Module] = true
			fmt.Fprintln(c.stdout, transportStepLine(s.Module, s.From, s.To, s.State, s.Code))
		}
		switch job.State {
		case "succeeded":
			fmt.Fprintln(c.stdout, "Transport done.")
			return nil
		case "failed":
			return errors.New(transportFailed(job.Code))
		}
		if time.Now().After(deadline) {
			return errors.New("the transport did not end in time; vos-supervisor list shows the modules")
		}
	}
}

// transportStepLine is the line of an ended step; what the supervisor
// sends goes through the same checks as an id or a version.
func transportStepLine(module, from, to, state, code string) string {
	if !manifest.ValidID(module) || (from != "" && !stand.IsRelease(from)) || !stand.IsRelease(to) {
		return "a step with an invalid module or version: " + printable(state)
	}
	switch state {
	case "succeeded":
		return fmt.Sprintf("%s %s -> %s: updated", module, from, to)
	case "failed":
		return fmt.Sprintf("%s %s -> %s: failed (%s); the supervisor rolled it back", module, from, to, printable(code))
	case "skipped":
		return fmt.Sprintf("%s -> %s: skipped", module, to)
	}
	return fmt.Sprintf("%s: %s", module, printable(state))
}

// transportFailed explains why a transport job failed.
func transportFailed(code string) string {
	const kept = "; updates before it stay, the others did not run"
	switch code {
	case "no_recipients":
		return "failed: the backup before the transport needs the key pair of the backups (vos-core backup keygen); nothing was updated"
	case "recipients_unreadable":
		return "failed: the supervisor may not read the recipients file of the backups (sudo chmod 644 /etc/vereinos/backup-recipients.txt); nothing was updated"
	case "catalog_differs":
		return "failed: the catalog of the installed package does not offer a version of the plan; nothing was updated"
	case "not_pinned":
		return "failed: the catalog does not pin an image of the plan to a digest; nothing was updated"
	case "not_newer":
		return "failed: a module is at the version of the plan or newer already; nothing was updated, run vos stand apply again"
	case "consent_required":
		return "failed: an update changes the rights or access of a module and needs the approval in the web interface; nothing was updated"
	case "not_installed":
		return "failed: a module of the plan is no longer installed; nothing was updated"
	case "updating":
		return "failed: an update of a module is unfinished or waits for its restore; the person who runs the server must finish it first"
	case "locked":
		return "failed: another run of the supervisor is active on the server; try again in a few minutes"
	case "interrupted":
		return "failed: the supervisor was stopped before the transport ended" + kept
	}
	return fmt.Sprintf("failed (%s)%s; the log of the supervisor on the server has the details", printable(code), kept)
}
