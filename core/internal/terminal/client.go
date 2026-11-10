package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"time"
)

// Limits of a call to vos-supervisor serve.
const (
	// callTimeout bounds GET and DELETE.
	callTimeout = 3 * time.Second
	// createTimeout bounds POST: the first terminal after an update may
	// import the image, which takes up to 60 seconds.
	createTimeout = 70 * time.Second
	// maxAnswer is the largest answer the core reads.
	maxAnswer = 256 << 10
)

// terminalsURL is the endpoint of serve; the host is not used, the
// transport always dials the socket.
const terminalsURL = "http://supervisor/v1/terminals"

// tidRe is the ID of a terminal: 16 hex characters.
var tidRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ValidID reports whether tid is the ID of a terminal.
func ValidID(tid string) bool { return tidRe.MatchString(tid) }

// Errors of the client; the messages hold nothing from the answer.
var (
	ErrUnreachable  = errors.New("terminal: the supervisor did not answer")
	ErrStatus       = errors.New("terminal: the supervisor answered with an error status")
	ErrInvalid      = errors.New("terminal: the answer of the supervisor is not the expected JSON")
	ErrLimit        = errors.New("terminal: the supervisor runs as many terminals as it may")
	ErrUnavailable  = errors.New("terminal: the supervisor cannot run terminals")
	ErrStartTimeout = errors.New("terminal: the terminal did not start in time")
)

// Supervisor starts, lists and removes terminals.
type Supervisor interface {
	// Create starts a terminal and returns its ID.
	Create(ctx context.Context) (string, error)
	// List returns the IDs of the running terminals.
	List(ctx context.Context) ([]string, error)
	// Delete removes a terminal; one that is gone counts as removed.
	Delete(ctx context.Context, tid string) error
}

// Client talks to /v1/terminals of vos-supervisor serve over its unix
// socket (docs/supervisor.md, "Terminal").
type Client struct {
	hc *http.Client
}

var _ Supervisor = (*Client)(nil)

// NewClient returns a client for the socket at path.
func NewClient(path string) *Client {
	dialer := &net.Dialer{Timeout: callTimeout}
	tr := &http.Transport{
		// Never a proxy from the environment: the socket is local.
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", path)
		},
		MaxIdleConns:           1,
		IdleConnTimeout:        30 * time.Second,
		MaxResponseHeaderBytes: 16 << 10,
	}
	return &Client{hc: &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// call sends one request within timeout and returns status, the error
// code of a JSON error answer and the body.
func (c *Client) call(ctx context.Context, timeout time.Duration, method, url string) (int, string, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return 0, "", nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, "", nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return 0, "", nil, fmt.Errorf("%w: reading the answer failed", ErrUnreachable)
	}
	if len(body) > maxAnswer {
		return 0, "", nil, fmt.Errorf("%w: larger than %d bytes", ErrInvalid, maxAnswer)
	}
	var e struct {
		Error string `json:"error"`
	}
	if resp.StatusCode >= 400 {
		_ = json.Unmarshal(body, &e)
	}
	return resp.StatusCode, e.Error, body, nil
}

// Create starts a terminal: POST /v1/terminals with an empty body. The
// path of the socket in the answer is ignored; the core derives it.
func (c *Client) Create(ctx context.Context) (string, error) {
	status, code, body, err := c.call(ctx, createTimeout, http.MethodPost, terminalsURL)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusCreated:
	case status == http.StatusConflict && code == "terminal_limit":
		return "", ErrLimit
	case status == http.StatusServiceUnavailable && code == "terminal_unavailable":
		return "", ErrUnavailable
	case status == http.StatusServiceUnavailable && code == "terminal_start_timeout":
		return "", ErrStartTimeout
	default:
		return "", fmt.Errorf("%w %d", ErrStatus, status)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil || !ValidID(out.ID) {
		return "", ErrInvalid
	}
	return out.ID, nil
}

// List returns the IDs of the terminals serve knows, oldest first.
// Entries that are no terminal ID are left out.
func (c *Client) List(ctx context.Context) ([]string, error) {
	status, _, body, err := c.call(ctx, callTimeout, http.MethodGet, terminalsURL)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w %d", ErrStatus, status)
	}
	var out struct {
		Terminals *[]struct {
			ID string `json:"id"`
		} `json:"terminals"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Terminals == nil {
		return nil, ErrInvalid
	}
	ids := []string{}
	for _, t := range *out.Terminals {
		if ValidID(t.ID) {
			ids = append(ids, t.ID)
		}
	}
	return ids, nil
}

// Delete removes terminal tid: DELETE /v1/terminals/{id}. 404 means it
// is gone already and counts as done.
func (c *Client) Delete(ctx context.Context, tid string) error {
	if !ValidID(tid) {
		return fmt.Errorf("terminal: %q is no terminal ID", tid)
	}
	status, _, _, err := c.call(ctx, callTimeout, http.MethodDelete, terminalsURL+"/"+tid)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return fmt.Errorf("%w %d", ErrStatus, status)
	}
	return nil
}
