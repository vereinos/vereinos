-- F8-iii: a fetch whose page the treasury itself could not store (a busy
-- or broken database, a full disk) is no fault of the source; it gets
-- the last error 'storage' of its own and still counts as a failure, so
-- a lasting fault does not leave a source silent (docs/finanzen-verfahren.md
-- section 17). SQLite cannot change the CHECK of last_error, so the table
-- is rebuilt with every row as it is (the pattern of 0018). ledger_inbox
-- references ledger_sources: the foreign keys wait for the end of the
-- migration, when every source is back under the same name. Every other
-- column, CHECK, index and trigger stays word for word as in 0019.
PRAGMA defer_foreign_keys = ON;

CREATE TEMP TABLE ledger_sources_old AS SELECT * FROM ledger_sources;

DROP TABLE ledger_sources;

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
	last_error TEXT CHECK (last_error IN ('invalid', 'unavailable', 'missing', 'storage')),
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

INSERT INTO ledger_sources (module, cutoff_on, connected_by_sub, connected_at, cursor, epoch, head, last_ok_at, last_error, failures,
		failing_since, notified_at, reset_at)
	SELECT module, cutoff_on, connected_by_sub, connected_at, cursor, epoch, head, last_ok_at, last_error, failures,
		failing_since, notified_at, reset_at FROM ledger_sources_old;

DROP TABLE ledger_sources_old;

CREATE INDEX ledger_sources_connected_by_sub ON ledger_sources (connected_by_sub) WHERE connected_by_sub IS NOT NULL;

-- module and cutoff_on stay as they were connected; connected_by_sub may
-- only be cleared (/vos/erase).
CREATE TRIGGER ledger_sources_fixed BEFORE UPDATE ON ledger_sources
WHEN NEW.module IS NOT OLD.module OR NEW.cutoff_on IS NOT OLD.cutoff_on OR NEW.connected_at IS NOT OLD.connected_at
	OR (NEW.connected_by_sub IS NOT OLD.connected_by_sub AND NEW.connected_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_sources: module and cutoff are fixed');
END;
