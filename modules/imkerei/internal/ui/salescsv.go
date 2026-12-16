package ui

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

type salesTexts struct {
	Receipt, Date, Channel, Payment, Buyer, Item, Lot, Quantity, Unit string
	UnitPrice, Rate, Gross, Vat, Reversal                             string
	// ReversedBy and ReversalOf take a receipt number.
	ReversedBy, ReversalOf string
	Anonymous              string
	Channels, Payments     map[string]string
	comma                  bool
	sep                    rune
	file                   string
}

var salesCatalog = map[string]salesTexts{
	"de": {
		Receipt: "Belegnummer", Date: "Datum", Channel: "Kanal", Payment: "Zahlart", Buyer: "Käufer", Item: "Artikel", Lot: "Los",
		Quantity: "Menge", Unit: "Einheit", UnitPrice: "Einzelpreis (EUR)", Rate: "USt-Satz (%)", Gross: "Brutto (EUR)", Vat: "USt (EUR)",
		Reversal: "Storno", ReversedBy: "storniert durch %s", ReversalOf: "Storno von %s", Anonymous: "anonym",
		Channels: map[string]string{"FARM_GATE": "Hoftor", "MARKET": "Markt", "RESELLER": "Wiederverkäufer", "ONLINE": "Online",
			"GIFT": "Geschenk", "OWN_USE": "Eigenverbrauch", "OTHER": "Sonstiges"},
		Payments: map[string]string{"CASH": "bar", "CARD": "Karte", "TRANSFER": "Überweisung", "NONE": "keine"},
		comma:    true, sep: ';', file: "verkaeufe",
	},
	"en": {
		Receipt: "Receipt number", Date: "Date", Channel: "Channel", Payment: "Payment", Buyer: "Buyer", Item: "Item", Lot: "Lot",
		Quantity: "Quantity", Unit: "Unit", UnitPrice: "Unit price (EUR)", Rate: "VAT rate (%)", Gross: "Gross (EUR)", Vat: "VAT (EUR)",
		Reversal: "Reversal", ReversedBy: "reversed by %s", ReversalOf: "reversal of %s", Anonymous: "anonymous",
		Channels: map[string]string{"FARM_GATE": "Farm gate", "MARKET": "Market", "RESELLER": "Reseller", "ONLINE": "Online",
			"GIFT": "Gift", "OWN_USE": "Own use", "OTHER": "Other"},
		Payments: map[string]string{"CASH": "cash", "CARD": "card", "TRANSFER": "transfer", "NONE": "none"},
		comma:    false, sep: ',', file: "sales",
	},
}

// cents formats an amount of cents as euros with two decimals.
func cents(c int64, comma bool) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	s := fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
	if comma {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// basisPoints formats a rate in basis points as percent.
func basisPoints(bp int, comma bool) string {
	return csvNumber(float64(bp)/100, comma)
}

// buyerText is name and address of a buyer in one cell.
func buyerText(b *store.Buyer, anonymous string) string {
	if b == nil {
		return anonymous
	}
	parts := []string{b.Name}
	place := strings.TrimSpace(deref(b.PostalCode) + " " + deref(b.City))
	for _, p := range []string{deref(b.Street), place, deref(b.Country)} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

// WriteSalesCSV writes a row per line of the sales as CSV in the language
// of r, as WriteMedicineRecordCSV does: receipt number, date in loc,
// channel, payment, buyer (copy or anonymous), item, lot, quantity, unit,
// unit price, tax rate, gross and tax of the line, and the reversal it
// has or is.
func WriteSalesCSV(w http.ResponseWriter, r *http.Request, sales []store.Sale, loc *time.Location) error {
	t := salesCatalog[Lang(r)]
	if loc == nil {
		loc = time.UTC
	}
	var buf bytes.Buffer
	buf.WriteRune(0xFEFF) // BOM
	cw := csv.NewWriter(&buf)
	cw.Comma, cw.UseCRLF = t.sep, true
	rows := [][]string{{t.Receipt, t.Date, t.Channel, t.Payment, t.Buyer, t.Item, t.Lot, t.Quantity, t.Unit, t.UnitPrice, t.Rate, t.Gross,
		t.Vat, t.Reversal}}
	for _, x := range sales {
		reversal := ""
		switch {
		case x.ReversesReceipt != nil:
			reversal = fmt.Sprintf(t.ReversalOf, *x.ReversesReceipt)
		case x.ReversedByReceipt != nil:
			reversal = fmt.Sprintf(t.ReversedBy, *x.ReversedByReceipt)
		}
		for _, l := range x.Lines {
			gross, err := l.GrossCents()
			if err != nil {
				return err
			}
			vat, err := store.VatIn(gross, l.VatRateBp)
			if err != nil {
				return err
			}
			rows = append(rows, []string{x.ReceiptNumber(), isoDate(&x.Date, loc), csvText(t.Channels[x.Channel]), csvText(t.Payments[x.Payment]),
				csvText(buyerText(x.Buyer, t.Anonymous)), csvText(l.Description), csvText(deref(l.LotNumber)), csvNumber(l.Quantity, t.comma),
				csvText(l.Unit), cents(l.UnitPriceCents, t.comma), basisPoints(l.VatRateBp, t.comma), cents(gross, t.comma), cents(vat, t.comma),
				csvText(reversal)})
		}
	}
	if err := cw.WriteAll(rows); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+t.file+`.csv"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}
