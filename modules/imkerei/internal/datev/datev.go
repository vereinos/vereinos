// Package datev writes sales as a DATEV booking batch (EXTF Buchungsstapel,
// DATEV-Format 700, format version 13) in Windows-1252, with the standard
// library only.
//
// Format: DATEV developer portal, "DATEV-Format" (developer.datev.de/
// datev/platform/en/dtvf, header: …/dtvf/formate/header) and the interface
// requirements (…/schnittstellenvorgaben/dtvf). The portal renders with
// JavaScript only, so the field lists were checked against two open
// implementations: the Ruby gem "datev" by ledermann (github.com/ledermann/
// datev, lib/datev/base/header.rb, booking.rb, booking_header.rb and
// examples/EXTF_Buchungsstapel.csv: 31 header fields, 125 columns, format
// version 13) and the DATEV export of ERPNext (github.com/frappe/erpnext,
// version-13, erpnext/regional/germany/utils/datev/datev_constants.py and
// datev_csv.py: the same header and the names of columns 1–120).
package datev

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// The fixed values of the header (fields 1–5, 14, 19–22).
const (
	Marker         = "EXTF" // created by a program other than DATEV
	Version        = 700
	Category       = 21 // Buchungsstapel
	FormatName     = "Buchungsstapel"
	FormatVersion  = 13
	AccountLength  = 4
	BookingType    = 1 // Finanzbuchführung
	AccountingAim  = 0 // independent of the accounting purpose
	Fixing         = 0 // the batch is not fixed: the tax office books it
	Currency       = "EUR"
	BatchName      = "VereinOS Imkerei"
	MaxBookingText = 60 // column 14 Buchungstext
)

// HeaderFields is the number of fields of the header line (ledermann
// header.rb, ERPNext datev_csv.py get_header: 31).
const HeaderFields = 31

// Columns are the headings of the booking batch in DATEV order, 125 in
// format version 13: 1–120 as ERPNext datev_constants.py (names as DATEV
// writes them), 121–125 as ledermann booking.rb.
var Columns = [...]string{
	"Umsatz (ohne Soll/Haben-Kz)", "Soll/Haben-Kennzeichen", "WKZ Umsatz", "Kurs", "Basis-Umsatz", "WKZ Basis-Umsatz", "Konto",
	"Gegenkonto (ohne BU-Schlüssel)", "BU-Schlüssel", "Belegdatum", "Belegfeld 1", "Belegfeld 2", "Skonto", "Buchungstext",
	"Postensperre", "Diverse Adressnummer", "Geschäftspartnerbank", "Sachverhalt", "Zinssperre", "Beleglink",
	"Beleginfo - Art 1", "Beleginfo - Inhalt 1", "Beleginfo - Art 2", "Beleginfo - Inhalt 2", "Beleginfo - Art 3", "Beleginfo - Inhalt 3",
	"Beleginfo - Art 4", "Beleginfo - Inhalt 4", "Beleginfo - Art 5", "Beleginfo - Inhalt 5", "Beleginfo - Art 6", "Beleginfo - Inhalt 6",
	"Beleginfo - Art 7", "Beleginfo - Inhalt 7", "Beleginfo - Art 8", "Beleginfo - Inhalt 8",
	"KOST1 - Kostenstelle", "KOST2 - Kostenstelle", "KOST-Menge", "EU-Mitgliedstaat u. USt-IdNr.", "EU-Steuersatz", "Abw. Versteuerungsart",
	"Sachverhalt L+L", "Funktionsergänzung L+L", "BU 49 Hauptfunktionstyp", "BU 49 Hauptfunktionsnummer", "BU 49 Funktionsergänzung",
	"Zusatzinformation - Art 1", "Zusatzinformation - Inhalt 1", "Zusatzinformation - Art 2", "Zusatzinformation - Inhalt 2",
	"Zusatzinformation - Art 3", "Zusatzinformation - Inhalt 3", "Zusatzinformation - Art 4", "Zusatzinformation - Inhalt 4",
	"Zusatzinformation - Art 5", "Zusatzinformation - Inhalt 5", "Zusatzinformation - Art 6", "Zusatzinformation - Inhalt 6",
	"Zusatzinformation - Art 7", "Zusatzinformation - Inhalt 7", "Zusatzinformation - Art 8", "Zusatzinformation - Inhalt 8",
	"Zusatzinformation - Art 9", "Zusatzinformation - Inhalt 9", "Zusatzinformation - Art 10", "Zusatzinformation - Inhalt 10",
	"Zusatzinformation - Art 11", "Zusatzinformation - Inhalt 11", "Zusatzinformation - Art 12", "Zusatzinformation - Inhalt 12",
	"Zusatzinformation - Art 13", "Zusatzinformation - Inhalt 13", "Zusatzinformation - Art 14", "Zusatzinformation - Inhalt 14",
	"Zusatzinformation - Art 15", "Zusatzinformation - Inhalt 15", "Zusatzinformation - Art 16", "Zusatzinformation - Inhalt 16",
	"Zusatzinformation - Art 17", "Zusatzinformation - Inhalt 17", "Zusatzinformation - Art 18", "Zusatzinformation - Inhalt 18",
	"Zusatzinformation - Art 19", "Zusatzinformation - Inhalt 19", "Zusatzinformation - Art 20", "Zusatzinformation - Inhalt 20",
	"Stück", "Gewicht", "Zahlweise", "Forderungsart", "Veranlagungsjahr", "Zugeordnete Fälligkeit", "Skontotyp", "Auftragsnummer",
	"Buchungstyp", "USt-Schlüssel (Anzahlungen)", "EU-Mitgliedstaat (Anzahlungen)", "Sachverhalt L+L (Anzahlungen)",
	"EU-Steuersatz (Anzahlungen)", "Erlöskonto (Anzahlungen)", "Herkunft-Kz", "Leerfeld", "KOST-Datum", "SEPA-Mandatsreferenz",
	"Skontosperre", "Gesellschaftername", "Beteiligtennummer", "Identifikationsnummer", "Zeichnernummer", "Postensperre bis",
	"Bezeichnung SoBil-Sachverhalt", "Kennzeichen SoBil-Buchung", "Festschreibung", "Leistungsdatum", "Datum Zuord. Steuerperiode",
	"Fälligkeit", "Generalumkehr (GU)", "Steuersatz", "Land", "Abrechnungsreferenz", "BVV-Position", "EU-Mitgliedstaat u. UStID (Ursprung)",
	"EU-Steuersatz (Ursprung)", "Abw. Skontokonto",
}

