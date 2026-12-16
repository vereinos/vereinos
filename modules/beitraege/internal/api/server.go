// Package api is the HTTP surface of the module: the web UI (package
// webui), the sign-in routes, the REST API under /api and the endpoints
// /vos/* for the core.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/coredir"
	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
	"github.com/vereinos/vereinos/modules/beitraege/internal/webui"
	"github.com/vereinos/vereinos/sdk/vosauth"
)

// The rights of the module (provides.rights in module.json).
const (
	RightRead   = "beitraege.lesen"
	RightManage = "beitraege.verwalten"
	// RightCollect is for writing mandates and showing an IBAN.
	RightCollect = "beitraege.einziehen"
	RightSetup   = "beitraege.einrichten"
)

// MaxBody bounds the body of a request to /api.
const MaxBody = 64 << 10

// Store is what the handlers need from the database (*store.Store).
type Store interface {
	historyStore
	collectionStore
	prenoticeStore
	Ping(ctx context.Context) error
	Settings(ctx context.Context) (store.Settings, error)
	PutSettings(ctx context.Context, in store.Settings) error
	FeeRates(ctx context.Context) ([]store.FeeRate, error)
	CreateFeeRate(ctx context.Context, r store.FeeRate) (store.FeeRate, error)
	UpdateFeeRate(ctx context.Context, r store.FeeRate) (store.FeeRate, error)
	DeleteFeeRate(ctx context.Context, id string) error
	Reductions(ctx context.Context) ([]store.Reduction, error)
	CreateReduction(ctx context.Context, r store.Reduction) (store.Reduction, error)
	UpdateReduction(ctx context.Context, r store.Reduction) (store.Reduction, error)
	DeleteReduction(ctx context.Context, id string) error
	MemberReductions(ctx context.Context, member string) ([]store.MemberReduction, error)
	CreateMemberReduction(ctx context.Context, m store.MemberReduction) (store.MemberReduction, error)
	UpdateMemberReduction(ctx context.Context, m store.MemberReduction) (store.MemberReduction, error)
	DeleteMemberReduction(ctx context.Context, id string) error
	Payers(ctx context.Context, member string) ([]store.Payer, error)
	PutPayer(ctx context.Context, p store.Payer, sub string) (store.Payer, error)
	DeletePayer(ctx context.Context, member, sub string) error
	PreviewCharges(ctx context.Context, period string, snap store.Snapshot) (store.Preview, error)
	RunCharges(ctx context.Context, period string, snap store.Snapshot, expect store.Expect, sub string) (store.Preview, error)
	Charges(ctx context.Context, f store.ChargeFilter) ([]store.Charge, error)
	ChargeWithPayments(ctx context.Context, id string) (store.ChargeDetail, error)
	CancelCharge(ctx context.Context, id, sub string) (store.Charge, error)
	CorrectCharge(ctx context.Context, id string, amount int64, dueOn *string, sub string) (store.Correction, error)
	CreatePayment(ctx context.Context, p store.Payment, sub string) (store.Payment, error)
	Offset(ctx context.Context, from, to string, amount int64, sub string) ([]store.Payment, error)
	Refund(ctx context.Context, id string, amount int64, paidOn, sub string) (store.Payment, error)
	OpenItems(ctx context.Context, f store.OpenItemFilter) (store.OpenItemPage, error)
	DepartmentReport(ctx context.Context, within string) (store.DepartmentReport, error)
	CurrentRates(ctx context.Context) (map[string]store.FeeRate, error)
	ExportMember(ctx context.Context, member string) (store.MemberExport, error)
	EraseMember(ctx context.Context, member string) (store.Erased, error)
	ExportAccount(ctx context.Context, sub string) (store.AccountExport, error)
	EraseAccount(ctx context.Context, sub string) (int64, bool, error)
	CheckKey(use store.KeyUse) error
	Today() time.Time
	Mandates(ctx context.Context) ([]store.Mandate, error)
	Mandate(ctx context.Context, id string) (store.Mandate, error)
	CreateMandate(ctx context.Context, in store.NewMandate, sub string) (store.Mandate, error)
	SetMandatePayers(ctx context.Context, id string, members []string, sub string) (store.Mandate, error)
	ShowIBAN(ctx context.Context, id, sub string) (string, error)
	DeleteMandate(ctx context.Context, id, sub string) error
	Creditor(ctx context.Context) (*store.CreditorView, error)
	PutCreditor(ctx context.Context, in store.Creditor, sub string) (*store.CreditorView, error)
	ChangeMandate(ctx context.Context, id string, in store.MandateChange, sub string) (store.Mandate, error)
	RevokeMandate(ctx context.Context, id, on, sub string) (store.Mandate, error)
	MandatePrintForm(ctx context.Context, id string, snap store.Snapshot, sub string, render func(store.MandateForm) error) error
	HolderPrintReport(ctx context.Context, id, sub string, render func(store.HolderReport) error) error
	Prenotices(ctx context.Context, id string) ([]store.Prenotice, error)
	Setup(ctx context.Context) (store.Setup, error)
	PutSetupState(ctx context.Context, state string) (store.Setup, error)
	Ledger(ctx context.Context, after int64, limit int) (store.LedgerPage, error)
	LedgerIDs(ctx context.Context, year int, after int64, limit int) (store.LedgerIDsPage, error)
}

