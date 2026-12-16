package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The ledger inbox (F8-i): sources of booking suggestions (vos-ledger.v1)
// with their cutoff and cursor, and every entry they delivered as a
// proposal. Nothing here books; the decisions are in inboxdecide.go
// (F8-ii).

var (
	// ErrAlreadyConnected means the source is connected already.
	ErrAlreadyConnected = errors.New("store: source already connected")
	// ErrNoOpenYear means there is no open fiscal year to place a cutoff in.
	ErrNoOpenYear = errors.New("store: no open year")
	// ErrInvalidCutoff means the cutoff lies outside January 1st of the
	// earliest open year and December 31st of the latest year.
	ErrInvalidCutoff = errors.New("store: invalid cutoff")
	// ErrTooManySources means MaxLedgerSources are connected.
	ErrTooManySources = errors.New("store: too many sources")
	// ErrInboxMoved means the cursor or epoch of a source changed since
	// the page was asked for (a confirmed restore in between): the page
	// is dropped, the next fetch reads afresh.
	ErrInboxMoved = errors.New("store: source cursor moved")
)

// MaxLedgerSources is the most sources the treasury connects.
const MaxLedgerSources = 20

// The states of a row of ledger_inbox.
const (
	InboxNew        = "NEW"
	InboxBooked     = "BOOKED"
	InboxMatched    = "MATCHED"
	InboxIgnored    = "IGNORED"
	InboxSuperseded = "SUPERSEDED"
)

// The reasons the fetch sets.
const (
	ReasonBeforeCutoff = "before_cutoff"
	ReasonNewRev       = "new_rev"
	ReasonOldRev       = "old_rev"
	ReasonReversed     = "reversed"
)

// The last errors of a source.
const (
	SourceInvalid     = "invalid"
	SourceUnavailable = "unavailable"
	SourceMissing     = "missing"
	// SourceStorage: the treasury could not store what the source
	// delivered (its own database), no fault of the source.
	SourceStorage = "storage"
)

// The audit of the inbox: no amounts, no texts.
const (
	// AuditInboxSource: object the module, detail CONNECTED, RESET,
	// CUTOFF (F8-ii-b) or DISCONNECTED (F8-ii-d).
	AuditInboxSource = "INBOX_SOURCE"
	// AuditInboxFetched: object the module, detail STORED; once per fetch
	// of a source that stored at least one new row.
	AuditInboxFetched = "INBOX_FETCHED"
	// AuditInboxConflict: object <module>/<id>/<rev>, detail CONFLICT.
	AuditInboxConflict = "INBOX_CONFLICT"

	DetailConnected = "CONNECTED"
	DetailReset     = "RESET"
	DetailStored    = "STORED"
	DetailConflict  = "CONFLICT"
)

// maxSourceID keeps <module>/<id>/<rev> of INBOX_CONFLICT within the 64
// characters of audit_log.object_id: 36 for the id, 4 for rev, 2 slashes.
const maxSourceID = 22

var (
	sourcePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	kindPattern     = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)*$`)
	categoryPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	sepaPattern     = regexp.MustCompile(`^[A-Za-z0-9/?:().,'+ -]{1,35}$`)
	lineKeyPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	docRefPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	epochPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
)

// ValidSourceID reports whether module may be connected: a module ID
// short enough for the audit object of a conflict.
func ValidSourceID(module string) bool {
	return sourcePattern.MatchString(module) && len(module) <= maxSourceID
}

// BankRef is bank_ref of vos-ledger.v1: SEPA identifiers of the batch and
// the key of the bank line, no account.
type BankRef struct {
	MsgID      string `json:"msg_id,omitempty"`
	PmtInfID   string `json:"pmt_inf_id,omitempty"`
	EndToEndID string `json:"end_to_end_id,omitempty"`
	LineKey    string `json:"line_key,omitempty"`
}

// LedgerEntry is an entry of vos-ledger.v1 without seq, in the fixed
// order of its canonical JSON (Canonical).
type LedgerEntry struct {
	ID           string   `json:"id"`
	Rev          int      `json:"rev"`
	Kind         string   `json:"kind"`
	Date         string   `json:"date"`
	Direction    string   `json:"direction"`
	AmountCents  int64    `json:"amount_cents"`
	AccountHint  string   `json:"account_hint"`
	AreaHint     string   `json:"area_hint,omitempty"`
	CategoryHint string   `json:"category_hint,omitempty"`
	Text         string   `json:"text"`
	Count        int      `json:"count"`
	BankRef      *BankRef `json:"bank_ref,omitempty"`
	Reverses     string   `json:"reverses,omitempty"`
	DocRef       string   `json:"doc_ref,omitempty"`
}

