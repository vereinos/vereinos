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
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/coredir"
	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
	"github.com/vereinos/vereinos/modules/finanzen/internal/webui"
	"github.com/vereinos/vereinos/sdk/vosauth"
)

// The rights of the module (provides.rights in module.json). bestaetigen
// confirms or declines a request to reopen a year (F4a-ii) and, like
// buchen, an approval of another account (F4d). pruefen opens the
// audit page and the drafts of the audit note (F4b). abschliessen confirms a restore and closes a fiscal year
// (F4a) and draws up, adopts and discards the budget (F5-i). teilkasse works without lesen: it opens the routes the table of
// routes marks as partial, on the accounts of the session's roles only.
const (
	RightRead    = "finanzen.lesen"
	RightBook    = "finanzen.buchen"
	RightConfirm = "finanzen.bestaetigen"
	RightClose   = "finanzen.abschliessen"
	RightAudit   = "finanzen.pruefen"
	RightSetup   = "finanzen.einrichten"
	RightSubCash = "finanzen.teilkasse"
)

// MaxBody bounds the body of a request to /api.
const MaxBody = 64 << 10

// Store is what the handlers need from the database (*store.Store).
type Store interface {
	Ping(ctx context.Context) error
	Today() time.Time
	Settings(ctx context.Context) (store.Settings, error)
	PutSettings(ctx context.Context, in store.SettingsInput, sub string) (store.Settings, *store.Approval, error)
	KeyState() store.KeyState
	RestorePending(ctx context.Context) (bool, error)
	Years(ctx context.Context) ([]store.Year, error)
	OpenYear(ctx context.Context, year int, sub string) (store.Year, error)
	Accounts(ctx context.Context, year int) ([]store.AccountWithOpening, error)
	CreateAccount(ctx context.Context, in store.AccountInput, sub string) (store.Account, error)
	PatchAccount(ctx context.Context, id string, p store.AccountPatch, sub string) (store.Account, error)
	SetOpening(ctx context.Context, id string, year int, amount int64, sub string) (store.Opening, error)
	Categories(ctx context.Context, all bool) ([]store.Category, error)
	CreateCategory(ctx context.Context, in store.CategoryInput, sub string) (store.Category, error)
	PatchCategory(ctx context.Context, id string, p store.CategoryPatch, sub string) (store.Category, error)
	ApplyTemplate(ctx context.Context, template, sub string) (store.TemplateResult, error)
	CostCenter(ctx context.Context, id string) (store.CostCenter, error)
	CostCenters(ctx context.Context, all bool) ([]store.CostCenter, error)
	CreateCostCenter(ctx context.Context, in store.CostCenterInput, sub string) (store.CostCenter, error)
	PatchCostCenter(ctx context.Context, id string, p store.CostCenterPatch, sub string) (store.CostCenter, error)
	BookEntries(ctx context.Context, in []store.NewEntry, src store.Source, sub string) ([]store.Entry, error)
	ReverseEntry(ctx context.Context, id, bookedOn, reason, sub string) ([]store.Entry, error)
	Entries(ctx context.Context, accountID string, year, after, limit int) ([]store.Entry, bool, error)
	Entry(ctx context.Context, id string) (store.Entry, error)
	VerifyChain(ctx context.Context, year int) (store.ChainResult, error)
	Overview(ctx context.Context, year int) (store.Overview, error)
	ExportAccount(ctx context.Context, sub string) (store.AccountExport, error)
	EraseAccount(ctx context.Context, sub string) (int64, bool, error)
	EntriesBookedBy(ctx context.Context, sub string) (bool, error)
	BookDraft(ctx context.Context, draftID string, in store.NewEntry, sub string, within func(accountID string) bool) ([]store.Entry, error)
	CreateDraft(ctx context.Context, accountID string, payload json.RawMessage, sub string) (store.Draft, error)
	UpdateDraft(ctx context.Context, id, accountID string, payload json.RawMessage, within func(accountID string) bool) (store.Draft, error)
	Drafts(ctx context.Context) ([]store.Draft, error)
	Draft(ctx context.Context, id string) (store.Draft, error)
	DeleteDraft(ctx context.Context, id string, within func(accountID string) bool) error
	RestoreStatus(ctx context.Context) (store.RestoreStatus, error)
	AckRestore(ctx context.Context, restoredAt string, next []store.NextNumber, sub string) error
	Setup(ctx context.Context) (store.Setup, error)
	PutSetupState(ctx context.Context, state string) (store.Setup, error)
	CountPreview(ctx context.Context, accountID, day string) (store.CountPreview, error)
	SaveCount(ctx context.Context, accountID string, in store.CountInput, sub string) (store.Count, error)
	RequestCountDifference(ctx context.Context, accountID string, in store.CountInput, sub string) (store.Approval, error)
	Counts(ctx context.Context, accountID string, year int) ([]store.Count, error)
	Count(ctx context.Context, accountID, id string) (store.Count, error)
	CountReportData(ctx context.Context, accountID, id string) (store.CountReport, error)
	CountsBy(ctx context.Context, sub string) (bool, error)
	SubCashes(ctx context.Context) ([]store.SubCash, error)
	OpenFestkasse(ctx context.Context, in store.FestkasseInput, sub string) (store.CashBoxResult, error)
	CloseCashBox(ctx context.Context, id, toID, day, sub string) (store.CashBoxResult, error)
	RequestOpenFestkasse(ctx context.Context, in store.FestkasseInput, sub string) (store.Approval, error)
	RequestCloseCashBox(ctx context.Context, id, toID, day, sub string) (store.Approval, error)
	SetSubCash(ctx context.Context, accountID string, roleIDs []string, sub string) (store.Account, bool, error)
	RequestCreateAccount(ctx context.Context, in store.AccountInput, sub string) (store.Approval, error)
	RequestPatchAccount(ctx context.Context, id string, p store.AccountPatch, sub string) (store.Approval, error)
	RequestSubCash(ctx context.Context, id string, roleIDs []string, names map[string]string, sub string) (store.Approval, error)
	RequestOpening(ctx context.Context, id string, year int, amount int64, sub string) (store.Approval, error)
	EntryAccounts(ctx context.Context, id string) ([]string, error)
	YearChecklist(ctx context.Context, year int) (store.YearChecklist, error)
	CloseYear(ctx context.Context, year int, in store.CloseInput, sub string) (store.YearClosing, error)
	RequestClose(ctx context.Context, year int, in store.CloseInput, sub string) (store.Approval, error)
	ClosingsBy(ctx context.Context, sub string) (bool, error)
	CarryCorrectionsBy(ctx context.Context, sub string) (bool, error)
	AuditPage(ctx context.Context, year int) (store.AuditPage, error)
	AuditorConflict(ctx context.Context, year int, sub string) (bool, error)
	CreateAuditDraft(ctx context.Context, year int, in store.AuditDraftInput, sub string) (store.AuditDraft, error)
	SignAuditDraft(ctx context.Context, id, displayName string, held []string, sub string) (store.AuditDraft, *store.AuditNote, error)
	DiscardAuditDraft(ctx context.Context, id, sub string) (store.AuditDraft, error)
	AuditDraftReport(ctx context.Context, id string) (store.AuditReport, error)
	YearAuditReport(ctx context.Context, year int) (store.AuditReport, error)
	AuditsBy(ctx context.Context, sub string) (bool, error)
	RequestReopen(ctx context.Context, year int, reason, closingID, sub string) (store.Reopening, error)
	ConfirmReopen(ctx context.Context, id, sub string) (store.Reopening, error)
	CancelReopen(ctx context.Context, id, sub string) (store.Reopening, error)
	ReopeningsBy(ctx context.Context, sub string) (bool, error)
	Budgets(ctx context.Context, year int) (store.Budgets, error)
	Budget(ctx context.Context, id string) (store.BudgetDetail, error)
	CreateBudget(ctx context.Context, year int, sub, from string) (store.BudgetDetail, error)
	SetBudgetLines(ctx context.Context, id string, in []store.BudgetLineInput, seen, sub string) (store.BudgetDetail, error)
	AdoptBudget(ctx context.Context, id string, in store.AdoptInput, sub string) (store.BudgetDetail, error)
	DiscardBudget(ctx context.Context, id, sub string) error
	BudgetsBy(ctx context.Context, sub string) (bool, error)
	YearReserves(ctx context.Context, year int) (store.ReserveYear, error)
	Reserve(ctx context.Context, id string) (store.ReserveDetail, error)
	CreateReserve(ctx context.Context, in store.ReserveInput, sub string) (store.ReserveDetail, error)
	DeleteReserve(ctx context.Context, id, sub string) error
	RecordReserveMove(ctx context.Context, id string, in store.ReserveMoveInput, sub string) (store.ReserveDetail, error)
	ReverseReserveMove(ctx context.Context, id, reason, sub string) (store.ReserveDetail, error)
	ReserveMovesBy(ctx context.Context, sub string) (bool, error)
	RequestReverse(ctx context.Context, id, bookedOn, reason, sub string) (store.Approval, error)
	ConfirmApproval(ctx context.Context, id, payloadSHA256, sub string) (store.Approval, error)
	CancelApproval(ctx context.Context, id, sub string) (store.Approval, error)
	Approvals(ctx context.Context, state string) ([]store.Approval, error)
	Approval(ctx context.Context, id string) (store.Approval, error)
	ApprovalsBy(ctx context.Context, sub string) (bool, error)
	ConnectSource(ctx context.Context, module, cutoffOn, sub string) (store.LedgerSource, error)
	LedgerSources(ctx context.Context) ([]store.LedgerSource, error)
	InboxSummary(ctx context.Context) (store.InboxSummary, error)
	CutoffDefault(ctx context.Context) (*string, error)
	InboxEntries(ctx context.Context, f store.InboxFilter) ([]store.InboxItem, bool, error)
	InboxProposal(ctx context.Context, n int64) (store.InboxProposal, error)
	BookInbox(ctx context.Context, n int64, in store.BookInboxInput, sub string) (store.InboxDecision, error)
	MatchInbox(ctx context.Context, n int64, payloadSHA256, entryID, sub string) (store.InboxDecision, error)
	InboxCandidates(ctx context.Context, n int64, q store.CandidateQuery) (store.Candidates, error)
	IgnoreInbox(ctx context.Context, n int64, payloadSHA256, reason, sub string) (store.InboxDecision, error)
	DecideInboxConflict(ctx context.Context, n int64, conflictSHA256, decision, sub string) (store.InboxDecision, error)
	ChangeCutoff(ctx context.Context, module, cutoffOn, sub string, preview bool) (store.CutoffChange, error)
	ReopenInbox(ctx context.Context, n int64, sub string) (store.InboxDecision, error)
	UnlinkInbox(ctx context.Context, n int64, sub string) (store.InboxDecision, error)
	DisconnectSource(ctx context.Context, module string, open int, sub string) (store.Disconnected, error)
	InboxDecisionsBy(ctx context.Context, sub string) (bool, error)
	RecordReconciliation(ctx context.Context, year int, in store.ReconciliationInput, sub string) (store.AuditReconciliation, error)
	RecordedReconciliation(ctx context.Context, year int) (*store.AuditReconciliation, error)
	Import(ctx context.Context, in store.ImportInput, sub string) (store.ImportOutcome, error)
	Imports(ctx context.Context, year int) ([]store.ImportRow, error)
	ImportsBy(ctx context.Context, sub string) (bool, error)
}

