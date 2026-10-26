package vosauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Keys gives the ES256 public key for a kid, or nil if there is none.
type Keys interface {
	Key(ctx context.Context, kid string) *ecdsa.PublicKey
}

// KeySet holds the ES256 keys of a JWKS by kid. It is a fixed Keys.
type KeySet map[string]*ecdsa.PublicKey

// Key implements Keys.
func (s KeySet) Key(_ context.Context, kid string) *ecdsa.PublicKey { return s[kid] }

// ParseJWKS takes the EC P-256 signing keys out of a JWKS (RFC 7517) and
// skips all others. Two keys with the same kid make it fail, so the key
// for a kid is never a guess.
func ParseJWKS(data []byte) (KeySet, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, fmt.Errorf("vosauth: jwks: %w", err)
	}
	keys := KeySet{}
	for _, k := range set.Keys {
		if k.Kty != "EC" || k.Crv != "P-256" || k.Kid == "" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "ES256") {
			continue
		}
		x, errX := b64.DecodeString(k.X)
		y, errY := b64.DecodeString(k.Y)
		if errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
			return nil, fmt.Errorf("vosauth: jwks: key %q has invalid coordinates", k.Kid)
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, fmt.Errorf("vosauth: jwks: key %q: %w", k.Kid, err)
		}
		if _, dup := keys[k.Kid]; dup {
			return nil, fmt.Errorf("vosauth: jwks: kid %q appears twice", k.Kid)
		}
		keys[k.Kid] = pub
	}
	return keys, nil
}

// RefetchInterval is the shortest time between two loads of the JWKS.
const RefetchInterval = 60 * time.Second

// maxJWKS bounds the answer of the core.
const maxJWKS = 64 << 10

// Cache is the one JWKS of the core for call tokens and ID tokens. It
// loads the set when it meets an unknown kid, at most once per
// RefetchInterval, so forged kids cannot make it hammer the core. A load
// does not hold the lock: known kids are answered meanwhile, and callers
// with an unknown kid wait for the one load under way. It is safe for
// concurrent use.
type Cache struct {
	url    string
	client *http.Client
	now    func() time.Time
	log    func(err error)

	mu      sync.Mutex
	keys    KeySet
	fetched time.Time     // last attempt, successful or not
	loading chan struct{} // closed when the load under way ends; nil if none
}

// NewCache returns a Cache for the JWKS at url (<VOS_CORE_URL>/oidc/jwks).
// now and onError may be nil; onError gets every failed load.
func NewCache(url string, client *http.Client, now func() time.Time, onError func(error)) *Cache {
	if now == nil {
		now = time.Now
	}
	if onError == nil {
		onError = func(error) {}
	}
	return &Cache{url: url, client: client, now: now, log: onError}
}

// Key implements Keys.
func (c *Cache) Key(ctx context.Context, kid string) *ecdsa.PublicKey {
	c.mu.Lock()
	if k := c.keys[kid]; k != nil {
		c.mu.Unlock()
		return k
	}
	if done := c.loading; done != nil {
		c.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.keys[kid]
	}
	if !c.fetched.IsZero() && c.now().Sub(c.fetched) < RefetchInterval {
		c.mu.Unlock()
		return nil
	}
	c.fetched = c.now()
	done := make(chan struct{})
	c.loading = done
	c.mu.Unlock()

	// The load serves every waiting caller, so the first caller going
	// away must not cancel it; load bounds it in time.
	keys, err := c.load(context.WithoutCancel(ctx))

	c.mu.Lock()
	if err == nil {
		c.keys = keys
	}
	c.loading = nil
	close(done)
	k := c.keys[kid]
	c.mu.Unlock()
	if err != nil {
		c.log(err)
	}
	return k
}

func (c *Cache) load(ctx context.Context) (KeySet, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, fmt.Errorf("vosauth: jwks: %w", err)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("vosauth: jwks: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vosauth: jwks: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKS+1))
	if err != nil {
		return nil, fmt.Errorf("vosauth: jwks: %w", err)
	}
	if len(data) > maxJWKS {
		return nil, fmt.Errorf("vosauth: jwks: answer larger than %d bytes", maxJWKS)
	}
	return ParseJWKS(data)
}
