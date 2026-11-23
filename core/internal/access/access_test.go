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
	if GroupsRead != "core.groups.read" || GroupsWrite != "core.groups.write" {
		t.Fatalf("right names changed: %q, %q", GroupsRead, GroupsWrite)
	}
	if CalendarManage != "core.calendar.manage" {
		t.Fatalf("right name changed: %q", CalendarManage)
	}
	if MailBroadcast != "core.mail.broadcast" {
		t.Fatalf("right name changed: %q", MailBroadcast)
	}
	if MailMandatory != "core.mail.mandatory" {
		t.Fatalf("right name changed: %q", MailMandatory)
	}
}

// core.mail.broadcast may be given with a scope and has no prerequisite;
// core.groups.read stays club-wide only.
func TestMailBroadcastScopable(t *testing.T) {
	if !Scopable(MailBroadcast) || len(Requires(MailBroadcast)) != 0 {
		t.Fatalf("core.mail.broadcast: scopable %v, requires %v", Scopable(MailBroadcast), Requires(MailBroadcast))
	}
	if Scopable(GroupsRead) {
		t.Fatal("core.groups.read is scopable")
	}
	// core.mail.mandatory is scopable without a prerequisite: one would
	// have to hold club-wide. It opens no page of its own.
	if !Scopable(MailMandatory) || len(Requires(MailMandatory)) != 0 || slices.Contains(ScopedAdminRights(), MailMandatory) || !slices.Contains(AdminRights(), MailMandatory) {
		t.Fatal("core.mail.mandatory: scopable without prerequisite, in AdminRights, not in ScopedAdminRights")
	}
}