// Directory checks role and department IDs against the core, lists the
// departments and roles, tells the roles of a subject and the name of the
// club (*coredir.Client). It bounds each request to the core itself
// (coredir.CoreTimeout, coredir.ClubTimeout); the handlers hand on the
// context of the request.
type Directory interface {
	RoleKnown(ctx context.Context, id string) (bool, error)
	RolesOf(ctx context.Context, sub string) (map[string]bool, error)
	DepartmentIDs(ctx context.Context) ([]string, error)
	Departments(ctx context.Context) ([]coredir.Department, error)
	Roles(ctx context.Context) ([]coredir.Role, error)
	// ClubName is "" when the core has no name or does not answer.
	ClubName(ctx context.Context) string
}

// clubName is the name of the club for a printout or GET /api/me; ""
// without a directory.
func (s *server) clubName(ctx context.Context) string {
	if s.Directory == nil {
		return ""
	}
	return s.Directory.ClubName(ctx)
}

// Config wires the handler.
type Config struct {
	Store Store
	// Sessions is nil when sign-in is not configured; /login and /api/*
	// then answer 503.
	Sessions *session.Manager
	// Directory is nil when sign-in is not configured; a notify_role, a
	// department or a sub cash box then answers 503 core_unavailable.
	Directory Directory
	// Notifier sends finanzen.scope when the roles of a sub cash box
	// change and, without Approvals, finanzen.approval; nil sends nothing.
	Notifier Notifier
	// ModuleURL is the public address of the module (VOS_MODULE_URL); a
	// notification finanzen.approval links to its page Approvals.
	ModuleURL string
	// Approvals sends finanzen.approval and is shared with the daily run,
	// which sends again; nil builds one from Notifier and ModuleURL.
	Approvals *approvalnotice.Notice
	// Inbox fetches the ledger inbox; nil when sign-in is not configured
	// (the routes answer 503 core_unavailable).
	Inbox Inbox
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

// Notifier sends a notification to the core (*notify.Sender).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) (int, error)
}

