package config

import (
	"strings"
	"testing"
)

// TestLoadTLS covers tls and the settings that only count with tls
// "acme". Every problem is its own error, naming key, value and source.
func TestLoadTLS(t *testing.T) {
	const pub = "VOS_PUBLIC_URL=https://verein.example"
	cases := []struct {
		name string
		file string
		env  []string
		// want are the expected errors, one per problem; none means valid.
		want []string
	}{
		{"off is the default", `{}`, nil, nil},
		{"acme with https host", `{}`, []string{"VOS_TLS=acme", pub}, nil},
		{"acme with :443", `{"tls": "acme", "public_url": "https://verein.example:443"}`, nil, nil},
		{"acme with own addresses and directory", `{"tls": "acme", "tls_http_addr": "127.0.0.1:8080", "tls_https_addr": "[::]:8443",
			"acme_directory_url": "https://acme-staging-v02.api.letsencrypt.org/directory"}`, []string{pub}, nil},
		{"off ignores the acme settings", `{"tls_http_addr": "80", "acme_directory_url": "http://x"}`, nil, nil},
		{"unknown mode", `{"tls": "on"}`, nil, []string{`tls: "on" is not one of "off", "acme" (from FILE)`}},
		{"unknown mode from env", `{}`, []string{"VOS_TLS=ACME"}, []string{`tls: "ACME" is not one of "off", "acme" (from VOS_TLS)`}},
		{"acme with http://localhost", `{"tls": "acme"}`, []string{"VOS_PUBLIC_URL=http://localhost"}, []string{
			`public_url: "http://localhost" must be https://<host name> without port with tls "acme", e.g. https://verein.example (from VOS_PUBLIC_URL)`,
			`public_url: "http://localhost" must not be localhost with tls "acme"`,
		}},
		{"acme with default public_url", `{"tls": "acme"}`, nil, []string{
			`public_url: "http://localhost:8300" must be https://<host name> without port`,
			`public_url: "http://localhost:8300" must not be localhost`,
		}},
		{"acme with https localhost subdomain", `{"tls": "acme", "public_url": "https://x.localhost"}`, nil, []string{
			`public_url: "https://x.localhost" must not be localhost with tls "acme"; a certificate needs a public host name (from FILE)`,
		}},
		{"acme with https name.localhost", `{"tls": "acme", "public_url": "https://verein.localhost"}`, nil, []string{
			`public_url: "https://verein.localhost" must not be localhost with tls "acme"; a certificate needs a public host name (from FILE)`,
		}},
		{"acme with http name.localhost", `{"tls": "acme", "public_url": "http://verein.localhost"}`, nil, []string{
			`public_url: "http://verein.localhost" must be https://<host name> without port with tls "acme", e.g. https://verein.example (from FILE)`,
			`public_url: "http://verein.localhost" must not be localhost with tls "acme"; a certificate needs a public host name (from FILE)`,
		}},
		{"off with http name.localhost", `{"tls": "off"}`, []string{"VOS_PUBLIC_URL=http://verein.localhost:8300"}, nil},
		{"acme with port 8443", `{"tls": "acme", "public_url": "https://verein.example:8443"}`, nil, []string{
			`public_url: "https://verein.example:8443" must be https://<host name> without port with tls "acme", e.g. https://verein.example (from FILE)`,
		}},
		{"acme with addr from file", `{"tls": "acme", "addr": "0.0.0.0:443"}`, []string{pub}, []string{
			`addr: "0.0.0.0:443" must not be set with tls "acme": remove it, or set tls_https_addr (from FILE)`,
		}},
		{"acme with addr from env", `{"tls": "acme"}`, []string{pub, "VOS_ADDR=127.0.0.1:8300"}, []string{
			`addr: "127.0.0.1:8300" must not be set with tls "acme"`,
		}},
		{"acme with bad listen addresses", `{"tls": "acme"}`, []string{pub, "VOS_TLS_HTTP_ADDR=80", "VOS_TLS_HTTPS_ADDR=:0"}, []string{
			`tls_http_addr: "80" is not host:port, e.g. :80 (from VOS_TLS_HTTP_ADDR)`,
			`tls_https_addr: ":0" has an invalid port, expected 1–65535 (from VOS_TLS_HTTPS_ADDR)`,
		}},
		{"acme with plain http directory", `{"tls": "acme"}`, []string{pub, "VOS_ACME_DIRECTORY_URL=http://pebble:14000/dir"}, []string{
			`acme_directory_url: "http://pebble:14000/dir" is not an https:// URL such as https://acme-v02.api.letsencrypt.org/directory (from VOS_ACME_DIRECTORY_URL)`,
		}},
		{"all problems at once", `{"tls": "acme", "addr": ":8300"}`, []string{"VOS_PUBLIC_URL=http://localhost:8300"}, []string{
			`addr: ":8300" must not be set`,
			`public_url: "http://localhost:8300" must be https://`,
			`public_url: "http://localhost:8300" must not be localhost`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noDefaultFile(t)
			path := writeFile(t, tc.file)
			cfg, err := Load(append([]string{"VOS_CONFIG=" + path}, tc.env...))
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Load = %+v, want errors %q", cfg, tc.want)
			}
			if n := len(leaves(err)); n != len(tc.want) {
				t.Errorf("want %d errors, got:\n%v", len(tc.want), err)
			}
			for _, w := range tc.want {
				wantErrContaining(t, err, strings.ReplaceAll(w, "FILE", path))
			}
		})
	}
}

func TestLoadTLSValues(t *testing.T) {
	noDefaultFile(t)
	path := writeFile(t, `{"tls": "acme", "tls_http_addr": ":8080", "public_url": "https://verein.example"}`)
	cfg, err := Load([]string{"VOS_CONFIG=" + path, "VOS_TLS_HTTPS_ADDR=:8443", "VOS_ACME_DIRECTORY_URL=" + LetsEncryptStagingURL})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLS != TLSACME || cfg.TLSHTTPAddr != ":8080" || cfg.TLSHTTPSAddr != ":8443" || cfg.ACMEDirectoryURL != LetsEncryptStagingURL || len(cfg.UnknownEnv) != 0 {
		t.Fatalf("cfg = %+v", cfg)
	}
	d := Defaults()
	if d.TLS != TLSOff || d.TLSHTTPAddr != ":80" || d.TLSHTTPSAddr != ":443" || d.ACMEDirectoryURL != LetsEncryptURL {
		t.Fatalf("defaults = %+v", d)
	}
}

// leaves expands errors.Join trees into their leaves.
func leaves(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var out []error
	for _, e := range joined.Unwrap() {
		out = append(out, leaves(e)...)
	}
	return out
}
