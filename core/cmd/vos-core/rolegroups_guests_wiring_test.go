package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/guests"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// A member who loses core.guests.invite through a write of groups or
// memberships loses its open guest links in the same transaction, not
// only when a link is redeemed; one who keeps the right directly keeps
// them.
func TestGuestLinksRevokedThroughGroups(t *testing.T) {
	e := newGroupEnv(t)
	e.role("gastgeber", access.GuestsInvite)
	manual := e.admin.want(e.admin.do("POST", groups.Prefix, map[string]any{"name": "Helfer", "kind": "manual"}), http.StatusCreated).str("id")
	for _, g := range []string{e.group, manual} {
		e.admin.want(e.admin.do("PUT", roles.Prefix+"/gastgeber/groups/"+g, nil), http.StatusNoContent)
	}
	e.admin.want(e.admin.do("PUT", club.Prefix, map[string]any{"guests_enabled": true}), http.StatusOK)

	// invite creates an open guest link of b, which must be allowed to.
	invite := func(b *browser) string {
		t.Helper()
		link := b.want(b.do("POST", guests.HelpersPrefix+"/invites", map[string]string{}), http.StatusCreated).str("link")
		_, token, _ := strings.Cut(link, "#")
		return token
	}
	// open peeks at the link from an address of its own, away from the
	// rate limit of the others.
	open := func(token string) bool {
		t.Helper()
		b := newBrowser(t, e.h)
		e.n++
		b.addr = 20 * e.n
		r := b.do("POST", auth.Prefix+"/guest-link/peek", map[string]string{"token": token})
		return r.status == http.StatusOK
	}
	revoked := func(memberID string) int {
		t.Helper()
		recs, err := e.c.audit.List(context.Background(), audit.Filter{Action: guests.ActionLinkRevoke, TargetID: memberID, Limit: audit.MaxLimit})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, r := range recs {
			if r.Details["reason"] != guests.ReasonRightRevoked || r.Actor != (audit.Actor{Type: audit.ActorUser, ID: e.adminID}) {
				t.Fatalf("entry %+v", r)
			}
			n++
		}
		return n
	}
	addTo := func(memberID string) {
		t.Helper()
		e.admin.want(e.admin.do("POST", groups.Prefix+"/"+manual+"/members", map[string]string{"member_id": memberID}), http.StatusNoContent)
	}
	removeFrom := func(memberID string) {
		t.Helper()
		e.admin.want(e.admin.do("DELETE", groups.Prefix+"/"+manual+"/members/"+memberID, nil), http.StatusNoContent)
	}

	t.Run("removed from a manual group", func(t *testing.T) {
		b, _, memberID := e.account("Mona")
		addTo(memberID)
		token := invite(b)
		removeFrom(memberID)
		if o, n := open(token), revoked(memberID); o || n != 1 {
			t.Fatalf("link open %v, %d revocations", o, n)
		}
	})

	t.Run("left the department of a rule group", func(t *testing.T) {
		b, _, memberID := e.account("Rudi")
		path := strings.Replace(departments.MemberPrefix, "{id}", memberID, 1)
		ms := e.admin.want(e.admin.do("POST", path, map[string]string{"department_id": e.dept, "started_on": "2020-01-01"}), http.StatusCreated).str("id")
		token := invite(b)
		e.admin.want(e.admin.do("PATCH", path+"/"+ms, map[string]string{"ended_on": day(-1)}), http.StatusOK)
		if o, n := open(token), revoked(memberID); o || n != 1 {
			t.Fatalf("link open %v, %d revocations", o, n)
		}
	})

	t.Run("keeps the right directly", func(t *testing.T) {
		b, _, memberID := e.account("Dora", "gastgeber")
		addTo(memberID)
		token := invite(b)
		removeFrom(memberID)
		if o, n := open(token), revoked(memberID); !o || n != 0 {
			t.Fatalf("link open %v, %d revocations", o, n)
		}
	})
}
