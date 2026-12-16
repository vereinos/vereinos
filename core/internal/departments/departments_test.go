package departments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var testActor = audit.Actor{Type: audit.ActorUser, ID: "test-admin"}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// set moves the clock to noon of "YYYY-MM-DD" (UTC, which the tests use
// as server time zone through time.Local).
func (c *clock) set(t *testing.T, day string) {
	t.Helper()
	v, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		t.Fatalf("bad test day %q", day)
	}
	c.t = v.Add(12 * time.Hour)
}

type fixture struct {
	t   *testing.T
	ctx context.Context
	svc *Service
	clk *clock
	st  *store.Store
	log *audit.Log
}

func newFixture(t *testing.T, today string) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{}
	c.set(t, today)
	svc.now = c.now
	return &fixture{t: t, ctx: context.Background(), svc: svc, clk: c, st: st, log: log}
}

// member inserts a member who joined on joined and left on left ("" for
// none) and returns its id.
func (f *fixture) member(joined, left string) string {
	f.t.Helper()
	id := NewID()
	var l any
	if left != "" {
		l = left
	}
	if _, err := f.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
		VALUES (?, 'Erika', 'Mustermann', ?, ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id, joined, l); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) dept(name, parent string) Department {
	f.t.Helper()
	d, err := f.svc.Create(f.ctx, testActor, NewDepartment{Name: name, ParentID: parent})
	if err != nil {
		f.t.Fatalf("create %q: %v", name, err)
	}
	return d
}

func (f *fixture) fee(dept, name string) FeeType {
	f.t.Helper()
	ft, err := f.svc.CreateFeeType(f.ctx, testActor, dept, NewFeeType{Name: name})
	if err != nil {
		f.t.Fatalf("create fee type %q: %v", name, err)
	}
	return ft
}

// records returns all audit entries, oldest first.
func (f *fixture) records() []audit.Record {
	f.t.Helper()
	recs, err := f.log.List(f.ctx, audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		f.t.Fatal(err)
	}
	out := make([]audit.Record, 0, len(recs))
	for i := len(recs) - 1; i >= 0; i-- {
		out = append(out, recs[i])
	}
	return out
}

func (f *fixture) countRecords() int { return len(f.records()) }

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

func ptr(s string) *string { return &s }

func TestNew(t *testing.T) {
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		st    *store.Store
		log   *audit.Log
		years int
	}{
		{"no store", nil, log, 3},
		{"no log", st, nil, 3},
		{"negative", st, log, -1},
		{"too long", st, log, MaxRetentionYears + 1},
	} {
		if _, err := New(c.st, c.log, c.years); err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
}

func TestCreateDepartment(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	if !uuidV4.MatchString(foot.ID) || foot.Key != "fussball" || foot.ParentID != "" || len(foot.FeeTypes) != 0 {
		t.Fatalf("created %+v", foot)
	}
	youth := f.dept("Jugend", foot.ID)
	if youth.ParentID != foot.ID || youth.Key != "jugend" {
		t.Fatalf("child %+v", youth)
	}
	// The same name at another place, its key gets a suffix.
	other := f.dept("Jugend", "")
	if other.Key != "jugend-2" {
		t.Fatalf("second key = %q", other.Key)
	}

	cases := []struct {
		name  string
		in    NewDepartment
		field string
		code  string
	}{
		{"empty name", NewDepartment{Name: "  "}, "name", CodeRequired},
		{"long name", NewDepartment{Name: strings.Repeat("ä", MaxNameLen+1)}, "name", CodeTooLong},
		{"control character", NewDepartment{Name: "A\u0007B"}, "name", CodeInvalidChars},
		{"zero width space", NewDepartment{Name: "A\u200bB"}, "name", CodeInvalidChars},
		{"key with capitals", NewDepartment{Name: "Tennis", Key: "Tennis"}, "key", CodeInvalidChars},
		{"long key", NewDepartment{Name: "Tennis", Key: strings.Repeat("a", MaxKeyLen+1)}, "key", CodeTooLong},
		{"malformed parent", NewDepartment{Name: "Tennis", ParentID: "xyz"}, "parent_id", CodeUnknown},
		{"unknown parent", NewDepartment{Name: "Tennis", ParentID: NewID()}, "parent_id", CodeUnknown},
		{"sibling with the same name", NewDepartment{Name: "jUGEND", ParentID: foot.ID}, "name", CodeExists},
		{"top level name taken", NewDepartment{Name: "FUSSBALL"}, "", ""},
		{"key taken", NewDepartment{Name: "Tennis", Key: "fussball"}, "key", CodeExists},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := f.countRecords()
			_, err := f.svc.Create(f.ctx, testActor, c.in)
			if c.field == "" {
				// "FUSSBALL" and "Fußball" differ: no conflict.
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("err = %v, %s = %q, want %q", err, c.field, got, c.code)
			}
			if c.code == CodeExists {
				var ce *ConflictError
				if !errors.As(err, &ce) {
					t.Fatalf("err = %T, want ConflictError", err)
				}
			}
			if f.countRecords() != before {
				t.Fatal("a refused create wrote an audit entry")
			}
		})
	}

	r := f.records()
	last := r[0]
	if last.Action != ActionCreate || last.Target != (audit.Target{Type: TargetDepartment, ID: foot.ID}) || last.Details["fields"] != "key,name" {
		t.Fatalf("first entry = %+v", last)
	}
	if r[1].Details["fields"] != "key,name,parent_id" {
		t.Fatalf("child entry = %+v", r[1])
	}
}

