package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const hintList = `"role_hints": [
      {"role": "imker", "name": {"de": "Imker", "en": "Beekeeper"}, "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"]},
      {"role": "imkerei-lesen", "name": {"de": "Imkerei ansehen", "en": "View beekeeping"}, "rights": ["imkerei.staende.lesen"]}
    ]`

const withRoleHints = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "permissions": [],
  "provides": {
    "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"],
    ` + hintList + `
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// roleHintCases change withRoleHints; wantErr is empty for a valid
// manifest. schema is false where the editor schema cannot see the
// problem (the core checks it).
var roleHintCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"name 64 characters", `"Imker"`, `"` + strings.Repeat("ä", 64) + `"`, "", true},
	{"admin", `"role": "imker"`, `"role": "admin"`, `role "admin" is built in or reserved`, true},
	{"reserved id", `"role": "imker"`, `"role": "rights"`, `role "rights" is built in or reserved`, true},
	{"invalid id", `"role": "imker"`, `"role": "Imker"`, `role "Imker": 2–32 characters`, true},
	{"twice", `"role": "imkerei-lesen"`, `"role": "imker"`, `role "imker" is listed twice`, false},
	{"core right", `"rights": ["imkerei.staende.lesen"]}`, `"rights": ["core.members.read"]}`, `right "core.members.read" is not in provides.rights`, false},
	{"foreign right", `"rights": ["imkerei.staende.lesen"]}`, `"rights": ["kasse.buchen"]}`, `right "kasse.buchen" is not in provides.rights`, false},
	{"right not in provides.rights", `"rights": ["imkerei.staende.lesen"]}`, `"rights": ["imkerei.voelker.lesen"]}`, `right "imkerei.voelker.lesen" is not in provides.rights`, false},
	{"right twice", `"rights": ["imkerei.staende.lesen"]}`, `"rights": ["imkerei.staende.lesen", "imkerei.staende.lesen"]}`, `right "imkerei.staende.lesen" is listed twice`, true},
	{"no rights", `"rights": ["imkerei.staende.lesen"]}`, `"rights": []}`, `1–32 rights, got 0`, true},
	{"name too long", `"Imker"`, `"` + strings.Repeat("a", 65) + `"`, `the name in "de" must have 1–64 characters`, true},
	{"only spaces", `"Beekeeper"`, `"   "`, `the name in "en" must have 1–64 characters, not only spaces`, true},
	{"control character", `"Beekeeper"`, `"Bee\nkeeper"`, `no control or format characters`, true},
	{"bidi character", `"Beekeeper"`, `"Bee‮keeper"`, `no control or format characters`, false},
	{"line separator", `"Beekeeper"`, `"Bee keeper"`, `no control or format characters`, false},
	{"without en", `, "en": "Beekeeper"`, ``, `a name in "en" is required`, true},
	{"other language", `"en": "Beekeeper"`, `"en": "Beekeeper", "fr": "Apiculteur"`, `name in "fr": only de and en`, true},
	{"empty list", hintList, `"role_hints": []`, `1–10 roles, got 0`, true},
}

func TestRoleHints(t *testing.T) {
	m, err := Parse([]byte(withRoleHints))
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := m.RoleHint("imker"); !ok || h.Name["en"] != "Beekeeper" || len(h.Rights) != 2 {
		t.Fatalf("RoleHint = %+v, %v", h, ok)
	}
	if _, ok := m.RoleHint("kasse"); ok {
		t.Fatal("RoleHint of an unknown role")
	}
	for _, tc := range roleHintCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withRoleHints, tc.from, tc.to, 1)
			if src == withRoleHints {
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

// More than MaxRoleHints roles are refused.
func TestRoleHintsLimit(t *testing.T) {
	var hints []string
	for i := range MaxRoleHints + 1 {
		hints = append(hints, `{"role": "r`+strings.Repeat("x", i+1)+`", "name": {"de": "R", "en": "R"}, "rights": ["imkerei.staende.lesen"]}`)
	}
	src := strings.Replace(withRoleHints, `"role_hints": [`, `"role_hints": [`+strings.Join(hints, ", ")+`, `, 1)
	if _, err := Parse([]byte(src)); err == nil || !strings.Contains(err.Error(), "1–10 roles, got 13") {
		t.Fatalf("err = %v", err)
	}
}

// The editor schema accepts and refuses the same suggested roles as the
// core, as far as a schema can tell.
func TestSchemaMatchesRoleHints(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range roleHintCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withRoleHints, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// ParseInstalled leaves out suggested roles that break a rule and names
// them in ignored; the rest of the manifest stays.
func TestParseInstalledRoleHints(t *testing.T) {
	for _, tc := range []struct {
		name, from, to string
		wantHints      int
		wantIgnored    []string
	}{
		{name: "valid", wantHints: 2},
		{name: "bidi name", from: `"Beekeeper"`, to: `"Bee‮keeper"`, wantIgnored: []string{"provides.role_hints"}},
		{name: "core right", from: `"rights": ["imkerei.staende.lesen"]}`, to: `"rights": ["core.members.read"]}`, wantIgnored: []string{"provides.role_hints"}},
		{name: "admin", from: `"role": "imker"`, to: `"role": "admin"`, wantIgnored: []string{"provides.role_hints"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withRoleHints, tc.from, tc.to, 1)
			m, ignored, err := ParseInstalled([]byte(src))
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if len(m.Provides.RoleHints) != tc.wantHints || !slices.Equal(ignored, tc.wantIgnored) {
				t.Fatalf("hints = %v, ignored = %v", m.Provides.RoleHints, ignored)
			}
			if len(m.Provides.Rights) != 2 {
				t.Fatalf("rights = %v", m.Provides.Rights)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
		})
	}
}

// The suggested roles of the Imkerei pass, and a manifest stored as JSON
// parses again.
func TestImkereiRoleHints(t *testing.T) {
	m, err := Load(filepath.Join("..", "..", "..", "modules", "imkerei", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := m.RoleHint("imker"); !ok || len(h.Rights) != 4 {
		t.Fatalf("imker = %+v, %v", h, ok)
	}
	if h, ok := m.RoleHint("imkerei-lesen"); !ok || !slices.Equal(h.Rights, []string{"imkerei.staende.lesen"}) {
		t.Fatalf("imkerei-lesen = %+v, %v", h, ok)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("round trip: %v", err)
	}
}
