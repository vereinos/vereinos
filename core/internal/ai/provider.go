package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// prompt is what a task sends: an instruction and the data, both free of
// personal data by then.
type prompt struct {
	system, user string
}

// answer is the text the model gave and the model that gave it.
type answer struct {
	content, model string
}

// traffic counts the bytes of one call, also of a failed one.
type traffic struct {
	out, in int
}

// provider is one type of AI service. Further types (say Anthropic) come
// as further implementations.
type provider interface {
	complete(ctx context.Context, p prompt) (answer, traffic, error)
}

// openAI speaks the chat completions API of OpenAI, which llama.cpp
// server, Ollama, vLLM, Mistral and others offer as well.
type openAI struct {
	baseURL, model, apiKey  string
	client                  *http.Client
	maxRequest, maxResponse int
}

func (o *openAI) complete(ctx context.Context, p prompt) (answer, traffic, error) {
	var tr traffic
	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	body, err := json.Marshal(struct {
		Model          string            `json:"model"`
		Messages       []message         `json:"messages"`
		Temperature    int               `json:"temperature"`
		ResponseFormat map[string]string `json:"response_format"`
	}{
		Model:          o.model,
		Messages:       []message{{"system", p.system}, {"user", p.user}},
		Temperature:    0,
		ResponseFormat: map[string]string{"type": "json_object"},
	})
	if err != nil {
		return answer{}, tr, fmt.Errorf("ai: encode request: %w", err)
	}
	if len(body) > o.maxRequest {
		return answer{}, tr, fmt.Errorf("%w: request of %d bytes", ErrTooLarge, len(body))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return answer{}, tr, fmt.Errorf("%w: build request", ErrProvider)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}
	tr.out = len(body)
	res, err := o.client.Do(req)
	if err != nil {
		return answer{}, tr, transportError(ctx, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, int64(o.maxResponse)+1))
	tr.in = len(raw)
	if err != nil {
		return answer{}, tr, transportError(ctx, err)
	}
	if len(raw) > o.maxResponse {
		return answer{}, tr, fmt.Errorf("%w: answer over %d bytes", ErrTooLarge, o.maxResponse)
	}
	// The body of an error may echo the request; only the status is kept.
	if res.StatusCode != http.StatusOK {
		return answer{}, tr, fmt.Errorf("%w: HTTP status %d", ErrProvider, res.StatusCode)
	}
	var env struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content *string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Choices) == 0 || env.Choices[0].Message.Content == nil {
		return answer{}, tr, fmt.Errorf("%w: not a chat completion", ErrInvalidAnswer)
	}
	return answer{content: *env.Choices[0].Message.Content, model: env.Model}, tr, nil
}

// transportError maps an error of the connection without its text, which
// may name the address.
func transportError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return ErrTimeout
	case errors.Is(err, ErrAddressRefused):
		return fmt.Errorf("%w: %w", ErrProvider, ErrAddressRefused)
	}
	return fmt.Errorf("%w: connection failed", ErrProvider)
}

// newClient returns the HTTP client of one call: own transport without a
// proxy from the environment, no redirects, and every address checked
// when the connection is made (control), so DNS rebinding does not help.
func (s *Service) newClient(privateOnly bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: control(privateOnly)}
	dial := dialer.DialContext
	if s.dialHook != nil {
		hook := s.dialHook
		dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			hook(network, addr)
			return dialer.DialContext(ctx, network, addr)
		}
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            dial,
			TLSHandshakeTimeout:    10 * time.Second,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 16 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// ErrAddressRefused means the address of the provider is not allowed: an
// address that is neither loopback nor private over plain http or with
// country local, or any link-local, multicast or unspecified address.
var ErrAddressRefused = errors.New("ai: address of the provider not allowed")

// allowedAddr reports whether a connection to a may be made; privateOnly
// allows only loopback and private addresses (RFC 1918, RFC 4193).
func allowedAddr(a netip.Addr, privateOnly bool) bool {
	a = a.Unmap()
	switch {
	case !a.IsValid(), a.IsUnspecified(), a.IsMulticast(), a.IsLinkLocalUnicast(), a.IsLinkLocalMulticast(), a.IsInterfaceLocalMulticast():
		return false
	case privateOnly:
		return a.IsLoopback() || a.IsPrivate()
	}
	return true
}

func control(privateOnly bool) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !allowedAddr(ap.Addr(), privateOnly) {
			return ErrAddressRefused
		}
		return nil
	}
}

// checkPlainHost checks the host of a plain http URL or of country local
// when it is set: an address must be loopback or private, a name must
// resolve only to such addresses. The dialer checks again on every
// connection (privateOnly).
func (s *Service) checkPlainHost(ctx context.Context, host string) error {
	if a, err := netip.ParseAddr(host); err == nil {
		if a.Zone() != "" || !allowedAddr(a, true) {
			return ErrAddressRefused
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := s.lookup(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		return ErrAddressRefused
	}
	for _, a := range addrs {
		if !allowedAddr(a, true) {
			return ErrAddressRefused
		}
	}
	return nil
}
