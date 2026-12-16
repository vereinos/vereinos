package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The audit of a fiscal year (F4b, docs/finanzen-verfahren.md section
// 13, Prüfpunkt R13): the facts of the audit page, the drafts of the
// audit note with their signatures and the note itself.

// The results, discharges and states of an audit draft.
const (
	AuditClean    = "CLEAN"
	AuditFindings = "FINDINGS"

	DischargeYes  = "YES"
	DischargeNo   = "NO"
	DischargeNone = "NONE"

	AuditDraftOpen      = "OPEN"
	AuditDraftSigned    = "SIGNED"
	AuditDraftDiscarded = "DISCARDED"
)

const (
	// MaxFindings bounds the findings in characters.
	MaxFindings = 2000
	// MaxDisplayName bounds the name an auditor types when signing.
	MaxDisplayName = 80
	// MaxAuditors bounds auditors_expected (R13-d).
	MaxAuditors = 3
	// MaxAuditList bounds every list of the audit page.
	MaxAuditList = 1000
)

// The sample of an audit (R13-b): drawn at random without replacement
// from every entry of the year when the draft is opened, SamplePercent
// of the entries rounded up, at least SampleMin and at most SampleMax,
// never more than there are.
const (
	SamplePercent = 5
	SampleMin     = 5
	SampleMax     = 25
)

// SampleSize is the size of the sample of a year with n entries.
func SampleSize(n int) int {
	return min(n, max(SampleMin, (n*SamplePercent+99)/100), SampleMax)
}

// AuditorRights are the rights of the module an auditor's session may
// hold besides finanzen.pruefen; the signature records which (R13-c).
var AuditorRights = []string{"finanzen.buchen", "finanzen.abschliessen", "finanzen.bestaetigen", "finanzen.einrichten"}

// bookkeeperActions are the actions of audit_log between January 1st and
// the last closing that bar a person from auditing the year (R13-c);
// AuditorConflict adds every ENTRY_* action.
var bookkeeperActions = []string{AuditCountSaved, AuditAccountChanged, AuditOpeningSet, AuditScopeChanged, AuditRestoreAck, AuditYearClosed}

// changeActions are the actions of audit_log the audit page lists as
// changes.
var changeActions = []string{AuditAccountChanged, AuditScopeChanged, AuditOpeningSet, AuditRestoreAck, AuditSettingsChanged}

var (
	// ErrYearOpen means the year is not closed yet.
	ErrYearOpen = errors.New("store: year open")
	// ErrAudited means the year has an audit note.
	ErrAudited = errors.New("store: year audited")
	// ErrDraftOpen means the year has an open audit draft.
	ErrDraftOpen = errors.New("store: audit draft open")
	// ErrDraftClosed means the audit draft is signed or discarded.
	ErrDraftClosed = errors.New("store: audit draft closed")
	// ErrFactsChanged means the facts of the audit page are no longer the
	// ones seen (facts_sha256) or saved in the draft.
	ErrFactsChanged = errors.New("store: audit facts changed")
	// ErrAlreadySigned means the subject signed the draft already.
	ErrAlreadySigned = errors.New("store: already signed")
	// ErrAuditorIsBookkeeper means the subject kept the books of the year.
	ErrAuditorIsBookkeeper = errors.New("store: auditor is bookkeeper")
)

// AuditList is a list of the audit page: at most MaxAuditList items,
// Count all of them, Truncated when items lacks some.
type AuditList[T any] struct {
	Items     []T  `json:"items"`
	Count     int  `json:"count"`
	Truncated bool `json:"truncated"`
}

func (l *AuditList[T]) add(v T) {
	l.Count++
	if len(l.Items) < MaxAuditList {
		l.Items = append(l.Items, v)
	} else {
		l.Truncated = true
	}
}

// AuditClosing is the last closing of the year; HeadMatches: the head of
// the chain today is the one of the closing.
type AuditClosing struct {
	ID          string `json:"id"`
	ClosedAt    string `json:"closed_at"`
	ChainHead   string `json:"chain_head"`
	EntryCount  int    `json:"entry_count"`
	CountCount  int    `json:"count_count"`
	HeadMatches bool   `json:"head_matches"`
	// CarryDocNos are the entries of the carry corrections the closings
	// of the year booked in year + 1 (F4a-iii); left out while empty, so
	// that facts_sha256 of a year without one stays what it was.
	CarryDocNos []string `json:"carry_doc_nos,omitempty"`
}

// AuditCarryCorrection is a carry correction on January 1st of the year
// with its reason (F4a-iii): AmountCents with sign (an income positive),
// FromCents and ToCents the opening balance before and after.
type AuditCarryCorrection struct {
	DocNo       string `json:"doc_no"`
	AccountID   string `json:"account_id"`
	ClosedYear  int    `json:"closed_year"`
	AmountCents int64  `json:"amount_cents"`
	FromCents   int64  `json:"from_cents"`
	ToCents     int64  `json:"to_cents"`
	Reason      string `json:"reason"`
}

// AuditReversal is a reversal of the year with its reason.
type AuditReversal struct {
	DocNo         string `json:"doc_no"`
	AccountID     string `json:"account_id"`
	BookedOn      string `json:"booked_on"`
	AmountCents   int64  `json:"amount_cents"`
	ReversesDocNo string `json:"reverses_doc_no"`
	Reason        string `json:"reason"`
}

// AuditDifference is a count of a ledger cash box with a difference.
// Witness: the count names a witness; the module records none until
// F3a-ii, so it is always false until then and F4c does not show it
// (concept: witness_sub).
type AuditDifference struct {
	CountID    string  `json:"count_id"`
	AccountID  string  `json:"account_id"`
	CountedOn  string  `json:"counted_on"`
	DiffCents  int64   `json:"diff_cents"`
	Reason     *string `json:"reason"`
	EntryDocNo *string `json:"entry_doc_no"`
	Witness    bool    `json:"witness"`
}

// AuditLate is a late entry: booked on BookedOn, written on WrittenOn
// (Europe/Berlin), Days later. Closing marks a half of the return of a
// cash box closed later than its count, by the row CloseCashBox wrote to
// cash_box_closings (not by the name or state of the box, which may
// change later); it is left out of the JSON while false, so that
// facts_sha256 of a year without one stays what it was.
type AuditLate struct {
	DocNo     string `json:"doc_no"`
	AccountID string `json:"account_id"`
	BookedOn  string `json:"booked_on"`
	WrittenOn string `json:"written_on"`
	Days      int    `json:"days"`
	Closing   bool   `json:"closing,omitempty"`
}

// AuditReopenings are the closings after the first: Count of them and
// when each was made; Requests are the confirmed requests to reopen the
// year, oldest first (F4a-ii). Requests is left out of the JSON while
// empty, so that facts_sha256 of a year never reopened stays what it was
// before F4a-ii (open drafts keep their snapshot).
type AuditReopenings struct {
	Count    int              `json:"count"`
	ClosedAt []string         `json:"closed_at"`
	Requests []AuditReopening `json:"requests,omitempty"`
}

// AuditReopening is a confirmed request to reopen, with its reason,
// without sub.
type AuditReopening struct {
	RequestedAt string `json:"requested_at"`
	Reason      string `json:"reason"`
	ConfirmedAt string `json:"confirmed_at"`
}

// AuditChange is a row of audit_log without sub.
type AuditChange struct {
	At       string `json:"at"`
	Action   string `json:"action"`
	ObjectID string `json:"object_id"`
	Detail   string `json:"detail"`
}

// AuditImport is the imported entries of an account.
type AuditImport struct {
	AccountID string `json:"account_id"`
	Count     int    `json:"count"`
	SumCents  int64  `json:"sum_cents"`
}

// AuditFacts are the facts of the audit page of a year: keys, IDs,
// numbers and days, no texts of the UI (R13-a). Closing is nil before
// the first closing; changes run from January 1st to the last closing
// (to now without one).
type AuditFacts struct {
	Year        int                        `json:"year"`
	Closing     *AuditClosing              `json:"closing"`
	Chain       ChainResult                `json:"chain"`
	Reversals   AuditList[AuditReversal]   `json:"reversals"`
	Differences AuditList[AuditDifference] `json:"differences"`
	Late        AuditList[AuditLate]       `json:"late"`
	Reopenings  AuditReopenings            `json:"reopenings"`
	Changes     AuditList[AuditChange]     `json:"changes"`
	Imports     AuditList[AuditImport]     `json:"imports"`
	// CarryCorrections are left out while empty (see CarryDocNos).
	CarryCorrections []AuditCarryCorrection `json:"carry_corrections,omitempty"`
}

// digest is facts_sha256: SHA-256 of the JSON of f.
func (f AuditFacts) digest() string {
	body, err := json.Marshal(f)
	if err != nil {
		panic("store: audit facts: " + err.Error()) // strings, ints, bools only
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// AuditSample is an entry of the sample; DocNo is filled when it is
// shown, not stored.
type AuditSample struct {
	AccountID string `json:"account_id"`
	Number    int    `json:"number"`
	DocNo     string `json:"doc_no,omitempty"`
}

// AuditSignature is a signature without sub.
type AuditSignature struct {
	DisplayName string   `json:"display_name"`
	HeldRights  []string `json:"held_rights"`
	SignedAt    string   `json:"signed_at"`
}

// AuditDraft is a draft of the audit note with its signatures, oldest
// first; created_by_sub and the sub of the signatures are not shown.
type AuditDraft struct {
	ID               string           `json:"id"`
	Year             int              `json:"year"`
	ClosingID        string           `json:"closing_id"`
	CreatedAt        string           `json:"created_at"`
	AuditedOn        string           `json:"audited_on"`
	Result           string           `json:"result"`
	Findings         *string          `json:"findings"`
	Discharge        string           `json:"discharge"`
	AuditorsExpected int              `json:"auditors_expected"`
	SnapshotSHA256   string           `json:"snapshot_sha256"`
	Sample           []AuditSample    `json:"sample"`
	State            string           `json:"state"`
	Signatures       []AuditSignature `json:"signatures"`
	snapshot         string
	subs             []string
}

// SignedBy reports whether sub signed d.
func (d AuditDraft) SignedBy(sub string) bool { return slices.Contains(d.subs, sub) }

// AuditNote is the audit note of a year (table audits).
type AuditNote struct {
	ID             string           `json:"id"`
	Year           int              `json:"year"`
	AuditDraftID   string           `json:"audit_draft_id"`
	AuditedOn      string           `json:"audited_on"`
	Auditors       []AuditSignature `json:"auditors"`
	Result         string           `json:"result"`
	Findings       *string          `json:"findings"`
	Discharge      string           `json:"discharge"`
	SnapshotSHA256 string           `json:"snapshot_sha256"`
	ChainHead      string           `json:"chain_head"`
	ClosingID      string           `json:"closing_id"`
	CreatedAt      string           `json:"created_at"`
}

// AuditPage is GET /api/years/{year}/audit without the session's part:
// the facts, their hash, the hints (outside the facts and their hash, see
// auditHints), the open draft and the audit note (nil without).
type AuditPage struct {
	AuditFacts
	FactsSHA256 string               `json:"facts_sha256"`
	Hints       AuditList[AuditHint] `json:"hints"`
	Draft       *AuditDraft          `json:"draft"`
	Audit       *AuditNote           `json:"audit"`
}

// AuditDraftInput is what CreateAuditDraft needs.
type AuditDraftInput struct {
	FactsSHA256      string
	AuditedOn        string
	Result           string
	Findings         *string
	Discharge        string
	AuditorsExpected int
}

// validate checks in and returns the findings trimmed.
func (in AuditDraftInput) validate() (*string, error) {
	if _, ok := parseDay(in.AuditedOn); !ok {
		return nil, invalid("audited_on")
	}
	if in.Discharge != DischargeYes && in.Discharge != DischargeNo && in.Discharge != DischargeNone {
		return nil, invalid("discharge")
	}
	if in.AuditorsExpected < 1 || in.AuditorsExpected > MaxAuditors {
		return nil, invalid("auditors_expected")
	}
	switch in.Result {
	case AuditClean:
		if in.Findings != nil && strings.TrimSpace(*in.Findings) != "" {
			return nil, invalid("findings")
		}
		return nil, nil
	case AuditFindings:
		if in.Findings == nil {
			return nil, invalid("findings")
		}
		f, ok := findingsText(*in.Findings)
		if !ok {
			return nil, invalid("findings")
		}
		return &f, nil
	}
	return nil, invalid("result")
}

// findingsText is text with line breaks: "\r\n" becomes "\n", other
// control and format characters are refused.
func findingsText(s string) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	n := utf8.RuneCountInString(s)
	bad := func(r rune) bool { return r != '\n' && unsafeRune(r) }
	if !utf8.ValidString(s) || n < 1 || n > MaxFindings || strings.IndexFunc(s, bad) >= 0 {
		return "", false
	}
	return s, true
}

// heldRights keeps the rights of held that are AuditorRights, in their
// order, never nil.
func heldRights(held []string) []string {
	out := []string{}
	for _, r := range AuditorRights {
		if slices.Contains(held, r) {
			out = append(out, r)
		}
	}
	return out
}

// AuditPage returns the audit page of year; it works for an open year
// too. A year that is no fiscal year is ErrYearNotFound.
func (s *Store) AuditPage(ctx context.Context, year int) (AuditPage, error) {
	var out AuditPage
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := yearState(ctx, tx, year); err != nil {
			return err
		}
		facts, err := s.auditFacts(ctx, tx, year)
		if err != nil {
			return err
		}
		out = AuditPage{AuditFacts: facts, FactsSHA256: facts.digest()}
		if out.Hints, err = auditHints(ctx, tx, year); err != nil {
			return err
		}
		if out.Draft, err = openDraft(ctx, tx, year); err != nil {
			return err
		}
		out.Audit, err = auditNote(ctx, tx, year)
		return err
	})
	if err != nil {
		return AuditPage{}, err
	}
	return out, nil
}

