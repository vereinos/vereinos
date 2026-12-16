package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/i18n"
)

// Time limits of one SMTP session.
const (
	DialTimeout    = 10 * time.Second
	SessionTimeout = 30 * time.Second
)

// Error codes of a failed send, stable for the API and the UI. The raw
// answer of the server never leaves the package.
const (
	CodeUnreachable         = "unreachable"
	CodeTimeout             = "timeout"
	CodeCertificateInvalid  = "certificate_invalid"
	CodeStartTLSUnsupported = "starttls_unsupported"
	CodeAuthFailed          = "auth_failed"
	CodeSenderRejected      = "sender_rejected"
	CodeRecipientRejected   = "recipient_rejected"
	CodeFailed              = "failed"
)

// Message is one plain text mail in UTF-8 to one address.
type Message struct {
	To      string
	Subject string
	Text    string
	// Unsubscribe is an https URL that ends club mail for the recipient
	// with one POST (RFC 8058); "" for none. With it the message gets the
	// headers List-Unsubscribe and List-Unsubscribe-Post.
	Unsubscribe string
}

// Sender sends mail through the mailbox of the club. Send returns
// ErrNotConfigured without one, ErrPasswordMissing if the stored password
// cannot be used, ErrInvalidMessage (wrapped) for a message that cannot be
// sent as given and a *SendError if the server fails.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SendError is a failed delivery with one of the Code* constants. Its
// message holds only the code: the server's answer may name the recipient.
// Temporary marks a failure worth another try later: a timeout, a server
// out of reach or an answer 4xx of the server (Backoff); every other one
// is final.
type SendError struct {
	Code      string
	Temporary bool
	// Server marks a temporary failure of the server or the connection
	// rather than of the recipient: a timeout, a server out of reach, 421
	// or any 4xx before RCPT. Only such a failure holds all mail (HoldFor);
	// a full mailbox or greylisting (4xx at RCPT or DATA) delays only its
	// recipient.
	Server bool
	// MaybeAccepted marks a failure after the end of the data was sent:
	// the server may have taken the mail all the same.
	MaybeAccepted bool
	err           error
}

func (e *SendError) Error() string { return "mail: send failed: " + e.Code }
func (e *SendError) Unwrap() error { return e.err }

// RateLimitError means too many test mails; Wait is how long until the
// next one may go.
type RateLimitError struct {
	Wait time.Duration
}

func (e *RateLimitError) Error() string { return "mail: too many test mails" }

// Send sends m through the stored mailbox.
func (s *Service) Send(ctx context.Context, m Message) error {
	r, err := load(ctx, s.st.DB())
	if err != nil {
		return err
	}
	password, err := s.credentials(ctx, r)
	if err != nil {
		return err
	}
	return s.send(ctx, r, password, m)
}

// credentials returns the password for AUTH, or ErrPasswordMissing if a
// user name is set but the password cannot be used: then nothing connects.
// Without a user name there is no AUTH and the password is empty.
func (s *Service) credentials(ctx context.Context, r stored) (string, error) {
	if r.Username == "" {
		return "", nil
	}
	password, ok := s.password(ctx, r)
	if !ok {
		return "", ErrPasswordMissing
	}
	return password, nil
}

func (s *Service) send(ctx context.Context, r stored, password string, m Message) error {
	from := mail.Address{Name: r.SenderName, Address: r.SenderAddress}
	msg, err := buildMessage(from, m, s.now())
	if err != nil {
		return err
	}
	return s.deliver(ctx, r.Settings, password, r.SenderAddress, m.To, msg)
}

