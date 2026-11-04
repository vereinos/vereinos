package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/club"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/ropa"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// The record of processing activities through the real core: it holds
// the club name, the core records and a module without upstream as not
// reachable, and nothing from the tables of members and accounts.
func TestRecordsWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	var logs bytes.Buffer
	c := newTestCore(t, st, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatal("no setup code logged")
	}
	if _, err := oidc.SetClient(ctx, st, c.audit, cliActor, moduleManifest("imkerei"), []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t, h)
	b.want(b.do("GET", ropa.Prefix, nil), http.StatusUnauthorized)
	b.want(b.do("GET", ropa.Prefix+"/download?format=md", nil), http.StatusUnauthorized)
	admin := b.setup(m[1])
	by := audit.Actor{Type: audit.ActorUser, ID: admin}

	if _, err := c.club.Update(ctx, by, club.Club{Name: "Imkerverein Musterstadt", Color: "#6750a4"}); err != nil {
		t.Fatal(err)
	}
	const given, family, display = "Quirinella", "Zwetschgenbaum", "Kassiererin Xylophon"
	if _, err := c.members.Create(ctx, by, members.NewMember{GivenName: given, FamilyName: family, JoinedOn: "2020-02-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES ('00000000-0000-4000-8000-0000000000aa', ?, '2026-10-01T08:00:00Z')`, display); err != nil {
		t.Fatal(err)
	}

	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return rec
	}
	view := get(ropa.Prefix + "?lang=de").Body.String()
	md := get(ropa.Prefix + "/download?format=md&lang=de").Body.String()
	for name, out := range map[string]string{"register": view, "markdown": md} {
		if !strings.Contains(out, "Imkerverein Musterstadt") || !strings.Contains(out, "member_directory") || !strings.Contains(out, "imkerei") {
			t.Errorf("%s misses club, core records or module:\n%s", name, out)
		}
		for _, personal := range []string{given, family, display, admin} {
			if strings.Contains(out, personal) {
				t.Errorf("%s holds %q", name, personal)
			}
		}
	}
	var reg ropa.Register
	if err := json.Unmarshal([]byte(view), &reg); err != nil || len(reg.Modules) != 1 || reg.Modules[0].ID != "imkerei" || reg.Modules[0].Status != ropa.StatusUnreachable {
		t.Errorf("module without upstream not unreachable: %v %s", err, view)
	}
	recs, err := c.audit.List(ctx, audit.Filter{Action: ropa.ActionDownload})
	if err != nil || len(recs) != 1 || recs[0].Actor.ID != admin || recs[0].Details["format"] != "md" {
		t.Fatalf("audit: %v %+v", err, recs)
	}
}
