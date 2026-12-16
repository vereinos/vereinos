package auth

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// fakeRoles stands in for roles.Service on the same database: it moves
// rows of role_assignments without rights checks unless told to fail.
type fakeRoles struct {
	db           *sql.DB
	removeErr    error
	mayRemoveErr error
	mayErr       error
	assignErr    error
	removed      []string
	mayAssigned  [][]string
}

func (f *fakeRoles) RemovePrincipal(ctx context.Context, _ audit.Actor, id string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removed = append(f.removed, id)
	_, err := f.db.ExecContext(ctx, `DELETE FROM role_assignments WHERE principal_id = ?`, id)
	return err
}

func (f *fakeRoles) RolesOf(ctx context.Context, id string) ([]string, error) {
	rows, err := f.db.QueryContext(ctx, `SELECT role_id FROM role_assignments WHERE principal_id = ? ORDER BY role_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (f *fakeRoles) MayRemove(context.Context, audit.Actor, string) error { return f.mayRemoveErr }

func (f *fakeRoles) MayAssign(_ context.Context, _ audit.Actor, ids []string) error {
	f.mayAssigned = append(f.mayAssigned, slices.Clone(ids))
	return f.mayErr
}

func (f *fakeRoles) AssignAs(ctx context.Context, _ audit.Actor, id, role string) error {
	if f.assignErr != nil {
		return f.assignErr
	}
	_, err := f.db.ExecContext(ctx, `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-10-22T09:00:00Z')`, id, role)
	return err
}

// lockEnv is an env whose first account (admin) holds every account right,
// with a fake role manager.
type lockEnv struct {
	*invEnv
	roles *fakeRoles
}

func newLockEnv(t *testing.T) *lockEnv {
	t.Helper()
	fr := &fakeRoles{}
	e := newInvEnvWith(t, func(o *Options) { o.Roles = fr })
	fr.db = e.st.DB()
	e.authz.rights[e.id] = append(e.authz.rights[e.id], access.AccountsManage)
	e.exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('kasse', 'Kasse', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	return &lockEnv{invEnv: e, roles: fr}
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

// addAccount inserts an account for member ("" for none) with a session
// and the given roles.
func (e *lockEnv) addAccount(id, member string, roles ...string) {
	e.t.Helper()
	var m any
	if member != "" {
		m = member
	}
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Konto', '2026-10-01T00:00:00Z', ?)`, id, m)
	e.exec(`INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at, verified_at)
		VALUES (?, randomblob(32), ?, '2026-10-22T09:00:00Z', '2026-10-22T09:00:00Z', '2026-10-22T21:00:00Z', '2026-10-22T09:00:00Z')`, newID(), id)
	for _, r := range roles {
		e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-10-01T00:00:00Z')`, id, r)
	}
}

func (e *lockEnv) account(id string) Account {
	e.t.Helper()
	a, err := e.svc.Account(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

const (
	accK = "bbbbbbbb-0000-4000-8000-000000000001"
	accL = "bbbbbbbb-0000-4000-8000-000000000002"
)

func TestLockAPIErrors(t *testing.T) {
	e := newLockEnv(t)
	e.addAccount(accK, "", "kasse")
	other := e.login() // a second session of the admin, for the reauth test

	// Refused by the check before the roles are remembered, and refused
	// only by RemovePrincipal (roles changed after the check): either way
	// nothing is remembered.
	noneRemembered := func(when string) {
		t.Helper()
		if n := e.count("account_locked_roles"); n != 0 {
			t.Fatalf("%s: %d remembered roles", when, n)
		}
		accs, _ := e.accounts("GET", "", nil, e.admin).body["accounts"].([]any)
		for _, a := range accs {
			if m := a.(map[string]any); fmt.Sprint(m["locked_roles"]) != "[]" {
				t.Fatalf("%s: account %v", when, m)
			}
		}
	}
	for _, refuse := range []*error{&e.roles.mayRemoveErr, &e.roles.removeErr} {
		*refuse = access.ErrForbidden
		wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusForbidden, "forbidden")
		noneRemembered("after 403")
		*refuse = fmt.Errorf("wrapped: %w", ErrLastAdmin)
		wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusConflict, "last_admin")
		noneRemembered("after 409")
		*refuse = nil
	}
	e.roles.removeErr = fmt.Errorf("wrapped: %w", ErrLastAdmin)
	wantStatus(t, e.accounts("DELETE", "/"+accK, nil, e.admin), http.StatusConflict, "last_admin")
	e.roles.removeErr = nil
	if a := e.account(accK); a.Disabled() || e.count("sessions") != 3 {
		t.Fatalf("refused lock changed the account: %+v, sessions %d", a, e.count("sessions"))
	}

	for _, tc := range []struct {
		name, method, path string
		status             int
		code               string
	}{
		{"unknown", "POST", "/bbbbbbbb-0000-4000-8000-0000000000ff/lock", 404, "not_found"},
		{"invalid id", "POST", "/not-an-id/unlock", 404, "not_found"},
		{"invalid id delete", "DELETE", "/x", 404, "not_found"},
		{"invites without id", "DELETE", "/invites", 404, "not_found"},
		{"self lock", "POST", "/" + e.id + "/lock", 409, "self"},
		{"self delete", "DELETE", "/" + e.id, 409, "self"},
		{"self unlock", "POST", "/" + e.id + "/unlock", 409, "self"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantStatus(t, e.accounts(tc.method, tc.path, nil, e.admin), tc.status, tc.code)
		})
	}

	// Without the right, without a session, without fresh confirmation.
	e.authz.rights[e.id] = []access.Right{access.AccountsRead, access.AccountsInvite}
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusForbidden, "forbidden")
	wantStatus(t, e.accounts("DELETE", "/"+accK, nil, e.admin), http.StatusForbidden, "forbidden")
	e.authz.rights[e.id] = append(e.authz.rights[e.id], access.AccountsManage)
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, nil), http.StatusUnauthorized, "unauthenticated")
	e.clock.advance(ReauthWindow + time.Second)
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, other), http.StatusForbidden, "reauth_required")
	// Reauth comes before the account lookup.
	wantStatus(t, e.accounts("POST", "/bbbbbbbb-0000-4000-8000-0000000000ff/lock", nil, other), http.StatusForbidden, "reauth_required")
	if len(e.roles.removed) != 0 || len(e.entries("account.")) != 0 {
		t.Fatalf("refused requests changed something: removed %v, entries %v", e.roles.removed, e.entries("account."))
	}
}

