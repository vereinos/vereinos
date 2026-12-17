// Command beispiel is the smallest module of VereinOS: the mandatory
// endpoints /vos/health, /vos/export, /vos/erase and /vos/records
// (sdk/pflicht-endpunkte.md) over one placeholder kind of data. Copy it
// as the start of a module of your own (README.md).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"vereinos.org/vereinos/sdk/vosauth"
)

// shutdownTimeout bounds the shutdown after SIGTERM; Docker kills after 10 s.
const shutdownTimeout = 8 * time.Second

// addr is where the module listens: the port of ingress in module.json.
const addr = ":8080"

// maxSubjectLen bounds the subject of the query (sdk/pflicht-endpunkte.md).
const maxSubjectLen = 256

// config comes from the environment the supervisor sets.
type config struct {
	// Issuer is iss of every call token: the public address of the core.
	Issuer string
	// ModuleID is aud of every call token: the id of module.json.
	ModuleID string
	// CoreURL is the way back to the core (sdk/kern-erreichen.md); the
	// JWKS of the core is there.
	CoreURL string
	// DataDir holds the data of the module, the volume at /data.
	DataDir string
}

// configFromEnv reads the configuration through getenv (os.Getenv).
func configFromEnv(getenv func(string) string) (config, error) {
	c := config{
		Issuer:   getenv("VOS_OIDC_ISSUER"),
		ModuleID: getenv("VOS_MODULE_ID"),
		CoreURL:  getenv("VOS_CORE_URL"),
		DataDir:  getenv("VOS_DATA_DIR"),
	}
	if c.DataDir == "" {
		c.DataDir = "/data"
	}
	var missing []error
	for name, v := range map[string]string{"VOS_OIDC_ISSUER": c.Issuer, "VOS_MODULE_ID": c.ModuleID, "VOS_CORE_URL": c.CoreURL} {
		if v == "" {
			missing = append(missing, fmt.Errorf("%s is not set", name))
		}
	}
	return c, errors.Join(missing...)
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cfg, err := configFromEnv(os.Getenv)
	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		slog.Error("beispiel stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config) error {
	st, err := openStore(cfg.DataDir)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           newServer(cfg, st, nil, time.Now),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	slog.Info("beispiel listening", "addr", ln.Addr().String())
	select {
	case err = <-served:
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		err = srv.Shutdown(sctx)
		cancel()
		<-served
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// server answers the calls of the core.
type server struct {
	store    *store
	keys     vosauth.Keys
	issuer   string
	moduleID string
	now      func() time.Time
}

// newServer returns the handler of the module. client loads the JWKS of
// the core (nil: one with the time limit of the SDK).
func newServer(cfg config, st *store, client *http.Client, now func() time.Time) http.Handler {
	s := &server{
		store: st,
		keys: vosauth.NewCache(cfg.CoreURL+"/oidc/jwks", client, now, func(err error) {
			slog.Warn("loading the JWKS of the core failed", "err", err)
		}),
		issuer:   cfg.Issuer,
		moduleID: cfg.ModuleID,
		now:      now,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/vos", s.vos)
	mux.HandleFunc("/vos/", s.vos)
	// The template has no surface; everything else is unknown.
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found")
	})
	return mux
}

// vos checks the call token before anything else, then serves the
// endpoint. A refusal is the same for every reason.
func (s *server) vos(w http.ResponseWriter, r *http.Request) {
	if _, err := vosauth.VerifyCall(r, s.keys, s.issuer, s.moduleID, s.now()); err != nil {
		// Only the path: the query holds the subject, and neither the
		// token nor the reason belongs in a log.
		slog.InfoContext(r.Context(), "call token refused", "path", r.URL.Path)
		vosauth.Reject(w)
		return
	}
	method, serve := http.MethodGet, s.health
	switch r.URL.Path {
	case "/vos/health":
	case "/vos/export":
		serve = s.export
	case "/vos/erase":
		method, serve = http.MethodPost, s.erase
	case "/vos/records":
		serve = s.records
	default:
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	serve(w, r)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ready(); err != nil {
		slog.ErrorContext(r.Context(), "health: data directory", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// querySubject returns the one subject of the query; otherwise it answers
// 400 subject_required.
func querySubject(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.URL.Query()["subject"]
	if len(values) != 1 || values[0] == "" || len(values[0]) > maxSubjectLen {
		writeError(w, http.StatusBadRequest, "subject_required")
		return "", false
	}
	return values[0], true
}

// exportData is data of vos-export.v1: an unknown subject gets the same
// form with null.
type exportData struct {
	FirstSeen *string `json:"first_seen"`
}

func (s *server) export(w http.ResponseWriter, r *http.Request) {
	subject, ok := querySubject(w, r)
	if !ok {
		return
	}
	var data exportData
	if day := s.store.FirstSeen(subject); day != "" {
		data.FirstSeen = &day
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string     `json:"contract"`
		Module   string     `json:"module"`
		Data     exportData `json:"data"`
	}{"vos-export.v1", s.moduleID, data})
}

// erase answers the same for every subject, known or not, first time or
// again; nothing is retained.
func (s *server) erase(w http.ResponseWriter, r *http.Request) {
	subject, ok := querySubject(w, r)
	if !ok {
		return
	}
	if err := s.store.Erase(subject); err != nil {
		slog.ErrorContext(r.Context(), "erase failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string   `json:"contract"`
		Module   string   `json:"module"`
		Status   string   `json:"status"`
		Retained []string `json:"retained"`
	}{"vos-erase.v1", s.moduleID, "erased", []string{}})
}

// text is a text in German and English.
type text struct {
	De string `json:"de"`
	En string `json:"en"`
}

// record is one processing of personal data (vos-records.v2).
type record struct {
	ID                    string   `json:"id"`
	Storage               string   `json:"storage"`
	Purpose               text     `json:"purpose"`
	Categories            text     `json:"data_categories"`
	Subjects              text     `json:"data_subjects"`
	LegalBasis            text     `json:"legal_basis"`
	Retention             text     `json:"retention"`
	RetentionDays         *int     `json:"retention_days"`
	Recipients            text     `json:"recipients"`
	RecipientCategories   []string `json:"recipient_categories"`
	ThirdCountryTransfers []any    `json:"third_country_transfers"`
}

// records names every kind of personal data with purpose and retention.
// Adjust the texts to what your module really does.
var records = []record{{
	ID:      "first_seen",
	Storage: "first_seen",
	Purpose: text{
		De: "Beispiel: Tag, an dem das Modul einen Zugang zum ersten Mal gesehen hat.",
		En: "Example: the day the module first saw an account.",
	},
	Categories: text{De: "Pseudonyme Kennung des Zugangs, Datum", En: "Pseudonymous ID of the account, date"},
	Subjects:   text{De: "Zugänge des Vereins, die das Modul nutzen", En: "Accounts of the club that use the module"},
	LegalBasis: text{
		De: "Art. 6 Abs. 1 lit. b DSGVO (Mitgliedschaft nach Satzung)",
		En: "Art. 6(1)(b) GDPR (membership under the statutes)",
	},
	Retention: text{
		De: "Bis der Zugang gelöscht wird; dann ruft der Kern /vos/erase auf.",
		En: "Until the account is deleted; the core then calls /vos/erase.",
	},
	RetentionDays:         nil,
	Recipients:            text{De: "Niemand; die Person selbst über die Auskunft", En: "Nobody; the person through the data access request"},
	RecipientCategories:   []string{},
	ThirdCountryTransfers: []any{},
}}

func (s *server) records(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Contract string   `json:"contract"`
		Module   string   `json:"module"`
		TOMs     []text   `json:"toms"`
		Records  []record `json:"records"`
	}{"vos-records.v2", s.moduleID, []text{}, records})
}

// writeError answers with a code of vos-error.v1, never a reason in words.
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("writing an answer failed", "err", err)
	}
}
