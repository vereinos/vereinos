package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// The commands of vos-supervisor that change something: the shell only
// asks, the browser next to the terminal confirms each action, with a
// fresh second factor (docs/terminal.md, "Supervisor-Befehle in der
// Shell").

const (
	modulesJobsPath  = modulesPath + "/jobs"
	confirmationPath = "/api/v1/terminal/confirmations/"
	// jobTimeout and backupAllTimeout are the time limits of the
	// supervisor's jobs; the command waits a minute longer.
	jobTimeout       = 15 * time.Minute
	backupAllTimeout = 60 * time.Minute
	// deleteTimeout bounds the DELETE after Ctrl-C.
	deleteTimeout = 5 * time.Second
)

// confirmPoll is how often the command asks for the state; tests shorten it.
var confirmPoll = time.Second

// interruptedError ends a command after Ctrl-C with exit code 130.
type interruptedError struct{ msg string }

func (e *interruptedError) Error() string { return e.msg }

// supervisorAction is start <id> or stop <id>.
func (c *cli) supervisorAction(action string, args []string) error {
	set, flagURL := flags(action)
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	id := pos[0]
	if !manifest.ValidID(id) {
		return usagef("%s: %q is not a module ID", action, printable(id))
	}
	return c.runAction(*flagURL, actionTarget{action: action, module: id}, modulesPath+"/"+id+"/"+action, nil)
}

// supervisorBackupCreate is backup create <id>|--all, without the options
// of the real command: the job takes its defaults.
func (c *cli) supervisorBackupCreate(args []string) error {
	set, flagURL := flags("backup create")
	all := set.Bool("all", false, "every module with a database of its own")
	pos, err := parseRange(set, args, 0, 1)
	if err != nil {
		return err
	}
	switch {
	case *all && len(pos) == 1:
		return usagef("backup create: either --all or one module ID, not both")
	case *all:
		return c.runAction(*flagURL, actionTarget{action: "backup", all: true}, moduleBackupsPath, map[string]any{"all": true})
	case len(pos) == 0:
		return usagef("backup create: a module ID or --all expected")
	case !manifest.ValidID(pos[0]):
		return usagef("backup create: %q is not a module ID", printable(pos[0]))
	}
	return c.runAction(*flagURL, actionTarget{action: "backup", module: pos[0]}, moduleBackupsPath, map[string]any{"module": pos[0]})
}

// actionTarget is what a command asks for.
type actionTarget struct {
	action, module string
	all            bool
}

func (a actionTarget) timeout() time.Duration {
	if a.all {
		return backupAllTimeout
	}
	return jobTimeout
}

// done is the line after a successful job.
func (a actionTarget) done() string {
	switch {
	case a.all:
		return "Every module with a database of its own is backed up."
	case a.action == "start":
		return fmt.Sprintf("Module %s is running.", a.module)
	case a.action == "stop":
		return fmt.Sprintf("Module %s is stopped.", a.module)
	}
	return fmt.Sprintf("Module %s is backed up.", a.module)
}

type confirmationInfo struct {
	ID        string `json:"id"`
	ExpiresAt string `json:"expires_at"`
	State     string `json:"state"`
	Job       string `json:"job"`
	Code      string `json:"code"`
	// Done: confirmed and run without a job (a transport of role steps
	// only).
	Done bool `json:"done"`
}

type jobInfo struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Code  string `json:"code"`
}

// runAction asks the core for the action, waits for the confirmation in
// the browser and then for the end of the job.
func (c *cli) runAction(flagURL string, a actionTarget, path string, body any) error {
	cl, err := c.signedIn(flagURL)
	if err != nil {
		return err
	}
	var ans struct {
		Confirmation *confirmationInfo `json:"confirmation"`
		Job          *jobInfo          `json:"job"`
	}
	if err := cl.do(c.ctx, http.MethodPost, path, body, &ans); err != nil {
		return actionAPIError(err, a)
	}
	jobID := ""
	switch {
	case ans.Confirmation != nil && validHex(ans.Confirmation.ID):
		until := "?"
		if t, err := time.Parse(time.RFC3339, ans.Confirmation.ExpiresAt); err == nil {
			until = t.UTC().Format("15:04")
		}
		fmt.Fprintf(c.stderr, "Please confirm in the browser next to the terminal (until %s UTC) …\n", until)
		if jobID, err = c.waitConfirmation(cl, ans.Confirmation.ID); err != nil {
			return err
		}
	case ans.Job != nil && ans.Job.ID != "":
		// A fresh session outside the web terminal starts the job at once.
		jobID = ans.Job.ID
	default:
		return errors.New("unexpected answer from the core")
	}
	fmt.Fprintln(c.stderr, "Confirmed; the supervisor is working …")
	return c.waitJob(cl, jobID, a)
}

// waitConfirmation asks for the state of confirmation id until the
// browser confirmed it and returns the ID of the job. Ctrl-C cancels it.
func (c *cli) waitConfirmation(cl *client, id string) (string, error) {
	path := confirmationPath + id
	t := time.NewTicker(confirmPoll)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			ctx, cancel := context.WithTimeout(context.Background(), deleteTimeout)
			err := cl.do(ctx, http.MethodDelete, path, nil, nil)
			cancel()
			if isAPIError(err, http.StatusConflict, "confirmation_closed") {
				return "", &interruptedError{"stopped waiting; the request was answered in the browser already, a confirmed job continues (vos-supervisor list)"}
			}
			return "", &interruptedError{"cancelled; nothing was done"}
		case <-t.C:
		}
		var st confirmationInfo
		if err := cl.do(c.ctx, http.MethodGet, path, nil, &st); err != nil {
			if c.ctx.Err() != nil {
				continue
			}
			if isAPIError(err, http.StatusNotFound, "") {
				return "", errors.New("the request is gone (the terminal was reopened?); nothing was done")
			}
			return "", err
		}
		switch st.State {
		case "pending":
		case "confirmed":
			if st.Job != "" || st.Done {
				return st.Job, nil
			}
		case "rejected":
			return "", errors.New("rejected in the browser; nothing was done")
		case "expired":
			return "", errors.New("nobody confirmed in time (2 minutes); nothing was done, run the command again")
		case "cancelled":
			return "", errors.New("the request was cancelled; nothing was done")
		case "failed":
			return "", errors.New(refusedMessage(st.Code))
		default:
			return "", fmt.Errorf("unexpected state %q from the core", printable(st.State))
		}
	}
}

