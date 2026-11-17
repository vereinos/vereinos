package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"text/tabwriter"
)

const groupsPath = "/api/v1/groups"

type group struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Count *int   `json:"count"`
}

// groups runs `vos groups <sub>`. It reads the groups API like the group
// pages of the web interface; the core checks core.groups.read.
func (c *cli) groups(sub string, args []string) error {
	switch sub {
	case "list":
		return c.groupsList(args)
	case "members":
		return c.groupsMembers(args)
	}
	return unknownCommand("groups " + sub)
}

func (c *cli) groupsList(args []string) error {
	set, flagURL := flags("groups list")
	asJSON := set.Bool("json", false, "print JSON")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var out struct {
		Groups []json.RawMessage `json:"groups"`
	}
	if err := cl.do(c.ctx, "GET", groupsPath, nil, &out); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(c, nonNilRaw(out.Groups))
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "KEY\tNAME\tKIND\tMEMBERS")
	for _, raw := range out.Groups {
		var g group
		if err := json.Unmarshal(raw, &g); err != nil {
			return fmt.Errorf("unexpected answer from the core: %w", err)
		}
		count := "-"
		if g.Count != nil {
			count = strconv.Itoa(*g.Count)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", g.Key, g.Name, g.Kind, count)
	}
	return tw.Flush()
}

// groupsMembers prints the members of the group with the key or id of its
// argument today. The key is resolved through the list of groups; an
// unknown one is wrong usage, and the message does not repeat it.
func (c *cli) groupsMembers(args []string) error {
	set, flagURL := flags("groups members")
	asJSON := set.Bool("json", false, "print JSON")
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var list struct {
		Groups []group `json:"groups"`
	}
	if err := cl.do(c.ctx, "GET", groupsPath, nil, &list); err != nil {
		return err
	}
	i := slices.IndexFunc(list.Groups, func(g group) bool { return g.Key == pos[0] || g.ID == pos[0] })
	if i < 0 {
		return usagef("groups members: no group has this key or id; vos groups list shows them")
	}
	var out struct {
		On      string            `json:"on"`
		Members []json.RawMessage `json:"members"`
	}
	if err := cl.do(c.ctx, "GET", groupsPath+"/"+url.PathEscape(list.Groups[i].ID)+"/members", nil, &out); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(c, nonNilRaw(out.Members))
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "FAMILY NAME\tGIVEN NAME\tSOURCE")
	for _, raw := range out.Members {
		var m struct {
			GivenName  string `json:"given_name"`
			FamilyName string `json:"family_name"`
			Source     string `json:"source"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("unexpected answer from the core: %w", err)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", m.FamilyName, m.GivenName, m.Source)
	}
	return tw.Flush()
}

func nonNilRaw(s []json.RawMessage) []json.RawMessage {
	if s == nil {
		return []json.RawMessage{}
	}
	return s
}