// lastClosing is the last closing of year, nil before the first.
func lastClosing(ctx context.Context, q querier, year int) (*YearClosing, error) {
	closings, err := yearClosings(ctx, q, year)
	if err != nil || len(closings) == 0 {
		return nil, err
	}
	return &closings[len(closings)-1], nil
}

// auditWindow is the part of audit_log the audit of year looks at: from
// January 1st (Europe/Berlin) to before the last closing; end is "" (no
// end) before the first closing. The closing's own rows come after its
// closed_at and stay out. audit_log keeps wall-clock times, so the end is
// the latest closed_at of all closings: with a clock set back before
// closing again, the rows of the reopened year stay in.
func auditWindow(year int, closings []YearClosing) (start, end string) {
	start = formatTime(retention.YearStart(year))
	for _, c := range closings {
		end = max(end, c.ClosedAt)
	}
	return start, end
}

// auditFacts computes the facts of the audit page of the known year in
// tx.
func (s *Store) auditFacts(ctx context.Context, tx *sql.Tx, year int) (AuditFacts, error) {
	out := AuditFacts{Year: year, Reopenings: AuditReopenings{ClosedAt: []string{}}}
	var err error
	if out.Chain, err = verifyChain(ctx, tx, year, s.Today()); err != nil {
		return AuditFacts{}, err
	}
	closings, err := yearClosings(ctx, tx, year)
	if err != nil {
		return AuditFacts{}, err
	}
	var last *YearClosing
	if n := len(closings); n > 0 {
		last = &closings[n-1]
		out.Closing = &AuditClosing{ID: last.ID, ClosedAt: last.ClosedAt, ChainHead: last.ChainHead, EntryCount: last.EntryCount,
			CountCount: last.CountCount, HeadMatches: last.ChainHead == out.Chain.Head}
		for _, c := range closings[1:] {
			out.Reopenings.Count++
			out.Reopenings.ClosedAt = append(out.Reopenings.ClosedAt, c.ClosedAt)
		}
	}

	err = each(ctx, tx, `SELECT requested_at, reason, decided_at FROM year_reopenings WHERE year = ? AND state = ? ORDER BY requested_at, id`,
		func(r *sql.Rows) error {
			var v AuditReopening
			if err := r.Scan(&v.RequestedAt, &v.Reason, &v.ConfirmedAt); err != nil {
				return err
			}
			out.Reopenings.Requests = append(out.Reopenings.Requests, v)
			return nil
		}, year, ReopenConfirmed)
	if err != nil {
		return AuditFacts{}, err
	}

	if out.Closing != nil {
		err = each(ctx, tx, `SELECT e.doc_no FROM carry_corrections c JOIN entries e ON e.id = c.entry_id WHERE c.year = ?
			ORDER BY e.chain_seq`, func(r *sql.Rows) error {
			var docNo string
			if err := r.Scan(&docNo); err != nil {
				return err
			}
			out.Closing.CarryDocNos = append(out.Closing.CarryDocNos, docNo)
			return nil
		}, year)
		if err != nil {
			return AuditFacts{}, err
		}
	}
	err = each(ctx, tx, `SELECT e.doc_no, c.account_id, c.year, c.from_cents - c.to_cents, c.from_cents, c.to_cents, c.reason
		FROM carry_corrections c JOIN entries e ON e.id = c.entry_id WHERE e.year = ? ORDER BY e.chain_seq`, func(r *sql.Rows) error {
		var v AuditCarryCorrection
		if err := r.Scan(&v.DocNo, &v.AccountID, &v.ClosedYear, &v.AmountCents, &v.FromCents, &v.ToCents, &v.Reason); err != nil {
			return err
		}
		out.CarryCorrections = append(out.CarryCorrections, v)
		return nil
	}, year)
	if err != nil {
		return AuditFacts{}, err
	}

	out.Reversals.Items = []AuditReversal{}
	err = each(ctx, tx, `SELECT e.doc_no, e.account_id, e.booked_on, e.amount_cents, o.doc_no, e.text
		FROM entries e JOIN entries o ON o.id = e.reverses_id WHERE e.year = ? ORDER BY e.chain_seq`, func(r *sql.Rows) error {
		var v AuditReversal
		if err := r.Scan(&v.DocNo, &v.AccountID, &v.BookedOn, &v.AmountCents, &v.ReversesDocNo, &v.Reason); err != nil {
			return err
		}
		out.Reversals.add(v)
		return nil
	}, year)
	if err != nil {
		return AuditFacts{}, err
	}

	// An open till counts its takings as the difference: only a ledger
	// cash box has differences.
	out.Differences.Items = []AuditDifference{}
	err = each(ctx, tx, `SELECT c.id, c.account_id, c.counted_on, c.diff_cents, c.reason, d.doc_no
		FROM cash_counts c LEFT JOIN entries d ON d.id = c.entry_id
		WHERE c.year = ? AND c.diff_cents <> 0 AND c.mode = ? ORDER BY c.counted_on, c.created_at, c.id`, func(r *sql.Rows) error {
		var v AuditDifference
		if err := r.Scan(&v.CountID, &v.AccountID, &v.CountedOn, &v.DiffCents, &v.Reason, &v.EntryDocNo); err != nil {
			return err
		}
		out.Differences.add(v)
		return nil
	}, year, CashLedger)
	if err != nil {
		return AuditFacts{}, err
	}

	out.Late.Items = []AuditLate{}
	// Both halves of a return of a closing carry the mark of its
	// TRANSFER_OUT half.
	err = each(ctx, tx, `SELECT e.doc_no, e.account_id, e.booked_on, e.created_at, e.transfer_pair_id IS NOT NULL AND EXISTS (
			SELECT 1 FROM cash_box_closings c JOIN entries o ON o.id = c.entry_id WHERE o.transfer_pair_id = e.transfer_pair_id)
		FROM entries e WHERE e.year = ? AND e.late = 1 ORDER BY e.chain_seq`,
		func(r *sql.Rows) error {
			var v AuditLate
			var created string
			if err := r.Scan(&v.DocNo, &v.AccountID, &v.BookedOn, &created, &v.Closing); err != nil {
				return err
			}
			at, err := time.Parse(timeLayout, created)
			if err != nil {
				return err
			}
			booked, _ := parseDay(v.BookedOn)
			written := retention.Today(at)
			v.WrittenOn, v.Days = written.Format(time.DateOnly), int(written.Sub(booked).Hours()/24)
			out.Late.add(v)
			return nil
		}, year)
	if err != nil {
		return AuditFacts{}, err
	}

	start, end := auditWindow(year, closings)
	out.Changes.Items = []AuditChange{}
	err = each(ctx, tx, `SELECT at, action, object_id, detail FROM audit_log
		WHERE at >= ? AND (? = '' OR at < ?) AND action IN (`+placeholders(len(changeActions))+`) ORDER BY at, id`,
		func(r *sql.Rows) error {
			var v AuditChange
			if err := r.Scan(&v.At, &v.Action, &v.ObjectID, &v.Detail); err != nil {
				return err
			}
			out.Changes.add(v)
			return nil
		}, append([]any{start, end, end}, anys(changeActions)...)...)
	if err != nil {
		return AuditFacts{}, err
	}

	out.Imports.Items = []AuditImport{}
	err = each(ctx, tx, `SELECT account_id, count(*), sum(amount_cents) FROM entries WHERE year = ? AND source = ?
		GROUP BY account_id ORDER BY account_id`, func(r *sql.Rows) error {
		var v AuditImport
		if err := r.Scan(&v.AccountID, &v.Count, &v.SumCents); err != nil {
			return err
		}
		out.Imports.add(v)
		return nil
	}, year, SourceImport)
	if err != nil {
		return AuditFacts{}, err
	}
	return out, nil
}

