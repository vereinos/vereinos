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
  "image": "codeberg.org/oerm/vereinos-spenden",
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
