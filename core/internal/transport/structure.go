package transport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/departments"
	"codeberg.org/oerm/vereinos/core/internal/groups"
	"codeberg.org/oerm/vereinos/core/internal/roles"
	"codeberg.org/oerm/vereinos/core/internal/stand"
)

// Source is the "source" of the audit entries the services write for a
// transport.
const Source = "transport"

// Querier is *sql.DB or *sql.Tx.
type Querier = departments.Querier

// errPlanChanged means production is no longer as the plan saw it: the
// plan ID or a reach differs, or an entry a step names is gone (409
// plan_changed).
var errPlanChanged = errors.New("transport: production changed since the plan")

// club is the structure of production with its internal ids, read in one
// transaction.
type club struct {
	depts  []departments.Department
	groups []groups.Group
	// bound are the role ids bound per group id.
	bound map[string][]string
}

func readClub(ctx context.Context, q Querier) (club, error) {
	var c club
	var err error
	if c.depts, err = departments.ListIn(ctx, q); err != nil {
		return club{}, err
	}
	if c.groups, err = groups.ListIn(ctx, q); err != nil {
		return club{}, err
	}
	c.bound = map[string][]string{}
	for _, g := range c.groups {
		if c.bound[g.ID], err = groups.RoleIDsOf(ctx, q, g.ID); err != nil {
			return club{}, err
		}
	}
	return c, nil
}

// Structure returns the departments and groups read in q as a stand has
// them: keys instead of internal ids, the roles bound to each group, and
// never a member, an account or who is in a manual group.
func Structure(ctx context.Context, q Querier) ([]stand.Department, []stand.Group, error) {
	c, err := readClub(ctx, q)
	if err != nil {
		return nil, nil, fmt.Errorf("transport: structure: %w", err)
	}
	ds, gs := c.stand()
	return ds, gs, nil
}

func (c club) stand() ([]stand.Department, []stand.Group) {
	keyOf, feeKeyOf := map[string]string{}, map[string]string{}
	for _, d := range c.depts {
		keyOf[d.ID] = d.Key
		for _, f := range d.FeeTypes {
			feeKeyOf[f.ID] = f.Key
		}
	}
	ds := make([]stand.Department, 0, len(c.depts))
	for _, d := range c.depts {
		sd := stand.Department{Key: d.Key, Name: d.Name, Parent: keyOf[d.ParentID], FeeTypes: []stand.FeeType{}}
		for _, f := range d.FeeTypes {
			sd.FeeTypes = append(sd.FeeTypes, stand.FeeType{Key: f.Key, Name: f.Name})
		}
		ds = append(ds, sd)
	}
	gs := make([]stand.Group, 0, len(c.groups))
	for _, g := range c.groups {
		sg := stand.Group{Key: g.Key, Name: g.Name, Kind: string(g.Kind), Rule: []stand.RuleLine{}, Roles: slices.Clone(c.bound[g.ID])}
		for _, l := range g.Rule {
			sg.Rule = append(sg.Rule, stand.RuleLine{Department: keyOf[l.DepartmentID], Subtree: l.Subtree, FeeType: feeKeyOf[l.FeeTypeID]})
		}
		gs = append(gs, sg)
	}
	return ds, gs
}

// ids resolves keys of production to internal ids; apply adds what it
// creates.
type ids struct {
	dept  map[string]string
	fee   map[string]map[string]string // department key → fee type key → id
	group map[string]groups.Group      // by key
}

func (c club) ids() ids {
	out := ids{dept: map[string]string{}, fee: map[string]map[string]string{}, group: map[string]groups.Group{}}
	for _, d := range c.depts {
		out.dept[d.Key] = d.ID
		out.fee[d.Key] = map[string]string{}
		for _, f := range d.FeeTypes {
			out.fee[d.Key][f.Key] = f.ID
		}
	}
	for _, g := range c.groups {
		out.group[g.Key] = g
	}
	return out
}

