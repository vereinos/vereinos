package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// HoldYears is how long the medicine record is kept after the calendar
// year of its latest entry (Art. 108(4) Regulation (EU) 2019/6, as the
// maintainer reads it): the hold of every entry of a keeper ends on
// January 1st, HoldYears+1 years after that year, 00:00 in the club time
// zone. Stored instants stay UTC.
const HoldYears = 5

// Kinds of entries of the medicine record.
const (
	KindAcquisition    = "ACQUISITION"
	KindAdministration = "ADMINISTRATION"
)

// recordEntries selects the dates of the entries of the medicine record
// of the keeper :owner, live and held: treatments at the hives of its
// apiaries, purchases and corrections of its veterinary medicines.
const recordEntries = `SELECT date FROM medicine_record_holds WHERE owner_sub = :owner
	UNION ALL SELECT ac.date FROM actions ac JOIN hives h ON h.id = ac.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE ac.type = 'TREATMENT' AND a.owner_sub = :owner
	UNION ALL SELECT m.date FROM stock_movements m JOIN stock_items i ON i.id = m.item_id
		WHERE i.owner_sub = :owner AND i.category = 'TREATMENT' AND m.type IN ('PURCHASE', 'ADJUSTMENT')`

// holdEnd returns when the hold of the medicine record of owner ends:
// January 1st, 00:00 in the club time zone loc, HoldYears+1 years after
// the calendar year (in loc) of its latest entry, live or held. Zero
// without entries.
func holdEnd(ctx context.Context, q querier, loc *time.Location, owner string) (time.Time, error) {
	var latest sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT max(date) FROM (`+recordEntries+`)`, sql.Named("owner", owner)).Scan(&latest); err != nil {
		return time.Time{}, fmt.Errorf("store: hold end: %w", err)
	}
	if !latest.Valid {
		return time.Time{}, nil
	}
	t, err := parseTime(latest.String)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(t.In(loc).Year()+HoldYears+1, 1, 1, 0, 0, 0, 0, loc), nil
}

// refreshHolds sets the end of the held entries of owner to until, which
// moves when the keeper goes on with the record.
func refreshHolds(ctx context.Context, tx *sql.Tx, owner string, until time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE medicine_record_holds SET held_until = :until WHERE owner_sub = :owner AND held_until <> :until`,
		sql.Named("owner", owner), sql.Named("until", FormatTime(until)))
	if err != nil {
		return fmt.Errorf("store: refresh holds: %w", err)
	}
	return nil
}

// holdAdministrations keeps the treatments at the hives of owner where
// selects (with args, alias h for hives; "" for all) before they are
// deleted, unless the record of owner is past its hold. A second hold of
// one entry changes nothing.
func holdAdministrations(ctx context.Context, tx *sql.Tx, loc *time.Location, now time.Time, owner, where string, args ...any) error {
	until, err := holdEnd(ctx, tx, loc, owner)
	if err != nil {
		return err
	}
	if !until.After(now) {
		return nil
	}
	if where != "" {
		where = ` AND ` + where
	}
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO medicine_record_holds (owner_sub, kind, source_id, date, product, quantity, unit,
		lot_number, apiary_name, hive_id, hive_name, withdrawal_period_days, duration, held_until, created_at)
		SELECT a.owner_sub, 'ADMINISTRATION', ac.id, ac.date, t.product, t.quantity, t.unit, t.lot_number, a.name, h.id, h.name,
			t.withdrawal_period_days, t.duration, :until, :now
		FROM actions ac JOIN treatment_actions t ON t.action_id = ac.id JOIN hives h ON h.id = ac.hive_id
		JOIN apiaries a ON a.id = h.apiary_id
		WHERE ac.type = 'TREATMENT' AND a.owner_sub = :owner`+where,
		append(args, sql.Named("owner", owner), sql.Named("until", FormatTime(until)), sql.Named("now", FormatTime(now)))...)
	if err != nil {
		return fmt.Errorf("store: hold treatments: %w", err)
	}
	return refreshHolds(ctx, tx, owner, until)
}

// holdAcquisitions keeps the purchases and corrections of the
// veterinary medicines of owner, unless its record is past its hold.
func holdAcquisitions(ctx context.Context, tx *sql.Tx, loc *time.Location, now time.Time, owner string) error {
	until, err := holdEnd(ctx, tx, loc, owner)
	if err != nil {
		return err
	}
	if !until.After(now) {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO medicine_record_holds (owner_sub, kind, source_id, date, movement_type, product,
		quantity, unit, lot_number, supplier, expiry_date, held_until, created_at)
		SELECT i.owner_sub, 'ACQUISITION', m.id, m.date, m.type, i.name, m.quantity, i.unit, m.lot_number, m.supplier, m.expiry_date,
			:until, :now
		FROM stock_movements m JOIN stock_items i ON i.id = m.item_id
		WHERE i.owner_sub = :owner AND i.category = 'TREATMENT' AND m.type IN ('PURCHASE', 'ADJUSTMENT')`,
		sql.Named("owner", owner), sql.Named("until", FormatTime(until)), sql.Named("now", FormatTime(now)))
	if err != nil {
		return fmt.Errorf("store: hold acquisitions: %w", err)
	}
	return refreshHolds(ctx, tx, owner, until)
}

