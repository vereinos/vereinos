package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// The states of ChainResult.
const (
	ChainComplete = "complete"
	ChainBroken   = "broken"
)

// chainVersion is the field v of chainRecord.
const chainVersion = 1

// chainLine is a line in chainRecord.
type chainLine struct {
	LineNo       int     `json:"line_no"`
	Area         string  `json:"area"`
	CategoryID   string  `json:"category_id"`
	CostCenterID *string `json:"cost_center_id"`
	AmountCents  int64   `json:"amount_cents"`
}

// chainRecord is what the hash of an entry covers, in this order.
// created_by_sub and retain_until are not in it: a later decision to
// erase the subject must not break the chain.
type chainRecord struct {
	V              int         `json:"v"`
	ID             string      `json:"id"`
	Year           int         `json:"year"`
	ChainSeq       int         `json:"chain_seq"`
	AccountID      string      `json:"account_id"`
	Number         int         `json:"number"`
	DocNo          string      `json:"doc_no"`
	BookedOn       string      `json:"booked_on"`
	Kind           string      `json:"kind"`
	AmountCents    int64       `json:"amount_cents"`
	Text           string      `json:"text"`
	TransferPairID *string     `json:"transfer_pair_id"`
	ReversesID     *string     `json:"reverses_id"`
	Source         string      `json:"source"`
	ImportID       *string     `json:"import_id"`
	LedgerRef      *string     `json:"ledger_ref"`
	LineKey        *string     `json:"line_key"`
	CreatedAt      string      `json:"created_at"`
	Lines          []chainLine `json:"lines"`
}

// ChainStart is prev_hash of the first entry of year.
func ChainStart(year int) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "vereinos finanzen entry chain v1 %d", year))
	return hex.EncodeToString(sum[:])
}

// entryHash is SHA-256 of prev_hash, "\n" and the JSON of chainRecord.
func entryHash(e Entry) string {
	r := chainRecord{
		V: chainVersion, ID: e.ID, Year: e.Year, ChainSeq: e.ChainSeq, AccountID: e.AccountID, Number: e.Number, DocNo: e.DocNo,
		BookedOn: e.BookedOn, Kind: e.Kind, AmountCents: e.AmountCents, Text: e.Text, TransferPairID: e.TransferPairID,
		ReversesID: e.ReversesID, Source: e.Source, ImportID: e.ImportID, LedgerRef: e.LedgerRef, LineKey: e.LineKey,
		CreatedAt: e.CreatedAt, Lines: []chainLine{},
	}
	for _, l := range e.Lines {
		r.Lines = append(r.Lines, chainLine(l))
	}
	body, err := json.Marshal(r)
	if err != nil {
		panic("store: chain record: " + err.Error()) // only strings, ints and pointers to strings
	}
	h := sha256.New()
	h.Write([]byte(e.PrevHash + "\n"))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// chainTail returns chain_seq and hash of the last entry of year; 0 and
// ChainStart without one.
func chainTail(ctx context.Context, q querier, year int) (seq int, hash string, err error) {
	err = q.QueryRowContext(ctx, `SELECT chain_seq, hash FROM entries WHERE year = ? ORDER BY chain_seq DESC LIMIT 1`, year).Scan(&seq, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ChainStart(year), nil
	}
	if err != nil {
		return 0, "", fmt.Errorf("store: chain tail: %w", err)
	}
	return seq, hash, nil
}

// NumberGap is a range of numbers of an account in the year that no entry
// has. AfterRestore: rows of number_floors explain every number of it
// (the numbers were skipped when a restore was confirmed).
type NumberGap struct {
	AccountID    string `json:"account_id"`
	From         int    `json:"from"`
	To           int    `json:"to"`
	AfterRestore bool   `json:"after_restore"`
}

// ChainResult is VerifyChain of a year. BrokenAt is the chain_seq where
// the chain breaks (nil when complete), Head the hash of the last entry
// (ChainStart without one), Count the number of entries.
type ChainResult struct {
	Year     int         `json:"year"`
	State    string      `json:"state"`
	BrokenAt *int        `json:"broken_at"`
	Head     string      `json:"head"`
	Count    int         `json:"count"`
	Gaps     []NumberGap `json:"gaps"`
}

// VerifyChain checks the entries of year in the order of chain_seq: the
// sequence runs from 1 without gaps, every prev_hash is the hash of the
// entry before (the first: ChainStart), and every hash matches the entry
// with its lines. The first break wins. Gaps lists, per account, the
// numbers no entry has; a gap number_floors explains is AfterRestore and
// does not break the chain either. A year that is no fiscal year is
// ErrYearNotFound.
func (s *Store) VerifyChain(ctx context.Context, year int) (ChainResult, error) {
	var out ChainResult
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := yearState(ctx, tx, year); err != nil {
			return err
		}
		var err error
		out, err = verifyChain(ctx, tx, year)
		return err
	})
	if err != nil {
		return ChainResult{}, err
	}
	return out, nil
}

// verifyChain is VerifyChain in the transaction tx of a known year.
func verifyChain(ctx context.Context, tx *sql.Tx, year int) (ChainResult, error) {
	out := ChainResult{Year: year, State: ChainComplete, Head: ChainStart(year), Gaps: []NumberGap{}}
	entries, err := queryEntries(ctx, tx, `WHERE e.year = ? ORDER BY e.chain_seq`, year)
	if err != nil {
		return ChainResult{}, err
	}
	floors, err := readFloors(ctx, tx, year)
	if err != nil {
		return ChainResult{}, err
	}
	broken := func(seq int) {
		if out.State == ChainComplete {
			out.State, out.BrokenAt = ChainBroken, &seq
		}
	}
	numbers := map[string][]int{}
	var accounts []string
	prev := out.Head
	for i, e := range entries {
		switch {
		case e.ChainSeq != i+1:
			broken(i + 1)
		case e.PrevHash != prev || entryHash(e) != e.Hash:
			broken(e.ChainSeq)
		}
		prev = e.Hash
		if _, ok := numbers[e.AccountID]; !ok {
			accounts = append(accounts, e.AccountID)
		}
		numbers[e.AccountID] = append(numbers[e.AccountID], e.Number)
	}
	out.Head, out.Count = prev, len(entries)
	slices.Sort(accounts)
	for _, a := range accounts {
		ns := numbers[a]
		slices.Sort(ns)
		expect := 1
		for _, n := range ns {
			if n > expect {
				out.Gaps = append(out.Gaps, NumberGap{AccountID: a, From: expect, To: n - 1, AfterRestore: covered(expect, n-1, floors[a])})
			}
			expect = n + 1
		}
	}
	return out, nil
}
