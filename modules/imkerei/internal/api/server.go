// Package api is the HTTP surface of the module: the web UI (package
// webui), the sign-in routes, the REST API under /api in the shapes of Stockkarte and
// the endpoints /vos/* for the core.
package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/modules/imkerei/internal/files"
	"github.com/vereinos/vereinos/modules/imkerei/internal/places"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
	"github.com/vereinos/vereinos/modules/imkerei/internal/ui"
	"github.com/vereinos/vereinos/modules/imkerei/internal/webui"
	"github.com/vereinos/vereinos/sdk/vosauth"
)

// MapConfig is the tile server the browser loads the map from.
type MapConfig struct {
	// Tiles is the URL with {z}, {x} and {y}.
	Tiles string
	// Origin of Tiles, for the CSP of the UI.
	Origin string
	// Attribution is plain text for a tile server of one's own; empty is
	// the credit of OpenStreetMap in the UI.
	Attribution string
}

// GeocoderConfig is the address search online (Nominatim) the browser
// sends a search to on a click.
type GeocoderConfig struct {
	// URL is the base URL without a trailing "/"; the browser asks
	// <URL>/search.
	URL string
	// Origin of URL, for the CSP of the UI.
	Origin string
}

// The rights of the module (provides.rights in module.json).
const (
	RightRead  = "imkerei.staende.lesen"
	RightWrite = "imkerei.staende.schreiben"
	// RightRecords is for the data of the medicine record.
	RightRecords = "imkerei.nachweise.drucken"
	// RightHelp is the guest right: it works only at apiaries shared with
	// the account, on the routes of helperRoute.
	RightHelp = "imkerei.helfen"
	// RightSales is for sales, customers and the sales part of the trace,
	// also for reading; never a guest right (E3).
	RightSales = "imkerei.verkauf"
)

// MaxBody bounds the body of a request to /api.
const MaxBody = 64 << 10

