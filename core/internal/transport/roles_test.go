package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/stand"
)

// withRoles is prod with a new role kasse and imker renamed, one right
// gone and one added.
func withRoles() stand.Stand {
	s := prod()
	s.Roles[1] = stand.Role{ID: "imker", Name: "Imkerei", Rights: []string{"imkerei.nachweise.drucken", "imkerei.staende.lesen"}}
	s.Roles = append(s.Roles, stand.Role{ID: "kasse", Name: "Kasse", Rights: []string{"core.members.read"}})
	return s
}

// state is everything a transport must not change besides the roles of
// the plan: holders per role and the effective administrators.
func (e *env) state(t *testing.T) (map[string]int, []string) {
	t.Helper()
	ctx := context.Background()
	counts, err := e.roles.HolderCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.st.DB().QueryContext(ctx, `SELECT account_id FROM effective_admins ORDER BY account_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var admins []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		admins = append(admins, id)
	}
	return counts, admins
}

// roleEntries are the role.* entries of the roles service, oldest first.
func (e *env) roleEntries(t *testing.T) []audit.Entry {
	t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	var out []audit.Entry
	for i := len(recs) - 1; i >= 0; i-- {
		out = append(out, recs[i].Entry)
	}
	return out
}

func TestPlanRoles(t *testing.T) {
	e := newEnv(t)
	rec := e.do("admin", PlanPath, string(stand.Encode(withRoles())))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var p planJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	two := 2
	want := steps(
		stepJSON{Kind: "role_create", Role: "kasse", Name: "Kasse", Add: []string{"core.members.read"}},
		stepJSON{Kind: "role_update", Role: "imker", Name: "Imkerei", Add: []string{"imkerei.nachweise.drucken"}, Remove: []string{"imkerei.staende.schreiben"}, Holders: &two},
		stepJSON{Kind: "verify"})
	if !p.Applicable || p.Refusal != "" || !reflect.DeepEqual(p.Steps, want) {
		t.Fatalf("plan %s", rec.Body)
	}
	// Only a number: no account of the holders.
	if strings.Contains(rec.Body.String(), "acc-") || strings.Count(rec.Body.String(), `"holders"`) != 1 {
		t.Fatalf("holders %s", rec.Body)
	}
	// A rename without lost rights has no number of holders.
	renamed := prod()
	renamed.Roles[1].Name = "Bienen"
	if p := planOf(t, e, renamed); len(p.Steps) != 2 || p.Steps[0].Holders != nil {
		t.Fatalf("rename %+v", p.Steps)
	}

	unknown := withRoles()
	unknown.Roles[3].Rights = []string{"kasse.bookings.write"}
	if p := planOf(t, e, unknown); p.Applicable || p.Refusal != RefusalUnknownRight {
		t.Fatalf("unknown right %+v", p)
	}
	many := prod()
	for i := range MaxRoleSteps + 1 {
		many.Roles = append(many.Roles, stand.Role{ID: fmt.Sprintf("r%02d", i), Name: "R"})
	}
	if p := planOf(t, e, many); p.Applicable || p.Refusal != RefusalTooManyRoles {
		t.Fatalf("too many roles %+v", p.Refusal)
	}
	if e.sup.count() != 0 || len(e.audit.all()) != 0 {
		t.Fatal("plan changed something")
	}
}

func TestPlanIDCoversRoles(t *testing.T) {
	base := stand.Step{Kind: stand.StepRoleUpdate, Role: "kasse", Name: "Kasse", Add: []string{"a.b"}, Remove: []string{"c.d"}}
	id := planID([]stand.Step{base})
	for name, change := range map[string]func(*stand.Step){
		"add":       func(s *stand.Step) { s.Add = []string{"a.c"} },
		"remove":    func(s *stand.Step) { s.Remove = []string{"c.e"} },
		"swapped":   func(s *stand.Step) { s.Add, s.Remove = s.Remove, s.Add },
		"name":      func(s *stand.Step) { s.Name = "Kassen" },
		"no name":   func(s *stand.Step) { s.Name = "" },
		"name NUL":  func(s *stand.Step) { s.Name = "Kasse\x00c.d" },
		"role":      func(s *stand.Step) { s.Role = "kassa" },
		"kind":      func(s *stand.Step) { s.Kind = stand.StepRoleCreate },
		"more adds": func(s *stand.Step) { s.Add = []string{"a.b", "c.d"} },
	} {
		s := base
		change(&s)
		if planID([]stand.Step{s}) == id {
			t.Errorf("%s: same plan ID", name)
		}
	}
}

func TestPlanIDCoversConfig(t *testing.T) {
	base := stand.Step{Kind: stand.StepConfigSet, Key: "member_retention_years", From: "3", To: "2"}
	id := planID([]stand.Step{base})
	for name, change := range map[string]func(*stand.Step){
		"key":     func(s *stand.Step) { s.Key = "inbox_quota_mb" },
		"to":      func(s *stand.Step) { s.To = "1" },
		"from":    func(s *stand.Step) { s.From = "4" },
		"swapped": func(s *stand.Step) { s.From, s.To = s.To, s.From },
		"no key":  func(s *stand.Step) { s.Key = "" },
	} {
		s := base
		change(&s)
		if planID([]stand.Step{s}) == id {
			t.Errorf("%s: same plan ID", name)
		}
	}
}

// A plan of role steps only needs no supervisor: the roles are as in the
// target afterwards, assignments and administrators stay, the new plan
// is empty and the audit log has the whole story.
func TestApplyRolesOnly(t *testing.T) {
	for _, noSup := range []bool{false, true} {
		t.Run(fmt.Sprintf("without supervisor %v", noSup), func(t *testing.T) {
			e := newEnv(t)
			if noSup {
				e.h.opts.Supervisor = nil
			}
			counts, admins := e.state(t)
			before := len(e.roleEntries(t))
			p := planOf(t, e, withRoles())
			rec := e.do("admin", ApplyPath, applyBody(withRoles(), p.PlanID))
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"roles_applied":true,"verified":true}` {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			got, err := e.standRoles(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if want := withRoles().Roles; !reflect.DeepEqual(stand.Encode(stand.Stand{Roles: got}), stand.Encode(stand.Stand{Roles: want})) {
				t.Fatalf("roles %+v", got)
			}
			if c, a := e.state(t); !reflect.DeepEqual(c, counts) || !reflect.DeepEqual(a, admins) {
				t.Fatalf("assignments %v -> %v, admins %v -> %v", counts, c, admins, a)
			}
			if again := planOf(t, e, withRoles()); again.Refusal != RefusalNothing {
				t.Fatalf("plan afterwards %+v", again)
			}
			if e.sup.count() != 0 {
				t.Fatal("a job started")
			}

			entries := e.audit.all()
			if len(entries) != 2 {
				t.Fatalf("entries %+v", entries)
			}
			a, f := entries[0], entries[1]
			actor := audit.Actor{Type: audit.ActorUser, ID: acc1}
			if a.Action != ActionApply || a.Actor != actor || a.Details["roles"] != "2" || a.Details["updates"] != "0" ||
				a.Details["steps"] != "role kasse,role imker" {
				t.Fatalf("apply entry %+v", a)
			}
			if f.Action != ActionFinished || f.Actor != actor || f.Details["verified"] != "true" || f.Details["roles_applied"] != "true" ||
				f.Details["result"] != modules.JobSucceeded || f.Details["plan_id"] != p.PlanID {
				t.Fatalf("finished entry %+v", f)
			}
			assertDetails(t, a)
			assertDetails(t, f)
			var actions []string
			for _, re := range e.roleEntries(t)[before:] {
				if re.Actor != actor {
					t.Fatalf("role entry by %+v", re.Actor)
				}
				actions = append(actions, re.Action+" "+re.Target.ID)
			}
			want := []string{"role.create kasse", "role.right_grant kasse", "role.rename imker", "role.right_revoke imker", "role.right_grant imker"}
			if !reflect.DeepEqual(actions, want) {
				t.Fatalf("role entries %v", actions)
			}
		})
	}
}

