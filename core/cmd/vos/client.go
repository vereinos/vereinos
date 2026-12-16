package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/version"
)

const (
	defaultURL     = "http://127.0.0.1:8300"
	requestTimeout = 30 * time.Second
	// maxResponse limits what the CLI reads from one answer.
	maxResponse = 16 << 20
	// downloadTimeout limits a whole export download.
	downloadTimeout = time.Hour
)

// usageError is a wrong invocation (exit code 2). withUsage prints the whole
// usage below the message instead of the hint to it.
type usageError struct {
	msg       string
	withUsage bool
}

func (e *usageError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return &usageError{msg: fmt.Sprintf(format, a...)} }

// unknownCommand reports words vos does not know as a command.
func unknownCommand(words string) error {
	return &usageError{msg: fmt.Sprintf("unknown command %q", words), withUsage: true}
}

// baseURL checks the address of the core. http is allowed only for
// loopback addresses: elsewhere the session token would travel in clear.
func baseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", usagef("invalid address %q: want https://host[:port] or http://127.0.0.1:port", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return "", usagef("refusing http://%s: the session token would travel unencrypted; use https:// or a loopback address", u.Host)
		}
	default:
		return "", usagef("invalid address %q: the scheme must be https or http", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// apiError is an answer of the core with a status of 400 or more.
type apiError struct {
	status     int
	code       string
	fields     map[string]string
	retryAfter string
	// rights are the missing rights of a 403 forbidden; with any, one of
	// them is enough. An answer without them leaves rights empty.
	rights []string
	any    bool
}

func (e *apiError) Error() string { return fmt.Sprintf("core answered %d %s", e.status, e.code) }

func isAPIError(err error, status int, code string) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.status == status && (code == "" || ae.code == code)
}

// isBareForbidden reports a 403 forbidden that names no missing right:
// the core refuses that way only for the rules against privilege
// escalation (docs/rollen.md), so a command can explain that case.
func isBareForbidden(err error) bool {
	var ae *apiError
	return isAPIError(err, http.StatusForbidden, "forbidden") && errors.As(err, &ae) && len(ae.rights) == 0
}

// client talks to the core's HTTP API, with the session token as Bearer
// once signed in.
type client struct {
	base  string
	token string
	http  *http.Client
}

