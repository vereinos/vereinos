package setupdomain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/certs"
	"codeberg.org/oerm/vereinos/core/internal/config"
)

const host = "verein.example"

// fakeAuth lets the account in the header X-Account in: "admin" holds
// every right, any other account only core.club.write; without the header
// the request is not signed in.
type fakeAuth struct{}

func (fakeAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	id := r.Header.Get("X-Account")
	switch {
	case id == "":
		return access.Principal{}, access.ErrUnauthenticated
	case id != "admin" && !strings.HasPrefix(id, "admin-") && right != access.ClubWrite:
		return access.Principal{}, access.ErrForbidden
	}
	return access.Principal{ID: id}, nil
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

// fakeChecker records the hosts it was asked for and answers from results
// by host, or with the "*" entry for any other host.
type fakeChecker struct {
	mu      sync.Mutex
	asked   []string
	results map[string]certs.Result
	// block, if set, holds every check until it is closed; entered gets a
	// value when a check starts.
	block   chan struct{}
	entered chan struct{}
}

func (f *fakeChecker) CheckPublic(_ context.Context, h string) certs.Result {
	f.mu.Lock()
	f.asked = append(f.asked, h)
	res, ok := f.results[h]
	if !ok {
		res = f.results["*"]
	}
	block, entered := f.block, f.entered
	f.mu.Unlock()
	if entered != nil {
		entered <- struct{}{}
	}
	if block != nil {
		<-block
	}
	return res
}

func (f *fakeChecker) hosts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// fakeResolver answers from dns, or "no such host"; it records the names.
type fakeResolver struct {
	mu    sync.Mutex
	dns   map[string][]netip.Addr
	asked []string
}

func (f *fakeResolver) LookupNetIP(_ context.Context, _, h string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, h)
	if a, ok := f.dns[h]; ok {
		return slices.Clone(a), nil
	}
	if a, ok := f.dns["*"]; ok && strings.HasSuffix(h, "."+host) {
		return slices.Clone(a), nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: h, IsNotFound: true}
}

var (
	ourIP   = netip.MustParseAddr("203.0.113.10")
	ourIP6  = netip.MustParseAddr("2001:db8::10")
	otherIP = netip.MustParseAddr("198.51.100.7")
)

// ifaces is a typical server: loopback, a private and a public IPv4
// address, link-local, unique local and public IPv6 addresses, unsorted.
func ifaces() ([]net.Addr, error) {
	n := func(cidr string) net.Addr {
		ip, ipnet, err := net.ParseCIDR(cidr)
		if err != nil {
			panic(err)
		}
		ipnet.IP = ip
		return ipnet
	}
	return []net.Addr{
		n("127.0.0.1/8"), n("::1/128"), n("10.0.0.5/24"), n("203.0.113.10/24"), n("fe80::1/64"),
		n("fd00::1/64"), n("2001:db8::10/64"), n("100.64.0.1/10"), n("203.0.113.9/24"),
		&net.IPAddr{IP: net.ParseIP("2001:db8::2")}, n("203.0.113.10/32"),
	}, nil
}

type fixture struct {
	t       *testing.T
	h       http.Handler
	clock   *clock
	checker *fakeChecker
	dns     *fakeResolver
	logs    *bytes.Buffer
	status  []certs.HostStatus
}

type fixtureOpts struct {
	tls       string
	publicURL string
	ifaces    func() ([]net.Addr, error)
}

