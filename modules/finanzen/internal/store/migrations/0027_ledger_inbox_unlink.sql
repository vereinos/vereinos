-- F8-ii-e: a link may be taken back (docs/finanzen-verfahren.md section
-- 17). The rule of 0020 stays: a BOOKED or MATCHED row keeps state, entry
-- and time of the decision, decided_by_sub may only be cleared. The one
-- exception: a MATCHED row becomes NEW with entry, reason, decision and
-- sub cleared, as long as the source has delivered neither a higher
-- revision of its id nor a reversal of it. BOOKED stays fixed without
-- exception. Trigger ledger_sources_fixed of 0024 is unchanged.
DROP TRIGGER ledger_inbox_decided;

CREATE TRIGGER ledger_inbox_decided BEFORE UPDATE ON ledger_inbox
WHEN OLD.state IN ('BOOKED', 'MATCHED') AND (NEW.state IS NOT OLD.state OR NEW.entry_id IS NOT OLD.entry_id
	OR NEW.decided_at IS NOT OLD.decided_at OR (NEW.decided_by_sub IS NOT OLD.decided_by_sub AND NEW.decided_by_sub IS NOT NULL))
	AND NOT (OLD.state = 'MATCHED' AND NEW.state = 'NEW' AND NEW.entry_id IS NULL AND NEW.decided_at IS NULL
		AND NEW.decided_by_sub IS NULL AND NEW.reason IS NULL
		AND NOT EXISTS (SELECT 1 FROM ledger_inbox h WHERE h.source = OLD.source AND h.id = OLD.id AND h.rev > OLD.rev)
		AND NOT EXISTS (SELECT 1 FROM ledger_inbox r WHERE r.source = OLD.source AND r.reverses = OLD.id))
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox: a booked or matched row is fixed');
END;
