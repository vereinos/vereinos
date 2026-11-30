-- S7-i: the feed of booking suggestions for the club's cash book
-- (provides.ledger, vos-ledger.v1; sdk/pflicht-endpunkte.md). Day totals
-- of money donations per kind and payment method, never a donor, a
-- donation or an earmark. The store writes the first entries and the
-- epoch at the first start after this migration (store.ensureLedger).

-- One row: the epoch of the feed, random, new after a confirmed restore.
CREATE TABLE ledger_state (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	epoch TEXT NOT NULL CHECK (length(epoch) BETWEEN 16 AND 64 AND epoch NOT GLOB '*[^A-Za-z0-9_-]*')
) STRICT;

-- An entry is never changed: a new total is a new rev of the same id, a
-- total of zero an entry with reverses. The kinds live in Go
-- (store.ledgerKinds), so that a new kind needs no copy of the table.
-- method, earmarked and retain_until are internal and never answered.
CREATE TABLE ledger_feed (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	id TEXT NOT NULL CHECK (length(id) = 36),
	rev INTEGER NOT NULL CHECK (rev BETWEEN 1 AND 1000),
	kind TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 64 AND kind GLOB 'donations.*'),
	date TEXT NOT NULL CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(date) = date),
	direction TEXT NOT NULL CHECK (direction IN ('IN', 'OUT')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	account_hint TEXT NOT NULL CHECK (account_hint IN ('BANK', 'CASH')),
	area_hint TEXT CHECK (area_hint IS NULL OR area_hint IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	category_hint TEXT CHECK (category_hint IS NULL OR (length(category_hint) BETWEEN 1 AND 64 AND category_hint NOT GLOB '*[^a-z0-9_]*')),
	text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 140),
	count INTEGER NOT NULL CHECK (count BETWEEN 1 AND 1000000),
	reverses TEXT CHECK (reverses IS NULL OR (length(reverses) = 36 AND reverses <> id)),
	method TEXT NOT NULL CHECK (method IN ('TRANSFER', 'DEBIT', 'CASH', 'OTHER', 'BANK_DEPOSIT')),
	earmarked INTEGER NOT NULL CHECK (earmarked IN (0, 1)),
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until),
	UNIQUE (id, rev)
) STRICT;
CREATE INDEX ledger_feed_key ON ledger_feed (kind, date, method, seq);
CREATE INDEX ledger_feed_date ON ledger_feed (date, seq);
CREATE INDEX ledger_feed_retain_until ON ledger_feed (retain_until);
-- The refunds of a day are summed by the time the return was entered.
CREATE INDEX donations_returned_at ON donations (created_at) WHERE cancel_reason = 'RETURNED';

CREATE TRIGGER ledger_feed_immutable BEFORE UPDATE ON ledger_feed
BEGIN
	SELECT RAISE(ABORT, 'ledger entries are immutable');
END;

-- By the clock of the database (UTC), like donations_retained; the daily
-- purge counts by the earlier of its own day and this one
-- (store.PurgeLedger).
CREATE TRIGGER ledger_feed_retained BEFORE DELETE ON ledger_feed
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'ledger entry is retained');
END;
