package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/manifest"
)

// moduleCapabilities are the capabilities of the module under test as
// the ingress applies them: those its manifest asks for
// (capability.Requested), as if the administration had agreed.
func moduleCapabilities(m *manifest.Manifest) (offline, wasm bool) {
	req := capability.Requested(m)
	return slices.Contains(req, manifest.CapabilityOffline), slices.Contains(req, manifest.CapabilityWasm)
}

// IDs of the self-test modules for the capabilities (flows/selftest.spec.ts,
// docs/ingress.md): all serve the self-test pages (selftest.go) under
// their own address. selftestOffline may run a service worker,
// selftestWasm WebAssembly. selftestRevoke starts with offline, and the
// self-test switches it off (POST /testcore/capabilities) to see the
// worker go at the next update check. selftestNoVary is the same, but the
// test core takes Vary: Service-Worker off its answers (stripVary): the
// counter-check that the attack on the cache succeeds without the remedy,
// so the self-test can tell the remedy works. Only the test core can
// switch the remedy off, never vos-core.
const (
	selftestOffline = "selftest-offline"
	selftestWasm    = "selftest-wasm"
	selftestRevoke  = "selftest-widerruf"
	selftestNoVary  = "selftest-ohne-vary"
)

func selftestCapabilityModules(upstream string) []ingress.Module {
	return []ingress.Module{
		{ID: selftestOffline, Label: selftestOffline + addressSuffix, Upstream: upstream, Path: "/", Offline: true},
		{ID: selftestWasm, Label: selftestWasm + addressSuffix, Upstream: upstream, Path: "/", Wasm: true},
		{ID: selftestRevoke, Label: selftestRevoke + addressSuffix, Upstream: upstream, Path: "/", Offline: true},
		{ID: selftestNoVary, Label: selftestNoVary + addressSuffix, Upstream: upstream, Path: "/", Offline: true},
	}
}

// isWithoutVary reports whether host is the address of selftestNoVary.
func isWithoutVary(host string) bool {
	h, _, _ := strings.Cut(strings.ToLower(host), ":")
	return strings.HasPrefix(h, selftestNoVary+addressSuffix+".")
}

// stripVary drops Service-Worker from the Vary header of an answer: the
// remedy of the ingress switched off, for selftestNoVary only.
type stripVary struct {
	http.ResponseWriter
	wrote bool
}

func (s *stripVary) WriteHeader(code int) {
	if !s.wrote && code >= 200 {
		s.wrote = true
		h := s.Header()
		var keep []string
		for _, v := range h.Values("Vary") {
			if !strings.EqualFold(strings.TrimSpace(v), "Service-Worker") {
				keep = append(keep, v)
			}
		}
		h.Del("Vary")
		for _, v := range keep {
			h.Add("Vary", v)
		}
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *stripVary) Write(b []byte) (int, error) {
	if !s.wrote {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

func (s *stripVary) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// setCapabilities is POST /testcore/capabilities {"module", "offline",
// "wasm"}: the capabilities of a module from now on, as after the
// administration allowed or switched them off in the module view
// (PUT/DELETE /api/v1/modules/{id}/capabilities/{capability} of vos-core).
// module is the module under test (also when left out), selftestRevoke or
// selftestNoVary. The ingress gets a new table, as vos-core rebuilds it.
// Only the test core has it; like /testcore/ledger/advance it asks no
// secret, since it listens on 127.0.0.1 only and changes nothing but the
// table in memory.
func (tc *TestCore) setCapabilities(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Module  string `json:"module"`
		Offline bool   `json:"offline"`
		Wasm    bool   `json:"wasm"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	if in.Module == "" {
		in.Module = tc.moduleID
	}
	if in.Module != tc.moduleID && in.Module != selftestRevoke && in.Module != selftestNoVary {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "module"})
		return
	}
	tc.modsMu.Lock()
	defer tc.modsMu.Unlock()
	next := slices.Clone(tc.mods)
	found := false
	for i := range next {
		if next[i].ID == in.Module {
			next[i].Offline, next[i].Wasm = in.Offline, in.Wasm
			found = true
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "module"})
		return
	}
	routes, err := tc.proxy.Build(next, tc.routes.Load())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "build"})
		return
	}
	prev := tc.routes.Swap(routes)
	prev.Retire(routes)
	tc.mods = next
	writeJSON(w, http.StatusOK, in)
}
