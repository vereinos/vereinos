package api_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
	"github.com/vereinos/vereinos/sdk/vosconform"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// failingStore fails the test at the first access.
type failingStore struct{ t *testing.T }

var errTouched = errors.New("store touched")

func (f failingStore) touched() error {
	f.t.Helper()
	f.t.Error("the store was touched")
	return errTouched
}

func (f failingStore) Ping(context.Context) error { return f.touched() }
func (f failingStore) Role(context.Context, store.Actor, string) (store.Role, error) {
	return "", f.touched()
}
func (f failingStore) Apiaries(context.Context, store.Actor) ([]store.Apiary, error) {
	return nil, f.touched()
}
func (f failingStore) Apiary(context.Context, store.Actor, string) (store.Apiary, error) {
	return store.Apiary{}, f.touched()
}
func (f failingStore) CreateApiary(context.Context, store.Actor, store.Apiary) (store.Apiary, error) {
	return store.Apiary{}, f.touched()
}
func (f failingStore) UpdateApiary(context.Context, store.Actor, string, func(*store.Apiary) error) (store.Apiary, error) {
	return store.Apiary{}, f.touched()
}
func (f failingStore) DeleteApiary(context.Context, store.Actor, string) (store.Apiary, error) {
	return store.Apiary{}, f.touched()
}
func (f failingStore) Hives(context.Context, store.Actor, store.HiveFilter) ([]store.Hive, error) {
	return nil, f.touched()
}
func (f failingStore) Hive(context.Context, store.Actor, string) (store.Hive, error) {
	return store.Hive{}, f.touched()
}
func (f failingStore) CreateHive(context.Context, store.Actor, store.Hive) (store.Hive, error) {
	return store.Hive{}, f.touched()
}
func (f failingStore) UpdateHive(context.Context, store.Actor, string, func(*store.Hive) error) (store.Hive, error) {
	return store.Hive{}, f.touched()
}
func (f failingStore) DeleteHive(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) ReplaceBoxes(context.Context, store.Actor, string, []store.Box) (store.Hive, error) {
	return store.Hive{}, f.touched()
}
func (f failingStore) SplitHive(context.Context, store.Actor, string, store.SplitInput) (store.SplitResult, error) {
	return store.SplitResult{}, f.touched()
}
func (f failingStore) UndoSplit(context.Context, store.Actor, string, string, bool) error {
	return f.touched()
}
func (f failingStore) MoveHives(context.Context, store.Actor, []string, string, time.Time, *string) ([]store.Move, error) {
	return nil, f.touched()
}
func (f failingStore) HiveMoves(context.Context, store.Actor, string) ([]store.Move, error) {
	return nil, f.touched()
}
func (f failingStore) UndoMove(context.Context, store.Actor, string, string) error {
	return f.touched()
}
func (f failingStore) YearReport(context.Context, store.Actor, store.YearPeriod) (store.YearReport, error) {
	return store.YearReport{}, f.touched()
}
func (f failingStore) Queens(context.Context, store.Actor, store.QueenFilter) ([]store.Queen, error) {
	return nil, f.touched()
}
func (f failingStore) Queen(context.Context, store.Actor, string) (store.Queen, error) {
	return store.Queen{}, f.touched()
}
func (f failingStore) QueenHistory(context.Context, store.Actor, string) (store.Queen, []store.QueenEvent, error) {
	return store.Queen{}, nil, f.touched()
}
func (f failingStore) HiveQueenHistory(context.Context, store.Actor, string) ([]store.HiveQueen, error) {
	return nil, f.touched()
}
func (f failingStore) CreateQueen(context.Context, store.Actor, store.Queen) (store.Queen, error) {
	return store.Queen{}, f.touched()
}
func (f failingStore) UpdateQueen(context.Context, store.Actor, string, func(*store.Queen) error) (store.Queen, error) {
	return store.Queen{}, f.touched()
}
func (f failingStore) DeleteQueen(context.Context, store.Actor, string) error {
	return f.touched()
}
func (f failingStore) TransferQueen(context.Context, store.Actor, string, store.QueenMove) (store.Queen, []store.QueenEvent, error) {
	return store.Queen{}, nil, f.touched()
}
func (f failingStore) Inspections(context.Context, store.Actor, store.InspectionFilter) ([]store.Inspection, error) {
	return nil, f.touched()
}
func (f failingStore) Inspection(context.Context, store.Actor, string) (store.Inspection, error) {
	return store.Inspection{}, f.touched()
}
func (f failingStore) CompletedInspections(context.Context, store.Actor, string, int) ([]store.Inspection, error) {
	return nil, f.touched()
}
func (f failingStore) CreateInspection(context.Context, store.Actor, store.Inspection) (store.Inspection, error) {
	return store.Inspection{}, f.touched()
}
func (f failingStore) UpdateInspection(context.Context, store.Actor, string, func(*store.Inspection) error) (store.Inspection, error) {
	return store.Inspection{}, f.touched()
}
func (f failingStore) Actions(context.Context, store.Actor, store.ActionFilter) ([]store.Action, error) {
	return nil, f.touched()
}
func (f failingStore) CreateActionOnce(context.Context, store.Actor, store.Action) (store.Action, bool, error) {
	return store.Action{}, false, f.touched()
}
func (f failingStore) UpdateAction(context.Context, store.Actor, string, func(*store.Action) error) (store.Action, error) {
	return store.Action{}, f.touched()
}
func (f failingStore) DeleteAction(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) Harvests(context.Context, store.Actor, store.HarvestFilter) ([]store.Harvest, error) {
	return nil, f.touched()
}
func (f failingStore) Harvest(context.Context, store.Actor, string) (store.Harvest, error) {
	return store.Harvest{}, f.touched()
}
func (f failingStore) CreateHarvestOnce(context.Context, store.Actor, store.HarvestInput) (store.Harvest, bool, error) {
	return store.Harvest{}, false, f.touched()
}
func (f failingStore) UpdateHarvest(context.Context, store.Actor, string, []store.HarvestHiveInput, func(*store.Harvest) error) (store.Harvest, error) {
	return store.Harvest{}, f.touched()
}
func (f failingStore) SetHarvestWeight(context.Context, store.Actor, string, float64, string) (store.Harvest, error) {
	return store.Harvest{}, f.touched()
}
func (f failingStore) FinalizeHarvest(context.Context, store.Actor, string) (store.Harvest, error) {
	return store.Harvest{}, f.touched()
}
func (f failingStore) ReopenHarvest(context.Context, store.Actor, string) (store.Harvest, error) {
	return store.Harvest{}, f.touched()
}
func (f failingStore) DeleteHarvest(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) DeleteInspection(context.Context, store.Actor, string, store.DeleteOptions) error {
	return f.touched()
}
func (f failingStore) Batches(context.Context, store.Actor, string) ([]store.Batch, error) {
	return nil, f.touched()
}
func (f failingStore) Batch(context.Context, store.Actor, string) (store.Batch, error) {
	return store.Batch{}, f.touched()
}
func (f failingStore) CreateBatch(context.Context, store.Actor, string, string, string, []string) (store.Batch, error) {
	return store.Batch{}, f.touched()
}
func (f failingStore) UpdateBatch(context.Context, store.Actor, string, *string) (store.Batch, error) {
	return store.Batch{}, f.touched()
}
func (f failingStore) ReorderBatch(context.Context, store.Actor, string, []store.HiveOrder) (store.Batch, error) {
	return store.Batch{}, f.touched()
}
func (f failingStore) StartBatch(context.Context, store.Actor, string) (store.Batch, error) {
	return store.Batch{}, f.touched()
}
func (f failingStore) DeleteBatch(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) CurrentBatchHive(context.Context, store.Actor, string) (store.BatchCurrent, error) {
	return store.BatchCurrent{}, f.touched()
}
func (f failingStore) SkipBatchHive(context.Context, store.Actor, string, store.BatchSkip) (*store.BatchCurrent, error) {
	return nil, f.touched()
}
func (f failingStore) CancelBatchHive(context.Context, store.Actor, string, string) (store.Batch, error) {
	return store.Batch{}, f.touched()
}
func (f failingStore) InspectBatchHive(context.Context, store.Actor, string, store.Inspection) (store.Inspection, *store.BatchCurrent, error) {
	return store.Inspection{}, nil, f.touched()
}
func (f failingStore) QuickChecks(context.Context, store.Actor, store.QuickCheckFilter) ([]store.QuickCheck, error) {
	return nil, f.touched()
}
func (f failingStore) QuickCheck(context.Context, store.Actor, string) (store.QuickCheck, error) {
	return store.QuickCheck{}, f.touched()
}
func (f failingStore) CreateQuickCheck(context.Context, store.Actor, store.QuickCheck) (store.QuickCheck, error) {
	return store.QuickCheck{}, f.touched()
}
func (f failingStore) DeleteQuickCheck(context.Context, store.Actor, string) error {
	return f.touched()
}
func (f failingStore) VarroaCounts(context.Context, store.Actor, store.VarroaCountFilter) ([]store.VarroaCount, error) {
	return nil, f.touched()
}
func (f failingStore) VarroaCount(context.Context, store.Actor, string) (store.VarroaCount, error) {
	return store.VarroaCount{}, f.touched()
}
func (f failingStore) CreateVarroaCount(context.Context, store.Actor, store.VarroaCount) (store.VarroaCount, error) {
	return store.VarroaCount{}, f.touched()
}
func (f failingStore) DeleteVarroaCount(context.Context, store.Actor, string) error {
	return f.touched()
}
func (f failingStore) VarroaStatus(context.Context, store.Actor, time.Time) ([]store.VarroaHiveStatus, error) {
	return nil, f.touched()
}
func (f failingStore) VarroaThresholds(context.Context, string) (store.VarroaThresholds, error) {
	return store.VarroaThresholds{}, f.touched()
}
func (f failingStore) ApiaryVarroaThresholds(context.Context, store.Actor, string) (store.VarroaThresholds, error) {
	return store.VarroaThresholds{}, f.touched()
}
func (f failingStore) SetVarroaThresholds(context.Context, string, [12]store.VarroaMonth) (store.VarroaThresholds, error) {
	return store.VarroaThresholds{}, f.touched()
}
func (f failingStore) ResetVarroaThresholds(context.Context, string) (store.VarroaThresholds, error) {
	return store.VarroaThresholds{}, f.touched()
}
func (f failingStore) Round(context.Context, store.Actor, string) (store.Round, error) {
	return store.Round{}, f.touched()
}
func (f failingStore) FeedTypes(context.Context, store.Actor, string) ([]store.UserFeedType, error) {
	return nil, f.touched()
}
func (f failingStore) CreateFeedType(context.Context, store.Actor, store.UserFeedType) (store.UserFeedType, error) {
	return store.UserFeedType{}, f.touched()
}
func (f failingStore) UpdateFeedType(context.Context, store.Actor, string, func(*store.UserFeedType) error) (store.UserFeedType, error) {
	return store.UserFeedType{}, f.touched()
}
func (f failingStore) DeleteFeedType(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) TreatmentProducts(context.Context, store.Actor, string) ([]store.TreatmentProduct, error) {
	return nil, f.touched()
}
func (f failingStore) CreateTreatmentProduct(context.Context, store.Actor, store.TreatmentProduct) (store.TreatmentProduct, error) {
	return store.TreatmentProduct{}, f.touched()
}
func (f failingStore) UpdateTreatmentProduct(context.Context, store.Actor, string, func(*store.TreatmentProduct) error) (store.TreatmentProduct, error) {
	return store.TreatmentProduct{}, f.touched()
}
func (f failingStore) DeleteTreatmentProduct(context.Context, store.Actor, string) error {
	return f.touched()
}
func (f failingStore) StockItems(context.Context, store.Actor, bool, string) ([]store.StockItem, error) {
	return nil, f.touched()
}
func (f failingStore) CreateStockItem(context.Context, store.Actor, store.NewStockItem) (store.StockItem, error) {
	return store.StockItem{}, f.touched()
}
func (f failingStore) UpdateStockItem(context.Context, store.Actor, string, store.StockItemChange) (store.StockItem, error) {
	return store.StockItem{}, f.touched()
}
func (f failingStore) DeleteStockItem(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) StockMovements(context.Context, store.Actor, string) ([]store.StockMovement, error) {
	return nil, f.touched()
}
func (f failingStore) CreateStockMovement(context.Context, store.Actor, string, store.StockMovement) (store.StockMovement, error) {
	return store.StockMovement{}, f.touched()
}
func (f failingStore) StockLots(context.Context, store.Actor, string) ([]store.StockLot, error) {
	return nil, f.touched()
}
func (f failingStore) KeeperTreatmentLots(context.Context, store.Actor, string, string) (string, []store.StockLot, error) {
	return "", nil, f.touched()
}
func (f failingStore) HasShares(context.Context, string) (bool, error) { return false, f.touched() }
func (f failingStore) MedicineRecords(context.Context, store.Actor, time.Time, time.Time) (store.MedicineRecords, error) {
	return store.MedicineRecords{}, f.touched()
}
func (f failingStore) KeeperProfile(context.Context, string) (*store.KeeperProfile, error) {
	return nil, f.touched()
}
func (f failingStore) PutKeeperProfile(context.Context, string, store.KeeperProfile) (*store.KeeperProfile, error) {
	return nil, f.touched()
}
func (f failingStore) Members(context.Context, store.Actor, string) ([]store.Member, error) {
	return nil, f.touched()
}
func (f failingStore) AddMember(context.Context, store.Actor, string, string, store.Role) (store.Member, error) {
	return store.Member{}, f.touched()
}
func (f failingStore) UpdateMember(context.Context, store.Actor, string, string, store.Role) (store.Member, error) {
	return store.Member{}, f.touched()
}
func (f failingStore) RemoveMember(context.Context, store.Actor, string, string) error {
	return f.touched()
}
func (f failingStore) LeaveApiary(context.Context, string, string) error { return f.touched() }
func (f failingStore) HoneyLots(context.Context, store.Actor, store.HoneyLotFilter) ([]store.HoneyLot, error) {
	return nil, f.touched()
}
func (f failingStore) HoneyLot(context.Context, store.Actor, string) (store.HoneyLot, error) {
	return store.HoneyLot{}, f.touched()
}
func (f failingStore) CreateHoneyLot(context.Context, store.Actor, store.HoneyLot, []string) (store.HoneyLot, error) {
	return store.HoneyLot{}, f.touched()
}
func (f failingStore) UpdateHoneyLot(context.Context, store.Actor, string, []string, func(*store.HoneyLot) error) (store.HoneyLot, error) {
	return store.HoneyLot{}, f.touched()
}
func (f failingStore) DeleteHoneyLot(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) ConfirmWithdrawal(context.Context, store.Actor, string, string) (store.HoneyLot, error) {
	return store.HoneyLot{}, f.touched()
}
func (f failingStore) SuggestLotNumber(context.Context, store.Actor, string, time.Time) (string, error) {
	return "", f.touched()
}
func (f failingStore) CreateFillings(context.Context, store.Actor, string, store.FillingInput) (store.HoneyLot, []store.StockWarning, error) {
	return store.HoneyLot{}, nil, f.touched()
}
func (f failingStore) DeleteFilling(context.Context, store.Actor, string) (store.HoneyLot, error) {
	return store.HoneyLot{}, f.touched()
}
func (f failingStore) Trace(context.Context, store.Actor, string) (store.LotTrace, error) {
	return store.LotTrace{}, f.touched()
}
func (f failingStore) JarTypes(context.Context, store.Actor) ([]store.JarType, error) {
	return nil, f.touched()
}
func (f failingStore) CreateJarType(context.Context, store.Actor, store.JarType) (store.JarType, error) {
	return store.JarType{}, f.touched()
}
func (f failingStore) UpdateJarType(context.Context, store.Actor, string, []store.JarTypePart, func(*store.JarType) error) (store.JarType, error) {
	return store.JarType{}, f.touched()
}
func (f failingStore) DeleteJarType(context.Context, store.Actor, string) error { return f.touched() }
func (f failingStore) SaleProducts(context.Context, store.Actor) ([]store.SaleProduct, error) {
	return nil, f.touched()
}
func (f failingStore) SetSalePrice(context.Context, store.Actor, string, *int64, *int) (store.SaleProduct, error) {
	return store.SaleProduct{}, f.touched()
}
func (f failingStore) SalesSettings(context.Context, store.Actor) (bool, error) {
	return false, f.touched()
}
func (f failingStore) PutSalesSettings(context.Context, store.Actor, bool) (bool, error) {
	return false, f.touched()
}
func (f failingStore) DatevSettings(context.Context, store.Actor) (store.DatevSettings, error) {
	return store.DatevSettings{}, f.touched()
}
func (f failingStore) PutDatevSettings(context.Context, store.Actor, store.DatevSettings) (store.DatevSettings, error) {
	return store.DatevSettings{}, f.touched()
}
func (f failingStore) CreateSale(context.Context, store.Actor, store.SaleInput) (store.Sale, []store.StockWarning, bool, error) {
	return store.Sale{}, nil, false, f.touched()
}
func (f failingStore) Sales(context.Context, store.Actor, *time.Time, *time.Time, int) ([]store.Sale, bool, error) {
	return nil, false, f.touched()
}
func (f failingStore) SalesSummary(context.Context, store.Actor, int) (store.SalesSummary, error) {
	return store.SalesSummary{}, f.touched()
}
func (f failingStore) Sale(context.Context, store.Actor, string) (store.Sale, error) {
	return store.Sale{}, f.touched()
}
func (f failingStore) ReverseSale(context.Context, store.Actor, string) (store.Sale, error) {
	return store.Sale{}, f.touched()
}
func (f failingStore) SaleTrace(context.Context, store.Actor, string) ([]store.SaleTraceLine, error) {
	return nil, f.touched()
}
func (f failingStore) Customers(context.Context, store.Actor) ([]store.Customer, error) {
	return nil, f.touched()
}
func (f failingStore) Customer(context.Context, store.Actor, string) (store.Customer, error) {
	return store.Customer{}, f.touched()
}
func (f failingStore) CreateCustomer(context.Context, store.Actor, store.Customer) (store.Customer, error) {
	return store.Customer{}, f.touched()
}
func (f failingStore) UpdateCustomer(context.Context, store.Actor, string, func(*store.Customer) error) (store.Customer, error) {
	return store.Customer{}, f.touched()
}
func (f failingStore) DeleteCustomer(context.Context, store.Actor, string) (store.CustomerDeletion, error) {
	return store.CustomerDeletion{}, f.touched()
}
func (f failingStore) CustomerExport(context.Context, store.Actor, string) (store.Customer, []store.Sale, error) {
	return store.Customer{}, nil, f.touched()
}
func (f failingStore) Export(context.Context, string) (store.Export, error) {
	return store.Export{}, f.touched()
}
func (f failingStore) Erase(context.Context, string) error { return f.touched() }
func (f failingStore) AttachmentTarget(context.Context, store.Actor, string, string) error {
	return f.touched()
}
func (f failingStore) CreateAttachment(context.Context, store.Actor, string, string, store.Attachment, store.AttachmentQuota) (store.Attachment, error) {
	return store.Attachment{}, f.touched()
}
func (f failingStore) Attachments(context.Context, store.Actor, string, string) ([]store.Attachment, error) {
	return nil, f.touched()
}
func (f failingStore) Attachment(context.Context, store.Actor, string, string, string) (store.Attachment, error) {
	return store.Attachment{}, f.touched()
}
func (f failingStore) DeleteAttachment(context.Context, store.Actor, string, string, string) error {
	return f.touched()
}
func (f failingStore) ExportAttachment(context.Context, string, string) (store.Attachment, error) {
	return store.Attachment{}, f.touched()
}
func (f failingStore) DeleteUnreferencedBlobs(context.Context) ([]string, error) {
	return nil, f.touched()
}
func (f failingStore) HasBlob(context.Context, string) (bool, error) { return false, f.touched() }
func (f failingStore) HiveExport(context.Context, store.Actor, []string, string, int) (store.ExportPage, error) {
	return store.ExportPage{}, f.touched()
}
func (f failingStore) MedicineExport(context.Context, store.Actor, []string, string, int, func(string) (string, bool)) (store.ExportPage, error) {
	return store.ExportPage{}, f.touched()
}

