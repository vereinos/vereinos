package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of treatments and treatment products.
const (
	minProductNameLen    = 2
	maxProductNameLen    = 120
	maxDefaultUnitLen    = 16
	maxProductDensity    = 10
	maxWithdrawalDays    = 365
	maxTreatmentLen      = 200
	maxTreatmentAmount   = 1e6
	maxLotLen            = 100
	maxDurationLen       = 100
	maxMiteCount         = 1e6
	maxMiteSampleSize    = 100000
	errIngredientsNotYet = "ingredients are not supported yet"
)

// treatmentUnits are the units of a treatment.
var treatmentUnits = []string{"ml", "l", "L", "g", "pcs"}

// treatmentInput is treatmentActionDetailsSchema of Stockkarte.
type treatmentInput struct {
	Type            string       `json:"type"`
	Product         *string      `json:"product"`
	ProductID       opt[string]  `json:"productId"`
	Quantity        opt[float64] `json:"quantity"`
	Unit            *string      `json:"unit"`
	LotNumber       opt[string]  `json:"lotNumber"`
	Duration        opt[string]  `json:"duration"`
	MiteCountMethod opt[string]  `json:"miteCountMethod"`
	MiteCountBefore opt[float64] `json:"miteCountBefore"`
	MiteCountAfter  opt[float64] `json:"miteCountAfter"`
	MiteSampleSize  opt[float64] `json:"miteSampleSize"`
	// EnteredQuantity and EnteredUnit go together and only with a
	// quantity: they are the quantity as entered, which the module
	// stores; quantity and unit are then what the client shows.
	EnteredQuantity opt[float64] `json:"enteredQuantity"`
	EnteredUnit     opt[string]  `json:"enteredUnit"`
}

// treatment validates in. Errors name fields, never values: product, lot
// number and duration are free text.
func (in treatmentInput) treatment() (store.Treatment, error) {
	const p = "details."
	var t store.Treatment
	if in.Product == nil {
		return t, badRequest(p + "product is required")
	}
	if n := utf8.RuneCountInString(*in.Product); n < 1 || n > maxTreatmentLen {
		return t, badRequest(p + "product must have 1 to 200 characters")
	}
	t.Product = *in.Product
	if in.Unit == nil || !slices.Contains(treatmentUnits, *in.Unit) {
		return t, badRequest(p + "unit must be one of " + strings.Join(treatmentUnits, ", "))
	}
	t.Unit = *in.Unit
	if in.ProductID.Set && !in.ProductID.Null {
		id := strings.ToLower(in.ProductID.V)
		if !store.IsUUID(id) {
			return t, badRequest(p + "productId must be a UUID")
		}
		t.ProductID = &id
	}
	if in.Quantity.Set && !in.Quantity.Null {
		if q := in.Quantity.V; !(q > 0) || q > maxTreatmentAmount {
			return t, badRequest(p + "quantity must be above 0 and at most 1000000")
		}
		t.Quantity = &in.Quantity.V
	}
	entered, enteredUnit := in.EnteredQuantity.Set && !in.EnteredQuantity.Null, in.EnteredUnit.Set && !in.EnteredUnit.Null
	if entered || enteredUnit {
		if !entered || !enteredUnit || t.Quantity == nil {
			return t, badRequest(p + "enteredQuantity and enteredUnit go together and need a quantity")
		}
		if q := in.EnteredQuantity.V; !(q > 0) || q > maxTreatmentAmount {
			return t, badRequest(p + "enteredQuantity must be above 0 and at most 1000000")
		}
		if !slices.Contains(treatmentUnits, in.EnteredUnit.V) {
			return t, badRequest(p + "enteredUnit must be one of " + strings.Join(treatmentUnits, ", "))
		}
		t.Quantity, t.Unit, t.Entered = &in.EnteredQuantity.V, in.EnteredUnit.V, true
	}
	if in.LotNumber.Set && !in.LotNumber.Null {
		lot := strings.TrimSpace(in.LotNumber.V)
		if utf8.RuneCountInString(lot) > maxLotLen {
			return t, badRequest(p + "lotNumber is too long")
		}
		if lot != "" {
			t.LotNumber = &lot
		}
	}
	if in.Duration.Set && !in.Duration.Null {
		if utf8.RuneCountInString(in.Duration.V) > maxDurationLen {
			return t, badRequest(p + "duration is too long")
		}
		t.Duration = &in.Duration.V
	}
	if in.MiteCountMethod.Set && !in.MiteCountMethod.Null {
		if !slices.Contains(store.MiteCountMethods, in.MiteCountMethod.V) {
			return t, badRequest(p + "miteCountMethod must be one of " + strings.Join(store.MiteCountMethods, ", "))
		}
		t.MiteCountMethod = &in.MiteCountMethod.V
	}
	for _, c := range []struct {
		field string
		in    opt[float64]
		dst   **float64
	}{{"miteCountBefore", in.MiteCountBefore, &t.MiteCountBefore}, {"miteCountAfter", in.MiteCountAfter, &t.MiteCountAfter}} {
		if !c.in.Set || c.in.Null {
			continue
		}
		if v := c.in.V; v < 0 || v > maxMiteCount {
			return t, badRequest(p + c.field + " must be from 0 to 1000000")
		}
		v := c.in.V
		*c.dst = &v
	}
	if in.MiteSampleSize.Set && !in.MiteSampleSize.Null {
		if !wholeNumber(in.MiteSampleSize.V, 1, maxMiteSampleSize) {
			return t, badRequest(p + "miteSampleSize must be a whole number from 1 to 100000")
		}
		n := int(in.MiteSampleSize.V)
		t.MiteSampleSize = &n
	}
	return t, nil
}

