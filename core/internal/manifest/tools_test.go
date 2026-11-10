package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const withTools = `{
  "id": "testmod",
  "version": "2026.11.0",
  "name": {"de": "Testmodul", "en": "Test module"},
  "image": "codeberg.org/oerm/vereinos-testmod",
  "permissions": [],
  "provides": {
    "rights": ["testmod.items.read"],
    "tools": [{
      "name": "count_items",
      "title": {"de": "Einträge zählen", "en": "Count items"},
      "description": {"de": "Zahl der Einträge je Status.", "en": "Number of items by status."},
      "right": "testmod.items.read",
      "personal": false,
      "input": {
        "type": "object",
        "additionalProperties": false,
        "properties": {
          "status": {"type": "string", "description": "Only items with this status.", "maxLength": 20, "enum": ["open", "done"]},
          "since": {"type": "string", "description": "Only items since this day.", "maxLength": 10, "format": "date"},
          "limit": {"type": "integer", "description": "At most this many.", "minimum": 1, "maximum": 100},
          "archived": {"type": "boolean", "description": "Also archived items."}
        },
        "required": ["status"]
      }
    }]
  },
  "resources": {"memory_mb": 64, "cpu": 0.25}
}`

// toolCases are manifests built from withTools. wantErr empty means the
// core accepts them; schemaOK tells whether sdk/module.schema.json does:
// it cannot compare right with provides.rights, find a name twice in a
// list of objects, compare required with the properties or measure the
// size of the input schema.
var toolCases = []struct {
	name, from, to, wantErr string
	schemaOK                bool
}{
	{"valid", ``, ``, "", true},
	{"right not provided", `"right": "testmod.items.read"`, `"right": "testmod.items.write"`, `right "testmod.items.write" is not in provides.rights`, true},
	{"name with __", `"name": "count_items"`, `"name": "count__items"`, `name "count__items": 1–30 characters`, false},
	{"name ending in _", `"name": "count_items"`, `"name": "count_"`, `name "count_": 1–30 characters`, false},
	{"name with capital", `"name": "count_items"`, `"name": "Count"`, `name "Count": 1–30 characters`, false},
	{"name too long", `"name": "count_items"`, `"name": "` + strings.Repeat("a", 31) + `"`, `1–30 characters`, false},
	{"name of 30", `"name": "count_items"`, `"name": "` + strings.Repeat("a", 30) + `"`, ``, true},
	{"title without de", `{"de": "Einträge zählen", "en": "Count items"}`, `{"en": "Count items"}`, `a title in "de" is required`, false},
	{"title without en", `{"de": "Einträge zählen", "en": "Count items"}`, `{"de": "Einträge zählen"}`, `a title in "en" is required`, false},
	{"title too long", `"Count items"`, `"` + strings.Repeat("x", 61) + `"`, `title in "en" must have at most 60 characters`, false},
	{"description without de", `{"de": "Zahl der Einträge je Status.", "en": "Number of items by status."}`, `{"en": "Number of items by status."}`, `a description in "de" is required`, false},
	{"description too long", `"Number of items by status."`, `"` + strings.Repeat("x", 1025) + `"`, `at most 1024 characters`, false},
	{"description of 1024", `"Number of items by status."`, `"` + strings.Repeat("ä", 1024) + `"`, ``, true},
	{"title in another language", `{"de": "Einträge zählen", "en": "Count items"}`, `{"de": "Einträge zählen", "en": "Count items", "fr": "Compter"}`, `only de and en`, false},
	{"no right", `"right": "testmod.items.read",`, ``, `right "" is not in provides.rights`, false},
	{"$ref", `"additionalProperties": false,
        "properties"`, `"additionalProperties": false, "$ref": "#/$defs/x",
        "properties"`, `unknown field "$ref"`, false},
	{"nested object", `{"type": "boolean", "description": "Also archived items."}`, `{"type": "object", "description": "Nested.", "properties": {"a": {"type": "string"}}}`, `unknown field "properties"`, false},
	{"object property", `{"type": "boolean", "description": "Also archived items."}`, `{"type": "object", "description": "Nested."}`, `type must be "string", "integer" or "boolean"`, false},
	{"array property", `{"type": "boolean", "description": "Also archived items."}`, `{"type": "array", "description": "List."}`, `type must be "string", "integer" or "boolean"`, false},
	{"string without maxLength", `"maxLength": 10, "format": "date"`, `"format": "date"`, `a string needs maxLength 1–200`, false},
	{"maxLength too large", `"maxLength": 10,`, `"maxLength": 201,`, `a string needs maxLength 1–200`, false},
	{"additionalProperties true", `"additionalProperties": false,
        "properties"`, `"additionalProperties": true,
        "properties"`, `additionalProperties must be false`, false},
	{"additionalProperties missing", `"additionalProperties": false,
        "properties"`, `"properties"`, `additionalProperties must be false`, false},
	{"additionalProperties schema", `"additionalProperties": false,
        "properties"`, `"additionalProperties": {"type": "string"},
        "properties"`, `additionalProperties`, false},
	{"input not object", `"type": "object",
        "additionalProperties": false,`, `"type": "array",
        "additionalProperties": false,`, `type must be "object"`, false},
	{"enum with format", `"maxLength": 20, "enum": ["open", "done"]`, `"maxLength": 20, "enum": ["open", "done"], "format": "date"`, `either enum or format`, false},
	{"enum too long", `"enum": ["open", "done"]`, `"enum": [` + strings.TrimSuffix(strings.Repeat(`"v",`, 21), ",") + `]`, `enum needs 1–20 values`, false},
	{"enum twice", `"enum": ["open", "done"]`, `"enum": ["open", "open"]`, `enum value 1 is listed twice`, false},
	{"enum longer than maxLength", `"maxLength": 20, "enum": ["open", "done"]`, `"maxLength": 3, "enum": ["open", "done"]`, `enum value 0 must have 1–3 characters`, true},
	{"other format", `"format": "date"`, `"format": "email"`, `format must be "date"`, false},
	{"maxLength on integer", `"minimum": 1, "maximum": 100`, `"maxLength": 3`, `only for strings`, false},
	{"minimum on string", `"maxLength": 10, "format": "date"`, `"maxLength": 10, "minimum": 1`, `only for integers`, false},
	{"minimum above maximum", `"minimum": 1, "maximum": 100`, `"minimum": 100, "maximum": 1`, `minimum is greater than maximum`, true},
	{"unsafe maximum", `"maximum": 100`, `"maximum": 9007199254740992`, `must lie within`, false},
	{"no property description", `{"type": "boolean", "description": "Also archived items."}`, `{"type": "boolean"}`, `description of 1–200 characters`, false},
	{"long property description", `"Also archived items."`, `"` + strings.Repeat("x", 201) + `"`, `description of 1–200 characters`, false},
	{"invalid property name", `"archived": {`, `"Archived": {`, `property "Archived": 1–32 characters`, false},
	{"required unknown", `"required": ["status"]`, `"required": ["state"]`, `required "state" is not a property`, true},
	{"required twice", `"required": ["status"]`, `"required": ["status", "status"]`, `required "status" is listed twice`, false},
	{"nine properties", `"archived": {"type": "boolean", "description": "Also archived items."}`, nineProps, `at most 8 properties, got 9`, false},
	{"unknown field", `"personal": false,`, `"personal": false, "writes": true,`, `unknown field "writes"`, false},
}