// Store is what the handlers need from the database (*store.Store).
type Store interface {
	Ping(ctx context.Context) error
	Location() *time.Location
	Role(ctx context.Context, actor store.Actor, id string) (store.Role, error)
	Apiaries(ctx context.Context, actor store.Actor) ([]store.Apiary, error)
	HasShares(ctx context.Context, sub string) (bool, error)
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
	SplitHive(ctx context.Context, actor store.Actor, id string, in store.SplitInput) (store.SplitResult, error)
	UndoSplit(ctx context.Context, actor store.Actor, id, split string, force bool) error
	MoveHives(ctx context.Context, actor store.Actor, hiveIDs []string, to string, date time.Time, notes *string) ([]store.Move, error)
	HiveMoves(ctx context.Context, actor store.Actor, id string) ([]store.Move, error)
	UndoMove(ctx context.Context, actor store.Actor, hiveID, moveID string) error
	YearReport(ctx context.Context, actor store.Actor, p store.YearPeriod) (store.YearReport, error)
	Queens(ctx context.Context, actor store.Actor, f store.QueenFilter) ([]store.Queen, error)
	Queen(ctx context.Context, actor store.Actor, id string) (store.Queen, error)
	QueenHistory(ctx context.Context, actor store.Actor, id string) (store.Queen, []store.QueenEvent, error)
	HiveQueenHistory(ctx context.Context, actor store.Actor, id string) ([]store.HiveQueen, error)
	CreateQueen(ctx context.Context, actor store.Actor, q store.Queen) (store.Queen, error)
	UpdateQueen(ctx context.Context, actor store.Actor, id string, change func(*store.Queen) error) (store.Queen, error)
	DeleteQueen(ctx context.Context, actor store.Actor, id string) error
	TransferQueen(ctx context.Context, actor store.Actor, id string, m store.QueenMove) (store.Queen, []store.QueenEvent, error)
	Inspections(ctx context.Context, actor store.Actor, f store.InspectionFilter) ([]store.Inspection, error)
	Inspection(ctx context.Context, actor store.Actor, id string) (store.Inspection, error)
	CompletedInspections(ctx context.Context, actor store.Actor, hiveID string, limit int) ([]store.Inspection, error)
	CreateInspection(ctx context.Context, actor store.Actor, in store.Inspection) (store.Inspection, error)
	UpdateInspection(ctx context.Context, actor store.Actor, id string, change func(*store.Inspection) error) (store.Inspection, error)
	DeleteInspection(ctx context.Context, actor store.Actor, id string, o store.DeleteOptions) error
	Actions(ctx context.Context, actor store.Actor, f store.ActionFilter) ([]store.Action, error)
	CreateActionOnce(ctx context.Context, actor store.Actor, a store.Action) (store.Action, bool, error)
	UpdateAction(ctx context.Context, actor store.Actor, id string, change func(*store.Action) error) (store.Action, error)
	DeleteAction(ctx context.Context, actor store.Actor, id string) error
	Harvests(ctx context.Context, actor store.Actor, f store.HarvestFilter) ([]store.Harvest, error)
	Harvest(ctx context.Context, actor store.Actor, id string) (store.Harvest, error)
	CreateHarvestOnce(ctx context.Context, actor store.Actor, in store.HarvestInput) (store.Harvest, bool, error)
	UpdateHarvest(ctx context.Context, actor store.Actor, id string, hives []store.HarvestHiveInput, change func(*store.Harvest) error) (store.Harvest, error)
	SetHarvestWeight(ctx context.Context, actor store.Actor, id string, weight float64, unit string) (store.Harvest, error)
	FinalizeHarvest(ctx context.Context, actor store.Actor, id string) (store.Harvest, error)
	ReopenHarvest(ctx context.Context, actor store.Actor, id string) (store.Harvest, error)
	DeleteHarvest(ctx context.Context, actor store.Actor, id string) error
	Batches(ctx context.Context, actor store.Actor, apiary string) ([]store.Batch, error)
	Batch(ctx context.Context, actor store.Actor, id string) (store.Batch, error)
	CreateBatch(ctx context.Context, actor store.Actor, id, apiary, name string, hiveIDs []string) (store.Batch, error)
	UpdateBatch(ctx context.Context, actor store.Actor, id string, name *string) (store.Batch, error)
	ReorderBatch(ctx context.Context, actor store.Actor, id string, orders []store.HiveOrder) (store.Batch, error)
	StartBatch(ctx context.Context, actor store.Actor, id string) (store.Batch, error)
	DeleteBatch(ctx context.Context, actor store.Actor, id string) error
	CurrentBatchHive(ctx context.Context, actor store.Actor, id string) (store.BatchCurrent, error)
	SkipBatchHive(ctx context.Context, actor store.Actor, id string, skip store.BatchSkip) (*store.BatchCurrent, error)
	CancelBatchHive(ctx context.Context, actor store.Actor, id, hiveID string) (store.Batch, error)
	InspectBatchHive(ctx context.Context, actor store.Actor, id string, in store.Inspection) (store.Inspection, *store.BatchCurrent, error)
	QuickChecks(ctx context.Context, actor store.Actor, f store.QuickCheckFilter) ([]store.QuickCheck, error)
	QuickCheck(ctx context.Context, actor store.Actor, id string) (store.QuickCheck, error)
	CreateQuickCheck(ctx context.Context, actor store.Actor, c store.QuickCheck) (store.QuickCheck, error)
	DeleteQuickCheck(ctx context.Context, actor store.Actor, id string) error
	VarroaCounts(ctx context.Context, actor store.Actor, f store.VarroaCountFilter) ([]store.VarroaCount, error)
	VarroaCount(ctx context.Context, actor store.Actor, id string) (store.VarroaCount, error)
	CreateVarroaCount(ctx context.Context, actor store.Actor, c store.VarroaCount) (store.VarroaCount, error)
	DeleteVarroaCount(ctx context.Context, actor store.Actor, id string) error
	VarroaStatus(ctx context.Context, actor store.Actor, now time.Time) ([]store.VarroaHiveStatus, error)
	VarroaThresholds(ctx context.Context, sub string) (store.VarroaThresholds, error)
	ApiaryVarroaThresholds(ctx context.Context, actor store.Actor, id string) (store.VarroaThresholds, error)
	SetVarroaThresholds(ctx context.Context, sub string, months [12]store.VarroaMonth) (store.VarroaThresholds, error)
	ResetVarroaThresholds(ctx context.Context, sub string) (store.VarroaThresholds, error)
	Round(ctx context.Context, actor store.Actor, apiary string) (store.Round, error)
	FeedTypes(ctx context.Context, actor store.Actor, apiary string) ([]store.UserFeedType, error)
	CreateFeedType(ctx context.Context, actor store.Actor, t store.UserFeedType) (store.UserFeedType, error)
	UpdateFeedType(ctx context.Context, actor store.Actor, id string, change func(*store.UserFeedType) error) (store.UserFeedType, error)
	DeleteFeedType(ctx context.Context, actor store.Actor, id string) error
	TreatmentProducts(ctx context.Context, actor store.Actor, apiary string) ([]store.TreatmentProduct, error)
	CreateTreatmentProduct(ctx context.Context, actor store.Actor, p store.TreatmentProduct) (store.TreatmentProduct, error)
	UpdateTreatmentProduct(ctx context.Context, actor store.Actor, id string, change func(*store.TreatmentProduct) error) (store.TreatmentProduct, error)
	DeleteTreatmentProduct(ctx context.Context, actor store.Actor, id string) error
	StockItems(ctx context.Context, actor store.Actor, includeArchived bool, category string) ([]store.StockItem, error)
	CreateStockItem(ctx context.Context, actor store.Actor, in store.NewStockItem) (store.StockItem, error)
	UpdateStockItem(ctx context.Context, actor store.Actor, id string, c store.StockItemChange) (store.StockItem, error)
	DeleteStockItem(ctx context.Context, actor store.Actor, id string) error
	StockMovements(ctx context.Context, actor store.Actor, id string) ([]store.StockMovement, error)
	CreateStockMovement(ctx context.Context, actor store.Actor, id string, m store.StockMovement) (store.StockMovement, error)
	StockLots(ctx context.Context, actor store.Actor, id string) ([]store.StockLot, error)
	KeeperTreatmentLots(ctx context.Context, actor store.Actor, apiaryID, productID string) (string, []store.StockLot, error)
	MedicineRecords(ctx context.Context, actor store.Actor, from, to time.Time) (store.MedicineRecords, error)
	KeeperProfile(ctx context.Context, sub string) (*store.KeeperProfile, error)
	PutKeeperProfile(ctx context.Context, sub string, p store.KeeperProfile) (*store.KeeperProfile, error)
	Members(ctx context.Context, actor store.Actor, id string) ([]store.Member, error)
	AddMember(ctx context.Context, actor store.Actor, id, sub string, role store.Role) (store.Member, error)
	UpdateMember(ctx context.Context, actor store.Actor, id, memberID string, role store.Role) (store.Member, error)
	RemoveMember(ctx context.Context, actor store.Actor, id, memberID string) error
	LeaveApiary(ctx context.Context, sub, id string) error
	HoneyLots(ctx context.Context, actor store.Actor, f store.HoneyLotFilter) ([]store.HoneyLot, error)
	HoneyLot(ctx context.Context, actor store.Actor, id string) (store.HoneyLot, error)
	CreateHoneyLot(ctx context.Context, actor store.Actor, l store.HoneyLot, harvestIDs []string) (store.HoneyLot, error)
	UpdateHoneyLot(ctx context.Context, actor store.Actor, id string, harvestIDs []string, change func(*store.HoneyLot) error) (store.HoneyLot, error)
	DeleteHoneyLot(ctx context.Context, actor store.Actor, id string) error
	ConfirmWithdrawal(ctx context.Context, actor store.Actor, id, note string) (store.HoneyLot, error)
	SuggestLotNumber(ctx context.Context, actor store.Actor, honeyType string, harvestDate time.Time) (string, error)
	CreateFillings(ctx context.Context, actor store.Actor, id string, in store.FillingInput) (store.HoneyLot, []store.StockWarning, error)
	DeleteFilling(ctx context.Context, actor store.Actor, id string) (store.HoneyLot, error)
	Trace(ctx context.Context, actor store.Actor, id string) (store.LotTrace, error)
	JarTypes(ctx context.Context, actor store.Actor) ([]store.JarType, error)
	CreateJarType(ctx context.Context, actor store.Actor, j store.JarType) (store.JarType, error)
	UpdateJarType(ctx context.Context, actor store.Actor, id string, parts []store.JarTypePart, change func(*store.JarType) error) (store.JarType, error)
	DeleteJarType(ctx context.Context, actor store.Actor, id string) error
	SaleProducts(ctx context.Context, actor store.Actor) ([]store.SaleProduct, error)
	SetSalePrice(ctx context.Context, actor store.Actor, id string, price *int64, vat *int) (store.SaleProduct, error)
	SalesSettings(ctx context.Context, actor store.Actor) (bool, error)
	PutSalesSettings(ctx context.Context, actor store.Actor, commercial bool) (bool, error)
	DatevSettings(ctx context.Context, actor store.Actor) (store.DatevSettings, error)
	PutDatevSettings(ctx context.Context, actor store.Actor, in store.DatevSettings) (store.DatevSettings, error)
	CreateSale(ctx context.Context, actor store.Actor, in store.SaleInput) (store.Sale, []store.StockWarning, bool, error)
	Sales(ctx context.Context, actor store.Actor, from, to *time.Time, limit int) ([]store.Sale, bool, error)
	SalesSummary(ctx context.Context, actor store.Actor, year int) (store.SalesSummary, error)
	Sale(ctx context.Context, actor store.Actor, id string) (store.Sale, error)
	ReverseSale(ctx context.Context, actor store.Actor, id string) (store.Sale, error)
	SaleTrace(ctx context.Context, actor store.Actor, lot string) ([]store.SaleTraceLine, error)
	Customers(ctx context.Context, actor store.Actor) ([]store.Customer, error)
	Customer(ctx context.Context, actor store.Actor, id string) (store.Customer, error)
	CreateCustomer(ctx context.Context, actor store.Actor, c store.Customer) (store.Customer, error)
	UpdateCustomer(ctx context.Context, actor store.Actor, id string, change func(*store.Customer) error) (store.Customer, error)
	DeleteCustomer(ctx context.Context, actor store.Actor, id string) (store.CustomerDeletion, error)
	CustomerExport(ctx context.Context, actor store.Actor, id string) (store.Customer, []store.Sale, error)
	Export(ctx context.Context, sub string) (store.Export, error)
	HiveExport(ctx context.Context, actor store.Actor, columns []string, cursor string, limit int) (store.ExportPage, error)
	MedicineExport(ctx context.Context, actor store.Actor, columns []string, cursor string, limit int, name func(sub string) (string, bool)) (store.ExportPage, error)
	Erase(ctx context.Context, sub string) error
	AttachmentTarget(ctx context.Context, actor store.Actor, kind, id string) error
	CreateAttachment(ctx context.Context, actor store.Actor, kind, id string, a store.Attachment, quota store.AttachmentQuota) (store.Attachment, error)
	Attachments(ctx context.Context, actor store.Actor, kind, id string) ([]store.Attachment, error)
	Attachment(ctx context.Context, actor store.Actor, kind, id, attID string) (store.Attachment, error)
	DeleteAttachment(ctx context.Context, actor store.Actor, kind, id, attID string) error
	ExportAttachment(ctx context.Context, sub, id string) (store.Attachment, error)
	Tasks(ctx context.Context, actor store.Actor, apiary string) ([]store.Task, error)
	UpdateTask(ctx context.Context, actor store.Actor, id string, c store.TaskChange) (store.Task, error)
	CreateHarvestTask(ctx context.Context, actor store.Actor, hive, kind, harvestID, due string) (store.Task, bool, error)
	TaskSettings(ctx context.Context, sub string) (bool, error)
	SetTaskSettings(ctx context.Context, sub string, notify bool) error
	files.Store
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
	// CorePublicURL is the public address of the core (VOS_OIDC_ISSUER);
	// GET /api/me hands it to the UI as coreUrl for the top bar.
	CorePublicURL string
	// Map is the tile server of the map; nil is "off" (IMKEREI_MAP_TILES).
	Map *MapConfig
	// Geocoder is the address search online; nil is "off"
	// (IMKEREI_GEOCODER, also off without a map).
	Geocoder *GeocoderConfig
	// Places is the index of the place search on the map; nil is the
	// embedded one (places.Default).
	Places *places.Index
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
	// Now is the clock of the printed medicine record and the varroa
	// status; nil is time.Now.
	Now func() time.Time
	// Files is the storage of receipts in the volume; nil answers 503 on
	// their routes.
	Files *files.Dir
	// Uploads are the limits of receipts; zero values take the defaults.
	Uploads UploadLimits
}

