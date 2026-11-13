package coreupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Fetcher writes the body of the https URL u to w, at most limit bytes,
// and returns its SHA-256 in hex.
type Fetcher func(ctx context.Context, u string, w io.Writer, limit int64) (string, error)

// maxRedirects bounds the redirects of a download (Codeberg sends release
// files to its attachment store).
const maxRedirects = 5

// HTTPSFetcher fetches over https only, also after redirects, without a
// proxy from the environment and with time limits for connecting and the
// answer; the caller's context bounds the whole download. client nil
// means a client of its own; tests pass the one of an httptest server.
func HTTPSFetcher(client *http.Client) Fetcher {
	if client == nil {
		client = &http.Client{Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       30 * time.Second,
			ForceAttemptHTTP2:     true,
		}}
	} else {
		c := *client
		client = &c
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return errors.New("redirect to a URL that is not https")
		}
		return nil
	}
	return func(ctx context.Context, u string, w io.Writer, limit int64) (string, error) {
		pu, err := url.Parse(u)
		if err != nil || pu.Scheme != "https" || pu.Host == "" || pu.User != nil {
			return "", errors.New("not an https:// URL")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if resp.ContentLength > limit {
			return "", fmt.Errorf("larger than %d bytes", limit)
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(resp.Body, limit+1))
		if err != nil {
			return "", err
		}
		if n > limit {
			return "", fmt.Errorf("larger than %d bytes", limit)
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	}
}
