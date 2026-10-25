package mail

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDeliver(t *testing.T) {
	for _, tc := range []struct {
		name     string
		sec      Security
		setup    func(*fakeSMTP)
		untrust  bool // the server's certificate is not trusted
		closed   bool // nothing listens on the port
		wantCode string
		noAuth   bool // AUTH must not have been sent
	}{
		{name: "tls", sec: TLS, setup: func(s *fakeSMTP) { s.implicitTLS = true }},
		{name: "starttls", sec: StartTLS},
		{name: "starttls missing", sec: StartTLS, setup: func(s *fakeSMTP) { s.starttls = false },
			wantCode: CodeStartTLSUnsupported, noAuth: true},
		{name: "tls unknown certificate", sec: TLS, setup: func(s *fakeSMTP) { s.implicitTLS = true }, untrust: true,
			wantCode: CodeCertificateInvalid, noAuth: true},
		{name: "starttls unknown certificate", sec: StartTLS, untrust: true, wantCode: CodeCertificateInvalid, noAuth: true},
		{name: "plain server on tls port", sec: TLS, wantCode: CodeFailed, noAuth: true},
		{name: "wrong password", sec: StartTLS, setup: func(s *fakeSMTP) { s.authCode = 535 }, wantCode: CodeAuthFailed},
		{name: "sender rejected", sec: StartTLS, setup: func(s *fakeSMTP) { s.mailCode = 553 }, wantCode: CodeSenderRejected},
		{name: "recipient rejected", sec: StartTLS, setup: func(s *fakeSMTP) { s.rcptCode = 550 }, wantCode: CodeRecipientRejected},
		{name: "closed port", sec: StartTLS, closed: true, wantCode: CodeUnreachable},
		{name: "server silent", sec: StartTLS, setup: func(s *fakeSMTP) { s.silent = true }, wantCode: CodeTimeout, noAuth: true},
		{name: "server silent tls", sec: TLS, setup: func(s *fakeSMTP) { s.silent = true }, wantCode: CodeTimeout, noAuth: true},
		{name: "endless answer", sec: StartTLS, setup: func(s *fakeSMTP) { s.flood = true }, wantCode: CodeFailed, noAuth: true},
		{name: "endless answer tls", sec: TLS, setup: func(s *fakeSMTP) { s.implicitTLS, s.flood = true, true },
			wantCode: CodeFailed, noAuth: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.sessionTimeout = 700 * time.Millisecond
			var srv *fakeSMTP
			if tc.untrust {
				cert, _ := newCert(t)
				srv = newFakeSMTP(t, cert)
			} else {
				srv = f.server()
			}
			if tc.setup != nil {
				tc.setup(srv)
			}
			port := srv.start()
			if tc.closed {
				srv.ln.Close()
			}
			f.configure(port, tc.sec)

			start := time.Now()
			err := f.svc.Send(t.Context(), Message{To: testRecipient, Subject: "Grüße", Text: "Hallo\nWelt"})
			elapsed := time.Since(start)
			if elapsed > f.svc.sessionTimeout+time.Second {
				t.Errorf("took %v, limit %v", elapsed, f.svc.sessionTimeout)
			}
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("Send: %v", err)
				}
				srv.mu.Lock()
				defer srv.mu.Unlock()
				if srv.auth != "\x00"+testUser+"\x00"+testPassword {
					t.Errorf("AUTH PLAIN payload wrong")
				}
				if !strings.Contains(srv.data, "Subject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=") {
					t.Errorf("data:\n%s", srv.data)
				}
				return
			}
			var se *SendError
			if !errors.As(err, &se) || se.Code != tc.wantCode {
				t.Fatalf("err = %v, want code %s", err, tc.wantCode)
			}
			if strings.Contains(err.Error(), testUser) || strings.Contains(err.Error(), testRecipient) {
				t.Errorf("error text carries the server's answer: %q", err)
			}
			if tc.noAuth && slices.Contains(srv.commands(), "AUTH") {
				t.Errorf("AUTH sent: %v", srv.commands())
			}
		})
	}
}

