package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/config"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// Whether the page of a new module is ready, through the real handler,
// roles, ingress and certificate store: only for core.modules.manage,
// never for a module token, and only tls and state.
func TestModuleAddressWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, surfaceManifest(), []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	label, err := ingress.Set(ctx, st, log, cliActor, "imkerei", "http://imkerei:3000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	path := modules.Prefix + "/imkerei/address"

	r := admin.want(admin.do("GET", path, nil), http.StatusOK)
	if len(r.body) != 2 || r.str("tls") != config.TLSOff || r.str("state") != modules.AddressReady {
		t.Fatalf("tls off: %v", r.body)
	}
	admin.want(admin.do("GET", modules.Prefix+"/kasse/address", nil), http.StatusNotFound)

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", path, nil), http.StatusUnauthorized)
	token := moduleAccessToken(t, h, admin, secret)
	if r := anon.do("GET", path, nil, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }); r.status != http.StatusUnauthorized {
		t.Fatalf("module token: %d %v", r.status, r.body)
	}
	viewer, viewerID, _ := invited(t, h, admin, "Klaus")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "technik", "Technik", []access.Right{access.SystemRead}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, viewerID, "technik"); err != nil {
		t.Fatal(err)
	}
	viewer.want(viewer.do("GET", path, nil), http.StatusForbidden)

	// With tls "acme" the address waits until the certificate is stored.
	// The whole handler would need a certificate manager; the modules API
	// alone does not.
	c.tlsMode = config.TLSACME
	if admin.h, err = newModulesAPI(c, roles.NewAuthorizer(c.auth, c.roles)); err != nil {
		t.Fatal(err)
	}
	host := label + ".localhost"
	for _, step := range []struct {
		sql   string
		state string
	}{
		{"", modules.AddressWaiting},
		{`INSERT INTO tls_hosts (host, state, next_attempt) VALUES ('` + host + `', 'pending', '2026-12-18T10:00:00Z')`, modules.AddressWaiting},
		{`UPDATE tls_hosts SET state = 'paused', reason = 'dns', next_attempt = NULL`, modules.AddressPaused},
		{`INSERT INTO tls_certs (host, chain_pem, key_enc, not_after, issued_at) VALUES ('` + host + `', '', X'00', '2099-01-01T00:00:00Z', '2026-12-18T10:00:00Z')`, modules.AddressReady},
	} {
		if step.sql != "" {
			if _, err := c.st.DB().Exec(step.sql); err != nil {
				t.Fatal(err)
			}
		}
		r := admin.want(admin.do("GET", path, nil), http.StatusOK)
		if len(r.body) != 2 || r.str("tls") != config.TLSACME || r.str("state") != step.state {
			t.Fatalf("after %q: %v", step.sql, r.body)
		}
	}
}
