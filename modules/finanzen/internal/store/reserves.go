package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// Reserves under § 62 Abs. 1 Nr. 1–3 AO (F6-i, docs/finanzen-verfahren.md
// section 15): decisions of the club, no entries. A reserve holds the sum
// of its moves; balances, surplus and hash chain never look at them.

// The kinds of a reserve, § 62 Abs. 1 Nr. 1 to 3 AO.
const (
	ReservePurpose     = "PURPOSE"
	ReserveReplacement = "REPLACEMENT"
	ReserveFree        = "FREE"
)

// ReserveKinds are the kinds of a reserve in the order of the list; the
// only other place is the CHECK of reserves.kind (migration *_reserves).
var ReserveKinds = []string{ReservePurpose, ReserveReplacement, ReserveFree}

// The kinds of a move.
const (
	MoveAllocate = "ALLOCATE"
	MoveRelease  = "RELEASE"
)

// The hints of the list of a year: codes only, they never lock anything.
const (
	// HintTimelyUseExempt: the income of the year is within the limit of
	// § 55 Abs. 1 Nr. 5 S. 4 AO (R7, the light timely_use), so reserves
	// are planning of the club.
	HintTimelyUseExempt = "timely_use_exempt"
	// HintFreeCap: the year allocates to a FREE reserve; its cap and the
	// catching up are for the tax adviser.
	HintFreeCap = "free_cap"
	// HintReplacementCap: the year allocates to a REPLACEMENT reserve.
	HintReplacementCap = "replacement_cap"
	// HintLateAllocation: an allocation decided after December 31st of
	// its year + 2 (§ 62 Abs. 2 AO).
	HintLateAllocation = "late_allocation"
	// HintNoPlan: a PURPOSE reserve without planned_year.
	HintNoPlan = "no_plan"
	// HintExceedsFunds: the reserves on December 31st exceed the closing
	// balances of every account together.
	HintExceedsFunds = "exceeds_funds"
)

const (
	// MaxReserveName and MaxReservePurpose bound the texts of a reserve
	// in characters.
	MaxReserveName    = 80
	MaxReservePurpose = 500
	// MaxReserveMoveCents bounds the amount of a move.
	MaxReserveMoveCents = 100_000_000_000
	// MaxDecidedRef and MaxReserveReason bound the reference of a
	// decision and the reason of a reversal in characters.
	MaxDecidedRef    = 200
	MaxReserveReason = 200
	// FirstPlannedYear and LastPlannedYear bound planned_year.
	FirstPlannedYear = 2000
	LastPlannedYear  = 2100
)

var (
	// ErrReserveHasMoves means the reserve has a move and stays.
	ErrReserveHasMoves = errors.New("store: reserve has moves")
	// ErrReserveNegative means the move would let the reserve end a year
	// below 0.
	ErrReserveNegative = errors.New("store: reserve negative")
	// ErrMoveReversed means the move has a reversal already.
	ErrMoveReversed = errors.New("store: move reversed")
)

// ReserveInput is POST /api/reserves.
type ReserveInput struct {
	Kind        string
	Name        string
	Purpose     string
	PlannedYear *int
}

// ReserveMoveInput is POST /api/reserves/{id}/moves.
type ReserveMoveInput struct {
	Year        int
	Kind        string
	AmountCents int64
	DecidedOn   string
	DecidedBody string
	DecidedRef  *string
}

// Reserve is a reserve without its moves; no sub. Hints is no_plan or
// empty.
type Reserve struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Purpose     string   `json:"purpose"`
	PlannedYear *int     `json:"planned_year"`
	CreatedYear int      `json:"created_year"`
	CreatedAt   string   `json:"created_at"`
	HasMoves    bool     `json:"has_moves"`
	Hints       []string `json:"hints"`
}