func TestLockUnlockDelete(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "kasse")
	e.exec(`INSERT INTO recovery_tokens (token_hash, account_id, created_at, expires_at) VALUES (randomblob(32), ?, '2026-10-22T09:00:00Z', '2026-10-22T09:30:00Z')`, accK)

	r := e.accounts("POST", "/"+accK+"/lock", nil, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	if r.str("status") != "disabled" || r.str("disabled_reason") != "admin" || r.str("disabled_at") != "2026-10-22T09:00:00Z" ||
		fmt.Sprint(r.body["locked_roles"]) != "[kasse]" {
		t.Fatalf("lock answer = %v", r.body)
	}
	var sessions, tokens, assignments int
	if err := e.st.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM sessions WHERE account_id = ?1), (SELECT COUNT(*) FROM recovery_tokens WHERE account_id = ?1),
		(SELECT COUNT(*) FROM role_assignments WHERE principal_id = ?1)`, accK).Scan(&sessions, &tokens, &assignments); err != nil {
		t.Fatal(err)
	}
	if sessions+tokens+assignments != 0 {
		t.Fatalf("after lock: sessions %d, recovery tokens %d, roles %d", sessions, tokens, assignments)
	}
	want := []audit.Entry{accountEntry(audit.Actor{Type: audit.ActorUser, ID: e.id}, actionAccountLock, accK, map[string]string{"reason": "admin", "sessions_ended": "1"})}
	if got := e.entries("account."); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}

	// Again: no change, no entry; the list stays.
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusOK, "")
	if n := len(e.entries("account.")); n != 1 {
		t.Fatalf("account entries after second lock = %d", n)
	}
	list := e.accounts("GET", "", nil, e.admin)
	accs, _ := list.body["accounts"].([]any)
	if len(accs) != 2 || fmt.Sprint(accs[0].(map[string]any)["locked_roles"]) != "[kasse]" || accs[1].(map[string]any)["status"] != "active" {
		t.Fatalf("accounts = %v", list.body)
	}

	// Unlock: unknown role, too many, forbidden, then restore.
	r = e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": []string{"admin"}}, e.admin)
	wantStatus(t, r, http.StatusBadRequest, "invalid")
	if fmt.Sprint(r.body["fields"]) != "map[restore_roles:not_locked]" {
		t.Fatalf("fields = %v", r.body["fields"])
	}
	many := make([]string, maxRestoreRoles+1)
	for i := range many {
		many[i] = fmt.Sprintf("r%02d", i)
	}
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": many}, e.admin), http.StatusBadRequest, "invalid")
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore": []string{}}, e.admin), http.StatusBadRequest, "invalid_body")
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", "x", e.admin, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }),
		http.StatusUnsupportedMediaType, "unsupported_media_type")
	e.roles.mayErr = access.ErrForbidden
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": []string{"kasse"}}, e.admin), http.StatusForbidden, "forbidden")
	if !e.account(accK).Disabled() {
		t.Fatal("forbidden unlock unlocked the account")
	}
	e.roles.mayErr = nil
	e.roles.assignErr = errors.New("boom")
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": []string{"kasse"}}, e.admin), http.StatusInternalServerError, "internal")
	if a := e.account(accK); a.Disabled() {
		t.Fatal("unlock with failing assign left the account locked")
	}
	if got, _ := e.svc.lockedRoles(ctx, accK); fmt.Sprint(got) != "[kasse]" {
		t.Fatalf("locked roles after failing assign = %v, want kept", got)
	}
	// Lock again and restore for real.
	e.roles.assignErr = nil
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusOK, "")
	r = e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": []string{"kasse"}}, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	if r.str("status") != "active" || r.body["disabled_at"] != nil || fmt.Sprint(r.body["locked_roles"]) != "[]" {
		t.Fatalf("unlock answer = %v", r.body)
	}
	if held, _ := e.roles.RolesOf(ctx, accK); fmt.Sprint(held) != "[kasse]" {
		t.Fatalf("roles after unlock = %v", held)
	}
	unlocks := e.entries(actionAccountUnlock)
	if len(unlocks) != 2 || unlocks[1].Details["roles"] != "kasse" {
		t.Fatalf("unlock entries = %v", unlocks)
	}
	// Unlocking an active account changes nothing; an empty body works.
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", nil, e.admin, func(r *http.Request) { r.Header.Del("Content-Type") }), http.StatusOK, "")
	if n := len(e.entries(actionAccountUnlock)); n != 2 {
		t.Fatalf("unlock entries = %d", n)
	}

	// Delete: roles go first, then the account with everything.
	wantStatus(t, e.accounts("DELETE", "/"+accK, nil, e.admin), http.StatusNoContent, "")
	if _, err := e.svc.Account(ctx, accK); !errors.Is(err, ErrNotFound) {
		t.Fatalf("account after delete: %v", err)
	}
	deletes := e.entries(actionAccountDelete)
	if len(deletes) != 1 || deletes[0].Details["reason"] != "admin" || deletes[0].Target.ID != accK {
		t.Fatalf("delete entries = %v", deletes)
	}
	// The member can be invited again.
	e.invite(memberA)
}

// An account of a member who left can only be unlocked if the member has
// not left; reason member_left is final.
func TestUnlockMemberLeft(t *testing.T) {
	e := newLockEnv(t)
	e.addMember("aaaaaaaa-0000-4000-8000-000000000003", "2026-10-22")
	e.addAccount(accK, "aaaaaaaa-0000-4000-8000-000000000003")
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'member_left' WHERE id = ?`, accK)
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", nil, e.admin), http.StatusConflict, "member_left")
	// Locked by the administration, but the member has left meanwhile.
	e.addAccount(accL, memberA)
	e.exec(`UPDATE members SET left_on = '2026-10-21' WHERE id = ?`, memberA)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accL)
	wantStatus(t, e.accounts("POST", "/"+accL+"/unlock", nil, e.admin), http.StatusConflict, "member_left")
	if !e.account(accL).Disabled() {
		t.Fatal("account unlocked")
	}
}

