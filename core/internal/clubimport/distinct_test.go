package clubimport

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/clubexport"
	"vereinos.org/vereinos/core/internal/members"
)

// names2 are two people with the same name and joining date.
const names2 = "Vorname;Nachname;Eintritt\nMax;Muster;2019-05-01\nmax;MUSTER;2019-05-01\n"

// Rows with the same name and joining date are different people if every
// one of them that stays says so; they keep their date.
func TestDistinct(t *testing.T) {
	shared := "Vorname;Nachname;Eintritt\nMax;Muster;\nMax;Muster;\n"
	three := names2 + "Max;Muster;2019-05-01\n"
	for _, tt := range []struct {
		name, file, options string
		errs, register      string
	}{
		{"no answer", names2, `{}`, "3  duplicate_in_file", ""},
		{"both", names2, `{"rows":{"2":{"distinct":true},"3":{"distinct":true}}}`, "", "Max 2019-05-01\nmax 2019-05-01"},
		{"only the first", names2, `{"rows":{"2":{"distinct":true}}}`, "3  duplicate_in_file", ""},
		{"only the second", names2, `{"rows":{"3":{"distinct":true}}}`, "3  duplicate_in_file", ""},
		{"common date, no answer", shared, `{"joined_on":"2020-01-01"}`, "3  duplicate_in_file", ""},
		{"common date", shared, `{"joined_on":"2020-01-01","rows":{"2":{"distinct":true},"3":{"distinct":true}}}`, "", "Max 2020-01-01\nMax 2020-01-01"},
		{"common date, one of them", shared, `{"joined_on":"2020-01-01","rows":{"3":{"distinct":true}}}`, "3  duplicate_in_file", ""},
		{"own dates", shared, `{"joined_on":"2020-01-01","rows":{"2":{"distinct":true,"joined_on":"2021-01-01"},"3":{"distinct":true,"joined_on":"2021-01-01"}}}`, "", "Max 2021-01-01\nMax 2021-01-01"},
		{"three, one left out", three, `{"rows":{"2":{"distinct":true},"3":{"omit":true},"4":{"distinct":true}}}`, "", "Max 2019-05-01\nMax 2019-05-01"},
		{"three, one without an answer", three, `{"rows":{"2":{"distinct":true},"4":{"distinct":true}}}`, "3  duplicate_in_file, 4  duplicate_in_file", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			f := with(tt.file, tt.options)
			p := e.full(f)
			if got := rowErrors(p); got != tt.errs {
				t.Fatalf("errors %q, want %q", got, tt.errs)
			}
			open := slices.ContainsFunc(p.Duplicates, func(d DuplicateRow) bool { return d.Open })
			if open != (tt.errs != "") {
				t.Fatalf("duplicates: %s", duplicates(p))
			}
			if tt.errs != "" {
				if rec := e.importFile(f); rec.Code != 422 || errorCode(t, rec) != "invalid_rows" {
					t.Fatalf("import: %d %s", rec.Code, rec.Body)
				}
			} else {
				e.run(f, 2, 0, 0)
			}
			// Same name and date: the ids decide the order.
			lines := strings.Split(e.contacts(), "\n")
			slices.Sort(lines)
			if got := strings.Join(lines, "\n"); got != tt.register {
				t.Fatalf("register:\n%s\nwant\n%s", got, tt.register)
			}
		})
	}
}

