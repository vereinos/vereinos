package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/stand"
)

const (
	coreUpdatePath = "/api/v1/transport/core-update"
	// coreUpdateTimeout is how long vos waits for the end of an update:
	// the time limit of vos-core-upgrade.service and a bit.
	coreUpdateTimeout = 3*time.Hour + 10*time.Minute
)

// coreUpdateUnreachable is how long vos keeps asking a core that does
// not answer: it restarts during the update, and after a rollback once
// more. A variable so tests shorten it.
var coreUpdateUnreachable = 10 * time.Minute

// Exit codes of an update of the core.
const (
	exitCoreRolledBack exitStatus = 1
	exitCoreRefused    exitStatus = 2
)

// coreUpdateState is the answer of GET coreUpdatePath.
type coreUpdateState struct {
	Phase              string            `json:"phase"`
	Step               string            `json:"step"`
	Available          bool              `json:"available"`
	NoBackupRecipients bool              `json:"no_backup_recipients"`
	Update             *coreUpdateResult `json:"update"`
	Log                string            `json:"log"`
}

type coreUpdateResult struct {
	ID             string `json:"id"`
	From           string `json:"from"`
	To             string `json:"to"`
	Outcome        string `json:"outcome"`
	Code           string `json:"code"`
	Step           string `json:"step"`
	Replays        int    `json:"replays"`
	RequestedAt    string `json:"requested_at"`
	FinishedAt     string `json:"finished_at"`
	AcknowledgedAt string `json:"acknowledged_at"`
}

var (
	coreUpdateIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)
	codeWord            = regexp.MustCompile(`^[a-z_]{0,32}$`)
)

// check refuses an answer whose words do not look like ones: nothing else
// reaches the terminal.
func (s coreUpdateState) check() error {
	ok := codeWord.MatchString(s.Phase) && codeWord.MatchString(s.Step)
	if u := s.Update; u != nil {
		ok = ok && coreUpdateIDPattern.MatchString(u.ID) && (u.From == "" || stand.IsRelease(u.From)) && (u.To == "" || stand.IsRelease(u.To)) &&
			codeWord.MatchString(u.Outcome) && codeWord.MatchString(u.Code) && codeWord.MatchString(u.Step) && u.Replays >= -1
	}
	if !ok {
		return errors.New("unexpected answer from the core")
	}
	return nil
}

// coreUpdateCodeText explains a code of an update of the core.
func coreUpdateCodeText(code string) string {
	switch code {
	case "bad_request":
		return "vos-upgrade could not use the request of the core"
	case "version_mismatch":
		return "the installed package is not the version the core runs"
	case "not_newer":
		return "the target is not newer than the installed version"
	case "files_missing":
		return "a file of a release is missing"
	case "signature_invalid":
		return "a release is not signed by a key of this installation"
	case "checksum_mismatch":
		return "a package does not match its signed checksum"
	case "package_mismatch":
		return "a package is not vereinos of that version for this system"
	case "no_space":
		return "there is not enough free disk space"
	case "snapshot_failed":
		return "the copy of the database before the update failed"
	case "backup_failed":
		return "the backup before the update failed (sudo journalctl -u vos-core-backup)"
	case "install_failed":
		return "installing the package failed"
	case "core_failed":
		return "the new core stopped or restarted"
	case "health_timeout":
		return "the new core did not report its start within 2 minutes"
	case "interrupted":
		return "the update was interrupted, for example by a restart of the server"
	case "release_unavailable":
		return "a file of a release could not be downloaded"
	}
	if step, ok := strings.CutPrefix(code, "rollback_"); ok {
		return "the step " + step + " of the rollback failed"
	}
	return code
}

// coreUpdateLines describe the result of update u.
func coreUpdateLines(u *coreUpdateResult) string {
	var b strings.Builder
	switch u.Outcome {
	case "updated":
		fmt.Fprintf(&b, "updated: the core runs %s now.\nRun vos stand apply again to transport the modules.\n", u.To)
	case "refused":
		fmt.Fprintf(&b, "refused (%s): %s; nothing was changed, the core runs %s.\n", u.Code, coreUpdateCodeText(u.Code), u.From)
	case "rolled_back":
		fmt.Fprintf(&b, "rolled back (%s in step %s): %s.\nThe core runs %s again, with its data from before the update.\n", u.Code, u.Step, coreUpdateCodeText(u.Code), u.From)
		if u.Replays > 0 {
			fmt.Fprintf(&b, "Erasures: %d erasure(s) of members and accounts made since then are carried out again (Administration → Erasures);\n", u.Replays)
		} else {
			b.WriteString("Erasures: none of members or accounts since then;\n")
		}
		b.WriteString("documents deleted since then must be deleted again by hand.\n")
	case "rollback_failed":
		fmt.Fprintf(&b, "failed (%s), and the rollback failed too: %s.\nvos-core is stopped. On the server, as root, vos-upgrade status shows the log with the commands to go back by hand (docs/installation.md#update).\n",
			u.Code, coreUpdateCodeText(u.Code))
	default:
		fmt.Fprintf(&b, "%s (%s)\n", u.Outcome, u.Code)
	}
	return b.String()
}