type server struct {
	Config
	log   *slog.Logger
	slots *uploadSlots
}

// uiCSP is the CSP of the shell: the core from its public address (as
// coreUrl of GET /api/me), the tiles from the map, the address search
// from the geocoder.
func uiCSP(corePublicURL string, m *MapConfig, g *GeocoderConfig) string {
	tiles, geocoder := "", ""
	if m != nil {
		tiles = m.Origin
	}
	if g != nil {
		geocoder = g.Origin
	}
	return webui.CSP(origin(corePublicURL), tiles, geocoder)
}

// origin is scheme://host of a URL, or "" when there is none.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// New returns the handler of the module.
func New(cfg Config) http.Handler {
	s := &server{Config: cfg, log: cfg.Logger}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.Now == nil {
		s.Now = time.Now
	}
	s.Uploads = s.Uploads.withDefaults(s.Files)
	s.slots = newUploadSlots()
	if s.UI == nil {
		s.UI = webui.Handler(uiCSP(s.CorePublicURL, s.Map, s.Geocoder))
	}
	mux := http.NewServeMux()
	// The shell, its assets and the app routes; reserved paths answer 404.
	mux.Handle("/", s.UI)
	mux.HandleFunc("GET /login", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Login }))
	mux.HandleFunc("GET /callback", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Callback }))
	mux.HandleFunc("POST /logout", s.signIn(func(m *session.Manager) http.HandlerFunc { return m.Logout }))

	mux.HandleFunc("/api/", s.api(func(w http.ResponseWriter, r *http.Request, _ *session.Session) {
		writeError(w, http.StatusNotFound, "Cannot "+r.Method+" route")
	}))
	mux.HandleFunc("GET /api/me", s.apiAnyRight(s.me, RightRead, RightHelp, RightSales))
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
	mux.HandleFunc("POST /api/hives/{id}/split", s.api(s.splitHive))
	mux.HandleFunc("DELETE /api/hives/{id}/splits/{splitId}", s.api(s.undoSplit))
	mux.HandleFunc("POST /api/hives/moves", s.api(s.moveHives))
	mux.HandleFunc("GET /api/hives/{id}/moves", s.api(s.listMoves))
	mux.HandleFunc("DELETE /api/hives/{id}/moves/{moveId}", s.api(s.undoMove))
	mux.HandleFunc("GET /api/queens", s.api(s.listQueens))
	mux.HandleFunc("POST /api/queens", s.api(s.createQueen))
	mux.HandleFunc("GET /api/queens/hive/{hiveId}/history", s.api(s.hiveQueenHistory))
	mux.HandleFunc("GET /api/queens/{id}", s.api(s.getQueen))
	mux.HandleFunc("PATCH /api/queens/{id}", s.api(s.updateQueen))
	mux.HandleFunc("DELETE /api/queens/{id}", s.api(s.deleteQueen))
	mux.HandleFunc("GET /api/queens/{id}/history", s.api(s.queenHistory))
	mux.HandleFunc("POST /api/queens/{id}/transfer", s.api(s.transferQueen))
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
	mux.HandleFunc("GET /api/harvests", s.api(s.listHarvests))
	mux.HandleFunc("POST /api/harvests", s.api(s.createHarvest))
	mux.HandleFunc("GET /api/harvests/{id}", s.api(s.getHarvest))
	mux.HandleFunc("PUT /api/harvests/{id}", s.api(s.updateHarvest))
	mux.HandleFunc("DELETE /api/harvests/{id}", s.api(s.deleteHarvest))
	mux.HandleFunc("PUT /api/harvests/{id}/weight", s.api(s.setHarvestWeight))
	mux.HandleFunc("POST /api/harvests/{id}/finalize", s.apiNoBody(s.finalizeHarvest))
	mux.HandleFunc("POST /api/harvests/{id}/reopen", s.apiNoBody(s.reopenHarvest))
	mux.HandleFunc("GET /api/batch-inspections", s.api(s.listBatches))
	mux.HandleFunc("POST /api/batch-inspections", s.api(s.createBatch))
	mux.HandleFunc("GET /api/batch-inspections/{id}", s.api(s.getBatch))
	mux.HandleFunc("PATCH /api/batch-inspections/{id}", s.api(s.updateBatch))
	mux.HandleFunc("DELETE /api/batch-inspections/{id}", s.api(s.deleteBatch))
	mux.HandleFunc("PATCH /api/batch-inspections/{id}/reorder", s.api(s.reorderBatch))
	mux.HandleFunc("POST /api/batch-inspections/{id}/start", s.apiNoBody(s.startBatch))
	mux.HandleFunc("GET /api/batch-inspections/{id}/current", s.api(s.currentBatchHive))
	mux.HandleFunc("POST /api/batch-inspections/{id}/skip", s.apiNoBody(s.skipBatchHive))
	mux.HandleFunc("DELETE /api/batch-inspections/{id}/hives/{hiveId}", s.api(s.cancelBatchHive))
	mux.HandleFunc("POST /api/batch-inspections/{id}/inspect", s.api(s.inspectBatchHive))
	mux.HandleFunc("GET /api/quick-checks", s.api(s.listQuickChecks))
	mux.HandleFunc("POST /api/quick-checks", s.api(s.createQuickCheck))
	mux.HandleFunc("GET /api/quick-checks/{id}", s.api(s.getQuickCheck))
	mux.HandleFunc("DELETE /api/quick-checks/{id}", s.api(s.deleteQuickCheck))
	mux.HandleFunc("GET /api/varroa-counts", s.api(s.listVarroaCounts))
	mux.HandleFunc("POST /api/varroa-counts", s.api(s.createVarroaCount))
	mux.HandleFunc("GET /api/varroa-counts/{id}", s.api(s.getVarroaCount))
	mux.HandleFunc("DELETE /api/varroa-counts/{id}", s.api(s.deleteVarroaCount))
	mux.HandleFunc("GET /api/varroa/status", s.api(s.varroaStatus))
	// Without apiaryId the own thresholds; the handler asks for the right
	// to write then.
	mux.HandleFunc("GET /api/varroa/thresholds", s.api(s.getVarroaThresholds))
	mux.HandleFunc("PUT /api/varroa/thresholds", s.apiRight(RightWrite, s.putVarroaThresholds))
	mux.HandleFunc("POST /api/varroa/thresholds/reset", s.apiWith(RightWrite, bodyOptional, s.resetVarroaThresholds))
	mux.HandleFunc("GET /api/today/round/{apiaryId}", s.api(s.round))
	mux.HandleFunc("GET /api/users/feed-types", s.api(s.listFeedTypes))
	mux.HandleFunc("POST /api/users/feed-types", s.api(s.createFeedType))
	mux.HandleFunc("PUT /api/users/feed-types/{id}", s.api(s.updateFeedType))
	mux.HandleFunc("DELETE /api/users/feed-types/{id}", s.api(s.deleteFeedType))
	mux.HandleFunc("GET /api/treatment-products", s.api(s.listProducts))
	mux.HandleFunc("POST /api/treatment-products", s.api(s.createProduct))
	mux.HandleFunc("PUT /api/treatment-products/{id}", s.api(s.updateProduct))
	mux.HandleFunc("DELETE /api/treatment-products/{id}", s.api(s.deleteProduct))
	mux.HandleFunc("GET /api/veterinary-medicines", s.api(s.listMedicines))
	mux.HandleFunc("GET /api/inventory/items", s.api(s.listItems))
	mux.HandleFunc("POST /api/inventory/items", s.api(s.createItem))
	mux.HandleFunc("PATCH /api/inventory/items/{id}", s.api(s.updateItem))
	mux.HandleFunc("DELETE /api/inventory/items/{id}", s.api(s.deleteItem))
	mux.HandleFunc("GET /api/inventory/items/{id}/movements", s.api(s.listMovements))
	mux.HandleFunc("POST /api/inventory/items/{id}/movements", s.api(s.createMovement))
	mux.HandleFunc("GET /api/inventory/items/{id}/lots", s.api(s.listLots))
	mux.HandleFunc("GET /api/inventory/medicine-records", s.apiRight(RightRecords, s.medicineRecords))
	mux.HandleFunc("GET /api/inventory/medicine-records/{year}/print", s.apiRight(RightRecords, s.printMedicineRecord))
	mux.HandleFunc("GET /api/inventory/medicine-records/{year}/csv", s.apiRight(RightRecords, s.medicineRecordCSV))
	// The year report covers the own apiaries only, never helpers.
	mux.HandleFunc("GET /api/reports/year", s.apiRight(RightRead, s.yearReport))
	mux.HandleFunc("GET /api/reports/year/print", s.apiRight(RightRead, s.printYearReport))
	mux.HandleFunc("GET /api/reports/year/csv", s.apiRight(RightRead, s.yearReportCSV))
	// The keeper data is for the head of the own record only.
	mux.HandleFunc("GET /api/users/keeper-profile", s.apiRight(RightRecords, s.getKeeperProfile))
	mux.HandleFunc("PUT /api/users/keeper-profile", s.apiRight(RightRecords, s.putKeeperProfile))
	mux.HandleFunc("GET /api/apiaries/{id}/treatment-lots", s.apiRight(RightWrite, s.keeperLots))
	// Honey is the keeper's own: the write right also for reading, never
	// for helpers (helperRoutes).
	mux.HandleFunc("GET /api/honey/lots", s.apiRight(RightWrite, s.listHoneyLots))
	mux.HandleFunc("POST /api/honey/lots", s.apiRight(RightWrite, s.createHoneyLot))
	mux.HandleFunc("GET /api/honey/lots/{id}", s.apiRight(RightWrite, s.getHoneyLot))
	mux.HandleFunc("PATCH /api/honey/lots/{id}", s.apiRight(RightWrite, s.updateHoneyLot))
	mux.HandleFunc("DELETE /api/honey/lots/{id}", s.apiRight(RightWrite, s.deleteHoneyLot))
	mux.HandleFunc("POST /api/honey/lots/{id}/withdrawal-ack", s.apiRight(RightWrite, s.confirmWithdrawal))
	mux.HandleFunc("GET /api/honey/lots/{id}/trace", s.apiRight(RightWrite, s.traceLot))
	mux.HandleFunc("GET /api/honey/lots/{id}/trace/print", s.apiRight(RightWrite, s.printHoneyTrace))
	mux.HandleFunc("GET /api/honey/lots/{id}/trace/csv", s.apiRight(RightWrite, s.honeyTraceCSV))
	mux.HandleFunc("GET /api/honey/lots/{id}/labels", s.apiRight(RightWrite, s.honeyLabels))
	mux.HandleFunc("POST /api/honey/lots/{id}/fillings", s.apiRight(RightWrite, s.createFillings))
	mux.HandleFunc("DELETE /api/honey/fillings/{id}", s.apiRight(RightWrite, s.deleteFilling))
	mux.HandleFunc("GET /api/honey/lot-number", s.apiRight(RightWrite, s.suggestLotNumber))
	mux.HandleFunc("GET /api/honey/jar-types", s.apiRight(RightWrite, s.listJarTypes))
	mux.HandleFunc("POST /api/honey/jar-types", s.apiRight(RightWrite, s.createJarType))
	mux.HandleFunc("PATCH /api/honey/jar-types/{id}", s.apiRight(RightWrite, s.updateJarType))
	mux.HandleFunc("DELETE /api/honey/jar-types/{id}", s.apiRight(RightWrite, s.deleteJarType))
	// Sales are the keeper's own (E2): their right also for reading, never
	// for helpers (helperRoutes).
	mux.HandleFunc("GET /api/sales/products", s.apiRight(RightSales, s.listSaleProducts))
	mux.HandleFunc("PUT /api/sales/products/{itemId}", s.apiRight(RightSales, s.putSaleProduct))
	mux.HandleFunc("GET /api/sales/settings", s.apiRight(RightSales, s.getSalesSettings))
	mux.HandleFunc("PUT /api/sales/settings", s.apiRight(RightSales, s.putSalesSettings))
	mux.HandleFunc("GET /api/sales", s.apiRight(RightSales, s.listSales))
	mux.HandleFunc("POST /api/sales", s.apiRight(RightSales, s.createSale))
	mux.HandleFunc("GET /api/sales/trace", s.apiRight(RightSales, s.saleTrace))
	mux.HandleFunc("GET /api/sales/csv", s.apiRight(RightSales, s.salesCSV))
	mux.HandleFunc("GET /api/sales/summary", s.apiRight(RightSales, s.salesSummary))
	mux.HandleFunc("GET /api/sales/datev/settings", s.apiRight(RightSales, s.getDatevSettings))
	mux.HandleFunc("PUT /api/sales/datev/settings", s.apiRight(RightSales, s.putDatevSettings))
	mux.HandleFunc("GET /api/sales/datev", s.apiRight(RightSales, s.salesDatev))
	mux.HandleFunc("GET /api/sales/{id}", s.apiRight(RightSales, s.getSale))
	mux.HandleFunc("PATCH /api/sales/{id}", salesImmutable)
	mux.HandleFunc("DELETE /api/sales/{id}", salesImmutable)
	mux.HandleFunc("POST /api/sales/{id}/reverse", s.apiWith(RightSales, bodyOptional, s.reverseSale))
	mux.HandleFunc("GET /api/customers", s.apiRight(RightSales, s.listCustomers))
	mux.HandleFunc("POST /api/customers", s.apiRight(RightSales, s.createCustomer))
	mux.HandleFunc("GET /api/customers/{id}", s.apiRight(RightSales, s.getCustomer))
	mux.HandleFunc("PATCH /api/customers/{id}", s.apiRight(RightSales, s.updateCustomer))
	mux.HandleFunc("DELETE /api/customers/{id}", s.apiRight(RightSales, s.deleteCustomer))
	mux.HandleFunc("GET /api/customers/{id}/export", s.apiRight(RightSales, s.exportCustomer))
	// Receipts are the keeper's own like honey: the write right also for
	// reading, never for helpers.
	for _, t := range attachmentTargets {
		mux.HandleFunc("GET "+t.path, s.apiRight(RightWrite, s.listAttachments(t.kind)))
		mux.HandleFunc("POST "+t.path, s.apiUpload(s.uploadAttachment(t.kind)))
		mux.HandleFunc("GET "+t.path+"/{attId}", s.apiRight(RightWrite, s.getAttachment(t.kind)))
		mux.HandleFunc("DELETE "+t.path+"/{attId}", s.apiRight(RightWrite, s.deleteAttachment(t.kind)))
	}
	mux.HandleFunc("GET /api/apiaries/{id}/members", s.api(s.listMembers))
	mux.HandleFunc("POST /api/apiaries/{id}/members", s.api(s.addMember))
	mux.HandleFunc("PATCH /api/apiaries/{id}/members/{memberId}", s.api(s.updateMember))
	mux.HandleFunc("DELETE /api/apiaries/{id}/members/{memberId}", s.api(s.removeMember))
	// Leaving only takes access away; the read right is enough.
	mux.HandleFunc("DELETE /api/apiaries/{id}/members/me", s.apiRight(RightRead, s.leaveApiary))
	// The choice of helpers is for those who may share apiaries.
	mux.HandleFunc("GET /api/directory", s.apiRight(RightWrite, s.listDirectory))
	mux.HandleFunc("GET /api/places", s.api(s.searchPlaces))
	mux.HandleFunc("GET /api/tasks", s.api(s.listTasks))
	mux.HandleFunc("POST /api/tasks", s.api(s.createTask))
	mux.HandleFunc("PATCH /api/tasks/{id}", s.api(s.updateTask))
	// The setting is the keeper's own: notifications go to keepers only.
	mux.HandleFunc("GET /api/tasks/settings", s.api(s.getTaskSettings))
	mux.HandleFunc("PUT /api/tasks/settings", s.api(s.putTaskSettings))

	// The token is checked before any routing below /vos/, so wrong
	// methods and unknown paths without a valid token get the same 401 as
	// everything else; with one, the answers of vos-error.v1.
	vos := http.NewServeMux()
	vos.HandleFunc("/vos/health", vosMethod(http.MethodGet, s.health))
	vos.HandleFunc("/vos/export", vosMethod(http.MethodGet, s.export))
	vos.HandleFunc("/vos/export/files/{id}", vosMethod(http.MethodGet, s.exportFile))
	vos.HandleFunc("/vos/erase", vosMethod(http.MethodPost, s.erase))
	vos.HandleFunc("/vos/records", vosMethod(http.MethodGet, s.records))
	vos.HandleFunc("/vos/club-export/{kind}", vosMethod(http.MethodGet, s.clubExport))
	vos.HandleFunc("/vos/mcp-tool/{name}", vosMethod(http.MethodGet, s.mcpTool))
	vos.HandleFunc("/vos/", func(w http.ResponseWriter, r *http.Request) {
		vosError(w, http.StatusNotFound, "not_found")
	})
	mux.Handle("/vos/", s.Calls.Wrap(vos))
	return s.logged(mux)
}

