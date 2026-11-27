-- F3a-iv: the mark of the return of a closed cash box (docs/finanzen-
-- verfahren.md, section 11, R3-j). CloseCashBox books the balance of the
-- box as an ordinary MANUAL transfer of the chain; this table marks its
-- TRANSFER_OUT half, so that the audit page tells the return from a
-- transfer booked by hand with the same text, whatever happens to the
-- name or the state of the box later. No personal data: who booked it
-- is in entries.created_by_sub and in audit_log. A mark is a record like
-- its entry: never changed, kept until retain_until.
CREATE TABLE cash_box_closings (
	entry_id TEXT PRIMARY KEY REFERENCES entries (id),
	account_id TEXT NOT NULL REFERENCES accounts (id),
	-- The day of the count, the day the return is booked on.
	closed_on TEXT NOT NULL CHECK (date(closed_on) IS closed_on),
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until)
) STRICT;

-- The entry is the TRANSFER_OUT half of a manual transfer from the cash
-- box on closed_on, no reversal, kept as long as the mark.
CREATE TRIGGER cash_box_closings_insert BEFORE INSERT ON cash_box_closings
WHEN NOT EXISTS (SELECT 1 FROM entries e JOIN accounts a ON a.id = e.account_id WHERE e.id = NEW.entry_id AND e.account_id = NEW.account_id
	AND e.kind = 'TRANSFER_OUT' AND e.source = 'MANUAL' AND e.transfer_pair_id IS NOT NULL AND e.reverses_id IS NULL
	AND e.booked_on = NEW.closed_on AND e.retain_until = NEW.retain_until AND a.kind = 'CASH')
BEGIN
	SELECT RAISE(ABORT, 'a cash box closing needs its return');
END;

CREATE TRIGGER cash_box_closings_immutable BEFORE UPDATE ON cash_box_closings
BEGIN
	SELECT RAISE(ABORT, 'cash box closings are immutable');
END;

CREATE TRIGGER cash_box_closings_retained BEFORE DELETE ON cash_box_closings
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'cash box closing is retained');
END;

-- Returns written before this migration, by the rule the audit page used
-- until now (an inactive cash box, the text of the return with its
-- current name), so that facts_sha256 stays what it was and open audit
-- drafts stay valid. finanzen was not released yet: such rows exist in
-- test data only.
INSERT INTO cash_box_closings (entry_id, account_id, closed_on, created_at, retain_until)
SELECT e.id, e.account_id, e.booked_on, e.created_at, e.retain_until FROM entries e JOIN accounts a ON a.id = e.account_id
WHERE e.kind = 'TRANSFER_OUT' AND e.source = 'MANUAL' AND e.transfer_pair_id IS NOT NULL AND e.reverses_id IS NULL
	AND a.kind = 'CASH' AND a.active = 0 AND e.text = 'Kassenbestand bei Schließung ' || a.name;
