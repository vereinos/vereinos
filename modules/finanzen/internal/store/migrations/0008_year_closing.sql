-- F4a: the closing of a fiscal year (docs/finanzen-verfahren.md, section
-- 12). A closing is a record like an entry: never changed, kept until
-- retain_until. A year may have several rows once reopening comes
-- (F4a-ii); the last one counts.
CREATE TABLE year_closings (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	closed_by_sub TEXT,
	closed_at TEXT NOT NULL,
	-- The head of the hash chain and the number of entries of the year.
	chain_head TEXT NOT NULL CHECK (length(chain_head) = 64 AND chain_head NOT GLOB '*[^0-9a-f]*'),
	entry_count INTEGER NOT NULL CHECK (entry_count >= 0),
	-- SHA-256 over the hashes of the counts of the year and their number.
	counts_sha256 TEXT NOT NULL CHECK (length(counts_sha256) = 64 AND counts_sha256 NOT GLOB '*[^0-9a-f]*'),
	count_count INTEGER NOT NULL CHECK (count_count >= 0),
	-- [{"account_id", "closing_cents", "statement_cents"?}, ...]
	balances TEXT NOT NULL CHECK (length(balances) BETWEEN 2 AND 16384 AND json_valid(balances) AND json_type(balances) = 'array'),
	checklist_sha256 TEXT NOT NULL CHECK (length(checklist_sha256) = 64 AND checklist_sha256 NOT GLOB '*[^0-9a-f]*'),
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until)
) STRICT;
CREATE INDEX year_closings_year ON year_closings (year, closed_at);
CREATE INDEX year_closings_closed_by_sub ON year_closings (closed_by_sub) WHERE closed_by_sub IS NOT NULL;

-- Only closed_by_sub may be cleared (as cash counts); /vos/erase keeps it
-- as part of the record all the same.
CREATE TRIGGER year_closings_immutable BEFORE UPDATE ON year_closings
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.closed_at IS NOT OLD.closed_at OR NEW.chain_head IS NOT OLD.chain_head
	OR NEW.entry_count IS NOT OLD.entry_count OR NEW.counts_sha256 IS NOT OLD.counts_sha256 OR NEW.count_count IS NOT OLD.count_count
	OR NEW.balances IS NOT OLD.balances OR NEW.checklist_sha256 IS NOT OLD.checklist_sha256 OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.closed_by_sub IS NOT OLD.closed_by_sub AND NEW.closed_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'year closings are immutable');
END;

CREATE TRIGGER year_closings_retained BEFORE DELETE ON year_closings
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'year closing is retained');
END;

-- Second line behind Go: the opening balances of a closed year stay as
-- they are; only set_by_sub may be cleared (/vos/erase).
CREATE TRIGGER opening_balances_year_closed_insert BEFORE INSERT ON opening_balances
WHEN (SELECT state FROM fiscal_years WHERE year = NEW.year) = 'CLOSED'
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is closed');
END;

CREATE TRIGGER opening_balances_year_closed_update BEFORE UPDATE ON opening_balances
WHEN ((SELECT state FROM fiscal_years WHERE year = OLD.year) = 'CLOSED' OR (SELECT state FROM fiscal_years WHERE year = NEW.year) = 'CLOSED')
	AND (NEW.account_id IS NOT OLD.account_id OR NEW.year IS NOT OLD.year OR NEW.amount_cents IS NOT OLD.amount_cents
		OR NEW.source IS NOT OLD.source OR NEW.set_at IS NOT OLD.set_at
		OR (NEW.set_by_sub IS NOT OLD.set_by_sub AND NEW.set_by_sub IS NOT NULL))
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is closed');
END;

CREATE TRIGGER opening_balances_year_closed_delete BEFORE DELETE ON opening_balances
WHEN (SELECT state FROM fiscal_years WHERE year = OLD.year) = 'CLOSED'
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is closed');
END;

-- A year goes only from OPEN to CLOSED; reopening (F4a-ii) loosens this
-- in a migration of its own.
CREATE TRIGGER fiscal_years_state BEFORE UPDATE OF state ON fiscal_years
WHEN NEW.state IS NOT OLD.state AND NOT (OLD.state = 'OPEN' AND NEW.state = 'CLOSED')
BEGIN
	SELECT RAISE(ABORT, 'a closed fiscal year stays closed');
END;
