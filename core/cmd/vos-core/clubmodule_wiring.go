package main

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// newClubModule returns the name of the club for modules
// (GET /api/v1/module/club). It belongs on the back channel only
// (newBackHandler), never on the main handler. A nil core is a
// programming error and panics, as newRoleDir does.
func newClubModule(c *core) http.Handler {
	if c == nil {
		panic("club module: core is required")
	}
	h, err := club.NewModuleHandler(c.club, c.oidc, nil)
	if err != nil {
		panic(fmt.Sprintf("club module: %v", err))
	}
	return h
}

// The OIDC provider authenticates modules.
var _ club.Clients = (*oidc.Provider)(nil)
