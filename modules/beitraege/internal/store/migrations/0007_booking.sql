-- B3a-2: booking a collection (docs/konzept-beitraege.md, sections 3, 4
-- and 9). Booking a SUBMITTED collection writes one DEBIT payment per
-- charge of an item, with collection_item_id set.

-- A charge of an item is paid by DEBIT once, whatever two transactions
-- try at the same time.
CREATE UNIQUE INDEX payments_debit_once ON payments (collection_item_id, charge_id) WHERE method = 'DEBIT';

-- iban_changed_at is when the IBAN last changed (RFC 3339 in UTC), next
-- to iban_changed_on: booking clears the SMNDA report only when the IBAN
-- did not change again after the collection was created. Rows from
-- before stay NULL; booking then compares iban_changed_on by day.
ALTER TABLE mandates ADD COLUMN iban_changed_at TEXT CHECK (iban_changed_at IS NULL OR amend_smnda = 1);
