package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/sdk/vosdatakey"
)

// clockStore is a store whose clock is noon of a day in Berlin.
type clockStore struct {
	*Store
	t    *testing.T
	path string
	now  time.Time
}

func (c *clockStore) setDay(day string) {
	c.t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		c.t.Fatal(err)
	}
	c.now = d.Add(11 * time.Hour)
}

func openClock(t *testing.T, day string, k *vosdatakey.Key) *clockStore {
	t.Helper()
	c := &clockStore{t: t, path: filepath.Join(t.TempDir(), "spenden.db")}
	c.setDay(day)
	c.Store = open(t, c.path, Options{Key: k, Now: func() time.Time { return c.now }})
	return c
}

// pseudo is a pseudonym of 43 characters starting with name.
func pseudo(name string) string { return name + strings.Repeat("_", 43-len(name)) }

func yes() *bool { b := true; return &b }
func no() *bool  { b := false; return &b }

func memberDonation(member, day string, cents int64) NewDonation {
	d, _ := time.Parse(time.DateOnly, day)
	return NewDonation{Donor: DonorInput{Member: member}, ReceivedOn: d, AmountCents: cents, Method: "TRANSFER",
		Consideration: no(), MemberObligation: no(), Source: SourceManual}
}

func externalDonation(name string, a *Address, day string, cents int64) NewDonation {
	d, _ := time.Parse(time.DateOnly, day)
	return NewDonation{Donor: DonorInput{External: &ExternalDonor{Name: name, Address: a}}, ReceivedOn: d, AmountCents: cents,
		Method: "CASH", Consideration: no(), Source: SourceManual}
}

func (c *clockStore) count(q string, args ...any) int {
	c.t.Helper()
	var n int
	if err := c.db.QueryRow(q, args...).Scan(&n); err != nil {
		c.t.Fatal(err)
	}
	return n
}

