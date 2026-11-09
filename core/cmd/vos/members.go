package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"text/tabwriter"
	"time"
)

const membersPath = "/api/v1/members"

// pageSize is the largest page the member API hands out.
const pageSize = 500

type member struct {
	ID         string  `json:"id"`
	GivenName  string  `json:"given_name"`
	FamilyName string  `json:"family_name"`
	JoinedOn   string  `json:"joined_on"`
	LeftOn     *string `json:"left_on"`
	Status     string  `json:"status"`
}

// members runs `vos members <sub>`. Member data goes to stdout only; the
// CLI keeps no copy.
func (c *cli) members(sub string, args []string) error {
	switch sub {
	case "list":
		return c.membersList(args)
	case "add":
		return c.membersAdd(args)
	case "leave":
		return c.membersLeave(args)
	case "erase":
		return c.membersErase(args)
	}
	return usagef("unknown command %q", "members "+sub)
}

func (c *cli) membersList(args []string) error {
	set, flagURL := flags("members list")
	status := set.String("status", "active", "active, left or all")
	asJSON := set.Bool("json", false, "print JSON")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	switch *status {
	case "active", "left", "all":
	default:
		return usagef("members list: --status must be active, left or all")
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var raws []json.RawMessage
	for offset := 0; ; {
		q := url.Values{"status": {*status}, "limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)}}
		var page struct {
			Members []json.RawMessage `json:"members"`
		}
		if err := cl.do(c.ctx, "GET", membersPath+"?"+q.Encode(), nil, &page); err != nil {
			return err
		}
		raws = append(raws, page.Members...)
		offset += len(page.Members)
		if len(page.Members) < pageSize {
			break
		}
	}
	if *asJSON {
		return printJSON(c, raws)
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tFAMILY NAME\tGIVEN NAME\tJOINED\tSTATUS\tLEFT")
	for _, raw := range raws {
		var m member
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("unexpected answer from the core: %w", err)
		}
		left := "-"
		if m.LeftOn != nil {
			left = *m.LeftOn
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", m.ID, m.FamilyName, m.GivenName, m.JoinedOn, m.Status, left)
	}
	return tw.Flush()
}

func (c *cli) membersAdd(args []string) error {
	set, flagURL := flags("members add")
	given := set.String("given-name", "", "given name")
	family := set.String("family-name", "", "family name")
	joined := set.String("joined-on", "", "date of joining, YYYY-MM-DD")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	if *given == "" || *family == "" || *joined == "" {
		return usagef("members add: --given-name, --family-name and --joined-on are required")
	}
	if err := checkDate("--joined-on", *joined); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var m member
	body := map[string]string{"given_name": *given, "family_name": *family, "joined_on": *joined}
	if err := cl.do(c.ctx, "POST", membersPath, body, &m); err != nil {
		return err
	}
	fmt.Fprintln(c.stdout, m.ID)
	return nil
}

func (c *cli) membersLeave(args []string) error {
	set, flagURL := flags("members leave")
	on := set.String("on", "", "date of leaving, YYYY-MM-DD")
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	if *on == "" {
		return usagef("members leave: --on is required")
	}
	if err := checkDate("--on", *on); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var m member
	body := map[string]string{"left_on": *on}
	path := membersPath + "/" + url.PathEscape(pos[0]) + "/leave"
	if err := cl.do(c.ctx, "POST", path, body, &m); err != nil {
		if isAPIError(err, http.StatusForbidden, "forbidden") {
			return errLeaveForbidden
		}
		return err
	}
	fmt.Fprintf(c.stdout, "Member %s leaves on %s (status: %s).\n", m.ID, *on, m.Status)
	return nil
}

// errLeaveForbidden explains a 403 of leaving in the words of the web
// interface: besides the right, the core asks that the actor may withdraw
// every role of the member's account.
var errLeaveForbidden = errors.New("not allowed: you may be missing the right to edit members, or this person's account holds roles you may not withdraw (such as administration); ask an administrator to record the leaving")

// membersErase erases a member at once, on request (Art. 17 GDPR). It is
// final, so it runs only with --yes; without it the command says what
// goes and calls nothing.
func (c *cli) membersErase(args []string) error {
	set, flagURL := flags("members erase")
	yes := set.Bool("yes", false, "confirm that the member is erased for good")
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	if !*yes {
		return usagef("members erase deletes member %s for good: the member, its account and the account's data in "+
			"every module, except what a module must keep by law. It cannot be undone. Run it again with --yes", pos[0])
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	path := membersPath + "/" + url.PathEscape(pos[0]) + "/erase"
	if err := c.withReauth(cl, func() error { return cl.do(c.ctx, "POST", path, nil, nil) }); err != nil {
		if isAPIError(err, http.StatusForbidden, "forbidden") {
			return errEraseForbidden
		}
		return err
	}
	fmt.Fprintln(c.stdout, "erasure queued")
	return nil
}

// errEraseForbidden explains a 403 of erasing, as errLeaveForbidden.
var errEraseForbidden = errors.New("not allowed: you may be missing the right to handle data protection requests, or this person's account holds roles you may not withdraw (such as administration); ask an administrator to erase the member")

func checkDate(flag, v string) error {
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		return usagef("%s must be a date as YYYY-MM-DD", flag)
	}
	return nil
}

func printJSON(c *cli, v any) error {
	enc := json.NewEncoder(c.stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
