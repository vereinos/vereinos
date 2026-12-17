package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const withBrowserOrigins = `{
  "id": "xx",
  "version": "2026.12.0",
  "name": {"en": "X"},
  "image": "ghcr.io/vereinos/vereinos-xx",
  "browser_origins": ["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"],
  "permissions": [],
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

// browserOriginCases change withBrowserOrigins; wantErr is empty for a
// valid manifest. schema is false where the editor schema cannot see the
// problem.
var browserOriginCases = []struct {
	name, from, to, wantErr string
	schema                  bool
}{
	{"valid", "", "", "", true},
	{"without", `"browser_origins": ["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"],`, ``, "", true},
	{"with port", `"https://tile.openstreetmap.org"`, `"https://tiles.example.org:8443"`, "", true},
	{"digits in a label", `"https://tile.openstreetmap.org"`, `"https://a1.tile-2.example"`, "", true},
	{"empty", `["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"]`, `[]`, "browser_origins: 1–4 origins, got 0", true},
	{"five", `"https://nominatim.openstreetmap.org"]`, `"https://a.example.org", "https://b.example.org", "https://c.example.org", "https://d.example.org"]`, "browser_origins: 1–4 origins, got 5", true},
	{"twice", `"https://nominatim.openstreetmap.org"`, `"https://tile.openstreetmap.org"`, `"https://tile.openstreetmap.org" is listed twice`, true},
	{"http", `"https://tile.openstreetmap.org"`, `"http://tile.openstreetmap.org"`, `"http://tile.openstreetmap.org" must be`, true},
	{"wildcard", `"https://tile.openstreetmap.org"`, `"https://*.x.org"`, `"https://*.x.org" must be`, true},
	{"IP address", `"https://tile.openstreetmap.org"`, `"https://10.0.0.1"`, `"https://10.0.0.1" must be`, true},
	{"IPv6 address", `"https://tile.openstreetmap.org"`, `"https://[::1]"`, `must be`, true},
	{"localhost", `"https://tile.openstreetmap.org"`, `"https://localhost"`, `"https://localhost" must be`, true},
	{"localhost with port", `"https://tile.openstreetmap.org"`, `"https://localhost:8443"`, `must be`, true},
	{"subdomain of localhost", `"https://tile.openstreetmap.org"`, `"https://evil.localhost"`, `must be`, false},
	{"path", `"https://tile.openstreetmap.org"`, `"https://tile.openstreetmap.org/x"`, `must be`, true},
	{"slash", `"https://tile.openstreetmap.org"`, `"https://tile.openstreetmap.org/"`, `must be`, true},
	{"query", `"https://tile.openstreetmap.org"`, `"https://tile.openstreetmap.org?x"`, `must be`, true},
	{"user", `"https://tile.openstreetmap.org"`, `"https://a@tile.openstreetmap.org"`, `must be`, true},
	{"uppercase", `"https://tile.openstreetmap.org"`, `"https://Tile.openstreetmap.org"`, `must be`, true},
	{"space", `"https://tile.openstreetmap.org"`, `"https://tile.openstreetmap.org 'unsafe-eval'"`, `must be`, true},
	{"semicolon", `"https://tile.openstreetmap.org"`, `"https://tile.openstreetmap.org;script-src"`, `must be`, true},
	{"single label", `"https://tile.openstreetmap.org"`, `"https://intranet"`, `must be`, true},
	{"empty label", `"https://tile.openstreetmap.org"`, `"https://tile..org"`, `must be`, true},
	{"trailing dot", `"https://tile.openstreetmap.org"`, `"https://tile.org."`, `must be`, true},
	{"dash at the end of a label", `"https://tile.openstreetmap.org"`, `"https://tile-.org"`, `must be`, true},
	{"port 0", `"https://tile.openstreetmap.org"`, `"https://tile.org:0"`, `must be`, true},
	{"port with leading zero", `"https://tile.openstreetmap.org"`, `"https://tile.org:0443"`, `must be`, true},
	{"port too high", `"https://tile.openstreetmap.org"`, `"https://tile.org:65536"`, `must be`, false},
	{"empty port", `"https://tile.openstreetmap.org"`, `"https://tile.org:"`, `must be`, true},
	{"long label", `"https://tile.openstreetmap.org"`, `"https://` + strings.Repeat("a", 64) + `.org"`, `must be`, true},
	{"long name", `"https://tile.openstreetmap.org"`, `"https://` + strings.Repeat("a.", 126) + `org"`, `must be`, false},
	{"not a list", `["https://tile.openstreetmap.org", "https://nominatim.openstreetmap.org"]`, `"https://tile.openstreetmap.org"`, "manifest:", true},
}

func TestBrowserOrigins(t *testing.T) {
	for _, tc := range browserOriginCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(strings.Replace(withBrowserOrigins, tc.from, tc.to, 1)))
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("error %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidBrowserOrigins(t *testing.T) {
	for _, tc := range []struct {
		list []string
		want bool
	}{
		{nil, true},
		{[]string{}, true},
		{[]string{"https://tile.openstreetmap.org"}, true},
		{[]string{"https://a.org", "https://a.org"}, false},
		{[]string{"http://a.org"}, false},
		{[]string{"https://a.org", "https://b.org", "https://c.org", "https://d.org", "https://e.org"}, false},
	} {
		if got := ValidBrowserOrigins(tc.list); got != tc.want {
			t.Errorf("ValidBrowserOrigins(%q) = %v, want %v", tc.list, got, tc.want)
		}
	}
}

// The editor schema accepts and refuses the same browser_origins as the
// core, as far as a schema can tell.
func TestSchemaMatchesBrowserOrigins(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range browserOriginCases {
		if !tc.schema {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(withBrowserOrigins, tc.from, tc.to, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != (tc.wantErr == "") {
				t.Fatalf("schema ok = %v, core ok = %v: %v", ok, tc.wantErr == "", problems)
			}
		})
	}
}
