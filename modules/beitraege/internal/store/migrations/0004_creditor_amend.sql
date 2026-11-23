-- B2b: the club as creditor, changes of a mandate (SMNDA, new creditor
-- ID), its end by revocation or expiry, and the pre-notifications printed
-- on the mandate form (docs/konzept-beitraege.md, sections 4, 5 and 8).

-- The creditor: name and address as printed on the mandate form, the
-- creditor identifier, the account of the club sealed like a mandate's
-- IBAN (additional data settings.creditor_iban). All set together by
-- PUT /api/settings/creditor, or none.
ALTER TABLE settings ADD COLUMN creditor_name TEXT CHECK (creditor_name IS NULL OR length(creditor_name) BETWEEN 1 AND 70);
ALTER TABLE settings ADD COLUMN creditor_address TEXT CHECK (creditor_address IS NULL OR length(creditor_address) BETWEEN 1 AND 140);
ALTER TABLE settings ADD COLUMN creditor_id TEXT CHECK (creditor_id IS NULL OR
	(length(creditor_id) BETWEEN 8 AND 35 AND creditor_id NOT GLOB '*[^A-Z0-9]*'));
ALTER TABLE settings ADD COLUMN creditor_iban_enc BLOB;
ALTER TABLE settings ADD COLUMN creditor_iban_head TEXT CHECK (creditor_iban_head IS NULL OR length(creditor_iban_head) = 4);
ALTER TABLE settings ADD COLUMN creditor_iban_last4 TEXT CHECK (creditor_iban_last4 IS NULL OR length(creditor_iban_last4) = 4);
ALTER TABLE settings ADD COLUMN creditor_changed_by_sub TEXT;
ALTER TABLE settings ADD COLUMN creditor_changed_at TEXT CHECK (
	(creditor_changed_at IS NULL) = (creditor_id IS NULL) AND
	(creditor_id IS NULL) = (creditor_name IS NULL) AND
	(creditor_id IS NULL) = (creditor_address IS NULL) AND
	(creditor_id IS NULL) = (creditor_iban_enc IS NULL) AND
	(creditor_id IS NULL) = (creditor_iban_head IS NULL) AND
	(creditor_id IS NULL) = (creditor_iban_last4 IS NULL));

-- What the next collection must report as changed: amend_smnda after a
-- new IBAN, amend_old_creditor_id after a new creditor ID. Columns, not
-- JSON: both may be pending at once, and no IBAN can land in them; the
-- old IBAN is sealed in old_iban_enc (additional data: mandate ID and
-- "amended"). B3a clears them after the first booked collection.
ALTER TABLE mandates ADD COLUMN amend_smnda INTEGER NOT NULL DEFAULT 0 CHECK (amend_smnda IN (0, 1));
ALTER TABLE mandates ADD COLUMN amend_old_creditor_id TEXT CHECK (amend_old_creditor_id IS NULL OR
	(length(amend_old_creditor_id) BETWEEN 8 AND 35 AND amend_old_creditor_id NOT GLOB '*[^A-Z0-9]*'));
ALTER TABLE mandates ADD COLUMN old_iban_enc BLOB CHECK (old_iban_enc IS NULL OR amend_smnda = 1);
ALTER TABLE mandates ADD COLUMN iban_changed_on TEXT CHECK (amend_smnda = 0 OR iban_changed_on IS NOT NULL);
CREATE INDEX mandates_active ON mandates (iban_hmac) WHERE ended_on IS NULL;

-- A pre-notification: what will be collected through a mandate on a day,
-- as told to the account holder (FORM: the plan on the mandate form;
-- LIST and MAIL come with B3b). It goes with its mandate.
CREATE TABLE prenotices (
	id TEXT PRIMARY KEY,
	mandate_id TEXT NOT NULL REFERENCES mandates (id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	created_by_sub TEXT,
	amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
	due_on TEXT NOT NULL CHECK (length(due_on) = 10),
	source TEXT NOT NULL CHECK (source IN ('FORM', 'LIST', 'MAIL'))
) STRICT;
CREATE INDEX prenotices_mandate ON prenotices (mandate_id, due_on);
CREATE INDEX prenotices_created_by_sub ON prenotices (created_by_sub) WHERE created_by_sub IS NOT NULL;
CREATE INDEX settings_creditor_changed_by_sub ON settings (creditor_changed_by_sub) WHERE creditor_changed_by_sub IS NOT NULL;
