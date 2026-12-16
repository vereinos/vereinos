package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// The pull request flow of merge-job and land (factory/tools/lib/pr.sh)
// saves the answers of gh to files and lets fab read them, so the shell
// tools need no jq and the reading is tested here.

// RequiredChecks returns the contexts of every rule "required_status_checks"
// in an answer of GET repos/<o>/<r>/rules/branches/<branch>, each once.
func RequiredChecks(data []byte) ([]string, error) {
	var rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			Checks []struct {
				Context string `json:"context"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("Regeln des Branches nicht lesbar: %w", err)
	}
	var out []string
	seen := map[string]bool{}
	for _, r := range rules {
		if r.Type != "required_status_checks" {
			continue
		}
		for _, c := range r.Parameters.Checks {
			if c.Context != "" && !seen[c.Context] {
				seen[c.Context] = true
				out = append(out, c.Context)
			}
		}
	}
	return out, nil
}

// PickPR chooses from the answer of gh pr list --json
// number,state,isCrossRepository,headRepositoryOwner,headRefOid the pull
// request to go on with. Only pull requests from the repository itself
// count (owner): anyone can open one from a fork with the same branch name.
// An open one wins, whatever its head (the caller checks it); merged and
// closed ones only with head as their head, so a branch name used again
// gets a new pull request. Within a state the newest. ok is false without
// any.
func PickPR(data []byte, owner, head string) (pr PR, ok bool, err error) {
	var prs []struct {
		PR
		Cross bool `json:"isCrossRepository"`
		Owner struct {
			Login string `json:"login"`
		} `json:"headRepositoryOwner"`
	}
	if err := json.Unmarshal(data, &prs); err != nil {
		return PR{}, false, fmt.Errorf("Liste der Pull Requests nicht lesbar: %w", err)
	}
	for _, want := range []string{"OPEN", "MERGED", "CLOSED"} {
		for _, p := range prs {
			if p.Cross || !strings.EqualFold(p.Owner.Login, owner) || p.State != want || p.Number <= pr.Number {
				continue
			}
			if want != "OPEN" && p.Head != head {
				continue
			}
			pr, ok = p.PR, true
		}
		if ok {
			return pr, true, nil
		}
	}
	return PR{}, false, nil
}

// PR is a pull request as gh pr list reports it.
type PR struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Head   string `json:"headRefOid"`
}

// Check states of one required check.
const (
	checkGreen   = "green"
	checkRed     = "red"
	checkPending = "pending"
)

// CheckState says whether the check name is green on a commit, from the
// answers of GET …/commits/<sha>/check-runs and …/commits/<sha>/statuses.
// The newest check run (highest id) decides; only without a run the newest
// commit status does. Green is only conclusion success (or state success):
// failure, cancelled, timed_out, action_required, neutral, skipped and
// every other conclusion count as red. Without either it is pending.
func CheckState(name string, runsData, statusesData []byte) (string, error) {
	var runs struct {
		CheckRuns []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	if err := json.Unmarshal(runsData, &runs); err != nil {
		return "", fmt.Errorf("Check-Läufe nicht lesbar: %w", err)
	}
	var statuses []struct {
		ID      int64  `json:"id"`
		Context string `json:"context"`
		State   string `json:"state"`
	}
	if err := json.Unmarshal(statusesData, &statuses); err != nil {
		return "", fmt.Errorf("Status-Kontexte nicht lesbar: %w", err)
	}
	found, best := false, int64(0)
	state := checkPending
	for _, r := range runs.CheckRuns {
		if r.Name != name || (found && r.ID <= best) {
			continue
		}
		found, best = true, r.ID
		switch {
		case r.Status != "completed":
			state = checkPending
		case r.Conclusion == "success":
			state = checkGreen
		default:
			state = checkRed
		}
	}
	if found {
		return state, nil
	}
	for _, s := range statuses {
		if s.Context != name || (found && s.ID <= best) {
			continue
		}
		found, best = true, s.ID
		switch s.State {
		case "success":
			state = checkGreen
		case "pending":
			state = checkPending
		default:
			state = checkRed
		}
	}
	return state, nil
}

func cmdPR(args []string, stdout io.Writer) error {
	read := func(p string) ([]byte, error) { return os.ReadFile(p) }
	switch {
	case len(args) == 2 && args[0] == "rules":
		data, err := read(args[1])
		if err != nil {
			return err
		}
		names, err := RequiredChecks(data)
		if err != nil {
			return err
		}
		for _, n := range names {
			fmt.Fprintln(stdout, n)
		}
		return nil
	case len(args) == 4 && args[0] == "list":
		data, err := read(args[1])
		if err != nil {
			return err
		}
		pr, ok, err := PickPR(data, args[2], args[3])
		if err != nil || !ok {
			return err
		}
		fmt.Fprintln(stdout, pr.Number, pr.State, pr.Head)
		return nil
	case len(args) == 4 && args[0] == "check":
		runs, err := read(args[2])
		if err != nil {
			return err
		}
		statuses, err := read(args[3])
		if err != nil {
			return err
		}
		state, err := CheckState(args[1], runs, statuses)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, state)
		return nil
	}
	return usageError{"pr braucht rules <Datei>, list <Datei> <Owner> <Commit> oder check <Check> <Datei> <Datei>"}
}
