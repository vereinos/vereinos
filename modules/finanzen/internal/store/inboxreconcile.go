package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// The reconciliation of the ledger inbox with its sources (F8-iv,
// docs/finanzen-verfahren.md section 13): the IDs a source lists for a
// year (vos-ledger-ids.v1) against the rows of ledger_inbox of that year.
// Nothing here writes; ReconcileRows reads, Reconcile is pure.

// ReconcileRow is what the reconciliation reads of a row of ledger_inbox.
type ReconcileRow struct {
	N           int64
	ID          string
	Rev         int
	Kind        string
	Date        string
	Direction   string
	AmountCents int64
	State       string
	Reason      *string
}

// ReconcileInput is the state of a source the reconciliation starts from:
// its rows of the year, its cursor and epoch (nil before the first page).
type ReconcileInput struct {
	Rows   []ReconcileRow
	Cursor int64
	Epoch  *string
	// DisconnectedAt is set when the source was disconnected (F8-ii-d),
	// e.g. since the reconciliation read the list; Rows are nil then.
	DisconnectedAt *string
}

// ReconcileRows reads the rows of source dated in year with the cursor
// and epoch of the source, in one transaction; ErrNotFound if the source
// is not connected. Of a disconnected source only DisconnectedAt.
func (s *Store) ReconcileRows(ctx context.Context, source string, year int) (ReconcileInput, error) {
	var out ReconcileInput
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT cursor, epoch, disconnected_at FROM ledger_sources WHERE module = ?`, source).
			Scan(&out.Cursor, &out.Epoch, &out.DisconnectedAt)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: reconcile source: %w", err)
		case out.DisconnectedAt != nil:
			return nil
		}
		rows, err := tx.QueryContext(ctx, `SELECT n, id, rev, kind, date, direction, amount_cents, state, reason FROM ledger_inbox
			WHERE source = ? AND substr(date, 1, 4) = ? ORDER BY n`, source, fmt.Sprintf("%04d", year))
		if err != nil {
			return fmt.Errorf("store: reconcile rows: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var r ReconcileRow
			if err := rows.Scan(&r.N, &r.ID, &r.Rev, &r.Kind, &r.Date, &r.Direction, &r.AmountCents, &r.State, &r.Reason); err != nil {
				return fmt.Errorf("store: reconcile rows: %w", err)
			}
			out.Rows = append(out.Rows, r)
		}
		return rows.Err()
	})
	if err != nil {
		return ReconcileInput{}, err
	}
	return out, nil
}

// SourceID is an ID of vos-ledger-ids.v1.
type SourceID struct {
	Seq int64  `json:"seq"`
	ID  string `json:"id"`
	Rev int    `json:"rev"`
}

// The groups of a reconciliation. In both: booked … superseded by the
// state of the row; only in the cash book: gone; only in the source:
// not_fetched or missing_in_cash.
const (
	GroupBooked        = "booked"
	GroupMatched       = "matched"
	GroupIgnoredCutoff = "ignored_cutoff"
	GroupIgnored       = "ignored"
	GroupOpen          = "open"
	GroupSuperseded    = "superseded"
	GroupGone          = "gone"
	GroupNotFetched    = "not_fetched"
	GroupMissingInCash = "missing_in_cash"
)

// CashGroup is a group of rows of the cash book: their number and their
// amounts by direction.
type CashGroup struct {
	Count    int   `json:"count"`
	InCents  int64 `json:"in_cents"`
	OutCents int64 `json:"out_cents"`
}

func (g *CashGroup) add(r ReconcileRow) {
	g.Count++
	if r.Direction == "OUT" {
		g.OutCents += r.AmountCents
	} else {
		g.InCents += r.AmountCents
	}
}

// SourceGroup is a group of IDs only the source knows: no amounts.
type SourceGroup struct {
	Count int `json:"count"`
}

// ReconcileGroups are the groups of one source.
type ReconcileGroups struct {
	Booked        CashGroup   `json:"booked"`
	Matched       CashGroup   `json:"matched"`
	IgnoredCutoff CashGroup   `json:"ignored_cutoff"`
	Ignored       CashGroup   `json:"ignored"`
	Open          CashGroup   `json:"open"`
	Superseded    CashGroup   `json:"superseded"`
	Gone          CashGroup   `json:"gone"`
	NotFetched    SourceGroup `json:"not_fetched"`
	MissingInCash SourceGroup `json:"missing_in_cash"`
}

// Counts are the counts by group name.
func (g ReconcileGroups) Counts() map[string]int {
	return map[string]int{
		GroupBooked: g.Booked.Count, GroupMatched: g.Matched.Count, GroupIgnoredCutoff: g.IgnoredCutoff.Count,
		GroupIgnored: g.Ignored.Count, GroupOpen: g.Open.Count, GroupSuperseded: g.Superseded.Count, GroupGone: g.Gone.Count,
		GroupNotFetched: g.NotFetched.Count, GroupMissingInCash: g.MissingInCash.Count,
	}
}

// GoneItem is a row of the cash book the source no longer lists.
type GoneItem struct {
	N           int64  `json:"n"`
	Date        string `json:"date"`
	Kind        string `json:"kind"`
	Direction   string `json:"direction"`
	AmountCents int64  `json:"amount_cents"`
	State       string `json:"state"`
}

// MissingItem is an ID of the source the cash book should have but lacks.
type MissingItem struct {
	ID  string `json:"id"`
	Rev int    `json:"rev"`
}

// Reconciled is the result of Reconcile.
type Reconciled struct {
	Groups       ReconcileGroups        `json:"groups"`
	GoneItems    AuditList[GoneItem]    `json:"gone_items"`
	MissingItems AuditList[MissingItem] `json:"missing_items"`
}

// EmptyAuditList is a list without items that encodes them as [].
func EmptyAuditList[T any]() AuditList[T] { return AuditList[T]{Items: []T{}} }

// Reconcile puts every (id, rev) of rows (the cash book, one source, one
// year) and of ids (the source, idsEpoch) into exactly one group: one in
// both by the state of its row; one only in rows gone; one only in ids
// not_fetched when the source is in another epoch than the cash book
// (it was restored, the next fetch reads afresh) or its seq lies above
// the cursor, else missing_in_cash. Amounts come from rows only.
func Reconcile(rows []ReconcileRow, cursor int64, epoch *string, ids []SourceID, idsEpoch string) Reconciled {
	out := Reconciled{GoneItems: EmptyAuditList[GoneItem](), MissingItems: EmptyAuditList[MissingItem]()}
	type key struct {
		id  string
		rev int
	}
	listed := make(map[key]bool, len(ids))
	for _, id := range ids {
		listed[key{id.ID, id.Rev}] = true
	}
	known := make(map[key]bool, len(rows))
	g := &out.Groups
	for _, r := range rows {
		k := key{r.ID, r.Rev}
		if known[k] {
			// (source, id, rev) is unique in the table; a caller's
			// duplicate counts once.
			continue
		}
		known[k] = true
		if !listed[k] {
			g.Gone.add(r)
			out.GoneItems.add(GoneItem{N: r.N, Date: r.Date, Kind: r.Kind, Direction: r.Direction, AmountCents: r.AmountCents, State: r.State})
			continue
		}
		switch {
		case r.State == InboxBooked:
			g.Booked.add(r)
		case r.State == InboxMatched:
			g.Matched.add(r)
		case r.State == InboxIgnored && r.Reason != nil && *r.Reason == ReasonBeforeCutoff:
			g.IgnoredCutoff.add(r)
		case r.State == InboxIgnored:
			g.Ignored.add(r)
		case r.State == InboxSuperseded:
			g.Superseded.add(r)
		default:
			// NEW, and anything unknown counts as still to decide.
			g.Open.add(r)
		}
	}
	sameEpoch := epoch != nil && *epoch == idsEpoch
	sorted := slices.Clone(ids)
	slices.SortStableFunc(sorted, func(a, b SourceID) int { return cmp.Compare(a.Seq, b.Seq) })
	for _, id := range sorted {
		k := key{id.ID, id.Rev}
		if known[k] {
			continue
		}
		known[k] = true
		if !sameEpoch || id.Seq > cursor {
			g.NotFetched.Count++
			continue
		}
		g.MissingInCash.Count++
		out.MissingItems.add(MissingItem{ID: id.ID, Rev: id.Rev})
	}
	return out
}