// each runs q with args and calls fn for every row.
func each(ctx context.Context, q querier, query string, fn func(*sql.Rows) error, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("store: audit facts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return fmt.Errorf("store: audit facts: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: audit facts: %w", err)
	}
	return nil
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func anys(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// AuditorConflict reports whether sub kept the books of year and so may
// not audit it (R13-c): it booked an entry of the year (any source,
// imports too), counted a cash box in it, closed it, or wrote a row of
// ENTRY_*, COUNT_SAVED, ACCOUNT_CHANGED, OPENING_SET, SCOPE_CHANGED,
// RESTORE_ACK or YEAR_CLOSED to audit_log from January 1st to before
// the last closing. Setting an opening balance of the year by hand bars
// at any time, before January 1st too (OpenYear allows the next year):
// opening_balances while set_by_sub is kept, audit_log after /vos/erase
// cleared it. A carried balance is the closing of the year before and
// bars no one. A witness of a count is no bookkeeper.
func (s *Store) AuditorConflict(ctx context.Context, year int, sub string) (bool, error) {
	var out bool
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := yearState(ctx, tx, year); err != nil {
			return err
		}
		var err error
		out, err = auditorConflict(ctx, tx, year, sub)
		return err
	})
	return out, err
}

func auditorConflict(ctx context.Context, q querier, year int, sub string) (bool, error) {
	closings, err := yearClosings(ctx, q, year)
	if err != nil {
		return false, err
	}
	start, end := auditWindow(year, closings)
	args := append([]any{year, sub, start, end, end, OpeningManual, AuditOpeningSet, DetailCarried}, anys(bookkeeperActions)...)
	var conflict bool
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entries WHERE year = ?1 AND created_by_sub = ?2)
		OR EXISTS (SELECT 1 FROM cash_counts WHERE year = ?1 AND counted_by_sub = ?2)
		OR EXISTS (SELECT 1 FROM year_closings WHERE year = ?1 AND closed_by_sub = ?2)
		OR EXISTS (SELECT 1 FROM opening_balances WHERE year = ?1 AND set_by_sub = ?2 AND source = ?6)
		OR EXISTS (SELECT 1 FROM audit_log WHERE sub = ?2 AND action = ?7 AND detail <> ?8 AND object_id LIKE '%:' || ?1)
		OR EXISTS (SELECT 1 FROM audit_log WHERE sub = ?2 AND at >= ?3 AND (?4 = '' OR at < ?5)
			AND (action GLOB 'ENTRY_*' OR action IN (`+numbered(9, len(bookkeeperActions))+`)))`, args...).Scan(&conflict)
	if err != nil {
		return false, fmt.Errorf("store: auditor conflict: %w", err)
	}
	return conflict, nil
}

// numbered is "?from, ?from+1, …" for n parameters.
func numbered(from, n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = "?" + strconv.Itoa(from+i)
	}
	return strings.Join(parts, ", ")
}

// Audited reports whether year has an audit note. Reopening checks the
// same inside its own transaction (reopenBlock).
func (s *Store) Audited(ctx context.Context, year int) (bool, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM audits WHERE year = ?)`, year).Scan(&found); err != nil {
		return false, fmt.Errorf("store: audited: %w", err)
	}
	return found, nil
}

