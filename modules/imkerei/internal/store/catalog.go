package store

import (
	"slices"
	"time"
)

// Physical forms, application methods and mite count methods of
// treatments (the enums of treatment-product.schema.ts in Stockkarte).
var (
	PhysicalForms      = []string{"LIQUID", "POWDER", "GEL", "STRIP", "GASEOUS"}
	ApplicationMethods = []string{"TRICKLE", "SPRAY", "SUBLIMATE", "EVAPORATE", "INSERT", "OTHER"}
	MiteCountMethods   = []string{"NATURAL_DROP", "SUGAR_ROLL", "ALCOHOL_WASH", "CO2", "OTHER"}
)

// builtinsCreated is the time of the migration add_treatment_products of
// Stockkarte, the creation time of every built-in product.
var builtinsCreated = time.Date(2026, 7, 22, 9, 40, 20, 0, time.UTC)

func builtin(id, name, form string, method *string, unit string, density *float64, days *int) TreatmentProduct {
	return TreatmentProduct{
		ID: id, Name: name, PhysicalForm: form, ApplicationMethod: method, DefaultUnit: &unit, Density: density,
		WithdrawalPeriodDays: days, BuiltIn: true, CreatedAt: builtinsCreated, UpdatedAt: builtinsCreated,
	}
}

func ref[T any](v T) *T { return &v }

// BuiltinTreatmentProducts are the built-in products of the migration
// add_treatment_products of Stockkarte, with values and withdrawal periods
// from there. Stockkarte makes their IDs at random; here they are fixed,
// so treatments and stock keep them across databases.
var BuiltinTreatmentProducts = []TreatmentProduct{
	builtin("17e18600-883a-47d4-9ffa-8d332a17b552", "VarroMed", "LIQUID", ref("TRICKLE"), "ml", nil, ref(0)),
	builtin("f48ea8f8-80e1-4cf4-ac7b-ce075470d073", "Oxalic Acid", "POWDER", ref("SUBLIMATE"), "g", nil, ref(0)),
	builtin("79afa21b-d55d-4105-b8c4-9c06e9c52b09", "Formic Acid", "LIQUID", ref("EVAPORATE"), "ml", ref(1.22), ref(0)),
	builtin("ba1f3174-426f-4d8a-8e7b-d9359ff84f3a", "Thymol", "POWDER", nil, "g", nil, ref(0)),
	builtin("586904d9-da9e-475b-acfe-120d66ad0946", "Apivar", "STRIP", ref("INSERT"), "pcs", nil, nil),
	builtin("29d74282-cbc1-4e75-9d28-d05a729d5a33", "Apistan", "STRIP", ref("INSERT"), "pcs", nil, nil),
	builtin("0b521af0-c637-44f0-be5d-f6842bf46f75", "CheckMite+", "STRIP", ref("INSERT"), "pcs", nil, ref(42)),
	builtin("f47702e0-3c9d-4124-999c-e0cc5a4f86dd", "HopGuard", "STRIP", ref("INSERT"), "pcs", nil, ref(0)),
	builtin("a772d189-785d-440a-986b-ee26b4abfcdf", "Api-Bioxal", "POWDER", ref("SUBLIMATE"), "g", nil, ref(0)),
	builtin("859930c7-6f2b-4760-8e9b-ff6b5bf78ea8", "Apiguard", "GEL", nil, "g", nil, ref(0)),
	builtin("759946fd-6a5e-42b5-8bd8-5483955febe4", "MAQS", "STRIP", ref("EVAPORATE"), "pcs", nil, ref(0)),
	builtin("022ab091-d8d1-4416-874d-d9a0fb4eae26", "Fumigation", "GASEOUS", nil, "pcs", nil, nil),
}

// BuiltinTreatmentProduct returns the built-in product id.
func BuiltinTreatmentProduct(id string) (TreatmentProduct, bool) {
	i := slices.IndexFunc(BuiltinTreatmentProducts, func(p TreatmentProduct) bool { return p.ID == id })
	if i < 0 {
		return TreatmentProduct{}, false
	}
	return BuiltinTreatmentProducts[i], true
}

// VeterinaryMedicine is an approved varroa treatment of the catalog
// (VeterinaryMedicine of Stockkarte's veterinary-medicines.ts), without
// its composition: active ingredients come later.
type VeterinaryMedicine struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	ActiveIngredient  string `json:"activeIngredient"`
	Unit              string `json:"unit"`
	PhysicalForm      string `json:"physicalForm"`
	ApplicationMethod string `json:"applicationMethod"`
	// Dispensing is OTC, PHARMACY or PRESCRIPTION.
	Dispensing      string `json:"dispensing"`
	MarketingHolder string `json:"marketingHolder"`
	// MarketableUntil is the last day it may be sold, where the source
	// names one.
	MarketableUntil string `json:"marketableUntil,omitempty"`
}

