package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readConfig(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// noTempFiles fails if a temporary file of writeAtomic is left behind.
func noTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temporary file left: %s", e.Name())
		}
	}
}

func TestSetKeepsOtherKeys(t *testing.T) {
	path := writeConfig(t, `{"log_level":"debug", "public_url": "https://alt.example",
  "trusted_proxies": ["127.0.0.1", "10.0.0.0/8"], "member_retention_years": 5}`)
	changed, err := Set(path, "public_url", "https://verein.example")
	if err != nil || !changed {
		t.Fatalf("Set: changed %v, err %v", changed, err)
	}
	want := `{
  "log_level": "debug",
  "public_url": "https://verein.example",
  "trusted_proxies": [
    "127.0.0.1",
    "10.0.0.0/8"
  ],
  "member_retention_years": 5
}
`
	if got := readConfig(t, path); got != want {
		t.Fatalf("file:\n%s\nwant:\n%s", got, want)
	}
	cfg, err := Load([]string{"VOS_CONFIG=" + path})
	if err != nil || cfg.PublicURL != "https://verein.example" || cfg.LogLevel != "debug" || cfg.MemberRetentionYears != 5 || len(cfg.TrustedProxies) != 2 {
		t.Fatalf("Load after Set: %+v, %v", cfg, err)
	}
	noTempFiles(t, filepath.Dir(path))
}

func TestSetCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etc", "vereinos", "core.json")
	changed, err := Set(path, "public_url", "https://verein.example")
	if err != nil || !changed {
		t.Fatalf("Set: changed %v, err %v", changed, err)
	}
	if got, want := readConfig(t, path), "{\n  \"public_url\": \"https://verein.example\"\n}\n"; got != want {
		t.Fatalf("file %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("mode %v, err %v; want 0644", info.Mode(), err)
		}
	}
}

func TestSetEmptyFile(t *testing.T) {
	path := writeConfig(t, "\n")
	if _, err := Set(path, "tls", "off"); err != nil {
		t.Fatal(err)
	}
	if got := readConfig(t, path); got != "{\n  \"tls\": \"off\"\n}\n" {
		t.Fatalf("file %q", got)
	}
}

func TestSetKinds(t *testing.T) {
	path := writeConfig(t, `{}`)
	if _, err := Set(path, "member_retention_years", " 4 "); err != nil {
		t.Fatal(err)
	}
	if _, err := Set(path, "trusted_proxies", "127.0.0.1, 10.0.0.0/8,"); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"member_retention_years\": 4,\n  \"trusted_proxies\": [\n    \"127.0.0.1\",\n    \"10.0.0.0/8\"\n  ]\n}\n"
	if got := readConfig(t, path); got != want {
		t.Fatalf("file:\n%s", got)
	}
	for key, want := range map[string]string{"member_retention_years": "4", "trusted_proxies": "127.0.0.1,10.0.0.0/8"} {
		if v, in, err := Get(path, key); err != nil || !in || v != want {
			t.Errorf("Get %s = %q, %v, %v; want %q", key, v, in, err, want)
		}
	}
	_, err := Set(path, "member_retention_years", "drei")
	var inv *InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "not a whole number") {
		t.Fatalf("Set non-number: %v", err)
	}
}

func TestSetDuplicateKeys(t *testing.T) {
	path := writeConfig(t, `{"tls": "off", "log_level": "info", "tls": "off"}`)
	if _, err := Set(path, "tls", "off"); err != nil {
		t.Fatal(err)
	}
	if got := readConfig(t, path); got != "{\n  \"tls\": \"off\",\n  \"log_level\": \"info\"\n}\n" {
		t.Fatalf("file:\n%s", got)
	}
}

func TestSetUnchanged(t *testing.T) {
	const content = `{"public_url":"https://verein.example"}`
	path := writeConfig(t, content)
	changed, err := Set(path, "public_url", "https://verein.example")
	if err != nil || changed {
		t.Fatalf("Set same value: changed %v, err %v", changed, err)
	}
	if got := readConfig(t, path); got != content {
		t.Fatalf("file rewritten: %q", got)
	}
}

func TestSetRejects(t *testing.T) {
	tests := []struct {
		name, content, key, value, want string
	}{
		{"ip", `{}`, "public_url", "https://203.0.113.5", "not an IP address"},
		{"no scheme", `{}`, "public_url", "verein.example", "absolute URL"},
		{"tls value", `{}`, "tls", "on", `is not one of "off", "acme"`},
		{"acme with localhost", `{}`, "tls", "acme", "must not be localhost"},
		{"acme with port", `{"public_url": "https://verein.example:8443"}`, "tls", "acme", "without port"},
		{"acme with addr", `{"addr": "127.0.0.1:8300", "public_url": "https://verein.example"}`, "tls", "acme", "addr"},
		{"port with acme", `{"tls": "acme", "public_url": "https://verein.example"}`, "public_url", "https://verein.example:8443", "without port"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfig(t, tc.content)
			_, err := Set(path, tc.key, tc.value)
			var inv *InvalidError
			if !errors.As(err, &inv) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Set %s=%s: %v; want InvalidError with %q", tc.key, tc.value, err, tc.want)
			}
			if got := readConfig(t, path); got != tc.content {
				t.Fatalf("file changed: %q", got)
			}
			noTempFiles(t, filepath.Dir(path))
		})
	}
}

