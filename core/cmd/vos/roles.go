package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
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
	return unknownCommand("roles " + sub)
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
	var scopable []string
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
		if !r.Builtin && !slices.ContainsFunc(r.Rights, func(x string) bool { return x != "core.members.read" && x != "core.members.write" }) {
			// Only such roles can be assigned with a scope.
			scopable = append(scopable, r.ID)
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	return c.rolesScoped(cl, scopable)
}

// rolesScoped prints the assignments with a scope of the roles, apart from
// the roles; nothing if there are none.
func (c *cli) rolesScoped(cl *client, roleIDs []string) error {
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	found := false
	for _, id := range roleIDs {
		var out struct {
			Scoped []struct {
				Principal  string `json:"principal"`
				Department string `json:"department"`
			} `json:"scoped"`
		}
		if err := cl.do(c.ctx, "GET", rolesPath+"/"+url.PathEscape(id)+"/scoped", nil, &out); err != nil {
			return err
		}
		for _, a := range out.Scoped {
			if !found {
				fmt.Fprintln(c.stdout, "\nWith a scope (department and its sub-departments):")
				fmt.Fprintln(tw, "ROLE\tPRINCIPAL\tDEPARTMENT")
				found = true
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\n", id, a.Principal, a.Department)
		}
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

// Answers to an assignment with a scope, in the words of the docs.
var (
	errAdminScoped       = errors.New("not assigned: admin is assigned only directly and club-wide")
	errUnknownDepartment = errors.New("not assigned: there is no such department")
)

// errNotScopable explains why the role cannot be given for one department.
func errNotScopable(role string) error {
	return fmt.Errorf("not assigned: the role %s cannot be given for one department only, because it contains rights that always apply to the whole club; "+
		"for one department a role may hold nothing but core.members.read and core.members.write", role)
}

// rolesAssign gives (PUT) or takes (DELETE) a role.
func (c *cli) rolesAssign(args []string, method string) error {
	name := "roles assign"
	if method == "DELETE" {
		name = "roles unassign"
	}
	set, flagURL := flags(name)
	dept := set.String("department", "", "only for this department and its sub-departments")
	pos, err := parse(set, args, 2)
	if err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	path := rolesPath + "/" + url.PathEscape(pos[0]) + "/principals/" + url.PathEscape(pos[1])
	scope := ""
	if *dept != "" {
		path = rolesPath + "/" + url.PathEscape(pos[0]) + "/scoped/" + url.PathEscape(pos[1]) + "/" + url.PathEscape(*dept)
		scope = " for department " + *dept
	}
	if err := c.withReauth(cl, func() error { return cl.do(c.ctx, method, path, nil, nil) }); err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.status == http.StatusBadRequest {
			switch {
			case ae.fields["principal"] == "member_leaving":
				return errAssignLeaving
			case ae.code == "not_scopable":
				return errNotScopable(pos[0])
			case ae.code == "admin_not_allowed":
				return errAdminScoped
			case ae.fields["department"] == "unknown":
				return errUnknownDepartment
			}
		}
		return err
	}
	if method == "DELETE" {
		fmt.Fprintf(c.stdout, "Role %s withdrawn from %s%s.\n", pos[0], pos[1], scope)
	} else {
		fmt.Fprintf(c.stdout, "Role %s assigned to %s%s.\n", pos[0], pos[1], scope)
	}
	return nil
}
