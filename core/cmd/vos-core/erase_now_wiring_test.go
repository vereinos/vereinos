package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/erasure"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// auditCount returns the number of audit entries.
func auditCount(t *testing.T, c *core) int {
	t.Helper()
	var n int
	if err := c.st.DB().QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func memberExists(t *testing.T, c *core, id string) bool {
	t.Helper()
	_, err := c.members.Get(context.Background(), id)
	return err == nil
}

func accountExists(t *testing.T, c *core, id string) bool {
	t.Helper()
	_, err := c.auth.Account(context.Background(), id)
	return err == nil
}

// Erasing a member with an account on request deletes both at once,
// records both with reason request, queues two erasures, and both modules
// get POST /vos/erase with the pairwise subject of the account.
func TestEraseMemberOnRequest(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	_, annaID, annaMember := invited(t, h, admin, "Anna")
	chat := addEraseModule(t, c, "chat")
	imk := addEraseModule(t, c, "imkerei", "medicine_record_holds")

	r := admin.want(admin.do("GET", members.Prefix+"/"+annaMember+"/erase-preview", nil), http.StatusOK)
	if r.body["account"] != true || fmt.Sprint(r.body["modules"]) != "[chat imkerei]" {
		t.Fatalf("preview = %v", r.body)
	}
	r = admin.want(admin.do("POST", members.Prefix+"/"+annaMember+"/erase", nil), http.StatusOK)
	erasureID := r.str("erasure")
	if erasureID == "" {
		t.Fatalf("erase = %v", r.body)
	}
	if memberExists(t, c, annaMember) || accountExists(t, c, annaID) {
		t.Fatal("member or account still there")
	}
	for _, q := range []struct{ action, target string }{{"member.erase", annaMember}, {"account.delete", annaID}} {
		recs, err := c.audit.List(ctx, audit.Filter{Action: q.action, TargetID: q.target})
		if err != nil || len(recs) != 1 || recs[0].Details["reason"] != members.EraseReasonRequest || recs[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: adminID}) {
			t.Fatalf("%s = %+v, %v", q.action, recs, err)
		}
	}
	var kinds []string
	rows, err := c.st.DB().Query(`SELECT target_type || ':' || reason || ':' || (id = ?) FROM erasures ORDER BY target_type`, erasureID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		kinds = append(kinds, k)
	}
	_ = rows.Close()
	if want := []string{"account:request:0", "member:request:1"}; !slices.Equal(kinds, want) {
		t.Fatalf("erasures = %q, want %q", kinds, want)
	}
	if _, err := c.erasure.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, m := range []*eraseModule{chat, imk} {
		if got, refused := m.calls(); len(got) != 1 || got[0] != c.oidc.Subject(m.id, annaID) || refused != 0 {
			t.Fatalf("%s: calls %q, refused %d", m.id, got, refused)
		}
	}
	if e, p := queueSize(t, c); e+p != 0 {
		t.Fatalf("queue: %d erasures, %d parts", e, p)
	}
	// A member without account: no module, only the core.
	plain := admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Max", "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	r = admin.want(admin.do("GET", members.Prefix+"/"+plain+"/erase-preview", nil), http.StatusOK)
	if r.body["account"] != false || fmt.Sprint(r.body["modules"]) != "[]" {
		t.Fatalf("preview without account = %v", r.body)
	}
	admin.want(admin.do("POST", members.Prefix+"/"+plain+"/erase", nil), http.StatusOK)
	if memberExists(t, c, plain) {
		t.Fatal("member without account still there")
	}
}