// TestVosRejects: every refused call gets exactly the answer of
// sdk/pflicht-endpunkte.md, before the store is touched.
func TestVosRejects(t *testing.T) {
	e := newEnv(t)
	other := vosauthtest.NewKey(t, "k-core")
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(e.key))
	if err != nil {
		t.Fatal(err)
	}
	h := api.New(api.Config{
		Store: failingStore{t: t}, ModuleID: clientID, Version: "x",
		Calls: vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: clientID, Now: func() time.Time { return e.now }},
	})
	idToken := e.key.Sign(t, e.key.IDHeader(), vosauthtest.IDClaims(issuer, clientID, anna.sub, anna.name, "n", anna.rights, e.now))
	cases := []struct {
		name, method, target, auth string
	}{
		{"no token", "GET", "/vos/export?subject=s-1", ""},
		{"ID token instead of call token", "GET", "/vos/export?subject=s-1", "Bearer " + idToken},
		{"wrong vos_path", "GET", "/vos/export?subject=s-2", "Bearer " + e.key.CallToken(t, issuer, clientID, "GET", "/vos/export?subject=s-1", e.now)},
		{"wrong method", "POST", "/vos/erase?subject=s-1", "Bearer " + e.key.CallToken(t, issuer, clientID, "GET", "/vos/erase?subject=s-1", e.now)},
		{"method not routed", "DELETE", "/vos/health", "Bearer " + e.key.CallToken(t, issuer, clientID, "GET", "/vos/health", e.now)},
		{"other key", "GET", "/vos/health", "Bearer " + other.CallToken(t, issuer, clientID, "GET", "/vos/health", e.now)},
		{"other module", "GET", "/vos/health", "Bearer " + e.key.CallToken(t, issuer, "kasse", "GET", "/vos/health", e.now)},
		{"unknown path", "GET", "/vos/nope", ""},
		{"records without token", "GET", "/vos/records", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.target, nil)
			if tc.auth != "" {
				r.Header.Set("Authorization", tc.auth)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized || w.Body.String() != "unauthorized\n" {
				t.Fatalf("got %d %q", w.Code, w.Body.String())
			}
			want := map[string]string{"Www-Authenticate": "Bearer", "Cache-Control": "no-store", "Content-Type": "text/plain; charset=utf-8"}
			for k, v := range want {
				if got := w.Header().Values(k); len(got) != 1 || got[0] != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
		})
	}
}

