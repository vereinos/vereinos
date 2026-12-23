package certs

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/ingress"
)

// The whole way of a new host: self-test, trial at staging, order, valid;
// then the handshake gets the certificate.
func TestIssue(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.tick()
	s := f.status(coreHost)
	if s.State != stateValid || s.Reason != ReasonOK || !s.NextAttempt.IsZero() || s.NotAfter.IsZero() {
		t.Fatalf("status = %+v", s)
	}
	if f.staging.Orders() != 1 || f.staging.Validations() != 1 || f.staging.Issued() != 0 {
		t.Errorf("staging: %d orders, %d validations, %d issued; want a trial authorization only", f.staging.Orders(), f.staging.Validations(), f.staging.Issued())
	}
	if f.prod.Orders() != 1 || f.prod.Issued() != 1 {
		t.Errorf("production: %d orders, %d issued", f.prod.Orders(), f.prod.Issued())
	}
	if c := append(f.prod.Contacts(), f.staging.Contacts()...); len(c) != 0 {
		t.Errorf("accounts have contacts %q", c)
	}
	handshake(t, f, coreHost)

	// No open token is left behind.
	m := f.manager()
	m.mu.RLock()
	open := len(m.tokens)
	m.mu.RUnlock()
	if open != 0 {
		t.Errorf("%d tokens still open", open)
	}
	// A valid host is not ordered again.
	f.clock.Add(time.Hour)
	f.tick()
	if f.prod.Orders() != 1 {
		t.Errorf("valid host ordered again: %d orders", f.prod.Orders())
	}
}

// handshake runs a TLS handshake against GetCertificate and verifies the
// chain with the fake CA at the time of the fixture clock.
func handshake(t *testing.T, f *fixture, host string) {
	t.Helper()
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	srv := tls.Server(c2, &tls.Config{GetCertificate: f.manager().GetCertificate})
	errc := make(chan error, 1)
	go func() { errc <- srv.Handshake() }()
	cl := tls.Client(c1, &tls.Config{ServerName: host, RootCAs: f.prod.Roots(), Time: f.clock.Now})
	if err := cl.Handshake(); err != nil {
		t.Fatalf("handshake for %s: %v", host, err)
	}
	if err := <-errc; err != nil {
		t.Fatalf("server handshake: %v", err)
	}
}

func TestGetCertificateUnknownAndPending(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.setDNS(coreHost) // no records: the host stays pending
	f.tick()
	for _, name := range []string{coreHost, "evil.example", "", "x." + coreHost} {
		if c, err := f.manager().GetCertificate(hello(name)); c != nil || err == nil {
			t.Errorf("GetCertificate(%q) = %v, %v; want an error", name, c, err)
		}
	}
	if n := f.prod.Requests() + f.staging.Requests(); n != 0 {
		t.Fatalf("the CA got %d requests", n)
	}
	if f.rows("tls_hosts", "evil.example") != 0 {
		t.Fatal("an unknown SNI name got a row")
	}
}

// Check with a replaceable resolver; the CA never hears of it.
func TestCheck(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.manager().checkTimeout = 300 * time.Millisecond
	for _, tc := range []struct {
		name  string
		addrs []netip.Addr
		want  string
		bad   []netip.Addr
	}{
		{"no records", nil, ReasonDNSMissing, nil},
		{"own address", []netip.Addr{ourIP}, ReasonOK, nil},
		{"own IPv4 and IPv6", []netip.Addr{ourIP, ourIP6}, ReasonOK, nil},
		{"IPv4-mapped own address", []netip.Addr{netip.AddrFrom16(ourIP.As16())}, ReasonOK, nil},
		{"foreign address", []netip.Addr{foreignIP}, ReasonDNSOtherHost, []netip.Addr{foreignIP}},
		{"own A, foreign AAAA", []netip.Addr{ourIP, ourIP6, foreignIP6}, ReasonDNSOtherHost, []netip.Addr{foreignIP6}},
		{"foreign and closed", []netip.Addr{deadIP, foreignIP, foreignIP6}, ReasonDNSOtherHost, []netip.Addr{foreignIP, foreignIP6}},
		{"port 80 closed", []netip.Addr{deadIP}, ReasonPort80Unreachable, []netip.Addr{deadIP}},
		{"no answer", []netip.Addr{slowIP}, ReasonTimeout, []netip.Addr{slowIP}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := strings.NewReplacer(" ", "-", ",", "").Replace(strings.ToLower(tc.name)) + ".verein.example"
			if tc.addrs != nil {
				f.setDNS(host, tc.addrs...)
			}
			if got := f.manager().Check(context.Background(), host); got.Reason != tc.want || !slices.Equal(got.Addrs, tc.bad) {
				t.Fatalf("Check = %q %v, want %q %v", got.Reason, got.Addrs, tc.want, tc.bad)
			}
		})
	}
	if n := f.prod.Requests() + f.staging.Requests(); n != 0 {
		t.Fatalf("the CA got %d requests", n)
	}
}

