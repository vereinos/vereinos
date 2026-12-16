package ai

import (
	"context"
	"fmt"

	"github.com/vereinos/vereinos/core/internal/records"
)

// Record returns the record records.AIRecordID with recipient, category
// and transfer of the setup, for the record of processing activities
// (ropa.Options.AI). ok is false without a setup; then the record of
// records.Core stands. The setup counts even if its API key cannot be
// decrypted: it is still the provider the club chose.
func (s *Service) Record(ctx context.Context) (records.Record, bool, error) {
	st, ok, err := s.Get(ctx)
	if err != nil || !ok {
		return records.Record{}, false, err
	}
	var base *records.Record
	for i := range records.Core.Records {
		if records.Core.Records[i].ID == records.AIRecordID {
			base = &records.Core.Records[i]
		}
	}
	if base == nil {
		return records.Record{}, false, fmt.Errorf("ai: record %s missing in records.Core", records.AIRecordID)
	}
	r := *base
	name := st.Recipient
	if name == "" {
		name = st.Host()
	}
	if st.Country == CountryLocal {
		r.Recipients = records.Text{
			De: fmt.Sprintf("Keine Dritten: KI-Dienst des Vereins im eigenen Netz (%s, Modell %s). Einsicht hat nur, wer den Dienst betreibt.", st.Host(), st.Model),
			En: fmt.Sprintf("No third parties: AI service of the club in its own network (%s, model %s). Only those who run the service can see the data.", st.Host(), st.Model),
		}
		r.RecipientCategories = []string{records.CategoryInternal}
		r.ThirdCountryTransfers = []records.Transfer{}
		return r, true, nil
	}
	contractDe, contractEn := "Ein Vertrag zur Auftragsverarbeitung (Art. 28 DSGVO) liegt vor.", "A data processing agreement (Art. 28 GDPR) is in place."
	if !st.ProcessorContract {
		contractDe, contractEn = "Ein Vertrag zur Auftragsverarbeitung (Art. 28 DSGVO) ist nicht vermerkt.", "No data processing agreement (Art. 28 GDPR) is noted."
	}
	r.Recipients = records.Text{
		De: fmt.Sprintf("Der eingerichtete KI-Anbieter %s (%s, Modell %s, Land %s) als Auftragsverarbeiter. %s", name, st.Host(), st.Model, st.Country, contractDe),
		En: fmt.Sprintf("The AI provider set up, %s (%s, model %s, country %s), as processor. %s", name, st.Host(), st.Model, st.Country, contractEn),
	}
	r.RecipientCategories = []string{records.CategoryProcessor}
	r.ThirdCountryTransfers = []records.Transfer{}
	if ThirdCountry(st.Country) {
		details := records.Text{
			De: "Angemessenheitsbeschluss der EU-Kommission für das Land bzw. den Anbieter (Art. 45 DSGVO), nach Angabe der Verwaltung bei der Einrichtung.",
			En: "Adequacy decision of the EU Commission for the country or the provider (Art. 45 GDPR), as stated by the administration when setting up.",
		}
		if st.Safeguard == SafeguardSCC {
			details = records.Text{
				De: "Standardvertragsklauseln (Art. 46 Abs. 2 lit. c DSGVO), nach Angabe der Verwaltung bei der Einrichtung.",
				En: "Standard contractual clauses (Art. 46(2)(c) GDPR), as stated by the administration when setting up.",
			}
		}
		details.De += " Übermittelt werden nur pseudonymisierte Spaltenüberschriften und Formen von Beispielwerten."
		details.En += " Only pseudonymised column headers and shapes of example values are sent."
		r.ThirdCountryTransfers = []records.Transfer{{
			Country:   st.Country,
			Recipient: records.Text{De: name, En: name},
			Safeguard: st.Safeguard,
			Details:   details,
		}}
	}
	return r, true, nil
}