// Canonical is the JSON of e the content hash is taken over, and its
// SHA-256 in hex.
func (e LedgerEntry) Canonical() ([]byte, string) {
	raw, err := json.Marshal(e)
	if err != nil {
		// Strings and integers only: Marshal does not fail.
		panic("store: canonical entry: " + err.Error())
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

// maxSeq is the highest seq and head of vos-ledger.v1 (2^53 - 1).
const maxSeq = 1<<53 - 1

// latestEntryDate is the latest day of an entry on today: December 31st
// of the next year. The feeds date entries by payment or collection day,
// a collection at most weeks ahead; a later day would also put
// retain_until past the year 9999.
func latestEntryDate(today time.Time) string {
	return fmt.Sprintf("%04d-12-31", today.Year()+1)
}

// valid checks e against vos-ledger.v1 once more: the fetch validated the
// page, the store does not rely on it. latest is latestEntryDate.
func (e LedgerEntry) valid(latest string) bool {
	textOK := utf8.ValidString(e.Text) && e.Text != "" && utf8.RuneCountInString(e.Text) <= 140 &&
		!strings.ContainsFunc(e.Text, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf) })
	_, dateErr := time.Parse(time.DateOnly, e.Date)
	switch {
	case !uuidPattern.MatchString(e.ID), e.Rev < 1, e.Rev > 1000, len(e.Kind) > 64, !kindPattern.MatchString(e.Kind),
		dateErr != nil, e.Date > latest, e.Direction != "IN" && e.Direction != "OUT", e.AmountCents < 1, e.AmountCents > 100_000_000_000,
		e.AccountHint != "BANK" && e.AccountHint != "CASH", !textOK, e.Count < 1, e.Count > 1_000_000:
		return false
	case e.AreaHint != "" && e.AreaHint != "IDEELL" && e.AreaHint != "VV" && e.AreaHint != "ZB" && e.AreaHint != "WGB",
		e.CategoryHint != "" && !categoryPattern.MatchString(e.CategoryHint),
		e.Reverses != "" && (!uuidPattern.MatchString(e.Reverses) || e.Reverses == e.ID),
		e.DocRef != "" && !docRefPattern.MatchString(e.DocRef):
		return false
	}
	if b := e.BankRef; b != nil {
		if *b == (BankRef{}) {
			return false
		}
		for _, v := range []string{b.MsgID, b.PmtInfID, b.EndToEndID} {
			if v != "" && !sepaPattern.MatchString(v) {
				return false
			}
		}
		if b.LineKey != "" && !lineKeyPattern.MatchString(b.LineKey) {
			return false
		}
	}
	return true
}

// LedgerSource is a connected source with its state. Counts are its rows
// per state, Conflicts its rows with a conflict not yet decided.
type LedgerSource struct {
	Module       string         `json:"module"`
	CutoffOn     string         `json:"cutoff_on"`
	ConnectedAt  string         `json:"connected_at"`
	Cursor       int64          `json:"cursor"`
	Head         int64          `json:"head"`
	Epoch        *string        `json:"-"`
	LastOKAt     *string        `json:"last_ok_at"`
	LastError    *string        `json:"last_error"`
	Failures     int            `json:"failures"`
	FailingSince *string        `json:"failing_since"`
	NotifiedAt   *string        `json:"notified_at"`
	ResetAt      *string        `json:"reset_at"`
	Counts       map[string]int `json:"counts"`
	Conflicts    int            `json:"conflicts"`
	// CutoffFixed: a row is BOOKED or MATCHED, the cutoff stays (F8-ii-b;
	// set by LedgerSources).
	CutoffFixed bool `json:"cutoff_fixed"`
	// DisconnectedAt is set while the source is disconnected (F8-ii-d).
	DisconnectedAt *string `json:"disconnected_at"`
}

const sourceColumns = `module, cutoff_on, connected_at, cursor, head, epoch, last_ok_at, last_error, failures, failing_since, notified_at, reset_at,
	disconnected_at`

func scanSource(row interface{ Scan(...any) error }) (LedgerSource, error) {
	var s LedgerSource
	err := row.Scan(&s.Module, &s.CutoffOn, &s.ConnectedAt, &s.Cursor, &s.Head, &s.Epoch, &s.LastOKAt, &s.LastError,
		&s.Failures, &s.FailingSince, &s.NotifiedAt, &s.ResetAt, &s.DisconnectedAt)
	return s, err
}

