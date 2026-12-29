// Package modcall calls the endpoints /vos/* of a module (health, export,
// erase, records, club export, MCP tools, setup, import) at its registered upstream,
// each request with a fresh call token of the core
// (sdk/pflicht-endpunkte.md). Verify
// is the Go reference of the check the module does.
//
// The ingress proxy keeps /vos/* away from the outside; the token is the
// second, independent barrier. Neither token nor request target (it may
// carry a subject) nor a body ever reaches a log or an error message; a
// call with a body therefore fails with fixed texts only (bodyCallError).
package modcall

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"vereinos.org/vereinos/core/internal/ingress"
)

// Limits; dial and header limits are those of the ingress proxy
// (docs/ingress.md). Calls of the core have a fixed total limit: their
// answers are small, unlike the downloads and streams of the browser.
const (
	DialTimeout           = ingress.DialTimeout
	ResponseHeaderTimeout = ingress.ResponseHeaderTimeout
	TotalTimeout          = 30 * time.Second
	// MaxHealthBody is the largest answer to GET /vos/health.
	MaxHealthBody = 1 << 20
	// HealthPath is the health endpoint of a module.
	HealthPath = "/vos/health"
	// ExportPath is the export endpoint of a module; its files lie below
	// ExportPath + "/files/".
	ExportPath = "/vos/export"
	// RecordsPath is the record of processing activities of a module.
	RecordsPath = "/vos/records"
	// MaxExportBody is the largest answer to GET /vos/export.
	MaxExportBody = 32 << 20
	// MaxRecordsBody is the largest answer to GET /vos/records.
	MaxRecordsBody = 1 << 20
)

// Kinds of subject of /vos/export and /vos/erase (sdk/pflicht-endpunkte.md):
// the pairwise subject of an account, or the pseudonym of a member.
const (
	SubjectAccount = "account"
	SubjectMember  = "member"
)

// subjectQuery returns the query of a call for subject of kind: for an
// account only the subject, as before members were known, for a member
// also subject_kind=member.
func subjectQuery(subject, kind string) string {
	q := "?subject=" + url.QueryEscape(subject)
	if kind == SubjectMember {
		q += "&subject_kind=" + SubjectMember
	}
	return q
}

// KindReported tells whether the subject_kind a module reported in its
// answer fits a call for a subject of kind: a member must be reported as
// such, so a module that took the pseudonym for the subject of an account
// cannot report success; an account may be reported or not, as before
// members were known.
func KindReported(kind, reported string) bool {
	if kind == SubjectMember {
		return reported == SubjectMember
	}
	return reported == "" || reported == SubjectAccount
}

// ExportTarget returns the request target of GET /vos/export for subject
// of kind, with the subject escaped as a query value.
func ExportTarget(subject, kind string) string {
	return ExportPath + subjectQuery(subject, kind)
}

// ExportFileTarget returns the request target of the export file id of
// subject of kind: id escaped as one path segment, subject as a query
// value.
func ExportFileTarget(id, subject, kind string) string {
	return ExportPath + "/files/" + url.PathEscape(id) + subjectQuery(subject, kind)
}

var (
	// ErrTooLarge means the answer was longer than the limit of the call.
	ErrTooLarge = errors.New("modcall: the answer of the module is too large")
	// ErrInvalidTarget means the request target is not below /vos/ or
	// would not go out byte for byte as given.
	ErrInvalidTarget = errors.New("modcall: invalid request target")
	// ErrBodyTooLarge means Request.Body is longer than MaxRequestBody; it
	// was not sent.
	ErrBodyTooLarge = errors.New("modcall: the body of the call is too large")
	// ErrNoConnection, ErrConnectionLost and ErrInvalidAnswer stand for
	// the transport errors of a call with a body (bodyCallError).
	ErrNoConnection   = errors.New("no connection to the module")
	ErrConnectionLost = errors.New("the connection to the module broke off")
	ErrInvalidAnswer  = errors.New("the module did not answer with valid HTTP")
)

// Signer issues call tokens (oidc.CallSigner), bound to body unless it is
// nil.
type Signer interface {
	CallToken(moduleID, method, target string, body []byte) (string, error)
}

// Options configures New. Zero durations take the package defaults; tests
// shorten them.
type Options struct {
	DialTimeout           time.Duration
	ResponseHeaderTimeout time.Duration
	TotalTimeout          time.Duration
	// ImportTimeout is the limit of ImportCheck and ImportSave.
	ImportTimeout time.Duration
	// Logger gets one debug line per call: module, method, status and
	// duration. nil discards them.
	Logger *slog.Logger
}

// Client calls module endpoints. It is safe for concurrent use.
type Client struct {
	signer                         Signer
	dial, header, total, importing time.Duration
	log                            *slog.Logger
}

// New returns a Client that signs with signer.
func New(signer Signer, opts Options) *Client {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Client{
		signer:    signer,
		dial:      orDefault(opts.DialTimeout, DialTimeout),
		header:    orDefault(opts.ResponseHeaderTimeout, ResponseHeaderTimeout),
		total:     orDefault(opts.TotalTimeout, TotalTimeout),
		importing: orDefault(opts.ImportTimeout, ImportTimeout),
		log:       logger,
	}
}

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// Request is one call.
type Request struct {
	// Module is the module ID, the aud of the token.
	Module string
	// Upstream is the stored upstream of the module (ingress.ParseUpstream).
	Upstream string
	Method   string
	// Target is path and query below /vos/, exactly as sent.
	Target string
	// MaxBody is the largest answer accepted; longer ones fail with
	// ErrTooLarge.
	MaxBody int64
	// Body, if not nil, goes out as application/json, byte for byte as the
	// token is bound to it; at most MaxRequestBody bytes.
	Body []byte
	// Timeout, if set, replaces the limits for the whole call and for the
	// response headers.
	Timeout time.Duration
}