func TestDepthAndLimits(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	parent := ""
	var ids []string
	for i := 1; i <= MaxDepth; i++ {
		d := f.dept(fmt.Sprintf("Ebene %d", i), parent)
		ids = append(ids, d.ID)
		parent = d.ID
	}
	if _, err := f.svc.Create(f.ctx, testActor, NewDepartment{Name: "Ebene 6", ParentID: parent}); fieldCode(err, "parent_id") != CodeTooDeep {
		t.Fatalf("depth 6: %v", err)
	}
	// Moving a subtree of two levels below level 4 also makes 6 levels.
	low := f.dept("Unten", "")
	f.dept("Ganz unten", low.ID)
	if _, err := f.svc.Update(f.ctx, testActor, low.ID, DepartmentChanges{ParentID: ptr(ids[3])}); fieldCode(err, "parent_id") != CodeTooDeep {
		t.Fatalf("move to depth 6: %v", err)
	}
	if _, err := f.svc.Update(f.ctx, testActor, low.ID, DepartmentChanges{ParentID: ptr(ids[2])}); err != nil {
		t.Fatalf("move to depth 5: %v", err)
	}

	// Fee types per department.
	for i := range MaxFeeTypes {
		f.fee(ids[0], fmt.Sprintf("Beitrag %d", i))
	}
	if _, err := f.svc.CreateFeeType(f.ctx, testActor, ids[0], NewFeeType{Name: "Einer zu viel"}); fieldCode(err, "fee_types") != CodeTooMany {
		t.Fatalf("fee type %d: %v", MaxFeeTypes+1, err)
	}

	// Departments in the club.
	for i := len(ids) + 2; i < MaxDepartments; i++ {
		f.dept(fmt.Sprintf("Abteilung %d", i), "")
	}
	if _, err := f.svc.Create(f.ctx, testActor, NewDepartment{Name: "Zu viele"}); fieldCode(err, "departments") != CodeTooMany {
		t.Fatalf("department %d: %v", MaxDepartments+1, err)
	}
}

