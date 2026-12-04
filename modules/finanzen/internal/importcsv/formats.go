package importcsv

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxAmountCents bounds an amount, as store.MaxEntryCents (a test of the
// store keeps both equal).
const MaxAmountCents = 100_000_000_000

// Codes of the errors of a row.
const (
	CodeDateMissing         = "date_missing"
	CodeInvalidDate         = "invalid_date"
	CodeWrongYear           = "wrong_year"
	CodeFutureDate          = "future_date"
	CodeInvalidAmount       = "invalid_amount"
	CodeBothAmounts         = "both_amounts"
	CodeNegativeAmount      = "negative_amount"
	CodeAmountTooLarge      = "amount_too_large"
	CodeTextMissing         = "text_missing"
	CodeTextTooLong         = "text_too_long"
	CodeInvalidText         = "invalid_text"
	CodeFormula             = "formula"
	CodeUnknownAccount      = "unknown_account"
	CodeUnmapped            = "unmapped"
	CodeTransferUnpaired    = "transfer_unpaired"
	CodeTransferSameAccount = "transfer_same_account"
	CodeTransferAmbiguous   = "transfer_ambiguous"
	CodeNoEntries           = "no_entries"
)

// formula reports whether a cell starts like a formula: with tab or CR
// after spaces, or with = + - @ after any white space; minus allowed
// lets a leading - through (a negative amount).
func formula(s string, minusAllowed bool) bool {
	if t := strings.TrimLeft(s, " "); t != "" && (t[0] == '\t' || t[0] == '\r') {
		return true
	}
	t := strings.TrimLeftFunc(s, unicode.IsSpace)
	if t == "" {
		return false
	}
	switch t[0] {
	case '=', '+', '@':
		return true
	case '-':
		return !minusAllowed
	}
	return false
}

// Text checks a text cell: a formula (formula), control and format
// characters such as bidi controls or bytes Windows-1252 leaves undefined
// (invalid_text), more than max characters (text_too_long). A line break
// inside the cell becomes a space first. It returns the cell trimmed, ""
// when empty.
func Text(s string, max int) (string, string) {
	if formula(s, false) {
		return "", CodeFormula
	}
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	s = strings.TrimSpace(s)
	if strings.IndexFunc(s, unsafeRune) >= 0 {
		return "", CodeInvalidText
	}
	if utf8.RuneCountInString(s) > max {
		return "", CodeTextTooLong
	}
	return s, ""
}

func unsafeRune(r rune) bool {
	return r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

// ParseDate reads TT.MM.JJJJ, T.M.JJJJ, JJJJ-MM-TT and TT.MM.JJ as a day
// of year, not after today. Two digits of the year count only as 20JJ;
// any day outside year is wrong_year, a day the calendar lacks
// (31.02.) invalid_date.
func ParseDate(s string, year int, today time.Time) (time.Time, string) {
	if formula(s, false) {
		return time.Time{}, CodeFormula
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, CodeDateMissing
	}
	var y, m, d string
	if parts := strings.Split(s, "."); len(parts) == 3 {
		d, m, y = parts[0], parts[1], parts[2]
		if len(d) < 1 || len(d) > 2 || len(m) < 1 || len(m) > 2 || (len(y) != 4 && len(y) != 2) {
			return time.Time{}, CodeInvalidDate
		}
		if len(y) == 2 {
			y = "20" + y
		}
	} else if parts := strings.Split(s, "-"); len(parts) == 3 && len(parts[0]) == 4 && len(parts[1]) == 2 && len(parts[2]) == 2 {
		y, m, d = parts[0], parts[1], parts[2]
	} else {
		return time.Time{}, CodeInvalidDate
	}
	yi, ok1 := digits(y)
	mi, ok2 := digits(m)
	di, ok3 := digits(d)
	if !ok1 || !ok2 || !ok3 {
		return time.Time{}, CodeInvalidDate
	}
	t := time.Date(yi, time.Month(mi), di, 0, 0, 0, 0, time.UTC)
	if t.Year() != yi || int(t.Month()) != mi || t.Day() != di {
		return time.Time{}, CodeInvalidDate
	}
	if yi != year {
		return time.Time{}, CodeWrongYear
	}
	if t.After(today) {
		return time.Time{}, CodeFutureDate
	}
	return t, ""
}

// digits reads a number of ASCII digits only.
func digits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// maxWholeDigits keeps the euros far from an overflow; more is
// amount_too_large.
const maxWholeDigits = 15

// ParseAmount reads an amount in euros as cents with the decimal
// separator dec (',' or '.'); the other one is allowed only between
// groups of three digits (1.234,56), and so is a space (1 234,56); a
// first group of 0 is invalid. € and EUR and spaces around them and the
// sign are ignored, a leading - makes it negative. Empty is 0 with no code; zero is 0 too.
// More than two decimals or anything else is invalid_amount, more than
// MaxAmountCents amount_too_large.
func ParseAmount(s string, dec byte) (int64, string) {
	if formula(s, true) {
		return 0, CodeFormula
	}
	u := strings.ToUpper(strings.TrimSpace(s))
	if u == "" {
		return 0, ""
	}
	for _, c := range []string{"€", "EUR"} {
		u = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(u, c), c))
	}
	neg := strings.HasPrefix(u, "-")
	u = strings.TrimSpace(strings.TrimPrefix(u, "-"))
	group := byte('.')
	if dec == '.' {
		group = ','
	}
	// A space is a group separator like the other character, nothing else.
	u = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return rune(group)
		}
		return r
	}, u)
	whole, frac, hasDec := strings.Cut(u, string(dec))
	if whole == "" || strings.Trim(u, "0123456789.,") != "" || strings.IndexByte(frac, dec) >= 0 || strings.IndexByte(frac, group) >= 0 {
		return 0, CodeInvalidAmount
	}
	if hasDec && (len(frac) < 1 || len(frac) > 2) {
		return 0, CodeInvalidAmount
	}
	if strings.IndexByte(whole, group) >= 0 {
		parts := strings.Split(whole, string(group))
		// 0.500 with a decimal comma is no thousand: ambiguous, refused.
		if len(parts[0]) < 1 || len(parts[0]) > 3 || parts[0][0] == '0' {
			return 0, CodeInvalidAmount
		}
		for _, p := range parts[1:] {
			if len(p) != 3 {
				return 0, CodeInvalidAmount
			}
		}
		whole = strings.Join(parts, "")
	}
	if strings.Trim(whole, "0123456789") != "" || strings.Trim(frac, "0123456789") != "" {
		return 0, CodeInvalidAmount
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > maxWholeDigits {
		return 0, CodeAmountTooLarge
	}
	var euros int64
	if whole != "" {
		var err error
		if euros, err = strconv.ParseInt(whole, 10, 64); err != nil {
			return 0, CodeInvalidAmount
		}
	}
	var cents int64
	if frac != "" {
		c, _ := strconv.Atoi(frac + strings.Repeat("0", 2-len(frac)))
		cents = int64(c)
	}
	total := euros*100 + cents
	if total > MaxAmountCents {
		return 0, CodeAmountTooLarge
	}
	if neg {
		total = -total
	}
	return total, ""
}