// ReserveMove is a move; a reversal has ReversesID and Reason and no
// decision, an original that was reversed ReversedBy. No sub.
type ReserveMove struct {
	ID          string  `json:"id"`
	ReserveID   string  `json:"reserve_id"`
	Year        int     `json:"year"`
	Kind        string  `json:"kind"`
	AmountCents int64   `json:"amount_cents"`
	DecidedOn   *string `json:"decided_on"`
	DecidedBody *string `json:"decided_body"`
	DecidedRef  *string `json:"decided_ref"`
	ReversesID  *string `json:"reverses_id"`
	ReversedBy  *string `json:"reversed_by"`
	Reason      *string `json:"reason"`
	RecordedAt  string  `json:"recorded_at"`
	// AfterAudit: the year of the move has an audit note written before
	// the move was recorded (F6-iii); no tax hint, so no code of Hints.
	AfterAudit bool     `json:"after_audit"`
	Hints      []string `json:"hints"`
}

// ReserveFigures are the state on January 1st, the allocations and the
// releases of a year (reversals subtracted) and the state on December
// 31st.
type ReserveFigures struct {
	OpeningCents   int64 `json:"opening_cents"`
	AllocatedCents int64 `json:"allocated_cents"`
	ReleasedCents  int64 `json:"released_cents"`
	ClosingCents   int64 `json:"closing_cents"`
}

// ReserveInYear is a reserve in the list of a year with its figures and
// the moves of the year.
type ReserveInYear struct {
	Reserve
	ReserveFigures
	Moves []ReserveMove `json:"moves"`
}

// ReserveYear is GET /api/years/{year}/reserves. Reserves lists every
// reserve without moves and every one with a state on January 1st or a
// move in the year, by kind, name and id. FundsCents is the sum of the
// closing balances of every account.
type ReserveYear struct {
	Year       int             `json:"year"`
	Reserves   []ReserveInYear `json:"reserves"`
	Totals     ReserveFigures  `json:"totals"`
	FundsCents int64           `json:"funds_cents"`
	Hints      []string        `json:"hints"`
}

// ReserveYearFigures are the figures of a reserve in one year.
type ReserveYearFigures struct {
	Year int `json:"year"`
	ReserveFigures
}

// ReserveDetail is GET /api/reserves/{id}: the reserve with every move,
// oldest year first, the state after all of them and the figures of
// every year from the first with a move to the last, a year without one
// in between too (F6-iii); empty without a move.
type ReserveDetail struct {
	Reserve
	BalanceCents int64                `json:"balance_cents"`
	Moves        []ReserveMove        `json:"moves"`
	Years        []ReserveYearFigures `json:"years"`
}

// sign is +1 when m adds to its reserve, −1 when it takes away: an
// allocation adds, a release takes away, a reversal does the opposite of
// its original.
func (m ReserveMove) sign() int64 {
	s := int64(1)
	if m.Kind == MoveRelease {
		s = -1
	}
	if m.ReversesID != nil {
		s = -s
	}
	return s
}

// late reports whether m is an allocation decided after December 31st of
// its year + 2 (§ 62 Abs. 2 AO).
func (m ReserveMove) late() bool {
	return m.Kind == MoveAllocate && m.ReversesID == nil && m.DecidedOn != nil && *m.DecidedOn > fmt.Sprintf("%04d-12-31", m.Year+2)
}

func (r *Reserve) setHints() {
	r.Hints = []string{}
	if r.Kind == ReservePurpose && r.PlannedYear == nil {
		r.Hints = append(r.Hints, HintNoPlan)
	}
}

func (m *ReserveMove) setHints() {
	m.Hints = []string{}
	if m.late() {
		m.Hints = append(m.Hints, HintLateAllocation)
	}
}

const reserveColumns = `r.id, r.kind, r.name, r.purpose, r.planned_year, r.created_year, r.created_at,
	EXISTS (SELECT 1 FROM reserve_moves m WHERE m.reserve_id = r.id)`

func scanReserve(r interface{ Scan(...any) error }) (Reserve, error) {
	var v Reserve
	err := r.Scan(&v.ID, &v.Kind, &v.Name, &v.Purpose, &v.PlannedYear, &v.CreatedYear, &v.CreatedAt, &v.HasMoves)
	v.setHints()
	return v, err
}

