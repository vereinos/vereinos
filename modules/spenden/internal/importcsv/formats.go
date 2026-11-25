package importcsv

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	germanDate = regexp.MustCompile(`^([0-9]{1,2})\.([0-9]{1,2})\.([0-9]{4})$`)
	isoDate    = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})$`)
)

// ParseDate reads TT.MM.JJJJ, T.M.JJJJ or JJJJ-MM-TT as midnight UTC. A
// day the calendar lacks (31.02.) or a year of two digits is invalid.
func ParseDate(s string) (time.Time, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, CodeRequired
	}
	var y, m, d string
	if p := germanDate.FindStringSubmatch(s); p != nil {
		d, m, y = p[1], p[2], p[3]
	} else if p := isoDate.FindStringSubmatch(s); p != nil {
		y, m, d = p[1], p[2], p[3]
	} else {
		return time.Time{}, CodeInvalid
	}
	yi, _ := strconv.Atoi(y)
	mi, _ := strconv.Atoi(m)
	di, _ := strconv.Atoi(d)
	t := time.Date(yi, time.Month(mi), di, 0, 0, 0, 0, time.UTC)
	if yi < 1000 || t.Year() != yi || int(t.Month()) != mi || t.Day() != di {
		return time.Time{}, CodeInvalid
	}
	return t, ""
}

// maxIntDigits keeps the euros of an amount far from an overflow; the
// caller bounds the amount.
const maxIntDigits = 12

// ParseAmount reads an amount in euros as cents: 1.234,56, 1234,56,
// 1234.56, 1,234.56 or 50, with € or EUR before or after it and spaces
// anywhere. A single comma is always the decimal separator; a single
// point with three digits after it (1.234) could be either and is
// ambiguous_amount. More than two decimals, a sign, zero or anything else
// is invalid_amount.
func ParseAmount(s string) (int64, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, CodeRequired
	}
	u := strings.ToUpper(s)
	for _, c := range []string{"€", "EUR"} {
		u = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(u, c), c))
	}
	u = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, u)
	if u == "" || strings.Trim(u, "0123456789.,") != "" {
		return 0, CodeInvalidAmount
	}
	dots, commas := strings.Count(u, "."), strings.Count(u, ",")
	var whole, frac string
	var ok bool
	switch {
	case dots > 0 && commas > 0:
		dec := max(strings.LastIndex(u, "."), strings.LastIndex(u, ","))
		sep, group := u[dec], byte(',')
		if sep == ',' {
			group = '.'
		}
		if strings.Count(u, string(sep)) != 1 {
			return 0, CodeInvalidAmount
		}
		frac = u[dec+1:]
		if whole, ok = grouped(u[:dec], group); !ok {
			return 0, CodeInvalidAmount
		}
	case dots+commas == 1:
		sep := byte(',')
		if dots == 1 {
			sep = '.'
		}
		i := strings.IndexByte(u, sep)
		whole, frac = u[:i], u[i+1:]
		if sep == '.' && len(frac) == 3 {
			if _, ok := grouped(u, '.'); ok {
				return 0, CodeAmbiguousAmount
			}
		}
	case dots > 1:
		if whole, ok = grouped(u, '.'); !ok {
			return 0, CodeInvalidAmount
		}
	case commas > 1:
		if whole, ok = grouped(u, ','); !ok {
			return 0, CodeInvalidAmount
		}
	default:
		whole = u
	}
	if whole == "" || len(whole) > maxIntDigits || len(frac) > 2 || (strings.ContainsAny(u, ".,") && frac == "" && dots+commas == 1) {
		return 0, CodeInvalidAmount
	}
	euros, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, CodeInvalidAmount
	}
	cents := int64(0)
	if frac != "" {
		c, _ := strconv.Atoi(frac + strings.Repeat("0", 2-len(frac)))
		cents = int64(c)
	}
	total := euros*100 + cents
	if total <= 0 {
		return 0, CodeInvalidAmount
	}
	return total, ""
}

// grouped reads digits in groups of three after a first group of one to
// three that does not start with 0, joined by sep.
func grouped(s string, sep byte) (string, bool) {
	parts := strings.Split(s, string(sep))
	if len(parts) < 2 || len(parts[0]) < 1 || len(parts[0]) > 3 || parts[0][0] == '0' {
		return "", false
	}
	for _, p := range parts[1:] {
		if len(p) != 3 {
			return "", false
		}
	}
	return strings.Join(parts, ""), true
}

var methods = map[string]string{
	"überweisung": "TRANSFER", "ueberweisung": "TRANSFER", "transfer": "TRANSFER",
	"lastschrift": "DEBIT", "debit": "DEBIT",
	"bar": "CASH", "cash": "CASH",
	"sonstige": "OTHER", "other": "OTHER",
	"bareinzahlung": "BANK_DEPOSIT", "bank deposit": "BANK_DEPOSIT", "bank_deposit": "BANK_DEPOSIT",
}

// ParseMethod reads the method of payment in German or English as the
// value of the store (TRANSFER, DEBIT, CASH, OTHER, BANK_DEPOSIT).
func ParseMethod(s string) (string, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", CodeRequired
	}
	m, ok := methods[s]
	if !ok {
		return "", CodeInvalid
	}
	return m, ""
}

// ParseYesNo reads ja, yes or x as true and nein or no as false; an empty
// cell is unanswered (nil).
func ParseYesNo(s string) (*bool, string) {
	var v bool
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return nil, ""
	case "ja", "yes", "x":
		v = true
	case "nein", "no":
	default:
		return nil, CodeInvalid
	}
	return &v, ""
}
