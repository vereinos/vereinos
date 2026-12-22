package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/beitraege/internal/crypt"
	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
)

const (
	ibanDE = "DE89370400440532013000"
	ibanAT = "AT611904300234573201"
)

func testKeys(t *testing.T, b byte) *crypt.Keys {
	t.Helper()
	k, err := crypt.New(bytes.Repeat([]byte{b}, crypt.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// keyStore opens the store at path with the key b and the clock *now.
func keyStore(t *testing.T, path string, b byte, now *time.Time) *Store {
	t.Helper()
	s, err := Open(context.Background(), storetest.Migrated(t, path), Options{Keys: testKeys(t, b), Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func setPrefix(t *testing.T, s *Store) {
	t.Helper()
	if err := s.PutSettings(context.Background(), Settings{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 14, MandatePrefix: ptr("VFL")}); err != nil {
		t.Fatal(err)
	}
}

func newMandate(iban string, members ...string) NewMandate {
	return NewMandate{HolderName: "Hilde Kontoinhaberin", IBAN: iban, SignedOn: "2026-01-15", Members: members}
}

func mustCreate(t *testing.T, s *Store, m NewMandate) Mandate {
	t.Helper()
	out, err := s.CreateMandate(context.Background(), m, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestValidIBAN(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		err      error
	}{
		{"DE89 3704 0044 0532 0130 00", ibanDE, nil},
		{"de89370400440532013000", ibanDE, nil},
		{"AT61 1904 3002 3457 3201", ibanAT, nil},
		{"fr14 2004 1010 0505 0001 3m02 606", "FR1420041010050500013M02606", nil},
		{"NL91 ABNA 0417 1643 00", "NL91ABNA0417164300", nil},
		{"LU28 0019 4006 4475 0000", "LU280019400644750000", nil},
		{"BE68 5390 0754 7034", "BE68539007547034", nil},
		{"DE88370400440532013000", "", ErrInvalid},  // check digits
		{"DE89370400440532013001", "", ErrInvalid},  // checksum
		{"DE8937040044053201300", "", ErrInvalid},   // too short for DE
		{"DE893704004405320130000", "", ErrInvalid}, // too long for DE
		{"US64SVBKUS6S3300958879", "", ErrInvalid},  // not SEPA
		{"XX89370400440532013000", "", ErrInvalid},  // no country
		{"DE89-3704-0044-0532-0130-00", "", ErrInvalid},
		{"DE89\t370400440532013000", "", ErrInvalid},
		{"", "", ErrInvalid},
		{"DE", "", ErrInvalid},
		{"D189370400440532013000", "", ErrInvalid},
		{"DEAB370400440532013000", "", ErrInvalid},
		{"DE89370400440532013ä00", "", ErrInvalid},
		{"CH93 0076 2011 6238 5295 7", "", ErrIBANOutsideEEA},
		{"GB29 NWBK 6016 1331 9268 19", "", ErrIBANOutsideEEA},
		{"CH9400762011623852957", "", ErrInvalid}, // CH with a wrong checksum is just invalid
	} {
		got, err := ValidIBAN(tc.in)
		if got != tc.want || !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("%q: %q %v, want %q %v", tc.in, got, err, tc.want, tc.err)
		}
		if err != nil {
			compact := strings.ReplaceAll(tc.in, " ", "")
			for _, part := range []string{tc.in, compact, strings.ToUpper(compact)} {
				if len(part) > 4 && strings.Contains(err.Error(), part) {
					t.Errorf("%q: the error holds the input: %v", tc.in, err)
				}
			}
		}
	}
}

func TestMandateRetainUntil(t *testing.T) {
	d := func(s string) *time.Time { v := day(s); return &v }
	for _, tc := range []struct {
		name        string
		last, ended *time.Time
		want        string
	}{
		{"never collected", nil, d("2027-03-15"), "2028-05-15"},
		{"collected after the end", d("2027-10-31"), d("2027-06-01"), "2028-12-31"},
		{"collected before the end", d("2027-06-01"), d("2027-10-31"), "2028-12-31"},
		{"end of month", nil, d("2027-12-31"), "2029-02-28"},
		{"leap year", nil, d("2026-12-31"), "2028-02-29"},
		{"only collected", d("2027-01-31"), nil, "2028-03-31"},
		{"nothing", nil, nil, ""},
	} {
		if got := MandateRetainUntil(tc.last, tc.ended); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// TestMandateRetainUntilOnlyHere: retain_until of mandates is written only
// by functions that call MandateRetainUntil, and never by an INSERT.
func TestMandateRetainUntilOnlyHere(t *testing.T) {
	insert := regexp.MustCompile(`(?is)\binsert\s+into\s+mandates\b.*\bretain_until\b`)
	update := regexp.MustCompile(`(?is)\bupdate\s+mandates\b.*\bretain_until\b`)
	var writers []string
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			callsRetain, writes := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "MandateRetainUntil" {
						callsRetain = true
					}
				case *ast.BasicLit:
					if n.Kind != token.STRING {
						return true
					}
					v, err := strconv.Unquote(n.Value)
					if err != nil {
						return true
					}
					if insert.MatchString(v) {
						t.Errorf("%s: %s inserts retain_until", path, fn.Name.Name)
					}
					writes = writes || update.MatchString(v)
				}
				return true
			})
			if writes {
				writers = append(writers, fn.Name.Name)
				if !callsRetain {
					t.Errorf("%s: %s sets retain_until without MandateRetainUntil", path, fn.Name.Name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(writers) != "[RevokeMandate ExpireMandates endOrphanedMandates invalidateMandate]" {
		t.Errorf("writers %v", writers)
	}
}

// TestMigration0003 runs 0003 on a database of B1b with payers and a
// charge: the rows stay, the new tables are STRICT, a second start
// changes nothing.
func TestMigration0003(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	b1b := fstest.MapFS{}
	for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_charges.sql"} {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		b1b[name] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, b1b); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix) VALUES (1, 'FULL', 3, 14, 'TSV')`,
		`INSERT INTO payers (member, payer_member, method, updated_by_sub) VALUES ('` + anna + `', NULL, 'DEBIT', 'sub-kasse')`,
		`INSERT INTO payers (member, payer_member, method, updated_by_sub) VALUES ('` + ben + `', '` + anna + `', 'DEBIT', 'sub-kasse')`,
		`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
			VALUES ('c1', '` + anna + `', 'fee-a', 'dep-1', '2027', 1, '2027-01-31', 100, 100, '2027-01-01T00:00:00.000Z', '2035-12-31')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	now := day("2027-02-01")
	s := keyStore(t, path, 1, &now)
	first := schema(t, s)
	payers, err := s.Payers(ctx, "")
	if err != nil || len(payers) != 2 || payers[0].MandateID != nil || payers[1].PayerMember == nil {
		t.Fatalf("payers %+v %v", payers, err)
	}
	if cs, err := s.Charges(ctx, ChargeFilter{}); err != nil || len(cs) != 1 {
		t.Fatalf("charges %+v %v", cs, err)
	}
	set, err := s.Settings(ctx)
	if err != nil || set.Proration != "FULL" || *set.MandatePrefix != "TSV" {
		t.Fatalf("settings %+v %v", set, err)
	}
	for _, table := range []string{"mandates", "audit", "settings", "payers"} {
		var strict bool
		if err := s.db.QueryRow(`SELECT strict FROM pragma_table_list WHERE name = ?`, table).Scan(&strict); err != nil || !strict {
			t.Errorf("%s: strict %v %v", table, strict, err)
		}
	}
	var seq int
	var check string
	if err := s.db.QueryRow(`SELECT mandate_seq, key_check FROM settings`).Scan(&seq, &check); err != nil || seq != 0 || check != testKeys(t, 1).Check() {
		t.Fatalf("settings %d %q %v", seq, check, err)
	}
	if m := mustCreate(t, s, newMandate(ibanDE, anna, ben)); m.Reference != "TSV-1" {
		t.Fatalf("mandate %+v", m)
	}
	s.Close()
	s = keyStore(t, path, 1, &now)
	second := schema(t, s)
	if second != first {
		t.Fatalf("second start changed the schema:\n%s\n---\n%s", first, second)
	}
	if s.KeyState() != KeyOK {
		t.Fatalf("key state %v", s.KeyState())
	}
}

// TestMandates: references count up and are never used twice; the
// payers get DEBIT and the mandate; a held member, a missing prefix and
// a stored IBAN stop it.
func TestMandates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	now := day("2026-11-23")
	s := keyStore(t, path, 1, &now)
	if _, err := s.CreateMandate(ctx, newMandate(ibanDE, anna), "sub-kasse"); !errors.Is(err, ErrSetupMissing) {
		t.Fatalf("without prefix: %v", err)
	}
	setPrefix(t, s)
	if _, err := s.db.Exec(`INSERT INTO member_holds (member, held_since) VALUES (?, '2026-01-01T00:00:00.000Z')`, dora); err != nil {
		t.Fatal(err)
	}
	held := newMandate(ibanDE, anna)
	held.HolderMember = ptr(dora)
	for _, m := range []NewMandate{newMandate(ibanDE, anna, dora), held} {
		if _, err := s.CreateMandate(ctx, m, "sub-kasse"); !errors.Is(err, ErrMemberHeld) {
			t.Fatalf("held: %v", err)
		}
	}
	first := newMandate("de89 3704 0044 0532 0130 00", anna, ben)
	first.HolderMember = ptr(anna)
	m1 := mustCreate(t, s, first)
	if m1.Reference != "VFL-1" || m1.IBAN != "DE89 •••• 3000" || m1.Status != "ACTIVE" || m1.HolderMember == nil || *m1.HolderMember != anna ||
		fmt.Sprint(m1.Payers) != fmt.Sprint([]string{anna, ben}) {
		t.Fatalf("first %+v", m1)
	}
	var e *IBANExistsError
	if _, err := s.CreateMandate(ctx, newMandate(ibanDE, cleo), "sub-kasse"); !errors.As(err, &e) || e.Reference != "VFL-1" || strings.Contains(err.Error(), ibanDE) {
		t.Fatalf("duplicate: %v", err)
	}
	dup := newMandate(ibanDE, cleo)
	dup.AllowDuplicate = true
	m2 := mustCreate(t, s, dup)
	if err := s.DeleteMandate(ctx, m2.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if m3 := mustCreate(t, s, newMandate(ibanAT, cleo)); m2.Reference != "VFL-2" || m3.Reference != "VFL-3" {
		t.Fatalf("references %s %s", m2.Reference, m3.Reference)
	}
	payers, err := s.Payers(ctx, "")
	if err != nil || len(payers) != 3 {
		t.Fatalf("payers %+v %v", payers, err)
	}
	for _, p := range payers {
		if p.Method != "DEBIT" || p.MandateID == nil || (p.Member != cleo && *p.MandateID != m1.ID) {
			t.Errorf("payer %+v", p)
		}
	}
	if err := s.DeleteMandate(ctx, "none", "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown: %v", err)
	}
	if _, err := s.ShowIBAN(ctx, m1.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// The IBAN is nowhere in the file but sealed in iban_enc.
	s.Close()
	for _, name := range []string{path, path + "-wal"} {
		raw, err := os.ReadFile(name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		for _, iban := range []string{ibanDE, ibanAT, ibanDE[4:18], ibanAT[4:16], "0532013000"} {
			if bytes.Contains(raw, []byte(iban)) {
				t.Errorf("%s holds %s", filepath.Base(name), iban)
			}
		}
	}
}

// TestEndMandates: a mandate without payers ends, by changing or deleting
// the last payer or by assigning none; it then takes no payers, and a
// collected one cannot be deleted.
func TestEndMandates(t *testing.T) {
	ctx := context.Background()
	now := day("2027-03-15")
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	ended := func(id, want string) {
		t.Helper()
		var endedOn, retain *string
		if err := s.db.QueryRow(`SELECT ended_on, retain_until FROM mandates WHERE id = ?`, id).Scan(&endedOn, &retain); err != nil {
			t.Fatal(err)
		}
		if want == "" && (endedOn != nil || retain != nil) || want != "" && (endedOn == nil || *endedOn != "2027-03-15" || retain == nil || *retain != want) {
			t.Fatalf("ended_on %v retain_until %v, want %s", endedOn, retain, want)
		}
	}
	byMethod := mustCreate(t, s, NewMandate{HolderName: "A", IBAN: ibanDE, SignedOn: "2026-01-15", Members: []string{anna, ben}, AllowDuplicate: true})
	if _, err := s.PutPayer(ctx, Payer{Member: anna, Method: "DEBIT"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	ended(byMethod.ID, "")
	if p, err := s.PutPayer(ctx, Payer{Member: anna, Method: "TRANSFER"}, "sub-kasse"); err != nil || p.MandateID != nil {
		t.Fatalf("%+v %v", p, err)
	}
	ended(byMethod.ID, "")
	if p, err := s.PutPayer(ctx, Payer{Member: ben, PayerMember: ptr(cleo), Method: "DEBIT"}, "sub-kasse"); err != nil || p.MandateID != nil {
		t.Fatalf("%+v %v", p, err)
	}
	ended(byMethod.ID, "2028-05-15")

	byDelete := mustCreate(t, s, NewMandate{HolderName: "A", IBAN: ibanDE, SignedOn: "2026-01-15", Members: []string{dora}, AllowDuplicate: true})
	if _, err := s.db.Exec(`UPDATE mandates SET last_collected_on = '2027-02-01' WHERE id = ?`, byDelete.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMandate(ctx, byDelete.ID, "sub-kasse"); !errors.Is(err, ErrCollected) {
		t.Fatalf("delete collected: %v", err)
	}
	if err := s.DeletePayer(ctx, dora, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	ended(byDelete.ID, "2028-05-15")

	byAssign := mustCreate(t, s, NewMandate{HolderName: "A", IBAN: ibanDE, SignedOn: "2026-01-15", Members: []string{cleo}, AllowDuplicate: true})
	if m, err := s.SetMandatePayers(ctx, byAssign.ID, []string{}, "sub-kasse"); err != nil || m.EndedOn == nil || len(m.Payers) != 0 {
		t.Fatalf("%+v %v", m, err)
	}
	ended(byAssign.ID, "2028-05-15")
	if _, err := s.SetMandatePayers(ctx, byAssign.ID, []string{cleo}, "sub-kasse"); !errors.Is(err, ErrMandateEnded) {
		t.Fatalf("assign to ended: %v", err)
	}
	if _, err := s.SetMandatePayers(ctx, "none", []string{cleo}, "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("assign to unknown: %v", err)
	}
	// Moving a member to a new mandate ends the old one.
	moved := mustCreate(t, s, NewMandate{HolderName: "A", IBAN: ibanAT, SignedOn: "2026-01-15", Members: []string{anna}})
	mustCreate(t, s, NewMandate{HolderName: "B", IBAN: ibanAT, SignedOn: "2026-01-15", Members: []string{anna}, AllowDuplicate: true})
	ended(moved.ID, "2028-05-15")
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'MANDATE_CHANGED' AND detail = 'ENDED'`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("ENDED rows %d %v", n, err)
	}
}

// TestPurgeMandates: a mandate goes only after retain_until, its payer
// loses the reference; audit rows go only after AuditRetainYears, and the
// trigger refuses UPDATE and an early DELETE.
func TestPurgeMandates(t *testing.T) {
	ctx := context.Background()
	now := day("2005-03-15")
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	m := mustCreate(t, s, NewMandate{HolderName: "A", IBAN: ibanDE, SignedOn: "2005-01-15", Members: []string{anna}})
	if _, err := s.SetMandatePayers(ctx, m.ID, []string{}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// A payer pointing at the ended mandate, as no API does it.
	if _, err := s.db.Exec(`UPDATE payers SET mandate_id = ? WHERE member = ?`, m.ID, anna); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		clock string
		want  PurgedMandates
	}{
		{"2006-05-15", PurgedMandates{}},
		{"2006-05-16", PurgedMandates{Mandates: 1}},
		{"2007-03-15", PurgedMandates{}},
		{"2007-03-16", PurgedMandates{Audit: 3}},
	} {
		now = day(tc.clock)
		if got, err := s.PurgeMandates(ctx); err != nil || got != tc.want {
			t.Errorf("%s: %+v %v, want %+v", tc.clock, got, err, tc.want)
		}
	}
	if p, err := s.Payers(ctx, anna); err != nil || len(p) != 1 || p[0].MandateID != nil {
		t.Fatalf("payer %+v %v", p, err)
	}

	now = time.Now()
	recent := mustCreate(t, s, NewMandate{HolderName: "A", IBAN: ibanDE, SignedOn: "2020-01-15", Members: []string{ben}})
	if _, err := s.db.Exec(`UPDATE audit SET detail = 'X'`); err == nil || !strings.Contains(err.Error(), "immutable") {
		t.Errorf("UPDATE audit: %v", err)
	}
	if _, err := s.db.Exec(`DELETE FROM audit WHERE object_id = ?`, recent.ID); err == nil || !strings.Contains(err.Error(), "retained") {
		t.Errorf("early DELETE audit: %v", err)
	}
	old := time.Now().AddDate(-AuditRetainYears, 0, -2).UTC().Format(timeLayout)
	if _, err := s.db.Exec(`INSERT INTO audit (id, at, sub, action) VALUES ('old', ?, 'sub-kasse', 'IBAN_SHOWN')`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM audit WHERE id = 'old'`); err != nil {
		t.Errorf("DELETE after %d years: %v", AuditRetainYears, err)
	}
	// The clock of the store far ahead: the database keeps what it has
	// to.
	now = day("2100-01-01")
	if got, err := s.PurgeMandates(ctx); err != nil || got != (PurgedMandates{}) {
		t.Fatalf("future clock: %+v %v", got, err)
	}
	if _, err := s.db.Exec(`INSERT INTO audit (id, at, action) VALUES ('bad', '2026-01-01T00:00:00.000Z', 'iban shown')`); err == nil {
		t.Error("action outside [A-Z_] taken")
	}
	if !strings.Contains(auditTrigger(), fmt.Sprintf("'-%d years'", AuditRetainYears)) {
		t.Error("trigger without AuditRetainYears")
	}
}

// TestKeyState: the first start writes the key check; another key, a
// key check missing with mandates, or no key, are seen at the start.
func TestKeyState(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	now := day("2026-11-23")
	s := keyStore(t, path, 1, &now)
	setPrefix(t, s)
	m := mustCreate(t, s, newMandate(ibanDE, anna))
	s.Close()
	if s = keyStore(t, path, 2, &now); s.KeyState() != KeyChanged || !errors.Is(s.CheckKey(KeyForIBAN), ErrKeyChanged) ||
		!errors.Is(s.CheckKey(KeyForCharges), ErrKeyChanged) || s.CheckKey(KeyForMandateWrite) != nil {
		t.Fatalf("other key: %v", s.KeyState())
	}
	if _, err := s.ShowIBAN(ctx, m.ID, "sub-kasse"); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("show with another key: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE settings SET key_check = NULL`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s = keyStore(t, path, 1, &now); s.KeyState() != KeyChanged {
		t.Fatalf("no key check with mandates: %v", s.KeyState())
	}
	// The check matches, but the IBAN was sealed with another key.
	if _, err := s.db.Exec(`UPDATE settings SET key_check = ?`, testKeys(t, 1).Check()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE mandates SET iban_enc = ?`, testKeys(t, 2).Seal(m.ID, ibanDE)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s = keyStore(t, path, 1, &now); s.KeyState() != KeyChanged {
		t.Fatalf("IBAN does not open: %v", s.KeyState())
	}
	s.Close()
	s, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.KeyState() != KeyUnavailable || !errors.Is(s.CheckKey(KeyForMandateWrite), ErrKeyUnavailable) || s.CheckKey(KeyForCharges) != nil {
		t.Fatalf("no key: %v", s.KeyState())
	}
	if _, err := s.CreateMandate(ctx, newMandate(ibanAT, ben), "sub-kasse"); !errors.Is(err, ErrKeyUnavailable) {
		t.Fatalf("create without key: %v", err)
	}
}