const moveColumns = `m.id, m.reserve_id, m.year, m.kind, m.amount_cents, m.decided_on, m.decided_body, m.decided_ref, m.reverses_id,
	(SELECT r.id FROM reserve_moves r WHERE r.reverses_id = m.id), m.reason, m.recorded_at,
	EXISTS (SELECT 1 FROM audits a WHERE a.year = m.year AND m.recorded_at > a.created_at)`

// reserveMoves are the moves of query with args, by year, decision or
// reversal time, an original before its reversal on the same day, and
// id.
func reserveMoves(ctx context.Context, q querier, where string, args ...any) ([]ReserveMove, error) {
	out := []ReserveMove{}
	err := each(ctx, q, `SELECT `+moveColumns+` FROM reserve_moves m WHERE `+where+`
		ORDER BY m.year, coalesce(m.decided_on, substr(m.recorded_at, 1, 10)), m.recorded_at, m.reverses_id IS NOT NULL, m.id`, func(r *sql.Rows) error {
		var m ReserveMove
		if err := r.Scan(&m.ID, &m.ReserveID, &m.Year, &m.Kind, &m.AmountCents, &m.DecidedOn, &m.DecidedBody, &m.DecidedRef, &m.ReversesID,
			&m.ReversedBy, &m.Reason, &m.RecordedAt, &m.AfterAudit); err != nil {
			return err
		}
		m.setHints()
		out = append(out, m)
		return nil
	}, args...)
	if err != nil {
		return nil, fmt.Errorf("store: reserve moves: %w", err)
	}
	return out, nil
}

