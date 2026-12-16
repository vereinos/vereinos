package clubimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/members"
)

// structure is a small tree: Fußball (fee types Erwachsene, Kinder) with
// Jugend, and Turnen with another Jugend.
type structure struct {
	football, footballYouth, gym, gymYouth string
	adults, kids                           string
}

func (e *env) structure() structure {
	e.t.Helper()
	ctx := context.Background()
	dept := func(name, parent string) string {
		d, err := e.depts.Create(ctx, by, departments.NewDepartment{Name: name, ParentID: parent})
		if err != nil {
			e.t.Fatal(err)
		}
		return d.ID
	}
	fee := func(dept, name string) string {
		f, err := e.depts.CreateFeeType(ctx, by, dept, departments.NewFeeType{Name: name})
		if err != nil {
			e.t.Fatal(err)
		}
		return f.ID
	}
	var s structure
	s.football = dept("Fußball", "")
	s.footballYouth = dept("Jugend", s.football)
	s.gym = dept("Turnen", "")
	s.gymYouth = dept("Jugend", s.gym)
	s.adults = fee(s.football, "Erwachsene")
	s.kids = fee(s.football, "Kinder")
	return s
}

// memberNamed returns the member with the family name.
func (e *env) memberNamed(family string) members.Member {
	e.t.Helper()
	all, err := e.members.List(context.Background(), members.ListOptions{Status: members.StatusAll})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, m := range all {
		if m.FamilyName == family {
			return m
		}
	}
	e.t.Fatalf("no member %s", family)
	return members.Member{}
}

