package vosconform

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// The contracts of booking suggestions (sdk/pflicht-endpunkte.md,
// "Buchungsvorschläge"): a page of the feed GET /vos/ledger and of the
// IDs of a year GET /vos/ledger/ids of a module with provides.ledger,
// and the list of sources the core gives a module with core.ledger.read.
const (
	Ledger        = "vos-ledger.v1"
	LedgerIDs     = "vos-ledger-ids.v1"
	LedgerSources = "vos-ledger-sources.v1"
)

// Limits of the booking suggestions.
const (
	// MaxLedgerAnswer is the most bytes of an answer of /vos/ledger or
	// /vos/ledger/ids.
	MaxLedgerAnswer = 256 << 10
	// MaxLedgerPage is the largest limit of /vos/ledger.
	MaxLedgerPage = 200
	// MaxLedgerIDsPage is the largest limit of /vos/ledger/ids.
	MaxLedgerIDsPage = 2000
	// MaxLedgerSeq is the largest seq and after, 2^53−1, so every
	// language reads it exactly from JSON.
	MaxLedgerSeq = 1<<53 - 1
)

// ledgerEntry is what ValidateLedger reads of an entry beyond the
// schema. Numbers are float64: the schema has checked that they are
// integers up to 2^53−1, which float64 holds exactly, and a decoding
// error of an int field would quote the value.
type ledgerEntry struct {
	Seq      float64 `json:"seq"`
	ID       string  `json:"id"`
	Rev      float64 `json:"rev"`
	Kind     string  `json:"kind"`
	Date     string  `json:"date"`
	Text     string  `json:"text"`
	Reverses string  `json:"reverses"`
}

// ValidateLedger checks a page of GET /vos/ledger?after=&limit= of
// module, whose provides.ledger lists kinds: at most MaxLedgerAnswer
// bytes, the schema of Ledger, module as asked for, at most limit
// entries, seq strictly ascending with after < seq ≤ head, kind one of
// kinds, text without control or format characters (Unicode Cc and Cf,
// which a pattern of the schema cannot express), date a real calendar
// date, reverses not the entry itself and every (id, rev) once. Like
// Validate, its errors name the place and the rule, never a value of
// body.
func ValidateLedger(body []byte, module string, kinds []string, after int64, limit int) error {
	if len(body) > MaxLedgerAnswer {
		return fmt.Errorf("%s: more than %d bytes", Ledger, MaxLedgerAnswer)
	}
	if err := Validate(Ledger, body); err != nil {
		return err
	}
	var page struct {
		Module  string        `json:"module"`
		Head    float64       `json:"head"`
		Entries []ledgerEntry `json:"entries"`
	}
	if json.Unmarshal(body, &page) != nil {
		return fmt.Errorf("%s: $: not readable", Ledger)
	}
	if page.Module != module {
		return fmt.Errorf("%s: $.module: not the module asked", Ledger)
	}
	if len(page.Entries) > limit {
		return fmt.Errorf("%s: $.entries: more than limit entries", Ledger)
	}
	seen := make(map[idRev]bool, len(page.Entries))
	prev := float64(after)
	for i, e := range page.Entries {
		at := fmt.Sprintf("%s: $.entries[%d]", Ledger, i)
		switch {
		case e.Seq <= float64(after):
			return fmt.Errorf("%s.seq: not above after", at)
		case i > 0 && e.Seq <= prev:
			return fmt.Errorf("%s.seq: not above the seq before", at)
		case e.Seq > page.Head:
			return fmt.Errorf("%s.seq: above head", at)
		case !slices.Contains(kinds, e.Kind):
			return fmt.Errorf("%s.kind: not a kind of provides.ledger", at)
		case strings.ContainsFunc(e.Text, isControlOrFormat):
			return fmt.Errorf("%s.text: control or format character", at)
		case !realDate(e.Date):
			return fmt.Errorf("%s.date: not a calendar date", at)
		case e.Reverses != "" && e.Reverses == e.ID:
			return fmt.Errorf("%s.reverses: the entry itself", at)
		case seen[idRev{e.ID, e.Rev}]:
			return fmt.Errorf("%s: id and rev appear twice", at)
		}
		seen[idRev{e.ID, e.Rev}] = true
		prev = e.Seq
	}
	return nil
}

// ValidateLedgerIDs checks a page of GET /vos/ledger/ids?year=&after=&limit=
// of module: at most MaxLedgerAnswer bytes, the schema of LedgerIDs,
// module and year as asked for, at most limit IDs, seq strictly
// ascending above after and every (id, rev) once. Like Validate, its
// errors never hold a value of body.
func ValidateLedgerIDs(body []byte, module string, year int, after int64, limit int) error {
	if len(body) > MaxLedgerAnswer {
		return fmt.Errorf("%s: more than %d bytes", LedgerIDs, MaxLedgerAnswer)
	}
	if err := Validate(LedgerIDs, body); err != nil {
		return err
	}
	var page struct {
		Module string  `json:"module"`
		Year   float64 `json:"year"`
		IDs    []struct {
			Seq float64 `json:"seq"`
			ID  string  `json:"id"`
			Rev float64 `json:"rev"`
		} `json:"ids"`
	}
	if json.Unmarshal(body, &page) != nil {
		return fmt.Errorf("%s: $: not readable", LedgerIDs)
	}
	switch {
	case page.Module != module:
		return fmt.Errorf("%s: $.module: not the module asked", LedgerIDs)
	case page.Year != float64(year):
		return fmt.Errorf("%s: $.year: not the year asked", LedgerIDs)
	case len(page.IDs) > limit:
		return fmt.Errorf("%s: $.ids: more than limit IDs", LedgerIDs)
	}
	seen := make(map[idRev]bool, len(page.IDs))
	prev := float64(after)
	for i, e := range page.IDs {
		at := fmt.Sprintf("%s: $.ids[%d]", LedgerIDs, i)
		switch {
		case e.Seq <= float64(after):
			return fmt.Errorf("%s.seq: not above after", at)
		case i > 0 && e.Seq <= prev:
			return fmt.Errorf("%s.seq: not above the seq before", at)
		case seen[idRev{e.ID, e.Rev}]:
			return fmt.Errorf("%s: id and rev appear twice", at)
		}
		seen[idRev{e.ID, e.Rev}] = true
		prev = e.Seq
	}
	return nil
}

type idRev struct {
	id  string
	rev float64
}

func isControlOrFormat(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf) }

// realDate reports whether s (YYYY-MM-DD by the schema) is a day of the
// calendar: 2026-02-30 is not.
func realDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}