// statusWriter remembers the status of the answer: for the log, and
// apiWith collects files only after a write that succeeded.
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

// Unwrap lets http.ResponseController reach the connection: an upload
// sets its own deadlines.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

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

// signIn routes to a handler of the session manager, or answers 503 when
// sign-in is not configured.
func (s *server) signIn(h func(*session.Manager) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Sessions == nil {
			ui.Render(w, r, http.StatusServiceUnavailable, ui.PageNotConfigured, codeNotConfigured)
			return
		}
		h(s.Sessions)(w, r)
	}
}

const codeNotConfigured = "sign_in_not_configured"

// api wraps a handler of /api: sign-in configured (503), session (401),
// Origin of writing requests (403, CSRF), the account the offline queue
// names (412), right for the method (403), JSON body for POST, PATCH and
// PUT (415) at most MaxBody long.
func (s *server) api(h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
	return s.apiRight("", h)
}

// apiRight is api with the right given instead of taken from the method;
// "" takes it from the method.
func (s *server) apiRight(need string, h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
	return s.apiWith(need, bodyJSON, h)
}

// apiNoBody is api for a POST whose body may be empty, such as the start
// or skip of a batch inspection: an empty body needs no Content-Type. A
// body still must be JSON; the handler decides whether it reads it.
func (s *server) apiNoBody(h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
	return s.apiWith("", bodyOptional, h)
}

