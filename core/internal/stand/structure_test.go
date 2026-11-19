package stand

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// A file of format 1 has no structure: Decode takes it with empty lists,
// and Encode writes format 2.
func TestDecodeFormat1(t *testing.T) {
	v1 := `{
  "format": "vereinos-stand/1",
  "core": {"version": "2026.11.0", "schema": 42},
  "config": {},
  "modules": [],
  "roles": [{"id": "kasse", "name": "Kasse", "builtin": false, "rights": []}]
}`
	s, err := Decode([]byte(v1))
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != Format || s.Departments == nil || s.Groups == nil || len(s.Departments)+len(s.Groups) != 0 || s.Roles[0].ID != "kasse" {
		t.Fatalf("%+v", s)
	}
	if res := Plan(s, sample()); slices.ContainsFunc(res.Steps, Step.IsStructure) {
		t.Fatalf("structure steps from a file of format 1: %+v", res.Steps)
	}
}

func TestDecodeStructureRefuses(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Stand)
		want   string
	}{
		{"department key invalid", func(s *Stand) { s.Departments[0].Key = "Fußball" }, `department key "Fußball"`},
		{"department key with a dot", func(s *Stand) { s.Departments[0].Key = "fuss.ball" }, `department key`},
		{"department key too long", func(s *Stand) { s.Departments[0].Key = strings.Repeat("a", 65) }, `department key`},
		{"department twice", func(s *Stand) { s.Departments[0].Key = "fussball" }, `department "fussball" appears twice`},
		{"fee type key invalid", func(s *Stand) { s.Departments[1].FeeTypes[0].Key = "" }, `fee type key ""`},
		{"fee type twice", func(s *Stand) { s.Departments[1].FeeTypes[0].Key = "erwachsene" }, `fee type "erwachsene" of department "fussball" appears twice`},
		{"parent missing", func(s *Stand) { s.Departments[0].Parent = "tennis" }, `parent "tennis"`},
		{"cycle", func(s *Stand) { s.Departments[1].Parent = "fussball-a" }, `cycle`},
		{"own parent", func(s *Stand) { s.Departments[0].Parent = "fussball-a" }, `cycle`},
		{"too deep", func(s *Stand) {
			for i := range MaxDepth {
				s.Departments = append(s.Departments, Department{Key: fmt.Sprintf("d%d", i), Name: "D", Parent: chainParent(i)})
			}
		}, `deeper than 5 levels`},
		{"too many departments", func(s *Stand) {
			for i := range MaxDepartments - 1 {
				s.Departments = append(s.Departments, Department{Key: fmt.Sprintf("x%d", i), Name: "X"})
			}
		}, `more than 200 departments`},
		{"too many fee types", func(s *Stand) {
			for i := range MaxFeeTypes - 1 {
				s.Departments[1].FeeTypes = append(s.Departments[1].FeeTypes, FeeType{Key: fmt.Sprintf("f%d", i), Name: "F"})
			}
		}, `more than 20 fee types`},
		{"group key invalid", func(s *Stand) { s.Groups[1].Key = "jugend " }, `group key`},
		{"group twice", func(s *Stand) { s.Groups[1].Key = "jugend" }, `group "jugend" appears twice`},
		{"unknown kind", func(s *Stand) { s.Groups[1].Kind = "smart" }, `unknown kind`},
		{"manual group with a rule", func(s *Stand) { s.Groups[1].Rule = []RuleLine{{Department: "fussball"}} }, `manual group "helfer" has a rule`},
		{"rule group without lines", func(s *Stand) { s.Groups[0].Rule = nil }, `needs 1 to 20 lines`},
		{"too many lines", func(s *Stand) {
			for i := range MaxRuleLines - 1 {
				s.Departments = append(s.Departments, Department{Key: fmt.Sprintf("x%d", i), Name: "X"})
				s.Groups[0].Rule = append(s.Groups[0].Rule, RuleLine{Department: fmt.Sprintf("x%d", i)})
			}
		}, `needs 1 to 20 lines`},
		{"unknown department in a rule", func(s *Stand) { s.Groups[0].Rule[0].Department = "tennis" }, `names department "tennis"`},
		{"unknown fee type in a rule", func(s *Stand) { s.Groups[0].Rule[1].FeeType = "senioren" }, `names fee type "senioren"`},
		{"fee type of another department", func(s *Stand) { s.Groups[0].Rule[0].FeeType = "jugend"; s.Groups[0].Rule[0].Subtree = false }, `names fee type "jugend"`},
		{"fee type with subtree", func(s *Stand) { s.Groups[0].Rule[1].Subtree = true }, `fee type with sub-departments`},
		{"line twice", func(s *Stand) { s.Groups[0].Rule[0] = s.Groups[0].Rule[1] }, `has a line twice`},
		{"role id invalid", func(s *Stand) { s.Groups[0].Roles[0] = "Kasse" }, `role id "Kasse"`},
		{"role twice", func(s *Stand) { s.Groups[0].Roles[1] = "kasse" }, `names role "kasse" twice`},
		{"too many roles", func(s *Stand) {
			for i := range MaxGroupRoles - 1 {
				s.Groups[0].Roles = append(s.Groups[0].Roles, fmt.Sprintf("r%d", i))
			}
		}, `more than 10 roles`},
		{"too many groups", func(s *Stand) {
			for i := range MaxGroups - 1 {
				s.Groups = append(s.Groups, Group{Key: fmt.Sprintf("g%d", i), Name: "G", Kind: KindManual})
			}
		}, `more than 200 groups`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// sample has fussball-a, fussball and jugend, helfer.
			s := sample()
			s.Departments[1].FeeTypes = slices.Clone(s.Departments[1].FeeTypes)
			s.Groups[0].Rule = []RuleLine{{Department: "fussball-a", Subtree: true}, {Department: "fussball", FeeType: "jugend"}}
			s.Groups[0].Roles = []string{"kasse", "admin"}
			tc.change(&s)
			// Not through Encode, which drops a role named twice.
			s.Format = Format
			data, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Decode(data)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v, want %s", err, tc.want)
			}
		})
	}
	if _, err := Decode(Encode(sample())); err != nil {
		t.Fatal(err)
	}
}