// A role step that may not be applied leaves every role as it was.
func TestApplyRolesRefused(t *testing.T) {
	escalation := prod()
	escalation.Roles = append(escalation.Roles,
		stand.Role{ID: "a-ok", Name: "Darf", Rights: []string{"core.members.read"}},
		stand.Role{ID: "z-bad", Name: "Darf nicht", Rights: []string{"core.system.read"}})
	ownAdmin := prod()
	ownAdmin.Roles[0].Builtin = false
	builtinTarget := withRoles()
	builtinTarget.Roles[0] = stand.Role{ID: roles.AdminRole, Name: "Admin", Rights: []string{}}
	gap := prod()
	gap.Roles = append(gap.Roles, stand.Role{ID: "z-gap", Name: "Lücke", Rights: []string{"core.members.write"}})
	for _, tc := range []struct {
		name   string
		who    string
		target stand.Stand
		// stale are the roles the plan saw, not those of the database.
		stale  []stand.Role
		before func(e *env)
		status int
		code   string
	}{
		{name: "escalation, last step", who: "limited", target: escalation, status: http.StatusForbidden, code: "roles_forbidden"},
		{name: "role deleted since the plan", who: "admin", target: withRoles(), stale: prod().Roles,
			before: func(e *env) {
				if err := e.roles.DeleteRole(context.Background(), audit.Actor{Type: audit.ActorUser, ID: acc1}, "imker"); err != nil {
					t.Fatal(err)
				}
			}, status: http.StatusConflict, code: "plan_changed"},
		{name: "role built in since the plan", who: "admin", target: builtinTarget, stale: ownAdmin.Roles, status: http.StatusConflict, code: "plan_changed"},
		// The core does not add prerequisites; it refuses the new gap.
		{name: "missing prerequisite", who: "admin", target: gap, status: http.StatusConflict, code: RefusalMissingRequirement},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			if tc.before != nil {
				tc.before(e)
			}
			e.staleRoles = tc.stale
			before, err := e.standRoles(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			counts, admins := e.state(t)
			roleLog := len(e.roleEntries(t))
			p := planOf(t, e, tc.target)
			if !p.Applicable {
				t.Fatalf("plan %+v", p)
			}
			rec := e.do(tc.who, ApplyPath, applyBody(tc.target, p.PlanID))
			if rec.Code != tc.status || errorOf(rec) != tc.code || strings.Contains(rec.Body.String(), "roles_applied") {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			after, _ := e.standRoles(context.Background())
			if !reflect.DeepEqual(after, before) || len(e.roleEntries(t)) != roleLog {
				t.Fatalf("roles %+v -> %+v", before, after)
			}
			if c, a := e.state(t); !reflect.DeepEqual(c, counts) || !reflect.DeepEqual(a, admins) {
				t.Fatal("assignments changed")
			}
			entries := e.audit.all()
			if len(entries) != 2 || entries[1].Details["roles_applied"] != "false" || entries[1].Details["code"] != tc.code {
				t.Fatalf("entries %+v", entries)
			}
		})
	}
}