// cutoffRange is January 1st of the earliest open year and December 31st
// of the latest year; ErrNoOpenYear without an open year.
func cutoffRange(ctx context.Context, q querier) (from, to string, err error) {
	var first, last sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT (SELECT min(year) FROM fiscal_years WHERE state = 'OPEN'), (SELECT max(year) FROM fiscal_years)`).
		Scan(&first, &last)
	if err != nil {
		return "", "", fmt.Errorf("store: cutoff range: %w", err)
	}
	if !first.Valid {
		return "", "", ErrNoOpenYear
	}
	return fmt.Sprintf("%04d-01-01", first.Int64), fmt.Sprintf("%04d-12-31", last.Int64), nil
}

// CutoffDefault is January 1st of the earliest open year, nil without an
// open year.
func (s *Store) CutoffDefault(ctx context.Context) (*string, error) {
	from, _, err := cutoffRange(ctx, s.db)
	switch {
	case errors.Is(err, ErrNoOpenYear):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &from, nil
}

// ConnectSource connects module (checked against the core by the caller)
// with cutoffOn, by sub, and writes INBOX_SOURCE/CONNECTED. It fetches
// nothing. A disconnected module is connected again (reconnect, F8-ii-d).
// Only sources not disconnected count towards MaxLedgerSources. Errors:
// ErrInvalid (module), ErrInvalidCutoff, ErrRestoreUnconfirmed,
// ErrNoOpenYear, ErrAlreadyConnected, ErrTooManySources.
func (s *Store) ConnectSource(ctx context.Context, module, cutoffOn, sub string) (LedgerSource, error) {
	if !ValidSourceID(module) {
		return LedgerSource{}, invalid("module")
	}
	if d, err := time.Parse(time.DateOnly, cutoffOn); err != nil || d.Format(time.DateOnly) != cutoffOn {
		return LedgerSource{}, ErrInvalidCutoff
	}
	var out LedgerSource
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		from, to, err := cutoffRange(ctx, tx)
		if err != nil {
			return err
		}
		if cutoffOn < from || cutoffOn > to {
			return ErrInvalidCutoff
		}
		var n int
		var exists, disconnected bool
		if err := tx.QueryRowContext(ctx, `SELECT count(CASE WHEN disconnected_at IS NULL THEN 1 END), coalesce(max(module = ?1), 0),
			coalesce(max(module = ?1 AND disconnected_at IS NOT NULL), 0) FROM ledger_sources`, module).Scan(&n, &exists, &disconnected); err != nil {
			return fmt.Errorf("store: sources: %w", err)
		}
		switch {
		case exists && !disconnected:
			return ErrAlreadyConnected
		case n >= MaxLedgerSources:
			return ErrTooManySources
		case disconnected:
			if err := s.reconnect(ctx, tx, module, cutoffOn, sub); err != nil {
				return err
			}
		default:
			if _, err := tx.ExecContext(ctx, `INSERT INTO ledger_sources (module, cutoff_on, connected_by_sub, connected_at) VALUES (?, ?, ?, ?)`,
				module, cutoffOn, nullable(sub), formatTime(s.now())); err != nil {
				return fmt.Errorf("store: connect source: %w", err)
			}
		}
		if err := s.audit(ctx, tx, sub, AuditInboxSource, module, DetailConnected); err != nil {
			return err
		}
		out, err = scanSource(tx.QueryRowContext(ctx, `SELECT `+sourceColumns+` FROM ledger_sources WHERE module = ?`, module))
		if err != nil {
			return fmt.Errorf("store: source: %w", err)
		}
		out.Counts, err = sourceCounts(ctx, tx, module)
		return err
	})
	return out, err
}

// LedgerSources returns every connected source by module, with its
// counts.
func (s *Store) LedgerSources(ctx context.Context) ([]LedgerSource, error) {
	out := []LedgerSource{}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT `+sourceColumns+` FROM ledger_sources ORDER BY module`)
		if err != nil {
			return fmt.Errorf("store: sources: %w", err)
		}
		index := map[string]int{}
		for rows.Next() {
			src, err := scanSource(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("store: sources: %w", err)
			}
			src.Counts = map[string]int{}
			index[src.Module] = len(out)
			out = append(out, src)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("store: sources: %w", err)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: sources: %w", err)
		}
		rows, err = tx.QueryContext(ctx, `SELECT source, state, count(*), count(CASE WHEN conflict_decided_at IS NULL THEN conflict_at END)
			FROM ledger_inbox GROUP BY source, state`)
		if err != nil {
			return fmt.Errorf("store: inbox counts: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var source, state string
			var n, conflicts int
			if err := rows.Scan(&source, &state, &n, &conflicts); err != nil {
				return fmt.Errorf("store: inbox counts: %w", err)
			}
			if i, ok := index[source]; ok {
				out[i].Counts[state] = n
				out[i].Conflicts += conflicts
				out[i].CutoffFixed = out[i].CutoffFixed || state == InboxBooked || state == InboxMatched
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// sourceCounts are the rows of module by state.
func sourceCounts(ctx context.Context, q querier, module string) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT state, count(*) FROM ledger_inbox WHERE source = ? GROUP BY state`, module)
	if err != nil {
		return nil, fmt.Errorf("store: inbox counts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, fmt.Errorf("store: inbox counts: %w", err)
		}
		out[state] = n
	}
	return out, rows.Err()
}

// sourceConnected is nil for a connected module, else ErrNotFound or
// ErrSourceDisconnected.
func sourceConnected(ctx context.Context, q querier, module string) error {
	var disconnected bool
	err := q.QueryRowContext(ctx, `SELECT disconnected_at IS NOT NULL FROM ledger_sources WHERE module = ?`, module).Scan(&disconnected)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("store: source: %w", err)
	case disconnected:
		return ErrSourceDisconnected
	}
	return nil
}

// InboxSummary is what waits in the ledger inbox: proposals still open
// and conflicts not yet decided, over every source.
type InboxSummary struct {
	Open      int `json:"open"`
	Conflicts int `json:"conflicts"`
}

// InboxSummary counts the open proposals and undecided conflicts.
func (s *Store) InboxSummary(ctx context.Context) (InboxSummary, error) {
	var out InboxSummary
	err := s.db.QueryRowContext(ctx, `SELECT count(CASE WHEN state = 'NEW' THEN 1 END),
		count(CASE WHEN conflict_at IS NOT NULL AND conflict_decided_at IS NULL THEN 1 END) FROM ledger_inbox`).Scan(&out.Open, &out.Conflicts)
	if err != nil {
		return InboxSummary{}, fmt.Errorf("store: inbox summary: %w", err)
	}
	return out, nil
}

// LedgerSource returns the connected source module without counts;
// ErrNotFound if it is not connected.
func (s *Store) LedgerSource(ctx context.Context, module string) (LedgerSource, error) {
	src, err := scanSource(s.db.QueryRowContext(ctx, `SELECT `+sourceColumns+` FROM ledger_sources WHERE module = ?`, module))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return LedgerSource{}, ErrNotFound
	case err != nil:
		return LedgerSource{}, fmt.Errorf("store: source: %w", err)
	}
	return src, nil
}

// InboxPage is a validated page of a feed: the entries after After in
// Epoch, up to Cursor (the seq of the last entry, After when empty).
type InboxPage struct {
	Module  string
	Epoch   string
	Head    int64
	After   int64
	Cursor  int64
	Entries []LedgerEntry
}

// PageResult counts what a page did: rows inserted (Stored), of them
// before the cutoff (Ignored), rows that became SUPERSEDED, new
// conflicts. Audited is true when the page wrote INBOX_FETCHED.
type PageResult struct {
	Stored     int
	Ignored    int
	Superseded int
	Conflicts  int
	Audited    bool
}

// StoreInboxPage stores p in one transaction with the cursor, epoch and
// head of its source, which counts as a successful fetch then (failures
// 0). The rules per entry, in this order (docs/finanzen-verfahren.md
// section 17): a known (id, rev) with the same hash changes nothing, with
// another hash it marks the first conflict (INBOX_CONFLICT) and keeps
// state and content; an entry dated before the cutoff comes in IGNORED
// (before_cutoff) and supersedes NEW older revisions; a revision below the
// highest known one comes in SUPERSEDED (old_rev); any other comes in NEW
// and supersedes older NEW or IGNORED revisions (new_rev); a NEW entry
// that reverses a known id none of whose revisions is BOOKED or MATCHED
// cancels out with its NEW revisions (all SUPERSEDED, reversed); if one of
// them is BOOKED or MATCHED, its NEW revisions become SUPERSEDED
// (reversed) and the reversal stays NEW, and a revision of such an id
// that comes after a reversal not superseded comes in SUPERSEDED
// (reversed).
// sub ("" in the daily run) writes INBOX_FETCHED once a page stored a row,
// unless audited says an earlier page of the same fetch did. Errors:
// ErrInvalid (also an entry dated after latestEntryDate), ErrNotFound
// (source), ErrRestoreUnconfirmed, ErrInboxMoved, ErrSourceDisconnected
// (disconnected while the page was fetched: nothing is stored).
func (s *Store) StoreInboxPage(ctx context.Context, p InboxPage, sub string, audited bool) (PageResult, error) {
	if !epochPattern.MatchString(p.Epoch) || p.After < 0 || p.Cursor < p.After || p.Cursor > p.Head || p.Head > maxSeq {
		return PageResult{}, invalid("page")
	}
	latest := latestEntryDate(s.Today())
	for _, e := range p.Entries {
		if !e.valid(latest) {
			return PageResult{}, invalid("entry")
		}
	}
	var res PageResult
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		src, err := scanSource(tx.QueryRowContext(ctx, `SELECT `+sourceColumns+` FROM ledger_sources WHERE module = ?`, p.Module))
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: source: %w", err)
		case src.DisconnectedAt != nil:
			return ErrSourceDisconnected
		case src.Cursor != p.After || (src.Epoch != nil && *src.Epoch != p.Epoch):
			return ErrInboxMoved
		}
		now := formatTime(s.now())
		for _, e := range p.Entries {
			if err := s.storeEntry(ctx, tx, src, e, now, sub, &res); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_sources SET cursor = ?, epoch = ?, head = ?, last_ok_at = ?, last_error = NULL,
			failures = 0, failing_since = NULL, notified_at = NULL WHERE module = ?`, p.Cursor, p.Epoch, p.Head, now, p.Module); err != nil {
			return fmt.Errorf("store: source cursor: %w", err)
		}
		if res.Stored > 0 && !audited {
			res.Audited = true
			return s.audit(ctx, tx, sub, AuditInboxFetched, p.Module, DetailStored)
		}
		return nil
	})
	if err != nil {
		return PageResult{}, err
	}
	return res, nil
}

