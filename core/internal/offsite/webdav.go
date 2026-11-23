package offsite

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Codes of a failed run (status file, syshealth, web UI).
const (
	CodeConfigInvalid = "config_invalid"
	CodeUnreachable   = "unreachable"
	CodeTLS           = "tls"
	CodeTimeout       = "timeout"
	CodeAuth          = "auth"
	CodeNotFound      = "not_found"
	CodeQuota         = "quota"
	CodeRedirect      = "redirect"
	CodeSizeMismatch  = "size_mismatch"
	CodeServer        = "server"
	CodeLocalRead     = "local_read"
	CodeFailed        = "failed"
	// CodeRemoteConflict: a final name exists on the target with another
	// size; it is never replaced.
	CodeRemoteConflict = "remote_conflict"
	// CodeAddressRefused: the target resolves to an address the client
	// may not connect to (CheckPublicAddress): in the test of the web UI,
	// in setup and in every request of a push.
	CodeAddressRefused = "address_refused"
)

// Codes lists every code.
var Codes = []string{CodeConfigInvalid, CodeUnreachable, CodeTLS, CodeTimeout, CodeAuth, CodeNotFound, CodeQuota,
	CodeRedirect, CodeSizeMismatch, CodeServer, CodeLocalRead, CodeFailed, CodeRemoteConflict, CodeAddressRefused}

// Error is a failure with its code. Its text has the operation, the code
// and the HTTP status; never a URL, a user, a path or a password.
type Error struct {
	Op     string
	Code   string
	Status int
	err    error
}

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("offsite: %s: %s (HTTP %d)", e.Op, e.Code, e.Status)
	}
	return fmt.Sprintf("offsite: %s: %s", e.Op, e.Code)
}

// Unwrap gives errors.Is the cause; its text is never printed.
func (e *Error) Unwrap() error { return e.err }

// CodeOf returns the code of err: the one of an *Error, CodeConfigInvalid
// for ErrConfig, CodeFailed otherwise.
func CodeOf(err error) string {
	var e *Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Code
	case errors.Is(err, ErrConfig):
		return CodeConfigInvalid
	}
	return CodeFailed
}

// statusCode maps an unexpected HTTP status to a code.
func statusCode(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return CodeAuth
	case status == http.StatusNotFound || status == http.StatusConflict:
		return CodeNotFound
	case status == http.StatusInsufficientStorage || status == http.StatusRequestEntityTooLarge:
		return CodeQuota
	case status == http.StatusPreconditionFailed:
		return CodeRemoteConflict
	case status >= 300 && status < 400:
		return CodeRedirect
	case status >= 500:
		return CodeServer
	}
	return CodeFailed
}

// transportCode maps an error of the HTTP client to a code.
func transportCode(err error) string {
	var (
		nerr     net.Error
		dnsErr   *net.DNSError
		opErr    *net.OpError
		certErr  *tls.CertificateVerificationError
		unknown  x509.UnknownAuthorityError
		hostErr  x509.HostnameError
		invalid  x509.CertificateInvalidError
		recErr   tls.RecordHeaderError
		alertErr tls.AlertError
	)
	switch {
	case errors.Is(err, ErrAddressRefused):
		return CodeAddressRefused
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, errStalled):
		return CodeTimeout
	case errors.As(err, &certErr), errors.As(err, &unknown), errors.As(err, &hostErr), errors.As(err, &invalid),
		errors.As(err, &recErr), errors.As(err, &alertErr):
		return CodeTLS
	case errors.As(err, &nerr) && nerr.Timeout():
		return CodeTimeout
	case errors.As(err, &dnsErr), errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.EHOSTUNREACH),
		errors.Is(err, syscall.ENETUNREACH), errors.As(err, &opErr):
		return CodeUnreachable
	}
	return CodeFailed
}

// Limits of the client.
const (
	// maxPropfind bounds the answer of a PROPFIND.
	maxPropfind = 8 << 20
	// opTimeout bounds every request but PUT.
	opTimeout = 2 * time.Minute
	// stallTimeout ends a PUT that has sent nothing for this long; a
	// fixed limit would end slow uplinks with large backups.
	stallTimeout = 5 * time.Minute
)

// ClientOptions configures NewClient; the zero value is production.
type ClientOptions struct {
	// RootCAs nil means the CAs of the system; tests set their own. There
	// is no option to skip the check of the certificate.
	RootCAs *x509.CertPool
	// OpTimeout and StallTimeout zero mean opTimeout and stallTimeout.
	OpTimeout    time.Duration
	StallTimeout time.Duration
	// CheckAddress nil allows every address. Else it runs for each
	// address the client is about to connect to, after name resolution
	// and before connect, so a name that resolves differently later
	// (DNS rebinding) is checked too; an error ends that attempt.
	CheckAddress func(netip.AddrPort) error
}

// ErrAddressRefused is the error of CheckPublicAddress.
var ErrAddressRefused = errors.New("offsite: address refused")

