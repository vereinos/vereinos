-- F4a-iii: the carry correction of a closing (docs/finanzen-verfahren.md,
-- section 12, R4-x). When the opening balance of year + 1 of a cash box
-- was set by hand to another value than the closing balance of year and
-- the box was counted in year + 1 already (or would go below 0), the
-- closing of year carries the closing balance all the same and books the
-- difference on January 1st of year + 1 (from_cents - to_cents), so that
-- every balance of a day of year + 1 stays as it was. The entry is an
-- ordinary MANUAL entry of the chain; this table marks it. A correction
-- is a record like its entry: never changed, kept until retain_until.
CREATE TABLE carry_corrections (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	-- The closed year; the entry lies in year + 1.
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	-- The closing that booked it. No foreign key: the closing of year is
	-- purged a year before the entry of year + 1 and this row.
	closing_id TEXT NOT NULL CHECK (length(closing_id) = 36),
	account_id TEXT NOT NULL REFERENCES accounts (id),
	entry_id TEXT NOT NULL UNIQUE REFERENCES entries (id),
	-- The opening balance of year + 1 before the closing and the closing
	-- balance of year it carried.
	from_cents INTEGER NOT NULL CHECK (from_cents BETWEEN -100000000000 AND 100000000000),
	to_cents INTEGER NOT NULL CHECK (to_cents BETWEEN 0 AND 100000000000),
	reason TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 140),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK (from_cents <> to_cents)
) STRICT;
CREATE INDEX carry_corrections_year ON carry_corrections (year);
CREATE INDEX carry_corrections_created_by_sub ON carry_corrections (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- The entry is one of year + 1 on January 1st of the account, over the
-- difference in its direction.
CREATE TRIGGER carry_corrections_insert BEFORE INSERT ON carry_corrections
WHEN NOT EXISTS (SELECT 1 FROM entries e WHERE e.id = NEW.entry_id AND e.year = NEW.year + 1 AND e.account_id = NEW.account_id
	AND e.booked_on = printf('%04d-01-01', NEW.year + 1) AND e.reverses_id IS NULL
	AND e.amount_cents = abs(NEW.from_cents - NEW.to_cents) AND e.kind = CASE WHEN NEW.from_cents > NEW.to_cents THEN 'IN' ELSE 'OUT' END)
BEGIN
	SELECT RAISE(ABORT, 'a carry correction needs its entry');
END;

-- Only created_by_sub may be cleared (as cash counts); /vos/erase keeps
-- it as part of the record all the same.
CREATE TRIGGER carry_corrections_immutable BEFORE UPDATE ON carry_corrections
WHEN NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.closing_id IS NOT OLD.closing_id OR NEW.account_id IS NOT OLD.account_id
	OR NEW.entry_id IS NOT OLD.entry_id OR NEW.from_cents IS NOT OLD.from_cents OR NEW.to_cents IS NOT OLD.to_cents
	OR NEW.reason IS NOT OLD.reason OR NEW.created_at IS NOT OLD.created_at OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.created_by_sub IS NOT OLD.created_by_sub AND NEW.created_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'carry corrections are immutable');
END;

CREATE TRIGGER carry_corrections_retained BEFORE DELETE ON carry_corrections
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'carry correction is retained');
END;

-- Second line behind Go (409 carry_correction): a carry correction is
-- never reversed; it is undone only by reopening the year and closing it
-- again.
CREATE TRIGGER entries_no_reverse_carry BEFORE INSERT ON entries
WHEN NEW.reverses_id IS NOT NULL AND EXISTS (SELECT 1 FROM carry_corrections WHERE entry_id = NEW.reverses_id)
BEGIN
	SELECT RAISE(ABORT, 'a carry correction is not reversed');
END;