var nineProps = func() string {
	var p []string
	for _, c := range "abcdef" {
		p = append(p, `"p`+string(c)+`": {"type": "boolean", "description": "B."}`)
	}
	return strings.Join(p, ", ")
}()

func TestTools(t *testing.T) {
	for _, tc := range toolCases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse([]byte(strings.Replace(withTools, tc.from, tc.to, 1)))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if len(m.Provides.Tools) != 1 || m.Provides.Tools[0].Right != "testmod.items.read" {
					t.Fatalf("tools = %+v", m.Provides.Tools)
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
	if data, _ := json.Marshal(m); strings.Contains(string(data), "tools") {
		t.Fatalf("stored manifest without tools: %s", data)
	}

	load := func() *Manifest {
		var mm Manifest
		if err := json.Unmarshal([]byte(withTools), &mm); err != nil {
			t.Fatal(err)
		}
		return &mm
	}
	// Counts and sizes the schema checks only in part.
	mm := load()
	mm.Provides.Tools = []Tool{}
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), "1–10 tools, got 0") {
		t.Fatalf("empty list: %v", err)
	}
	mm = load()
	for i := range 10 {
		tool := mm.Provides.Tools[0]
		tool.Name = "t" + string(rune('a'+i))
		mm.Provides.Tools = append(mm.Provides.Tools, tool)
	}
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), "1–10 tools, got 11") {
		t.Fatalf("eleven tools: %v", err)
	}
	mm = load()
	mm.Provides.Tools = append(mm.Provides.Tools, mm.Provides.Tools[0])
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), `name "count_items" is listed twice`) {
		t.Fatalf("duplicate name: %v", err)
	}
	// Eight properties each with 20 long enum values pass every other
	// limit but not the 4 KiB of the schema.
	mm = load()
	props := map[string]ToolProperty{}
	for i := range 8 {
		var enum []string
		for j := range 20 {
			enum = append(enum, strings.Repeat(string(rune('a'+j)), 30))
		}
		n := 30
		props["p"+string(rune('a'+i))] = ToolProperty{Type: "string", Description: "D", MaxLength: &n, Enum: enum}
	}
	mm.Provides.Tools[0].Input.Properties = props
	mm.Provides.Tools[0].Input.Required = nil
	if err := mm.Validate(); err == nil || !strings.Contains(err.Error(), "at most 4096 bytes as JSON") {
		t.Fatalf("large schema: %v", err)
	}
	// No properties at all is a tool without input.
	mm = load()
	mm.Provides.Tools[0].Input.Properties = nil
	mm.Provides.Tools[0].Input.Required = nil
	if err := mm.Validate(); err != nil {
		t.Fatalf("no properties: %v", err)
	}
	raw, err := mm.Provides.Tools[0].Input.Schema()
	if err != nil || string(raw) != `{"type":"object","additionalProperties":false,"properties":{}}` {
		t.Fatalf("schema of no properties = %s, %v", raw, err)
	}
}

func TestToolNames(t *testing.T) {
	for name, ok := range map[string]bool{
		"count_items": true, "a": true, "a1_b2": true, strings.Repeat("a", 30): true,
		"": false, "_a": false, "a_": false, "a__b": false, "1a": false, "a-b": false, "Ab": false, strings.Repeat("a", 31): false,
	} {
		if ValidToolName(name) != ok {
			t.Errorf("ValidToolName(%q) = %v", name, !ok)
		}
	}
	// The longest module ID and tool name fit the 64 characters of the
	// clients.
	if id := ToolID(strings.Repeat("m", 32), strings.Repeat("t", MaxToolNameLen)); len(id) != 64 {
		t.Fatalf("longest tool ID has %d characters", len(id))
	}
}

// The editor schema accepts what the core accepts and refuses what it can
// see on its own.
func TestSchemaMatchesTools(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range toolCases {
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withTools, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != tc.schemaOK {
				t.Fatalf("schema ok = %v, want %v: %v", ok, tc.schemaOK, problems)
			}
		})
	}
}