// apiUpload is api for the upload of a receipt: the write right,
// multipart/form-data (415 otherwise) and no JSON size limit; the
// handler sets its own.
func (s *server) apiUpload(h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
	return s.apiWith(RightWrite, bodyMultipart, h)
}

// apiAnyRight wraps a GET of /api that needs one of rights: sign-in
// configured (503), session (401), the account the offline queue names
// (412), one of the rights (403). GET /api/me uses it: it hands out no
// data of apiaries or sales, and the UI cannot start without it.
func (s *server) apiAnyRight(h func(http.ResponseWriter, *http.Request, *session.Session), rights ...string) http.HandlerFunc {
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
		if !s.accountMatches(r, sess) {
			writeError(w, http.StatusPreconditionFailed, codeAccountMismatch)
			return
		}
		if !slices.ContainsFunc(rights, sess.Has) {
			writeError(w, http.StatusForbidden, "Forbidden resource")
			return
		}
		h(w, r, sess)
	}
}

// bodyKind is what apiWith asks of the body of POST, PATCH and PUT.
type bodyKind int

const (
	bodyJSON bodyKind = iota
	// bodyOptional: JSON or nothing.
	bodyOptional
	// bodyMultipart: multipart/form-data, read by the handler.
	bodyMultipart
)

func (s *server) apiWith(need string, body bodyKind, h func(http.ResponseWriter, *http.Request, *session.Session)) http.HandlerFunc {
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
		if !s.accountMatches(r, sess) {
			writeError(w, http.StatusPreconditionFailed, codeAccountMismatch)
			return
		}
		if need != "" {
			right = need
		}
		if !sess.Has(right) {
			if !sess.Has(RightHelp) || !helperRoute(r) {
				writeError(w, http.StatusForbidden, "Forbidden resource")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), sharesOnlyKey{}, true))
		}
		switch {
		case r.Method != http.MethodPost && r.Method != http.MethodPatch && r.Method != http.MethodPut:
		case body == bodyMultipart:
			if !isMultipart(r) {
				writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be multipart/form-data")
				return
			}
		default:
			r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
			if !(body == bodyOptional && emptyBody(r)) && !isJSON(r) {
				writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
				return
			}
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			h(w, r, sess)
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		h(sw, r, sess)
		if sw.status < http.StatusBadRequest {
			s.collectFiles(r.Context())
		}
	}
}

