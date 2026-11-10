package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const withExports = `{
  "id": "imkerei",
  "version": "2026.11.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "permissions": [],
  "provides": {
    "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"],
    "exports": [{
      "kind": "hives",
      "name": {"de": "Völkerliste", "en": "Hive list"},
      "right": "imkerei.staende.lesen",
      "columns": [
        {"key": "apiary", "name": {"de": "Stand", "en": "Apiary"}},
        {"key": "name", "name": {"de": "Name", "en": "Name"}},
        {"key": "notes", "name": {"de": "Notizen", "en": "Notes"}, "personal": true}
      ],
      "preselected": ["apiary", "name"]
    }]
  },
  "resources": {"memory_mb": 256, "cpu": 0.5}
}`

// exportCases are manifests built from withExports. wantErr empty means
// the core accepts them; schemaOK tells whether sdk/module.schema.json
// does: it cannot compare right with provides.rights, find a key twice in
// a list of objects or check preselected against columns.
var exportCases = []struct {
	name, from, to, wantErr string
	schemaOK                bool
}{
	{"valid", ``, ``, "", true},
	{"right not provided", `"right": "imkerei.staende.lesen"`, `"right": "imkerei.voelker.lesen"`, `right "imkerei.voelker.lesen" is not in provides.rights`, true},
	{"core right", `"right": "imkerei.staende.lesen"`, `"right": "core.members.read"`, `is not in provides.rights`, true},
	{"duplicate kind", `"preselected": ["apiary", "name"]
    }]`, `"preselected": ["apiary", "name"]
    }, {"kind": "hives", "name": {"de": "B", "en": "B"}, "right": "imkerei.staende.lesen", "columns": [{"key": "a", "name": {"de": "A", "en": "A"}}], "preselected": ["a"]}]`, `kind "hives" is listed twice`, true},
	{"duplicate column", `{"key": "name", "name"`, `{"key": "apiary", "name"`, `column "apiary" is listed twice`, true},
	{"preselected outside columns", `["apiary", "name"]`, `["apiary", "status"]`, `preselected column "status" is not in columns`, true},
	{"no preselected", `["apiary", "name"]`, `[]`, `preselected needs at least one column`, false},
	{"preselected twice", `["apiary", "name"]`, `["name", "name"]`, `preselected column "name" is listed twice`, false},
	{"kind name without de", `{"de": "Völkerliste", "en": "Hive list"}`, `{"en": "Hive list"}`, `kind "hives": a name in "de" is required`, false},
	{"column name without en", `{"de": "Notizen", "en": "Notes"}`, `{"de": "Notizen"}`, `column "notes": a name in "en" is required`, false},
	{"name in another language", `{"de": "Völkerliste", "en": "Hive list"}`, `{"de": "Völkerliste", "en": "Hive list", "fr": "Ruches"}`, `only de and en`, false},
	{"long name", `"Hive list"`, `"` + strings.Repeat("x", 61) + `"`, `at most 60 characters`, false},
	{"invalid kind", `"kind": "hives"`, `"kind": "Hives"`, `kind "Hives": 1–32 characters`, false},
	{"invalid column key", `{"key": "apiary"`, `{"key": "api-ary"`, `column "api-ary": 1–32 characters`, false},
	{"unknown field", `"kind": "hives"`, `"kind": "hives", "filter": true`, `unknown field`, false},
}

func TestExports(t *testing.T) {
	for _, tc := range exportCases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse([]byte(strings.Replace(withExports, tc.from, tc.to, 1)))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				k, ok := m.ExportKind("hives")
				if !ok || !slices.Equal(k.ColumnKeys(), []string{"apiary", "name", "notes"}) || !k.Columns[2].Personal {
					t.Fatalf("kind = %+v, %v", k, ok)
				}
				if _, ok := m.ExportKind("treatments"); ok {
					t.Fatal("unknown kind found")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	m, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(m); strings.Contains(string(data), "exports") {
		t.Fatalf("stored manifest without exports: %s", data)
	}
	// The counts the schema checks with minItems and maxItems.
	load := func() *Manifest {
		var mm Manifest
		if err := json.Unmarshal([]byte(withExports), &mm); err != nil {
			t.Fatal(err)
		}
		return &mm
	}
	mm := load()
	mm.Provides.Exports = []ExportKind{}
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), "1–10 kinds, got 0") {
		t.Fatalf("empty list: %v", err)
	}
	mm = load()
	for i := range 10 {
		k := mm.Provides.Exports[0]
		k.Kind = "k" + string(rune('a'+i))
		mm.Provides.Exports = append(mm.Provides.Exports, k)
	}
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), "1–10 kinds, got 11") {
		t.Fatalf("eleven kinds: %v", err)
	}
	mm = load()
	var cols []ExportColumn
	for i := range 41 {
		cols = append(cols, ExportColumn{Key: "c" + strings.Repeat("x", i), Name: map[string]string{"de": "C", "en": "C"}})
	}
	mm.Provides.Exports[0].Columns = cols
	mm.Provides.Exports[0].Preselected = []string{"c"}
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), "1–40 columns, got 41") {
		t.Fatalf("41 columns: %v", err)
	}
}

// The editor schema accepts what the core accepts and refuses what it can
// see on its own.
func TestSchemaMatchesExports(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range exportCases {
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withExports, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != tc.schemaOK {
				t.Fatalf("schema ok = %v, want %v: %v", ok, tc.schemaOK, problems)
			}
		})
	}
}
