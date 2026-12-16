package mail

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Test values only; never real secrets.
const (
	testUser      = "verein-test"
	testPassword  = "test-only-not-a-secret-7Q"
	testRecipient = "empfaenger.test@example.net"
)

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, KeySize) }

// newCert returns a self-signed certificate for 127.0.0.1 and localhost.
func newCert(t *testing.T) (tls.Certificate, *x509.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "fake smtp"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		DNSNames:              []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, leaf
}

// fakeSMTP is a local SMTP server for one test. It answers with the codes
// set before start and records the commands it got.
type fakeSMTP struct {
	t           *testing.T
	ln          net.Listener
	cert        tls.Certificate
	implicitTLS bool // TLS from the start (port 465 style)
	starttls    bool // advertise STARTTLS
	silent      bool // accept, then never answer
	flood       bool // greet with an endless multi-line answer
	authCode    int
	mailCode    int
	rcptCode    int

	mu    sync.Mutex
	conns int
	cmds  []string
	auth  string // decoded AUTH PLAIN payload
	data  string
	wg    sync.WaitGroup
}

func newFakeSMTP(t *testing.T, cert tls.Certificate) *fakeSMTP {
	return &fakeSMTP{t: t, cert: cert, starttls: true, authCode: 235, mailCode: 250, rcptCode: 250}
}

func (f *fakeSMTP) start() int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		f.t.Fatal(err)
	}
	f.ln = ln
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conns++
			f.mu.Unlock()
			f.wg.Add(1)
			go func() {
				defer f.wg.Done()
				defer c.Close()
				f.serve(c)
			}()
		}
	}()
	f.t.Cleanup(func() {
		ln.Close()
		f.wg.Wait()
	})
	return ln.Addr().(*net.TCPAddr).Port
}

func (f *fakeSMTP) record(cmd string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmds = append(f.cmds, cmd)
}

func (f *fakeSMTP) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.cmds...)
}

func (f *fakeSMTP) serve(c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	conf := &tls.Config{Certificates: []tls.Certificate{f.cert}}
	if f.silent {
		_, _ = io.Copy(io.Discard, c)
		return
	}
	secure := false
	if f.implicitTLS {
		tc := tls.Server(c, conf)
		if tc.Handshake() != nil {
			return
		}
		c, secure = tc, true
	}
	tp := textproto.NewConn(c)
	reply := func(s string) { _ = tp.PrintfLine("%s", s) }
	if f.flood {
		line := "220-" + strings.Repeat("x", 1000)
		for range 1000 { // about 1 MB, far above maxResponse
			if tp.PrintfLine("%s", line) != nil {
				return
			}
		}
	}
	reply("220 fake ESMTP")
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		verb = strings.ToUpper(verb)
		f.record(verb)
		switch verb {
		case "EHLO", "HELO":
			reply("250-fake")
			if f.starttls && !secure {
				reply("250-STARTTLS")
			}
			reply("250-AUTH PLAIN")
			reply("250 8BITMIME")
		case "STARTTLS":
			reply("220 go ahead")
			tc := tls.Server(c, conf)
			if tc.Handshake() != nil {
				return
			}
			c, secure = tc, true
			tp = textproto.NewConn(c)
		case "AUTH":
			f.mu.Lock()
			if _, payload, ok := strings.Cut(arg, " "); ok {
				f.auth = decodeB64(payload)
			}
			f.mu.Unlock()
			if f.authCode == 235 {
				reply("235 ok")
			} else {
				reply(strconv.Itoa(f.authCode) + " 5.7.8 credentials for " + testUser + " rejected")
			}
		case "MAIL":
			reply(strconv.Itoa(f.mailCode) + " sender " + arg)
		case "RCPT":
			reply(strconv.Itoa(f.rcptCode) + " recipient " + arg)
		case "DATA":
			reply("354 go")
			b, _ := io.ReadAll(tp.DotReader())
			f.mu.Lock()
			f.data = string(b)
			f.mu.Unlock()
			reply("250 queued")
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("502 unknown")
		}
	}
}

// fixture is a service on a fresh store with a captured log.
type fixture struct {
	t    *testing.T
	svc  *Service
	log  *audit.Log
	logs *bytes.Buffer
	auth *fakeAuth
	h    http.Handler
	pool *x509.CertPool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	svc, err := New(st, log, Options{Key: testKey(1), Logger: slog.New(slog.NewTextHandler(&syncWriter{w: logs}, nil))})
	if err != nil {
		t.Fatal(err)
	}
	svc.dialTimeout = 2 * time.Second
	svc.sessionTimeout = 3 * time.Second
	f := &fixture{t: t, svc: svc, log: log, logs: logs, pool: x509.NewCertPool()}
	svc.rootCAs = f.pool
	f.auth = &fakeAuth{principal: access.Principal{ID: "acc-1", Fresh: true}}
	f.h, err = NewHandler(svc, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// server starts a fake server whose certificate the service trusts.
func (f *fixture) server() *fakeSMTP {
	cert, leaf := newCert(f.t)
	f.pool.AddCert(leaf)
	return newFakeSMTP(f.t, cert)
}

func (f *fixture) configure(port int, sec Security) {
	f.t.Helper()
	p := testPassword
	if _, err := f.svc.Update(f.t.Context(), actor, Input{Host: "127.0.0.1", Port: port, Security: sec, Username: testUser,
		SenderAddress: "vorstand@verein.example", SenderName: "Vorstand Müller", Password: &p}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) entries(action string) []audit.Record {
	f.t.Helper()
	recs, err := f.log.List(f.t.Context(), audit.Filter{Action: action})
	if err != nil {
		f.t.Fatal(err)
	}
	return recs
}

var actor = audit.Actor{Type: audit.ActorUser, ID: "acc-1"}

type fakeAuth struct {
	err       error
	principal access.Principal
}

func (f *fakeAuth) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	if right != access.ClubWrite {
		return access.Principal{}, access.ErrForbidden
	}
	if f.err != nil {
		return access.Principal{}, f.err
	}
	return f.principal, nil
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func decodeB64(s string) string {
	b, _ := base64.StdEncoding.DecodeString(s)
	return string(b)
}
