package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const withSetup = `{
  "id": "xx",
  "version": "2026.11.0",
  "name": {"en": "X"},
  "image": "codeberg.org/oerm/vereinos-xx",
  "permissions": [],
  "provides": {
    "rights": ["xx.lesen", "xx.verwalten"],
    "setup": {"path": "/einrichten", "right": "xx.verwalten"}
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// setupCases change withSetup; wantErr is empty for a valid manifest.
// schema is false where the editor schema cannot see the problem.
var setupCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"valid", "", "", "", true},
	{"without", `,
    "setup": {"path": "/einrichten", "right": "xx.verwalten"}`, ``, "", true},
	{"root", `"/einrichten"`, `"/"`, "", true},
	{"nested", `"/einrichten"`, `"/admin/setup_wizard-1/"`, "", true},
	{"longest", `"/einrichten"`, `"/` + strings.Repeat("a", 127) + `"`, "", true},
	{"no leading slash", `"/einrichten"`, `"einrichten"`, "provides.setup.path", true},
	{"empty", `"/einrichten"`, `""`, "provides.setup.path", true},
	{"double slash", `"/einrichten"`, `"/a//b"`, "provides.setup.path", true},
	{"leading double slash", `"/einrichten"`, `"//evil.example"`, "provides.setup.path", true},
	{"dot dot", `"/einrichten"`, `"/a/../b"`, "provides.setup.path", true},
	{"query", `"/einrichten"`, `"/a?b=c"`, "provides.setup.path", true},
	{"fragment", `"/einrichten"`, `"/a#b"`, "provides.setup.path", true},
	{"backslash", `"/einrichten"`, `"/\\evil"`, "provides.setup.path", true},
	{"too long", `"/einrichten"`, `"/` + strings.Repeat("a", 128) + `"`, "provides.setup.path", true},
	{"core right", `"right": "xx.verwalten"`, `"right": "core.members.read"`, `provides.setup.right "core.members.read" is not in provides.rights`, false},
	{"foreign right", `"right": "xx.verwalten"`, `"right": "yy.verwalten"`, `provides.setup.right "yy.verwalten" is not in provides.rights`, false},
	{"right not listed", `"right": "xx.verwalten"`, `"right": "xx.schreiben"`, `provides.setup.right "xx.schreiben" is not in provides.rights`, false},
	{"no right", `, "right": "xx.verwalten"`, ``, "provides.setup.right", true},
}

func TestSetup(t *testing.T) {
	for _, tc := range setupCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withSetup, tc.from, tc.to, 1)
			if tc.from != "" && src == withSetup {
				t.Fatalf("%q not found", tc.from)
			}
			m, err := Parse([]byte(src))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.name == "valid" && (m.Provides.Setup == nil || m.Provides.Setup.Path != "/einrichten" || m.Provides.Setup.Right != "xx.verwalten") {
					t.Fatalf("setup = %+v", m.Provides.Setup)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

// The editor schema accepts and refuses the same setup as the core, as
// far as a schema can tell.
func TestSchemaMatchesSetup(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range setupCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withSetup, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// ParseInstalled leaves out an invalid setup and names it in ignored; the
// module stays installed without a wizard.
func TestParseInstalledSetup(t *testing.T) {
	for _, tc := range setupCases {
		if tc.from == "" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			m, ignored, err := ParseInstalled([]byte(strings.Replace(withSetup, tc.from, tc.to, 1)))
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if tc.wantErr == "" {
				if len(ignored) != 0 {
					t.Fatalf("ignored = %v", ignored)
				}
				return
			}
			if m.Provides.Setup != nil || !slices.Equal(ignored, []string{"provides.setup"}) {
				t.Fatalf("setup = %+v, ignored = %v", m.Provides.Setup, ignored)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
		})
	}
}

// The manifests of the modules in the repository stay valid; only the
// fees offer a wizard (B4b-ii).
func TestModuleManifestsSetup(t *testing.T) {
	for id, want := range map[string]*Setup{
		"imkerei":   nil,
		"chat":      nil,
		"beitraege": {Path: "/einrichten", Right: "beitraege.einrichten"},
	} {
		m, err := Load(filepath.Join("..", "..", "..", "modules", id, "module.json"))
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if (m.Provides.Setup == nil) != (want == nil) || want != nil && *m.Provides.Setup != *want {
			t.Fatalf("%s: setup = %+v, want %+v", id, m.Provides.Setup, want)
		}
	}
}

func TestValidSetupPath(t *testing.T) {
	for p, want := range map[string]bool{
		"/": true, "/a": true, "/a/b/": true, "/A_b-9": true,
		"": false, "a": false, "//": false, "/a//": false, "/..": false, "/a.b": false,
		"/a b": false, "/ä": false, "/a\n": false, "/" + strings.Repeat("x", 128): false,
	} {
		if got := ValidSetupPath(p); got != want {
			t.Errorf("ValidSetupPath(%q) = %v, want %v", p, got, want)
		}
	}
}
