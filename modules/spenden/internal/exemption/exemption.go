// Package exemption decides until when the club may issue donation
// receipts on the strength of its notices from the tax office (§ 63 Abs. 5
// AO, Prüfpunkt R3 in docs/datenschutz/spenden.md). It has pure functions
// only; days are time.Time at midnight UTC, and "today" is the day in
// Europe/Berlin (Today).
package exemption

import (
	"cmp"
	"errors"
	"slices"
	"time"
	_ "time/tzdata" // Europe/Berlin without the zone files of the host
)

// The kinds of notice.
const (
	// Freistellung is the Freistellungsbescheid.
	Freistellung = "FREISTELLUNG"
	// AnlageKSt is the Anlage zum Körperschaftsteuerbescheid.
	AnlageKSt = "ANLAGE_KST"
	// Feststellung60a is the Feststellung nach § 60a AO.
	Feststellung60a = "FESTSTELLUNG_60A"
)

// Kinds are all kinds of notice.
var Kinds = []string{Freistellung, AnlageKSt, Feststellung60a}

// The rules of R3 as numbers; a change after the review is here.
const (
	// NoticeYears: a Freistellung or Anlage KSt counts until its day plus
	// this many years (R3-a).
	NoticeYears = 5
	// FeststellungYears: a Feststellung counts until December 31st of the
	// year this many years after its year (R3-c).
	FeststellungYears = 3
	// WarnMonths: the state is expiring from this many months before the
	// last valid day (R3-e).
	WarnMonths = 6
)

// The states of Status.
const (
	Missing  = "missing"
	OK       = "ok"
	Expiring = "expiring"
	Expired  = "expired"
)

// ErrExemptionExpired means no receipt may be issued today: the notices
// have expired or there is none.
var ErrExemptionExpired = errors.New("exemption: expired or missing")

// Zone is the time zone of "today" (R3-f).
const Zone = "Europe/Berlin"

var berlin = mustZone()

func mustZone() *time.Location {
	loc, err := time.LoadLocation(Zone)
	if err != nil {
		panic("exemption: " + err.Error()) // time/tzdata is linked in
	}
	return loc
}

// Today is the day of now in Europe/Berlin, at midnight UTC.
func Today(now time.Time) time.Time {
	y, m, d := now.In(berlin).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Notice is a notice as the rules need it.
type Notice struct {
	ID   string
	Kind string
	// IssuedOn is the day of the notice, CreatedAt when it was entered
	// (the tie-break between notices of the same day).
	IssuedOn, CreatedAt time.Time
}

// AddMonths adds n months to the day d; a day the target month lacks
// becomes its last day (2024-02-29 + 60 months is 2029-02-28; § 188
// Abs. 3 BGB by analogy, the cautious reading of R3-b).
func AddMonths(d time.Time, n int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(day, last), 0, 0, 0, 0, time.UTC)
}

// newest is the notice with the latest IssuedOn of list, then the latest
// CreatedAt, then the greatest ID (only so that the result never depends
// on the order of list).
func newest(list []Notice) Notice {
	return slices.MaxFunc(list, func(a, b Notice) int {
		return cmp.Or(a.IssuedOn.Compare(b.IssuedOn), a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
}

// ValidUntil is the last day a receipt may be issued on and the ID of the
// notice it rests on; ok is false without a notice. If there is any
// Freistellung or Anlage KSt, only the newest of them counts, until its
// day NoticeYears later (R3-a, R3-b) – a Feststellung beside it counts
// never, even when the Freistellung has expired (R3-c, R3-d). Otherwise
// the newest Feststellung counts until December 31st FeststellungYears
// after its year.
func ValidUntil(list []Notice) (until time.Time, basisID string, ok bool) {
	var notices, findings []Notice
	for _, n := range list {
		switch n.Kind {
		case Freistellung, AnlageKSt:
			notices = append(notices, n)
		case Feststellung60a:
			findings = append(findings, n)
		}
	}
	switch {
	case len(notices) > 0:
		n := newest(notices)
		return AddMonths(n.IssuedOn, 12*NoticeYears), n.ID, true
	case len(findings) > 0:
		n := newest(findings)
		return time.Date(n.IssuedOn.Year()+FeststellungYears, time.December, 31, 0, 0, 0, 0, time.UTC), n.ID, true
	}
	return time.Time{}, "", false
}

// Result is the state of the notices on a day.
type Result struct {
	State string
	// ValidUntil, WarnFrom and BasisID are zero when State is Missing.
	ValidUntil, WarnFrom time.Time
	BasisID              string
}

// Status is the state of the notices on today: Missing without a
// notice, Expired after ValidUntil, Expiring from WarnFrom (WarnMonths
// before ValidUntil, with the rule of AddMonths) up to and including
// ValidUntil, else OK (R3-e).
func Status(list []Notice, today time.Time) Result {
	until, id, ok := ValidUntil(list)
	if !ok {
		return Result{State: Missing}
	}
	r := Result{ValidUntil: until, WarnFrom: AddMonths(until, -WarnMonths), BasisID: id}
	switch {
	case today.After(until):
		r.State = Expired
	case !today.Before(r.WarnFrom):
		r.State = Expiring
	default:
		r.State = OK
	}
	return r
}

// Allow is ErrExemptionExpired when no receipt may be issued on today
// (Expired or Missing), else nil. S2a answers it with 409
// exemption_expired.
func Allow(list []Notice, today time.Time) error {
	switch Status(list, today).State {
	case Expired, Missing:
		return ErrExemptionExpired
	}
	return nil
}
