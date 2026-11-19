package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
)

const systemHealthPath = "/api/v1/system/health"

// exitSystemProblem ends vos system health when a check is warn or error.
const exitSystemProblem exitStatus = 1

type systemCheck struct {
	ID     string            `json:"id"`
	Level  string            `json:"level"`
	Code   string            `json:"code"`
	Since  time.Time         `json:"since"`
	Detail map[string]string `json:"detail"`
}

type systemReport struct {
	Status    string        `json:"status"`
	CheckedAt time.Time     `json:"checked_at"`
	Checks    []systemCheck `json:"checks"`
	Events    []struct {
		At   time.Time `json:"at"`
		Area string    `json:"area"`
		Code string    `json:"code"`
	} `json:"events"`
}

// system runs `vos system <sub>`.
func (c *cli) system(sub string, args []string) error {
	if sub == "health" {
		return c.systemHealth(args)
	}
	return unknownCommand("system " + sub)
}

// systemHealth prints the checks of Administration → System, or the
// answer as JSON; exit 1 if the overall state is warn or error. --refresh
// checks again (the core does that at most once a minute).
func (c *cli) systemHealth(args []string) error {
	set, flagURL := flags("system health")
	asJSON := set.Bool("json", false, "print JSON")
	refresh := set.Bool("refresh", false, "check again")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	path := systemHealthPath
	if *refresh {
		path += "?refresh=1"
	}
	var raw json.RawMessage
	if err := cl.do(c.ctx, "GET", path, nil, &raw); err != nil {
		return err
	}
	var rep systemReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return fmt.Errorf("unexpected answer from the core: %w", err)
	}
	if *asJSON {
		if err := printJSON(c, raw); err != nil {
			return err
		}
	} else {
		tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "CHECK\tLEVEL\tCODE\tSINCE\tDETAIL")
		for _, ch := range rep.Checks {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", printable(ch.ID), printable(ch.Level), printable(ch.Code),
				ch.Since.Local().Format("2006-01-02 15:04"), detailText(ch.Detail))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "\nstate: %s (checked %s)\n", printable(rep.Status), rep.CheckedAt.Local().Format("2006-01-02 15:04"))
		if len(rep.Events) > 0 {
			fmt.Fprintln(c.stdout, "\nerror list (newest first, since the last start of the core):")
			tw = tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
			for _, e := range rep.Events {
				fmt.Fprintf(tw, "%s\t%s\t%s\n", e.At.Local().Format("2006-01-02 15:04:05"), printable(e.Area), printable(e.Code))
			}
			if err := tw.Flush(); err != nil {
				return err
			}
		}
	}
	if rep.Status == "warn" || rep.Status == "error" {
		return exitSystemProblem
	}
	return nil
}

func detailText(d map[string]string) string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, printable(k)+"="+printable(d[k]))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " ")
}
