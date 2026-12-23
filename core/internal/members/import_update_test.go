package members

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
)

// What a row of an import changes in a member, by the rules of Update and
// Leave; today is 2026-05-01.
func TestDiffImport(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	all := []string{"given_name", "family_name", "joined_on", "left_on"}
	names := []string{"given_name", "family_name", "joined_on"}
	tests := []struct {
		name    string
		left    string // leaving date of the member
		row     ImportMember
		mapped  []string
		changed []string
		leftOn  string // LeftOn of the update
		codes   map[string]string
	}{
		{"unchanged", "", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, all, nil, "", nil},
		{"given name", "", ImportMember{GivenName: "Erica", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, all, []string{"given_name"}, "", nil},
		{"case only", "", ImportMember{GivenName: "erika", FamilyName: "MUSTER", JoinedOn: "2020-01-01", LeftOn: ""}, all, []string{"given_name", "family_name"}, "", nil},
		{"joining date", "", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2019-12-31", LeftOn: ""}, all, []string{"joined_on"}, "", nil},
		{"field without column stays", "2025-01-01", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, names, nil, "", nil},
		{"joining after the kept leaving date", "2026-12-31", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2027-01-01", LeftOn: ""}, names, nil, "", map[string]string{"joined_on": CodeAfterLeft}},
		{"leaving entered", "", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2026-04-30", LeftOn: "2026-04-30"}, all, []string{"joined_on", "left_on"}, "2026-04-30", nil},
		{"leaving in the future", "", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2026-12-31"}, all, []string{"left_on"}, "2026-12-31", nil},
		{"future leaving replaced", "2026-12-31", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2026-06-30"}, all, []string{"left_on"}, "2026-06-30", nil},
		{"future leaving replaced by a past one", "2026-12-31", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2026-01-31"}, all, []string{"left_on"}, "2026-01-31", nil},
		{"future leaving kept", "2026-12-31", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2026-12-31"}, all, nil, "", nil},
		{"future leaving emptied", "2026-12-31", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, all, nil, "", nil},
		{"effective leaving kept", "2025-06-30", ImportMember{GivenName: "Erica", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2025-06-30"}, all, []string{"given_name"}, "", nil},
		{"effective leaving changed", "2025-06-30", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2025-07-31"}, all, nil, "", map[string]string{"left_on": CodeAlreadyLeft}},
		{"effective leaving emptied", "2025-06-30", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, all, nil, "", nil},
		{"leaving today has taken effect", "2026-05-01", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2026-12-31"}, all, nil, "", map[string]string{"left_on": CodeAlreadyLeft}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Member{ID: newID(), GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: tt.left}
			u, changed, codes := svc.DiffImport(m, tt.row, tt.mapped, FieldConfig{}, false)
			if fmt.Sprint(codes) != fmt.Sprint(tt.codes) || !slices.Equal(changed, tt.changed) || u.LeftOn != tt.leftOn {
				t.Fatalf("DiffImport = %+v, %v, %v; want changed %v, left_on %q, codes %v", u, changed, codes, tt.changed, tt.leftOn, tt.codes)
			}
			if codes != nil {
				return
			}
			if u.ID != m.ID {
				t.Fatalf("update of %q, want %q", u.ID, m.ID)
			}
			for _, f := range all {
				if got := fieldOf(expected(u.Expect), f); slices.Contains(tt.mapped, f) && got != fieldOf(m, f) || !slices.Contains(tt.mapped, f) && got != "-" {
					t.Fatalf("expected %s = %q", f, got)
				}
			}
			got, applied, _ := svc.applyUpdate(m, u, FieldConfig{})
			if !slices.Equal(applied, tt.changed) {
				t.Fatalf("applied %v, want %v", applied, tt.changed)
			}
			for _, f := range tt.changed {
				if fieldOf(got, f) != fieldOf(Member{GivenName: tt.row.GivenName, FamilyName: tt.row.FamilyName, JoinedOn: tt.row.JoinedOn, LeftOn: tt.row.LeftOn}, f) {
					t.Fatalf("%s = %q after the update", f, fieldOf(got, f))
				}
			}
		})
	}
}

// expected returns e as a member, "-" for a value not compared.
func expected(e ImportExpect) Member {
	v := func(p *string) string {
		if p == nil {
			return "-"
		}
		return *p
	}
	return Member{GivenName: v(e.GivenName), FamilyName: v(e.FamilyName), JoinedOn: v(e.JoinedOn), LeftOn: v(e.LeftOn)}
}

// A mapped status makes the update expect the leaving date it was
// checked against.
func TestDiffImportExpectsLeavingForStatus(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := Member{ID: newID(), GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2026-12-31"}
	u, _, codes := svc.DiffImport(m, ImportMember{GivenName: "Erica", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, []string{"given_name", "status"}, FieldConfig{}, false)
	if codes != nil || fmt.Sprint(expected(u.Expect)) != fmt.Sprint(Member{GivenName: "Erika", FamilyName: "-", JoinedOn: "-", LeftOn: "2026-12-31"}) {
		t.Fatalf("DiffImport = %+v, %v", u, codes)
	}
	if !u.Expect.holds(m) {
		t.Fatal("expectation does not hold for the member it came from")
	}
	m.LeftOn = "2026-06-30"
	if u.Expect.holds(m) {
		t.Fatal("expectation holds after the leaving date changed")
	}
}

func fieldOf(m Member, f string) string {
	return map[string]string{"given_name": m.GivenName, "family_name": m.FamilyName, "joined_on": m.JoinedOn, "left_on": m.LeftOn}[f]
}

// Updates go in the same transaction as the new members: member.update
// with the changed fields, member.leave with replaced for a replaced
// date, both with source=import, then the summary. The leave guard runs
// for each leaving date first, the after-leave hook after the commit. An
// update without a change is skipped and leaves updated_at alone.
func TestImportUpdates(t *testing.T) {
	ctx := context.Background()
	svc, c, _ := newService(t, 3, "2026-04-01")
	erika := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
	maxM := mustCreate(t, svc, "Max", "Muster", "2021-01-01")
	ida := mustLeave(t, svc, mustCreate(t, svc, "Ida", "Muster", "2022-01-01").ID, "2026-12-31")
	same := mustCreate(t, svc, "Otto", "Muster", "2023-01-01")
	c.set(t, "2026-05-01")
	var guarded, after []string
	svc.SetLeaveGuard(func(_ context.Context, _ audit.Actor, id string, leftOn string) error {
		guarded = append(guarded, fmt.Sprintf("%s %v", id, leftOn != ""))
		return nil
	})
	svc.SetAfterLeave(func(ctx context.Context, id string) error {
		if m, err := svc.Get(ctx, id); err != nil || m.LeftOn == "" {
			t.Errorf("after-leave hook before the commit: %+v %v", m, err)
		}
		after = append(after, id)
		return errors.New("hook fails, the import stays")
	})
	before := len(records(t, svc))
	summary := func(r ImportResult) audit.Entry {
		return audit.Entry{Actor: testActor, Action: "import.members", Details: map[string]string{"created": fmt.Sprint(r.Created), "updated": fmt.Sprint(r.Updated), "skipped": fmt.Sprint(r.Skipped)}}
	}
	res, err := svc.Import(ctx, testActor, []ImportMember{{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2024-01-01", LeftOn: ""}}, []ImportUpdate{
		{ID: erika.ID, Changes: Changes{GivenName: ptr(" Erica ")}, Expect: ImportExpect{GivenName: ptr("Erika"), FamilyName: ptr("Muster"), LeftOn: ptr("")}},
		{ID: maxM.ID, LeftOn: "2026-05-01"},
		{ID: ida.ID, Changes: Changes{JoinedOn: ptr("2021-12-01")}, LeftOn: "2026-06-30"},
		{ID: same.ID, Changes: Changes{FamilyName: ptr("Muster")}},
	}, summary)
	if err != nil || res != (ImportResult{Created: 1, Updated: 3, Skipped: 1}) {
		t.Fatalf("Import = %+v, %v", res, err)
	}
	if want := []string{maxM.ID + " true", ida.ID + " true"}; !slices.Equal(guarded, want) {
		t.Fatalf("guard calls %q, want %q", guarded, want)
	}
	if want := []string{maxM.ID, ida.ID}; !slices.Equal(after, want) {
		t.Fatalf("after-leave calls %q, want %q", after, want)
	}
	recs := records(t, svc)[before:]
	want := []string{
		"member.create",
		"member.update member/" + erika.ID + " map[fields:given_name source:import]",
		"member.update member/" + ida.ID + " map[fields:joined_on source:import]",
		"member.leave member/" + maxM.ID + " map[source:import]",
		"member.leave member/" + ida.ID + " map[replaced:true source:import]",
		"import.members / map[created:1 skipped:1 updated:3]",
	}
	if len(recs) != len(want) {
		t.Fatalf("entries %q", recs)
	}
	for i, w := range want {
		if !strings.Contains(recs[i], w) {
			t.Fatalf("entry %d = %q, want %q", i, recs[i], w)
		}
	}
	for id, w := range map[string]string{erika.ID: "Erica Muster 2020-01-01 ", maxM.ID: "Max Muster 2021-01-01 2026-05-01", ida.ID: "Ida Muster 2021-12-01 2026-06-30", same.ID: "Otto Muster 2023-01-01 "} {
		m, err := svc.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join([]string{m.GivenName, m.FamilyName, m.JoinedOn, m.LeftOn}, " "); got != w {
			t.Fatalf("member = %q, want %q", got, w)
		}
		if changed := id != same.ID; m.UpdatedAt.Equal(c.t.Truncate(1e9)) != changed {
			t.Fatalf("updated_at of %q = %v", w, m.UpdatedAt)
		}
	}
}

// A refused import changes and records nothing: invalid values, ids,
// the same id twice, an unknown id, rules that only the register can
// check, the guard.
func TestImportUpdateRefused(t *testing.T) {
	errBoom := errors.New("boom")
	for _, tt := range []struct {
		name   string
		ms     []ImportMember
		us     func(erika, left Member) []ImportUpdate
		guard  error
		fields map[string]string
		err    error
	}{
		{"invalid id", nil, func(Member, Member) []ImportUpdate {
			return []ImportUpdate{{ID: "E1", Changes: Changes{GivenName: ptr("Erica")}}}
		}, nil, map[string]string{"update.0.id": CodeInvalidID}, nil},
		{"invalid values", nil, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, Changes: Changes{GivenName: ptr(""), JoinedOn: ptr("2020-02-31")}, LeftOn: "2021-13-01"}}
		}, nil, map[string]string{"update.0.given_name": CodeRequired, "update.0.joined_on": CodeInvalidDate, "update.0.left_on": CodeInvalidDate}, nil},
		{"retention run out", nil, func(e, _ Member) []ImportUpdate { return []ImportUpdate{{ID: e.ID, LeftOn: "2022-12-31"}} },
			nil, map[string]string{"update.0.left_on": CodeRetentionExpired}, nil},
		{"same id twice", nil, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, Changes: Changes{GivenName: ptr("Erica")}}, {ID: e.ID, Changes: Changes{GivenName: ptr("Erika")}}}
		}, nil, map[string]string{"update.1.member": CodeDuplicateInFile}, nil},
		{"unknown id", nil, func(Member, Member) []ImportUpdate {
			return []ImportUpdate{{ID: newID(), Changes: Changes{GivenName: ptr("Erica")}}}
		}, nil, nil, ErrNotFound},
		{"leaving taken effect", nil, func(_, l Member) []ImportUpdate { return []ImportUpdate{{ID: l.ID, LeftOn: "2026-02-28"}} },
			nil, map[string]string{"update.0.left_on": CodeAlreadyLeft}, nil},
		{"joining after leaving", nil, func(_, l Member) []ImportUpdate {
			return []ImportUpdate{{ID: l.ID, Changes: Changes{JoinedOn: ptr("2026-02-01")}}}
		}, nil, map[string]string{"update.0.joined_on": CodeAfterLeft}, nil},
		{"leaving before joining", nil, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, Changes: Changes{JoinedOn: ptr("2025-01-01")}, LeftOn: "2024-06-30"}}
		},
			nil, map[string]string{"update.0.left_on": CodeBeforeJoined}, nil},
		{"another member", nil, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, Changes: Changes{GivenName: ptr("max"), JoinedOn: ptr("2021-01-01")}}}
		}, nil, map[string]string{"update.0.member": CodeDuplicateMember}, nil},
		{"a new member", []ImportMember{{GivenName: "Erica", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}}, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, Changes: Changes{GivenName: ptr("Erica")}}}
		}, nil, map[string]string{"update.0.member": CodeDuplicateMember}, nil},
		{"changed since the preview", nil, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, Changes: Changes{GivenName: ptr("Erica")}, Expect: ImportExpect{GivenName: ptr("Erike")}}}
		}, nil, nil, ErrImportStale},
		{"left since the preview", nil, func(_, l Member) []ImportUpdate {
			return []ImportUpdate{{ID: l.ID, Changes: Changes{GivenName: ptr("Ina")}, Expect: ImportExpect{GivenName: ptr("Ida"), LeftOn: ptr("")}}}
		}, nil, nil, ErrImportStale},
		{"guard refuses", []ImportMember{{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2020-01-01", LeftOn: ""}}, func(e, _ Member) []ImportUpdate {
			return []ImportUpdate{{ID: e.ID, LeftOn: "2026-06-30"}}
		}, access.ErrForbidden, nil, access.ErrForbidden},
		{"guard fails", nil, func(e, _ Member) []ImportUpdate { return []ImportUpdate{{ID: e.ID, LeftOn: "2026-06-30"}} },
			errBoom, nil, errBoom},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			svc, c, st := newService(t, 3, "2026-01-01")
			erika := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
			mustCreate(t, svc, "Max", "Muster", "2021-01-01")
			left := mustLeave(t, svc, mustCreate(t, svc, "Ida", "Muster", "2022-01-01").ID, "2026-01-31")
			c.set(t, "2026-05-01")
			svc.SetLeaveGuard(func(context.Context, audit.Actor, string, string) error { return tt.guard })
			svc.SetAfterLeave(func(context.Context, string) error { t.Error("after-leave hook ran"); return nil })
			before, entries := snapshot(t, st), records(t, svc)
			_, err := svc.Import(ctx, testActor, append([]ImportMember{{GivenName: "Neu", FamilyName: "Muster", JoinedOn: "2024-01-01", LeftOn: ""}}, tt.ms...), tt.us(erika, left), nil)
			if tt.fields != nil {
				wantFields(t, err, tt.fields)
			} else if !errors.Is(err, tt.err) {
				t.Fatalf("Import = %v, want %v", err, tt.err)
			}
			if snapshot(t, st) != before || fmt.Sprint(records(t, svc)) != fmt.Sprint(entries) {
				t.Fatal("refused import changed the store")
			}
			for _, id := range []string{erika.ID, left.ID} {
				if strings.Contains(err.Error(), id) {
					t.Fatalf("error names an id: %v", err)
				}
			}
		})
	}
}

