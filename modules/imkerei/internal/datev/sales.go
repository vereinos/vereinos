package datev

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// RateError means sales with a tax rate the export has no account for;
// Receipts are their numbers.
type RateError struct {
	Receipts []string
}

func (e *RateError) Error() string {
	return "Only the tax rates 0, 7 and 19 % can be exported; other rates in " + strings.Join(e.Receipts, ", ")
}

// Bookings turns sales into bookings, oldest first: per sale and tax rate
// one booking of the gross from the money account (cash for CASH, bank
// for CARD and TRANSFER) to the revenue account of the rate, debit; a
// reversal books the same accounts as credit on its own day. Sales
// without payment (NONE: gift, own use) are left out and counted: their
// value and whether they are a withdrawal or a gift cannot be told from
// the data. A rate of 0 gross gives no booking. Rates other than 0, 7 and
// 19 % give a RateError with all receipts that have one.
func Bookings(sales []store.Sale, acc store.DatevAccounts, loc *time.Location) ([]Booking, int, error) {
	sorted := slices.Clone(sales)
	slices.SortStableFunc(sorted, func(a, b store.Sale) int {
		return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.ReceiptYear, b.ReceiptYear), cmp.Compare(a.ReceiptSeq, b.ReceiptSeq))
	})
	revenue := map[int]string{0: acc.Revenue0, 700: acc.Revenue7, 1900: acc.Revenue19}
	var out []Booking
	var odd []string
	skipped := 0
	for _, x := range sorted {
		if x.Payment == "NONE" {
			skipped++
			continue
		}
		money := acc.Bank
		if x.Payment == "CASH" {
			money = acc.Cash
		}
		_, totals, err := x.Totals()
		if err != nil {
			return nil, 0, err
		}
		receipt := x.ReceiptNumber()
		text := "Verkauf " + receipt
		if x.ReversesSaleID != nil {
			text = "Storno " + receipt
			if x.ReversesReceipt != nil {
				text += " zu " + *x.ReversesReceipt
			}
		}
		for _, t := range totals {
			counter, ok := revenue[t.RateBp]
			if !ok {
				if !slices.Contains(odd, receipt) {
					odd = append(odd, receipt)
				}
				continue
			}
			gross := t.GrossCents
			if gross < 0 {
				gross = -gross
			}
			if gross == 0 {
				continue
			}
			out = append(out, Booking{
				AmountCents: gross, Credit: x.ReversesSaleID != nil, Account: money, Counter: counter, Date: x.Date.In(loc),
				Receipt: receipt, Text: text,
			})
		}
	}
	if len(odd) > 0 {
		return nil, 0, &RateError{Receipts: odd}
	}
	return out, skipped, nil
}
