package store

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// MedicineExportColumns are the columns of the export kind
// medicine_records (provides.exports of the manifest), in the order of
// the manifest. Notes and the keeper data are not among them, as in the
// print and the CSV.
var MedicineExportColumns = []string{"entry_type", "date", "product", "quantity", "unit", "supplier", "lot_number", "expiry_date",
	"apiary", "hive", "duration", "withdrawal_days", "withdrawal_until", "administered_by", "held"}

// EntryTreatment is the entry_type of a treatment; purchases and
// corrections carry their movement type (MovementPurchase,
// MovementAdjustment).
const EntryTreatment = "TREATMENT"

// The whole record: MedicineRecords takes both ends as stored instants.
var (
	recordStart = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	recordEnd   = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
)

// medicineEntry is an entry of the record with its sort key: the stored
// instant, purchases and corrections ("0") before treatments ("1"), and
// the ID of the source.
type medicineEntry struct {
	key   [3]string
	cells map[string]any
}

// MedicineExport returns at most limit rows of the whole medicine record
// of actor after cursor ("" for the first page), the same entries as
// MedicineRecords without a period: purchases and corrections of its
// veterinary medicines, treatments at hives of its own apiaries (never
// shared ones) and its held entries, by date. name gives the display
// name of the subject that administered a treatment (nil: none known);
// a subject is never a cell. The record of one keeper is bounded by its
// hold, so it is read as a whole for each page.
func (s *Store) MedicineExport(ctx context.Context, actor Actor, columns []string, cursor string, limit int,
	name func(sub string) (string, bool)) (ExportPage, error) {
	if err := checkExportColumns(columns, MedicineExportColumns); err != nil {
		return ExportPage{}, err
	}
	if limit < 1 {
		return ExportPage{}, fmt.Errorf("store: medicine export: limit %d", limit)
	}
	var after *[3]string
	if cursor != "" {
		key, err := medicineKey(cursor)
		if err != nil {
			return ExportPage{}, err
		}
		after = &key
	}
	// Shares never count: the record is of the keeper's own apiaries.
	rec, err := s.MedicineRecords(ctx, Actor{Sub: actor.Sub}, recordStart, recordEnd)
	if err != nil {
		return ExportPage{}, err
	}
	entries := make([]medicineEntry, 0, len(rec.Acquisitions)+len(rec.Administrations))
	for _, a := range rec.Acquisitions {
		entries = append(entries, s.acquisitionEntry(a))
	}
	for _, d := range rec.Administrations {
		entries = append(entries, s.administrationEntry(d, name))
	}
	slices.SortFunc(entries, func(a, b medicineEntry) int { return compareKeys(a.key, b.key) })

	page := ExportPage{Total: len(entries), Rows: []ExportRow{}}
	start := 0
	if after != nil {
		start, _ = slices.BinarySearchFunc(entries, *after, func(e medicineEntry, k [3]string) int {
			if c := compareKeys(e.key, k); c != 0 {
				return c
			}
			// The entry of the cursor itself is before the page.
			return -1
		})
	}
	for _, e := range entries[start:] {
		if len(page.Rows) == limit {
			page.More = true
			break
		}
		row := ExportRow{Cells: make([]any, len(columns)), Cursor: encodeMedicineKey(e.key)}
		for i, c := range columns {
			row.Cells[i] = e.cells[c]
		}
		page.Rows = append(page.Rows, row)
	}
	return page, nil
}

func compareKeys(a, b [3]string) int {
	for i := range a {
		if c := cmp.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return 0
}

// acquisitionEntry is a purchase or correction: no apiary, hive or
// treatment fields.
func (s *Store) acquisitionEntry(a Acquisition) medicineEntry {
	var expiry any
	if a.ExpiryDate != nil {
		// As stored: the day printed on the pack, no instant.
		expiry = a.ExpiryDate.UTC().Format(time.DateOnly)
	}
	return medicineEntry{
		key: [3]string{FormatTime(a.Date), "0", a.ID},
		cells: map[string]any{
			"entry_type": a.Type, "date": a.Date.In(s.loc).Format(time.DateOnly), "product": exportText(&a.ItemName),
			"quantity": a.Quantity, "unit": exportText(&a.Unit), "supplier": exportText(a.Supplier), "lot_number": exportText(a.LotNumber),
			"expiry_date": expiry, "apiary": nil, "hive": nil, "duration": nil, "withdrawal_days": nil, "withdrawal_until": nil,
			"administered_by": nil, "held": a.Held,
		},
	}
}

// administrationEntry is a treatment: no supplier or expiry date. The end
// of the withdrawal period is the date plus its days, as in the print.
func (s *Store) administrationEntry(d Administration, name func(string) (string, bool)) medicineEntry {
	var quantity, days, until, by any
	if d.Quantity != nil {
		quantity = *d.Quantity
	}
	if d.WithdrawalPeriodDays != nil {
		days = *d.WithdrawalPeriodDays
		until = d.Date.Add(time.Duration(*d.WithdrawalPeriodDays) * 24 * time.Hour).In(s.loc).Format(time.DateOnly)
	}
	if d.AdministeredBy != nil && name != nil {
		if n, ok := name(*d.AdministeredBy); ok {
			by = exportText(&n)
		}
	}
	return medicineEntry{
		key: [3]string{FormatTime(d.Date), "1", d.ActionID},
		cells: map[string]any{
			"entry_type": EntryTreatment, "date": d.Date.In(s.loc).Format(time.DateOnly), "product": exportText(&d.Product),
			"quantity": quantity, "unit": exportText(&d.Unit), "supplier": nil, "lot_number": exportText(d.LotNumber), "expiry_date": nil,
			"apiary": exportText(d.ApiaryName), "hive": exportText(&d.HiveName), "duration": exportText(d.Duration),
			"withdrawal_days": days, "withdrawal_until": until, "administered_by": by, "held": d.Held,
		},
	}
}

// exportText is v cut to MaxExportCell runes, nil for nil or "".
func exportText(v *string) any {
	if v == nil || *v == "" {
		return nil
	}
	return cutText(*v, MaxExportCell)
}

// A cursor of the record is base64url of the JSON array of its sort key
// [stored instant, "0" or "1", source ID], well below MaxCursor for the
// UUIDs of the module.
func encodeMedicineKey(key [3]string) string {
	b, _ := json.Marshal(key[:])
	return base64.RawURLEncoding.EncodeToString(b)
}

// medicineKey returns the sort key of cursor.
func medicineKey(cursor string) ([3]string, error) {
	var key [3]string
	if len(cursor) > MaxCursor {
		return key, ErrInvalidCursor
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return key, ErrInvalidCursor
	}
	var parts []string
	if err := json.Unmarshal(b, &parts); err != nil || len(parts) != 3 || (parts[1] != "0" && parts[1] != "1") || parts[2] == "" {
		return key, ErrInvalidCursor
	}
	if _, err := parseTime(parts[0]); err != nil {
		return key, ErrInvalidCursor
	}
	copy(key[:], parts)
	return key, nil
}