// An account whose member leaves in the future can be unlocked, but gets
// no role back: on the leaving day its roles would end without a further
// check (migration 0026). The rights check comes first; a refusal changes
// nothing.
func TestUnlockMemberLeaving(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "kasse")
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusOK, "")
	e.exec(`UPDATE members SET left_on = '2026-12-31' WHERE id = ?`, memberA)
	before := len(e.entries("account."))

	e.roles.mayErr = access.ErrForbidden
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": []string{"kasse"}}, e.admin), http.StatusForbidden, "forbidden")
	e.roles.mayErr = nil
	r := e.accounts("POST", "/"+accK+"/unlock", map[string]any{"restore_roles": []string{"kasse"}}, e.admin)
	wantStatus(t, r, http.StatusBadRequest, "invalid")
	if fmt.Sprint(r.body["fields"]) != "map[restore_roles:member_leaving]" {
		t.Fatalf("fields = %v", r.body["fields"])
	}
	if !e.account(accK).Disabled() || len(e.entries("account.")) != before {
		t.Fatal("refused unlock changed something")
	}
	if got, _ := e.svc.lockedRoles(ctx, accK); fmt.Sprint(got) != "[kasse]" {
		t.Fatalf("locked roles after refused unlock = %v, want kept", got)
	}

	// Without roles the account is unlocked.
	r = e.accounts("POST", "/"+accK+"/unlock", nil, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	if r.str("status") != "active" {
		t.Fatalf("unlock answer = %v", r.body)
	}
	if held, _ := e.roles.RolesOf(ctx, accK); len(held) != 0 {
		t.Fatalf("roles after unlock = %v", held)
	}
}