// CreateAuditDraft opens the draft of the audit note of year as sub with
// the rights held, in one immediate transaction: the year closed, no
// restore pending, no audit note and no open draft, audited_on between
// the day of the last closing and today, sub no bookkeeper of the year
// and the facts still in.FactsSHA256. It saves the facts as snapshot,
// draws the sample and writes AUDIT_DRAFT/CREATED.
//
// Errors: ErrInvalid, ErrYearNotFound, ErrYearOpen, ErrRestoreUnconfirmed,
// ErrAudited, ErrDraftOpen, ErrAuditorIsBookkeeper, ErrFactsChanged.
func (s *Store) CreateAuditDraft(ctx context.Context, year int, in AuditDraftInput, sub string) (AuditDraft, error) {
	findings, err := in.validate()
	if err != nil {
		return AuditDraft{}, err
	}
	var out AuditDraft
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		state, err := yearState(ctx, tx, year)
		if err != nil {
			return err
		}
		if state != YearClosed {
			return ErrYearOpen
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		if note, err := auditNote(ctx, tx, year); err != nil {
			return err
		} else if note != nil {
			return ErrAudited
		}
		if d, err := openDraft(ctx, tx, year); err != nil {
			return err
		} else if d != nil {
			return ErrDraftOpen
		}
		last, err := lastClosing(ctx, tx, year)
		if err != nil {
			return err
		}
		if last == nil {
			return ErrYearOpen
		}
		closedAt, err := time.Parse(timeLayout, last.ClosedAt)
		if err != nil {
			return fmt.Errorf("store: closed_at: %w", err)
		}
		audited, _ := parseDay(in.AuditedOn)
		if audited.Before(retention.Today(closedAt)) || audited.After(s.Today()) {
			return invalid("audited_on")
		}
		if conflict, err := auditorConflict(ctx, tx, year, sub); err != nil {
			return err
		} else if conflict {
			return ErrAuditorIsBookkeeper
		}
		facts, err := s.auditFacts(ctx, tx, year)
		if err != nil {
			return err
		}
		digest := facts.digest()
		if in.FactsSHA256 != digest {
			return ErrFactsChanged
		}
		sample, err := drawSample(ctx, tx, year)
		if err != nil {
			return err
		}
		snapshot, err := json.Marshal(facts)
		if err != nil {
			return fmt.Errorf("store: audit draft: %w", err)
		}
		sampleJSON, err := json.Marshal(sample)
		if err != nil {
			return fmt.Errorf("store: audit draft: %w", err)
		}
		out = AuditDraft{ID: s.newID(), Year: year, ClosingID: last.ID, CreatedAt: formatTime(s.now()), AuditedOn: in.AuditedOn,
			Result: in.Result, Findings: findings, Discharge: in.Discharge, AuditorsExpected: in.AuditorsExpected,
			SnapshotSHA256: digest, Sample: sample, State: AuditDraftOpen, Signatures: []AuditSignature{}}
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_drafts (id, year, closing_id, created_by_sub, created_at, audited_on, result, findings,
				discharge, auditors_expected, snapshot, snapshot_sha256, sample, state, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			out.ID, year, out.ClosingID, nullable(sub), out.CreatedAt, out.AuditedOn, out.Result, out.Findings, out.Discharge,
			out.AuditorsExpected, string(snapshot), digest, string(sampleJSON), out.State, retention.RecordRetainUntil(year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: audit draft: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditDraftChanged, out.ID, DetailCreated); err != nil {
			return err
		}
		return docNos(ctx, tx, year, out.Sample)
	})
	if err != nil {
		return AuditDraft{}, err
	}
	return out, nil
}

