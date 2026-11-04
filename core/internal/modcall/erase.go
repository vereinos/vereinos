package modcall

import (
	"context"
	"net/http"
	"net/url"
)

const (
	// ErasePath is the erasure endpoint of a module.
	ErasePath = "/vos/erase"
	// MaxEraseBody is the largest answer to POST /vos/erase.
	MaxEraseBody = 64 << 10
)

// Erase calls POST /vos/erase?subject=… of module at upstream, without a
// body. The subject is personal data: it is only in the request target,
// which never reaches a log or an error.
func (c *Client) Erase(ctx context.Context, module, upstream, subject string) (*Response, error) {
	return c.Do(ctx, Request{
		Module: module, Upstream: upstream, Method: http.MethodPost,
		Target: ErasePath + "?subject=" + url.QueryEscape(subject), MaxBody: MaxEraseBody,
	})
}
