package modcall

import (
	"context"
	"net/http"
)

const (
	// ErasePath is the erasure endpoint of a module.
	ErasePath = "/vos/erase"
	// MaxEraseBody is the largest answer to POST /vos/erase.
	MaxEraseBody = 64 << 10
)

// Erase calls POST /vos/erase?subject=… of module at upstream, without a
// body, with subject_kind=member for a member (EraseTarget). The subject
// is personal data: it is only in the request target, which never reaches
// a log or an error.
func (c *Client) Erase(ctx context.Context, module, upstream, subject, kind string) (*Response, error) {
	return c.Do(ctx, Request{
		Module: module, Upstream: upstream, Method: http.MethodPost,
		Target: EraseTarget(subject, kind), MaxBody: MaxEraseBody,
	})
}

// EraseTarget returns the request target of POST /vos/erase for subject
// of kind.
func EraseTarget(subject, kind string) string {
	return ErasePath + subjectQuery(subject, kind)
}