func readReserve(ctx context.Context, q querier, id string) (Reserve, error) {
	r, err := scanReserve(q.QueryRowContext(ctx, `SELECT `+reserveColumns+` FROM reserves r WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Reserve{}, ErrNotFound
	}
	if err != nil {
		return Reserve{}, fmt.Errorf("store: reserve: %w", err)
	}
	return r, nil
}

func reserveDetail(ctx context.Context, q querier, id string) (ReserveDetail, error) {
	r, err := readReserve(ctx, q, id)
	if err != nil {
		return ReserveDetail{}, err
	}
	moves, err := reserveMoves(ctx, q, `m.reserve_id = ?`, id)
	if err != nil {
		return ReserveDetail{}, err
	}
	d := ReserveDetail{Reserve: r, Moves: moves, Years: []ReserveYearFigures{}}
	var c checked
	for _, m := range moves {
		d.BalanceCents = c.add(d.BalanceCents, m.sign()*m.AmountCents)
		for len(d.Years) == 0 || d.Years[len(d.Years)-1].Year < m.Year {
			y := ReserveYearFigures{Year: m.Year}
			if n := len(d.Years); n > 0 {
				y.Year = d.Years[n-1].Year + 1
				y.OpeningCents = d.Years[n-1].ClosingCents
				y.ClosingCents = y.OpeningCents
			}
			d.Years = append(d.Years, y)
		}
		y := &d.Years[len(d.Years)-1]
		signed := m.sign() * m.AmountCents
		if m.Kind == MoveAllocate {
			y.AllocatedCents = c.add(y.AllocatedCents, signed)
		} else {
			y.ReleasedCents = c.sub(y.ReleasedCents, signed)
		}
		y.ClosingCents = c.add(y.ClosingCents, signed)
	}
	if c.err != nil {
		return ReserveDetail{}, fmt.Errorf("store: reserve: %w", c.err)
	}
	return d, nil
}

// Reserve returns the reserve id with every move; ErrNotFound without
// it.
func (s *Store) Reserve(ctx context.Context, id string) (ReserveDetail, error) {
	return reserveDetail(ctx, s.db, id)
}

// YearReserves returns the reserves of year with their figures, the moves
// of the year and the hints; a year that is no fiscal year is
// ErrYearNotFound, a sum beyond int64 ErrOverflow.
func (s *Store) YearReserves(ctx context.Context, year int) (ReserveYear, error) {
	var out ReserveYear
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := yearState(ctx, tx, year); err != nil {
			return err
		}
		accounts, err := balances(ctx, tx, year)
		if err != nil {
			return err
		}
		sums, err := yearSums(ctx, tx, year)
		if err != nil {
			return err
		}
		out, err = reserveYear(ctx, tx, year, sums, accounts)
		return err
	})
	if err != nil {
		return ReserveYear{}, err
	}
	return out, nil
}

// reserveYear computes the list of year from the sums and the balances of
// the accounts of the same transaction.
func reserveYear(ctx context.Context, q querier, year int, sums YearSums, accounts []AccountBalance) (ReserveYear, error) {
	out := ReserveYear{Year: year, Reserves: []ReserveInYear{}, Hints: []string{}}
	var all []Reserve
	err := each(ctx, q, `SELECT `+reserveColumns+` FROM reserves r`, func(r *sql.Rows) error {
		v, err := scanReserve(r)
		if err != nil {
			return err
		}
		all = append(all, v)
		return nil
	})
	if err != nil {
		return ReserveYear{}, fmt.Errorf("store: reserves: %w", err)
	}
	moves, err := reserveMoves(ctx, q, `m.year <= ?`, year)
	if err != nil {
		return ReserveYear{}, err
	}
	byReserve := map[string][]ReserveMove{}
	for _, m := range moves {
		byReserve[m.ReserveID] = append(byReserve[m.ReserveID], m)
	}
	var c checked
	allocates := map[string]bool{}
	for _, r := range all {
		item := ReserveInYear{Reserve: r, Moves: []ReserveMove{}}
		for _, m := range byReserve[r.ID] {
			signed := m.sign() * m.AmountCents
			if m.Year < year {
				item.OpeningCents = c.add(item.OpeningCents, signed)
				continue
			}
			item.Moves = append(item.Moves, m)
			if m.Kind == MoveAllocate {
				item.AllocatedCents = c.add(item.AllocatedCents, signed)
				if m.ReversesID == nil && m.ReversedBy == nil {
					allocates[r.Kind] = true
				}
			} else {
				item.ReleasedCents = c.sub(item.ReleasedCents, signed)
			}
		}
		item.ClosingCents = c.sub(c.add(item.OpeningCents, item.AllocatedCents), item.ReleasedCents)
		if r.HasMoves && item.OpeningCents == 0 && len(item.Moves) == 0 {
			continue
		}
		out.Totals.OpeningCents = c.add(out.Totals.OpeningCents, item.OpeningCents)
		out.Totals.AllocatedCents = c.add(out.Totals.AllocatedCents, item.AllocatedCents)
		out.Totals.ReleasedCents = c.add(out.Totals.ReleasedCents, item.ReleasedCents)
		out.Totals.ClosingCents = c.add(out.Totals.ClosingCents, item.ClosingCents)
		out.Reserves = append(out.Reserves, item)
	}
	for _, a := range accounts {
		out.FundsCents = c.add(out.FundsCents, a.ClosingCents)
	}
	if c.err != nil {
		return ReserveYear{}, fmt.Errorf("store: reserves: %w", c.err)
	}
	order := func(kind string) int { return slices.Index(ReserveKinds, kind) }
	slices.SortFunc(out.Reserves, func(a, b ReserveInYear) int {
		return cmp.Or(cmp.Compare(order(a.Kind), order(b.Kind)), strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	if timelyUseExempt(year, sums) {
		out.Hints = append(out.Hints, HintTimelyUseExempt)
	}
	if allocates[ReserveFree] {
		out.Hints = append(out.Hints, HintFreeCap)
	}
	if allocates[ReserveReplacement] {
		out.Hints = append(out.Hints, HintReplacementCap)
	}
	if out.Totals.ClosingCents > out.FundsCents {
		out.Hints = append(out.Hints, HintExceedsFunds)
	}
	return out, nil
}

// timelyUseExempt reports whether the light timely_use of the overview
// (F1d) is within its limit: green or yellow, not red, grey or off.
func timelyUseExempt(year int, sums YearSums) bool {
	for _, l := range limits.Lights(year, sums.Basis, limits.Settings{}, nil) {
		if l.Key == limits.TimelyUse {
			return l.State == limits.Green || l.State == limits.Yellow
		}
	}
	return false
}

// validate checks in and returns name, purpose trimmed.
func (in ReserveInput) validate() (name, purpose string, err error) {
	if !slices.Contains(ReserveKinds, in.Kind) {
		return "", "", invalid("kind")
	}
	name, ok := text(in.Name, 1, MaxReserveName)
	if !ok {
		return "", "", invalid("name")
	}
	if purpose, ok = text(in.Purpose, 0, MaxReservePurpose); !ok {
		return "", "", invalid("purpose")
	}
	if p := in.PlannedYear; p != nil && (*p < FirstPlannedYear || *p > LastPlannedYear) {
		return "", "", invalid("planned_year")
	}
	return name, purpose, nil
}

// CreateReserve creates a reserve as sub in the current year
// (Europe/Berlin), kept until December 31st of it + RecordYears unless a
// move raises that, and writes RESERVE_CHANGED/CREATED.
//
// Errors: ErrInvalid, ErrRestoreUnconfirmed.
func (s *Store) CreateReserve(ctx context.Context, in ReserveInput, sub string) (ReserveDetail, error) {
	name, purpose, err := in.validate()
	if err != nil {
		return ReserveDetail{}, err
	}
	var out ReserveDetail
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		id, year := s.newID(), s.Today().Year()
		_, err := tx.ExecContext(ctx, `INSERT INTO reserves (id, kind, name, purpose, planned_year, created_year, created_by_sub, created_at, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, in.Kind, name, purpose, in.PlannedYear, year, nullable(sub), formatTime(s.now()),
			retention.RecordRetainUntil(year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: create reserve: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditReserveChanged, id, DetailCreated); err != nil {
			return err
		}
		out, err = reserveDetail(ctx, tx, id)
		return err
	})
	if err != nil {
		return ReserveDetail{}, err
	}
	return out, nil
}

// DeleteReserve deletes the reserve id as sub and writes
// RESERVE_CHANGED/DELETED. Errors: ErrNotFound, ErrRestoreUnconfirmed,
// ErrReserveHasMoves.
func (s *Store) DeleteReserve(ctx context.Context, id, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		r, err := readReserve(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		if r.HasMoves {
			return ErrReserveHasMoves
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM reserves WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete reserve: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditReserveChanged, id, DetailDeleted)
	})
}

