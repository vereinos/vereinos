package main

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/helperdir"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// newHelperDir returns the helper directory for modules
// (GET /api/v1/module/helpers). It belongs on the back channel only
// (newBackHandler), never on the main handler. A nil core is a
// programming error and panics, as newMemberDir does.
func newHelperDir(c *core) http.Handler {
	if c == nil {
		panic("helperdir: core is required")
	}
	h, err := helperdir.New(helperdir.Options{Store: c.st, Clients: c.oidc, Rights: c.roles})
	if err != nil {
		panic(fmt.Sprintf("helperdir: %v", err))
	}
	return h
}

// The OIDC provider authenticates modules and computes their subjects;
// the role service tells the rights of the hosts.
var (
	_ helperdir.Clients = (*oidc.Provider)(nil)
	_ helperdir.Rights  = (*roles.Service)(nil)
)
