package access

import (
	"errors"
	"net/http/httptest"
	"os"
	"regexp"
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
	if InboxManage != "core.inbox.manage" {
		t.Fatalf("right name changed: %q", InboxManage)
	}
	if ModulesManage != "core.modules.manage" {
		t.Fatalf("right name changed: %q", ModulesManage)
	}
	if PrivacyManage != "core.privacy.manage" {
		t.Fatalf("right name changed: %q", PrivacyManage)
	}
	if AIManage != "core.ai.manage" {
		t.Fatalf("right name changed: %q", AIManage)
	}
	if TerminalUse != "core.terminal.use" {
		t.Fatalf("right name changed: %q", TerminalUse)
	}
	if MCPUse != "core.mcp.use" {
		t.Fatalf("right name changed: %q", MCPUse)
	}
	if TransportApply != "core.transport.apply" {
		t.Fatalf("right name changed: %q", TransportApply)
	}
	if DepartmentsWrite != "core.departments.write" {
		t.Fatalf("right name changed: %q", DepartmentsWrite)
	}
}

func TestCoreRights(t *testing.T) {
	want := []Right{MembersRead, MembersWrite, RolesRead, RolesWrite, AccountsRead, AccountsInvite, AccountsManage, ClubWrite, SystemRead, InboxManage, ModulesManage, PrivacyManage, AIManage, TerminalUse, MCPUse, TransportApply, DepartmentsWrite}
	got := CoreRights()
	if !slices.Equal(got, want) {
		t.Fatalf("CoreRights() = %v, want %v", got, want)
	}
	got[0] = "changed"
	if CoreRights()[0] != MembersRead {
		t.Fatal("CoreRights returns a shared slice")
	}
}

func TestAdminRights(t *testing.T) {
	got := AdminRights()
	if len(got) == 0 {
		t.Fatal("no admin rights")
	}
	for _, r := range got {
		if !slices.Contains(CoreRights(), r) {
			t.Errorf("admin right %q is not a core right", r)
		}
		// An explicit right is no administration: core.mcp.use is for
		// members who connect an AI application.
		if Explicit(r) {
			t.Errorf("admin right %q is explicit", r)
		}
	}
	// A new slice each call: a caller cannot change the list.
	got[0] = "changed"
	if AdminRights()[0] == "changed" {
		t.Fatal("AdminRights shares its slice")
	}
}

// The web UI opens its administration with the same rights: ADMIN_RIGHTS
// in web/app/src/lib/admin.ts equals AdminRights.
func TestAdminRightsMatchWebUI(t *testing.T) {
	src, err := os.ReadFile("../../../web/app/src/lib/admin.ts")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)export const ADMIN_RIGHTS = \[(.*?)\] as const;`).FindSubmatch(src)
	if m == nil {
		t.Fatal("ADMIN_RIGHTS not found in admin.ts")
	}
	var web []string
	for _, q := range regexp.MustCompile(`'([a-z0-9_.]+)'`).FindAllSubmatch(m[1], -1) {
		web = append(web, string(q[1]))
	}
	var want []string
	for _, r := range AdminRights() {
		want = append(want, string(r))
	}
	slices.Sort(web)
	slices.Sort(want)
	if !slices.Equal(web, want) {
		t.Fatalf("ADMIN_RIGHTS = %v, want %v", web, want)
	}
}

// Only core.mcp.use is held through roles that list it, never through admin.
func TestExplicit(t *testing.T) {
	for _, r := range CoreRights() {
		if got, want := Explicit(r), r == MCPUse; got != want {
			t.Errorf("Explicit(%q) = %v, want %v", r, got, want)
		}
	}
	if Explicit("imkerei.staende.lesen") {
		t.Error("a module right is explicit")
	}
}
