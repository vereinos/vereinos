package printout

import (
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func TestAmount(t *testing.T) {
	for _, tc := range []struct {
		cents  int64
		de, en string
	}{
		{0, "0,00 €", "€0.00"},
		{5, "0,05 €", "€0.05"},
		{3100, "31,00 €", "€31.00"},
		{123456789, "1.234.567,89 €", "€1,234,567.89"},
		{-1550, "-15,50 €", "€-15.50"},
	} {
		if got := catalog["de"].money(tc.cents); got != tc.de {
			t.Errorf("de %d: %q, want %q", tc.cents, got, tc.de)
		}
		if got := catalog["en"].money(tc.cents); got != tc.en {
			t.Errorf("en %d: %q, want %q", tc.cents, got, tc.en)
		}
	}
}

func TestGroupIBAN(t *testing.T) {
	if got := groupIBAN("DE89370400440532013000"); got != "DE89 3704 0044 0532 0130 00" {
		t.Fatal(got)
	}
	if !ValidLang("de") || !ValidLang("en") || ValidLang("fr") || ValidLang("") {
		t.Fatal("ValidLang")
	}
}

// TestFormPlanItems: a day with several items names each with its
// amount; an unknown fee type and every period kind read in words.
func TestFormPlanItems(t *testing.T) {
	f := store.MandateForm{CreditorName: "TSV e. V.", CreditorAddress: "Weg 1\n12345 Ort", HolderIsMember: true,
		Today: time.Date(2027, 5, 10, 0, 0, 0, 0, time.UTC),
		Plan: []store.PlanLine{
			{DueOn: "2027-07-15", AmountCents: 7000, Items: []store.PlanItem{
				{FeeTypeID: "fee-a", Period: "2026", Count: 1, AmountCents: 5000},
				{FeeTypeID: "fee-q", Period: "2027-Q3", Count: 2, AmountCents: 2000},
			}},
			{DueOn: "2027-08-01", AmountCents: 500, Items: []store.PlanItem{{FeeTypeID: "gone", Period: "2027-08", Count: 1, AmountCents: 500}}},
			{DueOn: "2027-08-02", AmountCents: 500, Items: []store.PlanItem{{FeeTypeID: "fee-a", Period: "2027-H2", Count: 1, AmountCents: 500}}},
		}}
	fees := map[string]string{"fee-a": "Jahresbeitrag", "fee-q": "Kursbeitrag"}
	for _, tc := range []struct {
		lang string
		want []string
	}{
		{"de", []string{"Jahresbeitrag, 2026 (50,00 €)<br>Kursbeitrag, 3. Quartal 2027 für 2 Mitglieder (20,00 €)", "Beitrag, August 2027",
			"Jahresbeitrag, 2. Halbjahr 2027", "70,00 €", "TSV e. V., Zahlungen", "einzulösen.</p>"}},
		{"en", []string{"Jahresbeitrag, 2026 (€50.00)<br>Kursbeitrag, Q3 2027 for 2 members (€20.00)", "Fee, August 2027",
			"Jahresbeitrag, H2 2027", "15 Jul 2027", "instructions from TSV e. V.</p>"}},
	} {
		page, err := Form(tc.lang, f, nil, fees)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(page), want) {
				t.Errorf("%s: page lacks %q", tc.lang, want)
			}
		}
		if strings.Contains(string(page), "e. V..") || strings.Contains(string(page), "Art. 14") {
			t.Errorf("%s: double full stop or notice for a member holder", tc.lang)
		}
	}
}

func TestSentence(t *testing.T) {
	for in, want := range map[string]string{"a": "a.", "e. V.": "e. V.", "": "."} {
		if got := sentence(in); got != want {
			t.Errorf("sentence(%q) = %q, want %q", in, got, want)
		}
	}
}