// SendTest sends the neutral test mail in lang ("de" or "en", else "de")
// to to. It is limited per account and overall (*RateLimitError). The
// result goes to the audit log as ActionTest with the code only; to is
// neither stored, logged nor audited.
func (s *Service) SendTest(ctx context.Context, by audit.Actor, to, lang string) error {
	if code := addressCode(to); code != "" {
		return &ValidationError{Fields: map[string]string{"to": code}}
	}
	r, err := load(ctx, s.st.DB())
	if err != nil {
		return err
	}
	password, err := s.credentials(ctx, r)
	if err != nil {
		return err
	}
	if ok, wait := s.limit.allow(by.ID); !ok {
		return &RateLimitError{Wait: wait}
	}
	// The UI sends lang as de or en only, and German is the default here.
	if lang != "en" {
		lang = "de"
	}
	sendErr := s.send(ctx, r, password, Message{To: to,
		Subject: i18n.T(lang, "mail.test.subject", nil), Text: i18n.T(lang, "mail.test.body", nil)})
	result := "ok"
	if sendErr != nil {
		result = CodeFailed
		var se *SendError
		if errors.As(sendErr, &se) {
			result = se.Code
		}
		s.logger.WarnContext(ctx, "mail: test mail failed", "code", result)
	}
	if _, err := s.log.Append(ctx, audit.Entry{Actor: by, Action: ActionTest, Target: target,
		Details: map[string]string{"result": result}}); err != nil {
		return errors.Join(sendErr, err)
	}
	return sendErr
}

// Format returns m from the sender from as Send hands it to the server,
// header and body, with a random Message-ID. Golden tests of other
// packages use it; nothing is sent.
func Format(from mail.Address, m Message, now time.Time) ([]byte, error) {
	return buildMessage(from, m, now)
}

// buildMessage returns the message with its header. It refuses line breaks
// in addresses and subject (header injection) before anything connects.
func buildMessage(from mail.Address, m Message, now time.Time) ([]byte, error) {
	if addressCode(from.Address) != "" || strings.ContainsFunc(from.Name, forbiddenRune) {
		return nil, fmt.Errorf("%w: sender", ErrInvalidMessage)
	}
	if addressCode(m.To) != "" {
		return nil, fmt.Errorf("%w: recipient", ErrInvalidMessage)
	}
	if strings.ContainsAny(m.Subject, "\r\n") || strings.ContainsFunc(m.Subject, forbiddenRune) {
		return nil, fmt.Errorf("%w: subject", ErrInvalidMessage)
	}
	if m.Unsubscribe != "" && !validUnsubscribe(m.Unsubscribe) {
		return nil, fmt.Errorf("%w: unsubscribe", ErrInvalidMessage)
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails; crashes the program if the OS has no randomness
	domain := from.Address[strings.IndexByte(from.Address, '@')+1:]

	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", from.String())
	header("To", (&mail.Address{Address: m.To}).String())
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	if m.Unsubscribe != "" {
		header("List-Unsubscribe", "<"+m.Unsubscribe+">")
		header("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	text := strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n")
	if _, err := qp.Write([]byte(text)); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	b.WriteString("\r\n")
	return b.Bytes(), nil
}

// validUnsubscribe accepts an absolute https URL of printable ASCII
// without white space and angle brackets, short enough for one header
// line (RFC 8058 requires https).
func validUnsubscribe(u string) bool {
	if len(u) > 900 || !strings.HasPrefix(u, "https://") {
		return false
	}
	for _, r := range u {
		if r <= ' ' || r > '~' || r == '<' || r == '>' {
			return false
		}
	}
	p, err := url.Parse(u)
	return err == nil && p.Host != ""
}

// stage is the step of the session an error happened in; it decides the
// code of a rejection by the server.
type stage int

const (
	stageDial stage = iota
	stageHandshake
	stageStartTLS
	stageAuth
	stageMail
	stageRcpt
	stageData
	// stageDataEnd waits for the answer to the end of the data; from here
	// on the server may have taken the mail.
	stageDataEnd
)

// deliver runs one SMTP session. The connection is always encrypted with
// a verified certificate (at least TLS 1.2), AUTH PLAIN goes only over it.
func (s *Service) deliver(ctx context.Context, cfg Settings, password, from, to string, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, s.sessionTimeout)
	defer cancel()
	tlsConf := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: s.rootCAs}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: s.dialTimeout}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fail(ctx, stageDial, err)
	}
	if cfg.Security == TLS {
		tc := tls.Client(conn, tlsConf)
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return fail(ctx, stageHandshake, err)
		}
		conn = tc
	}
	// net/smtp reads lines and multi-line answers without a limit; a hostile
	// server must not fill the memory of the core.
	conn = &limitedConn{Conn: conn, left: maxResponse}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	// A cancelled ctx ends a session blocked in a read.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return fail(ctx, stageHandshake, err)
	}
	defer c.Close()
	if cfg.Security == StartTLS {
		if err := c.Hello("localhost"); err != nil {
			return fail(ctx, stageHandshake, err)
		}
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return &SendError{Code: CodeStartTLSUnsupported}
		}
		if err := c.StartTLS(tlsConf); err != nil {
			return fail(ctx, stageStartTLS, err)
		}
	}
	if cfg.Username != "" {
		// PlainAuth itself refuses a connection without TLS as well.
		if err := c.Auth(smtp.PlainAuth("", cfg.Username, password, cfg.Host)); err != nil {
			return fail(ctx, stageAuth, err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fail(ctx, stageMail, err)
	}
	if err := c.Rcpt(to); err != nil {
		return fail(ctx, stageRcpt, err)
	}
	w, err := c.Data()
	if err != nil {
		return fail(ctx, stageData, err)
	}
	if _, err := w.Write(msg); err != nil {
		return fail(ctx, stageData, err)
	}
	if err := w.Close(); err != nil {
		return fail(ctx, stageDataEnd, err)
	}
	_ = c.Quit()
	return nil
}

// maxResponse is how many bytes one SMTP session may read from the server
// in all (with STARTTLS including the TLS handshake). Real sessions read a
// few KiB.
const maxResponse = 64 << 10

var errResponseTooLarge = errors.New("mail: server sent too much data")

// limitedConn fails reads once left bytes have been read. Reads of one
// session are sequential, so it needs no lock.
type limitedConn struct {
	net.Conn
	left int64
}

func (c *limitedConn) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errResponseTooLarge
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.Conn.Read(p)
	c.left -= int64(n)
	return n, err
}

