-- B1b: charges, payments and holds of erased members
-- (docs/konzept-beitraege.md, sections 4 and 8). Charges and payments are
-- receipts: they never change (one exception below) and go only once
-- retain_until has passed, in the daily purge (Store.PurgeCharges).
-- retain_until is set by the store when a row is written (RetainUntil),
-- never taken from the API.

-- A charge is what a member owes for a fee type in a period, or the
-- cancellation of one (cancels_charge_id, same revision, amount negated).
-- A correction is a cancellation and a new charge with revision + 1.
-- base_cents is the base after proration, reduction a JSON copy of the
-- reduction applied (name, kind, value) or NULL.
CREATE TABLE charges (
	id TEXT PRIMARY KEY,
	member TEXT NOT NULL CHECK (length(member) BETWEEN 1 AND 64),
	fee_type_id TEXT NOT NULL CHECK (length(fee_type_id) BETWEEN 1 AND 64),
	department_id TEXT NOT NULL CHECK (length(department_id) BETWEEN 1 AND 64),
	period TEXT NOT NULL CHECK (period GLOB '[0-9][0-9][0-9][0-9]' OR period GLOB '[0-9][0-9][0-9][0-9]-H[12]'
		OR period GLOB '[0-9][0-9][0-9][0-9]-Q[1-4]' OR period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'),
	revision INTEGER NOT NULL CHECK (revision >= 1),
	due_on TEXT NOT NULL,
	base_cents INTEGER NOT NULL CHECK (base_cents BETWEEN 0 AND 10000000),
	reduction TEXT CHECK (reduction IS NULL OR json_valid(reduction)),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN -10000000 AND 10000000),
	cancels_charge_id TEXT REFERENCES charges (id),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL,
	CHECK ((cancels_charge_id IS NULL AND amount_cents >= 0) OR (cancels_charge_id IS NOT NULL AND amount_cents <= 0))
) STRICT;
CREATE UNIQUE INDEX charges_key_revision ON charges (member, fee_type_id, period, revision) WHERE cancels_charge_id IS NULL;
CREATE UNIQUE INDEX charges_cancels ON charges (cancels_charge_id) WHERE cancels_charge_id IS NOT NULL;
CREATE INDEX charges_period ON charges (period);
CREATE INDEX charges_created_by_sub ON charges (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- A payment to a charge: positive what came in, negative a refund (and
-- with B3 a return). OFFSET moves credit between two charges of the same
-- member as a pair -x/+x. DEBIT and RETURN come with B3; the API does not
-- take them yet. collection_item_id stays NULL until B3.
CREATE TABLE payments (
	id TEXT PRIMARY KEY,
	charge_id TEXT NOT NULL REFERENCES charges (id),
	amount_cents INTEGER NOT NULL CHECK (amount_cents <> 0 AND amount_cents BETWEEN -10000000 AND 10000000),
	paid_on TEXT NOT NULL,
	method TEXT NOT NULL CHECK (method IN ('DEBIT', 'TRANSFER', 'CASH', 'RETURN', 'REFUND', 'OFFSET', 'OTHER')),
	collection_item_id TEXT,
	return_reason TEXT,
	note TEXT CHECK (note IS NULL OR length(note) <= 200),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL,
	CHECK (method NOT IN ('DEBIT', 'TRANSFER', 'CASH', 'OTHER') OR amount_cents > 0),
	CHECK (method NOT IN ('REFUND', 'RETURN') OR amount_cents < 0)
) STRICT;
CREATE INDEX payments_charge ON payments (charge_id);
CREATE INDEX payments_created_by_sub ON payments (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- A member erased by the core (/vos/erase) whose charges are retained:
-- they serve only for keeping and settling the books (Art. 18 GDPR).
CREATE TABLE member_holds (
	member TEXT PRIMARY KEY CHECK (length(member) BETWEEN 1 AND 64),
	held_since TEXT NOT NULL
) STRICT;

-- Charges and payments never change. The one exception: created_by_sub
-- goes to NULL when the core erases the account, every other column
-- stays. They go only once retain_until has passed.
CREATE TRIGGER charges_immutable BEFORE UPDATE ON charges
WHEN NOT (NEW.created_by_sub IS NULL
	AND NEW.id IS OLD.id AND NEW.member IS OLD.member AND NEW.fee_type_id IS OLD.fee_type_id
	AND NEW.department_id IS OLD.department_id AND NEW.period IS OLD.period AND NEW.revision IS OLD.revision
	AND NEW.due_on IS OLD.due_on AND NEW.base_cents IS OLD.base_cents AND NEW.reduction IS OLD.reduction
	AND NEW.amount_cents IS OLD.amount_cents AND NEW.cancels_charge_id IS OLD.cancels_charge_id
	AND NEW.created_at IS OLD.created_at AND NEW.retain_until IS OLD.retain_until)
BEGIN
	SELECT RAISE(ABORT, 'charges are immutable');
END;

CREATE TRIGGER charges_retained BEFORE DELETE ON charges
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'charge is retained');
END;

CREATE TRIGGER payments_immutable BEFORE UPDATE ON payments
WHEN NOT (NEW.created_by_sub IS NULL
	AND NEW.id IS OLD.id AND NEW.charge_id IS OLD.charge_id AND NEW.amount_cents IS OLD.amount_cents
	AND NEW.paid_on IS OLD.paid_on AND NEW.method IS OLD.method AND NEW.collection_item_id IS OLD.collection_item_id
	AND NEW.return_reason IS OLD.return_reason AND NEW.note IS OLD.note
	AND NEW.created_at IS OLD.created_at AND NEW.retain_until IS OLD.retain_until)
BEGIN
	SELECT RAISE(ABORT, 'payments are immutable');
END;

CREATE TRIGGER payments_retained BEFORE DELETE ON payments
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'payment is retained');
END;