// rule resolves the lines of rule; with partial it leaves out a line whose
// department or fee type production does not have (a new one has no
// members), else such a line is ok false.
func (in ids) rule(rule []stand.RuleLine, partial bool) (out []groups.RuleLine, ok bool) {
	out = []groups.RuleLine{}
	for _, l := range rule {
		d, okD := in.dept[l.Department]
		f, okF := in.fee[l.Department][l.FeeType]
		if !okD || (l.FeeType != "" && !okF) {
			if partial {
				continue
			}
			return nil, false
		}
		out = append(out, groups.RuleLine{DepartmentID: d, Subtree: l.Subtree, FeeTypeID: f})
	}
	return out, true
}

// confirmKey is the key under which step s is confirmed.
func confirmKey(s stand.Step) string {
	switch s.Kind {
	case stand.StepRoleGroupBind:
		return s.Role + "@" + s.Group
	case stand.StepGroupUpdate:
		return "group:" + s.Group
	}
	return "role:" + s.Role
}

// addReach sets Reach and Confirm of every step of p that needs a
// confirmation, read in q as the steps before it leave production: each
// role_group_bind, each group_update of a group with bound roles and each
// role_update that adds a sensitive right (roles.Sensitive) to a role
// bound to a rule group. The reach counts as roles.Service.BindGroup
// does. Nothing is written: departments and fee types the plan creates
// have no members yet, so a rule counts with the lines on those of
// production only. The plan ID covers the result.
func (h *Handler) addReach(ctx context.Context, q Querier, p *Plan, c club) error {
	in := c.ids()
	// rules are the rules of rule groups as the plan leaves them, by key;
	// a group the plan creates without one is manual and reaches nobody.
	rules := map[string][]stand.RuleLine{}
	created := map[string]bool{}
	today := h.opts.Roles.Today()
	countGroup := func(key string) (int, error) {
		if rule, ok := rules[key]; ok {
			lines, _ := in.rule(rule, true)
			members, err := groups.MembersReachedByRule(ctx, q, lines, today)
			if err != nil {
				return 0, err
			}
			return h.opts.Roles.ReachOfMembers(ctx, q, members)
		}
		if created[key] {
			return 0, nil
		}
		g, ok := in.group[key]
		if !ok {
			return 0, errPlanChanged
		}
		return h.opts.Roles.ReachIn(ctx, q, []string{g.ID})
	}
	// cache holds the reach per group key: all bindings of a group reach
	// the same people. A new rule drops the entry.
	cache := map[string]int{}
	reachOfGroup := func(key string) (int, error) {
		if n, ok := cache[key]; ok {
			return n, nil
		}
		n, err := countGroup(key)
		if err == nil {
			cache[key] = n
		}
		return n, err
	}
	for i := range p.Steps {
		s := &p.Steps[i]
		var n int
		var err error
		switch s.Kind {
		case stand.StepRoleUpdate:
			if !slices.ContainsFunc(s.Add, func(r string) bool { return roles.Sensitive(access.Right(r)) }) {
				continue
			}
			var all []string
			rule := false
			for _, g := range c.groups {
				if slices.Contains(c.bound[g.ID], s.Role) {
					all = append(all, g.ID)
					rule = rule || g.Kind == groups.KindRule
				}
			}
			if !rule {
				continue
			}
			n, err = h.opts.Roles.ReachIn(ctx, q, all)
		case stand.StepGroupCreate:
			created[s.Group] = true
			if s.GroupKind == stand.KindRule {
				rules[s.Group] = s.Rule
			}
			continue
		case stand.StepGroupUpdate:
			if s.Rule != nil {
				rules[s.Group] = s.Rule
				delete(cache, s.Group)
			}
			if g, ok := in.group[s.Group]; !ok || len(c.bound[g.ID]) == 0 {
				continue
			}
			n, err = reachOfGroup(s.Group)
		case stand.StepRoleGroupBind:
			n, err = reachOfGroup(s.Group)
		default:
			continue
		}
		if err != nil {
			return err
		}
		s.Reach, s.Confirm = &n, confirmKey(*s)
	}
	for i, ch := range p.changes {
		for _, s := range p.Steps {
			if s.Kind == stand.StepRoleUpdate && s.Role == ch.ID && s.Reach != nil {
				n := *s.Reach
				p.changes[i].ConfirmReach = &n
			}
		}
	}
	p.ID = planID(p.Steps)
	return nil
}

