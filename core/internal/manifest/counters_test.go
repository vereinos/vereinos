package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const withCounters = `{
  "id": "chat",
  "version": "2026.10.4",
  "name": {"de": "Chat", "en": "Chat"},
  "image": "codeberg.org/oerm/vereinos-chat",
  "permissions": ["core.counters.write"],
  "provides": {"counters": ["chat"]},
  "resources": {"memory_mb": 96, "cpu": 0.5}
}`

// counterCases are manifests built from withCounters; wantErr empty means
// both the core and sdk/module.schema.json accept them (acceptance 1).
var counterCases = []struct {
	name, from, to, wantErr string
}{
	{"valid", ``, ``, ""},
	{"without permission", `["core.counters.write"]`, `["core.notifications.send"]`, `provides.counters: needs the permission "core.counters.write"`},
	{"no permissions", `["core.counters.write"]`, `[]`, `needs the permission "core.counters.write"`},
	{"unknown key", `["chat"]`, `["inbox"]`, `unknown counter "inbox"`},
	{"empty list", `["chat"]`, `[]`, `provides.counters: at least one`},
	{"duplicate key", `["chat"]`, `["chat", "chat"]`, `"chat" is listed twice`},
	{"not a list", `["chat"]`, `"chat"`, `cannot unmarshal`},
}

func TestCounters(t *testing.T) {
	for _, tc := range counterCases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse([]byte(strings.Replace(withCounters, tc.from, tc.to, 1)))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if !m.HasCounter("chat") || m.HasCounter("inbox") {
					t.Fatalf("counters = %v", m.Provides.Counters)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	// Without provides.counters: no counter, nothing in the stored JSON.
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if plain.HasCounter("chat") {
		t.Fatal("manifest without provides.counters has a counter")
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "counters") {
		t.Fatalf("stored manifest without counters: %s", data)
	}
	// The permission alone is fine (a module may declare keys later).
	if _, err := Parse([]byte(strings.Replace(valid, `["core.members.read"]`, `["core.counters.write"]`, 1))); err != nil {
		t.Fatal(err)
	}
}

// The editor schema accepts and refuses the same counter manifests as the
// core and lists the same keys.
func TestSchemaMatchesCounters(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	props := schema["properties"].(map[string]any)
	keys := props["provides"].(map[string]any)["properties"].(map[string]any)["counters"].(map[string]any)["items"].(map[string]any)["enum"].([]any)
	if fmt.Sprint(keys) != fmt.Sprint(CounterKeys) {
		t.Errorf("schema counter keys %v, core %v", keys, CounterKeys)
	}
	for _, tc := range counterCases {
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withCounters, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}
