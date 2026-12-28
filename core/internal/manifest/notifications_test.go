package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// The manifests in sdk/testdata/notifications, like those of
// sdk/testdata/mail (TestMailKindsTestdata): the core and
// sdk/module.schema.json agree on all but the two cases schemaAccepts
// marks, which JSON Schema cannot express.
func TestNotificationKindsTestdata(t *testing.T) {
	schema := moduleSchema()
	dir := filepath.Join("..", "..", "..", "sdk", "testdata", "notifications")
	cases := []struct {
		file, wantErr string
		schemaAccepts bool
	}{
		{"ok/kinds.json", "", false},
		{"refused/without-permission.json", `provides.notifications: needs the permission "core.notifications.send"`, false},
		{"refused/duplicate.json", `kind "task.due" is listed twice`, false},
		{"refused/too-many.json", "at most 50 kinds, got 51", false},
		{"refused/kind.json", `kind "Task": 1–64 characters`, false},
		{"refused/name.json", `the name in "en" must have 1–64 characters`, false},
		{"refused/name-blank.json", `the name in "de" must have 1–64 characters, not only spaces`, false},
		{"refused/name-missing.json", `the name in "de" must have 1–64 characters`, false},
		{"refused/other-language.json", `names in de and en only, not "fr"`, false},
		{"refused/name-format.json", `the name in "de" must have 1–64 characters`, false},
		{"refused/duplicate-kind-other-name.json", `kind "task.due" is listed twice`, true},
		{"refused/name-format-astral.json", `the name in "en" must have 1–64 characters`, true},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join(dir, filepath.FromSlash(tc.file))
			_, err := Load(path)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("Load: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("Load = %v, want %q", err, tc.wantErr)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var doc any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "" || tc.schemaAccepts) {
				t.Fatalf("schema ok = %v, want %v: %v", ok, tc.wantErr == "" || tc.schemaAccepts, problems)
			}
		})
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil || len(matches) != len(cases) {
		t.Fatalf("testdata %v: %v", matches, err)
	}
}

// An installed manifest whose notification names broke only the newer
// rules stays valid: other languages are left out, an invalid name
// becomes the kind.
func TestParseInstalledNotificationNames(t *testing.T) {
	data := strings.Replace(withNotifications, `{"de": "Füttern", "en": "Feeding"}`, `{"de": "Füt​tern", "en": "Feeding", "fr": "Nourrir"}`, 1)
	if _, err := Parse([]byte(data)); err == nil {
		t.Fatal("Parse accepts the old names")
	}
	m, ignored, err := ParseInstalled([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(ignored) != 1 || ignored[0] != "provides.notifications" {
		t.Fatalf("ignored = %v", ignored)
	}
	got := m.Provides.Notifications[1].Name
	if len(got) != 2 || got["de"] != "feed" || got["en"] != "Feeding" {
		t.Fatalf("names = %v", got)
	}
	if _, ignored, err := ParseInstalled([]byte(withNotifications)); err != nil || len(ignored) != 0 {
		t.Fatalf("valid names: %v %v", ignored, err)
	}
}

// labelPattern is the pattern of $defs/text of sdk/module.schema.json,
// which $defs/label and the texts of provides.imports refer to.
func labelPattern(t *testing.T) string {
	t.Helper()
	p, ok := schemaDef("#/$defs/text")["pattern"].(string)
	if !ok {
		t.Fatal("$defs/text has no pattern")
	}
	return p
}

// The pattern of the names is written once, under $defs, and every name
// of provides.mail, provides.notifications and provides.ledger refers to
// it.
func TestLabelPatternOnce(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Its start with the first format character, as written in the file.
	if n := strings.Count(string(raw), `"pattern": "^[^\\u0000-\\u001F\\u007F-\\u009F\\u00AD`); n != 1 {
		t.Fatalf("the label pattern is written %d times", n)
	}
	if n := strings.Count(string(raw), `"$ref": "#/$defs/label"`); n != 6 {
		t.Fatalf("%d references to $defs/label, want 6 (de and en of mail, notifications and ledger)", n)
	}
}

// The format characters the pattern excludes are exactly unicode.Cf of
// the Basic Multilingual Plane; the core refuses those beyond it too.
func TestLabelPatternFormatCharacters(t *testing.T) {
	p := labelPattern(t)
	// The first class of the pattern: any character but a control or
	// format character.
	end := strings.Index(p, "]")
	if !strings.HasPrefix(p, "^[^") || end < 0 {
		t.Fatalf("pattern %q", p)
	}
	class := regexp.MustCompile("^" + goPattern(p[1:end+1]) + "$")
	for r := rune(0); r <= 0xFFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		excluded := !class.MatchString(string(r))
		want := unicode.Is(unicode.Cf, r) || unicode.IsControl(r)
		if excluded != want {
			t.Errorf("U+%04X: excluded %v, want %v", r, excluded, want)
		}
	}
}
