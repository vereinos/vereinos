package api

import (
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of the keeper data, in characters.
const (
	maxKeeperNameLen    = 200
	maxKeeperAddressLen = 500
	maxRegistrationLen  = 50
)

// keeperProfileJSON is the keeper data of the session; every field is
// null without data.
type keeperProfileJSON struct {
	Name               *string `json:"name"`
	Address            *string `json:"address"`
	RegistrationNumber *string `json:"registrationNumber"`
	UpdatedAt          *string `json:"updatedAt"`
}

func keeperProfileOut(p *store.KeeperProfile) keeperProfileJSON {
	if p == nil {
		return keeperProfileJSON{}
	}
	return keeperProfileJSON{Name: p.Name, Address: p.Address, RegistrationNumber: p.RegistrationNumber, UpdatedAt: optTime(&p.UpdatedAt)}
}

// keeperValue trims v; blank is nil. It may be at most max characters
// long and hold no control characters, but newlines if multiline, and no
// bidirectional controls (isBidiControl); "\r\n" and "\r" (from forms)
// become "\n" first. The error names the field, never the value.
func keeperValue(field string, v *string, max int, multiline bool) (*string, error) {
	if v == nil {
		return nil, nil
	}
	s := *v
	if multiline {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > max {
		return nil, badRequest(field + " must be at most " + strconv.Itoa(max) + " characters")
	}
	for _, r := range s {
		if unicode.IsControl(r) && (r != '\n' || !multiline) || isBidiControl(r) {
			return nil, badRequest(field + " must not contain control characters")
		}
	}
	return &s, nil
}

// isBidiControl reports whether r is a mark, embedding, override or
// isolate of the bidirectional algorithm: printed on a label or in a
// record they can reorder the text around them (Trojan Source).
func isBidiControl(r rune) bool {
	return r == '\u200e' || r == '\u200f' || r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}

// getKeeperProfile is GET /api/users/keeper-profile: the keeper data of
// the session for the head of its medicine record.
func (s *server) getKeeperProfile(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	p, err := s.Store.KeeperProfile(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, keeperProfileOut(p))
}

// putKeeperProfile is PUT /api/users/keeper-profile: replaces the keeper
// data of the session; a missing field is null. Without any value the
// data is deleted.
func (s *server) putKeeperProfile(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Name               *string `json:"name"`
		Address            *string `json:"address"`
		RegistrationNumber *string `json:"registrationNumber"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var p store.KeeperProfile
	var err error
	if p.Name, err = keeperValue("name", in.Name, maxKeeperNameLen, false); err != nil {
		s.fail(w, r, err)
		return
	}
	if p.Address, err = keeperValue("address", in.Address, maxKeeperAddressLen, true); err != nil {
		s.fail(w, r, err)
		return
	}
	if p.RegistrationNumber, err = keeperValue("registrationNumber", in.RegistrationNumber, maxRegistrationLen, false); err != nil {
		s.fail(w, r, err)
		return
	}
	saved, err := s.Store.PutKeeperProfile(r.Context(), sess.Sub, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, keeperProfileOut(saved))
}