// drawSample draws SampleSize entries of year with crypto/rand, without
// replacement, sorted by account and number.
func drawSample(ctx context.Context, q querier, year int) ([]AuditSample, error) {
	var all []AuditSample
	err := each(ctx, q, `SELECT account_id, number FROM entries WHERE year = ? ORDER BY chain_seq`, func(r *sql.Rows) error {
		var v AuditSample
		if err := r.Scan(&v.AccountID, &v.Number); err != nil {
			return err
		}
		all = append(all, v)
		return nil
	}, year)
	if err != nil {
		return nil, err
	}
	n := SampleSize(len(all))
	// A partial Fisher-Yates shuffle: the first n are the sample.
	for i := range n {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(len(all)-i)))
		if err != nil {
			return nil, fmt.Errorf("store: sample: %w", err)
		}
		k := i + int(j.Int64())
		all[i], all[k] = all[k], all[i]
	}
	out := slices.Clone(all[:n])
	slices.SortFunc(out, func(a, b AuditSample) int {
		if c := strings.Compare(a.AccountID, b.AccountID); c != 0 {
			return c
		}
		return a.Number - b.Number
	})
	if out == nil {
		out = []AuditSample{}
	}
	return out, nil
}

// docNos fills the document numbers of sample from the codes of the
// accounts (fixed, accounts are never deleted).
func docNos(ctx context.Context, q querier, year int, sample []AuditSample) error {
	codes := map[string]string{}
	for i, e := range sample {
		code, ok := codes[e.AccountID]
		if !ok {
			if err := q.QueryRowContext(ctx, `SELECT code FROM accounts WHERE id = ?`, e.AccountID).Scan(&code); err != nil {
				return fmt.Errorf("store: sample: %w", err)
			}
			codes[e.AccountID] = code
		}
		sample[i].DocNo = fmt.Sprintf("%s-%04d-%04d", code, year, e.Number)
	}
	return nil
}

