package records

import (
	"encoding/json"
	"strings"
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

// TestCoreStaysV1: records.Core has none of the fields of v2, so its
// answer is the same as before them.
func TestCoreStaysV1(t *testing.T) {
	b, err := json.Marshal(Core)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"toms", "recipient_categories", "third_country_transfers"} {
		if strings.Contains(string(b), `"`+key+`"`) {
			t.Errorf("records.Core has %s", key)
		}
	}
}

// TestDocRoundTrip: an answer of v2 keeps its empty arrays through Doc,
// one of v1 gains none.
func TestDocRoundTrip(t *testing.T) {
	const tx = `{"de":"Text","en":"text"}`
	rec := `{"id":"a","storage":"notes","purpose":` + tx + `,"data_categories":` + tx + `,"data_subjects":` + tx +
		`,"legal_basis":` + tx + `,"retention":` + tx + `,"retention_days":null,"recipients":` + tx
	for _, body := range []string{
		`{"contract":"vos-records.v1","module":"chat","records":[` + rec + `}]}`,
		`{"contract":"vos-records.v2","module":"chat","toms":[],"records":[` + rec + `,"recipient_categories":[],"third_country_transfers":[]}]}`,
		`{"contract":"vos-records.v2","module":"chat","toms":[` + tx + `],"records":[` + rec + `,"recipient_categories":["internal","core"],"third_country_transfers":[{"country":"GB","recipient":` + tx + `,"safeguard":"adequacy","details":` + tx + `}]}]}`,
	} {
		var d Doc
		if err := json.Unmarshal([]byte(body), &d); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != body {
			t.Errorf("round trip\n got %s\nwant %s", b, body)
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
