package sepa

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

const (
	creditorID = "DE98ZZZ09999999999"
	otherCred  = "DE79ZZZ00000000001"
	clubIBAN   = "DE02120300000000202051"
	debtorIBAN = "DE89370400440532013000"
	otherIBAN  = "AT611904300234573201"
)

var idKey = []byte("0123456789abcdef0123456789abcdef")

func baseFile(txs ...Transaction) File {
	return File{
		MsgID:          MsgID(idKey, "2027-03-02", []string{"c2", "c1"}),
		CreatedAt:      "2027-02-26T09:30:00.000Z",
		CollectionDate: "2027-03-02",
		Creditor:       Creditor{Name: "TSV Musterstadt e. V.", CreditorID: creditorID, IBAN: clubIBAN},
		Transactions:   txs,
	}
}

func tx(mandate string, cents int64, years ...string) Transaction {
	return Transaction{
		EndToEndID: EndToEndID(idKey, "collection-1", mandate), AmountCents: cents, MandateID: mandate, SignedOn: "2026-01-15",
		DebtorName: "Hildegard Kontoinhaberin", DebtorIBAN: debtorIBAN, Purpose: Purpose(years, mandate),
	}
}

// goldenCases are the files in testdata; scripts/xsdcheck-pain008 checks
// each against the XSD.
func goldenCases() map[string]File {
	smnda := tx("VFL-3", 4800, "2027")
	smnda.AmendSMNDA = true
	creditor := tx("VFL-4", 12000, "2027")
	creditor.OldCreditorID = otherCred
	both := tx("VFL-5", 6000, "2027")
	both.AmendSMNDA, both.OldCreditorID, both.DebtorIBAN = true, otherCred, otherIBAN
	aba := tx("VFL-6", 12000, "2027")
	aba.OldCreditorID = creditorID
	umlauts := tx("VFL-7", 9900, "2027")
	umlauts.DebtorName = "Jürgen Müller & Söhne, Größe Straße 1"
	long := tx("VFL-8", 100, "2026", "2027")
	long.DebtorName = strings.Repeat("Ä", 40)
	clubUmlauts := baseFile(umlauts)
	clubUmlauts.Creditor.Name = "Turnverein Groß-Gerau & Umgebung e. V."
	return map[string]File{
		"one":             baseFile(tx("VFL-1", 12000, "2027")),
		"two_children":    baseFile(tx("VFL-2", 24000, "2027")),
		"smnda":           baseFile(smnda),
		"creditor_change": baseFile(creditor, both),
		"creditor_aba":    baseFile(aba),
		"umlauts":         clubUmlauts,
		"long_name":       baseFile(long),
		"min_amount":      baseFile(tx("VFL-9", 1, "2027")),
		"max_total":       baseFile(tx("VFL-10", MaxAmountCents-1, "2027"), tx("VFL-11", 1, "2027")),
		"several":         baseFile(tx("VFL-1", 12000, "2027"), smnda, creditor, tx("VFL-12", 2550, "2027", "2026")),
	}
}

func TestGolden(t *testing.T) {
	for name, f := range goldenCases() {
		t.Run(name, func(t *testing.T) {
			got, err := Build(f)
			if err != nil {
				t.Fatal(err)
			}
			again, err := Build(f)
			if err != nil || !bytes.Equal(got, again) {
				t.Fatalf("second build differs: %v", err)
			}
			path := filepath.Join("testdata", name+".xml")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("differs from %s (go test -run TestGolden -update):\n%s", path, got)
			}
			checkFile(t, got, f)
		})
	}
}

// maxLen is the length of each text element of the file.
var maxLen = map[string]int{
	"MsgId": 35, "PmtInfId": 35, "EndToEndId": 35, "MndtId": 35, "Id": 35, "Nm": MaxNameLen, "Ustrd": MaxPurposeLen,
	"IBAN": 34, "Prtry": 35, "Cd": 4, "SeqTp": 4, "PmtMtd": 2, "ChrgBr": 4, "AmdmntInd": 5,
	"CreDtTm": 24, "ReqdColltnDt": 10, "DtOfSgntr": 10, "NbOfTxs": 15, "CtrlSum": 19, "InstdAmt": 19,
}