// VeterinaryMedicinesSource is VETERINARY_MEDICINES_SOURCE of Stockkarte.
var VeterinaryMedicinesSource = struct {
	Country   string `json:"country"`
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	AsOf      string `json:"asOf"`
}{"DE", "Zugelassene Varroazide für Bienen in Deutschland", "Universität Leipzig, Veterinärmedizinische Fakultät / VETIDATA", "2023-10-05"}

// VeterinaryMedicinesDE is VETERINARY_MEDICINES_DE of Stockkarte.
// Withdrawal periods are not in the source: they come from the package
// leaflet of the product used.
var VeterinaryMedicinesDE = []VeterinaryMedicine{
	{"ameisensaeure-60-ad-us-vet", "Ameisensäure 60 % ad us. vet.", "Ameisensäure", "ml", "LIQUID", "EVAPORATE", "OTC", "Serumwerk Bernburg", "2027-01-29"},
	{"ameisensaeure-60-bernburg", "Ameisensäure 60 Bernburg 684 mg/ml", "Ameisensäure", "ml", "LIQUID", "EVAPORATE", "OTC", "Serumwerk Bernburg", ""},
	{"formivar-60", "Formivar 60 % ad us. vet.", "Ameisensäure", "ml", "LIQUID", "EVAPORATE", "OTC", "Andermatt BioVet", "2027-01-29"},
	{"formicpro", "Formicpro 68,2 g", "Ameisensäure", "pcs", "STRIP", "EVAPORATE", "OTC", "Andermatt BioVet", ""},
	{"milchsaeure-15-ad-us-vet", "Milchsäure 15 % ad us. vet.", "Milchsäure", "ml", "LIQUID", "SPRAY", "OTC", "Serumwerk Bernburg", ""},
	{"milchsaeure-bernburg", "Milchsäure Bernburg 150 mg/g", "Milchsäure", "ml", "LIQUID", "SPRAY", "OTC", "Serumwerk Bernburg", ""},
	{"oxalsaeure-3-5-ad-us-vet", "Oxalsäuredihydrat-Lösung 3,5 % ad us. vet.", "Oxalsäure", "ml", "LIQUID", "TRICKLE", "OTC", "Serumwerk Bernburg", "2027-01-29"},
	{"oxalsaeure-bernburg-40", "Oxalsäure Bernburg 40 mg/ml", "Oxalsäure", "ml", "LIQUID", "TRICKLE", "OTC", "Serumwerk Bernburg", ""},
	{"oxuvar-5-7", "Oxuvar 5,7 %", "Oxalsäure", "ml", "LIQUID", "TRICKLE", "OTC", "Andermatt BioVet", ""},
	{"oxybee", "Oxybee 39,4 mg/ml", "Oxalsäure", "ml", "LIQUID", "TRICKLE", "OTC", "Dany Bienenwohl", ""},
	{"danys-bienenwohl", "Dany's BienenWohl 39,4 mg/ml", "Oxalsäure", "ml", "LIQUID", "TRICKLE", "OTC", "Dany Bienenwohl", ""},
	{"varroxal", "Varroxal 0,71 g/g", "Oxalsäure", "g", "POWDER", "SUBLIMATE", "OTC", "Andermatt BioVet", ""},
	{"varromed", "VarroMed", "Oxalsäure + Ameisensäure", "ml", "LIQUID", "TRICKLE", "OTC", "BeeVital", ""},
	{"bayvarol", "Bayvarol", "Flumethrin", "pcs", "STRIP", "INSERT", "PHARMACY", "Elanco Animal Health", ""},
	{"polyvar-yellow", "PolyVar Yellow", "Flumethrin", "pcs", "STRIP", "INSERT", "PHARMACY", "Elanco Animal Health", ""},
	{"apitraz", "Apitraz 500 mg", "Amitraz", "pcs", "STRIP", "INSERT", "PRESCRIPTION", "Konivet", ""},
	{"apivar", "Apivar 500 mg", "Amitraz", "pcs", "STRIP", "INSERT", "PRESCRIPTION", "Véto-pharma", ""},
	{"apiguard", "Apiguard 25 % Gel", "Thymol", "g", "GEL", "EVAPORATE", "OTC", "S+B medVET", ""},
	{"thymovar", "Thymovar 15 g", "Thymol", "pcs", "STRIP", "EVAPORATE", "OTC", "Andermatt Biocontrol", ""},
	{"apilife-var", "Apilife Var", "Thymol, Campher, Eucalyptusöl, Levomenthol", "pcs", "STRIP", "EVAPORATE", "OTC", "Serumwerk Bernburg", ""},
}

// VeterinaryMedicineByID returns the medicine id of the catalog.
func VeterinaryMedicineByID(id string) (VeterinaryMedicine, bool) {
	i := slices.IndexFunc(VeterinaryMedicinesDE, func(m VeterinaryMedicine) bool { return m.ID == id })
	if i < 0 {
		return VeterinaryMedicine{}, false
	}
	return VeterinaryMedicinesDE[i], true
}
