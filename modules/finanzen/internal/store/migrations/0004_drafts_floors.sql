-- F1b-ii: late entries, drafts with their periods, the lower bounds of the
-- numbers after a restore and the month of the last anchor
-- (docs/finanzen-verfahren.md, sections 5, 6 and 9).

-- late: booked after the period of the account (cash more than 1 day,
-- bank more than 10 days after booked_on, by the day of created_at in
-- Europe/Berlin; never for an import). Derived from fixed fields, so it
-- is not in the hash chain.
ALTER TABLE entries ADD COLUMN late INTEGER NOT NULL DEFAULT 0 CHECK (late IN (0, 1));

-- anchor_month: the month (YYYY-MM) whose anchor the core took last.
ALTER TABLE settings ADD COLUMN anchor_month TEXT CHECK (anchor_month IS NULL
	OR (length(anchor_month) = 7 AND anchor_month GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'));

-- A draft is no record: no audit row, deleted after booking, by hand or
-- after retain_until (the day of created_at for a cash box, 10 days later
-- otherwise). payload is the body of POST /api/entries as JSON.
CREATE TABLE drafts (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	account_id TEXT NOT NULL REFERENCES accounts (id),
	payload TEXT NOT NULL CHECK (length(CAST(payload AS BLOB)) BETWEEN 2 AND 16384 AND json_valid(payload)),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until)
) STRICT;
CREATE INDEX drafts_created_by_sub ON drafts (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- The lower bounds of the numbers of an account in a year after a
-- restore: the next number is max(MAX(number)+1, MAX(floor)). prev_next
-- is the next number before the row, so [prev_next, floor) is the gap the
-- row explains. Kept as long as the entries of their year.
CREATE TABLE number_floors (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	account_id TEXT NOT NULL REFERENCES accounts (id),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	floor INTEGER NOT NULL CHECK (floor BETWEEN 1 AND 999999),
	prev_next INTEGER NOT NULL CHECK (prev_next BETWEEN 1 AND 999999),
	restored_at TEXT NOT NULL,
	set_by_sub TEXT,
	set_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK (floor >= prev_next)
) STRICT;
CREATE INDEX number_floors_account_year ON number_floors (account_id, year);
CREATE INDEX number_floors_set_by_sub ON number_floors (set_by_sub) WHERE set_by_sub IS NOT NULL;

-- Only set_by_sub may be cleared (/vos/erase of the account).
CREATE TRIGGER number_floors_immutable BEFORE UPDATE ON number_floors
WHEN NEW.id IS NOT OLD.id OR NEW.account_id IS NOT OLD.account_id OR NEW.year IS NOT OLD.year OR NEW.floor IS NOT OLD.floor
	OR NEW.prev_next IS NOT OLD.prev_next OR NEW.restored_at IS NOT OLD.restored_at OR NEW.set_at IS NOT OLD.set_at
	OR NEW.retain_until IS NOT OLD.retain_until OR (NEW.set_by_sub IS NOT OLD.set_by_sub AND NEW.set_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'number floors are immutable');
END;

CREATE TRIGGER number_floors_retained BEFORE DELETE ON number_floors
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'number floor is retained');
END;

-- Lines come only with their entry: a transfer has none, and the lines of
-- an income or expense never sum above its amount, numbered from 1
-- without gaps. Once an entry is booked its lines add up to the amount,
-- so nothing can be appended later.
CREATE TRIGGER entry_lines_with_entry BEFORE INSERT ON entry_lines
WHEN (SELECT kind FROM entries WHERE id = NEW.entry_id) NOT IN ('IN', 'OUT', 'TAKINGS')
	OR NEW.line_no <> 1 + coalesce((SELECT max(line_no) FROM entry_lines WHERE entry_id = NEW.entry_id), 0)
	OR NEW.amount_cents + coalesce((SELECT sum(amount_cents) FROM entry_lines WHERE entry_id = NEW.entry_id), 0)
		> (SELECT amount_cents FROM entries WHERE id = NEW.entry_id)
BEGIN
	SELECT RAISE(ABORT, 'entry lines come only with their entry');
END;
