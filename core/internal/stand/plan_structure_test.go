package stand

import (
	"reflect"
	"slices"
	"testing"
)

// structProd is production with a structure: fussball with the fee type
// jugend, below it fussball-a; the rule group jugend with the role kasse,
// the manual group helfer. Roles: admin (built in), kasse, vorstand.
func structProd() Stand {
	s := prodStand()
	s.Roles = append(s.Roles, Role{ID: "kasse", Name: "Kasse"}, Role{ID: "vorstand", Name: "Vorstand"})
	s.Departments = []Department{
		{Key: "fussball", Name: "Fußball", FeeTypes: []FeeType{{Key: "jugend", Name: "Jugend"}}},
		{Key: "fussball-a", Name: "A-Jugend", Parent: "fussball"},
	}
	s.Groups = []Group{
		{Key: "jugend", Name: "Jugend", Kind: KindRule, Rule: []RuleLine{{Department: "fussball", FeeType: "jugend"}}, Roles: []string{"kasse"}},
		{Key: "helfer", Name: "Helfer", Kind: KindManual},
	}
	return normalize(s)
}

func TestPlanStructure(t *testing.T) {
	same := func(*Stand) {}
	cases := []struct {
		name   string
		with   bool
		target func(*Stand)
		curr   func(*Stand)
		steps  []Step
		notes  []Note
	}{
		{name: "same", target: same, curr: same},
		{name: "same with departments", with: true, target: same, curr: same},
		{
			name: "every kind of step, in order",
			with: true,
			target: func(s *Stand) {
				s.Roles = append(s.Roles, Role{ID: "trainer", Name: "Trainer"})
				s.Departments = append(s.Departments,
					// Created after its parent tennis, whatever the keys.
					Department{Key: "a-tennis-jugend", Name: "Tennis-Jugend", Parent: "tennis"},
					Department{Key: "tennis", Name: "Tennis", FeeTypes: []FeeType{{Key: "voll", Name: "Voll"}}})
				s.Departments[0].Name = "Fußball e.V." // fussball
				s.Departments[0].FeeTypes = []FeeType{{Key: "jugend", Name: "Jugendliche"}, {Key: "erwachsene", Name: "Erwachsene"}}
				s.Groups[1].Name = "Jugend alle"                                                 // jugend
				s.Groups[1].Rule = []RuleLine{{Department: "fussball", Subtree: true}}           // whole new rule
				s.Groups[1].Roles = []string{"kasse", "vorstand", "trainer"}                     // two new bindings
				s.Groups = append(s.Groups, Group{Key: "tennis", Name: "Tennis", Kind: KindRule, // new group on new keys
					Rule: []RuleLine{{Department: "tennis", FeeType: "voll"}}, Roles: []string{"trainer"}})
			},
			curr: same,
			steps: []Step{
				{Kind: StepRoleCreate, Role: "trainer", Name: "Trainer"},
				{Kind: StepDepartmentCreate, Department: "tennis", Name: "Tennis"},
				{Kind: StepDepartmentCreate, Department: "a-tennis-jugend", Name: "Tennis-Jugend", Parent: "tennis"},
				{Kind: StepDepartmentUpdate, Department: "fussball", Name: "Fußball e.V."},
				{Kind: StepFeeTypeCreate, Department: "fussball", FeeType: "erwachsene", Name: "Erwachsene"},
				{Kind: StepFeeTypeCreate, Department: "tennis", FeeType: "voll", Name: "Voll"},
				{Kind: StepFeeTypeUpdate, Department: "fussball", FeeType: "jugend", Name: "Jugendliche"},
				{Kind: StepGroupCreate, Group: "tennis", Name: "Tennis", GroupKind: KindRule, Rule: []RuleLine{{Department: "tennis", FeeType: "voll"}}},
				{Kind: StepGroupUpdate, Group: "jugend", Name: "Jugend alle", Rule: []RuleLine{{Department: "fussball", Subtree: true}}},
				{Kind: StepRoleGroupBind, Role: "trainer", Group: "jugend"},
				{Kind: StepRoleGroupBind, Role: "vorstand", Group: "jugend"},
				{Kind: StepRoleGroupBind, Role: "trainer", Group: "tennis"},
				{Kind: StepVerify},
			},
		},
		{
			name:   "same name, other key: a new entry",
			with:   true,
			target: func(s *Stand) { s.Departments = append(s.Departments, Department{Key: "fb", Name: "Fußball"}) },
			curr:   same,
			steps:  []Step{{Kind: StepDepartmentCreate, Department: "fb", Name: "Fußball"}, {Kind: StepVerify}},
		},
		{
			name:   "rename of a group only",
			target: func(s *Stand) { s.Groups[0].Name = "Helfende" },
			curr:   same,
			steps:  []Step{{Kind: StepGroupUpdate, Group: "helfer", Name: "Helfende"}, {Kind: StepVerify}},
		},
		{
			name: "without departments, a rule on a new department is key_missing",
			target: func(s *Stand) {
				s.Departments = append(s.Departments, Department{Key: "tennis", Name: "Tennis"})
				s.Departments[0].Name = "Fußball e.V."
				s.Groups = append(s.Groups, Group{Key: "tennis", Name: "Tennis", Kind: KindRule, Rule: []RuleLine{{Department: "tennis"}}, Roles: []string{"kasse"}})
				s.Groups[0].Roles = []string{"vorstand"}
			},
			curr:  same,
			steps: []Step{{Kind: StepRoleGroupBind, Role: "vorstand", Group: "helfer"}, {Kind: StepVerify}},
			notes: []Note{{NoteKeyMissing, "groups.tennis.rule.tennis"}},
		},
		{
			name: "a new fee type is missing without departments",
			target: func(s *Stand) {
				s.Departments[0].FeeTypes = append(s.Departments[0].FeeTypes, FeeType{Key: "familie", Name: "Familie"})
				s.Groups[1].Rule = []RuleLine{{Department: "fussball", FeeType: "familie"}}
				s.Groups[1].Roles = []string{"kasse", "vorstand"}
			},
			curr:  same,
			notes: []Note{{NoteKeyMissing, "groups.jugend.rule.fussball.familie"}},
		},
		{
			name: "notes, never deletions",
			with: true,
			target: func(s *Stand) {
				s.Departments[1].Parent = ""                                // fussball-a moved
				s.Departments[0].FeeTypes = nil                             // jugend only in production
				s.Groups[1].Rule = []RuleLine{{Department: "fussball-a"}}   // jugend: new rule
				s.Groups[1].Roles = []string{"admin", "builtin", "missing"} // kasse only in production
				s.Roles = append(s.Roles, Role{ID: "builtin", Name: "B", Builtin: true})
				s.Groups = s.Groups[1:] // helfer only in production: no note
			},
			curr: same,
			steps: []Step{
				{Kind: StepGroupUpdate, Group: "jugend", Rule: []RuleLine{{Department: "fussball-a"}}},
				{Kind: StepVerify},
			},
			notes: []Note{
				{NoteDepartmentMoved, "departments.fussball-a.parent"},
				{NoteBindingAdmin, "groups.jugend.roles.admin"},
				{NoteBindingAdmin, "groups.jugend.roles.builtin"},
				{NoteBindingOnlyCurrent, "groups.jugend.roles.kasse"},
				{NoteBindingRoleMissing, "groups.jugend.roles.missing"},
			},
		},
		{
			name: "kind differs",
			target: func(s *Stand) {
				s.Groups[0].Kind = KindRule
				s.Groups[0].Rule = []RuleLine{{Department: "fussball"}}
				s.Groups[0].Roles = []string{"vorstand"}
			},
			curr:  same,
			notes: []Note{{NoteGroupKindDiffers, "groups.helfer.kind"}},
		},
		{
			name:   "a role bound in production only",
			target: func(s *Stand) { s.Groups[1].Roles = nil },
			curr:   same,
			notes:  []Note{{NoteBindingOnlyCurrent, "groups.jugend.roles.kasse"}},
		},
		{
			name:   "a department moved is a note only without the option",
			target: func(s *Stand) { s.Departments[1].Parent = "" },
			curr:   same,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, curr := structProd(), structProd()
			tc.target(&target)
			tc.curr(&curr)
			got := PlanWith(target, curr, Options{WithDepartments: tc.with})
			if len(got.Blockers) > 0 {
				t.Fatalf("blockers %+v", got.Blockers)
			}
			if !reflect.DeepEqual(got.Steps, tc.steps) {
				t.Fatalf("steps:\n%+v\nwant:\n%+v", got.Steps, tc.steps)
			}
			var notes []Note
			for _, n := range got.Notes {
				if n.Code != NoteRoleOnlyCurrent && n.Code != NoteRoleBuiltin {
					notes = append(notes, n)
				}
			}
			if !slices.Equal(notes, tc.notes) {
				t.Fatalf("notes %+v, want %+v", notes, tc.notes)
			}
			for _, s := range got.Steps {
				if s.Reach != nil || s.Confirm != "" {
					t.Fatalf("Plan set reach: %+v", s)
				}
			}
		})
	}
}

// A stand built elsewhere with an invalid structure blocks, as Decode
// would refuse it.
func TestPlanStructureInvalid(t *testing.T) {
	target := structProd()
	target.Groups[0].Key = "Helfer!"
	got := Plan(target, structProd())
	if len(got.Steps) != 0 || !slices.Contains(got.Blockers, Blocker{Code: BlockInvalidID, Side: SideTarget}) {
		t.Fatalf("%+v", got)
	}
}