// treatmentJSON is a treatment in an answer as mapPrismaToDto of
// Stockkarte has it: empty optional fields are left out, quantity is null
// without one. withdrawalPeriodDays, the copy of the product, shows only
// in the export; outside it withdrawalUntil is the date plus those days,
// when there are any.
type treatmentJSON struct {
	Type                 string   `json:"type"`
	Product              string   `json:"product"`
	ProductID            *string  `json:"productId,omitempty"`
	LotNumber            *string  `json:"lotNumber,omitempty"`
	Quantity             *float64 `json:"quantity"`
	Unit                 string   `json:"unit"`
	Duration             *string  `json:"duration,omitempty"`
	MiteCountMethod      *string  `json:"miteCountMethod,omitempty"`
	MiteCountBefore      *float64 `json:"miteCountBefore,omitempty"`
	MiteCountAfter       *float64 `json:"miteCountAfter,omitempty"`
	MiteSampleSize       *int     `json:"miteSampleSize,omitempty"`
	WithdrawalPeriodDays *int     `json:"withdrawalPeriodDays,omitempty"`
	EnteredQuantity      *float64 `json:"enteredQuantity,omitempty"`
	EnteredUnit          *string  `json:"enteredUnit,omitempty"`
	WithdrawalUntil      *string  `json:"withdrawalUntil,omitempty"`
}

