-- F8-ii: decisions on the ledger inbox (docs/finanzen-verfahren.md
-- section 17): a person books a proposal, matches it with an existing
-- entry, ignores it or decides its conflict. decided_by_sub of 0019 now
-- gets written; the decision of a conflict has columns of its own, the
-- differing version stays as proof.

ALTER TABLE ledger_inbox ADD COLUMN conflict_decided_at TEXT CHECK (conflict_decided_at IS NULL OR conflict_at IS NOT NULL);
ALTER TABLE ledger_inbox ADD COLUMN conflict_decided_by_sub TEXT CHECK (conflict_decided_by_sub IS NULL OR conflict_decided_at IS NOT NULL);

-- An entry belongs to at most one proposal.
CREATE UNIQUE INDEX ledger_inbox_entry ON ledger_inbox (entry_id) WHERE entry_id IS NOT NULL;
-- The reversals of the source that name an id (rule 5, proposal.reverse).
CREATE INDEX ledger_inbox_reverses ON ledger_inbox (source, reverses);
CREATE INDEX ledger_inbox_conflict_decided_by_sub ON ledger_inbox (conflict_decided_by_sub) WHERE conflict_decided_by_sub IS NOT NULL;

-- Rule 5 as of 2026.11.53 on the rows of 2026.11.52: an open revision of
-- an id that has a booked or matched revision and a reversal not
-- superseded cancels out with that reversal, which stays the proposal.
UPDATE ledger_inbox SET state = 'SUPERSEDED', reason = 'reversed', decided_at = strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')
WHERE state = 'NEW'
	AND EXISTS (SELECT 1 FROM ledger_inbox r WHERE r.source = ledger_inbox.source AND r.reverses = ledger_inbox.id AND r.state <> 'SUPERSEDED')
	AND EXISTS (SELECT 1 FROM ledger_inbox b WHERE b.source = ledger_inbox.source AND b.id = ledger_inbox.id AND b.state IN ('BOOKED', 'MATCHED'));

-- BOOKED and MATCHED rows, and only they, name an entry.
CREATE TRIGGER ledger_inbox_entry_insert BEFORE INSERT ON ledger_inbox
WHEN (NEW.state IN ('BOOKED', 'MATCHED')) IS NOT (NEW.entry_id IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox: booked and matched rows name an entry');
END;

CREATE TRIGGER ledger_inbox_entry_update BEFORE UPDATE ON ledger_inbox
WHEN (NEW.state IN ('BOOKED', 'MATCHED')) IS NOT (NEW.entry_id IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox: booked and matched rows name an entry');
END;

-- A booked or matched row keeps state, entry and time of the decision;
-- decided_by_sub may only be cleared.
CREATE TRIGGER ledger_inbox_decided BEFORE UPDATE ON ledger_inbox
WHEN OLD.state IN ('BOOKED', 'MATCHED') AND (NEW.state IS NOT OLD.state OR NEW.entry_id IS NOT OLD.entry_id
	OR NEW.decided_at IS NOT OLD.decided_at OR (NEW.decided_by_sub IS NOT OLD.decided_by_sub AND NEW.decided_by_sub IS NOT NULL))
BEGIN
	SELECT RAISE(ABORT, 'ledger_inbox: a booked or matched row is fixed');
END;
