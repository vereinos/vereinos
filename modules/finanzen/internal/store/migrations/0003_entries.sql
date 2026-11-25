-- F1b-i: entries with their lines (docs/konzept-finanzen.md, section 4).
-- An entry is never changed; a correction is a reversal with a number of
-- its own. number counts per account and fiscal year without gaps,
-- chain_seq per fiscal year over every account: the hash chain
-- (store/chain.go) runs in that order. The purge run (F1b-ii) deletes
-- only after retain_until.

CREATE TABLE entries (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	account_id TEXT NOT NULL REFERENCES accounts (id),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	number INTEGER NOT NULL CHECK (number >= 1),
	-- <code>-<year>-<number %04d>; the code is the one of the account.
	doc_no TEXT NOT NULL CHECK (
		length(doc_no) - length(printf('-%04d-%04d', year, number)) BETWEEN 1 AND 5
		AND substr(doc_no, length(doc_no) - length(printf('-%04d-%04d', year, number)) + 1) = printf('-%04d-%04d', year, number)
		AND doc_no GLOB '[A-Z]*' AND substr(doc_no, 1, length(doc_no) - length(printf('-%04d-%04d', year, number))) NOT GLOB '*[^A-Z0-9]*'),
	chain_seq INTEGER NOT NULL CHECK (chain_seq >= 1),
	booked_on TEXT NOT NULL CHECK (date(booked_on) IS booked_on AND CAST(substr(booked_on, 1, 4) AS INTEGER) = year),
	kind TEXT NOT NULL CHECK (kind IN ('IN', 'OUT', 'TRANSFER_OUT', 'TRANSFER_IN', 'TAKINGS')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 140),
	transfer_pair_id TEXT CHECK (transfer_pair_id IS NULL OR length(transfer_pair_id) = 36),
	reverses_id TEXT REFERENCES entries (id),
	source TEXT NOT NULL CHECK (source IN ('MANUAL', 'LEDGER', 'BANK', 'IMPORT', 'COUNT')),
	-- The run of a CSV import (F1c); no table yet, so no foreign key.
	import_id TEXT CHECK (import_id IS NULL OR length(import_id) = 36),
	ledger_ref TEXT CHECK (ledger_ref IS NULL OR length(ledger_ref) BETWEEN 1 AND 200),
	-- The reference of a bank statement line (F7a/F8); nothing writes it yet.
	line_key TEXT CHECK (line_key IS NULL OR length(line_key) BETWEEN 1 AND 200),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	prev_hash TEXT NOT NULL CHECK (length(prev_hash) = 64 AND prev_hash NOT GLOB '*[^0-9a-f]*'),
	hash TEXT NOT NULL CHECK (length(hash) = 64 AND hash NOT GLOB '*[^0-9a-f]*'),
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	UNIQUE (account_id, year, number),
	UNIQUE (year, chain_seq),
	UNIQUE (transfer_pair_id, kind),
	CHECK ((kind IN ('TRANSFER_OUT', 'TRANSFER_IN')) = (transfer_pair_id IS NOT NULL)),
	CHECK ((source = 'IMPORT') = (import_id IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX entries_reverses ON entries (reverses_id) WHERE reverses_id IS NOT NULL;
CREATE UNIQUE INDEX entries_line_key ON entries (account_id, line_key) WHERE line_key IS NOT NULL;
CREATE INDEX entries_created_by_sub ON entries (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- The lines of an income or expense: area and category are required on
-- each (E8). Transfers have none.
CREATE TABLE entry_lines (
	entry_id TEXT NOT NULL REFERENCES entries (id),
	line_no INTEGER NOT NULL CHECK (line_no BETWEEN 1 AND 20),
	area TEXT NOT NULL CHECK (area IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	category_id TEXT NOT NULL REFERENCES categories (id),
	cost_center_id TEXT REFERENCES cost_centers (id),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	PRIMARY KEY (entry_id, line_no)
) STRICT;
CREATE INDEX entry_lines_category ON entry_lines (category_id);
CREATE INDEX entry_lines_cost_center ON entry_lines (cost_center_id) WHERE cost_center_id IS NOT NULL;

CREATE TRIGGER entries_immutable BEFORE UPDATE ON entries
BEGIN
	SELECT RAISE(ABORT, 'entries are immutable');
END;

CREATE TRIGGER entries_retained BEFORE DELETE ON entries
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'entry is retained');
END;

-- Second line behind Go: no entry in a closed year.
CREATE TRIGGER entries_year_closed BEFORE INSERT ON entries
WHEN (SELECT state FROM fiscal_years WHERE year = NEW.year) = 'CLOSED'
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is closed');
END;

CREATE TRIGGER entry_lines_immutable BEFORE UPDATE ON entry_lines
BEGIN
	SELECT RAISE(ABORT, 'entry lines are immutable');
END;

CREATE TRIGGER entry_lines_retained BEFORE DELETE ON entry_lines
WHEN EXISTS (SELECT 1 FROM entries WHERE id = OLD.entry_id AND retain_until >= date('now'))
BEGIN
	SELECT RAISE(ABORT, 'entry line is retained');
END;

CREATE TRIGGER entry_lines_year_closed BEFORE INSERT ON entry_lines
WHEN (SELECT f.state FROM entries e JOIN fiscal_years f ON f.year = e.year WHERE e.id = NEW.entry_id) = 'CLOSED'
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is closed');
END;