// checkFile checks every text node for the character set of SEPA and its
// length, and NbOfTxs and CtrlSum against the transactions of f.
func checkFile(t *testing.T, raw []byte, f File) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	var text strings.Builder
	var nbOfTxs, ctrlSum []string
	var amounts int64
	txCount := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			if tk.Name.Space != Namespace {
				t.Errorf("%s in namespace %q", tk.Name.Local, tk.Name.Space)
			}
			stack = append(stack, tk.Name.Local)
			text.Reset()
			if tk.Name.Local == "DrctDbtTxInf" {
				txCount++
			}
		case xml.CharData:
			text.Write(tk)
		case xml.EndElement:
			name := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			v := strings.TrimSpace(text.String())
			text.Reset()
			if v == "" {
				continue
			}
			limit, ok := maxLen[name]
			if !ok {
				t.Errorf("text in unexpected element %s", name)
			}
			if len(v) > limit {
				t.Errorf("%s: %d characters, at most %d", name, len(v), limit)
			}
			for _, r := range v {
				if !IsBasicLatin(r) {
					t.Errorf("%s: %q outside the character set", name, r)
				}
			}
			switch name {
			case "NbOfTxs":
				nbOfTxs = append(nbOfTxs, v)
			case "CtrlSum":
				ctrlSum = append(ctrlSum, v)
			case "InstdAmt":
				amounts += cents(t, v)
			}
		}
	}
	var want int64
	for _, tr := range f.Transactions {
		want += tr.AmountCents
	}
	n := strconv.Itoa(len(f.Transactions))
	if txCount != len(f.Transactions) || fmt.Sprint(nbOfTxs) != fmt.Sprint([]string{n, n}) {
		t.Errorf("NbOfTxs %v, transactions %d, want %s", nbOfTxs, txCount, n)
	}
	if fmt.Sprint(ctrlSum) != fmt.Sprint([]string{Amount(want), Amount(want)}) || amounts != want {
		t.Errorf("CtrlSum %v, amounts %d, want %d", ctrlSum, amounts, want)
	}
}

func cents(t *testing.T, s string) int64 {
	t.Helper()
	euros, frac, ok := strings.Cut(s, ".")
	e, err1 := strconv.ParseInt(euros, 10, 64)
	c, err2 := strconv.ParseInt(frac, 10, 64)
	if !ok || len(frac) != 2 || err1 != nil || err2 != nil {
		t.Fatalf("amount %q", s)
	}
	return e*100 + c
}

func TestBuildContent(t *testing.T) {
	cases := goldenCases()
	for _, tc := range []struct {
		name          string
		want, without []string
	}{
		{"one", []string{"<SeqTp>RCUR</SeqTp>", "<Cd>CORE</Cd>", "<ChrgBr>SLEV</ChrgBr>", "<Id>NOTPROVIDED</Id>", "<AmdmntInd>false</AmdmntInd>",
			"<Ustrd>Mitgliedsbeitrag 2027 VFL-1</Ustrd>", `<InstdAmt Ccy="EUR">120.00</InstdAmt>`, "<CreDtTm>2027-02-26T09:30:00.000Z</CreDtTm>",
			`<Document xmlns="` + Namespace + `">`}, []string{"AmdmntInfDtls"}},
		{"smnda", []string{"<AmdmntInd>true</AmdmntInd>", "<OrgnlDbtrAcct>", "<Id>SMNDA</Id>"}, []string{"OrgnlCdtrSchmeId"}},
		{"creditor_change", []string{"<OrgnlCdtrSchmeId>", "<Id>" + otherCred + "</Id>"}, nil},
		{"creditor_aba", []string{"<AmdmntInd>false</AmdmntInd>"}, []string{"OrgnlCdtrSchmeId", "AmdmntInfDtls"}},
		{"umlauts", []string{"<Nm>Juergen Mueller + Soehne, Groesse Strasse 1</Nm>", "<Nm>Turnverein Gross-Gerau + Umgebung e. V.</Nm>"}, []string{"&amp;"}},
		{"long_name", []string{"<Nm>" + strings.Repeat("Ae", 35) + "</Nm>", "Mitgliedsbeitrag 2026/2027 VFL-8"}, nil},
		{"min_amount", []string{`<InstdAmt Ccy="EUR">0.01</InstdAmt>`, "<CtrlSum>0.01</CtrlSum>"}, nil},
		{"max_total", []string{"<CtrlSum>999999999.99</CtrlSum>", "<NbOfTxs>2</NbOfTxs>"}, nil},
	} {
		raw, err := Build(cases[tc.name])
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range tc.want {
			if !bytes.Contains(raw, []byte(w)) {
				t.Errorf("%s lacks %s", tc.name, w)
			}
		}
		for _, w := range tc.without {
			if bytes.Contains(raw, []byte(w)) {
				t.Errorf("%s has %s", tc.name, w)
			}
		}
	}
}

