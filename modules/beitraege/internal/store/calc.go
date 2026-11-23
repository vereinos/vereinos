package store

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"
)

// Hints of the preview of a charge run.
const (
	HintFeeTypeWithoutRate    = "fee_type_without_rate"
	HintMemberWithoutPayerRow = "member_without_payer_row"
	HintProofMissingOrOld     = "proof_missing_or_old"
	HintHeldSkipped           = "held_skipped"
)

// ProofValidMonths is how old a checked proof may be at the start of a
// period before the preview hints at it.
const ProofValidMonths = 12

// errOverflow means a sum left int64.
var errOverflow = errors.New("store: amount overflow")

// addCents adds with an overflow check.
func addCents(a, b int64) (int64, error) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, errOverflow
	}
	return a + b, nil
}

// subCents subtracts with an overflow check.
func subCents(a, b int64) (int64, error) {
	if b == math.MinInt64 {
		return 0, errOverflow
	}
	return addCents(a, -b)
}

// roundDiv is a/b rounded half up, for a ≥ 0 and b > 0.
func roundDiv(a, b int64) int64 { return (2*a + b) / (2 * b) }

// Membership is a membership of a member in a department of the core with
// a fee type (vos-memberships.v1). EndedOn nil is open.
type Membership struct {
	Member       string
	DepartmentID string
	FeeTypeID    string
	StartedOn    string
	EndedOn      *string
}

// ReductionCopy is the reduction a charge was computed with, kept with
// the charge.
type ReductionCopy struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Value int64  `json:"value"`
}

// chargeKey is what the open amount is reckoned on.
type chargeKey struct {
	member, feeTypeID, period string
}

// prorate returns the base of a rate of amount for p with the member
// entering on entry: in full unless the entry lies after the first day
// of p; then FULL is in full, MONTHS the share of the months left
// (counting the month of entry), NEXT nothing (false).
func prorate(amount int64, entry time.Time, p Period, proration string) (int64, bool) {
	if !entry.After(p.Start) || entry.After(p.End()) {
		return amount, true
	}
	switch proration {
	case "NEXT":
		return 0, false
	case "MONTHS":
		end := p.End()
		left := (end.Year()*12 + int(end.Month())) - (entry.Year()*12 + int(entry.Month())) + 1
		return roundDiv(amount*int64(left), int64(p.Months())), true
	}
	return amount, true
}

// reduce applies r to base: PERCENT takes the share off (the share
// rounded half up), FIXED the amount; never below 0.
func reduce(base int64, r *Reduction) int64 {
	switch {
	case r == nil:
		return base
	case r.Kind == "PERCENT":
		return base - roundDiv(base*r.Value, 100)
	}
	return max(0, base-r.Value)
}

// planInput is everything a charge run is computed from.
type planInput struct {
	Period           Period
	Rates            []FeeRate
	Memberships      []Membership
	MemberReductions []MemberReduction
	Reductions       map[string]Reduction
	Proration        string
	Held             map[string]bool
	HasPayer         map[string]bool
	// Existing are the keys that have any charge already.
	Existing map[chargeKey]bool
}

// candidate is a charge a run would create.
type candidate struct {
	key          chargeKey
	departmentID string
	dueOn        time.Time
	base, amount int64
	reduction    *ReductionCopy
}

// plan is the outcome of a computed run.
type plan struct {
	candidates []candidate
	// hints are the members (or fee types) per hint code.
	hints map[string]map[string]bool
	// feeTypes are the fee types without a rate.
	feeTypes map[string]bool
}

func (p *plan) hint(code, member string) {
	if p.hints[code] == nil {
		p.hints[code] = map[string]bool{}
	}
	p.hints[code][member] = true
}

