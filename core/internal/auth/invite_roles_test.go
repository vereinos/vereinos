package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

const depX = "00000000-0000-4000-8000-0000000000d1"

// fakeInviteRoles stands in for package roles: it records the calls,
// refuses roles in refuse, leaves out roles in skip and stores granted
// roles in a table of its own, in the transaction it gets.
type fakeInviteRoles struct {
	checks, grants []string
	refuse         map[string]bool
	skip           map[string]string
	fail           error
}

func (f *fakeInviteRoles) CheckTx(_ context.Context, tx *sql.Tx, by audit.Actor, rs []InviteRole) error {
	if tx == nil {
		return errors.New("check outside a transaction")
	}
	f.checks = append(f.checks, by.ID+" "+inviteRolesDetail(rs))
	for _, r := range rs {
		if r.RoleID == "fehlt" {
			return &ValidationError{Fields: map[string]string{"roles": "unknown_role"}}
		}
		if f.refuse[r.RoleID] {
			return access.ErrForbidden
		}
	}
	return nil
}

func (f *fakeInviteRoles) GrantTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, inviteID string, rs []InviteRole) ([]SkippedInviteRole, error) {
	if tx == nil {
		return nil, errors.New("grant outside a transaction")
	}
	f.grants = append(f.grants, by.ID+" "+inviteRolesDetail(rs))
	if f.fail != nil {
		return nil, f.fail
	}
	var skipped []SkippedInviteRole
	for _, r := range rs {
		if f.refuse[r.RoleID] {
			return nil, access.ErrForbidden
		}
		if reason := f.skip[r.RoleID]; reason != "" {
			skipped = append(skipped, SkippedInviteRole{r, reason})
			continue
		}
		// The account exists in tx already.
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE id = ?`, accountID).Scan(&n); err != nil || n != 1 {
			return nil, fmt.Errorf("account %d: %v", n, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`,
			accountID, r.RoleID); err != nil {
			return nil, err
		}
	}
	return skipped, nil
}

// newRoleInvEnv is an invEnv whose administrator may also write roles,
// with the fake roles and the roles kasse and lesen in the database.
func newRoleInvEnv(t *testing.T) (*invEnv, *fakeInviteRoles) {
	t.Helper()
	e := newInvEnv(t)
	e.authz.rights[e.id] = append(e.authz.rights[e.id], access.RolesWrite)
	f := &fakeInviteRoles{refuse: map[string]bool{}, skip: map[string]string{}}
	e.svc.SetInviteRoles(f)
	for _, id := range []string{"kasse", "lesen"} {
		e.exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES (?, ?, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, id, id)
	}
	return e, f
}

func roleList(rs ...string) []map[string]string {
	out := []map[string]string{}
	for _, r := range rs {
		role, dep, _ := strings.Cut(r, "@")
		m := map[string]string{"role": role}
		if dep != "" {
			m["department"] = dep
		}
		out = append(out, m)
	}
	return out
}

func (e *invEnv) inviteRoles(member string, roles ...string) response {
	e.t.Helper()
	return e.accounts("POST", "/invites", map[string]any{"member_id": member, "roles": roleList(roles...)}, e.admin)
}

