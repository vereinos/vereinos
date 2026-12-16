package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/addressdir"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Through the real core: the back channel answers addresses only with
// permission and consent and writes module.addresses_read; the main
// handler does not know the path.
func TestAddressDirWiring(t *testing.T) {
	overBoth(t, testAddressDirWiring)
}

func testAddressDirWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	db := f.c.st.DB()
	m := moduleManifest("imkerei")
	m.Permissions = append(m.Permissions, manifest.RegisterRead, manifest.RegisterAddress)
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	const member = "00000000-0000-4000-8000-0000000000b1"
	for _, q := range []string{
		`UPDATE member_field_config SET fields = 'city,country,postal_code,street' WHERE id = 1`,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at, street, postal_code, city, country)
			VALUES ('` + member + `', 'Erika', 'Quaxel', '2020-01-01', '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z', 'Hauptstr. 1', '09111', 'Chemnitz', 'DE')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	body := `{"members":["` + f.c.oidc.MemberPseudonym("imkerei", member) + `"]}`
	post := func() backReply {
		return f.over("imkerei", "POST", addressdir.Path, strings.NewReader(body), basic("imkerei", secret), header("Content-Type", "application/json"))
	}
	if r := post(); r.status != http.StatusForbidden || !strings.Contains(r.body, `"rights":["core.register.address"]`) {
		t.Fatalf("without consent: %d %s", r.status, r.body)
	}
	if _, err := db.Exec(`INSERT INTO module_address_consents (module_id, granted_at, granted_by) VALUES ('imkerei', '2026-11-24T08:00:00Z', 'acc-1')`); err != nil {
		t.Fatal(err)
	}
	r := post()
	var a struct {
		Addresses []struct {
			Status  string
			Address struct{ City string }
		}
	}
	if err := json.Unmarshal([]byte(r.body), &a); r.status != http.StatusOK || err != nil || len(a.Addresses) != 1 || a.Addresses[0].Address.City != "Chemnitz" {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	recs, err := f.c.audit.List(ctx, audit.Filter{Action: addressdir.ActionRead})
	if err != nil || len(recs) != 1 || recs[0].Details["delivered"] != "1" {
		t.Fatalf("audit %+v %v", recs, err)
	}
	if r := f.over("imkerei", "GET", addressdir.Path, nil, basic("imkerei", secret)); r.status != http.StatusMethodNotAllowed || r.header.Get("Allow") != "POST" {
		t.Errorf("GET: %d %v", r.status, r.header)
	}
	if r := f.main("POST", addressdir.Path, strings.NewReader(body), basic("imkerei", secret), header("Content-Type", "application/json")); r.status != http.StatusNotFound || strings.Contains(r.body, "Chemnitz") {
		t.Errorf("main handler: %d %s", r.status, r.body)
	}
}