func newClient(base, token string) *client {
	return &client{base: base, token: token, http: &http.Client{
		Timeout: requestTimeout,
		// A redirect is not part of the API; following it could hand the
		// request to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// do sends in as JSON (nil for no body) and decodes the answer into out
// (nil to ignore it).
func (c *client) do(ctx context.Context, method, path string, in, out any) error {
	if in == nil {
		return c.send(ctx, method, path, nil, "", out)
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return c.send(ctx, method, path, bytes.NewReader(b), "application/json", out)
}

// formFile is the file of a multipart form.
type formFile struct {
	field, name string
	data        []byte
}

// upload sends POST path as multipart/form-data with fields (name and
// value, in this order) and then file, and decodes the answer into out.
// The body is built in memory: the core takes a few MiB at most.
func (c *client) upload(ctx context.Context, path string, fields [][2]string, file formFile, out any) error {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, f := range fields {
		if err := mw.WriteField(f[0], f[1]); err != nil {
			return err
		}
	}
	fw, err := mw.CreateFormFile(file.field, file.name)
	if err != nil {
		return err
	}
	if _, err := fw.Write(file.data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	return c.send(ctx, "POST", path, &b, mw.FormDataContentType(), out)
}

// send sends body (nil for none) with contentType and decodes the JSON
// answer into out (nil to ignore it).
func (c *client) send(ctx context.Context, method, path string, body io.Reader, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "vos/"+version.Version)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return &netError{base: c.base, err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return &netError{base: c.base, err: err}
	}
	if err := statusError(resp, data); err != nil {
		return err
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unexpected answer from the core: %w", err)
	}
	return nil
}

// statusError returns the apiError of an answer with a status of 300 or
// more, data being its body; nil otherwise.
func statusError(resp *http.Response, data []byte) error {
	if resp.StatusCode >= 400 {
		ae := &apiError{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After")}
		var e struct {
			Error string `json:"error"`
			// Fields hold codes and, for a limit, numbers (fields.max).
			Fields map[string]json.RawMessage `json:"fields"`
			Rights []string                   `json:"rights"`
			Any    bool                       `json:"any"`
		}
		if json.Unmarshal(data, &e) == nil {
			ae.code, ae.rights, ae.any = e.Error, e.Rights, e.Any
			for k, raw := range e.Fields {
				var v string
				if json.Unmarshal(raw, &v) != nil {
					v = string(raw)
				}
				if ae.fields == nil {
					ae.fields = map[string]string{}
				}
				ae.fields[k] = v
			}
		}
		return ae
	}
	if resp.StatusCode >= 300 {
		return &apiError{status: resp.StatusCode, code: "unexpected_redirect"}
	}
	return nil
}

// stream sends GET path and copies the body of a 200 answer to the writer
// open returns; open runs only then, so a refusal leaves nothing behind.
// The answer is not read into memory: an export may be large, so only the
// header has the usual time limit and the body downloadTimeout.
func (c *client) stream(ctx context.Context, path string, open func() (io.Writer, error)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "vos/"+version.Version)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	hc := *c.http
	hc.Timeout = downloadTimeout
	if t, ok := http.DefaultTransport.(*http.Transport); ok && hc.Transport == nil {
		t = t.Clone()
		t.ResponseHeaderTimeout = requestTimeout
		hc.Transport = t
	}
	resp, err := hc.Do(req)
	if err != nil {
		return &netError{base: c.base, err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
		if err != nil {
			return &netError{base: c.base, err: err}
		}
		if err := statusError(resp, data); err != nil {
			return err
		}
		return &apiError{status: resp.StatusCode, code: "unexpected_status"}
	}
	w, err := open()
	if err != nil {
		return err
	}
	if _, err := io.Copy(markedWriter{w}, resp.Body); err != nil {
		var we *writeError
		if errors.As(err, &we) {
			return we.err
		}
		return &netError{base: c.base, err: err}
	}
	return nil
}

// writeError marks an error of the local writer in stream, so it is not
// reported as one of the network.
type writeError struct{ err error }

func (e *writeError) Error() string { return e.err.Error() }

type markedWriter struct{ w io.Writer }

func (m markedWriter) Write(p []byte) (int, error) {
	n, err := m.w.Write(p)
	if err != nil {
		err = &writeError{err}
	}
	return n, err
}

// netError means the core could not be reached or the answer broke off.
type netError struct {
	base string
	err  error
}

func (e *netError) Error() string {
	var ue *url.Error
	err := e.err
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Sprintf("cannot reach VereinOS at %s: %v", e.base, err)
}

func (e *netError) Unwrap() error { return e.err }

// bareForbidden explains a 403 that names no right. The core refuses that
// way for the rules against privilege escalation and, with a role for
// some departments only, for a member who also belongs to a department
// outside them or has an account; it does not say which, so that nothing
// about other departments leaks (docs/rollen.md).
const bareForbidden = "not allowed: your roles do not permit this here; ask an administrator. " +
	"With a role for some departments only, the member may also belong to a department outside yours " +
	"or have an account; that needs someone with the right for the whole club"

// describe turns an error into a message for people.
func describe(err error) string {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err.Error()
	}
	switch {
	case ae.status == http.StatusUnauthorized && ae.code == "totp_invalid":
		return "the code is wrong; nothing was done"
	case ae.status == http.StatusUnauthorized && ae.code == "totp_replay":
		return "this code was used already; wait for the next one and run the command again"
	case ae.status == http.StatusUnauthorized && ae.code == "invalid_token":
		return "the sign-in code is wrong, expired or used up; create a new one in the browser under Security → Command line"
	case ae.status == http.StatusUnauthorized:
		return "not signed in, run vos login"
	case ae.status == http.StatusForbidden && ae.code == "reauth_required":
		return "this command needs a fresh confirmation"
	case ae.status == http.StatusForbidden && ae.code == "forbidden_origin":
		return "the core refused the request's origin"
	case ae.status == http.StatusForbidden && ae.code == "forbidden" && len(ae.rights) == 1:
		return "not allowed: this needs the right " + ae.rights[0] + "; ask an administrator"
	case ae.status == http.StatusForbidden && ae.code == "forbidden" && len(ae.rights) > 1 && ae.any:
		return "not allowed: this needs one of the rights " + listRights(ae.rights, "or") + "; ask an administrator"
	case ae.status == http.StatusForbidden && ae.code == "forbidden" && len(ae.rights) > 1:
		return "not allowed: this needs the rights " + listRights(ae.rights, "and") + "; ask an administrator"
	case ae.status == http.StatusForbidden:
		return bareForbidden
	case ae.status == http.StatusNotFound:
		return "not found"
	case ae.status == http.StatusConflict && ae.code == "last_admin":
		return "refused: this would leave no account with the admin role"
	case ae.status == http.StatusConflict && ae.code == "self":
		return "refused: you cannot erase your own member or delete your own account"
	case ae.status == http.StatusConflict && ae.code == "no_totp":
		return "your account has no authenticator app"
	case ae.status == http.StatusBadRequest && len(ae.fields) > 0:
		names := make([]string, 0, len(ae.fields))
		for f := range ae.fields {
			names = append(names, f)
		}
		sort.Strings(names)
		parts := make([]string, 0, len(names))
		for _, f := range names {
			parts = append(parts, f+": "+ae.fields[f])
		}
		return "invalid input (" + strings.Join(parts, ", ") + ")"
	case ae.status == http.StatusTooManyRequests:
		msg := "too many attempts"
		if ae.code == "totp_locked" {
			msg = "too many wrong codes"
		}
		if ae.retryAfter != "" {
			return msg + "; try again in " + ae.retryAfter + " seconds"
		}
		return msg + "; try again later"
	case ae.status >= 500:
		return fmt.Sprintf("the core failed (%d %s); see its log", ae.status, ae.code)
	}
	if ae.code != "" {
		return fmt.Sprintf("the core refused the request (%d %s)", ae.status, ae.code)
	}
	return fmt.Sprintf("the core refused the request (%d)", ae.status)
}

// listRights joins rights for a message: "a or b", "a, b and c".
func listRights(rights []string, conj string) string {
	if len(rights) == 1 {
		return rights[0]
	}
	return strings.Join(rights[:len(rights)-1], ", ") + " " + conj + " " + rights[len(rights)-1]
}
