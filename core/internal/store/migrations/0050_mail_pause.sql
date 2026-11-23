-- Pausing a club mail run, K5-ii-c (docs/e-mail.md, "Anhalten und
-- Fortsetzen"; retention in docs/datenschutz/rundmail.md): the worker
-- leaves a run with paused_at set alone. Only an open run can be paused;
-- the column check is tested against the rows already there, which hold
-- NULL. No table is rebuilt.
ALTER TABLE mail_broadcasts ADD COLUMN paused_at TEXT NULL
	CHECK (paused_at IS NULL OR status IN ('queued', 'sending'));
