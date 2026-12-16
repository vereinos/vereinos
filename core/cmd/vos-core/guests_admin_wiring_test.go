package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/dataexport"
	"github.com/vereinos/vereinos/core/internal/guests"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// guestAccountID returns the ID of the only guest account.
func (e *guestEnv) guestAccountID(t *testing.T) string {
	t.Helper()
	r := e.admin.want(e.admin.do("GET", auth.AccountsPrefix, nil), http.StatusOK)
	for _, a := range r.body["accounts"].([]any) {
		if m := a.(map[string]any); m["kind"] == "guest" {
			return m["id"].(string)
		}
	}
	t.Fatal("no guest account")
	return ""
}

// The report of a guest's account through the real wiring: the guest
// itself never reaches the routes (Acceptance 5), the administration
// starts it, also once the guest is locked without host.
func TestGuestAccountReport(t *testing.T) {
	e := newGuestEnv(t)
	guestID := e.guestAccountID(t)
	path := dataexport.Prefix + "/accounts/" + guestID
	for _, c := range []struct{ method, path string }{
		{"POST", path}, {"GET", path}, {"DELETE", path}, {"GET", path + "/download"}, {"GET", path + "/download/check"},
	} {
		if r := e.guest.do(c.method, c.path, nil); r.status != http.StatusUnauthorized && r.status != http.StatusForbidden {
			t.Errorf("guest %s %s = %d %v", c.method, c.path, r.status, r.body)
		}
	}
	if e.guest.cookie == nil {
		t.Fatal("the guest's session ended")
	}
	e.admin.want(e.admin.do("GET", dataexport.Prefix+"/accounts/00000000-0000-4000-8000-000000000001", nil), http.StatusNotFound)

	// The host ends the relation: the guest is locked without host.
	rel := e.admin.want(e.admin.do("GET", guests.HelpersPrefix, nil), http.StatusOK).body["helpers"].([]any)[0].(map[string]any)["id"].(string)
	e.admin.want(e.admin.do("DELETE", guests.HelpersPrefix+"/"+rel, nil), http.StatusNoContent)
	// The ZIP is tested in package dataexport; here the route reaches the
	// locked guest through the real directory.
	e.admin.want(e.admin.do("POST", path, nil), http.StatusAccepted)
	if r := e.admin.want(e.admin.do("GET", path, nil), http.StatusOK); r.body == nil {
		t.Fatal("no job for the locked guest")
	}
}

// Acceptance 6: deleting a guest's account ends the relations to all its
// hosts and queues the erasure in every module, also for a guest locked
// in its period of 7 days.
func TestDeleteGuestAccount(t *testing.T) {
	for _, locked := range []bool{false, true} {
		name := "two hosts"
		if locked {
			name = "locked without host"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			e := newGuestEnv(t)
			guestID := e.guestAccountID(t)
			hosts := 1
			if locked {
				rel := e.admin.want(e.admin.do("GET", guests.HelpersPrefix, nil), http.StatusOK).body["helpers"].([]any)[0].(map[string]any)["id"].(string)
				e.admin.want(e.admin.do("DELETE", guests.HelpersPrefix+"/"+rel, nil), http.StatusNoContent)
				var ended any
				if err := e.c.st.DB().QueryRow(`SELECT guest_ended_at FROM accounts WHERE id = ?`, guestID).Scan(&ended); err != nil || ended == nil {
					t.Fatalf("guest not locked: %v %v", ended, err)
				}
				hosts = 0
			} else {
				klaus, kID, _ := invited(t, e.h, e.admin, "Klaus")
				e.admin.want(e.admin.do("PUT", roles.Prefix+"/admin/principals/"+kID, nil), http.StatusNoContent)
				link := klaus.want(klaus.do("POST", guests.HelpersPrefix+"/invites", map[string]string{"label": "Tom"}), http.StatusCreated).str("link")
				_, token, _ := strings.Cut(link, "#")
				e.guest.want(e.guest.do("POST", guests.HostsPrefix, map[string]string{"token": token}), http.StatusCreated)
				hosts = 2
			}
			addEraseModule(t, e.c, "chat")
			addEraseModule(t, e.c, "imkerei")
			before, err := e.c.audit.List(ctx, audit.Filter{Action: guests.ActionHelperRemove, Limit: audit.MaxLimit})
			if err != nil {
				t.Fatal(err)
			}

			e.admin.want(e.admin.do("DELETE", auth.AccountsPrefix+"/"+guestID, nil), http.StatusNoContent)

			after, err := e.c.audit.List(ctx, audit.Filter{Action: guests.ActionHelperRemove, Limit: audit.MaxLimit})
			if err != nil {
				t.Fatal(err)
			}
			removed := 0
			for _, r := range after[:len(after)-len(before)] {
				if r.Details["reason"] == guests.ReasonAccountDeleted {
					removed++
				}
			}
			if removed != hosts {
				t.Fatalf("%d helper.remove with account_deleted, want %d", removed, hosts)
			}
			if recs, err := e.c.audit.List(ctx, audit.Filter{Action: "account.delete"}); err != nil || len(recs) != 1 || recs[0].Target.ID != guestID {
				t.Fatalf("account.delete = %v, %v", recs, err)
			}
			if got, want := erasureEntries(t, e.c), "erasure.start account/"+guestID+" modules=2 reason=admin"; !slices.Contains(got, want) {
				t.Fatalf("erasure entries %q, want %q", got, want)
			}
			if n := countRows(t, e, `SELECT COUNT(*) FROM helper_relations`); n != 0 {
				t.Fatalf("%d relations left", n)
			}
		})
	}
}

func countRows(t *testing.T, e *guestEnv, q string) int {
	t.Helper()
	var n int
	if err := e.c.st.DB().QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