func newFixture(t *testing.T, o fixtureOpts) *fixture {
	t.Helper()
	f := &fixture{
		t:       t,
		clock:   &clock{t: time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)},
		checker: &fakeChecker{results: map[string]certs.Result{"*": {Reason: certs.ReasonOK}}},
		dns:     &fakeResolver{dns: map[string][]netip.Addr{}},
		logs:    &bytes.Buffer{},
	}
	if o.tls == "" {
		o.tls = config.TLSACME
	}
	if o.publicURL == "" {
		o.publicURL = "https://Verein.Example"
	}
	if o.ifaces == nil {
		o.ifaces = ifaces
	}
	h, err := NewHandler(Options{
		PublicURL: o.publicURL, TLS: o.tls, Checker: f.checker, Resolver: f.dns, InterfaceAddrs: o.ifaces,
		Status: func(context.Context) ([]certs.HostStatus, error) { return f.status, nil },
		Now:    f.clock.Now,
		Logger: slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	f.h = h
	return f
}

func (f *fixture) do(account, method, path, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if account != "" {
		req.Header.Set("X-Account", account)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) get(account string) *httptest.ResponseRecorder {
	return f.do(account, "GET", Prefix, "", "")
}

func (f *fixture) check(account string) *httptest.ResponseRecorder {
	return f.do(account, "POST", Prefix+"/check", "application/json", "{}")
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, code int, errCode string) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, code, rec.Body.String())
	}
	if errCode != "" {
		if got := decode[errorJSON](t, rec); got.Error != errCode {
			t.Fatalf("error = %q, want %q", got.Error, errCode)
		}
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
}

func TestAccess(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	for _, tc := range []struct {
		account string
		code    int
		err     string
	}{
		{"", http.StatusUnauthorized, "unauthenticated"},
		{"club-writer", http.StatusForbidden, "forbidden"},
		{"admin", http.StatusOK, ""},
	} {
		wantStatus(t, f.get(tc.account), tc.code, tc.err)
		wantStatus(t, f.check(tc.account), tc.code, tc.err)
	}
	// The right is checked before anything else, also before the body.
	wantStatus(t, f.do("", "POST", Prefix+"/check", "text/plain", "x"), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, f.do("club-writer", "POST", Prefix+"/check", "", ""), http.StatusForbidden, "forbidden")

	f.clock.Add(time.Minute)
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"} {
		wantStatus(t, f.do("admin", "POST", Prefix+"/check", ct, "{}"), http.StatusUnsupportedMediaType, "unsupported_media_type")
	}
	for _, body := range []string{"", `{"host":"intern.example"}`, `[]`, `{} {}`} {
		wantStatus(t, f.do("admin", "POST", Prefix+"/check", "application/json", body), http.StatusBadRequest, "invalid_body")
	}
	wantStatus(t, f.do("admin", "POST", Prefix+"/check", "application/json", `{"x":"`+strings.Repeat("a", 2000)+`"}`), http.StatusRequestEntityTooLarge, "too_large")
	if n := len(f.checker.hosts()); n != 2 {
		t.Fatalf("%d hosts checked, want 2 of the one allowed check", n)
	}
	wantStatus(t, f.do("admin", "PUT", Prefix, "application/json", "{}"), http.StatusMethodNotAllowed, "")
}

func TestGet(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	until := time.Date(2027, 1, 20, 8, 0, 0, 0, time.UTC)
	next := time.Date(2026, 10, 24, 9, 5, 0, 0, time.FixedZone("CEST", 2*3600))
	f.status = []certs.HostStatus{
		{Host: "imkerei-k7m2qx9a.verein.example", State: "pending", Reason: certs.ReasonDNSMissing, NextAttempt: next},
		{Host: host, State: "valid", Reason: certs.ReasonOK, NotAfter: until},
	}
	rec := f.get("admin")
	wantStatus(t, rec, http.StatusOK, "")
	want := `{"host":"verein.example","host_is_ip":false,"tls":"acme",` +
		`"addrs":{"v4":["203.0.113.9","203.0.113.10"],"v6":["2001:db8::2","2001:db8::10"]},` +
		`"records":[` +
		`{"type":"A","name":"verein.example","value":"203.0.113.9"},{"type":"A","name":"verein.example","value":"203.0.113.10"},` +
		`{"type":"AAAA","name":"verein.example","value":"2001:db8::2"},{"type":"AAAA","name":"verein.example","value":"2001:db8::10"},` +
		`{"type":"A","name":"*.verein.example","value":"203.0.113.9"},{"type":"A","name":"*.verein.example","value":"203.0.113.10"},` +
		`{"type":"AAAA","name":"*.verein.example","value":"2001:db8::2"},{"type":"AAAA","name":"*.verein.example","value":"2001:db8::10"}],` +
		`"hosts":[` +
		`{"host":"imkerei-k7m2qx9a.verein.example","state":"pending","reason":"dns_missing","valid_until":null,"next_attempt":"2026-10-24T07:05:00Z"},` +
		`{"host":"verein.example","state":"valid","reason":"ok","valid_until":"2027-01-20T08:00:00Z","next_attempt":null}]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("GET =\n%s\nwant\n%s", got, want)
	}
	// No network: no DNS query, no probe.
	if len(f.dns.asked)+len(f.checker.hosts()) != 0 {
		t.Fatalf("GET looked up %v, checked %v", f.dns.asked, f.checker.hosts())
	}
}

func TestGetBehindNATAndOff(t *testing.T) {
	onlyPrivate := func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("10.0.0.5"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	f := newFixture(t, fixtureOpts{tls: config.TLSOff, ifaces: onlyPrivate})
	f.status = []certs.HostStatus{{Host: host, State: "valid"}} // from an earlier run with acme
	rec := f.get("admin")
	wantStatus(t, rec, http.StatusOK, "")
	want := `{"host":"verein.example","host_is_ip":false,"tls":"off","addrs":{"v4":[],"v6":[]},"records":[],"hosts":[]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("GET = %s, want %s", got, want)
	}

	broken := func() ([]net.Addr, error) { return nil, errors.New("no interfaces") }
	f = newFixture(t, fixtureOpts{ifaces: broken})
	rec = f.get("admin")
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[domainJSON](t, rec); len(got.Addrs.V4)+len(got.Addrs.V6)+len(got.Records) != 0 {
		t.Fatalf("GET = %+v", got)
	}
}

