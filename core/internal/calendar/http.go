package calendar

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the session API and of the feed.
const (
	Prefix    = "/api/v1/calendar"
	FeedPath  = Prefix + "/feed"
	ICSPrefix = Prefix + "/ics"
	// PagePath is the page of the web UI.
	PagePath = "/kalender"
)

// maxBody is the size limit of a request body.
const maxBody = 16 << 10

// Handler answers the session API (the own events, the feed link, the
// club events for access.CalendarManage) and the feed itself, which has
// no session: the token is the key. No answer is cached and none carries
// CORS headers; writes come only from the own origin (the Identifier
// checks it).
type Handler struct {
	s      *Service
	id     access.Identifier
	log    *slog.Logger
	mux    *routes.Mux
	tokens *limiter
	addrs  *limiter
}

// NewHandler builds the session API and the feed on s.
func NewHandler(s *Service, id access.Identifier) (*Handler, error) {
	if s == nil || id == nil {
		return nil, errors.New("calendar: service and identifier are required")
	}
	h := &Handler{s: s, id: id, log: s.log, mux: routes.NewMux(),
		tokens: newLimiter(tokenRatePerMin, s.now), addrs: newLimiter(addrRatePerMin, s.now)}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("GET "+FeedPath, h.feed)
	h.mux.HandleFunc("POST "+FeedPath, h.newFeed)
	h.mux.HandleFunc("DELETE "+FeedPath, h.deleteFeed)
	h.mux.HandleFunc("GET "+ICSPrefix+"/{token}", h.ics)
	h.mux.HandleFunc("POST "+EventsPrefix, h.createEvent)
	h.mux.HandleFunc("GET "+EventsPrefix+"/{id}", h.getEvent)
	h.mux.HandleFunc("PUT "+EventsPrefix+"/{id}", h.putEvent)
	h.mux.HandleFunc("DELETE "+EventsPrefix+"/{id}", h.deleteEvent)
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type eventJSON struct {
	ID        string            `json:"id"`
	Source    string            `json:"source"`
	Title     map[string]string `json:"title"`
	Text      map[string]string `json:"text,omitempty"`
	Location  string            `json:"location,omitempty"`
	URL       string            `json:"url,omitempty"`
	AllDay    bool              `json:"allDay"`
	Start     *time.Time        `json:"start,omitempty"`
	End       *time.Time        `json:"end,omitempty"`
	StartDate string            `json:"startDate,omitempty"`
	EndDate   string            `json:"endDate,omitempty"`
	// To only in GET EventsPrefix/{id}.
	To *toJSON `json:"to,omitempty"`
	// Editable marks an event of CoreSource for an account with
	// access.CalendarManage.
	Editable bool `json:"editable,omitempty"`
}

type sourceJSON struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
}

type listJSON struct {
	Events  []eventJSON  `json:"events"`
	Sources []sourceJSON `json:"sources"`
	More    bool         `json:"more"`
	TZ      string       `json:"tz"`
}

// list answers GET Prefix?from=&to=&source=&tz=: the days [from, to) in tz.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	loc := h.s.Location(q.Get("tz"))
	today := h.s.now().In(loc)
	fields := map[string]string{}
	from := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if v := q.Get("from"); v != "" {
		if from, err = time.Parse(dateLayout, v); err != nil {
			fields["from"] = "invalid"
		}
	}
	to := from.AddDate(0, 0, 7)
	if v := q.Get("to"); v != "" {
		if to, err = time.Parse(dateLayout, v); err != nil {
			fields["to"] = "invalid"
		}
	}
	if len(fields) == 0 {
		switch {
		case !to.After(from):
			fields["to"] = "before_from"
		case to.Sub(from) > MaxRangeDays*24*time.Hour:
			fields["to"] = "too_long"
		}
	}
	source := q.Get("source")
	if source != "" && !manifest.ValidID(source) {
		fields["source"] = "invalid"
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	events, more, sources, err := h.s.Events(r.Context(), p.ID, from, to, loc, source)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := listJSON{Events: make([]eventJSON, 0, len(events)), Sources: make([]sourceJSON, 0, len(sources)), More: more, TZ: loc.String()}
	manage, personal := false, false
	if slices.ContainsFunc(events, func(e Event) bool { return e.Source == CoreSource }) {
		if manage, err = h.s.rights.HasRight(r.Context(), p.ID, access.CalendarManage); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	// An event for one account can be changed only with AccountsRead as
	// well (personal); ask once, and only if the list holds one.
	if manage && slices.ContainsFunc(events, func(e Event) bool { return e.Source == CoreSource && e.To.AccountID != "" }) {
		if personal, err = h.personal(r, p); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	for _, e := range events {
		ej := toEventJSON(e)
		ej.Editable = manage && e.Source == CoreSource && (e.To.AccountID == "" || personal)
		out.Events = append(out.Events, ej)
	}
	for _, s := range sources {
		out.Sources = append(out.Sources, sourceJSON{ID: s.ID, Name: s.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

type feedJSON struct {
	Active    bool       `json:"active"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
	// URL only in the answer of POST: it cannot be shown again.
	URL string `json:"url,omitempty"`
}

func toFeedJSON(f Feed, url string) feedJSON {
	out := feedJSON{Active: f.Active, URL: url}
	if f.Active {
		t := f.CreatedAt
		out.CreatedAt = &t
	}
	return out
}

func (h *Handler) feed(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f, err := h.s.FeedStatus(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toFeedJSON(f, ""))
}

// newFeed answers POST FeedPath. A link reads the events for as long as it
// lives, even after signing out, so making one needs a freshly confirmed
// session (403 reauth_required, as roles for RolesWrite).
func (h *Handler) newFeed(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !p.Fresh {
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	}
	url, f, err := h.s.NewFeed(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toFeedJSON(f, url))
}

func (h *Handler) deleteFeed(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.s.DeleteFeed(r.Context(), p.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ics answers GET ICSPrefix/{token}. Unknown, revoked and malformed tokens
// and those of locked or deleted accounts get the same 404. The token
// never reaches a log: only the bucket of a known token, by hash, lives
// in memory.
func (h *Handler) ics(w http.ResponseWriter, r *http.Request) {
	if ok, wait := h.addrs.allow(addrKey(clientaddr.From(r))); !ok {
		h.tooMany(w, r, wait, "address")
		return
	}
	token := r.PathValue("token")
	hash := sha256.Sum256([]byte(token))
	accountID, err := "", ErrNotFound
	if len(token) == tokenLen {
		accountID, err = h.s.feedAccount(r.Context(), hash)
	}
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Only known tokens get a bucket: every guess is a new hash, so buckets
	// for unknown ones would not slow guessing (the address limit does),
	// but random tokens could fill the limiter and lock out every feed.
	if ok, wait := h.tokens.allow(hex.EncodeToString(hash[:])); !ok {
		h.tooMany(w, r, wait, "token")
		return
	}
	events, err := h.s.feedEvents(r.Context(), accountID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	lang := "de"
	if r.URL.Query().Get("lang") == "en" {
		lang = "en"
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(h.s.writeICS(events, lang))
}

func (h *Handler) tooMany(w http.ResponseWriter, r *http.Request, wait time.Duration, by string) {
	h.log.WarnContext(r.Context(), "calendar: feed rate limited", "by", by)
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
	writeError(w, http.StatusTooManyRequests, "too_many_requests", nil)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, access.ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	// The pattern, not the path: the path of the feed holds the token.
	h.log.ErrorContext(r.Context(), "calendar: request failed", "method", r.Method, "path", r.Pattern, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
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
