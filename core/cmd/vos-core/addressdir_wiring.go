package main

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/addressdir"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// newAddressDir returns the postal addresses of single members for
// modules (POST /api/v1/module/addresses). It serves modules over the back
// channel only (newBackHandler); the main handler mounts it so that a
// POST over the public address gets its 404 rather than the 405 of the
// UI. A nil core is a programming error and panics, as newStructDir does.
func newAddressDir(c *core) http.Handler {
	if c == nil {
		panic("addressdir: core is required")
	}
	h, err := addressdir.New(addressdir.Options{Store: c.st, Clients: c.oidc, Audit: c.audit})
	if err != nil {
		panic(fmt.Sprintf("addressdir: %v", err))
	}
	return h
}

// The OIDC provider authenticates modules and computes member pseudonyms.
var _ addressdir.Clients = (*oidc.Provider)(nil)
