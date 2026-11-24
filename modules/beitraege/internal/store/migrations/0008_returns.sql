-- B3b-1: returns of booked direct debits (docs/konzept-beitraege.md,
-- section 5, flow 6). A return books, per charge of an item, one RETURN
-- payment of the amount of its DEBIT, with the reason code of the bank.

-- An item is returned once, whatever two transactions try at the same
-- time.
CREATE UNIQUE INDEX payments_return_once ON payments (collection_item_id, charge_id) WHERE method = 'RETURN';

-- A RETURN belongs to an item and has one of the reason codes the module
-- knows; no other payment has a reason code.
CREATE TRIGGER payments_return_reason BEFORE INSERT ON payments
WHEN (NEW.method = 'RETURN' AND (NEW.collection_item_id IS NULL OR NEW.return_reason IS NULL
		OR NEW.return_reason NOT IN ('AC04', 'AC06', 'AM04', 'MD01', 'MD06', 'MS02', 'SL01', 'OTHER')))
	OR (NEW.method <> 'RETURN' AND NEW.return_reason IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'invalid return');
END;
