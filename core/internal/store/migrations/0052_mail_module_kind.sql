-- Kinds of module mail, K5-ii-e (sdk/mail.md, docs/datenschutz/modulmail.md):
-- a module may name the kind of a message, one of provides.mail of its
-- manifest, so the access report and the record of processing activities
-- show what a module writes for. NULL is a message without a kind, as
-- every message before this migration and every one of a module that
-- declares none. The column follows the retention of its row.
ALTER TABLE mail_module_messages ADD COLUMN kind TEXT NULL CHECK (kind IS NULL OR length(kind) BETWEEN 1 AND 64);
