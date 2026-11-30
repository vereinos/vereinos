-- F8-i: the ledger inbox (docs/konzept-finanzen.md sections 3.3 and 4,
-- docs/finanzen-verfahren.md section 17). A source is a module with
-- provides.ledger the treasury reads over the core (vos-ledger.v1); every
-- entry of its feed becomes a row of ledger_inbox, a proposal that only a
-- person turns into an entry (F8-ii). seq is not kept: it holds only
-- within one epoch.

CREATE TABLE ledger_sources (
	module TEXT PRIMARY KEY CHECK (length(module) BETWEEN 2 AND 32 AND module NOT GLOB '*[^a-z0-9-]*'),
	-- Entries dated before it are booked by hand already: they come in
	-- IGNORED with reason before_cutoff. Fixed once connected.
	cutoff_on TEXT NOT NULL CHECK (date(cutoff_on) IS cutoff_on),
	connected_by_sub TEXT,
	connected_at TEXT NOT NULL,
	-- The highest seq read in epoch; 0 reads from the start.
	cursor INTEGER NOT NULL DEFAULT 0 CHECK (cursor BETWEEN 0 AND 9007199254740991),
	epoch TEXT CHECK (epoch IS NULL OR (length(epoch) BETWEEN 16 AND 64 AND epoch NOT GLOB '*[^A-Za-z0-9_-]*')),
	head INTEGER NOT NULL DEFAULT 0 CHECK (head BETWEEN 0 AND 9007199254740991),
	last_ok_at TEXT,
	last_error TEXT CHECK (last_error IN ('invalid', 'unavailable', 'missing')),
	-- Failed fetches in a row; failing_since is the first of them.
	failures INTEGER NOT NULL DEFAULT 0 CHECK (failures >= 0),
	failing_since TEXT,
	-- When the notification finanzen.inbox of the disturbance since
	-- failing_since was taken by the core.
	notified_at TEXT,
	reset_at TEXT,
	CHECK ((failures = 0) = (failing_since IS NULL)),
	CHECK (failures > 0 OR (last_error IS NULL AND notified_at IS NULL))
) STRICT;
CREATE INDEX ledger_sources_connected_by_sub ON ledger_sources (connected_by_sub) WHERE connected_by_sub IS NOT NULL;

