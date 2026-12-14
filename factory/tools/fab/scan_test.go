package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

// Test values are put together at run time, so no file of the repository
// holds anything that looks like a real secret.
func rep(s string, n int) string { return strings.Repeat(s, n) }

// home and tmp keep session-like paths out of factory/tools as plain text.
const (
	home = "/" + "home/"
	tmp  = "/" + "tmp/"
)

func TestScanPatterns(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	pemBlock := "-----BEGIN OPENSSH " + "PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAA\n-----END OPENSSH " + "PRIVATE KEY-----"
	tests := []struct {
		name string
		text string
		kind string // "" = no finding
	}{
		{"pem block", "Schlüssel:\n" + pemBlock + "\nEnde", kindPrivateKey},
		{"pem header only", "-----BEGIN RSA " + "PRIVATE KEY-----\n…", kindPrivateKey},
		{"pem public key", "-----BEGIN PUBLIC KEY-----", ""},
		{"age key from age-keygen", "# created\n" + id.String() + "\n", kindAgeKey},
		{"age placeholder", "AGE-SECRET-KEY-PQ-1…", ""},
		{"age placeholder short", "AGE-SECRET-KEY-1QQQQ", ""},
		{"ghp token", "ghp_" + rep("aB3", 12), kindToken},
		{"gho token", "gho_" + rep("Zx9", 12), kindToken},
		{"github_pat", "github_pat_" + rep("11AB_", 6), kindToken},
		{"glpat", "glpat-" + rep("x-Y", 8), kindToken},
		{"sk-ant", "sk-ant-api03-" + rep("Ab1", 10), kindToken},
		{"sk 20 chars", "key sk-" + rep("a1", 10), kindToken},
		{"sk too short", "sk-" + rep("a1", 9), ""},
		{"sk inside a word", "task-" + rep("abcd", 6), ""},
		{"slack", "xoxb-" + rep("12345-", 3), kindToken},
		{"aws", "AKIA" + rep("ABCD", 4), kindToken},
		{"aws too short", "AKIA" + rep("ABC", 4), ""},
		{"token prefix alone", "Präfixe wie ghp_ und sk- werden erkannt", ""},
		{"password assignment", "password=" + rep("Xy7", 5), kindAssignment},
		{"passwort colon", "Passwort: " + rep("Ab1", 5), kindAssignment},
		{"json secret", `"secret": "` + rep("q1", 8) + `"`, kindAssignment},
		{"api_key", "api_key = " + rep("k9", 7), kindAssignment},
		{"assignment short value", "token=abc123", ""},
		{"assignment in code span", "token: `~/.config/demo-token`", ""},
		{"password_hash is another word", "password_hash=" + rep("a", 20), ""},
		{"email", "Kontakt user@corp.de bitte", kindEmail},
		{"email example.org", "a@example.org", ""},
		{"email example.com subdomain", "b@mail.example.com", ""},
		{"email .test", "c@verein.test", ""},
		{"email .invalid", "d@x.invalid", ""},
		{"email .localhost", "e@app.localhost", ""},
		{"no email without tld", "release@vereinos", ""},
		{"ip 10/8", "Server 10.0.0.1 läuft", kindPrivateIP},
		{"ip 192.168", "192.168.1.20", kindPrivateIP},
		{"ip 172.16/12", "172.31.255.1", kindPrivateIP},
		{"ip 172 outside", "172.32.0.1", ""},
		{"ip 100.64/10", "100.100.1.1", kindPrivateIP},
		{"ip 100 outside", "100.128.0.1", ""},
		{"ip octet over 255", "10.0.0.256", ""},
		{"date", "am 10.12.2025", ""},
		{"version", "Version 10.0", ""},
		{"five parts", "10.1.2.3.4", ""},
		{"documentation range", "192.0.2.7", ""},
		{"public address", "198.51.100.3 und 8.8.8.8", ""},
		{"home linux", home + "alice/projekt", kindHomePath},
		{"home mac", "/Users/bob/x", kindHomePath},
		{"home windows", `C:\Users\carol\x`, kindHomePath},
		{"home placeholder", home + "<name>/x", ""},
		{"tmp claude", "siehe " + tmp + "claude-1234/s/notes.txt", kindTmpClaude},
		{"tmp other", tmp + "build-1234", ""},
		{"claude projects", "~/.claude/projects/-demo/memory", kindClaudeProj},
		{"claude settings", ".claude/settings.json", ""},
		{"clean text", "Ein ganz normaler Bericht über Vereine.", ""},
	}
	s := &Scanner{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.Scan([]byte(tt.text))
			if tt.kind == "" {
				if len(got) != 0 {
					t.Errorf("unexpected %s %q", got[0].Kind, got[0].Value)
				}
				return
			}
			if len(got) != 1 || got[0].Kind != tt.kind {
				t.Fatalf("got %+v, want one %s", got, tt.kind)
			}
		})
	}
}

func TestScanPosition(t *testing.T) {
	s := &Scanner{}
	got := s.Scan([]byte("erste Zeile\nÄä user@corp.de\n"))
	if len(got) != 1 || got[0].Line != 2 || got[0].Col != 4 {
		t.Fatalf("got %+v, want line 2 col 4", got)
	}
	if got[0].Short() != "use…" {
		t.Errorf("short = %q", got[0].Short())
	}
	if (Finding{Value: "abc"}).Short() != "ab…" {
		t.Error("a value of three characters is shown whole")
	}
}