// CheckPublicAddress refuses what the client must never reach, neither in
// the test from the web UI nor in setup or push: loopback, link-local
// (169.254.169.254 of cloud metadata among them), unspecified, "this
// network" 0.0.0.0/8, broadcast and multicast, also IPv4-mapped. Private
// networks stay allowed: a NAS in the club house is one.
func CheckPublicAddress(ap netip.AddrPort) error {
	a := ap.Addr().Unmap()
	switch {
	case !a.IsValid(), a.IsLoopback(), a.IsLinkLocalUnicast(), a.IsLinkLocalMulticast(), a.IsInterfaceLocalMulticast(),
		a.IsMulticast(), a.IsUnspecified():
		return ErrAddressRefused
	case a.Is4() && (a.As4()[0] == 0 || a == netip.AddrFrom4([4]byte{255, 255, 255, 255})):
		return ErrAddressRefused
	}
	return nil
}

// control checks the address of a connection before it is made.
func (o ClientOptions) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return ErrAddressRefused
	}
	return o.CheckAddress(ap)
}

// Client speaks WebDAV with one folder (Config.URL). It never follows a
// redirect, and it sends the password only to scheme, host and port of
// that URL.
type Client struct {
	base  *url.URL
	user  string
	pass  Secret
	http  *http.Client
	opts  ClientOptions
	agent string
}

// NewClient returns a client for the target of c.
func NewClient(c Config, opts ClientOptions) (*Client, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	base, err := CheckURL(c.URL)
	if err != nil {
		return nil, err
	}
	if opts.OpTimeout == 0 {
		opts.OpTimeout = opTimeout
	}
	if opts.StallTimeout == 0 {
		opts.StallTimeout = stallTimeout
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	if opts.CheckAddress != nil {
		dialer.Control = opts.control
	}
	tr := &http.Transport{
		// No proxy from the environment: the service has none, and a proxy
		// would see the password (and connect where CheckAddress cannot see).
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: opts.RootCAs},
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: opts.StallTimeout,
		ExpectContinueTimeout: 5 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          2,
		ForceAttemptHTTP2:     true,
	}
	return &Client{
		base: base, user: c.User, pass: c.Password, opts: opts, agent: "VereinOS-offsite",
		http: &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Close ends idle connections.
func (c *Client) Close() { c.http.CloseIdleConnections() }

// urlOf returns the URL of name in the folder; "" is the folder.
func (c *Client) urlOf(name string) *url.URL {
	u := *c.base
	u.Path = c.base.Path + name
	u.RawPath = ""
	if c.base.RawPath != "" {
		u.RawPath = c.base.RawPath + url.PathEscape(name)
	}
	return &u
}

// newRequest builds a request to name. The password goes only to the
// origin of the configured URL; every URL here is built from it.
func (c *Client) newRequest(ctx context.Context, method, name string, body io.Reader) (*http.Request, error) {
	u := c.urlOf(name)
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, &Error{Op: strings.ToLower(method), Code: CodeFailed}
	}
	if req.URL.Scheme == c.base.Scheme && req.URL.Host == c.base.Host {
		req.SetBasicAuth(c.user, string(c.pass))
	}
	req.Header.Set("User-Agent", c.agent)
	return req, nil
}

// do sends req and returns the answer if its status is one of ok; else
// it closes the body and returns the *Error.
func (c *Client) do(req *http.Request, op string, ok ...int) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &Error{Op: op, Code: transportCode(err), err: err}
	}
	for _, s := range ok {
		if resp.StatusCode == s {
			return resp, nil
		}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	return nil, &Error{Op: op, Code: statusCode(resp.StatusCode), Status: resp.StatusCode}
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/></d:prop></d:propfind>
`

// Entry is a file or folder in the target folder.
type Entry struct {
	Name string
	Size int64
	Dir  bool
}

type multistatus struct {
	Responses []struct {
		Href     string `xml:"href"`
		Propstat []struct {
			Status string `xml:"status"`
			Prop   struct {
				ResourceType struct {
					Collection *struct{} `xml:"collection"`
				} `xml:"resourcetype"`
				ContentLength string `xml:"getcontentlength"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// propfind sends PROPFIND with depth to name and parses the answer.
func (c *Client) propfind(ctx context.Context, name, depth string) (multistatus, error) {
	ctx, cancel := context.WithTimeout(ctx, c.opts.OpTimeout)
	defer cancel()
	req, err := c.newRequest(ctx, "PROPFIND", name, strings.NewReader(propfindBody))
	if err != nil {
		return multistatus{}, err
	}
	req.Header.Set("Depth", depth)
	req.Header.Set("Content-Type", `application/xml; charset="utf-8"`)
	resp, err := c.do(req, "propfind", http.StatusMultiStatus)
	if err != nil {
		return multistatus{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPropfind+1))
	if err != nil {
		return multistatus{}, &Error{Op: "propfind", Code: transportCode(err), err: err}
	}
	if len(data) > maxPropfind {
		return multistatus{}, &Error{Op: "propfind", Code: CodeServer}
	}
	var ms multistatus
	// encoding/xml expands no external entities and reads no DTD.
	dec := xml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&ms); err != nil {
		return multistatus{}, &Error{Op: "propfind", Code: CodeServer, err: err}
	}
	return ms, nil
}