// fail classifies err into a SendError.
func fail(ctx context.Context, st stage, err error) *SendError {
	code, temporary := classify(ctx, st, err)
	var protoErr *textproto.Error
	server := temporary && (code == CodeTimeout || code == CodeUnreachable || st < stageRcpt ||
		errors.As(err, &protoErr) && protoErr.Code == 421)
	return &SendError{Code: code, Temporary: temporary, Server: server, MaybeAccepted: st == stageDataEnd, err: err}
}

// classify returns the code of err and whether it is temporary.
func classify(ctx context.Context, st stage, err error) (string, bool) {
	code := classifyCode(ctx, st, err)
	if code == CodeTimeout || code == CodeUnreachable {
		return code, true
	}
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) && protoErr.Code >= 400 && protoErr.Code <= 499 {
		return code, true
	}
	return code, false
}

func classifyCode(ctx context.Context, st stage, err error) string {
	var (
		certErr  *tls.CertificateVerificationError
		unknown  x509.UnknownAuthorityError
		hostErr  x509.HostnameError
		invalid  x509.CertificateInvalidError
		netErr   net.Error
		protoErr *textproto.Error
		dnsErr   *net.DNSError
	)
	switch {
	case errors.Is(err, errResponseTooLarge):
		return CodeFailed
	case errors.As(err, &certErr), errors.As(err, &unknown), errors.As(err, &hostErr), errors.As(err, &invalid):
		return CodeCertificateInvalid
	case errors.Is(err, context.DeadlineExceeded), ctx.Err() != nil,
		errors.As(err, &netErr) && netErr.Timeout():
		return CodeTimeout
	case st == stageDial, errors.As(err, &dnsErr):
		return CodeUnreachable
	case errors.As(err, &protoErr):
		switch st {
		case stageAuth:
			return CodeAuthFailed
		case stageMail:
			return CodeSenderRejected
		case stageRcpt:
			return CodeRecipientRejected
		}
	case st == stageAuth && !errors.As(err, &netErr):
		// net/smtp's own refusals, e.g. a server without AUTH.
		return CodeAuthFailed
	}
	return CodeFailed
}