// A failure after the first update rolls back the new members and the
// updates before it.
func TestImportUpdateRollsBack(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	erika := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
	maxM := mustCreate(t, svc, "Max", "Muster", "2021-01-01")
	if _, err := st.DB().Exec(`CREATE TRIGGER test_fail_update BEFORE UPDATE ON members WHEN NEW.given_name = 'Boom' BEGIN SELECT RAISE(ABORT, 'test: update fails'); END`); err != nil {
		t.Fatal(err)
	}
	before, entries := snapshot(t, st), records(t, svc)
	_, err := svc.Import(ctx, testActor, []ImportMember{{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2024-01-01", LeftOn: ""}}, []ImportUpdate{
		{ID: erika.ID, Changes: Changes{GivenName: ptr("Erica")}},
		{ID: maxM.ID, Changes: Changes{GivenName: ptr("Boom")}},
	}, nil)
	if err == nil {
		t.Fatal("import succeeded")
	}
	if snapshot(t, st) != before || fmt.Sprint(records(t, svc)) != fmt.Sprint(entries) {
		t.Fatal("failed import left members, changes or entries")
	}
}

// The trigger of migration 0036 refuses the leaving of the last
// effective administrator inside the transaction, also when the guard let
// it pass: nothing is created or changed.
func TestImportLeaveOfLastAdmin(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, member_id, created_at) VALUES ('aaaaaaaa-0000-4000-8000-000000000001', 'Erika', '` + m.ID + `', '2026-01-01T00:00:00Z')`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('aaaaaaaa-0000-4000-8000-000000000001', 'admin', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before, entries := snapshot(t, st), records(t, svc)
	_, err := svc.Import(ctx, testActor, []ImportMember{{GivenName: "Anna", FamilyName: "Beispiel", JoinedOn: "2024-01-01", LeftOn: ""}}, []ImportUpdate{{ID: m.ID, LeftOn: "2026-12-31"}}, nil)
	if !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("Import = %v, want ErrLastAdmin", err)
	}
	if snapshot(t, st) != before || fmt.Sprint(records(t, svc)) != fmt.Sprint(entries) {
		t.Fatal("refused import changed the store")
	}
}
