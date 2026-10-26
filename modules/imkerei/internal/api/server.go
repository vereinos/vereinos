// Package api is the HTTP surface of the module: the placeholder page, the
// sign-in routes, the REST API under /api in the shapes of Stockkarte and
// the endpoints /vos/* for the core.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/session"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/ui"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/vosauth"
)

// The rights of the module (provides.rights in module.json).
const (
	RightRead  = "imkerei.staende.lesen"
	RightWrite = "imkerei.staende.schreiben"
)

// MaxBody bounds the body of a request to /api.
const MaxBody = 64 << 10

// Store is what the handlers need from the database (*store.Store).
type Store interface {
	Ping(ctx context.Context) error
	Role(ctx context.Context, actor store.Actor, id string) (store.Role, error)
	Apiaries(ctx context.Context, actor store.Actor) ([]store.Apiary, error)
	Apiary(ctx context.Context, actor store.Actor, id string) (store.Apiary, error)
	CreateApiary(ctx context.Context, actor store.Actor, a store.Apiary) (store.Apiary, error)
	UpdateApiary(ctx context.Context, actor store.Actor, id string, change func(*store.Apiary) error) (store.Apiary, error)
	DeleteApiary(ctx context.Context, actor store.Actor, id string) (store.Apiary, error)
	Hives(ctx context.Context, actor store.Actor, f store.HiveFilter) ([]store.Hive, error)
	Hive(ctx context.Context, actor store.Actor, id string) (store.Hive, error)
	CreateHive(ctx context.Context, actor store.Actor, h store.Hive) (store.Hive, error)
	UpdateHive(ctx context.Context, actor store.Actor, id string, change func(*store.Hive) error) (store.Hive, error)
	DeleteHive(ctx context.Context, actor store.Actor, id string) error
	ReplaceBoxes(ctx context.Context, actor store.Actor, id string, boxes []store.Box) (store.Hive, error)
	Inspections(ctx context.Context, actor store.Actor, f store.InspectionFilter) ([]store.Inspection, error)
	Inspection(ctx context.Context, actor store.Actor, id string) (store.Inspection, error)
	CreateInspection(ctx context.Context, actor store.Actor, in store.Inspection) (store.Inspection, error)
	UpdateInspection(ctx context.Context, actor store.Actor, id string, change func(*store.Inspection) error) (store.Inspection, error)
	DeleteInspection(ctx context.Context, actor store.Actor, id string, revertFrames bool) error
	Actions(ctx context.Context, actor store.Actor, f store.ActionFilter) ([]store.Action, error)
	CreateAction(ctx context.Context, actor store.Actor, a store.Action) (store.Action, error)
	UpdateAction(ctx context.Context, actor store.Actor, id string, change func(*store.Action) error) (store.Action, error)
	DeleteAction(ctx context.Context, actor store.Actor, id string) error
	Members(ctx context.Context, actor store.Actor, id string) ([]store.Member, error)
	AddMember(ctx context.Context, actor store.Actor, id, sub string, role store.Role) (store.Member, error)
	UpdateMember(ctx context.Context, actor store.Actor, id, memberID string, role store.Role) (store.Member, error)
	RemoveMember(ctx context.Context, actor store.Actor, id, memberID string) error
	LeaveApiary(ctx context.Context, sub, id string) error
	Export(ctx context.Context, sub string) (store.Export, error)
	Erase(ctx context.Context, sub string) error
}

// Config wires the handler.
type Config struct {
	Store Store
	// Sessions is nil when sign-in is not configured; /login and /api/*
	// then answer 503.
	Sessions *session.Manager
	// Directory is the member directory of the core; nil when sign-in is
	// not configured, and then shares never count.
	Directory *directory.Client
	// Calls guards /vos/*.
	Calls    vosauth.CallGuard
	ModuleID string
	Version  string
	// Logger gets one line per request: method, route pattern, status and
	// duration, nothing else.
	Logger *slog.Logger
}

type server struct {
	Config
	log *slog.Logger
}