func TestVosHealth(t *testing.T) {
	e := newEnv(t)
	w := e.vosCall("GET", "/vos/health")
	mustStatus(t, w, http.StatusOK)
	var health map[string]string
	decodeBody(t, w, &health)
	if health["status"] != "ok" || health["version"] != "2026.10.0" {
		t.Fatalf("health = %v", health)
	}
	_ = e.st.Close()
	w = e.vosCall("GET", "/vos/health")
	mustStatus(t, w, http.StatusServiceUnavailable)
}

type exportJSON struct {
	Apiaries []struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		Latitude  *float64 `json:"latitude"`
		CreatedAt string   `json:"createdAt"`
		Hives     []struct {
			ID    string `json:"id"`
			Notes string `json:"notes"`
		} `json:"hives"`
	} `json:"apiaries"`
}

const erased = `{"contract":"vos-erase.v1","module":"imkerei","status":"erased","retained":[]}` + "\n"

func TestVosExportErase(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	var a, b struct {
		ID string `json:"id"`
	}
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten", "latitude": 50.83}), &a)
	decodeBody(t, e.call(cb, "POST", "/api/apiaries", map[string]any{"name": "Wald"}), &b)
	mustStatus(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID, "notes": "sanft"}), http.StatusCreated)
	mustStatus(t, e.call(cb, "POST", "/api/hives", map[string]any{"name": "Volk B", "apiaryId": b.ID}), http.StatusCreated)

	w := e.vosExport(anna.sub)
	var ex exportJSON
	decodeBody(t, w, &ex)
	if len(ex.Apiaries) != 1 || ex.Apiaries[0].Name != "Garten" || *ex.Apiaries[0].Latitude != 50.83 ||
		len(ex.Apiaries[0].Hives) != 1 || ex.Apiaries[0].Hives[0].Notes != "sanft" || ex.Apiaries[0].CreatedAt == "" {
		t.Fatalf("export of Anna: %s", w.Body.String())
	}

	// Unknown subject: same status and form, empty list.
	w = e.vosCall("GET", "/vos/export?subject=unknown")
	mustStatus(t, w, http.StatusOK)
	if got := w.Body.String(); got != `{"contract":"vos-export.v1","module":"imkerei","data":{"apiaries":[],"memberships":[],"authoredInspections":[],"authoredActions":[],"authoredQuickChecks":[],"authoredMoves":[],"authoredVarroaCounts":[],"varroaThresholds":null,"authorMissingSince":null,"feedTypes":[],"treatmentProducts":[],"stockItems":[],"honeyLots":[],"jarTypes":[],"heldMedicineRecords":[],"keeperProfile":null,"attachments":[],"salesSettings":null,"sales":[],"customers":[],"datevSettings":null,"tasks":[],"taskSettings":null,"queens":[]},"files":[]}`+"\n" {
		t.Fatalf("export of an unknown subject: %s", got)
	}
	w = e.vosCall("GET", "/vos/export")
	mustStatus(t, w, http.StatusBadRequest)
	if got := w.Body.String(); got != `{"error":"subject_required"}`+"\n" {
		t.Fatalf("export without subject: %s", got)
	}

	// Erase removes Anna's data only, and answers the same again.
	for range 2 {
		w = e.vosCall("POST", "/vos/erase?subject="+anna.sub)
		mustStatus(t, w, http.StatusOK)
		if w.Body.String() != erased {
			t.Fatalf("erase: %s", w.Body.String())
		}
	}
	// Erase ends Anna's sessions: her open tab can neither read nor write
	// again. Bernd's session stays.
	mustStatus(t, e.call(ca, "GET", "/api/me", nil), http.StatusUnauthorized)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Neu", "latitude": 50.9}), http.StatusUnauthorized)
	mustStatus(t, e.call(cb, "GET", "/api/me", nil), http.StatusOK)
	w = e.vosCall("POST", "/vos/erase?subject=unknown")
	if w.Code != http.StatusOK || w.Body.String() != erased {
		t.Fatalf("erase of an unknown subject: %d %s", w.Code, w.Body.String())
	}
	decodeBody(t, e.vosExport(anna.sub), &ex)
	if len(ex.Apiaries) != 0 {
		t.Fatalf("Anna's data after erase: %+v", ex)
	}
	decodeBody(t, e.vosExport(bernd.sub), &ex)
	if len(ex.Apiaries) != 1 || len(ex.Apiaries[0].Hives) != 1 {
		t.Fatalf("Bernd's data after erasing Anna: %+v", ex)
	}
}

