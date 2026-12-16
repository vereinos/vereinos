package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// A module installed before the label rules of the role editor may have a
// name the core refuses now. Start and reload of the core go on: the role
// editor shows the module ID and the right IDs, with a warning that names
// no content. Installing the same manifest is refused.
func TestStoredManifestWithRefusedNames(t *testing.T) {
	ctx := context.Background()
	for name, mutate := range map[string]func(m map[string]any){
		"bidi name": func(m map[string]any) { m["name"] = map[string]string{"en": "Verein‮ (Kern)"} },
		"long name": func(m map[string]any) {
			m["name"] = map[string]string{"de": strings.Repeat("ä", 65), "en": strings.Repeat("a", 65)}
		},
		"long right name": func(m map[string]any) {
			m["provides"].(map[string]any)["right_names"] = map[string]any{
				"imkerei.staende.lesen": map[string]string{"de": strings.Repeat("ä", 65), "en": "View apiaries"},
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			st := storetest.New(t)
			log, err := audit.New(st, audit.Options{Key: testKey})
			if err != nil {
				t.Fatal(err)
			}
			good := imkereiManifest()
			if _, err := oidc.SetClient(ctx, st, log, cliActor, good, []string{wiredRedirect}, time.Now()); err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(good)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			mutate(doc)
			if raw, err = json.Marshal(doc); err != nil {
				t.Fatal(err)
			}
			// As stored by an older core, which did not check these names.
			if _, err := st.DB().Exec(`UPDATE oidc_clients SET manifest = ? WHERE id = 'imkerei'`, string(raw)); err != nil {
				t.Fatal(err)
			}

			var logs bytes.Buffer
			c := newTestCore(t, st, &logs)
			wantFallback := func(when string) {
				t.Helper()
				groups := c.roles.Catalog().Groups()
				if len(groups) != 2 || groups[1].Module != "imkerei" || len(groups[1].Rights) != 2 {
					t.Fatalf("%s: groups = %+v, want core and imkerei with both rights", when, groups)
				}
				g := groups[1]
				if name == "long right name" {
					if g.Name["en"] != "Beekeeping" {
						t.Fatalf("%s: module name = %v", when, g.Name)
					}
				} else if g.Name != nil {
					t.Fatalf("%s: module name = %v, want none (the editor shows the ID)", when, g.Name)
				}
				for _, r := range g.Rights {
					if r.Name != nil {
						t.Fatalf("%s: right %s has the name %v", when, r.ID, r.Name)
					}
				}
			}
			wantFallback("start")
			if !strings.Contains(logs.String(), "client=imkerei") || !strings.Contains(logs.String(), "breaks rules the core added later") {
				t.Fatalf("no warning:\n%s", logs.String())
			}
			if strings.Contains(logs.String(), "Kern") || strings.Contains(logs.String(), "aaaa") || strings.Contains(logs.String(), "ää") {
				t.Fatalf("the warning names the content:\n%s", logs.String())
			}

			if err := c.reloadModules(ctx); err != nil {
				t.Fatalf("reload: %v", err)
			}
			wantFallback("reload")

			// Install and update check every rule.
			if _, err := manifest.Parse(raw); err == nil {
				t.Fatal("manifest.Parse accepted the names")
			}
			var bad manifest.Manifest
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			if _, err := oidc.SetClient(ctx, st, log, cliActor, &bad, []string{wiredRedirect}, time.Now()); err == nil {
				t.Fatal("SetClient accepted the names")
			}
		})
	}
}