-- module and cutoff_on stay as they were connected; connected_by_sub may
-- only be cleared (/vos/erase).
CREATE TRIGGER ledger_sources_fixed BEFORE UPDATE ON ledger_sources
WHEN NEW.module IS NOT OLD.module OR NEW.cutoff_on IS NOT OLD.cutoff_on OR NEW.connected_at IS NOT OLD.connected_at
	OR (NEW.connected_by_sub IS NOT OLD.connected_by_sub AND NEW.connected_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_sources: module and cutoff are fixed');
END;

CREATE TABLE ledger_inbox (
	n INTEGER PRIMARY KEY AUTOINCREMENT,
	source TEXT NOT NULL REFERENCES ledger_sources (module),
	id TEXT NOT NULL CHECK (length(id) = 36 AND id NOT GLOB '*[^0-9a-f-]*'),
	rev INTEGER NOT NULL CHECK (rev BETWEEN 1 AND 1000),
	kind TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 64 AND kind NOT GLOB '*[^a-z0-9.-]*'),
	date TEXT NOT NULL CHECK (date(date) IS date),
	direction TEXT NOT NULL CHECK (direction IN ('IN', 'OUT')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	account_hint TEXT NOT NULL CHECK (account_hint IN ('BANK', 'CASH')),
	area_hint TEXT CHECK (area_hint IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	category_hint TEXT CHECK (length(category_hint) BETWEEN 1 AND 64 AND category_hint NOT GLOB '*[^a-z0-9_]*'),
	-- A text of a fixed template of the source, never shown as HTML.
	text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 140),
	count INTEGER NOT NULL CHECK (count BETWEEN 1 AND 1000000),
	bank_ref TEXT CHECK (json_valid(bank_ref) AND json_type(bank_ref) = 'object' AND length(bank_ref) <= 512),
	reverses TEXT CHECK (length(reverses) = 36 AND reverses NOT GLOB '*[^0-9a-f-]*'),
	doc_ref TEXT CHECK (length(doc_ref) BETWEEN 1 AND 32 AND doc_ref NOT GLOB '*[^A-Za-z0-9._-]*'),
	-- SHA-256 of the canonical JSON of the entry without seq.
	payload_sha256 TEXT NOT NULL CHECK (length(payload_sha256) = 64 AND payload_sha256 NOT GLOB '*[^0-9a-f]*'),
	state TEXT NOT NULL CHECK (state IN ('NEW', 'BOOKED', 'MATCHED', 'IGNORED', 'SUPERSEDED')),
	reason TEXT CHECK (CASE state
		WHEN 'SUPERSEDED' THEN reason IN ('new_rev', 'old_rev', 'reversed')
		WHEN 'IGNORED' THEN reason IS NOT NULL AND length(reason) BETWEEN 1 AND 32 AND reason NOT GLOB '*[^a-z_]*'
		ELSE reason IS NULL END),
	entry_id TEXT CHECK (length(entry_id) = 36),
	decided_by_sub TEXT,
	decided_at TEXT,
	-- The first version that differed under the same (source, id, rev);
	-- the row keeps its content and state.
	conflict_sha256 TEXT CHECK (length(conflict_sha256) = 64 AND conflict_sha256 NOT GLOB '*[^0-9a-f]*'),
	conflict_payload TEXT CHECK (json_valid(conflict_payload) AND json_type(conflict_payload) = 'object' AND length(conflict_payload) <= 2048),
	conflict_at TEXT,
	fetched_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	UNIQUE (source, id, rev),
	CHECK ((state = 'NEW') = (decided_at IS NULL)),
	CHECK ((conflict_sha256 IS NULL) = (conflict_payload IS NULL) AND (conflict_sha256 IS NULL) = (conflict_at IS NULL))
) STRICT;
CREATE INDEX ledger_inbox_source_id ON ledger_inbox (source, id);
CREATE INDEX ledger_inbox_state ON ledger_inbox (state, n);
CREATE INDEX ledger_inbox_retain_until ON ledger_inbox (retain_until);
CREATE INDEX ledger_inbox_decided_by_sub ON ledger_inbox (decided_by_sub) WHERE decided_by_sub IS NOT NULL;

-- What the source delivered never changes; state, decision, conflict and
-- retain_until do.
CREATE TRIGGER ledger_inbox_content BEFORE UPDATE ON ledger_inbox
WHEN NEW.n IS NOT OLD.n OR NEW.source IS NOT OLD.source OR NEW.id IS NOT OLD.id OR NEW.rev IS NOT OLD.rev
	OR NEW.kind IS NOT OLD.kind OR NEW.date IS NOT OLD.date OR NEW.direction IS NOT OLD.direction
	OR NEW.amount_cents IS NOT OLD.amount_cents OR NEW.account_hint IS NOT OLD.account_hint
	OR NEW.area_hint IS NOT OLD.area_hint OR NEW.category_hint IS NOT OLD.category_hint OR NEW.text IS NOT OLD.text
	OR NEW.count IS NOT OLD.count OR NEW.bank_ref IS NOT OLD.bank_ref OR NEW.reverses IS NOT OLD.reverses
	OR NEW.doc_ref IS NOT OLD.doc_ref OR NEW.payload_sha256 IS NOT OLD.payload_sha256 OR NEW.fetched_at IS NOT OLD.fetched_at
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox content is immutable');
END;

CREATE TRIGGER ledger_inbox_retained BEFORE DELETE ON ledger_inbox
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox row is retained');
END;
