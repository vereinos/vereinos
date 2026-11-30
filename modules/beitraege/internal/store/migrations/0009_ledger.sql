-- B9-i: the feed of booking suggestions for the club's cash book
-- (provides.ledger, vos-ledger.v1; sdk/pflicht-endpunkte.md). Booked
-- collections as one entry each, returns and their bank fees one by one,
-- day totals of payments and refunds by hand; never a member, a
-- mandate, a department, a fee type, a period or a reason code. The
-- store writes the first entries and the epoch at the first start after
-- this migration (store.ensureLedger).

-- One row: the epoch of the feed, random, new after a confirmed restore.
CREATE TABLE ledger_state (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	epoch TEXT NOT NULL CHECK (length(epoch) BETWEEN 16 AND 64 AND epoch NOT GLOB '*[^A-Za-z0-9_-]*')
) STRICT;

-- An entry is never changed: a new day total is a new rev of the same id,
-- a total of zero an entry with reverses. The kinds live in Go
-- (store.ledgerKinds). src and retain_until are internal and never
-- answered: src is the collection, the collection item or the payment
-- method the entry stands for.
CREATE TABLE ledger_feed (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	id TEXT NOT NULL CHECK (length(id) = 36),
	rev INTEGER NOT NULL CHECK (rev BETWEEN 1 AND 1000),
	kind TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 64 AND kind GLOB 'fees.*'),
	date TEXT NOT NULL CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(date) = date),
	direction TEXT NOT NULL CHECK (direction IN ('IN', 'OUT')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	account_hint TEXT NOT NULL CHECK (account_hint IN ('BANK', 'CASH')),
	area_hint TEXT CHECK (area_hint IS NULL OR area_hint IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	category_hint TEXT CHECK (category_hint IS NULL OR (length(category_hint) BETWEEN 1 AND 64 AND category_hint NOT GLOB '*[^a-z0-9_]*')),
	text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 140),
	count INTEGER NOT NULL CHECK (count BETWEEN 1 AND 1000000),
	msg_id TEXT CHECK (msg_id IS NULL OR length(msg_id) BETWEEN 1 AND 35),
	pmt_inf_id TEXT CHECK (pmt_inf_id IS NULL OR length(pmt_inf_id) BETWEEN 1 AND 35),
	end_to_end_id TEXT CHECK (end_to_end_id IS NULL OR length(end_to_end_id) BETWEEN 1 AND 35),
	reverses TEXT CHECK (reverses IS NULL OR (length(reverses) = 36 AND reverses <> id)),
	src TEXT NOT NULL CHECK (length(src) BETWEEN 1 AND 64),
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until),
	UNIQUE (id, rev)
) STRICT;
CREATE INDEX ledger_feed_key ON ledger_feed (kind, date, src, seq);
CREATE INDEX ledger_feed_date ON ledger_feed (date, seq);
CREATE INDEX ledger_feed_retain_until ON ledger_feed (retain_until);
-- The payments of a day are summed by day and method; the bank fee of a
-- return is found by its fee type rf:<item>.
CREATE INDEX payments_paid_on ON payments (paid_on, method);
CREATE INDEX charges_fee_type ON charges (fee_type_id);

CREATE TRIGGER ledger_feed_immutable BEFORE UPDATE ON ledger_feed
BEGIN
	SELECT RAISE(ABORT, 'ledger entries are immutable');
END;

-- By the clock of the database (UTC), like payments_retained; the daily
-- purge counts by the earlier of its own day and this one
-- (store.PurgeLedger).
CREATE TRIGGER ledger_feed_retained BEFORE DELETE ON ledger_feed
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'ledger entry is retained');
END;