// supersededUntil is retain_until of a SUPERSEDED row in SQL:
// RecordRetainUntil of the year of its date.
var supersededUntil = fmt.Sprintf(`printf('%%04d-12-31', CAST(substr(date, 1, 4) AS INTEGER) + %d)`, retention.RecordYears)

// storeEntry applies the rules of StoreInboxPage to e. classify in
// inboxcutoff.go applies the same rules to a whole source in memory;
// change both together, TestCutoffLikeFresh keeps them equal.
func (s *Store) storeEntry(ctx context.Context, tx *sql.Tx, src LedgerSource, e LedgerEntry, now, sub string, res *PageResult) error {
	raw, sum := e.Canonical()
	var known string
	var conflict *string
	err := tx.QueryRowContext(ctx, `SELECT payload_sha256, conflict_sha256 FROM ledger_inbox WHERE source = ? AND id = ? AND rev = ?`,
		src.Module, e.ID, e.Rev).Scan(&known, &conflict)
	switch {
	case err == nil:
		if known == sum || conflict != nil {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_inbox SET conflict_sha256 = ?, conflict_payload = ?, conflict_at = ?
			WHERE source = ? AND id = ? AND rev = ?`, sum, string(raw), now, src.Module, e.ID, e.Rev); err != nil {
			return fmt.Errorf("store: inbox conflict: %w", err)
		}
		res.Conflicts++
		return s.audit(ctx, tx, sub, AuditInboxConflict, src.Module+"/"+e.ID+"/"+strconv.Itoa(e.Rev), DetailConflict)
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("store: inbox row: %w", err)
	}

	var maxRev int
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(rev), 0) FROM ledger_inbox WHERE source = ? AND id = ?`, src.Module, e.ID).Scan(&maxRev); err != nil {
		return fmt.Errorf("store: inbox revisions: %w", err)
	}
	supersede := func(where string, args ...any) error {
		// An IGNORED row loses the account that ignored it: the source
		// decided now.
		r, err := tx.ExecContext(ctx, `UPDATE ledger_inbox SET state = 'SUPERSEDED', reason = ?, decided_at = ?, decided_by_sub = NULL,
			retain_until = `+supersededUntil+` WHERE `+where, args...)
		if err != nil {
			return fmt.Errorf("store: supersede: %w", err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: supersede: %w", err)
		}
		res.Superseded += int(n)
		return nil
	}

	state, reason := InboxNew, ""
	switch {
	case e.Date < src.CutoffOn:
		state, reason = InboxIgnored, ReasonBeforeCutoff
		if maxRev < e.Rev {
			if err := supersede(`source = ? AND id = ? AND rev < ? AND state = 'NEW'`, ReasonNewRev, now, src.Module, e.ID, e.Rev); err != nil {
				return err
			}
		}
	case maxRev > e.Rev:
		state, reason = InboxSuperseded, ReasonOldRev
	default:
		if err := supersede(`source = ? AND id = ? AND rev < ? AND state IN ('NEW', 'IGNORED')`, ReasonNewRev, now, src.Module, e.ID, e.Rev); err != nil {
			return err
		}
	}
	switch {
	case state == InboxNew && e.Reverses != "":
		var seen, booked bool
		if err := tx.QueryRowContext(ctx, `SELECT count(*) > 0, coalesce(max(state IN ('BOOKED', 'MATCHED')), 0) FROM ledger_inbox
			WHERE source = ? AND id = ?`, src.Module, e.Reverses).Scan(&seen, &booked); err != nil {
			return fmt.Errorf("store: reversed entry: %w", err)
		}
		if seen {
			// The open revisions go either way: with nothing booked the
			// reversal cancels out with them, else it stays the proposal
			// to reverse the booked entry.
			if err := supersede(`source = ? AND id = ? AND state = 'NEW'`, ReasonReversed, now, src.Module, e.Reverses); err != nil {
				return err
			}
		}
		if seen && !booked {
			state, reason = InboxSuperseded, ReasonReversed
		}
	case state == InboxNew:
		var reversed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND reverses = ?2 AND state <> 'SUPERSEDED')
			AND EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND id = ?2 AND state IN ('BOOKED', 'MATCHED'))`, src.Module, e.ID).Scan(&reversed); err != nil {
			return fmt.Errorf("store: reversed entry: %w", err)
		}
		if reversed {
			state, reason = InboxSuperseded, ReasonReversed
		}
	}

	var decidedAt *string
	until := retention.RecordRetainUntil(mustYear(e.Date))
	switch state {
	case InboxIgnored:
		decidedAt = &now
		until = retention.IgnoredRetainUntil(s.Today())
		res.Ignored++
	case InboxSuperseded:
		decidedAt = &now
		res.Superseded++
	}
	var bankRef *string
	if e.BankRef != nil {
		b, _ := json.Marshal(e.BankRef)
		v := string(b)
		bankRef = &v
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ledger_inbox (source, id, rev, kind, date, direction, amount_cents, account_hint, area_hint,
		category_hint, text, count, bank_ref, reverses, doc_ref, payload_sha256, state, reason, decided_at, fetched_at, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		src.Module, e.ID, e.Rev, e.Kind, e.Date, e.Direction, e.AmountCents, e.AccountHint, emptyNull(e.AreaHint), emptyNull(e.CategoryHint),
		e.Text, e.Count, bankRef, emptyNull(e.Reverses), emptyNull(e.DocRef), sum, state, emptyNull(reason), decidedAt, now,
		until.Format(time.DateOnly))
	if err != nil {
		return fmt.Errorf("store: inbox insert: %w", err)
	}
	res.Stored++
	return nil
}

// mustYear is the year of a date valid() checked.
func mustYear(date string) int {
	y, _ := strconv.Atoi(date[:4])
	return y
}

func emptyNull(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// ResetInboxSource starts module afresh in epoch: cursor 0, head and
// reset_at, with INBOX_SOURCE/RESET by sub ("" in the daily run). Rows
// stay; reading again is idempotent over (source, id, rev) and the hash.
// A disconnected source is ErrSourceDisconnected.
func (s *Store) ResetInboxSource(ctx context.Context, module, epoch string, head int64, sub string) error {
	if !epochPattern.MatchString(epoch) || head < 0 || head > maxSeq {
		return invalid("epoch")
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := sourceConnected(ctx, tx, module); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_sources SET cursor = 0, epoch = ?, head = ?, reset_at = ? WHERE module = ?`,
			epoch, head, formatTime(s.now()), module); err != nil {
			return fmt.Errorf("store: reset source: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditInboxSource, module, DetailReset)
	})
}

