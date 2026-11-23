package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

const withTiles = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "permissions": ["core.tiles.write"],
  "provides": {"rights": [], "tiles": {"types": ["count", "event"]}},
  "resources": {"memory_mb": 256, "cpu": 0.5}
}`

// tileCases are manifests built from withTiles; ok tells whether both the
// core and sdk/module.schema.json accept them.
var tileCases = []struct {
	name, from, to, wantErr string
}{
	{"valid", ``, ``, ""},
	{"all types", `["count", "event"]`, `["count", "list", "event"]`, ""},
	{"without permission", `["core.tiles.write"]`, `["core.notifications.send"]`, `provides.tiles: needs the permission "core.tiles.write"`},
	{"no permissions", `["core.tiles.write"]`, `[]`, `needs the permission "core.tiles.write"`},
	{"empty types", `["count", "event"]`, `[]`, `provides.tiles.types: at least one`},
	{"duplicate type", `["count", "event"]`, `["count", "count"]`, `"count" is listed twice`},
	{"unknown type", `["count", "event"]`, `["count", "chart"]`, `unknown type "chart"`},
	{"unknown field", `{"types"`, `{"progress": true, "types"`, `unknown field`},
}

func TestTileTypes(t *testing.T) {
	for _, tc := range tileCases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse([]byte(strings.Replace(withTiles, tc.from, tc.to, 1)))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if !m.HasTileType("count") || m.HasTileType("chart") {
					t.Fatalf("types = %+v", m.Provides.Tiles)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
	// Without provides.tiles: no types, nothing in the stored JSON.
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if plain.HasTileType("count") {
		t.Fatal("manifest without provides.tiles has a tile type")
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "tiles") {
		t.Fatalf("stored manifest without tiles: %s", data)
	}
	// The permission alone is fine (a module may send later).
	if _, err := Parse([]byte(strings.Replace(valid, `["core.members.read"]`, `["core.tiles.write"]`, 1))); err != nil {
		t.Fatal(err)
	}
}

// The editor schema accepts and refuses the same tile manifests as the core
// and lists the same permissions and tile types.
func TestSchemaMatchesTiles(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	props := schema["properties"].(map[string]any)
	var perms []string
	for _, p := range props["permissions"].(map[string]any)["items"].(map[string]any)["enum"].([]any) {
		perms = append(perms, p.(string))
	}
	var core []string
	for p := range CorePermissions {
		core = append(core, p)
	}
	if slices.Sort(perms); !slices.Equal(perms, slices.Sorted(slices.Values(core))) {
		t.Errorf("schema permissions %v, core %v", perms, slices.Sorted(slices.Values(core)))
	}
	types := props["provides"].(map[string]any)["properties"].(map[string]any)["tiles"].(map[string]any)["properties"].(map[string]any)["types"].(map[string]any)["items"].(map[string]any)["enum"].([]any)
	if fmt.Sprint(types) != fmt.Sprint(TileTypes) {
		t.Errorf("schema tile types %v, core %v", types, TileTypes)
	}
	for _, tc := range tileCases {
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withTiles, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}

// validateSchema checks doc against the JSON Schema keywords the module
// schema uses, enough to compare it with the core; it is no general
// validator. It returns the paths that fail.
func validateSchema(s map[string]any, doc any, path string) []string {
	var out []string
	fail := func(what string) { out = append(out, path+": "+what) }
	if ref, ok := s["$ref"].(string); ok {
		out = append(out, validateSchema(schemaDef(ref), doc, path)...)
	}
	if typ, ok := s["type"].(string); ok && !schemaType(typ, doc) {
		fail("type " + typ)
		return out
	}
	if enum, ok := s["enum"].([]any); ok && !slices.ContainsFunc(enum, func(v any) bool { return reflect.DeepEqual(v, doc) }) {
		fail("enum")
	}
	if c, ok := s["const"]; ok && !reflect.DeepEqual(c, doc) {
		fail("const")
	}
	if not, ok := s["not"].(map[string]any); ok && len(validateSchema(not, doc, path)) == 0 {
		fail("not")
	}
	if str, ok := doc.(string); ok {
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(goPattern(p)).MatchString(str) {
			fail("pattern")
		}
		n := len([]rune(str))
		if v, ok := s["minLength"].(float64); ok && float64(n) < v {
			fail("minLength")
		}
		if v, ok := s["maxLength"].(float64); ok && float64(n) > v {
			fail("maxLength")
		}
	}
	if num, ok := doc.(float64); ok {
		if v, ok := s["minimum"].(float64); ok && num < v {
			fail("minimum")
		}
		if v, ok := s["maximum"].(float64); ok && num > v {
			fail("maximum")
		}
		if v, ok := s["exclusiveMinimum"].(float64); ok && num <= v {
			fail("exclusiveMinimum")
		}
	}
	if arr, ok := doc.([]any); ok {
		if v, ok := s["minItems"].(float64); ok && float64(len(arr)) < v {
			fail("minItems")
		}
		if v, ok := s["maxItems"].(float64); ok && float64(len(arr)) > v {
			fail("maxItems")
		}
		if s["uniqueItems"] == true {
			for i := range arr {
				for j := range i {
					if reflect.DeepEqual(arr[i], arr[j]) {
						fail("uniqueItems")
					}
				}
			}
		}
		if items, ok := s["items"].(map[string]any); ok {
			for i, v := range arr {
				out = append(out, validateSchema(items, v, fmt.Sprintf("%s/%d", path, i))...)
			}
		}
		if c, ok := s["contains"].(map[string]any); ok && !slices.ContainsFunc(arr, func(v any) bool { return len(validateSchema(c, v, path)) == 0 }) {
			fail("contains")
		}
	}
	if obj, ok := doc.(map[string]any); ok {
		props, _ := s["properties"].(map[string]any)
		if v, ok := s["maxProperties"].(float64); ok && float64(len(obj)) > v {
			fail("maxProperties")
		}
		if names, ok := s["propertyNames"].(map[string]any); ok {
			for k := range obj {
				out = append(out, validateSchema(names, k, path+"/"+k)...)
			}
		}
		for _, r := range anySlice(s["required"]) {
			if _, ok := obj[r.(string)]; !ok {
				fail("required " + r.(string))
			}
		}
		for k, v := range obj {
			if ps, ok := props[k].(map[string]any); ok {
				out = append(out, validateSchema(ps, v, path+"/"+k)...)
				continue
			}
			switch ap := s["additionalProperties"].(type) {
			case bool:
				if !ap {
					fail("additional property " + k)
				}
			case map[string]any:
				out = append(out, validateSchema(ap, v, path+"/"+k)...)
			}
		}
	}
	if cond, ok := s["if"].(map[string]any); ok && len(validateSchema(cond, doc, path)) == 0 {
		if then, ok := s["then"].(map[string]any); ok {
			out = append(out, validateSchema(then, doc, path)...)
		}
	}
	for _, sub := range anySlice(s["allOf"]) {
		if m, ok := sub.(map[string]any); ok {
			out = append(out, validateSchema(m, doc, path)...)
		}
	}
	return out
}

// schemaDef returns the schema ref points to, "#/$defs/<name>" of
// sdk/module.schema.json, the only kind of $ref it uses.
func schemaDef(ref string) map[string]any {
	name, ok := strings.CutPrefix(ref, "#/$defs/")
	if !ok {
		panic("unsupported $ref " + ref)
	}
	def, ok := moduleSchema()["$defs"].(map[string]any)[name].(map[string]any)
	if !ok {
		panic("unknown $ref " + ref)
	}
	return def
}

// moduleSchema is sdk/module.schema.json, read once.
var moduleSchema = sync.OnceValue(func() map[string]any {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		panic(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		panic(err)
	}
	return schema
})

func anySlice(v any) []any { s, _ := v.([]any); return s }

func schemaType(typ string, v any) bool {
	switch typ {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "number":
		_, ok := v.(float64)
		return ok
	case "integer":
		f, ok := v.(float64)
		return ok && f == float64(int64(f))
	}
	return false
}

// goPattern turns the \uXXXX escapes of ECMA-262 into RE2 syntax.
func goPattern(p string) string {
	return regexp.MustCompile(`\\u([0-9A-Fa-f]{4})`).ReplaceAllString(p, `\x{$1}`)
}