// Leaving locks accounts from the leaving day on, with a fixed clock; an
// account locked by the administration turns into member_left and forgets
// its roles; the last admin account is skipped without an ID in the log.
func TestLockLeftMembers(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	const (
		memberC = "aaaaaaaa-0000-4000-8000-000000000003"
		accM    = "bbbbbbbb-0000-4000-8000-000000000003"
	)
	e.addMember(memberC, "")
	e.addAccount(accK, memberA, "kasse")
	e.addAccount(accL, memberB)
	e.addAccount(accM, memberC)
	e.exec(`UPDATE members SET left_on = '2026-10-23' WHERE id = ?`, memberA) // tomorrow
	e.exec(`UPDATE members SET left_on = '2026-10-22' WHERE id = ?`, memberB) // today
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accM)
	e.exec(`INSERT INTO account_locked_roles (account_id, role_id) VALUES (?, 'kasse')`, accM)
	e.exec(`UPDATE members SET left_on = '2026-09-30' WHERE id = ?`, memberC)

	n, err := e.svc.LockLeftMembers(ctx)
	if err != nil || n != 2 {
		t.Fatalf("LockLeftMembers = %d, %v; want 2", n, err)
	}
	if a := e.account(accK); a.Disabled() {
		t.Fatal("account of a member leaving tomorrow is locked today")
	}
	if a := e.account(accL); a.DisabledReason != DisabledMemberLeft {
		t.Fatalf("account of a member who left today: %+v", a)
	}
	if a := e.account(accM); a.DisabledReason != DisabledMemberLeft {
		t.Fatalf("admin-locked account of a member who left: %+v", a)
	}
	if got, _ := e.svc.lockedRoles(ctx, accM); len(got) != 0 {
		t.Fatalf("remembered roles after leaving = %v", got)
	}
	e.clock.advance(24 * time.Hour)
	if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 1 {
		t.Fatalf("LockLeftMembers on the leaving day = %d, %v; want 1", n, err)
	}
	// Leaving remembers nothing.
	if a := e.account(accK); a.DisabledReason != DisabledMemberLeft {
		t.Fatalf("account on the leaving day: %+v", a)
	}
	if got, _ := e.svc.lockedRoles(ctx, accK); len(got) != 0 {
		t.Fatalf("leaving remembered roles %v", got)
	}
	for _, en := range e.entries(actionAccountLock) {
		if en.Details["reason"] != DisabledMemberLeft || en.Actor != systemAccounts {
			t.Errorf("lock entry %+v", en)
		}
	}
	if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 0 {
		t.Fatalf("third run = %d, %v; want 0", n, err)
	}

	// The last admin is skipped and tried again on every run.
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	const accN = "bbbbbbbb-0000-4000-8000-000000000004"
	e.addMember("aaaaaaaa-0000-4000-8000-000000000004", "2026-01-01")
	e.addAccount(accN, "aaaaaaaa-0000-4000-8000-000000000004")
	e.roles.removeErr = ErrLastAdmin
	for range 2 {
		if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 0 {
			t.Fatalf("LockLeftMembers with the last admin = %d, %v", n, err)
		}
	}
	if e.account(accN).Disabled() {
		t.Fatal("last admin locked")
	}
	skipped := e.entries(actionAccountLockSkipped)
	if len(skipped) != 2 || skipped[0].Details["reason"] != reasonLastAdmin || skipped[0].Target.ID != accN || skipped[0].Actor != systemAccounts {
		t.Fatalf("lock_skipped entries = %v", skipped)
	}
	if !strings.Contains(logs.String(), "skipped=1") || strings.Contains(logs.String(), accN) || strings.Contains(logs.String(), "aaaaaaaa") {
		t.Fatalf("log = %s", logs.String())
	}
	// Other errors are joined and counted, the run goes on.
	e.roles.removeErr = errors.New("boom")
	if _, err := e.svc.LockLeftMembers(ctx); err == nil {
		t.Fatal("LockLeftMembers hid an error")
	}
}