// computePlan computes the charges for in.Period: for every fee type,
// every period of the kind of its rate that lies wholly in in.Period, with
// the rate in force on the first day of that period; every member with a
// membership of that fee type overlapping it, unless held or the key has a
// charge already.
func computePlan(in planInput) (*plan, error) {
	out := &plan{hints: map[string]map[string]bool{}, feeTypes: map[string]bool{}}
	rates := map[string][]FeeRate{}
	for _, r := range in.Rates {
		rates[r.FeeTypeID] = append(rates[r.FeeTypeID], r)
	}
	for ft := range rates {
		sort.Slice(rates[ft], func(i, j int) bool { return rates[ft][i].ValidFrom < rates[ft][j].ValidFrom })
	}
	rateAt := func(ft string, day time.Time) *FeeRate {
		var found *FeeRate
		d := day.Format(dateLayout)
		for i, r := range rates[ft] {
			if r.ValidFrom <= d {
				found = &rates[ft][i]
			}
		}
		return found
	}
	type span struct {
		from, to time.Time
		dep      string
	}
	byFeeType := map[string]map[string][]span{}
	for _, m := range in.Memberships {
		from, ok := parseDate(m.StartedOn)
		if !ok {
			return nil, fmt.Errorf("store: membership with start %w", ErrInvalid)
		}
		var to time.Time
		if m.EndedOn != nil {
			if to, ok = parseDate(*m.EndedOn); !ok {
				return nil, fmt.Errorf("store: membership with end %w", ErrInvalid)
			}
		}
		if byFeeType[m.FeeTypeID] == nil {
			byFeeType[m.FeeTypeID] = map[string][]span{}
		}
		byFeeType[m.FeeTypeID][m.Member] = append(byFeeType[m.FeeTypeID][m.Member], span{from, to, m.DepartmentID})
	}
	reductions := map[string][]MemberReduction{}
	for _, mr := range in.MemberReductions {
		reductions[mr.Member] = append(reductions[mr.Member], mr)
	}
	reductionAt := func(member string, day time.Time) (*Reduction, *MemberReduction) {
		d := day.Format(dateLayout)
		for i, mr := range reductions[member] {
			if mr.ValidFrom <= d && (mr.ValidTo == nil || d <= *mr.ValidTo) {
				if r, ok := in.Reductions[mr.ReductionID]; ok {
					return &r, &reductions[member][i]
				}
			}
		}
		return nil, nil
	}

	for _, ft := range sortedKeys(byFeeType) {
		members := byFeeType[ft]
		names := sortedKeys(members)
		if rateAt(ft, in.Period.Start) == nil {
			for _, m := range names {
				for _, s := range members[m] {
					if in.Period.overlaps(s.from, s.to) {
						out.feeTypes[ft] = true
						out.hint(HintFeeTypeWithoutRate, m)
						break
					}
				}
			}
		}
		for _, kind := range periodKinds {
			for _, sub := range in.Period.Sub(kind) {
				rate := rateAt(ft, sub.Start)
				if rate == nil || rate.PeriodKind != kind {
					continue
				}
				for _, m := range names {
					var first *span
					for i, s := range members[m] {
						if sub.overlaps(s.from, s.to) && (first == nil || s.from.Before(first.from)) {
							first = &members[m][i]
						}
					}
					if first == nil {
						continue
					}
					if in.Held[m] {
						out.hint(HintHeldSkipped, m)
						continue
					}
					key := chargeKey{m, ft, sub.String()}
					if in.Existing[key] {
						continue
					}
					base, ok := prorate(rate.AmountCents, first.from, sub, in.Proration)
					if !ok {
						continue
					}
					day := sub.Start
					if first.from.After(day) {
						day = first.from
					}
					c := candidate{key: key, departmentID: first.dep, base: base, amount: base}
					if r, mr := reductionAt(m, day); r != nil {
						c.amount = reduce(base, r)
						c.reduction = &ReductionCopy{Name: r.Name, Kind: r.Kind, Value: r.Value}
						if r.NeedsProof && (mr.ProofCheckedOn == nil || *mr.ProofCheckedOn < sub.Start.AddDate(0, -ProofValidMonths, 0).Format(dateLayout)) {
							out.hint(HintProofMissingOrOld, m)
						}
					}
					c.dueOn = sub.Start.AddDate(0, 0, rate.DueOffsetDays)
					if first.from.After(c.dueOn) {
						c.dueOn = first.from
					}
					if !in.HasPayer[m] {
						out.hint(HintMemberWithoutPayerRow, m)
					}
					out.candidates = append(out.candidates, c)
				}
			}
		}
	}
	return out, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// MaxUnresolvedPercent and MinUnresolved bound how many known members may
// be missing from the core before a run is refused: more than 20 % and at
// least 5 (docs/konzept-beitraege.md, section 9b). Otherwise a changed
// pseudonym key of the core would create a second charge per member.
const (
	MaxUnresolvedPercent = 20
	MinUnresolved        = 5
)

// checkResolvable is ErrPseudonymsUnresolved when too many of known are
// not in resolvable.
func checkResolvable(known []string, resolvable map[string]bool) error {
	missing := 0
	for _, m := range known {
		if !resolvable[m] {
			missing++
		}
	}
	if missing >= MinUnresolved && missing*100 > len(known)*MaxUnresolvedPercent {
		return ErrPseudonymsUnresolved
	}
	return nil
}
