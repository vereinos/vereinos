package manifest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const withImports = `{
  "contract": 3,
  "id": "hunde",
  "version": "2026.12.1",
  "name": {"de": "Hunde", "en": "Dogs"},
  "image": "ghcr.io/vereinos/vereinos-hunde",
  "permissions": [],
  "provides": {
    "rights": ["hunde.lesen", "hunde.pflegen"],
    "imports": [{
      "kind": "dogs",
      "name": {"de": "Hunde", "en": "Dogs"},
      "description": {"de": "Alle Hunde der Staffel.", "en": "All dogs of the squad."},
      "right": "hunde.pflegen",
      "fields": [
        {"key": "chip", "name": {"de": "Chipnummer", "en": "Chip number"}, "description": {"de": "Die 15 Ziffern aus dem Heimtierausweis.", "en": "The 15 digits in the pet passport."}, "type": "text", "required": true, "max_length": 15, "headers": ["Chip", "Chip-Nr."]},
        {"key": "born", "name": {"de": "Wurftag", "en": "Date of birth"}, "type": "date"},
        {"key": "handler", "name": {"de": "Hundeführer", "en": "Handler"}, "type": "member", "required": true, "headers": ["Name"], "number_headers": ["Mitgliedsnummer"]}
      ],
      "unique": ["chip"]
    }, {
      "kind": "certificates",
      "name": {"de": "Nachweise", "en": "Certificates"},
      "right": "hunde.pflegen",
      "after": ["dogs"],
      "fields": [{"key": "number", "name": {"de": "Nummer", "en": "Number"}, "type": "text", "required": true}],
      "unique": ["number"]
    }]
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// repeat returns n copies of format with their index, joined by commas.
func repeat(n int, format string) string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf(format, i)
	}
	return strings.Join(out, ", ")
}

// importCases are manifests built from withImports. wantErr empty means
// the core accepts them; schemaOK tells whether sdk/module.schema.json
// does. The schema cannot compare values of different places: right with
// provides.rights, after and unique with other keys, a key, name or column
// name used twice, a cycle. It refuses null, which the core reads as absent.
var importCases = []struct {
	name, from, to, wantErr string
	schemaOK                bool
}{
	{"valid", ``, ``, "", true},
	{"without optional fields", `, "max_length": 15, "headers": ["Chip", "Chip-Nr."]`, ``, "", true},
	{"longest text", `"max_length": 15`, `"max_length": 1000`, "", true},
	{"null list of column names", `"headers": ["Name"]`, `"headers": null`, "", false},
	{"contract 2", `"contract": 3`, `"contract": 2`, `provides.imports: needs "contract": 3`, false},
	{"no contract", `"contract": 3,`, ``, `provides.imports: needs "contract": 3`, false},
	{"unknown field", `"kind": "dogs"`, `"kind": "dogs", "update": true`, `unknown field`, false},

	{"invalid kind", `"kind": "certificates"`, `"kind": "Certificates"`, `list "Certificates": 1–32 characters`, false},
	{"duplicate kind", `"kind": "certificates"`, `"kind": "dogs"`, `list "dogs" is listed twice`, true},
	{"name without de", `"name": {"de": "Nachweise", "en"`, `"name": {"en"`, `list "certificates": a name in "de" is required`, false},
	{"name in another language", `"en": "Certificates"`, `"en": "Certificates", "fr": "Certificats"`, `only de and en`, false},
	{"long name", `"en": "Certificates"`, `"en": "` + strings.Repeat("x", 61) + `"`, `must have 1–60 characters`, false},
	{"empty name", `"en": "Certificates"`, `"en": ""`, `must have 1–60 characters`, false},
	{"name of spaces", `"en": "Certificates"`, `"en": "  "`, `must have 1–60 characters`, false},
	{"format character in name", `"en": "Certificates"`, `"en": "a\u202eb"`, `no control or format characters`, false},
	{"description without en", `, "en": "All dogs of the squad."`, ``, `a description in "en" is required`, false},
	{"long description", `All dogs of the squad.`, strings.Repeat("x", 201), `must have 1–200 characters`, false},
	{"right not provided", `"right": "hunde.pflegen"`, `"right": "hunde.leiten"`, `right "hunde.leiten" is not in provides.rights`, true},
	{"core right", `"right": "hunde.pflegen"`, `"right": "core.members.read"`, `is not in provides.rights`, true},
	{"no right", `"right": "hunde.pflegen",`, ``, `is not in provides.rights`, false},

	{"after unknown", `["dogs"]`, `["squads"]`, `after: "squads" is not in provides.imports`, true},
	{"after itself", `["dogs"]`, `["certificates"]`, `after names the list itself`, true},
	{"after twice", `["dogs"]`, `["dogs", "dogs"]`, `after: "dogs" is listed twice`, false},
	{"after empty", `["dogs"]`, `[]`, `leave the field out`, false},
	{"after cycle", `"kind": "dogs",`, `"kind": "dogs", "after": ["certificates"],`, `after forms a cycle (certificates, dogs)`, true},

	{"no fields", `"fields": [{"key": "number", "name": {"de": "Nummer", "en": "Number"}, "type": "text", "required": true}]`, `"fields": []`, `1–30 fields, got 0`, false},
	{"31 fields", `"fields": [{"key": "number"`, `"fields": [` + repeat(30, `{"key": "f%d", "name": {"de": "F", "en": "F"}, "type": "text"}`) + `, {"key": "number"`, `1–30 fields, got 31`, false},
	{"invalid key", `"key": "born"`, `"key": "born-on"`, `field "born-on": 1–32 characters`, false},
	{"duplicate key", `"key": "born"`, `"key": "chip"`, `field "chip" is listed twice`, true},
	{"field name without en", `, "en": "Date of birth"`, ``, `field "born": a name in "en" is required`, false},
	{"field without description", `"description": {"de": "Die 15 Ziffern aus dem Heimtierausweis.", "en": "The 15 digits in the pet passport."}, `, ``, "", true},
	{"longest field description", `The 15 digits in the pet passport.`, strings.Repeat("ä", 200), "", true},
	{"long field description", `The 15 digits in the pet passport.`, strings.Repeat("x", 201), `field "chip": the description in "en" must have 1–200 characters`, false},
	{"field description without de", `"de": "Die 15 Ziffern aus dem Heimtierausweis.", `, ``, `field "chip": a description in "de" is required`, false},
	{"field description in another language", `The 15 digits in the pet passport."`, `The 15 digits.", "fr": "Les 15 chiffres."`, `description in "fr": only de and en`, false},
	{"empty field description", `The 15 digits in the pet passport.`, ` `, `field "chip": the description in "en" must have 1–200 characters`, false},
	{"control character in a field description", `The 15 digits in the pet passport.`, `a\nb`, `no control or format characters`, false},
	{"field description as text", `{"de": "Die 15 Ziffern aus dem Heimtierausweis.", "en": "The 15 digits in the pet passport."}`, `"15 digits"`, `cannot unmarshal`, false},
	{"unknown type", `"type": "date"`, `"type": "number"`, `unknown type "number"`, false},
	{"no type", `, "type": "date"`, ``, `unknown type ""`, false},
	{"max_length 0", `"max_length": 15`, `"max_length": 0`, `max_length 0: must be 1–1000`, false},
	{"max_length 1001", `"max_length": 15`, `"max_length": 1001`, `max_length 1001: must be 1–1000`, false},
	{"max_length of a date", `"type": "date"`, `"type": "date", "max_length": 10`, `max_length is only for type text`, false},
	{"max_length of a member", `"type": "member"`, `"type": "member", "max_length": 10`, `max_length is only for type text`, false},
	{"number_headers of a text", `"max_length": 15`, `"number_headers": ["Nr"]`, `number_headers is only for type member`, false},
	{"number_headers of a date", `"type": "date"`, `"type": "date", "number_headers": ["Nr"]`, `number_headers is only for type member`, false},

	{"no column names", `["Name"]`, `[]`, `headers: 1–10 column names, got 0`, false},
	{"10 column names", `["Name"]`, `[` + repeat(10, `"N%d"`) + `]`, "", true},
	{"11 column names", `["Name"]`, `[` + repeat(11, `"N%d"`) + `]`, `headers: 1–10 column names, got 11`, false},
	{"11 names of the number", `["Mitgliedsnummer"]`, `[` + repeat(11, `"N%d"`) + `]`, `number_headers: 1–10 column names, got 11`, false},
	{"long column name", `["Name"]`, `["` + strings.Repeat("x", 101) + `"]`, `1–100 characters`, false},
	{"empty column name", `["Name"]`, `[""]`, `1–100 characters`, false},
	{"column name twice", `["Name"]`, `["Name", "NAME"]`, `column name "NAME" is used twice`, true},
	{"column name in two fields", `["Name"]`, `["chip"]`, `column name "chip" is used twice`, true},
	{"column name for name and number", `["Mitgliedsnummer"]`, `["name"]`, `column name "name" is used twice`, true},

	{"two lists of one name", `{"de": "Nachweise", "en"`, `{"de": " hunde ", "en"`, `list "certificates": the name " hunde " in "de" is used by two lists`, true},
	{"one list name in two languages", `{"de": "Nachweise", "en"`, `{"de": "Dogs", "en"`, "", true},
	{"field name twice in de", `"de": "Wurftag"`, `"de": "CHIPNUMMER "`, `field "born": the name "CHIPNUMMER " is also the name of field "chip"`, true},
	{"field name twice in en", `"en": "Date of birth"`, `"en": "chip number"`, `field "born": the name "chip number" is also the name of field "chip"`, true},
	{"field name of another field in the other language", `"de": "Wurftag"`, `"de": "Handler"`, `field "handler": the name "Handler" is also the name of field "born"`, true},
	{"one field name in both languages", `"en": "Date of birth"`, `"en": "Wurftag"`, "", true},
	{"column name is the name of an earlier field", `["Name"]`, `["wurftag"]`, `field "handler": headers: column name "wurftag" is the name of field "born"`, true},
	{"column name is the name of a later field", `["Chip", "Chip-Nr."]`, `["Handler"]`, `field "chip": headers: column name "Handler" is the name of field "handler"`, true},
	{"column name is the own name", `["Name"]`, `["Hundeführer", "handler"]`, "", true},
	{"column name of the number is the name of a field", `["Mitgliedsnummer"]`, `["Chipnummer"]`, `field "handler": number_headers: column name "Chipnummer" is the name of field "chip"`, true},
	{"column name of the number is the own name", `["Mitgliedsnummer"]`, `["Hundeführer"]`, `field "handler": number_headers: column name "Hundeführer" is the name of field "handler"`, true},

	{"no unique", `"unique": ["chip"]`, `"unique": []`, `unique: 1–3 fields, got 0`, false},
	{"unique missing", `],
      "unique": ["chip"]`, `]`, `unique: 1–3 fields, got 0`, false},
	{"two unique", `"unique": ["chip"]`, `"unique": ["chip", "handler"]`, "", true},
	{"unique unknown", `"unique": ["chip"]`, `"unique": ["name"]`, `unique: "name" is not in fields`, true},
	{"unique twice", `"unique": ["chip"]`, `"unique": ["chip", "chip"]`, `unique: "chip" is listed twice`, false},
	{"unique not required", `"unique": ["chip"]`, `"unique": ["chip", "born"]`, `unique: field "born" must be required`, true},
	{"four unique", `"unique": ["chip"]`, `"unique": ["chip", "handler", "a", "b"]`, `unique: 1–3 fields, got 4`, false},
}

func TestImports(t *testing.T) {
	for _, tc := range importCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.from != "" && !strings.Contains(withImports, tc.from) {
				t.Fatal("the case changes nothing")
			}
			_, err := Parse([]byte(strings.Replace(withImports, tc.from, tc.to, 1)))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

// The numbers of lists, whose text would be long in a case above.
func TestImportKindCount(t *testing.T) {
	list := func(i int) string {
		return fmt.Sprintf(`{"kind": "k%[1]d", "name": {"de": "K%[1]d", "en": "K%[1]d"}, "right": "hunde.lesen", "fields": [{"key": "a", "name": {"de": "A", "en": "A"}, "type": "text", "required": true}], "unique": ["a"]}`, i)
	}
	for n, ok := range map[int]bool{0: false, 1: true, 10: true, 11: false} {
		lists := make([]string, n)
		for i := range lists {
			lists[i] = list(i)
		}
		start, end := strings.Index(withImports, `"imports": [`), strings.Index(withImports, `
  },
  "resources"`)
		doc := withImports[:start] + `"imports": [` + strings.Join(lists, ",") + `]` + withImports[end:]
		_, err := Parse([]byte(doc))
		if (err == nil) != ok || (!ok && !strings.Contains(err.Error(), fmt.Sprintf("1–10 lists, got %d", n))) {
			t.Errorf("%d lists: %v", n, err)
		}
		if problems := validateSchema(moduleSchema(), decodeAny(t, doc), ""); (len(problems) == 0) != ok {
			t.Errorf("%d lists: schema %v", n, problems)
		}
	}
}

func TestImportHelpers(t *testing.T) {
	m, err := Parse([]byte(withImports))
	if err != nil {
		t.Fatal(err)
	}
	k, ok := m.ImportKind("dogs")
	if !ok || k.Fields[0].Description["en"] != "The 15 digits in the pet passport." || k.Right != "hunde.pflegen" || !k.HasMemberField() || k.Fields[0].TextLimit() != 15 {
		t.Fatalf("dogs = %+v, %v", k, ok)
	}
	c, ok := m.ImportKind("certificates")
	if !ok || c.HasMemberField() || c.Fields[0].TextLimit() != DefaultImportTextLen {
		t.Fatalf("certificates = %+v, %v", c, ok)
	}
	if _, ok := m.ImportKind("squads"); ok {
		t.Fatal("unknown list found")
	}
	if !m.HasMemberImport() {
		t.Fatal("the member field is not seen")
	}
	m.Provides.Imports = m.Provides.Imports[1:]
	if m.HasMemberImport() {
		t.Fatal("a list without member field counts")
	}
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); plain.HasMemberImport() || strings.Contains(string(data), "imports") {
		t.Fatalf("manifest without imports: %s", data)
	}
}

func decodeAny(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The editor schema accepts what the core accepts and refuses what it can
// see on its own.
func TestSchemaMatchesImports(t *testing.T) {
	schema := moduleSchema()
	for _, tc := range importCases {
		t.Run(tc.name, func(t *testing.T) {
			problems := validateSchema(schema, decodeAny(t, strings.Replace(withImports, tc.from, tc.to, 1)), "")
			if ok := len(problems) == 0; ok != tc.schemaOK {
				t.Fatalf("schema ok = %v, want %v: %v", ok, tc.schemaOK, problems)
			}
		})
	}
}
