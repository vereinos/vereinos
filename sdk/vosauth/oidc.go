package vosauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// maxTokenResponse bounds the answer of the token endpoint.
	maxTokenResponse = 64 << 10
	// tokenTimeout bounds the call of the token endpoint.
	tokenTimeout = 10 * time.Second
)

// NewSecret returns 32 bytes of randomness in base64url without padding,
// for state, nonce, PKCE verifier or a session ID.
func NewSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

// AuthRequest is what a module puts into the authorization request.
type AuthRequest struct {
	ClientID    string
	RedirectURI string
	State       string
	Nonce       string
	// Verifier is the PKCE code verifier; only its S256 challenge leaves.
	Verifier string
	// Prompt is sent only if not empty, e.g. "none" for a silent sign-in.
	Prompt string
}

// AuthorizeURL returns the URL that sends the browser to
// authorizeEndpoint: response_type code, scope openid and PKCE with S256.
func AuthorizeURL(authorizeEndpoint string, a AuthRequest) string {
	sum := sha256.Sum256([]byte(a.Verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {a.ClientID},
		"redirect_uri":          {a.RedirectURI},
		"scope":                 {"openid"},
		"state":                 {a.State},
		"nonce":                 {a.Nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	if a.Prompt != "" {
		q.Set("prompt", a.Prompt)
	}
	return authorizeEndpoint + "?" + q.Encode()
}

// ClientCredentials are the client ID and secret of a module at the core.
type ClientCredentials struct {
	ID     string
	Secret string
}

// ExchangeCode redeems code at tokenEndpoint and returns the ID token.
// client must have time limits; the call takes at most 10 seconds anyway.
// Its errors carry status codes and fixed texts only, never code,
// verifier, secret or token.
func ExchangeCode(ctx context.Context, client *http.Client, tokenEndpoint string, c ClientCredentials, code, redirectURI, verifier string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, tokenTimeout)
	defer cancel()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("build request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	// client_secret_basic form-encodes both parts (RFC 6749 §2.3.1).
	req.SetBasicAuth(url.QueryEscape(c.ID), url.QueryEscape(c.Secret))
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("call: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponse+1))
	if err != nil {
		return "", errors.New("read answer")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	if len(body) > maxTokenResponse {
		return "", errors.New("answer too large")
	}
	var tr struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tr); err != nil || tr.IDToken == "" {
		return "", errors.New("answer has no id_token")
	}
	return tr.IDToken, nil
}
