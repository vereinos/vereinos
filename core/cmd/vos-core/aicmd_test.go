package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/ai"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/core/internal/ropa"
)

// Test value only; never a real key.
const aiTestKey = "test-only-ai-key-not-a-secret-9Z"

// runAICmd runs `vos-core ai args…` with stdin.
func (f *recoverFixture) runAICmd(stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runAI(context.Background(), args, recoverEnv{
		environ: f.environ,
		stdout:  &out,
		stderr:  &errOut,
		euid:    os.Geteuid,
		now:     func() time.Time { return f.now },
		stdin:   strings.NewReader(stdin),
	})
	return code, out.String(), errOut.String()
}

func TestAISetShowRemove(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	code, stdout, stderr := f.runAICmd(aiTestKey+"\n", "set", "--base-url", "https://api.mistral.example/v1", "--model", "mistral-small",
		"--api-key-stdin", "--tasks", ai.TaskImportMapping, "--country", "FR", "--recipient", "Mistral AI SAS")
	if code != 0 || stdout != "" {
		t.Fatalf("exit %d, stdout %q:\n%s", code, stdout, stderr)
	}
	// The hint on the data processing agreement is part of the contract
	// with the administration.
	if !strings.Contains(stderr, processorContractHint) || !strings.Contains(processorContractHint, "Art. 28 GDPR") || strings.Contains(stderr, aiTestKey) {
		t.Fatalf("stderr:\n%s", stderr)
	}
	var sealed []byte
	if err := f.st.DB().QueryRow(`SELECT api_key_enc FROM ai_settings`).Scan(&sealed); err != nil || bytes.Contains(sealed, []byte(aiTestKey)) || len(sealed) == 0 {
		t.Fatalf("row: %v", err)
	}
	code, stdout, stderr = f.runAICmd("", "show")
	if code != 0 || strings.Contains(stdout+stderr, aiTestKey) || !strings.Contains(stdout, "api_key: set\n") ||
		!strings.Contains(stdout, "base_url: https://api.mistral.example/v1\n") || !strings.Contains(stdout, "tasks: import.mapping\n") ||
		!strings.Contains(stdout, "processor_contract: no\n") {
		t.Fatalf("show (exit %d):\n%s%s", code, stdout, stderr)
	}
	recs := f.auditActions(ai.ActionSettingsSet)
	if len(recs) != 1 || recs[0].Actor != cliActor || recs[0].Details["api_key"] != "yes" || recs[0].Details["host"] != "api.mistral.example" {
		t.Fatalf("audit %+v", recs)
	}

	// With a contract and locally the hint is gone.
	if code, _, stderr := f.runAICmd("", "set", "--base-url", "https://api.mistral.example/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "FR", "--processor-contract"); code != 0 || strings.Contains(stderr, "Art. 28") {
		t.Fatalf("with contract (exit %d):\n%s", code, stderr)
	}
	if code, stdout, _ := f.runAICmd("", "show"); code != 0 || !strings.Contains(stdout, "api_key: none\n") {
		t.Fatalf("set without key keeps none:\n%s", stdout)
	}
	if code, _, stderr := f.runAICmd("", "set", "--base-url", "http://127.0.0.1:8080/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "local"); code != 0 || strings.Contains(stderr, "Art. 28") {
		t.Fatalf("local (exit %d):\n%s", code, stderr)
	}

	if code, _, stderr := f.runAICmd("", "remove"); code != 0 || !strings.Contains(stderr, "removed") {
		t.Fatalf("remove (exit %d):\n%s", code, stderr)
	}
	if code, stdout, _ := f.runAICmd("", "show"); code != 0 || !strings.Contains(stdout, "off") {
		t.Fatalf("show after remove:\n%s", stdout)
	}
	if code, _, stderr := f.runAICmd("", "remove"); code != 0 || !strings.Contains(stderr, "nothing to remove") {
		t.Fatalf("second remove (exit %d):\n%s", code, stderr)
	}
	if recs := f.auditActions(ai.ActionSettingsRemove); len(recs) != 1 {
		t.Fatalf("remove audit %+v", recs)
	}
}