// reaches returns the reach of every step of p by its confirm key.
func (p Plan) reaches() map[string]int {
	out := map[string]int{}
	for _, s := range p.Steps {
		if s.Reach != nil {
			out[s.Confirm] = *s.Reach
		}
	}
	return out
}

// hasStructure reports whether p has a step of the club structure.
func (p Plan) hasStructure() bool { return slices.ContainsFunc(p.Steps, stand.Step.IsStructure) }

// showsStructure reports whether p tells anything about the departments
// and groups of production: a structure step or a note on them.
func (p Plan) showsStructure() bool {
	return p.hasStructure() || slices.ContainsFunc(p.Notes, func(n stand.Note) bool {
		return strings.HasPrefix(n.Path, "departments.") || strings.HasPrefix(n.Path, "groups.")
	})
}

// confirmed reports whether the release confirms p: confirm_structure for
// a plan with structure steps, and the reach of every step that has one
// under its confirm key.
func (p Plan) confirmed(structure bool, reach map[string]int) bool {
	if p.hasStructure() && !structure {
		return false
	}
	for k, n := range p.reaches() {
		if got, ok := reach[k]; !ok || got != n {
			return false
		}
	}
	return true
}

// needsConfirmation reports whether p needs any confirmation.
func (p Plan) needsConfirmation() bool { return !p.confirmed(false, nil) }

// counts are the numbers of structure steps per area for the audit log.
func (p Plan) counts() (depts, fees, grps, binds int) {
	for _, s := range p.Steps {
		switch s.Kind {
		case stand.StepDepartmentCreate, stand.StepDepartmentUpdate:
			depts++
		case stand.StepFeeTypeCreate, stand.StepFeeTypeUpdate:
			fees++
		case stand.StepGroupCreate, stand.StepGroupUpdate:
			grps++
		case stand.StepRoleGroupBind:
			binds++
		}
	}
	return depts, fees, grps, binds
}

// needs returns the rights the structure steps of p need besides
// core.transport.apply: core.departments.write for departments and fee
// types, core.groups.write for groups. Bindings need the right to assign
// the role, which BindGroupTx checks.
func (p Plan) needs() []access.Right {
	depts, fees, grps, _ := p.counts()
	var out []access.Right
	if depts+fees > 0 {
		out = append(out, access.DepartmentsWrite)
	}
	if grps > 0 {
		out = append(out, access.GroupsWrite)
	}
	return out
}

// applyIn applies the role and structure steps of p in tx as by, after
// checking that by holds the rights p.needs (access.Forbidden with the
// missing ones otherwise). Every service runs its own
// checks and guards in tx; a reach that differs from the plan is
// errPlanChanged. Any error leaves tx to be rolled back: nothing of the
// plan stays.
func (h *Handler) applyIn(ctx context.Context, tx *sql.Tx, by audit.Actor, p Plan) error {
	var missing []access.Right
	for _, right := range p.needs() {
		ok, err := h.opts.Roles.HasRightTx(ctx, tx, by.ID, right)
		if err != nil {
			return err
		}
		if !ok {
			missing = append(missing, right)
		}
	}
	if len(missing) > 0 {
		return access.Forbidden(missing...)
	}
	if len(p.changes) > 0 {
		if err := h.opts.Roles.ApplyDefinitionsTx(ctx, tx, by, roles.Origin{Source: Source}, p.changes); err != nil {
			return err
		}
	}
	if !p.hasStructure() {
		return nil
	}
	c, err := readClub(ctx, tx)
	if err != nil {
		return err
	}
	in := c.ids()
	for _, s := range p.Steps {
		if err := h.applyStep(ctx, tx, by, in, s); err != nil {
			// Kind and keys only: the log and the answer never carry names.
			return fmt.Errorf("%s: %w", stepSubject(s), err)
		}
	}
	return nil
}

