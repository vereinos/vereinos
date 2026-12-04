-- The creditor ID a collection was written with: booking it after a
-- later change of the ID notes this one as the ID the bank knows, so the
-- next file reports the right original (X → Y → Z: Y, not X). NULL for
-- collections from before; they are booked as before.
ALTER TABLE collections ADD COLUMN creditor_id TEXT CHECK (creditor_id IS NULL OR
	(length(creditor_id) BETWEEN 8 AND 35 AND creditor_id NOT GLOB '*[^A-Z0-9]*'));

-- As in 0006, with creditor_id fixed too.
DROP TRIGGER collections_immutable;
CREATE TRIGGER collections_immutable BEFORE UPDATE ON collections
WHEN NOT (NEW.id IS OLD.id AND NEW.msg_id IS OLD.msg_id AND NEW.collection_date IS OLD.collection_date
	AND NEW.count IS OLD.count AND NEW.total_cents IS OLD.total_cents AND NEW.creditor_iban_last4 IS OLD.creditor_iban_last4
	AND NEW.file_sha256 IS OLD.file_sha256 AND NEW.created_at IS OLD.created_at AND NEW.retain_until IS OLD.retain_until
	AND NEW.creditor_id IS OLD.creditor_id
	AND (NEW.created_by_sub IS OLD.created_by_sub OR NEW.created_by_sub IS NULL)
	AND (NEW.state IS OLD.state
		OR (OLD.state = 'CREATED' AND NEW.state IN ('SUBMITTED', 'DISCARDED'))
		OR (OLD.state = 'SUBMITTED' AND NEW.state IN ('BOOKED', 'REJECTED'))))
BEGIN
	SELECT RAISE(ABORT, 'collections are immutable');
END;
