package api

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Lengths of text fields, in characters.
const (
	maxNameLen     = 200
	maxLocationLen = 500
	maxNotesLen    = 10000
)

// apiaryJSON is apiaryResponseSchema of Stockkarte: role is the role of the
// caller, isShared tells an apiary shared with the caller from an own one.
// Photos come later and are null. New: ownerName is the display name of
// the keeper for a helper, from the directory; null for the keeper and
// while the directory does not know the keeper. The subject of the keeper
// never goes out.
type apiaryJSON struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Location        *string            `json:"location"`
	Latitude        *float64           `json:"latitude"`
	Longitude       *float64           `json:"longitude"`
	Settings        apiarySettingsJSON `json:"settings"`
	HiveCount       int                `json:"hiveCount"`
	FeaturePhotoID  *string            `json:"featurePhotoId"`
	FeaturePhotoURL *string            `json:"featurePhotoUrl"`
	Role            string             `json:"role"`
	IsShared        bool               `json:"isShared"`
	OwnerName       *string            `json:"ownerName"`
}

type apiarySettingsJSON struct {
	InspectionType string `json:"inspectionType"`
}

// apiaryOut takes the name of the keeper of a shared apiary from snap
// (nil: none).
func apiaryOut(a store.Apiary, snap *directory.Snapshot) apiaryJSON {
	out := apiaryJSON{
		ID: a.ID, Name: a.Name, Location: a.Location, Latitude: a.Latitude, Longitude: a.Longitude,
		Settings:  apiarySettingsJSON{InspectionType: a.InspectionType},
		HiveCount: a.HiveCount, Role: string(a.Role), IsShared: a.Role != store.RoleOwner,
	}
	if a.Role != store.RoleOwner {
		if name, ok := snap.Name(a.OwnerSub); ok {
			out.OwnerName = &name
		}
	}
	return out
}

// apiaryInput is createApiarySchema (POST) and updateApiarySchema (PATCH).
type apiaryInput struct {
	Name           opt[string]  `json:"name"`
	Location       opt[string]  `json:"location"`
	Latitude       opt[float64] `json:"latitude"`
	Longitude      opt[float64] `json:"longitude"`
	FeaturePhotoID opt[string]  `json:"featurePhotoId"`
	Settings       opt[struct {
		InspectionType *string `json:"inspectionType"`
	}] `json:"settings"`
}

// apply validates in and copies its fields onto a.
func (in apiaryInput) apply(a *store.Apiary) error {
	if in.Name.Set {
		name, err := in.Name.value("name")
		if err != nil {
			return err
		}
		if a.Name, err = text("name", name, maxNameLen, true); err != nil {
			return err
		}
	}
	if in.Location.Set {
		a.Location = nil
		if !in.Location.Null {
			loc, err := text("location", in.Location.V, maxLocationLen, false)
			if err != nil {
				return err
			}
			a.Location = &loc
		}
	}
	if err := coordinate(in.Latitude, "latitude", 90, &a.Latitude); err != nil {
		return err
	}
	if err := coordinate(in.Longitude, "longitude", 180, &a.Longitude); err != nil {
		return err
	}
	if in.FeaturePhotoID.Set && !in.FeaturePhotoID.Null {
		return badRequest("featurePhotoId: photos are not supported yet")
	}
	if in.Settings.Set {
		settings, err := in.Settings.value("settings")
		if err != nil {
			return err
		}
		a.InspectionType = store.InspectionDataDriven
		if t := settings.InspectionType; t != nil {
			if *t != store.InspectionSubjective && *t != store.InspectionDataDriven {
				return badRequest("settings.inspectionType must be subjective or data_driven")
			}
			a.InspectionType = *t
		}
	}
	return nil
}

func coordinate(in opt[float64], field string, limit float64, dst **float64) error {
	if !in.Set {
		return nil
	}
	if in.Null {
		*dst = nil
		return nil
	}
	if math.IsNaN(in.V) || in.V < -limit || in.V > limit {
		return badRequest(field + " is out of range")
	}
	v := in.V
	*dst = &v
	return nil
}

// text trims s and checks its length; required texts must not be empty.
func text(field, s string, limit int, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if required && s == "" {
		return "", badRequest(field + " must not be empty")
	}
	if utf8.RuneCountInString(s) > limit {
		return "", badRequest(field + " is too long")
	}
	return s, nil
}

