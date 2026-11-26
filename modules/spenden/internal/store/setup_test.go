package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func strp(s string) *string { return &s }

// setupSettings are club data with every field of step 1.
func setupSettings() SettingsInput {
	return SettingsInput{ClubName: strp("SV Nord e. V."), ClubAddress: &ClubAddress{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"},
		TaxOffice: strp("Finanzamt Chemnitz-Süd"), TaxNumber: strp("214/123/45678")}
}

func setupExemption(issued string) ExemptionInput {
	return ExemptionInput{Kind: "FREISTELLUNG", Office: "Finanzamt Chemnitz-Süd", IssuedOn: issued, Purposes: []string{"Sport"}}
}

// TestSetupSteps: without data no step is done; each step counts one
// more, read from the data (AK 3).
func TestSetupSteps(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-11-24", key(t, 1))
	got, err := c.Setup(ctx)
	if err != nil || got != (Setup{State: SetupOpen}) {
		t.Fatalf("new: %+v %v", got, err)
	}
	withFee := setupSettings()
	withFee.FeeClause = no()
	for i, step := range []struct {
		name string
		do   func() error
		want SetupSteps
	}{
		{"club", func() error { _, err := c.PutSettings(ctx, setupSettings(), "sub-k"); return err }, SetupSteps{Club: true}},
		{"fee", func() error { _, err := c.PutSettings(ctx, withFee, "sub-k"); return err }, SetupSteps{Club: true, Fee: true}},
		{"backup", func() error { _, err := c.ConfirmBackup(ctx, "sub-k"); return err }, SetupSteps{Club: true, Fee: true, Backup: true}},
		{"exemption", func() error { _, err := c.CreateExemption(ctx, setupExemption("2024-01-02"), "sub-k"); return err },
			SetupSteps{Club: true, Fee: true, Backup: true, Exemption: true}},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		got, err := c.Setup(ctx)
		if err != nil || got.State != SetupOpen || got.Steps != step.want || got.Steps.Done() != i+1 {
			t.Fatalf("after %s: %+v %v", step.name, got, err)
		}
	}
}

// TestSetupStepsAlone: each step counts on its own; a notice that has
// expired and club data without the tax number do not (AK 3).
func TestSetupStepsAlone(t *testing.T) {
	ctx := context.Background()
	noTaxNumber := setupSettings()
	noTaxNumber.TaxNumber = nil
	feeOnly := noTaxNumber
	feeOnly.FeeClause = yes()
	for _, tc := range []struct {
		name string
		do   func(c *clockStore) error
		want SetupSteps
	}{
		{"club", func(c *clockStore) error { _, err := c.PutSettings(ctx, setupSettings(), "s"); return err }, SetupSteps{Club: true}},
		{"without tax number", func(c *clockStore) error { _, err := c.PutSettings(ctx, noTaxNumber, "s"); return err }, SetupSteps{}},
		{"fee", func(c *clockStore) error { _, err := c.PutSettings(ctx, feeOnly, "s"); return err }, SetupSteps{Fee: true}},
		{"backup", func(c *clockStore) error { _, err := c.ConfirmBackup(ctx, "s"); return err }, SetupSteps{Backup: true}},
		{"exemption", func(c *clockStore) error {
			_, err := c.CreateExemption(ctx, setupExemption("2024-01-02"), "s")
			return err
		},
			SetupSteps{Exemption: true}},
		{"expiring exemption", func(c *clockStore) error {
			_, err := c.CreateExemption(ctx, setupExemption("2021-12-01"), "s")
			return err
		}, SetupSteps{Exemption: true}},
		{"expired exemption", func(c *clockStore) error {
			_, err := c.CreateExemption(ctx, setupExemption("2015-01-02"), "s")
			return err
		}, SetupSteps{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := openClock(t, "2026-11-24", key(t, 1))
			if err := tc.do(c); err != nil {
				t.Fatal(err)
			}
			got, err := c.Setup(ctx)
			if err != nil || got.Steps != tc.want {
				t.Fatalf("%+v %v, want %+v", got, err, tc.want)
			}
		})
	}
}

// TestSetupExemptionToday: the notice counts by the day in Berlin; it
// stops counting the day after it ran out.
func TestSetupExemptionToday(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-11-24", key(t, 1))
	if _, err := c.CreateExemption(ctx, setupExemption("2021-12-01"), "s"); err != nil {
		t.Fatal(err)
	}
	st, err := c.ExemptionStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	last := st.ValidUntil.Format(time.DateOnly)
	for day, want := range map[string]bool{last: true, st.ValidUntil.AddDate(0, 0, 1).Format(time.DateOnly): false} {
		c.setDay(day)
		got, err := c.Setup(ctx)
		if err != nil || got.Steps.Exemption != want {
			t.Errorf("%s: %+v %v, want %v", day, got, err, want)
		}
	}
	// 23:30 UTC on the last day is already the next day in Berlin.
	d, _ := time.Parse(time.DateOnly, last)
	c.now = d.Add(23*time.Hour + 30*time.Minute)
	if got, err := c.Setup(ctx); err != nil || got.Steps.Exemption {
		t.Errorf("next day in Berlin: %+v %v", got, err)
	}
}

func TestPutSetupState(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-11-24", key(t, 1))
	for _, state := range []string{SetupOpen, "", "DONE", "unknown"} {
		if _, err := c.PutSetupState(ctx, state); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v, want ErrInvalid", state, err)
		}
	}
	if n := c.count(`SELECT count(*) FROM setup`); n != 0 {
		t.Fatalf("a refused state wrote %d rows", n)
	}
	updated := func() string {
		var at string
		if err := c.db.QueryRow(`SELECT updated_at FROM setup WHERE id = 1`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	for _, state := range []string{SetupLater, SetupDismissed, SetupDone, SetupLater} {
		c.now = c.now.Add(time.Hour)
		got, err := c.PutSetupState(ctx, state)
		if err != nil || got.State != state {
			t.Fatalf("%s: %+v %v", state, got, err)
		}
		at := updated()
		c.now = c.now.Add(time.Hour)
		again, err := c.PutSetupState(ctx, state)
		if err != nil || again != got {
			t.Fatalf("%s again: %+v %v, want %+v", state, again, err, got)
		}
		if updated() != at {
			t.Errorf("%s again changed updated_at", state)
		}
		if read, err := c.Setup(ctx); err != nil || read != got {
			t.Fatalf("%s read: %+v %v", state, read, err)
		}
	}
	if n := c.count(`SELECT count(*) FROM setup`); n != 1 {
		t.Fatalf("rows %d", n)
	}
	if n := c.count(`SELECT count(*) FROM audit`); n != 0 {
		t.Fatalf("the state wrote %d audit rows", n)
	}
}

// TestSetupChecks: the table takes only the row 1 and the four states
// (AK 6).
func TestSetupChecks(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{Key: key(t, 1)})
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

// TestMigration0006: a database at 0005 with a donor, a donation, a
// receipt and club data keeps them; the wizard is open and reads its steps
// from the data (AK 6).
func TestMigration0006(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_donors_donations.sql", "0003_imports.sql", "0004_receipts.sql", "0005_s2b.sql"} {
		raw, err := fs.ReadFile(migrationFiles, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		old["migrations/"+name] = &fstest.MapFile{Data: raw}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const (
		exID  = "11111111-1111-4111-8111-111111111111"
		donID = "22222222-2222-4222-8222-222222222222"
		dnID  = "33333333-3333-4333-8333-333333333333"
		rcID  = "44444444-4444-4444-8444-444444444444"
	)
	hex64 := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO settings (id, club_name, club_address, tax_office, tax_number, fee_clause, backup_confirmed_at)
			VALUES (1, 'SV Nord', '{"street":"Weg 1","postcode":"09111","city":"Chemnitz"}', 'FA', '214/1', 0, '2026-03-01T10:00:00.000000Z')`,
		`INSERT INTO exemptions (id, kind, office, issued_on, period_to, purposes, created_at) VALUES ('` + exID + `', 'FREISTELLUNG', 'Chemnitz', '2025-03-15', 2023, '["des Sports"]', '2026-01-01T10:00:00.000000Z')`,
		`INSERT INTO donors (id, member, created_at, retain_until) VALUES ('` + donID + `', '` + pseudo("m1") + `', '2026-01-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source, created_at, retain_until)
			VALUES ('` + dnID + `', '` + donID + `', 'MONEY', '2026-03-01', 1000, 'TRANSFER', 0, 0, 'MANUAL', '2026-03-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO receipts (id, year, seq, number, kind, donor_id, total_cents, issued_on, exemption_id, html_enc, html_sha256, prev_sha256,
			recipient_enc, address_source, state, created_at, retain_until) VALUES ('` + rcID + `', 2026, 1, '2026-0001', 'SINGLE_MONEY', '` + donID + `',
			1000, '2026-03-10', '` + exID + `', zeroblob(40), '` + hex64 + `', '` + hex64 + `', zeroblob(40), 'MANUAL', 'ISSUED', '2026-03-10T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO receipt_items (receipt_id, donation_id, active) VALUES ('` + rcID + `', '` + dnID + `', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	db.Close()
	now := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)
	s := open(t, path, Options{Key: key(t, 1), Now: func() time.Time { return now }})
	var version int
	if err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
	for table, want := range map[string]int{"donors": 1, "donations": 1, "receipts": 1, "receipt_items": 1, "exemptions": 1, "settings": 1, "setup": 0} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d rows %v, want %d", table, n, err, want)
		}
	}
	got, err := s.Setup(ctx)
	if err != nil || got != (Setup{State: SetupOpen, Steps: SetupSteps{Club: true, Fee: true, Backup: true, Exemption: true}}) {
		t.Fatalf("setup %+v %v", got, err)
	}
	var check string
	if err := s.db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity %s %v", check, err)
	}
}