// New returns the handler of the module.
func New(cfg Config) http.Handler {
	s := &server{Config: cfg, log: cfg.Logger}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /login", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Login }))
	mux.HandleFunc("GET /callback", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Callback }))
	mux.HandleFunc("POST /logout", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Logout }))

	mux.HandleFunc("/api/", s.api(func(w http.ResponseWriter, r *http.Request, _ *session.Session) {
		writeError(w, http.StatusNotFound, "Cannot "+r.Method+" route")
	}))
	mux.HandleFunc("GET /api/me", s.api(s.me))
	mux.HandleFunc("GET /api/apiaries", s.api(s.listApiaries))
	mux.HandleFunc("POST /api/apiaries", s.api(s.createApiary))
	mux.HandleFunc("GET /api/apiaries/{id}", s.api(s.getApiary))
	mux.HandleFunc("PATCH /api/apiaries/{id}", s.api(s.updateApiary))
	mux.HandleFunc("DELETE /api/apiaries/{id}", s.api(s.deleteApiary))
	mux.HandleFunc("GET /api/hives", s.api(s.listHives))
	mux.HandleFunc("POST /api/hives", s.api(s.createHive))
	mux.HandleFunc("GET /api/hives/{id}", s.api(s.getHive))
	mux.HandleFunc("PATCH /api/hives/{id}", s.api(s.updateHive))
	mux.HandleFunc("DELETE /api/hives/{id}", s.api(s.archiveHive))
	mux.HandleFunc("DELETE /api/hives/{id}/permanent", s.api(s.deleteHive))
	mux.HandleFunc("PUT /api/hives/{id}/boxes", s.api(s.replaceBoxes))
	mux.HandleFunc("GET /api/frame-sizes", s.api(s.listFrameSizes))
	mux.HandleFunc("GET /api/inspections", s.api(s.listInspections))
	mux.HandleFunc("POST /api/inspections", s.api(s.createInspection))
	mux.HandleFunc("GET /api/inspections/{id}", s.api(s.getInspection))
	mux.HandleFunc("PATCH /api/inspections/{id}", s.api(s.updateInspection))
	mux.HandleFunc("DELETE /api/inspections/{id}", s.api(s.deleteInspection))
	mux.HandleFunc("GET /api/inspections/status/overdue", s.api(s.dueInspections(store.DueOverdue)))
	mux.HandleFunc("GET /api/inspections/status/due-today", s.api(s.dueInspections(store.DueToday)))
	mux.HandleFunc("GET /api/actions", s.api(s.listActions))
	mux.HandleFunc("POST /api/actions", s.api(s.createAction))
	mux.HandleFunc("PUT /api/actions/{id}", s.api(s.updateAction))
	mux.HandleFunc("DELETE /api/actions/{id}", s.api(s.deleteAction))
	mux.HandleFunc("GET /api/apiaries/{id}/members", s.api(s.listMembers))
	mux.HandleFunc("POST /api/apiaries/{id}/members", s.api(s.addMember))
	mux.HandleFunc("PATCH /api/apiaries/{id}/members/{memberId}", s.api(s.updateMember))
	mux.HandleFunc("DELETE /api/apiaries/{id}/members/{memberId}", s.api(s.removeMember))
	// Leaving only takes access away; the read right is enough.
	mux.HandleFunc("DELETE /api/apiaries/{id}/members/me", s.apiRight(RightRead, s.leaveApiary))
	// The choice of helpers is for those who may share apiaries.
	mux.HandleFunc("GET /api/directory", s.apiRight(RightWrite, s.listDirectory))

	// The token is checked before any routing below /vos/, so wrong
	// methods and unknown paths get the same 401 as everything else.
	vos := http.NewServeMux()
	vos.HandleFunc("GET /vos/health", s.health)
	vos.HandleFunc("GET /vos/export", s.export)
	vos.HandleFunc("POST /vos/erase", s.erase)
	vos.HandleFunc("GET /vos/records", s.records)
	vos.HandleFunc("/vos/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Not Found")
	})
	mux.Handle("/vos/", s.Calls.Wrap(vos))
	return s.logged(mux)
}

// statusWriter remembers the status of the answer for the log.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// logged sets the common headers and logs method, route pattern (never
// the path: it holds IDs, and the query of /vos/* a subject), status and
// duration.
func (s *server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/vos/") {
			h.Set("Cache-Control", "no-store")
		}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		route := r.Pattern
		if _, p, ok := strings.Cut(route, " "); ok {
			route = p
		}
		if route == "" {
			route = "(none)"
		}
		s.log.InfoContext(r.Context(), "request", "method", r.Method, "route", route, "status", sw.status,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

// home is the placeholder page until the surface comes.
func (s *server) home(w http.ResponseWriter, r *http.Request) {
	if s.Sessions == nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	sess, ok := s.Sessions.Lookup(r)
	if !ok {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	ui.Render(w, r, http.StatusOK, ui.PageHome, sess.Name, "")
}

// signIn routes to a handler of the session manager, or answers 503 when
// sign-in is not configured.
func (s *server) signIn(h func(*session.Manager) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Sessions == nil {
			ui.Render(w, r, http.StatusServiceUnavailable, ui.PageNotConfigured, "", codeNotConfigured)
			return
		}
		h(s.Sessions)(w, r)
	}
}

const codeNotConfigured = "sign_in_not_configured"

// api wraps a handler of /api: sign-in configured (503), session (401),
// Origin of writing requests (403, CSRF), right for the method (403),
// JSON body for POST, PATCH and PUT (415) at most MaxBody long.
func (s *server) api(h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
	return s.apiRight("", h)
}

// apiRight is api with the right given instead of taken from the method;
// "" takes it from the method.
func (s *server) apiRight(need string, h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Sessions == nil {
			writeError(w, http.StatusServiceUnavailable, codeNotConfigured)
			return
		}
		sess, ok := s.Sessions.Lookup(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		right := RightRead
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			right = RightWrite
			if !s.Sessions.SameOrigin(r) {
				writeError(w, http.StatusForbidden, "Cross-origin request")
				return
			}
		}
		if need != "" {
			right = need
		}
		if !sess.Has(right) {
			writeError(w, http.StatusForbidden, "Forbidden resource")
			return
		}
		if r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodPut {
			if !isJSON(r) {
				writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
		}
		h(w, r, sess)
	}
}

// actor is the session as the store sees it: shares count only while the
// member directory is fresh (fail closed).
func (s *server) actor(r *http.Request, sess *session.Session) store.Actor {
	_, fresh := s.Directory.Current(r.Context())
	return store.Actor{Sub: sess.Sub, Shares: fresh}
}
