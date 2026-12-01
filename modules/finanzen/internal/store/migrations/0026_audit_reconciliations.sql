-- F8-iv-b: the state of the reconciliation with the sources of the ledger
-- inbox, recorded by an auditor for the report of the audit
-- (docs/finanzen-verfahren.md, section 13). At most one row per year;
-- recording again replaces it until a draft of the audit note is opened.
-- No sub: who recorded it stands in audit_log only. Kept like the audit
-- note, until retain_until.
CREATE TABLE audit_reconciliations (
	year INTEGER PRIMARY KEY REFERENCES fiscal_years (year),
	-- The last closing of the year when it was recorded.
	closing_id TEXT NOT NULL REFERENCES year_closings (id),
	-- When the reconciliation ran, as the auditor saw it.
	checked_at TEXT NOT NULL CHECK (length(checked_at) BETWEEN 20 AND 40),
	recorded_at TEXT NOT NULL,
	verdict TEXT NOT NULL CHECK (verdict IN ('no_sources', 'deviations', 'incomplete', 'pending', 'ok')),
	-- [{"module", "name", "cutoff_on", "state", "groups"}, ...] without
	-- the lists of single entries.
	sources TEXT NOT NULL CHECK (length(CAST(sources AS BLOB)) BETWEEN 2 AND 65536 AND json_valid(sources) AND json_type(sources) = 'array'),
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until)
) STRICT;
CREATE INDEX audit_reconciliations_closing ON audit_reconciliations (closing_id);

-- Second line behind Go: recorded only on a closed year without an
-- audit note and without an open draft; the draft freezes it.
CREATE TRIGGER audit_reconciliations_insert BEFORE INSERT ON audit_reconciliations
WHEN (SELECT state FROM fiscal_years WHERE year = NEW.year) IS NOT 'CLOSED'
	OR EXISTS (SELECT 1 FROM audits WHERE year = NEW.year)
	OR EXISTS (SELECT 1 FROM audit_drafts WHERE year = NEW.year AND state = 'OPEN')
BEGIN
	SELECT RAISE(ABORT, 'the reconciliation of this year is frozen');
END;

CREATE TRIGGER audit_reconciliations_update BEFORE UPDATE ON audit_reconciliations
WHEN NEW.year IS NOT OLD.year
	OR (SELECT state FROM fiscal_years WHERE year = NEW.year) IS NOT 'CLOSED'
	OR EXISTS (SELECT 1 FROM audits WHERE year = NEW.year)
	OR EXISTS (SELECT 1 FROM audit_drafts WHERE year = NEW.year AND state = 'OPEN')
BEGIN
	SELECT RAISE(ABORT, 'the reconciliation of this year is frozen');
END;

CREATE TRIGGER audit_reconciliations_retained BEFORE DELETE ON audit_reconciliations
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'audit reconciliation is retained');
END;
