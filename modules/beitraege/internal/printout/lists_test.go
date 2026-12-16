package printout

import (
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func TestCSVText(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"=HYPERLINK(\"x\")", "'=HYPERLINK(\"x\")"},
		{"+1", "'+1"},
		{"-1", "'-1"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"\tx", "'\tx"},
		{"\rx", "'\rx"},
		{"  =1", "'  =1"},
		{"Hilde", "Hilde"},
		{"VFL-1", "VFL-1"},
		{"", ""},
	} {
		if got := csvText(tc.in); got != tc.want {
			t.Errorf("csvText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCSVAmount(t *testing.T) {
	for _, tc := range []struct {
		cents   int64
		decimal byte
		want    string
	}{
		{0, ',', "0,00"}, {5, '.', "0.05"}, {123456789, ',', "1234567,89"}, {-1550, '.', "-15.50"},
	} {
		if got := csvAmount(tc.cents, tc.decimal); got != tc.want {
			t.Errorf("csvAmount(%d) = %q, want %q", tc.cents, got, tc.want)
		}
	}
}

// TestPrenoticeListEmpty: without mandates the page says so, the CSV has
// its head only.
func TestPrenoticeListEmpty(t *testing.T) {
	l := store.PrenoticeListing{CreditorName: "TSV", CreditorID: "DE98ZZZ09999999999", CollectionDate: "2027-03-03",
		Today: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)}
	page, err := PrenoticeList("de", l)
	if err != nil || !strings.Contains(string(page), "Keine Lastschriften") || !strings.Contains(string(page), "0,00 €") {
		t.Fatalf("page %v\n%s", err, page)
	}
	file, err := PrenoticeCSV("en", l)
	if err != nil || string(file) != "\uFEFFMandate reference,Account holder,IBAN,Amount,Collection date,Creditor,Creditor identifier\r\n" {
		t.Fatalf("csv %v %q", err, file)
	}
}

func TestAuditCSV(t *testing.T) {
	sub, id, ref, created, other := "sub-kasse", "m-1", "VFL-1", "CREATED", "NEW"
	r := store.AuditReport{Entries: []store.AuditReportEntry{
		{At: "2027-03-01T10:00:00.000Z", Sub: &sub, Action: store.AuditMandateChanged, MandateID: &id, MandateReference: &ref, Detail: &created},
		{At: "2027-03-01T11:00:00.000Z", Action: store.AuditCreditorChanged, Detail: &other},
	}}
	file, err := AuditCSV("de", r)
	want := "\uFEFFZeitpunkt (UTC);Zugang;Was;Mandat-ID;Mandatsreferenz;Änderung\r\n" +
		"2027-03-01T10:00:00.000Z;sub-kasse;Mandat;m-1;VFL-1;angelegt\r\n" +
		"2027-03-01T11:00:00.000Z;;Gläubigerdaten;;;NEW\r\n"
	if err != nil || string(file) != want {
		t.Fatalf("csv %v\n%q\nwant %q", err, file, want)
	}
	if FileName("de", "audit", "2027-03-01") != "kassenpruefung-2027-03-01.csv" || FileName("en", "prenotice", "2027-03-01") != "prenotice-2027-03-01.csv" {
		t.Fatal("file names")
	}
}