func TestDeliverCancelled(t *testing.T) {
	f := newFixture(t)
	f.svc.sessionTimeout = time.Minute
	srv := f.server()
	srv.silent = true
	f.configure(srv.start(), StartTLS)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := f.svc.Send(ctx, Message{To: testRecipient, Subject: "x", Text: "x"})
	var se *SendError
	if !errors.As(err, &se) || se.Code != CodeTimeout {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("ctx not honoured: %v", time.Since(start))
	}
}

func TestSendNotConfigured(t *testing.T) {
	f := newFixture(t)
	var s Sender = f.svc
	if err := s.Send(t.Context(), Message{To: testRecipient, Subject: "x", Text: "x"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestHeaderInjectionBeforeConnect(t *testing.T) {
	f := newFixture(t)
	srv := f.server()
	f.configure(srv.start(), StartTLS)
	for _, m := range []Message{
		{To: testRecipient, Subject: "Hallo\r\nBcc: opfer@example.net", Text: "x"},
		{To: testRecipient, Subject: "Hallo\nBcc: opfer@example.net", Text: "x"},
		{To: testRecipient + "\r\nBcc: opfer@example.net", Subject: "x", Text: "x"},
		{To: "Name <" + testRecipient + ">", Subject: "x", Text: "x"},
		{To: "", Subject: "x", Text: "x"},
	} {
		if err := f.svc.Send(t.Context(), m); !errors.Is(err, ErrInvalidMessage) {
			t.Errorf("%q: err = %v", m.Subject+"|"+m.To, err)
		}
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.conns != 0 {
		t.Errorf("%d connections, want none", srv.conns)
	}
}

func TestBuildMessage(t *testing.T) {
	now := time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC)
	text := "Zeile 1\nÄrger mit Umlauten = Gleichheit\n.\nEnde " + strings.Repeat("lang ", 30)
	b, err := buildMessage(mail.Address{Name: "Vorstand Müller", Address: "vorstand@verein.example"},
		Message{To: testRecipient, Subject: "VereinOS: Test-Mail für dich", Text: text}, now)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	from, err := m.Header.AddressList("From")
	if err != nil || len(from) != 1 || from[0].Name != "Vorstand Müller" || from[0].Address != "vorstand@verein.example" {
		t.Errorf("From = %v (%v)", from, err)
	}
	to, err := m.Header.AddressList("To")
	if err != nil || len(to) != 1 || to[0].Address != testRecipient {
		t.Errorf("To = %v (%v)", to, err)
	}
	subj, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil || subj != "VereinOS: Test-Mail für dich" {
		t.Errorf("Subject = %q (%v)", subj, err)
	}
	if d, err := m.Header.Date(); err != nil || !d.Equal(now) {
		t.Errorf("Date = %v (%v)", d, err)
	}
	if id := m.Header.Get("Message-Id"); !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@verein.example>") {
		t.Errorf("Message-ID = %q", id)
	}
	for k, want := range map[string]string{"Mime-Version": "1.0", "Content-Type": "text/plain; charset=utf-8",
		"Content-Transfer-Encoding": "quoted-printable"} {
		if got := m.Header.Get(k); got != want {
			t.Errorf("%s = %q", k, got)
		}
	}
	raw, _ := io.ReadAll(m.Body)
	for _, line := range strings.Split(string(raw), "\r\n") {
		if len(line) > 76 {
			t.Errorf("line longer than 76: %q", line)
		}
	}
	body, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(string(raw))))
	if err != nil || string(body) != strings.ReplaceAll(text, "\n", "\r\n")+"\r\n" {
		t.Errorf("body = %q (%v)", body, err)
	}
}

func TestClassify(t *testing.T) {
	ctx := t.Context()
	if got := classify(ctx, stageDial, &net.DNSError{Err: "no such host", Name: "x"}); got != CodeUnreachable {
		t.Errorf("dns: %s", got)
	}
	if got := classify(ctx, stageAuth, errors.New("smtp: server doesn't support AUTH")); got != CodeAuthFailed {
		t.Errorf("no auth: %s", got)
	}
	if got := classify(ctx, stageData, io.ErrUnexpectedEOF); got != CodeFailed {
		t.Errorf("eof: %s", got)
	}
}
