package records

import (
	"encoding/json"
	"testing"

	"codeberg.org/oerm/vereinos/sdk/vosconform"
)

func TestCoreKeepsTheContract(t *testing.T) {
	b, err := json.Marshal(Core)
	if err != nil {
		t.Fatal(err)
	}
	if err := vosconform.Validate(vosconform.Records, b); err != nil {
		t.Fatalf("records.Core: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range Core.Records {
		if seen[r.ID] {
			t.Errorf("id %q twice", r.ID)
		}
		seen[r.ID] = true
	}
	for _, id := range []string{"members", "accounts", "audit_log", "backups", "member_directory", "data_exports", "erasures", "controller"} {
		if !seen[id] {
			t.Errorf("record %q missing", id)
		}
	}
}

func TestTextIn(t *testing.T) {
	tx := Text{De: "Hallo", En: "Hello"}
	for _, c := range []struct{ lang, want string }{{"de", "Hallo"}, {"en", "Hello"}, {"fr", "Hallo"}, {"", "Hallo"}} {
		if got := tx.In(c.lang); got != c.want {
			t.Errorf("In(%q) = %q, want %q", c.lang, got, c.want)
		}
	}
}

// The texts of the records stay in both languages and differ, so the
// English page never shows German by mistake.
func TestCoreTextsInBothLanguages(t *testing.T) {
	for _, r := range Core.Records {
		for _, tx := range []Text{r.Purpose, r.DataCategories, r.DataSubjects, r.LegalBasis, r.Retention, r.Recipients} {
			if tx.De == "" || tx.En == "" || tx.De == tx.En {
				t.Errorf("%s: text %+v", r.ID, tx)
			}
		}
	}
}
