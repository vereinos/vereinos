package store

import (
	"context"
	"fmt"
)

// NumberReceipt is a receipt in the list of numbers for the audit of the
// books: no donor, no name, no address, no reason of a revocation.
type NumberReceipt struct {
	Number     string      `json:"number"`
	IssuedOn   string      `json:"issued_on"`
	Kind       ReceiptKind `json:"kind"`
	State      string      `json:"state"`
	TotalCents int64       `json:"total_cents"`
	Replaces   *string     `json:"replaces"`
	ReplacedBy *string     `json:"replaced_by"`
}

// NumberGap is a range of numbers without receipt. Explained gaps come
// from a restore: Next is the next number set then (number_floors.floor)
// and SetAt when. An unexplained gap breaks the chain.
type NumberGap struct {
	From      string  `json:"from"`
	To        string  `json:"to"`
	Explained bool    `json:"explained"`
	Next      *string `json:"next"`
	SetAt     *string `json:"set_at"`
}

// NumberRow is one row of the list: a receipt or a gap.
type NumberRow struct {
	Receipt *NumberReceipt `json:"receipt,omitempty"`
	Gap     *NumberGap     `json:"gap,omitempty"`
}

// NumberList is the list of numbers of a year with the state of its
// chain.
type NumberList struct {
	Year  int         `json:"year"`
	Chain ChainResult `json:"chain"`
	Rows  []NumberRow `json:"rows"`
}

// Numbers returns the list of numbers of year: every receipt by number
// with the numbers it replaces and is replaced by, the gaps between them
// and after the last one, and VerifyChain.
func (s *Store) Numbers(ctx context.Context, year int) (NumberList, error) {
	chain, err := s.VerifyChain(ctx, year)
	if err != nil {
		return NumberList{}, err
	}
	ranges, err := readFloors(ctx, s.db, year)
	if err != nil {
		return NumberList{}, err
	}
	out := NumberList{Year: year, Chain: chain, Rows: []NumberRow{}}
	gap := func(from, to int) {
		g := &NumberGap{From: ReceiptNumber(year, from), To: ReceiptNumber(year, to-1)}
		if n, _ := uncovered(from, to, ranges); n < 0 {
			g.Explained = true
			var last *floorRange
			for i, r := range ranges {
				if r.lo < to && r.hi > from && (last == nil || r.hi > last.hi) {
					last = &ranges[i]
				}
			}
			if last != nil {
				next, at := ReceiptNumber(year, last.hi), last.setAt
				g.Next, g.SetAt = &next, &at
			}
		}
		out.Rows = append(out.Rows, NumberRow{Gap: g})
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.seq, r.number, r.issued_on, r.kind, r.state, r.total_cents, o.number, n.number
		FROM receipts r LEFT JOIN receipts o ON o.id = r.replaces_id LEFT JOIN receipts n ON n.replaces_id = r.id
		WHERE r.year = ? ORDER BY r.seq`, year)
	if err != nil {
		return NumberList{}, fmt.Errorf("store: numbers: %w", err)
	}
	defer rows.Close()
	expect := 1
	for rows.Next() {
		var seq int
		var r NumberReceipt
		if err := rows.Scan(&seq, &r.Number, &r.IssuedOn, &r.Kind, &r.State, &r.TotalCents, &r.Replaces, &r.ReplacedBy); err != nil {
			return NumberList{}, fmt.Errorf("store: numbers: %w", err)
		}
		if seq > expect {
			gap(expect, seq)
		}
		out.Rows = append(out.Rows, NumberRow{Receipt: &r})
		expect = seq + 1
	}
	if err := rows.Err(); err != nil {
		return NumberList{}, fmt.Errorf("store: numbers: %w", err)
	}
	top := expect
	for _, r := range ranges {
		top = max(top, r.hi)
	}
	if top > expect {
		gap(expect, top)
	}
	return out, nil
}