// treatmentOut is the treatment as stored. With convert, the quantity is
// shown as store.ShownTreatmentQuantity has it (L or ml as for feedings, g
// to a tenth), which sameTreatment takes back as the stored one, and
// enteredQuantity and enteredUnit hold it as stored, named as for
// feedings: an edit starts from them and sends them back. The export takes
// quantity and unit as stored, with the copied withdrawal period, and
// needs no entered ones. date is the one of the action.
func treatmentOut(t store.Treatment, date time.Time, convert bool) treatmentJSON {
	out := treatmentJSON{
		Type: store.ActionTreatment, Product: t.Product, ProductID: t.ProductID, LotNumber: t.LotNumber, Quantity: t.Quantity,
		Unit: t.Unit, Duration: t.Duration, MiteCountMethod: t.MiteCountMethod, MiteCountBefore: t.MiteCountBefore,
		MiteCountAfter: t.MiteCountAfter, MiteSampleSize: t.MiteSampleSize,
	}
	if !convert {
		out.WithdrawalPeriodDays = t.WithdrawalPeriodDays
		return out
	}
	if days := t.WithdrawalPeriodDays; days != nil && *days > 0 {
		until := date.Add(time.Duration(*days) * 24 * time.Hour)
		out.WithdrawalUntil = optTime(&until)
	}
	if t.Quantity == nil {
		return out
	}
	q, unit := store.ShownTreatmentQuantity(*t.Quantity, t.Unit)
	out.Quantity, out.Unit = &q, unit
	out.EnteredQuantity, out.EnteredUnit = t.Quantity, &t.Unit
	return out
}

// productJSON is treatmentProductSchema of Stockkarte. userId is the
// subject of the reader for its own products and null for built-in ones
// and those of the keeper of an apiary. ingredients is always empty.
type productJSON struct {
	ID                   string     `json:"id"`
	UserID               *string    `json:"userId"`
	Name                 string     `json:"name"`
	PhysicalForm         string     `json:"physicalForm"`
	ApplicationMethod    *string    `json:"applicationMethod"`
	DefaultUnit          *string    `json:"defaultUnit"`
	Density              *float64   `json:"density"`
	WithdrawalPeriodDays *int       `json:"withdrawalPeriodDays"`
	IsBuiltIn            bool       `json:"isBuiltIn"`
	Ingredients          []struct{} `json:"ingredients"`
	CreatedAt            string     `json:"createdAt"`
	UpdatedAt            string     `json:"updatedAt"`
}

func productOut(p store.TreatmentProduct, reader string) productJSON {
	out := productJSON{
		ID: p.ID, Name: p.Name, PhysicalForm: p.PhysicalForm, ApplicationMethod: p.ApplicationMethod, DefaultUnit: p.DefaultUnit,
		Density: p.Density, WithdrawalPeriodDays: p.WithdrawalPeriodDays, IsBuiltIn: p.BuiltIn, Ingredients: []struct{}{},
		CreatedAt: store.FormatTime(p.CreatedAt), UpdatedAt: store.FormatTime(p.UpdatedAt),
	}
	if !p.BuiltIn && p.OwnerSub == reader {
		out.UserID = &p.OwnerSub
	}
	return out
}

// productInput is createTreatmentProductSchema (POST) and
// updateTreatmentProductSchema (PUT).
type productInput struct {
	Name                 opt[string]            `json:"name"`
	PhysicalForm         opt[string]            `json:"physicalForm"`
	ApplicationMethod    opt[string]            `json:"applicationMethod"`
	DefaultUnit          opt[string]            `json:"defaultUnit"`
	Density              opt[float64]           `json:"density"`
	WithdrawalPeriodDays opt[float64]           `json:"withdrawalPeriodDays"`
	Ingredients          opt[[]json.RawMessage] `json:"ingredients"`
}

