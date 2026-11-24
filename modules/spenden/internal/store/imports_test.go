package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var digestA, digestB = strings.Repeat("a", 64), strings.Repeat("b", 64)

// TestImportDonations: the import row, source and import_id of the
// donations, one donor per group, the audit row and the second time.
func TestImportDonations(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	ext := func(day string, street string) NewDonation {
		d := externalDonation("Hans Müller", &Address{Street: street, Postcode: "09111", City: "Chemnitz"}, day, 100)
		d.Donor.External.Group = NormalizeMatch("Hans Müller", "09111")
		d.Source = ""
		return d
	}
	in := []NewDonation{ext("2026-01-01", "Weg 1"), ext("2026-02-01", "Weg 1"), memberDonation(pseudo("m"), "2026-03-01", 500), ext("2026-04-01", "Weg 1")}
	res, err := s.ImportDonations(ctx, Import{FileSHA256: digestA}, in, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if res.Donations != 4 || res.DonorsCreated != 2 || !uuidPattern.MatchString(res.ID) {
		t.Fatalf("%+v", res)
	}
	if n := s.count(`SELECT count(*) FROM donations WHERE source = 'IMPORT' AND import_id = ? AND created_by_sub = 'sub-k'`, res.ID); n != 4 {
		t.Fatalf("donations %d", n)
	}
	if n := s.count(`SELECT count(*) FROM imports WHERE id = ? AND file_sha256 = ? AND row_count = 4 AND created_by_sub = 'sub-k'`, res.ID, digestA); n != 1 {
		t.Fatalf("imports %d", n)
	}
	if n := s.count(`SELECT count(*) FROM audit WHERE action = 'DONATIONS_IMPORTED' AND object_id = ? AND detail IS NULL`, res.ID); n != 1 {
		t.Fatalf("audit %d", n)
	}
	_, err = s.ImportDonations(ctx, Import{FileSHA256: digestA}, in, "sub-k")
	var already *AlreadyImportedError
	if !errors.As(err, &already) || !errors.Is(err, ErrAlreadyImported) || already.ID != res.ID {
		t.Fatalf("second import: %v", err)
	}
	if err := s.FindImport(ctx, digestA); !errors.As(err, &already) {
		t.Fatalf("FindImport: %v", err)
	}
	if err := s.FindImport(ctx, digestB); err != nil {
		t.Fatalf("FindImport of a new file: %v", err)
	}
	if _, err := s.ImportDonations(ctx, Import{FileSHA256: "ABC"}, in, "sub-k"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad digest: %v", err)
	}
}

// TestImportAtomic: an error of a row in the middle of the transaction
// leaves no import, donation, donor or audit row (AK 7).
func TestImportAtomic(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	in := make([]NewDonation, 50)
	for i := range in {
		in[i] = memberDonation(pseudo("m"), "2026-03-01", int64(100+i))
	}
	in[49].Donor = DonorInput{ID: "99999999-9999-4999-8999-999999999999"}
	_, err := s.ImportDonations(ctx, Import{FileSHA256: digestA}, in, "sub-k")
	var re *RowError
	if !errors.As(err, &re) || re.Index != 49 || !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	for _, table := range []string{"imports", "donations", "donors", "audit"} {
		if n := s.count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}
}

// TestImportState: member donors, blocked donors and the donations not
// cancelled from a day on.
func TestImportState(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	added, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("a"), "2026-03-01", 100), memberDonation(pseudo("b"), "2026-03-02", 200),
		memberDonation(pseudo("a"), "2025-03-01", 300)}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CancelDonation(ctx, added[1].ID, "ENTRY_ERROR", "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EraseMember(ctx, pseudo("b")); err != nil {
		t.Fatal(err)
	}
	st, err := s.ImportState(ctx, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	a, b := added[0].DonorID, added[1].DonorID
	if st.MemberDonors[pseudo("a")] != a || st.MemberDonors[pseudo("b")] != b || st.Blocked[a] || !st.Blocked[b] {
		t.Fatalf("%+v", st)
	}
	if len(st.Donated) != 1 || !st.Donated[DonationKey{a, "2026-03-01", 100}] {
		t.Fatalf("donated %+v", st.Donated)
	}
}

// TestMigrationFromS1b: a database of S1b with donations gets the table
// imports, STRICT, and keeps its rows.
func TestMigrationFromS1b(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	old := fstest.MapFS{}
	for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_donors_donations.sql"} {
		data, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: data}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO donors (id, member, created_at, retain_until) VALUES (?, ?, '2026-01-02T10:00:00.000000Z', '2034-12-31')`,
		donorMember, pseudo("m")); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := open(t, path, Options{Key: key(t, 1)})
	var strict, donors int
	if err := s.db.QueryRow(`SELECT count(*) FROM pragma_table_list WHERE name = 'imports' AND strict = 1`).Scan(&strict); err != nil || strict != 1 {
		t.Fatalf("strict %d %v", strict, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM donors`).Scan(&donors); err != nil || donors != 1 {
		t.Fatalf("donors %d %v", donors, err)
	}
}

// TestBusy: the error of the driver for a database locked by another
// writer is what busy looks for.
func TestBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	open(t, path, Options{})
	dsn := path + "?_pragma=busy_timeout(0)&_txlock=immediate"
	first, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	tx, err := first.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = second.Begin()
	if !busy(err) || busy(errors.New("other")) || busy(nil) {
		t.Fatalf("busy(%v) is false", err)
	}
}
