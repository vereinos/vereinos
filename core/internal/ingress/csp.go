package ingress

import (
	"io"
	"net/http"
	"net/url"
	"strings"
)

// defaultCSP applies to module answers without a CSP of their own. Scripts
// and requests may also go to the core: the top bar loads
// <core>/sdk/topbar.v1.js and fetches <core>/api/v1/topbar (sdk/topbar.md).
// wasm allows WebAssembly, as the ceiling does for a module with the
// effective capability wasm; a module with a CSP of its own allows it
// there itself.
func defaultCSP(coreOrigin string, wasm bool) string {
	script := "'self' " + coreOrigin
	if wasm {
		script += " 'wasm-unsafe-eval'"
	}
	return "default-src 'self'; script-src " + script + "; connect-src 'self' " + coreOrigin + "; frame-ancestors 'none'"
}

// unregisterWorker is the answer to every request for a service worker
// script (isServiceWorkerScript) of a module without the effective
// capability offline (Module.Offline): the browser installs it as the
// update of a worker registered before, and it empties the caches of the
// module host and unregisters itself. A service worker answers the
// navigations of its module with responses it builds itself, which carry
// neither the CSP of the module nor the ceiling; that is why it needs the
// consent of the administration (docs/modul-faehigkeiten.md).
const unregisterWorker = `self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => {
  e.waitUntil(
    (async () => {
      for (const k of await caches.keys()) await caches.delete(k);
      await self.registration.unregister();
    })(),
  );
});
`

// isServiceWorkerScript reports whether r fetches the script of a service
// worker. Browsers send Service-Worker: script with every such fetch, and
// those with fetch metadata also Sec-Fetch-Dest: serviceworker; either one
// counts, since the ceiling no longer blocks service workers itself.
// Dedicated and shared workers send Sec-Fetch-Dest worker or sharedworker.
func isServiceWorkerScript(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Service-Worker"), "script") ||
		strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "serviceworker")
}

// varyServiceWorker marks every answer of a module as depending on the
// request header Service-Worker. The browser fetches the script of a
// service worker with Service-Worker: script; with updateViaCache 'all'
// it may take that script from its HTTP cache instead, where a page of
// the module put it before as an ordinary script, and never ask the
// server (the cache gap, docs/ingress.md, "Service Worker"). Chromium
// checks the server at every new registration, but not at the update
// check of a registered worker within 24 hours: a module whose offline
// mode was switched off would keep its worker for that long. With Vary
// the cached answer, stored for a request without the header, does not
// match the request for the worker, which goes to the server and gets
// unregisterWorker. Every module gets it, with offline too: its own
// worker script is never cached (modifyResponse), and an ordinary copy of
// it must not stand in once offline is switched off. The value is added,
// never set: a Vary of the module stays.
func varyServiceWorker(h http.Header) { h.Add("Vary", "Service-Worker") }

// serveUnregisterWorker answers a request for a service worker script
// with unregisterWorker, without asking the module.
func serveUnregisterWorker(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, unregisterWorker)
}

// ceilingCSP is the policy the core adds to every module answer next to
// the one of the module. The browser enforces both, so a module can only
// narrow it (docs/ingress.md, "Obergrenze"). extra are browser_origins of
// the manifest the administration agreed to: images and requests only.
// Workers of the module's own origin are allowed for every module, never
// from blob: or data: URLs: a worker loaded over http(s) gets its policy
// from the headers of its script, which carry the ceiling as well. Which
// modules may run a service worker the server decides (Module.Offline).
// wasm adds 'wasm-unsafe-eval' to script-src, for a module with the
// effective capability wasm; never 'unsafe-eval'.
// Inline styles are allowed, since anything they load goes through
// img-src or font-src; the hashed styles of printouts stay valid.
func ceilingCSP(coreOrigin string, extra []string, wasm bool) string {
	more := ""
	for _, o := range extra {
		more += " " + o
	}
	script := "'self' " + coreOrigin
	if wasm {
		script += " 'wasm-unsafe-eval'"
	}
	return "default-src 'self'; script-src " + script +
		"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:" + more +
		"; media-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' " + coreOrigin + more +
		"; worker-src 'self'; frame-src 'self' blob:; manifest-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self' " + coreOrigin +
		"; frame-ancestors 'none'"
}

// validCSPOrigin reports whether o is an origin the ingress may write
// into a CSP as it is: scheme and host, no path, nothing that could end
// a source or directive. The manifest allows only https names
// (manifest.ValidBrowserOrigin); the test core also gives http ones.
func validCSPOrigin(o string) bool {
	u, err := url.Parse(o)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.ForceQuery {
		return false
	}
	return u.String() == o && !strings.ContainsAny(o, " \t;,'*")
}

// reportHeaders send violation reports and network errors to addresses
// of the module's choice; reports are not bound by any CSP and carry
// data in blocked-uri, so the ingress drops them.
var reportHeaders = []string{"Content-Security-Policy-Report-Only", "Report-To", "Reporting-Endpoints", "NEL"}

// limitCSP drops the report headers of a module answer, strips report-uri
// and report-to from its CSP and adds the ceiling. An answer without a
// CSP (or with one that was only reporting) gets def as well, so nothing
// gets looser than before.
func limitCSP(h http.Header, def, ceiling string) {
	for _, k := range reportHeaders {
		h.Del(k)
	}
	own := h.Values("Content-Security-Policy")
	h.Del("Content-Security-Policy")
	for _, p := range own {
		if p = withoutReports(p); p != "" {
			h.Add("Content-Security-Policy", p)
		}
	}
	if len(h.Values("Content-Security-Policy")) == 0 {
		h.Set("Content-Security-Policy", def)
	}
	h.Add("Content-Security-Policy", ceiling)
}

// withoutReports returns the policy list p without the directives
// report-uri and report-to and without policies left empty; p as it is
// when it has neither. A header value may hold several policies
// separated by commas.
func withoutReports(p string) string {
	changed := false
	var policies []string
	for _, pol := range strings.Split(p, ",") {
		var dirs []string
		for _, d := range strings.Split(pol, ";") {
			f := strings.Fields(d)
			if len(f) == 0 {
				continue
			}
			if name := strings.ToLower(f[0]); name == "report-uri" || name == "report-to" {
				changed = true
				continue
			}
			dirs = append(dirs, strings.TrimSpace(d))
		}
		if len(dirs) > 0 {
			policies = append(policies, strings.Join(dirs, "; "))
		}
	}
	if !changed {
		return strings.TrimSpace(p)
	}
	return strings.Join(policies, ", ")
}