// Creating an invitation with roles needs access.RolesWrite, a fresh
// session, the right to assign each role and at most MaxInviteRoles;
// a refusal stores nothing (AC 2).
func TestInviteWithRolesRefused(t *testing.T) {
	tests := []struct {
		name   string
		prep   func(e *invEnv, f *fakeInviteRoles)
		roles  []string
		status int
		code   string
	}{
		{"without core.roles.write", func(e *invEnv, _ *fakeInviteRoles) {
			e.authz.rights[e.id] = []access.Right{access.AccountsRead, access.AccountsInvite}
		}, []string{"kasse"}, http.StatusForbidden, "forbidden"},
		{"stale session", func(e *invEnv, _ *fakeInviteRoles) { e.clock.advance(ReauthWindow + time.Minute) },
			[]string{"kasse"}, http.StatusForbidden, "reauth_required"},
		{"role beyond reach", func(_ *invEnv, f *fakeInviteRoles) { f.refuse["kasse"] = true },
			[]string{"lesen", "kasse"}, http.StatusForbidden, "forbidden"},
		{"unknown role", nil, []string{"fehlt"}, http.StatusBadRequest, "invalid"},
		{"malformed role", nil, []string{"Kasse!"}, http.StatusBadRequest, "invalid"},
		{"malformed department", nil, []string{"kasse@fb"}, http.StatusBadRequest, "invalid"},
		{"too many", nil, []string{"r01", "r02", "r03", "r04", "r05", "r06", "r07", "r08", "r09", "r10", "r11"}, http.StatusBadRequest, "invalid"},
		{"without the roles service", func(e *invEnv, _ *fakeInviteRoles) { e.svc.SetInviteRoles(nil) },
			[]string{"kasse"}, http.StatusForbidden, "forbidden"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, f := newRoleInvEnv(t)
			if tt.prep != nil {
				tt.prep(e, f)
			}
			r := e.inviteRoles(memberA, tt.roles...)
			wantStatus(t, r, tt.status, tt.code)
			if n, m := e.count("invitations"), e.count("invite_roles"); n != 0 || m != 0 {
				t.Fatalf("refused: %d invitations, %d roles stored", n, m)
			}
			if got := e.entries("invite."); len(got) != 0 {
				t.Fatalf("entries = %v", got)
			}
		})
	}
}

