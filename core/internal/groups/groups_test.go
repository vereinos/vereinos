package groups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var testActor = audit.Actor{Type: audit.ActorUser, ID: "test-admin"}

const today = "2026-11-16"

type fixture struct {
	t     *testing.T
	ctx   context.Context
	st    *store.Store
	log   *audit.Log
	depts *departments.Service
	svc   *Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	depts, err := departments.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(st, log)
	if err != nil {
		t.Fatal(err)
	}
	noon, err := time.ParseInLocation(time.DateOnly, today, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return noon.Add(12 * time.Hour) }
	return &fixture{t: t, ctx: context.Background(), st: st, log: log, depts: depts, svc: svc}
}

// member inserts a member who joined on 2020-01-01 and left on left (""
// for none) and returns its id.
func (f *fixture) member(given, left string) string {
	f.t.Helper()
	id := departments.NewID()
	var l any
	if left != "" {
		l = left
	}
	if _, err := f.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
		VALUES (?, ?, 'Mustermann', '2020-01-01', ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id, given, l); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) dept(name, parent string) string {
	f.t.Helper()
	d, err := f.depts.Create(f.ctx, testActor, departments.NewDepartment{Name: name, ParentID: parent})
	if err != nil {
		f.t.Fatal(err)
	}
	return d.ID
}

func (f *fixture) fee(dept, name string) string {
	f.t.Helper()
	ft, err := f.depts.CreateFeeType(f.ctx, testActor, dept, departments.NewFeeType{Name: name})
	if err != nil {
		f.t.Fatal(err)
	}
	return ft.ID
}

// join adds a membership of member in dept with fee ("" for none) from
// start, ended on end unless that is "".
func (f *fixture) join(member, dept, fee, start, end string) string {
	f.t.Helper()
	m, err := f.depts.Add(f.ctx, testActor, access.Scope{All: true}, member, departments.NewMembership{DepartmentID: dept, FeeTypeID: fee, StartedOn: start})
	if err != nil {
		f.t.Fatal(err)
	}
	if end != "" {
		if _, err := f.depts.UpdateMembership(f.ctx, testActor, access.Scope{All: true}, member, m.ID, departments.MembershipChanges{EndedOn: &end}); err != nil {
			f.t.Fatal(err)
		}
	}
	return m.ID
}

func (f *fixture) group(name string, kind Kind, rule ...RuleLine) Group {
	f.t.Helper()
	g, err := f.svc.Create(f.ctx, testActor, NewGroup{Name: name, Kind: kind, Rule: rule})
	if err != nil {
		f.t.Fatalf("create %q: %v", name, err)
	}
	return g
}

func (f *fixture) membersOf(id, day string) []string {
	f.t.Helper()
	ids, err := MembersOf(f.ctx, f.st.DB(), id, day)
	if err != nil {
		f.t.Fatal(err)
	}
	return ids
}

func (f *fixture) groupsOf(member, day string) []string {
	f.t.Helper()
	ids, err := GroupsOfMember(f.ctx, f.st.DB(), member, day)
	if err != nil {
		f.t.Fatal(err)
	}
	return ids
}

// groupRecords returns the audit entries of groups, oldest first.
func (f *fixture) groupRecords() []audit.Record {
	f.t.Helper()
	recs, err := f.log.List(f.ctx, audit.Filter{Limit: audit.MaxLimit, ActionPrefix: "group."})
	if err != nil {
		f.t.Fatal(err)
	}
	slices.Reverse(recs)
	return recs
}

func sorted(ids ...string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	if out == nil {
		out = []string{}
	}
	return out
}

func fieldCode(err error, field string) string {
	var v *ValidationError
	if errors.As(err, &v) {
		return v.Fields[field]
	}
	var c *ConflictError
	if errors.As(err, &c) {
		return c.Fields[field]
	}
	return ""
}

func ptr[T any](v T) *T { return &v }

func TestNew(t *testing.T) {
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(nil, log); err == nil {
		t.Error("no store accepted")
	}
	if _, err := New(st, nil); err == nil {
		t.Error("no audit log accepted")
	}
}