// Criterion 9: a country outside the EU/EEA needs a safeguard; with scc
// the record of processing activities lists the transfer, and
// records.Core stays as it is.
func TestAISetThirdCountry(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	args := []string{"set", "--base-url", "https://api.provider.example/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "US"}
	code, stdout, stderr := f.runAICmd("", args...)
	if code == 0 || stdout != "" || !strings.Contains(stderr, "--safeguard") {
		t.Fatalf("without safeguard: exit %d:\n%s", code, stderr)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM ai_settings`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows (%v)", n, err)
	}
	if code, _, stderr := f.runAICmd("", append(args, "--safeguard", "scc", "--recipient", "Provider Inc.")...); code != 0 || !strings.Contains(stderr, "transfer to US") {
		t.Fatalf("with scc: exit %d:\n%s", code, stderr)
	}

	before, _ := json.Marshal(records.Core)
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := ai.New(f.st, log, ai.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	b, err := ropa.New(ropa.Options{
		Modules:    func(context.Context) ([]ropa.Module, error) { return nil, nil },
		Caller:     noModules{},
		ClubName:   func(context.Context) (string, error) { return "Verein", nil },
		Controller: func(context.Context) (ropa.ControllerSettings, error) { return ropa.ControllerSettings{}, nil },
		AI:         svc.Record,
	})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := b.Build(context.Background(), "de")
	if err != nil {
		t.Fatal(err)
	}
	var got *records.Record
	for i := range reg.Core.Records {
		if reg.Core.Records[i].ID == records.AIRecordID {
			got = &reg.Core.Records[i]
		}
	}
	if got == nil || len(got.ThirdCountryTransfers) != 1 || got.ThirdCountryTransfers[0].Country != "US" ||
		got.ThirdCountryTransfers[0].Safeguard != ai.SafeguardSCC || got.ThirdCountryTransfers[0].Recipient.De != "Provider Inc." {
		t.Fatalf("record %+v", got)
	}
	if after, _ := json.Marshal(records.Core); !bytes.Equal(before, after) {
		t.Fatal("records.Core changed")
	}
}

func TestAISetRejects(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	base := func(extra ...string) []string {
		return append([]string{"set", "--base-url", "https://api.example/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "DE"}, extra...)
	}
	for name, tc := range map[string]struct {
		stdin string
		args  []string
		want  string
	}{
		"key as argument":    {"", base("--api-key", aiTestKey), "flag provided but not defined"},
		"empty stdin":        {"", base("--api-key-stdin"), "no API key"},
		"http public":        {"", []string{"set", "--base-url", "http://203.0.113.7/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "local"}, "plain http"},
		"local public":       {"", []string{"set", "--base-url", "https://203.0.113.7/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "local"}, "--country local is only"},
		"unicode host":       {"", base("--base-url", "https://b\u00fccher.example/v1"), "punycode"},
		"unknown task":       {"", []string{"set", "--base-url", "https://api.example/v1", "--model", "m", "--tasks", "dictation.structure", "--country", "DE"}, "unknown task"},
		"bad country":        {"", []string{"set", "--base-url", "https://api.example/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "Germany"}, "two-letter"},
		"safeguard in eu":    {"", base("--safeguard", "scc"), "outside the EU/EEA"},
		"missing model":      {"", []string{"set", "--base-url", "https://api.example/v1", "--tasks", ai.TaskImportMapping, "--country", "DE"}, "required"},
		"no subcommand":      {"", nil, "usage"},
		"show with argument": {"", []string{"show", "x"}, "usage"},
		"unknown":            {"", []string{"enable"}, "usage"},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := f.runAICmd(tc.stdin, tc.args...)
			if code != exitConfig || stdout != "" || !strings.Contains(stderr, tc.want) || strings.Contains(stderr, aiTestKey) {
				t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
			}
		})
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM ai_settings`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows (%v)", n, err)
	}
}

// `ai test` against a local fake: success with model and duration; off
// without a setup. Only a loopback fake, never a real provider.
func TestAITest(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runAICmd("", "test"); code != exitRuntime || !strings.Contains(stderr, "off") {
		t.Fatalf("without setup: exit %d:\n%s", code, stderr)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+aiTestKey || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"model":"fake-llm","choices":[{"message":{"content":"{\"ok\":true}"}}]}`))
	}))
	t.Cleanup(srv.Close)
	if code, _, stderr := f.runAICmd(aiTestKey, "set", "--base-url", srv.URL+"/v1", "--model", "m", "--api-key-stdin", "--tasks", ai.TaskImportMapping, "--country", "local"); code != 0 {
		t.Fatalf("set: exit %d:\n%s", code, stderr)
	}
	code, stdout, stderr := f.runAICmd("", "test")
	if code != 0 || !strings.HasPrefix(stdout, "ok: model fake-llm answered in ") {
		t.Fatalf("test: exit %d, stdout %q:\n%s", code, stdout, stderr)
	}
	if recs := f.auditActions(ai.ActionCall); len(recs) != 1 || recs[0].Actor != cliActor || recs[0].Details["task"] != "test" || recs[0].Details["outcome"] != ai.OutcomeOK {
		t.Fatalf("audit %+v", recs)
	}

	// A provider that refuses: exit 1 with the status, not its message.
	if code, _, stderr := f.runAICmd("", "set", "--base-url", srv.URL+"/v1", "--model", "m", "--tasks", ai.TaskImportMapping, "--country", "local"); code != 0 {
		t.Fatalf("set: exit %d:\n%s", code, stderr)
	}
	code, _, stderr = f.runAICmd("", "test")
	if code != exitRuntime || !strings.Contains(stderr, "401") || strings.Contains(stderr, "no\n") {
		t.Fatalf("refused: exit %d:\n%s", code, stderr)
	}
}

// With another core.key the stored key cannot be decrypted: show says so,
// and the AI is off with a warning.
func TestAIOtherCoreKey(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runAICmd(aiTestKey, "set", "--base-url", "http://127.0.0.1:9/v1", "--model", "m", "--api-key-stdin", "--tasks", ai.TaskImportMapping, "--country", "local"); code != 0 {
		t.Fatalf("set: exit %d:\n%s", code, stderr)
	}
	if err := os.WriteFile(filepath.Join(f.dir, auth.KeyFile), bytes.Repeat([]byte{9}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := f.runAICmd("", "show"); code != 0 || !strings.Contains(stdout, "cannot be decrypted") {
		t.Fatalf("show: exit %d:\n%s", code, stdout)
	}
	code, _, stderr := f.runAICmd("", "test")
	if code != exitRuntime || !strings.Contains(stderr, "cannot be decrypted") || !strings.Contains(stderr, "the AI is off") {
		t.Fatalf("test: exit %d:\n%s", code, stderr)
	}
}

// A setup stored before the ASCII rule with a host that is not ASCII is
// not used: test sends nothing and says how to fix it.
func TestAIStoredHostNotASCII(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runAICmd(aiTestKey, "set", "--base-url", "http://127.0.0.1:9/v1", "--model", "m", "--api-key-stdin", "--tasks", ai.TaskImportMapping, "--country", "local"); code != 0 {
		t.Fatalf("set: exit %d:\n%s", code, stderr)
	}
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET base_url = ?`, "https://b\u00fccher.example/v1"); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := f.runAICmd("", "test")
	if code != exitRuntime || !strings.Contains(stderr, "punycode") || len(f.auditActions(ai.ActionCall)) != 0 {
		t.Fatalf("test: exit %d:\n%s", code, stderr)
	}
}

// noModules is a ropa.Caller for a register without modules.
type noModules struct{}

func (noModules) Do(context.Context, modcall.Request) (*modcall.Response, error) {
	return nil, errors.New("no modules")
}
