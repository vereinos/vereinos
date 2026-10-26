package api

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/session"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// Lengths of text fields, in characters.
const (
	maxNameLen     = 200
	maxLocationLen = 500
	maxNotesLen    = 10000
)

// apiaryJSON is apiaryResponseSchema of Stockkarte. Sharing and photos come
// later: role is always OWNER, isShared false, the photo null.
type apiaryJSON struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Location        *string            `json:"location"`
	Latitude        *float64           `json:"latitude"`
	Longitude       *float64           `json:"longitude"`
	Settings        apiarySettingsJSON `json:"settings"`
	HiveCount       int                `json:"hiveCount"`
	FeaturePhotoID  *string            `json:"featurePhotoId"`
	FeaturePhotoURL *string            `json:"featurePhotoUrl"`
	Role            string             `json:"role"`
	IsShared        bool               `json:"isShared"`
}

type apiarySettingsJSON struct {
	InspectionType string `json:"inspectionType"`
}

func apiaryOut(a store.Apiary) apiaryJSON {
	return apiaryJSON{
		ID: a.ID, Name: a.Name, Location: a.Location, Latitude: a.Latitude, Longitude: a.Longitude,
		Settings:  apiarySettingsJSON{InspectionType: a.InspectionType},
		HiveCount: a.HiveCount, Role: "OWNER",
	}
}

// apiaryInput is createApiarySchema (POST) and updateApiarySchema (PATCH).
type apiaryInput struct {
	Name           opt[string]  `json:"name"`
	Location       opt[string]  `json:"location"`
	Latitude       opt[float64] `json:"latitude"`
	Longitude      opt[float64] `json:"longitude"`
	FeaturePhotoID opt[string]  `json:"featurePhotoId"`
	Settings       opt[struct {
		InspectionType *string `json:"inspectionType"`
	}] `json:"settings"`
}

// apply validates in and copies its fields onto a.
func (in apiaryInput) apply(a *store.Apiary) error {
	if in.Name.Set {
		name, err := in.Name.value("name")
		if err != nil {
			return err
		}
		if a.Name, err = text("name", name, maxNameLen, true); err != nil {
			return err
		}
	}
	if in.Location.Set {
		a.Location = nil
		if !in.Location.Null {
			loc, err := text("location", in.Location.V, maxLocationLen, false)
			if err != nil {
				return err
			}
			a.Location = &loc
		}
	}
	if err := coordinate(in.Latitude, "latitude", 90, &a.Latitude); err != nil {
		return err
	}
	if err := coordinate(in.Longitude, "longitude", 180, &a.Longitude); err != nil {
		return err
	}
	if in.FeaturePhotoID.Set && !in.FeaturePhotoID.Null {
		return badRequest("featurePhotoId: photos are not supported yet")
	}
	if in.Settings.Set {
		settings, err := in.Settings.value("settings")
		if err != nil {
			return err
		}
		a.InspectionType = store.InspectionDataDriven
		if t := settings.InspectionType; t != nil {
			if *t != store.InspectionSubjective && *t != store.InspectionDataDriven {
				return badRequest("settings.inspectionType must be subjective or data_driven")
			}
			a.InspectionType = *t
		}
	}
	return nil
}

func coordinate(in opt[float64], field string, limit float64, dst **float64) error {
	if !in.Set {
		return nil
	}
	if in.Null {
		*dst = nil
		return nil
	}
	if math.IsNaN(in.V) || in.V < -limit || in.V > limit {
		return badRequest(field + " is out of range")
	}
	v := in.V
	*dst = &v
	return nil
}

// text trims s and checks its length; required texts must not be empty.
func text(field, s string, limit int, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if required && s == "" {
		return "", badRequest(field + " must not be empty")
	}
	if utf8.RuneCountInString(s) > limit {
		return "", badRequest(field + " is too long")
	}
	return s, nil
}

func (s *server) listApiaries(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	list, err := s.Store.Apiaries(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Apiaries           []apiaryJSON `json:"apiaries"`
		PendingMemberships int          `json:"pendingMemberships"`
	}{Apiaries: make([]apiaryJSON, 0, len(list))}
	for _, a := range list {
		out.Apiaries = append(out.Apiaries, apiaryOut(a))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in apiaryInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Name.Set {
		s.fail(w, r, badRequest("name is required"))
		return
	}
	a := store.Apiary{InspectionType: store.InspectionDataDriven}
	if err := in.apply(&a); err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Store.CreateApiary(r.Context(), sess.Sub, a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, apiaryOut(a))
}

func (s *server) getApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	a, err := s.Store.Apiary(r.Context(), sess.Sub, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiaryOut(a))
}

func (s *server) updateApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in apiaryInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Store.UpdateApiary(r.Context(), sess.Sub, r.PathValue("id"), in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiaryOut(a))
}

func (s *server) deleteApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	a, err := s.Store.DeleteApiary(r.Context(), sess.Sub, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	a.HiveCount = 0
	writeJSON(w, http.StatusOK, apiaryOut(a))
}

func (s *server) me(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rights := sess.Rights
	if rights == nil {
		rights = []string{}
	}
	writeJSON(w, http.StatusOK, struct {
		Name   string   `json:"name"`
		Rights []string `json:"rights"`
	}{sess.Name, rights})
}

// fail answers err: 400 for validation, 404 for rows of others or none,
// 413 for a body too large, 500 (logged) for the rest.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var bad badRequest
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &bad):
		writeError(w, http.StatusBadRequest, string(bad))
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "Not Found")
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "Payload Too Large")
	default:
		s.log.ErrorContext(r.Context(), "request failed", slog.String("route", r.Pattern), slog.Any("err", err))
		writeError(w, http.StatusInternalServerError, "Internal server error")
	}
}