// A lock that failed after the roles were withdrawn can be repeated and
// keeps the remembered roles.
func TestLockRepeatAfterPartialFailure(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, "", "kasse")
	e.exec(`CREATE TRIGGER test_fail_lock BEFORE UPDATE OF disabled_at ON accounts BEGIN SELECT RAISE(ABORT, 'test: lock fails'); END`)
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusInternalServerError, "internal")
	if held, _ := e.roles.RolesOf(ctx, accK); len(held) != 0 || e.account(accK).Disabled() {
		t.Fatalf("after partial failure: roles %v, account %+v", held, e.account(accK))
	}
	e.exec(`DROP TRIGGER test_fail_lock`)
	// The account is active: GET shows no remembered roles, the row stays.
	accs, _ := e.accounts("GET", "", nil, e.admin).body["accounts"].([]any)
	for _, a := range accs {
		if m := a.(map[string]any); fmt.Sprint(m["locked_roles"]) != "[]" {
			t.Fatalf("active account after partial failure: %v", m)
		}
	}
	// A refused lock in between drops only the roles it added.
	e.exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('vorstand', 'Vorstand', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'vorstand', '2026-10-22T09:00:00Z')`, accK)
	e.roles.removeErr = access.ErrForbidden
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusForbidden, "forbidden")
	e.roles.removeErr = nil
	var kept string
	if err := e.st.DB().QueryRow(`SELECT group_concat(role_id) FROM account_locked_roles WHERE account_id = ?`, accK).Scan(&kept); err != nil || kept != "kasse" {
		t.Fatalf("remembered roles after the refused lock = %q, %v", kept, err)
	}
	r := e.accounts("POST", "/"+accK+"/lock", nil, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	if fmt.Sprint(r.body["locked_roles"]) != "[kasse vorstand]" {
		t.Fatalf("locked_roles after the repeated lock = %v", r.body["locked_roles"])
	}
}

// The purge deletes accounts locked because their member left once the
// member is gone, and only those.
func TestPurgeErasedMemberAccounts(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA)
	e.addAccount(accL, memberB)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'member_left' WHERE id IN (?, ?)`, accK, accL)
	e.exec(`DELETE FROM members WHERE id = ?`, memberA)
	if _, err := e.svc.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Account(ctx, accK); !errors.Is(err, ErrNotFound) {
		t.Fatalf("account of the erased member: %v", err)
	}
	if _, err := e.svc.Account(ctx, accL); err != nil {
		t.Fatalf("account of a kept member: %v", err)
	}
	want := []audit.Entry{accountEntry(systemAccounts, actionAccountDelete, accK, map[string]string{"reason": reasonMemberErased})}
	if got := e.entries(actionAccountDelete); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
}

