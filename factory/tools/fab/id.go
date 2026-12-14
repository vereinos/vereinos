package main

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

var transliterate = strings.NewReplacer(
	"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
	"á", "a", "à", "a", "â", "a", "é", "e", "è", "e", "ê", "e",
	"í", "i", "ì", "i", "ó", "o", "ò", "o", "ô", "o", "ú", "u", "ù", "u", "ç", "c", "ñ", "n",
)

// Slug is the short form of a title: a–z, 0–9 and "-", umlauts spelled
// out, at most 40 characters.
func Slug(title string) string {
	s := transliterate.Replace(strings.ToLower(title))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := b.String()
	if len(out) > 40 {
		out = out[:40]
	}
	out = strings.Trim(out, "-")
	if out == "" {
		out = "job"
	}
	return out
}

// NewID is the slug plus "-" and four random hex characters.
func NewID(title string) (string, error) {
	var r [2]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	return Slug(title) + "-" + hex.EncodeToString(r[:]), nil
}
