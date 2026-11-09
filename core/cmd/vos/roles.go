package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"text/tabwriter"
)

const rolesPath = "/api/v1/roles"

// roles runs `vos roles <sub>`. The core alone decides what is allowed.
func (c *cli) roles(sub string, args []string) error {
	switch sub {
	case "list":
		return c.rolesList(args)
	case "rights":
		return c.rolesRights(args)
	case "assign":
		return c.rolesAssign(args, "PUT")
	case "unassign":
		return c.rolesAssign(args, "DELETE")
	}
	return usagef("unknown command %q", "roles "+sub)
}

func (c *cli) rolesList(args []string) error {
	set, flagURL := flags("roles list")
	asJSON := set.Bool("json", false, "print JSON")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var out struct {
		Roles []json.RawMessage `json:"roles"`
	}
	if err := cl.do(c.ctx, "GET", rolesPath, nil, &out); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(c, out.Roles)
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tRIGHTS")
	for _, raw := range out.Roles {
		var r struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			Builtin bool     `json:"builtin"`
			Rights  []string `json:"rights"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return fmt.Errorf("unexpected answer from the core: %w", err)
		}
		rights := strings.Join(r.Rights, ", ")
		switch {
		case r.Builtin:
			rights = "all (built-in)"
		case rights == "":
			rights = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.ID, r.Name, rights)
	}
	return tw.Flush()
}

func (c *cli) rolesRights(args []string) error {
	set, flagURL := flags("roles rights")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var out struct {
		Rights []string `json:"rights"`
	}
	if err := cl.do(c.ctx, "GET", rolesPath+"/rights", nil, &out); err != nil {
		return err
	}
	for _, r := range out.Rights {
		fmt.Fprintln(c.stdout, r)
	}
	return nil
}

// errAssignLeaving explains why a person with a leaving date gets no new
// role, in the words of the web interface.
var errAssignLeaving = errors.New("not assigned: this person has a leaving date; their account gets no new role, because its roles end on that day")

// rolesAssign gives (PUT) or takes (DELETE) a role.
func (c *cli) rolesAssign(args []string, method string) error {
	name := "roles assign"
	if method == "DELETE" {
		name = "roles unassign"
	}
	set, flagURL := flags(name)
	pos, err := parse(set, args, 2)
	if err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	path := rolesPath + "/" + url.PathEscape(pos[0]) + "/principals/" + url.PathEscape(pos[1])
	if err := c.withReauth(cl, func() error { return cl.do(c.ctx, method, path, nil, nil) }); err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.status == http.StatusBadRequest && ae.fields["principal"] == "member_leaving" {
			return errAssignLeaving
		}
		return err
	}
	if method == "DELETE" {
		fmt.Fprintf(c.stdout, "Role %s withdrawn from %s.\n", pos[0], pos[1])
	} else {
		fmt.Fprintf(c.stdout, "Role %s assigned to %s.\n", pos[0], pos[1])
	}
	return nil
}