// Directory checks IDs of the core over the back channel
// (*coredir.Client).
type Directory interface {
	FeeTypeKnown(ctx context.Context, id string) (bool, error)
	MembersKnown(ctx context.Context, ids ...string) (bool, error)
	ForgetMember(member string)
	// Memberships and RegisterMembers are read fresh for each charge run.
	Memberships(ctx context.Context) ([]coredir.Membership, error)
	RegisterMembers(ctx context.Context) (map[string]bool, error)
	// Members and FeeTypes are what the pages show of the register and the
	// fee types, live from the cache.
	Members(ctx context.Context) ([]coredir.Member, error)
	FeeTypes(ctx context.Context) ([]coredir.FeeType, error)
	// ClubName is "" when the core has no name or does not answer.
	ClubName(ctx context.Context) string
}

// Config wires the handler.
type Config struct {
	Store Store
	// Sessions is nil when sign-in is not configured; /login and /api/*
	// then answer 503.
	Sessions *session.Manager
	// Directory is nil when sign-in is not configured; writes that check
	// against the core then answer 503 core_unavailable.
	Directory Directory
	// CorePublicURL is the public address of the core (VOS_OIDC_ISSUER);
	// GET /api/me hands it to the UI as coreUrl for the top bar, and its
	// origin goes into the CSP of the UI.
	CorePublicURL string
	// UI serves every path no route claims; nil is the embedded build
	// (webui.Handler).
	UI http.Handler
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
	if s.UI == nil {
		s.UI = webui.Handler(uiCSP(s.CorePublicURL))
	}
	mux := http.NewServeMux()
	// The shell, its assets and the app routes; the paths of the server
	// answer 404 there.
	mux.Handle("/", s.UI)
	mux.HandleFunc("GET /login", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Login }))
	mux.HandleFunc("GET /callback", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Callback }))
	mux.HandleFunc("POST /logout", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Logout }))

	for _, rt := range s.routes() {
		mux.HandleFunc(rt.pattern, s.api(rt.right, rt.handler))
	}

	// The token is checked before any routing below /vos/, so wrong
	// methods and unknown paths without a valid token get the same 401 as
	// everything else; with one, the answers of vos-error.v1.
	vos := http.NewServeMux()
	vos.HandleFunc("/vos/health", vosMethod(http.MethodGet, s.health))
	vos.HandleFunc("/vos/export", vosMethod(http.MethodGet, s.export))
	vos.HandleFunc("/vos/erase", vosMethod(http.MethodPost, s.erase))
	vos.HandleFunc("/vos/records", vosMethod(http.MethodGet, s.records))
	vos.HandleFunc("/vos/setup", vosMethod(http.MethodGet, s.vosSetup))
	vos.HandleFunc("/vos/ledger", vosMethod(http.MethodGet, s.ledger))
	vos.HandleFunc("/vos/ledger/ids", vosMethod(http.MethodGet, s.ledgerIDs))
	vos.HandleFunc("/vos/", func(w http.ResponseWriter, r *http.Request) { apiError(w, http.StatusNotFound, "not_found") })
	mux.Handle("/vos/", s.Calls.Wrap(vos))
	return s.logged(mux)
}