// A locked account cannot sign in with a passkey, has no valid session and
// gets no recovery link.
func TestLockedAccountCannotSignIn(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	c := e.admin
	link, err := IssueRecovery(ctx, e.st, e.log, testOrigin, e.id, e.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	token := link[strings.Index(link, "#")+1:]
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-22T09:00:00Z', disabled_reason = 'admin' WHERE id = ?`, e.id)
	if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("Identify with a session of a locked account = %v", err)
	}
	begin := e.request("POST", "/login/begin", nil)
	wantStatus(t, e.finish("/login/finish", begin, false), http.StatusUnauthorized, "login_failed")
	if got := e.failures(); len(got) != 1 || got[reasonAccountDisabled] != 1 {
		t.Fatalf("login_failed counts = %v, want account_disabled 1", got)
	}
	if _, err := IssueRecovery(ctx, e.st, e.log, testOrigin, e.id, e.clock.now()); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("IssueRecovery = %v", err)
	}
	if n := len(e.entries("auth.recover_issued")); n != 1 {
		t.Fatalf("recover_issued entries = %d, want 1 (before the lock)", n)
	}
	if _, err := e.svc.RecoverBegin(ctx, token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("RecoverBegin for a locked account = %v", err)
	}
}

func TestRolesDetails(t *testing.T) {
	if d := rolesDetails(nil); d != nil {
		t.Fatalf("rolesDetails(nil) = %v", d)
	}
	ids := make([]string, maxRestoreRoles)
	for i := range ids {
		ids[i] = fmt.Sprintf("r%02d", i) + strings.Repeat("x", 29)
	}
	d := rolesDetails(ids)
	var all []string
	for k := 1; ; k++ {
		key := "roles"
		if k > 1 {
			key = fmt.Sprintf("roles_%d", k)
		}
		v, ok := d[key]
		if !ok {
			break
		}
		if len(v) > maxAuditValue {
			t.Fatalf("%s has %d characters", key, len(v))
		}
		all = append(all, strings.Split(v, ",")...)
	}
	if !slices.Equal(all, ids) || len(d) > 16 {
		t.Fatalf("details %v do not hold %v", d, ids)
	}
	e := newEnv(t)
	if _, err := e.log.Append(context.Background(), accountEntry(systemAccounts, actionAccountUnlock, accK, d)); err != nil {
		t.Fatalf("audit refuses the details: %v", err)
	}
}

// AccountOfMember finds the account by its member, with the remembered
// roles; a member without an account is ErrNotFound.
func TestAccountOfMember(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA, "kasse")
	if _, err := e.svc.AccountOfMember(ctx, memberB); !errors.Is(err, ErrNotFound) {
		t.Fatalf("member without account = %v, want ErrNotFound", err)
	}
	acc, err := e.svc.AccountOfMember(ctx, memberA)
	if err != nil || acc.ID != accK || acc.MemberID != memberA || acc.Disabled() || fmt.Sprint(acc.LockedRoles) != "[]" {
		t.Fatalf("active account = %+v, %v", acc, err)
	}
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusOK, "")
	acc, err = e.svc.AccountOfMember(ctx, memberA)
	if err != nil || acc.DisabledReason != DisabledAdmin || fmt.Sprint(acc.LockedRoles) != "[kasse]" {
		t.Fatalf("locked account = %+v, %v", acc, err)
	}
}

