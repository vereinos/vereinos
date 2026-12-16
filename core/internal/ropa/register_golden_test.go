package ropa

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/records"
)

var update = flag.Bool("update", false, "write the golden files of the register to testdata")

// goldenCore replaces records.Core, so that the golden files do not change
// with the texts of the core's processings.
var goldenCore = &records.Doc{
	Contract: "vos-records.v2",
	Module:   "core",
	TOMs:     []records.Text{},
	Records: []records.Record{
		{
			ID:                  "inbox_deliveries",
			Storage:             "inbox_deliveries",
			Purpose:             records.Text{De: "Zweck <Postfach>", En: "Purpose <inbox>"},
			DataCategories:      records.Text{De: "Datenarten", En: "Categories"},
			DataSubjects:        records.Text{De: "Mitglieder", En: "Members"},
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
			ID:      "mail",
			Storage: "settings",
			Purpose: records.Text{De: "Zweck E-Mail", En: "Purpose e-mail"},
			PurposeItems: []records.Text{
				{De: "Beiträge: Vorabankündigung, Zahlungserinnerung", En: "Fees: Pre-notification, Payment reminder"},
				{De: "# Chat | <Mail>", En: "# Chat | <mail>"},
			},
			DataCategories:        records.Text{De: "Postfach", En: "Mailbox"},
			DataSubjects:          records.Text{De: "Vorstand", En: "Board"},
			LegalBasis:            records.Text{De: "Art. 6 Abs. 1 lit. f DSGVO", En: "Art. 6(1)(f) GDPR"},
			Retention:             records.Text{De: "bis zur Änderung", En: "until changed"},
			Recipients:            records.Text{De: "niemand", En: "nobody"},
			RecipientCategories:   []string{},
			ThirdCountryTransfers: []records.Transfer{},
		},
		{
			ID:                  "push",
			Storage:             "push_subscriptions",
			Purpose:             records.Text{De: "Push", En: "Push"},
			DataCategories:      records.Text{De: "Gerät", En: "Device"},
			DataSubjects:        records.Text{De: "Mitglieder", En: "Members"},
			LegalBasis:          records.Text{De: "Einwilligung", En: "Consent"},
			Retention:           records.Text{De: "bis zum Abmelden", En: "until signed off"},
			Recipients:          records.Text{De: "Push-Dienst", En: "Push service"},
			RecipientCategories: []string{"processor"},
			ThirdCountryTransfers: []records.Transfer{
				{Country: "US", Recipient: records.Text{De: "Dienst | #1", En: "Service | #1"}, Safeguard: "adequacy", Details: records.Text{De: "DPF", En: "DPF"}},
			},
		},
	},
}