func TestParseAllow(t *testing.T) {
	tests := []struct {
		name, text string
		ok         bool
	}{
		{"valid", "# comment\n\nemail-domain noreply.codeberg.org # Commit-Adresse\nemail team@corp.de # öffentlich\n", true},
		{"no reason", "email team@corp.de\n", false},
		{"empty reason", "email team@corp.de # \n", false},
		{"unknown kind", "mail team@corp.de # x\n", false},
		{"no value", "email # x\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseAllow(strings.NewReader(tt.text))
			if (err == nil) != tt.ok {
				t.Errorf("err = %v", err)
			}
		})
	}
	allow, _ := ParseAllow(strings.NewReader("email-domain noreply.codeberg.org # Commit-Adresse\nhome-path builder # Benutzer im Image\n"))
	s := &Scanner{allow: allow}
	text := "demo@noreply.codeberg.org " + home + "builder/go other@corp.de " + home + "dave"
	got := s.Scan([]byte(text))
	if len(got) != 2 || got[0].Value != "other@corp.de" || got[1].Value != "dave" {
		t.Errorf("got %+v", got)
	}
}

func TestScanPrivateTerms(t *testing.T) {
	re, err := ParsePrivate(strings.NewReader("# Vorlage\nErika Mustermann\nmuster-verein.invalid\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := &Scanner{private: re}
	got := s.Scan([]byte("von ERIKA MUSTERMANN auf host.Muster-Verein.INVALID"))
	if len(got) != 2 || got[0].Kind != kindPrivate || got[1].Kind != kindPrivate {
		t.Fatalf("got %+v", got)
	}
	if re, _ := ParsePrivate(strings.NewReader("\n# nur Kommentar\n")); re != nil {
		t.Error("empty list gives a pattern")
	}
}

func TestRedact(t *testing.T) {
	re, _ := ParsePrivate(strings.NewReader("erika\n"))
	s := &Scanner{private: re}
	in := []byte("Pfad " + home + "erika@corp.de/x, Mail erika@corp.de, IP 10.1.2.3, password=" + rep("Zz9", 5) + "\n")
	first := Redact(in, s.Scan(in))
	if bytes.Contains(first, []byte("erika")) || bytes.Contains(first, []byte("10.1.2.3")) || bytes.Contains(first, []byte("Zz9")) {
		t.Errorf("not redacted: %s", first)
	}
	if !bytes.Contains(first, []byte(home+Placeholder+"/x")) {
		t.Errorf("home path should keep its prefix: %s", first)
	}
	if got := s.Scan(first); len(got) != 0 {
		t.Errorf("findings after redact: %+v", got)
	}
	if second := Redact(first, s.Scan(first)); !bytes.Equal(first, second) {
		t.Errorf("second run changed:\n%s\n%s", first, second)
	}
}

// TestCmdScan runs the command in a temporary repository layout: exit codes,
// output without full values, --redact and the private list.
func TestCmdScan(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scan := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(append([]string{"scan"}, args...), &out, &errOut)
		return code, out.String(), errOut.String()
	}
	write("factory/board.json", `{"jobs": []}`)
	write("factory/README.md", "sauber\n")
	write("factory/jobs/x-0001/review-code-1.md", "alt: old@corp.de\n")
	write("factory/jobs/x-0001/review-code-2.md", "neu\n")
	write("factory/jobs/x-0001/shot.txt", "nicht geprüft: other@corp.de\n")

	if code, _, errOut := scan(); code != 0 || !strings.Contains(errOut, "nur allgemeine Muster") {
		t.Fatalf("clean: code %d, %s", code, errOut)
	}
	write("factory/jobs/x-0001/spec.md", "Kontakt user@corp.de und Erika Beispiel\n")
	code, out, _ := scan()
	if code != 1 || out != "factory/jobs/x-0001/spec.md:1:9 email use…\n" {
		t.Fatalf("finding: code %d, %q", code, out)
	}
	if strings.Contains(out, "user@corp.de") {
		t.Error("full value in output")
	}

	write("factory/scan-private.txt", "erika beispiel\n")
	if code, out, _ := scan(); code != 1 || !strings.Contains(out, "private-term Eri…") {
		t.Fatalf("private term: code %d, %q", code, out)
	}
	if code, _, _ := scan("--redact"); code != 0 {
		t.Fatalf("redact: code %d", code)
	}
	data, _ := os.ReadFile("factory/jobs/x-0001/spec.md")
	if string(data) != "Kontakt "+Placeholder+" und "+Placeholder+"\n" {
		t.Errorf("redacted: %q", data)
	}
	if code, _, _ := scan(); code != 0 {
		t.Errorf("after redact: code %d", code)
	}
	if code, _, _ := scan("--redact"); code != 0 {
		t.Errorf("second redact: code %d", code)
	}
	if again, _ := os.ReadFile("factory/jobs/x-0001/spec.md"); !bytes.Equal(again, data) {
		t.Error("second redact changed the file")
	}

	// Explicit paths, also outside the selection.
	if code, _, _ := scan("factory/jobs/x-0001/shot.txt"); code != 1 {
		t.Errorf("explicit path: code %d", code)
	}
	if code, _, _ := scan("factory/missing.md"); code != 2 {
		t.Errorf("missing path: code %d", code)
	}
	if code, _, _ := scan("--fast"); code != 2 {
		t.Errorf("unknown option: code %d", code)
	}

	write("factory/scan-allow.txt", "email other@corp.de\n")
	if code, _, errOut := scan(); code != 2 || !strings.Contains(errOut, "ohne Grund") {
		t.Errorf("allow without reason: code %d, %s", code, errOut)
	}
}