// apply validates in and copies the fields it has onto p; create needs
// name and physicalForm. Errors name fields, never values.
func (in productInput) apply(p *store.TreatmentProduct, create bool) error {
	switch {
	case create && !in.Name.Set:
		return badRequest("name is required")
	case create && !in.PhysicalForm.Set:
		return badRequest("physicalForm is required")
	}
	if in.Ingredients.Set && !in.Ingredients.Null && len(in.Ingredients.V) > 0 {
		return badRequest(errIngredientsNotYet)
	}
	if in.Name.Set {
		name, err := in.Name.value("name")
		if err != nil {
			return err
		}
		if n := utf8.RuneCountInString(name); n < minProductNameLen || n > maxProductNameLen {
			return badRequest("name must have 2 to 120 characters")
		}
		p.Name = name
	}
	if in.PhysicalForm.Set {
		form, err := in.PhysicalForm.value("physicalForm")
		if err != nil {
			return err
		}
		if !slices.Contains(store.PhysicalForms, form) {
			return badRequest("physicalForm must be one of " + strings.Join(store.PhysicalForms, ", "))
		}
		p.PhysicalForm = form
	}
	if in.ApplicationMethod.Set {
		p.ApplicationMethod = nil
		if !in.ApplicationMethod.Null {
			if !slices.Contains(store.ApplicationMethods, in.ApplicationMethod.V) {
				return badRequest("applicationMethod must be one of " + strings.Join(store.ApplicationMethods, ", "))
			}
			p.ApplicationMethod = &in.ApplicationMethod.V
		}
	}
	if in.DefaultUnit.Set {
		p.DefaultUnit = nil
		if !in.DefaultUnit.Null {
			if utf8.RuneCountInString(in.DefaultUnit.V) > maxDefaultUnitLen {
				return badRequest("defaultUnit is too long")
			}
			p.DefaultUnit = &in.DefaultUnit.V
		}
	}
	if in.Density.Set {
		p.Density = nil
		if !in.Density.Null {
			if d := in.Density.V; !(d > 0) || d > maxProductDensity {
				return badRequest("density must be above 0 and at most 10")
			}
			p.Density = &in.Density.V
		}
	}
	if in.WithdrawalPeriodDays.Set {
		days, err := withdrawalDays(in.WithdrawalPeriodDays)
		if err != nil {
			return err
		}
		p.WithdrawalPeriodDays = days
	}
	return nil
}

// withdrawalDays reads a withdrawal period: null or a whole number of days
// from 0 to 365.
func withdrawalDays(in opt[float64]) (*int, error) {
	if in.Null {
		return nil, nil
	}
	if !wholeNumber(in.V, 0, maxWithdrawalDays) {
		return nil, badRequest("withdrawalPeriodDays must be a whole number from 0 to 365")
	}
	n := int(in.V)
	return &n, nil
}

// listProducts is GET /api/treatment-products: the built-in products and
// those of the reader; with the apiary (as for inspections) those of its
// keeper too, so helpers can treat with them.
func (s *server) listProducts(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	apiary, err := apiaryScope(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.TreatmentProducts(r.Context(), s.actor(r, sess), apiary)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]productJSON, 0, len(list))
	for _, p := range list {
		out = append(out, productOut(p, sess.Sub))
	}
	writeJSON(w, http.StatusOK, out)
}

// createProduct is POST /api/treatment-products.
func (s *server) createProduct(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in productInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var p store.TreatmentProduct
	if err := in.apply(&p, true); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.Store.CreateTreatmentProduct(r.Context(), s.actor(r, sess), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, productOut(p, sess.Sub))
}

// updateProduct is PUT /api/treatment-products/{id}: the fields given
// change. Treatments keep what they copied.
func (s *server) updateProduct(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in productInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.Store.UpdateTreatmentProduct(r.Context(), s.actor(r, sess), r.PathValue("id"), func(p *store.TreatmentProduct) error {
		return in.apply(p, false)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, productOut(p, sess.Sub))
}

// deleteProduct is DELETE /api/treatment-products/{id}.
func (s *server) deleteProduct(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteTreatmentProduct(r.Context(), s.actor(r, sess), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// listMedicines is GET /api/veterinary-medicines: the catalog of approved
// varroa treatments in Germany with its source.
func (s *server) listMedicines(w http.ResponseWriter, _ *http.Request, _ *session.Session) {
	writeJSON(w, http.StatusOK, struct {
		Source    any                        `json:"source"`
		Medicines []store.VeterinaryMedicine `json:"medicines"`
	}{store.VeterinaryMedicinesSource, store.VeterinaryMedicinesDE})
}