// An invitation with roles stores them, lists them, names only ids in the
// audit log, and redeeming assigns exactly these roles in the transaction
// that creates the account (AC 1, 4).
func TestInviteWithRolesRedeemed(t *testing.T) {
	logs := captureSlog(t)
	e, f := newRoleInvEnv(t)
	r := e.inviteRoles(memberA, "kasse", "lesen@"+depX, "kasse")
	wantStatus(t, r, http.StatusCreated, "")
	inviteID := r.str("id")
	if want := "[map[role:kasse] map[department:" + depX + " role:lesen]]"; fmt.Sprint(r.body["roles"]) != want {
		t.Fatalf("roles = %v, want %s", r.body["roles"], want)
	}
	if want := []string{e.id + " kasse,lesen@" + depX}; !slices.Equal(f.checks, want) {
		t.Fatalf("checks = %v, want %v", f.checks, want)
	}
	list := e.accounts("GET", "/invites", nil, e.admin)
	invites, _ := list.body["invites"].([]any)
	if len(invites) != 1 || fmt.Sprint(invites[0].(map[string]any)["roles"]) != fmt.Sprint(r.body["roles"]) {
		t.Fatalf("invites = %v", list.body["invites"])
	}
	created := e.entries("invite.create")
	if len(created) != 1 || created[0].Details["roles"] != "kasse,lesen@"+depX || created[0].Details["invite"] != inviteID {
		t.Fatalf("invite.create = %+v", created)
	}

	token := strings.TrimPrefix(r.str("link"), testOrigin+InvitePath+"#")
	res := e.accept(token, "Anna Kasse")
	wantStatus(t, res, http.StatusOK, "")
	acc, _ := res.body["account"].(map[string]any)
	accID, _ := acc["id"].(string)
	if want := []string{e.id + " kasse,lesen@" + depX}; !slices.Equal(f.grants, want) {
		t.Fatalf("grants = %v, want %v", f.grants, want)
	}
	var held int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM role_assignments WHERE principal_id = ?`, accID).Scan(&held); err != nil || held != 2 {
		t.Fatalf("assignments %d (%v)", held, err)
	}
	if e.count("invite_roles") != 0 || e.count("invitations") != 0 {
		t.Fatal("the invitation or its roles are left")
	}
	for _, name := range []string{"Anna", "Erika", "Mustermann"} {
		if strings.Contains(logs.String(), name) {
			t.Fatalf("logs name %q:\n%s", name, logs)
		}
	}
}

// Redeeming checks the roles again against the inviting account: a role
// it may no longer give, a missing roles service or a gone inviting
// account refuse with invite_rights_changed and create nothing; a role
// left out is recorded; any other error rolls back (AC 3).
func TestInviteWithRolesRedeemChecksAgain(t *testing.T) {
	tests := []struct {
		name     string
		change   func(e *invEnv, f *fakeInviteRoles)
		status   int
		code     string
		accounts int
		skipped  []string
	}{
		{"unchanged", func(*invEnv, *fakeInviteRoles) {}, http.StatusOK, "", 2, nil},
		{"reach lost", func(_ *invEnv, f *fakeInviteRoles) { f.refuse["kasse"] = true }, http.StatusConflict, "invite_rights_changed", 1, nil},
		{"inviting account gone", func(e *invEnv, _ *fakeInviteRoles) { e.exec(`UPDATE invitations SET invited_by = NULL`) },
			http.StatusConflict, "invite_rights_changed", 1, nil},
		{"without the roles service", func(e *invEnv, _ *fakeInviteRoles) { e.svc.SetInviteRoles(nil) },
			http.StatusConflict, "invite_rights_changed", 1, nil},
		{"role deleted", func(_ *invEnv, f *fakeInviteRoles) { f.skip["kasse"] = "role_deleted" }, http.StatusOK, "", 2,
			[]string{"invite.role_skipped kasse role_deleted"}},
		{"failure", func(_ *invEnv, f *fakeInviteRoles) { f.fail = errors.New("disk full") }, http.StatusInternalServerError, "", 1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, f := newRoleInvEnv(t)
			r := e.inviteRoles(memberA, "kasse")
			wantStatus(t, r, http.StatusCreated, "")
			token := strings.TrimPrefix(r.str("link"), testOrigin+InvitePath+"#")
			tt.change(e, f)
			res := e.accept(token, "Anna")
			wantStatus(t, res, tt.status, tt.code)
			if n := e.count("accounts"); n != tt.accounts {
				t.Fatalf("accounts = %d, want %d", n, tt.accounts)
			}
			if tt.status != http.StatusOK {
				if e.count("invitations") != 1 || e.count("invite_roles") != 1 || e.count("role_assignments") != 0 || len(e.entries("account.")) != 0 {
					t.Fatalf("refused, but changed: invitations %d, invite roles %d, assignments %d", e.count("invitations"), e.count("invite_roles"), e.count("role_assignments"))
				}
				return
			}
			var got []string
			for _, en := range e.entries(actionInviteRoleSkipped) {
				got = append(got, en.Action+" "+en.Details["role"]+" "+en.Details["reason"])
			}
			if !slices.Equal(got, tt.skipped) {
				t.Fatalf("skipped = %v, want %v", got, tt.skipped)
			}
		})
	}
}

// Revoking, replacing, the purge of expired invitations and erasing the
// member delete the roles of an invitation (AC 4).
func TestInviteRolesGoWithTheInvitation(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		end  func(e *invEnv, id string)
	}{
		{"revoked", func(e *invEnv, id string) {
			wantStatus(e.t, e.accounts("DELETE", "/invites/"+id, nil, e.admin), http.StatusNoContent, "")
		}},
		{"replaced", func(e *invEnv, _ string) {
			wantStatus(e.t, e.accounts("POST", "/invites", map[string]string{"member_id": memberA}, e.admin), http.StatusCreated, "")
		}},
		{"expired", func(e *invEnv, _ string) {
			e.clock.advance(InviteTTL)
			if _, err := e.svc.PurgeExpired(ctx); err != nil {
				e.t.Fatal(err)
			}
		}},
		{"member erased", func(e *invEnv, _ string) { e.exec(`DELETE FROM members WHERE id = ?`, memberA) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newRoleInvEnv(t)
			r := e.inviteRoles(memberA, "kasse", "lesen")
			wantStatus(t, r, http.StatusCreated, "")
			if e.count("invite_roles") != 2 {
				t.Fatalf("invite roles = %d", e.count("invite_roles"))
			}
			tt.end(e, r.str("id"))
			if n := e.count("invite_roles"); n != 0 {
				t.Fatalf("%d invite roles left", n)
			}
		})
	}
}