// checkYearEnds checks that the reserve id ends every year at 0 or above
// with delta added in year; ErrReserveNegative otherwise.
func checkYearEnds(ctx context.Context, q querier, id string, year int, delta int64) error {
	moves, err := reserveMoves(ctx, q, `m.reserve_id = ?`, id)
	if err != nil {
		return err
	}
	deltas := map[int]int64{year: delta}
	var c checked
	for _, m := range moves {
		deltas[m.Year] = c.add(deltas[m.Year], m.sign()*m.AmountCents)
	}
	years := make([]int, 0, len(deltas))
	for y := range deltas {
		years = append(years, y)
	}
	slices.Sort(years)
	var state int64
	for _, y := range years {
		if state = c.add(state, deltas[y]); state < 0 {
			return ErrReserveNegative
		}
	}
	if c.err != nil {
		return fmt.Errorf("store: reserve: %w", c.err)
	}
	return nil
}

// validate checks in and returns the reference trimmed, nil when it is
// left out or blank.
func (in ReserveMoveInput) validate() (*string, error) {
	if in.Kind != MoveAllocate && in.Kind != MoveRelease {
		return nil, invalid("kind")
	}
	if in.AmountCents < 1 || in.AmountCents > MaxReserveMoveCents {
		return nil, invalid("amount_cents")
	}
	if _, ok := parseDay(in.DecidedOn); !ok {
		return nil, invalid("decided_on")
	}
	if in.DecidedBody != BodyMembersMeeting && in.DecidedBody != BodyBoard && in.DecidedBody != BodyOther {
		return nil, invalid("decided_body")
	}
	if in.DecidedRef == nil || strings.TrimSpace(*in.DecidedRef) == "" {
		return nil, nil
	}
	ref, ok := text(*in.DecidedRef, 1, MaxDecidedRef)
	if !ok {
		return nil, invalid("decided_ref")
	}
	return &ref, nil
}