// exitFor is the exit code of an update that ended: 0 updated, 1 rolled
// back (or not even that), 2 refused.
func (u *coreUpdateResult) exitFor() error {
	switch u.Outcome {
	case "updated":
		return nil
	case "refused":
		return exitCoreRefused
	}
	return exitCoreRolledBack
}

// updateCore asks after the plan p with a step core_update whether to
// update the core, releases the update and waits for its end.
func (c *cli) updateCore(cl *client, body json.RawMessage, p corePlan, withLog, withDepts bool) error {
	var from, to string
	for _, s := range p.Steps {
		if s.Kind == stand.StepCoreUpdate {
			from, to = s.From, s.To
		}
	}
	var st coreUpdateState
	if err := cl.do(c.ctx, http.MethodGet, coreUpdatePath, nil, &st); err != nil {
		return transportAPIError(err)
	}
	if err := st.check(); err != nil {
		return err
	}
	if !st.Available {
		fmt.Fprintln(c.stdout, "This installation cannot update its core by itself (no vos-upgrade: not the Debian package);\nupdate it by hand (docs/installation.md#update), then run vos stand apply again.")
		return exitBlocked
	}
	if st.NoBackupRecipients {
		fmt.Fprintln(c.stdout, "warning: backups are not set up (vos-core backup keygen): the update runs without a backup before it.")
	}
	fmt.Fprintf(c.stdout, "Update the core from %s to %s now? The core is unreachable for a few minutes;\nif the new core does not start, the server goes back to %s by itself. [y/N] ", from, to, from)
	answer, err := c.readLine()
	fmt.Fprintln(c.stdout)
	if err != nil || (answer != "y" && answer != "yes") {
		fmt.Fprintln(c.stdout, "Nothing was done.")
		return exitBlocked
	}
	in := struct {
		Stand           json.RawMessage `json:"stand"`
		PlanID          string          `json:"plan_id"`
		WithDepartments bool            `json:"with_departments,omitempty"`
	}{body, p.PlanID, withDepts}
	var ans struct {
		ID string `json:"id"`
	}
	err = c.withReauth(cl, func() error { return cl.do(c.ctx, http.MethodPost, coreUpdatePath, in, &ans) })
	switch {
	case isAPIError(err, http.StatusForbidden, "reauth_required"):
		return errors.New("updating the core needs a recent confirmation of your sign-in, which the web terminal never has:\n" +
			"run vos login and vos stand apply on your own computer, or update by hand (docs/installation.md#update)")
	case isAPIError(err, http.StatusConflict, "plan_changed"):
		return errors.New("the stand of production changed while the plan was shown; nothing was done, run vos stand apply again")
	case isAPIError(err, http.StatusConflict, "core_update_running"):
		return errors.New("an update of the core is running already; vos stand core-update status shows it")
	case isAPIError(err, http.StatusUnprocessableEntity, "signature_invalid"):
		fmt.Fprintf(c.stdout, "refused: the release %s is not signed by a key of this installation; nothing was done.\n", to)
		return exitCoreRefused
	case isAPIError(err, http.StatusUnprocessableEntity, "release_unavailable"):
		fmt.Fprintf(c.stdout, "refused: the release %s or %s could not be downloaded from release_url (vos-core config get release_url); nothing was done.\n", to, from)
		return exitCoreRefused
	case isAPIError(err, http.StatusServiceUnavailable, "updater_missing"):
		fmt.Fprintln(c.stdout, "This installation cannot update its core by itself; update it by hand (docs/installation.md#update).")
		return exitBlocked
	case err != nil:
		return transportAPIError(err)
	case !coreUpdateIDPattern.MatchString(ans.ID):
		return errors.New("unexpected answer from the core")
	}
	fmt.Fprintln(c.stderr, "Released: the core downloads and checks the packages, then vos-upgrade backs up, installs and restarts it …")
	u, log, err := c.waitCoreUpdate(cl, ans.ID)
	if err != nil {
		return err
	}
	fmt.Fprint(c.stdout, coreUpdateLines(u))
	if withLog && log != "" {
		fmt.Fprintf(c.stdout, "\nLog of vos-upgrade:\n%s", printableLines(log))
	}
	return u.exitFor()
}

