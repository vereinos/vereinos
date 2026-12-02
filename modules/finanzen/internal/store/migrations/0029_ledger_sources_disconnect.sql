-- F8-ii-d: a source may be disconnected as long as no row of it is
-- BOOKED or MATCHED, even one whose entry was reversed since, and
-- connected again later (docs/finanzen-verfahren.md section 17).
-- disconnected_by_sub is the account that disconnected it, kept while the
-- source stays disconnected (the pattern of 0020). Every rule of 0019,
-- 0022 and 0024 stays: module never changes, the cutoff only without a
-- BOOKED or MATCHED row, connected_at never and connected_by_sub only to
-- NULL – except when a disconnected source is connected again.
ALTER TABLE ledger_sources ADD COLUMN disconnected_at TEXT;
ALTER TABLE ledger_sources ADD COLUMN disconnected_by_sub TEXT CHECK (disconnected_by_sub IS NULL OR disconnected_at IS NOT NULL);

CREATE INDEX ledger_sources_disconnected_by_sub ON ledger_sources (disconnected_by_sub) WHERE disconnected_by_sub IS NOT NULL;

DROP TRIGGER ledger_sources_fixed;

CREATE TRIGGER ledger_sources_fixed BEFORE UPDATE ON ledger_sources
WHEN NEW.module IS NOT OLD.module
	OR (NEW.cutoff_on IS NOT OLD.cutoff_on
		AND EXISTS (SELECT 1 FROM ledger_inbox WHERE source = OLD.module AND state IN ('BOOKED', 'MATCHED')))
	OR ((NEW.connected_at IS NOT OLD.connected_at OR (NEW.connected_by_sub IS NOT OLD.connected_by_sub AND NEW.connected_by_sub IS NOT NULL))
		AND NOT (OLD.disconnected_at IS NOT NULL AND NEW.disconnected_at IS NULL))
	OR (OLD.disconnected_at IS NULL AND NEW.disconnected_at IS NOT NULL
		AND EXISTS (SELECT 1 FROM ledger_inbox WHERE source = OLD.module AND state IN ('NEW', 'BOOKED', 'MATCHED')))
	OR (OLD.disconnected_at IS NOT NULL AND NEW.disconnected_at IS NOT NULL AND NEW.disconnected_at IS NOT OLD.disconnected_at)
	OR (NEW.disconnected_by_sub IS NOT OLD.disconnected_by_sub AND NEW.disconnected_by_sub IS NOT NULL
		AND NOT (OLD.disconnected_at IS NULL AND NEW.disconnected_at IS NOT NULL))
BEGIN
	SELECT RAISE(ABORT, 'ledger_sources: module and cutoff are fixed');
END;

-- A disconnected source has no open, booked or matched row, and gets
-- none until it is connected again.
CREATE TRIGGER ledger_inbox_disconnected_insert BEFORE INSERT ON ledger_inbox
WHEN NEW.state IN ('NEW', 'BOOKED', 'MATCHED')
	AND EXISTS (SELECT 1 FROM ledger_sources WHERE module = NEW.source AND disconnected_at IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox: the source is disconnected');
END;

CREATE TRIGGER ledger_inbox_disconnected_update BEFORE UPDATE OF state ON ledger_inbox
WHEN NEW.state IN ('NEW', 'BOOKED', 'MATCHED')
	AND EXISTS (SELECT 1 FROM ledger_sources WHERE module = NEW.source AND disconnected_at IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox: the source is disconnected');
END;
