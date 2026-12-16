package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/setupdomain"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// The setup step "Domain" through the real handler and roles: it needs
// core.system.read, which admin has and a role with core.club.write only
// does not. The admin's check is not run here: with tls "off" it would
// ask the real resolver (tests do not touch the network; the handler
// tests use a fake resolver).
func TestSetupDomainThroughHandler(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	anon := newBrowser(t, h)
	anon.want(anon.do("GET", setupdomain.Prefix, nil), http.StatusUnauthorized)
	anon.want(anon.do("POST", setupdomain.Prefix+"/check", map[string]any{}), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	r := admin.want(admin.do("GET", setupdomain.Prefix, nil), http.StatusOK)
	if r.body["host"] != "localhost" || r.body["tls"] != "off" || r.body["host_is_ip"] != false {
		t.Fatalf("GET = %v", r.body)
	}

	member, accountID, _ := invited(t, h, admin, "Klaus")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "vorstand", "Vorstand", []access.Right{access.ClubWrite}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, accountID, "vorstand"); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.roles.HasRight(ctx, accountID, access.ClubWrite); err != nil || !ok {
		t.Fatalf("member lacks core.club.write: %v, %v", ok, err)
	}
	member.want(member.do("GET", setupdomain.Prefix, nil), http.StatusForbidden)
	member.want(member.do("POST", setupdomain.Prefix+"/check", map[string]any{}), http.StatusForbidden)
}
