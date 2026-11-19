-- Receipts (PDF, JPEG, PNG, WebP) attached to a stock movement or a honey
-- lot; the content lies in the volume under files/<ab>/<sha256>. The
-- target has no foreign key: a protected receipt outlives its movement
-- while the medicine record holds it (medicine_record_holds.source_id is
-- the ID of the movement), and sales, invoices and cash reports (3e/3f)
-- will attach without a rebuild of the table. Protected is a receipt of
-- the purchase or correction of a veterinary medicine, an entry of the
-- medicine record: it cannot change and lives as long as the entry or
-- its hold, so retain_until stays NULL for it.
CREATE TABLE attachments (
	id             TEXT PRIMARY KEY,
	owner_sub      TEXT NOT NULL,
	sha256         TEXT NOT NULL CHECK (length(sha256) = 64),
	name           TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
	type           TEXT NOT NULL,
	size           INTEGER NOT NULL CHECK (size > 0),
	target_kind    TEXT NOT NULL CHECK (target_kind IN ('movement', 'lot', 'sale', 'invoice', 'cash_report')),
	target_id      TEXT NOT NULL,
	protected      INTEGER NOT NULL DEFAULT 0 CHECK (protected IN (0, 1)),
	retain_until   TEXT,
	created_by_sub TEXT,
	created_at     TEXT NOT NULL
) STRICT;

CREATE INDEX attachments_target ON attachments (owner_sub, target_kind, target_id);
CREATE INDEX attachments_sha256 ON attachments (sha256);
-- For the triggers below, which know the target but not its keeper.
CREATE INDEX attachments_target_id ON attachments (target_id);

-- Contents whose receipt went, until the module has looked whether
-- another receipt (of any keeper) still uses them and deleted the file
-- after the commit (files.Collect).
CREATE TABLE attachment_orphans (
	sha256 TEXT PRIMARY KEY
) STRICT, WITHOUT ROWID;

CREATE TRIGGER attachments_protected_update BEFORE UPDATE ON attachments
WHEN OLD.protected = 1
BEGIN
	SELECT RAISE(ABORT, 'attachment_protected');
END;

CREATE TRIGGER attachments_protected_delete BEFORE DELETE ON attachments
WHEN OLD.protected = 1 AND (
	EXISTS (SELECT 1 FROM stock_movements WHERE id = OLD.target_id)
	OR EXISTS (SELECT 1 FROM medicine_record_holds WHERE kind = 'ACQUISITION' AND source_id = OLD.target_id))
BEGIN
	SELECT RAISE(ABORT, 'attachment_protected');
END;

CREATE TRIGGER attachments_orphan AFTER DELETE ON attachments
BEGIN
	INSERT OR IGNORE INTO attachment_orphans (sha256) VALUES (OLD.sha256);
END;

-- Every way a movement or lot goes (deleting it, its filling or lot,
-- /vos/erase, cascades) takes its unprotected receipts along.
CREATE TRIGGER stock_movements_attachments AFTER DELETE ON stock_movements
BEGIN
	DELETE FROM attachments WHERE target_kind = 'movement' AND target_id = OLD.id AND protected = 0;
END;

CREATE TRIGGER honey_lots_attachments AFTER DELETE ON honey_lots
BEGIN
	DELETE FROM attachments WHERE target_kind = 'lot' AND target_id = OLD.id AND protected = 0;
END;
