package printout

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// collective is numbered as a collective receipt over three donations of
// 2026, 1 322,00 € together.
func collective(kind string, fee bool, name string) store.Numbered {
	n := numbered(kind, fee, name)
	n.Draft.Kind = store.Collective
	n.Draft.Donations = []store.Donation{
		{ID: "d-1", Kind: store.KindMoney, ReceivedOn: "2026-01-15", AmountCents: 2200},
		{ID: "d-2", Kind: store.KindMoney, ReceivedOn: "2026-03-05", AmountCents: 120000},
		{ID: "d-3", Kind: store.KindMoney, ReceivedOn: "2026-11-30", AmountCents: 10000},
	}
	n.IssuedOn = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	n.Nonce = "00112233445566778899aabbccddeeff"
	return n
}

// mustertextR9 is every line of Prüfpunkt R9-a to R9-c the collective
// receipt prints, with the values of collective, in order.
func mustertextR9(freistellung, fee, replaces bool) []string {
	lines := []string{
		"Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)",
		"SV Grün-Weiß Chemnitz e. V. Sportweg 1 09111 Chemnitz",
		"Sammelbestätigung über Geldzuwendungen",
		"im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen",
		"Name und Anschrift des Zuwendenden",
		"Hilde Spenderin Lindenallee 7 09112 Chemnitz",
		"Gesamtbetrag der Zuwendung – in Ziffern –",
		"– in Buchstaben –",
		"Zeitraum der Sammelbestätigung",
		"1.322,00 €",
		"eintausenddreihundertzweiundzwanzig Euro",
		"01.01.2026 – 31.12.2026",
	}
	if freistellung {
		lines = append(lines, "Wir sind wegen Förderung des Sports und der Jugendhilfe nach dem Freistellungsbescheid bzw. nach der Anlage zum Körperschaftsteuerbescheid des Finanzamtes Chemnitz-Süd StNr. 214/123/45678 vom 15.03.2025 für den letzten Veranlagungszeitraum 2023 nach § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes von der Körperschaftsteuer und nach § 3 Nr. 6 des Gewerbesteuergesetzes von der Gewerbesteuer befreit.")
	} else {
		lines = append(lines, "Die Einhaltung der satzungsmäßigen Voraussetzungen nach den §§ 51, 59, 60 und 61 AO wurde vom Finanzamt Chemnitz-Süd StNr. 214/123/45678 mit Bescheid vom 15.03.2025 nach § 60a AO gesondert festgestellt. Wir fördern nach unserer Satzung des Sports und der Jugendhilfe.")
	}
	lines = append(lines, "Es wird bestätigt, dass die Zuwendung nur zur Förderung des Sports und der Jugendhilfe verwendet wird.")
	if fee {
		lines = append(lines, "Es wird bestätigt, dass es sich nicht um einen Mitgliedsbeitrag handelt, dessen Abzug nach § 10b Abs. 1 des Einkommensteuergesetzes ausgeschlossen ist.")
	}
	lines = append(lines,
		"Es wird bestätigt, dass über die in der Gesamtsumme enthaltenen Zuwendungen keine weiteren Bestätigungen, weder formelle Zuwendungsbestätigungen noch Beitragsquittungen oder ähnliches ausgestellt wurden und werden.",
		"Ob es sich um den Verzicht auf Erstattung von Aufwendungen handelt, ist der Anlage zur Sammelbestätigung zu entnehmen.",
		"Chemnitz, 10.12.2026",
		"(Ort, Datum und Unterschrift des Zuwendungsempfängers)",
		"Erika Mustermann",
		"Hinweis: Wer vorsätzlich oder grob fahrlässig eine unrichtige Zuwendungsbestätigung erstellt oder veranlasst, dass Zuwendungen nicht zu den in der Zuwendungsbestätigung angegebenen steuerbegünstigten Zwecken verwendet werden, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, § 9 Abs. 3 KStG, § 9 Nr. 5 GewStG). Diese Bestätigung wird nicht als Nachweis für die steuerliche Berücksichtigung der Zuwendung anerkannt, wenn das Datum des Freistellungsbescheides länger als 5 Jahre bzw. das Datum der Feststellung der Einhaltung der satzungsmäßigen Voraussetzungen nach § 60a Abs. 1 AO länger als 3 Jahre seit Ausstellung des Bescheides zurückliegt (§ 63 Abs. 5 AO).",
	)
	if replaces {
		lines = append(lines, "Diese Bestätigung ersetzt die Bestätigung Nr. 2026-0003 vom 20.11.2026, die hiermit ungültig ist.")
	}
	return append(lines,
		"Anlage zur Sammelbestätigung",
		"Hilde Spenderin · Nr. 2026-0007",
		"Datum der Zuwendung",
		"Art der Zuwendung (Geldzuwendung)",
		"Verzicht auf die Erstattung von Aufwendungen (ja/nein)",
		"Betrag",
		"15.01.2026 Geldzuwendung nein 22,00 €",
		"05.03.2026 Geldzuwendung nein 1.200,00 €",
		"30.11.2026 Geldzuwendung nein 100,00 €",
		"Gesamtsumme 1.322,00 €",
		"Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f",
	)
}

