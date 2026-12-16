package printout

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"flag"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func ptr[T any](v T) *T { return &v }

// numbered is a receipt of 1 322,00 € received on 05.03.2026, issued on
// 10.03.2026, on the notice kind.
func numbered(kind string, fee bool, name string) store.Numbered {
	e := store.Exemption{ID: "e-1", Kind: kind, Office: "Chemnitz-Süd", IssuedOn: "2025-03-15", Purposes: []string{"des Sports", "der Jugendhilfe"}}
	if kind != exemption.Feststellung60a {
		e.PeriodTo = ptr(2023)
	}
	return store.Numbered{
		Draft: store.ReceiptDraft{
			Kind:      store.SingleMoney,
			Donations: []store.Donation{{ID: "d-1", ReceivedOn: "2026-03-05", AmountCents: 132200}},
			Exemption: e,
			Settings: store.Settings{ClubName: ptr("SV Grün-Weiß Chemnitz e. V."), ClubAddress: &store.ClubAddress{Street: "Sportweg 1", Postcode: "09111",
				City: "Chemnitz"}, TaxOffice: ptr("Finanzamt Chemnitz-Süd"), TaxNumber: ptr("214/123/45678"), SignerName: ptr("Erika Mustermann"),
				FeeClause: ptr(fee)},
			TotalCents: 132200,
		},
		Number:    "2026-0007",
		IssuedOn:  time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC),
		Recipient: store.Recipient{Name: name, Address: store.Address{Street: "Lindenallee 7", Postcode: "09112", City: "Chemnitz"}},
	}
}

var tags = regexp.MustCompile(`(?s)<style>.*?</style>|<[^>]*>`)

// visible is the text of a page as a reader sees it: no tags, entities
// decoded, white space as one space.
func visible(page []byte) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(string(page), " "))), " ")
}

// mustertext is every line of the official form the page prints, with
// the values of numbered, in order (docs/datenschutz/spenden.md,
// Prüfpunkte R8/R14).
func mustertext(freistellung, fee bool) []string {
	lines := []string{
		"Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)",
		"SV Grün-Weiß Chemnitz e. V. Sportweg 1 09111 Chemnitz",
		"Bestätigung über Geldzuwendungen",
		"im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen",
		"Name und Anschrift des Zuwendenden",
		"Lindenallee 7 09112 Chemnitz",
		"Betrag der Zuwendung – in Ziffern –",
		"– in Buchstaben –",
		"Tag der Zuwendung",
		"1.322,00 €",
		"eintausenddreihundertzweiundzwanzig Euro",
		"05.03.2026",
		"Es handelt sich um den Verzicht auf Erstattung von Aufwendungen Ja ☐ Nein ☒",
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
	return append(lines,
		"Chemnitz, 10.03.2026",
		"(Ort, Datum und Unterschrift des Zuwendungsempfängers)",
		"Erika Mustermann",
		"Hinweis: Wer vorsätzlich oder grob fahrlässig eine unrichtige Zuwendungsbestätigung erstellt oder veranlasst, dass Zuwendungen nicht zu den in der Zuwendungsbestätigung angegebenen steuerbegünstigten Zwecken verwendet werden, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, § 9 Abs. 3 KStG, § 9 Nr. 5 GewStG). Diese Bestätigung wird nicht als Nachweis für die steuerliche Berücksichtigung der Zuwendung anerkannt, wenn das Datum des Freistellungsbescheides länger als 5 Jahre bzw. das Datum der Feststellung der Einhaltung der satzungsmäßigen Voraussetzungen nach § 60a Abs. 1 AO länger als 3 Jahre seit Ausstellung des Bescheides zurückliegt (§ 63 Abs. 5 AO).",
		"Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f",
	)
}

// TestMoneyReceiptGolden: the two variants of the page match their
// golden files, print every line of the form in order and nothing of the
// other variant, thanks or advertising (AK 8).
func TestMoneyReceiptGolden(t *testing.T) {
	for _, tc := range []struct {
		file         string
		kind         string
		fee          bool
		freistellung bool
	}{
		{"freistellung-fee.html", exemption.Freistellung, true, true},
		{"feststellung60a-nofee.html", exemption.Feststellung60a, false, false},
	} {
		t.Run(tc.file, func(t *testing.T) {
			page, err := MoneyReceipt(numbered(tc.kind, tc.fee, "Hilde Spenderin"))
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
				t.Fatalf("page differs from %s (go test -run TestMoneyReceiptGolden -update):\n%s", golden, full)
			}
			text := visible(full)
			at := 0
			for _, line := range mustertext(tc.freistellung, tc.fee) {
				i := strings.Index(text[at:], line)
				if i < 0 {
					t.Fatalf("line missing or out of order: %q\nin %s", line, text[at:])
				}
				at += i + len(line)
			}
			for _, absent := range []string{"Dank", "danke", "Werbung", "<script", "Ja ☒", "Nein ☐"} {
				if strings.Contains(string(full), absent) {
					t.Errorf("page holds %q", absent)
				}
			}
			other := "nach § 60a AO gesondert festgestellt"
			if !tc.freistellung {
				other = "von der Gewerbesteuer befreit"
			}
			if strings.Contains(text, other) {
				t.Errorf("page holds the other notice: %q", other)
			}
			if strings.Contains(text, "Mitgliedsbeitrag") != tc.fee {
				t.Errorf("fee clause %v", !tc.fee)
			}
		})
	}
}

