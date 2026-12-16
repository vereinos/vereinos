package ropa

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

// Prefix is where the API is mounted.
const Prefix = "/api/v1/privacy/records"

// Manage is the right of the API.
const Manage = access.PrivacyManage

// ActionDownload is the audit action of a download; viewing the register
// writes nothing.
const ActionDownload = "privacy.records_download"

// AuditLog records the downloads.
type AuditLog interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

type handler struct {
	b     *Builder
	authz access.Authorizer
	audit AuditLog
	mux   *routes.Mux
}

// NewHandler serves the register under Prefix: GET Prefix?lang= as JSON
// for the page, GET Prefix/download?format=md|json&lang= as a file. Both
// need Manage; no answer is cached.
func NewHandler(b *Builder, authz access.Authorizer, log AuditLog) (http.Handler, error) {
	if b == nil || authz == nil || log == nil {
		return nil, errors.New("ropa: handler needs a builder, an authorizer and an audit log")
	}
	h := &handler{b: b, authz: authz, audit: log, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.view)
	h.mux.HandleFunc("GET "+Prefix+"/download", h.download)
	return h, nil
}

type principalKey struct{}

func withPrincipal(ctx context.Context, p access.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// principal is the principal the handler authorised.
func principal(ctx context.Context) access.Principal {
	p, _ := ctx.Value(principalKey{}).(access.Principal)
	return p
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, err := h.authz.Authorize(r, Manage)
	switch {
	case err == nil:
		h.mux.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	default:
		h.b.log.ErrorContext(r.Context(), "ropa api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

// lang reads ?lang=, German without one; "" for an unknown language.
func lang(r *http.Request) string {
	l := r.URL.Query().Get("lang")
	if l == "" {
		return Languages[0]
	}
	return Lang(l)
}

// build builds the register; asking the modules may take up to
// TotalTimeout, longer than the write timeout of the server allows for
// the rest of the request, so the deadline moves (best effort).
func (h *handler) build(w http.ResponseWriter, r *http.Request, l string) (Register, bool) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(h.b.total + 15*time.Second))
	reg, err := h.b.Build(r.Context(), l)
	if err != nil {
		if r.Context().Err() != nil {
			return Register{}, false // the client left; nobody reads an answer
		}
		h.b.log.ErrorContext(r.Context(), "ropa api: building the register failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return Register{}, false
	}
	return reg, true
}

func (h *handler) view(w http.ResponseWriter, r *http.Request) {
	l := lang(r)
	if l == "" {
		writeError(w, http.StatusBadRequest, "invalid_lang")
		return
	}
	if reg, ok := h.build(w, r, l); ok {
		writeJSON(w, http.StatusOK, reg)
	}
}

// fileNames are the names of the downloaded file per language, before the
// date.
var fileNames = map[string]string{"de": "verarbeitungsverzeichnis-", "en": "record-of-processing-"}

func (h *handler) download(w http.ResponseWriter, r *http.Request) {
	l := lang(r)
	if l == "" {
		writeError(w, http.StatusBadRequest, "invalid_lang")
		return
	}
	format := r.URL.Query().Get("format")
	if format != "md" && format != "json" {
		writeError(w, http.StatusBadRequest, "invalid_format")
		return
	}
	reg, ok := h.build(w, r, l)
	if !ok {
		return
	}
	var body []byte
	contentType := "text/markdown; charset=utf-8"
	if format == "md" {
		body = Markdown(reg)
	} else {
		var err error
		if body, err = json.MarshalIndent(reg, "", "  "); err != nil {
			h.b.log.ErrorContext(r.Context(), "ropa api: encoding the register failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		contentType = "application/json"
	}
	p := principal(r.Context())
	// Written before the file leaves, like every download of the core.
	if _, err := h.audit.Append(r.Context(), audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: p.ID}, Action: ActionDownload, Details: map[string]string{"format": format}}); err != nil {
		h.b.log.ErrorContext(r.Context(), "ropa api: recording the download failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", contentType)
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	hd.Set("Content-Disposition", `attachment; filename="`+fileNames[l]+reg.GeneratedAt.Format("2006-01-02")+"."+format+`"`)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