// Response is the answer of the module. Redirects are not followed; a 3xx
// comes back as it is.
type Response struct {
	Status   int
	Header   http.Header
	Body     []byte
	Duration time.Duration
}

// Health calls GET /vos/health of module at upstream.
func (c *Client) Health(ctx context.Context, module, upstream string) (*Response, error) {
	return c.Do(ctx, Request{Module: module, Upstream: upstream, Method: http.MethodGet, Target: HealthPath, MaxBody: MaxHealthBody})
}

// Do sends req with a new call token in Authorization and no cookies.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	res, _, err := c.do(ctx, req)
	return res, err
}

// do is Do; connected tells whether a connection to the module came
// about, so whether it may have seen the request.
func (c *Client) do(ctx context.Context, req Request) (res *Response, connected bool, err error) {
	var dialed atomic.Bool
	fail := func(err error) (*Response, bool, error) {
		c.log.DebugContext(ctx, "modcall: call failed", "module", req.Module, "method", req.Method, "err", err)
		return nil, dialed.Load(), fmt.Errorf("modcall: %s %s: %w", req.Module, req.Method, err)
	}
	if len(req.Body) > MaxRequestBody {
		return fail(ErrBodyTooLarge)
	}
	up, err := ingress.ParseUpstream(req.Upstream)
	if err != nil {
		return fail(err)
	}
	u, err := targetURL(up, req.Target)
	if err != nil {
		return fail(err)
	}
	token, err := c.signer.CallToken(req.Module, req.Method, req.Target, req.Body)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(ctx, orDefault(req.Timeout, c.total))
	defer cancel()
	var reqBody io.Reader
	if req.Body != nil {
		reqBody = bytes.NewReader(req.Body)
	}
	hr, err := http.NewRequestWithContext(ctx, req.Method, u.String(), reqBody)
	if err != nil {
		return fail(errors.New("invalid method"))
	}
	hr.URL = u
	hr.Header.Set("Authorization", "Bearer "+token)
	if req.Body != nil {
		hr.Header.Set("Content-Type", "application/json")
		// Without GetBody net/http cannot send the body a second time.
		hr.GetBody = nil
	}

	tr := c.transport(up, orDefault(req.Timeout, c.header), &dialed)
	defer tr.CloseIdleConnections()
	hc := &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	transportErr := func(err error) error {
		if req.Body != nil {
			return bodyCallError(err, dialed.Load())
		}
		return withoutURL(err)
	}
	start := time.Now()
	resp, err := hc.Do(hr)
	if err != nil {
		return fail(transportErr(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, req.MaxBody+1))
	if err != nil {
		return fail(transportErr(err))
	}
	if int64(len(body)) > req.MaxBody {
		return fail(ErrTooLarge)
	}
	d := time.Since(start)
	c.log.DebugContext(ctx, "modcall: call", "module", req.Module, "method", req.Method, "status", resp.StatusCode, "duration", d)
	return &Response{Status: resp.StatusCode, Header: resp.Header, Body: body, Duration: d}, true, nil
}

// targetURL puts target on the upstream and makes sure it goes out byte
// for byte as given, since the token is bound to it.
func targetURL(up ingress.Upstream, target string) (*url.URL, error) {
	if !strings.HasPrefix(target, "/vos/") || strings.ContainsFunc(target, func(r rune) bool { return r <= 0x20 || r == 0x7f || r == '#' }) {
		return nil, ErrInvalidTarget
	}
	t, err := url.ParseRequestURI(target)
	if err != nil {
		return nil, ErrInvalidTarget
	}
	u := *up.URL
	u.Path, u.RawPath, u.RawQuery = t.Path, t.RawPath, t.RawQuery
	if u.RequestURI() != target {
		return nil, ErrInvalidTarget
	}
	return &u, nil
}

// transport dials up and sets dialed once a connection stands.
func (c *Client) transport(up ingress.Upstream, header time.Duration, dialed *atomic.Bool) *http.Transport {
	d := &net.Dialer{Timeout: c.dial}
	return &http.Transport{
		// Never an HTTP proxy from the environment: modules are internal.
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if up.Socket != "" {
				network, addr = "unix", up.Socket
			}
			conn, err := d.DialContext(ctx, network, addr)
			if err == nil {
				dialed.Store(true)
			}
			return conn, err
		},
		ResponseHeaderTimeout:  header,
		MaxResponseHeaderBytes: 64 << 10,
		DisableKeepAlives:      true,
	}
}

// bodyCallError maps a transport error of a call with a body to a fixed
// one. net/http quotes what it could not parse, and a broken module may
// send back the rows it got; so nothing of err is kept.
func bodyCallError(err error, connected bool) error {
	var ne net.Error
	var oe *net.OpError
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return context.DeadlineExceeded
	case !connected:
		return ErrNoConnection
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &oe):
		return ErrConnectionLost
	}
	return ErrInvalidAnswer
}

// withoutURL drops the URL from a transport error: its query may hold a
// subject.
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