type server struct {
	Config
	log       *slog.Logger
	approvals *approvalnotice.Notice
	// held keeps the last reconciliation per account and year until it
	// is recorded or expires (F8-iv-b).
	held *heldReconciliations
}

// New returns the handler of the module.
func New(cfg Config) http.Handler { return newServer(cfg).handler() }

func newServer(cfg Config) *server {
	s := &server{Config: cfg, log: cfg.Logger, approvals: newApprovalNotice(cfg), held: newHeldReconciliations(time.Now)}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.UI == nil {
		s.UI = webui.Handler(uiCSP(s.CorePublicURL))
	}
	return s
}

func (s *server) handler() http.Handler {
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
	vos.HandleFunc("/vos/", func(w http.ResponseWriter, _ *http.Request) { apiError(w, http.StatusNotFound, "not_found") })
	mux.Handle("/vos/", s.Calls.Wrap(vos))
	return s.logged(mux)
}

// partialAccess says what a route does for a session that lacks its
// right but has finanzen.teilkasse. The zero value denies: a route
// without an entry stays closed to sub cash boxes.
type partialAccess int

const (
	// partialDeny answers 403 forbidden.
	partialDeny partialAccess = iota
	// partialAllow serves the route as it is: it shows nothing of an
	// account (fiscal years, categories, cost centres, /api/me).
	partialAllow
	// partialFiltered serves the route on the accounts of the session's
	// roles (scope); 503 core_unavailable when they cannot be read.
	partialFiltered
)