// TestVosRecords: every table of the database is named in /vos/records,
// with all texts in German and English.
func TestVosRecords(t *testing.T) {
	e := newEnv(t)
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	var out struct {
		Records []struct {
			ID            string `json:"id"`
			Storage       string `json:"storage"`
			RetentionDays *int   `json:"retention_days"`
		} `json:"records"`
	}
	decodeBody(t, w, &out)
	var raw struct {
		Records []map[string]any `json:"records"`
	}
	decodeBody(t, w, &raw)
	var storages []string
	for i, rec := range out.Records {
		storages = append(storages, rec.Storage)
		for _, field := range []string{"purpose", "data_categories", "data_subjects", "legal_basis", "retention", "recipients"} {
			text, ok := raw.Records[i][field].(map[string]any)
			if !ok || text["de"] == "" || text["en"] == "" || text["de"] == nil || text["en"] == nil {
				t.Errorf("record %s: %s is not in de and en: %v", rec.ID, field, raw.Records[i][field])
			}
		}
	}
	tables, err := e.st.Tables(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) == 0 {
		t.Fatal("no tables")
	}
	for _, table := range tables {
		if !slices.Contains(storages, table) {
			t.Errorf("table %s is not in /vos/records", table)
		}
	}
	if !slices.Contains(storages, "memory") {
		t.Error("the sessions in memory are not in /vos/records")
	}
	// A fixed period is a number of days, one bound to an event null.
	wantDays := map[string]*int{"inspection_deletions": ptr(30), "sessions": ptr(0), "directory": ptr(0), "apiaries": nil, "medicine_record_holds": nil}
	for _, rec := range out.Records {
		want, ok := wantDays[rec.ID]
		if !ok {
			continue
		}
		delete(wantDays, rec.ID)
		if (want == nil) != (rec.RetentionDays == nil) || (want != nil && *want != *rec.RetentionDays) {
			t.Errorf("record %s: retention_days %v, want %v", rec.ID, rec.RetentionDays, want)
		}
	}
	if len(wantDays) != 0 {
		t.Errorf("records missing: %v", wantDays)
	}
	// The maps of 2h-i and 2h-ii: the tile host sees the places, the module keeps nothing.
	found := false
	for i, rec := range out.Records {
		if rec.ID != "map-tiles" {
			continue
		}
		found = true
		if rec.Storage != "browser" {
			t.Errorf("map-tiles storage = %q", rec.Storage)
		}
		for field, want := range map[string]map[string]string{
			"purpose": {"de": "Kartenanzeige des Stand-Orts auf Klick, auch als Übersichtskarte aller sichtbaren Stände", "en": "on a map on a click, also as an overview map of all visible apiaries"},
			// 2h-ii: the overview map on the list shows the tile host all visible apiaries at once.
			"data_categories": {"de": "oder auf „Karte“ in der Stand-Liste: dieselben Angaben mit dem Kartenausschnitt mit den ungefähren Orten aller sichtbaren Stände", "en": "or on “Map” in the list of apiaries: the same with the section of the map showing the approximate places of all visible apiaries"},
			"recipients":      {"de": "OpenStreetMap Foundation, UK", "en": "OpenStreetMap Foundation, UK"},
			"retention":       {"de": "beim Kachel-Host nach dessen Datenschutzerklärung", "en": "at the tile host by its privacy policy"},
		} {
			text := raw.Records[i][field].(map[string]any)
			for lang, w := range want {
				if got, _ := text[lang].(string); !strings.Contains(got, w) {
					t.Errorf("map-tiles %s (%s) = %q, want %q", field, lang, got, w)
				}
			}
		}
	}
	if !found {
		t.Error("map-tiles is not in /vos/records")
	}
	// 2h-iii-b: the address search online goes from the browser to the
	// geocoder on a click; the module keeps nothing.
	found = false
	for i, rec := range out.Records {
		if rec.ID != "geocoder" {
			continue
		}
		found = true
		if rec.Storage != "browser" {
			t.Errorf("geocoder storage = %q", rec.Storage)
		}
		for field, want := range map[string]map[string]string{
			"purpose":         {"de": "Stand-Ort über eine Adresse auf der Karte finden, nur auf Klick", "en": "by an address, on a click only"},
			"data_categories": {"de": "Suchbegriff, also oft die Gegend oder Adresse des Stands", "en": "search text, so often the area or address of the apiary"},
			"recipients":      {"de": "Betreiber des Geocoders (Standard: OpenStreetMap Foundation, UK", "en": "Operator of the geocoder (default: OpenStreetMap Foundation, UK"},
			"retention":       {"de": "Beim Modul keine Speicherung; beim Dienst nach dessen Datenschutzerklärung", "en": "No storage at the module; at the service by its privacy policy"},
		} {
			text := raw.Records[i][field].(map[string]any)
			for lang, w := range want {
				if got, _ := text[lang].(string); !strings.Contains(got, w) {
					t.Errorf("geocoder %s (%s) = %q, want %q", field, lang, got, w)
				}
			}
		}
	}
	if !found {
		t.Error("geocoder is not in /vos/records")
	}
	// The browser deletes expired entries only when the module opens or syncs:
	// the retention says so instead of promising "at most".
	for i, rec := range out.Records {
		if rec.ID != "offline-queue" {
			continue
		}
		text := raw.Records[i]["retention"].(map[string]any)
		for lang, want := range map[string]string{"de": "beim nächsten Öffnen des Moduls", "en": "the next time the module opens"} {
			if got, _ := text[lang].(string); !strings.Contains(got, want) || strings.Contains(got, "höchstens 14") || strings.Contains(got, "at most 14") {
				t.Errorf("offline-queue retention (%s) = %q, want it to name %q", lang, got, want)
			}
		}
		// The plans of 2g-ii-d, with their notes since 2g-ii-c-ii-b-ii (decision of 2026-11-03).
		categories := raw.Records[i]["data_categories"].(map[string]any)
		for lang, want := range map[string]string{"de": "offenen Planungen je Stand (höchstens 100: Kennung, Volk, Termin, ganztägig, Notiz der Planung, Änderungszeit und ob sie Beobachtungen oder Aktionen hat) und der offenen Sammel-Durchsichten",
			"en": "open plans per apiary (at most 100: identifier, hive, date, all day, note of the plan, time of the last change and whether it has observations or actions) and the open batch inspections"} {
			if got, _ := categories[lang].(string); !strings.Contains(got, want) {
				t.Errorf("offline-queue categories (%s) = %q, want it to name %q", lang, got, want)
			}
		}
		// Waiting plans carry their notes, a planned inspection recorded offline its content.
		for lang, want := range map[string]string{"de": "bei Planungen Volk, Termin, Status und die Notiz der Planung (Freitext, der Personen nennen kann), beim Erfassen einer geplanten Durchsicht deren Beobachtungen, Aktionen und Notizen",
			"en": "for plans hive, date, status and the note of the plan (free text, which may name people), for recording a planned inspection its observations, actions and notes"} {
			if got, _ := categories[lang].(string); !strings.Contains(got, want) || strings.Contains(got, "ohne Notizen)") || strings.Contains(got, "without notes)") {
				t.Errorf("offline-queue categories (%s) = %q, want it to name %q", lang, got, want)
			}
		}
		for lang, want := range map[string]string{"de": "Erfassen geplanter Durchsichten", "en": "recording planned inspections"} {
			if got, _ := raw.Records[i]["purpose"].(map[string]any)[lang].(string); !strings.Contains(got, want) {
				t.Errorf("offline-queue purpose (%s) = %q, want it to name %q", lang, got, want)
			}
		}
		// The inspections of 2g-ii-c-ii-a: on the device with notes, without authors.
		for lang, want := range map[string]string{"de": "letzten 3 abgeschlossenen Durchsichten je Volk aus 90 Tagen (höchstens 300 je Stand) mit Datum, Wetter, Notizen, Beobachtungen und Aktionen, ohne Verfasser, und die Futtersorten je Stand (am eigenen Stand die eigenen, am fremden die der Halterin oder des Halters; auch archivierte)",
			"en": "latest 3 completed inspections per hive from 90 days (at most 300 per apiary) with date, weather, notes, observations and actions, without their authors, and the feed types per apiary (at an own apiary the own ones, at another's those of its owner; archived ones too)"} {
			if got, _ := categories[lang].(string); !strings.Contains(got, want) {
				t.Errorf("offline-queue categories (%s) = %q, want it to name %q", lang, got, want)
			}
		}
		purpose := raw.Records[i]["purpose"].(map[string]any)
		for lang, want := range map[string]string{"de": "bestehende Durchsichten ohne Netz anzusehen und zu bearbeiten", "en": "view and edit existing inspections without network"} {
			if got, _ := purpose[lang].(string); !strings.Contains(got, want) {
				t.Errorf("offline-queue purpose (%s) = %q, want it to name %q", lang, got, want)
			}
		}
	}
}