// Refusals change nothing and write no audit entry.
func TestEraseMemberRefused(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("privacy", access.MembersRead, access.PrivacyManage)
	e.role("reader", access.MembersRead)
	addEraseModule(t, e.c, "chat")
	priv, privID, privMember := e.account("Petra", "privacy")
	reader, _, _ := e.account("Rolf", "reader")
	_, annaID, annaMember := e.account("Anna", roles.AdminRole)
	_, _, plainMember := e.account("Paul")

	stale := func(accountID string) {
		t.Helper()
		if _, err := e.c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE account_id = ?`,
			time.Now().Add(-auth.ReauthWindow-time.Minute).UTC().Format(time.RFC3339), accountID); err != nil {
			t.Fatal(err)
		}
	}
	fresh := func(accountID string) {
		t.Helper()
		if _, err := e.c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE account_id = ?`, time.Now().UTC().Format(time.RFC3339), accountID); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name    string
		b       *browser
		prepare func()
		member  string
		status  int
		code    string
	}{
		{"stale session", e.admin, func() { stale(e.adminID) }, plainMember, http.StatusForbidden, "reauth_required"},
		{"without privacy.manage", reader, nil, plainMember, http.StatusForbidden, "forbidden"},
		{"own member", priv, func() { fresh(privID) }, privMember, http.StatusConflict, "self"},
		{"roles not to withdraw", priv, func() { fresh(privID) }, annaMember, http.StatusForbidden, "forbidden"},
		{"unknown", e.admin, func() { fresh(e.adminID) }, "aaaaaaaa-0000-4000-8000-00000000000f", http.StatusNotFound, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.prepare != nil {
				tc.prepare()
			}
			before := auditCount(t, e.c)
			r := tc.b.do("POST", members.Prefix+"/"+tc.member+"/erase", nil)
			if r.status != tc.status || r.str("error") != tc.code {
				t.Fatalf("erase = %d %v, want %d %s", r.status, r.body, tc.status, tc.code)
			}
			if n := auditCount(t, e.c); n != before {
				t.Fatalf("a refused erasure wrote %d audit entries", n-before)
			}
			for _, m := range []string{privMember, annaMember, plainMember} {
				if !memberExists(t, e.c, m) {
					t.Fatalf("member %s gone", m)
				}
			}
			if !accountExists(t, e.c, annaID) || !slices.Equal(e.rolesOf(annaID), []string{roles.AdminRole}) {
				t.Fatalf("Anna's account or role gone: %v", e.rolesOf(annaID))
			}
		})
	}

	// A locked admin account holds admin only as a remembered role, which
	// RemovePrincipal does not see; erasing would drop it, so only who may
	// assign admin may erase it.
	_, lenaID, lenaMember := e.account("Lena", roles.AdminRole)
	for _, q := range []string{
		`INSERT INTO account_locked_roles (account_id, role_id) SELECT principal_id, role_id FROM role_assignments WHERE principal_id = ?`,
		`DELETE FROM role_assignments WHERE principal_id = ?`,
		`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`,
	} {
		if _, err := e.c.st.DB().Exec(q, lenaID); err != nil {
			t.Fatal(err)
		}
	}
	fresh(privID)
	before := auditCount(t, e.c)
	if r := priv.do("POST", members.Prefix+"/"+lenaMember+"/erase", nil); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
		t.Fatalf("erase of a locked admin = %d %v, want 403 forbidden", r.status, r.body)
	}
	var kept string
	if err := e.c.st.DB().QueryRow(`SELECT group_concat(role_id) FROM account_locked_roles WHERE account_id = ?`, lenaID).Scan(&kept); err != nil || kept != roles.AdminRole {
		t.Fatalf("remembered roles after the refusal = %q, %v", kept, err)
	}
	if !memberExists(t, e.c, lenaMember) || !accountExists(t, e.c, lenaID) || auditCount(t, e.c) != before {
		t.Fatal("the refused erasure of a locked admin changed something")
	}
	if e, p := queueSize(t, e.c); e+p != 0 {
		t.Fatalf("queue after refusals: %d erasures, %d parts", e, p)
	}
}

