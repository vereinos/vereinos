package main

import (
	"context"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Only registered modules with provides.setup have a wizard; the upstream
// comes from the ingress, and removing the module drops its entry.
func TestSetupModulesWiring(t *testing.T) {
	ctx := context.Background()
	c, _, _ := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.setup.Close)
	if mods, err := setupModules(ctx, c.st); err != nil || len(mods) != 0 {
		t.Fatalf("no module: %v, %v", mods, err)
	}
	m := surfaceManifest()
	if _, err := oidc.SetClient(ctx, c.st, c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if mods, err := setupModules(ctx, c.st); err != nil || len(mods) != 0 {
		t.Fatalf("module without setup: %v, %v", mods, err)
	}
	m.Provides.Setup = &manifest.Setup{Path: "/einrichten", Right: "imkerei.staende.lesen"}
	if _, err := oidc.SetClient(ctx, c.st, c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := ingress.Set(ctx, c.st, c.audit, cliActor, "imkerei", "http://127.0.0.1:9", time.Now()); err != nil {
		t.Fatal(err)
	}
	mods, err := setupModules(ctx, c.st)
	if err != nil || len(mods) != 1 || mods[0].ID != "imkerei" || mods[0].Upstream != "http://127.0.0.1:9" ||
		mods[0].Setup.Path != "/einrichten" || mods[0].Name["en"] != "Beekeeping" {
		t.Fatalf("module with setup: %+v, %v", mods, err)
	}
	// Nobody answers at port 9: the state stays unknown.
	c.setup.Refresh("imkerei")
	c.setup.Wait()
	if st := c.setup.Status("imkerei"); st.State != "unknown" || st.At.IsZero() {
		t.Fatalf("status = %+v", st)
	}
}
