-- S2b: collective receipts, prints, revocation with replacement and the
-- simplified proof (§ 50 Abs. 4 EStDV; docs/konzept-spenden.md, section 6).
-- donations.method also takes BANK_DEPOSIT; store.allowBankDeposit adds
-- it to the CHECK in the transaction of this migration.

-- The detail of the audit log may hold digits: ADDRESS_READ_CORE names
-- how many addresses one request to the core asked for. SQLite cannot
-- change a CHECK, so the table is copied; its triggers go with the old
-- table without firing and come back here (audit_retained at every start,
-- store.ensureAuditTrigger).
CREATE TABLE audit_s2b (
	id TEXT PRIMARY KEY,
	at TEXT NOT NULL,
	sub TEXT,
	action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 32 AND action NOT GLOB '*[^A-Z_]*'),
	object_id TEXT NOT NULL CHECK (length(object_id) BETWEEN 1 AND 64),
	detail TEXT CHECK (detail IS NULL OR (length(detail) BETWEEN 1 AND 64 AND detail NOT GLOB '*[^A-Z0-9_]*'))
) STRICT;
INSERT INTO audit_s2b (id, at, sub, action, object_id, detail) SELECT id, at, sub, action, object_id, detail FROM audit;
DROP TABLE audit;
ALTER TABLE audit_s2b RENAME TO audit;
CREATE INDEX audit_at ON audit (at);
CREATE INDEX audit_sub ON audit (sub) WHERE sub IS NOT NULL;
CREATE TRIGGER audit_immutable BEFORE UPDATE ON audit
BEGIN
	SELECT RAISE(ABORT, 'audit is immutable');
END;

-- A revoked receipt is replaced at most once.
CREATE UNIQUE INDEX receipts_replaces_id ON receipts (replaces_id) WHERE replaces_id IS NOT NULL;

-- Every output of the page of a receipt: the first is the original, every
-- later one a second copy (Zweitschrift). Rows are only added; they go
-- with their receipt.
CREATE TABLE receipt_prints (
	receipt_id TEXT NOT NULL REFERENCES receipts (id),
	printed_at TEXT NOT NULL
) STRICT;
CREATE INDEX receipt_prints_receipt_id ON receipt_prints (receipt_id);
-- Receipts of S2a were answered with their page when issued.
INSERT INTO receipt_prints (receipt_id, printed_at) SELECT id, created_at FROM receipts;

CREATE TRIGGER receipt_prints_immutable BEFORE UPDATE ON receipt_prints
BEGIN
	SELECT RAISE(ABORT, 'receipt prints are immutable');
END;

CREATE TRIGGER receipt_prints_retained BEFORE DELETE ON receipt_prints
WHEN EXISTS (SELECT 1 FROM receipts WHERE id = OLD.receipt_id AND retain_until >= date('now'))
BEGIN
	SELECT RAISE(ABORT, 'receipt print is retained');
END;

-- The simplified proof of a donation up to 300 € (Beleg zum vereinfachten
-- Zuwendungsnachweis): html_enc is AES-256-GCM of the page without footer
-- (additional data "simple_proofs.html:" || id), html_sha256 the SHA-256
-- of that plain page. A donation has a proof or a valid receipt, never
-- both (the triggers below and the transaction of the store).
CREATE TABLE simple_proofs (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	donation_id TEXT NOT NULL UNIQUE REFERENCES donations (id),
	issued_on TEXT NOT NULL CHECK (issued_on GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(issued_on) = issued_on),
	html_enc BLOB NOT NULL CHECK (length(html_enc) BETWEEN 29 AND 65564),
	html_sha256 TEXT NOT NULL CHECK (length(html_sha256) = 64 AND html_sha256 NOT GLOB '*[^0-9a-f]*'),
	issued_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until)
) STRICT;
CREATE INDEX simple_proofs_issued_on ON simple_proofs (issued_on);
CREATE INDEX simple_proofs_retain_until ON simple_proofs (retain_until);
CREATE INDEX simple_proofs_issued_by_sub ON simple_proofs (issued_by_sub) WHERE issued_by_sub IS NOT NULL;

-- Only issued_by_sub may be cleared (/vos/erase of the account) and
-- retain_until extended.
CREATE TRIGGER simple_proofs_immutable BEFORE UPDATE ON simple_proofs
WHEN NEW.id IS NOT OLD.id OR NEW.donation_id IS NOT OLD.donation_id OR NEW.issued_on IS NOT OLD.issued_on
	OR NEW.html_enc IS NOT OLD.html_enc OR NEW.html_sha256 IS NOT OLD.html_sha256 OR NEW.created_at IS NOT OLD.created_at
	OR NEW.retain_until < OLD.retain_until
	OR (NEW.issued_by_sub IS NOT OLD.issued_by_sub AND NEW.issued_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'simple proofs are immutable');
END;

CREATE TRIGGER simple_proofs_retained BEFORE DELETE ON simple_proofs
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'simple proof is retained');
END;

CREATE TRIGGER simple_proofs_receipted BEFORE INSERT ON simple_proofs
WHEN EXISTS (SELECT 1 FROM receipt_items WHERE donation_id = NEW.donation_id AND active = 1)
BEGIN
	SELECT RAISE(ABORT, 'donation is receipted');
END;

-- A proven donation is not cancelled: a proof cannot be taken back.
CREATE TRIGGER donations_proven BEFORE INSERT ON donations
WHEN NEW.cancels_id IS NOT NULL AND EXISTS (SELECT 1 FROM simple_proofs WHERE donation_id = NEW.cancels_id)
BEGIN
	SELECT RAISE(ABORT, 'donation has a simple proof');
END;

CREATE TRIGGER receipt_items_proven BEFORE INSERT ON receipt_items
WHEN NEW.active = 1 AND EXISTS (SELECT 1 FROM simple_proofs WHERE donation_id = NEW.donation_id)
BEGIN
	SELECT RAISE(ABORT, 'donation has a simple proof');
END;
