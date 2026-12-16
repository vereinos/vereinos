package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// maxQuickCheckNote bounds the note of a quick check, as
// createQuickCheckSchema does.
const maxQuickCheckNote = 2000

// quickCheckTags are the values of quickCheckTagSchema: the badges and
// reminders of an inspection.
var quickCheckTags = slices.Concat(additionalObservations, reminderObservations)

// quickCheckJSON is quickCheckResponseSchema of Stockkarte. photos is
// always empty: there is no file store yet.
type quickCheckJSON struct {
	ID                string     `json:"id"`
	HiveID            *string    `json:"hiveId"`
	ApiaryID          string     `json:"apiaryId"`
	Date              string     `json:"date"`
	Note              *string    `json:"note"`
	Tags              []string   `json:"tags"`
	Photos            []struct{} `json:"photos"`
	CreatedAt         string     `json:"createdAt"`
	UpdatedAt         string     `json:"updatedAt"`
	CreatedByUserName *string    `json:"createdByUserName"`
}

func quickCheckOut(c store.QuickCheck, a author) quickCheckJSON {
	return quickCheckJSON{
		ID: c.ID, HiveID: c.HiveID, ApiaryID: c.ApiaryID, Date: store.FormatTime(c.Date), Note: c.Note, Tags: c.Tags,
		Photos: []struct{}{}, CreatedAt: store.FormatTime(c.CreatedAt), UpdatedAt: store.FormatTime(c.UpdatedAt),
		CreatedByUserName: a.name(c.OwnerSub, c.CreatedBy),
	}
}

// listQuickChecks is findAll of Stockkarte's quick-checks.service.ts with
// the filters hiveId, startDate, endDate and the apiary as for
// inspections, newest first.
func (s *server) listQuickChecks(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var f store.QuickCheckFilter
	var err error
	if f.ApiaryID, err = apiaryScope(r); err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	if hive := q.Get("hiveId"); hive != "" {
		if f.HiveID, err = uuidField("hiveId", hive); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	for _, d := range []struct {
		name string
		dst  **time.Time
	}{{"startDate", &f.From}, {"endDate", &f.To}} {
		if v := q.Get(d.name); v != "" {
			t, err := parseDate(v)
			if err != nil {
				s.fail(w, r, badRequest(d.name+" must be an ISO 8601 date-time"))
				return
			}
			*d.dst = &t
		}
	}
	actor, a := s.reader(r, sess)
	list, err := s.Store.QuickChecks(r.Context(), actor, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]quickCheckJSON, 0, len(list))
	for _, c := range list {
		out = append(out, quickCheckOut(c, a))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getQuickCheck(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	actor, a := s.reader(r, sess)
	c, err := s.Store.QuickCheck(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, quickCheckOut(c, a))
}

// createQuickCheck is POST /api/quick-checks with {id?, hiveId?,
// apiaryId, date?, note?, tags?}. With a hive the quick check belongs to
// the apiary of the hive. A tag or a note is required (Stockkarte checks
// that in the surface only). An id of the client must be a UUID that is
// not taken (409); a repeat by the same person for the same hive and
// apiary answers 200 with the stored quick check.
func (s *server) createQuickCheck(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		ID       opt[string]   `json:"id"`
		HiveID   opt[string]   `json:"hiveId"`
		ApiaryID opt[string]   `json:"apiaryId"`
		Date     opt[string]   `json:"date"`
		Note     opt[string]   `json:"note"`
		Tags     opt[[]string] `json:"tags"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var c store.QuickCheck
	if in.ID.Set {
		id, err := in.ID.value("id")
		if err == nil {
			c.ID, err = uuidField("id", id)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if !in.ApiaryID.Set {
		s.fail(w, r, badRequest("apiaryId is required"))
		return
	}
	apiary, err := in.ApiaryID.value("apiaryId")
	if err == nil {
		c.ApiaryID, err = uuidField("apiaryId", apiary)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.HiveID.Set {
		hive, err := in.HiveID.value("hiveId")
		if err == nil {
			hive, err = uuidField("hiveId", hive)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		c.HiveID = &hive
	}
	if in.Date.Set {
		date, err := in.Date.value("date")
		if err == nil {
			if c.Date, err = parseDate(date); err != nil {
				err = badRequest("date must be an ISO 8601 date-time")
			}
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.Note.Set {
		note, err := in.Note.value("note")
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if utf8.RuneCountInString(note) > maxQuickCheckNote {
			s.fail(w, r, badRequest("note is too long"))
			return
		}
		if strings.TrimSpace(note) != "" {
			c.Note = &note
		}
	}
	c.Tags = []string{}
	if in.Tags.Set {
		tags, err := in.Tags.value("tags")
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for i, t := range tags {
			if !slices.Contains(quickCheckTags, t) {
				s.fail(w, r, badRequest("tags may only hold "+strings.Join(quickCheckTags, ", ")))
				return
			}
			if slices.Contains(tags[:i], t) {
				s.fail(w, r, badRequest("tags must not repeat a value"))
				return
			}
		}
		c.Tags = tags
	}
	if c.Note == nil && len(c.Tags) == 0 {
		s.fail(w, r, badRequest("a quick check needs a tag or a note"))
		return
	}
	actor, a := s.reader(r, sess)
	c, err = s.Store.CreateQuickCheck(r.Context(), actor, c)
	switch {
	case errors.Is(err, store.ErrReplay):
		writeJSON(w, http.StatusOK, quickCheckOut(c, a))
	case err != nil:
		s.fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, quickCheckOut(c, a))
	}
}

func (s *server) deleteQuickCheck(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteQuickCheck(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
