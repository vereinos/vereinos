// Package desk serves the desk, the start page of the web UI
// (docs/schreibtisch.md): GET /api/v1/desk collects the entries of the
// sections open assistants, today, new and tiles from registered sources,
// and PUT /api/v1/desk/tiles stores which tiles an account hides and in
// which order it sees them.
//
// Sources work like the counters of the top bar (package topbar): all of
// them run at once, each within SourceTimeout, and a source that fails,
// panics or is too late is named in "unavailable" while the others answer
// as usual. Every source checks the rights of the account itself; the
// handler only passes entries on, after checking them, and stores none.
package desk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Prefix is where the handler is mounted.
const Prefix = "/api/v1/desk"

// TilesPath is where an account stores its tiles.
const TilesPath = Prefix + "/tiles"

// SourceTimeout is how long one source may take before its answer is
// dropped and its key named in "unavailable".
const SourceTimeout = 500 * time.Millisecond

// MaxItemsPerSource is how many valid entries of one source the answer
// keeps; further ones are dropped.
const MaxItemsPerSource = 20

type Section string

const (
	SectionToday   Section = "today"   // appointments and tasks due today
	SectionNew     Section = "new"     // notifications, inbox
	SectionTiles   Section = "tiles"   // data of a tile; Item.ID is the tile ID
	SectionWizards Section = "wizards" // open assistants
)

// sections is the order of the sections in "active".
var sections = []Section{SectionToday, SectionNew, SectionTiles, SectionWizards}

// Text is either an i18n key of the web app (desk.text.<Key>, only for
// sources whose key starts with "core.") or texts by language ("de", "en", …).
type Text struct {
	Key    string            `json:"key,omitempty"`
	ByLang map[string]string `json:"byLang,omitempty"`
}

type Item struct {
	ID    string     `json:"id"`              // unique within the source, ^[a-z0-9][a-z0-9.-]{0,63}$
	Title Text       `json:"title"`           // at most 120 characters per language
	Text  *Text      `json:"text,omitempty"`  // at most 300 characters per language
	URL   string     `json:"url"`             // core path "/…" (not "//") or absolute http(s) URL
	At    *time.Time `json:"at,omitempty"`    // start or due time (today), arrival (new)
	Count *int       `json:"count,omitempty"` // number on a tile or badge, >= 0
	Step  *Progress  `json:"step,omitempty"`  // wizards only
	// Kind and Rows are for tiles only: how the UI draws the tile data.
	Kind TileKind `json:"kind,omitempty"`
	Rows []Row    `json:"rows,omitempty"` // kind list, 1 to MaxRows
}

// TileKind is how the UI draws the data of a tile.
type TileKind string

const (
	KindCount TileKind = "count" // Count with Title as its label
	KindList  TileKind = "list"  // Rows below the module name
	KindEvent TileKind = "event" // the next appointment: Title at At
)

// Row is one line of a list tile; URL is optional.
type Row struct {
	Title Text   `json:"title"`
	URL   string `json:"url,omitempty"`
}

type Progress struct{ Done, Total int }

type Request struct {
	AccountID string
	Now       time.Time
	Location  *time.Location // from ?tz=, UTC if missing or unknown
}

// Source fills one section. Items must honour ctx and return only what
// the account may see; after SourceTimeout the answer is dropped.
type Source interface {
	Key() string // "core.<name>" or a module ID, unique
	Section() Section
	Items(ctx context.Context, req Request) ([]Item, error)
}

// keyPattern: "core.<name>" or a module ID (manifest.idPattern).
var keyPattern = regexp.MustCompile(`^(core\.[a-z][a-z0-9-]{0,31}|[a-z][a-z0-9-]{1,31})$`)

// Options configures NewHandler.
type Options struct {
	Identifier access.Identifier
	Store      *store.Store
	Logger     *slog.Logger
	// SourceTimeout replaces the package default; tests shorten it.
	SourceTimeout time.Duration
	// Now replaces time.Now; tests fix it.
	Now func() time.Time
}

// Handler answers the desk API. Register sources before serving.
type Handler struct {
	id      access.Identifier
	st      *store.Store
	log     *slog.Logger
	timeout time.Duration
	now     func() time.Time
	mux     *routes.Mux

	mu      sync.RWMutex
	sources []registered
}

// registered keeps what Register checked, so Key and Section are called
// only once.
type registered struct {
	key     string
	section Section
	s       Source
}

// NewHandler builds the handler.
func NewHandler(opts Options) (*Handler, error) {
	if opts.Identifier == nil || opts.Store == nil {
		return nil, errors.New("desk: identifier and store are required")
	}
	h := &Handler{id: opts.Identifier, st: opts.Store, log: opts.Logger, timeout: opts.SourceTimeout, now: opts.Now}
	if h.log == nil {
		h.log = slog.Default()
	}
	if h.timeout <= 0 {
		h.timeout = SourceTimeout
	}
	if h.now == nil {
		h.now = time.Now
	}
	h.mux = routes.NewMux()
	h.mux.HandleFunc("GET "+Prefix, h.get)
	h.mux.HandleFunc("PUT "+TilesPath, h.putTiles)
	return h, nil
}