// resetInboxCursors sets the cursor of every source to 0 with
// INBOX_SOURCE/RESET each, in tx of AckRestore.
func (s *Store) resetInboxCursors(ctx context.Context, tx *sql.Tx, sub string) error {
	var modules []string
	if err := collect(ctx, tx, &modules, `SELECT module FROM ledger_sources ORDER BY module`,
		func(r *sql.Rows) (m string, err error) { err = r.Scan(&m); return }); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_sources SET cursor = 0, reset_at = ?`, formatTime(s.now())); err != nil {
		return fmt.Errorf("store: reset sources: %w", err)
	}
	for _, m := range modules {
		if err := s.audit(ctx, tx, sub, AuditInboxSource, m, DetailReset); err != nil {
			return err
		}
	}
	return nil
}

// InboxSourceFailed counts a failed fetch of module with code (invalid,
// unavailable, missing or storage); the cursor stays. It returns the
// source after. A source disconnected meanwhile counts nothing:
// ErrSourceDisconnected.
func (s *Store) InboxSourceFailed(ctx context.Context, module, code string) (LedgerSource, error) {
	if code != SourceInvalid && code != SourceUnavailable && code != SourceMissing && code != SourceStorage {
		return LedgerSource{}, invalid("code")
	}
	var out LedgerSource
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := sourceConnected(ctx, tx, module); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE ledger_sources SET failures = failures + 1, last_error = ?,
			failing_since = coalesce(failing_since, ?) WHERE module = ?`, code, formatTime(s.now()), module)
		if err != nil {
			return fmt.Errorf("store: source failed: %w", err)
		}
		out, err = scanSource(tx.QueryRowContext(ctx, `SELECT `+sourceColumns+` FROM ledger_sources WHERE module = ?`, module))
		if err != nil {
			return fmt.Errorf("store: source: %w", err)
		}
		return nil
	})
	return out, err
}

