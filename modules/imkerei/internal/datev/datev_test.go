package datev

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func ptr[T any](v T) *T { return &v }

func line(itemPrice int64, qty float64, rate int) store.SaleLine {
	return store.SaleLine{Description: "Honig", Unit: "pcs", Quantity: qty, UnitPriceCents: itemPrice, VatRateBp: rate}
}

// fixture is the fixed set of the golden test: cash 7 %, card 19 %,
// transfer with 7 and 19 %, the reversal of the cash sale and a gift.
func fixture(t *testing.T) []store.Sale {
	loc := berlin(t)
	at := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, loc).UTC() }
	sale := func(seq int, date time.Time, payment string, lines ...store.SaleLine) store.Sale {
		// A buyer that must never reach the file.
		return store.Sale{ID: "s" + string(rune('0'+seq)), ReceiptYear: 2026, ReceiptSeq: seq, Date: date, Channel: "MARKET",
			Payment: payment, Buyer: &store.Buyer{Name: "Erika Mustermann"}, Lines: lines}
	}
	reversal := sale(5, at(3, 20, 9), "CASH", line(650, -2, 700))
	reversal.ReversesSaleID, reversal.ReversesReceipt = ptr("s1"), ptr("B2026-00001")
	// Newest first, as the store gives them; a sale just after midnight
	// local time is still dated the 1st of March, though it is February
	// in UTC.
	return []store.Sale{
		reversal,
		sale(4, at(3, 10, 12), "NONE", line(650, 1, 700)),
		sale(3, at(3, 5, 10), "TRANSFER", line(650, 3, 700), line(1250, 1, 1900)),
		sale(2, at(3, 2, 15), "CARD", line(1250, 2, 1900)),
		sale(1, time.Date(2026, 3, 1, 0, 30, 0, 0, loc).UTC(), "CASH", line(650, 2, 700)),
	}
}

func header(t *testing.T) Header {
	loc := berlin(t)
	return Header{
		Created:         time.Date(2026, 11, 19, 14, 5, 6, 789_000_000, loc),
		FiscalYearStart: time.Date(2026, 1, 1, 0, 0, 0, 0, loc),
		From:            time.Date(2026, 3, 1, 0, 0, 0, 0, loc),
		To:              time.Date(2026, 3, 31, 0, 0, 0, 0, loc),
		Chart:           "03",
	}
}

func render(t *testing.T, h Header, sales []store.Sale, acc store.DatevAccounts) ([]byte, int) {
	t.Helper()
	bookings, skipped, err := Bookings(sales, acc, berlin(t))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(&buf, h, bookings); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), skipped
}

// fields splits a line of the file; no value of the tests holds a ";".
func fields(l string) []string { return strings.Split(l, ";") }

func TestGolden(t *testing.T) {
	got, skipped := render(t, header(t), fixture(t), store.DatevDefaults(store.ChartSKR03))
	golden := filepath.Join("testdata", "EXTF_Buchungsstapel_skr03.csv")
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("file differs from %s:\n%s", golden, got)
	}
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1 (the gift)", skipped)
	}
	if !bytes.HasPrefix(got, []byte(`"EXTF";700;21;"Buchungsstapel";13;`)) {
		t.Errorf("header starts %q", got[:40])
	}
	if !bytes.HasSuffix(got, []byte("\r\n")) || bytes.Contains(bytes.ReplaceAll(got, []byte("\r\n"), nil), []byte("\n")) {
		t.Error("lines must end in CRLF only")
	}
	lines := strings.Split(strings.TrimSuffix(string(got), "\r\n"), "\r\n")
	if n := len(fields(lines[0])); n != HeaderFields {
		t.Errorf("header has %d fields, want %d", n, HeaderFields)
	}
	if HeaderFields != 31 || len(Columns) != 125 {
		t.Errorf("HeaderFields %d, Columns %d; DATEV-Format 700, version 13 has 31 and 125", HeaderFields, len(Columns))
	}
	if n := len(fields(lines[1])); n != len(Columns) {
		t.Errorf("headings have %d fields, want %d", n, len(Columns))
	}
	// cash 7 %, card 19 %, transfer 7 and 19 %, the reversal; not the gift.
	if len(lines) != 2+5 {
		t.Fatalf("%d lines, want header, headings and 5 bookings", len(lines))
	}
	for i, l := range lines[2:] {
		if n := len(fields(l)); n != len(Columns) {
			t.Errorf("booking %d has %d fields, want %d", i+1, n, len(Columns))
		}
	}
	if bytes.Contains(got, []byte("Mustermann")) || bytes.Contains(got, []byte("B2026-00004")) {
		t.Error("the file holds a buyer or the gift")
	}
}

