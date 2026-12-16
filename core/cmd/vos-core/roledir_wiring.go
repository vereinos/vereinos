package main

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roledir"
)

// newRoleDir returns the role directory for modules
// (GET /api/v1/module/roles). It belongs on the back channel only
// (newBackHandler), never on the main handler. A nil core is a
// programming error and panics, as newMemberDir does.
func newRoleDir(c *core) http.Handler {
	if c == nil {
		panic("roledir: core is required")
	}
	h, err := roledir.New(roledir.Options{Store: c.st, Clients: c.oidc, Groups: c.roles})
	if err != nil {
		panic(fmt.Sprintf("roledir: %v", err))
	}
	return h
}

// The OIDC provider authenticates modules and computes their subjects.
var _ roledir.Clients = (*oidc.Provider)(nil)