// handlerFunc is a handler of /api. sc is the accounts the request may
// see and change: every account with the right of the route, those of the
// sub cash box on a partialFiltered route, none otherwise.
type handlerFunc func(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope)

// route is a route of /api with the right it needs and what it does for
// a sub cash box. anyRight, when not empty, replaces right: any one of
// its rights opens the route. allRights, when not empty, replaces both:
// only every one of its rights together opens the route. A route with
// none of them opens to nobody. maxBody, when not 0, replaces MaxBody.
type route struct {
	pattern   string
	right     string
	anyRight  []string
	allRights []string
	partial   partialAccess
	maxBody   int64
	handler   handlerFunc
}

// allows reports whether sess holds the right of rt, fail-closed: an
// empty right never matches.
func (rt route) allows(sess *session.Session) bool {
	if len(rt.allRights) > 0 {
		for _, r := range rt.allRights {
			if r == "" || !sess.Has(r) {
				return false
			}
		}
		return true
	}
	rights := rt.anyRight
	if len(rights) == 0 {
		rights = []string{rt.right}
	}
	for _, r := range rights {
		if r != "" && sess.Has(r) {
			return true
		}
	}
	return false
}

// routes are every route of /api: GET /api/me any right of meRights,
// reading needs finanzen.lesen, booking,
// drafts and counting cash (preview included) finanzen.buchen, confirming a restore
// and closing a year finanzen.abschliessen (the budget too, reading it
// finanzen.lesen; requesting to reopen it too; the reserves likewise;
// confirming or declining that request abschliessen or bestaetigen), reading,
// confirming and declining approvals and counting the waiting ones any right of
// approvalRights, then mayDecide by action (a sub cash box reads and withdraws its own;
// it never counts), the audit page and the drafts
// of the audit note finanzen.pruefen (its report finanzen.lesen, the
// reconciliation with the sources finanzen.lesen with finanzen.pruefen, F8-iv, recording it
// and reading the recorded state the same, F8-iv-b), every other change, the departments and roles of the
// core, the sub cash boxes and the setup wizard (reading its state too)
// finanzen.einrichten; opening and closing a cash box both
// finanzen.einrichten and finanzen.buchen (R3-j); the ledger inbox reading
// finanzen.lesen, connecting a source and fetching finanzen.buchen with
// finanzen.lesen (F8-i), reading a proposal finanzen.lesen and deciding it
// finanzen.lesen with finanzen.buchen (F8-ii), changing a cutoff and
// taking back an ignore the same (F8-ii-b), the import of old records
// (F1c) finanzen.lesen with finanzen.buchen, its list finanzen.lesen. partial is the table of
// F3b; every route not marked stays closed to finanzen.teilkasse alone.
func (s *server) routes() []route {
	return []route{
		{pattern: "GET /api/me", anyRight: meRights, partial: partialAllow, handler: s.me},
		{pattern: "GET /api/settings", right: RightRead, handler: s.getSettings},
		{pattern: "PUT /api/settings", right: RightSetup, handler: s.putSettings},
		{pattern: "GET /api/years", right: RightRead, partial: partialAllow, handler: s.listYears},
		{pattern: "POST /api/years", right: RightSetup, handler: s.openYear},
		{pattern: "GET /api/accounts", right: RightRead, partial: partialFiltered, handler: s.listAccounts},
		{pattern: "POST /api/accounts", right: RightSetup, handler: s.createAccount},
		{pattern: "PATCH /api/accounts/{id}", right: RightSetup, handler: s.patchAccount},
		{pattern: "PUT /api/accounts/{id}/opening/{year}", right: RightSetup, handler: s.putOpening},
		{pattern: "PUT /api/accounts/{id}/sub-cash", right: RightSetup, handler: s.putSubCash},
		{pattern: "POST /api/festkassen", allRights: []string{RightSetup, RightBook}, handler: s.openFestkasse},
		{pattern: "POST /api/accounts/{id}/close", allRights: []string{RightSetup, RightBook}, handler: s.closeCashBox},
		{pattern: "GET /api/accounts/{id}/count", right: RightBook, partial: partialFiltered, handler: s.getCountPreview},
		{pattern: "POST /api/accounts/{id}/counts", right: RightBook, partial: partialFiltered, handler: s.saveCount},
		{pattern: "GET /api/accounts/{id}/counts", right: RightRead, partial: partialFiltered, handler: s.listCounts},
		{pattern: "GET /api/accounts/{id}/counts/{count}", right: RightRead, partial: partialFiltered, handler: s.getCount},
		{pattern: "GET /api/accounts/{id}/counts/{count}/report", right: RightRead, partial: partialFiltered, handler: s.getCountReport},
		{pattern: "GET /api/sub-cash", right: RightSetup, handler: s.listSubCash},
		{pattern: "GET /api/categories", right: RightRead, partial: partialAllow, handler: s.listCategories},
		{pattern: "POST /api/categories", right: RightSetup, handler: s.createCategory},
		{pattern: "POST /api/categories/template", right: RightSetup, handler: s.applyTemplate},
		{pattern: "PATCH /api/categories/{id}", right: RightSetup, handler: s.patchCategory},
		{pattern: "GET /api/cost-centers", right: RightRead, partial: partialAllow, handler: s.listCostCenters},
		{pattern: "POST /api/cost-centers", right: RightSetup, handler: s.createCostCenter},
		{pattern: "PATCH /api/cost-centers/{id}", right: RightSetup, handler: s.patchCostCenter},
		{pattern: "GET /api/departments", right: RightSetup, handler: s.listDepartments},
		{pattern: "GET /api/roles", right: RightSetup, handler: s.listRoles},
		{pattern: "GET /api/entries", right: RightRead, partial: partialFiltered, handler: s.listEntries},
		{pattern: "POST /api/entries", right: RightBook, partial: partialFiltered, handler: s.bookEntry},
		{pattern: "GET /api/entries/{id}", right: RightRead, partial: partialFiltered, handler: s.getEntry},
		{pattern: "POST /api/entries/{id}/reverse", right: RightBook, partial: partialFiltered, handler: s.reverseEntry},
		{pattern: "GET /api/years/{year}/chain", right: RightRead, handler: s.verifyChain},
		{pattern: "GET /api/years/{year}/overview", right: RightRead, handler: s.getOverview},
		{pattern: "GET /api/years/{year}/overview.csv", right: RightRead, handler: s.getOverviewCSV},
		{pattern: "GET /api/years/{year}/overview.html", right: RightRead, handler: s.getOverviewPage},
		{pattern: "GET /api/years/{year}/soll-ist.csv", right: RightRead, handler: s.getBudgetCSV},
		{pattern: "GET /api/years/{year}/report", right: RightRead, handler: s.getReport},
		{pattern: "GET /api/years/{year}/closing", right: RightRead, handler: s.getClosing},
		{pattern: "POST /api/years/{year}/close", right: RightClose, handler: s.closeYear},
		{pattern: "POST /api/years/{year}/reopenings", right: RightClose, handler: s.requestReopen},
		{pattern: "POST /api/reopenings/{id}/confirm", anyRight: []string{RightClose, RightConfirm}, handler: s.confirmReopen},
		{pattern: "POST /api/reopenings/{id}/cancel", anyRight: []string{RightClose, RightConfirm}, handler: s.cancelReopen},
		{pattern: "GET /api/approvals", anyRight: approvalRights, partial: partialFiltered, handler: s.listApprovals},
		{pattern: "GET /api/approvals/waiting", anyRight: approvalRights, handler: s.waitingApprovals},
		{pattern: "GET /api/approvals/{id}", anyRight: approvalRights, partial: partialFiltered, handler: s.getApproval},
		{pattern: "POST /api/approvals/{id}/confirm", anyRight: approvalRights, handler: s.confirmApproval},
		{pattern: "POST /api/approvals/{id}/cancel", anyRight: approvalRights, partial: partialFiltered, handler: s.cancelApproval},
		{pattern: "GET /api/years/{year}/audit", right: RightAudit, handler: s.getAudit},
		{pattern: "POST /api/years/{year}/audit/drafts", right: RightAudit, handler: s.createAuditDraft},
		{pattern: "GET /api/years/{year}/audit/report", right: RightRead, handler: s.getAuditReport},
		{pattern: "GET /api/years/{year}/audit/reconciliation", allRights: []string{RightRead, RightAudit}, handler: s.getAuditReconciliation},
		{pattern: "POST /api/years/{year}/audit/reconciliation/record", allRights: []string{RightRead, RightAudit}, handler: s.recordAuditReconciliation},
		{pattern: "GET /api/years/{year}/audit/reconciliation/recorded", allRights: []string{RightRead, RightAudit}, handler: s.getRecordedReconciliation},
		{pattern: "POST /api/audit-drafts/{id}/sign", right: RightAudit, handler: s.signAuditDraft},
		{pattern: "POST /api/audit-drafts/{id}/discard", right: RightAudit, handler: s.discardAuditDraft},
		{pattern: "GET /api/audit-drafts/{id}/report", right: RightAudit, handler: s.getAuditDraftReport},
		{pattern: "GET /api/years/{year}/budgets", right: RightRead, handler: s.listBudgets},
		{pattern: "POST /api/years/{year}/budgets", right: RightClose, handler: s.createBudget},
		{pattern: "GET /api/budgets/{id}", right: RightRead, handler: s.getBudget},
		{pattern: "PUT /api/budgets/{id}/lines", right: RightClose, handler: s.putBudgetLines},
		{pattern: "POST /api/budgets/{id}/adopt", right: RightClose, handler: s.adoptBudget},
		{pattern: "DELETE /api/budgets/{id}", right: RightClose, handler: s.discardBudget},
		{pattern: "GET /api/years/{year}/reserves", right: RightRead, handler: s.listReserves},
		{pattern: "GET /api/years/{year}/reserves.csv", right: RightRead, handler: s.getReservesCSV},
		{pattern: "GET /api/reserves/{id}", right: RightRead, handler: s.getReserve},
		{pattern: "GET /api/reserves/{id}/moves.csv", right: RightRead, handler: s.getReserveMovesCSV},
		{pattern: "POST /api/reserves", right: RightClose, handler: s.createReserve},
		{pattern: "DELETE /api/reserves/{id}", right: RightClose, handler: s.deleteReserve},
		{pattern: "POST /api/reserves/{id}/moves", right: RightClose, handler: s.recordReserveMove},
		{pattern: "POST /api/reserve-moves/{id}/reverse", right: RightClose, handler: s.reverseReserveMove},
		{pattern: "GET /api/drafts", right: RightBook, partial: partialFiltered, handler: s.listDrafts},
		{pattern: "POST /api/drafts", right: RightBook, partial: partialFiltered, handler: s.createDraft},
		{pattern: "GET /api/drafts/{id}", right: RightBook, partial: partialFiltered, handler: s.getDraft},
		{pattern: "PUT /api/drafts/{id}", right: RightBook, partial: partialFiltered, handler: s.updateDraft},
		{pattern: "DELETE /api/drafts/{id}", right: RightBook, partial: partialFiltered, handler: s.deleteDraft},
		{pattern: "GET /api/restore", right: RightRead, partial: partialFiltered, handler: s.getRestore},
		{pattern: "POST /api/restore/ack", right: RightClose, handler: s.ackRestore},
		{pattern: "GET /api/setup", right: RightSetup, handler: s.getSetup},
		{pattern: "PUT /api/setup", right: RightSetup, handler: s.putSetup},
		{pattern: "GET /api/inbox/sources", right: RightRead, handler: s.getInboxSources},
		{pattern: "GET /api/inbox/summary", right: RightRead, handler: s.getInboxSummary},
		{pattern: "POST /api/inbox/sources", allRights: []string{RightRead, RightBook}, handler: s.connectInboxSource},
		{pattern: "POST /api/inbox/fetch", allRights: []string{RightRead, RightBook}, handler: s.fetchInbox},
		{pattern: "GET /api/inbox", right: RightRead, handler: s.listInbox},

		// The decisions of the ledger inbox (F8-ii).
		{pattern: "GET /api/inbox/{n}", right: RightRead, handler: s.getInboxProposal},
		{pattern: "GET /api/inbox/{n}/candidates", right: RightRead, handler: s.getInboxCandidates},
		{pattern: "POST /api/inbox/{n}/book", allRights: []string{RightRead, RightBook}, handler: s.bookInbox},
		{pattern: "POST /api/inbox/{n}/match", allRights: []string{RightRead, RightBook}, handler: s.matchInbox},
		{pattern: "POST /api/inbox/{n}/ignore", allRights: []string{RightRead, RightBook}, handler: s.ignoreInbox},
		{pattern: "POST /api/inbox/{n}/conflict", allRights: []string{RightRead, RightBook}, handler: s.decideInboxConflict},

		// Changing the cutoff and taking back an ignore (F8-ii-b).
		{pattern: "POST /api/inbox/sources/{module}/cutoff", allRights: []string{RightRead, RightBook}, handler: s.changeInboxCutoff},
		{pattern: "POST /api/inbox/{n}/reopen", allRights: []string{RightRead, RightBook}, handler: s.reopenInbox},

		// Taking back a link (F8-ii-e).
		{pattern: "POST /api/inbox/{n}/unlink", allRights: []string{RightRead, RightBook}, handler: s.unlinkInbox},

		// Disconnecting a source (F8-ii-d); connecting it again is POST /api/inbox/sources.
		{pattern: "POST /api/inbox/sources/{module}/disconnect", allRights: []string{RightRead, RightBook}, handler: s.disconnectInboxSource},

		// The import of old records (F1c): never a sub cash box, it books
		// on several accounts.
		{pattern: "POST /api/years/{year}/imports/preview", allRights: []string{RightRead, RightBook}, maxBody: MaxImportBody, handler: s.previewImport},
		{pattern: "POST /api/years/{year}/imports", allRights: []string{RightRead, RightBook}, maxBody: MaxImportBody, handler: s.commitImport},
		{pattern: "GET /api/years/{year}/imports", right: RightRead, handler: s.listImports},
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

// api wraps a route of /api: sign-in configured (503), session (401),
// Origin of writing requests (403, CSRF), right (403), JSON body for POST,
// PUT and PATCH (415) of at most MaxBody or the maxBody of the route (413
// when read). Without the
// right of the route, finanzen.teilkasse opens a partial route: a
// filtered one with the scope of the session (503 core_unavailable when
// the core does not tell it).
func (s *server) api(rt route) http.HandlerFunc {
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
		whole := rt.allows(sess)
		if !whole && (rt.partial == partialDeny || !sess.Has(RightSubCash)) {
			apiError(w, http.StatusForbidden, "forbidden")
			return
		}
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			limit := int64(MaxBody)
			if rt.maxBody > 0 {
				limit = rt.maxBody
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
				apiError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
				return
			}
		}
		var sc scope
		switch {
		case whole:
			sc = everyAccount
		case rt.partial == partialFiltered:
			var err error
			if sc, err = s.subCashScope(r.Context(), sess); err != nil {
				s.fail(w, r, err)
				return
			}
		}
		rt.handler(w, r, sess, sc)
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

// errUnknownDepartment means department_id is no department of the club.
var errUnknownDepartment = errors.New("unknown department")

// errUnconfirmed means a confirmation lacks confirm: true.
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
	var cash *store.CashNegativeError
	var changed *store.CountChangedError
	var failed *store.ChecklistFailedError
	var bank *store.BankMismatchError
	var target *store.TargetCountedError
	switch {
	case errors.Is(err, store.ErrYearOpen):
		apiError(w, http.StatusConflict, "year_open")
	case errors.Is(err, store.ErrSamePerson):
		apiError(w, http.StatusForbidden, "same_person")
	case errors.Is(err, store.ErrNextYearClosed):
		apiError(w, http.StatusConflict, "next_year_closed")
	case errors.Is(err, store.ErrReopeningPending):
		apiError(w, http.StatusConflict, "reopening_pending")
	case errors.Is(err, store.ErrClosingChanged):
		apiError(w, http.StatusConflict, "closing_changed")
	case errors.Is(err, store.ErrReopeningClosed):
		apiError(w, http.StatusConflict, "reopening_closed")
	case errors.Is(err, store.ErrExpired):
		apiError(w, http.StatusConflict, "expired")
	case errors.Is(err, store.ErrApprovalPending):
		apiError(w, http.StatusConflict, "approval_pending")
	case errors.Is(err, store.ErrApprovalClosed):
		apiError(w, http.StatusConflict, "approval_closed")
	case errors.Is(err, store.ErrPayloadMismatch):
		apiError(w, http.StatusConflict, "payload_mismatch")
	case errors.Is(err, store.ErrBudgetDraftExists):
		apiError(w, http.StatusConflict, "budget_draft_exists")
	case errors.Is(err, store.ErrBudgetExists):
		apiError(w, http.StatusConflict, "budget_exists")
	case errors.Is(err, store.ErrTooManyVersions):
		apiError(w, http.StatusConflict, "too_many_versions")
	case errors.Is(err, store.ErrBudgetAdopted):
		apiError(w, http.StatusConflict, "budget_adopted")
	case errors.Is(err, store.ErrBudgetEmpty):
		apiError(w, http.StatusConflict, "budget_empty")
	case errors.Is(err, store.ErrBudgetChanged):
		apiError(w, http.StatusConflict, "budget_changed")
	case errors.Is(err, store.ErrDirectionMismatch):
		apiError(w, http.StatusUnprocessableEntity, "direction_mismatch")
	case errors.Is(err, store.ErrReserveHasMoves):
		apiError(w, http.StatusConflict, "reserve_has_moves")
	case errors.Is(err, store.ErrReserveNegative):
		apiError(w, http.StatusConflict, "reserve_negative")
	case errors.Is(err, store.ErrMoveReversed):
		apiError(w, http.StatusConflict, "move_reversed")
	case errors.Is(err, store.ErrAudited):
		apiError(w, http.StatusConflict, "audited")
	case errors.Is(err, store.ErrDraftOpen):
		apiError(w, http.StatusConflict, "draft_open")
	case errors.Is(err, store.ErrDraftClosed):
		apiError(w, http.StatusConflict, "draft_closed")
	case errors.Is(err, store.ErrFactsChanged):
		apiError(w, http.StatusConflict, "facts_changed")
	case errors.Is(err, store.ErrAlreadySigned):
		apiError(w, http.StatusConflict, "already_signed")
	case errors.Is(err, store.ErrAuditorIsBookkeeper):
		apiError(w, http.StatusConflict, "auditor_is_bookkeeper")
	case errors.As(err, &failed):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "checklist_failed", "keys": failed.Keys})
	case errors.As(err, &bank):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "bank_mismatch", "accounts": bank.Accounts})
	case errors.Is(err, store.ErrChecklistChanged):
		apiError(w, http.StatusConflict, "checklist_changed")
	case errors.Is(err, store.ErrCategoryMissing):
		apiError(w, http.StatusConflict, "category_missing")
	case errors.Is(err, store.ErrCarryCorrection):
		apiError(w, http.StatusConflict, "carry_correction")
	case errors.Is(err, store.ErrCashBoxClosed):
		apiError(w, http.StatusConflict, "cash_box_closed")
	case errors.Is(err, store.ErrOpeningCarried):
		apiError(w, http.StatusConflict, "opening_carried")
	case errors.As(err, &cash):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "cash_negative", "day": cash.Day})
	case errors.As(err, &changed):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "count_changed", "book_cents": changed.BookCents})
	case errors.Is(err, store.ErrNotCounted):
		apiError(w, http.StatusConflict, "not_counted")
	case errors.Is(err, store.ErrCountStale):
		apiError(w, http.StatusConflict, "count_stale")
	case errors.Is(err, store.ErrCashBoxChanged):
		apiError(w, http.StatusConflict, "cash_box_changed")
	case errors.Is(err, store.ErrAccountChanged):
		apiError(w, http.StatusConflict, "account_changed")
	case errors.Is(err, store.ErrSettingChanged):
		apiError(w, http.StatusConflict, "setting_changed")
	case errors.Is(err, store.ErrCountNewYear):
		apiError(w, http.StatusConflict, "count_new_year")
	case errors.As(err, &target):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "target_counted", "day": target.Day})
	case errors.Is(err, store.ErrNotCash):
		apiError(w, http.StatusConflict, "not_cash")
	case errors.Is(err, store.ErrTakingsNegative):
		apiError(w, http.StatusConflict, "takings_negative")
	case errors.Is(err, store.ErrCountOrder):
		apiError(w, http.StatusConflict, "count_order")
	case errors.Is(err, store.ErrDayCounted):
		apiError(w, http.StatusConflict, "day_counted")
	case errors.Is(err, store.ErrRestoreUnconfirmed):
		apiError(w, http.StatusConflict, "restore_unconfirmed")
	case errors.Is(err, store.ErrRestoreNotPending):
		apiError(w, http.StatusConflict, "restore_not_pending")
	case errors.Is(err, errUnconfirmed):
		apiError(w, http.StatusBadRequest, "unconfirmed")
	case errors.Is(err, store.ErrDraftNotFound):
		apiError(w, http.StatusNotFound, "draft_not_found")
	case errors.Is(err, store.ErrTooManyDrafts):
		apiError(w, http.StatusConflict, "too_many_drafts")
	case errors.Is(err, store.ErrOpeningLocked):
		apiError(w, http.StatusConflict, "opening_locked")
	case errors.Is(err, errTooLarge):
		apiError(w, http.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, store.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid")
	case errors.Is(err, store.ErrNotFound):
		apiError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrYearNotFound):
		apiError(w, http.StatusNotFound, "year_not_found")
	case errors.Is(err, store.ErrYearExists):
		apiError(w, http.StatusConflict, "year_exists")
	case errors.Is(err, store.ErrYearNotNext):
		apiError(w, http.StatusConflict, "year_not_next")
	case errors.Is(err, store.ErrCodeExists):
		apiError(w, http.StatusConflict, "code_exists")
	case errors.Is(err, store.ErrTooManyAccounts):
		apiError(w, http.StatusConflict, "too_many_accounts")
	case errors.Is(err, store.ErrKeyExists):
		apiError(w, http.StatusConflict, "key_exists")
	case errors.Is(err, store.ErrTooManyCategories):
		apiError(w, http.StatusConflict, "too_many_categories")
	case errors.Is(err, store.ErrNameExists):
		apiError(w, http.StatusConflict, "name_exists")
	case errors.Is(err, store.ErrDepartmentTaken):
		apiError(w, http.StatusConflict, "department_taken")
	case errors.Is(err, store.ErrTooManyRoles):
		apiError(w, http.StatusConflict, "too_many_roles")
	case errors.Is(err, store.ErrTooManyCostCenters):
		apiError(w, http.StatusConflict, "too_many_cost_centers")
	case errors.Is(err, errUnknownDepartment):
		apiError(w, http.StatusUnprocessableEntity, "unknown_department")
	case errors.Is(err, store.ErrUnknownAccount):
		apiError(w, http.StatusUnprocessableEntity, "unknown_account")
	case errors.Is(err, store.ErrAccountInactive):
		apiError(w, http.StatusConflict, "account_inactive")
	case errors.Is(err, store.ErrYearNotOpen):
		apiError(w, http.StatusUnprocessableEntity, "year_not_open")
	case errors.Is(err, store.ErrYearClosed):
		apiError(w, http.StatusConflict, "year_closed")
	case errors.Is(err, store.ErrIsReversal):
		apiError(w, http.StatusConflict, "is_reversal")
	case errors.Is(err, store.ErrAlreadyReversed):
		apiError(w, http.StatusConflict, "already_reversed")
	case errors.Is(err, store.ErrUnknownCategory):
		apiError(w, http.StatusUnprocessableEntity, "unknown_category")
	case errors.Is(err, store.ErrCategoryInactive):
		apiError(w, http.StatusUnprocessableEntity, "category_inactive")
	case errors.Is(err, store.ErrCategoryDirection):
		apiError(w, http.StatusUnprocessableEntity, "category_direction")
	case errors.Is(err, store.ErrUnknownCostCenter):
		apiError(w, http.StatusUnprocessableEntity, "unknown_cost_center")
	case errors.Is(err, store.ErrCostCenterInactive):
		apiError(w, http.StatusUnprocessableEntity, "cost_center_inactive")
	case errors.Is(err, errUnknownRole):
		apiError(w, http.StatusUnprocessableEntity, "unknown_role")
	case errors.Is(err, errCoreUnavailable):
		s.log.WarnContext(r.Context(), "core unavailable", "route", r.Pattern)
		apiError(w, http.StatusServiceUnavailable, "core_unavailable")
	default:
		s.log.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "err", err)
		apiError(w, http.StatusInternalServerError, "internal")
	}
}