// If queueing the erasure fails in the transaction, member and account
// stay.
func TestEraseMemberEnqueueFails(t *testing.T) {
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	_, annaID, annaMember := invited(t, h, admin, "Anna")
	addEraseModule(t, c, "chat")
	for _, target := range []string{"member", "account"} {
		if _, err := c.st.DB().Exec(`CREATE TRIGGER test_fail BEFORE INSERT ON erasures WHEN NEW.target_type = '` + target + `'
			BEGIN SELECT RAISE(ABORT, 'test: enqueue fails'); END`); err != nil {
			t.Fatal(err)
		}
		before := auditCount(t, c)
		admin.want(admin.do("POST", members.Prefix+"/"+annaMember+"/erase", nil), http.StatusInternalServerError)
		if !memberExists(t, c, annaMember) || !accountExists(t, c, annaID) {
			t.Fatalf("%s enqueue failed, but member or account is gone", target)
		}
		if e, p := queueSize(t, c); e+p != 0 {
			t.Fatalf("queue: %d erasures, %d parts", e, p)
		}
		// Only the roles went before the transaction (none here).
		if n := auditCount(t, c); n != before {
			t.Fatalf("the failed erasure left %d audit entries", n-before)
		}
		if _, err := c.st.DB().Exec(`DROP TRIGGER test_fail`); err != nil {
			t.Fatal(err)
		}
	}
}

// The protocol: core.accounts.manage sees open parts and the history,
// never a subject or a name; retry makes due parts due now, once a minute.
func TestErasureProtocolAPI(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	e.role("privacy", access.MembersRead, access.PrivacyManage)
	_, annaID, annaMember := e.account("Anna")
	priv, _, _ := e.account("Petra", "privacy")
	chat := addEraseModule(t, e.c, "chat")
	chat.mu.Lock()
	chat.status = http.StatusServiceUnavailable
	chat.mu.Unlock()
	addEraseModule(t, e.c, "imkerei", "medicine_record_holds")
	e.admin.want(e.admin.do("POST", members.Prefix+"/"+annaMember+"/erase", nil), http.StatusOK)
	if _, err := e.c.erasure.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}

	r := e.admin.want(e.admin.do("GET", erasure.Prefix, nil), http.StatusOK)
	raw, _ := json.Marshal(r.body)
	for _, secret := range []string{e.c.oidc.Subject("chat", annaID), e.c.oidc.Subject("imkerei", annaID), "Anna"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("the protocol holds %q: %s", secret, raw)
		}
	}
	open, _ := r.body["open"].([]any)
	if len(open) != 1 {
		t.Fatalf("open = %v", r.body["open"])
	}
	o := open[0].(map[string]any)
	parts, _ := o["parts"].([]any)
	if o["target_type"] != "account" || o["target_id"] != annaID || o["reason"] != "request" || len(parts) != 1 ||
		parts[0].(map[string]any)["state"] != "failing" || parts[0].(map[string]any)["last_error"] != "status_5xx" {
		t.Fatalf("open erasure = %v", o)
	}
	if !strings.Contains(string(raw), `"retained":"medicine_record_holds"`) || !strings.Contains(string(raw), `"action":"erasure.done"`) {
		t.Fatalf("history = %s", raw)
	}
	priv.want(priv.do("GET", erasure.Prefix, nil), http.StatusForbidden)

	r = e.admin.want(e.admin.do("POST", erasure.Prefix+"/retry", nil), http.StatusOK)
	if r.body["parts"] != float64(1) {
		t.Fatalf("retry = %v", r.body)
	}
	e.admin.want(e.admin.do("POST", erasure.Prefix+"/retry", nil), http.StatusTooManyRequests)
	recs, err := e.c.audit.List(ctx, audit.Filter{Action: erasure.ActionRetry})
	if err != nil || len(recs) != 1 || recs[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: e.adminID}) || recs[0].Details["parts"] != "1" {
		t.Fatalf("erasure.retry = %+v, %v", recs, err)
	}
}