// golden compares full with the file name in testdata, or writes it with
// -update.
func golden(t *testing.T, name string, full []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, full, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(full, want) {
		t.Fatalf("page differs from %s (go test -update):\n%s", path, full)
	}
}

// inOrder checks that text holds every line in order.
func inOrder(t *testing.T, text string, lines []string) {
	t.Helper()
	at := 0
	for _, line := range lines {
		i := strings.Index(text[at:], line)
		if i < 0 {
			t.Fatalf("line missing or out of order: %q\nin %s", line, text[at:])
		}
		at += i + len(line)
	}
}

// TestCollectiveGolden: both variants match their golden files and print
// every line of Prüfpunkt R9-a to R9-c in order (AK 4).
func TestCollectiveGolden(t *testing.T) {
	for _, tc := range []struct {
		file                    string
		kind                    string
		fee, free, replacesNote bool
	}{
		{"collective-freistellung-fee.html", exemption.Freistellung, true, true, false},
		{"collective-feststellung60a-nofee-replaces.html", exemption.Feststellung60a, false, false, true},
	} {
		t.Run(tc.file, func(t *testing.T) {
			n := collective(tc.kind, tc.fee, "Hilde Spenderin")
			if tc.replacesNote {
				n.ReplacesNumber, n.ReplacesIssuedOn = "2026-0003", "2026-11-20"
			}
			page, err := CollectiveReceipt(n)
			if err != nil {
				t.Fatal(err)
			}
			full := append(bytes.Clone(page), Footer("2026-0007", "1a2b3c4d5e6f7a8b9c0d", Original)...)
			golden(t, tc.file, full)
			inOrder(t, visible(full), mustertextR9(tc.free, tc.fee, tc.replacesNote))
			for _, absent := range []string{"Dank", "Werbung", "<script", "Ja ☐", " ja "} {
				if strings.Contains(string(full), absent) {
					t.Errorf("page holds %q", absent)
				}
			}
			if strings.Contains(visible(full), "ersetzt die Bestätigung") != tc.replacesNote {
				t.Errorf("replacement note %v", !tc.replacesNote)
			}
		})
	}
}

