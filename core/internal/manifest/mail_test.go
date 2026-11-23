package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The manifests in sdk/testdata/mail: the core and sdk/module.schema.json
// accept those in ok and refuse those in refused, with the reason the
// core names. scripts/check runs vos module validate on the same files.
// schemaAccepts marks the two cases JSON Schema cannot express, so only
// the core, which decides at install, refuses them: uniqueItems compares
// whole entries, not the kind alone, and a pattern without the u flag
// cannot name format characters outside the Basic Multilingual Plane.
func TestMailKindsTestdata(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "sdk", "module.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "..", "..", "sdk", "testdata", "mail")
	for _, tc := range []struct {
		file, wantErr string
		schemaAccepts bool
	}{
		{"ok/kinds.json", "", false},
		{"ok/without-kinds.json", "", false},
		{"refused/without-permission.json", `provides.mail: needs the permission "core.mail.send"`, false},
		{"refused/duplicate.json", `kind "payment-reminder" is listed twice`, false},
		{"refused/too-many.json", "at most 20 kinds, got 21", false},
		{"refused/empty.json", "at least one kind", false},
		{"refused/kind.json", `kind "Payment": 1–64 characters`, false},
		{"refused/name.json", `the name in "en" must have 1–64 characters`, false},
		{"refused/name-format.json", `the name in "de" must have 1–64 characters`, false},
		{"refused/duplicate-kind-other-name.json", `kind "payment-reminder" is listed twice`, true},
		{"refused/name-format-astral.json", `the name in "en" must have 1–64 characters`, true},
	} {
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
	if err != nil || len(matches) != 11 {
		t.Fatalf("testdata %v: %v", matches, err)
	}
}

func TestMailKinds(t *testing.T) {
	m, err := Load(filepath.Join("..", "..", "..", "sdk", "testdata", "mail", "ok", "kinds.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasMailKind("payment-reminder") || m.HasMailKind("newsletter") || m.HasMailKind("") {
		t.Fatalf("HasMailKind: %v", m.Provides.Mail)
	}
	for _, tc := range []struct {
		m          *Manifest
		kind, lang string
		want       string
	}{
		{m, "payment-reminder", "de", "Zahlungserinnerung"},
		{m, "payment-reminder", "en", "Payment reminder"},
		{m, "payment-reminder", "fr", "Payment reminder"},
		{m, "newsletter", "de", "newsletter"},
		{nil, "payment-reminder", "de", "payment-reminder"},
	} {
		if got := tc.m.MailKindName(tc.kind, tc.lang); got != tc.want {
			t.Errorf("MailKindName(%q, %q) = %q, want %q", tc.kind, tc.lang, got, tc.want)
		}
	}
	// Without provides.mail nothing about mail is in the stored JSON.
	plain, err := Load(filepath.Join("..", "..", "..", "sdk", "testdata", "mail", "ok", "without-kinds.json"))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(plain); strings.Contains(string(data), `"mail"`) {
		t.Fatalf("stored manifest without kinds: %s", data)
	}
}
