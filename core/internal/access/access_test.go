package access

import (
	"errors"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestDenyAll(t *testing.T) {
	for _, right := range []Right{MembersRead, MembersWrite, "anything"} {
		t.Run(string(right), func(t *testing.T) {
			p, err := DenyAll{}.Authorize(httptest.NewRequest("GET", "/", nil), right)
			if !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("err = %v, want ErrUnauthenticated", err)
			}
			if p != (Principal{}) {
				t.Fatalf("principal = %+v, want zero", p)
			}
		})
	}
}

func TestRightNames(t *testing.T) {
	if MembersRead != "core.members.read" || MembersWrite != "core.members.write" {
		t.Fatalf("right names changed: %q, %q", MembersRead, MembersWrite)
	}
	if RolesRead != "core.roles.read" || RolesWrite != "core.roles.write" {
		t.Fatalf("right names changed: %q, %q", RolesRead, RolesWrite)
	}
	if AccountsRead != "core.accounts.read" || AccountsInvite != "core.accounts.invite" || AccountsManage != "core.accounts.manage" {
		t.Fatalf("right names changed: %q, %q, %q", AccountsRead, AccountsInvite, AccountsManage)
	}
	if ClubWrite != "core.club.write" {
		t.Fatalf("right name changed: %q", ClubWrite)
	}
	if SystemRead != "core.system.read" {
		t.Fatalf("right name changed: %q", SystemRead)
	}
}

func TestCoreRights(t *testing.T) {
	want := []Right{MembersRead, MembersWrite, RolesRead, RolesWrite, AccountsRead, AccountsInvite, AccountsManage, ClubWrite, SystemRead}
	got := CoreRights()
	if !slices.Equal(got, want) {
		t.Fatalf("CoreRights() = %v, want %v", got, want)
	}
	got[0] = "changed"
	if CoreRights()[0] != MembersRead {
		t.Fatal("CoreRights returns a shared slice")
	}
}