func TestDistinctRefused(t *testing.T) {
	e := newEnv(t)
	id := e.add("Ida", "Muster", "2019-05-01", "").ID
	file := "id;Vorname;Nachname;Eintritt\n;Max;Muster;2019-05-01\n;Max;Muster;2019-05-01\n;Paul;Muster;2019-05-01\n" + id + ";Ida;Muster;2019-05-01\n"
	for name, options := range map[string]string{
		"with omit":      `{"rows":{"2":{"distinct":true,"omit":true}}}`,
		"no duplicate":   `{"rows":{"4":{"distinct":true}}}`,
		"known id":       `{"rows":{"5":{"distinct":true}}}`,
		"false":          `{"rows":{"2":{"distinct":false}}}`,
		"date of a file": `{"rows":{"2":{"distinct":true,"joined_on":"2021-01-01"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			for _, path := range []string{previewPath, importPath} {
				if rec := e.post(path, with(file, options)); rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != `{"error":"invalid","fields":{"options":"invalid"}}` {
					t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
				}
			}
		})
	}
}

// A row that lacks the answer is listed although the list is cut.
func TestDistinctMissingRowIsListed(t *testing.T) {
	e := newEnv(t)
	file := "Vorname;Nachname;Eintritt\n" + strings.Repeat("Max;Muster;2020-01-01\n", MaxListed+2)
	var answers []string
	for i := range MaxListed {
		answers = append(answers, fmt.Sprintf(`"%d":{"distinct":true}`, i+2))
	}
	p := e.full(with(file, `{"rows":{`+strings.Join(answers, ",")+`}}`))
	last := p.Duplicates[len(p.Duplicates)-1]
	if len(p.Duplicates) != MaxListed || last.Line != MaxListed+3 || p.Duplicates[MaxListed-2].Line != MaxListed+2 || !last.Open {
		t.Fatalf("%d rows, last %+v", len(p.Duplicates), last)
	}
}

// Two people of the same name and date, exported with their id and read in
// again: nothing changes and nothing is asked. A change hits one of them.
func TestDistinctRoundTrip(t *testing.T) {
	e := newEnv(t)
	e.enable()
	file := "Vorname;Nachname;Eintritt;E-Mail\nMax;Muster;2019-05-01;senior@example.org\nMax;Muster;2019-05-01;junior@example.org\n"
	e.run(with(file, `{"rows":{"2":{"distinct":true},"3":{"distinct":true}}}`), 2, 0, 0)
	before := e.updatedAt()
	for _, format := range []string{"csv&sep=%3B", "csv&sep=%3B&lang=de", "xlsx", "xlsx&lang=de"} {
		t.Run(format, func(t *testing.T) {
			f := form{file: e.export(format)}
			p := e.full(f)
			if p.New != 0 || p.Updated != 0 || p.Unchanged != 2 || p.Invalid != 0 || p.Questions != (Questions{}) || len(p.Duplicates) != 0 || p.ConfirmNames != 0 {
				t.Fatalf("preview: %+v", p)
			}
			e.run(f, 0, 0, 2)
			if got := e.updatedAt(); !maps.Equal(got, before) {
				t.Fatalf("updated_at %v, want %v", got, before)
			}
		})
	}
	csv := e.export("csv&sep=%3B&lang=de")
	if !strings.HasPrefix(csv, "\ufeffVorname;Nachname;Eintritt;Austritt;Status;") || !strings.Contains(csv, ";VereinOS-Kennung") {
		t.Fatalf("header: %.120s", csv)
	}
	f := form{file: strings.Replace(csv, "junior@example.org", "max@example.org", 1)}
	if p := e.full(f); p.Updated != 1 || p.Unchanged != 1 || p.Invalid != 0 {
		t.Fatalf("one change: %+v", p)
	}
	e.run(f, 0, 1, 1)
	got := strings.Split(e.contacts(), "\n")
	slices.Sort(got)
	if want := "Max 2019-05-01 email=max@example.org\nMax 2019-05-01 email=senior@example.org"; strings.Join(got, "\n") != want {
		t.Fatalf("register: %s", got)
	}
}

// The same file again without ids: the question comes again; as different
// people both are there already, with a department only if both are in it.
func TestDistinctAgainWithoutID(t *testing.T) {
	const both = `{"rows":{"2":{"distinct":true},"3":{"distinct":true}}}`
	e := newEnv(t)
	e.structure()
	e.run(with(names2, both), 2, 0, 0)
	before := e.snapshot()
	if p := e.full(form{file: names2}); rowErrors(p) != "3  duplicate_in_file" {
		t.Fatalf("no answer: %+v", p)
	}
	if p := e.full(with(names2, both)); p.New != 0 || p.Existing != 2 || p.Invalid != 0 {
		t.Fatalf("different people: %+v", p)
	}

	gym := "Vorname;Nachname;Eintritt;Abteilung\nMax;Muster;2019-05-01;Turnen\nMax;Muster;2019-05-01;Turnen\n"
	if p := e.full(with(gym, both)); rowErrors(p) != "2 department ambiguous_member, 3 department ambiguous_member" {
		t.Fatalf("not in the department: %+v", p)
	}
	if e.snapshot() != before {
		t.Fatal("a preview changed something")
	}
	e.run(with(names2, both), 0, 0, 2)

	e = newEnv(t)
	e.structure()
	if rec := e.importFile(with(gym, both)); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"created":2,"updated":0,"skipped":0,"departments":2`) {
		t.Fatalf("with a department: %d %s", rec.Code, rec.Body)
	}
	all, err := e.members.List(context.Background(), members.ListOptions{Status: members.StatusAll})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if got := e.memberships(m.ID); len(got) != 1 {
			t.Fatalf("memberships %v", got)
		}
	}
	if p := e.full(with(gym, both)); p.Existing != 2 || p.Invalid != 0 || p.Departments != 0 {
		t.Fatalf("both in the department: %+v", p)
	}
	e.run(with(gym, both), 0, 0, 2)
	if got := e.memberships(all[0].ID); len(got) != 1 {
		t.Fatalf("memberships %v", got)
	}
}

