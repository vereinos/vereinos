package vosauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// maxDiscovery bounds the discovery document of the core.
const maxDiscovery = 64 << 10

// errNoIssuer is the answer while the issuer is not known.
var errNoIssuer = errors.New("vosauth: issuer unknown")

// IssuerOptions tune an Issuer. The zero value of each field is a default.
type IssuerOptions struct {
	// Now is the clock; nil: time.Now.
	Now func() time.Time
	// Static is the configured issuer; if set, it is the answer and the
	// discovery document is never loaded.
	Static string
	// RetryAfterError is the shortest time between a failed load and the
	// next one; 0: RefetchInterval.
	RetryAfterError time.Duration
	// Timeout bounds one load; 0: 10 seconds.
	Timeout time.Duration
}

// Issuer is the issuer that tokens of the core must carry. Without a
// configured one it reads issuer from the discovery document of the back
// channel (<VOS_CORE_URL>/.well-known/openid-configuration), which is as
// trustworthy as the JWKS that channel serves. The first success holds for
// good. It is safe for concurrent use; callers wait for a load under way.
type Issuer struct {
	url     string
	client  *http.Client
	now     func() time.Time
	retry   time.Duration
	timeout time.Duration

	mu     sync.Mutex
	issuer string
	next   time.Time // earliest next load after a failed one
}

// NewIssuer returns the Issuer for the discovery document at discoveryURL.
// client nil: one limited to the timeout of a load.
func NewIssuer(discoveryURL string, client *http.Client, o IssuerOptions) *Issuer {
	i := &Issuer{url: discoveryURL, client: client, now: o.Now, retry: o.RetryAfterError, timeout: o.Timeout, issuer: o.Static}
	if i.now == nil {
		i.now = time.Now
	}
	if i.retry <= 0 {
		i.retry = RefetchInterval
	}
	if i.timeout <= 0 {
		i.timeout = loadTimeout
	}
	if i.client == nil {
		i.client = &http.Client{Timeout: i.timeout}
	}
	return i
}

// Get returns the issuer, or an error while it is not known.
func (i *Issuer) Get(ctx context.Context) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.issuer != "" {
		return i.issuer, nil
	}
	now := i.now()
	if now.Before(i.next) || i.url == "" {
		return "", errNoIssuer
	}
	iss, err := i.load(ctx)
	if err != nil {
		i.next = now.Add(i.retry)
		return "", err
	}
	i.issuer = iss
	return iss, nil
}

func (i *Issuer) load(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, i.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.url, nil)
	if err != nil {
		return "", fmt.Errorf("vosauth: discovery: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := i.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("vosauth: discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("vosauth: discovery: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDiscovery+1))
	if err != nil {
		return "", fmt.Errorf("vosauth: discovery: %w", err)
	}
	if len(data) > maxDiscovery {
		return "", fmt.Errorf("vosauth: discovery: answer larger than %d bytes", maxDiscovery)
	}
	var doc struct {
		Issuer string `json:"issuer"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("vosauth: discovery: %w", err)
	}
	if doc.Issuer == "" {
		return "", errors.New("vosauth: discovery: no issuer")
	}
	return doc.Issuer, nil
}