// Criterion 2 in the service: a manual group, its members and the
// uniqueness of name and key.
func TestManualGroup(t *testing.T) {
	f := newFixture(t)
	anna, bert := f.member("Anna", ""), f.member("Bert", "")
	g := f.group("Übungsleiter", KindManual)
	if g.Key != "uebungsleiter" || g.Kind != KindManual || g.Rule != nil {
		t.Fatalf("created %+v", g)
	}
	for range 2 { // adding twice writes once
		if err := f.svc.AddMember(f.ctx, testActor, g.ID, anna); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.AddMember(f.ctx, testActor, g.ID, bert); err != nil {
		t.Fatal(err)
	}
	if got, want := f.membersOf(g.ID, today), sorted(anna, bert); !slices.Equal(got, want) {
		t.Fatalf("members = %v, want %v", got, want)
	}
	if got := f.groupsOf(anna, today); !slices.Equal(got, []string{g.ID}) {
		t.Fatalf("groups of anna = %v", got)
	}
	ms, err := f.svc.Members(f.ctx, g.ID, today)
	if err != nil || len(ms) != 2 || ms[0].GivenName != "Anna" || ms[0].Source != KindManual {
		t.Fatalf("Members = %+v, %v", ms, err)
	}
	if err := f.svc.RemoveMember(f.ctx, testActor, g.ID, anna); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveMember(f.ctx, testActor, g.ID, anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second remove = %v", err)
	}
	if got := f.membersOf(g.ID, today); !slices.Equal(got, []string{bert}) {
		t.Fatalf("members after removing = %v", got)
	}
	var adds int
	for _, r := range f.groupRecords() {
		if r.Action == ActionMemberAdd {
			adds++
		}
	}
	if adds != 2 {
		t.Fatalf("member_add entries = %d, want 2", adds)
	}

	// Name without case, key, and the suggested key.
	if _, err := f.svc.Create(f.ctx, testActor, NewGroup{Name: "ÜBUNGSLEITER", Kind: KindManual}); fieldCode(err, "name") != departments.CodeExists {
		t.Fatalf("same name = %v", err)
	}
	if _, err := f.svc.Create(f.ctx, testActor, NewGroup{Name: "Trainer", Key: "uebungsleiter", Kind: KindManual}); fieldCode(err, "key") != departments.CodeExists {
		t.Fatalf("same key = %v", err)
	}
	if g2 := f.group("Übungs-Leiter", KindManual); g2.Key != "uebungs-leiter" {
		t.Fatalf("key = %q", g2.Key)
	}
	if g3 := f.group("Übungsleiter!", KindManual); g3.Key != "uebungsleiter-2" {
		t.Fatalf("suggested key = %q", g3.Key)
	}
	if g4 := f.group("Тренеры", KindManual); g4.Key != "group" {
		t.Fatalf("key without latin letters = %q", g4.Key)
	}
	// Adding to an unknown group, an unknown or a left member.
	gone := f.member("Gerd", "2026-11-16")
	for _, c := range []struct {
		group, member string
		check         func(error) bool
	}{
		{departments.NewID(), anna, func(err error) bool { return errors.Is(err, ErrNotFound) }},
		{"x", anna, func(err error) bool { return errors.Is(err, ErrNotFound) }},
		{g.ID, departments.NewID(), func(err error) bool { return fieldCode(err, "member_id") == departments.CodeUnknown }},
		{g.ID, "x", func(err error) bool { return fieldCode(err, "member_id") == departments.CodeUnknown }},
		{g.ID, gone, func(err error) bool { return fieldCode(err, "member_id") == CodeLeft }},
	} {
		if err := f.svc.AddMember(f.ctx, testActor, c.group, c.member); !c.check(err) {
			t.Errorf("add %s to %s = %v", c.member, c.group, err)
		}
	}
}

func TestCreateValidation(t *testing.T) {
	f := newFixture(t)
	foot, tennis := f.dept("Fußball", ""), f.dept("Tennis", "")
	youth := f.fee(foot, "Jugend")
	many := make([]RuleLine, MaxRuleLines+1)
	for i := range many {
		many[i] = RuleLine{DepartmentID: foot}
	}
	for _, c := range []struct {
		name        string
		in          NewGroup
		field, code string
	}{
		{"no name", NewGroup{Name: " ", Kind: KindManual}, "name", departments.CodeRequired},
		{"long name", NewGroup{Name: strings.Repeat("x", 65), Kind: KindManual}, "name", departments.CodeTooLong},
		{"bad key", NewGroup{Name: "X", Key: "Groß", Kind: KindManual}, "key", departments.CodeInvalidChars},
		{"no kind", NewGroup{Name: "X"}, "kind", departments.CodeRequired},
		{"unknown kind", NewGroup{Name: "X", Kind: "auto"}, "kind", departments.CodeInvalid},
		{"manual with rule", NewGroup{Name: "X", Kind: KindManual, Rule: []RuleLine{{DepartmentID: foot}}}, "rule", departments.CodeInvalid},
		{"rule without lines", NewGroup{Name: "X", Kind: KindRule}, "rule", departments.CodeRequired},
		{"too many lines", NewGroup{Name: "X", Kind: KindRule, Rule: many}, "rule", departments.CodeTooMany},
		{"malformed department", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: "x"}}}, "rule.0.department_id", departments.CodeUnknown},
		{"malformed fee type", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: foot, FeeTypeID: "x"}}}, "rule.0.fee_type_id", departments.CodeUnknown},
		{"fee type with subtree", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: foot, Subtree: true, FeeTypeID: youth}}}, "rule.0.subtree", departments.CodeInvalid},
		{"line twice", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: foot}, {DepartmentID: tennis}, {DepartmentID: foot}}}, "rule.2", CodeDuplicate},
		{"unknown department", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: foot}, {DepartmentID: departments.NewID()}}}, "rule.1.department_id", departments.CodeUnknown},
		{"unknown fee type", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: foot, FeeTypeID: departments.NewID()}}}, "rule.0.fee_type_id", departments.CodeUnknown},
		{"fee type of another department", NewGroup{Name: "X", Kind: KindRule, Rule: []RuleLine{{DepartmentID: tennis, FeeTypeID: youth}}}, "rule.0.fee_type_id", departments.CodeOtherDepartment},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := f.svc.Create(f.ctx, testActor, c.in)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("%s = %q (%v), want %q", c.field, got, err, c.code)
			}
		})
	}
	if n := len(f.groupRecords()); n != 0 {
		t.Fatalf("audit entries = %d", n)
	}
	if _, err := f.svc.Create(f.ctx, audit.Actor{Type: "robot", ID: "x"}, NewGroup{Name: "X", Kind: KindManual}); err == nil {
		t.Fatal("unknown actor accepted")
	}

	// The limit of groups.
	for i := range MaxGroups {
		if _, err := f.st.DB().Exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, ?, ?, 'manual', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
			departments.NewID(), fmt.Sprintf("g%d", i), fmt.Sprintf("G%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Create(f.ctx, testActor, NewGroup{Name: "Eine zu viel", Kind: KindManual}); fieldCode(err, "groups") != departments.CodeTooMany {
		t.Fatalf("over the limit = %v", err)
	}
}

