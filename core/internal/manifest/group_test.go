package manifest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// withGroup carries the example of the specification (F9).
const withGroup = `{
  "id": "finanzen",
  "version": "2026.11.0",
  "name": {"de": "Finanzen", "en": "Finances"},
  "image": "codeberg.org/oerm/vereinos-finanzen",
  "permissions": [],
  "provides": {
    "rights": ["finanzen.lesen"],
    "group": {"id": "finanzen", "pages": [{"path": "/", "label": {"de": "Kassenbuch", "en": "Cash book"}, "icon": "list", "order": 10}]}
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

const groupPage = `{"path": "/", "label": {"de": "Kassenbuch", "en": "Cash book"}, "icon": "list", "order": 10}`

func pages(n int) string {
	var ps []string
	for i := range n {
		ps = append(ps, fmt.Sprintf(`{"path": "/p%d", "label": {"de": "S%d", "en": "P%d"}, "order": %d}`, i, i, i, i))
	}
	return strings.Join(ps, ", ")
}

// groupCases change withGroup; wantErr is empty for a valid manifest.
// schema is false where the editor schema cannot see the problem.
// decode is true where the decoder already refuses the manifest, so
// ParseInstalled cannot keep it either.
var groupCases = []struct {
	name, from, to, wantErr string
	schema, decode          bool
}{
	{"valid", "", "", "", true, false},
	{"without", `,
    "group": {"id": "finanzen", "pages": [` + groupPage + `]}`, ``, "", true, false},
	{"without icon", `, "icon": "list"`, ``, "", true, false},
	{"six pages", groupPage, pages(6), "", true, false},
	{"nested path", `"path": "/"`, `"path": "/jahr/2026_a-b.c~d/"`, "", true, false},
	{"dots in a name", `"path": "/"`, `"path": "/a..b"`, "", true, false},
	{"other group", `"id": "finanzen", "pages"`, `"id": "verein-x", "pages"`, "", true, false},
	{"seven pages", groupPage, pages(7), "provides.group.pages: 1–6 pages, got 7", true, false},
	{"no pages", groupPage, ``, "provides.group.pages: 1–6 pages, got 0", true, false},
	{"no leading slash", `"path": "/"`, `"path": "kasse"`, "provides.group.pages[0]: path", true, false},
	{"double slash", `"path": "/"`, `"path": "//x"`, "provides.group.pages[0]: path", false, false},
	{"dot dot", `"path": "/"`, `"path": "/a/../b"`, "provides.group.pages[0]: path", false, false},
	{"dot dot at the end", `"path": "/"`, `"path": "/a/.."`, "provides.group.pages[0]: path", false, false},
	{"query", `"path": "/"`, `"path": "/a?b"`, "provides.group.pages[0]: path", true, false},
	{"too long", `"path": "/"`, `"path": "/` + strings.Repeat("a", 200) + `"`, "provides.group.pages[0]: path", true, false},
	{"duplicate path", groupPage, groupPage + ", " + groupPage, `provides.group.pages[1]: path "/" is listed twice`, false, false},
	{"unknown icon", `"icon": "list"`, `"icon": "rocket"`, `provides.group.pages[0]: icon "rocket"`, true, false},
	{"no label en", `, "en": "Cash book"`, ``, `provides.group.pages[0]: label "en"`, true, false},
	{"empty label", `"de": "Kassenbuch"`, `"de": ""`, `provides.group.pages[0]: label "de"`, true, false},
	{"label of spaces", `"de": "Kassenbuch"`, `"de": "   "`, `provides.group.pages[0]: label "de"`, false, false},
	{"label with bidi override", `"de": "Kassenbuch"`, `"de": "Kasse‮buch"`, `provides.group.pages[0]: label "de"`, false, false},
	{"label too long", `"de": "Kassenbuch"`, `"de": "` + strings.Repeat("a", 41) + `"`, `provides.group.pages[0]: label "de"`, true, false},
	{"order too high", `"order": 10`, `"order": 1000`, "provides.group.pages[0]: order 1000", true, false},
	{"negative order", `"order": 10`, `"order": -1`, "provides.group.pages[0]: order -1", true, false},
	{"bad id", `"id": "finanzen", "pages"`, `"id": "Finanzen", "pages"`, `provides.group.id "Finanzen"`, true, false},
	{"unknown field in a page", `"order": 10}`, `"order": 10, "right": "finanzen.lesen"}`, "unknown field", true, true},
	{"unknown field in a label", `"en": "Cash book"}`, `"en": "Cash book", "fr": "Livre"}`, "unknown field", true, true},
	{"unknown field in the group", `"id": "finanzen", "pages"`, `"id": "finanzen", "anchor": true, "pages"`, "unknown field", true, true},
}

func TestGroup(t *testing.T) {
	for _, tc := range groupCases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(withGroup, tc.from, tc.to, 1)
			if tc.from != "" && src == withGroup {
				t.Fatalf("%q not found", tc.from)
			}
			m, err := Parse([]byte(src))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.name == "valid" {
					want := GroupProvides{ID: "finanzen", Pages: []GroupPage{{Path: "/", Label: GroupLabel{DE: "Kassenbuch", EN: "Cash book"}, Icon: "list", Order: 10}}}
					if m.Provides.Group == nil || !slices.Equal(m.Provides.Group.Pages, want.Pages) || m.Provides.Group.ID != want.ID {
						t.Fatalf("group = %+v", m.Provides.Group)
					}
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	// Without provides.group nothing about it is stored.
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "group") {
		t.Fatalf("stored manifest without group: %s", data)
	}
}

// The editor schema accepts and refuses the same groups as the core, as
// far as a schema can tell, and lists the same symbols.
func TestSchemaMatchesGroup(t *testing.T) {
	schema := moduleSchema()
	icons := schema["properties"].(map[string]any)["provides"].(map[string]any)["properties"].(map[string]any)["group"].(map[string]any)["properties"].(map[string]any)["pages"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["icon"].(map[string]any)["enum"].([]any)
	if fmt.Sprint(icons) != fmt.Sprint(GroupIcons) {
		t.Errorf("schema icons %v, core %v", icons, GroupIcons)
	}
	for _, tc := range groupCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withGroup, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// ParseInstalled leaves out an invalid group and names it in ignored; the
// module stays installed and shows no group pages.
func TestParseInstalledGroup(t *testing.T) {
	for _, tc := range groupCases {
		if tc.from == "" || tc.decode {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			m, ignored, err := ParseInstalled([]byte(strings.Replace(withGroup, tc.from, tc.to, 1)))
			if err != nil {
				t.Fatalf("ParseInstalled: %v", err)
			}
			if tc.wantErr == "" {
				if len(ignored) != 0 {
					t.Fatalf("ignored = %v", ignored)
				}
				return
			}
			if m.Provides.Group != nil || !slices.Equal(ignored, []string{"provides.group"}) {
				t.Fatalf("group = %+v, ignored = %v", m.Provides.Group, ignored)
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("the result does not validate: %v", err)
			}
		})
	}
}

func TestValidGroupPath(t *testing.T) {
	for p, want := range map[string]bool{
		"/": true, "/a": true, "/a/b/": true, "/A_b-9.~x": true, "/a..b": true, "/.": true,
		"": false, "a": false, "//": false, "/a//b": false, "/..": false, "/a/../b": false, "/../a": false,
		"/a b": false, "/ä": false, "/a\n": false, "/a?b": false, "/a#b": false, "/" + strings.Repeat("x", 200): false,
	} {
		if got := ValidGroupPath(p); got != want {
			t.Errorf("ValidGroupPath(%q) = %v, want %v", p, got, want)
		}
	}
}