// route is a route of /api with the right it needs.
type route struct {
	pattern string
	right   string
	handler func(http.ResponseWriter, *http.Request, *session.Session)
}

// routes are every route of /api. Reading needs beitraege.lesen and
// writing beitraege.verwalten. The settings, the creditor data, the name
// of the club at the core and the setup wizard (reading its state too)
// need beitraege.einrichten; writing mandates, showing an IBAN, the
// pages to print and collections with their files and states need beitraege.einziehen, except reading
// collections, the report for the auditors and the account by department
// with its file and page (beitraege.lesen); the
// list of pre-notifications writes prenotices and needs
// beitraege.einziehen, as do returns of collection items. The preview of a charge run writes
// nothing but reads every membership from the core and is the first step
// of the run, so it needs beitraege.verwalten.
func (s *server) routes() []route {
	return []route{
		{"GET /api/me", RightRead, s.me},
		{"GET /api/fee-types", RightRead, s.feeTypes},
		{"GET /api/members", RightRead, s.members},
		{"GET /api/settings", RightRead, s.getSettings},
		{"PUT /api/settings", RightSetup, s.putSettings},
		{"PUT /api/settings/creditor", RightSetup, s.putCreditor},
		{"GET /api/settings/core-club", RightSetup, s.coreClub},
		{"GET /api/setup", RightSetup, s.getSetup},
		{"PUT /api/setup", RightSetup, s.putSetup},
		{"GET /api/fee-rates", RightRead, s.listFeeRates},
		{"POST /api/fee-rates", RightManage, s.createFeeRate},
		{"PUT /api/fee-rates/{id}", RightManage, s.updateFeeRate},
		{"DELETE /api/fee-rates/{id}", RightManage, s.deleteFeeRate},
		{"GET /api/reductions", RightRead, s.listReductions},
		{"POST /api/reductions", RightManage, s.createReduction},
		{"PUT /api/reductions/{id}", RightManage, s.updateReduction},
		{"DELETE /api/reductions/{id}", RightManage, s.deleteReduction},
		{"GET /api/member-reductions", RightRead, s.listMemberReductions},
		{"POST /api/member-reductions", RightManage, s.createMemberReduction},
		{"PUT /api/member-reductions/{id}", RightManage, s.updateMemberReduction},
		{"DELETE /api/member-reductions/{id}", RightManage, s.deleteMemberReduction},
		{"GET /api/payers", RightRead, s.listPayers},
		{"PUT /api/payers/{member}", RightManage, s.putPayer},
		{"DELETE /api/payers/{member}", RightManage, s.deletePayer},
		{"POST /api/charge-runs/preview", RightManage, s.previewCharges},
		{"POST /api/charge-runs", RightManage, s.runCharges},
		{"GET /api/charges", RightRead, s.listCharges},
		{"GET /api/charges/{id}", RightRead, s.getCharge},
		{"POST /api/charges/{id}/cancel", RightManage, s.cancelCharge},
		{"POST /api/charges/{id}/correct", RightManage, s.correctCharge},
		{"POST /api/payments", RightManage, s.createPayment},
		{"POST /api/offsets", RightManage, s.createOffset},
		{"POST /api/refunds", RightManage, s.createRefund},
		{"GET /api/open-items", RightRead, s.openItems},
		{"GET /api/charge-history", RightRead, s.chargeHistory},
		{"GET /api/mandates", RightRead, s.listMandates},
		{"GET /api/mandates/{id}", RightRead, s.getMandate},
		{"POST /api/mandates", RightCollect, s.createMandate},
		{"PUT /api/mandates/{id}/payers", RightCollect, s.putMandatePayers},
		{"POST /api/mandates/{id}/iban", RightCollect, s.showIBAN},
		{"DELETE /api/mandates/{id}", RightCollect, s.deleteMandate},
		{"PATCH /api/mandates/{id}", RightCollect, s.patchMandate},
		{"POST /api/mandates/{id}/revoke", RightCollect, s.revokeMandate},
		{"POST /api/mandates/{id}/form", RightCollect, s.mandateForm},
		{"GET /api/mandates/{id}/prenotices", RightRead, s.listPrenotices},
		{"POST /api/mandates/{id}/holder-report", RightCollect, s.holderReport},
		{"GET /api/collections/preview", RightCollect, s.previewCollection},
		{"POST /api/collections", RightCollect, s.createCollection},
		{"GET /api/collections", RightRead, s.listCollections},
		{"GET /api/collections/{id}", RightRead, s.getCollection},
		{"POST /api/collections/{id}/file", RightCollect, s.collectionFile},
		{"POST /api/collections/{id}/state", RightCollect, s.collectionState},
		{"POST /api/collections/restore-ack", RightCollect, s.restoreAck},
		{"POST /api/collection-items/{id}/return", RightCollect, s.returnItem},
		{"POST /api/prenotices/list", RightCollect, s.prenoticeList},
		{"GET /api/audit-report", RightRead, s.auditReport},
		{"GET /api/audit-report/csv", RightRead, s.auditReportCSV},
		{"GET /api/department-report", RightRead, s.getDepartmentReport},
		{"GET /api/department-report/csv", RightRead, s.departmentReportCSV},
		{"GET /api/department-report/print", RightRead, s.departmentReportPrint},
	}
}

