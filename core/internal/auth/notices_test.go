package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// eraseMember runs MemberErasedTx and deletes the member in one
// transaction, as members.Service.PurgeExpired does with the hook.
func (e *lockEnv) eraseMember(memberID string) {
	e.t.Helper()
	err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		if err := e.svc.MemberErasedTx(context.Background(), tx, memberID); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM members WHERE id = ?`, memberID)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *lockEnv) memberErasedAt(accountID string) sql.NullString {
	e.t.Helper()
	var at sql.NullString
	if err := e.st.DB().QueryRow(`SELECT member_erased_at FROM accounts WHERE id = ?`, accountID).Scan(&at); err != nil {
		e.t.Fatal(err)
	}
	return at
}

// The hook marks only an active account and names only the account.
func TestMemberErasedTx(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "admin")
	e.addAccount(accL, memberB)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'member_left' WHERE id = ?`, accL)

	e.eraseMember(memberA)
	e.eraseMember(memberB)
	e.eraseMember("aaaaaaaa-0000-4000-8000-0000000000ff") // no account

	a := e.account(accK)
	if a.Disabled() || a.MemberID != "" || !a.memberErased || !a.MemberErased() || e.memberErasedAt(accK).String != "2026-10-22T09:00:00Z" {
		t.Fatalf("account of the erased last admin = %+v, member_erased_at %v", a, e.memberErasedAt(accK))
	}
	if at := e.memberErasedAt(accL); at.Valid {
		t.Fatalf("locked account got member_erased_at %v", at)
	}
	want := []audit.Entry{accountEntry(systemAccounts, actionAccountMemberErased, accK, map[string]string{"reason": reasonLastAdmin})}
	wantEntries(t, e.entries("account."), want)

	// The locked account goes with the purge as before, the active one stays.
	if _, err := e.svc.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Account(ctx, accL); !errors.Is(err, ErrNotFound) {
		t.Fatalf("locked account after the purge: %v", err)
	}
	wantEntries(t, e.entries("account."), append(want, accountEntry(systemAccounts, actionAccountDelete, accL, map[string]string{"reason": reasonMemberErased})))
	if _, err := e.svc.Account(ctx, accK); err != nil {
		t.Fatalf("active account after the purge: %v", err)
	}
}

// The erased last admin is skipped until a second account holds admin;
// then it is locked like an account of a member who left and deleted by
// the next purge.
func TestLockLeftMembersErasedLastAdmin(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "admin")
	e.eraseMember(memberA)

	e.roles.removeErr = ErrLastAdmin
	if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 0 {
		t.Fatalf("LockLeftMembers with the last admin = %d, %v", n, err)
	}
	if a := e.account(accK); a.Disabled() || !a.memberErased {
		t.Fatalf("last admin after the skipped lock = %+v", a)
	}
	skipped := e.entries(actionAccountLockSkipped)
	if len(skipped) != 1 || skipped[0].Target.ID != accK || skipped[0].Details["reason"] != reasonLastAdmin {
		t.Fatalf("lock_skipped entries = %v", skipped)
	}

	e.roles.removeErr = nil
	e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-10-22T09:00:00Z')`, e.id)
	if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 1 {
		t.Fatalf("LockLeftMembers with a second admin = %d, %v; want 1", n, err)
	}
	a := e.account(accK)
	if a.DisabledReason != DisabledMemberLeft || a.memberErased || e.memberErasedAt(accK).Valid {
		t.Fatalf("account after the lock = %+v, member_erased_at %v", a, e.memberErasedAt(accK))
	}
	locks := e.entries(actionAccountLock)
	if len(locks) != 2 || locks[1].Action != actionAccountLock || locks[1].Actor != systemAccounts || locks[1].Details["reason"] != DisabledMemberLeft {
		t.Fatalf("lock entries = %v", locks)
	}
	if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 0 {
		t.Fatalf("second run = %d, %v; want 0", n, err)
	}
	if _, err := e.svc.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Account(ctx, accK); !errors.Is(err, ErrNotFound) {
		t.Fatalf("account after the purge: %v", err)
	}
	deletes := e.entries(actionAccountDelete)
	if len(deletes) != 1 || deletes[0].Target.ID != accK || deletes[0].Details["reason"] != reasonMemberErased {
		t.Fatalf("delete entries = %v", deletes)
	}
}

