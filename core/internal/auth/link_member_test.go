package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
)

func (e *lockEnv) linkMember(accountID, memberID string) error {
	e.t.Helper()
	by := audit.Actor{Type: audit.ActorUser, ID: e.id}
	return e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		return e.svc.LinkMemberTx(context.Background(), tx, by, accountID, memberID)
	})
}

func TestLinkMemberTx(t *testing.T) {
	const (
		memberC = "aaaaaaaa-0000-4000-8000-000000000003"
		memberD = "aaaaaaaa-0000-4000-8000-000000000004"
		unknown = "bbbbbbbb-0000-4000-8000-0000000000ff"
	)
	e := newLockEnv(t)
	e.addMember(memberC, "")
	e.addMember(memberD, "")
	e.addAccount(accK, "")
	e.addAccount(accL, "")
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accL)

	if err := e.linkMember(accK, memberC); err != nil {
		t.Fatal(err)
	}
	if a := e.account(accK); a.MemberID != memberC {
		t.Fatalf("member = %q", a.MemberID)
	}
	by := audit.Actor{Type: audit.ActorUser, ID: e.id}
	want := []audit.Entry{accountEntry(by, actionAccountMemberLink, accK, map[string]string{"member": memberC})}
	wantEntries(t, e.entries(actionAccountMemberLink), want)

	for _, tc := range []struct{ name, account, member string }{
		{"has a member", accK, memberD},
		{"locked", accL, memberD},
		{"unknown", unknown, memberD},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := e.linkMember(tc.account, tc.member); !errors.Is(err, ErrMemberLinked) {
				t.Fatalf("err = %v, want ErrMemberLinked", err)
			}
		})
	}
	e.exec(`UPDATE accounts SET member_id = NULL, member_erased_at = '2026-10-01T00:00:00Z' WHERE id = ?`, accK)
	if err := e.linkMember(accK, memberD); !errors.Is(err, ErrMemberLinked) {
		t.Fatalf("erased member: err = %v, want ErrMemberLinked", err)
	}
	wantEntries(t, e.entries(actionAccountMemberLink), want)
}

func TestStatusMember(t *testing.T) {
	const memberC = "aaaaaaaa-0000-4000-8000-000000000003"
	e := newLockEnv(t)
	member := func() any {
		r := e.request("GET", "/status", nil, withCookie(e.admin))
		wantStatus(t, r, http.StatusOK, "")
		return r.body["account"].(map[string]any)["member"]
	}
	if m := member(); m != false {
		t.Fatalf("member before = %v", m)
	}
	e.addMember(memberC, "")
	if err := e.linkMember(e.id, memberC); err != nil {
		t.Fatal(err)
	}
	if m := member(); m != true {
		t.Fatalf("member after = %v", m)
	}
}
