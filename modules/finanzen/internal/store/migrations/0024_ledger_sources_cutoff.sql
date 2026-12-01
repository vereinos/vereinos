-- F8-ii-b: the cutoff of a source may change as long as no row of the
-- source is BOOKED or MATCHED, even one whose entry was reversed since
-- (that row stays BOOKED, trigger ledger_inbox_decided of 0020)
-- (docs/finanzen-verfahren.md section 17). The other rules of 0019 and
-- 0022 stay word for word: module and connected_at never change,
-- connected_by_sub may only be cleared.
DROP TRIGGER ledger_sources_fixed;

CREATE TRIGGER ledger_sources_fixed BEFORE UPDATE ON ledger_sources
WHEN NEW.module IS NOT OLD.module OR NEW.connected_at IS NOT OLD.connected_at
	OR (NEW.cutoff_on IS NOT OLD.cutoff_on
		AND EXISTS (SELECT 1 FROM ledger_inbox WHERE source = OLD.module AND state IN ('BOOKED', 'MATCHED')))
	OR (NEW.connected_by_sub IS NOT OLD.connected_by_sub AND NEW.connected_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_sources: module and cutoff are fixed');
END;
