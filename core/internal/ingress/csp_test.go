package ingress

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// beforeWorkers is the ceiling of a module without capabilities as it was
// before every module got worker-src 'self'; only that directive changed.
const beforeWorkers = "default-src 'self'; script-src 'self' http://localhost:8300; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:%s; media-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' http://localhost:8300%s; " +
	"worker-src 'none'; frame-src 'self' blob:; manifest-src 'self'; object-src 'none'; base-uri 'self'; " +
	"form-action 'self' http://localhost:8300; frame-ancestors 'none'"

func TestCeilingCSPString(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra []string
		more  string
	}{
		{"no browser_origins", nil, ""},
		{"empty browser_origins", []string{}, ""},
		{"one origin", []string{"https://tile.openstreetmap.org"}, " https://tile.openstreetmap.org"},
		{"two origins", []string{"https://a.example", "https://b.example"}, " https://a.example https://b.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ceilingCSP("http://localhost:8300", tc.extra, false)
			if n := strings.Count(got, "; worker-src 'self'; "); n != 1 {
				t.Errorf("worker-src 'self' %d times in %q, want once", n, got)
			}
			if strings.Count(got, "worker-src") != 1 {
				t.Errorf("worker-src more than once in %q", got)
			}
			if strings.Contains(got, "child-src") {
				t.Errorf("child-src in %q", got)
			}
			if strings.Contains(got, "unsafe-eval") {
				t.Errorf("unsafe-eval or wasm-unsafe-eval in %q", got)
			}
			for _, d := range strings.Split(got, ";") {
				f := strings.Fields(d)
				if len(f) == 0 {
					t.Fatalf("empty directive in %q", got)
				}
				switch f[0] {
				case "worker-src", "script-src", "default-src":
					for _, s := range f[1:] {
						if s == "blob:" || s == "data:" || s == "*" {
							t.Errorf("%s allows %s in %q", f[0], s, got)
						}
					}
				}
			}
			old := strings.ReplaceAll(beforeWorkers, "%s", tc.more)
			if want := strings.Replace(old, "worker-src 'none'", "worker-src 'self'", 1); got != want {
				t.Errorf("ceiling\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// With the capability wasm the ceiling allows WebAssembly and nothing
// else: 'wasm-unsafe-eval' once, in script-src only, never 'unsafe-eval'.
func TestCeilingCSPWasm(t *testing.T) {
	without := ceilingCSP("http://localhost:8300", []string{"https://a.example"}, false)
	got := ceilingCSP("http://localhost:8300", []string{"https://a.example"}, true)
	want := strings.Replace(without, "; script-src 'self' http://localhost:8300; ", "; script-src 'self' http://localhost:8300 'wasm-unsafe-eval'; ", 1)
	if got != want || got == without {
		t.Fatalf("ceiling with wasm\n%q\nwant\n%q", got, want)
	}
	if strings.Count(got, "'wasm-unsafe-eval'") != 1 || strings.Contains(got, "'unsafe-eval'") || strings.Contains(without, "wasm") {
		t.Fatalf("ceiling with wasm %q, without %q", got, without)
	}
}

func TestIsServiceWorkerScript(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header map[string]string
		want   bool
	}{
		{"none", nil, false},
		{"Service-Worker script", map[string]string{"Service-Worker": "script"}, true},
		{"Service-Worker Script", map[string]string{"Service-Worker": "Script"}, true},
		{"service-worker in lower case", map[string]string{"service-worker": "SCRIPT"}, true},
		{"Service-Worker other", map[string]string{"Service-Worker": "other"}, false},
		{"Sec-Fetch-Dest serviceworker", map[string]string{"Sec-Fetch-Dest": "serviceworker"}, true},
		{"Sec-Fetch-Dest ServiceWorker", map[string]string{"Sec-Fetch-Dest": "ServiceWorker"}, true},
		{"Sec-Fetch-Dest worker", map[string]string{"Sec-Fetch-Dest": "worker"}, false},
		{"Sec-Fetch-Dest sharedworker", map[string]string{"Sec-Fetch-Dest": "sharedworker"}, false},
		{"Sec-Fetch-Dest script", map[string]string{"Sec-Fetch-Dest": "script"}, false},
		{"both", map[string]string{"Service-Worker": "script", "Sec-Fetch-Dest": "serviceworker"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/sw.js", nil)
			for k, v := range tc.header {
				r.Header.Set(k, v)
			}
			if got := isServiceWorkerScript(r); got != tc.want {
				t.Errorf("isServiceWorkerScript = %v, want %v", got, tc.want)
			}
		})
	}
}
