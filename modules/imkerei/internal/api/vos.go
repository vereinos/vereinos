package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// The endpoints /vos/* for the core. They run behind vosauth.CallGuard:
// nothing here is reached without a valid call token. Export, erase,
// records and their errors have the forms of sdk/contracts (vos-*.v1,
// records vos-records.v2; sdk/pflicht-endpunkte.md).

// maxSubjectLen bounds the subject of export and erase.
const maxSubjectLen = 256

// healthTimeout bounds the database check of /vos/health.
const healthTimeout = 2 * time.Second

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()
	status, code := "ok", http.StatusOK
	if err := s.Store.Ping(ctx); err != nil {
		s.log.ErrorContext(r.Context(), "health: database does not answer", "err", err)
		status, code = "unavailable", http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]string{"status": status, "version": s.Version})
}

// vosError answers with a code of vos-error.v1, never a reason in words.
func vosError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

// vosFail logs err without the subject and answers 500 internal: the
// core may call again.
func (s *server) vosFail(w http.ResponseWriter, r *http.Request, err error) {
	s.log.ErrorContext(r.Context(), "request failed", slog.String("route", r.URL.Path), slog.Any("err", err))
	vosError(w, http.StatusInternalServerError, "internal")
}

// vosMethod lets only method through to h; any other gets 405 with Allow.
func vosMethod(method string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			vosError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h(w, r)
	}
}

// subject returns the one query parameter subject, or false after a 400.
func subject(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.URL.Query()["subject"]
	if len(values) != 1 || values[0] == "" || len(values[0]) > maxSubjectLen {
		vosError(w, http.StatusBadRequest, "subject_required")
		return "", false
	}
	return values[0], true
}

type apiaryExportJSON struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Location  *string            `json:"location"`
	Latitude  *float64           `json:"latitude"`
	Longitude *float64           `json:"longitude"`
	Settings  apiarySettingsJSON `json:"settings"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
	Hives     []hiveExportJSON   `json:"hives"`
	// Members are the shares of the apiary, without the subjects of the
	// helpers: they are data of others.
	Members []shareExportJSON `json:"members"`
	// BatchInspections and QuickChecks are those of the apiary, oldest
	// first.
	BatchInspections []batchExportJSON      `json:"batchInspections"`
	QuickChecks      []quickCheckExportJSON `json:"quickChecks"`
	// Harvests are those of the apiary with their hives, oldest first.
	Harvests []harvestExportJSON `json:"harvests"`
}

// harvestExportJSON is a harvest with every stored field; withdrawal
// conflicts are computed, not stored, and are left out.
type harvestExportJSON struct {
	ID              string                  `json:"id"`
	Date            string                  `json:"date"`
	Status          string                  `json:"status"`
	TotalWeight     *float64                `json:"totalWeight"`
	TotalWeightUnit string                  `json:"totalWeightUnit"`
	HoneyType       *string                 `json:"honeyType"`
	WaterContent    *float64                `json:"waterContent"`
	Notes           *string                 `json:"notes"`
	HoneyLotID      *string                 `json:"honeyLotId"`
	Hives           []harvestHiveExportJSON `json:"hives"`
	CreatedAt       string                  `json:"createdAt"`
	UpdatedAt       string                  `json:"updatedAt"`
}

type harvestHiveExportJSON struct {
	ID              string   `json:"id"`
	HiveID          *string  `json:"hiveId"`
	HiveName        string   `json:"hiveName"`
	FramesTaken     int      `json:"framesTaken"`
	HoneyAmount     *float64 `json:"honeyAmount"`
	HoneyAmountUnit string   `json:"honeyAmountUnit"`
	HoneyPercentage *float64 `json:"honeyPercentage"`
}

func harvestExportOut(h store.Harvest) harvestExportJSON {
	out := harvestExportJSON{
		ID: h.ID, Date: store.FormatTime(h.Date), Status: h.Status, TotalWeight: h.TotalWeight, TotalWeightUnit: h.TotalWeightUnit,
		HoneyType: h.HoneyType, WaterContent: h.WaterContent, Notes: h.Notes, HoneyLotID: h.HoneyLotID,
		Hives:     make([]harvestHiveExportJSON, 0, len(h.Hives)),
		CreatedAt: store.FormatTime(h.CreatedAt), UpdatedAt: store.FormatTime(h.UpdatedAt),
	}
	for _, hh := range h.Hives {
		out.Hives = append(out.Hives, harvestHiveExportJSON{
			ID: hh.ID, HiveID: hh.HiveID, HiveName: hh.HiveName, FramesTaken: hh.FramesTaken, HoneyAmount: hh.HoneyAmount,
			HoneyAmountUnit: hh.HoneyAmountUnit, HoneyPercentage: hh.HoneyPercentage,
		})
	}
	return out
}

// batchExportJSON is a batch inspection with its queue as stored.
type batchExportJSON struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Status      string                `json:"status"`
	StartedAt   *string               `json:"startedAt"`
	CompletedAt *string               `json:"completedAt"`
	CreatedAt   string                `json:"createdAt"`
	UpdatedAt   string                `json:"updatedAt"`
	Hives       []batchHiveExportJSON `json:"hives"`
}

type batchHiveExportJSON struct {
	ID           string  `json:"id"`
	HiveID       string  `json:"hiveId"`
	Order        int     `json:"order"`
	Status       string  `json:"status"`
	InspectionID *string `json:"inspectionId"`
	CompletedAt  *string `json:"completedAt"`
	SkippedCount int     `json:"skippedCount"`
}

// quickCheckExportJSON is a quick check with every stored field; instead
// of the subject of its creator it tells whether the subject of the
// export created it.
type quickCheckExportJSON struct {
	ID               string   `json:"id"`
	HiveID           *string  `json:"hiveId"`
	Date             string   `json:"date"`
	Note             *string  `json:"note"`
	Tags             []string `json:"tags"`
	CreatedBySubject bool     `json:"createdBySubject"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

// authoredQuickCheckJSON is a quick check the subject created at an
// apiary of someone else: the link only, the content belongs to the
// keeper.
type authoredQuickCheckJSON struct {
	ID       string  `json:"id"`
	ApiaryID string  `json:"apiaryId"`
	HiveID   *string `json:"hiveId"`
	Date     string  `json:"date"`
}

func batchExportOut(b store.Batch) batchExportJSON {
	j := batchOut(b)
	out := batchExportJSON{
		ID: j.ID, Name: j.Name, Status: j.Status, StartedAt: j.StartedAt, CompletedAt: j.CompletedAt, CreatedAt: j.CreatedAt,
		UpdatedAt: j.UpdatedAt, Hives: make([]batchHiveExportJSON, 0, len(j.Hives)),
	}
	for _, h := range j.Hives {
		out.Hives = append(out.Hives, batchHiveExportJSON{
			ID: h.ID, HiveID: h.HiveID, Order: h.Order, Status: h.Status, InspectionID: h.InspectionID,
			CompletedAt: h.CompletedAt, SkippedCount: h.SkippedCount,
		})
	}
	return out
}

type shareExportJSON struct {
	Role     string `json:"role"`
	Status   string `json:"status"`
	JoinedAt string `json:"joinedAt"`
}

// membershipExportJSON is a share of an apiary of someone else with the
// subject. missingSince is set while the subject is not in the directory.
type membershipExportJSON struct {
	ApiaryID     string  `json:"apiaryId"`
	Role         string  `json:"role"`
	Status       string  `json:"status"`
	JoinedAt     string  `json:"joinedAt"`
	MissingSince *string `json:"missingSince"`
}

type hiveExportJSON struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Notes            string             `json:"notes"`
	InstallationDate *string            `json:"installationDate"`
	Status           string             `json:"status"`
	PositionRow      *int               `json:"positionRow"`
	PositionCol      *int               `json:"positionCol"`
	Settings         store.HiveSettings `json:"settings"`
	// ParentHiveID is the mother the hive was split from.
	ParentHiveID *string   `json:"parentHiveId"`
	CreatedAt    string    `json:"createdAt"`
	UpdatedAt    string    `json:"updatedAt"`
	Boxes        []boxJSON `json:"boxes"`
	// Inspections are the stockkarte of the hive, oldest first.
	Inspections []inspectionExportJSON `json:"inspections"`
	// Actions are all actions of the hive, those at inspections too,
	// oldest first.
	Actions []actionExportJSON `json:"actions"`
	// Moves are the moves of the hive between apiaries, oldest first.
	Moves []moveExportJSON `json:"moves"`
	// VarroaCounts are the varroa counts of the hive, oldest first.
	VarroaCounts []varroaCountExportJSON `json:"varroaCounts"`
}

// moveExportJSON is a move with every stored field. Instead of the
// subject of its creator it tells whether the subject of the export moved
// the hive.
type moveExportJSON struct {
	ID               string  `json:"id"`
	GroupID          string  `json:"groupId"`
	Date             string  `json:"date"`
	FromApiaryID     *string `json:"fromApiaryId"`
	FromApiaryName   string  `json:"fromApiaryName"`
	ToApiaryID       *string `json:"toApiaryId"`
	ToApiaryName     string  `json:"toApiaryName"`
	Notes            *string `json:"notes"`
	CreatedBySubject bool    `json:"createdBySubject"`
	CreatedAt        string  `json:"createdAt"`
}

// authoredMoveJSON is a move the subject made at an apiary of someone
// else: the link only, the content belongs to the keeper.
type authoredMoveJSON struct {
	ID     string `json:"id"`
	HiveID string `json:"hiveId"`
	Date   string `json:"date"`
}

