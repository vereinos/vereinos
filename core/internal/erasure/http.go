package erasure

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Prefix is where the protocol API is mounted.
const Prefix = "/api/v1/erasures"

// Manage is the right of the protocol API, the right that sees the hints
// of stuck erasures on the desk.
const Manage = access.AccountsManage

type handler struct {
	s     *Service
	authz access.Authorizer
	mux   *routes.Mux
}

// NewHandler serves the protocol under Prefix: GET lists the open
// erasures and the history, POST Prefix/retry makes the open parts due
// now. Both need Manage; retry needs no fresh session, since it erases
// nothing new. No answer holds a subject, and none is cached.
func NewHandler(s *Service, authz access.Authorizer) (http.Handler, error) {
	if s == nil || authz == nil {
		return nil, errors.New("erasure: handler needs a service and an authorizer")
	}
	h := &handler{s: s, authz: authz, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("POST "+Prefix+"/retry", h.retry)
	return h, nil
}

type principalKey struct{}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, err := h.authz.Authorize(r, Manage)
	switch {
	case err == nil:
		h.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	default:
		h.s.logger.ErrorContext(r.Context(), "erasure api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

type partJSON struct {
	Part          string    `json:"part"`
	State         string    `json:"state"`
	Attempts      int       `json:"attempts"`
	LastError     *string   `json:"last_error"`
	NextAttemptAt time.Time `json:"next_attempt_at"`
}

type openJSON struct {
	ID         string     `json:"id"`
	TargetType string     `json:"target_type"`
	TargetID   string     `json:"target_id"`
	Reason     string     `json:"reason"`
	CreatedAt  time.Time  `json:"created_at"`
	Parts      []partJSON `json:"parts"`
}

type targetJSON struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type historyJSON struct {
	Seq     int64             `json:"seq"`
	Action  string            `json:"action"`
	At      time.Time         `json:"at"`
	Target  *targetJSON       `json:"target"`
	Details map[string]string `json:"details"`
}

type listJSON struct {
	Open      []openJSON    `json:"open"`
	OpenTotal int           `json:"open_total"`
	History   []historyJSON `json:"history"`
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var before int64
	limit := DefaultHistoryLimit
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid")
			return
		}
		before = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid")
			return
		}
		limit = min(n, MaxHistoryLimit)
	}
	open, total, err := h.s.OpenErasures(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	recs, err := h.s.History(r.Context(), before, limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := listJSON{Open: make([]openJSON, 0, len(open)), OpenTotal: total, History: make([]historyJSON, 0, len(recs))}
	for _, o := range open {
		oj := openJSON{ID: o.ID, TargetType: o.Target.Type, TargetID: o.Target.ID, Reason: o.Reason, CreatedAt: o.CreatedAt, Parts: make([]partJSON, 0, len(o.Parts))}
		for _, p := range o.Parts {
			pj := partJSON{Part: p.Part, State: p.State, Attempts: p.Attempts, NextAttemptAt: p.NextAttemptAt}
			if p.LastError != "" {
				pj.LastError = &p.LastError
			}
			oj.Parts = append(oj.Parts, pj)
		}
		out.Open = append(out.Open, oj)
	}
	for _, rec := range recs {
		hj := historyJSON{Seq: rec.Seq, Action: rec.Action, At: rec.At, Details: rec.Details}
		if rec.Target.Type != "" {
			hj.Target = &targetJSON{Type: rec.Target.Type, ID: rec.Target.ID}
		}
		if hj.Details == nil {
			hj.Details = map[string]string{}
		}
		out.History = append(out.History, hj)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) retry(w http.ResponseWriter, r *http.Request) {
	p, _ := r.Context().Value(principalKey{}).(access.Principal)
	n, err := h.s.Retry(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID})
	if errors.Is(err, ErrTooSoon) {
		w.Header().Set("Retry-After", strconv.Itoa(int(RetryEvery/time.Second)))
		writeError(w, http.StatusTooManyRequests, "too_soon")
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"parts": n})
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.s.logger.ErrorContext(r.Context(), "erasure api: request failed", "method", r.Method, "err", err)
	writeError(w, http.StatusInternalServerError, "internal")
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