// listApiaries asks the directory only when an apiary of someone else is
// shared with the caller: a keeper with no shares causes no fetch.
func (s *server) listApiaries(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	shares, err := s.Store.HasShares(r.Context(), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	actor := actorOf(r, sess, false)
	var snap *directory.Snapshot
	if shares {
		snap, actor.Shares = s.Directory.Current(r.Context())
	}
	list, err := s.Store.Apiaries(r.Context(), actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := struct {
		Apiaries           []apiaryJSON `json:"apiaries"`
		PendingMemberships int          `json:"pendingMemberships"`
	}{Apiaries: make([]apiaryJSON, 0, len(list))}
	for _, a := range list {
		out.Apiaries = append(out.Apiaries, apiaryOut(a, snap))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) createApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in apiaryInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Name.Set {
		s.fail(w, r, badRequest("name is required"))
		return
	}
	a := store.Apiary{InspectionType: store.InspectionDataDriven}
	if err := in.apply(&a); err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Store.CreateApiary(r.Context(), store.Owner(sess.Sub), a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, apiaryOut(a, nil))
}

func (s *server) getApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	snap, fresh := s.Directory.Current(r.Context())
	a, err := s.Store.Apiary(r.Context(), actorOf(r, sess, fresh), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, apiaryOut(a, snap))
}

func (s *server) updateApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in apiaryInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Store.UpdateApiary(r.Context(), s.actor(r, sess), r.PathValue("id"), in.apply)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Only the keeper changes an apiary: no name to look up.
	writeJSON(w, http.StatusOK, apiaryOut(a, nil))
}

