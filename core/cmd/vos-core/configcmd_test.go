package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/config"
)

func runConfigCmd(environ []string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runConfig(args, recoverEnv{environ: environ, stdout: &out, stderr: &errOut, euid: os.Geteuid, now: time.Now})
	return code, out.String(), errOut.String()
}

func TestConfigCmd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.json")
	env := []string{"VOS_CONFIG=" + path}

	// The steps of the setup wizard: domain first, then TLS.
	code, out, stderr := runConfigCmd(env, "set", "public_url", "https://verein.example")
	if code != 0 || !strings.Contains(out, `public_url is now "https://verein.example" in `+path) ||
		!strings.Contains(out, "sudo systemctl restart vos-core\n") || stderr != "" {
		t.Fatalf("set public_url: exit %d, out %q, stderr %q", code, out, stderr)
	}
	code, out, _ = runConfigCmd(env, "set", "tls", "acme")
	if code != 0 || !strings.Contains(out, "Restart VereinOS") {
		t.Fatalf("set tls: exit %d, out %q", code, out)
	}
	cfg, err := config.Load(env)
	if err != nil || cfg.TLS != config.TLSACME || cfg.PublicURL != "https://verein.example" {
		t.Fatalf("Load: %+v, %v", cfg, err)
	}

	code, out, _ = runConfigCmd(env, "set", "tls", "acme")
	if code != 0 || !strings.Contains(out, "nothing changed") || strings.Contains(out, "Restart") {
		t.Fatalf("set same: exit %d, out %q", code, out)
	}
	code, out, stderr = runConfigCmd(env, "get", "tls")
	if code != 0 || out != "acme\n" || stderr != "" {
		t.Fatalf("get: exit %d, out %q, stderr %q", code, out, stderr)
	}
	code, out, stderr = runConfigCmd(env, "get", "log_level")
	if code != 0 || out != "info\n" || !strings.Contains(stderr, "default") {
		t.Fatalf("get default: exit %d, out %q, stderr %q", code, out, stderr)
	}
}

func TestConfigCmdErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "core.json")
	content := "{\n  \"addr\": \"127.0.0.1:8300\",\n  \"public_url\": \"https://verein.example\"\n}\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"VOS_CONFIG=" + path}
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"no args", nil, []string{"usage: vos-core config set"}},
		{"unknown sub", []string{"edit"}, []string{"usage:"}},
		{"missing value", []string{"set", "tls"}, []string{"usage:"}},
		{"unknown key", []string{"set", "port", "80"}, []string{`unknown key "port"`, "public_url"}},
		{"bad value", []string{"set", "public_url", "http://verein.example"}, []string{"not changed", "must use https://"}},
		{"acme with addr", []string{"set", "tls", "acme"}, []string{"addr", "sudo vos-core config unset addr"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, stderr := runConfigCmd(env, tc.args...)
			if code != exitConfig || out != "" {
				t.Fatalf("exit %d, out %q", code, out)
			}
			for _, w := range tc.want {
				if !strings.Contains(stderr, w) {
					t.Errorf("stderr %q lacks %q", stderr, w)
				}
			}
		})
	}
	if got, _ := os.ReadFile(path); string(got) != content {
		t.Fatalf("file changed: %q", got)
	}

	// The fix the message names works.
	if code, _, stderr := runConfigCmd(env, "unset", "addr"); code != 0 {
		t.Fatalf("unset: %d %s", code, stderr)
	}
	if code, _, stderr := runConfigCmd(env, "set", "tls", "acme"); code != 0 {
		t.Fatalf("set after unset: %d %s", code, stderr)
	}
	if code, _, _ := runConfigCmd(env, "--help"); code != 0 {
		t.Fatalf("help: exit %d", code)
	}
}

func TestConfigCmdEnvOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.json")
	env := []string{"VOS_CONFIG=" + path, "VOS_PUBLIC_URL=https://alt.example"}
	code, out, stderr := runConfigCmd(env, "set", "public_url", "https://verein.example")
	if code != 0 || !strings.Contains(out, "is now") {
		t.Fatalf("exit %d, out %q", code, out)
	}
	if !strings.Contains(stderr, "WARNING: VOS_PUBLIC_URL is set in the environment") || !strings.Contains(stderr, "no effect") {
		t.Fatalf("no warning: %q", stderr)
	}
	// Without the variable: no warning.
	_, _, stderr = runConfigCmd([]string{"VOS_CONFIG=" + path}, "set", "tls", "off")
	if strings.Contains(stderr, "WARNING") {
		t.Fatalf("unexpected warning: %q", stderr)
	}
}