// waitCoreUpdate asks for the update id until it ended. While the core
// restarts it does not answer; vos keeps asking for coreUpdateUnreachable.
// Ctrl-C only stops the waiting.
func (c *cli) waitCoreUpdate(cl *client, id string) (*coreUpdateResult, string, error) {
	deadline := time.Now().Add(coreUpdateTimeout)
	lastAnswer := time.Now()
	t := time.NewTicker(confirmPoll)
	defer t.Stop()
	shown := ""
	for {
		select {
		case <-c.ctx.Done():
			return nil, "", &interruptedError{"stopped waiting; the update of the core continues on the server (vos stand core-update status)"}
		case <-t.C:
		}
		var st coreUpdateState
		err := cl.do(c.ctx, http.MethodGet, coreUpdatePath, nil, &st)
		switch {
		case c.ctx.Err() != nil:
			continue
		case err != nil && unreachable(err):
			if time.Since(lastAnswer) > coreUpdateUnreachable {
				return nil, "", fmt.Errorf("the core has not answered for %s; on the server, sudo vos-upgrade status shows the update", coreUpdateUnreachable)
			}
			if shown != "restart" {
				fmt.Fprintln(c.stderr, "The core restarts …")
				shown = "restart"
			}
			continue
		case err != nil:
			return nil, "", transportAPIError(err)
		}
		lastAnswer = time.Now()
		if err := st.check(); err != nil {
			return nil, "", err
		}
		if st.Update == nil || st.Update.ID != id {
			return nil, "", errors.New("the core no longer knows the update; on the server, sudo vos-upgrade status shows it")
		}
		if st.Phase == "finished" {
			return st.Update, st.Log, nil
		}
		if now := st.Phase + "/" + st.Step; now != shown {
			fmt.Fprintln(c.stderr, coreUpdatePhaseLine(st.Phase, st.Step))
			shown = now
		}
		if time.Now().After(deadline) {
			return nil, "", errors.New("the update of the core did not end in time; on the server, sudo vos-upgrade status shows it")
		}
	}
}

// unreachable reports whether err means the core did not answer at all,
// or a proxy in front of it says so.
func unreachable(err error) bool {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.status == http.StatusBadGateway || ae.status == http.StatusServiceUnavailable || ae.status == http.StatusGatewayTimeout
	}
	return true
}

// coreUpdatePhaseLine is the progress line of a phase.
func coreUpdatePhaseLine(phase, step string) string {
	switch phase {
	case "downloading":
		return "Downloading and checking the packages …"
	case "requested":
		return "Waiting for vos-upgrade …"
	case "running":
		switch step {
		case "checking":
			return "vos-upgrade checks the packages …"
		case "snapshot":
			return "vos-upgrade copies the database …"
		case "installing":
			return "vos-upgrade backs up and installs …"
		case "starting", "health":
			return "The new core starts; vos-upgrade watches it …"
		case "rolling_back":
			return "The new core is not healthy; going back …"
		}
		return "vos-upgrade runs …"
	}
	return phase
}

// standCoreUpdate runs vos stand core-update status [--log].
func (c *cli) standCoreUpdate(args []string) error {
	if len(args) == 0 || args[0] != "status" {
		return usagef("stand core-update: want status [--log]")
	}
	set, flagURL := flags("stand core-update status")
	withLog := set.Bool("log", false, "print the log of vos-upgrade")
	if _, err := parse(set, args[1:], 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var st coreUpdateState
	if err := cl.do(c.ctx, http.MethodGet, coreUpdatePath, nil, &st); err != nil {
		return transportAPIError(err)
	}
	if err := st.check(); err != nil {
		return err
	}
	switch {
	case st.Update == nil:
		fmt.Fprintln(c.stdout, "No update of the core yet.")
	case st.Phase == "finished":
		u := st.Update
		fmt.Fprintf(c.stdout, "Update %s of the core, %s -> %s, finished %s:\n", u.ID, u.From, u.To, u.FinishedAt)
		fmt.Fprint(c.stdout, coreUpdateLines(u))
		if *withLog && st.Log != "" {
			fmt.Fprintf(c.stdout, "\nLog of vos-upgrade:\n%s", printableLines(st.Log))
		}
	default:
		fmt.Fprintf(c.stdout, "Update %s of the core, %s -> %s: %s\n", st.Update.ID, st.Update.From, st.Update.To, coreUpdatePhaseLine(st.Phase, st.Step))
	}
	if !st.Available {
		fmt.Fprintln(c.stdout, "This installation cannot update its core by itself (no vos-upgrade).")
	}
	return nil
}

// printableLines is printable for each line of s, keeping the line breaks.
func printableLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = printable(l)
	}
	return strings.Join(lines, "\n")
}
