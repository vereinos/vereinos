package clubimport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/members"
)

// enable turns on optional fields, all that an import takes without names.
func (e *env) enable(fields ...string) {
	e.t.Helper()
	if len(fields) == 0 {
		fields = members.ImportOptional
	}
	cfg, err := e.members.Fields(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.members.SetFields(context.Background(), by, slices.Concat(cfg.Enabled, fields), false, true); err != nil {
		e.t.Fatal(err)
	}
}

// addWith creates a member with optional fields.
func (e *env) addWith(given, family, joined string, optional map[string]string) members.Member {
	e.t.Helper()
	m, err := e.members.Create(context.Background(), by, members.NewMember{GivenName: given, FamilyName: family, JoinedOn: joined, Optional: optional})
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

// contacts lists the members as "given joined field=value …".
func (e *env) contacts() string {
	e.t.Helper()
	all, err := e.members.List(context.Background(), members.ListOptions{Status: members.StatusAll})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, m := range all {
		s := m.GivenName + " " + m.JoinedOn
		for _, f := range m.Details.Set() {
			s += " " + f + "=" + m.Details.Get(f)
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

// full reads the preview of f with every field.
func (e *env) full(f form) Preview {
	e.t.Helper()
	rec := e.post(previewPath, f)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var p Preview
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

// with is a form with a file and answers (JSON).
func with(file, options string) form {
	f := form{file: file}
	if options != "" {
		f.extra = map[string]string{"options": options}
	}
	return f
}

// run imports f with the digest of its preview and wants the counts.
func (e *env) run(f form, created, updated, skipped int) {
	e.t.Helper()
	rec := e.importFile(f)
	want := fmt.Sprintf(`{"created":%d,"updated":%d,"skipped":%d}`, created, updated, skipped)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		e.t.Fatalf("import: %d %s, want %s", rec.Code, rec.Body, want)
	}
}

func rowErrors(p Preview) string {
	var out []string
	for _, re := range p.Errors {
		out = append(out, fmt.Sprintf("%d %s %s", re.Line, re.Field, re.Code))
	}
	return strings.Join(out, ", ")
}

func question(q *Question) string {
	if q == nil {
		return "none"
	}
	out := fmt.Sprint(q.Count)
	for _, e := range q.Examples {
		out += " " + e.From + ">" + e.To
	}
	return out
}

// All seven fields in the three formats are suggested, and the values are
// in the register after the import (acceptance 1).
func TestContactsAllFormats(t *testing.T) {
	head := []any{"Vorname", "Nachname", "Eintritt", "Mitglieds-Nr.", "E-Mail", "Telefon", "Straße", "PLZ", "Ort", "Land"}
	row := []any{"Erika", "Muster", "2020-01-01", "M-7", "erika@example.org", "0371 5550", "Musterweg 1", "09111", "Chemnitz", "Deutschland"}
	csv := func(cells []any) string {
		var out []string
		for _, c := range cells {
			out = append(out, fmt.Sprint(c))
		}
		return strings.Join(out, ";") + "\n"
	}
	for name, file := range map[string]string{
		"csv":  csv(head) + csv(row),
		"xlsx": xlsxFile(t, sheet{"M", xlsxRow(head...) + xlsxRow(row...)}),
		"ods":  odsFile(t, sheet{"M", odsRow(head...) + odsRow(row...)}),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.enable()
			p := e.full(form{file: file})
			if len(p.Mapping) != 10 || p.New != 1 || p.Invalid != 0 || p.Questions != (Questions{}) || len(p.Disabled) != 0 || p.WithoutContacts != 0 || p.NumberHint || p.CombinedAddress != 0 {
				t.Fatalf("preview: %+v", p)
			}
			e.run(form{file: file}, 1, 0, 0)
			want := "Erika 2020-01-01 member_number=M-7 email=erika@example.org phone=0371 5550 street=Musterweg 1 postal_code=09111 city=Chemnitz country=DE"
			if got := e.contacts(); got != want {
				t.Fatalf("register:\n%s\nwant\n%s", got, want)
			}
			d := e.entries(members.ActionCreate)[0].Details
			if d["fields"] != "member_number,email,phone,street,postal_code,city,country" {
				t.Fatalf("member.create: %v", d)
			}
		})
	}
}

// Fields that are turned off are left out and named (acceptance 2, 9).
func TestContactsDisabled(t *testing.T) {
	e := newEnv(t)
	e.enable(FieldCity)
	file := "Vorname;Nachname;Eintritt;E-Mail;Telefon;Ort;Straße\nErika;Muster;2020-01-01;keine Adresse;371;Görlitz;\nMax;Muster;2020-01-01;;;Zwönitz;\n"
	p := e.full(form{file: file})
	if fmt.Sprint(p.Disabled) != "[email phone]" || p.WithoutContacts != 1 || p.New != 2 || p.Questions != (Questions{}) {
		t.Fatalf("preview: %+v", p)
	}
	e.run(form{file: file}, 2, 0, 0)
	if got := e.contacts(); got != "Erika 2020-01-01 city=Görlitz\nMax 2020-01-01 city=Zwönitz" {
		t.Fatalf("register: %s", got)
	}
	if c := e.entries(ActionMembers)[0].Details["columns"]; c != "given_name,family_name,joined_on,city" {
		t.Fatalf("columns: %s", c)
	}

	// Only rows that would take the data ask for turning it on: not those of
	// people in the register, not omitted ones.
	e3 := newEnv(t)
	e3.add("Erika", "Muster", "2020-01-01", "")
	known := "Vorname;Nachname;Eintritt;E-Mail;Telefon;Ort\nErika;Muster;2020-01-01;e@example.org;371;\nMax;Muster;2020-01-01;;0371;\nIda;Muster;2020-01-01;;;\nIda;Muster;2020-01-01;;;Görlitz\n"
	p = e3.full(with(known, `{"rows":{"5":{"omit":true}}}`))
	if fmt.Sprint(p.Disabled, p.ExistingDisabled, p.WithoutContacts, p.ExistingContacts) != "[phone] [email phone] 2 1" {
		t.Fatalf("known person: %v %v %d %d", p.Disabled, p.ExistingDisabled, p.WithoutContacts, p.ExistingContacts)
	}

	// Turned on after the preview: the import would do something else.
	e2 := newEnv(t)
	digest := e2.preview(form{file: file}).Digest
	e2.enable(FieldPhone)
	if rec := e2.post(importPath, form{file: file, digest: digest}); rec.Code != http.StatusConflict {
		t.Fatalf("enabled after the preview: %d", rec.Code)
	}
}

// The import turns on the fields the answers name, in its transaction and
// only with core.club.write; a preview or a failed import turns on nothing.
func TestEnableWithImport(t *testing.T) {
	e := newEnv(t)
	e.enable(FieldCity)
	fields := func() string {
		t.Helper()
		cfg, err := e.members.Fields(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(cfg.Enabled)
	}
	// Straße has no value, so nothing turns it on; the phone stays off.
	const file = "Vorname;Nachname;Eintritt;E-Mail;Telefon;Ort;Straße\nErika;Muster;2020-01-01;e@example.org;0371;Görlitz;\nMax;Muster;2020-01-01;;;Zwönitz;\n"
	f := with(file, `{"enable":["email","street"]}`)
	before := e.snapshot()
	for _, path := range []string{previewPath, importPath} {
		if rec := e.post(path, f); rec.Code != 403 || strings.TrimSpace(rec.Body.String()) != `{"error":"forbidden","rights":["core.club.write"]}` {
			t.Fatalf("%s without the right: %d %s", path, rec.Code, rec.Body)
		}
	}
	e.auth.rights[admin] = append(e.auth.rights[admin], access.ClubWrite)

	p := e.full(f)
	if fmt.Sprint(p.Disabled, p.Enabling, p.WithoutContacts, p.Invalid, p.New) != "[email phone] [email] 1 0 2" {
		t.Fatalf("preview: %+v", p)
	}
	// What the import turns on is checked like any other value.
	if p := e.full(with(strings.Replace(file, "e@", "e", 1), `{"enable":["email"]}`)); rowErrors(p) != "2 email invalid" {
		t.Fatalf("wrong value: %s", rowErrors(p))
	}
	wrong := with(file, `{"enable":["email","phone"]}`)
	wrong.digest = p.Digest
	if rec := e.post(importPath, wrong); rec.Code != http.StatusConflict {
		t.Fatalf("other answer than in the preview: %d", rec.Code)
	}
	if e.snapshot() != before || fields() != "[city]" {
		t.Fatal("something changed before the import")
	}

	f.digest = p.Digest
	if rec := e.post(importPath, f); rec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if fields() != "[email city]" {
		t.Fatalf("turned on: %s", fields())
	}
	if got := e.contacts(); got != "Erika 2020-01-01 email=e@example.org city=Görlitz\nMax 2020-01-01 city=Zwönitz" {
		t.Fatalf("register: %s", got)
	}
	set := e.entries(members.ActionFieldsSet)
	if last := set[len(set)-1]; last.Actor.ID != admin || last.Details["enabled"] != "email" || last.Details["disabled"] != "" {
		t.Fatalf("audit: %+v", last)
	}
	if c := e.entries(ActionMembers)[0].Details["columns"]; c != "given_name,family_name,joined_on,email,city" {
		t.Fatalf("columns: %s", c)
	}
}

// An answer names a field that is on already, so the preview announces
// nothing; turned off since, the import must not turn it on again.
func TestEnablingInDigest(t *testing.T) {
	e := newEnv(t)
	e.enable(FieldEmail)
	e.auth.rights[admin] = append(e.auth.rights[admin], access.ClubWrite)
	f := with("Vorname;Nachname;Eintritt;E-Mail\nErika;Muster;2020-01-01;e@example.org\n", `{"enable":["email"]}`)
	p := e.full(f)
	if len(p.Enabling) != 0 || p.New != 1 {
		t.Fatalf("preview: %+v", p)
	}
	if _, err := e.members.SetFields(context.Background(), by, nil, false, true); err != nil {
		t.Fatal(err)
	}
	f.digest = p.Digest
	if rec := e.post(importPath, f); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" {
		t.Fatalf("turned off since: %d %s", rec.Code, rec.Body)
	}
	if cfg, err := e.members.Fields(context.Background()); err != nil || len(cfg.Enabled) != 0 {
		t.Fatalf("turned on: %v %v", cfg.Enabled, err)
	}
	// The person who saw the announcement may import.
	e.run(f, 1, 0, 0)
}

// One date for all rows without one; dates of the file stay (acceptance 4).
func TestCommonDate(t *testing.T) {
	e := newEnv(t)
	noColumn := "Vorname;Nachname\nErika;Muster\nMax;Muster\n"
	p := e.full(form{file: noColumn})
	if question(p.Questions.JoinedOn) != "2" || p.Invalid != 2 || rowErrors(p) != "2 joined_on required, 3 joined_on required" {
		t.Fatalf("without a date: %+v", p)
	}
	if rec := e.importFile(form{file: noColumn}); rec.Code != 422 || errorCode(t, rec) != "invalid_rows" {
		t.Fatalf("import without a date: %d %s", rec.Code, rec.Body)
	}
	some := "Vorname;Nachname;Eintritt\nErika;Muster;\nMax;Muster;2019-05-01\n"
	f := with(some, `{"joined_on":"2020-01-01"}`)
	if p := e.full(f); question(p.Questions.JoinedOn) != "1" || p.New != 2 {
		t.Fatalf("with a date: %+v", p)
	}
	e.run(f, 2, 0, 0)
	if got := e.contacts(); got != "Erika 2020-01-01\nMax 2019-05-01" {
		t.Fatalf("register: %s", got)
	}

	// A member recognized by the id keeps the date.
	id := e.add("Ida", "Beispiel", "2018-01-01", "").ID
	f = with("id;Vorname;Nachname;Eintritt\n"+id+";;Neumann;\n", `{"joined_on":"2020-01-01"}`)
	if p := e.full(f); p.Questions.JoinedOn != nil || p.Updated != 1 || len(p.Changes) != 1 || p.Changes[0].Field != FieldFamilyName {
		t.Fatalf("recognized: %+v", p)
	}
}

func duplicates(p Preview) string {
	var out []string
	for _, d := range p.Duplicates {
		s := fmt.Sprintf("%d:%d %s %s", d.Group, d.Line, d.Name, d.JoinedOn)
		for _, f := range []struct {
			on bool
			s  string
		}{{d.Shared, " shared"}, {d.Omitted, " omitted"}, {d.Open, " open"}} {
			if f.on {
				s += f.s
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

// Rows that are the same by the common date are listed; an own date or
// leaving one out solves them (acceptance 5).
func TestDuplicateRows(t *testing.T) {
	file := "Vorname;Nachname;Eintritt\nErika;Muster;\nerika;MUSTER;\nMax;Muster;2019-05-01\nMax;Muster;2019-05-01\nIda;Muster;2020-01-01\nPaul;Muster;\n"
	const solvedMax = `"5":{"omit":true}`
	for _, tt := range []struct {
		name, options    string
		duplicates, errs string
		new, omitted     int
	}{
		{"no date", `{}`, "1:4 Max Muster 2019-05-01 open, 1:5 Max Muster 2019-05-01 open", "2 joined_on required, 3 joined_on required, 5  duplicate_in_file, 7 joined_on required", 2, 0},
		{"open", `{"joined_on":"2020-01-01"}`,
			"1:2 Erika Muster 2020-01-01 shared open, 1:3 erika MUSTER 2020-01-01 shared open, 2:4 Max Muster 2019-05-01 open, 2:5 Max Muster 2019-05-01 open",
			"3  duplicate_in_file, 5  duplicate_in_file", 4, 0},
		{"own date and omitted", `{"joined_on":"2020-01-01","rows":{"3":{"joined_on":"2021-02-03"},` + solvedMax + `}}`,
			"1:2 Erika Muster 2020-01-01 shared, 1:3 erika MUSTER 2021-02-03 shared, 2:4 Max Muster 2019-05-01, 2:5 Max Muster 2019-05-01 omitted", "", 5, 1},
		{"both with an own date, the same", `{"joined_on":"2020-01-01","rows":{"2":{"joined_on":"2021-02-03"},"3":{"joined_on":"2021-02-03"},` + solvedMax + `}}`,
			"1:2 Erika Muster 2021-02-03 shared open, 1:3 erika MUSTER 2021-02-03 shared open, 2:4 Max Muster 2019-05-01, 2:5 Max Muster 2019-05-01 omitted", "3  duplicate_in_file", 4, 1},
		{"omit both ways", `{"joined_on":"2020-01-01","rows":{"2":{"omit":true},` + solvedMax + `}}`,
			"1:2 Erika Muster 2020-01-01 shared omitted, 1:3 erika MUSTER 2020-01-01 shared, 2:4 Max Muster 2019-05-01, 2:5 Max Muster 2019-05-01 omitted", "", 4, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			f := with(file, tt.options)
			p := e.full(f)
			if got := duplicates(p); got != tt.duplicates {
				t.Errorf("duplicates:\n got %s\nwant %s", got, tt.duplicates)
			}
			if got := rowErrors(p); got != tt.errs {
				t.Errorf("errors: %s, want %s", got, tt.errs)
			}
			if p.New != tt.new || p.Omitted != tt.omitted || p.Rows != p.New+p.Invalid+p.Omitted {
				t.Errorf("new %d omitted %d rows %d invalid %d", p.New, p.Omitted, p.Rows, p.Invalid)
			}
			if tt.errs != "" {
				return
			}
			e.run(f, tt.new, 0, 0)
			if d := e.entries(ActionMembers)[0].Details; d["count_omitted"] != fmt.Sprint(tt.omitted) {
				t.Errorf("import.members: %v", d)
			}
		})
	}
}

// A duplicate row names what tells it from the others of its name, and the
// date it has without an own one.
func TestDuplicateDetails(t *testing.T) {
	e := newEnv(t)
	file := "Vorname;Nachname;Eintritt;Mitgliedsnummer;E-Mail;Ort;Telefon\nErika;Muster;;1;e@example.org;Görlitz;\nErika;Muster;;2;;Görlitz;" + strings.Repeat("5", MaxCell+1) + "\nMax;Muster;2019-05-01;3;;;\nMax;Muster;2019-05-01;3;;;\n"
	p := e.full(with(file, `{"joined_on":"2020-01-01","rows":{"3":{"joined_on":"2021-01-01"}}}`))
	var got []string
	for _, d := range p.Duplicates {
		got = append(got, fmt.Sprintf("%d %s %s %v", d.Line, d.JoinedOn, d.BaseJoinedOn, d.Details))
	}
	want := []string{
		"2 2020-01-01 2020-01-01 map[email:e@example.org member_number:1 phone:]",
		"3 2021-01-01 2020-01-01 map[email: member_number:2 phone:" + strings.Repeat("5", MaxCell) + "…]",
		"4 2019-05-01 2019-05-01 map[]", "5 2019-05-01 2019-05-01 map[]",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A list that is too long holds whole groups, so every listed row can be
// solved, wherever the others of its person are in the file.
func TestLongListHoldsWholeGroups(t *testing.T) {
	e := newEnv(t)
	var block strings.Builder
	for i := range 60 {
		fmt.Fprintf(&block, "A%d;Muster;2020-01-01\n", i)
	}
	file := "Vorname;Nachname;Eintritt\n" + block.String() + block.String()
	p := e.full(form{file: file})
	groups := map[int]int{}
	answers := map[string]RowAnswer{}
	for _, d := range p.Duplicates {
		if groups[d.Group]++; groups[d.Group] == 2 {
			answers[fmt.Sprint(d.Line)] = RowAnswer{Omit: true}
		}
		if d.More {
			t.Fatalf("line %d: more rows than listed", d.Line)
		}
	}
	if len(p.Duplicates) != MaxListed || !p.DuplicatesTruncated || len(groups) != MaxListed/2 || len(answers) != MaxListed/2 {
		t.Fatalf("%d rows, %d groups, %d with two rows", len(p.Duplicates), len(groups), len(answers))
	}
	// The rest follows once these are solved.
	options, _ := json.Marshal(Answers{Rows: answers})
	p = e.full(with(file, string(options)))
	open := 0
	for _, d := range p.Duplicates {
		if d.Open {
			open++
		}
	}
	if open != 20 || p.Omitted != 50 {
		t.Fatalf("%d open, %d omitted", open, p.Omitted)
	}

	// One person with more rows than the list: the listed ones may all go,
	// as others stay. Of the second date only one row is listed.
	file = "Vorname;Nachname;Eintritt\n" + strings.Repeat("Max;Muster;2020-01-01\n", MaxListed-1) + strings.Repeat("Max;Muster;2021-01-01\n", 2)
	p = e.full(form{file: file})
	if len(p.Duplicates) != MaxListed || !p.DuplicatesTruncated {
		t.Fatalf("%d rows, %v", len(p.Duplicates), p.DuplicatesTruncated)
	}
	for i, d := range p.Duplicates {
		if d.More != (i == MaxListed-1) {
			t.Fatalf("line %d: more %v", d.Line, d.More)
		}
	}
	last := fmt.Sprint(p.Duplicates[MaxListed-1].Line)
	if p = e.full(with(file, `{"rows":{"`+last+`":{"omit":true}}}`)); p.Omitted != 1 {
		t.Fatalf("omitted %d", p.Omitted)
	}
}

// Wrong answers are 400 on options and never quoted.
func TestOptionsRefused(t *testing.T) {
	e := newEnv(t)
	id := e.add("Ida", "Muster", "2020-01-01", "").ID
	file := "id;Vorname;Nachname;Eintritt\n;Erika;Muster;\n;Erika;Muster;\n;Max;Muster;2019-05-01\n;Max;Muster;2019-05-01\n;Paul;Muster;\n" + id + ";Ida;Muster;\n"
	date := `"joined_on":"2020-01-01"`
	for name, options := range map[string]string{
		"empty":                "",
		"null":                 `null`,
		"array":                `[]`,
		"unknown field":        `{"fill":true}`,
		"unknown row field":    `{"rows":{"2":{"omit":true,"x":1}}}`,
		"after the object":     `{} {}`,
		"wrong type":           `{"fill_postal":"Quirin"}`,
		"unknown detail":       `{"enable":["birth_date"]}`,
		"no date":              `{"joined_on":"31.12.2020"}`,
		"no calendar day":      `{"joined_on":"2020-02-31"}`,
		"line that is no line": `{` + date + `,"rows":{"02":{"omit":true}}}`,
		"line of the header":   `{` + date + `,"rows":{"1":{"omit":true}}}`,
		"line after the file":  `{` + date + `,"rows":{"99":{"omit":true}}}`,
		"no answer":            `{` + date + `,"rows":{"2":{}}}`,
		"two answers":          `{` + date + `,"rows":{"2":{"omit":true,"joined_on":"2021-01-01"}}}`,
		"all rows of a person": `{` + date + `,"rows":{"2":{"omit":true},"3":{"omit":true}}}`,
		"no duplicate":         `{` + date + `,"rows":{"6":{"omit":true}}}`,
		"date, no duplicate":   `{` + date + `,"rows":{"6":{"joined_on":"2021-01-01"}}}`,
		"date of the file":     `{` + date + `,"rows":{"4":{"joined_on":"2021-01-01"}}}`,
		"without common date":  `{"rows":{"2":{"joined_on":"2021-01-01"}}}`,
		"recognized member":    `{` + date + `,"rows":{"7":{"omit":true}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := form{file: file, extra: map[string]string{"options": options}}
			for _, path := range []string{previewPath, importPath} {
				if rec := e.post(path, f); rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid","fields":{"options":"invalid"}}` {
					t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
				}
			}
		})
	}
	long := with(file, `{`+date+strings.Repeat(" ", MaxOptions)+`}`)
	if rec := e.post(previewPath, long); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"options":"too_long"`) {
		t.Fatalf("too long: %d %s", rec.Code, rec.Body)
	}
	// The AI suggestion takes no answers at all.
	if rec := e.post(Prefix+"/members/suggestion", with(file, `{}`)); rec.Code != 400 {
		t.Fatalf("suggestion: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(e.logs.String(), "Quirin") {
		t.Fatal("log quotes an answer")
	}
}

// Rows of one person per line with a phone and a postal code; the
// question, what is stored, and the row errors (acceptance 6, 7, 12).
func TestLeadingZeros(t *testing.T) {
	const postal = "Vorname;Nachname;Eintritt;PLZ;Land\n"
	const phone = "Vorname;Nachname;Eintritt;Telefon\n"
	for _, tt := range []struct {
		name, file, options string
		postal, phone, errs string
		check               int
		want                string // the stored value
	}{
		{"postal code open", postal + "E;M;2020-01-01;1067;\n", "", "1 1067>01067", "none", "2 postal_code postal_code_four_digits", 0, ""},
		{"postal code no", postal + "E;M;2020-01-01;1067;Deutschland\n", `{"fill_postal":false}`, "1 1067>01067", "none", "2 postal_code postal_code_four_digits", 0, ""},
		{"postal code yes", postal + "E;M;2020-01-01;1067;\n", `{"fill_postal":true}`, "1 1067>01067", "none", "", 0, "01067"},
		{"postal code yes, Germany", postal + "E;M;2020-01-01;1067;germany\n", `{"fill_postal":true}`, "1 1067>01067", "none", "", 0, "01067"},
		{"Austria", postal + "E;M;2020-01-01;1010;Österreich\n", `{"fill_postal":true}`, "none", "none", "", 0, "1010"},
		{"five digits", postal + "E;M;2020-01-01;01067;de\n", "", "none", "none", "", 0, "01067"},
		{"unknown country", postal + "E;M;2020-01-01;1067;Entenhausen\n", "", "none", "none", "2 country invalid", 0, ""},
		{"three examples", postal + "A;M;2020-01-01;1067;\nB;M;2020-01-01;1067;\nC;M;2020-01-01;1099;\nD;M;2020-01-01;4109;\nE;M;2020-01-01;9111;\n", `{"fill_postal":true}`,
			"5 1067>01067 1099>01099 4109>04109", "none", "", 0, "09111"},
		{"phone open", phone + "E;M;2020-01-01;3715550\n", "", "none", "1 3715550>03715550", "", 0, "3715550"},
		{"phone no", phone + "E;M;2020-01-01;3715550\n", `{"fill_phone":false}`, "none", "1 3715550>03715550", "", 0, "3715550"},
		{"phone yes", phone + "E;M;2020-01-01;371/5550\n", `{"fill_phone":true}`, "none", "1 371/5550>0371/5550", "", 0, "0371/5550"},
		{"phone yes, brackets", phone + "E;M;2020-01-01;(371) 5550\n", `{"fill_phone":true}`, "none", "1 (371) 5550>(0371) 5550", "", 0, "(0371) 5550"},
		{"phone with 0", phone + "E;M;2020-01-01;0371 5550\n", `{"fill_phone":true}`, "none", "none", "", 0, "0371 5550"},
		{"phone with bracket and 0", phone + "E;M;2020-01-01;(0371) 5550\n", `{"fill_phone":true}`, "none", "none", "", 0, "(0371) 5550"},
		{"phone with +", phone + "E;M;2020-01-01;+49 371 5550\n", `{"fill_phone":true}`, "none", "none", "", 0, "+49 371 5550"},
		{"phone with 49", phone + "E;M;2020-01-01;493715550\n", `{"fill_phone":true}`, "none", "none", "", 1, "493715550"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable()
			f := with(tt.file, tt.options)
			p := e.full(f)
			if question(p.Questions.PostalCode) != tt.postal || question(p.Questions.Phone) != tt.phone || rowErrors(p) != tt.errs || len(p.CheckPhones) != tt.check {
				t.Fatalf("postal %s, phone %s, errors %s, check %v", question(p.Questions.PostalCode), question(p.Questions.Phone), rowErrors(p), p.CheckPhones)
			}
			rec := e.importFile(f)
			if tt.errs != "" {
				if rec.Code != 422 || e.contacts() != "" {
					t.Fatalf("import: %d %s", rec.Code, rec.Body)
				}
				return
			}
			lines := strings.Split(e.contacts(), "\n")
			last := lines[len(lines)-1]
			if rec.Code != 200 || !strings.Contains(last+" ", "="+tt.want+" ") {
				t.Fatalf("import: %d %s, register %s", rec.Code, rec.Body, last)
			}
		})
	}

	// The country counts while its field is turned off.
	e := newEnv(t)
	e.enable(FieldPostalCode)
	if p := e.full(form{file: postal + "E;M;2020-01-01;1010;Österreich\n"}); p.Questions.PostalCode != nil || p.New != 1 || p.WithoutContacts != 1 {
		t.Fatalf("country turned off: %+v", p)
	}
}

// Membership numbers of number cells raise one hint, those of text cells
// none (acceptance 8).
func TestNumberHint(t *testing.T) {
	e := newEnv(t)
	e.enable(FieldMemberNumber)
	head := xlsxRow("Vorname", "Nachname", "Eintritt", "Mitgliedsnummer")
	text := xlsxFile(t, sheet{"M", head + xlsxRow("Erika", "Muster", "2020-01-01", "007")})
	if p := e.full(form{file: text}); p.NumberHint || p.New != 1 {
		t.Fatalf("text cell: %+v", p)
	}
	e.run(form{file: text}, 1, 0, 0)
	numbers := xlsxFile(t, sheet{"M", head + xlsxRow("Max", "Muster", "2020-01-01", num("8")) + xlsxRow("Ida", "Muster", "2020-01-01", num("9"))})
	if p := e.full(form{file: numbers}); !p.NumberHint || p.New != 2 {
		t.Fatalf("number cells: %+v", p)
	}
	e.run(form{file: numbers}, 2, 0, 0)
	if got := e.contacts(); got != "Erika 2020-01-01 member_number=007\nIda 2020-01-01 member_number=9\nMax 2020-01-01 member_number=8" {
		t.Fatalf("register: %s", got)
	}
}

// A person of the register without the id in the file gets no contact
// data, and the row raises neither question nor error about it
// (acceptance 9, 10, 11).
func TestKnownPersonWithoutID(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldMemberNumber: "A-1"})
	file := "Vorname;Nachname;Eintritt;Mitgliedsnummer;PLZ;Telefon;E-Mail\nErika;Muster;2020-01-01;B-2;1067;371;falsch\nerika;Muster;2021-01-01;C-3;;;\n"
	p := e.full(form{file: file})
	if p.Existing != 1 || p.New != 1 || p.Invalid != 0 || p.WithoutContacts != 1 || p.Questions != (Questions{}) {
		t.Fatalf("preview: %+v", p)
	}
	if fmt.Sprintf("%+v", p.NameWarnings) != "[{Line:3 Name:erika Muster JoinedOn:2021-01-01 RegisterJoinedOn:2020-01-01}]" {
		t.Fatalf("name warnings: %+v", p.NameWarnings)
	}
	e.run(form{file: file}, 1, 0, 1)
	if got := e.contacts(); got != "Erika 2020-01-01 member_number=A-1\nerika 2021-01-01 member_number=C-3" {
		t.Fatalf("register: %s", got)
	}
	// The membership number alone names nobody.
	other := "Vorname;Nachname;Eintritt;Mitgliedsnummer;Ort\nErika;Neumann;2020-01-01;A-1;Görlitz\n"
	if p := e.full(form{file: other}); p.Updated != 0 || rowErrors(p) != "2 member_number taken" {
		t.Fatalf("number of a member: %+v", p)
	}
}

// The export with added data changes exactly those members; empty cells
// change nothing (acceptance 11).
func TestContactsOfRecognized(t *testing.T) {
	e := newEnv(t)
	e.enable()
	erika := e.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldEmail: "alt@example.org", FieldCity: "Görlitz", FieldPhone: "371 5550", FieldPostalCode: "1010", FieldCountry: "AT"})
	max := e.add("Max", "Muster", "2020-01-01", year(1)+"-06-30")
	file := "id;Vorname;Nachname;Eintritt;Austritt;E-Mail;Ort;Telefon;PLZ\n" +
		erika.ID + ";;;;;neu@example.org;;371 5550;1020\n" + // the country of the register counts
		max.ID + ";Max;Muster;2020-01-01;;;;;\n"
	p := e.full(form{file: file})
	if p.Updated != 1 || p.Unchanged != 1 || p.Questions != (Questions{}) || fmt.Sprint(p.Changes) != "[{2 email alt@example.org neu@example.org} {2 postal_code 1010 1020}]" {
		t.Fatalf("preview: %+v", p)
	}
	e.run(form{file: file}, 0, 1, 1)
	if got := e.contacts(); got != "Erika 2020-01-01 email=neu@example.org phone=371 5550 postal_code=1020 city=Görlitz country=AT\nMax 2020-01-01" {
		t.Fatalf("register: %s", got)
	}
	if got := e.register()[1]; !strings.Contains(got, year(1)+"-06-30") {
		t.Fatalf("leaving date erased: %s", got)
	}
	up := e.entries(members.ActionUpdate)
	if d := up[len(up)-1].Details["fields"]; d != "email,postal_code" {
		t.Fatalf("member.update fields: %s", d)
	}

	// The register changed after the preview: the values of the preview no
	// longer hold.
	digest := e.preview(form{file: file}).Digest
	if _, err := e.members.Update(context.Background(), by, erika.ID, members.Changes{Optional: map[string]string{FieldEmail: "x@example.org"}}); err != nil {
		t.Fatal(err)
	}
	if rec := e.post(importPath, form{file: file, digest: digest}); rec.Code != http.StatusConflict {
		t.Fatalf("register changed: %d %s", rec.Code, rec.Body)
	}
}

// A number twice after all changes is an error of the row without the
// name of the other person; two members can swap (acceptance 13).
func TestMemberNumbers(t *testing.T) {
	for _, tt := range []struct {
		name string
		rows []string
		errs string
	}{
		{"twice in the file", []string{";Ida;Beispiel;2020-01-01;C-3", ";Eva;Beispiel;2020-01-01;c-3"}, "2 member_number duplicate_in_file, 3 member_number duplicate_in_file"},
		{"in the register", []string{";Ida;Beispiel;2020-01-01;a-1"}, "2 member_number taken"},
		{"of another member", []string{"{erika};;;;b-2"}, "2 member_number taken"},
		{"swap", []string{"{erika};;;;B-2", "{max};;;;A-1"}, ""},
		{"free after the change", []string{"{erika};;;;D-4", ";Ida;Beispiel;2020-01-01;A-1"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable()
			file := "id;Vorname;Nachname;Eintritt;Mitgliedsnummer\n" + strings.Join(tt.rows, "\n") + "\n"
			file = strings.ReplaceAll(file, "{erika}", e.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldMemberNumber: "A-1"}).ID)
			file = strings.ReplaceAll(file, "{max}", e.addWith("Max", "Muster", "2020-01-01", map[string]string{FieldMemberNumber: "B-2"}).ID)
			if got := rowErrors(e.full(form{file: file})); got != tt.errs {
				t.Fatalf("errors: %s, want %s", got, tt.errs)
			}
			before := e.snapshot()
			rec := e.importFile(form{file: file})
			if tt.errs == "" {
				if rec.Code != 200 {
					t.Fatalf("import: %d %s", rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != 422 || e.snapshot() != before {
				t.Fatalf("import: %d %s", rec.Code, rec.Body)
			}
		})
	}

	// Given to somebody else after the preview: 422, no 500.
	e := newEnv(t)
	e.enable()
	file := "Vorname;Nachname;Eintritt;Mitgliedsnummer\nIda;Beispiel;2020-01-01;C-3\n"
	digest := e.preview(form{file: file}).Digest
	e.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldMemberNumber: "c-3"})
	if rec := e.post(importPath, form{file: file, digest: digest}); rec.Code != 422 || strings.Contains(rec.Body.String(), "Erika") {
		t.Fatalf("taken after the preview: %d %s", rec.Code, rec.Body)
	}
}

func TestCombinedAddress(t *testing.T) {
	for v, want := range map[string]bool{
		"Musterweg 1, 09111 Chemnitz": true, "09111 Chemnitz": true, "Gasse 2 1010 Wien": true,
		"Musterweg 1": false, "Straße des 17. Juni 135": false, "Weg 1001 a": false, "Chemnitz": false,
	} {
		if got := combinedAddress.MatchString(v); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
	e := newEnv(t)
	e.enable()
	file := "Vorname;Nachname;Eintritt;Anschrift\nErika;Muster;2020-01-01;Musterweg 1, 09111 Chemnitz\n"
	if p := e.full(form{file: file}); p.CombinedAddress != 1 || p.New != 1 {
		t.Fatalf("preview: %+v", p)
	}
	e.run(form{file: file}, 1, 0, 0)
	if got := e.contacts(); got != "Erika 2020-01-01 street=Musterweg 1, 09111 Chemnitz" {
		t.Fatalf("register: %s", got)
	}
}

// An email of up to 254 characters fits, other cells take MaxCell.
func TestContactCellLimits(t *testing.T) {
	e := newEnv(t)
	e.enable()
	label := strings.Repeat("a", 60)
	mail := "erika@" + strings.Join([]string{label, label, label, label[:44]}, ".") + ".de"
	if len(mail) <= MaxCell || len(mail) > maxEmailCell {
		t.Fatalf("address of %d characters", len(mail))
	}
	file := "Vorname;Nachname;Eintritt;E-Mail;Ort\nErika;Muster;2020-01-01;" + mail + ";\nMax;Muster;2020-01-01;" + strings.Repeat("a", 255) + ";" + strings.Repeat("a", 201) + "\n"
	if p := e.full(form{file: file}); p.New != 1 || rowErrors(p) != "3 email cell_too_long, 3 city cell_too_long" {
		t.Fatalf("preview: %+v", p)
	}
}

// Each list holds at most MaxListed rows; open duplicates come first, so
// a long list can be solved.
func TestListsAreCut(t *testing.T) {
	e := newEnv(t)
	e.enable()
	var rows, numbers strings.Builder
	answers := map[string]RowAnswer{}
	for i := range MaxListed {
		fmt.Fprintf(&rows, "A%d;Muster;\nA%d;Muster;\n", i, i)
		fmt.Fprintf(&numbers, "B%d;Muster;2020-01-01;49371%d\n", i, i)
		if i < MaxListed-1 {
			answers[fmt.Sprint(2*i+3)] = RowAnswer{Omit: true}
		}
	}
	file := "Vorname;Nachname;Eintritt\n" + rows.String()
	if p := e.full(with(file, `{"joined_on":"2020-01-01"}`)); len(p.Duplicates) != MaxListed || !p.DuplicatesTruncated {
		t.Fatalf("%d duplicates, %v", len(p.Duplicates), p.DuplicatesTruncated)
	}
	options, _ := json.Marshal(Answers{JoinedOn: "2020-01-01", Rows: answers})
	p := e.full(with(file, string(options)))
	if n := len(slices.DeleteFunc(p.Duplicates, func(d DuplicateRow) bool { return !d.Open })); n != 2 || p.Omitted != MaxListed-1 {
		t.Fatalf("%d open listed, %d omitted", n, p.Omitted)
	}
	p = e.full(form{file: "Vorname;Nachname;Eintritt;Telefon\n" + numbers.String() + "C;Muster;2020-01-01;493711\n"})
	if len(p.CheckPhones) != MaxListed || !p.CheckPhonesTruncated {
		t.Fatalf("%d phones, %v", len(p.CheckPhones), p.CheckPhonesTruncated)
	}
}

// An error in one row changes nothing; other answers than those of the
// preview are 409 (acceptance 19).
func TestOptionsInDigest(t *testing.T) {
	e := newEnv(t)
	e.enable()
	file := "Vorname;Nachname;Eintritt;Telefon;PLZ\nErika;Muster;;371;\nErika;Muster;;;\nMax;Muster;2020-01-01;;12345678901234567890\n"
	base := `{"joined_on":"2020-01-01","rows":{"3":{"omit":true}}}`
	before := e.snapshot()
	if rec := e.importFile(with(file, base)); rec.Code != 422 || e.snapshot() != before {
		t.Fatalf("with an error: %d %s", rec.Code, rec.Body)
	}
	digest := e.preview(with(file, base)).Digest
	for _, o := range []string{
		`{"joined_on":"2020-01-02","rows":{"3":{"omit":true}}}`, `{"joined_on":"2020-01-01","rows":{"2":{"omit":true}}}`,
		`{"joined_on":"2020-01-01","rows":{"3":{"joined_on":"2021-01-01"}}}`, `{"joined_on":"2020-01-01","rows":{"3":{"omit":true}},"fill_phone":true}`, `{"joined_on":"2020-01-01"}`, "",
	} {
		f := with(file, o)
		f.digest = digest
		if rec := e.post(importPath, f); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" {
			t.Errorf("%s: %d %s", o, rec.Code, rec.Body)
		}
	}
	// A member with the name and date of a row, added since: the row would
	// be skipped and its contact data lost.
	one := form{file: "Vorname;Nachname;Eintritt;Ort\nIda;Muster;2020-01-01;Görlitz\n"}
	one.digest = e.preview(one).Digest
	e.add("Ida", "Muster", "2020-01-01", "")
	if rec := e.post(importPath, one); rec.Code != http.StatusConflict {
		t.Errorf("member added: %d %s", rec.Code, rec.Body)
	}

	// One with the same name and another date: the preview would warn, and
	// the import would add the person a second time.
	named := form{file: "Vorname;Nachname;Eintritt\nEva;Muster;2020-01-01\n"}
	named.digest = e.preview(named).Digest
	e.add("Eva", "Muster", "2019-01-01", "")
	before = e.snapshot()
	if rec := e.post(importPath, named); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" || e.snapshot() != before {
		t.Errorf("same name added: %d %s", rec.Code, rec.Body)
	}
	// The person who saw the warning may import.
	e.run(named, 1, 0, 0)
}

// The names count in the digest beyond the rows a preview lists.
func TestNameWarningsInDigestBeyondList(t *testing.T) {
	e := newEnv(t)
	e.add("Erika", "Muster", "2019-01-01", "")
	var rows strings.Builder
	for i := range MaxListed {
		fmt.Fprintf(&rows, "Erika;Muster;%s\n", time.Date(2020, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
	}
	f := form{file: "Vorname;Nachname;Eintritt\n" + rows.String() + "Eva;Muster;2020-01-01\n"}
	p := e.full(f)
	if len(p.NameWarnings) != MaxListed || p.NameWarningsTruncated {
		t.Fatalf("%d warnings, %v", len(p.NameWarnings), p.NameWarningsTruncated)
	}
	f.digest = p.Digest
	e.add("Eva", "Muster", "2018-01-01", "")
	if rec := e.post(importPath, f); rec.Code != http.StatusConflict {
		t.Fatalf("beyond the list: %d %s", rec.Code, rec.Body)
	}
}

// Many people of one name in the register and in the file: the preview
// takes no more memory than with different names, and every one of them
// still counts in the digest.
func TestNameWarningsManyNamesakes(t *testing.T) {
	const n = 3000
	e := newEnv(t)
	file := func(from int, name func(i int) string) form {
		var rows strings.Builder
		for i := range n {
			fmt.Fprintf(&rows, "%s;Muster;%s\n", name(i), time.Date(from, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
		}
		return form{file: "Vorname;Nachname;Eintritt\n" + rows.String()}
	}
	same := func(int) string { return "Erika" }
	letters := func(i int) string {
		return "Erika" + string([]byte{'a' + byte(i/676), 'a' + byte(i/26%26), 'a' + byte(i%26)})
	}
	e.run(file(1980, same), n, 0, 0)

	allocated := func(f form) (Preview, uint64) {
		t.Helper()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		p := e.full(f)
		runtime.ReadMemStats(&after)
		return p, after.TotalAlloc - before.TotalAlloc
	}
	_, plain := allocated(file(2000, letters))
	f := file(2000, same)
	p, many := allocated(f)
	if p.New != n || len(p.NameWarnings) != MaxListed || !p.NameWarningsTruncated || p.NameWarnings[0].RegisterJoinedOn != "1980-01-01" {
		t.Fatalf("%d new, %d warnings, %v", p.New, len(p.NameWarnings), p.NameWarningsTruncated)
	}
	// All dates for every row would be n*n*13 bytes, over 100 MiB.
	if many > 2*plain+10<<20 {
		t.Fatalf("%d MiB allocated, %d MiB with different names", many>>20, plain>>20)
	}

	f.digest = p.Digest
	e.add("Erika", "Muster", "1995-05-05", "")
	if rec := e.post(importPath, f); rec.Code != http.StatusConflict {
		t.Fatalf("one more of the name: %d %s", rec.Code, rec.Body)
	}
}

// Nothing of the contact data or the answers is in logs or the audit log.
func TestContactsNotLogged(t *testing.T) {
	e := newEnv(t)
	e.enable()
	file := "Vorname;Nachname;Eintritt;E-Mail;Telefon;PLZ;Ort\nQuirin;Zwetschge;;quirin@example.org;3715550;1067;Dippoldiswalde\nQuirin;Zwetschge;;;;;\n"
	e.run(with(file, `{"joined_on":"2020-03-04","fill_postal":true,"fill_phone":true,"rows":{"3":{"joined_on":"2021-05-06"}}}`), 2, 0, 0)
	recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	all := e.logs.String() + fmt.Sprintf("%+v", recs)
	for _, v := range []string{"Quirin", "Zwetschge", "example.org", "5550", "1067", "Dippoldis", "2020-03-04", "2021-05-06"} {
		if strings.Contains(all, v) {
			t.Errorf("logged: %s", v)
		}
	}
}
