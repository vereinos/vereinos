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

	"github.com/vereinos/vereinos/modules/spenden/internal/coredir"
	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/printout"
	"github.com/vereinos/vereinos/modules/spenden/internal/session"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
	"github.com/vereinos/vereinos/modules/spenden/internal/webui"
	"github.com/vereinos/vereinos/sdk/vosauth"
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
	MailCounts(ctx context.Context) (store.MailCounts, error)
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
	AddInKindDonation(ctx context.Context, in store.NewInKindDonation, sub string) (store.Donation, error)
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

	PrepareCollective(ctx context.Context, donorID string, year int) (store.ReceiptDraft, error)
	CheckIssuer(ctx context.Context) error
	CheckReplacement(ctx context.Context, donorID, id string) (number, issuedOn string, err error)
	RevokeReceipt(ctx context.Context, id, reason, sub string) (store.Receipt, error)
	PrintReceipts(ctx context.Context, ids []string, sub string) ([]store.Printed, error)
	AddressesRead(ctx context.Context, counts []int, sub string) error
	Numbers(ctx context.Context, year int) (store.NumberList, error)
	RunDonors(ctx context.Context, year int) ([]store.RunDonor, error)
	PrepareProof(ctx context.Context, donationID string) (store.ReceiptDraft, error)
	IssueProof(ctx context.Context, donationID, name string, render func(store.ProofPage) ([]byte, error), sub string) (store.SimpleProof, []byte, error)
	ReprintProof(ctx context.Context, id, sub string) (store.SimpleProof, []byte, error)
	SimpleProofs(ctx context.Context, year int) ([]store.SimpleProof, error)

	Setup(ctx context.Context) (store.Setup, error)
	PutSetupState(ctx context.Context, state string) (store.Setup, error)

	HasMemberDonor(ctx context.Context, member string) (bool, error)
	MyDonations(ctx context.Context, member string) ([]store.MyDonation, error)
	MyReceipts(ctx context.Context, member string) ([]store.MyReceipt, error)
	MemberCopy(ctx context.Context, member, id, sub string) (store.Receipt, []byte, error)

	Ledger(ctx context.Context, after int64, limit int) (store.LedgerPage, error)
	LedgerIDs(ctx context.Context, year int, after int64, limit int) (store.LedgerIDsPage, error)
}

// Directory asks the core for its roles, its register and the addresses
// of members (*coredir.Client).
type Directory interface {
	RoleKnown(ctx context.Context, id string) (bool, error)
	Members(ctx context.Context) ([]coredir.Member, error)
	MemberKnown(ctx context.Context, member string) (bool, error)
	MemberOfSub(ctx context.Context, sub string) (member string, ok bool, err error)
	ForgetMember(member string)
	Addresses(ctx context.Context, members []string) (coredir.Addresses, error)
	// ClubName is "" when the core has no name or does not answer.
	ClubName(ctx context.Context) string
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
	vos.HandleFunc("/vos/setup", vosMethod(http.MethodGet, s.vosSetup))
	vos.HandleFunc("/vos/ledger", vosMethod(http.MethodGet, s.ledger))
	vos.HandleFunc("/vos/ledger/ids", vosMethod(http.MethodGet, s.ledgerIDs))
	vos.HandleFunc("/vos/", func(w http.ResponseWriter, _ *http.Request) { apiError(w, http.StatusNotFound, "not_found") })
	mux.Handle("/vos/", s.Calls.Wrap(vos))
	return s.logged(mux)
}

// route is a route of /api with the right it needs ("" is a session
// alone); maxBody 0 is MaxBody.
type route struct {
	pattern string
	right   string
	handler func(http.ResponseWriter, *http.Request, *session.Session)
	maxBody int64
}