func TestUpdateDepartment(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot.ID)
	u17 := f.dept("U17", youth.ID)
	tennis := f.dept("Tennis", "")
	f.dept("Jugend", tennis.ID)

	cases := []struct {
		name  string
		id    string
		c     DepartmentChanges
		field string
		code  string
	}{
		{"below itself", foot.ID, DepartmentChanges{ParentID: ptr(foot.ID)}, "parent_id", CodeCycle},
		{"below its own sub-department", foot.ID, DepartmentChanges{ParentID: ptr(u17.ID)}, "parent_id", CodeCycle},
		{"unknown parent", foot.ID, DepartmentChanges{ParentID: ptr(NewID())}, "parent_id", CodeUnknown},
		{"malformed parent", foot.ID, DepartmentChanges{ParentID: ptr("1")}, "parent_id", CodeUnknown},
		{"sibling name after a move", youth.ID, DepartmentChanges{ParentID: ptr(tennis.ID)}, "name", CodeExists},
		{"sibling name after a rename", tennis.ID, DepartmentChanges{Name: ptr("fußball")}, "name", CodeExists},
		{"key taken", tennis.ID, DepartmentChanges{Key: ptr("fussball")}, "key", CodeExists},
		{"empty key", tennis.ID, DepartmentChanges{Key: ptr("")}, "key", CodeRequired},
		{"empty name", tennis.ID, DepartmentChanges{Name: ptr("")}, "name", CodeRequired},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := f.countRecords()
			_, err := f.svc.Update(f.ctx, testActor, c.id, c.c)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("err = %v, %s = %q, want %q", err, c.field, got, c.code)
			}
			if f.countRecords() != before {
				t.Fatal("a refused update wrote an audit entry")
			}
		})
	}
	if _, err := f.svc.Update(f.ctx, testActor, NewID(), DepartmentChanges{Name: ptr("X")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}

	// Rename, new key, move: one entry with the sorted fields.
	before := f.countRecords()
	d, err := f.svc.Update(f.ctx, testActor, u17.ID, DepartmentChanges{Name: ptr("U 17"), Key: ptr("u-17"), ParentID: ptr(foot.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "U 17" || d.Key != "u-17" || d.ParentID != foot.ID {
		t.Fatalf("updated %+v", d)
	}
	r := f.records()
	if len(r) != before+1 || r[len(r)-1].Action != ActionUpdate || r[len(r)-1].Details["fields"] != "key,name,parent_id" {
		t.Fatalf("entries %+v", r[len(r)-1])
	}
	// Nothing changes: no entry.
	if _, err := f.svc.Update(f.ctx, testActor, u17.ID, DepartmentChanges{Name: ptr("U 17")}); err != nil || f.countRecords() != before+1 {
		t.Fatalf("unchanged update: %v, %d entries", err, f.countRecords())
	}
	// To the top.
	if d, err := f.svc.Update(f.ctx, testActor, u17.ID, DepartmentChanges{ParentID: ptr("")}); err != nil || d.ParentID != "" {
		t.Fatalf("to the top: %+v, %v", d, err)
	}
}

func TestDeleteDepartmentAndFeeType(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot.ID)
	adults := f.fee(youth.ID, "Erwachsene")
	m := f.member("2020-01-01", "")
	ms, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: youth.ID, FeeTypeID: adults.ID, StartedOn: "2021-01-01"})
	if err != nil {
		t.Fatal(err)
	}

	inUse := func(err error) string {
		var e *InUseError
		if errors.As(err, &e) {
			return e.Reason
		}
		return ""
	}
	if err := f.svc.Delete(f.ctx, testActor, foot.ID); inUse(err) != InUseSubDepartments {
		t.Fatalf("with sub-department: %v", err)
	}
	if err := f.svc.DeleteFeeType(f.ctx, testActor, adults.ID); inUse(err) != InUseMemberships {
		t.Fatalf("fee type in use: %v", err)
	}
	if err := f.svc.Delete(f.ctx, testActor, youth.ID); inUse(err) != InUseFeeTypes {
		t.Fatalf("with fee type: %v", err)
	}
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{FeeTypeID: ptr("")}); err != nil {
		t.Fatal(err)
	}
	before := f.countRecords()
	if err := f.svc.DeleteFeeType(f.ctx, testActor, adults.ID); err != nil {
		t.Fatal(err)
	}
	r := f.records()
	if len(r) != before+1 || r[before].Action != ActionFeeTypeDelete || r[before].Target.ID != youth.ID || r[before].Details["fee_type"] != adults.ID {
		t.Fatalf("entry %+v", r[before])
	}
	if err := f.svc.Delete(f.ctx, testActor, youth.ID); inUse(err) != InUseMemberships {
		t.Fatalf("with membership: %v", err)
	}
	if err := f.svc.RemoveMembership(f.ctx, testActor, everywhere, m, ms.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(f.ctx, testActor, youth.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(f.ctx, testActor, foot.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{foot.ID, NewID(), "x"} {
		if err := f.svc.Delete(f.ctx, testActor, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %s again: %v", id, err)
		}
	}
	if err := f.svc.DeleteFeeType(f.ctx, testActor, adults.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("fee type again: %v", err)
	}
	last := f.records()
	if a := last[len(last)-1]; a.Action != ActionDelete || a.Target.ID != foot.ID {
		t.Fatalf("last entry %+v", a)
	}
}

func TestFeeTypes(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	tennis := f.dept("Tennis", "")
	adults := f.fee(foot.ID, "Erwachsene")
	f.fee(tennis.ID, "Erwachsene") // the same name in another department
	kids := f.fee(foot.ID, "Kinder")
	if !uuidV4.MatchString(adults.ID) || adults.Key != "erwachsene" || adults.DepartmentID != foot.ID {
		t.Fatalf("fee type %+v", adults)
	}
	if _, err := f.svc.CreateFeeType(f.ctx, testActor, foot.ID, NewFeeType{Name: "ERWACHSENE"}); fieldCode(err, "name") != CodeExists {
		t.Fatalf("same name: %v", err)
	}
	if _, err := f.svc.CreateFeeType(f.ctx, testActor, foot.ID, NewFeeType{Name: "Familie", Key: "kinder"}); fieldCode(err, "key") != CodeExists {
		t.Fatalf("same key: %v", err)
	}
	if _, err := f.svc.CreateFeeType(f.ctx, testActor, NewID(), NewFeeType{Name: "X"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown department: %v", err)
	}
	if _, err := f.svc.UpdateFeeType(f.ctx, testActor, kids.ID, FeeTypeChanges{Name: ptr("erwachsene")}); fieldCode(err, "name") != CodeExists {
		t.Fatalf("rename onto another: %v", err)
	}
	ft, err := f.svc.UpdateFeeType(f.ctx, testActor, kids.ID, FeeTypeChanges{Name: ptr("Kinder bis 14"), Key: ptr("kinder-14")})
	if err != nil || ft.Name != "Kinder bis 14" || ft.Key != "kinder-14" {
		t.Fatalf("update: %+v, %v", ft, err)
	}
	r := f.records()
	last := r[len(r)-1]
	if last.Action != ActionFeeTypeUpdate || last.Target != (audit.Target{Type: TargetDepartment, ID: foot.ID}) || last.Details["fee_type"] != kids.ID || last.Details["fields"] != "key,name" {
		t.Fatalf("entry %+v", last)
	}
	ds, err := f.svc.List(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || ds[0].Name != "Fußball" || len(ds[0].FeeTypes) != 2 || ds[0].FeeTypes[0].Name != "Erwachsene" || ds[0].FeeTypes[1].Name != "Kinder bis 14" || len(ds[1].FeeTypes) != 1 {
		t.Fatalf("list %+v", ds)
	}
}

func TestSuggestKey(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"Fußball", "fussball"},
		{"Turnen & Gymnastik", "turnen-gymnastik"},
		{"  Rehasport (Herz)  ", "rehasport-herz"},
		{"Ü-60 Wandern", "ue-60-wandern"},
		{"Équitation", "equitation"},
		{"Łyżwiarstwo", "lyzwiarstwo"},
		{"日本語", "department"},
		{"", "department"},
		{strings.Repeat("ab ", 40), strings.Repeat("ab-", 21) + "a"},
	} {
		if got := SuggestKey(c.name); got != c.want || len(got) > MaxKeyLen || !keyPattern.MatchString(got) {
			t.Errorf("SuggestKey(%q) = %q, want %q", c.name, got, c.want)
		}
	}
	taken := map[string]bool{"a": true, "a-2": true, strings.Repeat("x", 64): true}
	if got := UniqueKey("a", func(k string) bool { return taken[k] }); got != "a-3" {
		t.Errorf("UniqueKey = %q", got)
	}
	if got := UniqueKey(strings.Repeat("x", 64), func(k string) bool { return taken[k] }); got != strings.Repeat("x", 62)+"-2" {
		t.Errorf("UniqueKey of a long key = %q", got)
	}
}

// The structure guard sees moving and deleting departments and deleting
// fee types, with the change; its error rolls everything back. Creating
// and renaming do not reach it.
func TestStructureGuard(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot.ID)
	tennis := f.dept("Tennis", "")
	kids := f.fee(youth.ID, "Kinder")

	var got []StructureChange
	var fail error
	f.svc.SetStructureGuard(func(_ context.Context, tx *sql.Tx, by string, c StructureChange) error {
		if tx == nil || by != testActor.ID {
			t.Errorf("guard got tx %v, by %q", tx, by)
		}
		got = append(got, c)
		return fail
	})
	if _, err := f.svc.Create(f.ctx, testActor, NewDepartment{Name: "Schach"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Update(f.ctx, testActor, tennis.ID, DepartmentChanges{Name: ptr("Tennis und Padel")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateFeeType(f.ctx, testActor, tennis.ID, NewFeeType{Name: "Erwachsene"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("guard ran for create or rename: %+v", got)
	}

	fail = errors.New("refused")
	before := f.countRecords()
	if _, err := f.svc.Update(f.ctx, testActor, youth.ID, DepartmentChanges{ParentID: ptr(tennis.ID)}); !errors.Is(err, fail) {
		t.Fatalf("move: %v", err)
	}
	if err := f.svc.DeleteFeeType(f.ctx, testActor, kids.ID); !errors.Is(err, fail) {
		t.Fatalf("delete fee type: %v", err)
	}
	ds, _ := f.svc.List(f.ctx)
	for _, d := range ds {
		if d.ID == youth.ID && (d.ParentID != foot.ID || len(d.FeeTypes) != 1) {
			t.Fatalf("refused changes stayed: %+v", d)
		}
	}
	if f.countRecords() != before {
		t.Fatal("refused changes wrote audit entries")
	}
	want := []StructureChange{
		{Kind: StructureMove, DepartmentID: youth.ID, OldParentID: foot.ID, NewParentID: tennis.ID},
		{Kind: StructureFeeTypeDelete, DepartmentID: youth.ID, FeeTypeID: kids.ID},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("guard got %+v, want %+v", got, want)
	}

	fail = nil
	got = nil
	if err := f.svc.DeleteFeeType(f.ctx, testActor, kids.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(f.ctx, testActor, youth.ID); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1] != (StructureChange{Kind: StructureDelete, DepartmentID: youth.ID, OldParentID: foot.ID}) {
		t.Fatalf("guard got %+v", got)
	}
}

func TestActorIsChecked(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	for _, by := range []audit.Actor{{}, {Type: "robot", ID: "x"}, {Type: audit.ActorUser}} {
		if _, err := f.svc.Create(f.ctx, by, NewDepartment{Name: "A"}); err == nil {
			t.Errorf("actor %+v accepted", by)
		}
		if _, err := f.svc.Add(f.ctx, by, everywhere, f.member("2020-01-01", ""), NewMembership{DepartmentID: NewID(), StartedOn: "2020-01-01"}); err == nil {
			t.Errorf("actor %+v accepted for a membership", by)
		}
	}
}

func TestWizard(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	if st, err := f.svc.Wizard(f.ctx); err != nil || st != WizardOpen {
		t.Fatalf("Wizard = %q, %v", st, err)
	}
	for _, st := range []WizardState{WizardLater, WizardDismissed, WizardDone, WizardOpen} {
		if got, err := f.svc.SetWizard(f.ctx, st); err != nil || got != st {
			t.Fatalf("SetWizard(%q) = %q, %v", st, got, err)
		}
		if got, _ := f.svc.Wizard(f.ctx); got != st {
			t.Fatalf("Wizard after %q = %q", st, got)
		}
	}
	if _, err := f.svc.SetWizard(f.ctx, "step2"); fieldCode(err, "state") != CodeInvalid {
		t.Fatalf("invalid state: %v", err)
	}
	if f.countRecords() != 0 {
		t.Fatal("the wizard state was audited")
	}
}
