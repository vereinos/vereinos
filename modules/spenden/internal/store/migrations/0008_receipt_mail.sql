-- S5-ii: the mail "Zuwendungsbestätigung liegt bereit" over core.mail.send
-- (sdk/mail.md). Only additions.

-- The switch of the club, off from the start: the update alone sends no
-- mail.
ALTER TABLE settings ADD COLUMN member_mail INTEGER NOT NULL DEFAULT 0 CHECK (member_mail IN (0, 1));

-- One row per receipt of a member issued while member_mail was on; the
-- receipts of before get none. No personal data besides the receipt:
-- the worker reads the pseudonym from the donor. PENDING waits for the
-- worker (not_before), QUEUED the core took it (message_id), FAILED and
-- SKIPPED are final with their code. The row goes with its receipt.
CREATE TABLE receipt_mails (
	receipt_id TEXT PRIMARY KEY REFERENCES receipts (id) ON DELETE CASCADE,
	state TEXT NOT NULL CHECK (state IN ('PENDING', 'QUEUED', 'FAILED', 'SKIPPED')),
	code TEXT CHECK (code IS NULL OR (length(code) BETWEEN 1 AND 32 AND code NOT GLOB '*[^a-z_]*')),
	message_id TEXT CHECK (message_id IS NULL OR (length(message_id) BETWEEN 1 AND 64 AND message_id NOT GLOB '*[^0-9A-Za-z-]*')),
	attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 100),
	not_before TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	CHECK ((state = 'QUEUED') = (message_id IS NOT NULL)),
	CHECK ((state IN ('FAILED', 'SKIPPED')) = (code IS NOT NULL))
) STRICT;
CREATE INDEX receipt_mails_pending ON receipt_mails (not_before) WHERE state = 'PENDING';