func TestSetAcmeAfterPublicURL(t *testing.T) {
	path := writeConfig(t, `{"addr": "127.0.0.1:8300"}`)
	if _, err := Set(path, "public_url", "https://verein.example"); err != nil {
		t.Fatal(err)
	}
	if changed, err := Unset(path, "addr"); err != nil || !changed {
		t.Fatalf("Unset addr: %v, %v", changed, err)
	}
	if changed, err := Unset(path, "addr"); err != nil || changed {
		t.Fatalf("Unset again: %v, %v", changed, err)
	}
	if _, err := Set(path, "tls", "acme"); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load([]string{"VOS_CONFIG=" + path})
	if err != nil || cfg.TLS != TLSACME {
		t.Fatalf("Load: %+v, %v", cfg, err)
	}
}

func TestEditBrokenFile(t *testing.T) {
	const content = "{\n  \"tls\": \"off\",\n}"
	path := writeConfig(t, content)
	_, err := Set(path, "public_url", "https://verein.example")
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("Set on broken file: %v", err)
	}
	var inv *InvalidError
	if errors.As(err, &inv) {
		t.Fatal("a broken file is not an invalid value")
	}
	if _, _, err := Get(path, "tls"); err == nil {
		t.Fatal("Get on broken file: no error")
	}
	if got := readConfig(t, path); got != content {
		t.Fatalf("file changed: %q", got)
	}
}

func TestUnknownKey(t *testing.T) {
	path := writeConfig(t, `{}`)
	for _, f := range []func() error{
		func() error { _, err := Set(path, "port", "80"); return err },
		func() error { _, err := Unset(path, "port"); return err },
		func() error { _, _, err := Get(path, "port"); return err },
	} {
		if err := f(); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("err %v, want ErrUnknownKey", err)
		}
	}
}

func TestGetDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.json")
	if v, in, err := Get(path, "tls"); err != nil || in || v != TLSOff {
		t.Fatalf("Get missing file: %q, %v, %v", v, in, err)
	}
	path = writeConfig(t, `{"tls": "acme", "public_url": "https://verein.example"}`)
	if v, in, err := Get(path, "tls"); err != nil || !in || v != TLSACME {
		t.Fatalf("Get: %q, %v, %v", v, in, err)
	}
	if v, in, err := Get(path, "log_level"); err != nil || in || v != "info" {
		t.Fatalf("Get default: %q, %v, %v", v, in, err)
	}
}

func TestFilePathAndEnvOverride(t *testing.T) {
	if got := FilePath(nil); got != defaultPath {
		t.Errorf("FilePath = %q", got)
	}
	if got := FilePath([]string{"VOS_CONFIG=/srv/core.json"}); got != "/srv/core.json" {
		t.Errorf("FilePath = %q", got)
	}
	env := []string{"VOS_TLS=off", "VOS_PUBLIC_URL=", "PATH=/bin"}
	if got := EnvOverride(env, "tls"); got != "VOS_TLS" {
		t.Errorf("EnvOverride tls = %q", got)
	}
	if got := EnvOverride(env, "public_url"); got != "" {
		t.Errorf("EnvOverride public_url (empty) = %q", got)
	}
	if got := EnvOverride([]string{"VOS_PUBLIC_URL=https://x.example"}, "public_url"); got != "VOS_PUBLIC_URL" {
		t.Errorf("EnvOverride public_url = %q", got)
	}
	if got := EnvOverride(env, "nope"); got != "" {
		t.Errorf("EnvOverride unknown = %q", got)
	}
}

func TestKeysCoverFile(t *testing.T) {
	// Every key of the file is editable, so a new setting cannot be forgotten.
	got := strings.Join(Keys(), ",")
	want := "acme_directory_url,addr,data_dir,log_level,member_retention_years,public_url,tls,tls_http_addr,tls_https_addr,trusted_proxies"
	if got != want {
		t.Fatalf("Keys() = %s", got)
	}
}

func TestEditUnixFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes and links are Unix")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "core.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Set(link, "tls", "off"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced: %v, %v", fi.Mode(), err)
	}
	if fi, err := os.Stat(target); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v; want 0600", fi.Mode(), err)
	}
	if got := readConfig(t, target); !strings.Contains(got, `"tls": "off"`) {
		t.Fatalf("target: %q", got)
	}

	open := writeConfig(t, `{}`)
	if err := os.Chmod(open, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := Set(open, "tls", "off"); err == nil || !strings.Contains(err.Error(), "world-writable") {
		t.Fatalf("world-writable: %v", err)
	}
}
