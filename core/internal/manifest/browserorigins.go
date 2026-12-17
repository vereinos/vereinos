package manifest

import (
	"strconv"
	"strings"
)

// MaxBrowserOrigins is how many origins browser_origins may list.
const MaxBrowserOrigins = 4

// maxHostLen is the longest DNS name.
const maxHostLen = 253

// ValidBrowserOrigin reports whether o can be an entry of browser_origins:
// https://<DNS name>[:port] in lowercase, without path, wildcard, IP
// address or a name of the own machine (localhost, *.localhost). The
// ingress puts it as it is into the ceiling CSP of the module
// (docs/ingress.md), so nothing else may pass.
func ValidBrowserOrigin(o string) bool {
	rest, ok := strings.CutPrefix(o, "https://")
	if !ok {
		return false
	}
	host, port, hasPort := strings.Cut(rest, ":")
	if hasPort {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	}
	if len(host) > maxHostLen {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if !validDNSLabel(l) {
			return false
		}
	}
	// A top-level domain never starts with a digit: 10.0.0.1 is an address.
	tld := labels[len(labels)-1]
	if tld[0] < 'a' || tld[0] > 'z' {
		return false
	}
	return tld != "localhost"
}

// validDNSLabel reports whether l is a DNS label in lowercase: 1–63
// letters, digits and dashes, no dash at either end.
func validDNSLabel(l string) bool {
	if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for i := 0; i < len(l); i++ {
		c := l[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// validateBrowserOrigins checks browser_origins: a present list has
// 1–MaxBrowserOrigins valid origins, each once.
func (m *Manifest) validateBrowserOrigins(fail func(format string, args ...any)) {
	o := m.BrowserOrigins
	if o == nil {
		return
	}
	if len(o) == 0 || len(o) > MaxBrowserOrigins {
		fail("browser_origins: 1–%d origins, got %d", MaxBrowserOrigins, len(o))
	}
	seen := make(map[string]bool, len(o))
	for _, s := range o {
		switch {
		case !ValidBrowserOrigin(s):
			fail("browser_origins: %q must be https://<DNS name>[:port] in lowercase, without path, *, IP address or localhost", s)
		case seen[s]:
			fail("browser_origins: %q is listed twice", s)
		}
		seen[s] = true
	}
}

// ValidBrowserOrigins reports whether list can be browser_origins of a
// manifest; nil and empty count as none. For lists that come from the
// supervisor, which checked the manifest already.
func ValidBrowserOrigins(list []string) bool {
	if len(list) == 0 {
		return true
	}
	m := Manifest{BrowserOrigins: list}
	ok := true
	m.validateBrowserOrigins(func(string, ...any) { ok = false })
	return ok
}