// Every account answer carries member_left_on: null without a member or a
// leaving date, the date otherwise, ahead or past. ListAccounts (recover)
// reads it the same way.
func TestAccountsMemberLeftOn(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	const memberC = "aaaaaaaa-0000-4000-8000-000000000003"
	const accM = "bbbbbbbb-0000-4000-8000-000000000003"
	e.addMember(memberC, "2026-01-31")
	e.exec(`UPDATE members SET left_on = '2026-12-31' WHERE id = ?`, memberB)
	e.addAccount(accK, memberA)
	e.addAccount(accL, memberB)
	e.addAccount(accM, memberC)
	want := map[string]any{e.id: nil, accK: nil, accL: "2026-12-31", accM: "2026-01-31"}

	r := e.accounts("GET", "", nil, e.admin)
	wantStatus(t, r, http.StatusOK, "")
	got := map[string]any{}
	for _, a := range r.body["accounts"].([]any) {
		m := a.(map[string]any)
		v, ok := m["member_left_on"]
		if !ok {
			t.Fatalf("account %v has no member_left_on", m["id"])
		}
		got[m["id"].(string)] = v
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("member_left_on = %v, want %v", got, want)
	}
	if r.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", r.Header().Get("Cache-Control"))
	}

	infos, err := ListAccounts(ctx, e.st)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]any{}
	for _, a := range infos {
		listed[a.ID] = a.MemberLeftOn
		if a.MemberLeftOn == "" {
			listed[a.ID] = nil
		}
	}
	if fmt.Sprint(listed) != fmt.Sprint(want) {
		t.Fatalf("ListAccounts member_left_on = %v, want %v", listed, want)
	}

	for _, path := range []string{"/lock", "/unlock"} {
		r := e.accounts("POST", "/"+accL+path, nil, e.admin)
		wantStatus(t, r, http.StatusOK, "")
		if r.body["member_left_on"] != "2026-12-31" {
			t.Fatalf("%s: member_left_on = %v", path, r.body["member_left_on"])
		}
		r = e.accounts("POST", "/"+accK+path, nil, e.admin)
		wantStatus(t, r, http.StatusOK, "")
		if v, ok := r.body["member_left_on"]; !ok || v != nil {
			t.Fatalf("%s without date: member_left_on = %v (present %v)", path, v, ok)
		}
	}

	// Lock and unlock need only core.accounts.manage; without
	// core.accounts.read the leaving date stays hidden.
	e.authz.rights[e.id] = []access.Right{access.AccountsManage}
	for _, path := range []string{"/lock", "/unlock"} {
		r := e.accounts("POST", "/"+accL+path, nil, e.admin)
		wantStatus(t, r, http.StatusOK, "")
		if v, ok := r.body["member_left_on"]; !ok || v != nil {
			t.Fatalf("%s without read right: member_left_on = %v (present %v)", path, v, ok)
		}
		if r.body["member_id"] != memberB {
			t.Fatalf("%s without read right: member_id = %v", path, r.body["member_id"])
		}
	}
}

// Every final deletion runs the hook in its transaction with the reason of
// account.delete; a failing hook keeps the account and writes no entry.
func TestBeforeAccountDelete(t *testing.T) {
	ctx := context.Background()
	e := newLockEnv(t)
	e.addAccount(accK, memberA)
	e.addAccount(accL, memberB)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'member_left' WHERE id = ?`, accL)
	e.exec(`DELETE FROM members WHERE id = ?`, memberB)
	var calls []string
	fail := errors.New("test: queue refuses")
	var hookErr error
	e.svc.SetBeforeAccountDelete(func(ctx context.Context, tx *sql.Tx, id, reason string) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM accounts WHERE id = ?`, id).Scan(&n); err != nil || n != 1 {
			t.Errorf("hook for %s: account rows %d (%v), want it still there", id, n, err)
		}
		calls = append(calls, id+":"+reason)
		return hookErr
	})

	hookErr = fail
	wantStatus(t, e.accounts("DELETE", "/"+accK, nil, e.admin), http.StatusInternalServerError, "internal")
	if _, err := e.svc.PurgeExpired(ctx); !errors.Is(err, fail) {
		t.Fatalf("purge with a failing hook: %v", err)
	}
	for _, id := range []string{accK, accL} {
		if _, err := e.svc.Account(ctx, id); err != nil {
			t.Fatalf("account %s after the failing hook: %v", id, err)
		}
	}
	if got := e.entries(actionAccountDelete); len(got) != 0 {
		t.Fatalf("account.delete after the failing hook: %v", got)
	}

	hookErr = nil
	calls = nil
	wantStatus(t, e.accounts("DELETE", "/"+accK, nil, e.admin), http.StatusNoContent, "")
	if _, err := e.svc.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{accK + ":admin", accL + ":member_erased"}; !slices.Equal(calls, want) {
		t.Fatalf("hook calls = %q, want %q", calls, want)
	}
	if got := e.entries(actionAccountDelete); len(got) != 2 {
		t.Fatalf("account.delete entries = %v", got)
	}
}
