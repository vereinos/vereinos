-- Club mail to a department or group, K5-ii-a (docs/e-mail.md, "Rundmail";
-- purpose and retention in docs/datenschutz/rundmail.md). Only package
-- broadcast reads and writes these tables. No address is stored here: the
-- core reads it from the member when it sends each mail.

-- (1) Objection (Art. 21 GDPR) of a member to club mail. It stays while the
-- member exists and goes with its erasure.
CREATE TABLE mail_objections (
	member_id  TEXT NOT NULL PRIMARY KEY REFERENCES members (id) ON DELETE CASCADE,
	-- When the objection came in (RFC 3339, UTC).
	created_at TEXT NOT NULL,
	-- 'link': the member used the link in a club mail; 'admin': recorded
	-- by the club on the member's request.
	source     TEXT NOT NULL CHECK (source IN ('link', 'admin'))
) STRICT;

-- (2) One run of a club mail. Subject and text stay only while the run is
-- open; afterwards only target, status and counters remain, for one year.
CREATE TABLE mail_broadcasts (
	-- Random UUIDv4 from crypto/rand.
	id                 TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- Pseudonymous ID of the account that sent it.
	created_by         TEXT NOT NULL CHECK (length(created_by) BETWEEN 1 AND 64),
	-- A department with its sub-departments, or a group.
	target_kind        TEXT NOT NULL CHECK (target_kind IN ('department', 'group')),
	target_id          TEXT NOT NULL CHECK (length(target_id) BETWEEN 1 AND 64),
	-- Language of the footer the core adds.
	lang               TEXT NOT NULL CHECK (lang IN ('de', 'en')),
	-- At most 200 and 20 000 characters (the service counts characters,
	-- SQLite counts them as well for TEXT).
	subject            TEXT NOT NULL CHECK (length(subject) <= 200),
	text               TEXT NOT NULL CHECK (length(text) <= 20000),
	status             TEXT NOT NULL CHECK (status IN ('queued', 'sending', 'done', 'cancelled', 'aborted')),
	-- Members expected to get the mail when the run was created, and what
	-- happened to each member of the queue.
	recipients         INTEGER NOT NULL DEFAULT 0 CHECK (recipients >= 0),
	sent               INTEGER NOT NULL DEFAULT 0 CHECK (sent >= 0),
	failed             INTEGER NOT NULL DEFAULT 0 CHECK (failed >= 0),
	skipped_objection  INTEGER NOT NULL DEFAULT 0 CHECK (skipped_objection >= 0),
	skipped_no_address INTEGER NOT NULL DEFAULT 0 CHECK (skipped_no_address >= 0),
	-- RFC 3339, UTC. finished_at is set exactly when the run has ended.
	created_at         TEXT NOT NULL,
	finished_at        TEXT,
	CHECK (status IN ('queued', 'sending') OR (subject = '' AND text = '')),
	CHECK ((finished_at IS NULL) = (status IN ('queued', 'sending')))
) STRICT;

-- The worker takes the oldest open run; the daily purge deletes by age,
-- the limits count the runs of an account.
CREATE INDEX mail_broadcasts_open ON mail_broadcasts (status, created_at);
CREATE INDEX mail_broadcasts_created ON mail_broadcasts (created_at);
CREATE INDEX mail_broadcasts_created_by ON mail_broadcasts (created_by, created_at);

-- (3) The queue of a run: the members still to try, by ID only. A row is
-- deleted when its mail is tried; no row outlives the run.
CREATE TABLE mail_broadcast_recipients (
	broadcast_id TEXT NOT NULL REFERENCES mail_broadcasts (id) ON DELETE CASCADE,
	-- The member; its erasure takes the row along.
	member_id    TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	PRIMARY KEY (broadcast_id, member_id)
) STRICT;

CREATE INDEX mail_broadcast_recipients_member ON mail_broadcast_recipients (member_id);

-- (4) core.mail.broadcast may be given with a scope (access.Scopable):
-- the triggers of 0046 again with the new list. Their messages stay the
-- same; store/scopedroles_test.go checks them and the list.
DROP TRIGGER scoped_role_assignments_scopable;
DROP TRIGGER role_rights_scopable_insert;
DROP TRIGGER role_rights_scopable_update;

CREATE TRIGGER scoped_role_assignments_scopable
BEFORE INSERT ON scoped_role_assignments
WHEN EXISTS (SELECT 1 FROM role_rights WHERE role_id = NEW.role_id
	AND "right" NOT IN ('core.mail.broadcast', 'core.members.read', 'core.members.write'))
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

CREATE TRIGGER role_rights_scopable_insert
BEFORE INSERT ON role_rights
WHEN NEW."right" NOT IN ('core.mail.broadcast', 'core.members.read', 'core.members.write')
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = NEW.role_id)
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

CREATE TRIGGER role_rights_scopable_update
BEFORE UPDATE ON role_rights
WHEN NEW."right" NOT IN ('core.mail.broadcast', 'core.members.read', 'core.members.write')
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = NEW.role_id)
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;