// The preview checks a rule as Create does and writes nothing.
func TestPreviewValidation(t *testing.T) {
	f := newFixture(t)
	foot, tennis := f.dept("Fußball", ""), f.dept("Tennis", "")
	youth := f.fee(foot, "Jugend")
	many := make([]RuleLine, MaxRuleLines+1)
	for i := range many {
		many[i] = RuleLine{DepartmentID: foot}
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := f.st.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	audits := count("audit_log")
	for _, c := range []struct {
		name        string
		rule        []RuleLine
		field, code string
	}{
		{"no lines", nil, "rule", departments.CodeRequired},
		{"too many lines", many, "rule", departments.CodeTooMany},
		{"malformed department", []RuleLine{{DepartmentID: "x"}}, "rule.0.department_id", departments.CodeUnknown},
		{"malformed fee type", []RuleLine{{DepartmentID: foot, FeeTypeID: "x"}}, "rule.0.fee_type_id", departments.CodeUnknown},
		{"fee type with subtree", []RuleLine{{DepartmentID: foot, Subtree: true, FeeTypeID: youth}}, "rule.0.subtree", departments.CodeInvalid},
		{"line twice", []RuleLine{{DepartmentID: foot}, {DepartmentID: tennis}, {DepartmentID: foot}}, "rule.2", CodeDuplicate},
		{"unknown department", []RuleLine{{DepartmentID: foot}, {DepartmentID: departments.NewID()}}, "rule.1.department_id", departments.CodeUnknown},
		{"unknown fee type", []RuleLine{{DepartmentID: foot, FeeTypeID: departments.NewID()}}, "rule.0.fee_type_id", departments.CodeUnknown},
		{"fee type of another department", []RuleLine{{DepartmentID: tennis, FeeTypeID: youth}}, "rule.0.fee_type_id", departments.CodeOtherDepartment},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := f.svc.Preview(f.ctx, c.rule)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("%s = %q (%v), want %q", c.field, got, err, c.code)
			}
			// Create answers the same.
			_, err = f.svc.Create(f.ctx, testActor, NewGroup{Name: "X", Kind: KindRule, Rule: c.rule})
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("create: %s = %q (%v), want %q", c.field, got, err, c.code)
			}
		})
	}
	if n, err := f.svc.Preview(f.ctx, []RuleLine{{DepartmentID: foot, Subtree: true}}); err != nil || n != 0 {
		t.Fatalf("valid preview = %d, %v", n, err)
	}
	if count("groups") != 0 || count("group_rules") != 0 || count("audit_log") != audits {
		t.Fatal("the preview wrote")
	}
}

