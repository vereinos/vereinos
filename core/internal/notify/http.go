package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the session API.
const (
	Prefix       = "/api/v1/notifications"
	ReadAllPath  = Prefix + "/read-all"
	SettingsPath = Prefix + "/settings"
)

// maxBody is the size limit of a request body.
const maxBody = 16 << 10

// Handler answers the session API: the own list, marking as read and the
// settings. Every request needs a session; writes come only from the own
// origin (the Identifier checks it). No answer is cached and none carries
// CORS headers.
type Handler struct {
	s   *Service
	id  access.Identifier
	log *slog.Logger
	mux *routes.Mux
}

// NewHandler builds the session API on s.
func NewHandler(s *Service, id access.Identifier) (*Handler, error) {
	if s == nil || id == nil {
		return nil, errors.New("notify: service and identifier are required")
	}
	h := &Handler{s: s, id: id, log: s.log, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("POST "+Prefix+"/{id}/read", h.read)
	h.mux.HandleFunc("POST "+ReadAllPath, h.readAll)
	h.mux.HandleFunc("GET "+SettingsPath, h.settings)
	h.mux.HandleFunc("PUT "+SettingsPath, h.putSettings)
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// itemJSON is a notification in the answer of the list.
type itemJSON struct {
	ID         string            `json:"id"`
	Source     string            `json:"source"`
	SourceName map[string]string `json:"sourceName,omitempty"`
	Kind       string            `json:"kind"`
	Importance Importance        `json:"importance"`
	Title      map[string]string `json:"title"`
	Text       map[string]string `json:"text,omitempty"`
	URL        string            `json:"url,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
	Read       bool              `json:"read"`
}

type listJSON struct {
	Items []itemJSON `json:"items"`
	More  bool       `json:"more"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	fields := map[string]string{}
	limit := DefaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxLimit {
			fields["limit"] = "invalid"
		}
		limit = n
	}
	before := q.Get("before")
	if len(before) > 64 {
		fields["before"] = "invalid"
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	items, more, err := h.s.List(r.Context(), p.ID, before, limit)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"before": "unknown"})
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	names, err := h.s.names(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := listJSON{Items: make([]itemJSON, 0, len(items)), More: more}
	for _, it := range items {
		out.Items = append(out.Items, itemJSON{
			ID: it.ID, Source: it.Source, SourceName: names[it.Source], Kind: it.Kind, Importance: it.Importance,
			Title: it.Title, Text: it.Text, URL: it.URL, CreatedAt: it.CreatedAt, Read: it.Read,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	err = h.s.MarkRead(r.Context(), p.ID, r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) readAll(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.s.MarkAllRead(r.Context(), p.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type kindJSON struct {
	Kind  string            `json:"kind"`
	Name  map[string]string `json:"name,omitempty"`
	Muted bool              `json:"muted"`
}

type sourceJSON struct {
	Source string            `json:"source"`
	Name   map[string]string `json:"name,omitempty"`
	Muted  bool              `json:"muted"`
	Kinds  []kindJSON        `json:"kinds"`
}

type settingsJSON struct {
	Sources []sourceJSON `json:"sources"`
}

func toJSON(ss []SourceSetting) settingsJSON {
	out := settingsJSON{Sources: make([]sourceJSON, 0, len(ss))}
	for _, s := range ss {
		src := sourceJSON{Source: s.Source, Name: s.Name, Muted: s.Muted, Kinds: make([]kindJSON, 0, len(s.Kinds))}
		for _, k := range s.Kinds {
			src.Kinds = append(src.Kinds, kindJSON(k))
		}
		out.Sources = append(out.Sources, src)
	}
	return out
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ss, err := h.s.Settings(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(ss))
}

func (h *Handler) putSettings(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var body struct {
		Sources *[]sourceJSON `json:"sources"`
	}
	if status, code := decodeJSON(w, r, &body); status != 0 {
		if code == "too_large" {
			// As PUT /api/v1/desk/tiles: a field error the form can show.
			writeError(w, http.StatusBadRequest, "invalid", map[string]string{"sources": "too_large"})
			return
		}
		writeError(w, status, code, nil)
		return
	}
	if body.Sources == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"sources": "required"})
		return
	}
	changes := make([]SourceSetting, 0, len(*body.Sources))
	for _, s := range *body.Sources {
		c := SourceSetting{Source: s.Source, Muted: s.Muted}
		for _, k := range s.Kinds {
			c.Kinds = append(c.Kinds, KindSetting{Kind: k.Kind, Muted: k.Muted})
		}
		changes = append(changes, c)
	}
	ss, err := h.s.SetSettings(r.Context(), p.ID, changes)
	if verr := (*ValidationError)(nil); errors.As(err, &verr) {
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(ss))
}

// decodeJSON reads one JSON value of at most maxBody bytes without unknown
// fields into v. It returns 0 on success, else the status and error code:
// 415 for another Content-Type, 413 "too_large", 400 "invalid_body".
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) (int, string) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return http.StatusUnsupportedMediaType, "unsupported_media_type"
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			return http.StatusRequestEntityTooLarge, "too_large"
		}
		return http.StatusBadRequest, "invalid_body"
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return http.StatusBadRequest, "invalid_body"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return http.StatusBadRequest, "invalid_body"
	}
	return 0, ""
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, access.ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	h.log.ErrorContext(r.Context(), "notify: request failed", "method", r.Method, "path", r.Pattern, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}

type errorJSON struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string, fields map[string]string) {
	writeJSON(w, status, errorJSON{Error: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