const auditDraftColumns = `id, year, closing_id, created_at, audited_on, result, findings, discharge, auditors_expected, snapshot, snapshot_sha256, sample, state`

// readDraft reads the draft of the row query with its signatures; nil
// without one.
func readDraft(ctx context.Context, q querier, where string, args ...any) (*AuditDraft, error) {
	var d AuditDraft
	var sample string
	err := q.QueryRowContext(ctx, `SELECT `+auditDraftColumns+` FROM audit_drafts `+where, args...).Scan(&d.ID, &d.Year, &d.ClosingID,
		&d.CreatedAt, &d.AuditedOn, &d.Result, &d.Findings, &d.Discharge, &d.AuditorsExpected, &d.snapshot, &d.SnapshotSHA256, &sample, &d.State)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: audit draft: %w", err)
	}
	if err := json.Unmarshal([]byte(sample), &d.Sample); err != nil {
		return nil, fmt.Errorf("store: audit sample: %w", err)
	}
	if err := docNos(ctx, q, d.Year, d.Sample); err != nil {
		return nil, err
	}
	d.Signatures = []AuditSignature{}
	err = each(ctx, q, `SELECT sub, display_name, held_rights, signed_at FROM audit_signatures WHERE audit_draft_id = ? ORDER BY signed_at, sub`,
		func(r *sql.Rows) error {
			var sig AuditSignature
			var sub, rights string
			if err := r.Scan(&sub, &sig.DisplayName, &rights, &sig.SignedAt); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(rights), &sig.HeldRights); err != nil {
				return err
			}
			d.subs = append(d.subs, sub)
			d.Signatures = append(d.Signatures, sig)
			return nil
		}, d.ID)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// openDraft is the open draft of year, nil without one.