// TestVosRecordsV2: /vos/records keeps vos-records.v2; map and geocoder
// name their transfer to GB, nothing else leaves the club.
func TestVosRecordsV2(t *testing.T) {
	e := newEnv(t)
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if err := vosconform.Validate(vosconform.RecordsV2, w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	type text struct{ De, En string }
	var out struct {
		Contract string `json:"contract"`
		TOMs     []text `json:"toms"`
		Records  []struct {
			ID         string   `json:"id"`
			Categories []string `json:"recipient_categories"`
			Transfers  []struct {
				Country, Safeguard string
				Recipient, Details text
			} `json:"third_country_transfers"`
		} `json:"records"`
	}
	decodeBody(t, w, &out)
	if out.Contract != vosconform.RecordsV2 || len(out.TOMs) < 1 || len(out.TOMs) > 3 {
		t.Fatalf("contract %q, %d measures", out.Contract, len(out.TOMs))
	}
	transfers := map[string]string{"map-tiles": "IMKEREI_MAP_TILES", "geocoder": "IMKEREI_GEOCODER"}
	// Records whose recipients say "Nobody" name no category either.
	nobody := map[string]bool{"inspection_deletions": true, "sessions": true}
	// The tools of the MCP gateway pass extracts of these to an AI
	// application the person connects, without a transfer of the club.
	ai := map[string]bool{"apiaries": true, "hives": true, "inspections": true, "inspection_observations": true}
	for _, rec := range out.Records {
		if nobody[rec.ID] && (rec.Categories == nil || len(rec.Categories) != 0) {
			t.Errorf("record %s: categories %v, want []", rec.ID, rec.Categories)
		}
		if ai[rec.ID] {
			delete(ai, rec.ID)
			if !slices.Equal(rec.Categories, []string{"internal", "third_party"}) || len(rec.Transfers) != 0 {
				t.Errorf("record %s: categories %v, transfers %+v", rec.ID, rec.Categories, rec.Transfers)
			}
			continue
		}
		setting, ok := transfers[rec.ID]
		if !ok {
			if len(rec.Transfers) != 0 || (len(rec.Categories) != 0 && !slices.Equal(rec.Categories, []string{"internal"})) {
				t.Errorf("record %s: categories %v, transfers %+v", rec.ID, rec.Categories, rec.Transfers)
			}
			continue
		}
		delete(transfers, rec.ID)
		if !slices.Equal(rec.Categories, []string{"third_party"}) || len(rec.Transfers) != 1 {
			t.Fatalf("record %s: categories %v, transfers %+v", rec.ID, rec.Categories, rec.Transfers)
		}
		tr := rec.Transfers[0]
		if tr.Country != "GB" || tr.Safeguard != "adequacy" || !strings.Contains(tr.Recipient.En, "OpenStreetMap Foundation") {
			t.Errorf("record %s: transfer %+v", rec.ID, tr)
		}
		// The details say that a host set by the club needs its own.
		for _, d := range []string{tr.Details.De, tr.Details.En} {
			if !strings.Contains(d, setting) || !strings.Contains(d, "off") {
				t.Errorf("record %s: details %q do not name %s", rec.ID, d, setting)
			}
		}
	}
	if len(transfers) != 0 {
		t.Errorf("records missing: %v", transfers)
	}
	if len(ai) != 0 {
		t.Errorf("records missing: %v", ai)
	}
}

// conformCall adapts the env to the call of conformtest.
func (e *env) conformCall() conformtest.Call {
	return func(method, target string) *http.Response {
		return e.vosCall(method, target).Result()
	}
}

// conformOptions are the options of conformtest for anna, with a raw call
// for the checks of refused calls.
func (e *env) conformOptions() conformtest.Options {
	return conformtest.Options{
		ModuleID: clientID, Subject: anna.sub, UnknownSubject: "never-seen", RequireRecordsV2: true,
		Raw: func(method, target, authorization string) *http.Response {
			r := httptest.NewRequest(method, target, nil)
			if authorization != "" {
				r.Header.Set("Authorization", authorization)
			}
			return e.do(r).Result()
		},
		Issuer: issuer, Kid: e.key.Kid, Now: func() time.Time { return e.now },
	}
}

// TestVosConformance puts the module through the checks of the contract
// of sdk/contracts: once without anything held, once with a held entry of
// the medicine record, which /vos/erase names in retained.
func TestVosConformance(t *testing.T) {
	t.Run("nothing retained", func(t *testing.T) {
		e := newEnv(t)
		c := e.signIn(anna)
		mustStatus(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), http.StatusCreated)
		conformtest.Run(t, e.conformCall(), e.conformOptions())
	})
	t.Run("medicine record held", func(t *testing.T) {
		m := newMedicine(t)
		mustStatus(t, m.call(m.anna, "POST", "/api/inventory/items/"+m.item+"/movements", m.purchase), http.StatusCreated)
		mustStatus(t, m.call(m.anna, "POST", "/api/actions", treatmentBody(m.hive, "2026-10-01T10:00:00.000Z", map[string]any{"product": "Oxalsäure",
			"productId": m.product, "quantity": 10, "unit": "ml"})), http.StatusCreated)
		// Receipts: the one of the purchase stays held with the record, the
		// one of the glasses goes; both are in files before.
		m.attach(m.anna, movementAttachments(m.movementOf(m.anna, m.item)), "Rechnung.pdf", pdfOf("Rechnung"))
		m.attach(m.anna, movementAttachments(m.movementOf(m.anna, m.packaging(m.anna, "Glas", 10))), "Lieferschein.pdf", pdfOf("Gläser"))
		opts := m.conformOptions()
		opts.Retained = []string{"medicine_record_holds"}
		opts.RetainedData = map[string][]string{"medicine_record_holds": {"heldMedicineRecords", "attachments"}}
		conformtest.Run(t, m.conformCall(), opts)
		w := m.vosExport(anna.sub)
		var ex struct {
			Held []map[string]any `json:"heldMedicineRecords"`
		}
		decodeBody(t, w, &ex)
		if len(ex.Held) != 2 {
			t.Fatalf("held after erase: %s", w.Body.String())
		}
	})
}

