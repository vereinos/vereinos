package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigrateToApprovalsSettingChange: a database with approvals of
// every older action in every state migrates to SETTING_CHANGE without
// losing a row; indexes and triggers still hold, and the new action is
// bound to the setting of its payload, for now notify_role (F4d-ix AK 1).
// The migration is found by its name, not its number.
func TestMigrateToApprovalsSettingChange(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	var migration string
	for _, n := range names {
		if strings.HasSuffix(n, "_approvals_setting_change.sql") {
			migration = n
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if migration == "" {
		t.Fatal("no migration *_approvals_setting_change.sql")
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("a", 64)
	insert := func(id, action, object, body string) string {
		return `INSERT INTO approvals (id, action, object_id, payload, payload_sha256, requested_by_sub, requested_at, expires_at, state, retain_until)
			VALUES ('` + id + `', '` + action + `', '` + object + `', '` + body + `', '` + hash + `', 'sub-a', 'x', 'y', 'PENDING', '2099-12-31')`
	}
	decide := func(id, state, by string) string {
		return `UPDATE approvals SET state = '` + state + `', decided_by_sub = ` + by + `, decided_at = 'z' WHERE id = '` + id + `'`
	}
	older := []string{ActionReverse, ActionCloseYear, ActionFourEyesOff, ActionOpenCashBox, ActionCloseCashBox, ActionAccountChange, ActionCountDifference}
	// The open ones go last: FOUR_EYES_OFF has one object for all.
	var stmts, pending []string
	for i, state := range ApprovalStates {
		for _, action := range older {
			id := NewUUID()
			var q string
			switch action {
			case ActionReverse:
				e := NewUUID()
				q = insert(id, action, e, `{"action":"REVERSE","entry_id":"`+e+`","booked_on":"2026-11-25","reason":"Doppelt"}`)
			case ActionCloseYear:
				year := fmt.Sprint(2020 + i)
				q = insert(id, action, year, `{"action":"CLOSE_YEAR","year":`+year+`,"checklist_sha256":"`+hash+`","bank":[],"corrections":[]}`)
			case ActionFourEyesOff:
				q = insert(id, action, "settings", `{"action":"FOUR_EYES_OFF"}`)
			case ActionOpenCashBox:
				code := fmt.Sprintf("F%d", i)
				q = insert(id, action, code, `{"action":"OPEN_CASH_BOX","code":"`+code+`","name":"Fest","default_area":"WGB","from_account_id":"","amount_cents":0,"booked_on":"2026-11-25"}`)
			case ActionCloseCashBox:
				box := NewUUID()
				q = insert(id, action, box, `{"action":"CLOSE_CASH_BOX","account_id":"`+box+`","to_account_id":"x","day":"2026-11-25","count_id":"c","amount_cents":0}`)
			case ActionAccountChange:
				code := fmt.Sprintf("K%d", i)
				q = insert(id, action, code, `{"action":"ACCOUNT_CHANGE","code":"`+code+`","account_id":null,"field":"CREATE","year":null,"before":null,"after":{},"balance_cents":null,"open_balances":null}`)
			default:
				box := NewUUID()
				q = insert(id, action, box, `{"action":"COUNT_DIFFERENCE","account_id":"`+box+`","counted_on":"2026-11-25","mode":"LEDGER","denominations":{},`+
					`"counted_cents":0,"book_cents":100,"diff_cents":-100,"last_count_id":null,"lines":[],"reason":"Fehlbetrag"}`)
			}
			if state == ApprovalPending {
				pending = append(pending, q)
				continue
			}
			by := "NULL"
			if state == ApprovalConfirmed || state == ApprovalDeclined {
				by = "'sub-b'"
			}
			stmts = append(stmts, q, decide(id, state, by))
		}
	}
	for _, q := range append([]string{`INSERT INTO settings (id, created_at, four_eyes) VALUES (1, '2025-01-01T00:00:00.000000Z', 1)`}, append(stmts, pending...)...) {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	rows := func(db *sql.DB) string {
		var out string
		if err := db.QueryRow(`SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', id, action, object_id, payload, payload_sha256,
			requested_by_sub, requested_at, expires_at, state, decided_by_sub, decided_at, retain_until) AS r FROM approvals ORDER BY id)`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := rows(db)
	var states, actions, n int
	if err := db.QueryRow(`SELECT count(DISTINCT state), count(DISTINCT action), count(*) FROM approvals`).Scan(&states, &actions, &n); err != nil ||
		states != 5 || actions != 7 || n != 35 {
		t.Fatalf("%d states, %d actions, %d rows before: %v", states, actions, n, err)
	}
	db.Close()

	s := open(t, p, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if got := f.str(t, `SELECT name FROM schema_migrations WHERE name = ?`, path.Base(migration)); got != path.Base(migration) {
		t.Fatalf("not migrated: %q", got)
	}
	if after := rows(s.db); after != before {
		t.Fatalf("rows changed:\n%s\n%s", before, after)
	}
	for _, want := range []string{"approvals_pending", "approvals_state", "approvals_requested_by_sub", "approvals_decided_by_sub",
		"approvals_insert", "approvals_immutable", "approvals_retained"} {
		if n := f.count(t, `SELECT count(*) FROM sqlite_schema WHERE name = ? AND tbl_name = 'approvals'`, want); n != 1 {
			t.Errorf("%s missing", want)
		}
	}
	role := func(field, before, after string) string {
		return `{"action":"SETTING_CHANGE","field":` + field + `,"before":` + before + `,"after":` + after + `}`
	}
	pendingCount := f.str(t, `SELECT id FROM approvals WHERE action = 'COUNT_DIFFERENCE' AND state = 'PENDING'`)
	confirmed := f.str(t, `SELECT id FROM approvals WHERE action = 'COUNT_DIFFERENCE' AND state = 'CONFIRMED'`)
	a1, a2 := NewUUID(), NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"another field in the payload", insert(a1, ActionSettingChange, "notify_role", role(`"small_business"`, `null`, `"kasse"`)), false},
		{"field missing", insert(a1, ActionSettingChange, "notify_role", `{"action":"SETTING_CHANGE","before":null,"after":"kasse"}`), false},
		{"field no text", insert(a1, ActionSettingChange, "notify_role", role(`1`, `null`, `"kasse"`)), false},
		{"another setting", insert(a1, ActionSettingChange, "small_business", role(`"small_business"`, `false`, `true`)), false},
		{"before missing", insert(a1, ActionSettingChange, "notify_role", `{"action":"SETTING_CHANGE","field":"notify_role","after":"kasse"}`), false},
		{"after a number", insert(a1, ActionSettingChange, "notify_role", role(`"notify_role"`, `null`, `7`)), false},
		{"decided at once", strings.Replace(insert(a1, ActionSettingChange, "notify_role", role(`"notify_role"`, `null`, `"kasse"`)), "'PENDING'", "'CONFIRMED'", 1), false},
		{"role", insert(a1, ActionSettingChange, "notify_role", role(`"notify_role"`, `null`, `"kasse"`)), true},
		{"second role change", insert(a2, ActionSettingChange, "notify_role", role(`"notify_role"`, `"kasse"`, `null`)), false},
		{"payload changed", `UPDATE approvals SET payload = '` + role(`"notify_role"`, `null`, `"vorstand"`) + `' WHERE id = '` + a1 + `'`, false},
		{"confirm by the same sub", decide(a1, ApprovalConfirmed, "'sub-a'"), false},
		{"confirm", decide(a1, ApprovalConfirmed, "'sub-b'"), true},
		{"back to the default", insert(a2, ActionSettingChange, "notify_role", role(`"notify_role"`, `"kasse"`, `null`)), true},
		{"pending count changed", `UPDATE approvals SET payload_sha256 = '` + strings.Repeat("b", 64) + `' WHERE id = '` + pendingCount + `'`, false},
		{"confirmed deleted", `DELETE FROM approvals WHERE id = '` + confirmed + `'`, false},
		{"unknown action", insert(NewUUID(), "SETTING", "notify_role", `{"action":"SETTING"}`), false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// settingsState is what a call on the settings may change: the row of
// settings, the audit log and the approvals.
func (f fixture) settingsState(t *testing.T) string {
	t.Helper()
	return f.str(t, `SELECT concat_ws(' ', coalesce(notify_role, 'NULL'), small_business, four_eyes, coalesce(updated_at, '-')) FROM settings`) + " | " +
		f.str(t, `SELECT coalesce(group_concat(action || '/' || detail || ':' || coalesce(sub, ''), ','), '') FROM (SELECT * FROM audit_log ORDER BY rowid)`) + " | " +
		f.str(t, `SELECT coalesce(group_concat(action || ':' || state, ','), '') FROM approvals`)
}

// setRole stores notify_role as role (nil for NULL) and four_eyes as on,
// by SQL: the state before a call.
func (f fixture) setRole(t *testing.T, role *string, on bool) {
	t.Helper()
	if _, err := f.s.db.Exec(`UPDATE settings SET notify_role = ?, four_eyes = ?`, role, on); err != nil {
		t.Fatal(err)
	}
}

// TestNotifyRoleGated: every change of notify_role through PutSettings,
// by the switch before the call and four_eyes of the call. With four eyes
// off, or switched on in the same call, the role takes effect at once.
// With it on, another effective role is SETTING_CHANGE: the role stays,
// small_business is saved; nil and "vorstand" are the same role and are
// saved at once; together with four_eyes false it is ErrInvalid
// (settings) and changes nothing (F4d-ix AK 2).
func TestNotifyRoleGated(t *testing.T) {
	ctx := context.Background()
	roles := map[string]*string{"null": nil, "vorstand": ptr(DefaultNotifyRole), "kassenwart": ptr("kassenwart")}
	for _, was := range []bool{false, true} {
		for _, switchIn := range []*bool{nil, ptr(true), ptr(false)} {
			for fromName, from := range roles {
				for _, toName := range []string{"null", "vorstand", "kassenwart", "jugend"} {
					to := roles[toName]
					if toName == "jugend" {
						to = ptr("jugend")
					}
					name := fmt.Sprintf("was %v/four_eyes %v/%s→%s", was, fmtBool(switchIn), fromName, toName)
					t.Run(name, func(t *testing.T) {
						f := newFixture(t)
						f.setRole(t, from, was)
						before := f.settingsState(t)
						st, a, err := f.s.PutSettings(ctx, SettingsInput{NotifyRole: to, SmallBusiness: ptr(false), FourEyes: switchIn}, "sub-setup")
						change := was && effectiveRole(from) != effectiveRole(to)
						off := was && switchIn != nil && !*switchIn
						stored := func() *string {
							var r sql.NullString
							if err := f.s.db.QueryRow(`SELECT notify_role FROM settings`).Scan(&r); err != nil {
								t.Fatal(err)
							}
							if !r.Valid {
								return nil
							}
							return &r.String
						}
						switch {
						case change && off:
							if !errors.Is(err, ErrInvalid) || !strings.HasSuffix(err.Error(), ": settings") || a != nil {
								t.Fatalf("%+v %v", a, err)
							}
							if after := f.settingsState(t); after != before {
								t.Fatalf("state %s, was %s", after, before)
							}
							return
						case err != nil:
							t.Fatal(err)
						case change:
							if a == nil || a.Action != ActionSettingChange || a.ObjectID != FieldNotifyRole || a.State != ApprovalPending || !a.Mine {
								t.Fatalf("%+v", a)
							}
							if want := fmt.Sprintf(`{"action":"SETTING_CHANGE","field":"notify_role","before":%s,"after":%s}`, jsonRole(from), jsonRole(to)); string(a.Payload) != want {
								t.Fatalf("payload %s, want %s", a.Payload, want)
							}
							if got := stored(); effectiveRole(got) != effectiveRole(from) || (got == nil) != (from == nil) || st.NotifyRole != effectiveRole(from) {
								t.Fatalf("role %v, %q", got, st.NotifyRole)
							}
							if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'REQUESTED' AND object_id = ? AND sub = 'sub-setup'`, a.ID); n != 1 {
								t.Fatalf("%d REQUESTED", n)
							}
						default:
							if got := stored(); (got == nil) != (to == nil) || effectiveRole(got) != effectiveRole(to) {
								t.Fatalf("role %v, want %v", got, to)
							}
							if off != (a != nil) || (a != nil && a.Action != ActionFourEyesOff) {
								t.Fatalf("approval %+v", a)
							}
						}
						if st.SmallBusiness || f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND detail = 'UPDATED'`) != 1 ||
							f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'NOTIFY_ROLE'`) != 0 {
							t.Fatalf("%+v", st)
						}
						if want := was || (switchIn != nil && *switchIn); st.FourEyes != want {
							t.Fatalf("four eyes %v", st.FourEyes)
						}
					})
				}
			}
		}
	}
}

func fmtBool(b *bool) string {
	if b == nil {
		return "nil"
	}
	return fmt.Sprint(*b)
}

func jsonRole(r *string) string {
	if r == nil {
		return "null"
	}
	return `"` + *r + `"`
}

// roleFixture is newFixture with four eyes on, notify_role kassenwart
// and an approval of sub-setup to set it to jugend.
func roleFixture(t *testing.T) (fixture, *clock, Approval) {
	t.Helper()
	f, c := clockFixture(t, today, Options{})
	f.setRole(t, ptr("kassenwart"), true)
	return f, c, f.requestRole(t, ptr("jugend"), "sub-setup")
}

// requestRole asks for notify_role role as sub.
func (f fixture) requestRole(t *testing.T, role *string, sub string) Approval {
	t.Helper()
	_, a, err := f.s.PutSettings(context.Background(), SettingsInput{NotifyRole: role, SmallBusiness: ptr(true)}, sub)
	if err != nil || a == nil || a.Action != ActionSettingChange {
		t.Fatalf("%+v %v", a, err)
	}
	return *a
}

// TestApprovalSettingChange: a second request is ErrApprovalPending and
// changes nothing, not even small_business; other fields and the same
// role are saved while it waits; the confirmation by another account sets
// the role, SETTINGS_CHANGED/NOTIFY_ROLE stands on the requesting account,
// and updated_at/updated_by_sub name the effect and that account
// (F4d-ix AK 2, 3).
func TestApprovalSettingChange(t *testing.T) {
	ctx := context.Background()
	f, c, a := roleFixture(t)
	if r, ok := RequestedNotifyRole(a); !ok || r == nil || *r != "jugend" {
		t.Fatalf("%v %v", r, ok)
	}
	if _, ok := RequestedNotifyRole(Approval{Action: ActionFourEyesOff, ObjectID: "settings", Payload: []byte(`{"action":"FOUR_EYES_OFF"}`)}); ok {
		t.Fatal("FOUR_EYES_OFF reads as a role")
	}
	before := f.settingsState(t)
	for _, to := range []*string{nil, ptr("jugend"), ptr("kasse")} {
		if _, _, err := f.s.PutSettings(ctx, SettingsInput{NotifyRole: to, SmallBusiness: ptr(false)}, "sub-other"); !errors.Is(err, ErrApprovalPending) {
			t.Fatalf("%v: %v", to, err)
		}
	}
	if after := f.settingsState(t); after != before {
		t.Fatalf("state %s, was %s", after, before)
	}
	if st, a2, err := f.s.PutSettings(ctx, SettingsInput{NotifyRole: ptr("kassenwart"), SmallBusiness: ptr(false)}, "sub-other"); err != nil || a2 != nil ||
		st.SmallBusiness || st.NotifyRole != "kassenwart" {
		t.Fatalf("%+v %+v %v", st, a2, err)
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-setup"); !errors.Is(err, ErrSamePerson) {
		t.Fatal(err)
	}
	c.set(c.Now().Add(26 * time.Hour))
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
	if err != nil || got.State != ApprovalConfirmed || got.Mine {
		t.Fatalf("%+v %v", got, err)
	}
	if st, _ := f.s.Settings(ctx); st.NotifyRole != "jugend" || st.SmallBusiness || !st.FourEyes {
		t.Fatalf("%+v", st)
	}
	if by, at := f.str(t, `SELECT updated_by_sub FROM settings`), f.str(t, `SELECT updated_at FROM settings`); by != "sub-setup" || at != formatTime(c.Now()) {
		t.Fatalf("updated by %s at %s, want sub-setup at %s", by, at, formatTime(c.Now()))
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM audit_log WHERE action = 'SETTINGS_CHANGED' AND object_id = 'settings' AND detail = 'NOTIFY_ROLE' AND sub = 'sub-setup'`: 1,
		`SELECT count(*) FROM audit_log WHERE detail = 'NOTIFY_ROLE'`:                                                                                  1,
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`:                                   1,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}

	// Back to the default: null, again through an approval.
	back := f.requestRole(t, nil, "sub-setup")
	if _, err := f.s.ConfirmApproval(ctx, back.ID, back.PayloadSHA256, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	if r := f.str(t, `SELECT coalesce(notify_role, 'NULL') FROM settings`); r != "NULL" {
		t.Fatalf("role %s", r)
	}
}

// TestApprovalSettingChanged: a role set otherwise since the request
// (four eyes off meanwhile) is ErrSettingChanged and leaves role, audit
// and approval as they were; the default role named or left empty is the
// same role and does not count as a change (F4d-ix AK 3).
func TestApprovalSettingChanged(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		start *string
		now   *string
		want  error
	}{
		{"other role", ptr("kassenwart"), ptr("kasse"), ErrSettingChanged},
		{"default", ptr("kassenwart"), nil, ErrSettingChanged},
		{"the role requested already", ptr("kassenwart"), ptr("jugend"), ErrSettingChanged},
		{"default named", nil, ptr(DefaultNotifyRole), nil},
		{"default emptied", ptr(DefaultNotifyRole), nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.setRole(t, tc.start, true)
			a := f.requestRole(t, ptr("jugend"), "sub-setup")
			f.setRole(t, tc.now, true)
			before := f.settingsState(t)
			_, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand")
			if !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if tc.want == nil {
				if st, _ := f.s.Settings(ctx); st.NotifyRole != "jugend" {
					t.Fatalf("%+v", st)
				}
				return
			}
			if after := f.settingsState(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
		})
	}
}

// TestApprovalSettingChangeDecided: same person, another payload, expiry
// after 7 days, withdrawal and decline hold and set no role; a
// confirmation racing a withdrawal or another confirmation has one winner
// and sets the role only if a confirmation wins (F4d-ix AK 3).
func TestApprovalSettingChangeDecided(t *testing.T) {
	ctx := context.Background()
	f, c, a := roleFixture(t)
	for _, tc := range []struct {
		sub, sum string
		want     error
	}{
		{"sub-setup", a.PayloadSHA256, ErrSamePerson},
		{"", a.PayloadSHA256, ErrSamePerson},
		{"sub-vorstand", strings.Repeat("0", 64), ErrPayloadMismatch},
	} {
		if _, err := f.s.ConfirmApproval(ctx, a.ID, tc.sum, tc.sub); !errors.Is(err, tc.want) {
			t.Errorf("%q: %v, want %v", tc.sub, err, tc.want)
		}
	}
	c.set(today.AddDate(0, 0, 7))
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	c.set(today)
	for _, tc := range []struct{ sub, state string }{{"sub-setup", ApprovalWithdrawn}, {"sub-vorstand", ApprovalDeclined}} {
		r := f.requestRole(t, ptr("jugend"), "sub-setup")
		got, err := f.s.CancelApproval(ctx, r.ID, tc.sub)
		if err != nil || got.State != tc.state {
			t.Fatalf("%s: %+v %v", tc.sub, got, err)
		}
		if _, err := f.s.ConfirmApproval(ctx, r.ID, r.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrApprovalClosed) {
			t.Fatal(err)
		}
	}
	if st, _ := f.s.Settings(ctx); st.NotifyRole != "kassenwart" || f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'NOTIFY_ROLE'`) != 0 {
		t.Fatalf("%+v", st)
	}

	// Every pass has a fresh database and checks the invariant on its
	// own: exactly one winner, its state, and the role set only by a
	// confirmation.
	for _, second := range []string{"withdraw", "confirm"} {
		for round := range 3 {
			raceSettingChange(t, second, round)
		}
	}
}

func raceSettingChange(t *testing.T, second string, round int) {
	t.Helper()
	ctx := context.Background()
	f, _, a := roleFixture(t)
	name := fmt.Sprintf("%s/%d", second, round)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	run := func(i int, fn func() error) {
		defer wg.Done()
		<-start
		errs[i] = fn()
	}
	wg.Add(2)
	go run(0, func() error { _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); return err })
	go run(1, func() error {
		if second == "withdraw" {
			_, err := f.s.CancelApproval(ctx, a.ID, "sub-setup")
			return err
		}
		_, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite")
		return err
	})
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range errs {
		switch {
		case err == nil:
			if winner >= 0 {
				t.Fatalf("%s: both succeeded", name)
			}
			winner = i
		case !errors.Is(err, ErrApprovalClosed):
			t.Fatalf("%s: %v", name, err)
		}
	}
	if winner < 0 {
		t.Fatalf("%s: no winner: %v", name, errs)
	}
	want, wantRole, wantLog := ApprovalConfirmed, "jugend", 1
	if winner == 1 && second == "withdraw" {
		want, wantRole, wantLog = ApprovalWithdrawn, "kassenwart", 0
	}
	state := f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID)
	role := f.str(t, `SELECT notify_role FROM settings`)
	logs := f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'NOTIFY_ROLE'`)
	if state != want || role != wantRole || logs != wantLog {
		t.Fatalf("%s: winner %d, state %s (want %s), role %s (want %s), %d NOTIFY_ROLE (want %d)", name, winner, state, want, role, wantRole, logs, wantLog)
	}
}