func openDraft(ctx context.Context, q querier, year int) (*AuditDraft, error) {
	return readDraft(ctx, q, `WHERE year = ? AND state = ?`, year, AuditDraftOpen)
}

// AuditDraft returns the draft id in any state; ErrNotFound without it.
func (s *Store) AuditDraft(ctx context.Context, id string) (AuditDraft, error) {
	d, err := readDraft(ctx, s.db, `WHERE id = ?`, id)
	if err != nil {
		return AuditDraft{}, err
	}
	if d == nil {
		return AuditDraft{}, ErrNotFound
	}
	return *d, nil
}

// auditNote is the audit note of year, nil without one.
func auditNote(ctx context.Context, q querier, year int) (*AuditNote, error) {
	var n AuditNote
	var auditors string
	err := q.QueryRowContext(ctx, `SELECT id, year, audit_draft_id, audited_on, auditors, result, findings, discharge, snapshot_sha256,
			chain_head, closing_id, created_at FROM audits WHERE year = ?`, year).Scan(&n.ID, &n.Year, &n.AuditDraftID, &n.AuditedOn, &auditors,
		&n.Result, &n.Findings, &n.Discharge, &n.SnapshotSHA256, &n.ChainHead, &n.ClosingID, &n.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: audit note: %w", err)
	}
	if err := json.Unmarshal([]byte(auditors), &n.Auditors); err != nil {
		return nil, fmt.Errorf("store: audit note: %w", err)
	}
	return &n, nil
}

// SignAuditDraft signs the draft id as sub under displayName with the
// rights held, in one immediate transaction: the draft open, no restore
// pending, sub not signed yet and no bookkeeper of the year, the facts
// still those of the snapshot. It writes AUDIT_SIGNED/SIGNED; the
// auditors_expected-th signature also writes the audit note, sets the
// draft SIGNED and writes AUDIT_SIGNED/COMPLETED. It returns the draft
// and the note (nil until the last signature).
//
// Errors: ErrInvalid (display name), ErrNotFound, ErrDraftClosed,
// ErrRestoreUnconfirmed, ErrAlreadySigned, ErrAuditorIsBookkeeper,
// ErrFactsChanged.
func (s *Store) SignAuditDraft(ctx context.Context, id, displayName string, held []string, sub string) (AuditDraft, *AuditNote, error) {
	name, ok := text(displayName, 1, MaxDisplayName)
	if !ok {
		return AuditDraft{}, nil, invalid("display_name")
	}
	var draft AuditDraft
	var note *AuditNote
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		d, err := readDraft(ctx, tx, `WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if d == nil {
			return ErrNotFound
		}
		if d.State != AuditDraftOpen {
			return ErrDraftClosed
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		if d.SignedBy(sub) {
			return ErrAlreadySigned
		}
		if conflict, err := auditorConflict(ctx, tx, d.Year, sub); err != nil {
			return err
		} else if conflict {
			return ErrAuditorIsBookkeeper
		}
		facts, err := s.auditFacts(ctx, tx, d.Year)
		if err != nil {
			return err
		}
		if facts.digest() != d.SnapshotSHA256 {
			return ErrFactsChanged
		}
		sig := AuditSignature{DisplayName: name, HeldRights: heldRights(held), SignedAt: formatTime(s.now())}
		rights, err := json.Marshal(sig.HeldRights)
		if err != nil {
			return fmt.Errorf("store: sign: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_signatures (audit_draft_id, sub, display_name, held_rights, signed_at) VALUES (?, ?, ?, ?, ?)`,
			d.ID, sub, sig.DisplayName, string(rights), sig.SignedAt); err != nil {
			return fmt.Errorf("store: sign: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditSigned, d.ID, DetailSigned); err != nil {
			return err
		}
		d.Signatures, d.subs = append(d.Signatures, sig), append(d.subs, sub)
		if len(d.Signatures) == d.AuditorsExpected {
			if note, err = s.completeAudit(ctx, tx, d, facts); err != nil {
				return err
			}
			if err := s.audit(ctx, tx, sub, AuditSigned, d.ID, DetailCompleted); err != nil {
				return err
			}
		}
		draft = *d
		return nil
	})
	if err != nil {
		return AuditDraft{}, nil, err
	}
	return draft, note, nil
}

