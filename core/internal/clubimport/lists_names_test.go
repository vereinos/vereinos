package clubimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/xlsx"
	"vereinos.org/vereinos/sdk/vostable"
)

const partsMapping = `{"chip":"Chip","holder.number":"Nr","holder.given_name":"V","holder.family_name":"N"}`

// Given and family name in two columns find the member; the module gets the
// very same request as with the whole name in one.
func TestListNameParts(t *testing.T) {
	e := newListEnv(t)
	e.erika()
	whole := e.check(dogsPath, `{"chip":"Chip","holder.name":"Halter"}`, "Chip;Halter\n111;Erika Muster\n")
	parts := e.check(dogsPath, `{"chip":"Chip","holder.given_name":"V","holder.family_name":"N"}`, "Chip;V;N\n111; erika ;MUSTER\n")
	if !whole.Checked || !parts.Checked || parts.Digest == "" || parts.Sample[0].Members["holder"] != "Erika Muster" {
		t.Fatalf("whole %+v\nparts %+v", whole, parts)
	}
	a, _ := json.Marshal(e.mod.checks[0])
	b, _ := json.Marshal(e.mod.checks[1])
	if string(a) != string(b) {
		t.Fatalf("requests differ:\n%s\n%s", a, b)
	}
}

func TestListNamePartsRows(t *testing.T) {
	e := newListEnv(t)
	erika := e.erika()
	e.add("Anna", "Doppelt", "2020-01-01", "")
	e.add("Anna", "Doppelt", "2021-01-01", "")
	anna := e.add("Anna Maria", "Schmidt", "2020-01-01", "")
	for _, tc := range []struct{ name, number, given, family, member, errs, warnings string }{
		{"number alone", "A-1", "", "", erika.ID, "", ""},
		{"number before name", "A-1", "Anna", "Doppelt", erika.ID, "", "2 holder name_differs"},
		{"number and half a name", "A-1", "Anna", "", erika.ID, "", ""},
		{"unknown number, fitting name", "B-1", "Erika", "Muster", "", "2 holder.number member_not_found", ""},
		{"family name empty", "", "Erika", "", "", "2 holder.family_name required", ""},
		{"given name empty", "", "", "Muster", "", "2 holder.given_name required", ""},
		{"nothing", "", "", "", "", "2 holder required", ""},
		{"two of the name", "", "Anna", "Doppelt", "", "2 holder member_ambiguous", ""},
		{"two given names", "", "Anna Maria", "Schmidt", anna.ID, "", ""},
		{"split elsewhere", "", "Anna", "Maria Schmidt", "", "2 holder member_not_found", ""},
		{"swapped", "", "Muster", "Erika", "", "2 holder member_not_found", ""},
	} {
		n := len(e.mod.checks)
		p := e.check(dogsPath, partsMapping, fmt.Sprintf("Chip;Nr;V;N\n111;%s;%s;%s\n", tc.number, tc.given, tc.family))
		if listErrors(p.Errors) != tc.errs || listErrors(p.Warnings) != tc.warnings {
			t.Errorf("%s: errors %q, warnings %q", tc.name, listErrors(p.Errors), listErrors(p.Warnings))
			continue
		}
		if tc.member == "" {
			if len(e.mod.checks) != n {
				t.Errorf("%s: the module was asked", tc.name)
			}
		} else if got := *e.mod.checks[n].Request.Rows[0].Cells[1]; got != "pseudonym-hunde-"+tc.member {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
}

// Whoever reads only a department gets the same answer for a member
// elsewhere as for nobody.
func TestListNamePartsInScope(t *testing.T) {
	e := newListEnv(t)
	d, err := e.depts.Create(t.Context(), by, departments.NewDepartment{Name: "Turnen"})
	if err != nil {
		t.Fatal(err)
	}
	e.add("Max", "Muster", "2020-01-01", "")
	e.rights.scopes[admin] = access.Scope{Departments: []string{d.ID}}
	const m = `{"chip":"Chip","holder.given_name":"V","holder.family_name":"N"}`
	elsewhere, nobody := e.check(dogsPath, m, "Chip;V;N\n1;Max;Muster\n"), e.check(dogsPath, m, "Chip;V;N\n1;Eva;Muster\n")
	if listErrors(elsewhere.Errors) != "2 holder member_not_found" || listErrors(elsewhere.Errors) != listErrors(nobody.Errors) || elsewhere.Failed != nobody.Failed || e.mod.calls() != 0 {
		t.Fatalf("elsewhere %+v\nnobody %+v", elsewhere, nobody)
	}
}

func TestListNamePartsMapping(t *testing.T) {
	e := newListEnv(t)
	optional := dogsKind()
	optional.Fields[1].Required = false
	const csv = "Chip;Halter;V;N\n111;;Erika;Muster\n"
	for _, tc := range []struct {
		name, mapping string
		required      bool
		missing       []string
	}{
		{"given name only", `{"chip":"Chip","holder.given_name":"V"}`, true, []string{"holder.family_name"}},
		{"family name only", `{"chip":"Chip","holder.family_name":"N"}`, true, []string{"holder.given_name"}},
		{"family name only, optional", `{"chip":"Chip","holder.family_name":"N"}`, false, []string{"holder.given_name"}},
		{"nothing", `{"chip":"Chip"}`, true, []string{"holder"}},
	} {
		kind := dogsKind()
		if !tc.required {
			kind = optional
		}
		e.setKinds(kind, stockKind())
		if p := e.check(dogsPath, tc.mapping, csv); p.Checked || !slices.Equal(p.Missing, tc.missing) {
			t.Errorf("%s: missing %v", tc.name, p.Missing)
		}
	}
	for _, both := range []string{`{"chip":"Chip","holder.name":"Halter","holder.given_name":"V","holder.family_name":"N"}`, `{"chip":"Chip","holder.name":"Halter","holder.family_name":"N"}`} {
		for _, path := range []string{dogsPath + "/preview", dogsPath} {
			rec := e.post(path, form{file: csv, mapping: both, digest: strings.Repeat("0", 64), extra: map[string]string{"state": "state-0123456789"}})
			if strings.HasSuffix(path, "/preview") {
				rec = e.post(path, form{file: csv, mapping: both})
			}
			e.wantStatus(rec, 400, "invalid")
		}
	}
	if e.mod.calls() != 0 {
		t.Fatalf("%d requests", e.mod.calls())
	}
}

// field is a field of a list for the suggestion.
func field(key, typ, name string, headers ...string) manifest.ImportField {
	return manifest.ImportField{Key: key, Type: typ, Name: map[string]string{"de": name, "en": name + " (en)"}, Headers: headers}
}

func TestSuggestList(t *testing.T) {
	holder := field("holder", manifest.ImportMember, "Halter", "Besitzer")
	holder.NumberHeaders = []string{"MNr"}
	dog := field("dog", manifest.ImportText, "Hund")
	named := field("dog", manifest.ImportText, "Hund", "Name")
	handler := field("handler", manifest.ImportMember, "Führer")
	whole := field("holder", manifest.ImportMember, "Halter", "Name")
	for _, tc := range []struct {
		name    string
		fields  []manifest.ImportField
		header  string
		numbers bool
		want    Mapping
	}{
		{"as before", []manifest.ImportField{dog, holder}, "Hund;MNr;Besitzer", true, Mapping{"dog": "Hund", "holder.number": "MNr", "holder.name": "Besitzer"}},
		{"given and family", []manifest.ImportField{dog, holder}, "Hund;Vorname;Nachname", true, Mapping{"dog": "Hund", "holder.given_name": "Vorname", "holder.family_name": "Nachname"}},
		{"in English", []manifest.ImportField{dog, holder}, "Hund;family name;FIRST NAME;Membership number", true, Mapping{"dog": "Hund", "holder.given_name": "FIRST NAME", "holder.family_name": "family name", "holder.number": "Membership number"}},
		{"name beside given name", []manifest.ImportField{dog, holder}, "Hund;Vorname;Name", true, Mapping{"dog": "Hund", "holder.given_name": "Vorname", "holder.family_name": "Name"}},
		{"family name before name", []manifest.ImportField{dog, holder}, "Hund;Name;Vorname;Nachname", true, Mapping{"dog": "Hund", "holder.given_name": "Vorname", "holder.family_name": "Nachname"}},
		{"name of the dog", []manifest.ImportField{named, holder}, "Name;Vorname", true, Mapping{"dog": "Name"}},
		{"name of the dog, other column for it", []manifest.ImportField{named, holder}, "Hund;Vorname;Name", true, Mapping{"dog": "Hund"}},
		{"name of the dog and both parts", []manifest.ImportField{named, holder}, "Name;Vorname;Nachname", true, Mapping{"dog": "Name", "holder.given_name": "Vorname", "holder.family_name": "Nachname"}},
		{"name alone", []manifest.ImportField{dog, holder}, "Hund;Name", true, Mapping{"dog": "Hund"}},
		{"name is the whole name", []manifest.ImportField{dog, whole}, "Hund;Name", true, Mapping{"dog": "Hund", "holder.name": "Name"}},
		{"name is the whole name, but beside given name", []manifest.ImportField{dog, whole}, "Hund;Vorname;Name", true, Mapping{"dog": "Hund", "holder.given_name": "Vorname", "holder.family_name": "Name"}},
		{"family name alone", []manifest.ImportField{dog, holder}, "Hund;Nachname", true, Mapping{"dog": "Hund"}},
		{"parts instead of the whole name", []manifest.ImportField{dog, holder}, "Halter;Halter Vorname;Halter Nachname", true, Mapping{"holder.given_name": "Halter Vorname", "holder.family_name": "Halter Nachname"}},
		{"two members, own names", []manifest.ImportField{holder, handler}, "Halter Vorname;Halter Nachname;Führer Vorname;Führer Nachname;Führer Mitgliedsnummer", true,
			Mapping{"holder.given_name": "Halter Vorname", "holder.family_name": "Halter Nachname", "handler.given_name": "Führer Vorname", "handler.family_name": "Führer Nachname", "handler.number": "Führer Mitgliedsnummer"}},
		{"two members, unclear whose", []manifest.ImportField{holder, handler}, "Vorname;Nachname;Mitgliedsnummer", true, Mapping{}},
		{"number", []manifest.ImportField{dog, holder}, "Mitgliedsnummer;Hund", true, Mapping{"dog": "Hund", "holder.number": "Mitgliedsnummer"}},
		{"number of the manifest first", []manifest.ImportField{dog, holder}, "Mitgliedsnummer;MNr", true, Mapping{"holder.number": "MNr"}},
		{"numbers off", []manifest.ImportField{dog, holder}, "Mitgliedsnummer;Halter Mitgliedsnummer;MNr", false, Mapping{}},
		{"given name of another field", []manifest.ImportField{field("dog", manifest.ImportText, "Vorname"), holder}, "Vorname;Nachname", true, Mapping{"dog": "Vorname"}},
	} {
		got := suggestList(manifest.ImportKind{Fields: tc.fields}, strings.Split(tc.header, ";"), tc.numbers)
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Every template is suggested completely when it is read again, also when
// other fields have the names of its columns, and keeps leading zeros.
func TestListTemplate(t *testing.T) {
	e := newListEnv(t)
	e.enable(FieldMemberNumber)
	clash := dogsKind()
	clash.Fields = append(clash.Fields,
		manifest.ImportField{Key: "x", Name: map[string]string{"de": "Halter Vorname", "en": "Halter (en) Family name"}, Type: manifest.ImportText, Headers: []string{"Halter Nachname", "Halter Nachname (Mitglied)"}},
		manifest.ImportField{Key: "vorname", Name: map[string]string{"de": "Vorname", "en": "First name"}, Type: manifest.ImportText, Headers: []string{"Name"}},
		manifest.ImportField{Key: "second", Name: label("Führer"), Type: manifest.ImportMember, Headers: []string{"Führer Mitgliedsnummer"}})
	for _, tc := range []struct {
		name string
		kind manifest.ImportKind
		de   []string
	}{
		{"plain", dogsKind(), []string{"Chip", "Halter Mitgliedsnummer", "Halter Vorname", "Halter Nachname", "Geboren", "Notiz"}},
		{"clash", clash, []string{"Chip", "Halter Mitgliedsnummer", "Halter Vorname (Mitglied)", "Halter Nachname (Mitglied 2)", "Geboren", "Notiz", "Halter Vorname", "Vorname",
			"Führer Mitgliedsnummer (Mitglied)", "Führer Vorname", "Führer Nachname"}},
	} {
		e.setKinds(tc.kind, stockKind())
		for _, lang := range languages {
			rec := e.json(other, "GET", dogsPath+"/template?lang="+lang, "")
			name := map[string]string{"de": "vorlage", "en": "template"}[lang]
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != xlsx.ContentType || rec.Header().Get("Content-Disposition") != `attachment; filename="`+name+`-hunde-dogs.xlsx"` {
				t.Fatalf("%s %s: %d %v", tc.name, lang, rec.Code, rec.Header())
			}
			table, err := vostable.ReadFile(rec.Body.Bytes(), 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if lang == "de" && !slices.Equal(table.Header, tc.de) {
				t.Errorf("%s: header %q", tc.name, table.Header)
			}
			want := Mapping{}
			i := 0
			for _, f := range tc.kind.Fields {
				targets := []string{f.Key}
				if f.Type == manifest.ImportMember {
					targets = []string{numberTarget(f.Key), givenTarget(f.Key), familyTarget(f.Key)}
				}
				for _, target := range targets {
					want[target] = table.Header[i]
					i++
				}
			}
			if got := suggestList(tc.kind, table.Header, true); !maps.Equal(got, want) {
				t.Errorf("%s %s: suggestion %v\nwant %v", tc.name, lang, got, want)
			}
		}
	}
	// Numbers off: no column for them.
	if got := templateHeader(dogsKind(), "de", false); !slices.Equal(got, []string{"Chip", "Halter Vorname", "Halter Nachname", "Geboren", "Notiz"}) {
		t.Errorf("without numbers %q", got)
	}
	e.wantStatus(e.json(admin, "GET", dogsPath+"/template?lang=fr", ""), 400, "invalid")
	e.wantStatus(e.json(reader, "GET", dogsPath+"/template?lang=de", ""), 403, "forbidden")
	e.wantStatus(e.json("", "GET", dogsPath+"/template?lang=de", ""), 401, "unauthenticated")
}

// A template never has more columns than the core reads, whatever the
// contract allows, and is suggested completely in every case.
func TestListTemplateFits(t *testing.T) {
	fields := func(member, text int) manifest.ImportKind {
		var k manifest.ImportKind
		for i := range member {
			k.Fields = append(k.Fields, field(fmt.Sprintf("m%d", i), manifest.ImportMember, fmt.Sprintf("Person %d", i)))
		}
		for i := range text {
			k.Fields = append(k.Fields, field(fmt.Sprintf("t%d", i), manifest.ImportText, fmt.Sprintf("Text %d", i)))
		}
		return k
	}
	for member := range manifest.MaxImportFields + 1 {
		k := fields(member, manifest.MaxImportFields-member)
		for _, lang := range languages {
			for _, numbers := range []bool{true, false} {
				header := templateHeader(k, lang, numbers)
				if len(header) > vostable.MaxColumns {
					t.Fatalf("%d members, numbers %v: %d columns", member, numbers, len(header))
				}
				if got := suggestList(k, header, numbers); len(got) != len(header) {
					t.Errorf("%d members, %s, numbers %v: %d of %d columns suggested", member, lang, numbers, len(got), len(header))
				}
				if _, missing := mappedFields(k, suggestList(k, header, numbers)); len(missing) > 0 {
					t.Errorf("%d members, %s, numbers %v: missing %v", member, lang, numbers, missing)
				}
			}
		}
	}
	for _, tc := range []struct {
		member, text int
		numbers      bool
		want         []string
	}{
		{16, 2, true, []string{"Person 0 Mitgliedsnummer", "Person 0 Vorname", "Person 0 Nachname"}},
		{16, 3, true, []string{"Person 0 Mitgliedsnummer", "Person 0", "Person 1 Mitgliedsnummer"}},
		{25, 0, true, []string{"Person 0 Mitgliedsnummer", "Person 0", "Person 1 Mitgliedsnummer"}},
		{26, 0, true, []string{"Person 0", "Person 1", "Person 2"}},
		{25, 0, false, []string{"Person 0 Vorname", "Person 0 Nachname", "Person 1 Vorname"}},
		{26, 0, false, []string{"Person 0", "Person 1", "Person 2"}},
	} {
		if got := templateHeader(fields(tc.member, tc.text), "de", tc.numbers); !slices.Equal(got[:3], tc.want) {
			t.Errorf("%d members, %d texts, numbers %v: %q", tc.member, tc.text, tc.numbers, got[:3])
		}
	}
}

// GET /access follows the right of a list and never asks the supervisor.
func TestListsAccess(t *testing.T) {
	e := newListEnv(t)
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Gast', '2026-01-01T00:00:00Z', 'guest')`, guest)
	e.auth.rights[guest] = e.auth.rights[admin]
	asked := e.countSources()
	for _, tc := range []struct {
		account string
		status  int
		want    string
	}{
		{admin, 200, `{"lists":true}`}, {other, 200, `{"lists":true}`}, {reader, 200, `{"lists":false}`},
		{guest, 401, `{"error":"unauthenticated"}`}, {"", 401, `{"error":"unauthenticated"}`},
	} {
		if rec := e.json(tc.account, "GET", Prefix+"/access", ""); rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != tc.want {
			t.Errorf("%q: %d %s", tc.account, rec.Code, rec.Body)
		}
	}
	e.exec(`DELETE FROM module_ingress`)
	if rec := e.json(admin, "GET", Prefix+"/access", ""); !strings.Contains(rec.Body.String(), "false") {
		t.Errorf("stopped module: %s", rec.Body)
	}
	if *asked != 0 {
		t.Errorf("the supervisor was asked %d times", *asked)
	}
}

// countSources counts how often the supervisor is asked from now on.
func (e *listEnv) countSources() *int {
	n := 0
	sources := e.s.lists.Sources
	e.s.lists.Sources = func(ctx context.Context) (map[string]importgate.Source, error) {
		n++
		return sources(ctx)
	}
	return &n
}

// "Later" of a list shows a card of its own to the same account only, while
// it has the right of the list; "waiting for a consent" of somebody else is
// shown to nobody.
func TestListDesk(t *testing.T) {
	e := newListEnv(t)
	asked := e.countSources()
	src := e.s.DeskSource(e.auth)
	items := func(account string) []desk.Item {
		t.Helper()
		out, err := src.Items(t.Context(), desk.Request{AccountID: account})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := items(admin); len(got) != 0 {
		t.Fatalf("without state: %+v", got)
	}
	e.revoke()
	put := func(account, path, body string) {
		t.Helper()
		if rec := e.json(account, "PUT", path, body); rec.Code != 200 {
			t.Fatalf("save: %d %s", rec.Code, rec.Body)
		}
	}
	put(other, dogsPath+"/wizard", `{"step":3,"sep":"","mapping":{"holder.given_name":"V"}}`)
	put(other, stockPath+"/wizard", `{"step":1,"sep":"","mapping":{}}`)
	got := items(other)
	if len(got) != 2 || got[0].ID == got[1].ID || len(got[0].ID) > 64 || got[0].Title.ByLang["de"] != "Liste „Hunde“ einlesen" || !strings.Contains(got[0].Text.ByLang["en"], "Rettungshunde (en)") || strings.Contains(got[0].Text.ByLang["de"], "noch einmal") ||
		got[0].URL != PagePath+"?liste=dogs&modul=hunde" || *got[0].Step != (desk.Progress{Done: 3, Total: ListWizardSteps}) {
		t.Fatalf("cards %+v", got)
	}
	// Whoever manages the modules learns nothing of the state of others.
	if got := items(admin); len(got) != 0 {
		t.Fatalf("card of somebody else: %+v", got)
	}
	put(admin, Prefix+"/wizard", `{"step":1,"sep":"","mapping":{}}`)
	put(admin, stockPath+"/wizard", `{"step":1,"sep":"","mapping":{}}`)
	if got := items(admin); len(got) != 2 || got[0].ID != "import" {
		t.Fatalf("cards of member list and list: %+v", got)
	}
	e.json(other, "DELETE", dogsPath+"/wizard", "")
	if got := items(other); len(got) != 1 {
		t.Fatalf("after not now: %+v", got)
	}
	e.auth.rights[other] = nil
	if got := items(other); len(got) != 0 {
		t.Fatalf("without the right: %+v", got)
	}
	e.supErr = errors.New("down")
	items(admin)
	if *asked != 0 {
		t.Errorf("the supervisor was asked %d times", *asked)
	}
}
