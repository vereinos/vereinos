// Package api is the HTTP surface of the module: the sign-in routes, the
// REST API under /api and the endpoints /vos/* for the core. The module
// has no web UI yet (S4a).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/coredir"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/exemption"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
	"codeberg.org/oerm/vereinos/sdk/vosauth"
)

// The rights of the module (provides.rights in module.json).
const (
	RightRead    = "spenden.lesen"
	RightManage  = "spenden.verwalten"
	RightConfirm = "spenden.bestaetigen"
	RightSetup   = "spenden.einrichten"
)

const (
	// MaxBody bounds the body of a request to /api.
	MaxBody = 64 << 10
	// MaxImportBody bounds the body of the routes of the import: a file of
	// importcsv.MaxBytes in base64 with room to spare.
	MaxImportBody = 3 << 19
	// coreCheckLimit bounds the check of notify_role at the core.
	coreCheckLimit = 10 * time.Second
)

// Store is what the handlers need from the database (*store.Store).
type Store interface {
	Ping(ctx context.Context) error
	Settings(ctx context.Context) (store.Settings, error)
	PutSettings(ctx context.Context, in store.SettingsInput, sub string) (store.Settings, error)
	KeyState() store.KeyState
	RestoreLocked(ctx context.Context) (bool, error)
	RestoredAt() *string
	NextNumbers(ctx context.Context) (map[int]int, error)
	ConfirmBackup(ctx context.Context, sub string) (store.Settings, error)
	AckRestore(ctx context.Context, restoredAt string, next map[int]int, sub string) error
	Exemptions(ctx context.Context) ([]store.Exemption, error)
	CreateExemption(ctx context.Context, in store.ExemptionInput, sub string) (store.Exemption, error)
	DeleteExemption(ctx context.Context, id, sub string) error
	ExemptionStatus(ctx context.Context) (exemption.Result, error)
	ExportAccount(ctx context.Context, sub string) (store.AccountExport, error)
	EraseAccount(ctx context.Context, sub string) (int64, bool, error)
	ExportMember(ctx context.Context, member string) (store.MemberExport, error)
	EraseMember(ctx context.Context, member string) (store.MemberErased, error)

	Donors(ctx context.Context) ([]store.Donor, error)
	Donor(ctx context.Context, id string) (store.Donor, error)
	EnsureMemberDonor(ctx context.Context, member, sub string) (store.Donor, bool, error)
	CreateExternalDonor(ctx context.Context, name string, a *store.Address, sub string) (store.Donor, []string, error)
	UpdateExternalDonor(ctx context.Context, id, name string, a *store.Address, sub string) (store.Donor, error)
	DeleteDonor(ctx context.Context, id, sub string) error
	ShowAddress(ctx context.Context, id, sub string) (store.DonorAddress, error)
	Donations(ctx context.Context, f store.DonationFilter) ([]store.Donation, error)
	AddDonations(ctx context.Context, in []store.NewDonation, sub string) ([]store.Donation, error)
	CancelDonation(ctx context.Context, id, reason, sub string) (store.Donation, error)

	CheckKey() error
	Today() time.Time
	FindExternalDonors(ctx context.Context, name, postcode string) ([]string, error)
	ImportState(ctx context.Context, from time.Time) (store.ImportState, error)
	FindImport(ctx context.Context, digest string) error
	ImportDonations(ctx context.Context, imp store.Import, in []store.NewDonation, sub string) (store.ImportResult, error)

	PrepareReceipt(ctx context.Context, kind store.ReceiptKind, donorID string, donationIDs []string) (store.ReceiptDraft, error)
	IssueReceipt(ctx context.Context, in store.IssueInput, render func(store.Numbered) ([]byte, error), sub string) (store.Receipt, []byte, error)
	Receipts(ctx context.Context, f store.ReceiptFilter) ([]store.Receipt, error)
	DonorRecipient(ctx context.Context, id string) (store.Recipient, error)
	AddressShown(ctx context.Context, id, sub string) error
}

// Directory asks the core for its roles and its register
// (*coredir.Client).
type Directory interface {
	RoleKnown(ctx context.Context, id string) (bool, error)
	Members(ctx context.Context) ([]coredir.Member, error)
	MemberKnown(ctx context.Context, member string) (bool, error)
	ForgetMember(member string)
}

