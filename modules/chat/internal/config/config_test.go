package config

import (
	"errors"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	signIn := map[string]string{
		"VOS_MODULE_ID":               "chat",
		"VOS_MODULE_URL":              "https://chat-k7m2qx9a.verein.example",
		"VOS_OIDC_ISSUER":             "https://verein.example",
		"VOS_OIDC_CLIENT_ID":          "chat",
		"VOS_OIDC_CLIENT_SECRET_FILE": "/run/secrets/oidc_client_secret",
		"VOS_CORE_URL":                "http://core:8080",
	}
	with := func(base map[string]string, kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	readSecret := func(path string) ([]byte, error) {
		if path != "/run/secrets/oidc_client_secret" {
			return nil, errors.New("no such file")
		}
		return []byte("s3cret\n"), nil
	}
	tests := []struct {
		name   string
		env    map[string]string
		ok     bool
		signIn bool
		check  func(t *testing.T, c Config)
	}{
		{"nothing set: defaults, no sign-in", map[string]string{}, true, false, func(t *testing.T, c Config) {
			if c.ModuleID != "chat" || c.Addr != ":8080" || c.DataDir != "/data" || c.RetentionDays != 365 ||
				c.MaxFileBytes != 25<<20 || c.QuotaBytes != 5120<<20 {
				t.Fatalf("defaults %+v", c)
			}
		}},
		{"only the core", map[string]string{"VOS_CORE_URL": "http://core:8080/"}, true, false, func(t *testing.T, c Config) {
			if c.CoreURL != "http://core:8080" {
				t.Fatalf("core %q", c.CoreURL)
			}
		}},
		{"sign-in", signIn, true, true, func(t *testing.T, c Config) {
			if c.ClientSecret != "s3cret" || !c.SecureCookies() {
				t.Fatalf("%+v", c)
			}
		}},
		{"own variables", with(signIn, "VOS_CHAT_ADDR", "127.0.0.1:9999", "VOS_CHAT_DATA_DIR", "/tmp/x", "VOS_CHAT_RETENTION_DAYS", "30"), true, true, func(t *testing.T, c Config) {
			if c.Addr != "127.0.0.1:9999" || c.DataDir != "/tmp/x" || c.RetentionDays != 30 {
				t.Fatalf("%+v", c)
			}
		}},
		{"http for development", with(signIn, "VOS_MODULE_URL", "http://chat-k7m2qx9a.localhost:8300"), true, true, func(t *testing.T, c Config) {
			if c.SecureCookies() {
				t.Fatal("secure cookies on http")
			}
		}},
		{"file limits", with(signIn, "VOS_CHAT_MAX_FILE_MB", "100", "VOS_CHAT_QUOTA_MB", "100"), true, true, func(t *testing.T, c Config) {
			if c.MaxFileBytes != 100<<20 || c.QuotaBytes != 100<<20 {
				t.Fatalf("%+v", c)
			}
		}},
		{"largest quota", with(signIn, "VOS_CHAT_MAX_FILE_MB", "1", "VOS_CHAT_QUOTA_MB", "1048576"), true, true, func(t *testing.T, c Config) {
			if c.MaxFileBytes != 1<<20 || c.QuotaBytes != 1<<40 {
				t.Fatalf("%+v", c)
			}
		}},
		{"file 0 MB", with(signIn, "VOS_CHAT_MAX_FILE_MB", "0"), false, false, nil},
		{"file 101 MB", with(signIn, "VOS_CHAT_MAX_FILE_MB", "101"), false, false, nil},
		{"quota 99 MB", with(signIn, "VOS_CHAT_QUOTA_MB", "99"), false, false, nil},
		{"quota too large", with(signIn, "VOS_CHAT_QUOTA_MB", "1048577"), false, false, nil},
		{"quota text", with(signIn, "VOS_CHAT_QUOTA_MB", "5 GB"), false, false, nil},
		{"retention 0", with(signIn, "VOS_CHAT_RETENTION_DAYS", "0"), false, false, nil},
		{"retention 3651", with(signIn, "VOS_CHAT_RETENTION_DAYS", "3651"), false, false, nil},
		{"retention text", with(signIn, "VOS_CHAT_RETENTION_DAYS", "ein Jahr"), false, false, nil},
		{"partly configured", with(signIn, "VOS_OIDC_ISSUER", ""), false, false, nil},
		{"sign-in without core", with(signIn, "VOS_CORE_URL", ""), false, false, nil},
		{"secret file missing", with(signIn, "VOS_OIDC_CLIENT_SECRET_FILE", "/nope"), false, false, nil},
		{"client ID is not the module ID", with(signIn, "VOS_OIDC_CLIENT_ID", "imkerei"), false, false, nil},
		{"module URL with path", with(signIn, "VOS_MODULE_URL", "https://chat.example/x"), false, false, nil},
		{"module URL with query", with(signIn, "VOS_MODULE_URL", "https://chat.example?a=b"), false, false, nil},
		{"module URL not http", with(signIn, "VOS_MODULE_URL", "ftp://chat.example"), false, false, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Load(func(k string) string { return tc.env[k] }, readSecret)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok = %v", err, tc.ok)
			}
			if err != nil {
				if strings.Contains(err.Error(), "s3cret") {
					t.Fatal("secret in the error")
				}
				return
			}
			if c.SignIn() != tc.signIn {
				t.Fatalf("SignIn = %v", c.SignIn())
			}
			if tc.check != nil {
				tc.check(t, c)
			}
		})
	}
}