// TestMigrationFromS1a: a database of S1a with data gets the tables of
// S1b, STRICT, and keeps its rows.
func TestMigrationFromS1a(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	first, err := fs.ReadFile(migrationFiles, "migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fstest.MapFS{"migrations/0001_init.sql": {Data: first}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO exemptions (id, kind, office, issued_on, purposes, created_at) VALUES
		('11111111-1111-4111-8111-111111111111', 'FREISTELLUNG', 'FA', '2024-01-02', '["Sport"]', '2024-01-02T10:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := open(t, path, Options{Key: key(t, 1)})
	var strict, version, exemptions int
	if err := s.db.QueryRow(`SELECT count(*) FROM pragma_table_list WHERE name IN ('donors', 'donations') AND strict = 1`).Scan(&strict); err != nil || strict != 2 {
		t.Fatalf("strict tables %d %v", strict, err)
	}
	if err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM exemptions`).Scan(&exemptions); err != nil || exemptions != 1 {
		t.Fatalf("exemptions %d %v", exemptions, err)
	}
}

const (
	donorMember   = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	donorExternal = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	donationOne   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

// insertRow inserts cols into table, with set replacing or (nil value)
// dropping columns.
func insertRow(s *Store, table string, cols, set map[string]any) error {
	all := maps.Clone(cols)
	for k, v := range set {
		if v == nil {
			delete(all, k)
		} else {
			all[k] = v
		}
	}
	names := slices.Sorted(maps.Keys(all))
	args := make([]any, len(names))
	for i, n := range names {
		args[i] = all[n]
	}
	q := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, table, strings.Join(names, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(names)), ", "))
	_, err := s.db.Exec(q, args...)
	return err
}

var (
	memberCols = map[string]any{"id": donorMember, "member": pseudo("m1"), "created_at": "2026-01-01T10:00:00.000000Z", "retain_until": "2027-01-01"}
	extCols    = map[string]any{"id": donorExternal, "ext_name": "Hans Müller", "ext_address_enc": make([]byte, 40), "match_hmac": strings.Repeat("a", 64),
		"created_at": "2026-01-01T10:00:00.000000Z", "retain_until": "2027-01-01"}
	donationCols = map[string]any{"id": donationOne, "donor_id": donorMember, "kind": "MONEY", "received_on": "2026-01-05", "amount_cents": 5000,
		"method": "TRANSFER", "consideration": 0, "member_obligation": 0, "source": "MANUAL", "created_at": "2026-01-05T10:00:00.000000Z",
		"retain_until": "2034-12-31"}
)

// TestChecks: every CHECK of donors and donations, and the triggers.
func TestChecks(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{})
	for _, cols := range []map[string]any{memberCols, extCols} {
		if err := insertRow(s, "donors", cols, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := insertRow(s, "donations", donationCols, nil); err != nil {
		t.Fatal(err)
	}
	other := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	for _, tc := range []struct {
		name  string
		table string
		set   map[string]any
		ok    bool
	}{
		{"donor: member and external", "donors", map[string]any{"id": other, "member": pseudo("m2"), "ext_name": "X", "match_hmac": strings.Repeat("b", 64)}, false},
		{"donor: neither", "donors", map[string]any{"id": other, "member": nil}, false},
		{"donor: member with address", "donors", map[string]any{"id": other, "member": pseudo("m2"), "ext_address_enc": make([]byte, 40)}, false},
		{"donor: member with match", "donors", map[string]any{"id": other, "member": pseudo("m2"), "match_hmac": strings.Repeat("b", 64)}, false},
		{"donor: external without match", "donors", map[string]any{"id": other, "member": nil, "ext_name": "X"}, false},
		{"donor: pseudonym too short", "donors", map[string]any{"id": other, "member": "short"}, false},
		{"donor: pseudonym with dot", "donors", map[string]any{"id": other, "member": pseudo("a.b")}, false},
		{"donor: member twice", "donors", map[string]any{"id": other}, false},
		{"donor: name 101", "donors", map[string]any{"id": other, "member": nil, "ext_name": strings.Repeat("x", 101), "match_hmac": strings.Repeat("b", 64)}, false},
		{"donor: name 100", "donors", map[string]any{"id": other, "member": nil, "ext_name": strings.Repeat("x", 100), "match_hmac": strings.Repeat("b", 64)}, true},
		{"donor: retain not a day", "donors", map[string]any{"id": other, "member": pseudo("m3"), "retain_until": "2027-02-30"}, false},
		{"donation: amount 0", "donations", map[string]any{"id": other, "amount_cents": 0}, false},
		{"donation: negative", "donations", map[string]any{"id": other, "amount_cents": -5}, false},
		{"donation: too much", "donations", map[string]any{"id": other, "amount_cents": 1_000_000_000}, false},
		{"donation: maximum", "donations", map[string]any{"id": "99999999-9999-4999-8999-999999999999", "amount_cents": 999_999_999}, true},
		{"donation: kind", "donations", map[string]any{"id": other, "kind": "STOCK"}, false},
		{"donation: method", "donations", map[string]any{"id": other, "method": "CHEQUE"}, false},
		{"donation: earmark 101", "donations", map[string]any{"id": other, "earmark": strings.Repeat("x", 101)}, false},
		{"donation: consideration 2", "donations", map[string]any{"id": other, "consideration": 2}, false},
		{"donation: consideration missing", "donations", map[string]any{"id": other, "consideration": nil}, false},
		{"donation: source", "donations", map[string]any{"id": other, "source": "CSV"}, false},
		{"donation: import_id manual", "donations", map[string]any{"id": other, "import_id": other}, false},
		{"donation: import without import_id", "donations", map[string]any{"id": other, "source": "IMPORT"}, false},
		{"donation: cancellation positive", "donations", map[string]any{"id": other, "cancels_id": donationOne, "cancel_reason": "OTHER"}, false},
		{"donation: cancellation wrong amount", "donations", map[string]any{"id": other, "cancels_id": donationOne, "cancel_reason": "OTHER", "amount_cents": -4000}, false},
		{"donation: cancellation without reason", "donations", map[string]any{"id": other, "cancels_id": donationOne, "amount_cents": -5000}, false},
		{"donation: cancellation other period", "donations", map[string]any{"id": other, "cancels_id": donationOne, "cancel_reason": "OTHER", "amount_cents": -5000, "retain_until": "2035-12-31"}, false},
		{"donation: cancellation", "donations", map[string]any{"id": other, "cancels_id": donationOne, "cancel_reason": "OTHER", "amount_cents": -5000}, true},
		{"donation: cancelled twice", "donations", map[string]any{"id": "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", "cancels_id": donationOne, "cancel_reason": "OTHER", "amount_cents": -5000}, false},
		{"donation: cancellation of a cancellation", "donations", map[string]any{"id": "ffffffff-ffff-4fff-8fff-ffffffffffff", "cancels_id": other, "cancel_reason": "OTHER", "amount_cents": 5000}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cols := memberCols
			if tc.table == "donations" {
				cols = donationCols
			}
			err := insertRow(s, tc.table, cols, tc.set)
			if (err == nil) != tc.ok {
				t.Fatalf("err %v, want ok %v", err, tc.ok)
			}
		})
	}
	for _, tc := range []struct {
		q  string
		ok bool
	}{
		{`UPDATE donations SET amount_cents = 6000 WHERE id = '` + donationOne + `'`, false},
		{`UPDATE donations SET consideration = 1 WHERE id = '` + donationOne + `'`, false},
		{`UPDATE donations SET member_obligation = NULL WHERE id = '` + donationOne + `'`, false},
		{`UPDATE donations SET created_by_sub = 'sub-x' WHERE id = '` + donationOne + `'`, false},
		{`UPDATE donations SET created_by_sub = NULL WHERE id = '` + donationOne + `'`, true},
		{`UPDATE donations SET retain_until = '2034-12-30' WHERE id = '` + donationOne + `'`, false},
		{`UPDATE donations SET retain_until = '2000-01-01' WHERE id = '` + donationOne + `'`, false},
		{`UPDATE donations SET retain_until = '2036-12-31' WHERE id = '` + donationOne + `'`, true},
		{`DELETE FROM donations WHERE id = '` + other + `'`, false},
		{`DELETE FROM donors WHERE id = '` + donorMember + `'`, false},
		{`DELETE FROM donors WHERE id = '` + donorExternal + `'`, true},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: err %v, want ok %v", tc.q, err, tc.ok)
		}
	}
}

// TestRetainUntilUpdate: S2a may extend retain_until of a donation
// without a cancellation.
func TestRetainUntilUpdate(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{})
	if err := insertRow(s, "donors", memberCols, nil); err != nil {
		t.Fatal(err)
	}
	if err := insertRow(s, "donations", donationCols, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE donations SET retain_until = '2036-12-31'`); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeMatch(t *testing.T) {
	for _, tc := range []struct{ name, postcode, want string }{
		{"Müller, Hans", "09111", "mueller hans\x0009111"},
		{"mueller hans", "09111", "mueller hans\x0009111"},
		{"  MÜLLER ,  Hans  ", "09 111", "mueller hans\x0009111"},
		{"Grüßner\tÖzil Äbel", "", "gruessner oezil aebel\x00"},
		{"STRASSE", "sw1a 1aa", "strasse\x00SW1A1AA"},
		{"Weiß-Müller", "1010", "weissmueller\x001010"},
		{"Müller", "09111", "mueller\x0009111"},
		{"O'Brien & Söhne GmbH 2", "D-01067", "obrien soehne gmbh 2\x00D-01067"},
		{"ẞ", "", "ss\x00"},
		{"José", "", "josé\x00"},
	} {
		if got := NormalizeMatch(tc.name, tc.postcode); got != tc.want {
			t.Errorf("NormalizeMatch(%q, %q) = %q, want %q", tc.name, tc.postcode, got, tc.want)
		}
	}
}

func addr(postcode string) *Address {
	return &Address{Street: "Hauptstraße 5", Postcode: postcode, City: "Chemnitz"}
}

// TestDuplicates: possible duplicates come from match_hmac only, no
// address is opened (AK 6): without the address key, opening would fail.
func TestDuplicates(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{Key: key(t, 1)})
	first, dups, err := s.CreateExternalDonor(ctx, "Müller, Hans", addr("09111"), "sub-k")
	if err != nil || len(dups) != 0 {
		t.Fatalf("%v %v", dups, err)
	}
	if _, dups, err := s.CreateExternalDonor(ctx, "Hans Müller", addr("09 111"), "sub-k"); err != nil || len(dups) != 0 {
		t.Fatalf("other order: %v %v", dups, err)
	}
	if _, dups, err := s.CreateExternalDonor(ctx, "mueller hans", addr("01067"), "sub-k"); err != nil || len(dups) != 0 {
		t.Fatalf("other postcode: %v %v", dups, err)
	}
	second, dups, err := s.CreateExternalDonor(ctx, "mueller hans", nil, "sub-k")
	if err != nil || len(dups) != 0 {
		t.Fatalf("no address is no postcode: %v %v", dups, err)
	}
	// From here on no address can be opened: a call that tried would
	// fail or panic.
	s.addressKey = nil
	found, err := s.FindExternalDonors(ctx, "MÜLLER, Hans", "09111")
	if err != nil || !slices.Equal(found, []string{first.ID}) {
		t.Fatalf("found %v %v", found, err)
	}
	var tx *sql.Tx
	if tx, err = s.db.BeginTx(ctx, nil); err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	matches, err := findMatches(ctx, tx, s.matchHMAC("mueller hans", ""), second.ID)
	if err != nil || len(matches) != 0 {
		t.Fatalf("matches %v %v", matches, err)
	}
	matches, err = findMatches(ctx, tx, s.matchHMAC("Müller Hans", "09111"), "")
	if err != nil || !slices.Equal(matches, []string{first.ID}) {
		t.Fatalf("matches %v %v", matches, err)
	}
}

// TestAddressSealed: addresses are not in the file (the name is, by the
// clarification of the spec), a sealed
// address does not open in another row, and without the key or with
// another external donors stop (AK 5).
func TestAddressSealed(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	s := open(t, path, Options{Key: key(t, 1)})
	a, _, err := s.CreateExternalDonor(ctx, "Hildegard Zwiebelmeier", &Address{Street: "Kastanienallee 77", Postcode: "09111", City: "Oberwiesenthal"}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := s.CreateExternalDonor(ctx, "Bruno Beispiel", &Address{Street: "Lindenweg 3", Postcode: "01067", City: "Dresden"}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if a.Address == nil || a.Address.Postcode != "09111" || a.Address.City != "Oberwiesenthal" || a.Address.Street != nil {
		t.Fatalf("masked %+v", a.Address)
	}
	shown, err := s.ShowAddress(ctx, a.ID, "sub-k")
	if err != nil || shown.Address.Street != "Kastanienallee 77" || shown.Name != "Hildegard Zwiebelmeier" {
		t.Fatalf("%+v %v", shown, err)
	}
	if _, err := s.db.Exec(`UPDATE donors SET ext_address_enc = (SELECT ext_address_enc FROM donors WHERE id = ?) WHERE id = ?`, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ShowAddress(ctx, b.ID, "sub-k"); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("swapped address: %v", err)
	}
	if _, err := s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, plain := range []string{"Kastanienallee", "Oberwiesenthal", "09111"} {
		if strings.Contains(string(raw), plain) {
			t.Errorf("database holds %q", plain)
		}
	}
	s.Close()
	for _, tc := range []struct {
		name string
		key  *vosdatakey.Key
		want error
	}{{"no key", nil, ErrKeyUnavailable}, {"other key", key(t, 2), ErrKeyChanged}} {
		s := open(t, path, Options{Key: tc.key})
		if _, _, err := s.CreateExternalDonor(ctx, "X", nil, "sub-k"); !errors.Is(err, tc.want) {
			t.Errorf("%s create: %v", tc.name, err)
		}
		if _, err := s.UpdateExternalDonor(ctx, a.ID, "X", nil, "sub-k"); !errors.Is(err, tc.want) {
			t.Errorf("%s update: %v", tc.name, err)
		}
		if _, err := s.ShowAddress(ctx, a.ID, "sub-k"); !errors.Is(err, tc.want) {
			t.Errorf("%s show: %v", tc.name, err)
		}
		if _, err := s.AddDonations(ctx, []NewDonation{externalDonation("X", nil, "2026-01-01", 100)}, "sub-k"); !errors.Is(err, tc.want) {
			t.Errorf("%s add: %v", tc.name, err)
		}
		// Reading goes on, without the address.
		d, err := s.Donor(ctx, a.ID)
		if err != nil || d.Address != nil || *d.Name != "Hildegard Zwiebelmeier" {
			t.Errorf("%s read: %+v %v", tc.name, d, err)
		}
		s.Close()
	}
}

// TestAddDonationsAtomic: a bad third row writes nothing and names index
// 2; a member twice is one donor; imported externals are kept (AK 11).
func TestAddDonationsAtomic(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	bad := memberDonation(pseudo("m2"), "2026-11-01", 0)
	_, err := s.AddDonations(ctx, []NewDonation{
		memberDonation(pseudo("m1"), "2026-11-01", 100), externalDonation("Ext", nil, "2026-11-01", 200), bad,
	}, "sub-k")
	var re *RowError
	if !errors.As(err, &re) || re.Index != 2 || re.Field != "amount_cents" || !errors.Is(err, ErrInvalid) {
		t.Fatalf("%v", err)
	}
	for _, table := range []string{"donors", "donations", "audit"} {
		if n := s.count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s has %d rows", table, n)
		}
	}
	importID := "12345678-1234-4234-8234-123456789abc"
	imp := externalDonation("Importierte Person", addr("09111"), "2026-10-01", 300)
	imp.Source, imp.ImportID = SourceImport, &importID
	added, err := s.AddDonations(ctx, []NewDonation{
		memberDonation(pseudo("m1"), "2026-11-01", 100), memberDonation(pseudo("m1"), "2026-11-02", 150), imp,
	}, "sub-k")
	if err != nil || len(added) != 3 {
		t.Fatalf("%v %v", added, err)
	}
	if added[0].DonorID != added[1].DonorID || s.count(`SELECT count(*) FROM donors`) != 2 {
		t.Fatal("a member twice gave two donors")
	}
	if added[2].Source != SourceImport || added[2].ImportID == nil || *added[2].ImportID != importID {
		t.Fatalf("import %+v", added[2])
	}
	if n := s.count(`SELECT count(*) FROM audit WHERE action = 'DONATION_CHANGED' AND detail = 'CREATED'`); n != 3 {
		t.Fatalf("audit %d", n)
	}
	for _, tc := range []struct {
		name  string
		in    []NewDonation
		field string
		err   error
	}{
		{"none", nil, "", ErrInvalid},
		{"too many", make([]NewDonation, MaxDonations+1), "", ErrInvalid},
		{"two donors", []NewDonation{func() NewDonation {
			d := memberDonation(pseudo("m1"), "2026-11-01", 1)
			d.Donor.ID = added[0].DonorID
			return d
		}()}, "donor", ErrInvalid},
		{"unknown id", []NewDonation{func() NewDonation {
			d := memberDonation("", "2026-11-01", 1)
			d.Donor.ID = "99999999-9999-4999-8999-999999999999"
			return d
		}()}, "donor.id", ErrNotFound},
		{"import_id manual", []NewDonation{func() NewDonation {
			d := memberDonation(pseudo("m1"), "2026-11-01", 1)
			d.ImportID = &importID
			return d
		}()}, "import_id", ErrInvalid},
		{"import without import_id", []NewDonation{func() NewDonation {
			d := memberDonation(pseudo("m1"), "2026-11-01", 1)
			d.Source = SourceImport
			return d
		}()}, "import_id", ErrInvalid},
		{"source", []NewDonation{func() NewDonation {
			d := memberDonation(pseudo("m1"), "2026-11-01", 1)
			d.Source = ""
			return d
		}()}, "source", ErrInvalid},
		{"bad pseudonym", []NewDonation{memberDonation("short", "2026-11-01", 1)}, "donor.member", ErrInvalid},
		{"bad country", []NewDonation{func() NewDonation {
			c := "de"
			return externalDonation("X", &Address{Street: "S", Postcode: "1", City: "C", Country: &c}, "2026-11-01", 1)
		}()}, "donor.address.country", ErrInvalid},
	} {
		_, err := s.AddDonations(ctx, tc.in, "sub-k")
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: %v", tc.name, err)
		}
		if tc.field != "" && (!errors.As(err, &re) || re.Field != tc.field) {
			t.Errorf("%s: field of %v", tc.name, err)
		}
	}
}

// TestAddDonationsGroup: rows with the same Group share one new external
// donor; another address in the group is ErrAddressConflict.
func TestAddDonationsGroup(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	row := func(group, postcode string) NewDonation {
		d := externalDonation("Hans Müller", addr(postcode), "2026-11-01", 100)
		d.Donor.External.Group = group
		return d
	}
	g := NormalizeMatch("Hans Müller", "09111")
	added, err := s.AddDonations(ctx, []NewDonation{row(g, "09111"), row(g, "09111"), row(g, "09111"), row("", "09111")}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if added[0].DonorID != added[1].DonorID || added[1].DonorID != added[2].DonorID || added[3].DonorID == added[0].DonorID {
		t.Fatalf("donors %s %s %s %s", added[0].DonorID, added[1].DonorID, added[2].DonorID, added[3].DonorID)
	}
	if n := s.count(`SELECT count(*) FROM donors`); n != 2 {
		t.Fatalf("%d donors", n)
	}
	other := row(g, "09111")
	other.Donor.External.Address.Street = "Anderer Weg 1"
	_, err = s.AddDonations(ctx, []NewDonation{row(g, "09111"), other}, "sub-k")
	var re *RowError
	if !errors.Is(err, ErrAddressConflict) || !errors.As(err, &re) || re.Index != 1 {
		t.Fatalf("%v", err)
	}
	if n := s.count(`SELECT count(*) FROM donors`); n != 2 {
		t.Fatalf("conflict wrote donors: %d", n)
	}
}

// TestRetentionAndPurge: periods of donation and donor follow R13-c and
// R13-d, also after a second donation; the run deletes the day after
// retain_until, an original with its cancellation and then the donor
// (AK 10). The clock is in the past, so the database's own day is later.
func TestRetentionAndPurge(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2016-03-01", key(t, 1))
	m := pseudo("m1")
	first, err := s.AddDonations(ctx, []NewDonation{memberDonation(m, "2015-06-30", 1000)}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if first[0].RetainUntil != "2023-12-31" {
		t.Fatalf("donation %s", first[0].RetainUntil)
	}
	donor := first[0].DonorID
	retain := func() string {
		var d string
		if err := s.db.QueryRow(`SELECT retain_until FROM donors WHERE id = ?`, donor).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	if got := retain(); got != "2023-12-31" {
		t.Fatalf("donor %s", got)
	}
	s.setDay("2017-02-01")
	second, err := s.AddDonations(ctx, []NewDonation{memberDonation(m, "2017-01-02", 2000)}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if second[0].RetainUntil != "2025-12-31" || retain() != "2025-12-31" {
		t.Fatalf("second %s donor %s", second[0].RetainUntil, retain())
	}
	cancel, err := s.CancelDonation(ctx, first[0].ID, "RETURNED", "sub-k")
	if err != nil || cancel.RetainUntil != "2023-12-31" || cancel.AmountCents != -1000 {
		t.Fatalf("%+v %v", cancel, err)
	}
	// A donor without donations: a year to the day.
	lone, _, err := s.CreateExternalDonor(ctx, "Ohne Spende", nil, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	var loneUntil string
	if err := s.db.QueryRow(`SELECT retain_until FROM donors WHERE id = ?`, lone.ID).Scan(&loneUntil); err != nil || loneUntil != "2018-02-01" {
		t.Fatalf("lone %s %v", loneUntil, err)
	}
	purge := func(day string, donations, donors int) {
		t.Helper()
		s.setDay(day)
		d, o, err := s.PurgeDonations(ctx)
		if err != nil || d != donations || o != donors {
			t.Fatalf("%s: purged %d donations %d donors %v, want %d %d", day, d, o, err, donations, donors)
		}
	}
	purge("2018-02-01", 0, 0)
	purge("2018-02-02", 0, 1)
	purge("2023-12-31", 0, 0)
	purge("2024-01-01", 2, 0)
	if n := s.count(`SELECT count(*) FROM donations`); n != 1 {
		t.Fatalf("%d donations left", n)
	}
	purge("2025-12-31", 0, 0)
	purge("2026-01-01", 1, 1)
	if n := s.count(`SELECT count(*) FROM donors`); n != 0 {
		t.Fatalf("%d donors left", n)
	}
}

// TestPurgeByDatabaseDay: the store's day ahead of the database's
// (Berlin after midnight, UTC before) deletes nothing the trigger keeps.
func TestPurgeByDatabaseDay(t *testing.T) {
	ctx := context.Background()
	today := time.Now().UTC()
	s := openClock(t, today.AddDate(-1, 0, 0).Format(time.DateOnly), key(t, 1))
	if err := insertRow(s.Store, "donors", memberCols, nil); err != nil {
		t.Fatal(err)
	}
	if err := insertRow(s.Store, "donations", donationCols, map[string]any{"retain_until": today.Format(time.DateOnly)}); err != nil {
		t.Fatal(err)
	}
	s.setDay(today.AddDate(0, 0, 1).Format(time.DateOnly))
	if d, _, err := s.PurgeDonations(ctx); err != nil || d != 0 {
		t.Fatalf("purged %d %v", d, err)
	}
}

func TestCancel(t *testing.T) {
	ctx := context.Background()
	s := openClock(t, "2026-11-24", key(t, 1))
	added, err := s.AddDonations(ctx, []NewDonation{memberDonation(pseudo("m1"), "2026-11-01", 1234)}, "sub-k")
	if err != nil || !added[0].Receiptable {
		t.Fatalf("%+v %v", added, err)
	}
	if _, err := s.CancelDonation(ctx, added[0].ID, "WRONG", "sub-k"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("reason: %v", err)
	}
	c, err := s.CancelDonation(ctx, added[0].ID, "ENTRY_ERROR", "sub-k")
	if err != nil || c.AmountCents != -1234 || c.CancelsID == nil || *c.CancelsID != added[0].ID || c.Receiptable || c.RetainUntil != added[0].RetainUntil {
		t.Fatalf("%+v %v", c, err)
	}
	list, err := s.Donations(ctx, DonationFilter{Year: 2026})
	if err != nil || len(list) != 2 || !list[0].Cancelled || list[0].Receiptable {
		t.Fatalf("%+v %v", list, err)
	}
	if _, err := s.CancelDonation(ctx, added[0].ID, "OTHER", "sub-k"); !errors.Is(err, ErrAlreadyCancelled) {
		t.Fatalf("twice: %v", err)
	}
	if _, err := s.CancelDonation(ctx, c.ID, "OTHER", "sub-k"); !errors.Is(err, ErrIsCancellation) {
		t.Fatalf("of cancellation: %v", err)
	}
	if _, err := s.CancelDonation(ctx, "99999999-9999-4999-8999-999999999999", "OTHER", "sub-k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if n := s.count(`SELECT count(*) FROM audit WHERE action = 'DONATION_CHANGED' AND detail = 'CANCELLED' AND object_id = ?`, added[0].ID); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if err := s.DeleteDonor(ctx, added[0].DonorID, "sub-k"); !errors.Is(err, ErrInUse) {
		t.Fatalf("delete: %v", err)
	}
	if list, _ := s.Donations(ctx, DonationFilter{Year: 2025}); len(list) != 0 {
		t.Fatal("year filter")
	}
}
