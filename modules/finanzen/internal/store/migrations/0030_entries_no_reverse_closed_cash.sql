-- F3a-v: nothing is booked on a closed (inactive) cash box, a reversal
-- neither (decided 2026-12-02). Second line behind Go (409
-- cash_box_closed): a reversal whose account is an inactive cash box is
-- refused; reactivating the box comes first. It checks new rows only, so
-- reversals booked before this migration stay as they are. A carry
-- correction is no reversal and still books on an inactive box.
CREATE TRIGGER entries_no_reverse_closed_cash BEFORE INSERT ON entries
WHEN NEW.reverses_id IS NOT NULL
	AND EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND kind = 'CASH' AND active = 0)
BEGIN
	SELECT RAISE(ABORT, 'nothing is reversed on a closed cash box');
END;
