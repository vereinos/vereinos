-- F3a: the counts of a cash box with their denominations
-- (docs/finanzen-verfahren.md, section 11). A count is a record like an
-- entry: never changed, kept until retain_until, its difference booked
-- as TAKINGS (OPEN_TILL) or IN/OUT (LEDGER) in entry_id.
CREATE TABLE cash_counts (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	account_id TEXT NOT NULL REFERENCES accounts (id),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	counted_on TEXT NOT NULL CHECK (date(counted_on) IS counted_on AND CAST(substr(counted_on, 1, 4) AS INTEGER) = year),
	-- The cash mode of the account when it was counted.
	mode TEXT NOT NULL CHECK (mode IN ('LEDGER', 'OPEN_TILL')),
	-- {"<cents>": <pieces>, ...} for the 15 euro denominations.
	denominations TEXT NOT NULL CHECK (length(denominations) BETWEEN 2 AND 1024 AND json_valid(denominations)),
	counted_cents INTEGER NOT NULL CHECK (counted_cents BETWEEN 0 AND 100000000000),
	book_cents INTEGER NOT NULL,
	diff_cents INTEGER NOT NULL CHECK (diff_cents = counted_cents - book_cents),
	-- chain_seq of the last entry of the year before the count (0 without
	-- one): the entries of the day the count saw, for its report.
	after_seq INTEGER NOT NULL CHECK (after_seq >= 0),
	entry_id TEXT REFERENCES entries (id),
	reason TEXT CHECK (reason IS NULL OR length(reason) BETWEEN 1 AND 140),
	counted_by_sub TEXT,
	created_at TEXT NOT NULL,
	hash TEXT NOT NULL CHECK (length(hash) = 64 AND hash NOT GLOB '*[^0-9a-f]*'),
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until)
) STRICT;
CREATE INDEX cash_counts_account_day ON cash_counts (account_id, counted_on);
CREATE INDEX cash_counts_counted_by_sub ON cash_counts (counted_by_sub) WHERE counted_by_sub IS NOT NULL;
CREATE UNIQUE INDEX cash_counts_entry ON cash_counts (entry_id) WHERE entry_id IS NOT NULL;

-- Only counted_by_sub may be cleared (as number_floors); /vos/erase keeps
-- it as part of the record all the same.
CREATE TRIGGER cash_counts_immutable BEFORE UPDATE ON cash_counts
WHEN NEW.id IS NOT OLD.id OR NEW.account_id IS NOT OLD.account_id OR NEW.year IS NOT OLD.year OR NEW.counted_on IS NOT OLD.counted_on
	OR NEW.mode IS NOT OLD.mode OR NEW.denominations IS NOT OLD.denominations OR NEW.counted_cents IS NOT OLD.counted_cents
	OR NEW.book_cents IS NOT OLD.book_cents OR NEW.diff_cents IS NOT OLD.diff_cents OR NEW.after_seq IS NOT OLD.after_seq
	OR NEW.entry_id IS NOT OLD.entry_id OR NEW.reason IS NOT OLD.reason OR NEW.created_at IS NOT OLD.created_at
	OR NEW.hash IS NOT OLD.hash OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.counted_by_sub IS NOT OLD.counted_by_sub AND NEW.counted_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'cash counts are immutable');
END;

CREATE TRIGGER cash_counts_retained BEFORE DELETE ON cash_counts
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'cash count is retained');
END;

CREATE TRIGGER cash_counts_year_closed BEFORE INSERT ON cash_counts
WHEN (SELECT state FROM fiscal_years WHERE year = NEW.year) = 'CLOSED'
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is closed');
END;
