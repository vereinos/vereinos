package manifest

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const valid = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "ghcr.io/vereinos/vereinos-imkerei",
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

func TestParseDataKey(t *testing.T) {
	m, err := Parse([]byte(valid))
	if err != nil || m.DataKey {
		t.Fatalf("without data_key: DataKey = %v, err %v", m != nil && m.DataKey, err)
	}
	m, err = Parse([]byte(strings.Replace(valid, `"egress": false`, `"egress": false, "data_key": true`, 1)))
	if err != nil || !m.DataKey {
		t.Fatalf("with data_key: DataKey = %v, err %v", m != nil && m.DataKey, err)
	}
	out, err := json.Marshal(&Manifest{ID: "x"})
	if err != nil || strings.Contains(string(out), "data_key") {
		t.Fatalf("a manifest without data key writes %s (err %v)", out, err)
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
		{"duplicate permission", `"core.members.read"`, `"core.members.read", "core.members.read"`, "permissions: \"core.members.read\" is listed twice"},
		{"foreign right", `"imkerei.voelker.lesen"`, `"core.members.write"`, "must be lowercase and start with \"imkerei.\""},
		{"bad database", `"postgres"`, `"mysql"`, "database \"mysql\""},
		{"too much memory", `"memory_mb": 256`, `"memory_mb": 8192`, "memory_mb 8192"},
		{"zero cpu", `"cpu": 0.5`, `"cpu": 0`, "resources.cpu"},
		{"bad ingress path", `"path": "/"`, `"path": "ui"`, "ingress.path"},
		{"protocol-relative ingress path", `"path": "/"`, `"path": "//evil.example"`, "ingress.path"},
		{"backslash ingress path", `"path": "/"`, `"path": "/\\evil.example"`, "ingress.path"},
		{"control character in ingress path", `"path": "/"`, `"path": "/a\nb"`, "ingress.path"},
		{"data key not a boolean", `"egress": false`, `"egress": false, "data_key": "yes"`, "data_key"},
		{"data key a number", `"egress": false`, `"egress": false, "data_key": 1`, "data_key"},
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

// The editor schema refuses a permission listed twice, like the core.
func TestSchemaRefusesDuplicatePermission(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, perms string
		ok          bool
	}{
		{"once", `"core.members.read"`, true},
		{"twice", `"core.members.read", "core.members.read"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var doc any
			if err := json.Unmarshal([]byte(strings.Replace(valid, `"core.members.read"`, tc.perms, 1)), &doc); err != nil {
				t.Fatal(err)
			}
			problems := validateSchema(schema, doc, "")
			if ok := len(problems) == 0; ok != tc.ok {
				t.Fatalf("schema ok = %v, want %v: %v", ok, tc.ok, problems)
			}
		})
	}
}

func TestImage(t *testing.T) {
	ok := []string{
		"busybox",
		"vos-test-abc",
		"ghcr.io/vereinos/vereinos-imkerei",
		"codeberg.org/acme/x",
		"localhost:5000/team/mod_a",
		"registry.example.org:443/a/b__c/d.e",
		"Host/x",
		strings.Repeat("a", 255),
	}
	bad := []string{
		"-a",
		"--format={{.}}",
		"x/-a",
		"busybox:1.0",
		"busybox@sha256:" + strings.Repeat("0", 64),
		"localhost:5000/x:1",
		"Busybox",
		"a b",
		"a/",
		"/a",
		"a//b",
		"a..b",
		"a/$(id)",
		"-host.org/a",
		"host.org:x/a",
		strings.Repeat("a", 256),
	}
	for _, img := range ok {
		m := Manifest{Image: img}
		if err := m.Validate(); err != nil && strings.Contains(err.Error(), "image") || !ValidImage(img) {
			t.Errorf("%q: unexpected %v", img, err)
		}
	}
	for _, img := range bad {
		m := Manifest{Image: img}
		if err := m.Validate(); err == nil || !strings.Contains(err.Error(), "image ") || ValidImage(img) {
			t.Errorf("%q: want image error, got %v", img, err)
		} else if !strings.Contains(err.Error(), "like ghcr.io/vereinos/vereinos-imkerei expected") {
			t.Errorf("%q: error lacks the example: %v", img, err)
		}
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

func TestValidID(t *testing.T) {
	cases := map[string]bool{
		"imkerei": true, "it-1a2b": true, "ab": true,
		"core": false, "": false, "a": false, "../x": false, "Imkerei": false, "1abc": false,
		"a/b": false, "a.b": false, "-ab": false, "abcdefghijklmnopqrstuvwxyz0123456": false,
	}
	for id, want := range cases {
		if got := ValidID(id); got != want {
			t.Errorf("ValidID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestValidIngressPath(t *testing.T) {
	for p, want := range map[string]bool{
		"/": true, "/app/": true, "/a//b": true, `/a\b`: true, "/?x=1": true,
		"": false, "app": false, "//evil.example": false, `/\evil.example`: false,
		"/a\x00": false, "/a\tb": false, "/a\x7f": false,
	} {
		if got := ValidIngressPath(p); got != want {
			t.Errorf("ValidIngressPath(%q) = %v, want %v", p, got, want)
		}
	}
}

const withNotifications = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "ghcr.io/vereinos/vereinos-imkerei",
  "permissions": ["core.notifications.send"],
  "provides": {"rights": [], "notifications": [
    {"kind": "varroa.check", "name": {"de": "Varroa-Kontrolle", "en": "Varroa check"}},
    {"kind": "feed", "name": {"de": "Füttern", "en": "Feeding"}}
  ]},
  "resources": {"memory_mb": 256, "cpu": 0.5}
}`

func TestNotificationKinds(t *testing.T) {
	m, err := Parse([]byte(withNotifications))
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasNotificationKind("feed") || m.HasNotificationKind("other") || len(m.Provides.Notifications) != 2 {
		t.Fatalf("kinds = %+v", m.Provides.Notifications)
	}
	// A manifest stored as JSON (oidc_clients) parses again.
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	// Without kinds the field stays out of the stored JSON.
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "notifications") {
		t.Fatalf("stored manifest without kinds: %s", data)
	}

	many := make([]string, MaxNotificationKinds+1)
	for i := range many {
		many[i] = fmt.Sprintf(`{"kind": "k%d", "name": {"de": "K", "en": "K"}}`, i)
	}
	for _, tc := range []struct {
		name, from, to, wantErr string
	}{
		{"duplicate kind", `"kind": "feed"`, `"kind": "varroa.check"`, `kind "varroa.check" is listed twice`},
		{"invalid kind", `"kind": "feed"`, `"kind": "Feed"`, `kind "Feed": 1–64 characters`},
		{"kind with slash", `"kind": "feed"`, `"kind": "a/b"`, `kind "a/b"`},
		{"too long kind", `"kind": "feed"`, `"kind": "` + strings.Repeat("a", 65) + `"`, `1–64 characters`},
		{"missing german name", `"de": "Füttern", `, ``, `kind "feed": the name in "de" must have 1–64 characters`},
		{"missing english name", `, "en": "Feeding"`, ``, `kind "feed": the name in "en" must have 1–64 characters`},
		{"control character in name", `"Feeding"`, `"Fee\nding"`, `no control or format characters`},
		{"too long name", `"Feeding"`, `"` + strings.Repeat("x", 65) + `"`, `the name in "en" must have 1–64 characters`},
		{"blank name", `"Feeding"`, `"   "`, `not only spaces`},
		{"format character in name", `"Feeding"`, `"Fee\u200bding"`, `no control or format characters`},
		{"other language", `"en": "Feeding"`, `"en": "Feeding", "fr": "Nourrir"`, `names in de and en only, not "fr"`},
		{"without permission", `["core.notifications.send"]`, `[]`, `needs the permission "core.notifications.send"`},
		{"too many kinds", `{"kind": "feed", "name": {"de": "Füttern", "en": "Feeding"}}`, strings.Join(many, ","), "at most 50 kinds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(strings.Replace(withNotifications, tc.from, tc.to, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

const withCalendar = `{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "ghcr.io/vereinos/vereinos-imkerei",
  "permissions": ["core.calendar.write"],
  "provides": {"rights": [], "calendar": {"name": {"de": "Imkertermine", "en": "Beekeeping dates"}}},
  "resources": {"memory_mb": 256, "cpu": 0.5}
}`

func TestCalendarSource(t *testing.T) {
	m, err := Parse([]byte(withCalendar))
	if err != nil {
		t.Fatal(err)
	}
	if m.Provides.Calendar == nil || m.Provides.Calendar.Name["de"] != "Imkertermine" {
		t.Fatalf("calendar = %+v", m.Provides.Calendar)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	plain, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), "calendar") {
		t.Fatalf("stored manifest without calendar: %s", data)
	}
	// The permission alone is fine: the module is then named by its name.
	if _, err := Parse([]byte(strings.Replace(withCalendar, `, "calendar": {"name": {"de": "Imkertermine", "en": "Beekeeping dates"}}`, ``, 1))); err != nil {
		t.Fatalf("permission without provides.calendar: %v", err)
	}
	for _, tc := range []struct {
		name, from, to, wantErr string
	}{
		{"without permission", `["core.calendar.write"]`, `[]`, `provides.calendar: needs the permission "core.calendar.write"`},
		{"missing german name", `"de": "Imkertermine", `, ``, `provides.calendar: a name in "de" is required`},
		{"missing english name", `, "en": "Beekeeping dates"`, ``, `provides.calendar: a name in "en" is required`},
		{"too long name", `"Beekeeping dates"`, `"` + strings.Repeat("x", 61) + `"`, `at most 60 characters`},
		{"control character", `"Beekeeping dates"`, `"Bee\tkeeping"`, `no control characters`},
		{"unknown field", `{"name": {"de"`, `{"color": "red", "name": {"de"`, `unknown field`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(strings.Replace(withCalendar, tc.from, tc.to, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

// The host of CoreURL is the alias of the relay in every module network;
// no module may take that name.
func TestCoreURLHostIsReserved(t *testing.T) {
	u, err := url.Parse(CoreURL)
	if err != nil || u.Scheme != "http" || u.Port() != "8080" || u.Path != "" {
		t.Fatalf("CoreURL %q: %v", CoreURL, err)
	}
	if ValidID(u.Hostname()) || !ReservedIDs[u.Hostname()] {
		t.Fatalf("%q is a valid module ID", u.Hostname())
	}
}