// A plan with module updates and roles applies the roles before the job
// starts; a job that does not start leaves them applied.
func TestApplyMixed(t *testing.T) {
	mixed := func() stand.Stand {
		s := withRoles()
		s.Modules[1].Version = "2026.11.0"
		return s
	}
	t.Run("started", func(t *testing.T) {
		e := newEnv(t)
		applied := false
		e.sup.onStart = func() {
			r, err := e.roles.GetRole(context.Background(), "kasse")
			applied = err == nil && r.Name == "Kasse"
		}
		p := planOf(t, e, mixed())
		rec := e.do("admin", ApplyPath, applyBody(mixed(), p.PlanID))
		if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"roles_applied":true`) || !applied {
			t.Fatalf("%d %s, roles before the job %v", rec.Code, rec.Body, applied)
		}
		if want := []modules.Update{{Module: "kasse", Version: "2026.11.0"}}; !reflect.DeepEqual(e.sup.started[0].Updates, want) {
			t.Fatalf("started %+v", e.sup.started)
		}
		cur := prod()
		cur.Modules[1].Version = "2026.11.0"
		e.setCurrent(cur)
		e.sup.end(modules.JobSucceeded, "", "succeeded")
		f := waitEntries(t, e.audit, 2)[1]
		if f.Details["roles_applied"] != "true" || f.Details["verified"] != "true" {
			t.Fatalf("finished %+v", f)
		}
		assertDetails(t, f)
	})
	t.Run("busy", func(t *testing.T) {
		e := newEnv(t)
		e.sup.startErr = modules.ErrBusy
		p := planOf(t, e, mixed())
		rec := e.do("admin", ApplyPath, applyBody(mixed(), p.PlanID))
		if rec.Code != http.StatusConflict || strings.TrimSpace(rec.Body.String()) != `{"error":"busy","roles_applied":true}` {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		again := planOf(t, e, mixed())
		want := steps(stepJSON{Kind: "backup"}, stepJSON{Kind: "module_update", Module: "kasse", From: "2026.10.1", To: "2026.11.0"}, stepJSON{Kind: "verify"})
		if !reflect.DeepEqual(again.Steps, want) || again.PlanID == p.PlanID {
			t.Fatalf("plan afterwards %+v", again.Steps)
		}
		f := e.audit.all()[1]
		if f.Action != ActionFinished || f.Details["code"] != "busy" || f.Details["roles_applied"] != "true" {
			t.Fatalf("finished %+v", f)
		}
	})
	// Checked before anything changes: a running job or a supervisor
	// that does not answer leaves the roles alone.
	for _, tc := range []struct {
		name   string
		setup  func(*fakeSup)
		status int
		code   string
	}{
		{"job running", func(f *fakeSup) {
			f.jobs = []modules.Job{{ID: jobID, Action: modules.ActionBackup, State: modules.JobRunning}}
		}, http.StatusConflict, "busy"},
		{"supervisor silent", func(f *fakeSup) { f.jobsErr = modules.ErrUnreachable }, http.StatusServiceUnavailable, "supervisor_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tc.setup(e.sup)
			p := planOf(t, e, mixed())
			rec := e.do("admin", ApplyPath, applyBody(mixed(), p.PlanID))
			if rec.Code != tc.status || errorOf(rec) != tc.code || strings.Contains(rec.Body.String(), "roles_applied") {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if _, err := e.roles.GetRole(context.Background(), "kasse"); err == nil || e.sup.count() != 0 || len(e.audit.all()) != 0 {
				t.Fatal("something changed")
			}
		})
	}
}

// From the web terminal the confirmation shows the role steps with the
// number of holders; the confirmed plan of roles only has no job.
func TestApplyRolesTerminal(t *testing.T) {
	e := newEnv(t)
	p := planOf(t, e, withRoles())
	if rec := e.do("stale", ApplyPath, applyBody(withRoles(), p.PlanID), "t1"); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	a := e.conf.requested[0]
	two := 2
	want := []terminalRole{{"role_create", "kasse", "Kasse", []string{"core.members.read"}, nil, nil},
		{"role_update", "imker", "Imkerei", []string{"imkerei.nachweise.drucken"}, []string{"imkerei.staende.schreiben"}, &two}}
	if len(a.Steps) != 0 || len(a.Roles) != 2 {
		t.Fatalf("action %+v", a)
	}
	for i, r := range a.Roles {
		got := terminalRole{r.Kind, r.Role, r.Name, r.Add, r.Remove, r.Holders}
		if !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("role %d: %+v", i, got)
		}
	}
	id, job, status, code := e.h.RunConfirmed(context.Background(), access.Principal{ID: acc1, Fresh: true}, "sess-t", a)
	if id != "" || job != (rolesOnlyJSON{RolesApplied: true, Verified: true}) || status != 0 || code != "" {
		t.Fatalf("confirmed: %q %v %d %s", id, job, status, code)
	}
	if e.audit.all()[0].Details["via"] != ViaTerminal {
		t.Fatalf("entry %+v", e.audit.all()[0])
	}

	// Mixed, and the supervisor busy: the roles stay, the shell learns it.
	e = newEnv(t)
	mixed := withRoles()
	mixed.Modules[0].Version = "2026.11.0"
	p = planOf(t, e, mixed)
	e.do("stale", ApplyPath, applyBody(mixed, p.PlanID), "t1")
	e.sup.startErr = modules.ErrBusy
	if _, _, status, code := e.h.RunConfirmed(context.Background(), access.Principal{ID: acc1, Fresh: true}, "sess-t", e.conf.requested[0]); status != http.StatusConflict || code != CodeRolesAppliedOnly {
		t.Fatalf("busy: %d %s", status, code)
	}
}

type terminalRole struct {
	Kind, Role, Name string
	Add, Remove      []string
	Holders          *int
}

// A role bound to a rule group that gets a sensitive right needs the
// confirmation of its reach under role:<id>; with it the transport
// applies it, without it nothing changes.
func TestApplyRolesSensitiveReach(t *testing.T) {
	c := newClubEnv(t)
	ctx := context.Background()
	g, err := c.groups.Create(ctx, root, groups.NewGroup{Name: "Alle", Key: "alle", Kind: groups.KindRule,
		Rule: []groups.RuleLine{{DepartmentID: c.fussball, Subtree: true}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		c.roles.ApplyDefinitions(ctx, root, []roles.Change{{ID: "kassierer", Create: true, Name: "Kassierer", Rights: []access.Right{access.MembersRead}}}),
		c.roles.BindGroup(ctx, root, "kassierer", g.ID, nil),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	target := c.prodStand(t)
	for i, r := range target.Roles {
		if r.ID == "kassierer" {
			target.Roles[i].Rights = []string{"core.members.read", "core.roles.read", "core.roles.write"}
		}
	}
	p := planOf(t, c.env, target)
	want := steps(stepJSON{Kind: "role_update", Role: "kassierer", Add: []string{"core.roles.read", "core.roles.write"}, Reach: intp(3), Confirm: "role:kassierer"},
		stepJSON{Kind: "verify"})
	if !p.Applicable || !reflect.DeepEqual(p.Steps, want) {
		t.Fatalf("plan %+v", p)
	}
	before := c.snapshot(t)
	for _, extra := range []string{``, `,"confirm_reach":{"role:kassierer":2}`} {
		if code, body := apply(c.env, "admin", target, p.PlanID, extra); code != http.StatusConflict ||
			body != `{"error":"confirmation_required","reach":{"role:kassierer":3}}` {
			t.Fatalf("%q: %d %s", extra, code, body)
		}
	}
	if c.snapshot(t) != before {
		t.Fatal("something changed")
	}
	if code, body := apply(c.env, "admin", target, p.PlanID, `,"confirm_reach":{"role:kassierer":3}`); code != http.StatusOK ||
		body != `{"roles_applied":true,"verified":true}` {
		t.Fatalf("%d %s", code, body)
	}
	if r, err := c.roles.GetRole(ctx, "kassierer"); err != nil || !slices.Contains(r.Rights, access.RolesWrite) {
		t.Fatalf("role %+v %v", r, err)
	}
}