// waitJob waits for the end of job id, at most its time limit and a
// minute. Ctrl-C only stops the waiting.
func (c *cli) waitJob(cl *client, id string, a actionTarget) error {
	deadline := time.Now().Add(a.timeout() + time.Minute)
	t := time.NewTicker(confirmPoll)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return &interruptedError{"stopped waiting; the job continues (vos-supervisor list shows the modules)"}
		case <-t.C:
		}
		var out struct {
			Jobs []jobInfo `json:"jobs"`
		}
		if err := cl.do(c.ctx, http.MethodGet, modulesJobsPath, nil, &out); err != nil {
			if c.ctx.Err() != nil {
				continue
			}
			return fmt.Errorf("%s; the job continues", describe(supervisorAPIError(err)))
		}
		var job *jobInfo
		for i := range out.Jobs {
			if out.Jobs[i].ID == id {
				job = &out.Jobs[i]
			}
		}
		switch {
		case job == nil:
			return errors.New("the supervisor no longer knows the job (restarted?); vos-supervisor list shows the modules")
		case job.State == "succeeded":
			fmt.Fprintln(c.stdout, a.done())
			return nil
		case job.State == "failed":
			return errors.New(jobMessage(job.Code, a))
		}
		if time.Now().After(deadline) {
			return errors.New("the job did not end in time; vos-supervisor list shows the modules")
		}
	}
}

// actionAPIError explains the answers to the request.
func actionAPIError(err error, a actionTarget) error {
	switch {
	case isAPIError(err, http.StatusNotFound, "not_installed"):
		return fmt.Errorf("module %s is not installed (vos-supervisor list shows the modules)", a.module)
	case isAPIError(err, http.StatusConflict, "confirmation_pending"):
		return errors.New("a request waits for its confirmation in the browser already; confirm or reject it there, or wait 2 minutes")
	case isAPIError(err, http.StatusTooManyRequests, "too_many_requests"):
		return errors.New("requests come too fast; wait a moment and run the command again")
	case isAPIError(err, http.StatusForbidden, "reauth_required"), isAPIError(err, http.StatusNotFound, "not_found"),
		isAPIError(err, http.StatusServiceUnavailable, "terminal_unavailable"):
		return errors.New("start, stop and backup create work only in the web terminal, with a confirmation in the browser next to it")
	}
	return supervisorAPIError(err)
}

// refusedMessage explains why a confirmed action did not start.
func refusedMessage(code string) string {
	switch code {
	case "busy":
		return "confirmed, but the supervisor is running another job; nothing was done, try again when it is done"
	case "supervisor_unavailable", "unavailable":
		return "confirmed, but the core cannot reach the supervisor right now; nothing was done, try again later"
	case "supervisor_off":
		return "confirmed, but the core runs without the supervisor; nothing was done"
	case "plan_changed":
		return "confirmed, but the stand of production changed since the plan was shown; nothing was done, run the command again"
	case "blocked", "core_update_required", "install_by_hand", "nothing_to_transport", "too_many_updates", "unknown_right", "missing_requirement", "too_many_roles":
		return "confirmed, but the plan can no longer be applied: " + refusalLines(code)
	case "confirmation_required":
		return "confirmed, but not every step with a number of people was ticked with the number of the current plan; nothing was done, run the command again"
	case "structure_conflict", "structure_invalid":
		return "confirmed, but " + refusalLines(code)
	case "roles_forbidden":
		return "confirmed, but you may not grant or change rights you do not hold yourself, or lack a right the structure steps need (docs/rollen.md); nothing was done"
	case "roles_applied_only":
		return "confirmed; the role steps were applied, but the supervisor is busy or does not answer, so no module was updated; run vos stand apply again later"
	case "invalid_stand":
		return "confirmed, but the core does not accept a role of the stand file, so nothing was done; check the role names and rights in the stand file and try again"
	}
	return fmt.Sprintf("confirmed, but the core could not start the job (%s); nothing was done", printable(code))
}

// jobMessage explains the code of a failed job.
func jobMessage(code string, a actionTarget) string {
	switch code {
	case "not_installed":
		return fmt.Sprintf("failed: module %s is not installed", a.module)
	case "locked":
		return "failed: another run of the supervisor is active on the server; try again in a few minutes"
	case "updating":
		return "failed: an update of the module is unfinished; the person who runs the server must finish it first"
	case "docker_unavailable":
		return "failed: Docker does not answer on the server"
	case "start_timeout":
		return "failed: the module did not start in time; its logs on the server tell why"
	case "interrupted":
		return "failed: the supervisor was stopped before the job ended; run the command again"
	}
	return fmt.Sprintf("failed (%s); the log of the supervisor on the server has the details", printable(code))
}

func validHex(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, r := range s {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f') {
			return false
		}
	}
	return true
}
