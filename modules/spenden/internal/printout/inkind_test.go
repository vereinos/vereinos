package printout

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// inKindNumbered is numbered as the receipt of a gift in kind worth
// 1 322,00 €: a bed bought for 2 000,00 €, with an invoice.
func inKindNumbered(kind string) store.Numbered {
	n := numbered(kind, true, "Hilde Spenderin")
	n.Draft.Kind = store.SingleInKind
	n.Draft.Donations[0].Kind = store.KindInKind
	n.Draft.Donations[0].InKind = &store.InKind{Description: "Pflegebett Marke Sonnenschein", Age: "3 Jahre", Condition: "gut, gebraucht",
		PurchasePriceCents: ptr(int64(200000)), ValuationBasis: store.ValuationInvoice, ValuationPresent: true, NotService: true}
	n.Nonce = "00112233445566778899aabbccddeeff"
	return n
}

// mustertextR7 is every line of Prüfpunkt R7-a to R7-c the receipt of a
// gift in kind prints, with the values of inKindNumbered, in order.
func mustertextR7(freistellung bool) []string {
	lines := []string{
		"Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)",
		"SV Grün-Weiß Chemnitz e. V. Sportweg 1 09111 Chemnitz",
		"Bestätigung über Sachzuwendungen",
		"im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen",
		"Name und Anschrift des Zuwendenden",
		"Hilde Spenderin Lindenallee 7 09112 Chemnitz",
		"Wert der Zuwendung – in Ziffern –",
		"– in Buchstaben –",
		"Tag der Zuwendung",
		"1.322,00 €",
		"eintausenddreihundertzweiundzwanzig Euro",
		"05.03.2026",
		"Genaue Bezeichnung der Sachzuwendung mit Alter, Zustand, Kaufpreis usw.",
		"Pflegebett Marke Sonnenschein Alter: 3 Jahre Zustand: gut, gebraucht Kaufpreis: 2.000,00 €",
		"☒ Die Sachzuwendung stammt nach den Angaben des Zuwendenden aus dem Privatvermögen.",
		"☒ Geeignete Unterlagen, die zur Wertermittlung gedient haben, z. B. Rechnung, Gutachten, liegen vor.",
	}
	if freistellung {
		lines = append(lines, "Wir sind wegen Förderung des Sports und der Jugendhilfe nach dem Freistellungsbescheid bzw. nach der Anlage zum Körperschaftsteuerbescheid des Finanzamtes Chemnitz-Süd StNr. 214/123/45678 vom 15.03.2025 für den letzten Veranlagungszeitraum 2023 nach § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes von der Körperschaftsteuer und nach § 3 Nr. 6 des Gewerbesteuergesetzes von der Gewerbesteuer befreit.")
	} else {
		lines = append(lines, "Die Einhaltung der satzungsmäßigen Voraussetzungen nach den §§ 51, 59, 60 und 61 AO wurde vom Finanzamt Chemnitz-Süd StNr. 214/123/45678 mit Bescheid vom 15.03.2025 nach § 60a AO gesondert festgestellt. Wir fördern nach unserer Satzung des Sports und der Jugendhilfe.")
	}
	return append(lines,
		"Es wird bestätigt, dass die Zuwendung nur zur Förderung des Sports und der Jugendhilfe verwendet wird.",
		"Chemnitz, 10.03.2026",
		"(Ort, Datum und Unterschrift des Zuwendungsempfängers)",
		"Erika Mustermann",
		"Hinweis: Wer vorsätzlich oder grob fahrlässig eine unrichtige Zuwendungsbestätigung erstellt oder veranlasst, dass Zuwendungen nicht zu den in der Zuwendungsbestätigung angegebenen steuerbegünstigten Zwecken verwendet werden, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, § 9 Abs. 3 KStG, § 9 Nr. 5 GewStG). Diese Bestätigung wird nicht als Nachweis für die steuerliche Berücksichtigung der Zuwendung anerkannt, wenn das Datum des Freistellungsbescheides länger als 5 Jahre bzw. das Datum der Feststellung der Einhaltung der satzungsmäßigen Voraussetzungen nach § 60a Abs. 1 AO länger als 3 Jahre seit Ausstellung des Bescheides zurückliegt (§ 63 Abs. 5 AO).",
		"Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f",
	)
}