// applyStep applies the structure step s in tx as by; in are the IDs of
// the keys, which it updates for what it creates. Other steps do nothing.
func (h *Handler) applyStep(ctx context.Context, tx *sql.Tx, by audit.Actor, in ids, s stand.Step) error {
	d, g := h.opts.Departments, h.opts.Groups
	switch s.Kind {
	case stand.StepDepartmentCreate:
		parent := ""
		if s.Parent != "" {
			var ok bool
			if parent, ok = in.dept[s.Parent]; !ok {
				return errPlanChanged
			}
		}
		nd, err := d.CreateTx(ctx, tx, by, departments.NewDepartment{Name: s.Name, Key: s.Department, ParentID: parent}, Source)
		if err != nil {
			return err
		}
		in.dept[nd.Key], in.fee[nd.Key] = nd.ID, map[string]string{}
	case stand.StepDepartmentUpdate:
		id, ok := in.dept[s.Department]
		if !ok {
			return errPlanChanged
		}
		if _, err := d.UpdateTx(ctx, tx, by, id, departments.DepartmentChanges{Name: &s.Name}, Source); err != nil {
			return err
		}
	case stand.StepFeeTypeCreate:
		id, ok := in.dept[s.Department]
		if !ok {
			return errPlanChanged
		}
		f, err := d.CreateFeeTypeTx(ctx, tx, by, id, departments.NewFeeType{Name: s.Name, Key: s.FeeType}, Source)
		if err != nil {
			return err
		}
		in.fee[s.Department][f.Key] = f.ID
	case stand.StepFeeTypeUpdate:
		id, ok := in.fee[s.Department][s.FeeType]
		if !ok {
			return errPlanChanged
		}
		if _, err := d.UpdateFeeTypeTx(ctx, tx, by, id, departments.FeeTypeChanges{Name: &s.Name}, Source); err != nil {
			return err
		}
	case stand.StepGroupCreate:
		ng := groups.NewGroup{Name: s.Name, Key: s.Group, Kind: groups.Kind(s.GroupKind)}
		if ng.Kind == groups.KindRule {
			rule, ok := in.rule(s.Rule, false)
			if !ok {
				return errPlanChanged
			}
			ng.Rule = rule
		}
		created, err := g.CreateTx(ctx, tx, by, ng, Source)
		if err != nil {
			return err
		}
		in.group[created.Key] = created
	case stand.StepGroupUpdate:
		cur, ok := in.group[s.Group]
		if !ok {
			return errPlanChanged
		}
		var ch groups.Changes
		if s.Name != "" {
			ch.Name = &s.Name
		}
		if s.Rule != nil {
			rule, ok := in.rule(s.Rule, false)
			if !ok {
				return errPlanChanged
			}
			ch.Rule = &rule
		}
		if _, err := g.UpdateTx(ctx, tx, by, cur.ID, ch, Source); err != nil {
			return err
		}
		if err := h.sameReach(ctx, tx, s, cur.ID); err != nil {
			return err
		}
	case stand.StepRoleGroupBind:
		grp, ok := in.group[s.Group]
		if !ok {
			return errPlanChanged
		}
		if err := h.opts.Roles.BindGroupTx(ctx, tx, by, roles.Origin{Source: Source}, s.Role, grp.ID, s.Reach); err != nil {
			return err
		}
		if err := h.sameReach(ctx, tx, s, grp.ID); err != nil {
			return err
		}
	}
	return nil
}

// sameReach checks, after step s wrote, that the group groupID reaches as
// many accounts as the plan said: errPlanChanged otherwise.
func (h *Handler) sameReach(ctx context.Context, tx *sql.Tx, s stand.Step, groupID string) error {
	if s.Reach == nil {
		return nil
	}
	n, err := h.opts.Roles.ReachIn(ctx, tx, []string{groupID})
	if err != nil {
		return err
	}
	if n != *s.Reach {
		return fmt.Errorf("%w: reach of %s is %d", errPlanChanged, s.Confirm, n)
	}
	return nil
}
