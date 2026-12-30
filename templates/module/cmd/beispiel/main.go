// Command beispiel is the smallest module of VereinOS: the mandatory
// endpoints /vos/health, /vos/export, /vos/erase and /vos/records
// (sdk/pflicht-endpunkte.md) over one placeholder kind of data, and a list
// the club can import from a table (loans.go). Copy it as the start of a
// module of your own (README.md).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosconform"
)

// shutdownTimeout bounds the shutdown after SIGTERM; Docker kills after 10 s.
const shutdownTimeout = 8 * time.Second

// callTimeout is how long a call of the core may take
// (sdk/pflicht-endpunkte.md). An import that is not saved by then never is.
const callTimeout = 30 * time.Second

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
	loans, err := openLoans(cfg.DataDir)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           newServer(cfg, st, loans, nil, time.Now),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		// Longer than callTimeout, so an answer at its end still goes out.
		WriteTimeout:   callTimeout + 5*time.Second,
		IdleTimeout:    90 * time.Second,
		MaxHeaderBytes: 16 << 10,
		ErrorLog:       slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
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
	loans    *loanStore
	keys     vosauth.Keys
	issuer   string
	moduleID string
	now      func() time.Time
	timeout  time.Duration // callTimeout
}

// newServer returns the handler of the module. client loads the JWKS of
// the core (nil: one with the time limit of the SDK).
func newServer(cfg config, st *store, loans *loanStore, client *http.Client, now func() time.Time) http.Handler {
	return newModule(cfg, st, loans, client, now).routes()
}

func newModule(cfg config, st *store, loans *loanStore, client *http.Client, now func() time.Time) *server {
	return &server{
		store: st,
		loans: loans,
		keys: vosauth.NewCache(cfg.CoreURL+"/oidc/jwks", client, now, func(err error) {
			slog.Warn("loading the JWKS of the core failed", "err", err)
		}),
		issuer:   cfg.Issuer,
		moduleID: cfg.ModuleID,
		now:      now,
		timeout:  callTimeout,
	}
}

