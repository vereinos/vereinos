package manifest

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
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

// A manifest stored before the label rules keeps working: ParseInstalled
// leaves out only the names that break them, Parse (install, update)
// still refuses the manifest. Every other problem stays an error.
func TestParseInstalled(t *testing.T) {
	long := strings.Repeat("a", 65)
	for _, tc := range []struct {
		name, from, to string
		wantName       map[string]string
		wantRightNames int
		wantIgnored    []string
		wantErr        string
	}{
		{name: "valid", wantName: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, wantRightNames: 1},
		{name: "bidi English name", from: `"en": "Beekeeping"`, to: `"en": "Verein‮ (Kern)"`, wantName: map[string]string{"en": "imkerei"}, wantRightNames: 1, wantIgnored: []string{"name"}},
		{name: "too long English name", from: `"en": "Beekeeping"`, to: `"en": "` + long + `"`, wantName: map[string]string{"en": "imkerei"}, wantRightNames: 1, wantIgnored: []string{"name"}},
		{name: "too long German name", from: `"de": "Imkerei"`, to: `"de": "` + long + `"`, wantName: map[string]string{"en": "Beekeeping"}, wantRightNames: 1, wantIgnored: []string{"name"}},
		{name: "bidi right name", from: `"View apiaries"`, to: `"View‮apiaries"`, wantName: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, wantIgnored: []string{"provides.right_names"}},
		{name: "right name of an unknown right", from: `"imkerei.staende.lesen": {`, to: `"imkerei.voelker.lesen": {`, wantName: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, wantIgnored: []string{"provides.right_names"}},
		// Refused before validLabel: stays refused.
		{name: "empty English name", from: `"en": "Beekeeping"`, to: `"en": ""`, wantErr: `name: the name in "en"`},
		{name: "without English name", from: `, "en": "Beekeeping"`, to: ``, wantErr: `an English name ("en") is required`},
		{name: "invalid version", from: `"2026.10.0"`, to: `"1.0"`, wantErr: "calendar version"},
		{name: "foreign right", from: `"imkerei.staende.schreiben"]`, to: `"imkerei.staende.schreiben", "core.members.read"]`, wantErr: "must be lowercase and start with"},
		{name: "unknown field", from: `"permissions": []`, to: `"permissions": [], "extra": 1`, wantErr: "unknown field"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withRightNames, tc.from, tc.to, 1)
			if tc.from != "" && src == withRightNames {
				t.Fatalf("%q not found", tc.from)
			}
			m, ignored, err := ParseInstalled([]byte(src))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ParseInstalled = %v, want error containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if !maps.Equal(m.Name, tc.wantName) || len(m.Provides.RightNames) != tc.wantRightNames || !slices.Equal(ignored, tc.wantIgnored) {
				t.Fatalf("name = %v, right names = %v, ignored = %v", m.Name, m.Provides.RightNames, ignored)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
			if _, err := Parse([]byte(src)); (err == nil) != (len(tc.wantIgnored) == 0) {
				t.Fatalf("Parse = %v, want an error exactly when names were ignored", err)
			}
		})
	}
}