// RecordReserveMove records an allocation to or a release from the
// reserve id for the fiscal year in.Year as sub: decided between January
// 1st of that year and today (Europe/Berlin), the reserve at 0 or above
// at the end of every year. A closed or audited year is allowed. It
// writes RESERVE_CHANGED/MOVE_RECORDED with the move as object.
//
// Errors: ErrInvalid, ErrNotFound, ErrRestoreUnconfirmed,
// ErrYearNotFound, ErrReserveNegative.
func (s *Store) RecordReserveMove(ctx context.Context, id string, in ReserveMoveInput, sub string) (ReserveDetail, error) {
	ref, err := in.validate()
	if err != nil {
		return ReserveDetail{}, err
	}
	var out ReserveDetail
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := readReserve(ctx, tx, id); err != nil {
			return err
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		if _, err := yearState(ctx, tx, in.Year); err != nil {
			return err
		}
		on, _ := parseDay(in.DecidedOn)
		if on.Before(time.Date(in.Year, time.January, 1, 0, 0, 0, 0, time.UTC)) || on.After(s.Today()) {
			return invalid("decided_on")
		}
		delta := in.AmountCents
		if in.Kind == MoveRelease {
			delta = -delta
		}
		if err := checkYearEnds(ctx, tx, id, in.Year, delta); err != nil {
			return err
		}
		moveID := s.newID()
		_, err := tx.ExecContext(ctx, `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, decided_on, decided_body, decided_ref,
				recorded_by_sub, recorded_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			moveID, id, in.Year, in.Kind, in.AmountCents, in.DecidedOn, in.DecidedBody, ref, nullable(sub), formatTime(s.now()),
			retention.RecordRetainUntil(in.Year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: record reserve move: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditReserveChanged, moveID, DetailMoveRecorded); err != nil {
			return err
		}
		out, err = reserveDetail(ctx, tx, id)
		return err
	})
	if err != nil {
		return ReserveDetail{}, err
	}
	return out, nil
}

// ReverseReserveMove records the reversal of the move id as sub with
// reason: same reserve, year, kind and amount, counting negative; the
// reserve stays at 0 or above at the end of every year. It writes
// RESERVE_CHANGED/MOVE_REVERSED with the reversal as object.
//
// Errors: ErrInvalid, ErrNotFound, ErrRestoreUnconfirmed, ErrIsReversal,
// ErrMoveReversed, ErrReserveNegative.
func (s *Store) ReverseReserveMove(ctx context.Context, id, reason, sub string) (ReserveDetail, error) {
	reason, ok := text(reason, 1, MaxReserveReason)
	if !ok {
		return ReserveDetail{}, invalid("reason")
	}
	var out ReserveDetail
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		moves, err := reserveMoves(ctx, tx, `m.id = ?`, id)
		if err != nil {
			return err
		}
		if len(moves) == 0 {
			return ErrNotFound
		}
		m := moves[0]
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		switch {
		case m.ReversesID != nil:
			return ErrIsReversal
		case m.ReversedBy != nil:
			return ErrMoveReversed
		}
		if err := checkYearEnds(ctx, tx, m.ReserveID, m.Year, -m.sign()*m.AmountCents); err != nil {
			return err
		}
		reversal := s.newID()
		_, err = tx.ExecContext(ctx, `INSERT INTO reserve_moves (id, reserve_id, year, kind, amount_cents, reverses_id, reason,
				recorded_by_sub, recorded_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			reversal, m.ReserveID, m.Year, m.Kind, m.AmountCents, m.ID, reason, nullable(sub), formatTime(s.now()),
			retention.RecordRetainUntil(m.Year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: reverse reserve move: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditReserveChanged, reversal, DetailMoveReversed); err != nil {
			return err
		}
		out, err = reserveDetail(ctx, tx, m.ReserveID)
		return err
	})
	if err != nil {
		return ReserveDetail{}, err
	}
	return out, nil
}

// ReserveMovesBy reports whether sub recorded a move that is still kept:
// /vos/erase names reserve_moves in retained then.
func (s *Store) ReserveMovesBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM reserve_moves WHERE recorded_by_sub = ?)`, sub).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("store: reserve moves by: %w", err)
	}
	return found, nil
}
