package mail

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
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

// AC 1: timeouts, a server out of reach and answers 4xx are temporary;
// 5xx, a refused login and a bad certificate are final.
func TestClassify(t *testing.T) {
	ctx := t.Context()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	proto := func(code int) error { return &textproto.Error{Code: code, Msg: "x"} }
	for _, tc := range []struct {
		name      string
		ctx       context.Context
		st        stage
		err       error
		code      string
		temporary bool
	}{
		{"dns", ctx, stageDial, &net.DNSError{Err: "no such host", Name: "x"}, CodeUnreachable, true},
		{"refused", ctx, stageDial, errors.New("connection refused"), CodeUnreachable, true},
		{"timeout", ctx, stageData, context.DeadlineExceeded, CodeTimeout, true},
		{"cancelled", cancelled, stageRcpt, errors.New("closed"), CodeTimeout, true},
		{"421 at greeting", ctx, stageHandshake, proto(421), CodeFailed, true},
		{"450 at rcpt", ctx, stageRcpt, proto(450), CodeRecipientRejected, true},
		{"451 at data", ctx, stageData, proto(451), CodeFailed, true},
		{"550 at rcpt", ctx, stageRcpt, proto(550), CodeRecipientRejected, false},
		{"553 at mail", ctx, stageMail, proto(553), CodeSenderRejected, false},
		{"535 at auth", ctx, stageAuth, proto(535), CodeAuthFailed, false},
		{"no auth", ctx, stageAuth, errors.New("smtp: server doesn't support AUTH"), CodeAuthFailed, false},
		{"certificate", ctx, stageHandshake, x509.UnknownAuthorityError{}, CodeCertificateInvalid, false},
		{"eof", ctx, stageData, io.ErrUnexpectedEOF, CodeFailed, false},
		{"too much", ctx, stageData, errResponseTooLarge, CodeFailed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, temporary := classify(tc.ctx, tc.st, tc.err)
			if code != tc.code || temporary != tc.temporary {
				t.Fatalf("classify = %s, %v; want %s, %v", code, temporary, tc.code, tc.temporary)
			}
			se := fail(tc.ctx, tc.st, tc.err)
			if se.Temporary != tc.temporary || Temporary(se) != tc.temporary {
				t.Fatalf("fail = %+v", se)
			}
		})
	}
}

// A temporary failure is one of the server, and holds all mail, only for
// a timeout, a server out of reach, 421 or before RCPT; a failure while
// waiting for the answer to the end of the data may have delivered.
func TestFailScope(t *testing.T) {
	ctx := t.Context()
	proto := func(code int) error { return &textproto.Error{Code: code, Msg: "x"} }
	for _, tc := range []struct {
		name                  string
		st                    stage
		err                   error
		server, maybeAccepted bool
	}{
		{"unreachable", stageDial, errors.New("connection refused"), true, false},
		{"421 at greeting", stageHandshake, proto(421), true, false},
		{"451 at mail from", stageMail, proto(451), true, false},
		{"421 at rcpt", stageRcpt, proto(421), true, false},
		{"452 at rcpt", stageRcpt, proto(452), false, false},
		{"450 at rcpt", stageRcpt, proto(450), false, false},
		{"451 at data", stageData, proto(451), false, false},
		{"452 after the data", stageDataEnd, proto(452), false, true},
		{"timeout after the data", stageDataEnd, context.DeadlineExceeded, true, true},
		{"550 at rcpt", stageRcpt, proto(550), false, false},
		{"554 after the data", stageDataEnd, proto(554), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			se := fail(ctx, tc.st, tc.err)
			if se.Server != tc.server || se.MaybeAccepted != tc.maybeAccepted {
				t.Fatalf("fail = %+v", se)
			}
		})
	}
}

// The hold after a failure of the server is the backoff of the mail, at
// most MaxHold; a failure of the recipient holds nothing.
func TestHoldFor(t *testing.T) {
	server := &SendError{Code: CodeTimeout, Temporary: true, Server: true}
	recipient := &SendError{Code: CodeRecipientRejected, Temporary: true}
	for _, tc := range []struct {
		err      error
		attempts int
		want     time.Duration
	}{
		{server, 1, time.Minute},
		{server, 2, 5 * time.Minute},
		{server, 3, MaxHold},
		{server, 4, MaxHold},
		{recipient, 1, 0},
		{&SendError{Code: CodeRecipientRejected}, 1, 0},
		{errors.New("other"), 1, 0},
	} {
		if got := HoldFor(tc.err, tc.attempts); got != tc.want {
			t.Errorf("HoldFor(%v, %d) = %v, want %v", tc.err, tc.attempts, got, tc.want)
		}
	}
}

// A temporary failure is tried again up to the 4th; a stop during the send
// only if it ended before the end of the data.
func TestRetry(t *testing.T) {
	temp := &SendError{Code: CodeTimeout, Temporary: true, Server: true}
	late := &SendError{Code: CodeTimeout, Temporary: true, Server: true, MaybeAccepted: true}
	for _, tc := range []struct {
		name     string
		err      error
		attempts int
		stopped  bool
		want     bool
	}{
		{"1st", temp, 1, false, true},
		{"4th", temp, 4, false, true},
		{"5th", temp, MaxAttempts, false, false},
		{"final", &SendError{Code: CodeRecipientRejected}, 1, false, false},
		{"not a send error", errors.New("x"), 1, false, false},
		{"stop before the end of the data", temp, 1, true, true},
		{"stop after the end of the data", late, 1, true, false},
		{"timeout after the end of the data", late, 1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Retry(tc.err, tc.attempts, tc.stopped); got != tc.want {
				t.Fatalf("Retry = %v, want %v", got, tc.want)
			}
		})
	}
}

// AC 1: the waits after the 1st to 5th temporary failure.
func TestBackoff(t *testing.T) {
	want := []time.Duration{0, time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 4 * time.Hour, 0}
	for attempt, w := range want {
		if got := Backoff(attempt); got != w {
			t.Errorf("Backoff(%d) = %v, want %v", attempt, got, w)
		}
	}
}