// TestMemberCopyGolden: the copy of a member is the stored page unchanged
// with the footer of a copy: never "Zweitschrift", no line of a preview
// (S5-i AK 5).
func TestMemberCopyGolden(t *testing.T) {
	page, err := MoneyReceipt(numbered(exemption.Freistellung, true, "Hilde Spenderin"))
	if err != nil {
		t.Fatal(err)
	}
	full := append(bytes.Clone(page), Footer("2026-0007", "1a2b3c4d5e6f7a8b9c0d", MemberCopy)...)
	golden := filepath.Join("testdata", "member-copy.html")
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
		t.Fatalf("page differs from %s (go test -run TestMemberCopyGolden -update):\n%s", golden, full)
	}
	if !bytes.HasPrefix(full, page) {
		t.Fatal("the page before the footer changed")
	}
	text := visible(full)
	if !strings.HasSuffix(text, "Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f") {
		t.Fatalf("footer: %s", text)
	}
	for _, absent := range []string{"Zweitschrift", "Vorschau"} {
		if strings.Contains(text, absent) {
			t.Errorf("copy holds %q", absent)
		}
	}
}

// TestMoneyReceiptEscapes: a value with markup is text on the page.
func TestMoneyReceiptEscapes(t *testing.T) {
	page, err := MoneyReceipt(numbered(exemption.Freistellung, true, `<script>alert("x")</script>`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "<script") || !strings.Contains(string(page), "&lt;script&gt;") {
		t.Fatalf("not escaped:\n%s", page)
	}
}

func TestMoneyReceiptRefuses(t *testing.T) {
	for name, change := range map[string]func(*store.Numbered){
		"collective":      func(n *store.Numbered) { n.Draft.Kind = store.Collective },
		"two donations":   func(n *store.Numbered) { n.Draft.Donations = append(n.Draft.Donations, n.Draft.Donations[0]) },
		"replaced no day": func(n *store.Numbered) { n.ReplacesNumber = "2026-0001" },
		"no tax number":   func(n *store.Numbered) { n.Draft.Settings.TaxNumber = nil },
		"no fee answer":   func(n *store.Numbered) { n.Draft.Settings.FeeClause = nil },
		"no period":       func(n *store.Numbered) { n.Draft.Exemption.PeriodTo = nil },
		"no amount":       func(n *store.Numbered) { n.Draft.TotalCents = 0 },
		"bad day":         func(n *store.Numbered) { n.Draft.Donations[0].ReceivedOn = "05.03.2026" },
		"bad notice day":  func(n *store.Numbered) { n.Draft.Exemption.IssuedOn = "" },
	} {
		n := numbered(exemption.Freistellung, true, "Hilde")
		change(&n)
		if _, err := MoneyReceipt(n); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestMoneyReceiptCountry: an address abroad names its country, one in
// Germany does not; without signer the line is left out.
func TestMoneyReceiptCountry(t *testing.T) {
	n := numbered(exemption.Freistellung, true, "Hilde")
	n.Recipient.Address.Country = ptr("AT")
	n.Draft.Settings.SignerName = nil
	page, err := MoneyReceipt(n)
	if err != nil || !strings.Contains(visible(page), "09112 Chemnitz AT") || strings.Contains(string(page), "Mustermann") {
		t.Fatalf("%v\n%s", err, page)
	}
	n.Recipient.Address.Country = ptr("DE")
	if page, err := MoneyReceipt(n); err != nil || strings.Contains(visible(page), "Chemnitz DE") {
		t.Fatalf("%v\n%s", err, page)
	}
}

func TestFooter(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		kind FooterKind
		want string
	}{
		{Original, "<footer><p>Nr. 2026-0007 · Prüfwert abababababab</p></footer>\n</body>\n</html>\n"},
		{Duplicate, "<footer><p>Zweitschrift · Nr. 2026-0007 · Prüfwert abababababab</p></footer>\n</body>\n</html>\n"},
		{Preview, "<footer><p>Vorschau – keine Zuwendungsbestätigung</p></footer>\n</body>\n</html>\n"},
		{MemberCopy, "<footer><p>Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. 2026-0007 · Prüfwert abababababab</p></footer>\n</body>\n</html>\n"},
	} {
		if got := string(Footer("2026-0007", sum, tc.kind)); got != tc.want {
			t.Errorf("%d: %q", tc.kind, got)
		}
	}
	if got := string(Footer("<b>", "<", Original)); !strings.Contains(got, "&lt;b&gt;") {
		t.Errorf("not escaped: %s", got)
	}
}

func TestMoney(t *testing.T) {
	for cents, want := range map[int64]string{1: "0,01 €", 100: "1,00 €", 132200: "1.322,00 €", 999999999: "9.999.999,99 €", 100000: "1.000,00 €"} {
		if got := Money(cents); got != want {
			t.Errorf("Money(%d) = %q, want %q", cents, got, want)
		}
	}
}

// TestCSP: the policy allows exactly the inline style of the page.
func TestCSP(t *testing.T) {
	page, err := MoneyReceipt(numbered(exemption.Freistellung, true, "Hilde"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllSubmatch(page, -1)
	if len(m) != 1 {
		t.Fatalf("%d styles", len(m))
	}
	sum := sha256.Sum256(m[0][1])
	if !strings.HasPrefix(CSP, "default-src 'none'; style-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"' ") {
		t.Fatalf("CSP %s", CSP)
	}
	if bytes.Contains(page, []byte("<script")) || bytes.Contains(page, []byte("<form")) || bytes.Contains(page, []byte(" style=")) {
		t.Fatal("script, form or style attribute")
	}
}
