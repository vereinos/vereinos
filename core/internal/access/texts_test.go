package access

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// uiText returns the text under the dotted key in a locale of the web UI, or "".
func uiText(locale map[string]any, key string) string {
	var cur any = locale
	for _, part := range strings.Split(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[part]
	}
	s, _ := cur.(string)
	return s
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// Every core right and every permission a module may ask for has a text in
// plain words in de and en: the surface never shows the bare ID instead
// (factory/entwurf-personen/entwurf.md, decision 2).
func TestRightsHaveTexts(t *testing.T) {
	var schema struct {
		Properties struct {
			Permissions struct {
				Items struct {
					Enum []string `json:"enum"`
				} `json:"items"`
			} `json:"permissions"`
		} `json:"properties"`
	}
	readJSON(t, "../../../sdk/module.schema.json", &schema)
	permissions := schema.Properties.Permissions.Items.Enum
	if len(permissions) == 0 {
		t.Fatal("no permissions in sdk/module.schema.json")
	}
	for _, lang := range []string{"de", "en"} {
		var locale map[string]any
		readJSON(t, "../../../web/app/src/locales/"+lang+".json", &locale)
		for _, r := range CoreRights() {
			key := strings.ReplaceAll(string(r), ".", "_")
			for _, k := range []string{"roles.right." + key, "roles.rightShort." + key} {
				if strings.TrimSpace(uiText(locale, k)) == "" {
					t.Errorf("%s.json: no text for %s (%s)", lang, r, k)
				}
			}
		}
		for _, p := range permissions {
			k := "modules.permissions." + strings.ReplaceAll(p, ".", "_")
			if strings.TrimSpace(uiText(locale, k)) == "" {
				t.Errorf("%s.json: no text for the permission %s (%s)", lang, p, k)
			}
		}
	}
}

func TestUIText(t *testing.T) {
	locale := map[string]any{"a": map[string]any{"b": "text", "c": map[string]any{}}}
	for _, tt := range []struct{ key, want string }{
		{"a.b", "text"},
		{"a.c", ""},
		{"a.x", ""},
		{"a.b.c", ""},
	} {
		if got := uiText(locale, tt.key); got != tt.want {
			t.Errorf("uiText(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}
