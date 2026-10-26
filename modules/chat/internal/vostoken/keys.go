package vostoken

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	// RefreshInterval is the shortest time between two loads of the JWKS
	// for an unknown kid (sdk/pflicht-endpunkte.md, step 2).
	RefreshInterval = 60 * time.Second
	// failRetry is the pause after a failed load: the core may just be
	// starting, and a minute without any key would be long.
	failRetry    = 5 * time.Second
	fetchTimeout = 5 * time.Second
	maxDocument  = 64 << 10
)

var (
	errUnknownKid = errors.New("unknown kid")
	errNoIssuer   = errors.New("issuer unknown")
)

// Keys hands out the keys of the core's JWKS, loaded over the back channel
// (<VOS_CORE_URL>/oidc/jwks) and cached. An unknown kid loads the JWKS
// again, at most once per RefreshInterval. Without a configured issuer
// (sign-in not set up) it takes the issuer from the discovery document of
// the back channel, which is as trustworthy as the JWKS it serves.
type Keys struct {
	client  *http.Client
	coreURL string
	now     func() time.Time

	mu         sync.Mutex
	keys       KeySet
	next       time.Time // earliest next load of the JWKS
	issuer     string
	issuerNext time.Time
	fetches    int
}

// NewKeys returns the key source for the core at coreURL. issuer may be
// empty; coreURL may be empty, then every lookup fails.
func NewKeys(client *http.Client, coreURL, issuer string, now func() time.Time) *Keys {
	if client == nil {
		client = &http.Client{Timeout: fetchTimeout}
	}
	if now == nil {
		now = time.Now
	}
	return &Keys{client: client, coreURL: coreURL, issuer: issuer, now: now}
}

// Fetches returns how often the JWKS was requested, for tests.
func (k *Keys) Fetches() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.fetches
}

// Key returns the key for kid.
func (k *Keys) Key(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if pub := k.keys[kid]; pub != nil {
		return pub, nil
	}
	now := k.now()
	if now.Before(k.next) || k.coreURL == "" {
		return nil, errUnknownKid
	}
	k.fetches++
	raw, err := k.get(ctx, "/oidc/jwks")
	if err == nil {
		var keys KeySet
		if keys, err = ParseJWKS(raw); err == nil {
			k.keys = keys
			k.next = now.Add(RefreshInterval)
			if pub := keys[kid]; pub != nil {
				return pub, nil
			}
			return nil, errUnknownKid
		}
	}
	k.next = now.Add(failRetry)
	return nil, err
}

// Issuer returns the issuer tokens must carry.
func (k *Keys) Issuer(ctx context.Context) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.issuer != "" {
		return k.issuer, nil
	}
	now := k.now()
	if now.Before(k.issuerNext) || k.coreURL == "" {
		return "", errNoIssuer
	}
	raw, err := k.get(ctx, "/.well-known/openid-configuration")
	if err == nil {
		var doc struct {
			Issuer string `json:"issuer"`
		}
		if err = json.Unmarshal(raw, &doc); err == nil && doc.Issuer != "" {
			k.issuer = doc.Issuer
			return k.issuer, nil
		}
	}
	k.issuerNext = now.Add(failRetry)
	return "", errNoIssuer
}

func (k *Keys) get(ctx context.Context, path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.coreURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("vostoken: %s: %w", path, err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("vostoken: %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vostoken: %s: status %d", path, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDocument+1))
	if err != nil {
		return nil, fmt.Errorf("vostoken: %s: %w", path, err)
	}
	if len(raw) > maxDocument {
		return nil, fmt.Errorf("vostoken: %s: document too large", path)
	}
	return raw, nil
}