func TestBookings(t *testing.T) {
	loc := berlin(t)
	got, _ := render(t, header(t), fixture(t), store.DatevDefaults(store.ChartSKR03))
	lines := strings.Split(strings.TrimSuffix(string(got), "\r\n"), "\r\n")[2:]
	type row struct{ amount, side, account, counter, date, receipt, text string }
	var rows []row
	for _, l := range lines {
		f := fields(l)
		rows = append(rows, row{f[0], f[1], f[6], f[7], f[9], f[10], f[13]})
	}
	want := []row{
		{"13,00", `"S"`, "1000", "8300", "0103", `"B2026-00001"`, `"Verkauf B2026-00001"`},
		{"25,00", `"S"`, "1200", "8400", "0203", `"B2026-00002"`, `"Verkauf B2026-00002"`},
		{"19,50", `"S"`, "1200", "8300", "0503", `"B2026-00003"`, `"Verkauf B2026-00003"`},
		{"12,50", `"S"`, "1200", "8400", "0503", `"B2026-00003"`, `"Verkauf B2026-00003"`},
		{"13,00", `"H"`, "1000", "8300", "2003", `"B2026-00005"`, `"Storno B2026-00005 zu B2026-00001"`},
	}
	if !slices.Equal(rows, want) {
		t.Errorf("bookings\n%v\nwant\n%v", rows, want)
	}

	// Original and reversal: debit minus credit is 0 on every account.
	bookings, _, err := Bookings(fixture(t), store.DatevDefaults(store.ChartSKR03), loc)
	if err != nil {
		t.Fatal(err)
	}
	balance := map[string]int64{}
	for _, b := range bookings {
		if b.Receipt != "B2026-00001" && b.Receipt != "B2026-00005" {
			continue
		}
		sign := int64(1)
		if b.Credit {
			sign = -1
		}
		balance["account "+b.Account] += sign * b.AmountCents
		balance["counter "+b.Counter] += sign * b.AmountCents
	}
	for k, v := range balance {
		if v != 0 {
			t.Errorf("%s: debit minus credit = %d", k, v)
		}
	}
}

func TestSKR04(t *testing.T) {
	h := header(t)
	h.Chart = "04"
	got, _ := render(t, h, fixture(t), store.DatevDefaults(store.ChartSKR04))
	lines := strings.Split(strings.TrimSuffix(string(got), "\r\n"), "\r\n")
	if f := fields(lines[0]); f[26] != `"04"` {
		t.Errorf("SKR = %s", f[26])
	}
	accounts := map[string]bool{}
	for _, l := range lines[2:] {
		f := fields(l)
		accounts[f[6]], accounts[f[7]] = true, true
	}
	for _, a := range []string{"1600", "1800", "4300", "4400"} {
		if !accounts[a] {
			t.Errorf("account %s missing: %v", a, accounts)
		}
	}
	zero := []store.Sale{{ReceiptYear: 2026, ReceiptSeq: 9, Date: time.Date(2026, 3, 3, 9, 0, 0, 0, time.UTC), Payment: "CASH",
		Lines: []store.SaleLine{line(500, 1, 0)}}}
	b, _, err := Bookings(zero, store.DatevDefaults(store.ChartSKR04), berlin(t))
	if err != nil || len(b) != 1 || b[0].Counter != store.DatevDefaults(store.ChartSKR04).Revenue0 {
		t.Errorf("0 %%: %+v, %v", b, err)
	}
}

