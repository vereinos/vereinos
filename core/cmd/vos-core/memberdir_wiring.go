package main

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/memberdir"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// newMemberDir returns the member directory for modules
// (GET /api/v1/module/members). It belongs on the back channel only
// (newBackHandler), never on the main handler. A nil core is a
// programming error and panics, as newTiles does.
func newMemberDir(c *core) http.Handler {
	if c == nil {
		panic("memberdir: core is required")
	}
	h, err := memberdir.New(memberdir.Options{Store: c.st, Clients: c.oidc})
	if err != nil {
		panic(fmt.Sprintf("memberdir: %v", err))
	}
	return h
}

// The OIDC provider authenticates modules and computes their subjects.
var _ memberdir.Clients = (*oidc.Provider)(nil)
