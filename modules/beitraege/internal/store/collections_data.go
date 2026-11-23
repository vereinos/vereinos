package store

import (
	"context"
	"fmt"
)

// CollectionItemExport is the share of a charge of a member in a
// collection: the mandate only by reference and the last four characters
// of the IBAN.
type CollectionItemExport struct {
	ChargeID         string `json:"charge_id"`
	CollectionDate   string `json:"collection_date"`
	State            string `json:"state"`
	MandateReference string `json:"mandate_reference"`
	IBAN             string `json:"iban_masked"`
	AmountCents      int64  `json:"amount_cents"`
}

// CollectionHolderItemExport is an item collected from the account of a
// mandate the member holds: the debit of their account with the copy of
// their name. Held is true after their erasure (mandate_holds with
// as_holder).
type CollectionHolderItemExport struct {
	CollectionDate   string `json:"collection_date"`
	State            string `json:"state"`
	MandateReference string `json:"mandate_reference"`
	IBAN             string `json:"iban_masked"`
	AmountCents      int64  `json:"amount_cents"`
	HolderName       string `json:"holder_name"`
	Held             bool   `json:"held"`
}

// CollectionAccountExport is a collection an account created or last
// changed the state of.
type CollectionAccountExport struct {
	ID              string `json:"id"`
	CollectionDate  string `json:"collection_date"`
	State           string `json:"state"`
	Created         bool   `json:"created"`
	LastStateChange bool   `json:"last_state_change"`
}

func collectionItemsOfMember(ctx context.Context, q querier, member string) ([]CollectionItemExport, error) {
	rows, err := q.QueryContext(ctx, `SELECT ic.charge_id, c.collection_date, c.state, i.mandate_reference, i.iban_last4, ic.amount_cents
		FROM collection_item_charges ic JOIN collection_items i ON i.id = ic.item_id JOIN collections c ON c.id = i.collection_id
		WHERE ic.charge_id IN (SELECT id FROM charges WHERE member = ?) ORDER BY c.collection_date, c.created_at, ic.charge_id`, member)
	if err != nil {
		return nil, fmt.Errorf("store: export collection items: %w", err)
	}
	defer rows.Close()
	out := []CollectionItemExport{}
	for rows.Next() {
		var e CollectionItemExport
		var last4 string
		if err := rows.Scan(&e.ChargeID, &e.CollectionDate, &e.State, &e.MandateReference, &last4, &e.AmountCents); err != nil {
			return nil, fmt.Errorf("store: export collection items: %w", err)
		}
		e.IBAN = "••••" + last4
		out = append(out, e)
	}
	return out, rows.Err()
}

// mandatesHeldBy selects the mandates member holds the account of, the
// same in export and erase; ?1 is the member. A hold without as_holder
// (payer of a revoked mandate) does not count: the items of that mandate
// may be only those of others, and the member's own shares are found
// through their charges.
const mandatesHeldBy = `SELECT id FROM mandates WHERE holder_member = ?1
	UNION SELECT mandate_id FROM mandate_holds WHERE member = ?1 AND as_holder = 1`

func collectionItemsOfHolder(ctx context.Context, q querier, member string) ([]CollectionHolderItemExport, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.collection_date, c.state, i.mandate_reference, i.iban_last4, i.amount_cents, i.holder_name,
			m.holder_member IS NOT ?1
		FROM collection_items i JOIN collections c ON c.id = i.collection_id JOIN mandates m ON m.id = i.mandate_id
		WHERE i.mandate_id IN (`+mandatesHeldBy+`) ORDER BY c.collection_date, c.created_at, i.id`, member)
	if err != nil {
		return nil, fmt.Errorf("store: export holder items: %w", err)
	}
	defer rows.Close()
	out := []CollectionHolderItemExport{}
	for rows.Next() {
		var e CollectionHolderItemExport
		var last4 string
		if err := rows.Scan(&e.CollectionDate, &e.State, &e.MandateReference, &last4, &e.AmountCents, &e.HolderName, &e.Held); err != nil {
			return nil, fmt.Errorf("store: export holder items: %w", err)
		}
		e.IBAN = "••••" + last4
		out = append(out, e)
	}
	return out, rows.Err()
}

func collectionsWrittenBy(ctx context.Context, q querier, sub string) ([]CollectionAccountExport, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, collection_date, state, created_by_sub IS ?1, state_by_sub IS ?1 FROM collections
		WHERE created_by_sub = ?1 OR state_by_sub = ?1 ORDER BY created_at, rowid`, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export account collections: %w", err)
	}
	defer rows.Close()
	out := []CollectionAccountExport{}
	for rows.Next() {
		var e CollectionAccountExport
		if err := rows.Scan(&e.ID, &e.CollectionDate, &e.State, &e.Created, &e.LastStateChange); err != nil {
			return nil, fmt.Errorf("store: export account collections: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// memberInCollections reports whether collection items keep data of
// member: the share of their charges, or a copy of their name as account
// holder of a mandate collected (checked before holder_member is
// cleared).
func memberInCollections(ctx context.Context, q querier, member string) (bool, error) {
	return exists(ctx, q, `SELECT 1 WHERE EXISTS (SELECT 1 FROM collection_item_charges WHERE charge_id IN (SELECT id FROM charges WHERE member = ?1))
		OR EXISTS (SELECT 1 FROM collection_items WHERE mandate_id IN (`+mandatesHeldBy+`))`, member)
}