func TestUpdate(t *testing.T) {
	f := newFixture(t)
	foot, tennis := f.dept("Fußball", ""), f.dept("Tennis", "")
	manual := f.group("Vorstand", KindManual)
	rule := f.group("Spieler", KindRule, RuleLine{DepartmentID: foot})
	f.group("Kasse", KindManual)
	start := len(f.groupRecords())

	g, err := f.svc.Update(f.ctx, testActor, manual.ID, Changes{Name: ptr(" Vorstand "), Key: ptr("vorstand"), Kind: ptr(KindManual)})
	if err != nil || len(f.groupRecords()) != start {
		t.Fatalf("no change: %+v, %v, %d entries", g, err, len(f.groupRecords()))
	}
	g, err = f.svc.Update(f.ctx, testActor, manual.ID, Changes{Name: ptr("Gesamtvorstand"), Key: ptr("gv")})
	if err != nil || g.Name != "Gesamtvorstand" || g.Key != "gv" || g.Kind != KindManual {
		t.Fatalf("rename = %+v, %v", g, err)
	}
	newRule := []RuleLine{{DepartmentID: tennis}, {DepartmentID: foot, Subtree: true}}
	g, err = f.svc.Update(f.ctx, testActor, rule.ID, Changes{Rule: &newRule})
	if err != nil || !slices.Equal(g.Rule, newRule) {
		t.Fatalf("rule = %+v, %v", g, err)
	}
	if got, _ := f.svc.Get(f.ctx, rule.ID); !slices.Equal(got.Rule, newRule) {
		t.Fatalf("stored rule = %+v", got.Rule)
	}
	recs := f.groupRecords()
	if last := recs[len(recs)-1]; last.Action != ActionUpdate || last.Details["fields"] != "rule" || last.Target.ID != rule.ID {
		t.Fatalf("last entry = %+v", last)
	}
	if recs[len(recs)-2].Details["fields"] != "key,name" {
		t.Fatalf("rename entry = %+v", recs[len(recs)-2])
	}

	for _, c := range []struct {
		name        string
		id          string
		c           Changes
		field, code string
	}{
		{"kind", manual.ID, Changes{Kind: ptr(KindRule)}, "kind", CodeFixed},
		{"rule of a manual group", manual.ID, Changes{Rule: &newRule}, "rule", departments.CodeInvalid},
		{"empty rule", rule.ID, Changes{Rule: &[]RuleLine{}}, "rule", departments.CodeRequired},
		{"name taken", manual.ID, Changes{Name: ptr("KASSE")}, "name", departments.CodeExists},
		{"key taken", manual.ID, Changes{Key: ptr("kasse")}, "key", departments.CodeExists},
		{"bad key", manual.ID, Changes{Key: ptr("")}, "key", departments.CodeRequired},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := f.svc.Update(f.ctx, testActor, c.id, c.c); fieldCode(err, c.field) != c.code {
				t.Fatalf("err = %v, want %s=%s", err, c.field, c.code)
			}
		})
	}
	if _, err := f.svc.Update(f.ctx, testActor, departments.NewID(), Changes{Name: ptr("X")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown group = %v", err)
	}
	if err := f.svc.Delete(f.ctx, testActor, departments.NewID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown = %v", err)
	}
}

