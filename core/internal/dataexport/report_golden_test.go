package dataexport

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/records"
)

var update = flag.Bool("update", false, "write the golden files of the report to testdata")

// goldenCore replaces records.Core, so that the golden files do not change
// with the texts of the core's processings.
var goldenCore = &records.Doc{
	Contract: "vos-records.v2",
	Module:   "core",
	TOMs:     []records.Text{},
	Records: []records.Record{
		{
			ID:                  "inbox_deliveries",
			Purpose:             records.Text{De: "Zweck <Postfach>", En: "Purpose <inbox>"},
			DataCategories:      records.Text{De: "Datenarten", En: "Categories"},
			LegalBasis:          records.Text{De: "Art. 6 Abs. 1 lit. b DSGVO", En: "Art. 6(1)(b) GDPR"},
			Retention:           records.Text{De: "1 Jahr", En: "1 year"},
			Recipients:          records.Text{De: "Vorstand", En: "Board"},
			RecipientCategories: []string{"internal", "core", "processor", "third_party", "authority", "unknown_cat"},
			ThirdCountryTransfers: []records.Transfer{
				{Country: "US", Recipient: records.Text{De: "Empfänger A", En: "Recipient A"}, Safeguard: "adequacy", Details: records.Text{De: "Details A", En: "Details A"}},
				{Country: "US", Recipient: records.Text{De: "Empfänger B", En: "Recipient B"}, Safeguard: "scc", Details: records.Text{De: "Details B", En: "Details B"}},
				{Country: "CH", Recipient: records.Text{De: "Empfänger C", En: "Recipient C"}, Safeguard: "bcr", Details: records.Text{De: "Details C", En: "Details C"}},
				{Country: "JP", Recipient: records.Text{De: "Empfänger D", En: "Recipient D"}, Safeguard: "derogation", Details: records.Text{De: "Details D", En: "Details D"}},
				{Country: "XX", Recipient: records.Text{De: "Empfänger E", En: "Recipient E"}, Safeguard: "unknown_sg", Details: records.Text{De: "Details E", En: "Details E"}},
			},
		},
		{
			ID:                    "mail",
			Purpose:               records.Text{De: "Zweck E-Mail", En: "Purpose e-mail"},
			DataCategories:        records.Text{De: "Postfach", En: "Mailbox"},
			LegalBasis:            records.Text{De: "Art. 6 Abs. 1 lit. f DSGVO", En: "Art. 6(1)(f) GDPR"},
			Retention:             records.Text{De: "bis zur Änderung", En: "until changed"},
			Recipients:            records.Text{De: "niemand", En: "nobody"},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []records.Transfer{},
		},
		{
			ID:                    "members",
			Purpose:               records.Text{De: "Mitgliederverwaltung", En: "Membership administration"},
			DataCategories:        records.Text{De: "Name", En: "Name"},
			LegalBasis:            records.Text{De: "Satzung", En: "Statutes"},
			Retention:             records.Text{De: "10 Jahre", En: "10 years"},
			Recipients:            records.Text{De: "Vorstand", En: "Board"},
			RecipientCategories:   []string{"internal"},
			ThirdCountryTransfers: []records.Transfer{},
		},
	},
}

