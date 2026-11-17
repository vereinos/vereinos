package roles

import (
	"errors"
	"reflect"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// snapshot is every role and assignment, to show that a failed call
// changed nothing.
func (f *fixture) snapshot() ([]Role, map[string]int) {
	f.t.Helper()
	rs, err := f.svc.ListRoles(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	counts, err := f.svc.HolderCounts(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	return rs, counts
}

func TestApplyDefinitions(t *testing.T) {
	f := newFixture(t)
	n := f.setup()
	beforeRoles, beforeCounts := f.snapshot()
	err := f.svc.ApplyDefinitions(f.ctx, root, []Change{
		{ID: "kasse", Create: true, Name: "Kasse", Rights: []access.Right{access.MembersRead, rStaendeLesen}},
		{ID: "lesen", Name: "Lesende", Rights: []access.Right{access.MembersRead}, FromName: "LESEN", FromRights: []access.Right{access.MembersRead}},
		{ID: "imker", Name: "IMKER", Rights: []access.Right{rStaendeSchrei}, FromName: "IMKER", FromRights: []access.Right{rStaendeLesen}},
		// Already as wanted: nothing to record.
		{ID: "leer", Name: "LEER", FromName: "LEER"},
	})
	if err != nil {
		t.Fatal(err)
	}
	kasse, _ := f.svc.GetRole(f.ctx, "kasse")
	lesen, _ := f.svc.GetRole(f.ctx, "lesen")
	imker, _ := f.svc.GetRole(f.ctx, "imker")
	if kasse.Name != "Kasse" || !reflect.DeepEqual(kasse.Rights, []access.Right{access.MembersRead, rStaendeLesen}) || kasse.Builtin ||
		lesen.Name != "Lesende" || imker.Name != "IMKER" || !reflect.DeepEqual(imker.Rights, []access.Right{rStaendeSchrei}) {
		t.Fatalf("roles %+v %+v %+v", kasse, lesen, imker)
	}
	want := []audit.Entry{
		roleEntry(root, ActionCreate, "kasse", nil),
		roleEntry(root, ActionRightGrant, "kasse", map[string]string{"right": string(access.MembersRead)}),
		roleEntry(root, ActionRightGrant, "kasse", map[string]string{"right": string(rStaendeLesen)}),
		roleEntry(root, ActionRename, "lesen", nil),
		roleEntry(root, ActionRightRevoke, "imker", map[string]string{"right": string(rStaendeLesen)}),
		roleEntry(root, ActionRightGrant, "imker", map[string]string{"right": string(rStaendeSchrei)}),
	}
	if got := f.entries()[n:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("entries\n%s\nwant\n%s", fmtEntries(got), fmtEntries(want))
	}
	// Assignments and the admin role stay as they were.
	afterRoles, afterCounts := f.snapshot()
	if !reflect.DeepEqual(afterCounts, beforeCounts) || !reflect.DeepEqual(afterRoles[0], beforeRoles[0]) || afterRoles[0].ID != AdminRole {
		t.Fatalf("counts %v -> %v, admin %+v -> %+v", beforeCounts, afterCounts, beforeRoles[0], afterRoles[0])
	}
}

// Every refusal leaves all roles as they were, also when only the last
// of several changes fails.
func TestApplyDefinitionsAllOrNothing(t *testing.T) {
	kw := user(acct("kw"))
	ok := []Change{
		{ID: "neu", Create: true, Name: "Neu", Rights: []access.Right{access.MembersRead}},
		{ID: "lesen", Name: "Lesen neu", Rights: []access.Right{access.MembersRead}, FromName: "LESEN", FromRights: []access.Right{access.MembersRead}},
	}
	with := func(c Change) []Change { return append(append([]Change{}, ok...), c) }
	for _, tc := range []struct {
		name    string
		by      audit.Actor
		changes []Change
		check   func(error) bool
	}{
		{"escalation: right the actor lacks", kw, with(Change{ID: "mehr", Create: true, Name: "Mehr", Rights: []access.Right{access.SystemRead}}),
			func(err error) bool { return errors.Is(err, access.ErrForbidden) }},
		{"escalation: role with a right the actor lacks", kw,
			with(Change{ID: "imker", Name: "Imker", Rights: []access.Right{rStaendeLesen}, FromName: "IMKER", FromRights: []access.Right{rStaendeLesen}}),
			func(err error) bool { return errors.Is(err, access.ErrForbidden) }},
		{"module actor holds no rights", audit.Actor{Type: audit.ActorModule, ID: "kasse"}, ok,
			func(err error) bool { return errors.Is(err, access.ErrForbidden) }},
		{"exists already", root, with(Change{ID: "leer", Create: true, Name: "Leer"}), func(err error) bool { return errors.Is(err, ErrChanged) }},
		{"gone", root, with(Change{ID: "fehlt", Name: "Fehlt", FromName: "Fehlt"}), func(err error) bool { return errors.Is(err, ErrChanged) }},
		{"built in", root, with(Change{ID: AdminRole, Name: "Admin", FromName: "Administration"}), func(err error) bool { return errors.Is(err, ErrChanged) }},
		{"other name than planned", root, with(Change{ID: "leer", Name: "Leer", FromName: "Leer"}), func(err error) bool { return errors.Is(err, ErrChanged) }},
		{"other rights than planned", root, with(Change{ID: "leer", Name: "LEER", FromName: "LEER", FromRights: []access.Right{access.MembersRead}}),
			func(err error) bool { return errors.Is(err, ErrChanged) }},
		{"unknown right", root, with(Change{ID: "x-role", Create: true, Name: "X", Rights: []access.Right{"kasse.write"}}),
			func(err error) bool { return isField(err, "rights", CodeUnknownRight) }},
		{"spaces around the name", root, with(Change{ID: "x-role", Create: true, Name: " X"}), func(err error) bool { return isField(err, "name", CodeInvalidChars) }},
		{"control character in the name", root, with(Change{ID: "x-role", Create: true, Name: "X‮"}), func(err error) bool { return isField(err, "name", CodeInvalidChars) }},
		{"invalid id", root, with(Change{ID: "X", Create: true, Name: "X"}), func(err error) bool { return isField(err, "id", CodeInvalid) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			n := f.setup()
			if tc.by == kw {
				// kw holds members read/write and roles read/write.
				if err := f.svc.ApplyDefinitions(f.ctx, kw, ok[:1]); err != nil {
					t.Fatalf("allowed change: %v", err)
				}
				f.must(f.svc.DeleteRole(f.ctx, root, "neu"))
				n = len(f.entries())
			}
			beforeRoles, beforeCounts := f.snapshot()
			err := f.svc.ApplyDefinitions(f.ctx, tc.by, tc.changes)
			if !tc.check(err) {
				t.Fatalf("err = %v", err)
			}
			afterRoles, afterCounts := f.snapshot()
			if !reflect.DeepEqual(afterRoles, beforeRoles) || !reflect.DeepEqual(afterCounts, beforeCounts) || len(f.entries()) != n {
				t.Fatalf("changed: %+v -> %+v", beforeRoles, afterRoles)
			}
		})
	}
}

func TestHolderCounts(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser2"), "lesen"))
	_, counts := f.snapshot()
	if want := map[string]int{AdminRole: 1, "kassenwart": 1, "lesen": 2}; !reflect.DeepEqual(counts, want) {
		t.Fatalf("counts %v", counts)
	}
}

// ApplyDefinitionsFrom names its origin in every audit entry it writes.
func TestApplyDefinitionsFromNamesOrigin(t *testing.T) {
	f := newFixture(t)
	n := f.setup()
	origin := Origin{Source: SourceModuleHint, Module: "imkerei"}
	err := f.svc.ApplyDefinitionsFrom(f.ctx, root, origin, []Change{
		{ID: "imker-neu", Create: true, Name: "Imker", Rights: []access.Right{rStaendeLesen}},
		{ID: "imker", Name: "IMKER", Rights: []access.Right{rStaendeLesen, rStaendeSchrei}, FromName: "IMKER", FromRights: []access.Right{rStaendeLesen}},
	})
	if err != nil {
		t.Fatal(err)
	}
	from := func(d map[string]string) map[string]string {
		out := map[string]string{"source": SourceModuleHint, "module": "imkerei"}
		for k, v := range d {
			out[k] = v
		}
		return out
	}
	want := []audit.Entry{
		roleEntry(root, ActionCreate, "imker-neu", from(nil)),
		roleEntry(root, ActionRightGrant, "imker-neu", from(map[string]string{"right": string(rStaendeLesen)})),
		roleEntry(root, ActionRightGrant, "imker", from(map[string]string{"right": string(rStaendeSchrei)})),
	}
	if got := f.entries()[n:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("entries\n%s\nwant\n%s", fmtEntries(got), fmtEntries(want))
	}
}

func TestGrantsMayManage(t *testing.T) {
	f := newFixture(t)
	f.setup()
	kw := user(acct("kw"))
	for _, tc := range []struct {
		name string
		by   audit.Actor
		role Role
		want bool
	}{
		{"admin manages any role", root, Role{ID: "imker", Rights: []access.Right{rStaendeLesen}}, true},
		{"rights the actor holds", kw, Role{ID: "lesen", Rights: []access.Right{access.MembersRead}}, true},
		{"a right the actor lacks", kw, Role{ID: "imker", Rights: []access.Right{rStaendeLesen}}, false},
		{"admin role", kw, Role{ID: AdminRole}, false},
		{"built-in role", kw, Role{ID: "x-role", Builtin: true}, false},
		{"module actor", audit.Actor{Type: audit.ActorModule, ID: "kasse"}, Role{ID: "leer"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := f.svc.Grants(f.ctx, tc.by)
			if err != nil {
				t.Fatal(err)
			}
			if got := g.MayManage(tc.role); got != tc.want {
				t.Fatalf("MayManage = %v, want %v", got, tc.want)
			}
		})
	}
}