// routes are every route of /api: reading needs spenden.lesen, the club
// data, the name of the club at the core, the notices, the confirmation
// of the backup, the counts of the member mails and the setup wizard
// (reading its state too) spenden.einrichten, entering and importing donors and donations
// spenden.verwalten, the full address of a donor, receipts, their runs,
// prints and revocations, simplified proofs and the numbers after a
// restore spenden.bestaetigen; the lists of proofs and numbers
// spenden.lesen. GET /api/me and the own data of a member ("Meine
// Spenden", /api/my) need only a session: they find the member by the
// subject of the session in the register of the core.
func (s *server) routes() []route {
	return []route{
		{"GET /api/me", "", s.me, 0},
		{"GET /api/my", "", s.my, 0},
		{"POST /api/my/receipts/{id}/copy", "", s.myCopy, 0},
		{"GET /api/settings", RightRead, s.getSettings, 0},
		{"PUT /api/settings", RightSetup, s.putSettings, 0},
		{"POST /api/settings/backup-confirmed", RightSetup, s.confirmBackup, 0},
		{"GET /api/settings/mail", RightSetup, s.mailCounts, 0},
		{"GET /api/settings/core-club", RightSetup, s.coreClub, 0},
		{"GET /api/exemptions", RightRead, s.listExemptions, 0},
		{"GET /api/exemptions/status", RightRead, s.exemptionStatus, 0},
		{"POST /api/exemptions", RightSetup, s.createExemption, 0},
		{"DELETE /api/exemptions/{id}", RightSetup, s.deleteExemption, 0},
		{"GET /api/setup", RightSetup, s.getSetup, 0},
		{"PUT /api/setup", RightSetup, s.putSetup, 0},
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
		{"POST /api/receipts/collective/preview", RightConfirm, s.previewCollective, 0},
		{"POST /api/receipts/collective", RightConfirm, s.issueCollective, 0},
		{"POST /api/receipts/runs/preview", RightConfirm, s.previewRun, 0},
		{"POST /api/receipts/runs", RightConfirm, s.run, 0},
		{"POST /api/receipts/print", RightConfirm, s.printReceipts, 0},
		{"POST /api/receipts/{id}/revoke", RightConfirm, s.revokeReceipt, 0},
		{"GET /api/receipts/numbers", RightRead, s.numbers, 0},
		{"GET /api/receipts/numbers/print", RightRead, s.printNumbers, 0},
		{"POST /api/simple-proofs/preview", RightConfirm, s.previewProof, 0},
		{"POST /api/simple-proofs", RightConfirm, s.issueProof, 0},
		{"POST /api/simple-proofs/{id}/print", RightConfirm, s.reprintProof, 0},
		{"GET /api/simple-proofs", RightRead, s.listProofs, 0},
	}
}

// uiCSP is the policy of the shell with the styles of the receipts,
// which the UI opens as blob: URL (they keep the policy of the shell).
func uiCSP(corePublicURL string) string {
	return webui.CSP(origin(corePublicURL), printout.StyleSources...)
}

// origin is scheme://host of a URL, or "" when there is none.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// me is GET /api/me: the rights of the session, where the UI loads the
// top bar from, today in the time zone of the club and self: whether the
// session belongs to a member who is a donor ("Meine Spenden"). No name,
// no subject, no pseudonym. A session with a right of the module gets
// self false when the core cannot tell; one without gets 503
// core_unavailable, since self is all it could see.
func (s *server) me(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rights := sess.Rights
	if rights == nil {
		rights = []string{}
	}
	self, err := s.self(r.Context(), sess)
	if err != nil && len(rights) == 0 {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Rights  []string `json:"rights"`
		CoreURL string   `json:"coreUrl"`
		Today   string   `json:"today"`
		Self    bool     `json:"self"`
	}{rights, s.CorePublicURL, s.Store.Today().Format(time.DateOnly), self && err == nil})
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
// Origin of writing requests (403, CSRF), right unless "" (403), JSON body for POST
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
		if right != "" && !sess.Has(right) {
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
	status, code := errorCode(err)
	switch code {
	case "core_unavailable":
		s.log.WarnContext(r.Context(), "core unavailable", "route", r.Pattern)
	case "internal":
		s.log.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "err", err)
	}
	var row *store.RowError
	if status == http.StatusBadRequest && errors.As(err, &row) && row.Field != "" {
		writeJSON(w, status, map[string]string{"error": code, "field": row.Field})
		return
	}
	apiError(w, status, code)
}

