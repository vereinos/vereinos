package menugroup

import (
	"regexp"
	"testing"
)

func TestGroups(t *testing.T) {
	all := All()
	if len(all) != 1 {
		t.Fatalf("groups = %+v", all)
	}
	g := all[0]
	if g.ID != "finanzen" || g.Anchor != "finanzen" || g.Name["de"] != "Finanzen" || g.Name["en"] != "Finances" {
		t.Fatalf("group = %+v", g)
	}
	// IDs fit provides.group.id.
	id := regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	for _, g := range all {
		if !id.MatchString(g.ID) || !Known(g.ID) {
			t.Errorf("group %q", g.ID)
		}
	}
	if Known("verein") || Known("") {
		t.Error("unknown group known")
	}
	// All hands out copies.
	all[0].Name["de"] = "x"
	if All()[0].Name["de"] != "Finanzen" {
		t.Error("All shares its names")
	}
}