// goldenRegisters are the inputs of the golden files in lang: "full" with
// every state of a module part and every enum value, "empty" with an
// incomplete controller and a core without processings.
func goldenRegisters(lang string) map[string]Register {
	at := time.Date(2026, 11, 4, 9, 30, 0, 0, time.UTC)
	t := func(s string) records.Text { return records.Text{De: s + " (de)", En: s + " (en)"} }
	rec := func(id string, v2 bool) records.Record {
		r := records.Record{ID: id, Storage: id, Purpose: t("Zweck " + id), DataCategories: t("Daten"), DataSubjects: t("Mitglieder"),
			LegalBasis: t("Art. 6"), Retention: t("Bis gelöscht"), Recipients: t("Niemand")}
		if v2 {
			r.RecipientCategories = []string{"internal"}
			r.ThirdCountryTransfers = []records.Transfer{}
		}
		return r
	}
	yes, no := true, false
	full := Register{
		GeneratedAt: at, Lang: lang,
		Controller: Controller{ClubName: "# TSV <Beispiel> | Imker", Address: "Lindenweg 1\n09111 Chemnitz", Representation: "Erika Muster\nMax Muster",
			Contact: "vorstand@example.org", DPOAppointed: &yes, DPOContact: "Dr. Daten <dsb@example.org>", Missing: []string{}},
		Core: goldenCore,
		Modules: []ModulePart{
			{ID: "alpha", Name: "Alpha <v1>", Status: StatusOK, Contract: "vos-records.v1", TOMs: []records.Text{}, Records: []records.Record{rec("notes", false)}},
			{ID: "beta", Name: "# Beta | v2", Status: StatusOK, Contract: "vos-records.v2", TOMs: []records.Text{t("Karte nur nach Klick"), t("# Eigene | Maßnahme")}, Records: []records.Record{rec("tiles", true)}},
			{ID: "chat", Name: "Chat", Status: StatusUnreachable, TOMs: []records.Text{}, Records: []records.Record{}},
			{ID: "delta", Name: "Delta", Status: StatusOK, Contract: "vos-records.v2", TOMs: []records.Text{}, Records: []records.Record{}},
			{ID: "Bad ID`", Name: "<Kaputt>", Status: StatusInvalid, TOMs: []records.Text{}, Records: []records.Record{}},
			{ID: "gamma", Name: "Gamma", Status: StatusOK, Contract: "vos-records.v2", TOMs: []records.Text{}, Records: []records.Record{rec("quiet", true)}},
			{ID: "huge", Name: "Huge | #", Status: StatusTooLarge, TOMs: []records.Text{}, Records: []records.Record{}},
		},
		TOMs: toms,
	}
	empty := Register{
		GeneratedAt: at, Lang: lang,
		Controller: Controller{DPOAppointed: &no, Missing: []string{"club_name", "address", "representation", "contact"}},
		Core:       &records.Doc{Contract: "vos-records.v2", Module: "core", Records: []records.Record{}},
		Modules:    []ModulePart{},
		TOMs:       toms,
	}
	// fields: a core with records "members" and "mail" and the member
	// fields email, address and date of birth turned on, with their real
	// texts.
	fields := empty
	fields.Controller = full.Controller
	fields.Core = records.WithMemberFields(&records.Doc{Contract: "vos-records.v2", Module: "core", Records: []records.Record{
		{ID: "members", Storage: "members", Purpose: t("Mitglieder"), DataCategories: t("Name"), DataSubjects: t("Mitglieder"), LegalBasis: t("Art. 6"),
			Retention: t("Austritt"), Recipients: t("Niemand"), RecipientCategories: []string{"internal"}, ThirdCountryTransfers: []records.Transfer{}},
		goldenCore.Records[1],
	}}, records.MemberFields([]string{"email", "postal_code", "city", "birth_date"}))
	return map[string]Register{"full": full, "empty": empty, "fields": fields}
}

// TestRegisterGolden keeps Markdown and JSON of the register byte for byte
// as they are; the files in testdata were written before the texts moved
// to the locale files.
func TestRegisterGolden(t *testing.T) {
	saved := records.Core
	records.Core = goldenCore
	t.Cleanup(func() { records.Core = saved })
	for _, lang := range Languages {
		regs := goldenRegisters(lang)
		files := []struct {
			name   string
			render func() ([]byte, error)
		}{
			{"register-" + lang + ".golden.md", func() ([]byte, error) { return Markdown(regs["full"]), nil }},
			{"register-" + lang + ".golden.json", func() ([]byte, error) { return json.Marshal(regs["full"]) }},
			{"register-empty-" + lang + ".golden.md", func() ([]byte, error) { return Markdown(regs["empty"]), nil }},
			{"register-fields-" + lang + ".golden.md", func() ([]byte, error) { return Markdown(regs["fields"]), nil }},
		}
		for _, f := range files {
			t.Run(f.name, func(t *testing.T) {
				got, err := f.render()
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join("testdata", f.name)
				if *update {
					if err := os.MkdirAll("testdata", 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, got, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("register differs from %s:\n%s", path, got)
				}
			})
		}
	}
}