// codes are the answers to the errors of the store, of decode and of the
// core, in the order they are tried.
var codes = []struct {
	err    error
	status int
	code   string
}{
	{errTooLarge, http.StatusRequestEntityTooLarge, "too_large"},
	{store.ErrInvalid, http.StatusBadRequest, "invalid"},
	{store.ErrQuestionUnanswered, http.StatusBadRequest, "question_unanswered"},
	{store.ErrValueAboveCost, http.StatusBadRequest, "value_above_cost"},
	{store.ErrNotFound, http.StatusNotFound, "not_found"},
	{store.ErrDonorBlocked, http.StatusConflict, "donor_blocked"},
	{store.ErrIsMember, http.StatusConflict, "is_member"},
	{store.ErrInUse, http.StatusConflict, "in_use"},
	{store.ErrAlreadyCancelled, http.StatusConflict, "already_cancelled"},
	{store.ErrIsCancellation, http.StatusConflict, "is_cancellation"},
	{errUnconfirmed, http.StatusBadRequest, "unconfirmed"},
	{store.ErrRestoreNotPending, http.StatusConflict, "restore_not_pending"},
	{store.ErrRestoreUnconfirmed, http.StatusConflict, "restore_unconfirmed"},
	{store.ErrBackupUnconfirmed, http.StatusConflict, "backup_unconfirmed"},
	{store.ErrSettingsIncomplete, http.StatusConflict, "settings_incomplete"},
	{exemption.ErrExemptionExpired, http.StatusConflict, "exemption_expired"},
	{store.ErrExemptionIncomplete, http.StatusConflict, "exemption_incomplete"},
	{store.ErrNotReceiptable, http.StatusConflict, "not_receiptable"},
	{store.ErrDonationReceipted, http.StatusConflict, "donation_receipted"},
	{store.ErrAlreadyProven, http.StatusConflict, "already_proven"},
	{store.ErrNothingToReceipt, http.StatusConflict, "nothing_to_receipt"},
	{store.ErrReplaceInvalid, http.StatusConflict, "replace_invalid"},
	{store.ErrAlreadyReplaced, http.StatusConflict, "already_replaced"},
	{store.ErrAlreadyRevoked, http.StatusConflict, "already_revoked"},
	{store.ErrRevoked, http.StatusConflict, "revoked"},
	{store.ErrNotMoney, http.StatusConflict, "not_money"},
	{store.ErrMethodNotAllowed, http.StatusConflict, "method_not_allowed"},
	{store.ErrOverLimit, http.StatusConflict, "over_limit"},
	{store.ErrPageTooLarge, http.StatusConflict, "too_many_donations"},
	{store.ErrAddressMissing, http.StatusConflict, "address_missing"},
	{store.ErrBusy, http.StatusServiceUnavailable, "busy"},
	{store.ErrKeyUnavailable, http.StatusServiceUnavailable, "key_unavailable"},
	{store.ErrKeyChanged, http.StatusConflict, "key_changed"},
	{store.ErrCopyMismatch, http.StatusConflict, "copy_mismatch"},
	{errUnknownRole, http.StatusUnprocessableEntity, "unknown_role"},
	{errUnknownMember, http.StatusUnprocessableEntity, "unknown_member"},
	{errCoreUnavailable, http.StatusServiceUnavailable, "core_unavailable"},
}

// errorCode is the status and code of err; 500 internal for anything
// unknown.
func errorCode(err error) (int, string) {
	for _, c := range codes {
		if errors.Is(err, c.err) {
			return c.status, c.code
		}
	}
	return http.StatusInternalServerError, "internal"
}
