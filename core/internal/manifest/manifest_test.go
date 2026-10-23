package manifest

import (
	"strings"
	"testing"
)

const valid = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "ingress": {"port": 8080, "path": "/"},
  "permissions": ["core.members.read"],
  "provides": {"rights": ["imkerei.voelker.lesen"]},
  "database": "postgres",
  "resources": {"memory_mb": 256, "cpu": 0.5},
  "egress": false
}`

func TestParseValid(t *testing.T) {
	m, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.ID != "imkerei" || m.Ingress.Port != 8080 {
		t.Fatalf("unexpected manifest: %+v", m)
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		name, from, to, wantErr string
	}{
		{"unknown field", `"egress": false`, `"egress": false, "privileged": true`, "unknown field"},
		{"bad id", `"id": "imkerei"`, `"id": "Imkerei"`, "id \"Imkerei\""},
		{"reserved id", `"id": "imkerei"`, `"id": "core"`, "reserved for the core"},
		{"duplicate right", `["imkerei.voelker.lesen"]`, `["imkerei.voelker.lesen", "imkerei.voelker.lesen"]`, "listed twice"},
		{"bad version", `"2026.10.0"`, `"1.0"`, "calendar version"},
		{"missing english name", `"en": "Beekeeping"`, `"fr": "Apiculture"`, "English name"},
		{"unknown permission", `"core.members.read"`, `"core.docker"`, "unknown core permission"},
		{"foreign right", `"imkerei.voelker.lesen"`, `"core.members.write"`, "must be lowercase and start with \"imkerei.\""},
		{"bad database", `"postgres"`, `"mysql"`, "database \"mysql\""},
		{"too much memory", `"memory_mb": 256`, `"memory_mb": 8192`, "memory_mb 8192"},
		{"zero cpu", `"cpu": 0.5`, `"cpu": 0`, "resources.cpu"},
		{"bad ingress path", `"path": "/"`, `"path": "ui"`, "ingress.path"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(strings.Replace(valid, tc.from, tc.to, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestValidateReportsAllProblems(t *testing.T) {
	m := Manifest{ID: "X", Version: "x"}
	err := m.Validate()
	for _, want := range []string{"id", "version", "name", "image", "memory_mb", "cpu"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want error mentioning %q, got %v", want, err)
		}
	}
}