// varroaCountExportJSON is a varroa count with every stored field;
// instead of the creator whether the subject made it.
type varroaCountExportJSON struct {
	ID               string  `json:"id"`
	Method           string  `json:"method"`
	Date             string  `json:"date"`
	BoardInsertedAt  *string `json:"boardInsertedAt"`
	Mites            int     `json:"mites"`
	BeeGrams         *int    `json:"beeGrams"`
	Note             *string `json:"note"`
	CreatedBySubject bool    `json:"createdBySubject"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// authoredVarroaCountJSON is a varroa count the subject made at an apiary
// of someone else: only the link, the content belongs to the keeper.
type authoredVarroaCountJSON struct {
	ID       string `json:"id"`
	ApiaryID string `json:"apiaryId"`
	HiveID   string `json:"hiveId"`
	Date     string `json:"date"`
}

// actionExportJSON is an action with every stored field, its details as
// stored (not converted). Instead of the subject of its creator it tells
// whether the subject of the export created it.
type actionExportJSON struct {
	ID               string  `json:"id"`
	InspectionID     *string `json:"inspectionId"`
	HarvestID        *string `json:"harvestId"`
	Date             string  `json:"date"`
	Type             string  `json:"type"`
	Notes            *string `json:"notes"`
	Details          any     `json:"details"`
	CreatedBySubject bool    `json:"createdBySubject"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// authoredActionJSON is an action the subject created at an apiary of
// someone else: the link only, the content belongs to the keeper.
type authoredActionJSON struct {
	ID           string  `json:"id"`
	ApiaryID     string  `json:"apiaryId"`
	HiveID       string  `json:"hiveId"`
	InspectionID *string `json:"inspectionId"`
	Date         string  `json:"date"`
	Type         string  `json:"type"`
}

// stockItemExportJSON is an item of the subject with all its movements,
// oldest first.
type stockItemExportJSON struct {
	stockItemJSON
	Movements []stockMovementExportJSON `json:"movements"`
}

// stockMovementExportJSON is a movement; instead of the subject that
// booked it, it tells whether the subject of the export did (fillings
// only).
type stockMovementExportJSON struct {
	stockMovementJSON
	CreatedBySubject bool `json:"createdBySubject"`
}

// salesSettingsExportJSON is the setting of sales of the subject.
type salesSettingsExportJSON struct {
	Commercial bool   `json:"commercial"`
	UpdatedAt  string `json:"updatedAt"`
}

// withdrawalAckExportJSON is the confirmation of the withdrawal conflicts
// of a lot.
type withdrawalAckExportJSON struct {
	ConfirmedAt        string `json:"confirmedAt"`
	Note               string `json:"note"`
	ConfirmedBySubject bool   `json:"confirmedBySubject"`
}

// fillingExportJSON is a filling with every stored field.
type fillingExportJSON struct {
	ID               string  `json:"id"`
	JarTypeID        string  `json:"jarTypeId"`
	ProductItemID    string  `json:"productItemId"`
	Date             string  `json:"date"`
	JarCount         int     `json:"jarCount"`
	HoneyKg          float64 `json:"honeyKg"`
	BestBefore       string  `json:"bestBefore"`
	Note             *string `json:"note"`
	CreatedBySubject bool    `json:"createdBySubject"`
	CreatedAt        string  `json:"createdAt"`
}

// honeyLotExportJSON is a lot with every stored field, the IDs of its
// harvests and its fillings; withdrawal conflicts are computed and left
// out.
type honeyLotExportJSON struct {
	ID            string                   `json:"id"`
	LotNumber     string                   `json:"lotNumber"`
	HoneyType     string                   `json:"honeyType"`
	HarvestDate   string                   `json:"harvestDate"`
	QuantityKg    float64                  `json:"quantityKg"`
	Container     *string                  `json:"container"`
	WaterContent  *float64                 `json:"waterContent"`
	Notes         *string                  `json:"notes"`
	Closed        bool                     `json:"closed"`
	WithdrawalAck *withdrawalAckExportJSON `json:"withdrawalAck"`
	HarvestIDs    []string                 `json:"harvestIds"`
	Fillings      []fillingExportJSON      `json:"fillings"`
	CreatedAt     string                   `json:"createdAt"`
	UpdatedAt     string                   `json:"updatedAt"`
}

// jarTypeExportJSON is a container (jar type) with its parts; kind is
// new in 2026.11.14, every other field stays.
type jarTypeExportJSON struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	FillWeightG int    `json:"fillWeightG"`
	Archived    bool   `json:"archived"`
	Components  []struct {
		ItemID   string  `json:"itemId"`
		Quantity float64 `json:"quantity"`
	} `json:"components"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// bySub tells whether by names sub.
func bySub(by *string, sub string) bool { return by != nil && *by == sub }

func honeyLotExportOut(l store.HoneyLot, sub string) honeyLotExportJSON {
	out := honeyLotExportJSON{
		ID: l.ID, LotNumber: l.LotNumber, HoneyType: l.HoneyType, HarvestDate: store.FormatTime(l.HarvestDate), QuantityKg: l.QuantityKg,
		Container: l.Container, WaterContent: l.WaterContent, Notes: l.Notes, Closed: l.Closed, HarvestIDs: make([]string, 0, len(l.Harvests)),
		Fillings: make([]fillingExportJSON, 0, len(l.Fillings)), CreatedAt: store.FormatTime(l.CreatedAt), UpdatedAt: store.FormatTime(l.UpdatedAt),
	}
	if l.Ack != nil {
		out.WithdrawalAck = &withdrawalAckExportJSON{ConfirmedAt: store.FormatTime(l.Ack.At), Note: l.Ack.Note, ConfirmedBySubject: bySub(l.Ack.BySub, sub)}
	}
	for _, h := range l.Harvests {
		out.HarvestIDs = append(out.HarvestIDs, h.ID)
	}
	for _, f := range l.Fillings {
		out.Fillings = append(out.Fillings, fillingExportJSON{
			ID: f.ID, JarTypeID: f.JarTypeID, ProductItemID: f.ProductItemID, Date: store.FormatTime(f.Date), JarCount: f.JarCount,
			HoneyKg: f.HoneyKg, BestBefore: store.FormatTime(f.BestBefore), Note: f.Note, CreatedBySubject: bySub(f.CreatedBySub, sub),
			CreatedAt: store.FormatTime(f.CreatedAt),
		})
	}
	return out
}

func jarTypeExportOut(j store.JarType) jarTypeExportJSON {
	out := jarTypeExportJSON{
		ID: j.ID, Kind: j.Kind, Name: j.Name, FillWeightG: j.FillWeightG, Archived: j.Archived, CreatedAt: store.FormatTime(j.CreatedAt),
		UpdatedAt: store.FormatTime(j.UpdatedAt),
	}
	out.Components = make([]struct {
		ItemID   string  `json:"itemId"`
		Quantity float64 `json:"quantity"`
	}, 0, len(j.Parts))
	for _, p := range j.Parts {
		out.Components = append(out.Components, struct {
			ItemID   string  `json:"itemId"`
			Quantity float64 `json:"quantity"`
		}{p.ItemID, p.Quantity})
	}
	return out
}

// heldRecordJSON is an entry of the medicine record kept after its source
// was deleted, until heldUntil: no notes, no creator.
type heldRecordJSON struct {
	Kind                 string   `json:"kind"`
	SourceID             string   `json:"sourceId"`
	Date                 string   `json:"date"`
	MovementType         *string  `json:"movementType"`
	Product              string   `json:"product"`
	Quantity             *float64 `json:"quantity"`
	Unit                 string   `json:"unit"`
	LotNumber            *string  `json:"lotNumber"`
	Supplier             *string  `json:"supplier"`
	ExpiryDate           *string  `json:"expiryDate"`
	ApiaryName           *string  `json:"apiaryName"`
	HiveID               *string  `json:"hiveId"`
	HiveName             *string  `json:"hiveName"`
	WithdrawalPeriodDays *int     `json:"withdrawalPeriodDays"`
	Duration             *string  `json:"duration"`
	HeldUntil            string   `json:"heldUntil"`
}

// inspectionExportJSON is an inspection with every stored field. Instead
// of the subject of its creator it tells whether the subject of the export
// created it: other creators are data of others.
type inspectionExportJSON struct {
	ID                string           `json:"id"`
	Date              string           `json:"date"`
	IsAllDay          bool             `json:"isAllDay"`
	Temperature       *float64         `json:"temperature"`
	WeatherConditions *string          `json:"weatherConditions"`
	Notes             *string          `json:"notes"`
	Status            string           `json:"status"`
	Observations      observationsJSON `json:"observations"`
	Score             scoreInput       `json:"score"`
	CreatedBySubject  bool             `json:"createdBySubject"`
	CreatedAt         string           `json:"createdAt"`
	UpdatedAt         string           `json:"updatedAt"`
}

// authoredJSON is an inspection the subject created at an apiary of
// someone else: the link only, the content belongs to the keeper.
type authoredJSON struct {
	ID       string `json:"id"`
	ApiaryID string `json:"apiaryId"`
	HiveID   string `json:"hiveId"`
	Date     string `json:"date"`
	Status   string `json:"status"`
}

// export is GET /vos/export?subject=: everything stored for the subject,
// its own apiaries with hives, boxes, inspections, actions, batch
// inspections, quick checks and harvests, its shares of apiaries of others and the
// inspections, actions and quick checks it created there, its feed types,
// its treatment products, its stock, its honey lots with their fillings,
// its jar types, its held entries of the medicine record, its keeper
// data and its queens with their events.
// An unknown subject gets the same form with empty lists.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	data, err := s.Store.Export(r.Context(), sub)
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	out := struct {
		Apiaries            []apiaryExportJSON       `json:"apiaries"`
		Memberships         []membershipExportJSON   `json:"memberships"`
		AuthoredInspections []authoredJSON           `json:"authoredInspections"`
		AuthoredActions     []authoredActionJSON     `json:"authoredActions"`
		AuthoredQuickChecks []authoredQuickCheckJSON `json:"authoredQuickChecks"`
		AuthoredMoves       []authoredMoveJSON       `json:"authoredMoves"`
		// AuthoredVarroaCounts are the varroa counts it made at apiaries
		// of others; VarroaThresholds its own thresholds, null if it never
		// stored or confirmed any.
		AuthoredVarroaCounts []authoredVarroaCountJSON `json:"authoredVarroaCounts"`
		VarroaThresholds     *varroaThresholdsJSON     `json:"varroaThresholds"`
		// AuthorMissingSince is set while the subject, as the creator of
		// inspections, actions, moves, quick checks or varroa counts at apiaries of others, is
		// not in the directory.
		AuthorMissingSince *string `json:"authorMissingSince"`
		// FeedTypes are its own feed types, TreatmentProducts its own
		// products, StockItems its stock.
		FeedTypes         []feedTypeJSON        `json:"feedTypes"`
		TreatmentProducts []productJSON         `json:"treatmentProducts"`
		StockItems        []stockItemExportJSON `json:"stockItems"`
		// HoneyLots are its lots with fillings, JarTypes its jar types.
		HoneyLots []honeyLotExportJSON `json:"honeyLots"`
		JarTypes  []jarTypeExportJSON  `json:"jarTypes"`
		// HeldMedicineRecords are its entries of the medicine record kept
		// after their source was deleted (Art. 108(4) Regulation (EU)
		// 2019/6), also after /vos/erase.
		HeldMedicineRecords []heldRecordJSON `json:"heldMedicineRecords"`
		// KeeperProfile is its keeper data for the head of the medicine
		// record, null without.
		KeeperProfile *keeperProfileJSON `json:"keeperProfile"`
		// Attachments are its receipts; held ones belong to a purchase the
		// medicine record holds. The contents are in files.
		Attachments []attachmentExportJSON `json:"attachments"`
		// SalesSettings is its setting of sales, null without; Sales are
		// its sales and reversals with lines, copy of the buyer and
		// retainUntil, also those kept after /vos/erase; Customers its
		// customers.
		SalesSettings *salesSettingsExportJSON `json:"salesSettings"`
		Sales         []saleJSON               `json:"sales"`
		Customers     []customerJSON           `json:"customers"`
		// DatevSettings are its accounts and numbers of the DATEV export,
		// null without its own.
		DatevSettings *datevSettingsJSON `json:"datevSettings"`
		// Tasks are the tasks at its own apiaries, TaskSettings its
		// setting of notifications, null without one.
		Tasks        []taskJSON        `json:"tasks"`
		TaskSettings *taskSettingsJSON `json:"taskSettings"`
		// Queens are its queens with their events, oldest first.
		Queens []queenExportJSON `json:"queens"`
	}{
		Tasks:                make([]taskJSON, 0, len(data.Tasks)),
		Queens:               make([]queenExportJSON, 0, len(data.Queens)),
		Attachments:          make([]attachmentExportJSON, 0, len(data.Attachments)),
		Sales:                make([]saleJSON, 0, len(data.Sales)),
		Customers:            make([]customerJSON, 0, len(data.Customers)),
		FeedTypes:            make([]feedTypeJSON, 0, len(data.FeedTypes)),
		TreatmentProducts:    make([]productJSON, 0, len(data.TreatmentProducts)),
		StockItems:           make([]stockItemExportJSON, 0, len(data.StockItems)),
		HoneyLots:            make([]honeyLotExportJSON, 0, len(data.HoneyLots)),
		JarTypes:             make([]jarTypeExportJSON, 0, len(data.JarTypes)),
		HeldMedicineRecords:  make([]heldRecordJSON, 0, len(data.HeldRecords)),
		Apiaries:             make([]apiaryExportJSON, 0, len(data.Apiaries)),
		Memberships:          make([]membershipExportJSON, 0, len(data.Memberships)),
		AuthoredInspections:  make([]authoredJSON, 0, len(data.Authored)),
		AuthoredActions:      make([]authoredActionJSON, 0, len(data.AuthoredActions)),
		AuthoredQuickChecks:  make([]authoredQuickCheckJSON, 0, len(data.AuthoredQuickChecks)),
		AuthoredMoves:        make([]authoredMoveJSON, 0, len(data.AuthoredMoves)),
		AuthoredVarroaCounts: make([]authoredVarroaCountJSON, 0, len(data.AuthoredVarroaCounts)),
	}
	for _, a := range data.Apiaries {
		e := apiaryExportJSON{
			ID: a.ID, Name: a.Name, Location: a.Location, Latitude: a.Latitude, Longitude: a.Longitude,
			Settings:  apiarySettingsJSON{InspectionType: a.InspectionType},
			CreatedAt: store.FormatTime(a.CreatedAt), UpdatedAt: store.FormatTime(a.UpdatedAt),
			Hives:            make([]hiveExportJSON, 0, len(a.Hives)),
			Members:          make([]shareExportJSON, 0, len(a.Members)),
			BatchInspections: make([]batchExportJSON, 0, len(a.Batches)),
			QuickChecks:      make([]quickCheckExportJSON, 0, len(a.QuickChecks)),
			Harvests:         make([]harvestExportJSON, 0, len(a.Harvests)),
		}
		for _, h := range a.Harvests {
			e.Harvests = append(e.Harvests, harvestExportOut(h))
		}
		for _, b := range a.Batches {
			e.BatchInspections = append(e.BatchInspections, batchExportOut(b))
		}
		for _, c := range a.QuickChecks {
			e.QuickChecks = append(e.QuickChecks, quickCheckExportJSON{
				ID: c.ID, HiveID: c.HiveID, Date: store.FormatTime(c.Date), Note: c.Note, Tags: c.Tags,
				CreatedBySubject: c.CreatedBy != nil && *c.CreatedBy == sub,
				CreatedAt:        store.FormatTime(c.CreatedAt), UpdatedAt: store.FormatTime(c.UpdatedAt),
			})
		}
		for _, h := range a.Hives {
			he := hiveExportJSON{
				ID: h.ID, Name: h.Name, Notes: h.Notes, Status: h.Status, PositionRow: h.PositionRow, PositionCol: h.PositionCol,
				Settings: h.Settings, ParentHiveID: h.ParentHiveID, CreatedAt: store.FormatTime(h.CreatedAt), UpdatedAt: store.FormatTime(h.UpdatedAt),
				Boxes: boxesOut(h.Boxes, false), Inspections: make([]inspectionExportJSON, 0, len(h.Inspections)),
				Actions: make([]actionExportJSON, 0, len(h.Actions)), Moves: make([]moveExportJSON, 0, len(h.Moves)),
				VarroaCounts: make([]varroaCountExportJSON, 0, len(h.VarroaCounts)),
			}
			for _, m := range h.Moves {
				he.Moves = append(he.Moves, moveExportJSON{
					ID: m.ID, GroupID: m.GroupID, Date: store.FormatTime(m.Date), FromApiaryID: m.FromApiaryID, FromApiaryName: deref(m.FromName),
					ToApiaryID: m.ToApiaryID, ToApiaryName: deref(m.ToName), Notes: m.Notes,
					CreatedBySubject: m.CreatedBy != nil && *m.CreatedBy == sub, CreatedAt: store.FormatTime(m.CreatedAt),
				})
			}
			for _, c := range h.VarroaCounts {
				he.VarroaCounts = append(he.VarroaCounts, varroaCountExportJSON{
					ID: c.ID, Method: c.Method, Date: c.Date, BoardInsertedAt: c.BoardInsertedAt, Mites: c.Mites, BeeGrams: c.BeeGrams,
					Note: c.Note, CreatedBySubject: c.CreatedBy != nil && *c.CreatedBy == sub,
					CreatedAt: store.FormatTime(c.CreatedAt), UpdatedAt: store.FormatTime(c.UpdatedAt),
				})
			}
			if h.InstallationDate != nil {
				d := store.FormatTime(*h.InstallationDate)
				he.InstallationDate = &d
			}
			for _, in := range h.Inspections {
				he.Inspections = append(he.Inspections, inspectionExportJSON{
					ID: in.ID, Date: store.FormatTime(in.Date), IsAllDay: in.IsAllDay, Temperature: in.Temperature,
					WeatherConditions: in.WeatherConditions, Notes: in.Notes, Status: in.Status,
					Observations: observationsOut(in.Observations),
					Score: scoreInput{
						OverallScore: in.Scores.Overall, PopulationScore: in.Scores.Population,
						StoresScore: in.Scores.Stores, QueenScore: in.Scores.Queen,
					},
					CreatedBySubject: in.CreatedBy != nil && *in.CreatedBy == sub,
					CreatedAt:        store.FormatTime(in.CreatedAt), UpdatedAt: store.FormatTime(in.UpdatedAt),
				})
			}
			for _, a := range h.Actions {
				typ, details := actionDetailsOut(a, false)
				he.Actions = append(he.Actions, actionExportJSON{
					ID: a.ID, InspectionID: a.InspectionID, HarvestID: a.HarvestID, Date: store.FormatTime(a.Date), Type: typ, Notes: a.Notes,
					Details:          details,
					CreatedBySubject: a.CreatedBy != nil && *a.CreatedBy == sub,
					CreatedAt:        store.FormatTime(a.CreatedAt), UpdatedAt: store.FormatTime(a.UpdatedAt),
				})
			}
			e.Hives = append(e.Hives, he)
		}
		for _, m := range a.Members {
			e.Members = append(e.Members, shareExportJSON{Role: string(m.Role), Status: m.Status, JoinedAt: store.FormatTime(m.JoinedAt)})
		}
		out.Apiaries = append(out.Apiaries, e)
	}
	for _, m := range data.Memberships {
		me := membershipExportJSON{ApiaryID: m.ApiaryID, Role: string(m.Role), Status: m.Status, JoinedAt: store.FormatTime(m.JoinedAt)}
		if m.MissingSince != nil {
			t := store.FormatTime(*m.MissingSince)
			me.MissingSince = &t
		}
		out.Memberships = append(out.Memberships, me)
	}
	for _, a := range data.Authored {
		out.AuthoredInspections = append(out.AuthoredInspections, authoredJSON{
			ID: a.ID, ApiaryID: a.ApiaryID, HiveID: a.HiveID, Date: store.FormatTime(a.Date), Status: a.Status,
		})
	}
	for _, a := range data.AuthoredActions {
		out.AuthoredActions = append(out.AuthoredActions, authoredActionJSON{
			ID: a.ID, ApiaryID: a.ApiaryID, HiveID: a.HiveID, InspectionID: a.InspectionID, Date: store.FormatTime(a.Date), Type: a.Type,
		})
	}
	for _, c := range data.AuthoredQuickChecks {
		out.AuthoredQuickChecks = append(out.AuthoredQuickChecks, authoredQuickCheckJSON{
			ID: c.ID, ApiaryID: c.ApiaryID, HiveID: c.HiveID, Date: store.FormatTime(c.Date),
		})
	}
	for _, m := range data.AuthoredMoves {
		out.AuthoredMoves = append(out.AuthoredMoves, authoredMoveJSON{ID: m.ID, HiveID: m.HiveID, Date: store.FormatTime(m.Date)})
	}
	for _, c := range data.AuthoredVarroaCounts {
		out.AuthoredVarroaCounts = append(out.AuthoredVarroaCounts, authoredVarroaCountJSON(c))
	}
	if data.VarroaThresholds != nil {
		t := varroaThresholdsOut(*data.VarroaThresholds)
		out.VarroaThresholds = &t
	}
	if data.AuthorMissingSince != nil {
		t := store.FormatTime(*data.AuthorMissingSince)
		out.AuthorMissingSince = &t
	}
	for _, t := range data.FeedTypes {
		out.FeedTypes = append(out.FeedTypes, feedTypeOut(t))
	}
	for _, p := range data.TreatmentProducts {
		out.TreatmentProducts = append(out.TreatmentProducts, productOut(p, sub))
	}
	for _, it := range data.StockItems {
		e := stockItemExportJSON{stockItemJSON: stockItemOut(it.StockItem), Movements: make([]stockMovementExportJSON, 0, len(it.Movements))}
		for _, m := range it.Movements {
			e.Movements = append(e.Movements, stockMovementExportJSON{stockMovementOut(m), bySub(m.CreatedBySub, sub)})
		}
		out.StockItems = append(out.StockItems, e)
	}
	for _, l := range data.HoneyLots {
		out.HoneyLots = append(out.HoneyLots, honeyLotExportOut(l, sub))
	}
	for _, j := range data.JarTypes {
		out.JarTypes = append(out.JarTypes, jarTypeExportOut(j))
	}
	for _, h := range data.HeldRecords {
		out.HeldMedicineRecords = append(out.HeldMedicineRecords, heldRecordJSON{
			Kind: h.Kind, SourceID: h.SourceID, Date: store.FormatTime(h.Date), MovementType: h.MovementType, Product: h.Product,
			Quantity: h.Quantity, Unit: h.Unit, LotNumber: h.LotNumber, Supplier: h.Supplier, ExpiryDate: optTime(h.ExpiryDate),
			ApiaryName: h.ApiaryName, HiveID: h.HiveID, HiveName: h.HiveName, WithdrawalPeriodDays: h.WithdrawalPeriodDays,
			Duration: h.Duration, HeldUntil: store.FormatTime(h.HeldUntil),
		})
	}
	if data.KeeperProfile != nil {
		p := keeperProfileOut(data.KeeperProfile)
		out.KeeperProfile = &p
	}
	exported := make([]exportFileJSON, 0, len(data.Attachments))
	for _, a := range data.Attachments {
		out.Attachments = append(out.Attachments, attachmentExportJSON{attachmentJSON: attachmentOut(a), TargetKind: a.TargetKind,
			TargetID: a.TargetID, Held: a.Held})
		exported = append(exported, exportFileJSON{ID: a.ID, Name: a.Name, Type: a.Type, Size: a.Size, SHA256: a.SHA256})
	}
	if data.SalesSettings != nil {
		out.SalesSettings = &salesSettingsExportJSON{data.SalesSettings.Commercial, store.FormatTime(data.SalesSettings.UpdatedAt)}
	}
	if data.DatevSettings != nil {
		d := datevSettingsOut(*data.DatevSettings)
		out.DatevSettings = &d
	}
	for _, x := range data.Sales {
		j, err := saleOut(x)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		out.Sales = append(out.Sales, j)
	}
	for _, c := range data.Customers {
		out.Customers = append(out.Customers, customerOut(c))
	}
	for _, t := range data.Tasks {
		out.Tasks = append(out.Tasks, s.taskOut(t))
	}
	if data.TaskSettings != nil {
		out.TaskSettings = &taskSettingsJSON{data.TaskSettings.Notify}
	}
	for _, q := range data.Queens {
		e := queenExportJSON{ID: q.ID, HiveID: q.HiveID, Year: q.Year, Color: colorOf(q.Year), Marked: q.Marked, Clipped: q.Clipped,
			Source: q.Source, Status: q.Status, Line: q.Line, Notes: q.Notes, InstalledAt: optTime(q.InstalledAt),
			ReplacedAt: optTime(q.ReplacedAt), StatusChangedAt: store.FormatTime(q.StatusChangedAt),
			CreatedAt: store.FormatTime(q.CreatedAt), UpdatedAt: store.FormatTime(q.UpdatedAt), Events: make([]queenEventExportJSON, 0, len(q.Events))}
		for _, ev := range q.Events {
			e.Events = append(e.Events, queenEventExportJSON{ID: ev.ID, FromHiveID: ev.FromHiveID, ToHiveID: ev.ToHiveID,
				Date: store.FormatTime(ev.Date), Kind: ev.Kind, Notes: ev.Notes})
		}
		out.Queens = append(out.Queens, e)
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string           `json:"contract"`
		Module   string           `json:"module"`
		Data     any              `json:"data"`
		Files    []exportFileJSON `json:"files"`
	}{"vos-export.v1", s.ModuleID, out, exported})
}

// queenExportJSON is an own queen in the export with all her events.
type queenExportJSON struct {
	ID              string                 `json:"id"`
	HiveID          *string                `json:"hiveId"`
	Year            *int                   `json:"year"`
	Color           *string                `json:"color"`
	Marked          bool                   `json:"marked"`
	Clipped         bool                   `json:"clipped"`
	Source          *string                `json:"source"`
	Status          string                 `json:"status"`
	Line            *string                `json:"line"`
	Notes           *string                `json:"notes"`
	InstalledAt     *string                `json:"installedAt"`
	ReplacedAt      *string                `json:"replacedAt"`
	StatusChangedAt string                 `json:"statusChangedAt"`
	CreatedAt       string                 `json:"createdAt"`
	UpdatedAt       string                 `json:"updatedAt"`
	Events          []queenEventExportJSON `json:"events"`
}

type queenEventExportJSON struct {
	ID         string  `json:"id"`
	FromHiveID *string `json:"fromHiveId"`
	ToHiveID   *string `json:"toHiveId"`
	Date       string  `json:"date"`
	Kind       string  `json:"kind"`
	Notes      *string `json:"notes"`
}

// attachmentExportJSON is a receipt in the export with its target.
type attachmentExportJSON struct {
	attachmentJSON
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	Held       bool   `json:"held"`
}

// exportFileJSON is an entry of files in vos-export.v1; the content comes
// from /vos/export/files/{id}.
type exportFileJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// erase is POST /vos/erase?subject=: deletes every apiary of the subject
// with its hives, boxes, inspections, actions, batch inspections, quick
// checks, harvests and shares, its honey lots, fillings and jar types, its
// feed types, treatment products and stock, its shares of
// apiaries of others, its link as the creator of inspections, actions
// and quick checks there, its keeper data, its customers, its setting of
// sales and its queens, and ends the subject's sessions. The entries of its medicine
// record are held first while the record lasts (store.Erase); then
// retained names medicine_record_holds, without content. The protected
// receipts of the held purchases stay with them (attachments, held); the
// files of the others go after the commit. Its sales stay in place until
// their retain_until; then retained names sales.
// It is idempotent and answers the same until the holds end.
func (s *server) erase(w http.ResponseWriter, r *http.Request) {
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	// Sessions go first: an open tab must not write new data after the
	// rows are gone.
	if s.Sessions != nil {
		s.Sessions.DropSubject(sub)
	}
	if err := s.Store.Erase(r.Context(), sub); err != nil {
		s.vosFail(w, r, err)
		return
	}
	// The files of the receipts that went, after the commit; a content
	// another keeper uses stays.
	if s.Files != nil {
		if _, err := s.Files.Collect(r.Context(), s.Store); err != nil {
			s.vosFail(w, r, err)
			return
		}
	}
	// What stays is read back the way the export shows it.
	left, err := s.Store.Export(r.Context(), sub)
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	retained := []string{}
	if len(left.HeldRecords) > 0 {
		retained = append(retained, "medicine_record_holds")
	}
	if len(left.Sales) > 0 {
		retained = append(retained, "sales")
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string   `json:"contract"`
		Module   string   `json:"module"`
		Status   string   `json:"status"`
		Retained []string `json:"retained"`
	}{"vos-erase.v1", s.ModuleID, "erased", retained})
}

// text in German and English.
type i18n struct {
	De string `json:"de"`
	En string `json:"en"`
}

// record is one processing of personal data, the contribution of the
// module to the record of processing activities (Art. 30 GDPR).
type record struct {
	ID string `json:"id"`
	// Storage is where the data lives: a table of the database, or
	// "memory" for data that is never written.
	Storage    string `json:"storage"`
	Purpose    i18n   `json:"purpose"`
	Categories i18n   `json:"data_categories"`
	Subjects   i18n   `json:"data_subjects"`
	LegalBasis i18n   `json:"legal_basis"`
	Retention  i18n   `json:"retention"`
	// RetentionDays is the fixed period, 0 for less than a day; nil when
	// the end depends on an event.
	RetentionDays *int `json:"retention_days"`
	Recipients    i18n `json:"recipients"`
	// RecipientCategories classifies Recipients (vos-records.v2); empty
	// for nobody.
	RecipientCategories []string `json:"recipient_categories"`
	// ThirdCountryTransfers lists transfers outside the EU/EEA; nil is
	// none.
	ThirdCountryTransfers []transfer `json:"third_country_transfers"`
}

// transfer is a transfer to a third country (vos-records.v2).
type transfer struct {
	// Country is the ISO 3166-1 alpha-2 code.
	Country   string `json:"country"`
	Recipient i18n   `json:"recipient"`
	// Safeguard is adequacy, scc, bcr or derogation (Art. 45–49 GDPR).
	Safeguard string `json:"safeguard"`
	Details   i18n   `json:"details"`
}

// Recipient categories of vos-records.v2.
var (
	internalOnly = []string{"internal"}
	thirdParty   = []string{"third_party"}
	noRecipients = []string{}
)

// osmTransfer is the transfer of the browser to a default host of the
// OpenStreetMap Foundation in the United Kingdom.
func osmTransfer(recipient, details i18n) transfer {
	return transfer{Country: "GB", Recipient: recipient, Safeguard: "adequacy", Details: details}
}

var (
	mapTilesRecipient = i18n{
		De: "OpenStreetMap Foundation (Kachel-Host tile.openstreetmap.org)",
		En: "OpenStreetMap Foundation (tile host tile.openstreetmap.org)",
	}
	mapTilesDetails = i18n{
		De: "Angemessenheitsbeschluss der EU-Kommission für das Vereinigte Königreich. Gilt für den Standard-Kachel-Host; stellt der Verein über IMKEREI_MAP_TILES einen anderen Host ein, braucht dieser eigene Angaben (mit off gibt es keine Übermittlung). Der Browser lädt Kartenbilder nur nach einem Klick. Die OSMF liefert die Kacheln über das CDN Fastly (USA) aus; siehe Datenschutzerklärung der OSMF.",
		En: "Adequacy decision of the European Commission for the United Kingdom. Applies to the default tile host; if the club sets another host through IMKEREI_MAP_TILES, that host needs its own details (with off there is no transfer). The browser loads map images only after a click. The OSMF delivers the tiles through the CDN Fastly (USA); see the privacy policy of the OSMF.",
	}
	geocoderRecipient = i18n{
		De: "OpenStreetMap Foundation (Geocoder Nominatim, nominatim.openstreetmap.org)",
		En: "OpenStreetMap Foundation (geocoder Nominatim, nominatim.openstreetmap.org)",
	}
	geocoderDetails = i18n{
		De: "Angemessenheitsbeschluss der EU-Kommission für das Vereinigte Königreich. Gilt für den Standard-Geocoder; stellt der Verein über IMKEREI_GEOCODER einen anderen Dienst ein, braucht dieser eigene Angaben (mit off gibt es keine Übermittlung). Der Browser sendet den Suchbegriff nur nach einem Klick.",
		En: "Adequacy decision of the European Commission for the United Kingdom. Applies to the default geocoder; if the club sets another service through IMKEREI_GEOCODER, that service needs its own details (with off there is no transfer). The browser sends the search term only after a click.",
	}
)

// toms are the measures of the module on top of the core's.
var toms = []i18n{
	{
		De: "Das Modul läuft ohne Internetzugang (egress: false); Kartenbilder und die Adresssuche online lädt nur der Browser, und nur nach einem Klick. Der Verein kann beide Dienste abschalten oder eigene einstellen.",
		En: "The module runs without internet access (egress: false); only the browser loads map images and the online address search, and only after a click. The club can switch both services off or set its own.",
	},
	{
		De: "Helfer sehen nur freigegebene Stände; vom Lager nur Einheit und offene Chargen des Mittels, das sie bei einer Behandlung wählen, ohne Lieferant, Preis und Bestand; Bestandsbuch und Betriebsdaten der Halterin oder des Halters nie.",
		En: "Helpers see only apiaries shared with them; of the stock only the unit and open medicine batches of the product they choose for a treatment, without supplier, price and stock; never the keeper's medicine record or business details.",
	},
	{
		De: "Ohne Netz erfasste Daten bleiben nur im Browser der Modul-Subdomain, wartende Eingaben höchstens 14 Tage, Schnappschüsse höchstens 7 Tage; Schnappschüsse werden verworfen, sobald ein anderer Zugang das Modul auf dem Gerät öffnet.",
		En: "Data captured without network stays only in the browser of the module subdomain, waiting entries at most 14 days, snapshots at most 7 days; snapshots are dropped once another account opens the module on the device.",
	},
}

func days(n int) *int { return &n }

var (
	members = i18n{
		De: "Mitglieder des Vereins, die Bienen halten",
		En: "Members of the club who keep bees",
	}
	// helpers are those a keeper shares an apiary with.
	helpers = i18n{
		De: "Helfer von Halterinnen und Haltern: Mitglieder des Vereins und Gäste ohne Mitgliedschaft aus „Meine Helfer“",
		En: "Helpers of keepers: members of the club and guests without membership from \"My helpers\"",
	}
	beekeeping = i18n{
		De: "Bestandsführung der eigenen Bienenhaltung",
		En: "Keeping records of one's own beekeeping",
	}
	contract = i18n{
		De: "Art. 6 Abs. 1 lit. b und f DSGVO (Leistung des Vereins für seine Mitglieder)",
		En: "Art. 6(1)(b) and (f) GDPR (service of the club for its members)",
	}
	untilDeleted = i18n{
		De: "Bis die Halterin oder der Halter die Daten löscht oder der Kern sie beim Austritt löscht (/vos/erase, Art. 17 DSGVO)",
		En: "Until the keeper deletes them or the core erases them when the member leaves (/vos/erase, Art. 17 GDPR)",
	}
	withAction = i18n{
		De: "Mit der Aktion: einzeln, mit der Durchsicht, dem Volk, dem Stand oder /vos/erase der Halterin oder des Halters",
		En: "With the action: on its own, with the inspection, the hive, the apiary or /vos/erase of the keeper",
	}
	medicineRecord = i18n{
		De: "Bestandsführung und Bestandsbuch für Tierarzneimittel der eigenen Bienenhaltung (Art. 108 VO (EU) 2019/6)",
		En: "Keeping records and the record of veterinary medicines of one's own beekeeping (Art. 108 Regulation (EU) 2019/6)",
	}
	// stockKeeping is the purpose of the stock: medicines and working
	// material.
	stockKeeping = i18n{
		De: medicineRecord.De + "; Bestandsführung Arbeitsmaterial (Futter, Material, Verpackung, Sonstiges) mit Abbuchung bei Fütterungen und Abfüllungen; Fertigware Honig je Los mit Mindesthaltbarkeit",
		En: medicineRecord.En + "; keeping stock of working material (feed, supplies, packaging, other), with feedings and fillings booking their consumption; finished honey per lot with best-before date",
	}
	// honeyKeeping is the purpose of lots, fillings and jar types.
	honeyKeeping = i18n{
		De: "Bestandsführung und Rückverfolgung des eigenen Honigs: Honigchargen aus Ernten, Abfüllung in Gebinde, Rückverfolgung jedes Loses zu Ernten, Völkern und Behandlungen (Art. 18 VO (EG) 178/2002)",
		En: "Keeping stock and tracing one's own honey: honey batches from harvests, filling into containers, tracing each lot back to harvests, hives and treatments (Art. 18 Regulation (EC) 178/2002)",
	}
	// keeperOnly: lots, fillings and jar types are for the keeper alone.
	keeperOnly = i18n{
		De: "Nur die Halterin oder der Halter (Recht imkerei.staende.schreiben), keine Helfer; Auskunft über /vos/export",
		En: "Only the keeper (right imkerei.staende.schreiben), no helpers; access requests through /vos/export",
	}
	// byKeeperOrErase: R4 is open; a hold until the end of a period may
	// follow.
	byKeeperOrErase = i18n{
		De: "Bis die Halterin oder der Halter sie löscht oder /vos/erase läuft",
		En: "Until the keeper deletes them or /vos/erase runs",
	}
	// salesPurpose, salesDuty, salesRetention and salesRecipients are those
	// of sales (3e-i).
	salesPurpose = i18n{
		De: "Verkauf von Honig und anderer Fertigware der eigenen Imkerei mit Belegnummer: Bestand je Los, Rückverfolgung (Art. 18 VO (EG) 178/2002), Auswertung; bei gewerblichen Halterinnen und Haltern Buchungsbeleg",
		En: "Selling honey and other finished goods of one's own beekeeping with a receipt number: stock per lot, tracing (Art. 18 Regulation (EC) 178/2002), evaluation; for commercial keepers the accounting record",
	}
	salesDuty = i18n{
		De: "Art. 6 Abs. 1 lit. b und f DSGVO (Leistung des Vereins für seine Mitglieder); für die Halterin oder den Halter Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 18 VO (EG) 178/2002, gewerblich auch § 147 AO; Löschung bis zur Frist ausgesetzt (Art. 17 Abs. 3 lit. b DSGVO)",
		En: "Art. 6(1)(b) and (f) GDPR (service of the club for its members); for the keeper Art. 6(1)(c) GDPR in conjunction with Art. 18 Regulation (EC) 178/2002, commercially also § 147 AO; erasure suspended until the end of the period (Art. 17(3)(b) GDPR)",
	}
	salesRetention = i18n{
		De: "Unveränderbar bis zum Ende der Frist, dann automatisch gelöscht (beim Start und stündlich): nicht gewerblich (Vorgabe) 3 Jahre ab Ende des Kalenderjahres des Belegs, gewerblich 10 Jahre (R8). Die Frist steht beim Schreiben fest (Schalter „gewerblich“ zu diesem Zeitpunkt), ein Storno hat mindestens die seines Verkaufs. Bleibt nach dem Löschen des Kunden und nach /vos/erase an Ort und Stelle",
		En: "Immutable until the end of the period, then deleted automatically (at start and every hour): not commercial (default) 3 years after the end of the calendar year of the receipt, commercial 10 years (R8). The period is fixed when the sale is written (switch \"commercial\" at that time), a reversal has at least that of its sale. Stays in place after the customer is deleted and after /vos/erase",
	}
	salesRecipients = i18n{
		De: "Nur die Halterin oder der Halter (Recht imkerei.verkauf), keine Helfer und Gäste; Auskunft über /vos/export und für Kunden über den Export des Kunden",
		En: "Only the keeper (right imkerei.verkauf), no helpers or guests; access requests through /vos/export and for customers through the export of the customer",
	}
	customersOfKeepers = i18n{
		De: "Kundinnen und Kunden von Halterinnen und Haltern (auch Nichtmitglieder, auch Läden als Wiederverkäufer)",
		En: "Customers of keepers (non-members too, also shops as resellers)",
	}
	customerContract = i18n{
		De: "Für die Halterin oder den Halter Art. 6 Abs. 1 lit. b und f DSGVO (Kaufvertrag, Kontakt); der Verein verarbeitet im Auftrag (Art. 28 DSGVO, R12)",
		En: "For the keeper Art. 6(1)(b) and (f) GDPR (contract of sale, contact); the club processes on behalf (Art. 28 GDPR, R12)",
	}
	recordDuty = i18n{
		De: "Art. 6 Abs. 1 lit. b und f DSGVO (Leistung des Vereins für seine Mitglieder); für die Halterin oder den Halter Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 108 VO (EU) 2019/6",
		En: "Art. 6(1)(b) and (f) GDPR (service of the club for its members); for the keeper Art. 6(1)(c) GDPR in conjunction with Art. 108 Regulation (EU) 2019/6",
	}
	keeperAndHelpers = i18n{
		De: "Die Halterin oder der Halter und die von ihr oder ihm freigegebenen Helfer (Vereinsmitglieder); Auskunft über den Kern (/vos/export)",
		En: "The keeper and the helpers the keeper shared the apiary with (members of the club); access requests through the core (/vos/export)",
	}
	// keeperHelpersAndAI adds the reading tools of the MCP gateway
	// (mcptool.go): the AI application the person connects themselves is a
	// third party; the club transfers nothing to a third country.
	keeperHelpersAndAI = i18n{
		De: keeperAndHelpers.De + "; Auszüge (Namen, Freigabe (eigener Stand, Ansehen oder Bearbeiten), Status, Zahl der Völker, Datum, Stärke und Bewertung der letzten Durchsicht, ohne Notizen, Orte und Personen) auf Abruf des Zugangs über den Kern an eine KI-Anwendung, die die Person selbst verbunden hat – Dritte in eigener Verantwortung",
		En: keeperAndHelpers.En + "; extracts (names, role, status, number of hives, date, strength and score of the last inspection, without notes, places and persons) on request of the account through the core to an AI application the person connected themselves – third parties under their own responsibility",
	}
	internalAndAI = []string{"internal", "third_party"}
	processing    = []record{
		{
			ID: "apiaries", Storage: "apiaries", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: keeperHelpersAndAI,
			RecipientCategories: internalAndAI,
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Name und Ort des Stands, Koordinaten (oft der Wohnort), Einstellungen, Zeitstempel",
				En: "Pseudonymous identifier of the keeper (per module), name and place of the apiary, coordinates (often the home address), settings, timestamps",
			},
		},
		{
			ID: "hives", Storage: "hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: keeperHelpersAndAI,
			RecipientCategories: internalAndAI,
			Categories: i18n{
				De: "Völker eines Stands: Name, Notizen (Freitext), Aufstellungsdatum, Status, Position, Einstellungen, Zeitstempel",
				En: "Hives of an apiary: name, notes (free text), installation date, status, position, settings, timestamps",
			},
		},
		{
			ID: "boxes", Storage: "boxes", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted, Recipients: keeperAndHelpers,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Zargen eines Volks: Position, Rähmchenzahl, Absperrgitter, Art, Bauform, Rähmchenmaß, Farbe, Zeitpunkt des Aufsetzens, Einwinterung; Personenbezug nur über den Stand",
				En: "Boxes of a hive: position, number of frames, queen excluder, type, variant, frame size, colour, time added, winterised; personal only through the apiary",
			},
		},
		{
			ID: "inspections", Storage: "inspections", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Recipients: keeperHelpersAndAI,
			RecipientCategories: internalAndAI,
			Categories: i18n{
				De: "Durchsichten eines Volks (Stockkarte): Datum, Status, Temperatur, Wetter, Notizen (Freitext, kann Personenbezug enthalten), Bewertung (nur von Hand gesetzte Werte), Zeitstempel; pseudonyme Kennung (je Modul) der Person, die die Durchsicht angelegt hat, kein Name",
				En: "Inspections of a hive (hive record): date, status, temperature, weather, notes (free text, may hold personal data), scores (only those set by hand), timestamps; pseudonymous identifier (per module) of the person who created the inspection, no name",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter die Durchsicht löscht, das Volk oder der Stand endgültig gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Verfasserin oder des Verfassers an fremden Ständen endet mit ihrem oder seinem /vos/erase (Austritt) oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht, auch nach Verlassen des Stands, Entfernen durch die Halterin oder den Halter oder Umzug des Volks; an eigenen Ständen mit dem /vos/erase. Notizen eines Helfers bleiben Teil der Stockkarte der Halterin oder des Halters; Berichtigung und Löschung über sie oder ihn",
				En: "Until the keeper deletes the inspection, the hive or the apiary is deleted for good, or /vos/erase of the keeper runs. The identifier of the creator at apiaries of others ends with the creator's /vos/erase (leaving the club) or 30 days after going missing from the member directory once no share is left, also after leaving the apiary, being removed by the keeper or a move of the hive; at own apiaries with the /vos/erase. Notes of a helper stay part of the keeper's hive record; correction and erasure through the keeper",
			},
		},
		{
			ID: "inspection_deletions", Storage: "inspection_deletions", Subjects: members, LegalBasis: contract, RetentionDays: days(30),
			RecipientCategories: noRecipients,
			Recipients:          i18n{De: "Niemand; nur das Modul prüft damit eine Wiederholung", En: "Nobody; only the module checks a repeat with it"},
			Purpose: i18n{
				De: "Grabsteine gelöschter Durchsichten: doppeltes Senden einer Löschung ohne Netz (Warteschlange des Geräts) erkennen",
				En: "Tombstones of deleted inspections: telling the repeat of a delete sent from the offline queue of a device",
			},
			Categories: i18n{
				De: "Nur Kennungen und eine Zeit: Kennung der gelöschten Durchsicht, zufällige Kennung des Befehls, Stand, Zeitpunkt der Löschung; kein Subject, kein Inhalt; Personenbezug nur über den Stand",
				En: "Identifiers and a time only: identifier of the deleted inspection, random identifier of the command, apiary, time of the delete; no subject, no content; personal only through the apiary",
			},
			Retention: i18n{
				De: "30 Tage nach der Löschung, dann automatisch gelöscht (beim Start und stündlich); früher mit dem Stand oder /vos/erase der Halterin oder des Halters. Kein Export, da ohne Inhalt",
				En: "30 days after the delete, then deleted automatically (at start and every hour); earlier with the apiary or /vos/erase of the keeper. No export, as it has no content",
			},
		},
		{
			ID: "inspection_observations", Storage: "inspection_observations", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalAndAI,
			Retention:           untilDeleted, Recipients: keeperHelpersAndAI,
			Categories: i18n{
				De: "Beobachtungen einer Durchsicht als Typ und Wert: Stärke, Brut, Futter, Pollen, Weiselzellen, Rähmchenzahlen, Brutbild, Merkmale und Erinnerungen",
				En: "Observations of an inspection as type and value: strength, brood, stores, pollen, queen cells, frame counts, brood pattern, badges and reminders",
			},
		},
		{
			ID: "actions", Storage: "actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Recipients: keeperAndHelpers,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Aktionen an einem Volk (Stockkarte), einzeln oder bei einer Durchsicht: Art, Datum, Notizen (Freitext, kann Personenbezug enthalten), Zeitstempel; pseudonyme Kennung (je Modul) der Person, die die Aktion angelegt hat, kein Name; Änderungen der Zargen ohne Kennung",
				En: "Actions at a hive (hive record), alone or at an inspection: type, date, notes (free text, may hold personal data), timestamps; pseudonymous identifier (per module) of the person who created the action, no name; changes of the boxes without identifier",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter die Aktion löscht, die Durchsicht, das Volk oder der Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Verfasserin oder des Verfassers an fremden Ständen endet wie bei Durchsichten mit ihrem oder seinem /vos/erase oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht; an eigenen Ständen mit dem /vos/erase. Notizen eines Helfers bleiben Teil der Stockkarte der Halterin oder des Halters; Berichtigung und Löschung über sie oder ihn",
				En: "Until the keeper deletes the action, the inspection, the hive or the apiary is deleted, or /vos/erase of the keeper runs. The identifier of the creator at apiaries of others ends, as for inspections, with the creator's /vos/erase or 30 days after going missing from the member directory once no share is left; at own apiaries with the /vos/erase. Notes of a helper stay part of the keeper's hive record; correction and erasure through the keeper",
			},
		},
		{
			ID: "feeding_actions", Storage: "feeding_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Fütterungen: Futtersorte (Freitext oder Kopie des Namens einer eigenen Sorte der Halterin oder des Halters, mit Verweis), Menge und Einheit, Konzentration (Freitext), Dichte und Zuckeranteil (bei einer eigenen Sorte deren Kopie), berechnete Futter- und Zuckermasse, zugegebenes Wasser; Personenbezug nur über den Stand und die Freitexte",
				En: "Feedings: feed type (free text or the copied label of an own feed type of the keeper, with the link), amount and unit, concentration (free text), density and sugar content (copied from an own feed type), derived feed and sugar mass, water added; personal only through the apiary and the free texts",
			},
		},
		{
			ID: "frame_actions", Storage: "frame_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Gegebene oder genommene Rähmchen (Anzahl); Personenbezug nur über den Stand",
				En: "Frames added or taken (count); personal only through the apiary",
			},
		},
		{
			ID: "box_configuration_actions", Storage: "box_configuration_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Protokoll der Zargen: hinzugefügte und entfernte Zargen und Rähmchen, Summen danach, Art und Rähmchenzahl jeder Zarge; Personenbezug nur über den Stand",
				En: "Log of the boxes: boxes and frames added and removed, totals afterwards, type and frame count of every box; personal only through the apiary",
			},
		},
		{
			ID: "maintenance_actions", Storage: "maintenance_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Pflege an Zarge, Boden oder Deckel: gereinigt oder ersetzt; Personenbezug nur über den Stand",
				En: "Care of box, bottom board or cover: cleaned or replaced; personal only through the apiary",
			},
		},
		{
			ID: "status_change_actions", Storage: "status_change_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Statuswechsel eines Volks: Status vorher und nachher als feste Codes (etwa eingegangen, verkauft); Personenbezug nur über den Stand",
				En: "Status changes of a hive: status before and after as fixed codes (such as dead, sold); personal only through the apiary",
			},
		},
		{
			ID: "split_actions", Storage: "split_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Ableger: Kennung der Teilung, Seite der Teilung (Muttervolk oder Ableger), das andere Volk, Zahl der umgebuchten Rähmchen, Verbleib der Königin als fester Code; Personenbezug nur über den Stand",
				En: "Splits: identifier of the split, role (mother or daughter), the other hive, number of frames moved, where the queen went as a fixed code; personal only through the apiary",
			},
		},
		{
			ID: "queens", Storage: "queens", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Recipients: keeperAndHelpers,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Königinnen der Völker: Volk, Jahrgang (die Farbe wird daraus berechnet, nicht gespeichert), gezeichnet, geschnitten, Herkunft und Status als feste Codes, Linie und Notizen (Freitext, kann Personen wie Züchterinnen und Züchter nennen), Daten der Einweiselung, Umweiselung und des Statuswechsels, Zeitstempel; pseudonyme Kennung (je Modul) der Halterin oder des Halters, keine Kennung der Person, die sie eingetragen hat",
				En: "Queens of the hives: hive, year (the colour is derived from it, not stored), marked, clipped, source and status as fixed codes, line and notes (free text, may name persons such as breeders), dates of installation, replacement and status change, timestamps; pseudonymous identifier (per module) of the keeper, no identifier of the person who entered them",
			},
			Retention: i18n{
				De: "Bis die Halterin, der Halter oder ein Helfer mit Schreibrecht die Königin löscht, das Volk, in dem sie ist, oder der Stand endgültig gelöscht wird oder /vos/erase der Halterin oder des Halters läuft",
				En: "Until the keeper or a helper who may write deletes the queen, the hive she is in or the apiary is deleted for good, or /vos/erase of the keeper runs",
			},
		},
		{
			ID: "queen_events", Storage: "queen_events", Purpose: beekeeping, Subjects: members, LegalBasis: contract, Recipients: keeperAndHelpers,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Verlauf einer Königin: Art als fester Code (Einweiselung, Umweiselung, Ableger, Rückgängig, Umzug, entfernt), Datum, Volk vorher und nachher, Notiz (Freitext, kann Personenbezug enthalten); Personenbezug sonst nur über die Königin",
				En: "History of a queen: kind as a fixed code (installation, requeening, split, undo, transfer, removed), date, hive before and after, note (free text, may hold personal data); otherwise personal only through the queen",
			},
			Retention: i18n{
				De: "Mit der Königin; der Verweis auf ein Volk endet, wenn das Volk gelöscht wird",
				En: "With the queen; the link to a hive ends when the hive is deleted",
			},
		},
		{
			ID: "hives.parent_hive_id", Storage: "hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Herkunft eines Volks: das Muttervolk, von dem es abgelegt wurde; Personenbezug nur über den Stand",
				En: "Origin of a hive: the mother it was split from; personal only through the apiary",
			},
			Retention: i18n{
				De: "Mit dem Volk; der Verweis endet, wenn das Muttervolk gelöscht wird",
				En: "With the hive; the link ends when the mother is deleted",
			},
		},
		{
			ID: "batch_inspections", Storage: "batch_inspections", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Sammel-Durchsichten eines Stands (mehrere Völker nacheinander): Name (Freitext), Status, Beginn, Abschluss, Zeitstempel; keine Kennung der Person, die sie angelegt hat",
				En: "Batch inspections of an apiary (several hives in a row): name (free text), status, start, completion, timestamps; no identifier of the person who created them",
			},
			Retention: i18n{
				De: "Bis die Halterin, der Halter oder ein Helfer mit Schreibrecht die Sammel-Durchsicht löscht (in jedem Status), der Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft; die damit angelegten Durchsichten bleiben",
				En: "Until the keeper or a helper who may write deletes the batch inspection (in any status), the apiary is deleted, or /vos/erase of the keeper runs; the inspections made with it stay",
			},
		},
		{
			ID: "batch_inspection_hives", Storage: "batch_inspection_hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Warteschlange einer Sammel-Durchsicht: Volk, Reihenfolge, Status, zugehörige Durchsicht, Zeitpunkt der Erledigung, Zahl der Überspringungen; Personenbezug nur über den Stand",
				En: "Queue of a batch inspection: hive, order, status, the inspection made, time of completion, number of skips; personal only through the apiary",
			},
			Retention: i18n{
				De: "Mit der Sammel-Durchsicht oder dem Volk; die Verknüpfung zur Durchsicht endet mit deren Löschung",
				En: "With the batch inspection or the hive; the link to the inspection ends when it is deleted",
			},
		},
		{
			ID: "quick_checks", Storage: "quick_checks", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Schnellkontrollen an einem Stand oder Volk: Datum, Notiz (Freitext, kann Personenbezug enthalten), Merkmale und Erinnerungen als feste Codes, Zeitstempel; pseudonyme Kennung (je Modul) der Person, die sie angelegt hat, kein Name",
				En: "Quick checks at an apiary or hive: date, note (free text, may hold personal data), badges and reminders as fixed codes, timestamps; pseudonymous identifier (per module) of the person who created them, no name",
			},
			Retention: i18n{
				De: "Bis die Schnellkontrolle einzeln, mit dem Volk oder dem Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Verfasserin oder des Verfassers an fremden Ständen endet wie bei Durchsichten mit ihrem oder seinem /vos/erase oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht; an eigenen Ständen mit dem /vos/erase. Notizen eines Helfers gehören zur Stockkarte der Halterin oder des Halters",
				En: "Until the quick check is deleted on its own, with the hive or the apiary, or /vos/erase of the keeper runs. The identifier of the creator at apiaries of others ends, as for inspections, with the creator's /vos/erase or 30 days after going missing from the member directory once no share is left; at own apiaries with the /vos/erase. Notes of a helper belong to the keeper's hive record",
			},
		},
		{
			ID: "varroa_counts", Storage: "varroa_counts", Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Purpose: i18n{
				De: "Bestandsgesundheit/Varroa-Überwachung: Befall eines Volks mit der Varroamilbe verfolgen und anzeigen, wann die Schadschwelle des Monats überschritten ist",
				En: "Colony health/varroa monitoring: following the infestation of a hive with the varroa mite and showing when the threshold of the month is exceeded",
			},
			Categories: i18n{
				De: "Varroa-Zählungen eines Volks: Methode (natürlicher Milbenfall, Puderzucker- oder Auswaschprobe), Zähltag, Tag des Einschiebens der Windel, Zahl der Milben, Gewicht der Bienenprobe, Notiz (Freitext, kann Personenbezug enthalten), Zeitstempel; pseudonyme Kennung (je Modul) der Person, die gezählt hat, kein Name",
				En: "Varroa counts of a hive: method (natural mite fall, sugar roll or alcohol wash), day of the count, day the board went in, number of mites, weight of the bee sample, note (free text, may hold personal data), timestamps; pseudonymous identifier (per module) of the person who counted, no name",
			},
			Retention: i18n{
				De: "Wie Durchsichten: bis die Zählung einzeln gelöscht wird (die Halterin oder der Halter jede, ein Helfer nur die eigene), das Volk oder der Stand endgültig gelöscht wird oder /vos/erase der Halterin oder des Halters läuft. Die Kennung der Person, die an fremden Ständen gezählt hat, endet mit ihrem /vos/erase oder 30 Tage nach dem Fehlen im Mitgliederverzeichnis, sobald keine Freigabe mehr besteht; die Zählung bleibt beim Volk",
				En: "As inspections: until the count is deleted on its own (the keeper any, a helper only their own), the hive or the apiary is deleted for good, or /vos/erase of the keeper runs. The identifier of the person who counted at apiaries of others ends with their /vos/erase or 30 days after going missing from the member directory once no share is left; the count stays with the hive",
			},
		},
		{
			ID: "varroa_thresholds", Storage: "varroa_thresholds", Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Purpose: i18n{
				De: "Eigene Varroa-Schadschwellen je Monat statt der Vorgaben des Moduls; Zeitpunkt der Prüfung (varroa_threshold_reviews)",
				En: "Own varroa thresholds per month instead of the defaults of the module; time they were checked (varroa_threshold_reviews)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Monat, Schwelle Milbenfall je Tag, Schwelle Milben je 10 g Bienen",
				En: "Pseudonymous identifier of the keeper (per module), month, threshold of the mite fall per day, threshold of mites per 10 g of bees",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter sie auf die Vorgaben zurücksetzt oder /vos/erase läuft",
				En: "Until the keeper resets them to the defaults or /vos/erase runs",
			},
			Recipients: i18n{
				De: "Die Halterin oder der Halter; Helfer an ihren oder seinen Ständen nur die Schwellen selbst, um ihre Zählung zu bewerten; Auskunft über /vos/export",
				En: "The keeper; helpers at the keeper's apiaries only the thresholds themselves, to assess their count; access requests through /vos/export",
			},
		},
		{
			ID: "varroa_threshold_reviews", Storage: "varroa_threshold_reviews", Subjects: members, LegalBasis: contract,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Hinweis „Vorgabe – bitte prüfen“ ausblenden, sobald die Halterin oder der Halter die Schwellen gespeichert hat",
				En: "Hiding the hint \"default – please check\" once the keeper saved the thresholds",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Zeitpunkt des Speicherns",
				En: "Pseudonymous identifier of the keeper (per module), time of saving",
			},
			Retention: i18n{
				De: "Bis zum Zurücksetzen auf die Vorgaben oder /vos/erase",
				En: "Until the reset to the defaults or /vos/erase",
			},
			Recipients: i18n{
				De: "Nur die Halterin oder der Halter; Auskunft über /vos/export",
				En: "Only the keeper; access requests through /vos/export",
			},
		},
		{
			ID: "harvests", Storage: "harvests", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Honigernten an einem Stand: Datum, Status, Gesamtgewicht und Einheit, Sorte (Freitext), Wassergehalt, Notizen (Freitext, kann Personenbezug enthalten), Zeitstempel; keine Kennung der Person, die sie angelegt hat; Personenbezug über den Stand",
				En: "Honey harvests at an apiary: date, status, total weight and unit, honey type (free text), water content, notes (free text, may hold personal data), timestamps; no identifier of the person who created them; personal through the apiary",
			},
			Retention: i18n{
				De: "Bis die Halterin, der Halter oder ein Helfer mit Schreibrecht die Ernte löscht (nur vor dem Abschluss), der Stand gelöscht wird oder /vos/erase der Halterin oder des Halters läuft",
				En: "Until the keeper or a helper who may write deletes the harvest (only before it is finished), the apiary is deleted, or /vos/erase of the keeper runs",
			},
		},
		{
			ID: "harvest_hives", Storage: "harvest_hives", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Völker einer Ernte: Volk, Kopie seines Namens, entnommene Waben, berechneter Honiganteil (Menge, Einheit, Prozent); Personenbezug nur über den Stand",
				En: "Hives of a harvest: hive, copy of its name, frames taken, computed share of honey (amount, unit, percent); personal only through the apiary",
			},
			Retention: i18n{
				De: "Mit der Ernte; wird das Volk endgültig gelöscht, bleibt die Zeile mit der Kopie des Namens ohne Verweis",
				En: "With the harvest; if the hive is deleted for good, the row stays with the copy of the name and without the link",
			},
		},
		{
			ID: "hive_moves", Storage: "hive_moves", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Umzüge (Wanderung) eines Volks zwischen Ständen derselben Halterin oder desselben Halters: Tag, Kennung der gemeinsamen Wanderung, Stand vorher und nachher mit einer Kopie ihrer Namen, Notiz (Freitext, kann Personenbezug enthalten), Zeitstempel; pseudonyme Kennung (je Modul) der Person, die das Volk umgesetzt hat, kein Name",
				En: "Moves of a hive between apiaries of the same keeper: day, identifier of the joint move, apiary before and after with a copy of their names, note (free text, may hold personal data), timestamps; pseudonymous identifier (per module) of the person who moved the hive, no name",
			},
			Retention: i18n{
				De: "Mit dem Volk; das Rückgängigmachen löscht den jüngsten Umzug. Wird ein Stand gelöscht, bleibt die Kopie seines Namens ohne Verweis. Die Kennung der Verfasserin oder des Verfassers endet wie bei Aktionen",
				En: "With the hive; undoing deletes the latest move. If an apiary is deleted, the copy of its name stays without the link. The identifier of the creator ends as for actions",
			},
		},
		{
			ID: "harvest_actions", Storage: "harvest_actions", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Retention:           withAction, Recipients: keeperAndHelpers,
			Categories: i18n{
				De: "Ernte an einem Volk (entsteht beim Abschluss einer Ernte): Honigmenge und Einheit; die Aktion trägt die pseudonyme Kennung (je Modul) der Person, die die Ernte abgeschlossen hat; Personenbezug sonst nur über den Stand",
				En: "Harvest at a hive (made when a harvest is finished): amount of honey and unit; the action carries the pseudonymous identifier (per module) of the person who finished the harvest; otherwise personal only through the apiary",
			},
		},
		{
			ID: "apiary_members", Storage: "apiary_members", Subjects: helpers, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Purpose: i18n{
				De: "Freigabe eines Stands an Helfer: Wer einen fremden Stand sehen (VIEWER) oder seine Völker pflegen (EDITOR) darf",
				En: "Sharing an apiary with helpers: who may see an apiary of someone else (VIEWER) or keep its hives (EDITOR)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung des Helfers (je Modul), Stand, Art der Freigabe (Ansehen oder Bearbeiten), Status, Zeitpunkt der Freigabe, Zeitpunkt, seit dem die Freigabe nicht mehr wirkt; kein Name, keine E-Mail, kein Kennzeichen Gast",
				En: "Pseudonymous identifier of the helper (per module), apiary, role, status, time of sharing, time since the share stopped working; no name, no e-mail, no guest flag",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter die Freigabe entfernt, der Helfer den Stand verlässt, der Stand gelöscht wird oder /vos/erase läuft (sofort); 30 Tage, nachdem der Zugang weder im Mitgliederverzeichnis noch im Helferverzeichnis als Helfer der Halterin oder des Halters steht (die Freigabe wirkt ab dann nicht mehr)",
				En: "Until the keeper removes the share, the helper leaves the apiary, the apiary is deleted or /vos/erase runs (at once); 30 days after the account is neither in the member directory nor a helper of the keeper in the helper directory (the share stops working from then)",
			},
			Recipients: i18n{
				De: "Die Halterin oder der Halter des Stands; der Helfer über /vos/export",
				En: "The keeper of the apiary; the helper through /vos/export",
			},
		},
		{
			ID: "missing_authors", Storage: "missing_authors", Subjects: helpers, LegalBasis: contract,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Frist für die Verfasser-Kennung: Seit wann eine Person, die an fremden Ständen Durchsichten, Aktionen oder Schnellkontrollen angelegt hat, weder im Mitglieder- noch im Helferverzeichnis steht, damit ihre Kennung nach 30 Tagen gelöscht wird",
				En: "Deadline for the creator identifier: since when a person who created inspections, actions or quick checks at apiaries of others is neither in the member nor in the helper directory, so that the identifier is deleted after 30 days",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung (je Modul) und Zeitpunkt des Fehlens im Mitglieder- und Helferverzeichnis; kein Name",
				En: "Pseudonymous identifier (per module) and the time it went missing from the member and helper directory; no name",
			},
			Retention: i18n{
				De: "Bis die Person wieder im Mitglieder- oder Helferverzeichnis steht, ihre Kennung nach 30 Tagen von den Durchsichten, Aktionen und Schnellkontrollen gelöst ist, keine Durchsicht, Aktion oder Schnellkontrolle an einem fremden Stand mehr auf sie verweist oder /vos/erase läuft",
				En: "Until the person is back in the member or helper directory, the identifier is removed from the inspections, actions and quick checks after 30 days, no inspection, action or quick check at an apiary of others refers to it any more, or /vos/erase runs",
			},
			Recipients: i18n{
				De: "Niemand; die Person selbst über /vos/export",
				En: "Nobody; the person itself through /vos/export",
			},
		},
		{
			ID: "user_feed_types", Storage: "user_feed_types", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Eigene Futtersorten: pseudonyme Kennung der Person (je Modul), Name (Freitext), Form, Dichte, Zuckeranteil, archiviert, Zeitstempel; die eingebauten Sorten stehen im Programm",
				En: "Own feed types: pseudonymous identifier of the person (per module), label (free text), form, density, sugar content, archived, timestamps; the built-in feed types are part of the program",
			},
			Retention: i18n{
				De: "Bis die Person die Sorte löscht oder /vos/erase läuft; Fütterungen behalten Name, Dichte und Zuckeranteil als Kopie",
				En: "Until the person deletes the feed type or /vos/erase runs; feedings keep label, density and sugar content as a copy",
			},
			Recipients: i18n{
				De: "Die Person selbst; Helfer mit der Freigabe Bearbeiten (EDITOR) an ihren Ständen (zur Auswahl bei der Fütterung), ohne ihre Kennung; Auskunft über /vos/export",
				En: "The person itself; helpers with the role EDITOR at its apiaries (to choose when feeding), without its identifier; access requests through /vos/export",
			},
		},
		{
			ID: "treatment_products", Storage: "treatment_products", Purpose: beekeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Eigene Behandlungsmittel: pseudonyme Kennung der Halterin oder des Halters (je Modul), Name, Form, Anwendung, Einheit, Dichte, Wartezeit, Zeitstempel; die eingebauten Mittel stehen im Programm",
				En: "Own treatment products: pseudonymous identifier of the keeper (per module), name, form, application, unit, density, withdrawal period, timestamps; the built-in products are part of the program",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter das Mittel löscht oder /vos/erase läuft; Behandlungen behalten Name und Wartezeit",
				En: "Until the keeper deletes the product or /vos/erase runs; treatments keep name and withdrawal period",
			},
			Recipients: i18n{
				De: "Die Halterin oder der Halter; Helfer mit der Freigabe Bearbeiten (EDITOR) an ihren oder seinen Ständen (zur Auswahl bei der Behandlung), ohne ihre oder seine Kennung; Auskunft über /vos/export",
				En: "The keeper; helpers with the role EDITOR at the keeper's apiaries (to choose when treating), without the keeper's identifier; access requests through /vos/export",
			},
		},
		{
			ID: "treatment_actions", Storage: "treatment_actions", Purpose: medicineRecord, Subjects: members, LegalBasis: recordDuty,
			RecipientCategories: internalOnly,
			Recipients:          keeperAndHelpers,
			Categories: i18n{
				De: "Behandlungen eines Volks: Mittel und kopierte Wartezeit, Menge und Einheit, Charge des Mittels, Dauer (Freitext), Milbenzählung; Personenbezug über den Stand, die Verfasser-Kennung der Aktion und die Freitexte",
				En: "Treatments of a hive: product and copied withdrawal period, quantity and unit, medicine batch, duration (free text), mite count; personal through the apiary, the creator identifier of the action and the free texts",
			},
			Retention: i18n{
				De: "Mit der Aktion wie andere Aktionen; wird das Volk, der Stand oder die Halterin oder der Halter (/vos/erase) gelöscht, bleibt der Eintrag gesperrt (medicine_record_holds), bis fünf Jahre nach dem Ende des Kalenderjahres des letzten Eintrags im Bestandsbuch der Person vergangen sind. Die Verfasser-Kennung endet wie bei Aktionen",
				En: "With the action like other actions; when the hive, the apiary or the keeper (/vos/erase) is deleted, the entry stays held (medicine_record_holds) until five years after the end of the calendar year of the latest entry in the keeper's medicine record. The creator identifier ends as for actions",
			},
		},
		{
			ID: "stock_items", Storage: "stock_items", Purpose: stockKeeping, Subjects: members, LegalBasis: contract, Retention: untilDeleted,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Lager an Tierarzneimitteln, Arbeitsmaterial und Fertigware Honig: pseudonyme Kennung der Halterin oder des Halters (je Modul), Name, Kategorie, Einheit, Mittel, Katalogeintrag, Futtersorte, Sorte und Gebinde der Fertigware, Mindestbestand, Verkaufspreis und Steuersatz, Notizen (Freitext), archiviert, Zeitstempel",
				En: "Stock of veterinary medicines, working material and finished honey: pseudonymous identifier of the keeper (per module), name, category, unit, product, catalog entry, feed type, honey type and container of finished goods, minimum quantity, sale price and tax rate, notes (free text), archived, timestamps",
			},
			Recipients: i18n{
				De: "Die Halterin oder der Halter; Helfer mit der Freigabe Bearbeiten (EDITOR) an ihren oder seinen Ständen nur die Einheit des Postens zu dem Mittel, das sie bei einer Behandlung wählen (/api/apiaries/{id}/treatment-lots), ohne Name, Bestand und Kennung; Auskunft über /vos/export",
				En: "The keeper; helpers with the edit role (EDITOR) at the keeper's apiaries only the unit of the item for the product they choose for a treatment (/api/apiaries/{id}/treatment-lots), without name, stock and identifier; access requests through /vos/export",
			},
		},
		{
			ID: "stock_movements", Storage: "stock_movements", Purpose: stockKeeping, Subjects: members, LegalBasis: recordDuty,
			RecipientCategories: internalOnly,
			Categories: i18n{
				De: "Erwerb, Korrektur, Verbrauch, Abfüllung und Verkauf: Art, Menge, Datum, Lieferant (Freitext, kann eine natürliche Person sein), Charge des Mittels oder Los, Ablaufdatum oder Mindesthaltbarkeit, Preis, Notiz (Freitext), die Behandlung, Fütterung, Abfüllung oder Verkaufsposition der Bewegung; pseudonyme Kennung der Person, die gebucht hat, nur bei Abfüllungen und Verkäufen (immer die Halterin oder der Halter)",
				En: "Acquisition, correction, consumption, filling and sale: type, quantity, date, supplier (free text, may be a natural person), medicine batch or lot, expiry or best-before date, price, note (free text), the treatment, feeding, filling or line of a sale of the movement; pseudonymous identifier of the person who booked it for fillings and sales only (always the keeper)",
			},
			Retention: i18n{
				De: "Mit dem Lagerposten (Löschen nur ohne Bewegungen) oder /vos/erase; der Verbrauch mit seiner Behandlung, Fütterung oder Abfüllung. Erwerb und Korrekturen von Tierarzneimitteln bleiben nach /vos/erase gesperrt (medicine_record_holds), solange das Bestandsbuch der Person läuft: bis fünf Jahre nach dem Ende des Kalenderjahres des letzten Eintrags; Arbeitsmaterial wird nicht gesperrt",
				En: "With the stock item (deletable only without movements) or /vos/erase; a consumption with its treatment, feeding or filling. Acquisitions and corrections of veterinary medicines stay held after /vos/erase (medicine_record_holds) while the keeper's medicine record lasts: until five years after the end of the calendar year of the latest entry; working material is not held",
			},
			Recipients: i18n{
				De: "Die Halterin oder der Halter; Helfer mit der Freigabe Bearbeiten (EDITOR) an ihren oder seinen Ständen nur Nummer, Rest und Ablauf der offenen Chargen des Mittels, das sie bei einer Behandlung wählen (/api/apiaries/{id}/treatment-lots), ohne Lieferant, Preis, Bestand, Bewegungen und andere Posten; Auskunft über /vos/export",
				En: "The keeper; helpers with the edit role (EDITOR) at the keeper's apiaries only number, quantity left and expiry of the open medicine batches of the product they choose for a treatment (/api/apiaries/{id}/treatment-lots), without supplier, price, stock, movements and other items; access requests through /vos/export",
			},
		},
		{
			ID: "honey_lots", Storage: "honey_lots", Purpose: honeyKeeping, Subjects: members, LegalBasis: contract, Retention: byKeeperOrErase,
			RecipientCategories: internalOnly, Recipients: keeperOnly,
			Categories: i18n{
				De: "Honigchargen: pseudonyme Kennung der Halterin oder des Halters (je Modul), Losnummer, Sorte, Erntedatum, Menge, Gebinde, Wassergehalt, Notizen (Freitext, kann Personenbezug enthalten), geschlossen, Bestätigung der Wartezeit-Konflikte (Zeitpunkt, Notiz als Freitext, pseudonyme Kennung der bestätigenden Person), Zeitstempel; die Ernten der Honigcharge verweisen auf sie",
				En: "Honey batches: pseudonymous identifier of the keeper (per module), lot number, honey type, harvest date, quantity, container, water content, notes (free text, may hold personal data), closed, confirmation of the withdrawal conflicts (time, note as free text, pseudonymous identifier of the person who confirmed), timestamps; the harvests of the honey batch refer to it",
			},
		},
		{
			ID: "honey_fillings", Storage: "honey_fillings", Purpose: honeyKeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly, Recipients: keeperOnly,
			Categories: i18n{
				De: "Abfüllungen einer Honigcharge: Gebinde, Fertigware-Posten, Datum, Stückzahl, Honigmenge, Mindesthaltbarkeit, Notiz (Freitext), pseudonyme Kennung der Person, die abgefüllt hat (immer die Halterin oder der Halter), Zeitstempel; die Lagerbewegungen der Abfüllung verweisen auf sie",
				En: "Fillings of a honey batch: container, finished goods item, date, number of items, amount of honey, best-before date, note (free text), pseudonymous identifier of the person who filled (always the keeper), timestamps; the stock movements of the filling refer to it",
			},
			Retention: i18n{
				De: "Mit der Honigcharge; einzeln, solange alle Stück der Abfüllung noch im Lager sind; /vos/erase. Die Lagerbewegungen der Abfüllung gehen mit ihr",
				En: "With the honey batch; on its own while all items of the filling are still in stock; /vos/erase. The stock movements of the filling go with it",
			},
		},
		{
			ID: "jar_types", Storage: "jar_types", Purpose: honeyKeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly, Recipients: keeperOnly,
			Categories: i18n{
				De: "Gebinde: pseudonyme Kennung der Halterin oder des Halters (je Modul), Gebindeart, Name, Füllgewicht, archiviert, Zeitstempel",
				En: "Containers: pseudonymous identifier of the keeper (per module), kind of container, name, fill weight, archived, timestamps",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter sie löscht (nur ohne Abfüllung, sonst archivieren) oder /vos/erase läuft",
				En: "Until the keeper deletes it (only without fillings, else it is archived) or /vos/erase runs",
			},
		},
		{
			ID: "jar_type_parts", Storage: "jar_type_parts", Purpose: honeyKeeping, Subjects: members, LegalBasis: contract,
			RecipientCategories: internalOnly, Recipients: keeperOnly,
			Categories: i18n{
				De: "Teile eines Gebindes: Lagerposten und Menge je Gebinde; Personenbezug nur über das Gebinde",
				En: "Parts of a container: stock item and quantity per container; personal only through the container",
			},
			Retention: i18n{
				De: "Mit dem Gebinde",
				En: "With the container",
			},
		},
		{
			ID: "attachments", Storage: "attachments", Subjects: members, LegalBasis: recordDuty,
			RecipientCategories: internalOnly, Recipients: keeperOnly,
			Purpose: i18n{
				De: "Belege zu Lagerbewegungen und Honigchargen (Rechnung, Lieferschein, Untersuchungsbefund): Nachweis von Erwerb und Herkunft; beim Erwerb von Tierarzneimitteln Nachweis zum Bestandsbuch (Art. 108 VO (EU) 2019/6)",
				En: "Receipts of stock movements and honey batches (invoice, delivery note, analysis report): proof of acquisition and origin; for veterinary medicines proof for the medicine record (Art. 108 Regulation (EU) 2019/6)",
			},
			Categories: i18n{
				De: "Datei (PDF, JPEG, PNG oder WebP, höchstens 10 MB; Bilder ohne Exif und XMP, also ohne GPS-Position) mit Name, Typ, Größe und Prüfsumme, die Bewegung oder Honigcharge, geschützt ja/nein, pseudonyme Kennung der Halterin oder des Halters (je Modul), Zeitstempel; der Inhalt kann Personen nennen (Lieferant, Tierärztin oder Tierarzt)",
				En: "File (PDF, JPEG, PNG or WebP, at most 10 MB; images without Exif and XMP, so without GPS position) with name, type, size and checksum, the movement or honey batch, protected or not, pseudonymous identifier of the keeper (per module), timestamps; the content may name persons (supplier, veterinarian)",
			},
			Retention: i18n{
				De: "Mit der Bewegung oder Honigcharge, auf Wunsch einzeln oder über /vos/erase. Belege zum Erwerb oder zur Korrektur von Tierarzneimitteln sind geschützt: nicht einzeln löschbar und nach /vos/erase gesperrt wie der Eintrag im Bestandsbuch (medicine_record_holds), bis fünf Jahre nach dem Ende des Kalenderjahres des letzten Eintrags; dann automatisch gelöscht (beim Start und stündlich). Die Datei geht nach dem Löschen der letzten Zeile mit derselben Prüfsumme",
				En: "With the movement or honey batch, one by one on request or through /vos/erase. Receipts of acquisitions or corrections of veterinary medicines are protected: they cannot be deleted one by one and stay held after /vos/erase like the entry of the medicine record (medicine_record_holds), until five years after the end of the calendar year of the latest entry; then deleted automatically (at start and every hour). The file goes once the last row with the same checksum is deleted",
			},
		},
		{
			ID: "attachment_orphans", Storage: "attachment_orphans", Subjects: members, LegalBasis: contract, RetentionDays: days(0),
			RecipientCategories: noRecipients, Recipients: i18n{De: "Niemand", En: "Nobody"},
			Purpose: i18n{
				De: "Löschen der Datei eines gelöschten Belegs, sobald kein anderer Beleg denselben Inhalt nutzt",
				En: "Deleting the file of a deleted receipt once no other receipt uses the same content",
			},
			Categories: i18n{
				De: "Nur die Prüfsumme (SHA-256) des Inhalts eines gelöschten Belegs",
				En: "Only the checksum (SHA-256) of the content of a deleted receipt",
			},
			Retention: i18n{
				De: "Bis zum Aufräumen direkt nach der Änderung, spätestens beim nächsten stündlichen Lauf",
				En: "Until the clean-up right after the change, at the latest at the next hourly run",
			},
		},
		{
			ID: "medicine_record_holds", Storage: "medicine_record_holds", Subjects: members,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Aufbewahrung des Bestandsbuchs für Tierarzneimittel (Art. 108 Abs. 4 VO (EU) 2019/6), wenn die Quelle gelöscht wird: Löschung ausgesetzt (Art. 17 Abs. 3 lit. b DSGVO), Verarbeitung eingeschränkt (Art. 18 DSGVO)",
				En: "Keeping the record of veterinary medicines (Art. 108(4) Regulation (EU) 2019/6) when its source is deleted: erasure suspended (Art. 17(3)(b) GDPR), processing restricted (Art. 18 GDPR)",
			},
			LegalBasis: i18n{
				De: "Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 108 Abs. 4 VO (EU) 2019/6",
				En: "Art. 6(1)(c) GDPR in conjunction with Art. 108(4) Regulation (EU) 2019/6",
			},
			Categories: i18n{
				De: "Nur die Pflichtangaben nach Art. 108 Abs. 2: pseudonyme Kennung der Halterin oder des Halters (je Modul), Datum, Art der Bewegung, Mittel, Menge, Einheit, Charge des Mittels, Lieferant, Ablaufdatum, Volk (Kennung und Name) und Name des Stands, Wartezeit, Dauer; keine Notizen, kein Verfasser, keine Koordinaten",
				En: "Only what Art. 108(2) asks for: pseudonymous identifier of the keeper (per module), date, type of movement, product, quantity, unit, medicine batch, supplier, expiry date, hive (identifier and name) and name of the apiary, withdrawal period, duration; no notes, no creator, no coordinates",
			},
			Retention: i18n{
				De: "Fünf Jahre nach dem Ende des Kalenderjahres, in dem der letzte Eintrag im Bestandsbuch der Person vorgenommen wurde (lebend oder gesperrt), also am 1. Januar des sechsten Folgejahres, 00:00 in der Zeitzone des Vereins (Standard Europe/Berlin, `VOS_TIMEZONE`); ein neuer Eintrag verlängert die Frist. Dann automatisch gelöscht (beim Start und stündlich)",
				En: "Five years after the end of the calendar year of the latest entry in the keeper's medicine record (live or held), that is on January 1st of the sixth year after, 00:00 in the club's time zone (default Europe/Berlin, `VOS_TIMEZONE`); a new entry extends it. Then deleted automatically (at start and every hour)",
			},
			Recipients: i18n{
				De: "Nur die Halterin oder der Halter (/api/inventory/medicine-records); Herausgabe über /vos/export (Auskunft, Kontrolle durch die Behörde)",
				En: "Only the keeper (/api/inventory/medicine-records); disclosure through /vos/export (access requests, inspection by the authority)",
			},
		},
		{
			ID: "keeper_profiles", Storage: "keeper_profiles", Subjects: members,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Identifikation der Halterin oder des Halters im Kopf des gedruckten Bestandsbuchs für Tierarzneimittel (Art. 108 VO (EU) 2019/6)",
				En: "Identifying the keeper in the head of the printed record of veterinary medicines (Art. 108 Regulation (EU) 2019/6)",
			},
			LegalBasis: i18n{
				De: "Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 108 VO (EU) 2019/6",
				En: "Art. 6(1)(c) GDPR in conjunction with Art. 108 Regulation (EU) 2019/6",
			},
			Categories: i18n{
				De: "Betriebsdaten, alle freiwillig und von der Person selbst eingetragen: pseudonyme Kennung (je Modul), Name, Anschrift (oft der Wohnort), Registriernummer, Zeitpunkt der letzten Änderung",
				En: "Keeper data, all optional and entered by the person: pseudonymous identifier (per module), name, address (often the home), registration number, time of the last change",
			},
			Retention: i18n{
				De: "Bis die Person alle Angaben leert oder /vos/erase; nicht mit dem Bestandsbuch gesperrt (Art. 108 Abs. 2 verlangt sie nicht als Eintrag)",
				En: "Until the person clears every value or /vos/erase; not held with the medicine record (Art. 108(2) does not ask for it as an entry)",
			},
			Recipients: i18n{
				De: "Nur die Person selbst (Druckansicht des eigenen Bestandsbuchs), nie Helfer; Auskunft über /vos/export",
				En: "Only the person (printed view of its own record), never helpers; access requests through /vos/export",
			},
		},
		{
			ID: "sales", Storage: "sales", Subjects: members, LegalBasis: salesDuty, Purpose: salesPurpose, Retention: salesRetention,
			RecipientCategories: internalOnly, Recipients: salesRecipients,
			Categories: i18n{
				De: "Verkäufe und Stornos ohne Kunden (anonym): pseudonyme Kennung der Halterin oder des Halters (je Modul), Belegnummer, Datum, Kanal, Zahlart, Notiz (Freitext, höchstens 500 Zeichen; der Hinweis bittet, keine Personen zu nennen), Storno-Bezug, Kennung der Offline-Anfrage (clientId) mit Prüfsumme ihres Inhalts, Aufbewahrungsfrist, Zeitstempel",
				En: "Sales and reversals without a customer (anonymous): pseudonymous identifier of the keeper (per module), receipt number, date, channel, payment, note (free text, at most 500 characters; the hint asks not to name people), link to the reversal, identifier of the offline request (clientId) with a checksum of its content, retention date, timestamps",
			},
		},
		{
			ID: "sales.buyer", Storage: "sales", Subjects: customersOfKeepers, LegalBasis: salesDuty, Retention: salesRetention,
			RecipientCategories: internalOnly, Recipients: salesRecipients,
			Purpose: i18n{
				De: "Rückverfolgung des Honigs eine Stufe vor (Art. 18 VO (EG) 178/2002, R4); bei gewerblichen Halterinnen und Haltern auch Buchungsbeleg. Die Halterin oder der Halter ist Verantwortliche, der Verein Auftragsverarbeiter (R12)",
				En: "Tracing the honey one step forward (Art. 18 Regulation (EC) 178/2002, R4); for commercial keepers also the accounting record. The keeper is the controller, the club the processor (R12)",
			},
			Categories: i18n{
				De: "Käufer-Kopie im Verkauf: Name und Anschrift (Straße, PLZ, Ort, Land) des Kunden zum Zeitpunkt des Verkaufs; keine E-Mail, kein Telefon, keine Notizen. Bleibt nach dem Löschen des Kunden und nach /vos/erase der Halterin oder des Halters unverändert im Verkauf",
				En: "Copy of the buyer in the sale: name and address (street, postal code, city, country) of the customer when the sale was written; no e-mail, phone or notes. Stays unchanged in the sale after the customer is deleted and after /vos/erase of the keeper",
			},
		},
		{
			ID: "sale_lines", Storage: "sale_lines", Subjects: members, LegalBasis: salesDuty, Purpose: salesPurpose, Retention: salesRetention,
			RecipientCategories: internalOnly, Recipients: salesRecipients,
			Categories: i18n{
				De: "Positionen eines Verkaufs: Lagerposten (Kennung), Kopie von Bezeichnung und Einheit, Menge, Einzelpreis, Steuersatz, Los; Personenbezug nur über den Verkauf",
				En: "Lines of a sale: stock item (identifier), copy of description and unit, quantity, unit price, tax rate, lot; personal only through the sale",
			},
		},
		{
			ID: "customers", Storage: "customers", Subjects: customersOfKeepers, LegalBasis: customerContract,
			RecipientCategories: internalOnly, Recipients: salesRecipients,
			Purpose: i18n{
				De: "Kundenstamm der Halterin oder des Halters: Lieferung und Kontakt. Die Halterin oder der Halter ist Verantwortliche, der Verein Auftragsverarbeiter (R12)",
				En: "Customers of the keeper: delivery and contact. The keeper is the controller, the club the processor (R12)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Name, Straße, PLZ, Ort, Land, E-Mail, Telefon, Notizen (Freitext), Zeitpunkt des letzten Verkaufs, Zeitstempel",
				En: "Pseudonymous identifier of the keeper (per module), name, street, postal code, city, country, e-mail, phone, notes (free text), time of the last sale, timestamps",
			},
			Retention: i18n{
				De: "Bis die Halterin oder der Halter den Kunden löscht, automatisch drei Jahre nach dem letzten Verkauf an ihn oder ohne Verkauf nach dem Anlegen (E9, beim Start und stündlich), bei /vos/erase der Halterin oder des Halters sofort; die Käufer-Kopie in Verkäufen bleibt (sales.buyer)",
				En: "Until the keeper deletes the customer, automatically three years after the last sale to it or, without a sale, after it was created (E9, at start and every hour), at once on /vos/erase of the keeper; the copy of the buyer in sales stays (sales.buyer)",
			},
		},
		{
			ID: "sale_customers", Storage: "sale_customers", Subjects: customersOfKeepers, LegalBasis: customerContract, Purpose: salesPurpose,
			RecipientCategories: internalOnly, Recipients: salesRecipients,
			Categories: i18n{
				De: "Verknüpfung eines Verkaufs mit dem Kunden im Kundenstamm (Kennungen)",
				En: "Link of a sale to the customer in the list of customers (identifiers)",
			},
			Retention: i18n{
				De: "Mit dem Kunden oder dem Verkauf",
				En: "With the customer or the sale",
			},
		},
		{
			ID: "sales_settings", Storage: "sales_settings", Subjects: members, LegalBasis: contract,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Frist der Verkäufe berechnen: gewerblich oder nicht (Vorgabe: nicht gewerblich, Entscheidung 2026-11-19)",
				En: "Computing the retention of sales: commercial or not (default: not commercial, decision 2026-11-19)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Schalter „gewerblich“, Zeitpunkt der letzten Änderung",
				En: "Pseudonymous identifier of the keeper (per module), switch \"commercial\", time of the last change",
			},
			Retention: i18n{
				De: "Bis /vos/erase der Halterin oder des Halters; ohne Eintrag gilt „nicht gewerblich“",
				En: "Until /vos/erase of the keeper; without a row \"not commercial\" holds",
			},
			Recipients: i18n{
				De: "Nur die Halterin oder der Halter (Recht imkerei.verkauf); Auskunft über /vos/export",
				En: "Only the keeper (right imkerei.verkauf); access requests through /vos/export",
			},
		},
		{
			ID: "datev_settings", Storage: "datev_settings", Subjects: members, LegalBasis: contract,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "DATEV-Export der Verkäufe: Kontenrahmen, Konten und Berater-/Mandantennummer für den Kopf der Datei",
				En: "DATEV export of sales: chart of accounts, accounts and advisor and client number for the header of the file",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung der Halterin oder des Halters (je Modul), Kontenrahmen, fünf Konten, Berater- und Mandantennummer (optional), ob die Konten geprüft sind, Zeitpunkt der letzten Änderung",
				En: "Pseudonymous identifier of the keeper (per module), chart of accounts, five accounts, advisor and client number (optional), whether the accounts are checked, time of the last change",
			},
			Retention: i18n{
				De: "Bis /vos/erase der Halterin oder des Halters; ohne Eintrag gelten die Vorgaben von SKR03",
				En: "Until /vos/erase of the keeper; without a row the defaults of SKR03 hold",
			},
			Recipients: i18n{
				De: "Nur die Halterin oder der Halter (Recht imkerei.verkauf); sie gibt die Datei selbst an ihr Steuerbüro; Auskunft über /vos/export",
				En: "Only the keeper (right imkerei.verkauf); she hands the file to her tax office herself; access requests through /vos/export",
			},
		},
		{
			ID: "tasks", Storage: "tasks", Subjects: members, LegalBasis: contract, RecipientCategories: internalOnly,
			Purpose: i18n{
				De: "Erinnerung an Arbeiten am Volk (Honigraum geben, behandeln, füttern, Königin prüfen, einwintern, Ende der Wartezeit, Folgeschritte einer Ernte); auf Wunsch eine Benachrichtigung am Fälligkeitstag",
				En: "Reminding of work at the hive (add a super, treat, feed, check the queen, prepare for winter, end of the withdrawal period, follow-ups of a harvest); on request a notification on the day it is due",
			},
			Categories: i18n{
				De: "Volk und Stand, Art, Quelle (Durchsicht, Behandlung, Ernte) mit Kennung, Fälligkeitstag, Status, Zeitpunkt des Schließens, Tag der Benachrichtigung, Zeitstempel; kein Verfasser, kein „erledigt von“, kein Freitext",
				En: "Hive and apiary, kind, source (inspection, treatment, harvest) with identifier, due day, status, time of closing, day of the notification, timestamps; no author, no \"done by\", no free text",
			},
			Retention: i18n{
				De: "Offene Aufgaben solange das Volk besteht (mit Volk, Stand oder /vos/erase der Halterin oder des Halters); erledigte oder als nicht nötig markierte 90 Tage nach dem Schließen automatisch gelöscht (beim Start und stündlich)",
				En: "Open tasks as long as the hive exists (with the hive, the apiary or /vos/erase of the keeper); done or dismissed ones are deleted automatically 90 days after closing (at start and every hour)",
			},
			Recipients: i18n{
				De: keeperAndHelpers.De + ". VereinOS-Kern (im Verein): bei eingeschalteter Benachrichtigung die Halterin oder der Halter als Empfänger von task.due mit neutralem Titel, Zahl der fälligen Aufgaben, Standname und Link; der Kern bewahrt sie 90 Tage auf",
				En: keeperAndHelpers.En + ". VereinOS core (within the club): with notifications switched on, the keeper as the recipient of task.due with a neutral title, the number of tasks due, the name of the apiary and a link; the core keeps them for 90 days",
			},
		},
		{
			ID: "task_settings", Storage: "task_settings", Subjects: members, LegalBasis: contract, RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Fällige Aufgaben nur auf ausdrücklichen Wunsch als Benachrichtigung senden (Vorgabe: aus)",
				En: "Sending due tasks as a notification only on explicit request (default: off)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung des Zugangs (je Modul), Schalter „Benachrichtigung“",
				En: "Pseudonymous identifier of the account (per module), switch \"notification\"",
			},
			Retention: i18n{
				De: "Bis die Person den Schalter ausschaltet (dann gelöscht) oder /vos/erase läuft",
				En: "Until the person switches it off (then deleted) or /vos/erase runs",
			},
			Recipients: i18n{De: "Niemand; nur das Modul entscheidet damit über Benachrichtigungen", En: "Nobody; only the module decides on notifications with it"},
		},
		{
			ID: "directory", Storage: "memory", LegalBasis: contract, RetentionDays: days(0),
			RecipientCategories: internalOnly,
			Subjects: i18n{
				De: "Alle Zugänge des Vereins, die sich gerade anmelden können; darunter Halterinnen und Halter, deren Anzeigename ihre Helfer sehen; dazu die Helfer aus „Meine Helfer“ der Mitglieder mit einem Recht der Imkerei, auch Gäste ohne Mitgliedschaft",
				En: "All accounts of the club that can sign in right now; among them keepers whose display name their helpers see; also the helpers from \"My helpers\" of members with a right of beekeeping, guests without membership too",
			},
			Purpose: i18n{
				De: "Helfer zur Auswahl anbieten (eigene Helfer zuerst), Namen der Helfer anzeigen, Name der Halterin oder des Halters für Helfer des Stands anzeigen, Freigaben an Gäste nur im eigenen Paar zulassen, Freigaben ausgeschiedener Zugänge und beendeter Helfer-Beziehungen beenden (Mitglieder- und Helferverzeichnis des Kerns)",
				En: "Offering helpers to choose (own helpers first), showing the names of helpers, showing the name of the keeper to the helpers of the apiary, allowing shares with guests only within the own pair, ending shares of accounts that left and of ended helper relations (member and helper directory of the core)",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung (je Modul) und Anzeigename aller aktiven Zugänge; Paare Gastgeber – Helfer mit Anzeigename des Helfers und ob er Gast ist; nur im Arbeitsspeicher",
				En: "Pseudonymous identifier (per module) and display name of every active account; pairs host – helper with the display name of the helper and whether it is a guest; in memory only",
			},
			Retention: i18n{
				De: "Bis zum nächsten Abruf; scheitern Abrufe, spätestens 16 Minuten nach dem letzten erfolgreichen, bei Ablehnung durch den Kern (401/403 beim Mitgliederverzeichnis, 401 beim Helferverzeichnis) oder Neustart sofort; lehnt der Kern nur das Helferverzeichnis ab (403/404), gibt es keine Helfer; nie in der Datenbank",
				En: "Until the next fetch; if fetches fail, at most 16 minutes after the last successful one, at once when the core refuses (401/403 for the member directory, 401 for the helper directory) or on restart; if the core refuses the helper directory only (403/404), there are no helpers; never in the database",
			},
			Recipients: i18n{
				De: "Mitglieder mit dem Recht imkerei.staende.schreiben (Auswahl beim Freigeben: ihre eigenen Helfer mit Kennzeichen Gast und die anderen Mitglieder, nie die Helfer anderer); Halterinnen und Halter (Namen ihrer Helfer); Helfer mit aktiver Freigabe (nur der Anzeigename der Halterin oder des Halters des Stands, zur Laufzeit, nie gespeichert, im Browser nur im Speicher der Seite)",
				En: "Members with the right imkerei.staende.schreiben (the choice when sharing: their own helpers with the guest flag and the other members, never the helpers of others); keepers (the names of their helpers); helpers with an active share (only the display name of the keeper of the apiary, at run time, never stored, in the browser only in the memory of the page)",
			},
		},
		{
			ID: "offline-queue", Storage: "browser", Subjects: members, LegalBasis: contract,
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Durchsichten und Schnellkontrollen der Runde und am Volk (mit Aktionen) und die Schritte einer Sammel-Durchsicht sowie das Planen (mit Notiz), Verschieben, Absagen und Erfassen geplanter Durchsichten und das Bearbeiten und Löschen bestehender Durchsichten sowie eigenständige Aktionen am Volk (auch Behandlungen und Fütterungen) und Ernte-Entwürfe ohne Netz auf dem Gerät festhalten und übertragen, sobald wieder Netz da ist; Runde, Völker (auch die Seite eines Volks), offene Planungen, offene Sammel-Durchsichten und die letzten Durchsichten der zuletzt geladenen Stände ohne Netz zeigen, um bestehende Durchsichten ohne Netz anzusehen und zu bearbeiten",
				En: "Keeping inspections and quick checks of the round and of a hive (with actions) and the steps of a batch inspection as well as planning (with a note), rescheduling, cancelling and recording planned inspections and editing and deleting existing inspections as well as actions of their own at a hive (treatments and feedings too) and harvest drafts on the device without network and sending them once the network is back; showing the round, the hives (the page of a hive too), the open plans, the open batch inspections and the latest inspections of the apiaries loaded last without network, to view and edit existing inspections without network",
			},
			Categories: i18n{
				De: "Nur im Browser (IndexedDB imkerei-offline der Modul-Subdomain), nie auf dem Server: wartende Befehle (Beobachtungen, Datum, bei der Schnellkontrolle Merkmale und Notiz-Freitext, bei der Sammel-Durchsicht, der Durchsicht am Volk und dem Bearbeiten einer Durchsicht Beobachtungen, Aktionen und Notizen der Durchsicht, die Personen nennen können; bei Planungen Volk, Termin, Status und die Notiz der Planung (Freitext, der Personen nennen kann), beim Erfassen einer geplanten Durchsicht deren Beobachtungen, Aktionen und Notizen; bei einer eigenständigen Aktion Volk, Art, Datum, Angaben der Art (bei Behandlungen Mittel, Menge, Charge und Dauer, bei Fütterungen Futtersorte und Menge) und Notiz (Freitext, der Personen nennen kann); bei einem Ernte-Entwurf Stand, Datum, Völker mit entnommenen Waben, Sortenhonig, Wassergehalt und Notiz (Freitext)), Name von Volk, Stand und Sammel-Durchsicht (Freitext), Erfassungszeit; Schnappschüsse mit Name und Freigabe der Stände (eigener Stand, Ansehen oder Bearbeiten) und der Runde (Völker, letzte Sichtungen, Daten von Fütterung und Behandlung), der Völker-Liste je Stand (Name, Status, Art der Durchsicht, Häufigkeit der Durchsicht), der offenen Planungen je Stand (höchstens 100: Kennung, Volk, Termin, ganztägig, Notiz der Planung, Änderungszeit und ob sie Beobachtungen oder Aktionen hat) und der offenen Sammel-Durchsichten (Name, Status, Reihenfolge und Stand der Einträge), all das ohne Koordinaten und Ort und, außer bei den Planungen, ohne Notizen; dazu die letzten 3 abgeschlossenen Durchsichten je Volk aus 90 Tagen (höchstens 300 je Stand) mit Datum, Wetter, Notizen, Beobachtungen und Aktionen, ohne Verfasser, und die Futtersorten je Stand (am eigenen Stand die eigenen, am fremden die der Halterin oder des Halters; auch archivierte) und, nur bei Schreibrecht am Stand, die Behandlungsmittel je Stand (Name, Einheit, Wartezeit; ohne Bestände und Chargen); ein Hash des Zugangs (nicht das Subject) und die Rechte",
				En: "In the browser only (IndexedDB imkerei-offline of the module's subdomain), never on the server: waiting commands (observations, date, for a quick check its tags and the free-text note, for a batch inspection, an inspection of a hive and the edit of an inspection the observations, actions and notes of the inspection, which may name people; for plans hive, date, status and the note of the plan (free text, which may name people), for recording a planned inspection its observations, actions and notes; for an action of its own hive, kind, date, the details of its kind (for treatments product, quantity, lot and duration, for feedings feed type and amount) and note (free text, which may name people); for a harvest draft apiary, date, hives with the frames taken, honey type, water content and note (free text)), name of hive, apiary and batch inspection (free text), time of input; snapshots with name and role of the apiaries and the round (hives, last sightings, dates of feeding and treatment), the list of hives per apiary (name, status, kind of inspection, inspection frequency), the open plans per apiary (at most 100: identifier, hive, date, all day, note of the plan, time of the last change and whether it has observations or actions) and the open batch inspections (name, status, order and state of the entries), all of these without coordinates and place and, but for the plans, without notes; also the latest 3 completed inspections per hive from 90 days (at most 300 per apiary) with date, weather, notes, observations and actions, without their authors, and the feed types per apiary (at an own apiary the own ones, at another's those of its owner; archived ones too) and, only with write access at the apiary, the treatment products per apiary (name, unit, withdrawal period; without stock and lots); a hash of the account (not the subject) and the rights",
			},
			Retention: i18n{
				De: "Ein Befehl bis zur Übertragung oder zum Verwerfen, sonst 14 Tage nach der Eingabe, Schnappschüsse 7 Tage nach dem Speichern (der einer Sammel-Durchsicht, solange Schritte von ihr warten), gelöscht beim nächsten Öffnen des Moduls oder vor einem Abgleich nach Ablauf; bis dahin bleiben sie im Profil des Browsers, abgelaufene Schnappschüsse zeigt die App aber nicht mehr; die Schnappschüsse, sobald auf dem Gerät ein anderer Zugang das Modul öffnet, wartende Befehle dann erst, wenn dieser Zugang sie nach Rückfrage verwirft (es sieht nur ihre Anzahl). /vos/erase erreicht den Browser nicht; nach Abmelden im Kern bleibt der Inhalt bis dahin auf dem Gerät",
				En: "A command until it is sent or discarded, else 14 days after its input, snapshots 7 days after they were stored (that of a batch inspection while steps of it wait), deleted the next time the module opens or before a sync after that; until then they stay in the browser profile, though the app no longer shows expired snapshots; the snapshots once another account opens the module on the device, waiting commands only when that account discards them after a confirmation (it sees only their number). /vos/erase does not reach the browser; after signing out in the core the content stays on the device until then",
			},
			Recipients: i18n{
				De: "Niemand; übertragen wird wie bei jeder Eingabe an das Modul",
				En: "Nobody; sending goes to the module like any input",
			},
		},
		{
			ID: "map-tiles", Storage: "browser", Subjects: members, LegalBasis: contract,
			RecipientCategories:   thirdParty,
			ThirdCountryTransfers: []transfer{osmTransfer(mapTilesRecipient, mapTilesDetails)},
			Purpose: i18n{
				De: "Kartenanzeige des Stand-Orts auf Klick, auch als Übersichtskarte aller sichtbaren Stände",
				En: "Showing the place of an apiary on a map on a click, also as an overview map of all visible apiaries",
			},
			Categories: i18n{
				De: "Kartenbilder lädt der Browser, nicht das Modul, und nur nach einem Klick auf „Karte anzeigen“ oder „Ort auf der Karte wählen“: IP-Adresse, Browser, Origin der Modul-Subdomain (Referer) und der Kartenausschnitt (also der ungefähre Ort des Stands), oder auf „Karte“ in der Stand-Liste: dieselben Angaben mit dem Kartenausschnitt mit den ungefähren Orten aller sichtbaren Stände; „Meinen Standort übernehmen“ schreibt die Position des Geräts nur in die Felder des Formulars",
				En: "The browser loads the map images, not the module, and only after a click on “Show map” or “Choose place on the map”: IP address, browser, origin of the module's subdomain (Referer) and the section of the map (so the approximate place of the apiary), or on “Map” in the list of apiaries: the same with the section of the map showing the approximate places of all visible apiaries; “Use my location” puts the position of the device into the fields of the form only",
			},
			Retention: i18n{
				De: "Beim Modul keine Speicherung; Browser-Cache nach dessen Regeln; beim Kachel-Host nach dessen Datenschutzerklärung",
				En: "No storage at the module; the browser cache by its own rules; at the tile host by its privacy policy",
			},
			Recipients: i18n{
				De: "Betreiber des Kachel-Hosts (Standard: OpenStreetMap Foundation, UK) – sieht IP-Adresse, Browser, Origin der Modul-Subdomain und den Kartenausschnitt (also den ungefähren Ort des Stands bzw. aller sichtbaren Stände)",
				En: "Operator of the tile host (default: OpenStreetMap Foundation, UK) – sees IP address, browser, origin of the module's subdomain and the section of the map (so the approximate place of the apiary or of all visible apiaries)",
			},
		},
		{
			ID: "geocoder", Storage: "browser", Subjects: members, LegalBasis: contract,
			RecipientCategories:   thirdParty,
			ThirdCountryTransfers: []transfer{osmTransfer(geocoderRecipient, geocoderDetails)},
			Purpose: i18n{
				De: "Stand-Ort über eine Adresse auf der Karte finden, nur auf Klick",
				En: "Finding the place of an apiary on the map by an address, on a click only",
			},
			Categories: i18n{
				De: "Den Suchbegriff schickt der Browser, nicht das Modul, und nur nach einem Klick auf „Adresse online suchen“: IP-Adresse, Browser, Origin der Modul-Subdomain (Referer) und der Suchbegriff, also oft die Gegend oder Adresse des Stands; die Treffer liegen nur im Speicher der Seite",
				En: "The browser sends the search, not the module, and only after a click on “Search address online”: IP address, browser, origin of the module's subdomain (Referer) and the search text, so often the area or address of the apiary; the hits stay in the memory of the page only",
			},
			Retention: i18n{
				De: "Beim Modul keine Speicherung; beim Dienst nach dessen Datenschutzerklärung",
				En: "No storage at the module; at the service by its privacy policy",
			},
			Recipients: i18n{
				De: "Betreiber des Geocoders (Standard: OpenStreetMap Foundation, UK, Nominatim) – sieht IP-Adresse, Browser, Origin der Modul-Subdomain und den Suchbegriff",
				En: "Operator of the geocoder (default: OpenStreetMap Foundation, UK, Nominatim) – sees IP address, browser, origin of the module's subdomain and the search text",
			},
		},
		{
			ID: "sessions", Storage: "memory", Subjects: members, LegalBasis: contract, RetentionDays: days(0),
			RecipientCategories: noRecipients,
			Purpose: i18n{
				De: "Anmeldung über den Kern (OIDC) und Prüfung der Rechte",
				En: "Sign-in through the core (OIDC) and checking rights",
			},
			Categories: i18n{
				De: "Pseudonyme Kennung, Anzeigename und Rechte des Zugangs, nur im Arbeitsspeicher",
				En: "Pseudonymous identifier, display name and rights of the account, in memory only",
			},
			Retention: i18n{
				De: "Höchstens 60 Minuten, bei Abmeldung, Löschung (Austritt) oder Neustart sofort",
				En: "At most 60 minutes, at once on sign-out, erasure (leaving the club) or restart",
			},
			Recipients: i18n{De: "Niemand", En: "Nobody"},
		},
	}
)

// records is GET /vos/records in vos-records.v2.
func (s *server) records(w http.ResponseWriter, r *http.Request) {
	out := make([]record, len(processing))
	for i, rec := range processing {
		if rec.ThirdCountryTransfers == nil {
			rec.ThirdCountryTransfers = []transfer{}
		}
		out[i] = rec
	}
	writeJSON(w, http.StatusOK, struct {
		Contract string   `json:"contract"`
		Module   string   `json:"module"`
		TOMs     []i18n   `json:"toms"`
		Records  []record `json:"records"`
	}{"vos-records.v2", s.ModuleID, toms, out})
}
