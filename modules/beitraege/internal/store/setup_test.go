package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

// TestSetupSteps: with the data key the row of settings exists from the
// start, yet no step is done; each step done counts one more.
func TestSetupSteps(t *testing.T) {
	ctx := context.Background()
	now := day("2027-02-01")
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	got, err := s.Setup(ctx)
	if err != nil || got != (Setup{State: SetupOpen}) {
		t.Fatalf("new: %+v %v", got, err)
	}
	settings := Settings{Proration: "FULL", LeadDays: 3, PrenoticeDays: 10}
	for i, step := range []struct {
		name string
		do   func() error
		want SetupSteps
	}{
		{"settings", func() error { return s.PutSettings(ctx, settings) }, SetupSteps{Settings: true}},
		{"rate", func() error {
			_, err := s.CreateFeeRate(ctx, rate("ft", "2027-01-01", 100, "YEAR", 0))
			return err
		}, SetupSteps{Settings: true, Rates: true}},
		{"creditor", func() error {
			_, err := s.PutCreditor(ctx, Creditor{Name: "TSV", Address: "Weg 1\n12345 Ort", CreditorID: "DE98ZZZ09999999999", IBAN: ibanDE}, "sub-kasse")
			return err
		}, SetupSteps{Settings: true, Rates: true, Creditor: true}},
		{"prefix", func() error {
			settings.MandatePrefix = ptr("TSV")
			return s.PutSettings(ctx, settings)
		}, SetupSteps{Settings: true, Rates: true, Creditor: true, Prefix: true}},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		got, err := s.Setup(ctx)
		if err != nil || got.State != SetupOpen || got.Steps != step.want || got.Steps.Done() != i+1 {
			t.Fatalf("after %s: %+v %v", step.name, got, err)
		}
	}
}

// TestSetupCreditorAlone: saving the creditor writes the row of settings
// with the defaults, which is not the step of the settings.
func TestSetupCreditorAlone(t *testing.T) {
	ctx := context.Background()
	now := day("2027-02-01")
	path := filepath.Join(t.TempDir(), "beitraege.db")
	s := keyStore(t, path, 1, &now)
	if _, err := s.PutCreditor(ctx, Creditor{Name: "TSV", Address: "Weg 1", CreditorID: "DE98ZZZ09999999999", IBAN: ibanDE}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Setup(ctx)
	if err != nil || got.Steps != (SetupSteps{Creditor: true}) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPutSetupState(t *testing.T) {
	ctx := context.Background()
	now := day("2027-02-01")
	s := clockStore(t, &now)
	for _, state := range []string{SetupOpen, "", "DONE", "unknown"} {
		if _, err := s.PutSetupState(ctx, state); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v, want ErrInvalid", state, err)
		}
	}
	if n := countRows(t, s, "setup"); n != 0 {
		t.Fatalf("a refused state wrote %d rows", n)
	}
	updated := func() string {
		var at string
		if err := s.db.QueryRow(`SELECT updated_at FROM setup WHERE id = 1`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	for _, state := range []string{SetupLater, SetupDismissed, SetupDone, SetupLater} {
		now = now.Add(time.Hour)
		got, err := s.PutSetupState(ctx, state)
		if err != nil || got.State != state {
			t.Fatalf("%s: %+v %v", state, got, err)
		}
		at := updated()
		now = now.Add(time.Hour)
		again, err := s.PutSetupState(ctx, state)
		if err != nil || again != got {
			t.Fatalf("%s again: %+v %v, want %+v", state, again, err, got)
		}
		if updated() != at {
			t.Errorf("%s again changed updated_at", state)
		}
		if read, err := s.Setup(ctx); err != nil || read != got {
			t.Fatalf("%s read: %+v %v", state, read, err)
		}
	}
	if n := countRows(t, s, "setup"); n != 1 {
		t.Fatalf("rows %d", n)
	}
}

func countRows(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestSetupChecks: the table takes only the row 1 and the four states.
func TestSetupChecks(t *testing.T) {
	s := open(t)
	for _, q := range []string{
		`INSERT INTO setup (id, state, updated_at) VALUES (2, 'open', 'x')`,
		`INSERT INTO setup (id, state, updated_at) VALUES (1, 'finished', 'x')`,
		`INSERT INTO setup (id, state, updated_at) VALUES (1, NULL, 'x')`,
		`INSERT INTO setup (id, state, updated_at) VALUES (1, 'open', NULL)`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	for _, state := range []string{SetupOpen, SetupLater, SetupDismissed, SetupDone} {
		if _, err := s.db.Exec(`INSERT INTO setup (id, state, updated_at) VALUES (1, ?, 'x') ON CONFLICT (id) DO UPDATE SET state = excluded.state`, state); err != nil {
			t.Errorf("%s: %v", state, err)
		}
	}
}

// TestMigration0005: a database at 0004 keeps its data. Settings with a
// prefix or other values than the defaults count as saved, the defaults
// written by the key check do not; the wizard is open.
func TestMigration0005(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings string
		want     SetupSteps
	}{
		{"defaults of the key check", `INSERT INTO settings (id, proration, lead_days, prenotice_days, key_check) VALUES (1, 'MONTHS', 2, 14, ?)`, SetupSteps{Rates: true}},
		{"prefix", `INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix, key_check) VALUES (1, 'MONTHS', 2, 14, 'TSV', ?)`,
			SetupSteps{Settings: true, Rates: true, Prefix: true}},
		{"other lead", `INSERT INTO settings (id, proration, lead_days, prenotice_days, key_check) VALUES (1, 'MONTHS', 5, 14, ?)`,
			SetupSteps{Settings: true, Rates: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "beitraege.db")
			db, err := openDB(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			b2b := fstest.MapFS{}
			for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_charges.sql", "migrations/0003_mandates.sql", "migrations/0004_creditor_amend.sql"} {
				body, err := fs.ReadFile(migrationFiles, name)
				if err != nil {
					t.Fatal(err)
				}
				b2b[name] = &fstest.MapFile{Data: body}
			}
			if err := migrate(ctx, db, b2b); err != nil {
				t.Fatal(err)
			}
			keys := testKeys(t, 1)
			if _, err := db.Exec(tc.settings, keys.Check()); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO fee_rates (id, fee_type_id, valid_from, amount_cents, period_kind, due_offset_days) VALUES ('r1', 'ft', '2027-01-01', 4200, 'YEAR', 0)`); err != nil {
				t.Fatal(err)
			}
			db.Close()
			now := day("2027-02-01")
			s := keyStore(t, path, 1, &now)
			got, err := s.Setup(ctx)
			if err != nil || got.State != SetupOpen || got.Steps != tc.want {
				t.Fatalf("setup %+v %v, want %+v", got, err, tc.want)
			}
			rates, err := s.FeeRates(ctx)
			if err != nil || len(rates) != 1 || rates[0].AmountCents != 4200 {
				t.Fatalf("rates %+v %v", rates, err)
			}
			if s.KeyState() != KeyOK {
				t.Fatalf("key state %v", s.KeyState())
			}
		})
	}
}
