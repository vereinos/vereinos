package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"
)

const departmentsPath = "/api/v1/departments"

type department struct {
	ID             string  `json:"id"`
	ParentID       *string `json:"parent_id"`
	Name           string  `json:"name"`
	CurrentMembers *int    `json:"current_members"`
}

// departments runs `vos departments <sub>`. It reads the departments API
// like the structure page of the web interface; with a role assigned with
// a scope the core lists only the departments of the scope.
func (c *cli) departments(sub string, args []string) error {
	if sub == "list" {
		return c.departmentsList(args)
	}
	return unknownCommand("departments " + sub)
}

func (c *cli) departmentsList(args []string) error {
	set, flagURL := flags("departments list")
	asJSON := set.Bool("json", false, "print JSON")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var out struct {
		Departments []json.RawMessage `json:"departments"`
	}
	if err := cl.do(c.ctx, "GET", departmentsPath, nil, &out); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(c, nonNilRaw(out.Departments))
	}
	ds := make([]department, 0, len(out.Departments))
	byID := map[string]department{}
	for _, raw := range out.Departments {
		var d department
		if err := json.Unmarshal(raw, &d); err != nil {
			return fmt.Errorf("unexpected answer from the core: %w", err)
		}
		ds = append(ds, d)
		byID[d.ID] = d
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tPATH\tMEMBERS")
	for _, d := range ds {
		count := "-"
		if d.CurrentMembers != nil {
			count = strconv.Itoa(*d.CurrentMembers)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", d.ID, departmentPath(d, byID), count)
	}
	return tw.Flush()
}

// departmentPath is "Fußball / Jugend": the names from the top of the
// listed tree down to d. A parent that is not listed (the top of a
// scope) ends the path, and so does a cycle in a broken answer.
func departmentPath(d department, byID map[string]department) string {
	names := []string{d.Name}
	seen := map[string]bool{d.ID: true}
	for d.ParentID != nil {
		p, ok := byID[*d.ParentID]
		if !ok || seen[p.ID] {
			break
		}
		seen[p.ID] = true
		names = append(names, p.Name)
		d = p
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, " / ")
}