// One of two people is in the register: the import does not guess which.
func TestNamesakeInRegister(t *testing.T) {
	e := newEnv(t)
	e.add("Max", "Muster", "2019-05-01", "")
	e.add("Max", "Muster", "2018-01-01", "")
	before := e.snapshot()
	f := with(names2, `{"rows":{"2":{"distinct":true},"3":{"distinct":true}}}`)
	p := e.full(f)
	if rowErrors(p) != "2  namesake_in_register, 3  namesake_in_register" || len(p.NameWarnings) != 0 || p.NameMatches != 0 {
		t.Fatalf("preview: %+v", p)
	}
	if rec := e.importFile(f); rec.Code != 422 || errorCode(t, rec) != "invalid_rows" || e.snapshot() != before {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	// Leaving one out solves it: the other is there already.
	e.run(with(names2, `{"rows":{"3":{"omit":true}}}`), 0, 0, 1)
}

func TestConfirmNames(t *testing.T) {
	for _, tt := range []struct{ matches, created, want int }{
		{0, 0, 0}, {0, 3, 0}, {1, 1, 0}, {2, 4, 2}, {2, 5, 0}, {4, 9, 0}, {4, 8, 4}, {5, 1000, 5}, {150, 150, 150},
	} {
		if got := confirmNames(tt.matches, tt.created); got != tt.want {
			t.Errorf("confirmNames(%d, %d) = %d, want %d", tt.matches, tt.created, got, tt.want)
		}
	}
}

// Many new rows with names of the register: the import wants their exact
// number, also beyond the listed ones, and changes nothing without it.
func TestImportConfirmsNames(t *testing.T) {
	const n = 150
	e := newEnv(t)
	var old, moved strings.Builder
	for i := range n {
		fmt.Fprintf(&old, "A%d;Muster;2019-01-01\n", i)
		fmt.Fprintf(&moved, "A%d;Muster;2020-01-01\n", i)
	}
	head := "Vorname;Nachname;Eintritt\n"
	e.run(form{file: head + old.String()}, n, 0, 0)
	before, audits := e.snapshot(), len(e.entries(ActionMembers))

	// Rows that are skipped do not count.
	if p := e.full(form{file: head + old.String()}); p.NameMatches != 0 || p.ConfirmNames != 0 {
		t.Fatalf("known rows: %+v", p)
	}
	f := form{file: head + moved.String()}
	p := e.full(f)
	if p.New != n || p.NameMatches != n || p.ConfirmNames != n || len(p.NameWarnings) != MaxListed {
		t.Fatalf("preview: %d new, %d matches, confirm %d, %d listed", p.New, p.NameMatches, p.ConfirmNames, len(p.NameWarnings))
	}
	f.digest = p.Digest
	for _, v := range []string{"", "0", "149", "151"} {
		g := f
		if v != "" {
			g.extra = map[string]string{"confirm_names": v}
		}
		if rec := e.post(importPath, g); rec.Code != 422 || errorCode(t, rec) != "names_unconfirmed" {
			t.Fatalf("%q: %d %s", v, rec.Code, rec.Body)
		}
	}
	for _, v := range []string{"x", "-1", "1.5"} {
		g := f
		g.extra = map[string]string{"confirm_names": v}
		if rec := e.post(importPath, g); rec.Code != 400 {
			t.Fatalf("%q: %d %s", v, rec.Code, rec.Body)
		}
	}
	// The digest goes first.
	g := f
	g.digest = strings.Repeat("0", 64)
	if rec := e.post(importPath, g); rec.Code != 409 {
		t.Fatalf("other digest: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before || len(e.entries(ActionMembers)) != audits {
		t.Fatal("a refused import changed something")
	}
	f.extra = map[string]string{"confirm_names": "150"}
	if rec := e.post(importPath, f); rec.Code != 200 {
		t.Fatalf("confirmed: %d %s", rec.Code, rec.Body)
	}
	// The preview does not know the field.
	if rec := e.post(previewPath, f); rec.Code != 400 {
		t.Fatalf("preview with confirm_names: %d", rec.Code)
	}
}

// Every header of the export, German or the key, is suggested for its
// field.
func TestExportHeadersAreSuggested(t *testing.T) {
	kind, _ := clubexport.KindOf(clubexport.KindMembers)
	for lang, name := range map[string]func(string) string{
		"key": func(c string) string { return c },
		"de":  func(c string) string { return kind.Headers["de"][c] },
	} {
		var header []string
		for _, c := range kind.Columns {
			if name(c) == "" {
				t.Fatalf("%s: no header for %s", lang, c)
			}
			header = append(header, name(c))
		}
		got := Suggest(MemberTargets, header)
		for _, c := range kind.Columns {
			if c != "departments" && c != "groups" && got[c] != name(c) {
				t.Errorf("%s: %s is %q, want %q", lang, c, got[c], name(c))
			}
		}
	}
	if got := Suggest(MemberTargets, []string{"Kennung"}); len(got) != 0 {
		t.Errorf("Kennung alone: %v", got)
	}
}
