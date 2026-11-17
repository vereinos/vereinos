package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const withRightRequires = `{
  "id": "imkerei",
  "version": "2026.11.8",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "permissions": [],
  "provides": {
    "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"],
    "right_requires": {
      "imkerei.staende.schreiben": ["imkerei.staende.lesen"],
      "imkerei.nachweise.drucken": ["imkerei.staende.lesen"]
    },
    "role_hints": [
      {"role": "imker", "name": {"de": "Imker", "en": "Beekeeper"}, "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"]}
    ]
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// requireCases change provides.right_requires of withRightRequires;
// wantErr is empty for a valid manifest. schema is false where the editor
// schema cannot see the problem (the core checks it).
var requireCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"chain", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.nachweise.drucken": ["imkerei.staende.schreiben"]`, "", true},
	{"foreign right", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.nachweise.drucken": ["core.members.read"]`, `prerequisite "core.members.read" is not in provides.rights`, false},
	{"foreign key", `"imkerei.nachweise.drucken": [`, `"core.members.write": [`, `"core.members.write" is not in provides.rights`, false},
	{"unknown right", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.nachweise.drucken": ["imkerei.voelker.lesen"]`, `prerequisite "imkerei.voelker.lesen" is not in provides.rights`, false},
	{"unknown key", `"imkerei.nachweise.drucken": [`, `"imkerei.voelker.lesen": [`, `"imkerei.voelker.lesen" is not in provides.rights`, false},
	{"itself", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.nachweise.drucken": ["imkerei.nachweise.drucken"]`, `requires itself`, false},
	{"twice", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.nachweise.drucken": ["imkerei.staende.lesen", "imkerei.staende.lesen"]`, `listed twice`, true},
	{"cycle", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.staende.lesen": ["imkerei.staende.schreiben"]`, `form a cycle`, false},
	{"empty", `"imkerei.nachweise.drucken": ["imkerei.staende.lesen"]`, `"imkerei.nachweise.drucken": []`, `1–8 prerequisites, got 0`, true},
	{"open role hint", `"rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"]}`, `"rights": ["imkerei.staende.schreiben"]}`, `right "imkerei.staende.schreiben" requires "imkerei.staende.lesen", which the role lacks`, false},
	{"not an array", `["imkerei.staende.lesen"]`, `"imkerei.staende.lesen"`, "cannot unmarshal", true},
}

func TestRightRequires(t *testing.T) {
	m, err := Parse([]byte(withRightRequires))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Provides.RightRequires["imkerei.staende.schreiben"]; !slices.Equal(got, []string{"imkerei.staende.lesen"}) {
		t.Fatalf("requires = %v", got)
	}
	// A manifest stored as JSON parses again; without the field it stays out.
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "right_requires") {
		t.Fatalf("stored manifest without prerequisites: %s", data)
	}

	for _, tc := range requireCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withRightRequires, tc.from, tc.to, 1)
			if src == withRightRequires {
				t.Fatalf("%q not found", tc.from)
			}
			_, err := Parse([]byte(src))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestRightRequiresLimit(t *testing.T) {
	rights := []string{"imkerei.a"}
	var reqs []string
	for i := range MaxRightRequires + 1 {
		r := "imkerei.r" + string(rune('a'+i))
		rights = append(rights, r)
		reqs = append(reqs, r)
	}
	m := Manifest{ID: "imkerei", Provides: Provides{Rights: rights, RightRequires: map[string][]string{"imkerei.a": reqs[:MaxRightRequires]}}}
	var errs []string
	fail := func(f string, a ...any) { errs = append(errs, f) }
	m.validateRightRequires(fail)
	if len(errs) != 0 {
		t.Fatalf("%d prerequisites: %v", MaxRightRequires, errs)
	}
	m.Provides.RightRequires["imkerei.a"] = reqs
	m.validateRightRequires(fail)
	if len(errs) != 1 {
		t.Fatalf("%d prerequisites: %v", MaxRightRequires+1, errs)
	}
}

// The editor schema accepts and refuses the same prerequisites as the
// core, as far as a schema can tell.
func TestSchemaMatchesRightRequires(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range requireCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withRightRequires, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
	// The manifest of the module imkerei passes the schema.
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "modules", "imkerei", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if problems := validateSchema(schema, doc, ""); len(problems) != 0 {
		t.Fatalf("modules/imkerei/module.json: %v", problems)
	}
}

// An installed manifest with broken prerequisites keeps working without
// them; Parse (install, update) still refuses it.
func TestParseInstalledRightRequires(t *testing.T) {
	for _, tc := range requireCases {
		if tc.wantErr == "" || tc.name == "not an array" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withRightRequires, tc.from, tc.to, 1)
			if _, err := Parse([]byte(src)); err == nil {
				t.Fatal("Parse accepts the manifest")
			}
			m, ignored, err := ParseInstalled([]byte(src))
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if tc.name == "open role hint" {
				// The prerequisites are sound, the suggested role is not:
				// it goes, as any broken suggestion does.
				if len(m.Provides.RightRequires) != 2 || !slices.Equal(ignored, []string{"provides.role_hints"}) || m.Provides.RoleHints != nil {
					t.Fatalf("right_requires = %v, role hints = %v, ignored = %v", m.Provides.RightRequires, m.Provides.RoleHints, ignored)
				}
				return
			}
			if m.Provides.RightRequires != nil || !slices.Equal(ignored, []string{"provides.right_requires"}) {
				t.Fatalf("right_requires = %v, ignored = %v", m.Provides.RightRequires, ignored)
			}
			// The suggested roles need no prerequisite any more.
			if len(m.Provides.RoleHints) != 1 {
				t.Fatalf("role hints = %v", m.Provides.RoleHints)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
		})
	}
	m, ignored, err := ParseInstalled([]byte(withRightRequires))
	if err != nil || len(ignored) != 0 || len(m.Provides.RightRequires) != 2 {
		t.Fatalf("valid: %v, ignored %v, requires %v", err, ignored, m.Provides.RightRequires)
	}
}