// A failing self-test waits 5 min, 15 min, 1 h and then hourly, without
// asking the CA.
func TestSelfTestBackoff(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.setDNS(coreHost, foreignIP)
	for _, wait := range []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour, time.Hour} {
		f.tick()
		s := f.status(coreHost)
		if s.State != statePending || s.Reason != ReasonDNSOtherHost || !s.NextAttempt.Equal(f.clock.Now().Add(wait)) {
			t.Fatalf("status = %+v, want dns_other_host and next attempt in %v", s, wait)
		}
		f.clock.Add(wait - time.Second)
		f.tick() // not yet due
		f.clock.Add(time.Second)
	}
	if n := f.prod.Requests() + f.staging.Requests(); n != 0 {
		t.Fatalf("the CA got %d requests", n)
	}
	// Once DNS is right, the host gets its certificate.
	f.setDNS(coreHost, ourIP)
	f.tick()
	if s := f.status(coreHost); s.State != stateValid {
		t.Fatalf("status = %+v", s)
	}
}

// Failed validations wait 1 h and 6 h; the third pauses the host. The
// waits survive a restart, and `tls retry` lifts the pause.
func TestACMEBackoffPauseRestartRetry(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	f.prod.SetFailValidation(true)
	f.tick()
	s := f.status(coreHost)
	if s.State != statePending || s.Reason != ReasonACMEFailed || !s.NextAttempt.Equal(f.clock.Now().Add(time.Hour)) || f.prod.Orders() != 1 {
		t.Fatalf("after 1st failure: %+v, %d orders", s, f.prod.Orders())
	}
	// Restart: the new manager does not order before the stored attempt.
	f.restart(fixtureOpts{noStaging: true})
	f.clock.Add(59 * time.Minute)
	f.tick()
	if f.prod.Orders() != 1 {
		t.Fatalf("ordered before the next attempt after a restart: %d orders", f.prod.Orders())
	}
	f.clock.Add(time.Minute)
	f.tick()
	s = f.status(coreHost)
	if f.prod.Orders() != 2 || s.Reason != ReasonACMEFailed || !s.NextAttempt.Equal(f.clock.Now().Add(6*time.Hour)) {
		t.Fatalf("after 2nd failure: %+v, %d orders", s, f.prod.Orders())
	}
	f.clock.Add(6 * time.Hour)
	f.tick()
	s = f.status(coreHost)
	if f.prod.Orders() != 3 || s.State != statePaused || !s.NextAttempt.IsZero() {
		t.Fatalf("after 3rd failure: %+v, %d orders", s, f.prod.Orders())
	}
	// Paused: no automatic attempt, not even after a restart and days.
	f.restart(fixtureOpts{noStaging: true})
	f.clock.Add(30 * 24 * time.Hour)
	f.tick()
	if f.prod.Orders() != 3 {
		t.Fatalf("paused host was ordered: %d orders", f.prod.Orders())
	}

	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	by := audit.Actor{Type: audit.ActorSystem, ID: "cli"}
	if _, err := Retry(context.Background(), f.st, log, by, "nope.example", f.clock.Now()); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("retry unknown host: %v", err)
	}
	if r, err := Retry(context.Background(), f.st, log, by, coreHost, f.clock.Now()); err != nil || !slices.Equal(r.Due, []string{coreHost}) || len(r.Valid) != 0 {
		t.Fatalf("retry = %+v, %v", r, err)
	}
	recs, err := log.List(context.Background(), audit.Filter{Action: ActionRetry})
	if err != nil || len(recs) != 1 || recs[0].Details["host"] != coreHost || recs[0].Actor != by {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	f.prod.SetFailValidation(false)
	f.restart(fixtureOpts{noStaging: true})
	f.tick()
	if s := f.status(coreHost); f.prod.Orders() != 4 || s.State != stateValid {
		t.Fatalf("after retry: %+v, %d orders", s, f.prod.Orders())
	}
}

