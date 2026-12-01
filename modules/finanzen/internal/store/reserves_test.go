package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"
)

// reserve creates a reserve of kind as sub-kasse.
func (f fixture) reserve(t *testing.T, kind string, planned *int) ReserveDetail {
	t.Helper()
	d, err := f.s.CreateReserve(context.Background(), ReserveInput{Kind: kind, Name: "Rücklage " + kind, Purpose: "Vorhaben", PlannedYear: planned}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// move records a move on the reserve id and returns the new move.
func (f fixture) move(t *testing.T, id string, year int, kind string, cents int64, on string) ReserveMove {
	t.Helper()
	d, err := f.s.RecordReserveMove(context.Background(), id, ReserveMoveInput{Year: year, Kind: kind, AmountCents: cents, DecidedOn: on,
		DecidedBody: BodyMembersMeeting}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return d.Moves[len(d.Moves)-1]
}

// TestReserveTriggers: the database refuses to change a move, to change
// a reserve with a move (but lets it lose created_by_sub), INSERT OR
// REPLACE of either, deleting before the end of the period, a negative
// total and a reversal of a reversal (AK 1).
func TestReserveTriggers(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	r := f.reserve(t, ReserveFree, nil)
	m := f.move(t, r.ID, 2026, MoveAllocate, 1_000, "2026-03-01")
	rev, err := f.s.ReverseReserveMove(ctx, m.ID, "Tippfehler", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	reversal := rev.Moves[1].ID
	m2 := f.move(t, r.ID, 2026, MoveAllocate, 500, "2026-03-02")
	id, mv := "'"+r.ID+"'", "'"+m2.ID+"'"
	insertMove := func(id, reverses, kind string, cents int) string {
		q := `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, decided_on, decided_body, reverses_id, reason, recorded_at, retain_until)
			VALUES ('` + id + `', '` + r.ID + `', 2026, '` + kind + `', ` + strconv.Itoa(cents)
		if reverses == "" {
			return q + `, '2026-03-01', 'BOARD', NULL, NULL, 'x', '2036-12-31')`
		}
		return q + `, NULL, NULL, '` + reverses + `', 'Grund', 'x', '2036-12-31')`
	}
	for _, tc := range []struct{ name, q string }{
		{"change move", `UPDATE reserve_moves SET amount_cents = 1 WHERE id = ` + mv},
		{"touch move", `UPDATE reserve_moves SET id = id WHERE id = ` + mv},
		{"clear sub of move", `UPDATE reserve_moves SET recorded_by_sub = NULL WHERE id = ` + mv},
		{"change reserve with move", `UPDATE reserves SET name = 'Neu' WHERE id = ` + id},
		{"lower retain_until", `UPDATE reserves SET retain_until = '2030-12-31' WHERE id = ` + id},
		{"other sub", `UPDATE reserves SET created_by_sub = 'sub-other' WHERE id = ` + id},
		{"replace reserve", `INSERT OR REPLACE INTO reserves (id, kind, name, purpose, created_year, created_at, retain_until)
			VALUES (` + id + `, 'FREE', 'x', '', 2026, 'x', '2036-12-31')`},
		{"replace move", `INSERT OR REPLACE INTO reserve_moves (id, reserve_id, year, kind, amount_cents, decided_on, decided_body, recorded_at, retain_until)
			VALUES (` + mv + `, ` + id + `, 2026, 'ALLOCATE', 9, '2026-03-01', 'BOARD', 'x', '2036-12-31')`},
		{"replace reversal", `INSERT OR REPLACE INTO reserve_moves (id, reserve_id, year, kind, amount_cents, reverses_id, reason, recorded_at, retain_until)
			VALUES ('` + NewUUID() + `', ` + id + `, 2026, 'ALLOCATE', 1000, '` + m.ID + `', 'x', 'x', '2036-12-31')`},
		{"delete move", `DELETE FROM reserve_moves WHERE id = ` + mv},
		{"delete reserve", `DELETE FROM reserves WHERE id = ` + id},
		{"negative total", insertMove(NewUUID(), "", MoveRelease, 501)},
		{"reversal of reversal", insertMove(NewUUID(), reversal, MoveAllocate, 1_000)},
		{"reversal of other amount", insertMove(NewUUID(), m2.ID, MoveAllocate, 400)},
		{"reversal of other kind", insertMove(NewUUID(), m2.ID, MoveRelease, 500)},
		{"reversal without reason", `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, reverses_id, recorded_at, retain_until)
			VALUES ('` + NewUUID() + `', ` + id + `, 2026, 'ALLOCATE', 500, ` + mv + `, 'x', '2036-12-31')`},
		{"move without decision", `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, recorded_at, retain_until)
			VALUES ('` + NewUUID() + `', ` + id + `, 2026, 'ALLOCATE', 5, 'x', '2036-12-31')`},
		{"kind of reserve", `INSERT INTO reserves (id, kind, name, purpose, created_year, created_at, retain_until)
			VALUES ('` + NewUUID() + `', 'CAPITAL', 'x', '', 2026, 'x', '2036-12-31')`},
		{"amount 0", insertMove(NewUUID(), "", MoveAllocate, 0)},
		{"year no fiscal year", `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, decided_on, decided_body, recorded_at, retain_until)
			VALUES ('` + NewUUID() + `', ` + id + `, 2030, 'ALLOCATE', 5, '2030-01-01', 'BOARD', 'x', '2040-12-31')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.db.Exec(tc.q); err == nil {
				t.Errorf("%s passed", tc.name)
			}
		})
	}
	got, err := f.s.Reserve(ctx, r.ID)
	if err != nil || got.BalanceCents != 500 || len(got.Moves) != 3 || got.Name != "Rücklage FREE" {
		t.Fatalf("%+v %v", got, err)
	}
	// A reserve may lose its sub, also with moves; one without moves goes.
	if _, err := f.s.db.Exec(`UPDATE reserves SET created_by_sub = NULL WHERE id = ` + id); err != nil {
		t.Fatal(err)
	}
	empty := f.reserve(t, ReservePurpose, nil)
	if _, err := f.s.db.Exec(`DELETE FROM reserves WHERE id = ?`, empty.ID); err != nil {
		t.Fatal(err)
	}
}

// TestReserveRetainUntil: a reserve is kept until December 31st of its
// year of creation + 10, raised by a move of a later year, never lowered
// by one of an earlier year.
func TestReserveRetainUntil(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2026-06-01"), Options{})
	if _, err := f.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	r := f.reserve(t, ReserveReplacement, nil)
	retain := func() string {
		t.Helper()
		var v string
		if err := f.s.db.QueryRow(`SELECT retain_until FROM reserves WHERE id = ?`, r.ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := retain(); v != "2036-12-31" {
		t.Fatal(v)
	}
	c.set(noon("2027-02-01"))
	f.move(t, r.ID, 2027, MoveAllocate, 100, "2027-01-15")
	if v := retain(); v != "2037-12-31" {
		t.Fatal(v)
	}
	f.move(t, r.ID, 2026, MoveAllocate, 100, "2027-01-20")
	if v := retain(); v != "2037-12-31" {
		t.Fatal(v)
	}
	var moveRetain string
	if err := f.s.db.QueryRow(`SELECT retain_until FROM reserve_moves WHERE year = 2026`).Scan(&moveRetain); err != nil || moveRetain != "2036-12-31" {
		t.Fatalf("%s %v", moveRetain, err)
	}
}

// TestReserveYearEnds: a release beyond the state at the end of its year
// or of a later year, and a reversal of an allocation that would leave a
// year below 0, are ErrReserveNegative and write nothing; ErrMoveReversed
// for a second reversal, ErrIsReversal for a reversal of a reversal
// (AK 4, 5).
func TestReserveYearEnds(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2025-06-01"), Options{})
	c.set(noon("2026-06-01"))
	if _, err := f.s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	r := f.reserve(t, ReservePurpose, ptr(2028))
	a25 := f.move(t, r.ID, 2025, MoveAllocate, 1_000, "2025-11-01")
	f.move(t, r.ID, 2026, MoveRelease, 800, "2026-03-01")
	rec := func(year int, kind string, cents int64) error {
		_, err := f.s.RecordReserveMove(ctx, r.ID, ReserveMoveInput{Year: year, Kind: kind, AmountCents: cents, DecidedOn: "2026-05-01",
			DecidedBody: BodyBoard}, "sub-kasse")
		return err
	}
	for _, tc := range []struct {
		name  string
		year  int
		kind  string
		cents int64
	}{
		{"over the state of its year", 2026, MoveRelease, 201},
		// 2025 ends at 1.000, 2026 at 200: 300 out of 2025 leaves 2026 at −100.
		{"over the state of a later year", 2025, MoveRelease, 300},
	} {
		if err := rec(tc.year, tc.kind, tc.cents); !errors.Is(err, ErrReserveNegative) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if err := rec(2025, MoveRelease, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ReverseReserveMove(ctx, a25.ID, "Beschluss aufgehoben", "sub-kasse"); !errors.Is(err, ErrReserveNegative) {
		t.Fatalf("reverse allocation: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM reserve_moves`); n != 3 {
		t.Fatalf("%d moves", n)
	}
	d, err := f.s.Reserve(ctx, r.ID)
	if err != nil || d.BalanceCents != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	// Reversing the release of 2026 brings 800 back; a second reversal and
	// a reversal of the reversal fail.
	release := d.Moves[2]
	if release.Year != 2026 || release.Kind != MoveRelease {
		t.Fatalf("%+v", d.Moves)
	}
	d, err = f.s.ReverseReserveMove(ctx, release.ID, "falsches Jahr", "sub-kasse")
	if err != nil || d.BalanceCents != 800 {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := f.s.ReverseReserveMove(ctx, release.ID, "nochmal", "sub-kasse"); !errors.Is(err, ErrMoveReversed) {
		t.Fatal(err)
	}
	if _, err := f.s.ReverseReserveMove(ctx, d.Moves[3].ID, "zurück", "sub-kasse"); !errors.Is(err, ErrIsReversal) {
		t.Fatal(err)
	}
	for _, reason := range []string{"", "   ", string(make([]byte, MaxReserveReason+1))} {
		if _, err := f.s.ReverseReserveMove(ctx, a25.ID, reason, "sub-kasse"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("reason %q: %v", reason, err)
		}
	}
	if _, err := f.s.ReverseReserveMove(ctx, NewUUID(), "x", "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := f.s.DeleteReserve(ctx, r.ID, "sub-kasse"); !errors.Is(err, ErrReserveHasMoves) {
		t.Fatal(err)
	}
}

// TestReserveYearList: the figures of every year, reversals counted
// negative, the order by kind and name, which reserves the list shows,
// and every hint, also none (AK 6).
func TestReserveYearList(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2025-06-01"), Options{})
	c.set(noon("2028-02-01"))
	for _, y := range []int{2026, 2027, 2028} {
		if _, err := f.s.OpenYear(ctx, y, "sub-setup"); err != nil {
			t.Fatal(err)
		}
	}
	purpose := f.reserve(t, ReservePurpose, nil)
	planned := f.reserve(t, ReservePurpose, ptr(2030))
	free := f.reserve(t, ReserveFree, nil)
	repl := f.reserve(t, ReserveReplacement, nil)
	idle := f.reserve(t, ReserveFree, nil)

	f.move(t, purpose.ID, 2025, MoveAllocate, 10_000, "2025-12-01")
	f.move(t, purpose.ID, 2026, MoveRelease, 4_000, "2026-03-01")
	wrong := f.move(t, purpose.ID, 2026, MoveAllocate, 999, "2026-03-02")
	if _, err := f.s.ReverseReserveMove(ctx, wrong.ID, "Tippfehler", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.move(t, planned.ID, 2027, MoveAllocate, 1_000, "2027-02-01")
	late := f.move(t, free.ID, 2025, MoveAllocate, 500, "2028-01-31")
	f.move(t, repl.ID, 2026, MoveAllocate, 300, "2026-05-05")
	reversed := f.move(t, repl.ID, 2027, MoveAllocate, 50, "2027-05-05")
	if _, err := f.s.ReverseReserveMove(ctx, reversed.ID, "falsch", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.move(t, free.ID, 2028, MoveRelease, 500, "2028-01-31")
	// Income of 2026 above the limit of § 55 Abs. 1 Nr. 5 S. 4 AO.
	c.set(noon("2026-06-01"))
	f.book(t, f.income(f.bank, "2026-05-01", 10_000_001))
	c.set(noon("2028-02-01"))

	type row struct {
		id                                  string
		opening, allocated, released, close int64
		moves                               int
	}
	for _, tc := range []struct {
		year    int
		rows    []row
		hints   []string
		exceeds bool
	}{
		{2025, []row{{purpose.ID, 0, 10_000, 0, 10_000, 1}, {free.ID, 0, 500, 0, 500, 1}, {idle.ID, 0, 0, 0, 0, 0}},
			[]string{HintTimelyUseExempt, HintFreeCap, HintExceedsFunds}, true},
		{2026, []row{{purpose.ID, 10_000, 0, 4_000, 6_000, 3}, {repl.ID, 0, 300, 0, 300, 1}, {free.ID, 500, 0, 0, 500, 0}, {idle.ID, 0, 0, 0, 0, 0}},
			[]string{HintReplacementCap}, false},
		{2027, []row{{purpose.ID, 6_000, 0, 0, 6_000, 0}, {planned.ID, 0, 1_000, 0, 1_000, 1}, {repl.ID, 300, 0, 0, 300, 2},
			{free.ID, 500, 0, 0, 500, 0}, {idle.ID, 0, 0, 0, 0, 0}},
			[]string{HintTimelyUseExempt, HintExceedsFunds}, true},
		{2028, []row{{purpose.ID, 6_000, 0, 0, 6_000, 0}, {planned.ID, 1_000, 0, 0, 1_000, 0}, {repl.ID, 300, 0, 0, 300, 0},
			{free.ID, 500, 0, 500, 0, 1}, {idle.ID, 0, 0, 0, 0, 0}},
			[]string{HintExceedsFunds}, true},
	} {
		y, err := f.s.YearReserves(ctx, tc.year)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, r := range y.Reserves {
			ids = append(ids, r.ID)
		}
		var want []string
		var total ReserveFigures
		for _, r := range tc.rows {
			want = append(want, r.id)
		}
		// The list goes by kind (PURPOSE, REPLACEMENT, FREE), then name and
		// id; compare as sets first, the order below.
		if len(ids) != len(want) {
			t.Fatalf("%d: reserves %v, want %v", tc.year, ids, want)
		}
		for _, r := range tc.rows {
			i := slices.Index(ids, r.id)
			if i < 0 {
				t.Fatalf("%d: %s missing", tc.year, r.id)
			}
			got := y.Reserves[i]
			if got.OpeningCents != r.opening || got.AllocatedCents != r.allocated || got.ReleasedCents != r.released || got.ClosingCents != r.close ||
				len(got.Moves) != r.moves {
				t.Errorf("%d %s: %+v, want %+v", tc.year, got.Kind, got.ReserveFigures, r)
			}
			total.OpeningCents += r.opening
			total.AllocatedCents += r.allocated
			total.ReleasedCents += r.released
			total.ClosingCents += r.close
		}
		if y.Totals != total {
			t.Errorf("%d: totals %+v, want %+v", tc.year, y.Totals, total)
		}
		if !slices.Equal(y.Hints, tc.hints) {
			t.Errorf("%d: hints %v, want %v", tc.year, y.Hints, tc.hints)
		}
		if slices.Contains(y.Hints, HintExceedsFunds) != (y.Totals.ClosingCents > y.FundsCents) {
			t.Errorf("%d: funds %d, closing %d", tc.year, y.FundsCents, y.Totals.ClosingCents)
		}
		for i := 1; i < len(y.Reserves); i++ {
			a, b := y.Reserves[i-1], y.Reserves[i]
			if slices.Index(ReserveKinds, a.Kind) > slices.Index(ReserveKinds, b.Kind) {
				t.Errorf("%d: order %v", tc.year, ids)
			}
		}
	}
	// no_plan for PURPOSE without planned_year only; late_allocation for the
	// allocation of 2025 decided in 2028 only.
	y, err := f.s.YearReserves(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range y.Reserves {
		if want := r.ID == purpose.ID; slices.Contains(r.Hints, HintNoPlan) != want {
			t.Errorf("%s: %v", r.Kind, r.Hints)
		}
		for _, m := range r.Moves {
			if want := m.ID == late.ID; slices.Contains(m.Hints, HintLateAllocation) != want {
				t.Errorf("move %s: %v", m.ID, m.Hints)
			}
		}
	}
	if _, err := f.s.YearReserves(ctx, 2030); !errors.Is(err, ErrYearNotFound) {
		t.Fatal(err)
	}
}

// TestReserveNoHint: a year without limits (2015), without allocations
// to FREE or REPLACEMENT and with funds above the reserves has no hint.
func TestReserveNoHint(t *testing.T) {
	ctx := context.Background()
	f, _ := clockFixture(t, noon("2015-06-01"), Options{})
	f.book(t, f.income(f.bank, "2015-05-01", 5_000))
	r := f.reserve(t, ReservePurpose, ptr(2016))
	f.move(t, r.ID, 2015, MoveAllocate, 4_000, "2015-05-02")
	y, err := f.s.YearReserves(ctx, 2015)
	if err != nil || len(y.Hints) != 0 || y.FundsCents != 5_000 || y.Totals.ClosingCents != 4_000 || len(y.Reserves[0].Hints) != 0 ||
		len(y.Reserves[0].Moves[0].Hints) != 0 {
		t.Fatalf("%+v %v", y, err)
	}
}

// TestReserveValidation: kind, name, purpose, planned_year of a reserve;
// kind, amount, day, body and reference of a move; an unknown year.
func TestReserveValidation(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	long := func(n int) string { return string(slices.Repeat([]byte("a"), n)) }
	for _, in := range []ReserveInput{
		{Kind: "CAPITAL", Name: "x"}, {Kind: "", Name: "x"}, {Kind: ReserveFree, Name: " "}, {Kind: ReserveFree, Name: long(81)},
		{Kind: ReserveFree, Name: "x", Purpose: long(501)}, {Kind: ReserveFree, Name: "x\u0007"},
		{Kind: ReserveFree, Name: "x", PlannedYear: ptr(1999)}, {Kind: ReserveFree, Name: "x", PlannedYear: ptr(2101)},
	} {
		if _, err := f.s.CreateReserve(ctx, in, "sub"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", in, err)
		}
	}
	r, err := f.s.CreateReserve(ctx, ReserveInput{Kind: ReserveFree, Name: "  Ü  ", Purpose: long(500), PlannedYear: ptr(2100)}, "sub")
	if err != nil || r.Name != "Ü" || r.CreatedYear != 2026 || r.HasMoves || len(r.Hints) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	ok := ReserveMoveInput{Year: 2026, Kind: MoveAllocate, AmountCents: 1, DecidedOn: "2026-01-01", DecidedBody: BodyOther, DecidedRef: ptr("  ")}
	for _, tc := range []struct {
		name string
		mod  func(*ReserveMoveInput)
		want error
	}{
		{"kind", func(m *ReserveMoveInput) { m.Kind = "MOVE" }, ErrInvalid},
		{"amount 0", func(m *ReserveMoveInput) { m.AmountCents = 0 }, ErrInvalid},
		{"amount too large", func(m *ReserveMoveInput) { m.AmountCents = MaxReserveMoveCents + 1 }, ErrInvalid},
		{"body", func(m *ReserveMoveInput) { m.DecidedBody = "CLUB" }, ErrInvalid},
		{"day", func(m *ReserveMoveInput) { m.DecidedOn = "2026-1-1" }, ErrInvalid},
		{"before the year", func(m *ReserveMoveInput) { m.DecidedOn = "2025-12-31" }, ErrInvalid},
		{"after today", func(m *ReserveMoveInput) { m.DecidedOn = "2026-11-26" }, ErrInvalid},
		{"reference", func(m *ReserveMoveInput) { m.DecidedRef = ptr(long(201)) }, ErrInvalid},
		{"unknown year", func(m *ReserveMoveInput) { m.Year = 2025; m.DecidedOn = "2025-05-01" }, ErrYearNotFound},
	} {
		in := ok
		tc.mod(&in)
		if _, err := f.s.RecordReserveMove(ctx, r.ID, in, "sub"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := f.s.RecordReserveMove(ctx, NewUUID(), ok, "sub"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	d, err := f.s.RecordReserveMove(ctx, r.ID, ok, "sub")
	if err != nil || d.Moves[0].DecidedRef != nil || d.BalanceCents != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	ok.AmountCents, ok.DecidedOn = MaxReserveMoveCents, "2026-11-25"
	if _, err := f.s.RecordReserveMove(ctx, r.ID, ok, "sub"); err != nil {
		t.Fatal(err)
	}
}

// TestReserveOverflow: states beyond int64 are ErrOverflow, not a wrong
// number. The CHECK and the trigger of the sum stop such moves, so the
// test switches both off on its own connection.
func TestReserveOverflow(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	r := f.reserve(t, ReserveFree, nil)
	conn, err := f.s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`PRAGMA ignore_check_constraints = 1`, `DROP TRIGGER reserve_moves_balance`} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := conn.ExecContext(ctx, `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, decided_on, decided_body, recorded_at, retain_until)
			VALUES (?, ?, 2026, 'ALLOCATE', ?, '2026-01-01', 'BOARD', 'x', '2036-12-31')`, NewUUID(), r.ID, int64(math.MaxInt64/2+1)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA ignore_check_constraints = 0`); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if _, err := f.s.YearReserves(ctx, 2026); !errors.Is(err, ErrOverflow) {
		t.Fatalf("year: %v", err)
	}
	if _, err := f.s.Reserve(ctx, r.ID); !errors.Is(err, ErrOverflow) {
		t.Fatalf("reserve: %v", err)
	}
	if _, err := f.s.Overview(ctx, 2026); !errors.Is(err, ErrOverflow) {
		t.Fatalf("overview: %v", err)
	}
}

// TestPurgeReserves: the purge run deletes a reserve with its moves on
// the day after the period of its last move once they add up to 0; a
// reserve still held stays, its moves past their period lose
// recorded_by_sub, a reserve without moves goes after the period of its
// creation (AK 11).
func TestPurgeReserves(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2015-06-01"), Options{})
	idle := f.reserve(t, ReservePurpose, nil)
	held := f.reserve(t, ReserveFree, nil)
	f.move(t, held.ID, 2015, MoveAllocate, 1_000, "2015-05-01")
	done := f.reserve(t, ReserveReplacement, nil)
	f.move(t, done.ID, 2015, MoveAllocate, 1_000, "2015-05-01")
	f.move(t, done.ID, 2015, MoveRelease, 1_000, "2015-06-01")

	c.set(noon("2025-12-31"))
	if res, err := f.s.PurgeRecords(ctx); err != nil || res.Reserves != 0 || res.ReserveMoves != 0 || res.ReserveSubsCleared != 0 {
		t.Fatalf("on the last day: %+v %v", res, err)
	}
	c.set(noon("2026-01-01"))
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Reserves != 2 || res.ReserveMoves != 2 || res.ReserveSubsCleared != 1 || res.Years != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM reserve_moves WHERE reserve_id = ? AND recorded_by_sub IS NULL`, held.ID); n != 1 {
		t.Fatalf("%d moves of the held reserve without sub", n)
	}
	if n := f.count(t, `SELECT count(*) FROM reserves WHERE id IN (?, ?)`, idle.ID, done.ID); n != 0 {
		t.Fatalf("%d expired reserves kept", n)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'RECORDS_PURGED' AND object_id = '2015'`); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM reserves WHERE id = ?`, held.ID) + f.count(t, `SELECT count(*) FROM reserve_moves`); n != 2 {
		t.Fatalf("the held reserve lost rows: %d", n)
	}
	if res, err := f.s.PurgeRecords(ctx); err != nil || res.Years != 0 {
		t.Fatalf("second run: %+v %v", res, err)
	}
	if d, err := f.s.Reserve(ctx, held.ID); err != nil || d.BalanceCents != 1_000 || len(d.Moves) != 1 {
		t.Fatalf("%+v %v", d, err)
	}
}

// TestReserveMoveSubAfterPeriod: a move past its retain_until (by the
// clock of the database) may lose recorded_by_sub and nothing else; one
// within its period may not (TestReserveTriggers).
func TestReserveMoveSubAfterPeriod(t *testing.T) {
	f, _ := clockFixture(t, noon("2015-06-01"), Options{})
	r := f.reserve(t, ReserveFree, nil)
	m := f.move(t, r.ID, 2015, MoveAllocate, 1_000, "2015-05-01")
	if _, err := f.s.ReverseReserveMove(context.Background(), m.ID, "Tippfehler", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	mv := "'" + m.ID + "'"
	for _, tc := range []struct{ name, q string }{
		{"other sub", `UPDATE reserve_moves SET recorded_by_sub = 'sub-other' WHERE id = ` + mv},
		{"amount", `UPDATE reserve_moves SET amount_cents = 1 WHERE id = ` + mv},
		{"clear sub and reference", `UPDATE reserve_moves SET recorded_by_sub = NULL, decided_ref = 'x' WHERE id = ` + mv},
		{"clear sub and retain_until", `UPDATE reserve_moves SET recorded_by_sub = NULL, retain_until = '2099-12-31' WHERE id = ` + mv},
		{"clear sub and reverses_id", `UPDATE reserve_moves SET recorded_by_sub = NULL, reverses_id = NULL WHERE reverses_id = ` + mv},
		{"clear sub and reason", `UPDATE reserve_moves SET recorded_by_sub = NULL, reason = 'Neu' WHERE reverses_id = ` + mv},
		{"clear sub and year", `UPDATE reserve_moves SET recorded_by_sub = NULL, year = 2016 WHERE id = ` + mv},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.db.Exec(tc.q); err == nil {
				t.Errorf("%s passed", tc.name)
			}
		})
	}
	if _, err := f.s.db.Exec(`UPDATE reserve_moves SET recorded_by_sub = NULL WHERE reserve_id = ?`, r.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM reserve_moves WHERE reserve_id = ? AND recorded_by_sub IS NULL AND amount_cents = 1000`, r.ID); n != 2 {
		t.Fatalf("%d moves cleared", n)
	}
}

// TestMigrateToReserves: a database at the migration before the reserves
// with entries and a budget migrates and takes reserves; nothing here
// depends on the number of the migration (AK 1).
func TestMigrateToReserves(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.book(t, f.income(f.bank, "2026-11-20", 100))
	f.adoptedBudget(t, 2026, "2026-01-15")
	var path string
	if err := f.s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := f.s.db.QueryRow(`SELECT version FROM schema_migrations WHERE name LIKE '%\_reserves.sql' ESCAPE '\'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	f.s.Close()
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// The tables of later migrations go too.
	for _, q := range append(undoApprovals, `DROP TABLE reserve_moves`, `DROP TABLE reserves`) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE version >= ?`, version); err != nil {
		t.Fatal(err)
	}
	db.Close()
	f.s = open(t, path, Options{Now: func() time.Time { return today }})
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) {
		t.Fatalf("version %d", n)
	}
	r := f.reserve(t, ReserveFree, nil)
	f.move(t, r.ID, 2026, MoveAllocate, 100, "2026-11-20")
	if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete || res.Count != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestReserveAudit: every change writes one RESERVE_CHANGED with the
// reserve or the new move as object; a refusal writes none (AK 8).
func TestReserveAudit(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	r := f.reserve(t, ReserveFree, nil)
	m := f.move(t, r.ID, 2026, MoveAllocate, 100, "2026-01-02")
	if _, err := f.s.RecordReserveMove(ctx, r.ID, ReserveMoveInput{Year: 2026, Kind: MoveRelease, AmountCents: 101, DecidedOn: "2026-01-03",
		DecidedBody: BodyBoard}, "sub-kasse"); !errors.Is(err, ErrReserveNegative) {
		t.Fatal(err)
	}
	d, err := f.s.ReverseReserveMove(ctx, m.ID, "Tippfehler", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	gone := f.reserve(t, ReservePurpose, nil)
	if err := f.s.DeleteReserve(ctx, gone.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteReserve(ctx, gone.ID, "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	var got []string
	err = each(ctx, f.s.db, `SELECT object_id || ':' || detail FROM audit_log WHERE action = 'RESERVE_CHANGED' AND sub = 'sub-kasse' ORDER BY at, rowid`,
		func(rows *sql.Rows) error {
			var v string
			if err := rows.Scan(&v); err != nil {
				return err
			}
			got = append(got, v)
			return nil
		})
	want := []string{r.ID + ":CREATED", m.ID + ":MOVE_RECORDED", d.Moves[1].ID + ":MOVE_REVERSED", gone.ID + ":CREATED", gone.ID + ":DELETED"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v, want %v (%v)", got, want, err)
	}
}

// TestReserveDetailYears: the detail has the figures of every year from
// the first move to the last, a year without a move in between with the
// same state; each agrees with the list of its year, the last closing is
// balance_cents, a reserve without a move has none (F6-iii AK 2).
func TestReserveDetailYears(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2025-06-01"), Options{})
	c.set(noon("2027-06-01"))
	for _, y := range []int{2026, 2027} {
		if _, err := f.s.OpenYear(ctx, y, "sub-setup"); err != nil {
			t.Fatal(err)
		}
	}
	r := f.reserve(t, ReservePurpose, nil)
	idle := f.reserve(t, ReserveFree, nil)
	f.move(t, r.ID, 2025, MoveAllocate, 10_000, "2025-12-01")
	f.move(t, r.ID, 2025, MoveAllocate, 2_000, "2025-12-02")
	f.move(t, r.ID, 2027, MoveRelease, 3_000, "2027-03-01")
	wrong := f.move(t, r.ID, 2027, MoveAllocate, 999, "2027-03-02")
	if _, err := f.s.ReverseReserveMove(ctx, wrong.ID, "Tippfehler", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	d, err := f.s.Reserve(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []ReserveYearFigures{
		{2025, ReserveFigures{0, 12_000, 0, 12_000}},
		{2026, ReserveFigures{12_000, 0, 0, 12_000}},
		{2027, ReserveFigures{12_000, 0, 3_000, 9_000}},
	}
	if !slices.Equal(d.Years, want) {
		t.Fatalf("years %+v, want %+v", d.Years, want)
	}
	if d.BalanceCents != d.Years[len(d.Years)-1].ClosingCents {
		t.Errorf("balance %d", d.BalanceCents)
	}
	for _, y := range d.Years {
		list, err := f.s.YearReserves(ctx, y.Year)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list.Reserves, func(v ReserveInYear) bool { return v.ID == r.ID })
		if i < 0 || list.Reserves[i].ReserveFigures != y.ReserveFigures {
			t.Errorf("%d: list and detail differ: %+v", y.Year, y)
		}
	}
	if d, err := f.s.Reserve(ctx, idle.ID); err != nil || d.Years == nil || len(d.Years) != 0 {
		t.Fatalf("idle: %+v %v", d.Years, err)
	}
}

// TestReserveAfterAudit: after_audit is true only for a move recorded
// after the audit note of its own year, the same in the list of the
// year, the detail and the answers of the writing calls (F6-iii AK 1).
func TestReserveAfterAudit(t *testing.T) {
	ctx := context.Background()
	f := newAuditFixture(t)
	r := f.reserve(t, ReserveFree, nil)
	plain := f.reserve(t, ReservePurpose, ptr(2030))
	before := f.move(t, r.ID, 2025, MoveAllocate, 1_000, "2025-12-01")
	none := f.move(t, plain.ID, 2026, MoveAllocate, 700, "2026-01-02")
	if before.AfterAudit || none.AfterAudit {
		t.Fatal("after_audit without an audit note")
	}
	d := f.draft(t)
	var note *AuditNote
	for _, sub := range []string{"sub-pruefer", "sub-pruefer-2"} {
		var err error
		if _, note, err = f.s.SignAuditDraft(ctx, d.ID, "Prüfer "+sub, nil, sub); err != nil {
			t.Fatal(err)
		}
	}
	// The clock stands still: recorded at the same instant as the note is
	// not after it.
	same := f.move(t, r.ID, 2025, MoveAllocate, 200, "2026-01-02")
	if note == nil || same.RecordedAt != note.CreatedAt || same.AfterAudit {
		t.Fatalf("same instant: %+v %+v", same, note)
	}
	f.clock.set(noon("2026-01-03"))
	after := f.move(t, r.ID, 2025, MoveAllocate, 500, "2026-01-03")
	rev, err := f.s.ReverseReserveMove(ctx, before.ID, "Tippfehler", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	reversal := rev.Moves[len(rev.Moves)-1]
	if reversal.ReversesID == nil || !reversal.AfterAudit || !after.AfterAudit {
		t.Fatalf("answers: %+v %+v", reversal, after)
	}
	other := f.move(t, plain.ID, 2026, MoveAllocate, 300, "2026-01-03")
	want := map[string]bool{before.ID: false, same.ID: false, after.ID: true, reversal.ID: true, none.ID: false, other.ID: false}
	check := func(where string, moves []ReserveMove) {
		t.Helper()
		for _, m := range moves {
			if w, ok := want[m.ID]; !ok || m.AfterAudit != w {
				t.Errorf("%s: move %s after_audit %v", where, m.ID, m.AfterAudit)
			}
		}
	}
	for _, id := range []string{r.ID, plain.ID} {
		d, err := f.s.Reserve(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		check("detail", d.Moves)
	}
	for _, y := range []int{2025, 2026} {
		list, err := f.s.YearReserves(ctx, y)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range list.Reserves {
			check("list", v.Moves)
		}
	}
	check("reverse", rev.Moves)
}