func (s *server) routes() http.Handler {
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
	// From the very start, so the time the body takes counts as well.
	ctx, cancel := context.WithTimeout(r.Context(), s.timeout)
	defer cancel()
	r = r.WithContext(ctx)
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
	case "/vos/import/" + loansKind + "/check":
		method, serve = http.MethodPost, s.importCheck
	case "/vos/import/" + loansKind + "/save":
		method, serve = http.MethodPost, s.importSave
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

// The values of subject_kind: whose pseudonym the subject is.
const (
	kindAccount = "account"
	kindMember  = "member"
)

// querySubjectKind is querySubject for export and erase, with the kind of
// the subject (account if it is not given); otherwise it answers 400.
func querySubjectKind(w http.ResponseWriter, r *http.Request) (subject, kind string, ok bool) {
	if subject, ok = querySubject(w, r); !ok {
		return "", "", false
	}
	kinds, given := r.URL.Query()["subject_kind"]
	switch {
	case !given:
		return subject, kindAccount, true
	case len(kinds) == 1 && (kinds[0] == kindAccount || kinds[0] == kindMember):
		return subject, kinds[0], true
	}
	writeError(w, http.StatusBadRequest, "invalid")
	return "", "", false
}

// exportData is data of vos-export.v1 for an account: an unknown subject
// gets the same form with null.
type exportData struct {
	FirstSeen *string `json:"first_seen"`
}

// memberExportData is data of vos-export.v1 for a member; an unknown one
// has no loans.
type memberExportData struct {
	Loans []memberLoan `json:"loans"`
}

func (s *server) export(w http.ResponseWriter, r *http.Request) {
	subject, kind, ok := querySubjectKind(w, r)
	if !ok {
		return
	}
	var data any
	if kind == kindMember {
		data = memberExportData{Loans: s.loans.Of(subject)}
	} else {
		var account exportData
		if day := s.store.FirstSeen(subject); day != "" {
			account.FirstSeen = &day
		}
		data = account
	}
	writeJSON(w, http.StatusOK, struct {
		Contract    string `json:"contract"`
		Module      string `json:"module"`
		SubjectKind string `json:"subject_kind"`
		Data        any    `json:"data"`
	}{"vos-export.v1", s.moduleID, kind, data})
}

// erase answers the same for every subject, known or not, first time or
// again; nothing is retained.
func (s *server) erase(w http.ResponseWriter, r *http.Request) {
	subject, kind, ok := querySubjectKind(w, r)
	if !ok {
		return
	}
	erase := s.store.Erase
	if kind == kindMember {
		erase = s.loans.EraseMember
	}
	if err := erase(subject); err != nil {
		slog.ErrorContext(r.Context(), "erase failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Contract    string   `json:"contract"`
		Module      string   `json:"module"`
		SubjectKind string   `json:"subject_kind"`
		Status      string   `json:"status"`
		Retained    []string `json:"retained"`
	}{"vos-erase.v1", s.moduleID, kind, "erased", []string{}})
}

// importRequest reads the request of an import; otherwise it answers 400.
// The reason is not logged: only the core sends these calls.
func (s *server) importRequest(w http.ResponseWriter, r *http.Request, save bool) (*vosconform.ImportRequest, bool) {
	// The subject is the importing account; the module does not keep it.
	if _, ok := querySubject(w, r); !ok {
		return nil, false
	}
	// VerifyCall has bounded the body and bound it to the token.
	body, err := io.ReadAll(r.Body)
	var req *vosconform.ImportRequest
	if err == nil {
		req, err = vosconform.ValidateImportRequest(body, loansKind, save)
	}
	if err == nil {
		err = s.loans.list.CheckColumns(req.Columns)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid")
		return nil, false
	}
	return req, true
}

func (s *server) importCheck(w http.ResponseWriter, r *http.Request) {
	req, ok := s.importRequest(w, r, false)
	if !ok {
		return
	}
	answer, err := s.loans.Check(req, s.now())
	if err != nil {
		importFailed(w, r, err)
		return
	}
	answer.Module = s.moduleID
	writeJSON(w, http.StatusOK, answer)
}

func (s *server) importSave(w http.ResponseWriter, r *http.Request) {
	req, ok := s.importRequest(w, r, true)
	if !ok {
		return
	}
	answer, err := s.loans.Save(r.Context(), req, s.now())
	if err != nil {
		importFailed(w, r, err)
		return
	}
	answer.Module = s.moduleID
	writeJSON(w, http.StatusOK, answer)
}

// importFailed answers an import of which nothing was stored. Rows,
// subject and state never reach the log; err holds none of them.
func importFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case r.Context().Err() != nil:
		slog.WarnContext(r.Context(), "import given up, nothing stored", "path", r.URL.Path)
		writeError(w, http.StatusServiceUnavailable, "unavailable")
	default:
		slog.ErrorContext(r.Context(), "import failed", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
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
}, {
	ID:      "loans",
	Storage: "loans",
	Purpose: text{
		De: "Beispiel: festhalten, welches Mitglied einen Gegenstand des Vereins ausgeliehen hat.",
		En: "Example: keep track of which member has borrowed an item of the club.",
	},
	Categories: text{De: "Pseudonym des Mitglieds, Inventarnummer, Gegenstand, Leihtag", En: "Pseudonym of the member, inventory number, item, day of the loan"},
	Subjects:   text{De: "Mitglieder, die etwas ausgeliehen haben", En: "Members who have borrowed something"},
	LegalBasis: text{
		De: "Art. 6 Abs. 1 lit. b DSGVO (Leihe im Rahmen der Mitgliedschaft)",
		En: "Art. 6(1)(b) GDPR (loan as part of the membership)",
	},
	Retention: text{
		De: "Bis das Mitglied gelöscht wird; dann ruft der Kern /vos/erase auf und der ganze Eintrag verschwindet.",
		En: "Until the member is deleted; the core then calls /vos/erase and the whole entry goes.",
	},
	RetentionDays:         nil,
	Recipients:            text{De: "Niemand; das Mitglied selbst über die Auskunft", En: "Nobody; the member through the data access request"},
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
