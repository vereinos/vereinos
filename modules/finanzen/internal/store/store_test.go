package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/finanzen/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosdatakey"
)

func key(t *testing.T, b byte) *vosdatakey.Key {
	t.Helper()
	k, err := vosdatakey.New(bytes.Repeat([]byte{b}, vosdatakey.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// open opens the database at path; a new one is a copy of the template.
func open(t *testing.T, path string, opts Options) *Store {
	t.Helper()
	return openPlain(t, storetest.Migrated(t, path), opts)
}

// openPlain is open without the template: a new database runs the
// migrations.
func openPlain(t *testing.T, path string, opts Options) *Store {
	t.Helper()
	s, err := Open(context.Background(), path, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// schema returns the SQL of every table, index and trigger.
func schema(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query(`SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// TestSchema: an empty database gets the schema, a second start changes
// nothing, every table is STRICT (AK 3).
func TestSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "finanzen.db")
	s := openPlain(t, path, Options{Key: key(t, 1)})
	first := schema(t, s.db)
	for _, want := range []string{"table settings", "table fiscal_years", "table accounts", "table opening_balances", "table audit_log",
		"trigger audit_log_immutable", "trigger audit_log_retained", "trigger accounts_fixed", "trigger accounts_kept", "trigger fiscal_years_kept",
		"table categories", "table cost_centers", "trigger categories_fixed", "trigger categories_kept", "trigger cost_centers_fixed", "trigger cost_centers_kept",
		"table entries", "table entry_lines", "trigger entries_immutable", "trigger entries_retained", "trigger entries_year_closed",
		"trigger entry_lines_immutable", "trigger entry_lines_retained", "trigger entry_lines_year_closed",
		"table drafts", "table number_floors", "table setup", "trigger number_floors_immutable", "trigger number_floors_retained", "trigger entry_lines_with_entry",
		"table cash_counts", "trigger cash_counts_immutable", "trigger cash_counts_retained", "trigger cash_counts_year_closed",
		"table sub_cash_roles", "trigger sub_cash_roles_limit",
		"table year_closings", "trigger year_closings_immutable", "trigger year_closings_retained", "trigger opening_balances_year_closed_insert",
		"trigger opening_balances_year_closed_update", "trigger opening_balances_year_closed_delete", "trigger fiscal_years_state",
		"table audit_drafts", "table audit_signatures", "table audits", "trigger audit_drafts_immutable", "trigger audit_drafts_insert",
		"trigger audit_drafts_retained", "trigger audit_signatures_open", "trigger audit_signatures_immutable", "trigger audit_signatures_retained",
		"trigger audits_immutable", "trigger audits_retained",
		"table carry_corrections", "trigger carry_corrections_insert", "trigger carry_corrections_immutable",
		"trigger carry_corrections_retained", "trigger entries_no_reverse_carry",
		"table cash_box_closings", "trigger cash_box_closings_insert", "trigger cash_box_closings_immutable", "trigger cash_box_closings_retained",
		"table budgets", "table budget_lines", "trigger budgets_insert", "trigger budgets_immutable", "trigger budgets_retained",
		"trigger budget_lines_insert", "trigger budget_lines_update", "trigger budget_lines_retained",
		"table reserves", "table reserve_moves", "trigger reserves_insert", "trigger reserves_immutable", "trigger reserves_retained",
		"trigger reserve_moves_insert", "trigger reserve_moves_reversal", "trigger reserve_moves_immutable", "trigger reserve_moves_retained",
		"trigger reserve_moves_balance", "trigger reserve_moves_retain",
		"table approvals", "trigger approvals_insert", "trigger approvals_immutable", "trigger approvals_retained",
		"table ledger_sources", "table ledger_inbox", "trigger ledger_sources_fixed", "trigger ledger_inbox_content", "trigger ledger_inbox_retained",
		"trigger ledger_inbox_entry_insert", "trigger ledger_inbox_entry_update", "trigger ledger_inbox_decided", "index ledger_inbox_entry"} {
		if !strings.Contains(first, want) {
			t.Errorf("schema lacks %s", want)
		}
	}
	var approvals string
	if err := s.db.QueryRow(`SELECT sql FROM sqlite_schema WHERE name = 'approvals'`).Scan(&approvals); err != nil ||
		!strings.Contains(approvals, "'OPEN_CASH_BOX', 'CLOSE_CASH_BOX', 'ACCOUNT_CHANGE', 'COUNT_DIFFERENCE', 'SETTING_CHANGE'") {
		t.Errorf("approvals without the cash box, account, count and setting actions: %v", err)
	}
	for _, index := range []string{"approvals_pending", "approvals_state", "approvals_requested_by_sub", "approvals_decided_by_sub"} {
		if !strings.Contains(first, "index "+index) {
			t.Errorf("schema lacks index %s", index)
		}
	}
	rows, err := s.db.Query(`SELECT name, strict FROM pragma_table_list WHERE schema = 'main' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var name string
		var strict int
		if err := rows.Scan(&name, &strict); err != nil {
			t.Fatal(err)
		}
		n++
		if strict != 1 {
			t.Errorf("table %s is not STRICT", name)
		}
	}
	rows.Close()
	if n != 32 {
		t.Errorf("%d tables, want 32 with schema_migrations", n)
	}
	var created string
	if err := s.db.QueryRow(`SELECT created_at FROM settings WHERE id = 1`).Scan(&created); err != nil || created == "" {
		t.Fatalf("settings row: %q %v", created, err)
	}
	s.Close()
	s2 := openPlain(t, path, Options{Key: key(t, 1)})
	if again := schema(t, s2.db); again != first {
		t.Fatalf("second start changed the schema:\n%s\n%s", first, again)
	}
	var version, settings int
	if err := s2.db.QueryRow(`SELECT max(version), (SELECT count(*) FROM settings) FROM schema_migrations`).Scan(&version, &settings); err != nil || version != latestVersion(t) || settings != 1 {
		t.Fatalf("version %d, settings rows %d, %v", version, settings, err)
	}
	var again string
	if err := s2.db.QueryRow(`SELECT created_at FROM settings WHERE id = 1`).Scan(&again); err != nil || again != created {
		t.Fatalf("created_at %q → %q", created, again)
	}
}

func TestSchemaTooNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "finanzen.db")
	s := openPlain(t, path, Options{})
	if _, err := s.db.Exec(`INSERT INTO schema_migrations (version, name) VALUES (99, 'x')`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(context.Background(), path, Options{}); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("%v", err)
	}
}

// TestChecks: the database itself refuses what the API refuses for kind,
// cash_mode, default_area, code and iban_last4, and keeps code, kind,
// accounts and years (AK 3).
func TestChecks(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{})
	const insert = `INSERT INTO accounts (id, code, name, kind, cash_mode, default_area, iban_last4, created_at) VALUES (?, ?, 'Konto', ?, ?, ?, ?, '2026-01-01T00:00:00Z')`
	for _, tc := range []struct {
		name             string
		code, kind       string
		mode, area, iban any
		ok               bool
	}{
		{"bank", "B", "BANK", nil, "IDEELL", "1234", true},
		{"cash ledger", "K", "CASH", "LEDGER", nil, nil, true},
		{"cash open till", "T", "CASH", "OPEN_TILL", "WGB", nil, true},
		{"unknown kind", "X1", "SAFE", nil, nil, nil, false},
		{"cash without mode", "X2", "CASH", nil, nil, nil, false},
		{"bank with mode", "X3", "BANK", "LEDGER", nil, nil, false},
		{"unknown mode", "X4", "CASH", "TILL", nil, nil, false},
		{"unknown area", "X5", "BANK", nil, "SPORT", nil, false},
		{"lower-case area", "X6", "BANK", nil, "wgb", nil, false},
		{"code lower case", "x7", "BANK", nil, nil, nil, false},
		{"code too long", "XABCDE", "BANK", nil, nil, nil, false},
		{"code starts with digit", "1X", "BANK", nil, nil, nil, false},
		{"iban letters", "X8", "BANK", nil, nil, "12A4", false},
		{"iban of a cash box", "X9", "CASH", "LEDGER", nil, "1234", false},
	} {
		_, err := s.db.Exec(insert, fmt.Sprintf("%-36s", tc.code), tc.code, tc.kind, tc.mode, tc.area, tc.iban)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	for _, q := range []string{
		`UPDATE accounts SET code = 'C' WHERE code = 'B'`,
		`UPDATE accounts SET kind = 'CASH', cash_mode = 'LEDGER', iban_last4 = NULL WHERE code = 'B'`,
		`DELETE FROM accounts WHERE code = 'B'`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (1999, 'OPEN', 'x')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'DONE', 'x')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
	if _, err := s.db.Exec(`UPDATE accounts SET name = 'Girokonto', active = 0 WHERE code = 'B'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM fiscal_years WHERE year = 2026`); err == nil {
		t.Error("year deleted")
	}
	for _, q := range []string{
		`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES ((SELECT id FROM accounts WHERE code = 'B'), 2026, 100000000001, 'MANUAL', 'x')`,
		`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES ((SELECT id FROM accounts WHERE code = 'B'), 2026, 1, 'GUESS', 'x')`,
		`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES ((SELECT id FROM accounts WHERE code = 'B'), 2025, 1, 'MANUAL', 'x')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
	for _, source := range []string{"MANUAL", "CARRIED", "IMPORT"} {
		if _, err := s.db.Exec(`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES ((SELECT id FROM accounts WHERE code = 'B'), 2026, -100000000000, ?, 'x')
			ON CONFLICT DO UPDATE SET source = excluded.source`, source); err != nil {
			t.Errorf("%s: %v", source, err)
		}
	}
}

// TestAuditRetained: UPDATE of a row fails, so does a DELETE before
// AuditYears; older rows may go (AK 3).
func TestAuditRetained(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{})
	now := time.Now().UTC()
	insert := func(id string, at time.Time) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO audit_log (id, at, sub, action, object_id, detail) VALUES (?, ?, 'sub-x', 'SETTINGS_CHANGED', 'settings', 'UPDATED')`,
			strings.Repeat(id, 36)[:36], formatTime(at)); err != nil {
			t.Fatal(err)
		}
	}
	insert("y", now.AddDate(0, 0, -1))
	insert("e", now.AddDate(-10, 0, 2))
	insert("o", now.AddDate(-10, 0, -2))
	for _, q := range []string{
		`UPDATE audit_log SET sub = NULL WHERE id LIKE 'o%'`,
		`UPDATE audit_log SET detail = 'CREATED' WHERE id LIKE 'y%'`,
		`DELETE FROM audit_log WHERE id LIKE 'y%'`,
		`DELETE FROM audit_log WHERE id LIKE 'e%'`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
	if _, err := s.db.Exec(`DELETE FROM audit_log WHERE id LIKE 'o%'`); err != nil {
		t.Fatalf("row older than 10 years: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO audit_log (id, at, action, object_id, detail) VALUES ('zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz', 'x', 'lower', 'o', 'CREATED')`,
		`INSERT INTO audit_log (id, at, action, object_id, detail) VALUES ('zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz', 'x', 'YEAR_OPENED', 'o', 'Text with amount 12,00')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
}

// TestKeyState: the state of the data key over starts and the restore
// marker (AK 4).
func TestKeyState(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(bad, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := func(path string) *vosdatakey.Key {
		k, err := vosdatakey.Load(path)
		if err != nil && !errors.Is(err, vosdatakey.ErrKey) {
			t.Fatal(err)
		}
		return k
	}
	for _, tc := range []struct {
		name   string
		starts []*vosdatakey.Key
		want   KeyState
		check  byte // 0: no check written, else the check of that key
	}{
		{"no file", []*vosdatakey.Key{loaded("")}, KeyUnavailable, 0},
		{"ErrKey", []*vosdatakey.Key{loaded(bad)}, KeyUnavailable, 0},
		{"first start", []*vosdatakey.Key{key(t, 1)}, KeyOK, 1},
		{"same key again", []*vosdatakey.Key{key(t, 1), key(t, 1)}, KeyOK, 1},
		{"other key", []*vosdatakey.Key{key(t, 1), key(t, 2)}, KeyChanged, 1},
		{"key gone", []*vosdatakey.Key{key(t, 1), nil}, KeyUnavailable, 1},
		{"key comes later", []*vosdatakey.Key{nil, key(t, 2)}, KeyOK, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "finanzen.db")
			var s *Store
			for _, k := range tc.starts {
				if s != nil {
					s.Close()
				}
				s = open(t, path, Options{Key: k})
			}
			if got := s.KeyState(); got != tc.want {
				t.Fatalf("state %s, want %s", got, tc.want)
			}
			var check sql.NullString
			if err := s.db.QueryRow(`SELECT key_check FROM settings WHERE id = 1`).Scan(&check); err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.check != 0 {
				want = key(t, tc.check).Check("finanzen key check v1", "vereinos finanzen key check v1")
			}
			if check.String != want {
				t.Fatalf("key_check %q, want %q", check.String, want)
			}
		})
	}
}

func TestRestorePending(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	restored := write("restored", "2026-11-01T03:00:00Z\n")
	for _, tc := range []struct {
		name   string
		marker string
		ack    any
		want   bool
	}{
		{"no marker configured", "", nil, false},
		{"empty marker", write("empty", "\n"), nil, false},
		{"restored, never confirmed", restored, nil, true},
		{"restored after the confirmation", restored, "2026-10-31T00:00:00Z", true},
		{"confirmed after the restore", restored, "2026-11-01T03:00:00Z", false},
		{"broken marker", write("broken", "yesterday"), "2026-11-01T03:00:00Z", true},
		{"missing marker file", filepath.Join(dir, "none"), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{RestoredAtFile: tc.marker})
			if _, err := s.db.Exec(`UPDATE settings SET restore_ack = ?`, tc.ack); err != nil {
				t.Fatal(err)
			}
			if got, err := s.RestorePending(context.Background()); err != nil || got != tc.want {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}
