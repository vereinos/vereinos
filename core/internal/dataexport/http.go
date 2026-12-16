package dataexport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the API.
const (
	Prefix         = "/api/v1/data-export"
	membersPrefix  = Prefix + "/members/{id}"
	accountsPrefix = Prefix + "/accounts/{id}"
)

// Manage is the right of the endpoints for members and accounts.
const Manage = access.PrivacyManage

// Handler answers the own report under Prefix, the report of a member
// under Prefix/members/{id} and that of any account, guests and locked
// ones included, under Prefix/accounts/{id}. The latter two need Manage;
// starting and downloading them also need a freshly confirmed session.
// An account of a member is the same person under both paths and shares
// its job. Only who started a job sees and downloads it. No answer is
// cached.
type Handler struct {
	m     *Manager
	id    access.Identifier
	authz access.Authorizer
	log   *slog.Logger
	mux   *routes.Mux
}

// NewHandler builds the API on m.
func NewHandler(m *Manager, id access.Identifier, authz access.Authorizer) (*Handler, error) {
	if m == nil || id == nil || authz == nil {
		return nil, errors.New("dataexport: manager, identifier and authorizer are required")
	}
	h := &Handler{m: m, id: id, authz: authz, log: m.log, mux: routes.NewMux()}
	h.mux.HandleFunc("POST "+Prefix, h.self(h.start))
	h.mux.HandleFunc("GET "+Prefix, h.self(h.status))
	h.mux.HandleFunc("DELETE "+Prefix, h.self(h.delete))
	h.mux.HandleFunc("GET "+Prefix+"/download", h.self(h.download))
	// The own report needs no fresh session: an account without a second
	// factor is never fresh and would lose its right of access.
	for _, a := range []struct {
		prefix string
		of     func(ctx context.Context, id string) (Person, error)
	}{
		{membersPrefix, h.m.opts.Directory.OfMember},
		{accountsPrefix, h.m.opts.Directory.OfAccount},
	} {
		h.mux.HandleFunc("POST "+a.prefix, h.other(a.of, true, h.start))
		h.mux.HandleFunc("GET "+a.prefix, h.other(a.of, false, h.status))
		h.mux.HandleFunc("DELETE "+a.prefix, h.other(a.of, false, h.delete))
		h.mux.HandleFunc("GET "+a.prefix+"/download", h.other(a.of, true, h.download))
		h.mux.HandleFunc("GET "+a.prefix+"/download/check", h.other(a.of, true, h.check))
	}
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type action func(w http.ResponseWriter, r *http.Request, requester string, p Person)

// self runs next for the person of the signed-in account.
func (h *Handler) self(next action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pr, err := h.id.Identify(r)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		p, err := h.m.opts.Directory.OfAccount(r.Context(), pr.ID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		next(w, r, pr.ID, p)
	}
}

// other runs next for the person "of" returns for {id}, with Manage and, if
// fresh, only in a freshly confirmed session (403 reauth_required).
func (h *Handler) other(of func(ctx context.Context, id string) (Person, error), fresh bool, next action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pr, err := h.authz.Authorize(r, Manage)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if fresh && !pr.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required")
			return
		}
		p, err := of(r.Context(), r.PathValue("id"))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		next(w, r, pr.ID, p)
	}
}

type partJSON struct {
	Part   string `json:"part"`
	Module string `json:"module,omitempty"`
	// SubjectKind is "member" for the part of a module about the member.
	SubjectKind string `json:"subject_kind,omitempty"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
}

type statusJSON struct {
	Status     string     `json:"status"`
	Done       int        `json:"done"`
	Total      int        `json:"total"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	NoAccount  bool       `json:"no_account"`
	Parts      []partJSON `json:"parts"`
}

func toJSON(st Status) statusJSON {
	out := statusJSON{Status: st.Status, Done: st.Done, Total: st.Total, CreatedAt: st.CreatedAt, NoAccount: st.NoAccount, Parts: []partJSON{}}
	if !st.FinishedAt.IsZero() {
		out.FinishedAt = &st.FinishedAt
	}
	if !st.ExpiresAt.IsZero() {
		out.ExpiresAt = &st.ExpiresAt
	}
	for _, p := range st.Parts {
		pj := partJSON{Part: "core", Status: p.Status, Error: p.Error}
		if p.Module != "" {
			pj.Part, pj.Module, pj.SubjectKind = "module", p.Module, p.SubjectKind
		}
		out.Parts = append(out.Parts, pj)
	}
	return out
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request, requester string, p Person) {
	st, err := h.m.Start(r.Context(), requester, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, toJSON(st))
}

// status answers 200 with null while there is no job of the requester: no
// report is a normal state, and browsers log every 4xx as a console error.
func (h *Handler) status(w http.ResponseWriter, r *http.Request, requester string, p Person) {
	st, err := h.m.Get(r.Context(), requester, p)
	if errors.Is(err, ErrNotFound) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(st))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request, requester string, p Person) {
	if err := h.m.Delete(r.Context(), requester, p); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// check answers 204 when the report can be downloaded: the page asks first,
// so the confirmation dialog can come up before the browser downloads.
func (h *Handler) check(w http.ResponseWriter, r *http.Request, requester string, p Person) {
	st, err := h.m.Get(r.Context(), requester, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if st.Status != StatusReady {
		h.fail(w, r, ErrNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request, requester string, p Person) {
	f, st, err := h.m.Open(r.Context(), requester, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		h.fail(w, r, err)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", "application/zip")
	hd.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	hd.Set("Content-Disposition", `attachment; filename="auskunft-`+st.FinishedAt.Format("2006-01-02")+`.zip"`)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, f); err != nil {
		h.log.WarnContext(r.Context(), "dataexport: download incomplete", "err", err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, "exists")
	case errors.Is(err, ErrFull):
		writeError(w, http.StatusServiceUnavailable, "storage_full")
	case errors.Is(err, ErrRateLimited):
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter(err)))
		writeError(w, http.StatusTooManyRequests, "rate_limited")
	default:
		h.log.ErrorContext(r.Context(), "dataexport: request failed", "method", r.Method, "path", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

// retryAfter is the delay of a rate limit in whole seconds, at least 1.
func retryAfter(err error) int {
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		return 1
	}
	return max(1, int((rl.RetryAfter+time.Second-1)/time.Second))
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
