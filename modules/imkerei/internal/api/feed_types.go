package api

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// maxFeedLabelLen bounds the label of a feed type (userFeedTypeSchema).
const maxFeedLabelLen = 80

// feedTypeJSON is userFeedTypeSchema of Stockkarte. There is no userId:
// the feed types of the keeper show to helpers, and the keeper's subject
// is none of their business.
type feedTypeJSON struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Form         string   `json:"form"`
	Density      *float64 `json:"density"`
	SugarContent float64  `json:"sugarContent"`
	Archived     bool     `json:"archived"`
}

func feedTypeOut(t store.UserFeedType) feedTypeJSON {
	return feedTypeJSON{ID: t.ID, Label: t.Label, Form: t.Form, Density: t.Density, SugarContent: t.SugarContent, Archived: t.Archived}
}

// feedTypeInput is createUserFeedTypeSchema (POST) and
// updateUserFeedTypeSchema (PUT).
type feedTypeInput struct {
	Label        opt[string]  `json:"label"`
	Form         opt[string]  `json:"form"`
	Density      opt[float64] `json:"density"`
	SugarContent opt[float64] `json:"sugarContent"`
	Archived     opt[bool]    `json:"archived"`
}

// apply validates in and copies the fields it has onto t; create needs
// label, form and sugarContent and takes no archived. Errors name fields,
// never values.
func (in feedTypeInput) apply(t *store.UserFeedType, create bool) error {
	switch {
	case create && !in.Label.Set:
		return badRequest("label is required")
	case create && !in.Form.Set:
		return badRequest("form is required")
	case create && !in.SugarContent.Set:
		return badRequest("sugarContent is required")
	case create && in.Archived.Set:
		return badRequest("archived cannot be set when creating")
	}
	if in.Label.Set {
		label, err := in.Label.value("label")
		if err != nil {
			return err
		}
		label = strings.TrimSpace(label)
		if n := utf8.RuneCountInString(label); n < 1 || n > maxFeedLabelLen {
			return badRequest("label must have 1 to 80 characters")
		}
		t.Label = label
	}
	if in.Form.Set {
		form, err := in.Form.value("form")
		if err != nil {
			return err
		}
		if !slices.Contains(store.FeedForms, form) {
			return badRequest("form must be one of " + strings.Join(store.FeedForms, ", "))
		}
		t.Form = form
	}
	if in.Density.Set {
		t.Density = nil
		if !in.Density.Null {
			if d := in.Density.V; !(d > 0) || d > maxDensity {
				return badRequest("density must be above 0 and at most 2")
			}
			t.Density = &in.Density.V
		}
	}
	if in.SugarContent.Set {
		sugar, err := in.SugarContent.value("sugarContent")
		if err != nil {
			return err
		}
		if sugar < 0 || sugar > maxSugar {
			return badRequest("sugarContent must be from 0 to 100")
		}
		t.SugarContent = sugar
	}
	if in.Archived.Set {
		archived, err := in.Archived.value("archived")
		if err != nil {
			return err
		}
		t.Archived = archived
	}
	return nil
}

// listFeedTypes is GET /api/users/feed-types: the own feed types by
// label, archived ones too. With the apiary (as for inspections) of
// someone else those of its keeper come instead, since only they can be
// fed there; a viewer gets none.
func (s *server) listFeedTypes(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := apiaryScope(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.FeedTypes(r.Context(), s.actor(r, sess), apiary)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]feedTypeJSON, 0, len(list))
	for _, t := range list {
		out = append(out, feedTypeOut(t))
	}
	writeJSON(w, http.StatusOK, out)
}

// createFeedType is POST /api/users/feed-types.
func (s *server) createFeedType(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in feedTypeInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var t store.UserFeedType
	if err := in.apply(&t, true); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.Store.CreateFeedType(r.Context(), s.actor(r, sess), t)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, feedTypeOut(t))
}

// updateFeedType is PUT /api/users/feed-types/{id}: the fields given
// change. Feedings keep what they copied.
func (s *server) updateFeedType(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in feedTypeInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.Store.UpdateFeedType(r.Context(), s.actor(r, sess), r.PathValue("id"), func(t *store.UserFeedType) error {
		return in.apply(t, false)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, feedTypeOut(t))
}

// deleteFeedType is DELETE /api/users/feed-types/{id}: 204 as in
// Stockkarte. Feedings lose the link and keep the copy.
func (s *server) deleteFeedType(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteFeedType(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