// Locked by the administration, an account whose member was erased is
// locked for good: it remembers no roles and the purge deletes it.
func TestLockMemberErasedByAdmin(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "kasse")
	e.eraseMember(memberA)
	r := e.accounts("POST", "/"+accK+"/lock", nil, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	if r.str("disabled_reason") != DisabledMemberLeft || fmt.Sprint(r.body["locked_roles"]) != "[]" || e.count("account_locked_roles") != 0 {
		t.Fatalf("lock answer = %v", r.body)
	}
	if e.memberErasedAt(accK).Valid {
		t.Fatal("locked account keeps member_erased_at")
	}
	if _, err := e.svc.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Account(ctx, accK); !errors.Is(err, ErrNotFound) {
		t.Fatalf("account after the purge: %v", err)
	}
}

// legacyLeave sets the leaving date of the member as a database from
// before migration 0036 may hold it, without the trigger that keeps the
// last effective administrator.
func (e *lockEnv) legacyLeave(memberID, on string) {
	e.t.Helper()
	storetest.ExecWithoutTrigger(e.t, e.st, "members_leave_keeps_admin", `UPDATE members SET left_on = ? WHERE id = ?`, on, memberID)
}

func TestNotices(t *testing.T) {
	const memberC = "aaaaaaaa-0000-4000-8000-000000000003"
	for _, tc := range []struct {
		name   string
		prep   func(e *lockEnv)
		reason string // "" = no notice
	}{
		{"admin without member", func(e *lockEnv) { e.addAccount(accK, "", "admin") }, ""},
		// A future leaving date counts as well (view effective_admins).
		{"admin leaving tomorrow", func(e *lockEnv) {
			e.addAccount(accK, memberA, "admin")
			e.legacyLeave(memberA, "2026-10-23")
		}, DisabledMemberLeft},
		{"admin left today", func(e *lockEnv) {
			e.addAccount(accK, memberA, "admin")
			e.legacyLeave(memberA, "2026-10-22")
		}, DisabledMemberLeft},
		{"admin with erased member", func(e *lockEnv) {
			e.addAccount(accK, memberA, "admin")
			e.eraseMember(memberA)
		}, reasonMemberErased},
	} {
		for _, second := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, second admin %v", tc.name, second), func(t *testing.T) {
				e := newLockEnv(t)
				tc.prep(e)
				// A locked account of a member who left, without roles,
				// never counts.
				e.addMember(memberC, "2026-01-01")
				e.addAccount(accL, memberC)
				e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accL)
				if second {
					e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-10-22T09:00:00Z')`, e.id)
				}
				got, err := e.svc.Notices(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				want := []Notice{}
				if tc.reason != "" && !second {
					want = append(want, Notice{ID: NoticeLastAdminLeft, AccountID: accK, Reason: tc.reason})
				}
				if got == nil || fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("Notices = %#v, want %v", got, want)
				}
			})
		}
	}
	e := newEnv(t)
	if _, err := e.svc.Notices(context.Background()); !errors.Is(err, errNoRoles) {
		t.Fatalf("Notices without RoleManager = %v", err)
	}
}

func TestNoticesAPI(t *testing.T) {
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "admin")
	e.legacyLeave(memberA, "2026-10-22")
	e.addAccount(accL, "")
	e.authz.rights[accL] = []access.Right{access.MembersRead}
	plain, err := e.signInAs(accL)
	if err != nil {
		t.Fatal(err)
	}

	wantStatus(t, e.accounts("GET", "/notices", nil, nil), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, e.accounts("GET", "/notices", nil, plain), http.StatusForbidden, "forbidden")
	r := e.accounts("GET", "/notices", nil, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	if r.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("notices may be cached")
	}
	want := `{"notices":[{"id":"last_admin_left","account_id":"` + accK + `","reason":"member_left"}]}`
	if got := r.Body.String(); got != want+"\n" {
		t.Fatalf("body = %s, want %s", got, want)
	}
	e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-10-22T09:00:00Z')`, e.id)
	if got := e.accounts("GET", "/notices", nil, e.admin).Body.String(); got != `{"notices":[]}`+"\n" {
		t.Fatalf("body with a second admin = %s", got)
	}
	e.exec(`DROP VIEW effective_admins`) // the count fails
	wantStatus(t, e.accounts("GET", "/notices", nil, e.admin), http.StatusInternalServerError, "internal")
}