// A failed trial at staging keeps production untouched.
func TestStagingFailure(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.staging.SetFailValidation(true)
	f.tick()
	if s := f.status(coreHost); s.Reason != ReasonStagingFailed || s.State != statePending {
		t.Fatalf("status = %+v", s)
	}
	if f.prod.Requests() != 0 {
		t.Fatalf("production got %d requests", f.prod.Requests())
	}
}

// The 11th new order within an hour is not sent.
func TestOrderBudget(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	var hosts []string
	for i := range 11 {
		h := fmt.Sprintf("m%02d.verein.example", i)
		hosts = append(hosts, h)
		f.setDNS(h, ourIP)
	}
	f.setHosts(hosts...)
	f.tick()
	if f.prod.Orders() != 10 || f.prod.Issued() != 10 {
		t.Fatalf("%d orders, %d issued; want 10", f.prod.Orders(), f.prod.Issued())
	}
	s := f.status(hosts[10])
	if s.State != statePending || s.Reason != ReasonBudget || !s.NextAttempt.After(f.clock.Now()) || s.NextAttempt.After(f.clock.Now().Add(time.Hour+time.Second)) {
		t.Fatalf("11th host: %+v", s)
	}
	f.clock.Add(30 * time.Minute)
	f.tick()
	if f.prod.Orders() != 10 {
		t.Fatalf("ordered within the budget window: %d", f.prod.Orders())
	}
	f.clock.Add(31 * time.Minute)
	f.tick()
	if s := f.status(hosts[10]); f.prod.Orders() != 11 || s.State != stateValid {
		t.Fatalf("after the window: %+v, %d orders", s, f.prod.Orders())
	}
}

func TestCertBudget(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	now := f.clock.Now()
	for i := range certBudget {
		at := now.Add(-time.Duration(i+1) * time.Hour)
		if _, err := f.st.DB().Exec(`INSERT INTO acme_orders (directory_url, kind, at) VALUES (?, 'cert', ?)`, f.prod.DirectoryURL(), formatTime(at)); err != nil {
			t.Fatal(err)
		}
	}
	f.tick()
	if s := f.status(coreHost); s.Reason != ReasonBudget || f.prod.Requests() != 0 {
		t.Fatalf("status = %+v, %d requests", s, f.prod.Requests())
	}
	// The oldest of the 40 leaves the 7-day window first.
	want := now.Add(-time.Duration(certBudget) * time.Hour).Add(certBudgetWindow + time.Second)
	if s := f.status(coreHost); !s.NextAttempt.Equal(want) {
		t.Fatalf("next attempt %v, want %v", s.NextAttempt, want)
	}
}

// Renewal starts once less than a third of the lifetime is left, without
// a staging trial.
func TestRenewal(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.tick() // issued, 90 days
	for _, tc := range []struct {
		after  time.Duration
		orders int
	}{
		{59 * 24 * time.Hour, 1}, // 31 days left
		{61 * 24 * time.Hour, 2}, // 29 days left
	} {
		f.clock.Add(tc.after - f.clock.Now().Sub(time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)))
		f.restart(fixtureOpts{}) // the renewal check runs at start
		f.tick()
		if f.prod.Orders() != tc.orders {
			t.Fatalf("after %v: %d orders, want %d", tc.after, f.prod.Orders(), tc.orders)
		}
	}
	if f.staging.Orders() != 1 {
		t.Fatalf("renewal ran a staging trial: %d staging orders", f.staging.Orders())
	}
	if s := f.status(coreHost); s.State != stateValid || !s.NotAfter.Equal(f.clock.Now().Truncate(time.Second).Add(90*24*time.Hour)) {
		t.Fatalf("status = %+v", s)
	}
	// Within the same manager the check repeats only after 12 hours.
	f.clock.Add(60 * 24 * time.Hour)
	f.tick()
	if f.prod.Orders() != 2 {
		t.Fatalf("renewal check ran before 12 hours: %d", f.prod.Orders())
	}
	f.clock.Add(renewInterval + renewJitter)
	f.tick()
	if f.prod.Orders() != 3 {
		t.Fatalf("renewal check did not run after 12 hours: %d", f.prod.Orders())
	}
}

