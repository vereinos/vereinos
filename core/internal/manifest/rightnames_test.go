package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const withRightNames = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "permissions": [],
  "provides": {
    "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"],
    "right_names": {"imkerei.staende.lesen": {"de": "Stände ansehen", "en": "View apiaries"}}
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// nameCases change the module name or the right names of withRightNames;
// wantErr is empty for a valid
// manifest. schema is false where the editor schema cannot see the
// problem (the core checks it).
var nameCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"names of every right", `"en": "View apiaries"}}`, `"en": "View apiaries"}, "imkerei.staende.schreiben": {"de": "Stände pflegen", "en": "Edit apiaries"}}`, "", true},
	{"64 characters", `"Stände ansehen"`, `"` + strings.Repeat("ä", 64) + `"`, "", true},
	{"unknown right", `"imkerei.staende.lesen": {`, `"imkerei.voelker.lesen": {`, `"imkerei.voelker.lesen" is not in provides.rights`, false},
	{"foreign right", `"imkerei.staende.lesen": {`, `"core.members.read": {`, `"core.members.read" is not in provides.rights`, false},
	{"without de", `"de": "Stände ansehen", `, ``, `a name in "de" is required`, true},
	{"without en", `, "en": "View apiaries"`, ``, `a name in "en" is required`, true},
	{"empty name", `"Stände ansehen"`, `""`, `the name in "de" must have 1–64 characters`, true},
	{"too long", `"View apiaries"`, `"` + strings.Repeat("a", 65) + `"`, `the name in "en" must have 1–64 characters`, true},
	{"control character", `"View apiaries"`, `"View\napiaries"`, `no control or format characters`, true},
	{"C1 control character", `"View apiaries"`, `"View\u0085apiaries"`, `no control or format characters`, true},
	{"format character", `"View apiaries"`, `"View‮apiaries"`, `no control or format characters`, false},
	{"zero width space", `"Stände ansehen"`, `"Stände​ansehen"`, `no control or format characters`, false},
	{"other language", `"en": "View apiaries"`, `"en": "View apiaries", "fr": "Voir"`, `name in "fr": only de and en`, true},
	{"only spaces", `"View apiaries"`, `"   "`, `the name in "en" must have 1–64 characters, not only spaces`, true},
	{"only no-break spaces", `"View apiaries"`, `"\u00a0\u3000"`, `not only spaces`, false},
	{"spaces around", `"View apiaries"`, `" View apiaries "`, "", true},
	{"module name 64 characters", `"de": "Imkerei"`, `"de": "` + strings.Repeat("ä", 64) + `"`, "", true},
	{"module name in another language", `"en": "Beekeeping"`, `"en": "Beekeeping", "fr": "Apiculture"`, "", true},
	{"module name without en", `, "en": "Beekeeping"`, ``, `an English name ("en") is required`, true},
	{"module name empty", `"en": "Beekeeping"`, `"en": ""`, `name: the name in "en" must have 1–64 characters`, true},
	{"module name only spaces", `"de": "Imkerei"`, `"de": "  "`, `name: the name in "de" must have 1–64 characters`, true},
	{"module name too long", `"en": "Beekeeping"`, `"en": "` + strings.Repeat("a", 65) + `"`, `name: the name in "en"`, true},
	{"module name control character", `"de": "Imkerei"`, `"de": "Imk\terei"`, `name: the name in "de"`, true},
	{"module name format character", `"de": "Imkerei"`, `"de": "Verein\u202e (Kern)"`, `name: the name in "de"`, false},
	{"not an object", `"right_names": {"imkerei.staende.lesen": {"de": "Stände ansehen", "en": "View apiaries"}}`, `"right_names": {"imkerei.staende.lesen": "Stände"}`, "cannot unmarshal", true},
}

func TestRightNames(t *testing.T) {
	m, err := Parse([]byte(withRightNames))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Provides.RightNames["imkerei.staende.lesen"]["de"]; got != "Stände ansehen" {
		t.Fatalf("name = %q", got)
	}
	// A manifest stored as JSON (oidc_clients) parses again.
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	// Without names the manifest stays valid and the field stays out.
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "right_names") {
		t.Fatalf("stored manifest without names: %s", data)
	}

	for _, tc := range nameCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withRightNames, tc.from, tc.to, 1)
			if src == withRightNames {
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

// The editor schema accepts and refuses the same names as the core, as far
// as a schema can tell.
func TestSchemaMatchesRightNames(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range nameCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withRightNames, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}
