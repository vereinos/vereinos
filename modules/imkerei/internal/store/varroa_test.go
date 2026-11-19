package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// TestVarroaValue: the cases of lib/varroa.test.ts in the surface.
func TestVarroaValue(t *testing.T) {
	for _, tc := range []struct {
		name              string
		method            string
		mites, days, gram int
		want              float64
		ok                bool
	}{
		{"21 mites in 3 days", VarroaNaturalFall, 21, 3, 0, 7.0, true},
		{"6 mites in 50 g", VarroaSugarRoll, 6, 0, 50, 1.2, true},
		{"wash 15 mites in 50 g", VarroaAlcoholWash, 15, 0, 50, 3.0, true},
		{"no mites in 7 days", VarroaNaturalFall, 0, 7, 0, 0, true},
		{"fall without days", VarroaNaturalFall, 5, 0, 0, 0, false},
		{"sample without grams", VarroaSugarRoll, 5, 0, 0, 0, false},
		{"unknown method", "GUESS", 5, 3, 50, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := VarroaValue(tc.method, tc.mites, tc.days, tc.gram)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("VarroaValue = %v, %v; want %v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	if d := VarroaDays("2026-07-10", ref("2026-07-07")); d != 3 {
		t.Errorf("days = %d", d)
	}
	// Across the change to summer time the days stay whole.
	if d := VarroaDays("2026-03-30", ref("2026-03-27")); d != 3 {
		t.Errorf("days over DST = %d", d)
	}
}

// TestMigration0019 runs 0019 on a database at version 18 with a hive:
// rows stay, the CHECKs hold the bounds of a count, a second start
// changes nothing.
func TestMigration0019(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n >= "migrations/0019" })
	if len(names) != 18 {
		t.Fatalf("migrations 1 to 18: %v", names)
	}
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const stamp = "2026-07-10T10:00:00.000Z"
	for _, q := range []string{
		`INSERT INTO apiaries (id, owner_sub, name, created_at, updated_at) VALUES ('a', 'o', 'Garten', '` + stamp + `', '` + stamp + `')`,
		`INSERT INTO hives (id, apiary_id, name, status, created_at, updated_at) VALUES ('h', 'a', 'Volk', 'ACTIVE', '` + stamp + `', '` + stamp + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	was := dump(t, before, "hives")
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version = %d", v)
	}
	if got := dump(t, s, "hives"); got != was {
		t.Errorf("hives changed:\n%s\nwas\n%s", got, was)
	}
	insert := func(method, date, board, grams string, mites int) error {
		_, err := s.db.Exec(`INSERT INTO varroa_counts (id, apiary_id, hive_id, method, date, board_inserted_at, mites, bee_grams, created_at, updated_at)
			VALUES (lower(hex(randomblob(16))), 'a', 'h', ?, ?, nullif(?, ''), ?, nullif(?, ''), ?, ?)`,
			method, date, board, mites, grams, stamp, stamp)
		return err
	}
	for _, tc := range []struct {
		name                       string
		method, date, board, grams string
		mites                      int
		ok                         bool
	}{
		{"fall over 3 days", "NATURAL_FALL", "2026-07-10", "2026-07-07", "", 21, true},
		{"fall over 1 day", "NATURAL_FALL", "2026-07-10", "2026-07-09", "", 0, true},
		{"fall over 30 days", "NATURAL_FALL", "2026-07-31", "2026-07-01", "", 3, true},
		{"fall over 0 days", "NATURAL_FALL", "2026-07-10", "2026-07-10", "", 3, false},
		{"fall over 31 days", "NATURAL_FALL", "2026-08-01", "2026-07-01", "", 3, false},
		{"board after the count", "NATURAL_FALL", "2026-07-10", "2026-07-12", "", 3, false},
		{"fall without board", "NATURAL_FALL", "2026-07-10", "", "", 3, false},
		{"fall with grams", "NATURAL_FALL", "2026-07-10", "2026-07-07", "50", 3, false},
		{"sugar roll", "SUGAR_ROLL", "2026-07-10", "", "50", 6, true},
		{"wash of 500 g", "ALCOHOL_WASH", "2026-07-10", "", "500", 6, true},
		{"sample without grams", "SUGAR_ROLL", "2026-07-10", "", "", 6, false},
		{"sample with a board", "ALCOHOL_WASH", "2026-07-10", "2026-07-07", "50", 6, false},
		{"sample of 0 g", "SUGAR_ROLL", "2026-07-10", "", "0", 6, false},
		{"sample of 501 g", "SUGAR_ROLL", "2026-07-10", "", "501", 6, false},
		{"100000 mites", "SUGAR_ROLL", "2026-07-10", "", "50", 100000, true},
		{"100001 mites", "SUGAR_ROLL", "2026-07-10", "", "50", 100001, false},
		{"negative mites", "SUGAR_ROLL", "2026-07-10", "", "50", -1, false},
		{"unknown method", "GUESS", "2026-07-10", "", "50", 1, false},
		{"no day", "SUGAR_ROLL", "2026-07-10T10:00:00.000Z", "", "50", 1, false},
		{"no real day", "SUGAR_ROLL", "2026-02-30", "", "50", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := insert(tc.method, tc.date, tc.board, tc.grams, tc.mites); (err == nil) != tc.ok {
				t.Fatalf("insert: %v, want ok %v", err, tc.ok)
			}
		})
	}
	for _, q := range []string{
		`INSERT INTO varroa_thresholds (owner_sub, month, fall_per_day) VALUES ('o', 13, 1)`,
		`INSERT INTO varroa_thresholds (owner_sub, month, fall_per_day) VALUES ('o', 7, -1)`,
		`INSERT INTO varroa_counts (id, apiary_id, hive_id, method, date, mites, bee_grams, note, created_at, updated_at)
			VALUES ('n', 'a', 'h', 'SUGAR_ROLL', '2026-07-10', 1, 50, '` + strings.Repeat("x", 1001) + `', '` + stamp + `', '` + stamp + `')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s went through", q)
		}
	}
	schemaAfter := schema(t, s)
	_ = s.Close()
	s = open(t, path)
	if v := userVersion(t, s); v != latest(t) || schema(t, s) != schemaAfter {
		t.Fatalf("second start: version %d", v)
	}
	// Counts go with their hive.
	if _, err := s.db.Exec(`DELETE FROM hives WHERE id = 'h'`); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "varroa_counts"); n != 0 {
		t.Errorf("%d counts left with the hive gone", n)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}

// fall is a natural fall of mites counted on day after days.
func fall(hive, day string, days, mites int) VarroaCount {
	d, _ := time.Parse(time.DateOnly, day)
	board := d.AddDate(0, 0, -days).Format(time.DateOnly)
	return VarroaCount{HiveID: hive, Method: VarroaNaturalFall, Date: day, BoardInsertedAt: &board, Mites: mites}
}

// TestVarroaStatus: the latest count of the last 45 days against the
// threshold of its month, a treatment since clearing it.
func TestVarroaStatus(t *testing.T) {
	ctx := context.Background()
	july := time.Date(2026, 7, 20, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		now       time.Time
		counts    []VarroaCount
		treatedAt *time.Time
		// own thresholds for July, nil keeps the defaults
		own       *float64
		want      bool
		threshold *float64
		none      bool
	}{
		{name: "july 12 a day", now: july, counts: []VarroaCount{fall("", "2026-07-18", 3, 36)}, want: true, threshold: ref(10.0)},
		{name: "treated after", now: july, counts: []VarroaCount{fall("", "2026-07-18", 3, 36)},
			treatedAt: ref(time.Date(2026, 7, 19, 8, 0, 0, 0, time.UTC)), threshold: ref(10.0)},
		{name: "treated the same day", now: july, counts: []VarroaCount{fall("", "2026-07-18", 3, 36)},
			treatedAt: ref(time.Date(2026, 7, 18, 16, 0, 0, 0, time.UTC)), threshold: ref(10.0)},
		{name: "treated before", now: july, counts: []VarroaCount{fall("", "2026-07-18", 3, 36)},
			treatedAt: ref(time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC)), want: true, threshold: ref(10.0)},
		{name: "equal to the threshold", now: july, counts: []VarroaCount{fall("", "2026-07-18", 3, 30)}, threshold: ref(10.0)},
		{name: "april without threshold", now: time.Date(2026, 4, 20, 10, 0, 0, 0, time.UTC),
			counts: []VarroaCount{fall("", "2026-04-18", 3, 300)}},
		{name: "older than 45 days", now: july, counts: []VarroaCount{fall("", "2026-06-04", 3, 300)}, none: true},
		{name: "45 days old", now: july, counts: []VarroaCount{fall("", "2026-06-05", 3, 300)}, want: true, threshold: ref(5.0)},
		{name: "own threshold 8", now: july, counts: []VarroaCount{fall("", "2026-07-18", 1, 9)}, own: ref(8.0), want: true, threshold: ref(8.0)},
		{name: "the latest counts", now: july, counts: []VarroaCount{fall("", "2026-07-10", 3, 90), fall("", "2026-07-18", 3, 3)},
			threshold: ref(10.0)},
		{name: "sample above 3 per 10 g", now: july,
			counts: []VarroaCount{{Method: VarroaSugarRoll, Date: "2026-07-18", Mites: 20, BeeGrams: ref(50)}}, want: true, threshold: ref(3.0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newShareFixture(t)
			s := f.s
			*f.now = tc.now
			for _, c := range tc.counts {
				c.HiveID = f.hive.ID
				if _, err := s.CreateVarroaCount(ctx, f.owner, c); err != nil {
					t.Fatal(err)
				}
				*f.now = f.now.Add(time.Second)
			}
			if tc.treatedAt != nil {
				if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, *tc.treatedAt, Treatment{Product: "Ameisensäure"})); err != nil {
					t.Fatal(err)
				}
			}
			if tc.own != nil {
				var months [12]VarroaMonth
				months[6].FallPerDay = tc.own
				if _, err := s.SetVarroaThresholds(ctx, "o", months); err != nil {
					t.Fatal(err)
				}
			}
			list, err := s.VarroaStatus(ctx, f.owner, *f.now)
			if err != nil {
				t.Fatal(err)
			}
			if tc.none {
				if len(list) != 0 {
					t.Fatalf("status %+v, want none", list)
				}
				return
			}
			if len(list) != 1 {
				t.Fatalf("status %+v", list)
			}
			st := list[0]
			if st.TreatmentNeeded != tc.want || st.HiveID != f.hive.ID || st.ApiaryID != f.a.ID {
				t.Errorf("status %+v, want treatment needed %v", st, tc.want)
			}
			if (st.Threshold == nil) != (tc.threshold == nil) || (st.Threshold != nil && *st.Threshold != *tc.threshold) {
				t.Errorf("threshold %v, want %v", st.Threshold, tc.threshold)
			}
		})
	}
}

// TestVarroaStatusShares: helpers see the hives of the apiaries shared
// with them under the thresholds of the keeper; not active hives are left
// out.
func TestVarroaStatusShares(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	*f.now = time.Date(2026, 7, 20, 10, 0, 0, 0, time.UTC)
	wald, err := s.CreateHive(ctx, f.otherOwner, Hive{ApiaryID: f.other.ID, Name: "Waldvolk"})
	if err != nil {
		t.Fatal(err)
	}
	dead, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Tot", Status: StatusDead})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		actor Actor
		count VarroaCount
	}{
		{f.editor, fall(f.hive.ID, "2026-07-18", 1, 9)},
		{f.otherOwner, fall(wald.ID, "2026-07-18", 1, 90)},
		{f.owner, fall(dead.ID, "2026-07-18", 1, 90)},
	} {
		if _, err := s.CreateVarroaCount(ctx, c.actor, c.count); err != nil {
			t.Fatal(err)
		}
	}
	// The keeper's own threshold holds for the helper too.
	var months [12]VarroaMonth
	months[6].FallPerDay = ref(8.0)
	if _, err := s.SetVarroaThresholds(ctx, "o", months); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Actor{f.editor, f.viewer, f.owner} {
		list, err := s.VarroaStatus(ctx, a, *f.now)
		if err != nil || len(list) != 1 || list[0].HiveID != f.hive.ID || !list[0].TreatmentNeeded || *list[0].Threshold != 8 {
			t.Errorf("%s: %+v, %v", a.Sub, list, err)
		}
	}
	if list, err := s.VarroaStatus(ctx, f.stranger, *f.now); err != nil || len(list) != 0 {
		t.Errorf("stranger: %+v, %v", list, err)
	}
}

// TestVarroaCounts: rights, replay and delete.
func TestVarroaCounts(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	c := fall(f.hive.ID, "2026-10-25", 3, 6)
	c.ID = "0f9b3c1e-5d2a-4c8e-9a7b-1e2d3c4b5a69"
	mine, err := s.CreateVarroaCount(ctx, f.editor, c)
	if err != nil || mine.ApiaryID != f.a.ID || *mine.CreatedBy != "ed" {
		t.Fatalf("create: %+v, %v", mine, err)
	}
	again, err := s.CreateVarroaCount(ctx, f.editor, c)
	if !errors.Is(err, ErrReplay) || again.ID != c.ID {
		t.Fatalf("replay: %+v, %v", again, err)
	}
	if _, err := s.CreateVarroaCount(ctx, f.owner, c); !errors.Is(err, ErrIDTaken) || errors.Is(err, ErrReplay) {
		t.Fatalf("other actor, same id: %v", err)
	}
	if _, err := s.CreateVarroaCount(ctx, f.viewer, fall(f.hive.ID, "2026-10-25", 3, 6)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer: %v", err)
	}
	if _, err := s.CreateVarroaCount(ctx, f.stranger, fall(f.hive.ID, "2026-10-25", 3, 6)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	keeper, err := s.CreateVarroaCount(ctx, f.owner, fall(f.hive.ID, "2026-10-24", 3, 6))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteVarroaCount(ctx, f.editor, keeper.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor deletes the keeper's count: %v", err)
	}
	list, err := s.VarroaCounts(ctx, f.viewer, VarroaCountFilter{HiveID: f.hive.ID})
	if err != nil || len(list) != 2 || list[0].ID != mine.ID {
		t.Fatalf("list: %+v, %v", list, err)
	}
	if err := s.DeleteVarroaCount(ctx, f.editor, mine.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteVarroaCount(ctx, f.owner, keeper.ID); err != nil {
		t.Fatal(err)
	}
}

// TestVarroaExportErase: the counts in the hive, the own thresholds and
// the counts at apiaries of others in the export; erase takes the counts
// with the hives and unlinks the helper.
func TestVarroaExportErase(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	own, err := s.CreateVarroaCount(ctx, f.owner, fall(f.hive.ID, "2026-10-20", 3, 6))
	if err != nil {
		t.Fatal(err)
	}
	helped, err := s.CreateVarroaCount(ctx, f.editor, fall(f.hive.ID, "2026-10-21", 3, 9))
	if err != nil {
		t.Fatal(err)
	}
	var months [12]VarroaMonth
	months[9].FallPerDay = ref(2.0)
	if _, err := s.SetVarroaThresholds(ctx, "o", months); err != nil {
		t.Fatal(err)
	}
	e, err := s.Export(ctx, "o")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Apiaries[0].Hives[0].VarroaCounts; len(got) != 2 || got[0].ID != own.ID {
		t.Errorf("counts in the hive: %+v", got)
	}
	if e.VarroaThresholds == nil || e.VarroaThresholds.ConfirmedAt == nil || *e.VarroaThresholds.Months[9].FallPerDay != 2 {
		t.Errorf("thresholds: %+v", e.VarroaThresholds)
	}
	ed, err := s.Export(ctx, "ed")
	if err != nil {
		t.Fatal(err)
	}
	if len(ed.AuthoredVarroaCounts) != 1 || ed.AuthoredVarroaCounts[0].ID != helped.ID || ed.VarroaThresholds != nil {
		t.Errorf("helper export: %+v, %+v", ed.AuthoredVarroaCounts, ed.VarroaThresholds)
	}

	if err := s.Erase(ctx, "ed"); err != nil {
		t.Fatal(err)
	}
	c, err := s.VarroaCount(ctx, f.owner, helped.ID)
	if err != nil || c.CreatedBy != nil {
		t.Fatalf("helper's count after erase: %+v, %v", c, err)
	}
	if err := s.Erase(ctx, "o"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"varroa_counts", "varroa_thresholds", "varroa_threshold_reviews"} {
		if n := countRows(t, s, table); n != 0 {
			t.Errorf("%s: %d rows after erase", table, n)
		}
	}
}

// TestVarroaThresholds: defaults until set, set and confirmed, reset.
func TestVarroaThresholds(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	th, err := s.VarroaThresholds(ctx, "o")
	if err != nil || th.ConfirmedAt != nil || *th.For(VarroaNaturalFall, 7) != 10 || th.For(VarroaNaturalFall, 4) != nil ||
		*th.For(VarroaSugarRoll, 6) != 3 || th.For(VarroaAlcoholWash, 10) != nil {
		t.Fatalf("defaults: %+v, %v", th, err)
	}
	var months [12]VarroaMonth
	for i := range months {
		months[i].FallPerDay = defaultFallPerDay[i]
	}
	months[6].FallPerDay = ref(8.0)
	th, err = s.SetVarroaThresholds(ctx, "o", months)
	if err != nil || th.ConfirmedAt == nil || *th.For(VarroaNaturalFall, 7) != 8 || th.For(VarroaSugarRoll, 7) != nil || !th.Months[0].Custom {
		t.Fatalf("set: %+v, %v", th, err)
	}
	// A helper reads the keeper's values, never when they were confirmed.
	shared, err := s.ApiaryVarroaThresholds(ctx, f.viewer, f.a.ID)
	if err != nil || shared.ConfirmedAt != nil || *shared.For(VarroaNaturalFall, 7) != 8 {
		t.Fatalf("shared: %+v, %v", shared, err)
	}
	if _, err := s.ApiaryVarroaThresholds(ctx, f.stranger, f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	th, err = s.ResetVarroaThresholds(ctx, "o")
	if err != nil || th.ConfirmedAt != nil || *th.For(VarroaNaturalFall, 7) != 10 || th.Months[0].Custom {
		t.Fatalf("reset: %+v, %v", th, err)
	}
}
