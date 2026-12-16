package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/ledgerfwd"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// The sources of booking suggestions through the real core: the back
// channel lists the modules with provides.ledger of their stored
// manifest to a module with core.ledger.read, the main handler does not
// mount it.
func TestLedgerFwdWiring(t *testing.T) {
	overBoth(t, testLedgerFwdWiring)
}

func testLedgerFwdWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	reader := moduleManifest("imkerei")
	reader.Permissions = append(reader.Permissions, manifest.LedgerRead)
	source := moduleManifest("kasse")
	personal := true
	source.Provides.Ledger = &manifest.Ledger{Kinds: []manifest.LedgerKind{
		{Kind: "fees.return", Name: map[string]string{"de": "Rücklastschrift", "en": "Returned debit"}, Personal: &personal},
	}}
	for _, m := range []*manifest.Manifest{reader, source} {
		secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf(m.ID)}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		f.secrets[m.ID] = secret
	}
	if err := f.c.reloadModules(ctx); err != nil {
		t.Fatal(err)
	}

	r := f.over("imkerei", "GET", ledgerfwd.Path, nil, basic("imkerei", f.secrets["imkerei"]))
	if r.status != http.StatusOK {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	if err := vosconform.Validate(vosconform.LedgerSources, []byte(r.body)); err != nil {
		t.Fatalf("sources: %v\n%s", err, r.body)
	}
	if !strings.Contains(r.body, `"module":"kasse"`) || !strings.Contains(r.body, `"personal":true`) || strings.Contains(r.body, `"module":"imkerei"`) {
		t.Fatalf("sources %s", r.body)
	}
	if r := f.over("kasse", "GET", ledgerfwd.Path, nil, basic("kasse", f.secrets["kasse"])); r.status != http.StatusForbidden {
		t.Errorf("kasse without the permission: %d %s", r.status, r.body)
	}
	if r := f.over("imkerei", "GET", ledgerfwd.Path+"/chat", nil, basic("imkerei", f.secrets["imkerei"])); r.status != http.StatusNotFound {
		t.Errorf("unknown source: %d %s", r.status, r.body)
	}
	for name, mods := range map[string][]func(*http.Request){
		"module credentials": {basic("imkerei", f.secrets["imkerei"])},
		"admin session":      {f.withSession()},
	} {
		if r := f.main("GET", ledgerfwd.Path, nil, mods...); r.status != http.StatusNotFound || strings.Contains(r.body, "kasse") {
			t.Errorf("main handler with %s: %d %s", name, r.status, r.body)
		}
	}
}