// goldenReports are the inputs of the golden files: every state of
// sections, modules and files, with and without an account.
func goldenReports() map[string]reportData {
	created := time.Date(2026, 3, 7, 9, 5, 0, 0, time.FixedZone("CET", 3600))
	v1 := &records.Doc{Contract: "vos-records.v1", Module: "alpha", Records: []records.Record{{
		ID: "a", Purpose: records.Text{De: "Alpha-Zweck", En: "Alpha purpose"}, DataCategories: records.Text{De: "A", En: "A"},
		LegalBasis: records.Text{De: "B", En: "B"}, Retention: records.Text{De: "C", En: "C"}, Recipients: records.Text{De: "D", En: "D"},
	}}}
	v2 := &records.Doc{Contract: "vos-records.v2", Module: "beta", Records: []records.Record{{
		ID: "b", Purpose: records.Text{De: "Beta-Zweck", En: "Beta purpose"}, DataCategories: records.Text{De: "A", En: "A"},
		LegalBasis: records.Text{De: "B", En: "B"}, Retention: records.Text{De: "C", En: "C"}, Recipients: records.Text{De: "D", En: "D"},
		RecipientCategories: []string{}, ThirdCountryTransfers: []records.Transfer{},
	}}}
	files := []fileResult{
		{ID: "1", Name: "Brief <1>.pdf", Status: PartOK, Path: "modules/x/files/1.pdf"},
		{ID: "2", Name: "Groß.pdf", Status: PartTooLarge},
		{ID: "3", Name: "Kaputt.pdf", Status: PartFilesIncomplete},
	}
	full := reportData{
		Club:       Club{Name: "TSV <Beispiel> & Co. e.V.", Contact: "vorstand@tsv.example <Vorstand>"},
		Person:     "Anna <Admin>",
		Created:    created,
		Core:       &records.Doc{Contract: "vos-records.v2", Module: "core", Records: goldenCore.Records[2:]},
		CoreStatus: PartError,
		Sections: []sectionPart{
			{Name: "inbox", Status: PartFilesIncomplete, Path: "core/inbox.json",
				Counts: map[string]int{"deliveries": 3, "consent_events": 1}, Files: files},
			{Name: "notifications", Status: PartOK, Path: "core/notifications.json",
				Counts: map[string]int{"notifications": 2, "mutes": 0}},
			{Name: "push", Status: PartError, Counts: map[string]int{"devices": 1, "push_queued": 4}},
			{Name: "calendar", Status: PartTooLarge, Counts: map[string]int{"events": 5, "feeds": 1}},
			{Name: "desk", Status: PartOK, Path: "core/desk.json",
				Counts: map[string]int{"desk_tiles": 6, "module_tiles": 2, "unknown_count": 9}},
			{Name: "counters", Status: PartOK, Path: "core/counters.json", Counts: map[string]int{"counters": 7}},
			{Name: "department_memberships", Status: PartOK, Path: "core/department_memberships.json", Counts: map[string]int{"department_memberships": 2}},
		},
		Modules: []modulePart{
			{Module: Module{ID: "alpha", Name: map[string]string{"de": "Alpha <de>", "en": "Alpha <en>"}}, Status: PartOK,
				Records: v1, ExportPath: "modules/alpha/export.json", RecordsPath: "modules/alpha/records.json", Files: files},
			{Module: Module{ID: "alpha", Name: map[string]string{"de": "Alpha <de>", "en": "Alpha <en>"}}, Kind: modcall.SubjectMember, Status: PartOK,
				Records: v1, ExportPath: "modules/alpha/member/export.json", RecordsPath: "modules/alpha/member/records.json"},
			{Module: Module{ID: "beta", Name: map[string]string{"en": "Beta"}}, Status: PartFilesIncomplete,
				Records: v2, RecordsPath: "modules/beta/records.json"},
			{Module: Module{ID: "gamma", Name: map[string]string{"de": "gamma"}}, Status: PartError, Error: "db_<down>"},
			{Module: Module{ID: "delta"}, Status: PartInvalid, Error: "contract"},
			{Module: Module{ID: "epsilon", Name: map[string]string{"de": "Epsilon"}}, Status: PartTooLarge, ExportPath: "modules/epsilon/export.json"},
			{Module: Module{ID: "zeta", Name: map[string]string{"de": "Zeta"}}, Status: PartUnreachable},
		},
	}
	none := reportData{
		Club:       Club{Name: "Kleiner Verein"},
		Person:     "Bert Beispiel",
		Created:    created,
		NoAccount:  true,
		Core:       &records.Doc{Contract: "vos-records.v2", Module: "core", Records: goldenCore.Records[2:]},
		CoreStatus: PartOK,
		Modules: []modulePart{{Module: Module{ID: "beitraege", Name: map[string]string{"de": "Beiträge", "en": "Fees"}}, Kind: modcall.SubjectMember,
			Status: PartError, Error: ErrSubjectKind}},
	}
	return map[string]reportData{"full": full, "noaccount": none}
}

// TestReportGolden keeps the report byte for byte as it is; the files in
// testdata were written before the texts moved to the locale files.
func TestReportGolden(t *testing.T) {
	saved := records.Core
	records.Core = goldenCore
	t.Cleanup(func() { records.Core = saved })
	for name, d := range goldenReports() {
		for _, lang := range []string{"de", "en"} {
			t.Run(name+"-"+lang, func(t *testing.T) {
				var buf bytes.Buffer
				if err := renderReport(&buf, lang, d); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join("testdata", "report-"+name+"-"+lang+".golden.html")
				if *update {
					if err := os.MkdirAll("testdata", 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(buf.Bytes(), want) {
					t.Errorf("report differs from %s:\n%s", path, buf.String())
				}
			})
		}
	}
}