// CheckFolder asks for the target folder itself (PROPFIND Depth 0); it
// must answer 207.
func (c *Client) CheckFolder(ctx context.Context) error {
	_, err := c.propfind(ctx, "", "0")
	return err
}

// Stat returns the size of name; ok is false if there is none.
func (c *Client) Stat(ctx context.Context, name string) (size int64, ok bool, err error) {
	ms, err := c.propfind(ctx, name, "0")
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusNotFound {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if !propOK(ps.Status) {
				continue
			}
			if n, perr := strconv.ParseInt(strings.TrimSpace(ps.Prop.ContentLength), 10, 64); perr == nil && n >= 0 {
				return n, true, nil
			}
		}
	}
	return 0, false, &Error{Op: "propfind", Code: CodeServer}
}

// List returns the entries of the target folder (PROPFIND Depth 1),
// without the folder itself.
func (c *Client) List(ctx context.Context) ([]Entry, error) {
	ms, err := c.propfind(ctx, "", "1")
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, r := range ms.Responses {
		name, ok := c.childName(r.Href)
		if !ok {
			continue
		}
		e := Entry{Name: name}
		for _, ps := range r.Propstat {
			if !propOK(ps.Status) {
				continue
			}
			if ps.Prop.ResourceType.Collection != nil {
				e.Dir = true
			}
			if n, perr := strconv.ParseInt(strings.TrimSpace(ps.Prop.ContentLength), 10, 64); perr == nil && n >= 0 {
				e.Size = n
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func propOK(status string) bool {
	f := strings.Fields(status)
	return len(f) >= 2 && f[1] == "200"
}

// childName returns the name of a direct child of the folder from an
// href (absolute path or URL); ok is false for the folder itself and
// anything else.
func (c *Client) childName(href string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", false
	}
	if u.Host != "" && u.Host != c.base.Host {
		return "", false
	}
	p := path.Clean(u.Path)
	dir := path.Clean(c.base.Path)
	rest, ok := strings.CutPrefix(p, strings.TrimSuffix(dir, "/")+"/")
	if !ok || rest == "" || strings.Contains(rest, "/") || rest == "." || rest == ".." {
		return "", false
	}
	return rest, true
}

// stallReader cancels its request when no read happened for d.
type stallReader struct {
	r     io.Reader
	timer *time.Timer
	d     time.Duration
	err   error
}

var errStalled = errors.New("offsite: upload stalled")

func (s *stallReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	s.timer.Reset(s.d)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// Put uploads size bytes from r as name, with Content-Length.
func (c *Client) Put(ctx context.Context, name string, r io.Reader, size int64) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	sr := &stallReader{r: io.LimitReader(r, size), d: c.opts.StallTimeout}
	sr.timer = time.AfterFunc(c.opts.StallTimeout, func() { cancel(errStalled) })
	defer sr.timer.Stop()
	req, err := c.newRequest(ctx, http.MethodPut, name, sr)
	if err != nil {
		return err
	}
	req.ContentLength = size
	if size == 0 {
		req.Body = http.NoBody
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := c.do(req, "put", http.StatusCreated, http.StatusNoContent, http.StatusOK)
	if sr.err != nil {
		return &Error{Op: "put", Code: CodeLocalRead, err: sr.err}
	}
	if err != nil {
		if cause := context.Cause(ctx); errors.Is(cause, errStalled) {
			return &Error{Op: "put", Code: CodeTimeout, err: cause}
		}
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.Body.Close()
}

// Move renames from to to in the folder. An existing to is never replaced
// (Overwrite: F); the server answers 412, CodeRemoteConflict.
func (c *Client) Move(ctx context.Context, from, to string) error {
	ctx, cancel := context.WithTimeout(ctx, c.opts.OpTimeout)
	defer cancel()
	req, err := c.newRequest(ctx, "MOVE", from, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Destination", c.urlOf(to).String())
	req.Header.Set("Overwrite", "F")
	resp, err := c.do(req, "move", http.StatusCreated, http.StatusNoContent, http.StatusOK)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Get returns the content of name, at most max bytes; a longer one is
// CodeServer, a missing one CodeNotFound.
func (c *Client) Get(ctx context.Context, name string, max int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.opts.OpTimeout)
	defer cancel()
	req, err := c.newRequest(ctx, http.MethodGet, name, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(req, "get", http.StatusOK)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, &Error{Op: "get", Code: transportCode(err), err: err}
	}
	if int64(len(data)) > max {
		return nil, &Error{Op: "get", Code: CodeServer}
	}
	return data, nil
}

// Delete removes name; a missing one is no error.
func (c *Client) Delete(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, c.opts.OpTimeout)
	defer cancel()
	req, err := c.newRequest(ctx, http.MethodDelete, name, nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req, "delete", http.StatusNoContent, http.StatusOK, http.StatusAccepted, http.StatusNotFound)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
