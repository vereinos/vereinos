-- Tasks per hive (W3): reminders from the flags of a completed inspection,
-- the end of a withdrawal period and the follow-ups of a harvest. A task
-- names no author and holds no free text. kind and source are open lists
-- (checked by the program), so that a later source such as varroa needs
-- no rebuild. due_date and notified_on are calendar days (YYYY-MM-DD) in
-- the time zone of the club; closed_at is set while the task is DONE or
-- DISMISSED.
CREATE TABLE tasks (
	id          TEXT PRIMARY KEY,
	hive_id     TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	apiary_id   TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	kind        TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 40),
	source      TEXT NOT NULL CHECK (length(source) BETWEEN 1 AND 40),
	source_id   TEXT,
	due_date    TEXT NOT NULL CHECK (due_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	status      TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'DONE', 'DISMISSED')),
	closed_at   TEXT,
	notified_on TEXT,
	created_at  TEXT NOT NULL,
	CHECK ((status = 'OPEN') = (closed_at IS NULL))
) STRICT;

-- At most one open task per hive and kind.
CREATE UNIQUE INDEX tasks_open_kind ON tasks (hive_id, kind) WHERE status = 'OPEN';
CREATE INDEX tasks_apiary_due ON tasks (apiary_id, status, due_date);
CREATE INDEX tasks_source ON tasks (source, source_id);
CREATE INDEX tasks_closed ON tasks (closed_at) WHERE closed_at IS NOT NULL;

-- A hive that moves takes its tasks along.
CREATE TRIGGER tasks_follow_hive AFTER UPDATE OF apiary_id ON hives
BEGIN
	UPDATE tasks SET apiary_id = NEW.apiary_id WHERE hive_id = NEW.id;
END;

-- A treatment that goes, however (on its own, with its inspection), takes
-- its open withdrawal task along.
CREATE TRIGGER tasks_treatment_gone AFTER DELETE ON actions
BEGIN
	DELETE FROM tasks WHERE source = 'treatment' AND source_id = OLD.id AND status = 'OPEN';
END;

-- Whether the account wants a notification of the core when tasks are
-- due; off unless switched on.
CREATE TABLE task_settings (
	sub    TEXT PRIMARY KEY,
	notify INTEGER NOT NULL DEFAULT 0 CHECK (notify IN (0, 1))
) STRICT;