// PurgeHolds deletes the held entries of the keepers whose record is past
// its hold, and the protected receipts no entry holds any more, and
// returns how many entries went. The others get their end moved along, in
// case the keeper went on with the record since the hold.
func (s *Store) PurgeHolds(ctx context.Context) (int, error) {
	now := s.now()
	n := 0
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT owner_sub FROM medicine_record_holds`)
		if err != nil {
			return fmt.Errorf("store: purge holds: %w", err)
		}
		var owners []string
		for rows.Next() {
			var owner string
			if err := rows.Scan(&owner); err != nil {
				rows.Close()
				return fmt.Errorf("store: purge holds: %w", err)
			}
			owners = append(owners, owner)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return fmt.Errorf("store: purge holds: %w", err)
		}
		for _, owner := range owners {
			until, err := holdEnd(ctx, tx, s.loc, owner)
			if err != nil {
				return err
			}
			if until.After(now) {
				if err := refreshHolds(ctx, tx, owner, until); err != nil {
					return err
				}
				continue
			}
			res, err := tx.ExecContext(ctx, `DELETE FROM medicine_record_holds WHERE owner_sub = ?`, owner)
			if err != nil {
				return fmt.Errorf("store: purge holds: %w", err)
			}
			deleted, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: purge holds: %w", err)
			}
			n += int(deleted)
		}
		// The protected receipts of the purchases held so far are free now;
		// their files go with files.Collect after the commit.
		return deleteFreeAttachments(ctx, tx)
	})
	return n, err
}

// HeldRecord is an entry of the medicine record kept after its source
// was deleted.
type HeldRecord struct {
	Kind     string
	SourceID string
	Date     time.Time
	// MovementType is PURCHASE or ADJUSTMENT for an acquisition.
	MovementType         *string
	Product              string
	Quantity             *float64
	Unit                 string
	LotNumber            *string
	Supplier             *string
	ExpiryDate           *time.Time
	ApiaryName           *string
	HiveID               *string
	HiveName             *string
	WithdrawalPeriodDays *int
	Duration             *string
	HeldUntil            time.Time
}

// heldRecords returns the held entries of sub of kind ("" for both) from
// from to to (nil: open), by date.
func heldRecords(ctx context.Context, q querier, sub, kind string, from, to *time.Time) ([]HeldRecord, error) {
	query := `SELECT kind, source_id, date, movement_type, product, quantity, unit, lot_number, supplier, expiry_date, apiary_name,
		hive_id, hive_name, withdrawal_period_days, duration, held_until FROM medicine_record_holds WHERE owner_sub = :sub`
	args := []any{sql.Named("sub", sub)}
	if kind != "" {
		query += ` AND kind = :kind`
		args = append(args, sql.Named("kind", kind))
	}
	if from != nil {
		query += ` AND date >= :from`
		args = append(args, sql.Named("from", FormatTime(*from)))
	}
	if to != nil {
		query += ` AND date <= :to`
		args = append(args, sql.Named("to", FormatTime(*to)))
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY date, kind, source_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: held records: %w", err)
	}
	defer rows.Close()
	list := []HeldRecord{}
	for rows.Next() {
		var r HeldRecord
		var date, until string
		var movement, lot, supplier, expiry, apiary, hive, hiveName, duration sql.NullString
		var quantity sql.NullFloat64
		var days sql.NullInt64
		if err := rows.Scan(&r.Kind, &r.SourceID, &date, &movement, &r.Product, &quantity, &r.Unit, &lot, &supplier, &expiry, &apiary,
			&hive, &hiveName, &days, &duration, &until); err != nil {
			return nil, fmt.Errorf("store: held records: %w", err)
		}
		r.MovementType, r.LotNumber, r.Supplier, r.ApiaryName = optString(movement), optString(lot), optString(supplier), optString(apiary)
		r.HiveID, r.HiveName, r.Duration = optString(hive), optString(hiveName), optString(duration)
		r.Quantity, r.WithdrawalPeriodDays = optFloat(quantity), optInt(days)
		if r.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		if r.HeldUntil, err = parseTime(until); err != nil {
			return nil, err
		}
		if r.ExpiryDate, err = optParseTime(expiry); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: held records: %w", err)
	}
	return list, nil
}

// Acquisition is a purchase or correction of a veterinary medicine in the
// medicine record (medicineAcquisitionSchema of Stockkarte).
type Acquisition struct {
	ID         string
	Date       time.Time
	Type       string
	ItemName   string
	Quantity   float64
	Unit       string
	Supplier   *string
	LotNumber  *string
	ExpiryDate *time.Time
	Note       *string
	// Held: the source was deleted, this is the held copy.
	Held bool
}

// Administration is a treatment in the medicine record
// (medicineAdministrationSchema of Stockkarte).
type Administration struct {
	ActionID   string
	Date       time.Time
	Product    string
	Quantity   *float64
	Unit       string
	LotNumber  *string
	ApiaryName *string
	HiveID     string
	HiveName   string
	// WithdrawalPeriodDays is the one copied when the treatment was
	// written.
	WithdrawalPeriodDays *int
	// Duration is the duration of the treatment (free text).
	Duration *string
	// AdministeredBy is the subject of the creator, nil if not known.
	AdministeredBy *string
	Held           bool
}

// MedicineRecords is the medicine record of a period.
type MedicineRecords struct {
	Acquisitions    []Acquisition
	Administrations []Administration
}

// MedicineRecords returns the medicine record of actor from from to to,
// both inclusive (medicineRecords of Stockkarte), by date: purchases and
// corrections of its veterinary medicines, the treatments at hives of its
// own apiaries and its held entries. Helpers see nothing of apiaries of
// others here.
func (s *Store) MedicineRecords(ctx context.Context, actor Actor, from, to time.Time) (MedicineRecords, error) {
	out := MedicineRecords{Acquisitions: []Acquisition{}, Administrations: []Administration{}}
	movements, err := queryMovements(ctx, s.db, `SELECT `+movementColumns+movementsFrom+`JOIN stock_items i ON i.id = m.item_id
		WHERE i.owner_sub = :sub AND i.category = 'TREATMENT' AND m.type IN ('PURCHASE', 'ADJUSTMENT') AND m.date >= :from AND m.date <= :to
		ORDER BY m.date, m.created_at, m.id`, sql.Named("sub", actor.Sub), sql.Named("from", FormatTime(from)), sql.Named("to", FormatTime(to)))
	if err != nil {
		return MedicineRecords{}, err
	}
	names, err := itemNames(ctx, s.db, actor)
	if err != nil {
		return MedicineRecords{}, err
	}
	for _, m := range movements {
		it := names[m.ItemID]
		out.Acquisitions = append(out.Acquisitions, Acquisition{
			ID: m.ID, Date: m.Date, Type: m.Type, ItemName: it.Name, Quantity: m.Quantity, Unit: it.Unit, Supplier: m.Supplier,
			LotNumber: m.LotNumber, ExpiryDate: m.ExpiryDate, Note: m.Note,
		})
	}
	rows, err := s.db.QueryContext(ctx, accessCTE+`SELECT ac.id, ac.date, t.product, t.quantity, t.unit, t.lot_number, a.name, h.id, h.name,
		t.withdrawal_period_days, t.duration, ac.created_by_sub
		FROM actions ac JOIN treatment_actions t ON t.action_id = ac.id JOIN hives h ON h.id = ac.hive_id
		JOIN apiaries a ON a.id = h.apiary_id JOIN access x ON x.apiary_id = a.id AND x.role = 'OWNER'
		WHERE ac.type = 'TREATMENT' AND ac.date >= :from AND ac.date <= :to ORDER BY ac.date, ac.id`,
		actor.args(sql.Named("from", FormatTime(from)), sql.Named("to", FormatTime(to)))...)
	if err != nil {
		return MedicineRecords{}, fmt.Errorf("store: medicine records: %w", err)
	}
	for rows.Next() {
		var d Administration
		var date string
		var quantity sql.NullFloat64
		var lot, apiary, duration, by sql.NullString
		var days sql.NullInt64
		if err := rows.Scan(&d.ActionID, &date, &d.Product, &quantity, &d.Unit, &lot, &apiary, &d.HiveID, &d.HiveName, &days, &duration,
			&by); err != nil {
			rows.Close()
			return MedicineRecords{}, fmt.Errorf("store: medicine records: %w", err)
		}
		d.Quantity, d.LotNumber, d.ApiaryName, d.WithdrawalPeriodDays, d.AdministeredBy = optFloat(quantity), optString(lot),
			optString(apiary), optInt(days), optString(by)
		d.Duration = optString(duration)
		if d.Date, err = parseTime(date); err != nil {
			rows.Close()
			return MedicineRecords{}, err
		}
		out.Administrations = append(out.Administrations, d)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return MedicineRecords{}, fmt.Errorf("store: medicine records: %w", err)
	}
	held, err := heldRecords(ctx, s.db, actor.Sub, "", &from, &to)
	if err != nil {
		return MedicineRecords{}, err
	}
	for _, r := range held {
		if r.Kind == KindAcquisition {
			quantity, typ := 0.0, MovementPurchase
			if r.Quantity != nil {
				quantity = *r.Quantity
			}
			if r.MovementType != nil {
				typ = *r.MovementType
			}
			out.Acquisitions = append(out.Acquisitions, Acquisition{
				ID: r.SourceID, Date: r.Date, Type: typ, ItemName: r.Product, Quantity: quantity, Unit: r.Unit, Supplier: r.Supplier,
				LotNumber: r.LotNumber, ExpiryDate: r.ExpiryDate, Held: true,
			})
			continue
		}
		d := Administration{
			ActionID: r.SourceID, Date: r.Date, Product: r.Product, Quantity: r.Quantity, Unit: r.Unit, LotNumber: r.LotNumber,
			ApiaryName: r.ApiaryName, WithdrawalPeriodDays: r.WithdrawalPeriodDays, Duration: r.Duration, Held: true,
		}
		if r.HiveID != nil {
			d.HiveID = *r.HiveID
		}
		if r.HiveName != nil {
			d.HiveName = *r.HiveName
		}
		out.Administrations = append(out.Administrations, d)
	}
	slices.SortStableFunc(out.Acquisitions, func(a, b Acquisition) int { return a.Date.Compare(b.Date) })
	slices.SortStableFunc(out.Administrations, func(a, b Administration) int { return a.Date.Compare(b.Date) })
	return out, nil
}

// itemNames returns name and unit of the items of actor by ID.
func itemNames(ctx context.Context, q querier, actor Actor) (map[string]StockItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, unit FROM stock_items WHERE owner_sub = ?`, actor.Sub)
	if err != nil {
		return nil, fmt.Errorf("store: stock items: %w", err)
	}
	defer rows.Close()
	out := map[string]StockItem{}
	for rows.Next() {
		var it StockItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Unit); err != nil {
			return nil, fmt.Errorf("store: stock items: %w", err)
		}
		out[it.ID] = it
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: stock items: %w", err)
	}
	return out, nil
}