// memberships lists the memberships of a member as "department fee start".
func (e *env) memberships(id string) []string {
	e.t.Helper()
	ms, err := e.depts.Memberships(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	out := []string{}
	for _, m := range ms {
		out = append(out, m.DepartmentID+" "+m.FeeTypeID+" "+m.StartedOn)
	}
	return out
}

func TestImportDepartments(t *testing.T) {
	e := newEnv(t)
	s := e.structure()
	ctx := context.Background()
	known := e.add("Anna", "Alt", "2020-01-01", "")
	inside := e.add("Bert", "Bleibt", "2021-02-03", "")
	if _, err := e.depts.Add(ctx, by, access.Scope{All: true}, inside.ID, departments.NewMembership{DepartmentID: s.football, StartedOn: "2022-01-01"}); err != nil {
		t.Fatal(err)
	}
	var guarded []string
	e.depts.SetMembershipGuard(func(_ context.Context, _ *sql.Tx, actor, memberID string, before, after []departments.Membership) error {
		if actor != admin || len(after) != len(before)+1 {
			t.Errorf("guard: actor %s, %d before, %d after", actor, len(before), len(after))
		}
		guarded = append(guarded, memberID)
		return nil
	})

	file := "Vorname;Nachname;Eintritt;Abteilung;Beitragsart\n" +
		"Clara;Neu;2024-05-06;Fußball;Erwachsene\n" +
		"Anna;Alt;2020-01-01;fussball;kinder\n" +
		"Bert;Bleibt;2021-02-03;Fußball;\n" +
		"Dora;Dazu;01.02.2025;Turnen / Jugend;\n" +
		"Emil;Ohne;2025-03-04;;\n"
	f := form{file: file}
	p := e.preview(f)
	if p.Mapping[FieldDepartment] != "Abteilung" || p.Mapping[FieldFeeType] != "Beitragsart" {
		t.Fatalf("mapping %v", p.Mapping)
	}
	// "fussball" is not "Fußball": the row is an error, the rest is fine.
	if p.Invalid != 1 || len(p.Errors) != 1 || p.Errors[0].Line != 3 || p.Errors[0].Code != CodeUnknownDepartment {
		t.Fatalf("preview %+v", p)
	}
	file = strings.Replace(file, "fussball", " fußball ", 1)
	f = form{file: file}
	p = e.preview(f)
	if p.Invalid != 0 || p.New != 3 || p.Existing != 2 || p.Departments != 3 {
		t.Fatalf("preview %+v", p)
	}
	rec := e.importFile(f)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"departments":3`) {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}

	want := map[string][]string{
		"Neu":    {s.football + " " + s.adults + " 2024-05-06"},
		"Alt":    {s.football + " " + s.kids + " 2020-01-01"},
		"Bleibt": {s.football + "  2022-01-01"},
		"Dazu":   {s.gymYouth + "  2025-02-01"},
		"Ohne":   {},
	}
	for family, w := range want {
		if got := e.memberships(e.memberNamed(family).ID); strings.Join(got, "|") != strings.Join(w, "|") {
			t.Errorf("%s: %v, want %v", family, got, w)
		}
	}
	if len(guarded) != 3 || !strings.Contains(strings.Join(guarded, " "), known.ID) {
		t.Errorf("guard ran for %v", guarded)
	}
	adds := e.entries(departments.ActionMembershipAdd)
	// One for Bert before the import, three by it.
	if len(adds) != 4 {
		t.Errorf("%d member.department_add", len(adds))
	}
	imports := e.entries(ActionMembers)
	if len(imports) != 1 || imports[0].Details["count_departments"] != "3" {
		t.Errorf("import entry %+v", imports)
	}
	// Logs and audit carry no names of departments or fee types.
	for _, name := range []string{"Fußball", "Turnen", "Erwachsene", "Kinder"} {
		if strings.Contains(e.logs.String(), name) {
			t.Errorf("log names %s", name)
		}
		for _, a := range append(adds, imports...) {
			raw, _ := json.Marshal(a)
			if strings.Contains(string(raw), name) {
				t.Errorf("audit names %s", name)
			}
		}
	}

	// The same file again adds nothing: everyone is in the department.
	p = e.preview(f)
	if p.Departments != 0 || p.Existing != 5 {
		t.Fatalf("again: %+v", p)
	}
}

func TestImportDepartmentErrors(t *testing.T) {
	last := year(-1)
	tests := []struct {
		name, header, row, field, code string
	}{
		{"unknown", "Abteilung", "Schach", FieldDepartment, CodeUnknownDepartment},
		{"ambiguous", "Sparte", "Jugend", FieldDepartment, CodeAmbiguousDepartment},
		{"unknown fee type", "Abteilung;Tarif", "Fußball;Senioren", FieldFeeType, CodeUnknownFeeType},
		{"fee type of another department", "Abteilung;Beitragsgruppe", "Turnen;Kinder", FieldFeeType, CodeUnknownFeeType},
		{"fee type without department", "Abteilung;Beitragsart", ";Kinder", FieldFeeType, CodeUnknownFeeType},
		{"left on joining", "Abteilung;Austritt", "Turnen;" + last + "-03-01", FieldDepartment, CodeDepartmentAfterLeft},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.structure()
			before := e.snapshot()
			f := form{file: "Vorname;Nachname;Eintritt;" + tc.header + "\nAnna;Alt;" + last + "-03-01;" + tc.row + "\n"}
			p := e.preview(f)
			if p.Invalid != 1 || len(p.Errors) != 1 || p.Errors[0].Line != 2 || p.Errors[0].Field != tc.field || p.Errors[0].Code != tc.code {
				t.Fatalf("preview %+v", p)
			}
			f.digest = p.Digest
			if rec := e.post(importPath, f); rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_rows" {
				t.Fatalf("import: %d %s", rec.Code, rec.Body)
			}
			if e.snapshot() != before {
				t.Error("the import changed something")
			}
		})
	}
}

func TestImportJoinedAfterDepartmentStart(t *testing.T) {
	e := newEnv(t)
	s := e.structure()
	m := e.add("Anna", "Alt", "2020-01-01", "")
	if _, err := e.depts.Add(context.Background(), by, access.Scope{All: true}, m.ID, departments.NewMembership{DepartmentID: s.gym, StartedOn: "2020-06-01"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		joined string
		code   string
	}{
		{"2020-06-01", ""},
		{"2020-06-02", members.CodeAfterDepartmentStart},
	} {
		f := form{file: "id;Vorname;Nachname;Eintritt\n" + m.ID + ";Anna;Alt;" + tc.joined + "\n"}
		p := e.preview(f)
		got := ""
		if len(p.Errors) > 0 {
			got = p.Errors[0].Field + " " + p.Errors[0].Code
		}
		if want := map[bool]string{true: "", false: FieldJoinedOn + " " + tc.code}[tc.code == ""]; got != want {
			t.Errorf("%s: %q, want %q", tc.joined, got, want)
		}
	}
}

// The transaction of members.ImportWith maps the trigger of migration 0040
// for a change the preview could not see.
func TestImportWithJoinedAfterDepartmentStart(t *testing.T) {
	e := newEnv(t)
	s := e.structure()
	m := e.add("Anna", "Alt", "2020-01-01", "")
	if _, err := e.depts.Add(context.Background(), by, access.Scope{All: true}, m.ID, departments.NewMembership{DepartmentID: s.gym, StartedOn: "2020-06-01"}); err != nil {
		t.Fatal(err)
	}
	later := "2021-01-01"
	_, err := e.members.ImportWith(context.Background(), by, nil, []members.ImportUpdate{{ID: m.ID, Changes: members.Changes{JoinedOn: &later}}}, nil, nil)
	var verr *members.ValidationError
	if !errors.As(err, &verr) || verr.Fields["update.0.joined_on"] != members.CodeAfterDepartmentStart {
		t.Fatalf("err %v", err)
	}
}

// A failing guard rolls back the import with its members.
func TestImportDepartmentGuardRollsBack(t *testing.T) {
	e := newEnv(t)
	e.structure()
	var memberID string
	e.depts.SetMembershipGuard(func(_ context.Context, _ *sql.Tx, _, id string, _, _ []departments.Membership) error {
		memberID = id
		return errors.New("refused")
	})
	before := e.snapshot()
	if rec := e.importFile(form{file: "Vorname;Nachname;Eintritt;Abteilung\nAnna;Alt;2020-01-01;Turnen\n"}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before {
		t.Error("the import changed something")
	}
	// The failure is logged without the id of the member.
	if memberID == "" || !strings.Contains(e.logs.String(), "refused") || strings.Contains(e.logs.String(), memberID) {
		t.Errorf("guard ran for %q, logs %s", memberID, e.logs)
	}
}

// Two members of the register share name and joining date: a row without
// an id that names a department is an error, as the import cannot tell
// whose membership it is; without a department the row is existing.
func TestImportDepartmentAmbiguousMember(t *testing.T) {
	e := newEnv(t)
	e.structure()
	first := e.add("Max", "Müller", "2020-01-01", "")
	second := e.add("Max", "Müller", "2020-01-01", "")

	f := form{file: "Vorname;Nachname;Eintritt;Abteilung\nMax;Müller;2020-01-01;Turnen\n"}
	p := e.preview(f)
	if p.Invalid != 1 || len(p.Errors) != 1 || p.Errors[0].Field != FieldDepartment || p.Errors[0].Code != CodeAmbiguousMember {
		t.Fatalf("preview %+v", p)
	}
	before := e.snapshot()
	f.digest = p.Digest
	if rec := e.post(importPath, f); rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_rows" {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before {
		t.Error("the import changed something")
	}

	if p := e.preview(form{file: "Vorname;Nachname;Eintritt;Abteilung\nMax;Müller;2020-01-01;\n"}); p.Invalid != 0 || p.Existing != 1 {
		t.Fatalf("without department: %+v", p)
	}

	// The register gets the second Max only after the preview: the
	// transaction refuses the row just as the preview would.
	e = newEnv(t)
	e.structure()
	first = e.add("Max", "Müller", "2020-01-01", "")
	p = e.preview(f)
	if p.Invalid != 0 || p.Departments != 1 {
		t.Fatalf("one Max: %+v", p)
	}
	second = e.add("Max", "Müller", "2020-01-01", "")
	before = e.snapshot()
	f.digest = p.Digest
	if rec := e.post(importPath, f); rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_rows" {
		t.Fatalf("import after the preview: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before || len(e.memberships(first.ID))+len(e.memberships(second.ID)) != 0 {
		t.Error("the import changed something")
	}
}
