package clientaddr

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func prefixes(ps ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ps))
	for i, p := range ps {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

func TestResolve(t *testing.T) {
	many := make([]string, 40)
	for i := range many {
		many[i] = "10.0.0.9"
	}
	cases := []struct {
		name    string
		trusted []netip.Prefix
		remote  string
		xff     []string
		want    string
	}{
		{"no trusted proxies ignore the header", nil, "10.0.0.5:4000", []string{"1.2.3.4"}, "10.0.0.5"},
		{"untrusted sender's header is ignored", prefixes("10.0.0.5/32"), "203.0.113.7:4000", []string{"1.2.3.4"}, "203.0.113.7"},
		{"trusted proxy without header", prefixes("10.0.0.5/32"), "10.0.0.5:4000", nil, "10.0.0.5"},
		{"forged left entry has no effect", prefixes("10.0.0.5/32"), "10.0.0.5:4000", []string{"6.6.6.6, 1.2.3.4"}, "1.2.3.4"},
		{"two trusted hops", prefixes("10.0.0.0/8"), "10.0.0.5:4000", []string{"1.2.3.4, 10.0.0.9"}, "1.2.3.4"},
		{"separate headers count as one list", prefixes("10.0.0.0/8"), "10.0.0.5:4000", []string{"6.6.6.6, 1.2.3.4", "10.0.0.9"}, "1.2.3.4"},
		{"unparsable entry ends at the last trusted hop", prefixes("10.0.0.5/32"), "10.0.0.5:4000", []string{"1.2.3.4, unknown"}, "10.0.0.5"},
		{"unparsable entry behind a trusted hop", prefixes("10.0.0.0/8"), "10.0.0.5:4000", []string{"unknown, 10.0.0.9"}, "10.0.0.9"},
		{"empty entry ends the search", prefixes("10.0.0.0/8"), "10.0.0.5:4000", []string{"1.2.3.4,,10.0.0.9"}, "10.0.0.9"},
		{"all entries trusted gives the left one", prefixes("10.0.0.0/8"), "10.0.0.5:4000", []string{"10.0.0.7, 10.0.0.8"}, "10.0.0.7"},
		{"more than 32 entries are cut off", prefixes("10.0.0.0/8"), "10.0.0.5:4000", []string{"1.2.3.4, " + strings.Join(many, ", ")}, "10.0.0.9"},
		{"IPv6 with port in header", prefixes("10.0.0.5/32"), "10.0.0.5:4000", []string{"[2001:db8::1]:443"}, "2001:db8::1"},
		{"IPv6 in brackets without port", prefixes("10.0.0.5/32"), "10.0.0.5:4000", []string{"[2001:db8::1]"}, "2001:db8::1"},
		{"IPv4-mapped in header", prefixes("10.0.0.5/32"), "10.0.0.5:4000", []string{"::ffff:1.2.3.4"}, "1.2.3.4"},
		{"IPv4 with port in header", prefixes("10.0.0.5/32"), "10.0.0.5:4000", []string{"1.2.3.4:80"}, "1.2.3.4"},
		{"IPv6 RemoteAddr trusted", prefixes("::1/128"), "[::1]:4000", []string{"1.2.3.4"}, "1.2.3.4"},
		{"IPv4-mapped RemoteAddr matches an IPv4 prefix", prefixes("10.0.0.0/8"), "[::ffff:10.0.0.5]:4000", []string{"1.2.3.4"}, "1.2.3.4"},
		{"zone is dropped", prefixes("fe80::/10"), "[fe80::1%eth0]:4000", []string{"fe80::2%eth0"}, "fe80::2"},
		{"invalid RemoteAddr", prefixes("10.0.0.0/8"), "unix-socket", []string{"1.2.3.4"}, "invalid IP"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = tc.remote
			for _, h := range tc.xff {
				req.Header.Add("X-Forwarded-For", h)
			}
			var got netip.Addr
			New(tc.trusted).Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = From(r)
			})).ServeHTTP(httptest.NewRecorder(), req)
			if got.String() != tc.want {
				t.Fatalf("From = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestIgnoredHeaders(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.5:4000"
	req.Header.Set("X-Real-IP", "1.2.3.4")
	req.Header.Set("Forwarded", "for=1.2.3.4")
	if got := New(prefixes("10.0.0.0/8")).resolve(req); got.String() != "10.0.0.5" {
		t.Fatalf("resolve = %s, want 10.0.0.5", got)
	}
}

func TestFromWithoutMiddleware(t *testing.T) {
	cases := map[string]string{
		"192.0.2.1:1234":        "192.0.2.1",
		"[2001:db8::1]:443":     "2001:db8::1",
		"[::ffff:192.0.2.1]:80": "192.0.2.1",
		"unix-socket":           "invalid IP",
	}
	for remote, want := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "1.2.3.4")
		if got := From(req); got.String() != want {
			t.Errorf("From(%q) = %s, want %s", remote, got, want)
		}
	}
}

func TestTrustedPeer(t *testing.T) {
	rs := New(prefixes("10.0.0.0/8"))
	for _, tc := range []struct {
		remote string
		xff    string
		want   bool
	}{
		{"10.0.0.5:4000", "", true},
		{"[::ffff:10.0.0.5]:4000", "", true},
		{"203.0.113.7:4000", "", false},
		// Only the direct sender counts, never the header.
		{"203.0.113.7:4000", "10.0.0.5", false},
		{"unix-socket", "", false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.remote
		if tc.xff != "" {
			r.Header.Set("X-Forwarded-For", tc.xff)
		}
		if got := rs.TrustedPeer(r); got != tc.want {
			t.Errorf("TrustedPeer(%s, xff %q) = %v, want %v", tc.remote, tc.xff, got, tc.want)
		}
	}
	if New(nil).TrustedPeer(httptest.NewRequest(http.MethodGet, "/", nil)) {
		t.Error("without trusted proxies no peer is trusted")
	}
}