func (s *server) deleteApiary(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	a, err := s.Store.DeleteApiary(r.Context(), s.actor(r, sess), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	a.HiveCount = 0
	writeJSON(w, http.StatusOK, apiaryOut(a, nil))
}

// offlineAccount is the value the UI binds its offline queue to: the first
// 16 bytes of SHA-256("imkerei-offline\x00" + sub), base64url. The browser
// keeps only this, never sub; another account on the device empties the
// queue.
func offlineAccount(sub string) string {
	sum := sha256.Sum256([]byte("imkerei-offline\x00" + sub))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

func (s *server) me(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	rights := sess.Rights
	if rights == nil {
		rights = []string{}
	}
	type mapOut struct {
		Tiles string `json:"tiles"`
		// Attribution is plain text; null is the credit of OpenStreetMap.
		Attribution *string `json:"attribution"`
	}
	var m *mapOut
	if s.Map != nil {
		m = &mapOut{Tiles: s.Map.Tiles}
		if s.Map.Attribution != "" {
			m.Attribution = &s.Map.Attribution
		}
	}
	type geocoderOut struct {
		URL string `json:"url"`
	}
	var g *geocoderOut
	if s.Geocoder != nil {
		g = &geocoderOut{URL: s.Geocoder.URL}
	}
	writeJSON(w, http.StatusOK, struct {
		Name   string   `json:"name"`
		Rights []string `json:"rights"`
		// CoreURL is where the UI loads the top bar from (sdk/topbar.md).
		CoreURL string `json:"coreUrl"`
		// Account binds the offline queue of the UI to this account.
		Account string `json:"account"`
		// Map is where the browser loads the map from; null without a map.
		Map *mapOut `json:"map"`
		// Geocoder is where the browser sends the address search online
		// on a click; null when it is off.
		Geocoder *geocoderOut `json:"geocoder"`
	}{sess.Name, rights, s.CorePublicURL, offlineAccount(sess.Sub), m, g})
}

// fail answers err: 400 for validation, 404 for rows out of reach or none,
// 403 when the role is not enough or for a built-in product, 409 for a
// share that cannot be, an ID, a product name or a stock item that is
// taken, an item with movements, a split to undo with records, an
// inspection no longer planned or changed since, a completed harvest to
// delete, a HARVEST action to change on its own, a sale reversed already
// or a clientId used for another sale, 503
// without a directory, 413 for a body too large, 500 (logged) for the
// rest.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var bad badRequest
	var tooLarge *http.MaxBytesError
	var forbidden *store.ForbiddenError
	var batch *store.BatchError
	var split *store.SplitError
	var harvest *store.HarvestError
	var stock *store.StockError
	var honey *store.HoneyError
	var sale *store.SaleError
	var move *store.MoveError
	var queen *store.QueenError
	switch {
	case errors.As(err, &queen):
		writeError(w, http.StatusBadRequest, queen.Msg)
	case errors.Is(err, store.ErrQueenOtherOwner):
		writeError(w, http.StatusForbidden, "A queen can only move between hives of the same owner")
	case errors.Is(err, store.ErrQueenWithoutHive):
		writeError(w, http.StatusForbidden, "A queen without a hive belongs to a keeper")
	case errors.As(err, &bad):
		writeError(w, http.StatusBadRequest, string(bad))
	case errors.As(err, &split) && split.Missing:
		writeError(w, http.StatusNotFound, split.Msg)
	case errors.As(err, &split) && split.Conflict:
		writeSplitConflict(w, split)
	case errors.As(err, &split):
		writeError(w, http.StatusBadRequest, split.Msg)
	case errors.Is(err, store.ErrBothApiaries):
		writeError(w, http.StatusForbidden, "A split needs write access to the apiaries of both hives")
	case errors.Is(err, store.ErrSplitOtherOwner):
		writeError(w, http.StatusForbidden, "A split can only go to an apiary of the same owner")
	case errors.As(err, &harvest) && harvest.Conflict:
		writeError(w, http.StatusConflict, harvest.Msg)
	case errors.As(err, &harvest):
		writeError(w, http.StatusBadRequest, harvest.Msg)
	case errors.As(err, &stock):
		writeError(w, http.StatusBadRequest, stock.Msg)
	case errors.As(err, &honey) && honey.Conflict:
		writeError(w, http.StatusConflict, honey.Msg)
	case errors.As(err, &honey):
		writeError(w, http.StatusBadRequest, honey.Msg)
	case errors.As(err, &sale) && sale.Conflict:
		writeError(w, http.StatusConflict, sale.Msg)
	case errors.As(err, &sale):
		writeError(w, http.StatusBadRequest, sale.Msg)
	case errors.As(err, &move) && move.Conflict:
		writeMoveConflict(w, move)
	case errors.As(err, &move):
		writeError(w, http.StatusBadRequest, move.Msg)
	case errors.Is(err, store.ErrClientIDReused):
		writeError(w, http.StatusConflict, "client_id_reused")
	case errors.Is(err, store.ErrHarvestAction):
		writeError(w, http.StatusConflict, "HARVEST actions change with their harvest; reopen the harvest instead")
	case errors.As(err, &batch) && batch.Missing:
		writeError(w, http.StatusNotFound, batch.Msg)
	case errors.As(err, &batch):
		writeError(w, http.StatusBadRequest, batch.Msg)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "Not Found")
	case errors.Is(err, store.ErrOtherOwner):
		writeError(w, http.StatusForbidden, "A hive can only move between apiaries of the same owner")
	case errors.Is(err, store.ErrInspectionOtherOwner):
		writeError(w, http.StatusForbidden, "An inspection can only move between hives of the same owner")
	case errors.Is(err, store.ErrIDTaken):
		writeError(w, http.StatusConflict, "This id is taken already")
	case errors.Is(err, store.ErrNotPlanned):
		writeError(w, http.StatusConflict, "inspection is no longer planned")
	case errors.Is(err, store.ErrChanged):
		writeError(w, http.StatusConflict, "inspection has changed")
	case errors.As(err, &forbidden):
		if forbidden.Role == store.RoleViewer {
			writeError(w, http.StatusForbidden, "You have view-only access to this apiary")
		} else {
			writeError(w, http.StatusForbidden, "Only the owner of this apiary can do this")
		}
	case errors.Is(err, store.ErrSelf):
		writeError(w, http.StatusConflict, "You own this apiary")
	case errors.Is(err, store.ErrAlreadyMember):
		writeError(w, http.StatusConflict, "User is already a member of this apiary")
	case errors.Is(err, store.ErrUnknownProduct):
		writeError(w, http.StatusBadRequest, "Unknown treatment product")
	case errors.Is(err, store.ErrBuiltinProduct):
		writeError(w, http.StatusForbidden, "Built-in products cannot be changed")
	case errors.Is(err, store.ErrProductName):
		writeError(w, http.StatusConflict, "You already have a product with this name")
	case errors.Is(err, store.ErrUnknownFeedType):
		writeError(w, http.StatusBadRequest, "Unknown feed type")
	case errors.Is(err, store.ErrFeedTypeLabel):
		writeError(w, http.StatusConflict, "You already have a feed type with this label")
	case errors.Is(err, store.ErrUnknownMedicine):
		writeError(w, http.StatusBadRequest, "Unknown veterinary medicine")
	case errors.Is(err, store.ErrCatalogProduct):
		writeError(w, http.StatusBadRequest, "The product of a catalog medicine cannot be changed")
	case errors.Is(err, store.ErrNotCatalog):
		writeError(w, http.StatusBadRequest, "A withdrawal period can only be set for catalog medicines")
	case errors.Is(err, store.ErrStockItemTaken):
		writeError(w, http.StatusConflict, "An item with this name, feed type or treatment product already exists")
	case errors.Is(err, store.ErrStockItemUsed):
		writeError(w, http.StatusConflict, "Item has stock movements; archive it instead of deleting it")
	case errors.Is(err, store.ErrStockItemLinked):
		writeError(w, http.StatusConflict, "Item is part of a container or was filled; archive it instead of deleting it")
	case errors.Is(err, store.ErrStockItemArchived):
		writeError(w, http.StatusBadRequest, "Item is archived")
	case errors.Is(err, directory.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, codeDirectoryUnavailable)
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "Payload Too Large")
	default:
		s.log.ErrorContext(r.Context(), "request failed", slog.String("route", r.Pattern), slog.Any("err", err))
		writeError(w, http.StatusInternalServerError, "Internal server error")
	}
}
