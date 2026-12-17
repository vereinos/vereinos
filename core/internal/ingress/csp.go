package ingress

import (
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

// ceilingCSP is the policy the core adds to every module answer next to
// the one of the module. The browser enforces both, so a module can only
// narrow it (docs/ingress.md, "Obergrenze"). extra are browser_origins of
// the manifest the administration agreed to: images and requests only.
// Inline styles are allowed, since anything they load goes through
// img-src or font-src; the hashed styles of printouts stay valid.
func ceilingCSP(coreOrigin string, extra []string) string {
	more := ""
	for _, o := range extra {
		more += " " + o
	}
	return "default-src 'self'; script-src 'self' " + coreOrigin +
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