func TestHeaderNumbers(t *testing.T) {
	tests := []struct {
		name            string
		advisor, client *int
		want            string
	}{
		{"empty", nil, nil, ";"},
		{"set", ptr(1001), ptr(99999), "1001;99999"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := header(t)
			h.AdvisorNumber, h.ClientNumber = tt.advisor, tt.client
			got, _ := render(t, h, nil, store.DatevDefaults(store.ChartSKR03))
			f := fields(strings.SplitN(string(got), "\r\n", 2)[0])
			if s := f[10] + ";" + f[11]; s != tt.want {
				t.Errorf("advisor;client = %q, want %q", s, tt.want)
			}
			if f[5] != "20261119140506789" || f[12] != "20260101" || f[13] != "4" || f[14] != "20260301" || f[15] != "20260331" ||
				f[16] != `"VereinOS Imkerei"` || f[18] != "1" || f[20] != "0" || f[21] != `"EUR"` {
				t.Errorf("header %v", f)
			}
		})
	}
}

func TestRates(t *testing.T) {
	sales := []store.Sale{
		{ReceiptYear: 2026, ReceiptSeq: 1, Payment: "CASH", Lines: []store.SaleLine{line(500, 1, 1000)}},
		{ReceiptYear: 2026, ReceiptSeq: 2, Payment: "CASH", Lines: []store.SaleLine{line(500, 1, 700)}},
		{ReceiptYear: 2026, ReceiptSeq: 3, Payment: "CARD", Lines: []store.SaleLine{line(500, 1, 500), line(500, 1, 1600)}},
		// A gift at an odd rate does not count: it is not exported.
		{ReceiptYear: 2026, ReceiptSeq: 4, Payment: "NONE", Lines: []store.SaleLine{line(500, 1, 1000)}},
	}
	_, _, err := Bookings(sales, store.DatevDefaults(store.ChartSKR03), time.UTC)
	var re *RateError
	if !errors.As(err, &re) || !slices.Equal(re.Receipts, []string{"B2026-00001", "B2026-00003"}) {
		t.Fatalf("err = %v", err)
	}
}

func TestCP1252(t *testing.T) {
	tests := []struct {
		in   string
		want []byte
	}{
		{"ä", []byte{0xE4}},
		{"ö", []byte{0xF6}},
		{"ü", []byte{0xFC}},
		{"ß", []byte{0xDF}},
		{"Ä", []byte{0xC4}},
		{"€", []byte{0x80}},
		{"„", []byte{0x84}},
		{"“", []byte{0x93}},
		{"‚", []byte{0x82}},
		{"‘", []byte{0x91}},
		{"–", []byte{0x96}},
		{"—", []byte{0x97}},
		{"\u00a0", []byte{0xA0}},
		{"Honig 7 %", []byte("Honig 7 %")},
		{"✓", []byte{'_'}},
		{"🐝", []byte{'_'}},
		{"\u0081", []byte{'_'}},
		{"a\nb\tc", []byte("a_b_c")},
		{"\xff", []byte{'_'}},
	}
	for _, tt := range tests {
		if got := AppendCP1252(nil, tt.in); !bytes.Equal(got, tt.want) {
			t.Errorf("%q: % x, want % x", tt.in, got, tt.want)
		}
	}
}

// TestNotUTF8 checks the file is never UTF-8 with a byte order mark,
// with an umlaut in the headings.
func TestNotUTF8(t *testing.T) {
	got, _ := render(t, header(t), fixture(t), store.DatevDefaults(store.ChartSKR03))
	if bytes.HasPrefix(got, []byte{0xEF, 0xBB, 0xBF}) {
		t.Error("file starts with a UTF-8 byte order mark")
	}
	if utf8.Valid(got) {
		t.Error("file is valid UTF-8; the headings hold ü and ä in Windows-1252")
	}
	if !bytes.Contains(got, []byte("Gegenkonto (ohne BU-Schl\xfcssel)")) {
		t.Error("headings are not in Windows-1252")
	}
}

func TestTruncate(t *testing.T) {
	b := Booking{AmountCents: 1, Account: "1000", Counter: "8400", Receipt: "B", Text: strings.Repeat("ä", 70)}
	f, err := b.fields()
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(f[colText].v); n != MaxBookingText {
		t.Errorf("text has %d characters", n)
	}
	if _, err := (Booking{}).fields(); err == nil {
		t.Error("a booking of 0 must fail")
	}
}
