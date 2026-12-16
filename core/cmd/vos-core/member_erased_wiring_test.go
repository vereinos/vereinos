package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// The last admin account whose member is erased stays active, is marked
// and shows a notice; once a second account holds admin, the daily jobs
// lock and delete it (issue: last admin account of a member who left).
func TestErasedMemberOfLastAdmin(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	first := newBrowser(t, h)
	firstID := first.setup(code)
	anna, aID, aMember := invited(t, h, first, "Anna")
	first.want(first.do("PUT", roles.Prefix+"/admin/principals/"+aID, nil), http.StatusNoContent)
	if err := c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: aID}, firstID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	notices := func(want string) {
		t.Helper()
		r := anna.want(anna.do("GET", auth.AccountsPrefix+"/notices", nil), http.StatusOK)
		if got := fmt.Sprint(r.body["notices"]); got != want {
			t.Fatalf("notices = %s, want %s", got, want)
		}
	}
	countActions := func(action string) int {
		t.Helper()
		recs, err := c.audit.List(ctx, audit.Filter{Action: action})
		if err != nil {
			t.Fatal(err)
		}
		return len(recs)
	}
	notices("[]")

	// Left long ago: the account stays, the notice says so.
	if _, err := c.st.DB().Exec(`UPDATE members SET joined_on = '2000-01-01' WHERE id = ?`, aMember); err != nil {
		t.Fatal(err)
	}
	// Since migration 0036 only a database from before gets there.
	if _, err := c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, aMember, "2001-06-30"); !errors.Is(err, members.ErrLastAdmin) {
		t.Fatalf("leave of the last admin = %v, want ErrLastAdmin", err)
	}
	storetest.ExecWithoutTrigger(t, c.st, "members_leave_keeps_admin", `UPDATE members SET left_on = '2001-06-30' WHERE id = ?`, aMember)
	notices("[map[account_id:" + aID + " id:last_admin_left reason:member_left]]")

	// A failing hook keeps the member.
	if _, err := c.st.DB().Exec(`CREATE TRIGGER test_fail BEFORE UPDATE OF member_erased_at ON accounts BEGIN SELECT RAISE(ABORT, 'test: hook fails'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.members.PurgeExpired(ctx); err == nil {
		t.Fatal("members purge with a failing hook succeeded")
	}
	if _, err := c.members.Get(ctx, aMember); err != nil {
		t.Fatalf("member after the failed purge: %v", err)
	}
	if _, err := c.st.DB().Exec(`DROP TRIGGER test_fail`); err != nil {
		t.Fatal(err)
	}

	// The purge erases the member and marks the account.
	if n, err := c.members.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("members purge = %d, %v", n, err)
	}
	var member, erasedAt, disabledAt sql.NullString
	if err := c.st.DB().QueryRow(`SELECT member_id, member_erased_at, disabled_at FROM accounts WHERE id = ?`, aID).Scan(&member, &erasedAt, &disabledAt); err != nil {
		t.Fatal(err)
	}
	if member.Valid || !erasedAt.Valid || disabledAt.Valid {
		t.Fatalf("account after the erasure: member %v, member_erased_at %v, disabled_at %v", member, erasedAt, disabledAt)
	}
	erased, err := c.audit.List(ctx, audit.Filter{Action: "account.member_erased"})
	if err != nil || len(erased) != 1 || erased[0].Target.ID != aID || erased[0].Target.Type != "principal" ||
		erased[0].Actor.ID != "accounts" || fmt.Sprint(erased[0].Details) != "map[reason:last_admin]" {
		t.Fatalf("account.member_erased entries = %+v (%v)", erased, err)
	}
	notices("[map[account_id:" + aID + " id:last_admin_left reason:member_erased]]")
	anna.want(anna.do("GET", auth.AccountsPrefix, nil), http.StatusOK)

	// Without a second admin the daily jobs keep it.
	skippedBefore := countActions("account.lock_skipped")
	for _, job := range purgeJobs(c.members, c.auth, c.audit, c.oidc, c.notify, c.calendar, c.inbox, c.st) {
		if err := job.run(ctx); err != nil {
			t.Fatalf("%s: %v", job.name, err)
		}
	}
	if countActions("account.lock_skipped") != skippedBefore+1 {
		t.Fatal("no account.lock_skipped for the erased last admin")
	}
	if acc, err := c.auth.Account(ctx, aID); err != nil || acc.Disabled() {
		t.Fatalf("account = %+v (%v), want active", acc, err)
	}

	// A second admin: the notice goes, the jobs lock and delete it.
	anna.want(anna.do("PUT", roles.Prefix+"/admin/principals/"+firstID, nil), http.StatusNoContent)
	notices("[]")
	if n, err := c.auth.LockLeftMembers(ctx); err != nil || n != 1 {
		t.Fatalf("LockLeftMembers = %d, %v", n, err)
	}
	if err := c.st.DB().QueryRow(`SELECT member_erased_at FROM accounts WHERE id = ?`, aID).Scan(&erasedAt); err != nil || erasedAt.Valid {
		t.Fatalf("member_erased_at after the lock = %v (%v)", erasedAt, err)
	}
	if _, err := c.auth.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.auth.Account(ctx, aID); err == nil {
		t.Fatal("account still there after the purge")
	}
	deletes, err := c.audit.List(ctx, audit.Filter{Action: "account.delete"})
	if err != nil || len(deletes) != 1 || deletes[0].Details["reason"] != "member_erased" {
		t.Fatalf("account.delete entries = %+v (%v)", deletes, err)
	}
}