// After a restore the core erases again at its start, as system/erasure
// with reason restore: an account still there, a member with its account,
// an account already gone and a member already gone (queued only, the
// member with its parts in the modules that know members; AC 5). The last
// admin account stays with its row.
func TestReplayErasures(t *testing.T) {
	ctx := context.Background()
	logs := debugLog(t)
	e := newLeaveEnv(t)
	_, kaiID, _ := e.account("Kai")
	_, maxID, maxMember := e.account("Max")
	addEraseModule(t, e.c, "chat")
	addMemberModule(t, e.c, "beitraege")
	gone := erasure.Target{Type: erasure.TargetAccount, ID: "bbbbbbbb-0000-4000-8000-00000000000e"}
	goneMember := erasure.Target{Type: erasure.TargetMember, ID: "aaaaaaaa-0000-4000-8000-00000000000e"}
	queue := map[erasure.Target]time.Time{
		{Type: erasure.TargetAccount, ID: kaiID}:    time.Now(),
		{Type: erasure.TargetMember, ID: maxMember}: time.Now(),
		gone:       time.Now(),
		goneMember: time.Now(),
	}
	if err := e.c.st.Tx(ctx, func(tx *sql.Tx) error {
		return erasure.QueueReplaysTx(ctx, tx, e.c.audit, cliActor, audit.Target{Type: "backup", ID: "b"}, queue)
	}); err != nil {
		t.Fatal(err)
	}
	if err := replayErasures(ctx, e.c.members, e.c.auth, e.c.erasure); err != nil {
		t.Fatal(err)
	}
	if accountExists(t, e.c, kaiID) || accountExists(t, e.c, maxID) || memberExists(t, e.c, maxMember) {
		t.Fatal("a replayed target is still there")
	}
	var n int
	if err := e.c.st.DB().QueryRow(`SELECT count(*) FROM erasure_replays`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d replays left (%v)", n, err)
	}
	var got []string
	rows, err := e.c.st.DB().Query(`SELECT target_type || '/' || target_id || ':' || reason FROM erasures ORDER BY target_type, target_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	_ = rows.Close()
	want := []string{"account/" + gone.ID + ":restore", "account/" + kaiID + ":restore", "account/" + maxID + ":restore",
		"member/" + maxMember + ":restore", "member/" + goneMember.ID + ":restore"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("erasures = %q, want %q", got, want)
	}
	for _, id := range []string{maxMember, goneMember.ID} {
		if got := memberParts(t, e.c, id); !slices.Equal(got, []string{"beitraege member " + e.c.oidc.MemberPseudonym("beitraege", id), "core account"}) {
			t.Fatalf("parts of member %s = %q", id, got)
		}
	}
	if !strings.Contains(logs.String(), "erasures since the backup carried out again") {
		t.Fatalf("the log of the replay was not captured:\n%s", logs)
	}
	noPersonInLog(t, logs.String(), e.c, kaiID, maxID, maxMember, gone.ID, goneMember.ID)
	for _, q := range []struct{ action, target string }{{"member.erase", maxMember}, {"account.delete", kaiID}, {"account.delete", maxID}} {
		recs, err := e.c.audit.List(ctx, audit.Filter{Action: q.action, TargetID: q.target})
		if err != nil || len(recs) != 1 || recs[0].Details["reason"] != "restore" || recs[0].Actor != replayActor {
			t.Fatalf("%s %s = %+v, %v", q.action, q.target, recs, err)
		}
	}

	// The last admin account stays, with its member and its row.
	_, annaID, annaMember := e.account("Anna", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	if err := e.c.st.Tx(ctx, func(tx *sql.Tx) error {
		return erasure.QueueReplaysTx(ctx, tx, e.c.audit, cliActor, audit.Target{Type: "backup", ID: "b"}, map[erasure.Target]time.Time{
			{Type: erasure.TargetAccount, ID: annaID}:    time.Now(),
			{Type: erasure.TargetMember, ID: annaMember}: time.Now(),
		})
	}); err != nil {
		t.Fatal(err)
	}
	if err := replayErasures(ctx, e.c.members, e.c.auth, e.c.erasure); err != nil {
		t.Fatal(err)
	}
	if !accountExists(t, e.c, annaID) || !memberExists(t, e.c, annaMember) {
		t.Fatal("the last admin account or its member went")
	}
	if err := e.c.st.DB().QueryRow(`SELECT count(*) FROM erasure_replays`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("%d replays left (%v), want 2", n, err)
	}
}