// uiCSP is the policy of the UI at the public address of the core: the
// pages to print open there as blob: URL and keep it, so their one style
// is allowed by its hash.
func uiCSP(corePublicURL string) string {
	return webui.CSP(origin(corePublicURL), printout.StyleSource)
}

// origin is scheme://host of a URL, or "" when there is none.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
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
// the path: it holds pseudonyms, and the query of /vos/* a subject),
// status and duration.
func (s *server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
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
// Origin of writing requests (403, CSRF), right (403), JSON body for POST,
// PUT and PATCH (415) of at most MaxBody (413 when read).
func (s *server) api(right string, h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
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
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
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
	case errors.Is(err, store.ErrFeeNotConfirmed):
		apiError(w, http.StatusBadRequest, "fee_not_confirmed")
	case errors.Is(err, store.ErrFeeNotAllowed):
		apiError(w, http.StatusBadRequest, "fee_not_allowed")
	case errors.Is(err, store.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid")
	case errors.Is(err, store.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrConflict):
		apiError(w, http.StatusConflict, "conflict")
	case errors.Is(err, store.ErrInUse):
		apiError(w, http.StatusConflict, "in_use")
	case errors.Is(err, store.ErrOverlap):
		apiError(w, http.StatusConflict, "overlap")
	case errors.Is(err, store.ErrPayerChain):
		apiError(w, http.StatusConflict, "payer_chain")
	case errors.Is(err, store.ErrUnknownReduction):
		apiError(w, http.StatusUnprocessableEntity, "unknown_reduction")
	case errors.Is(err, store.ErrUnknownCharge):
		apiError(w, http.StatusUnprocessableEntity, "unknown_charge")
	case errors.Is(err, store.ErrPreviewChanged):
		apiError(w, http.StatusConflict, "preview_changed")
	case errors.Is(err, store.ErrPseudonymsUnresolved):
		s.log.WarnContext(r.Context(), "pseudonyms unresolved", "route", r.Pattern)
		apiError(w, http.StatusConflict, "pseudonyms_unresolved")
	case errors.Is(err, store.ErrAlreadyCancelled):
		apiError(w, http.StatusConflict, "already_cancelled")
	case errors.Is(err, store.ErrIsCancellation):
		apiError(w, http.StatusConflict, "is_cancellation")
	case errors.Is(err, store.ErrNotLatest):
		apiError(w, http.StatusConflict, "not_latest")
	case errors.Is(err, store.ErrMemberHeld):
		apiError(w, http.StatusConflict, "member_held")
	case errors.Is(err, store.ErrInsufficient):
		apiError(w, http.StatusConflict, "insufficient")
	case errors.Is(err, store.ErrDifferentMembers):
		apiError(w, http.StatusConflict, "different_members")
	case errors.Is(err, store.ErrKeyUnavailable):
		apiError(w, http.StatusServiceUnavailable, "key_unavailable")
	case errors.Is(err, store.ErrKeyChanged):
		s.log.WarnContext(r.Context(), "data key changed", "route", r.Pattern)
		apiError(w, http.StatusConflict, "key_changed")
	case errors.Is(err, store.ErrIBANOutsideEEA):
		apiError(w, http.StatusBadRequest, "iban_outside_eea")
	case errors.Is(err, store.ErrSetupMissing):
		apiError(w, http.StatusConflict, "setup_missing")
	case errors.Is(err, store.ErrMandateEnded):
		apiError(w, http.StatusConflict, "mandate_ended")
	case errors.Is(err, store.ErrCreditorMissing):
		apiError(w, http.StatusConflict, "creditor_missing")
	case errors.Is(err, store.ErrCollected):
		apiError(w, http.StatusConflict, "collected")
	case errors.Is(err, store.ErrCreditorUnconfirmed):
		apiError(w, http.StatusConflict, "creditor_unconfirmed")
	case errors.Is(err, store.ErrRestoreUnconfirmed):
		apiError(w, http.StatusConflict, "restore_unconfirmed")
	case errors.Is(err, store.ErrFileChanged):
		apiError(w, http.StatusConflict, "file_changed")
	case errors.Is(err, store.ErrInvalidTransition):
		apiError(w, http.StatusConflict, "invalid_transition")
	case errors.Is(err, store.ErrNotDue):
		apiError(w, http.StatusConflict, "not_due")
	case errors.Is(err, store.ErrNotCreated):
		apiError(w, http.StatusConflict, "invalid_state")
	case errors.Is(err, store.ErrCollectionNotBooked):
		apiError(w, http.StatusConflict, "collection_not_booked")
	case errors.Is(err, store.ErrAlreadyReturned):
		apiError(w, http.StatusConflict, "already_returned")
	case errors.Is(err, store.ErrReturnTooLate):
		apiError(w, http.StatusConflict, "return_too_late")
	case errors.Is(err, store.ErrRecollectInvalid):
		apiError(w, http.StatusConflict, "recollect_invalid")
	case errors.Is(err, store.ErrChargeInCollection):
		apiError(w, http.StatusConflict, "charge_in_collection")
	case errors.As(err, new(*store.IBANExistsError)):
		var e *store.IBANExistsError
		errors.As(err, &e)
		writeJSON(w, http.StatusConflict, map[string]string{"error": "iban_exists", "reference": e.Reference})
	case errors.Is(err, errCoreUnavailable):
		s.log.WarnContext(r.Context(), "core unavailable", "route", r.Pattern, "err", err)
		apiError(w, http.StatusServiceUnavailable, "core_unavailable")
	default:
		s.log.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "err", err)
		apiError(w, http.StatusInternalServerError, "internal")
	}
}