func TestCoreRights(t *testing.T) {
	want := []Right{MembersRead, MembersWrite, RolesRead, RolesWrite, AccountsRead, AccountsInvite, AccountsManage, ClubWrite, SystemRead, InboxManage, ModulesManage, PrivacyManage, AIManage, TerminalUse, MCPUse, TransportApply, DepartmentsWrite, GuestsInvite, GroupsRead, GroupsWrite, CalendarManage, MembersBirthdate, MailBroadcast, MailMandatory}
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
// in web/app/src/lib/admin.ts equals AdminRights, SCOPED_ADMIN_RIGHTS
// equals ScopedAdminRights.
func TestAdminRightsMatchWebUI(t *testing.T) {
	src, err := os.ReadFile("../../../web/app/src/lib/admin.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		core []Right
	}{
		{"ADMIN_RIGHTS", AdminRights()},
		{"SCOPED_ADMIN_RIGHTS", ScopedAdminRights()},
	} {
		m := regexp.MustCompile(`(?s)export const ` + tt.name + ` = \[(.*?)\] as const;`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s not found in admin.ts", tt.name)
		}
		var web []string
		for _, q := range regexp.MustCompile(`'([a-z0-9_.]+)'`).FindAllSubmatch(m[1], -1) {
			web = append(web, string(q[1]))
		}
		var want []string
		for _, r := range tt.core {
			want = append(want, string(r))
		}
		slices.Sort(web)
		slices.Sort(want)
		if !slices.Equal(web, want) {
			t.Errorf("%s = %v, want %v", tt.name, web, want)
		}
	}
}

// A scoped administration right is an administration right that a role
// may give for a department.
func TestScopedAdminRights(t *testing.T) {
	got := ScopedAdminRights()
	if len(got) == 0 {
		t.Fatal("no scoped admin rights")
	}
	for _, r := range got {
		if !slices.Contains(AdminRights(), r) || !Scopable(r) {
			t.Errorf("scoped admin right %q is no scopable admin right", r)
		}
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

// viewer is a fake ModuleViewer: rights by account ID, guest is a
// guest, hosts are its hosts. An error field fails that one method.
type viewer struct {
	guest    string
	hosts    []string
	rights   map[string][]Right
	errGuest error
	errHosts error
	errRight error
}

func (v viewer) HasRight(_ context.Context, id string, r Right) (bool, error) {
	if v.errRight != nil {
		return false, v.errRight
	}
	return slices.Contains(v.rights[id], r), nil
}

func (v viewer) Guest(_ context.Context, id string) (bool, error) {
	return v.guest != "" && id == v.guest, v.errGuest
}

func (v viewer) GuestHosts(_ context.Context, id string) ([]string, error) {
	if v.errHosts != nil {
		return nil, v.errHosts
	}
	if id != v.guest {
		return nil, nil
	}
	return v.hosts, nil
}

func TestModuleVisibleMember(t *testing.T) {
	boom := errors.New("boom")
	for _, tc := range []struct {
		name   string
		v      viewer
		rights []string
		want   bool
		err    bool
	}{
		{"no rights", viewer{}, nil, true, false},
		{"right held", viewer{rights: map[string][]Right{"acc": {"imkerei.lesen"}}}, []string{"imkerei.schreiben", "imkerei.lesen"}, true, false},
		{"right missing", viewer{rights: map[string][]Right{"acc": {"x.y"}}}, []string{"imkerei.lesen"}, false, false},
		{"error of Guest", viewer{errGuest: boom}, nil, false, true},
		{"error of HasRight", viewer{errRight: boom}, []string{"imkerei.lesen"}, false, true},
	} {
		// Guest rights change nothing for a member.
		m := Module{ID: "imkerei", Rights: tc.rights, GuestRights: []string{"imkerei.helfen"}}
		got, err := ModuleVisible(context.Background(), tc.v, "acc", m)
		if got != tc.want || (err != nil) != tc.err {
			t.Errorf("%s: ModuleVisible = %v, %v; want %v, error %v", tc.name, got, err, tc.want, tc.err)
		}
		gr, err := GuestRights(context.Background(), tc.v, "acc", m)
		if gr == nil || len(gr) != 0 || (err != nil) != (tc.v.errGuest != nil) {
			t.Errorf("%s: GuestRights = %#v, %v; want [] for a member", tc.name, gr, err)
		}
	}
}

// Guest rights as in docs/konzept-gastkonten.md, E3: only confirmed guest
// rights of the module itself, only while a host holds a right of the
// module that is no guest right.
func TestGuestRights(t *testing.T) {
	boom := errors.New("boom")
	const guest, host, other = "guest", "host", "other"
	imkerei := Module{
		ID:          "imkerei",
		Rights:      []string{"imkerei.lesen", "imkerei.schreiben", "imkerei.helfen", "imkerei.zeigen"},
		GuestRights: []string{"imkerei.zeigen", "imkerei.helfen"},
	}
	hostReads := map[string][]Right{host: {"imkerei.lesen"}}
	for _, tc := range []struct {
		name string
		v    viewer
		m    Module
		want []string
		err  bool
	}{
		{"host with a member right", viewer{guest: guest, hosts: []string{host}, rights: hostReads}, imkerei, []string{"imkerei.helfen", "imkerei.zeigen"}, false},
		{"second host has the right", viewer{guest: guest, hosts: []string{other, host}, rights: hostReads}, imkerei, []string{"imkerei.helfen", "imkerei.zeigen"}, false},
		{"no host", viewer{guest: guest, rights: hostReads}, imkerei, []string{}, false},
		{"host without a right of the module", viewer{guest: guest, hosts: []string{other}, rights: hostReads}, imkerei, []string{}, false},
		{"host only with a guest right", viewer{guest: guest, hosts: []string{host}, rights: map[string][]Right{host: {"imkerei.helfen", "imkerei.zeigen"}}}, imkerei, []string{}, false},
		{"host with a right of another module", viewer{guest: guest, hosts: []string{host}, rights: map[string][]Right{host: {"kasse.buchen", MembersRead}}}, imkerei, []string{}, false},
		{"no guest rights", viewer{guest: guest, hosts: []string{host}, rights: hostReads}, Module{ID: "imkerei", Rights: imkerei.Rights}, []string{}, false},
		{"guest right not in rights", viewer{guest: guest, hosts: []string{host}, rights: hostReads},
			Module{ID: "imkerei", Rights: []string{"imkerei.lesen"}, GuestRights: []string{"imkerei.helfen"}}, []string{}, false},
		{"foreign prefix and core rights dropped", viewer{guest: guest, hosts: []string{host}, rights: hostReads},
			Module{ID: "imkerei", Rights: []string{"imkerei.lesen", "imkerei.helfen", "kasse.buchen", string(MembersRead)}, GuestRights: []string{"kasse.buchen", string(MembersRead), "imkerei.helfen"}},
			[]string{"imkerei.helfen"}, false},
		{"only foreign and core rights", viewer{guest: guest, hosts: []string{host}, rights: hostReads},
			Module{ID: "imkerei", Rights: []string{"imkerei.lesen", "kasse.buchen", string(MembersRead)}, GuestRights: []string{"kasse.buchen", string(MembersRead)}}, []string{}, false},
		{"module core", viewer{guest: guest, hosts: []string{host}, rights: map[string][]Right{host: {MembersRead}}},
			Module{ID: "core", Rights: []string{string(MembersRead), string(MembersWrite)}, GuestRights: []string{string(MembersWrite)}}, []string{}, false},
		{"module without ID", viewer{guest: guest, hosts: []string{host}, rights: hostReads},
			Module{Rights: imkerei.Rights, GuestRights: imkerei.GuestRights}, []string{}, false},
		{"error of Guest", viewer{guest: guest, hosts: []string{host}, rights: hostReads, errGuest: boom}, imkerei, []string{}, true},
		{"error of GuestHosts", viewer{guest: guest, hosts: []string{host}, rights: hostReads, errHosts: boom}, imkerei, []string{}, true},
		{"error of HasRight", viewer{guest: guest, hosts: []string{host}, rights: hostReads, errRight: boom}, imkerei, []string{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GuestRights(context.Background(), tc.v, guest, tc.m)
			if got == nil || !slices.Equal(got, tc.want) || (err != nil) != tc.err {
				t.Errorf("GuestRights = %#v, %v; want %#v, error %v", got, err, tc.want, tc.err)
			}
			visible, err := ModuleVisible(context.Background(), tc.v, guest, tc.m)
			if visible != (len(tc.want) > 0) || (err != nil) != tc.err {
				t.Errorf("ModuleVisible = %v, %v; want %v, error %v", visible, err, len(tc.want) > 0, tc.err)
			}
		})
	}
}

// A guest never sees a module without rights: there is no guest right.
func TestModuleVisibleGuestWithoutRights(t *testing.T) {
	v := viewer{guest: "g", hosts: []string{"h"}, rights: map[string][]Right{"h": {"x.a"}, "g": {"x.a"}}}
	for _, m := range []Module{{ID: "x"}, {ID: "x", Rights: []string{"x.a"}}} {
		if ok, err := ModuleVisible(context.Background(), v, "g", m); ok || err != nil {
			t.Errorf("%+v: ModuleVisible = %v, %v; want false", m, ok, err)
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
		{GroupsRead, []Right{MembersRead}},
		{GroupsWrite, []Right{GroupsRead}},
		{MembersBirthdate, []Right{MembersRead}},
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
