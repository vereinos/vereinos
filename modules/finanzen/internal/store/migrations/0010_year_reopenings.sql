-- F4a-ii: reopening a closed fiscal year (docs/finanzen-verfahren.md,
-- section 12). A person with finanzen.abschliessen requests it with a
-- reason; it takes effect only when another account confirms it (R4-q,
-- R4-r). The request names the closing it reopens: the last one of the
-- year when it was made.

-- The closings of a year are numbered 1, 2, … in the order they were
-- made; "the last closing" is the highest number, not the latest
-- closed_at: a clock set back (no real-time clock before NTP) must not
-- make an older closing the last one again. Up to F4a a year had one
-- closing, so the rowid order of the existing rows is safe to number them.
ALTER TABLE year_closings ADD COLUMN closing_no INTEGER CHECK (closing_no >= 1);
UPDATE year_closings SET closing_no = (SELECT count(*) FROM year_closings c WHERE c.year = year_closings.year AND c.rowid <= year_closings.rowid);
CREATE UNIQUE INDEX year_closings_no ON year_closings (year, closing_no);

CREATE TRIGGER year_closings_no BEFORE INSERT ON year_closings
WHEN NEW.closing_no IS NOT coalesce((SELECT max(closing_no) FROM year_closings WHERE year = NEW.year), 0) + 1
BEGIN
	SELECT RAISE(ABORT, 'year closings are numbered in order');
END;

DROP TRIGGER year_closings_immutable;
CREATE TRIGGER year_closings_immutable BEFORE UPDATE ON year_closings
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.closed_at IS NOT OLD.closed_at OR NEW.chain_head IS NOT OLD.chain_head
	OR NEW.entry_count IS NOT OLD.entry_count OR NEW.counts_sha256 IS NOT OLD.counts_sha256 OR NEW.count_count IS NOT OLD.count_count
	OR NEW.balances IS NOT OLD.balances OR NEW.checklist_sha256 IS NOT OLD.checklist_sha256 OR NEW.retain_until IS NOT OLD.retain_until
	OR NEW.closing_no IS NOT OLD.closing_no
	OR (NEW.closed_by_sub IS NOT OLD.closed_by_sub AND NEW.closed_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'year closings are immutable');
END;

CREATE TABLE year_reopenings (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	closing_id TEXT NOT NULL REFERENCES year_closings (id),
	reason TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 140),
	requested_by_sub TEXT,
	requested_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('PENDING', 'CONFIRMED', 'DECLINED', 'WITHDRAWN', 'EXPIRED')),
	decided_by_sub TEXT,
	decided_at TEXT,
	-- The open audit draft the confirmation discarded.
	discarded_draft_id TEXT REFERENCES audit_drafts (id),
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK ((state = 'PENDING') = (decided_at IS NULL)),
	-- The second person, behind 403 same_person in Go.
	CHECK (state <> 'CONFIRMED' OR decided_by_sub <> requested_by_sub),
	CHECK (discarded_draft_id IS NULL OR state = 'CONFIRMED')
) STRICT;
CREATE UNIQUE INDEX year_reopenings_pending ON year_reopenings (year) WHERE state = 'PENDING';
CREATE UNIQUE INDEX year_reopenings_confirmed ON year_reopenings (closing_id) WHERE state = 'CONFIRMED';
CREATE INDEX year_reopenings_year ON year_reopenings (year, requested_at);
CREATE INDEX year_reopenings_requested_by_sub ON year_reopenings (requested_by_sub) WHERE requested_by_sub IS NOT NULL;
CREATE INDEX year_reopenings_decided_by_sub ON year_reopenings (decided_by_sub) WHERE decided_by_sub IS NOT NULL;

-- A request starts PENDING, without a decision, on a closing of its
-- year.
CREATE TRIGGER year_reopenings_insert BEFORE INSERT ON year_reopenings
WHEN NEW.state <> 'PENDING' OR NEW.decided_by_sub IS NOT NULL OR NEW.discarded_draft_id IS NOT NULL
	OR (SELECT year FROM year_closings WHERE id = NEW.closing_id) IS NOT NEW.year
BEGIN
	SELECT RAISE(ABORT, 'a reopening starts pending');
END;

-- A request changes once, from PENDING to a decision, together with
-- decided_at (and decided_by_sub, retain_until, discarded_draft_id); a
-- confirmation needs both subs. Otherwise only a *_sub may be cleared
-- (/vos/erase).
CREATE TRIGGER year_reopenings_immutable BEFORE UPDATE ON year_reopenings
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.closing_id IS NOT OLD.closing_id OR NEW.reason IS NOT OLD.reason
	OR NEW.requested_at IS NOT OLD.requested_at OR NEW.expires_at IS NOT OLD.expires_at
	OR (NEW.requested_by_sub IS NOT OLD.requested_by_sub AND NEW.requested_by_sub IS NOT NULL)
	OR (NOT (OLD.state = 'PENDING' AND NEW.state <> 'PENDING' AND NEW.decided_at IS NOT NULL)
		AND (NEW.state IS NOT OLD.state OR NEW.decided_at IS NOT OLD.decided_at OR NEW.retain_until IS NOT OLD.retain_until
			OR NEW.discarded_draft_id IS NOT OLD.discarded_draft_id
			OR (NEW.decided_by_sub IS NOT OLD.decided_by_sub AND NEW.decided_by_sub IS NOT NULL)))
	OR (OLD.state = 'PENDING' AND NEW.state = 'CONFIRMED' AND (NEW.decided_by_sub IS NULL OR NEW.requested_by_sub IS NULL))
BEGIN
	SELECT RAISE(ABORT, 'year reopenings are immutable');
END;

CREATE TRIGGER year_reopenings_retained BEFORE DELETE ON year_reopenings
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'year reopening is retained');
END;

-- A year goes from OPEN to CLOSED as before, and back from CLOSED to OPEN
-- only without an audit note, while year + 1 is not closed, and with a
-- confirmed request on the last closing of the year.
DROP TRIGGER fiscal_years_state;
CREATE TRIGGER fiscal_years_state BEFORE UPDATE OF state ON fiscal_years
WHEN NEW.state IS NOT OLD.state AND NOT (OLD.state = 'OPEN' AND NEW.state = 'CLOSED')
	AND NOT (OLD.state = 'CLOSED' AND NEW.state = 'OPEN'
		AND NOT EXISTS (SELECT 1 FROM audits WHERE year = OLD.year)
		AND (SELECT state FROM fiscal_years WHERE year = OLD.year + 1) IS NOT 'CLOSED'
		AND EXISTS (SELECT 1 FROM year_reopenings r WHERE r.year = OLD.year AND r.state = 'CONFIRMED'
			AND r.closing_id = (SELECT c.id FROM year_closings c WHERE c.year = OLD.year ORDER BY c.closing_no DESC LIMIT 1)))
BEGIN
	SELECT RAISE(ABORT, 'a closed fiscal year stays closed');
END;
