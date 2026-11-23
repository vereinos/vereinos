-- B2a: SEPA mandates with an encrypted IBAN, the audit log and the key
-- check (docs/konzept-beitraege.md, sections 4, 8 and 9). The fields of
-- B2b (amend, old_iban_enc, holder_address, bic) come later.

-- key_check is an HMAC of the data key over a fixed text (crypt.Check);
-- mandate_seq the last number of a mandate reference, never used twice.
ALTER TABLE settings ADD COLUMN key_check TEXT CHECK (key_check IS NULL OR length(key_check) = 64);
ALTER TABLE settings ADD COLUMN mandate_seq INTEGER NOT NULL DEFAULT 0 CHECK (mandate_seq >= 0);

-- iban_enc is nonce‖ciphertext of AES-256-GCM with the mandate ID as
-- additional data; iban_hmac finds the same IBAN again; iban_head (country
-- and check digits) and iban_last4 are what lists show. retain_until is
-- set by the store when the mandate ends (MandateRetainUntil), never
-- taken from the API.
CREATE TABLE mandates (
	id TEXT PRIMARY KEY,
	reference TEXT NOT NULL UNIQUE CHECK (length(reference) BETWEEN 1 AND 35),
	holder_name TEXT NOT NULL CHECK (length(holder_name) BETWEEN 1 AND 70),
	holder_member TEXT CHECK (holder_member IS NULL OR length(holder_member) BETWEEN 1 AND 64),
	iban_enc BLOB NOT NULL,
	iban_hmac TEXT NOT NULL CHECK (length(iban_hmac) = 64),
	iban_head TEXT NOT NULL CHECK (length(iban_head) = 4),
	iban_last4 TEXT NOT NULL CHECK (length(iban_last4) = 4),
	signed_on TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('ACTIVE', 'REVOKED', 'EXPIRED', 'INVALID')),
	last_collected_on TEXT,
	ended_on TEXT,
	created_by_sub TEXT,
	updated_by_sub TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	retain_until TEXT,
	CHECK ((ended_on IS NULL) = (retain_until IS NULL)),
	CHECK (status = 'ACTIVE' OR ended_on IS NOT NULL)
) STRICT;
CREATE INDEX mandates_iban_hmac ON mandates (iban_hmac);
CREATE INDEX mandates_holder_member ON mandates (holder_member) WHERE holder_member IS NOT NULL;
CREATE INDEX mandates_retain_until ON mandates (retain_until) WHERE retain_until IS NOT NULL;
CREATE INDEX mandates_created_by_sub ON mandates (created_by_sub) WHERE created_by_sub IS NOT NULL;
CREATE INDEX mandates_updated_by_sub ON mandates (updated_by_sub) WHERE updated_by_sub IS NOT NULL;

-- A member erased by the core (/vos/erase) whose data stays in a mandate
-- (as account holder, or as payer of a revoked one) until the mandate
-- goes: so that a second erasure answers the same.
CREATE TABLE mandate_holds (
	member TEXT NOT NULL CHECK (length(member) BETWEEN 1 AND 64),
	mandate_id TEXT NOT NULL REFERENCES mandates (id) ON DELETE CASCADE,
	PRIMARY KEY (member, mandate_id)
) STRICT;
CREATE INDEX mandate_holds_mandate ON mandate_holds (mandate_id);

ALTER TABLE payers ADD COLUMN mandate_id TEXT REFERENCES mandates (id) ON DELETE SET NULL;
CREATE INDEX payers_mandate ON payers (mandate_id) WHERE mandate_id IS NOT NULL;

-- The audit log: who did what to which object, without IBAN or names.
-- The actions are constants in Go (store.Audit*), so later jobs add
-- actions without a new table. Rows never change; the trigger against an
-- early DELETE is written at every start from store.AuditRetainYears
-- (store.ensureAuditTrigger).
CREATE TABLE audit (
	id TEXT PRIMARY KEY,
	at TEXT NOT NULL,
	sub TEXT,
	action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 32 AND action NOT GLOB '*[^A-Z_]*'),
	object_id TEXT CHECK (object_id IS NULL OR length(object_id) BETWEEN 1 AND 64),
	detail TEXT CHECK (detail IS NULL OR (length(detail) BETWEEN 1 AND 64 AND detail NOT GLOB '*[^A-Z_]*'))
) STRICT;
CREATE INDEX audit_at ON audit (at);
CREATE INDEX audit_sub ON audit (sub) WHERE sub IS NOT NULL;

CREATE TRIGGER audit_immutable BEFORE UPDATE ON audit
BEGIN
	SELECT RAISE(ABORT, 'audit is immutable');
END;
