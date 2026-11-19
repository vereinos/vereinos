package ui

import "testing"

// The glossary of the module: a honey batch (Honigcharge) with its lot
// number, the batch of a medicine (Ch.-B.), finished goods per lot (Los).
func TestTerms(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"record lot de", recordCatalog["de"].Lot, "Ch.-B."},
		{"record lot en", recordCatalog["en"].Lot, "Batch"},
		{"record expiry de", recordCatalog["de"].ExpiryNote, "Das Ablaufdatum der Charge des Mittels ist ein Kalenderdatum (UTC) und wird nicht umgerechnet."},
		{"record expiry en", recordCatalog["en"].ExpiryNote, "The expiry date of a medicine batch is a calendar date (UTC) and is not converted."},
		{"trace lot de", traceCatalog["de"].Lot, "Losnummer"},
		{"trace lot en", traceCatalog["en"].Lot, "Lot number"},
		{"trace unconfirmed de", traceCatalog["de"].Unconfirmed, "Die Honigcharge enthält Honig aus einer Ernte in einer Wartezeit, und das ist noch nicht bestätigt."},
		{"trace unconfirmed en", traceCatalog["en"].Unconfirmed, "The honey batch contains honey of a harvest in a withdrawal period, and nobody confirmed that yet."},
		{"labels unconfirmed de", labelCatalog["de"].Unconfirmed, traceCatalog["de"].Unconfirmed},
		{"labels unconfirmed en", labelCatalog["en"].Unconfirmed, traceCatalog["en"].Unconfirmed},
		{"sales lot de", salesCatalog["de"].Lot, "Los"},
		{"sales lot en", salesCatalog["en"].Lot, "Lot"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
