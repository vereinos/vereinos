package syshealth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// HealthPath is the API of the state; it needs core.system.read.
const HealthPath = "/api/v1/system/health"

// Prefix is where the handler is mounted.
const Prefix = "/api/v1/system"

type checkJSON struct {
	ID     string            `json:"id"`
	Level  Level             `json:"level"`
	Code   string            `json:"code"`
	Since  time.Time         `json:"since"`
	Detail map[string]string `json:"detail"`
}

type eventJSON struct {
	At   time.Time `json:"at"`
	Area string    `json:"area"`
	Code string    `json:"code"`
}

// ReportJSON is the answer of GET HealthPath (docs/systemzustand.md).
type ReportJSON struct {
	Status    Level       `json:"status"`
	CheckedAt time.Time   `json:"checked_at"`
	Checks    []checkJSON `json:"checks"`
	Events    []eventJSON `json:"events"`
}

// Encode returns r as the API shows it.
func Encode(r Report) ReportJSON {
	out := ReportJSON{Status: r.Status, CheckedAt: r.CheckedAt, Checks: []checkJSON{}, Events: []eventJSON{}}
	for _, c := range r.Checks {
		d := c.Detail
		if d == nil {
			d = map[string]string{}
		}
		out.Checks = append(out.Checks, checkJSON{ID: c.ID, Level: c.Level, Code: c.Code, Since: c.Since, Detail: d})
	}
	for _, e := range r.Events {
		out.Events = append(out.Events, eventJSON(e))
	}
	return out
}

// NewHandler serves GET HealthPath for core.system.read; ?refresh=1
// checks again, at most once a minute.
func NewHandler(s *Service, authz access.Authorizer) (http.Handler, error) {
	if s == nil || authz == nil {
		return nil, errors.New("syshealth: handler needs the service and an authorizer")
	}
	mux := routes.NewMux()
	mux.HandleFunc("GET "+HealthPath, func(w http.ResponseWriter, r *http.Request) {
		_, err := authz.Authorize(r, access.SystemRead)
		switch {
		case errors.Is(err, access.ErrUnauthenticated):
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
			return
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "syshealth: authorization failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
			return
		}
		var rep Report
		if r.URL.Query().Get("refresh") == "1" {
			rep = s.Refresh(r.Context())
		} else {
			rep = s.Report(r.Context())
		}
		writeJSON(w, http.StatusOK, Encode(rep))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	}), nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