// Criterion 3: the members of a rule group by day.
func TestRuleMembers(t *testing.T) {
	f := newFixture(t)
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot)
	tennis := f.dept("Tennis", "")
	feeYouth, feeAdult := f.fee(foot, "Jugend"), f.fee(foot, "Erwachsene")

	anna := f.member("Anna", "") // foot, fee youth, from 2025
	f.join(anna, foot, feeYouth, "2025-01-01", "")
	bert := f.member("Bert", "") // sub-department youth
	f.join(bert, youth, "", "2025-01-01", "")
	carla := f.member("Carla", "") // tennis during 2025 only
	f.join(carla, tennis, "", "2025-01-01", "2025-12-31")
	dora := f.member("Dora", "") // foot, fee adult, from 2027
	f.join(dora, foot, feeAdult, "2027-01-01", "")
	emil := f.member("Emil", "2026-06-01") // foot until leaving the club
	f.join(emil, foot, "", "2025-01-01", "")
	all := []string{anna, bert, carla, dora, emil}

	for _, c := range []struct {
		name string
		rule []RuleLine
		day  string
		want []string
	}{
		{"department", []RuleLine{{DepartmentID: foot}}, today, []string{anna}},
		{"department before leaving", []RuleLine{{DepartmentID: foot}}, "2026-05-31", []string{anna, emil}},
		{"department on the leaving day", []RuleLine{{DepartmentID: foot}}, "2026-06-01", []string{anna}},
		{"with subtree", []RuleLine{{DepartmentID: foot, Subtree: true}}, today, []string{anna, bert}},
		{"sub-department alone", []RuleLine{{DepartmentID: youth, Subtree: true}}, today, []string{bert}},
		{"with fee type", []RuleLine{{DepartmentID: foot, FeeTypeID: feeYouth}}, today, []string{anna}},
		{"future membership today", []RuleLine{{DepartmentID: foot, FeeTypeID: feeAdult}}, today, nil},
		{"future membership once started", []RuleLine{{DepartmentID: foot, FeeTypeID: feeAdult}}, "2027-01-01", []string{dora}},
		{"ended membership", []RuleLine{{DepartmentID: tennis}}, today, nil},
		{"while it ran", []RuleLine{{DepartmentID: tennis}}, "2025-12-31", []string{carla}},
		{"lines as or", []RuleLine{{DepartmentID: youth}, {DepartmentID: tennis}, {DepartmentID: foot, FeeTypeID: feeAdult}}, "2025-06-01", []string{bert, carla}},
		{"lines as or later", []RuleLine{{DepartmentID: youth}, {DepartmentID: tennis}, {DepartmentID: foot, FeeTypeID: feeAdult}}, "2027-02-01", []string{bert, dora}},
		{"before any membership", []RuleLine{{DepartmentID: foot, Subtree: true}}, "2024-12-31", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := f.group(c.name, KindRule, c.rule...)
			want := sorted(c.want...)
			if got := f.membersOf(g.ID, c.day); !slices.Equal(got, want) {
				t.Fatalf("MembersOf = %v, want %v", got, want)
			}
			// The preview counts what MembersOf gives today.
			if n, err := f.svc.Preview(f.ctx, c.rule); err != nil || n != len(f.membersOf(g.ID, today)) {
				t.Errorf("Preview = %d, %v, want %d", n, err, len(f.membersOf(g.ID, today)))
			}
			// GroupsOfMember agrees for every member.
			for _, m := range all {
				if in := slices.Contains(f.groupsOf(m, c.day), g.ID); in != slices.Contains(want, m) {
					t.Errorf("GroupsOfMember(%s) has the group: %v", m, in)
				}
			}
			// GroupNamesOf agrees for every member in one call.
			names, err := f.svc.GroupNamesOf(f.ctx, all, c.day)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range all {
				if in := slices.Contains(names[m], c.name); in != slices.Contains(want, m) {
					t.Errorf("GroupNamesOf(%s) has the group: %v", m, in)
				}
			}
			if err := f.svc.Delete(f.ctx, testActor, g.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := MembersOf(f.ctx, f.st.DB(), departments.NewID(), today); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown group = %v", err)
	}
	if got := f.groupsOf(departments.NewID(), today); len(got) != 0 {
		t.Fatalf("groups of an unknown member = %v", got)
	}
}

// Criterion 4: a rule group follows the structure without a write to
// groups.
func TestRuleFollowsStructure(t *testing.T) {
	f := newFixture(t)
	foot, tennis := f.dept("Fußball", ""), f.dept("Tennis", "")
	feeYouth, feeAdult := f.fee(foot, "Jugend"), f.fee(foot, "Erwachsene")
	all := f.group("Alle Fußball", KindRule, RuleLine{DepartmentID: foot, Subtree: true})
	young := f.group("Jugend Fußball", KindRule, RuleLine{DepartmentID: foot, FeeTypeID: feeYouth})
	entries := len(f.groupRecords())
	var stamp string
	_ = f.st.DB().QueryRow(`SELECT group_concat(updated_at) FROM groups`).Scan(&stamp)

	anna := f.member("Anna", "")
	ms := f.join(anna, foot, feeYouth, "2025-01-01", "")
	if got := f.membersOf(young.ID, today); !slices.Equal(got, []string{anna}) {
		t.Fatalf("after joining = %v", got)
	}
	if _, err := f.depts.ChangeFee(f.ctx, testActor, access.Scope{All: true}, anna, ms, feeAdult, "2026-11-01"); err != nil {
		t.Fatal(err)
	}
	if got := f.membersOf(young.ID, today); len(got) != 0 {
		t.Fatalf("after the fee change = %v", got)
	}
	if got := f.membersOf(young.ID, "2026-10-31"); !slices.Equal(got, []string{anna}) {
		t.Fatalf("before the fee change = %v", got)
	}
	bert := f.member("Bert", "")
	f.join(bert, tennis, "", "2025-01-01", "")
	if got := f.membersOf(all.ID, today); !slices.Equal(got, []string{anna}) {
		t.Fatalf("before moving = %v", got)
	}
	if _, err := f.depts.Update(f.ctx, testActor, tennis, departments.DepartmentChanges{ParentID: &foot}); err != nil {
		t.Fatal(err)
	}
	if got, want := f.membersOf(all.ID, today), sorted(anna, bert); !slices.Equal(got, want) {
		t.Fatalf("after moving = %v, want %v", got, want)
	}
	var after string
	_ = f.st.DB().QueryRow(`SELECT group_concat(updated_at) FROM groups`).Scan(&after)
	if len(f.groupRecords()) != entries || after != stamp {
		t.Fatal("groups were written")
	}
}

// Criterion 5: a member who left drops out of a manual group from the
// leaving day on and is back when the leaving is taken back.
func TestManualGroupLeaving(t *testing.T) {
	f := newFixture(t)
	anna := f.member("Anna", "")
	g := f.group("Übungsleiter", KindManual)
	if err := f.svc.AddMember(f.ctx, testActor, g.ID, anna); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.DB().Exec(`UPDATE members SET left_on = '2026-06-01' WHERE id = ?`, anna); err != nil {
		t.Fatal(err)
	}
	if got := f.membersOf(g.ID, today); len(got) != 0 {
		t.Fatalf("after leaving = %v", got)
	}
	if got := f.membersOf(g.ID, "2026-05-31"); !slices.Equal(got, []string{anna}) {
		t.Fatalf("before leaving = %v", got)
	}
	if got := f.groupsOf(anna, today); len(got) != 0 {
		t.Fatalf("groups after leaving = %v", got)
	}
	var rows int
	if err := f.st.DB().QueryRow(`SELECT count(*) FROM group_members`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d, %v", rows, err)
	}
	if _, err := f.st.DB().Exec(`UPDATE members SET left_on = NULL WHERE id = ?`, anna); err != nil {
		t.Fatal(err)
	}
	if got := f.membersOf(g.ID, today); !slices.Equal(got, []string{anna}) {
		t.Fatalf("after taking the leaving back = %v", got)
	}
}

// Criterion 6: a department or fee type a rule names stays; deleting the
// group removes rule and entries.
func TestDeleteGroup(t *testing.T) {
	f := newFixture(t)
	foot := f.dept("Fußball", "")
	fee := f.fee(foot, "Jugend")
	rule := f.group("Jugend", KindRule, RuleLine{DepartmentID: foot, FeeTypeID: fee})
	var inUse *departments.InUseError
	if err := f.depts.DeleteFeeType(f.ctx, testActor, fee); !errors.As(err, &inUse) || inUse.Reason != departments.InUseGroupRules {
		t.Fatalf("delete fee type = %v", err)
	}
	if err := f.svc.Delete(f.ctx, testActor, rule.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.depts.DeleteFeeType(f.ctx, testActor, fee); err != nil {
		t.Fatalf("delete fee type after the group = %v", err)
	}
	rule = f.group("Fußball", KindRule, RuleLine{DepartmentID: foot, Subtree: true})
	if err := f.depts.Delete(f.ctx, testActor, foot); !errors.As(err, &inUse) || inUse.Reason != departments.InUseGroupRules {
		t.Fatalf("delete department = %v", err)
	}
	manual := f.group("Vorstand", KindManual)
	anna := f.member("Anna", "")
	if err := f.svc.AddMember(f.ctx, testActor, manual.ID, anna); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{rule.ID, manual.ID} {
		if err := f.svc.Delete(f.ctx, testActor, id); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT (SELECT count(*) FROM group_rules) + (SELECT count(*) FROM group_members) + (SELECT count(*) FROM groups)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left = %d, %v", n, err)
	}
	if err := f.depts.Delete(f.ctx, testActor, foot); err != nil {
		t.Fatalf("delete department after the groups = %v", err)
	}
}

func TestRuleGroupHasNoEntries(t *testing.T) {
	f := newFixture(t)
	foot := f.dept("Fußball", "")
	g := f.group("Alle", KindRule, RuleLine{DepartmentID: foot})
	anna := f.member("Anna", "")
	if err := f.svc.AddMember(f.ctx, testActor, g.ID, anna); !errors.Is(err, ErrRuleGroup) {
		t.Fatalf("add = %v", err)
	}
	if err := f.svc.RemoveMember(f.ctx, testActor, g.ID, anna); !errors.Is(err, ErrRuleGroup) {
		t.Fatalf("remove = %v", err)
	}
}

// snapshot is the content of the group tables and the number of audit
// entries.
func (f *fixture) snapshot() string {
	f.t.Helper()
	var out strings.Builder
	for _, q := range []string{
		`SELECT id || key || name || kind || updated_at FROM groups ORDER BY id`,
		`SELECT group_id || position || department_id || subtree || coalesce(fee_type_id, '') FROM group_rules ORDER BY group_id, position`,
		`SELECT group_id || member_id FROM group_members ORDER BY group_id, member_id`,
		`SELECT count(*) FROM audit_log`,
	} {
		rows, err := f.st.DB().Query(q)
		if err != nil {
			f.t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				f.t.Fatal(err)
			}
			out.WriteString(s + "\n")
		}
		rows.Close()
	}
	return out.String()
}

// Criterion 8: a guard that fails rolls every kind of write back, and it
// gets the change of each.
func TestGuard(t *testing.T) {
	f := newFixture(t)
	foot, tennis := f.dept("Fußball", ""), f.dept("Tennis", "")
	manual := f.group("Vorstand", KindManual)
	rule := f.group("Spieler", KindRule, RuleLine{DepartmentID: foot})
	anna, bert := f.member("Anna", ""), f.member("Bert", "")
	if err := f.svc.AddMember(f.ctx, testActor, manual.ID, anna); err != nil {
		t.Fatal(err)
	}
	newRule := []RuleLine{{DepartmentID: tennis, Subtree: true}}

	refuse := errors.New("refused")
	var got GroupChange
	var by string
	f.svc.SetGroupGuard(func(_ context.Context, tx *sql.Tx, actor string, c GroupChange) error {
		// The guard sees the write in its transaction.
		if _, err := MembersOf(context.Background(), tx, c.GroupID, today); err != nil && c.Action != ActionDelete {
			return err
		}
		got, by = c, actor
		return refuse
	})
	for _, c := range []struct {
		name  string
		write func() error
		want  GroupChange
	}{
		{"create", func() error {
			_, err := f.svc.Create(f.ctx, testActor, NewGroup{Name: "Neu", Kind: KindRule, Rule: newRule})
			return err
		}, GroupChange{Action: ActionCreate, Kind: KindRule, RuleAfter: newRule}},
		{"rename", func() error {
			_, err := f.svc.Update(f.ctx, testActor, manual.ID, Changes{Name: ptr("Gesamtvorstand")})
			return err
		}, GroupChange{Action: ActionUpdate, GroupID: manual.ID, Kind: KindManual}},
		{"rule", func() error {
			_, err := f.svc.Update(f.ctx, testActor, rule.ID, Changes{Rule: &newRule})
			return err
		}, GroupChange{Action: ActionUpdate, GroupID: rule.ID, Kind: KindRule, RuleBefore: []RuleLine{{DepartmentID: foot}}, RuleAfter: newRule}},
		{"delete", func() error { return f.svc.Delete(f.ctx, testActor, manual.ID) },
			GroupChange{Action: ActionDelete, GroupID: manual.ID, Kind: KindManual, Members: []string{anna}}},
		{"add member", func() error { return f.svc.AddMember(f.ctx, testActor, manual.ID, bert) },
			GroupChange{Action: ActionMemberAdd, GroupID: manual.ID, Kind: KindManual, Members: []string{bert}}},
		{"remove member", func() error { return f.svc.RemoveMember(f.ctx, testActor, manual.ID, anna) },
			GroupChange{Action: ActionMemberRemove, GroupID: manual.ID, Kind: KindManual, Members: []string{anna}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := f.snapshot()
			got = GroupChange{}
			if err := c.write(); !errors.Is(err, refuse) {
				t.Fatalf("err = %v", err)
			}
			if after := f.snapshot(); after != before {
				t.Fatalf("not rolled back:\n%s\nwas\n%s", after, before)
			}
			if c.want.GroupID == "" {
				c.want.GroupID = got.GroupID
			}
			if by != testActor.ID || got.Action != c.want.Action || got.GroupID != c.want.GroupID || got.Kind != c.want.Kind ||
				!slices.Equal(got.RuleBefore, c.want.RuleBefore) || !slices.Equal(got.RuleAfter, c.want.RuleAfter) || !slices.Equal(got.Members, c.want.Members) {
				t.Fatalf("guard got %+v by %q, want %+v", got, by, c.want)
			}
		})
	}
	// Without an error everything is written.
	f.svc.SetGroupGuard(func(context.Context, *sql.Tx, string, GroupChange) error { return nil })
	if err := f.svc.AddMember(f.ctx, testActor, manual.ID, bert); err != nil {
		t.Fatal(err)
	}
}

// Criterion 9, audit part: five actions with the group as target, the
// member in the details and no names.
func TestAudit(t *testing.T) {
	f := newFixture(t)
	foot := f.dept("Rehasport", "")
	anna := f.member("Anna", "")
	g := f.group("Herzgruppe", KindManual)
	if err := f.svc.AddMember(f.ctx, testActor, g.ID, anna); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveMember(f.ctx, testActor, g.ID, anna); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Update(f.ctx, testActor, g.ID, Changes{Name: ptr("Koronarsport")}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(f.ctx, testActor, g.ID); err != nil {
		t.Fatal(err)
	}
	r := f.group("Reha", KindRule, RuleLine{DepartmentID: foot})
	want := []struct {
		action, target, member, fields string
	}{
		{ActionCreate, g.ID, "", "key,kind,name"},
		{ActionMemberAdd, g.ID, anna, ""},
		{ActionMemberRemove, g.ID, anna, ""},
		{ActionUpdate, g.ID, "", "name"},
		{ActionDelete, g.ID, "", ""},
		{ActionCreate, r.ID, "", "key,kind,name,rule"},
	}
	recs := f.groupRecords()
	if len(recs) != len(want) {
		t.Fatalf("entries = %+v", recs)
	}
	for i, w := range want {
		e := recs[i]
		if e.Action != w.action || e.Target != (audit.Target{Type: TargetGroup, ID: w.target}) || e.Details["member"] != w.member || e.Details["fields"] != w.fields || e.Actor != testActor {
			t.Errorf("entry %d = %+v, want %+v", i, e, w)
		}
		for _, v := range e.Details {
			for _, name := range []string{"Herz", "Koronar", "Reha", "Anna", "Mustermann"} {
				if strings.Contains(v, name) {
					t.Errorf("entry %d holds %q", i, name)
				}
			}
		}
	}
}

// Criterion 11, service part: the manual groups with added_at and the
// rule groups of today.
func TestExport(t *testing.T) {
	f := newFixture(t)
	foot, tennis := f.dept("Fußball", ""), f.dept("Tennis", "")
	anna := f.member("Anna", "")
	f.join(anna, foot, "", "2025-01-01", "")
	trainer := f.group("Übungsleiter", KindManual)
	f.group("Kasse", KindManual)
	players := f.group("Spieler", KindRule, RuleLine{DepartmentID: foot})
	f.group("Tennis", KindRule, RuleLine{DepartmentID: tennis})
	if err := f.svc.AddMember(f.ctx, testActor, trainer.ID, anna); err != nil {
		t.Fatal(err)
	}
	e, err := f.svc.ExportOf(f.ctx, anna)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Groups) != 2 || e.Groups[0].ID != trainer.ID || e.Groups[0].Source != KindManual || !strings.HasPrefix(e.Groups[0].AddedAt, "2026-11-16T") ||
		e.Groups[1].ID != players.ID || e.Groups[1].Source != KindRule || e.Groups[1].AddedAt != "" || e.Counts()["groups"] != 2 {
		t.Fatalf("export = %+v", e)
	}
	none, err := f.svc.ExportOf(f.ctx, departments.NewID())
	if err != nil || none.Groups == nil || len(none.Groups) != 0 {
		t.Fatalf("export of nobody = %+v, %v", none, err)
	}
}

// GroupNamesOf names manual and rule groups by name, sorted, leaves out
// members in none and those who have left, and costs nothing for no ids.
func TestGroupNamesOf(t *testing.T) {
	f := newFixture(t)
	foot := f.dept("Fußball", "")
	anna, bert, carla := f.member("Anna", ""), f.member("Bert", ""), f.member("Carla", "2026-12-01")
	f.join(anna, foot, "", "2025-01-01", "")
	trainers := f.group("Übungsleiter", KindManual)
	f.group("Alle Fußballer", KindRule, RuleLine{DepartmentID: foot})
	board := f.group("vorstand", KindManual)
	for _, add := range [][2]string{{trainers.ID, anna}, {board.ID, anna}, {board.ID, carla}} {
		if err := f.svc.AddMember(f.ctx, testActor, add[0], add[1]); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.svc.GroupNamesOf(f.ctx, []string{anna, bert, carla, anna}, today)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{anna: {"Alle Fußballer", "vorstand", "Übungsleiter"}, carla: {"vorstand"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("GroupNamesOf = %v, want %v", got, want)
	}
	// Carla leaves on 2026-12-01: from that day she is in no group.
	if got, err := f.svc.GroupNamesOf(f.ctx, []string{carla}, "2026-12-01"); err != nil || len(got) != 0 {
		t.Fatalf("after leaving = %v, %v", got, err)
	}
	if got, err := f.svc.GroupNamesOf(f.ctx, nil, today); err != nil || len(got) != 0 {
		t.Fatalf("no ids = %v, %v", got, err)
	}

	// Members carries when a member was put into a manual group.
	ms, err := f.svc.Members(f.ctx, board.ID, today)
	if err != nil || len(ms) != 2 || ms[0].AddedAt == "" || ms[0].Source != KindManual {
		t.Fatalf("Members = %+v, %v", ms, err)
	}
	rule, err := f.svc.List(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ms, err := f.svc.Members(f.ctx, rule[0].ID, today); err != nil || len(ms) != 1 || ms[0].AddedAt != "" {
		t.Fatalf("Members of the rule group = %+v, %v", ms, err)
	}
}
