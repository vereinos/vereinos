package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// The club API through the real handler and roles (issue #10): name and
// colour are public; writing and the wizard need core.club.write, which
// the first account has as admin and an invited account without a role
// does not.
func TestClubThroughHandler(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	anon := newBrowser(t, h)
	if r := anon.want(anon.do("GET", club.Prefix, nil), http.StatusOK); r.body["name"] != "" || r.body["color"] != nil {
		t.Fatalf("GET club = %v", r.body)
	}
	anon.want(anon.do("PUT", club.Prefix, map[string]any{"name": "TSV", "color": nil}), http.StatusUnauthorized)
	anon.want(anon.do("GET", club.Prefix+"/wizard", nil), http.StatusUnauthorized)
	anon.want(anon.do("PUT", club.Prefix+"/wizard", map[string]any{"state": "done", "step": 2}), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	if r := admin.want(admin.do("GET", club.Prefix+"/wizard", nil), http.StatusOK); r.body["state"] != "open" || r.body["step"] != 0.0 {
		t.Fatalf("GET wizard = %v", r.body)
	}
	admin.want(admin.do("PUT", club.Prefix, map[string]any{"name": "TSV Musterstadt", "color": "#AA3355"}), http.StatusOK)
	if r := anon.want(anon.do("GET", club.Prefix, nil), http.StatusOK); r.body["name"] != "TSV Musterstadt" || r.body["color"] != "#aa3355" {
		t.Fatalf("GET club after PUT = %v", r.body)
	}
	recs, err := c.audit.List(ctx, audit.Filter{Action: club.ActionUpdate})
	if err != nil || len(recs) != 1 || recs[0].Actor.ID != adminID {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	admin.want(admin.do("PUT", club.Prefix+"/wizard", map[string]any{"state": "done", "step": 2}), http.StatusOK)

	member, _, _ := invited(t, h, admin, "Klaus")
	member.want(member.do("PUT", club.Prefix, map[string]any{"name": "Anders", "color": nil}), http.StatusForbidden)
	member.want(member.do("GET", club.Prefix+"/wizard", nil), http.StatusForbidden)
	member.want(member.do("PUT", club.Prefix+"/wizard", map[string]any{"state": "open", "step": 0}), http.StatusForbidden)
	if got, _ := c.club.Get(ctx); got.Name != "TSV Musterstadt" {
		t.Fatalf("club after forbidden PUT = %+v", got)
	}
}
