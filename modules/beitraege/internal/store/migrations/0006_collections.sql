-- B3a-1: collections of direct debits (docs/konzept-beitraege.md,
-- sections 4, 5.4 and 9). The file itself is never stored (E12): the
-- module writes it anew from these rows at every download and compares
-- it with file_sha256. Collections, their items and the charges of an
-- item are receipts: they never change (state aside) and go only once
-- retain_until has passed, set by the store (RetainUntil of the day of
-- collection), never taken from the API.

-- restore_ack is the time of the restore marker (VOS_RESTORED_AT_FILE)
-- someone with beitraege.einziehen last confirmed, RFC 3339 in UTC.
ALTER TABLE settings ADD COLUMN restore_ack TEXT;

-- count and total_cents are NbOfTxs and CtrlSum of the file;
-- creditor_iban_last4 what the list shows of the account of the club.
CREATE TABLE collections (
	id TEXT PRIMARY KEY,
	msg_id TEXT NOT NULL CHECK (length(msg_id) BETWEEN 1 AND 35),
	collection_date TEXT NOT NULL CHECK (collection_date GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]'),
	count INTEGER NOT NULL CHECK (count >= 1),
	total_cents INTEGER NOT NULL CHECK (total_cents >= 1),
	creditor_iban_last4 TEXT NOT NULL CHECK (length(creditor_iban_last4) = 4),
	file_sha256 TEXT NOT NULL CHECK (length(file_sha256) = 64 AND file_sha256 NOT GLOB '*[^0-9a-f]*'),
	state TEXT NOT NULL CHECK (state IN ('CREATED', 'SUBMITTED', 'BOOKED', 'DISCARDED', 'REJECTED')),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	state_by_sub TEXT,
	state_at TEXT NOT NULL,
	retain_until TEXT NOT NULL
) STRICT;
CREATE INDEX collections_state ON collections (state, created_at);
CREATE INDEX collections_created_by_sub ON collections (created_by_sub) WHERE created_by_sub IS NOT NULL;
CREATE INDEX collections_state_by_sub ON collections (state_by_sub) WHERE state_by_sub IS NOT NULL;

-- One item per mandate. mandate_id has no foreign key: a mandate goes 14
-- months after its end, the item stays a receipt for years; the
-- reference and the account holder are copies for that. amend_* are what
-- the mandate had to report when the collection was created (B3a-2
-- clears the mandate's own fields after booking from these).
CREATE TABLE collection_items (
	id TEXT PRIMARY KEY,
	collection_id TEXT NOT NULL REFERENCES collections (id),
	mandate_id TEXT NOT NULL,
	mandate_reference TEXT NOT NULL CHECK (length(mandate_reference) BETWEEN 1 AND 35),
	end_to_end_id TEXT NOT NULL CHECK (length(end_to_end_id) BETWEEN 1 AND 35),
	amount_cents INTEGER NOT NULL CHECK (amount_cents >= 1),
	holder_name TEXT NOT NULL CHECK (length(holder_name) BETWEEN 1 AND 70),
	iban_last4 TEXT NOT NULL CHECK (length(iban_last4) = 4),
	amend_smnda INTEGER NOT NULL CHECK (amend_smnda IN (0, 1)),
	amend_old_creditor_id TEXT CHECK (amend_old_creditor_id IS NULL OR
		(length(amend_old_creditor_id) BETWEEN 8 AND 35 AND amend_old_creditor_id NOT GLOB '*[^A-Z0-9]*')),
	retain_until TEXT NOT NULL,
	UNIQUE (collection_id, mandate_id)
) STRICT;
CREATE INDEX collection_items_mandate ON collection_items (mandate_id);

-- The charges an item collects, each with the open amount of its key.
-- charge_id has no foreign key: charges are purged per key by their own
-- retention, which may end before that of the collection.
CREATE TABLE collection_item_charges (
	item_id TEXT NOT NULL REFERENCES collection_items (id),
	charge_id TEXT NOT NULL,
	amount_cents INTEGER NOT NULL CHECK (amount_cents >= 1),
	PRIMARY KEY (item_id, charge_id)
) STRICT;
CREATE INDEX collection_item_charges_charge ON collection_item_charges (charge_id);

-- Of a collection only the state changes, along CREATED → SUBMITTED |
-- DISCARDED and SUBMITTED → BOOKED | REJECTED, with who and when; the
-- erasure of an account sets created_by_sub and state_by_sub to NULL.
CREATE TRIGGER collections_immutable BEFORE UPDATE ON collections
WHEN NOT (NEW.id IS OLD.id AND NEW.msg_id IS OLD.msg_id AND NEW.collection_date IS OLD.collection_date
	AND NEW.count IS OLD.count AND NEW.total_cents IS OLD.total_cents AND NEW.creditor_iban_last4 IS OLD.creditor_iban_last4
	AND NEW.file_sha256 IS OLD.file_sha256 AND NEW.created_at IS OLD.created_at AND NEW.retain_until IS OLD.retain_until
	AND (NEW.created_by_sub IS OLD.created_by_sub OR NEW.created_by_sub IS NULL)
	AND (NEW.state IS OLD.state
		OR (OLD.state = 'CREATED' AND NEW.state IN ('SUBMITTED', 'DISCARDED'))
		OR (OLD.state = 'SUBMITTED' AND NEW.state IN ('BOOKED', 'REJECTED'))))
BEGIN
	SELECT RAISE(ABORT, 'collections are immutable');
END;

CREATE TRIGGER collections_retained BEFORE DELETE ON collections
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'collection is retained');
END;

CREATE TRIGGER collection_items_immutable BEFORE UPDATE ON collection_items
BEGIN
	SELECT RAISE(ABORT, 'collection items are immutable');
END;

CREATE TRIGGER collection_items_retained BEFORE DELETE ON collection_items
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'collection item is retained');
END;

CREATE TRIGGER collection_item_charges_immutable BEFORE UPDATE ON collection_item_charges
BEGIN
	SELECT RAISE(ABORT, 'collection item charges are immutable');
END;

CREATE TRIGGER collection_item_charges_retained BEFORE DELETE ON collection_item_charges
WHEN coalesce((SELECT retain_until FROM collection_items WHERE id = OLD.item_id), '9999-12-31') >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'collection item charge is retained');
END;

-- as_holder: the member held the account of the mandate (and not only
-- paid through it); only then do the items of the mandate carry data of
-- them. Holds from before: a payer was held only on a revoked mandate,
-- and a revoked mandate never changes status, so a hold on any other is
-- one as account holder. On a revoked one it cannot be told and stays 0:
-- rather show nothing than the debits of others.
ALTER TABLE mandate_holds ADD COLUMN as_holder INTEGER NOT NULL DEFAULT 0 CHECK (as_holder IN (0, 1));
UPDATE mandate_holds SET as_holder = 1 WHERE mandate_id IN (SELECT id FROM mandates WHERE status <> 'REVOKED');