// The columns a booking fills (index from 0).
const (
	colAmount  = 0
	colSide    = 1
	colAccount = 6
	colCounter = 7
	colDate    = 9
	colReceipt = 10
	colText    = 13
)

// Header is what varies in the header line.
type Header struct {
	Created time.Time
	// AdvisorNumber and ClientNumber stay empty when nil.
	AdvisorNumber *int
	ClientNumber  *int
	// FiscalYearStart, From and To are days; the fiscal year is taken to
	// be the calendar year.
	FiscalYearStart time.Time
	From, To        time.Time
	// Chart is "03" or "04" (header field 27 SKR), empty if unknown.
	Chart string
}

// Booking is one line of the batch: AmountCents (above 0) from Account to
// Counter, debit (S) or credit (H).
type Booking struct {
	AmountCents int64
	Credit      bool
	Account     string
	Counter     string
	// Date is the day of the receipt as it reads in the club time zone.
	Date    time.Time
	Receipt string
	Text    string
}

// field is a value of the file; text goes in quotes, an empty field
// stays empty (as in the example file of ledermann).
type field struct {
	v    string
	text bool
}

func num(v string) field  { return field{v: v} }
func text(v string) field { return field{v: v, text: true} }

func optNum(n *int) field {
	if n == nil {
		return num("")
	}
	return num(strconv.Itoa(*n))
}

const day = "20060102"

func (h Header) fields() []field {
	created := h.Created.Format("20060102150405") + fmt.Sprintf("%03d", h.Created.Nanosecond()/int(time.Millisecond))
	return []field{
		text(Marker), num(strconv.Itoa(Version)), num(strconv.Itoa(Category)), text(FormatName), num(strconv.Itoa(FormatVersion)),
		num(created), num(""), text(""), text(""), text(""),
		optNum(h.AdvisorNumber), optNum(h.ClientNumber), num(h.FiscalYearStart.Format(day)), num(strconv.Itoa(AccountLength)),
		num(h.From.Format(day)), num(h.To.Format(day)), text(BatchName), text(""), num(strconv.Itoa(BookingType)),
		num(strconv.Itoa(AccountingAim)), num(strconv.Itoa(Fixing)), text(Currency), num(""), text(""), num(""), num(""),
		text(h.Chart), num(""), num(""), text(""), text(""),
	}
}

// amount formats cents with a decimal comma and no thousands separator.
func amount(cents int64) string {
	return fmt.Sprintf("%d,%02d", cents/100, cents%100)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func (b Booking) fields() ([]field, error) {
	if b.AmountCents <= 0 {
		return nil, fmt.Errorf("datev: booking %s: amount must be above 0", b.Receipt)
	}
	out := make([]field, len(Columns))
	side := "S"
	if b.Credit {
		side = "H"
	}
	out[colAmount] = num(amount(b.AmountCents))
	out[colSide] = text(side)
	out[colAccount] = num(b.Account)
	out[colCounter] = num(b.Counter)
	out[colDate] = num(b.Date.Format("0201"))
	out[colReceipt] = text(b.Receipt)
	out[colText] = text(truncate(b.Text, MaxBookingText))
	return out, nil
}

func appendLine(dst []byte, fs []field) []byte {
	for i, f := range fs {
		if i > 0 {
			dst = append(dst, ';')
		}
		if f.text && f.v != "" {
			dst = append(dst, '"')
			dst = AppendCP1252(dst, strings.ReplaceAll(f.v, `"`, `""`))
			dst = append(dst, '"')
		} else {
			dst = AppendCP1252(dst, f.v)
		}
	}
	return append(dst, '\r', '\n')
}

// Write writes the batch: the header, the headings and a line per
// booking, separated by ";", lines ending in CRLF, in Windows-1252 without
// a byte order mark.
func Write(w io.Writer, h Header, bookings []Booking) error {
	buf := appendLine(nil, h.fields())
	// The headings go without quotes, as DATEV writes them.
	headings := make([]field, len(Columns))
	for i, c := range Columns {
		headings[i] = num(c)
	}
	buf = appendLine(buf, headings)
	for _, b := range bookings {
		fs, err := b.fields()
		if err != nil {
			return err
		}
		buf = appendLine(buf, fs)
	}
	_, err := w.Write(buf)
	return err
}