// TestVosClubExportConformance puts the kind hives through the checks of
// vos-club-export.v1: Anna sees her own hive and one shared with her.
func TestVosClubExportConformance(t *testing.T) {
	s := clubExportEnv(t)
	opts := s.conformOptions()
	conformtest.ClubExport(t, s.conformCall(), conformtest.ClubExportOptions{
		ModuleID: clientID, Kind: "hives", Columns: hiveColumns(t),
		Subject: anna.sub, UnknownSubject: opts.UnknownSubject, Raw: opts.Raw,
	})
}

// TestVosErrors: wrong methods and paths with a valid token get the codes
// of vos-error.v1, and a failing store 500 internal without a reason.
func TestVosErrors(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		method, target string
		status         int
		body, allow    string
	}{
		{"GET", "/vos/erase?subject=x", http.StatusMethodNotAllowed, `{"error":"method_not_allowed"}`, "POST"},
		{"POST", "/vos/export?subject=x", http.StatusMethodNotAllowed, `{"error":"method_not_allowed"}`, "GET"},
		{"DELETE", "/vos/health", http.StatusMethodNotAllowed, `{"error":"method_not_allowed"}`, "GET"},
		{"GET", "/vos/unbekannt", http.StatusNotFound, `{"error":"not_found"}`, ""},
		{"POST", "/vos/erase?subject=a&subject=b", http.StatusBadRequest, `{"error":"subject_required"}`, ""},
	} {
		w := e.vosCall(tc.method, tc.target)
		if w.Code != tc.status || w.Body.String() != tc.body+"\n" || w.Header().Get("Allow") != tc.allow || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: %d %v %s", tc.method, tc.target, w.Code, w.Header(), w.Body.String())
		}
	}
	_ = e.st.Close()
	for _, tc := range []struct{ method, target string }{{"GET", "/vos/export?subject=" + anna.sub}, {"POST", "/vos/erase?subject=" + anna.sub}} {
		w := e.vosCall(tc.method, tc.target)
		if w.Code != http.StatusInternalServerError || w.Body.String() != `{"error":"internal"}`+"\n" {
			t.Errorf("%s with a closed store: %d %s", tc.target, w.Code, w.Body.String())
		}
	}
}
