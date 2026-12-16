package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The recorded state of the reconciliation with the sources (F8-iv-b,
// docs/finanzen-verfahren.md section 13): what an auditor saw on the
// audit page, kept per year for the report of the audit. Only the
// verdict, the groups with counts and amounts per source; never the
// lists of single entries, their IDs or the kinds of a source.

// The verdicts over every source, in the order they win (package inbox
// names them too).
const (
	VerdictNoSources  = "no_sources"
	VerdictDeviations = "deviations"
	VerdictIncomplete = "incomplete"
	VerdictPending    = "pending"
	VerdictOK         = "ok"
)

// ReconcileComplete is the state of a source that answered completely;
// only then it has groups.
const ReconcileComplete = "complete"

// reconcileStates are the states of a source in a reconciliation
// (inbox.State*).
var reconcileStates = map[string]bool{ReconcileComplete: true, SourceUnavailable: true, SourceInvalid: true, SourceMissing: true,
	ReconcileBusy: true, ReconcileTooMany: true, ReconcileChanged: true, ReconcileTimeout: true, ReconcileDisconnected: true}

// The states of a source that the reconciliation itself gives (inbox.State*).
const (
	ReconcileBusy    = "busy"
	ReconcileTooMany = "too_many"
	ReconcileChanged = "changed"
	ReconcileTimeout = "timeout"
	// ReconcileDisconnected: the source is disconnected in the inbox
	// (F8-ii-d) and is not asked.
	ReconcileDisconnected = "disconnected"
)

// KnownReconcileState reports whether state is a state a recorded
// source may have.
func KnownReconcileState(state string) bool { return reconcileStates[state] }

const (
	// MaxRecordedSources bounds the sources of a recorded state.
	MaxRecordedSources = 64
	// MaxRecordedJSON bounds the sources as JSON (the CHECK of the table).
	MaxRecordedJSON = 64 << 10
	maxSourceText   = 200
)

// SourceName is the name of a source in German and English, as the core
// said it.
type SourceName struct {
	De string `json:"de"`
	En string `json:"en"`
}

// RecordedSource is one source of a recorded state: Name nil when the
// core did not say it, Groups nil unless State is complete.
type RecordedSource struct {
	Module   string           `json:"module"`
	Name     *SourceName      `json:"name"`
	CutoffOn string           `json:"cutoff_on"`
	State    string           `json:"state"`
	Groups   *ReconcileGroups `json:"groups"`
}

// ReconciliationInput is what RecordReconciliation records: the time of
// the reconciliation and its sources.
type ReconciliationInput struct {
	CheckedAt string
	Sources   []RecordedSource
}

// AuditReconciliation is the recorded state of a year.
type AuditReconciliation struct {
	Year       int              `json:"year"`
	ClosingID  string           `json:"closing_id"`
	CheckedAt  string           `json:"checked_at"`
	RecordedAt string           `json:"recorded_at"`
	Verdict    string           `json:"verdict"`
	Sources    []RecordedSource `json:"sources"`
}

// ReconciliationVerdict is the verdict over sources: no_sources without
// one, deviations if any source has gone or missing_in_cash, incomplete
// if any is not complete, pending if any has open or not_fetched, ok
// only when none of these holds. It is the one place of the rule for the
// page, the recorded state and the report alike: a disconnected source
// is not complete, so the verdict is never ok while one is disconnected
// (F8-ii-d, maintainer's decision of 2026-12-02).
func ReconciliationVerdict(sources []RecordedSource) string {
	if len(sources) == 0 {
		return VerdictNoSources
	}
	deviations, incomplete, pending := false, false, false
	for _, s := range sources {
		if s.State != ReconcileComplete || s.Groups == nil {
			incomplete = true
			continue
		}
		g := s.Groups
		deviations = deviations || g.Gone.Count > 0 || g.MissingInCash.Count > 0
		pending = pending || g.Open.Count > 0 || g.NotFetched.Count > 0
	}
	switch {
	case deviations:
		return VerdictDeviations
	case incomplete:
		return VerdictIncomplete
	case pending:
		return VerdictPending
	}
	return VerdictOK
}

// validate checks in and returns its sources as they are stored: a
// source not complete loses its groups.
func (in ReconciliationInput) validate() ([]RecordedSource, error) {
	if _, err := time.Parse(time.RFC3339, in.CheckedAt); err != nil || len(in.CheckedAt) < 20 || len(in.CheckedAt) > 40 {
		return nil, invalid("checked_at")
	}
	if len(in.Sources) > MaxRecordedSources {
		return nil, invalid("sources")
	}
	out := make([]RecordedSource, 0, len(in.Sources))
	short := func(s string) bool { return utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxSourceText }
	for _, s := range in.Sources {
		if s.Module == "" || !short(s.Module) || !KnownReconcileState(s.State) {
			return nil, invalid("sources")
		}
		if _, ok := parseDay(s.CutoffOn); !ok {
			return nil, invalid("sources")
		}
		if s.Name != nil && (!short(s.Name.De) || !short(s.Name.En)) {
			return nil, invalid("sources")
		}
		if s.State == ReconcileComplete && s.Groups == nil {
			return nil, invalid("sources")
		}
		if s.State != ReconcileComplete {
			s.Groups = nil
		}
		out = append(out, s)
	}
	return out, nil
}

// RecordReconciliation records in as the state of the reconciliation of
// year as sub, in one immediate transaction with the checks of
// CreateAuditDraft: the year closed, no restore pending, no audit note,
// no open draft, sub no bookkeeper of the year (R13-c). It replaces an
// earlier state, computes the verdict anew from the sources, takes the
// last closing and writes AUDIT_RECONCILIATION/RECORDED (object the
// year).
//
// Errors: ErrInvalid, ErrYearNotFound, ErrYearOpen, ErrRestoreUnconfirmed,
// ErrAudited, ErrDraftOpen, ErrAuditorIsBookkeeper.
func (s *Store) RecordReconciliation(ctx context.Context, year int, in ReconciliationInput, sub string) (AuditReconciliation, error) {
	sources, err := in.validate()
	if err != nil {
		return AuditReconciliation{}, err
	}
	raw, err := json.Marshal(sources)
	if err != nil {
		return AuditReconciliation{}, fmt.Errorf("store: reconciliation: %w", err)
	}
	if len(raw) > MaxRecordedJSON {
		return AuditReconciliation{}, invalid("sources")
	}
	var out AuditReconciliation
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
		if conflict, err := auditorConflict(ctx, tx, year, sub); err != nil {
			return err
		} else if conflict {
			return ErrAuditorIsBookkeeper
		}
		out = AuditReconciliation{Year: year, ClosingID: last.ID, CheckedAt: in.CheckedAt, RecordedAt: formatTime(s.now()),
			Verdict: ReconciliationVerdict(sources), Sources: sources}
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_reconciliations (year, closing_id, checked_at, recorded_at, verdict, sources, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (year) DO UPDATE SET closing_id = excluded.closing_id, checked_at = excluded.checked_at,
			recorded_at = excluded.recorded_at, verdict = excluded.verdict, sources = excluded.sources, retain_until = excluded.retain_until`,
			year, out.ClosingID, out.CheckedAt, out.RecordedAt, out.Verdict, string(raw), retention.RecordRetainUntil(year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: reconciliation: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditReconciliationRecorded, strconv.Itoa(year), DetailRecorded)
	})
	if err != nil {
		return AuditReconciliation{}, err
	}
	return out, nil
}

// RecordedReconciliation is the recorded state of year, nil without one;
// ErrYearNotFound without the fiscal year.
func (s *Store) RecordedReconciliation(ctx context.Context, year int) (*AuditReconciliation, error) {
	var out *AuditReconciliation
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := yearState(ctx, tx, year); err != nil {
			return err
		}
		var err error
		out, err = recordedReconciliation(ctx, tx, `WHERE year = ?`, year)
		return err
	})
	return out, err
}

// recordedReconciliation reads the row of where, nil without one.
func recordedReconciliation(ctx context.Context, q querier, where string, args ...any) (*AuditReconciliation, error) {
	var r AuditReconciliation
	var sources string
	err := q.QueryRowContext(ctx, `SELECT year, closing_id, checked_at, recorded_at, verdict, sources FROM audit_reconciliations `+where, args...).
		Scan(&r.Year, &r.ClosingID, &r.CheckedAt, &r.RecordedAt, &r.Verdict, &sources)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: reconciliation: %w", err)
	}
	if err := json.Unmarshal([]byte(sources), &r.Sources); err != nil {
		return nil, fmt.Errorf("store: reconciliation: %w", err)
	}
	return &r, nil
}
