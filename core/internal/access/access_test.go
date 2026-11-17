package access

import (
	"context"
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
	if GuestsInvite != "core.guests.invite" {
		t.Fatalf("right name changed: %q", GuestsInvite)
	}
}

func TestCoreRights(t *testing.T) {
	want := []Right{MembersRead, MembersWrite, RolesRead, RolesWrite, AccountsRead, AccountsInvite, AccountsManage, ClubWrite, SystemRead, InboxManage, ModulesManage, PrivacyManage, AIManage, TerminalUse, MCPUse, TransportApply, DepartmentsWrite, GuestsInvite}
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

// Inviting guests is a member's right, not administration, and admin
// holds it.
func TestGuestsInvite(t *testing.T) {
	if slices.Contains(AdminRights(), GuestsInvite) || Explicit(GuestsInvite) {
		t.Fatal("core.guests.invite must be no admin right and not explicit")
	}
}

type viewer struct {
	guest  bool
	rights []Right
	err    error
}

func (v viewer) HasRight(_ context.Context, _ string, r Right) (bool, error) {
	return slices.Contains(v.rights, r), v.err
}

func (v viewer) Guest(context.Context, string) (bool, error) { return v.guest, v.err }

func TestModuleVisible(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name   string
		v      viewer
		rights []string
		want   bool
		err    bool
	}{
		{"no rights, member", viewer{}, nil, true, false},
		{"no rights, guest", viewer{guest: true}, nil, false, false},
		{"right held", viewer{rights: []Right{"imkerei.lesen"}}, []string{"imkerei.schreiben", "imkerei.lesen"}, true, false},
		{"right missing", viewer{rights: []Right{"x.y"}}, []string{"imkerei.lesen"}, false, false},
		{"guest with the right", viewer{guest: true, rights: []Right{"imkerei.lesen"}}, []string{"imkerei.lesen"}, false, false},
		{"error", viewer{err: boom}, nil, false, true},
	} {
		got, err := ModuleVisible(context.Background(), tc.v, "acc", tc.rights)
		if got != tc.want || (err != nil) != tc.err {
			t.Errorf("%s: ModuleVisible = %v, %v; want %v, error %v", tc.name, got, err, tc.want, tc.err)
		}
	}
}

func TestRequires(t *testing.T) {
	core := CoreRights()
	for _, r := range core {
		for _, q := range Requires(r) {
			if !slices.Contains(core, q) {
				t.Errorf("Requires(%s) has %s, which is not a core right", r, q)
			}
			if q == r {
				t.Errorf("Requires(%s) has itself", r)
			}
		}
	}
	// No cycles: a depth-first walk never meets a right on its own path.
	state := map[Right]int{}
	var visit func(r Right, path []Right)
	visit = func(r Right, path []Right) {
		switch state[r] {
		case 1:
			t.Fatalf("cycle: %v -> %s", path, r)
		case 2:
			return
		}
		state[r] = 1
		for _, q := range Requires(r) {
			visit(q, append(path, r))
		}
		state[r] = 2
	}
	for _, r := range core {
		visit(r, nil)
	}

	for _, tc := range []struct {
		right Right
		want  []Right
	}{
		{MembersWrite, []Right{MembersRead}},
		{RolesWrite, []Right{RolesRead}},
		{AccountsInvite, []Right{AccountsRead}},
		{AccountsManage, []Right{AccountsRead}},
		{MembersRead, nil},
		{MCPUse, nil},
		{"imkerei.staende.schreiben", nil},
	} {
		if got := Requires(tc.right); !slices.Equal(got, tc.want) {
			t.Errorf("Requires(%s) = %v, want %v", tc.right, got, tc.want)
		}
	}
	got := Requires(MembersWrite)
	got[0] = "changed"
	if Requires(MembersWrite)[0] != MembersRead {
		t.Fatal("Requires returns a shared slice")
	}
}