func TestHostIsIP(t *testing.T) {
	for _, u := range []string{"https://203.0.113.10", "http://[2001:db8::10]:8300"} {
		f := newFixture(t, fixtureOpts{tls: config.TLSOff, publicURL: u})
		got := decode[domainJSON](t, f.get("admin"))
		if !got.HostIsIP || len(got.Records) != 0 {
			t.Fatalf("%s: GET = %+v", u, got)
		}
		wantStatus(t, f.check("admin"), http.StatusConflict, "host_is_ip")
	}
}

func TestPublicAddrs(t *testing.T) {
	v4, v6, err := PublicAddrs(ifaces)
	if err != nil {
		t.Fatal(err)
	}
	a := netip.MustParseAddr
	if want := []netip.Addr{a("203.0.113.9"), a("203.0.113.10")}; !slices.Equal(v4, want) {
		t.Errorf("v4 = %v, want %v", v4, want)
	}
	if want := []netip.Addr{a("2001:db8::2"), a("2001:db8::10")}; !slices.Equal(v6, want) {
		t.Errorf("v6 = %v, want %v", v6, want)
	}
	if _, _, err := PublicAddrs(func() ([]net.Addr, error) { return nil, errors.New("x") }); err == nil {
		t.Error("no error")
	}

	got := Records(host, []netip.Addr{ourIP}, []netip.Addr{ourIP6})
	want := []Record{
		{"A", host, "203.0.113.10"}, {"AAAA", host, "2001:db8::10"},
		{"A", "*." + host, "203.0.113.10"}, {"AAAA", "*." + host, "2001:db8::10"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Records = %v, want %v", got, want)
	}
	if got := Records(host, []netip.Addr{ourIP}, nil); len(got) != 2 || got[0].Type != "A" || got[1].Name != "*."+host {
		t.Errorf("Records without IPv6 = %v", got)
	}
}

var label = regexp.MustCompile(`^[a-z0-9]{12}\.verein\.example$`)

// The wildcard check asks a new random name below the host each time and
// does not say it.
func TestCheckWildcardName(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.checker.results = map[string]certs.Result{
		host: {Reason: certs.ReasonOK},
		"*":  {Reason: certs.ReasonDNSMissing},
	}
	var bodies []string
	for range 2 {
		rec := f.check("admin")
		wantStatus(t, rec, http.StatusOK, "")
		bodies = append(bodies, rec.Body.String())
		f.clock.Add(accountInterval)
	}
	all := f.checker.hosts()
	asked := slices.DeleteFunc(slices.Clone(all), func(h string) bool { return h == host })
	if len(all) != 4 || len(asked) != 2 {
		t.Fatalf("checked %v, want the host twice and two other names", all)
	}
	if !label.MatchString(asked[0]) || !label.MatchString(asked[1]) || asked[0] == asked[1] {
		t.Fatalf("wildcard names %q, %q", asked[0], asked[1])
	}
	for i, b := range bodies {
		if strings.Contains(b, asked[0][:12]) || strings.Contains(b, asked[1][:12]) {
			t.Fatalf("answer %d holds the random name: %s", i, b)
		}
		want := `{"mode":"http","host":{"reason":"ok","addrs":[]},"wildcard":{"reason":"dns_missing","addrs":[]}}`
		if strings.TrimSpace(b) != want {
			t.Fatalf("answer %d = %s, want %s", i, b, want)
		}
	}
	if len(f.dns.asked) != 0 {
		t.Fatalf("acme mode looked up %v itself", f.dns.asked)
	}
}

// With tls "off" only DNS is checked, against the own public addresses;
// nothing is probed.
func TestCheckOff(t *testing.T) {
	f := newFixture(t, fixtureOpts{tls: config.TLSOff})
	f.dns.dns[host] = []netip.Addr{ourIP, otherIP}
	f.dns.dns["*"] = []netip.Addr{netip.MustParseAddr("10.0.0.5")}
	rec := f.check("admin")
	wantStatus(t, rec, http.StatusOK, "")
	want := `{"mode":"dns","host":{"reason":"dns_other_host","addrs":["198.51.100.7"]},"wildcard":{"reason":"not_public","addrs":["10.0.0.5"]}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("check = %s, want %s", got, want)
	}
	if n := len(f.checker.hosts()); n != 0 {
		t.Fatalf("probed %d hosts with tls off", n)
	}
	if len(f.dns.asked) != 2 || !slices.Contains(f.dns.asked, host) {
		t.Fatalf("looked up %v", f.dns.asked)
	}

	f.clock.Add(accountInterval)
	f.dns.dns[host] = []netip.Addr{ourIP, ourIP6}
	f.dns.dns["*"] = []netip.Addr{netip.MustParseAddr("203.0.113.9")}
	want = `{"mode":"dns","host":{"reason":"ok","addrs":[]},"wildcard":{"reason":"ok","addrs":[]}}`
	if got := strings.TrimSpace(f.check("admin").Body.String()); got != want {
		t.Fatalf("check = %s, want %s", got, want)
	}
}

func retryAfter(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	ra := rec.Header().Get("Retry-After")
	if ra == "" {
		t.Fatal("no Retry-After")
	}
	return ra
}

func TestRateLimitPerAccount(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	wantStatus(t, f.check("admin"), http.StatusOK, "")
	f.clock.Add(3500 * time.Millisecond)
	rec := f.check("admin")
	wantStatus(t, rec, http.StatusTooManyRequests, codeLimited)
	if ra := retryAfter(t, rec); ra != "7" {
		t.Fatalf("Retry-After = %q, want 7", ra)
	}
	// Another account is not held up.
	wantStatus(t, f.check("admin-2"), http.StatusOK, "")
	f.clock.Add(accountInterval - 3500*time.Millisecond)
	wantStatus(t, f.check("admin"), http.StatusOK, "")
	if n := len(f.checker.hosts()); n != 6 {
		t.Fatalf("%d hosts checked, want 6", n)
	}
}

func TestRateLimitPerHour(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	for i := range windowChecks {
		wantStatus(t, f.check("admin"), http.StatusOK, "")
		if i < windowChecks-1 {
			f.clock.Add(accountInterval)
		}
	}
	// 60 checks took 590 s; the 61st waits until the first is an hour old.
	f.clock.Add(accountInterval)
	rec := f.check("admin-2")
	wantStatus(t, rec, http.StatusTooManyRequests, codeLimited)
	if ra := retryAfter(t, rec); ra != "3000" {
		t.Fatalf("Retry-After = %q, want 3000", ra)
	}
	f.clock.Add(3000 * time.Second)
	wantStatus(t, f.check("admin-2"), http.StatusOK, "")
	wantStatus(t, f.check("admin-3"), http.StatusTooManyRequests, codeLimited)
}

func TestRateLimitBusy(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.checker.block = make(chan struct{})
	f.checker.entered = make(chan struct{}, 8)
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- f.check("admin") }()
	<-f.checker.entered
	rec := f.check("admin-2")
	wantStatus(t, rec, http.StatusTooManyRequests, codeBusy)
	retryAfter(t, rec)
	close(f.checker.block)
	wantStatus(t, <-done, http.StatusOK, "")
	// Afterwards the other account may check; busy did not count.
	wantStatus(t, f.check("admin-2"), http.StatusOK, "")
}

// Logs of a check hold reason codes, but no addresses and no host names.
func TestLogsHoldNoAddresses(t *testing.T) {
	for _, mode := range []string{config.TLSACME, config.TLSOff} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t, fixtureOpts{tls: mode})
			f.checker.results = map[string]certs.Result{
				host: {Reason: certs.ReasonDNSOtherHost, Addrs: []netip.Addr{otherIP}},
				"*":  {Reason: certs.ReasonNotPublic, Addrs: []netip.Addr{netip.MustParseAddr("10.0.0.5")}},
			}
			f.dns.dns[host] = []netip.Addr{ourIP, otherIP}
			f.dns.dns["*"] = []netip.Addr{netip.MustParseAddr("10.0.0.5")}
			rec := f.check("admin")
			wantStatus(t, rec, http.StatusOK, "")
			if !strings.Contains(rec.Body.String(), "198.51.100.7") {
				t.Fatalf("answer lacks the address: %s", rec.Body.String())
			}
			f.get("admin")
			logs := f.logs.String()
			if !strings.Contains(logs, "host_reason=dns_other_host") || !strings.Contains(logs, "wildcard_reason=not_public") {
				t.Fatalf("logs lack the reasons:\n%s", logs)
			}
			for _, secret := range append([]string{"verein", "example", "198.51.100", "203.0.113", "10.0.0", "2001:db8"}, f.dns.asked...) {
				if strings.Contains(strings.ToLower(logs), secret) {
					t.Fatalf("logs hold %q:\n%s", secret, logs)
				}
			}
		})
	}
}

func TestNewHandlerRefuses(t *testing.T) {
	status := func(context.Context) ([]certs.HostStatus, error) { return nil, nil }
	for name, o := range map[string]Options{
		"no host":         {PublicURL: "https://", TLS: config.TLSOff, Status: status},
		"acme no checker": {PublicURL: "https://verein.example", TLS: config.TLSACME, Status: status},
		"unknown tls":     {PublicURL: "https://verein.example", TLS: "on", Status: status},
		"no status":       {PublicURL: "https://verein.example", TLS: config.TLSOff},
	} {
		if _, err := NewHandler(o, fakeAuth{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := NewHandler(Options{PublicURL: "https://verein.example", TLS: config.TLSOff, Status: status}, nil); err == nil {
		t.Error("no authorizer: no error")
	}
}

func TestRandomLabel(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		l := randomLabel()
		if !label.MatchString(l + "." + host) {
			t.Fatalf("label %q", l)
		}
		seen[l] = true
	}
	if len(seen) != 200 {
		t.Fatalf("%d distinct labels of 200", len(seen))
	}
}

// The web UI has a text for every reason code of package certs: its list
// in web/app/src/lib/domain.ts (which a vitest compares with de and en)
// equals the codes of certs.Hints plus ok.
func TestReasonCodesMatchWebUI(t *testing.T) {
	src, err := os.ReadFile("../../../web/app/src/lib/domain.ts")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)export const REASON_CODES = \[(.*?)\] as const;`).FindSubmatch(src)
	if m == nil {
		t.Fatal("REASON_CODES not found in domain.ts")
	}
	var web []string
	for _, q := range regexp.MustCompile(`'([a-z0-9_]+)'`).FindAllSubmatch(m[1], -1) {
		web = append(web, string(q[1]))
	}
	want := append(slices.Collect(maps.Keys(certs.Hints)), certs.ReasonOK)
	slices.Sort(web)
	slices.Sort(want)
	if !slices.Equal(web, want) {
		t.Fatalf("REASON_CODES = %v, want %v", web, want)
	}
}