// TestInKindReceiptGolden: both notices match their golden files and
// print the lines of the form in order, without the sentences of money
// (waiver, membership fee) and without the lines that do not apply
// (AK 6).
func TestInKindReceiptGolden(t *testing.T) {
	for _, tc := range []struct {
		file         string
		kind         string
		freistellung bool
	}{
		{"in-kind-freistellung.html", exemption.Freistellung, true},
		{"in-kind-feststellung60a.html", exemption.Feststellung60a, false},
	} {
		t.Run(tc.file, func(t *testing.T) {
			page, err := InKindReceipt(inKindNumbered(tc.kind))
			if err != nil {
				t.Fatal(err)
			}
			full := append(bytes.Clone(page), Footer("2026-0007", "1a2b3c4d5e6f7a8b9c0d", Original)...)
			golden := filepath.Join("testdata", tc.file)
			if *update {
				if err := os.WriteFile(golden, full, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(full, want) {
				t.Fatalf("page differs from %s (go test -run TestInKindReceiptGolden -update):\n%s", golden, full)
			}
			text := visible(full)
			at := 0
			for _, line := range mustertextR7(tc.freistellung) {
				i := strings.Index(text[at:], line)
				if i < 0 {
					t.Fatalf("line missing or out of order: %q\nin %s", line, text[at:])
				}
				at += i + len(line)
			}
			for _, absent := range []string{"Verzicht", "Mitgliedsbeitrag", "Betriebsvermögen", "keine Angaben zur Herkunft", "Geldzuwendung",
				"Dank", "Werbung", "<script", "Rechnung vom"} {
				if strings.Contains(text, absent) {
					t.Errorf("page holds %q", absent)
				}
			}
		})
	}
}

// TestInKindReceiptFields: the price unknown, the documents not at hand,
// markup as text.
func TestInKindReceiptFields(t *testing.T) {
	n := inKindNumbered(exemption.Freistellung)
	k := n.Draft.Donations[0].InKind
	k.PurchasePriceCents, k.ValuationPresent, k.Description = nil, false, `<b>Bett</b>`
	page, err := InKindReceipt(n)
	if err != nil {
		t.Fatal(err)
	}
	text := visible(page)
	if !strings.Contains(text, "Kaufpreis: unbekannt") || strings.Contains(text, "Geeignete Unterlagen") ||
		!strings.Contains(text, "aus dem Privatvermögen") || strings.Contains(string(page), "<b>") {
		t.Fatalf("%s", page)
	}
}

func TestInKindReceiptRefuses(t *testing.T) {
	for name, change := range map[string]func(*store.Numbered){
		"money kind":      func(n *store.Numbered) { n.Draft.Kind = store.SingleMoney },
		"two donations":   func(n *store.Numbered) { n.Draft.Donations = append(n.Draft.Donations, n.Draft.Donations[0]) },
		"money donation":  func(n *store.Numbered) { n.Draft.Donations[0].Kind = store.KindMoney },
		"no details":      func(n *store.Numbered) { n.Draft.Donations[0].InKind = nil },
		"business assets": func(n *store.Numbered) { n.Draft.Donations[0].InKind.BusinessAssets = true },
		"no period":       func(n *store.Numbered) { n.Draft.Exemption.PeriodTo = nil },
		"bad day":         func(n *store.Numbered) { n.Draft.Donations[0].ReceivedOn = "05.03.2026" },
	} {
		n := inKindNumbered(exemption.Freistellung)
		change(&n)
		if _, err := InKindReceipt(n); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := MoneyReceipt(inKindNumbered(exemption.Freistellung)); err == nil {
		t.Error("money template took a gift in kind")
	}
}