// Config wires the handler.
type Config struct {
	Store Store
	// Sessions is nil when sign-in is not configured; /login and /api/*
	// then answer 503.
	Sessions *session.Manager
	// Directory is nil when sign-in is not configured; a notify_role and
	// the register then answer 503 core_unavailable.
	Directory Directory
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
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { apiError(w, http.StatusNotFound, "not_found") })
	mux.HandleFunc("GET /login", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Login }))
	mux.HandleFunc("GET /callback", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Callback }))
	mux.HandleFunc("POST /logout", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Logout }))
	for _, rt := range s.routes() {
		mux.HandleFunc(rt.pattern, s.api(rt))
	}

	// The token is checked before any routing below /vos/, so wrong
	// methods and unknown paths without a valid token get the same 401 as
	// everything else; with one, the answers of vos-error.v1.
	vos := http.NewServeMux()
	vos.HandleFunc("/vos/health", vosMethod(http.MethodGet, s.health))
	vos.HandleFunc("/vos/export", vosMethod(http.MethodGet, s.export))
	vos.HandleFunc("/vos/erase", vosMethod(http.MethodPost, s.erase))
	vos.HandleFunc("/vos/records", vosMethod(http.MethodGet, s.records))
	vos.HandleFunc("/vos/", func(w http.ResponseWriter, _ *http.Request) { apiError(w, http.StatusNotFound, "not_found") })
	mux.Handle("/vos/", s.Calls.Wrap(vos))
	return s.logged(mux)
}

// route is a route of /api with the right it needs; maxBody 0 is
// MaxBody.
type route struct {
	pattern string
	right   string
	handler func(http.ResponseWriter, *http.Request, *session.Session)
	maxBody int64
}

// routes are every route of /api: reading needs spenden.lesen, the club
// data, the notices and the confirmation of the backup
// spenden.einrichten, entering and importing donors and donations
// spenden.verwalten, the full address of a donor, receipts and the
// numbers after a restore spenden.bestaetigen.
func (s *server) routes() []route {
	return []route{
		{"GET /api/settings", RightRead, s.getSettings, 0},
		{"PUT /api/settings", RightSetup, s.putSettings, 0},
		{"POST /api/settings/backup-confirmed", RightSetup, s.confirmBackup, 0},
		{"GET /api/exemptions", RightRead, s.listExemptions, 0},
		{"GET /api/exemptions/status", RightRead, s.exemptionStatus, 0},
		{"POST /api/exemptions", RightSetup, s.createExemption, 0},
		{"DELETE /api/exemptions/{id}", RightSetup, s.deleteExemption, 0},
		{"GET /api/members", RightManage, s.listMembers, 0},
		{"GET /api/donors", RightRead, s.listDonors, 0},
		{"GET /api/donors/{id}", RightRead, s.getDonor, 0},
		{"POST /api/donors", RightManage, s.createDonor, 0},
		{"PUT /api/donors/{id}", RightManage, s.updateDonor, 0},
		{"DELETE /api/donors/{id}", RightManage, s.deleteDonor, 0},
		{"GET /api/donors/{id}/address", RightConfirm, s.donorAddress, 0},
		{"GET /api/donations", RightRead, s.listDonations, 0},
		{"POST /api/donations", RightManage, s.createDonation, 0},
		{"POST /api/donations/{id}/cancel", RightManage, s.cancelDonation, 0},
		{"POST /api/imports/preview", RightManage, s.previewImport, MaxImportBody},
		{"POST /api/imports", RightManage, s.importDonations, MaxImportBody},
		{"GET /api/receipts", RightRead, s.listReceipts, 0},
		{"POST /api/receipts/preview", RightConfirm, s.previewReceipt, 0},
		{"POST /api/receipts", RightConfirm, s.issueReceipt, 0},
		{"POST /api/receipts/restore-ack", RightConfirm, s.restoreAck, 0},
	}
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
// the path or query: the query of /vos/* holds a subject), status and
// duration.
func (s *server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "same-origin")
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

// signIn routes to a handler of the session manager, or answers 503 when
// sign-in is not configured.
func (s *server) signIn(h func(*session.Manager) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Sessions == nil {
			apiError(w, http.StatusServiceUnavailable, "not_configured")
			return
		}
		h(s.Sessions)(w, r)
	}
}

