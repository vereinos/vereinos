-- Reliable mail delivery, K5-ii-b (docs/e-mail.md; purpose and retention
-- in docs/datenschutz/rundmail.md and docs/datenschutz/modulmail.md):
-- pacing set per mailbox, retries of temporary failures, mandatory club
-- notices, objections the member sets and withdraws itself, and mail of
-- modules (core.mail.send). No address is stored here either.
--
-- The core opens the database with foreign_keys(1), which a migration
-- cannot turn off inside its transaction. So the order of (2) matters:
-- the new tables are filled first, the old queue goes before the old runs
-- (dropping the runs would otherwise delete the queue through its ON
-- DELETE CASCADE), and only then do the new tables take the old names;
-- RENAME rewrites the reference of the new queue to the new runs.

-- (1) Pacing of the mailbox: mails per minute, and per hour (0 = no
-- hourly limit). The defaults are the fixed pace of K5-ii-a.
ALTER TABLE mail_settings ADD COLUMN per_minute INTEGER NOT NULL DEFAULT 20 CHECK (per_minute BETWEEN 1 AND 60);
ALTER TABLE mail_settings ADD COLUMN per_hour INTEGER NOT NULL DEFAULT 0 CHECK (per_hour BETWEEN 0 AND 3600);

-- (2) Runs and their queue, rebuilt.
CREATE TABLE mail_broadcasts_new (
	id                 TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	created_by         TEXT NOT NULL CHECK (length(created_by) BETWEEN 1 AND 64),
	-- 'club': every active member, for a mandatory notice only.
	target_kind        TEXT NOT NULL CHECK (target_kind IN ('department', 'group', 'club')),
	-- '' for the club.
	target_id          TEXT NOT NULL CHECK (length(target_id) <= 64),
	-- 1: a mandatory notice under the statutes (Art. 6(1)(b) GDPR): no
	-- objection filter, no unsubscribe link.
	mandatory          INTEGER NOT NULL DEFAULT 0 CHECK (mandatory IN (0, 1)),
	lang               TEXT NOT NULL CHECK (lang IN ('de', 'en')),
	subject            TEXT NOT NULL CHECK (length(subject) <= 200),
	text               TEXT NOT NULL CHECK (length(text) <= 20000),
	status             TEXT NOT NULL CHECK (status IN ('queued', 'sending', 'done', 'cancelled', 'aborted')),
	recipients         INTEGER NOT NULL DEFAULT 0 CHECK (recipients >= 0),
	sent               INTEGER NOT NULL DEFAULT 0 CHECK (sent >= 0),
	failed             INTEGER NOT NULL DEFAULT 0 CHECK (failed >= 0),
	skipped_objection  INTEGER NOT NULL DEFAULT 0 CHECK (skipped_objection >= 0),
	skipped_no_address INTEGER NOT NULL DEFAULT 0 CHECK (skipped_no_address >= 0),
	created_at         TEXT NOT NULL,
	finished_at        TEXT,
	CHECK (status IN ('queued', 'sending') OR (subject = '' AND text = '')),
	CHECK ((finished_at IS NULL) = (status IN ('queued', 'sending'))),
	CHECK ((target_kind = 'club') = (target_id = '')),
	CHECK (target_kind <> 'club' OR mandatory = 1)
) STRICT;

CREATE TABLE mail_broadcast_recipients_new (
	broadcast_id TEXT NOT NULL REFERENCES mail_broadcasts_new (id) ON DELETE CASCADE,
	member_id    TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	-- Temporary failures so far; the member waits until not_before
	-- (RFC 3339, UTC; NULL: at once).
	attempts     INTEGER NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
	not_before   TEXT NULL,
	PRIMARY KEY (broadcast_id, member_id)
) STRICT;

INSERT INTO mail_broadcasts_new (id, created_by, target_kind, target_id, mandatory, lang, subject, text, status,
	recipients, sent, failed, skipped_objection, skipped_no_address, created_at, finished_at)
SELECT id, created_by, target_kind, target_id, 0, lang, subject, text, status,
	recipients, sent, failed, skipped_objection, skipped_no_address, created_at, finished_at
FROM mail_broadcasts;

INSERT INTO mail_broadcast_recipients_new (broadcast_id, member_id)
SELECT broadcast_id, member_id FROM mail_broadcast_recipients;

DROP TABLE mail_broadcast_recipients;
DROP TABLE mail_broadcasts;
ALTER TABLE mail_broadcasts_new RENAME TO mail_broadcasts;
ALTER TABLE mail_broadcast_recipients_new RENAME TO mail_broadcast_recipients;

CREATE INDEX mail_broadcasts_open ON mail_broadcasts (status, created_at);
CREATE INDEX mail_broadcasts_created ON mail_broadcasts (created_at);
CREATE INDEX mail_broadcasts_created_by ON mail_broadcasts (created_by, created_at);
CREATE INDEX mail_broadcast_recipients_member ON mail_broadcast_recipients (member_id);

-- (3) Objections, rebuilt: 'self' is the member through its own account
-- (Konto → Meine Daten), who alone can withdraw it.
CREATE TABLE mail_objections_new (
	member_id  TEXT NOT NULL PRIMARY KEY REFERENCES members (id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	source     TEXT NOT NULL CHECK (source IN ('link', 'admin', 'self'))
) STRICT;

INSERT INTO mail_objections_new (member_id, created_at, source)
SELECT member_id, created_at, source FROM mail_objections;

DROP TABLE mail_objections;
ALTER TABLE mail_objections_new RENAME TO mail_objections;

-- (4) Mail of modules (core.mail.send) to one member by pseudonym. Subject
-- and text stay only while the message is queued; the status row stays 90
-- days, then the daily purge deletes it. The erasure of the member takes
-- its rows along.
CREATE TABLE mail_module_messages (
	-- Random UUIDv4 from crypto/rand.
	id          TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	module_id   TEXT NOT NULL CHECK (length(module_id) BETWEEN 1 AND 64),
	member_id   TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	-- Idempotency key of the module, no personal data.
	key         TEXT NOT NULL CHECK (length(key) BETWEEN 1 AND 128),
	-- Language of subject, text and footer.
	lang        TEXT NOT NULL CHECK (lang IN ('de', 'en')),
	subject     TEXT NOT NULL CHECK (length(subject) <= 200),
	text        TEXT NOT NULL CHECK (length(text) <= 20000),
	status      TEXT NOT NULL CHECK (status IN ('queued', 'sent', 'failed', 'no_address')),
	-- Code of a failure (mail.SendError and the like), '' otherwise.
	code        TEXT NOT NULL DEFAULT '' CHECK (length(code) <= 32),
	attempts    INTEGER NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
	not_before  TEXT NULL,
	created_at  TEXT NOT NULL,
	finished_at TEXT NULL,
	UNIQUE (module_id, key),
	CHECK (status = 'queued' OR (subject = '' AND text = '')),
	CHECK ((finished_at IS NULL) = (status = 'queued'))
) STRICT;

CREATE INDEX mail_module_messages_open ON mail_module_messages (status, created_at);
CREATE INDEX mail_module_messages_created ON mail_module_messages (created_at);
CREATE INDEX mail_module_messages_module ON mail_module_messages (module_id, created_at);
CREATE INDEX mail_module_messages_member ON mail_module_messages (member_id);
