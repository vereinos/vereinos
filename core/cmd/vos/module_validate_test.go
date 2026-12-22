package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// vos module validate checks provides.self_service like the core (K-S1).
func TestModuleValidateSelfService(t *testing.T) {
	const tmpl = `{
  "id": "spenden",
  "version": "2026.11.0",
  "name": {"de": "Spenden", "en": "Donations"},
  "image": "ghcr.io/vereinos/vereinos-spenden",
  "permissions": [],
  "provides": {
    "rights": ["spenden.lesen"],
    "self_service": {"path": PATH, "name": {"de": "Meine Spenden", "en": "My donations"}}
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`
	for _, tc := range []struct {
		path string
		code int
	}{
		{`"/mine"`, 0},
		{`"mine"`, 1},
		{`"//x"`, 1},
		{`"/a/../b"`, 1},
		{`"/a.b"`, 1},
		{`"https://x"`, 1},
	} {
		file := filepath.Join(t.TempDir(), "module.json")
		if err := os.WriteFile(file, []byte(strings.Replace(tmpl, "PATH", tc.path, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		r := runCLI(t, nil, "", "module", "validate", file)
		if r.code != tc.code {
			t.Errorf("path %s: exit %d, want %d: %s", tc.path, r.code, tc.code, r.stderr)
		}
		if tc.code != 0 && !strings.Contains(r.stderr, "provides.self_service.path") {
			t.Errorf("path %s: stderr %q does not name the field", tc.path, r.stderr)
		}
	}
}

// vos module validate tells a manifest of a newer contract apart from an
// invalid one.
func TestModuleValidateContract(t *testing.T) {
	const tmpl = `{
  "contract": CONTRACT,
  "id": "spenden",
  "version": "2026.11.0",
  "name": {"de": "Spenden", "en": "Donations"},
  "image": "ghcr.io/vereinos/vereinos-spenden",
  "permissions": [],
  "provides": {"rights": ["spenden.lesen"]},
  "resources": {"memory_mb": 64, "cpu": 0.5}EXTRA
}`
	for _, tc := range []struct {
		contract, extra string
		code            int
		want            string
	}{
		{"1", "", 0, ""},
		{"2", `, "capabilities": ["offline"]`, 0, ""},
		{"1", `, "capabilities": ["offline"]`, 1, `capabilities: needs "contract": 2`},
		{"3", `, "connections": []`, 1, "needs a newer VereinOS (contract 3, this core knows 2)"},
		{"0", "", 1, "contract: a whole number of at least 1 expected"},
	} {
		file := filepath.Join(t.TempDir(), "module.json")
		raw := strings.NewReplacer("CONTRACT", tc.contract, "EXTRA", tc.extra).Replace(tmpl)
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		r := runCLI(t, nil, "", "module", "validate", file)
		if r.code != tc.code || !strings.Contains(r.stderr, tc.want) {
			t.Errorf("contract %s: exit %d, stderr %q", tc.contract, r.code, r.stderr)
		}
	}
}