// chainParent is the parent of the department d<i> of a chain below fussball-a.
func chainParent(i int) string {
	if i == 0 {
		return "fussball-a"
	}
	return fmt.Sprintf("d%d", i-1)
}

func TestDiffStructure(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Stand)
		want   []string
	}{
		{"same, other order", func(s *Stand) {
			slices.Reverse(s.Departments)
			slices.Reverse(s.Groups[1].Rule)
			slices.Reverse(s.Groups[1].Roles)
		}, nil},
		{"department only in b", func(s *Stand) {
			s.Departments = append(s.Departments, Department{Key: "tennis", Name: "Tennis", FeeTypes: []FeeType{{Key: "a", Name: "A"}}})
		}, []string{`+ departments.tennis: {"name":"Tennis","parent":"","fee_types":[{"key":"a","name":"A"}]}`}},
		{"department name and parent", func(s *Stand) { s.Departments[1].Name = "A-Jgd"; s.Departments[1].Parent = "" }, []string{
			`~ departments.fussball-a.name: "A-Jugend" -> "A-Jgd"`,
			`~ departments.fussball-a.parent: "fussball" -> ""`,
		}},
		{"fee types", func(s *Stand) {
			s.Departments[0].FeeTypes = []FeeType{{Key: "jugend", Name: "Jugendliche"}, {Key: "familie", Name: "Familie"}}
		}, []string{
			`- departments.fussball.fee_types.erwachsene: {"name":"Erwachsene"}`,
			`+ departments.fussball.fee_types.familie: {"name":"Familie"}`,
			`~ departments.fussball.fee_types.jugend.name: "Jugend" -> "Jugendliche"`,
		}},
		{"group only in a", func(s *Stand) { s.Groups = s.Groups[1:] },
			[]string{`- groups.helfer: {"name":"Helfer","kind":"manual","rule":[],"roles":[]}`}},
		{"group name, kind and rule", func(s *Stand) {
			s.Groups[0].Name = "Helfende"
			s.Groups[0].Kind = KindRule
			s.Groups[0].Rule = []RuleLine{{Department: "fussball"}}
		}, []string{
			`~ groups.helfer.kind: "manual" -> "rule"`,
			`~ groups.helfer.name: "Helfer" -> "Helfende"`,
			`~ groups.helfer.rule: [] -> [{"department":"fussball","subtree":false,"fee_type":""}]`,
		}},
		{"roles bound and unbound", func(s *Stand) { s.Groups[1].Roles = []string{"kasse", "vorstand"} }, []string{
			`- groups.jugend.roles: "admin"`,
			`+ groups.jugend.roles: "vorstand"`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, b := normalize(sample()), normalize(sample())
			tc.change(&b)
			var got []string
			for _, c := range Diff(a, b) {
				got = append(got, c.String())
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("Diff:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
