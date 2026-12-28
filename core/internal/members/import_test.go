package members

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
)

func TestCheckImport(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	tests := []struct {
		name string
		in   ImportMember
		want map[string]string
	}{
		{"valid active", ImportMember{GivenName: " Erika ", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, nil},
		{"valid left", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2024-06-30"}, nil},
		{"leaving in the future", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2027-01-01"}, nil},
		{"last year of retention", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2023-12-31"}, nil},
		{"retention run out", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: "2022-12-31"}, map[string]string{"left_on": CodeRetentionExpired}},
		{"names", ImportMember{GivenName: "", FamilyName: "Muster\x00", JoinedOn: "2020-01-01", LeftOn: ""}, map[string]string{"given_name": CodeRequired, "family_name": CodeInvalidChars}},
		{"name too long", ImportMember{GivenName: strings.Repeat("a", 101), FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}, map[string]string{"given_name": CodeTooLong}},
		{"no joining date", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "", LeftOn: ""}, map[string]string{"joined_on": CodeRequired}},
		{"no calendar day", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2024-02-31", LeftOn: "2024-13-01"}, map[string]string{"joined_on": CodeInvalidDate, "left_on": CodeInvalidDate}},
		{"left before joined", ImportMember{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2024-01-02", LeftOn: "2024-01-01"}, map[string]string{"left_on": CodeBeforeJoined}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, codes := svc.CheckImport(tt.in)
			if fmt.Sprint(codes) != fmt.Sprint(tt.want) {
				t.Fatalf("codes = %v, want %v", codes, tt.want)
			}
			if got.GivenName != strings.TrimSpace(tt.in.GivenName) {
				t.Fatalf("given name not trimmed: %q", got.GivenName)
			}
		})
	}
}

func TestImportKey(t *testing.T) {
	tests := []struct {
		a, b [3]string
		same bool
	}{
		{[3]string{"Erika", "Müller", "2020-01-01"}, [3]string{"ERIKA", "MÜLLER", "2020-01-01"}, true},
		{[3]string{"Anna  Lena", "Muster", "2020-01-01"}, [3]string{" anna lena", "muster ", "2020-01-01"}, true},
		{[3]string{"Erika", "Muster", "2020-01-01"}, [3]string{"Erika", "Muster", "2020-01-02"}, false},
		{[3]string{"Erika", "Muster", "2020-01-01"}, [3]string{"Erik", "aMuster", "2020-01-01"}, false},
		// Kelvin sign and K fold alike.
		{[3]string{"Kai", "Muster", "2020-01-01"}, [3]string{"kai", "Muster", "2020-01-01"}, true},
	}
	for _, tt := range tests {
		a, b := ImportKey(tt.a[0], tt.a[1], tt.a[2]), ImportKey(tt.b[0], tt.b[1], tt.b[2])
		if (a == b) != tt.same {
			t.Errorf("ImportKey(%q) == ImportKey(%q) is %v, want %v", tt.a, tt.b, a == b, tt.same)
		}
	}
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	old := mustCreate(t, svc, "Erika", "Muster", "2020-01-01")
	summary := func(r ImportResult) audit.Entry {
		return audit.Entry{Actor: testActor, Action: "import.members", Details: map[string]string{"created": fmt.Sprint(r.Created), "skipped": fmt.Sprint(r.Skipped)}}
	}
	res, err := svc.Import(ctx, testActor, []ImportMember{
		{GivenName: "ERIKA", FamilyName: "muster", JoinedOn: "2020-01-01", LeftOn: ""},
		{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2021-03-04", LeftOn: "2024-06-30"},
		{GivenName: " Anna ", FamilyName: "Beispiel", JoinedOn: "2022-01-01", LeftOn: ""},
	}, nil, summary)
	if err != nil || res != (ImportResult{Created: 2, Skipped: 1}) {
		t.Fatalf("Import = %+v, %v", res, err)
	}
	all, err := svc.List(ctx, ListOptions{Status: StatusAll})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range all {
		got = append(got, m.GivenName+" "+m.FamilyName+" "+m.JoinedOn+" "+m.LeftOn+" "+string(svc.Status(m)))
	}
	want := "[Anna Beispiel 2022-01-01  active Erika Muster 2020-01-01  active Max Muster 2021-03-04 2024-06-30 left]"
	if fmt.Sprint(got) != want {
		t.Fatalf("members = %v, want %v", got, want)
	}
	recs := records(t, svc)
	if len(recs) != 4 || !strings.Contains(recs[0], old.ID) {
		t.Fatalf("records: %q", recs)
	}
	for _, r := range recs[1:3] {
		if !strings.Contains(r, ActionCreate) || !strings.HasSuffix(r, "map[source:import]") {
			t.Fatalf("create entry: %q", r)
		}
	}
	if recs[3] != "user/test-admin import.members / map[created:2 skipped:1]" {
		t.Fatalf("summary entry: %q", recs[3])
	}
	for _, r := range recs {
		for _, name := range []string{"Erika", "Anna", "Max", "Muster", "Beispiel", "2021-03-04"} {
			if strings.Contains(r, name) {
				t.Fatalf("audit entry %q names %q", r, name)
			}
		}
	}

	// Again: everything is there, nothing is created.
	before := snapshot(t, st)
	if res, err := svc.Import(ctx, testActor, []ImportMember{{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2021-03-04", LeftOn: "2024-06-30"}}, nil, nil); err != nil || res != (ImportResult{Skipped: 1}) {
		t.Fatalf("second import = %+v, %v", res, err)
	}
	if snapshot(t, st) != before {
		t.Fatal("second import changed the register")
	}
}

func TestImportRefusesInvalidAndDuplicates(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	before, entries := snapshot(t, st), records(t, svc)
	_, err := svc.Import(ctx, testActor, []ImportMember{
		{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""},
		{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2020-02-31", LeftOn: ""},
		{GivenName: "erika", FamilyName: "MUSTER", JoinedOn: "2020-01-01", LeftOn: ""},
	}, nil, nil)
	wantFields(t, err, map[string]string{"1.joined_on": CodeInvalidDate, "2.member": CodeDuplicateInFile})
	if snapshot(t, st) != before || fmt.Sprint(records(t, svc)) != fmt.Sprint(entries) {
		t.Fatal("refused import changed the store")
	}
	if strings.Contains(err.Error(), "Erika") || strings.Contains(err.Error(), "2020-02-31") {
		t.Fatalf("error names a value: %v", err)
	}
	if _, err := svc.Import(ctx, audit.Actor{}, nil, nil, nil); err == nil {
		t.Fatal("import without actor")
	}
}

// A member that fails in the middle rolls back the members before it and
// the summary.
func TestImportRollsBack(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	if _, err := st.DB().Exec(`CREATE TRIGGER test_fail_import BEFORE INSERT ON members WHEN NEW.given_name = 'Boom' BEGIN SELECT RAISE(ABORT, 'test: insert fails'); END`); err != nil {
		t.Fatal(err)
	}
	before, entries := snapshot(t, st), records(t, svc)
	summary := func(ImportResult) audit.Entry {
		return audit.Entry{Actor: testActor, Action: "import.members"}
	}
	_, err := svc.Import(ctx, testActor, []ImportMember{
		{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""},
		{GivenName: "Boom", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""},
		{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""},
	}, nil, summary)
	if err == nil {
		t.Fatal("import succeeded")
	}
	if snapshot(t, st) != before || fmt.Sprint(records(t, svc)) != fmt.Sprint(entries) {
		t.Fatal("failed import left members or entries")
	}

	// A summary the audit log refuses rolls back as well.
	if _, err := st.DB().Exec(`DROP TRIGGER test_fail_import`); err != nil {
		t.Fatal(err)
	}
	bad := func(ImportResult) audit.Entry { return audit.Entry{Actor: testActor} }
	if _, err := svc.Import(ctx, testActor, []ImportMember{{GivenName: "Erika", FamilyName: "Muster", JoinedOn: "2020-01-01", LeftOn: ""}}, nil, bad); err == nil {
		t.Fatal("import with a refused summary succeeded")
	}
	if snapshot(t, st) != before {
		t.Fatal("refused summary left members")
	}
}

func TestNamesIn(t *testing.T) {
	ctx := context.Background()
	empty, _, _ := newService(t, 3, "2026-05-01")
	if got, err := empty.NamesIn(ctx, []string{"Anna", "Vorname"}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("no members: %#v, %v", got, err)
	}
	svc, _, _ := newService(t, 3, "2026-05-01")
	mustCreate(t, svc, "Anna-Lena", "von Müller", "2020-01-01")
	left := mustCreate(t, svc, "Kai", "Kowalczyk", "2019-01-01")
	if _, err := svc.Leave(ctx, testActor, left.ID, "2025-06-30"); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, svc, "Peter", "Schmidt", "2021-01-01")
	for name, tc := range map[string]struct {
		texts []string
		want  []string
	}{
		"no texts":     {nil, []string{}},
		"no match":     {[]string{"Vorname", "Nachname", "Eintritt"}, []string{}},
		"case":         {[]string{"ANNA-LENA", "VON MÜLLER"}, []string{"Anna-Lena", "von Müller"}},
		"inside":       {[]string{"Beitrag kowalczyk 2024"}, []string{"Kowalczyk"}},
		"left members": {[]string{"Kai"}, []string{"Kai"}},
		"once":         {[]string{"Peter", "peter", "Notiz Peter"}, []string{"Peter"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := svc.NamesIn(ctx, tc.texts)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if got == nil || !slices.Equal(got, tc.want) {
				t.Fatalf("NamesIn = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// ImportWith keeps the rules for different people of the same name and date
// itself, whoever calls it.
func TestImportDistinct(t *testing.T) {
	ctx := context.Background()
	max := func(distinct bool) ImportMember {
		return ImportMember{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2020-01-01", Distinct: distinct}
	}
	for _, tt := range []struct {
		name string
		have int // of the name and date in the register
		in   []ImportMember
		want ImportResult
		errs map[string]string
	}{
		{"none there", 0, []ImportMember{max(true), max(true)}, ImportResult{Created: 2}, nil},
		{"one not distinct", 0, []ImportMember{max(true), max(false)}, ImportResult{}, map[string]string{"1.member": CodeDuplicateInFile}},
		{"one there", 1, []ImportMember{max(true), max(true)}, ImportResult{}, map[string]string{"0.member": CodeNamesakeInRegister, "1.member": CodeNamesakeInRegister}},
		{"both there", 2, []ImportMember{max(true), max(true)}, ImportResult{Skipped: 2}, nil},
		{"three there", 3, []ImportMember{max(true), max(true)}, ImportResult{Skipped: 2}, nil},
		{"a single one", 1, []ImportMember{max(true)}, ImportResult{Skipped: 1}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, st := newService(t, 3, "2026-05-01")
			for range tt.have {
				mustCreate(t, svc, "Max", "Muster", "2020-01-01")
			}
			before := snapshot(t, st)
			res, err := svc.Import(ctx, testActor, tt.in, nil, nil)
			if tt.errs != nil {
				wantFields(t, err, tt.errs)
			} else if err != nil || res != tt.want {
				t.Fatalf("Import = %+v, %v", res, err)
			}
			if tt.want.Created == 0 && snapshot(t, st) != before {
				t.Fatal("the register changed")
			}
			if tt.want.Created == 0 {
				return
			}
			all, err := svc.List(ctx, ListOptions{Status: StatusAll})
			if err != nil || len(all) != 2 || all[0].JoinedOn != "2020-01-01" || all[1].JoinedOn != "2020-01-01" {
				t.Fatalf("members %v, %v", all, err)
			}
		})
	}
}