// completeAudit writes the audit note of the fully signed draft d and
// sets d SIGNED.
func (s *Store) completeAudit(ctx context.Context, tx *sql.Tx, d *AuditDraft, facts AuditFacts) (*AuditNote, error) {
	if facts.Closing == nil || facts.Closing.ID != d.ClosingID {
		return nil, ErrFactsChanged
	}
	n := &AuditNote{ID: s.newID(), Year: d.Year, AuditDraftID: d.ID, AuditedOn: d.AuditedOn, Auditors: d.Signatures, Result: d.Result,
		Findings: d.Findings, Discharge: d.Discharge, SnapshotSHA256: d.SnapshotSHA256, ChainHead: facts.Closing.ChainHead,
		ClosingID: d.ClosingID, CreatedAt: formatTime(s.now())}
	auditors, err := json.Marshal(n.Auditors)
	if err != nil {
		return nil, fmt.Errorf("store: audit note: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audits (id, year, audit_draft_id, audited_on, auditors, result, findings, discharge,
			snapshot_sha256, chain_head, closing_id, created_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.Year, n.AuditDraftID, n.AuditedOn, string(auditors), n.Result, n.Findings, n.Discharge, n.SnapshotSHA256, n.ChainHead,
		n.ClosingID, n.CreatedAt, retention.RecordRetainUntil(n.Year).Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("store: audit note: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE audit_drafts SET state = ? WHERE id = ?`, AuditDraftSigned, d.ID); err != nil {
		return nil, fmt.Errorf("store: audit note: %w", err)
	}
	d.State = AuditDraftSigned
	return n, nil
}

// DiscardAuditDraft discards the open draft id as sub and writes
// AUDIT_DRAFT/DISCARDED; its signatures stay. Errors: ErrNotFound,
// ErrAudited (the year has its note), ErrDraftClosed,
// ErrAuditorIsBookkeeper (the audited may not stop the audit, R13-c).
func (s *Store) DiscardAuditDraft(ctx context.Context, id, sub string) (AuditDraft, error) {
	var out AuditDraft
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		d, err := readDraft(ctx, tx, `WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if d == nil {
			return ErrNotFound
		}
		if note, err := auditNote(ctx, tx, d.Year); err != nil {
			return err
		} else if note != nil {
			return ErrAudited
		}
		if d.State != AuditDraftOpen {
			return ErrDraftClosed
		}
		if conflict, err := auditorConflict(ctx, tx, d.Year, sub); err != nil {
			return err
		} else if conflict {
			return ErrAuditorIsBookkeeper
		}
		if _, err := tx.ExecContext(ctx, `UPDATE audit_drafts SET state = ? WHERE id = ?`, AuditDraftDiscarded, d.ID); err != nil {
			return fmt.Errorf("store: discard audit draft: %w", err)
		}
		d.State = AuditDraftDiscarded
		out = *d
		return s.audit(ctx, tx, sub, AuditDraftChanged, d.ID, DetailDiscarded)
	})
	if err != nil {
		return AuditDraft{}, err
	}
	return out, nil
}

// AuditReport is what the report of an audit prints: the note of the
// year, or a draft (Draft true) with its signatures so far. Facts are
// the snapshot of the draft.
type AuditReport struct {
	Draft            bool
	Year             int
	AuditedOn        string
	ClosedAt         string
	ChainHead        string
	EntryCount       int
	CountCount       int
	Facts            AuditFacts
	Sample           []AuditSample
	Result           string
	Findings         *string
	Discharge        string
	AuditorsExpected int
	Auditors         []AuditSignature
	// Reconciliation is the state recorded for the closing of the draft
	// no later than the draft was opened (F8-iv-b); nil without one.
	Reconciliation *AuditReconciliation
}

// AuditDraftReport is the report of the draft id; ErrNotFound without
// it.
func (s *Store) AuditDraftReport(ctx context.Context, id string) (AuditReport, error) {
	var out AuditReport
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		d, err := readDraft(ctx, tx, `WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if d == nil {
			return ErrNotFound
		}
		out, err = auditReport(ctx, tx, d, d.ClosingID, d.Signatures)
		out.Draft = true
		return err
	})
	return out, err
}

// YearAuditReport is the report of the audit note of year; ErrNotFound
// without one.
func (s *Store) YearAuditReport(ctx context.Context, year int) (AuditReport, error) {
	var out AuditReport
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		n, err := auditNote(ctx, tx, year)
		if err != nil {
			return err
		}
		if n == nil {
			return ErrNotFound
		}
		d, err := readDraft(ctx, tx, `WHERE id = ?`, n.AuditDraftID)
		if err != nil {
			return err
		}
		if d == nil {
			return ErrNotFound
		}
		out, err = auditReport(ctx, tx, d, n.ClosingID, n.Auditors)
		out.ChainHead = n.ChainHead
		return err
	})
	return out, err
}

func auditReport(ctx context.Context, q querier, d *AuditDraft, closingID string, auditors []AuditSignature) (AuditReport, error) {
	out := AuditReport{Year: d.Year, AuditedOn: d.AuditedOn, Sample: d.Sample, Result: d.Result, Findings: d.Findings, Discharge: d.Discharge,
		AuditorsExpected: d.AuditorsExpected, Auditors: auditors}
	if err := json.Unmarshal([]byte(d.snapshot), &out.Facts); err != nil {
		return AuditReport{}, fmt.Errorf("store: audit snapshot: %w", err)
	}
	err := q.QueryRowContext(ctx, `SELECT closed_at, chain_head, entry_count, count_count FROM year_closings WHERE id = ?`, closingID).
		Scan(&out.ClosedAt, &out.ChainHead, &out.EntryCount, &out.CountCount)
	if err != nil {
		return AuditReport{}, fmt.Errorf("store: audit report: %w", err)
	}
	// Both times are formatTime: as strings they sort as times.
	out.Reconciliation, err = recordedReconciliation(ctx, q, `WHERE year = ? AND closing_id = ? AND recorded_at <= ?`, d.Year, closingID, d.CreatedAt)
	if err != nil {
		return AuditReport{}, err
	}
	return out, nil
}

// AuditsBy reports whether sub signed an audit draft that is still kept:
// /vos/erase names audit_signatures and audits in retained then.
func (s *Store) AuditsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM audit_signatures WHERE sub = ?)`, sub).Scan(&found); err != nil {
		return false, fmt.Errorf("store: audits by: %w", err)
	}
	return found, nil
}