// emptyBody reports whether r has no Content-Type and no body. Of a body
// of unknown length (chunked) it reads one byte; a body that has one is
// not read on: without a Content-Type it is refused anyway.
func emptyBody(r *http.Request) bool {
	if r.Header.Get("Content-Type") != "" {
		return false
	}
	switch r.ContentLength {
	case 0:
		return true
	case -1:
		if _, err := io.ReadFull(r.Body, make([]byte, 1)); errors.Is(err, io.EOF) {
			r.Body = http.NoBody
			return true
		}
	}
	return false
}

// HeaderAccount carries the account the offline queue of the UI was bound
// to (offlineAccount); the sync of the UI sends it with every command.
const HeaderAccount = "X-Imkerei-Account"

const codeAccountMismatch = "offline_account_mismatch"

// accountMatches is false when the request names an account other than
// that of its session: an old tab sending the entries of the previous
// person after a change of account on the device. Without the header it
// is true. An empty value or more than one value never match.
func (s *server) accountMatches(r *http.Request, sess *session.Session) bool {
	vals := r.Header.Values(HeaderAccount)
	if len(vals) == 0 {
		return true
	}
	if len(vals) != 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(vals[0]), []byte(offlineAccount(sess.Sub))) == 1
}

// actor is the session as the store sees it: shares count only while the
// member directory is fresh (fail closed).
func (s *server) actor(r *http.Request, sess *session.Session) store.Actor {
	_, fresh := s.Directory.Current(r.Context())
	return actorOf(r, sess, fresh)
}