func TestBuildInvalid(t *testing.T) {
	over := baseFile(tx("VFL-1", MaxAmountCents, "2027"), tx("VFL-2", 1, "2027"))
	many := baseFile()
	for i := range MaxTransactions + 1 {
		many.Transactions = append(many.Transactions, tx(fmt.Sprintf("VFL-%d", i), 1, "2027"))
	}
	mutate := func(f func(*File)) File {
		out := baseFile(tx("VFL-1", 100, "2027"))
		f(&out)
		return out
	}
	for name, f := range map[string]File{
		"no transactions":   baseFile(),
		"too many":          many,
		"total overflow":    over,
		"zero":              baseFile(tx("VFL-1", 0, "2027")),
		"amount too big":    baseFile(tx("VFL-1", MaxAmountCents+1, "2027")),
		"msg id":            mutate(func(f *File) { f.MsgID = strings.Repeat("a", 36) }),
		"date":              mutate(func(f *File) { f.CollectionDate = "2027-02-30" }),
		"created":           mutate(func(f *File) { f.CreatedAt = "gestern" }),
		"creditor id":       mutate(func(f *File) { f.Creditor.CreditorID = "de98zzz09999999999" }),
		"creditor iban":     mutate(func(f *File) { f.Creditor.IBAN = "DE89 3704" }),
		"creditor name":     mutate(func(f *File) { f.Creditor.Name = "  " }),
		"debtor iban":       mutate(func(f *File) { f.Transactions[0].DebtorIBAN = "" }),
		"debtor name":       mutate(func(f *File) { f.Transactions[0].DebtorName = "" }),
		"mandate id":        mutate(func(f *File) { f.Transactions[0].MandateID = "VFL<1>" }),
		"end to end":        mutate(func(f *File) { f.Transactions[0].EndToEndID = "" }),
		"signed":            mutate(func(f *File) { f.Transactions[0].SignedOn = "15.01.2026" }),
		"old creditor id":   mutate(func(f *File) { f.Transactions[0].OldCreditorID = "x" }),
		"xml in mandate id": mutate(func(f *File) { f.Transactions[0].MandateID = "</MndtId>" }),
	} {
		if _, err := Build(f); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The error names the field, never the value.
	_, err := Build(mutate(func(f *File) { f.Transactions[0].DebtorIBAN = "DE89 SECRET" }))
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("error %v", err)
	}
}

func TestText(t *testing.T) {
	for _, tc := range []struct {
		in   string
		max  int
		want string
	}{
		{"Jürgen Müller", 70, "Juergen Mueller"},
		{"Ärger Öl Übel ß ẞ", 70, "Aerger Oel Uebel ss SS"},
		{"Müller & Söhne", 70, "Mueller + Soehne"},
		{"Élise Françoise Øster", 70, "Elise Francoise Oster"},
		{"Zoë <b>\"x\"</b> €5 _ # @ ; ! *", 70, "Zoe .b..x../b. .5 . . . . . ."},
		{"a?b:c(d).e,f'g+h/i-j", 70, "a?b:c(d).e,f'g+h/i-j"},
		{"  zwei   Leer\tzeichen\n ", 70, "zwei Leer zeichen"},
		{"日本", 70, ".."},
		{strings.Repeat("ä", 10), 5, "aeaea"},
		{"abc def", 4, "abc"},
		{"", 70, ""},
	} {
		if got := Text(tc.in, tc.max); got != tc.want {
			t.Errorf("Text(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
}

func TestIDs(t *testing.T) {
	a := MsgID(idKey, "2027-03-02", []string{"c2", "c1"})
	if len(a) != MaxIDLen || strings.Trim(a, "0123456789abcdef") != "" {
		t.Fatalf("msg id %q", a)
	}
	for name, other := range map[string]string{
		"other date":    MsgID(idKey, "2027-03-03", []string{"c1", "c2"}),
		"other charges": MsgID(idKey, "2027-03-02", []string{"c1", "c3"}),
		"other key":     MsgID([]byte("another key"), "2027-03-02", []string{"c1", "c2"}),
		"boundary":      MsgID(idKey, "2027-03-02", []string{"c1c2"}),
		"end to end":    EndToEndID(idKey, "2027-03-02", "c1\x00c2"),
	} {
		if other == a {
			t.Errorf("%s gives the same ID", name)
		}
	}
	if MsgID(idKey, "2027-03-02", []string{"c1", "c2"}) != a {
		t.Error("the order of the charges changes the ID")
	}
	e := EndToEndID(idKey, "run", "mandate")
	if e != EndToEndID(idKey, "run", "mandate") || e == EndToEndID(idKey, "run2", "mandate") || len(e) != MaxIDLen {
		t.Errorf("end to end %q", e)
	}
}

func TestPurpose(t *testing.T) {
	if got := Purpose([]string{"2027", "2026", "2027"}, "VFL-42"); got != "Mitgliedsbeitrag 2026/2027 VFL-42" {
		t.Errorf("purpose %q", got)
	}
}