// api wraps a handler of /api: sign-in configured (503), session (401),
// Origin of writing requests (403, CSRF), right (403), JSON body for POST
// and PUT (415) of at most rt.maxBody (413 when read).
func (s *server) api(rt route) http.HandlerFunc {
	right, h, limit := rt.right, rt.handler, rt.maxBody
	if limit == 0 {
		limit = MaxBody
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Sessions == nil {
			apiError(w, http.StatusServiceUnavailable, "not_configured")
			return
		}
		sess, ok := s.Sessions.Lookup(r)
		if !ok {
			apiError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !s.Sessions.SameOrigin(r) {
			apiError(w, http.StatusForbidden, "forbidden")
			return
		}
		if !sess.Has(right) {
			apiError(w, http.StatusForbidden, "forbidden")
			return
		}
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
				apiError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
				return
			}
		}
		h(w, r, sess)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// apiError answers {"error":"<code>"}, never a reason in words.
func apiError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

// errTooLarge marks a body over MaxBody.
var errTooLarge = errors.New("body too large")

// errCoreUnavailable means the core did not answer a check.
var errCoreUnavailable = errors.New("core unavailable")

// errUnknownRole means notify_role is no role of the club.
var errUnknownRole = errors.New("unknown role")

// errUnknownMember means a pseudonym is not in the register of the core.
var errUnknownMember = errors.New("unknown member")

// errUnconfirmed means a confirmation the route needs (confirm,
// liability_ack) is not true.
var errUnconfirmed = errors.New("unconfirmed")

// decode reads exactly one JSON value into v; unknown fields are an
// error.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, err = dec.Token(); errors.Is(err, io.EOF) {
			return nil
		}
		err = errors.New("more than one JSON value")
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return errTooLarge
	}
	return store.ErrInvalid
}

// fail answers err of the store or of decode with its code; anything else
// is logged without values and answers 500.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errTooLarge):
		apiError(w, http.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, store.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid")
	case errors.Is(err, store.ErrQuestionUnanswered):
		apiError(w, http.StatusBadRequest, "question_unanswered")
	case errors.Is(err, store.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrDonorBlocked):
		apiError(w, http.StatusConflict, "donor_blocked")
	case errors.Is(err, store.ErrIsMember):
		apiError(w, http.StatusConflict, "is_member")
	case errors.Is(err, store.ErrInUse):
		apiError(w, http.StatusConflict, "in_use")
	case errors.Is(err, store.ErrAlreadyCancelled):
		apiError(w, http.StatusConflict, "already_cancelled")
	case errors.Is(err, store.ErrIsCancellation):
		apiError(w, http.StatusConflict, "is_cancellation")
	case errors.Is(err, errUnconfirmed):
		apiError(w, http.StatusBadRequest, "unconfirmed")
	case errors.Is(err, store.ErrRestoreNotPending):
		apiError(w, http.StatusConflict, "restore_not_pending")
	case errors.Is(err, store.ErrRestoreUnconfirmed):
		apiError(w, http.StatusConflict, "restore_unconfirmed")
	case errors.Is(err, store.ErrBackupUnconfirmed):
		apiError(w, http.StatusConflict, "backup_unconfirmed")
	case errors.Is(err, store.ErrSettingsIncomplete):
		apiError(w, http.StatusConflict, "settings_incomplete")
	case errors.Is(err, exemption.ErrExemptionExpired):
		apiError(w, http.StatusConflict, "exemption_expired")
	case errors.Is(err, store.ErrExemptionIncomplete):
		apiError(w, http.StatusConflict, "exemption_incomplete")
	case errors.Is(err, store.ErrNotReceiptable):
		apiError(w, http.StatusConflict, "not_receiptable")
	case errors.Is(err, store.ErrDonationReceipted):
		apiError(w, http.StatusConflict, "donation_receipted")
	case errors.Is(err, store.ErrAddressMissing):
		apiError(w, http.StatusConflict, "address_missing")
	case errors.Is(err, store.ErrBusy):
		apiError(w, http.StatusServiceUnavailable, "busy")
	case errors.Is(err, store.ErrKeyUnavailable):
		apiError(w, http.StatusServiceUnavailable, "key_unavailable")
	case errors.Is(err, store.ErrKeyChanged):
		apiError(w, http.StatusConflict, "key_changed")
	case errors.Is(err, errUnknownRole):
		apiError(w, http.StatusUnprocessableEntity, "unknown_role")
	case errors.Is(err, errUnknownMember):
		apiError(w, http.StatusUnprocessableEntity, "unknown_member")
	case errors.Is(err, errCoreUnavailable):
		s.log.WarnContext(r.Context(), "core unavailable", "route", r.Pattern)
		apiError(w, http.StatusServiceUnavailable, "core_unavailable")
	default:
		s.log.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "err", err)
		apiError(w, http.StatusInternalServerError, "internal")
	}
}
