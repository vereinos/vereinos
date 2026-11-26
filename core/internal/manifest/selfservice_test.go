package manifest

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// withSelfService carries the example of the specification (K-S1).
const withSelfService = `{
  "id": "spenden",
  "version": "2026.11.0",
  "name": {"de": "Spenden", "en": "Donations"},
  "image": "codeberg.org/oerm/vereinos-spenden",
  "permissions": [],
  "provides": {
    "rights": ["spenden.lesen"],
    "self_service": {"path": "/mine", "name": {"de": "Meine Spenden", "en": "My donations"}}
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// selfServiceCases change withSelfService; wantErr is empty for a valid
// manifest. schema is false where the editor schema cannot see the
// problem; decode is true where the decoder already refuses the manifest,
// so ParseInstalled cannot keep it either.
var selfServiceCases = []struct {
	name, from, to, wantErr string
	schema, decode          bool
}{
	{"valid", "", "", "", true, false},
	{"without", `,
    "self_service": {"path": "/mine", "name": {"de": "Meine Spenden", "en": "My donations"}}`, ``, "", true, false},
	{"root", `"/mine"`, `"/"`, "", true, false},
	{"nested with slash", `"/mine"`, `"/selfservice/"`, "", true, false},
	{"longest", `"/mine"`, `"/` + strings.Repeat("a", 127) + `"`, "", true, false},
	{"longest name", `"Meine Spenden"`, `"` + strings.Repeat("ä", 40) + `"`, "", true, false},
	{"no leading slash", `"/mine"`, `"mine"`, "provides.self_service.path", true, false},
	{"empty path", `"/mine"`, `""`, "provides.self_service.path", true, false},
	{"double slash", `"/mine"`, `"//x"`, "provides.self_service.path", true, false},
	{"dot dot", `"/mine"`, `"/a/../b"`, "provides.self_service.path", true, false},
	{"dot", `"/mine"`, `"/a.b"`, "provides.self_service.path", true, false},
	{"url", `"/mine"`, `"https://x"`, "provides.self_service.path", true, false},
	{"query", `"/mine"`, `"/mine?x=1"`, "provides.self_service.path", true, false},
	{"too long", `"/mine"`, `"/` + strings.Repeat("a", 128) + `"`, "provides.self_service.path", true, false},
	{"no name en", `, "en": "My donations"`, ``, `provides.self_service.name "en"`, true, false},
	{"empty name", `"Meine Spenden"`, `""`, `provides.self_service.name "de"`, true, false},
	{"name of spaces", `"Meine Spenden"`, `"   "`, `provides.self_service.name "de"`, false, false},
	{"name too long", `"Meine Spenden"`, `"` + strings.Repeat("a", 41) + `"`, `provides.self_service.name "de"`, true, false},
	{"name with control character", `"Meine Spenden"`, `"Meine\u0007Spenden"`, `provides.self_service.name "de"`, false, false},
	{"name with bidi override", `"Meine Spenden"`, `"Meine‮Spenden"`, `provides.self_service.name "de"`, false, false},
	{"no path", `"path": "/mine", `, ``, "provides.self_service.path", true, false},
	{"list", `"self_service": {"path": "/mine", "name": {"de": "Meine Spenden", "en": "My donations"}}`, `"self_service": [{"path": "/mine", "name": {"de": "Meine Spenden", "en": "My donations"}}]`, "cannot unmarshal array", true, true},
	{"unknown field", `"path": "/mine"`, `"path": "/mine", "icon": "list"`, "unknown field", true, true},
	{"unknown field in the name", `"en": "My donations"}`, `"en": "My donations", "fr": "Mes dons"}`, "unknown field", true, true},
}

func TestSelfService(t *testing.T) {
	for _, tc := range selfServiceCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withSelfService, tc.from, tc.to, 1)
			if tc.from != "" && src == withSelfService {
				t.Fatalf("%q not found", tc.from)
			}
			m, err := Parse([]byte(src))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				want := &SelfService{Path: "/mine", Name: SelfServiceName{DE: "Meine Spenden", EN: "My donations"}}
				if tc.name == "valid" && (m.Provides.SelfService == nil || *m.Provides.SelfService != *want) {
					t.Fatalf("self_service = %+v", m.Provides.SelfService)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	// Without provides.self_service nothing about it is stored.
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "self_service") {
		t.Fatalf("stored manifest without self_service: %s", data)
	}
}

// The editor schema accepts and refuses the same pages as the core, as
// far as a schema can tell.
func TestSchemaMatchesSelfService(t *testing.T) {
	schema := moduleSchema()
	for _, tc := range selfServiceCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withSelfService, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// ParseInstalled leaves out an invalid page and names it in ignored; the
// module stays installed and shows no page for members.
func TestParseInstalledSelfService(t *testing.T) {
	for _, tc := range selfServiceCases {
		if tc.from == "" || tc.decode {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			m, ignored, err := ParseInstalled([]byte(strings.Replace(withSelfService, tc.from, tc.to, 1)))
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if tc.wantErr == "" {
				if len(ignored) != 0 {
					t.Fatalf("ignored = %v", ignored)
				}
				return
			}
			if m.Provides.SelfService != nil || !slices.Equal(ignored, []string{"provides.self_service"}) {
				t.Fatalf("self_service = %+v, ignored = %v", m.Provides.SelfService, ignored)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
		})
	}
}

// The manifests of the modules in the repository stay valid.
func TestModuleManifestsSelfService(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "modules", "*", "module.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no module manifests: %v", err)
	}
	for _, p := range paths {
		if _, err := Load(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}