// Module hosts come and go with module_ingress/module_addresses.
func TestHostsFromIngress(t *testing.T) {
	const pub = "https://verein.example"
	var f *fixture
	f = newFixture(t, fixtureOpts{hosts: func(ctx context.Context) ([]string, error) { return ingress.Hosts(ctx, f.st, pub) }})
	f.restart(fixtureOpts{hosts: func(ctx context.Context) ([]string, error) { return ingress.Hosts(ctx, f.st, pub) }})
	const label = "imkerei-k7m2qx9a"
	moduleHost := label + "." + coreHost
	f.setDNS(moduleHost, ourIP)
	f.tick()
	if f.rows("tls_hosts", moduleHost) != 0 {
		t.Fatal("module host before its entry")
	}
	db := f.st.DB()
	for _, q := range []string{
		`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at) VALUES ('imkerei', '{}', '["https://x.verein.example/callback"]', zeroblob(32), '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`,
		`INSERT INTO module_addresses (module_id, label, created_at) VALUES ('imkerei', '` + label + `', '2026-10-24T09:00:00Z')`,
		`INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES ('imkerei', 'http://imkerei:3000', '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.manager().Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := f.status(moduleHost); s.State != statePending {
		t.Fatalf("status = %+v", s)
	}
	f.clock.Add(syncInterval)
	f.tick()
	handshake(t, f, moduleHost)
	if _, err := db.Exec(`DELETE FROM module_ingress WHERE module_id = 'imkerei'`); err != nil {
		t.Fatal(err)
	}
	f.clock.Add(syncInterval)
	f.tick()
	if c, err := f.manager().GetCertificate(hello(moduleHost)); c != nil || err == nil {
		t.Fatal("removed host still gets its certificate")
	}
	if f.rows("tls_hosts", moduleHost)+f.rows("tls_certs", moduleHost) != 0 {
		t.Fatal("rows of the removed host remain")
	}
	handshake(t, f, coreHost)
}

// Keys lie in the database only encrypted; with another core.key both
// are made anew, with a warning.
func TestKeysEncryptedAndReplacedKey(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	f.tick()
	m := f.manager()
	certKey := m.certs[coreHost].PrivateKey.(*ecdsa.PrivateKey)
	accountKey := m.clients[f.prod.DirectoryURL()].Key.(*ecdsa.PrivateKey)
	for name, q := range map[string]string{"certificate": `SELECT key_enc FROM tls_certs`, "account": `SELECT key_enc FROM acme_accounts`} {
		var raw []byte
		if err := f.st.DB().QueryRow(q).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		key := certKey
		if name == "account" {
			key = accountKey
		}
		scalar, err := key.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		_, pkcs8Err := x509.ParsePKCS8PrivateKey(raw)
		_, ecErr := x509.ParseECPrivateKey(raw)
		if bytes.Contains(raw, []byte("-----BEGIN")) || bytes.Contains(raw, []byte("PRIVATE KEY")) || pkcs8Err == nil || ecErr == nil || bytes.Contains(raw, scalar) {
			t.Fatalf("%s key stored in the clear: %x", name, raw)
		}
	}
	var chain string
	if err := f.st.DB().QueryRow(`SELECT chain_pem FROM tls_certs`).Scan(&chain); err != nil || !strings.HasPrefix(chain, "-----BEGIN CERTIFICATE-----") || strings.Contains(chain, "PRIVATE") {
		t.Fatalf("chain = %q, %v", chain, err)
	}

	f.restart(fixtureOpts{noStaging: true, key: otherKey})
	f.tick()
	logs := f.logs.String()
	if !strings.Contains(logs, "certificate key does not decrypt") || !strings.Contains(logs, "account key does not decrypt") {
		t.Fatalf("no warnings:\n%s", logs)
	}
	if f.prod.Accounts() != 2 || f.prod.Issued() != 2 {
		t.Fatalf("%d accounts, %d issued; want a new account and certificate", f.prod.Accounts(), f.prod.Issued())
	}
	if s := f.status(coreHost); s.State != stateValid {
		t.Fatalf("status = %+v", s)
	}
	handshake(t, f, coreHost)
}

func TestHTTPHandler(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	m := f.manager()
	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	m.addToken(coreHost, "tok", "tok.thumb")
	for _, tc := range []struct {
		host, target string
		code         int
		body, loc    string
	}{
		{coreHost, "/.well-known/acme-challenge/tok", 200, "tok.thumb", ""},
		{"Verein.Example.:80", "/.well-known/acme-challenge/tok", 200, "tok.thumb", ""},
		{coreHost, "/.well-known/acme-challenge/other", 404, "404 not found\n", ""},
		{coreHost, "/.well-known/acme-challenge/", 404, "404 not found\n", ""},
		{"x.verein.example", "/.well-known/acme-challenge/tok", 404, "404 not found\n", ""},
		{coreHost, "/x?y", 308, "", "https://verein.example/x?y"},
		{coreHost + ":80", "/", 308, "", "https://verein.example/"},
		{"evil.example", "/x?y", 404, "404 not found\n", ""},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://"+tc.host+tc.target, nil)
		r.Host = tc.host
		w := httptest.NewRecorder()
		m.HTTPHandler().ServeHTTP(w, r)
		if w.Code != tc.code || w.Body.String() != tc.body || w.Header().Get("Location") != tc.loc {
			t.Errorf("%s%s: %d %q Location %q; want %d %q %q", tc.host, tc.target, w.Code, w.Body.String(), w.Header().Get("Location"), tc.code, tc.body, tc.loc)
		}
		if tc.code == 404 && !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
			t.Errorf("404 is %q", w.Header().Get("Content-Type"))
		}
	}
}

// Logs carry host, state and reason code only.
func TestLogsOfFailedRun(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	f.setDNS(coreHost, ourIP, foreignIP)
	f.tick()
	f.setDNS(coreHost, ourIP)
	f.clock.Add(5 * time.Minute)
	f.staging.SetFailValidation(true)
	f.tick()
	f.clock.Add(time.Hour)
	f.staging.SetFailValidation(false)
	f.prod.SetFailValidation(true)
	f.tick()
	out := f.logs.String()
	if strings.Count(out, "\n") < 3 {
		t.Fatalf("too few log lines:\n%s", out)
	}
	allowed := map[string]bool{"time": true, "level": true, "msg": true, "host": true, "state": true, "reason": true}
	dec := json.NewDecoder(strings.NewReader(out))
	for {
		var line map[string]any
		if err := dec.Decode(&line); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		for k := range line {
			if !allowed[k] {
				t.Errorf("log key %q in %v", k, line)
			}
		}
	}
	for _, bad := range []string{"203.0.113", "198.51.100", "127.0.0.1", "/.well-known", "acme-challenge", "BEGIN", "http://", "/dir"} {
		if strings.Contains(out, bad) {
			t.Errorf("logs contain %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{ReasonDNSOtherHost, ReasonStagingFailed, ReasonACMEFailed} {
		if !strings.Contains(out, `"reason":"`+want+`"`) {
			t.Errorf("logs lack reason %s:\n%s", want, out)
		}
	}
}

func TestRetryAll(t *testing.T) {
	f := newFixture(t, fixtureOpts{noStaging: true})
	f.setHosts(coreHost, "a.verein.example")
	f.setDNS("a.verein.example") // no records
	f.tick()
	log, err := audit.New(f.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Retry(context.Background(), f.st, log, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, "", f.clock.Now())
	if err != nil || !slices.Equal(r.Due, []string{"a.verein.example"}) || !slices.Equal(r.Valid, []string{coreHost}) {
		t.Fatalf("retry = %+v, %v", r, err)
	}
	// The valid host with a fresh certificate waits for renewal; the other
	// is due now.
	if s := f.status(coreHost); s.State != stateValid || !s.NextAttempt.IsZero() {
		t.Fatalf("valid host after retry: %+v", s)
	}
	if s := f.status("a.verein.example"); s.State != statePending || !s.NextAttempt.Equal(f.clock.Now()) || s.Reason != "" {
		t.Fatalf("pending host after retry: %+v", s)
	}
}

func TestNewRejects(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	if _, err := New(Options{Store: f.st, Key: []byte("short"), DirectoryURL: "x", Hosts: func(context.Context) ([]string, error) { return nil, nil }}); err == nil {
		t.Error("short key accepted")
	}
	if _, err := New(Options{Key: testKey}); err == nil {
		t.Error("missing store accepted")
	}
}

func TestDefaultHTTPClientIsHTTPSOnly(t *testing.T) {
	c := defaultHTTPClient()
	if _, err := c.Get("http://127.0.0.1:1/dir"); err == nil || !strings.Contains(err.Error(), "only reached over https") {
		t.Fatalf("plain http: %v", err)
	}
	if tr := c.Transport.(httpsOnly).next.(*http.Transport); tr.Proxy != nil {
		t.Fatal("the client uses a proxy")
	}
}
