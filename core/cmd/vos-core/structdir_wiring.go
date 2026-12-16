package main

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/structdir"
)

// newStructDir returns the club structure for modules (departments,
// memberships, register under /api/v1/module/). It belongs on the back
// channel only (newBackHandler), never on the main handler. A nil core is
// a programming error and panics, as newMemberDir does.
func newStructDir(c *core) http.Handler {
	if c == nil {
		panic("structdir: core is required")
	}
	h, err := structdir.New(structdir.Options{Store: c.st, Clients: c.oidc})
	if err != nil {
		panic(fmt.Sprintf("structdir: %v", err))
	}
	return h
}

// The OIDC provider authenticates modules and computes subjects and
// member pseudonyms.
var _ structdir.Clients = (*oidc.Provider)(nil)