// Register adds a source. A nil source, a key that is neither
// "core.<name>" nor a module ID, a key registered twice or an unknown
// section is a programming error and panics.
func (h *Handler) Register(s Source) {
	if s == nil {
		panic("desk: nil source")
	}
	key, section := s.Key(), s.Section()
	if !keyPattern.MatchString(key) {
		panic(fmt.Sprintf("desk: source key %q is neither core.<name> nor a module ID", key))
	}
	if !slices.Contains(sections, section) {
		panic(fmt.Sprintf("desk: source %q has unknown section %q", key, section))
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if slices.ContainsFunc(h.sources, func(o registered) bool { return o.key == key }) {
		panic(fmt.Sprintf("desk: source key %q registered twice", key))
	}
	h.sources = append(h.sources, registered{key: key, section: section, s: s})
}

// ServeHTTP answers GET Prefix and PUT TilesPath; other methods get 405,
// other paths 404. No answer is cached and none carries CORS headers.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// Response is the answer of GET /api/v1/desk.
type Response struct {
	Sections map[Section][]Entry `json:"sections"`
	// Active are the sections at least one source is registered for.
	Active []Section `json:"active"`
	// Unavailable are the keys of the sources that failed this time.
	Unavailable []string `json:"unavailable"`
	// UnavailableSections are the sections of those sources, so the UI can
	// say in which section something is missing.
	UnavailableSections []Section `json:"unavailableSections"`
	// Tiles are the stored tile settings of the account, in order.
	Tiles []Tile `json:"tiles"`
}

// Entry is an Item as the answer carries it: with the key of its source.
type Entry struct {
	Source string        `json:"source"`
	ID     string        `json:"id"`
	Title  Text          `json:"title"`
	Text   *Text         `json:"text,omitempty"`
	URL    string        `json:"url"`
	At     *time.Time    `json:"at,omitempty"`
	Count  *int          `json:"count,omitempty"`
	Step   *ProgressJSON `json:"step,omitempty"`
	Kind   TileKind      `json:"kind,omitempty"`
	Rows   []Row         `json:"rows,omitempty"`
}

// ProgressJSON is Progress in the answer.
type ProgressJSON struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	tiles, err := h.tiles(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	req := Request{AccountID: p.ID, Now: h.now(), Location: location(r.URL.Query().Get("tz"))}
	resp := h.collect(r.Context(), req)
	resp.Tiles = tiles
	writeJSON(w, http.StatusOK, resp)
}

// tzPattern keeps file paths and other odd values away from
// time.LoadLocation.
var tzPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+){0,2}$`)

// location returns the IANA zone tz, or UTC if it is missing or unknown.
func location(tz string) *time.Location {
	if len(tz) > 64 || !tzPattern.MatchString(tz) || tz == "Local" {
		return time.UTC
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

type result struct {
	src   registered
	items []Item
	ok    bool
}

// collect asks all sources at once, each with the time limit, and does
// not wait for a late one beyond it.
func (h *Handler) collect(ctx context.Context, req Request) Response {
	h.mu.RLock()
	srcs := slices.Clone(h.sources)
	h.mu.RUnlock()
	resp := Response{
		Sections:            map[Section][]Entry{},
		Active:              []Section{},
		Unavailable:         []string{},
		UnavailableSections: []Section{},
	}
	for _, s := range sections {
		resp.Sections[s] = []Entry{}
		if slices.ContainsFunc(srcs, func(r registered) bool { return r.section == s }) {
			resp.Active = append(resp.Active, s)
		}
	}
	if len(srcs) == 0 {
		return resp
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	// Buffered: a late source can still deliver and end.
	results := make(chan result, len(srcs))
	for _, s := range srcs {
		go func() {
			res := result{src: s}
			defer func() {
				if v := recover(); v != nil {
					h.log.Error("desk: source panicked", "source", s.key)
					res.ok = false
				}
				results <- res
			}()
			items, err := s.s.Items(ctx, req)
			if err != nil {
				// The error of a source may quote content, so only the
				// source is logged.
				h.log.Warn("desk: source failed", "source", s.key)
				return
			}
			res.items, res.ok = items, true
		}()
	}
	got := map[string]result{}
wait:
	for range srcs {
		select {
		case res := <-results:
			got[res.src.key] = res
		case <-ctx.Done():
			break wait
		}
	}
	// Registration order, so wizards keep it and the answer is stable.
	for _, s := range srcs {
		res, done := got[s.key]
		if !done {
			h.log.Warn("desk: source too late", "source", s.key)
		}
		if !done || !res.ok {
			resp.Unavailable = append(resp.Unavailable, s.key)
			if !slices.Contains(resp.UnavailableSections, s.section) {
				resp.UnavailableSections = append(resp.UnavailableSections, s.section)
			}
			continue
		}
		resp.Sections[s.section] = append(resp.Sections[s.section], h.valid(s, res.items, req.Location)...)
	}
	sortSections(resp.Sections)
	return resp
}

// sortSections sorts today by At ascending and new by At descending,
// entries without At last; the sort is stable, so equal times keep the
// registration order. Wizards and tiles keep the registration order.
func sortSections(s map[Section][]Entry) {
	byAt := func(desc bool) func(a, b Entry) int {
		return func(a, b Entry) int {
			switch {
			case a.At == nil && b.At == nil:
				return 0
			case a.At == nil:
				return 1
			case b.At == nil:
				return -1
			}
			c := a.At.Compare(*b.At)
			if desc {
				return -c
			}
			return c
		}
	}
	slices.SortStableFunc(s[SectionToday], byAt(false))
	slices.SortStableFunc(s[SectionNew], byAt(true))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, access.ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	h.log.ErrorContext(r.Context(), "desk: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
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