// MarkInboxNotified remembers that the core took the notification of the
// disturbance of module since failingSince.
func (s *Store) MarkInboxNotified(ctx context.Context, module, failingSince string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE ledger_sources SET notified_at = ? WHERE module = ? AND failing_since = ? AND disconnected_at IS NULL`,
		formatTime(s.now()), module, failingSince)
	if err != nil {
		return fmt.Errorf("store: source notified: %w", err)
	}
	return nil
}

// InboxItem is a row of ledger_inbox as GET /api/inbox shows it: every
// column but decided_by_sub and conflict_decided_by_sub. Texts are data of
// the source.
type InboxItem struct {
	N               int64           `json:"n"`
	Source          string          `json:"source"`
	ID              string          `json:"id"`
	Rev             int             `json:"rev"`
	Kind            string          `json:"kind"`
	Date            string          `json:"date"`
	Direction       string          `json:"direction"`
	AmountCents     int64           `json:"amount_cents"`
	AccountHint     string          `json:"account_hint"`
	AreaHint        *string         `json:"area_hint"`
	CategoryHint    *string         `json:"category_hint"`
	Text            string          `json:"text"`
	Count           int             `json:"count"`
	BankRef         json.RawMessage `json:"bank_ref"`
	Reverses        *string         `json:"reverses"`
	DocRef          *string         `json:"doc_ref"`
	PayloadSHA256   string          `json:"payload_sha256"`
	State           string          `json:"state"`
	Reason          *string         `json:"reason"`
	EntryID         *string         `json:"entry_id"`
	DecidedAt       *string         `json:"decided_at"`
	ConflictSHA256  *string         `json:"conflict_sha256"`
	ConflictPayload json.RawMessage `json:"conflict_payload"`
	ConflictAt      *string         `json:"conflict_at"`
	// ConflictDecidedAt is set once the conflict is decided (F8-ii).
	ConflictDecidedAt *string `json:"conflict_decided_at"`
	FetchedAt         string  `json:"fetched_at"`
	RetainUntil       string  `json:"retain_until"`
}

// InboxFilter narrows InboxEntries; zero values do not filter. Limit is
// 1–200.
type InboxFilter struct {
	Source   string
	State    string
	Year     int
	Conflict *bool
	After    int64
	Limit    int
}

// MaxInboxPage is the largest limit of InboxEntries.
const MaxInboxPage = 200

// InboxEntries returns the rows after f.After by n, at most f.Limit, and
// whether more follow.
func (s *Store) InboxEntries(ctx context.Context, f InboxFilter) ([]InboxItem, bool, error) {
	switch f.State {
	case "", InboxNew, InboxBooked, InboxMatched, InboxIgnored, InboxSuperseded:
	default:
		return nil, false, invalid("state")
	}
	if f.Limit < 1 || f.Limit > MaxInboxPage || f.After < 0 {
		return nil, false, invalid("limit")
	}
	where, args := []string{"n > ?"}, []any{f.After}
	if f.Source != "" {
		where, args = append(where, "source = ?"), append(args, f.Source)
	}
	if f.State != "" {
		where, args = append(where, "state = ?"), append(args, f.State)
	}
	if f.Year != 0 {
		where, args = append(where, "date BETWEEN ? AND ?"), append(args, fmt.Sprintf("%04d-01-01", f.Year), fmt.Sprintf("%04d-12-31", f.Year))
	}
	if f.Conflict != nil {
		if *f.Conflict {
			where = append(where, "(conflict_at IS NOT NULL AND conflict_decided_at IS NULL)")
		} else {
			where = append(where, "(conflict_at IS NULL OR conflict_decided_at IS NOT NULL)")
		}
	}
	args = append(args, f.Limit+1)
	rows, err := s.db.QueryContext(ctx, `SELECT `+inboxColumns+` FROM ledger_inbox WHERE `+strings.Join(where, " AND ")+` ORDER BY n LIMIT ?`, args...)
	if err != nil {
		return nil, false, fmt.Errorf("store: inbox: %w", err)
	}
	defer rows.Close()
	out := []InboxItem{}
	for rows.Next() {
		it, err := scanInboxItem(rows)
		if err != nil {
			return nil, false, fmt.Errorf("store: inbox: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("store: inbox: %w", err)
	}
	more := len(out) > f.Limit
	if more {
		out = out[:f.Limit]
	}
	return out, more, nil
}

const inboxColumns = `n, source, id, rev, kind, date, direction, amount_cents, account_hint, area_hint, category_hint,
	text, count, bank_ref, reverses, doc_ref, payload_sha256, state, reason, entry_id, decided_at, conflict_sha256, conflict_payload,
	conflict_at, conflict_decided_at, fetched_at, retain_until`

func scanInboxItem(row interface{ Scan(...any) error }) (InboxItem, error) {
	var it InboxItem
	var bankRef, conflict *string
	err := row.Scan(&it.N, &it.Source, &it.ID, &it.Rev, &it.Kind, &it.Date, &it.Direction, &it.AmountCents, &it.AccountHint,
		&it.AreaHint, &it.CategoryHint, &it.Text, &it.Count, &bankRef, &it.Reverses, &it.DocRef, &it.PayloadSHA256, &it.State,
		&it.Reason, &it.EntryID, &it.DecidedAt, &it.ConflictSHA256, &conflict, &it.ConflictAt, &it.ConflictDecidedAt, &it.FetchedAt, &it.RetainUntil)
	it.BankRef, it.ConflictPayload = rawJSON(bankRef), rawJSON(conflict)
	return it, err
}

// rawJSON is the stored JSON v, or null.
func rawJSON(v *string) json.RawMessage {
	if v == nil {
		return json.RawMessage("null")
	}
	return json.RawMessage(*v)
}

// PurgeInbox deletes the rows of ledger_inbox past retain_until, by the
// earlier of the day of the store and that of the database (the trigger
// counts by the latter): IGNORED one year after the decision, every
// other December 31st of the year of the entry plus RecordYears.
func (s *Store) PurgeInbox(ctx context.Context) (int, error) {
	return rowsAffected(s.db.ExecContext(ctx, `DELETE FROM ledger_inbox WHERE retain_until < min(?, date('now'))`,
		s.Today().Format(time.DateOnly)))
}

// ledgerSourcesBy returns the sources sub connected, for /vos/export.
func (s *Store) ledgerSourcesBy(ctx context.Context, tx *sql.Tx, sub string) ([]LedgerSourceRef, error) {
	out := []LedgerSourceRef{}
	err := collect(ctx, tx, &out, `SELECT module, cutoff_on, connected_at FROM ledger_sources WHERE connected_by_sub = ? ORDER BY module`,
		func(r *sql.Rows) (v LedgerSourceRef, err error) {
			err = r.Scan(&v.Module, &v.CutoffOn, &v.ConnectedAt)
			return
		}, sub)
	return out, err
}

// LedgerSourceRef is a source an account connected, in /vos/export.
type LedgerSourceRef struct {
	Module      string `json:"module"`
	CutoffOn    string `json:"cutoff_on"`
	ConnectedAt string `json:"connected_at"`
}
