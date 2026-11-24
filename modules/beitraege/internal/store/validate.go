package store

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the values (docs/konzept-beitraege.md, section 4).
const (
	MaxAmountCents = 10_000_000
	MaxNameLen     = 64
	MaxPercent     = 100
	maxCoreIDLen   = 64
	dateLayout     = time.DateOnly
)

// Periods of a fee rate and the largest due offset in each: the length of
// the shortest such period minus one day.
var maxDueOffset = map[string]int{"MONTH": 27, "QUARTER": 89, "HALF": 180, "YEAR": 364}

// memberPattern is a member pseudonym of the core (base64url).
var memberPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// mandatePrefix is the prefix of mandate references.
var mandatePrefix = regexp.MustCompile(`^[A-Z0-9]{1,10}$`)

func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }

// ValidMember reports whether m has the form of a member pseudonym.
func ValidMember(m string) bool { return memberPattern.MatchString(m) }

// ValidCoreID reports whether id has the form of an ID of the core.
func ValidCoreID(id string) bool { return validCoreID(id) }

// validCoreID reports an ID of the core: 1–64 bytes of printable ASCII
// without spaces.
func validCoreID(id string) bool {
	if id == "" || len(id) > maxCoreIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] <= ' ' || id[i] > '~' {
			return false
		}
	}
	return true
}

// parseDate reads YYYY-MM-DD exactly.
func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, s)
	return t, err == nil && t.Format(dateLayout) == s
}

// minDate is the earliest due_on or paid_on taken. Charges and payments
// cannot be changed, and their dates set retain_until: a typo like 2207
// for 2027 must not keep a key for centuries.
var minDate = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// validPaidOn reports a day from minDate to one year after today.
func validPaidOn(s string, today time.Time) bool {
	t, ok := parseDate(s)
	return ok && !t.Before(minDate) && !t.After(today.AddDate(1, 0, 0))
}

// validRunPeriod reports a period of a charge run from the year of
// minDate to two years after today: its due_on and retain_until follow
// from it.
func validRunPeriod(p Period, today time.Time) bool {
	y := p.Start.Year()
	return y >= minDate.Year() && y <= today.Year()+2
}

// validDueOn reports a day from minDate to two years after the end of p.
func validDueOn(s string, p Period) bool {
	t, ok := parseDate(s)
	return ok && !t.Before(minDate) && !t.After(p.End().AddDate(2, 0, 0))
}

// validName is 1–64 characters of valid UTF-8, not only spaces, without
// control or format characters.
func validName(s string) bool { return validText(s, MaxNameLen) }

// validText is validName with up to max characters.
func validText(s string, max int) bool {
	if !utf8.ValidString(s) || strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// Validate checks the settings against the rules of PUT /api/settings.
func (s Settings) Validate() error {
	switch {
	case s.Proration != "FULL" && s.Proration != "MONTHS" && s.Proration != "NEXT":
		return invalid("proration")
	case s.LeadDays < 1 || s.LeadDays > 10:
		return invalid("lead_days")
	case s.PrenoticeDays < 1 || s.PrenoticeDays > 60:
		return invalid("prenotice_days")
	case s.MandatePrefix != nil && !mandatePrefix.MatchString(*s.MandatePrefix):
		return invalid("mandate_prefix")
	}
	return nil
}

// Validate checks a fee rate: valid_from is the first of a month, the
// amount 0–10⁷ cents, the due offset within the shortest period.
func (r FeeRate) Validate() error {
	maxOffset, okKind := maxDueOffset[r.PeriodKind]
	from, okFrom := parseDate(r.ValidFrom)
	switch {
	case !validCoreID(r.FeeTypeID) || isReturnFee(r.FeeTypeID):
		return invalid("fee_type_id")
	case !okFrom || from.Day() != 1:
		return invalid("valid_from")
	case r.AmountCents < 0 || r.AmountCents > MaxAmountCents:
		return invalid("amount_cents")
	case !okKind:
		return invalid("period_kind")
	case r.DueOffsetDays < 0 || r.DueOffsetDays > maxOffset:
		return invalid("due_offset_days")
	}
	return nil
}

// Validate checks a reduction: a name, PERCENT 1–100 or FIXED 1–10⁷ cents.
func (r Reduction) Validate() error {
	switch {
	case !validName(r.Name):
		return invalid("name")
	case r.Kind == "PERCENT" && (r.Value < 1 || r.Value > MaxPercent):
		return invalid("value")
	case r.Kind == "FIXED" && (r.Value < 1 || r.Value > MaxAmountCents):
		return invalid("value")
	case r.Kind != "PERCENT" && r.Kind != "FIXED":
		return invalid("kind")
	}
	return nil
}

// Validate checks the form of a reduction of a member; whether the
// reduction exists and needs a proof is up to the database.
func (m MemberReduction) Validate() error {
	from, okFrom := parseDate(m.ValidFrom)
	switch {
	case !ValidMember(m.Member):
		return invalid("member")
	case !validCoreID(m.ReductionID):
		return invalid("reduction_id")
	case !okFrom:
		return invalid("valid_from")
	}
	if m.ValidTo != nil {
		to, ok := parseDate(*m.ValidTo)
		if !ok || to.Before(from) {
			return invalid("valid_to")
		}
	}
	if m.ProofCheckedOn != nil {
		if _, ok := parseDate(*m.ProofCheckedOn); !ok {
			return invalid("proof_checked_on")
		}
	}
	return nil
}

// Validate checks a payer: a member, another member or nobody (pays
// themselves) as payer, DEBIT or TRANSFER.
func (p Payer) Validate() error {
	switch {
	case !ValidMember(p.Member):
		return invalid("member")
	case p.PayerMember != nil && (!ValidMember(*p.PayerMember) || *p.PayerMember == p.Member):
		return invalid("payer_member")
	case p.Method != "DEBIT" && p.Method != "TRANSFER":
		return invalid("method")
	}
	return nil
}
