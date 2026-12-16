package roles

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

const guestTestTime = "2026-10-22T09:00:00Z"

// member adds a member and its regular account, locked if disabled.
func (f *fixture) member(memberID, accountID string, disabled bool) {
	f.t.Helper()
	f.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'Erika', 'Muster', '2020-01-01', ?, ?)`, memberID, guestTestTime, guestTestTime)
	f.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Erika', ?, ?)`, accountID, guestTestTime, memberID)
	if disabled {
		f.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'admin' WHERE id = ?`, guestTestTime, accountID)
	}
}

// guest adds a guest account, locked if disabled.
func (f *fixture) guest(id string, disabled bool) {
	f.t.Helper()
	f.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', ?, 'guest')`, id, guestTestTime)
	if disabled {
		f.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'member_left' WHERE id = ?`, guestTestTime, id)
	}
}

// relation makes helper a helper of the member host.
func (f *fixture) relation(id, host, helper string) {
	f.t.Helper()
	f.exec(`INSERT INTO helper_relations (id, host_member_id, helper_account_id, created_at) VALUES (?, ?, ?, ?)`, id, host, helper, guestTestTime)
}

func (f *fixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.st.DB().ExecContext(f.ctx, q, args...); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

// GuestHosts follows the rule of the helper directory: active guest,
// active regular host account; a member as helper has no hosts.
func TestGuestHosts(t *testing.T) {
	f := newFixture(t)
	erika, hans, locked, helper := acct("erika"), acct("hans"), acct("locked"), acct("helper")
	f.member(acct("m-erika"), erika, false)
	f.member(acct("m-hans"), hans, false)
	f.member(acct("m-locked"), locked, true)
	f.member(acct("m-helper"), helper, false)
	two, lockedHost, lockedGuest, alone := acct("g-two"), acct("g-locked-host"), acct("g-locked"), acct("g-alone")
	f.guest(two, false)
	f.guest(lockedHost, false)
	f.guest(lockedGuest, true)
	f.guest(alone, false)
	f.relation(acct("r1"), acct("m-erika"), two)
	f.relation(acct("r2"), acct("m-hans"), two)
	f.relation(acct("r3"), acct("m-locked"), lockedHost)
	f.relation(acct("r4"), acct("m-erika"), lockedGuest)
	f.relation(acct("r5"), acct("m-erika"), helper)
	for _, tc := range []struct {
		name, guest string
		want        []string
	}{
		{"two hosts", two, []string{erika, hans}},
		{"locked host account", lockedHost, []string{}},
		{"locked guest", lockedGuest, []string{}},
		{"member as helper", helper, []string{}},
		{"no relation", alone, []string{}},
		{"unknown account", acct("nobody"), []string{}},
	} {
		got, err := f.svc.GuestHosts(f.ctx, tc.guest)
		if err != nil || got == nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: GuestHosts = %#v, %v; want %#v", tc.name, got, err, tc.want)
		}
	}
}

// An error of the database is an error, never "no hosts".
func TestGuestHostsError(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	if got, err := f.svc.GuestHosts(ctx, acct("g")); err == nil || !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("GuestHosts = %#v, %v; want an error", got, err)
	}
}

// A guest with effective guest rights still holds no core right and no
// administration right, and the guest rights follow the host's rights
// (docs/konzept-gastkonten.md, section 7).
func TestGuestHoldsNoCoreRight(t *testing.T) {
	f := newFixture(t)
	f.setup()
	erika, guest := acct("erika"), acct("g-tom")
	f.member(acct("m-erika"), erika, false)
	f.guest(guest, false)
	f.relation(acct("r1"), acct("m-erika"), guest)
	f.must(f.svc.AssignAs(f.ctx, root, erika, "imker"))
	m := access.Module{
		ID:          "imkerei",
		Rights:      []string{string(rStaendeLesen), string(rStaendeSchrei), "imkerei.nachweise.drucken"},
		GuestRights: []string{"imkerei.nachweise.drucken"},
	}
	got, err := access.GuestRights(f.ctx, f.svc, guest, m)
	if err != nil || !slices.Equal(got, []string{"imkerei.nachweise.drucken"}) {
		t.Fatalf("GuestRights = %v, %v", got, err)
	}
	if ok, err := access.ModuleVisible(f.ctx, f.svc, guest, m); !ok || err != nil {
		t.Fatalf("ModuleVisible = %v, %v", ok, err)
	}
	for _, r := range append(access.CoreRights(), access.AdminRights()...) {
		if ok, err := f.svc.HasRight(f.ctx, guest, r); ok || err != nil {
			t.Errorf("HasRight(guest, %s) = %v, %v", r, ok, err)
		}
	}
	for _, r := range m.Rights {
		if ok, err := f.svc.HasRight(f.ctx, guest, access.Right(r)); ok || err != nil {
			t.Errorf("HasRight(guest, %s) = %v, %v; guest rights are never held as rights", r, ok, err)
		}
	}
	// The host loses the module right: the guest loses its guest rights.
	f.must(f.svc.UnassignAs(f.ctx, root, erika, "imker"))
	if got, err := access.GuestRights(f.ctx, f.svc, guest, m); err != nil || len(got) != 0 {
		t.Fatalf("GuestRights after the host lost the right = %v, %v", got, err)
	}
}

// HasMember is true for an account bound to a member, locked or not, and
// false for a guest, an account without member and an unknown account.
func TestHasMember(t *testing.T) {
	f := newFixture(t)
	f.member(acct("m-erika"), acct("erika"), false)
	f.member(acct("m-locked"), acct("locked"), true)
	f.guest(acct("guest"), false)
	f.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Admin', ?)`, acct("admin"), guestTestTime)
	for id, want := range map[string]bool{
		acct("erika"): true, acct("locked"): true,
		acct("guest"): false, acct("admin"): false, acct("nobody"): false,
	} {
		if got, err := f.svc.HasMember(f.ctx, id); err != nil || got != want {
			t.Errorf("HasMember(%s) = %v, %v; want %v", id, got, err, want)
		}
	}
	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	if got, err := f.svc.HasMember(ctx, acct("erika")); err == nil || got {
		t.Errorf("HasMember with a cancelled context = %v, %v; want false and an error", got, err)
	}
}
