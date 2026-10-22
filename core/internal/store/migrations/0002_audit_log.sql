-- Audit log for administrative actions (package core/internal/audit).
-- Append-only: rows hold IDs and short details, never plain personal data.
-- No foreign keys: entries must outlive the members and modules they name.
CREATE TABLE audit_log (
	seq         INTEGER PRIMARY KEY AUTOINCREMENT CHECK (seq > 0),
	at          TEXT NOT NULL,
	actor_type  TEXT NOT NULL CHECK (actor_type IN ('user', 'module', 'system')),
	actor_id    TEXT NOT NULL,
	action      TEXT NOT NULL,
	target_type TEXT NOT NULL DEFAULT '',
	target_id   TEXT NOT NULL DEFAULT '',
	details     TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details))
) STRICT;

CREATE INDEX audit_log_actor ON audit_log (actor_id);
CREATE INDEX audit_log_target ON audit_log (target_type, target_id);
CREATE INDEX audit_log_at ON audit_log (at);

-- Guards against bugs and stray SQL, not against someone who can write the
-- file. Rows are never changed; only rows past the minimum retention of 90
-- days may be deleted, which is all audit.Log.Purge needs.
CREATE TRIGGER audit_log_no_update
BEFORE UPDATE ON audit_log
BEGIN
	SELECT RAISE(ABORT, 'audit_log is append-only');
END;

CREATE TRIGGER audit_log_no_early_delete
BEFORE DELETE ON audit_log
WHEN OLD.at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-90 days')
BEGIN
	SELECT RAISE(ABORT, 'audit_log entries younger than 90 days cannot be deleted');
END;

-- An explicit seq may only be the number AUTOINCREMENT would hand out next
-- (the higher of sqlite_sequence and the stored maximum, plus one). This
-- rejects REPLACE, INSERT OR REPLACE and upserts on a stored row (they
-- delete it without firing the delete trigger, recursive_triggers is off),
-- reuse of a purged number and jumps ahead, which could exhaust the
-- sequence. NEW.seq of an insert without seq is not documented (-1 in
-- SQLite 3.45 and 3.54); the trigger works as long as it is NULL, at most
-- 0, or that next number. The CHECK rejects explicit values below 1.
CREATE TRIGGER audit_log_seq_in_order
BEFORE INSERT ON audit_log
WHEN NEW.seq > 0 AND NEW.seq <> 1 + max(
	coalesce((SELECT seq FROM sqlite_sequence WHERE name = 'audit_log'), 0),
	coalesce((SELECT max(seq) FROM audit_log), 0))
BEGIN
	SELECT RAISE(ABORT, 'audit_log is append-only');
END;
