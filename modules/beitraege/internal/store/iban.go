package store

import (
	"errors"
	"strings"
)

// ErrIBANOutsideEEA means a valid IBAN of a SEPA country outside the EEA:
// such a direct debit needs the BIC and the address of the holder, which
// come later.
var ErrIBANOutsideEEA = errors.New("store: iban outside the eea")

// ibanLengths is the length of an IBAN per country of the EEA (EU, Iceland,
// Liechtenstein, Norway), from the IBAN registry of SWIFT.
var ibanLengths = map[string]int{
	"AT": 20, "BE": 16, "BG": 22, "CY": 28, "CZ": 24, "DE": 22, "DK": 18, "EE": 20, "ES": 24, "FI": 18,
	"FR": 27, "GR": 27, "HR": 21, "HU": 28, "IE": 22, "IS": 26, "IT": 27, "LI": 21, "LT": 20, "LU": 20,
	"LV": 21, "MT": 31, "NL": 18, "NO": 15, "PL": 28, "PT": 25, "RO": 24, "SE": 24, "SI": 19, "SK": 24,
}

// sepaOutsideEEA is the length of an IBAN per SEPA country outside the
// EEA.
var sepaOutsideEEA = map[string]int{
	"AD": 24, "AL": 28, "CH": 21, "GB": 22, "GI": 23, "MC": 27, "MD": 24, "ME": 22, "MK": 19, "RS": 22,
	"SM": 27, "VA": 22,
}

// ValidIBAN returns iban without spaces in capitals if it is an IBAN of
// the EEA (ISO 13616: length of its country, check digits mod 97).
// Otherwise it returns ErrInvalid, or ErrIBANOutsideEEA for another SEPA
// country. No error holds the input.
func ValidIBAN(iban string) (string, error) {
	s := strings.ToUpper(strings.ReplaceAll(iban, " ", ""))
	if len(s) < 5 || len(s) > 34 {
		return "", invalid("iban")
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter, digit := c >= 'A' && c <= 'Z', c >= '0' && c <= '9'
		if (i < 2 && !letter) || (i >= 2 && i < 4 && !digit) || (!letter && !digit) {
			return "", invalid("iban")
		}
	}
	country := s[:2]
	n, eea := ibanLengths[country]
	if !eea {
		n = sepaOutsideEEA[country]
	}
	if n == 0 || len(s) != n || !ibanChecksum(s) {
		return "", invalid("iban")
	}
	if !eea {
		return "", ErrIBANOutsideEEA
	}
	return s, nil
}

// ibanChecksum checks s (capitals and digits) by mod 97: the first four
// characters move to the end, every letter becomes 10–35.
func ibanChecksum(s string) bool {
	rest := 0
	for _, c := range s[4:] + s[:4] {
		if c >= 'A' {
			rest = (rest*100 + int(c-'A') + 10) % 97
		} else {
			rest = (rest*10 + int(c-'0')) % 97
		}
	}
	return rest == 1
}
