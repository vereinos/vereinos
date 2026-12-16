package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The hints of the audit page ("Zur Durchsicht", docs/finanzen-
// verfahren.md section 13): entries that could even out a difference of a
// cash box outside a count, by fixed rules. A hint is no finding: it
// locks nothing, is computed on every call, never stored, and stays out
// of AuditFacts, so that facts_sha256, the snapshot of a draft and the
// report do not change with the rules.
const (
	// HintCashDifferenceCategory: an income or expense with a line in the
	// category CategoryCashDifference that no count, carry correction or
	// reversal booked.
	HintCashDifferenceCategory = "CASH_DIFFERENCE_CATEGORY"
	// HintTransferBeforeCount: the TRANSFER_OUT half of a transfer from a
	// cash box to another cash box, booked or written at most HintDays
	// before a count of the source in LEDGER mode and written before it.
	HintTransferBeforeCount = "TRANSFER_BEFORE_COUNT"
)

// HintDays is how many days before a count a transfer counts as "before
// the count": a weekend before counting on Monday falls in.
const HintDays = 3

// AuditHint is an entry of "Zur Durchsicht": AmountCents with sign (an
// income positive, an expense or outgoing transfer negative); for
// HintTransferBeforeCount the cash box it went to and the day of the
// earliest count it matches. No sub, no text.
type AuditHint struct {
	Rule        string `json:"rule"`
	DocNo       string `json:"doc_no"`
	AccountID   string `json:"account_id"`
	BookedOn    string `json:"booked_on"`
	AmountCents int64  `json:"amount_cents"`
	ToAccountID string `json:"to_account_id,omitempty"`
	CountedOn   string `json:"counted_on,omitempty"`
}

// seqHint is a hint with the chain_seq of its entry, to merge the rules
// in the order of the chain.
type seqHint struct {
	seq  int64
	hint AuditHint
}

// auditHints computes the hints of year in q: one query per rule, each
// entry at most once, in the order of chain_seq.
func auditHints(ctx context.Context, q querier, year int) (AuditList[AuditHint], error) {
	var all []seqHint
	err := each(ctx, q, `SELECT e.chain_seq, e.doc_no, e.account_id, e.booked_on, CASE e.kind WHEN ? THEN e.amount_cents ELSE -e.amount_cents END
		FROM entries e WHERE e.year = ? AND e.kind IN (?, ?) AND e.reverses_id IS NULL AND e.source <> ?
			AND EXISTS (SELECT 1 FROM entry_lines l JOIN categories c ON c.id = l.category_id WHERE l.entry_id = e.id AND c.key = ?)
			AND NOT EXISTS (SELECT 1 FROM cash_counts k WHERE k.entry_id = e.id)
			AND NOT EXISTS (SELECT 1 FROM carry_corrections k WHERE k.entry_id = e.id)
		ORDER BY e.chain_seq`, func(r *sql.Rows) error {
		v := seqHint{hint: AuditHint{Rule: HintCashDifferenceCategory}}
		if err := r.Scan(&v.seq, &v.hint.DocNo, &v.hint.AccountID, &v.hint.BookedOn, &v.hint.AmountCents); err != nil {
			return err
		}
		all = append(all, v)
		return nil
	}, KindIn, year, KindIn, KindOut, SourceCount, CategoryCashDifference)
	if err != nil {
		return AuditList[AuditHint]{}, err
	}

	// The SQL keeps every count the transfer may match; the day it was
	// written in Europe/Berlin is checked here. A UTC time on or after
	// midnight UTC of counted_on - HintDays - 1 covers every time whose
	// day in Berlin (UTC+1 or +2) is counted_on - HintDays or later. The
	// counts of an entry come earliest first: the first that matches is
	// the one shown.
	last := int64(-1)
	err = each(ctx, q, `SELECT e.chain_seq, e.doc_no, e.account_id, e.booked_on, e.amount_cents, e.created_at, p.account_id, c.counted_on
		FROM entries e
		JOIN entries p ON p.transfer_pair_id = e.transfer_pair_id AND p.kind = ?
		JOIN accounts a ON a.id = p.account_id AND a.kind = ?
		JOIN cash_counts c ON c.account_id = e.account_id AND c.year = e.year AND c.mode = ?
			AND c.counted_on >= e.booked_on AND c.created_at > e.created_at
			AND (e.booked_on >= date(c.counted_on, ?) OR e.created_at >= date(c.counted_on, ?))
		WHERE e.year = ? AND e.kind = ? AND e.reverses_id IS NULL
			AND NOT EXISTS (SELECT 1 FROM cash_box_closings x WHERE x.entry_id = e.id)
		ORDER BY e.chain_seq, c.counted_on, c.created_at, c.id`, func(r *sql.Rows) error {
		v := seqHint{hint: AuditHint{Rule: HintTransferBeforeCount}}
		var created string
		if err := r.Scan(&v.seq, &v.hint.DocNo, &v.hint.AccountID, &v.hint.BookedOn, &v.hint.AmountCents, &created,
			&v.hint.ToAccountID, &v.hint.CountedOn); err != nil {
			return err
		}
		if v.seq == last {
			return nil
		}
		at, err := time.Parse(timeLayout, created)
		if err != nil {
			return err
		}
		counted, _ := parseDay(v.hint.CountedOn)
		from := counted.AddDate(0, 0, -HintDays).Format(time.DateOnly)
		if v.hint.BookedOn < from && retention.Today(at).Format(time.DateOnly) < from {
			return nil
		}
		last = v.seq
		v.hint.AmountCents = -v.hint.AmountCents
		all = append(all, v)
		return nil
	}, KindTransferIn, KindCash, CashLedger, dayOffset(-HintDays), dayOffset(-HintDays-1), year, KindTransferOut)
	if err != nil {
		return AuditList[AuditHint]{}, err
	}

	slices.SortStableFunc(all, func(a, b seqHint) int { return cmp.Compare(a.seq, b.seq) })
	out := AuditList[AuditHint]{Items: []AuditHint{}}
	for _, v := range all {
		out.add(v.hint)
	}
	return out, nil
}

// dayOffset is the modifier of SQLite's date() for n days.
func dayOffset(n int) string {
	return strconv.Itoa(n) + " days"
}
