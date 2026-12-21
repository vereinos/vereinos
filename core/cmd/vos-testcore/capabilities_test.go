package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The self-test modules of the capabilities: every one gets Vary:
// Service-Worker but the counter-check selftestNoVary, from which only the
// test core takes it away; the one without capability and the one with
// wasm get the script of the core for a worker and the others that of
// the module; only the one with wasm has 'wasm-unsafe-eval' in its
// ceiling.
func TestSelftestCapabilities(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the self-test page is served on a unix socket, as in the container")
	}
	dir, err := os.MkdirTemp("", "vtc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	up, stop, err := serveSelftest(filepath.Join(dir, "s.sock"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	h := newCore(t, newFakeModule(t), up).Handler()
	host := func(id string) string { return "http://" + id + addressSuffix + ".localhost:8399" }
	sw := func(r *http.Request) { r.Header.Set("Service-Worker", "script") }
	for _, tc := range []struct {
		id         string
		vary       []string
		unregister bool
		wasm       bool
	}{
		{selftestID, []string{"Service-Worker"}, true, false},
		{selftestOffline, []string{"Service-Worker"}, false, false},
		{selftestWasm, []string{"Service-Worker"}, true, true},
		{selftestRevoke, []string{"Service-Worker"}, false, false},
		{selftestNoVary, nil, false, false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			script := do(t, h, http.MethodGet, host(tc.id)+"/cache/sw.js", nil, nil)
			b, _ := io.ReadAll(script.Body)
			if script.StatusCode != 200 || !strings.Contains(string(b), "worker-des-moduls") || script.Header.Get("Cache-Control") != "public, max-age=86400" {
				t.Fatalf("cache script: %d %q %q", script.StatusCode, script.Header, b)
			}
			if got := script.Header.Values("Vary"); !slices.Equal(got, tc.vary) {
				t.Fatalf("Vary %q, want %q", got, tc.vary)
			}
			worker := do(t, h, http.MethodGet, host(tc.id)+"/cache/sw.js", nil, sw)
			wb, _ := io.ReadAll(worker.Body)
			if got := strings.Contains(string(wb), "self.registration.unregister()"); got != tc.unregister {
				t.Fatalf("worker script %q, unregister %v", wb, tc.unregister)
			}
			page := do(t, h, http.MethodGet, host(tc.id)+"/cache/", nil, nil)
			csp := page.Header.Values("Content-Security-Policy")
			if page.StatusCode != 200 || len(csp) != 2 || strings.Contains(csp[1], "'wasm-unsafe-eval'") != tc.wasm {
				t.Fatalf("page: %d, CSP %q", page.StatusCode, csp)
			}
		})
	}
}

// POST /testcore/capabilities switches the capabilities of the module
// under test, as the module view of vos-core does: without offline a
// request for its worker script gets the script of the core.
func TestSetCapabilities(t *testing.T) {
	mod := newFakeModule(t)
	h := newCore(t, mod, "").Handler()
	sw := func(r *http.Request) { r.Header.Set("Service-Worker", "script") }
	unregisters := func() bool {
		resp := do(t, h, http.MethodGet, moduleURL+"/sw.js", nil, sw)
		b, _ := io.ReadAll(resp.Body)
		return strings.Contains(string(b), "self.registration.unregister()")
	}
	if unregisters() {
		t.Fatal("the module under test lost offline before the switch")
	}
	for _, tc := range []struct {
		body       string
		status     int
		unregister bool
	}{
		{`{"offline": false}`, 200, true},
		{`{"offline": true}`, 200, false},
		{`{"offline": "ja"}`, 400, false},
		{`{"camera": true}`, 400, false},
		{`{"module": "chat", "offline": false}`, 400, false},
		{`{"module": "imkerei", "offline": true}`, 200, false},
	} {
		resp := do(t, h, http.MethodPost, PublicURL+"/testcore/capabilities", strings.NewReader(tc.body), nil)
		if resp.StatusCode != tc.status || unregisters() != tc.unregister {
			t.Fatalf("%s: status %d, unregister %v", tc.body, resp.StatusCode, !tc.unregister)
		}
	}
}

// The self-test switches offline of selftestRevoke and selftestNoVary;
// selftestNoVary keeps its answers without Vary: Service-Worker.
func TestSetCapabilitiesSelftest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the self-test page is served on a unix socket, as in the container")
	}
	dir, err := os.MkdirTemp("", "vtc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	up, stop, err := serveSelftest(filepath.Join(dir, "s.sock"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	h := newCore(t, newFakeModule(t), up).Handler()
	for _, id := range []string{selftestRevoke, selftestNoVary} {
		resp := do(t, h, http.MethodPost, PublicURL+"/testcore/capabilities", strings.NewReader(`{"module": "`+id+`", "offline": false}`), nil)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", id, resp.StatusCode)
		}
		worker := do(t, h, http.MethodGet, "http://"+id+addressSuffix+".localhost:8399/cache/sw.js", nil, func(r *http.Request) { r.Header.Set("Service-Worker", "script") })
		b, _ := io.ReadAll(worker.Body)
		if !strings.Contains(string(b), "self.registration.unregister()") {
			t.Fatalf("%s: worker script %q", id, b)
		}
		if got := worker.Header.Values("Vary"); (id == selftestNoVary) != (len(got) == 0) {
			t.Fatalf("%s: Vary %q", id, got)
		}
	}
}
