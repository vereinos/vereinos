package api

import (
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// TestHarvestLot: ID and number of the lot only for the owner; a role
// not read (empty) counts as none.
func TestHarvestLot(t *testing.T) {
	id, number := "lot-1", "2026-FT-01"
	for _, tc := range []struct {
		role  store.Role
		lot   bool
		owner bool
	}{
		{store.RoleOwner, true, true}, {store.RoleEditor, true, false}, {store.RoleViewer, true, false}, {"", true, false},
		{store.RoleOwner, false, false},
	} {
		h := store.Harvest{Role: tc.role}
		if tc.lot {
			h.HoneyLotID, h.HoneyLotNumber = &id, &number
		}
		gotID, gotNumber, inLot := harvestLot(h)
		if inLot != tc.lot || (gotID != nil) != tc.owner || (gotNumber != nil) != tc.owner {
			t.Errorf("%q in lot %v: %v %v %v", tc.role, tc.lot, gotID, gotNumber, inLot)
		}
	}
}