// actorOf is the session as the store sees it with shares counting or
// not; a request let through by RightHelp alone reaches shares only.
func actorOf(r *http.Request, sess *session.Session, shares bool) store.Actor {
	only, _ := r.Context().Value(sharesOnlyKey{}).(bool)
	return store.Actor{Sub: sess.Sub, Shares: shares, SharesOnly: only}
}

// sharesOnlyKey marks a request that apiWith let through by RightHelp
// alone.
type sharesOnlyKey struct{}

// helperPrefixes are the routes below which RightHelp works for every
// method: what happens at an apiary is up to the role there.
var helperPrefixes = []string{"/api/hives", "/api/inspections", "/api/actions", "/api/harvests", "/api/batch-inspections", "/api/quick-checks",
	"/api/varroa-counts", "/api/queens"}

// helperRoutes are the other routes RightHelp opens; true means only for
// one apiary (apiaryScope: the keeper's feed types and products there).
var helperRoutes = map[string]bool{
	"GET /api/apiaries":                     false,
	"GET /api/apiaries/{id}":                false,
	"GET /api/today/round/{apiaryId}":       false,
	"GET /api/frame-sizes":                  false,
	"GET /api/veterinary-medicines":         false,
	"GET /api/apiaries/{id}/members":        false,
	"DELETE /api/apiaries/{id}/members/me":  false,
	"GET /api/apiaries/{id}/treatment-lots": false,
	"GET /api/users/feed-types":             true,
	"GET /api/treatment-products":           true,
	"GET /api/tasks":                        false,
	"POST /api/tasks":                       false,
	"PATCH /api/tasks/{id}":                 false,
	"GET /api/varroa/status":                false,
	"GET /api/varroa/thresholds":            true,
}

// helperRoute reports whether r is on a route RightHelp opens: an
// allowlist, so that a new route stays closed to guests until it is
// added here.
func helperRoute(r *http.Request) bool {
	if needsApiary, ok := helperRoutes[r.Pattern]; ok {
		if !needsApiary {
			return true
		}
		apiary, err := apiaryScope(r)
		return err == nil && apiary != ""
	}
	_, path, _ := strings.Cut(r.Pattern, " ")
	for _, p := range helperPrefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}
