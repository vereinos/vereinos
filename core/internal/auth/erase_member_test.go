package auth

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// WithdrawMemberAccount checks the rules of DeleteAccount before it
// withdraws the roles of the member's account; a refusal changes nothing.
func TestWithdrawMemberAccount(t *testing.T) {
	ctx := context.Background()
	by := audit.Actor{Type: audit.ActorUser, ID: "cccccccc-0000-4000-8000-000000000001"}
	for _, tc := range []struct {
		name      string
		by        audit.Actor
		member    string
		mayRemove error
		want      error
		removed   bool
	}{
		{"withdraws", by, memberA, nil, nil, true},
		{"no account", by, memberB, nil, nil, false},
		{"self", audit.Actor{Type: audit.ActorUser, ID: accK}, memberA, nil, ErrSelf, false},
		{"forbidden", by, memberA, access.ErrForbidden, access.ErrForbidden, false},
		{"last admin", by, memberA, ErrLastAdmin, ErrLastAdmin, false},
		{"system", audit.Actor{Type: audit.ActorSystem, ID: "erasure"}, memberA, nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newLockEnv(t)
			e.addAccount(accK, memberA, "kasse")
			e.roles.mayRemoveErr = tc.mayRemove
			err := e.svc.WithdrawMemberAccount(ctx, tc.by, tc.member)
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("WithdrawMemberAccount = %v, want %v", err, tc.want)
			}
			held, _ := e.roles.RolesOf(ctx, accK)
			if tc.removed != (len(held) == 0) {
				t.Fatalf("roles after WithdrawMemberAccount = %v (removed %v)", held, tc.removed)
			}
		})
	}
}

// For a locked account, the remembered roles must be ones by may manage:
// MayRemove sees only held roles, and erasing drops the remembered ones.
// The system skips the check.
func TestWithdrawMemberAccountLocked(t *testing.T) {
	ctx := context.Background()
	by := audit.Actor{Type: audit.ActorUser, ID: "cccccccc-0000-4000-8000-000000000001"}
	sys := audit.Actor{Type: audit.ActorSystem, ID: "erasure"}
	for _, tc := range []struct {
		name    string
		by      audit.Actor
		locked  bool
		mayErr  error
		want    error
		checked [][]string
	}{
		{"locked, may manage", by, true, nil, nil, [][]string{{"kasse"}}},
		{"locked, forbidden", by, true, access.ErrForbidden, access.ErrForbidden, [][]string{{"kasse"}}},
		{"not locked", by, false, access.ErrForbidden, nil, nil},
		{"system", sys, true, access.ErrForbidden, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newLockEnv(t)
			e.addAccount(accK, memberA)
			if tc.locked {
				e.exec(`UPDATE accounts SET disabled_at = '2026-10-20T00:00:00Z', disabled_reason = ? WHERE id = ?`, DisabledAdmin, accK)
				e.exec(`INSERT INTO account_locked_roles (account_id, role_id) VALUES (?, 'kasse')`, accK)
			}
			e.roles.mayErr = tc.mayErr
			err := e.svc.WithdrawMemberAccount(ctx, tc.by, memberA)
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("WithdrawMemberAccount = %v, want %v", err, tc.want)
			}
			if !slices.EqualFunc(e.roles.mayAssigned, tc.checked, slices.Equal) {
				t.Fatalf("MayAssign calls = %q, want %q", e.roles.mayAssigned, tc.checked)
			}
			if wantRemoved := tc.want == nil; wantRemoved != (len(e.roles.removed) == 1) {
				t.Fatalf("RemovePrincipal calls = %v, want removed %v", e.roles.removed, wantRemoved)
			}
		})
	}
}

// DeleteMemberAccountTx deletes the account of the member with the hook
// and account.delete in the caller's transaction; a rollback keeps it.
func TestDeleteMemberAccountTx(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA)
	by := audit.Actor{Type: audit.ActorUser, ID: "cccccccc-0000-4000-8000-000000000001"}
	var calls []string
	e.svc.SetBeforeAccountDelete(func(_ context.Context, _ *sql.Tx, id, reason string) error {
		calls = append(calls, id+":"+reason)
		return nil
	})
	rollback := errors.New("rollback")
	err := e.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := e.svc.DeleteMemberAccountTx(ctx, tx, by, memberA, "request"); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if _, err := e.svc.Account(ctx, accK); err != nil {
		t.Fatalf("account after the rollback: %v", err)
	}
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error { return e.svc.DeleteMemberAccountTx(ctx, tx, by, memberA, "request") }); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Account(ctx, accK); !errors.Is(err, ErrNotFound) {
		t.Fatalf("account after DeleteMemberAccountTx: %v", err)
	}
	if err := e.st.Tx(ctx, func(tx *sql.Tx) error { return e.svc.DeleteMemberAccountTx(ctx, tx, by, memberB, "request") }); err != nil {
		t.Fatalf("member without account: %v", err)
	}
	if want := []string{accK + ":request", accK + ":request"}; !slices.Equal(calls, want) {
		t.Fatalf("hook calls = %q, want %q", calls, want)
	}
	got := e.actions()
	if last := got[len(got)-1]; last != "user/"+by.ID+" account.delete principal/"+accK+" reason=request" {
		t.Fatalf("last entry = %q", last)
	}
}

// DeleteAccountAs deletes as the system with the given reason; the last
// admin account stays, and only the system may use it.
func TestDeleteAccountAs(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "kasse")
	sys := audit.Actor{Type: audit.ActorSystem, ID: "erasure"}
	if err := e.svc.DeleteAccountAs(ctx, audit.Actor{Type: audit.ActorUser, ID: e.id}, accK, "restore"); err == nil {
		t.Fatal("a user deleted through DeleteAccountAs")
	}
	e.roles.removeErr = ErrLastAdmin
	if err := e.svc.DeleteAccountAs(ctx, sys, accK, "restore"); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("last admin: %v", err)
	}
	e.roles.removeErr = nil
	if err := e.svc.DeleteAccountAs(ctx, sys, accK, "restore"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteAccountAs(ctx, sys, accK, "restore"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	got := e.actions()
	if last := got[len(got)-1]; last != "system/erasure account.delete principal/"+accK+" reason=restore" {
		t.Fatalf("last entry = %q", last)
	}
}