// TestCollectiveRefuses: anything but a collective receipt of money by
// day with the right total.
func TestCollectiveRefuses(t *testing.T) {
	for name, change := range map[string]func(*store.Numbered){
		"single":        func(n *store.Numbered) { n.Draft.Kind = store.SingleMoney },
		"no donations":  func(n *store.Numbered) { n.Draft.Donations = nil },
		"in kind":       func(n *store.Numbered) { n.Draft.Donations[1].Kind = "IN_KIND" },
		"not by day":    func(n *store.Numbered) { n.Draft.Donations[0].ReceivedOn = "2026-12-01" },
		"two years":     func(n *store.Numbered) { n.Draft.Donations[0].ReceivedOn = "2025-12-01" },
		"total":         func(n *store.Numbered) { n.Draft.TotalCents++ },
		"no fee answer": func(n *store.Numbered) { n.Draft.Settings.FeeClause = nil },
		"bad replaced":  func(n *store.Numbered) { n.ReplacesNumber = "2026-0001" },
	} {
		n := collective(exemption.Freistellung, true, "Hilde")
		change(&n)
		if _, err := CollectiveReceipt(n); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestCollectiveEscapes: a name with markup is text, in the head and in
// the annex.
func TestCollectiveEscapes(t *testing.T) {
	page, err := CollectiveReceipt(collective(exemption.Freistellung, true, `<script>alert("x")</script>`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script") || strings.Count(string(page), "&lt;script&gt;") != 2 {
		t.Fatalf("not escaped:\n%s", page)
	}
}

// TestMoneyReceiptReplaces: the single receipt names the receipt it
// replaces at its end.
func TestMoneyReceiptReplaces(t *testing.T) {
	n := numbered(exemption.Freistellung, true, "Hilde")
	n.ReplacesNumber, n.ReplacesIssuedOn = "2026-0001", "2026-03-01"
	page, err := MoneyReceipt(n)
	if err != nil || !strings.Contains(visible(page), "Diese Bestätigung ersetzt die Bestätigung Nr. 2026-0001 vom 01.03.2026, die hiermit ungültig ist.") {
		t.Fatalf("%v\n%s", err, page)
	}
}

// TestNonce: a nonce is in the head, invisible; without one the page is
// as in S2a.
func TestNonce(t *testing.T) {
	n := numbered(exemption.Freistellung, true, "Hilde")
	plain, _ := MoneyReceipt(n)
	n.Nonce = "00112233445566778899aabbccddeeff"
	with, err := MoneyReceipt(n)
	if err != nil || !bytes.Contains(with, []byte(`<meta name="vos-nonce" content="00112233445566778899aabbccddeeff">`)) ||
		visible(with) != visible(plain) || bytes.Contains(plain, []byte("vos-nonce")) {
		t.Fatalf("%v\n%s", err, with)
	}
}

// proofPage is a simplified proof of 300,00 € received on 05.03.2026.
func proofDraft(kind string) store.ProofPage {
	n := numbered(kind, true, "Hilde Spenderin")
	n.Draft.Donations[0].AmountCents, n.Draft.TotalCents = 30000, 30000
	return store.ProofPage{Draft: n.Draft, Name: "Hilde Spenderin", IssuedOn: n.IssuedOn, Nonce: "ffeeddccbbaa99887766554433221100"}
}

// TestSimpleProofGolden: the proof matches its golden file and prints
// the lines of Prüfpunkt R9-d in order, no address of the donor (AK 10).
func TestSimpleProofGolden(t *testing.T) {
	page, err := SimpleProof(proofDraft(exemption.Freistellung))
	if err != nil {
		t.Fatal(err)
	}
	full := append(bytes.Clone(page), Footer("", "9f8e7d6c5b4a39281706", Original)...)
	golden(t, "simple-proof.html", full)
	inOrder(t, visible(full), []string{
		"Beleg zum vereinfachten Zuwendungsnachweis (§ 50 Abs. 4 Satz 1 Nr. 2 Buchstabe b EStDV)",
		"SV Grün-Weiß Chemnitz e. V. Sportweg 1 09111 Chemnitz",
		"Zuwendender", "Betrag der Zuwendung", "Tag der Zuwendung",
		"Hilde Spenderin", "300,00 €", "05.03.2026",
		"Wir sind wegen Förderung des Sports und der Jugendhilfe nach dem Freistellungsbescheid bzw. nach der Anlage zum Körperschaftsteuerbescheid des Finanzamtes Chemnitz-Süd StNr. 214/123/45678 vom 15.03.2025 für den letzten Veranlagungszeitraum 2023 nach § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes von der Körperschaftsteuer und nach § 3 Nr. 6 des Gewerbesteuergesetzes von der Gewerbesteuer befreit.",
		"Die Zuwendung wird nur zur Förderung des Sports und der Jugendhilfe verwendet.",
		"Es handelt sich um eine Spende.",
		"Gilt nur zusammen mit Ihrem Kontoauszug oder der Buchungsbestätigung Ihres Kreditinstituts.",
		"Prüfwert 9f8e7d6c5b4a",
	})
	if strings.Contains(string(full), "Lindenallee") || strings.Contains(string(full), "Nr. 2026") {
		t.Fatal("proof names an address or a number")
	}
	other, err := SimpleProof(proofDraft(exemption.Feststellung60a))
	if err != nil || !strings.Contains(visible(other), "nach § 60a AO gesondert festgestellt") {
		t.Fatalf("§ 60a: %v", err)
	}
	bad := proofDraft(exemption.Freistellung)
	bad.Draft.Donations = append(bad.Draft.Donations, bad.Draft.Donations[0])
	if _, err := SimpleProof(bad); err == nil {
		t.Fatal("two donations")
	}
}

// TestSheets: several stored pages on one, each from its body with its
// footer line, page breaks by the second style.
func TestSheets(t *testing.T) {
	a, _ := MoneyReceipt(numbered(exemption.Freistellung, true, "Hilde"))
	b, _ := CollectiveReceipt(collective(exemption.Freistellung, true, "Otto"))
	page, err := Sheets([]Sheet{{Page: a, Footer: FooterLine("2026-0001", "ab", Original)}, {Page: b, Footer: FooterLine("2026-0002", "cd", Duplicate)}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(page)
	if strings.Count(text, `<div class="sheet">`) != 2 || strings.Count(text, "<!doctype html>") != 1 || strings.Count(text, "<style>") != 2 ||
		!strings.Contains(text, "Nr. 2026-0001 · Prüfwert ab") || !strings.Contains(text, "Zweitschrift · Nr. 2026-0002 · Prüfwert cd") {
		t.Fatalf("%s", text)
	}
	body := string(a[bytes.Index(a, bodyStart)+len(bodyStart):])
	if !strings.Contains(text, body) {
		t.Fatal("stored page not copied as it is")
	}
	if _, err := Sheets([]Sheet{{Page: []byte("<p>x</p>")}}); err == nil {
		t.Fatal("page without body")
	}
}

// TestNumbersPage: the list for the audit of the books names numbers,
// gaps and the chain, nothing of donors.
func TestNumbersPage(t *testing.T) {
	ptrs := func(s string) *string { return &s }
	list := store.NumberList{Year: 2026, Chain: store.ChainResult{State: store.ChainBroken, BrokenAt: "2026-0009", CopiesChecked: true},
		Rows: []store.NumberRow{
			{Receipt: &store.NumberReceipt{Number: "2026-0001", IssuedOn: "2026-03-10", Kind: store.SingleMoney, State: store.ReceiptRevoked, TotalCents: 1000, ReplacedBy: ptrs("2026-0005")}},
			{Gap: &store.NumberGap{From: "2026-0002", To: "2026-0004", Explained: true, Next: ptrs("2026-0005"), SetAt: ptrs("2026-03-11T23:30:00.000000Z")}},
			{Receipt: &store.NumberReceipt{Number: "2026-0005", IssuedOn: "2026-03-12", Kind: store.Collective, State: store.ReceiptIssued, TotalCents: 2500, Replaces: ptrs("2026-0001")}},
			{Gap: &store.NumberGap{From: "2026-0006", To: "2026-0006"}},
		}}
	page, err := Numbers(list, time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, visible(page), []string{"Nummernliste der Zuwendungsbestätigungen 2026", "Stand: 20.03.2026", "Kette unterbrochen bei Nr. 2026-0009",
		"2026-0001 10.03.2026 Einzelbestätigung (Geld) widerrufen 10,00 € 2026-0005",
		"2026-0002 – 2026-0004 Lücke nach Wiederherstellung (nächste Nummer ab 2026-0005, gesetzt am 12.03.2026)",
		"2026-0005 12.03.2026 Sammelbestätigung (Geld) ausgestellt 25,00 € 2026-0001",
		"2026-0006 – 2026-0006 Lücke ohne Erklärung"})
	empty, err := Numbers(store.NumberList{Year: 2025, Chain: store.ChainResult{State: store.ChainComplete}}, time.Now())
	if err != nil || !strings.Contains(visible(empty), "Kette vollständig · Doppel nicht verglichen") || !strings.Contains(visible(empty), "Keine Bestätigungen") {
		t.Fatalf("%v %s", err, empty)
	}
}

// TestFooterWithoutNumber: the footer of a simplified proof.
func TestFooterWithoutNumber(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	if got := string(FooterLine("", sum, Original)); got != "<footer><p>Prüfwert abababababab</p></footer>\n" {
		t.Errorf("%q", got)
	}
	if got := string(FooterLine("", sum, Duplicate)); got != "<footer><p>Zweitschrift · Prüfwert abababababab</p></footer>\n" {
		t.Errorf("%q", got)
	}
}
