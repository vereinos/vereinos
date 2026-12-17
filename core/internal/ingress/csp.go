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
func defaultCSP(coreOrigin string) string {
	return "default-src 'self'; script-src 'self' " + coreOrigin + "; connect-src 'self' " + coreOrigin + "; frame-ancestors 'none'"
}

// workerModules are the modules whose pages may register a service worker.
// A worker answers the navigations of its module with responses it builds
// itself, and those carry neither the CSP of the module nor the ceiling:
// for these modules the ceiling does not hold against their own worker.
// The four come from this project and pass its review and signature, and
// their offline mode needs the worker (decision of the maintainer,
// 2026-12-17; docs/ingress.md, "Service Worker"). Every other module gets
// worker-src 'none', and a worker it registered before is replaced by
// unregisterWorker. Whoever installs a module with one of these IDs by
// hand gets the exception as well.
var workerModules = map[string]bool{"beitraege": true, "finanzen": true, "imkerei": true, "spenden": true}

// unregisterWorker is the answer to every request for a service worker
// script (Service-Worker: script) of a module outside workerModules: the
// browser installs it as the update of a worker registered before, and it
// empties the caches of the module host and unregisters itself.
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
// workers allows service workers and other workers of the module's own
// origin (workerModules).
// Inline styles are allowed, since anything they load goes through
// img-src or font-src; the hashed styles of printouts stay valid.
func ceilingCSP(coreOrigin string, extra []string, workers bool) string {
	more := ""
	for _, o := range extra {
		more += " " + o
	}
	worker := "'none'"
	if workers {
		worker = "'self'"
	}
	return "default-src 'self'; script-src 'self' " + coreOrigin +
		"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:" + more +
		"; media-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' " + coreOrigin + more +
		"; worker-src " + worker + "; frame-src 'self' blob:; manifest-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self' " + coreOrigin +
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
