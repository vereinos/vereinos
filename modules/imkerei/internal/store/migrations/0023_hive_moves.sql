-- Moves of hives between apiaries of one keeper (Wanderung). A table of
-- its own rather than a new type of actions: the CHECK of actions.type
-- would need a rebuild of that table. Hives moved before have no rows; no
-- history is made up for them.
--
-- move_group_id is shared by the hives moved together. from_name and
-- to_name copy the names of the apiaries when the row is written, so that
-- they outlive an apiary deleted later (its link becomes NULL). date is
-- the start of the day of the move in the time zone of the club.
-- created_by_sub is the pairwise subject of whoever moved the hive, never
-- a name; it is set to NULL as for actions.
CREATE TABLE hive_moves (
	id             TEXT PRIMARY KEY,
	hive_id        TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	move_group_id  TEXT NOT NULL,
	date           TEXT NOT NULL,
	from_apiary_id TEXT REFERENCES apiaries (id) ON DELETE SET NULL,
	to_apiary_id   TEXT REFERENCES apiaries (id) ON DELETE SET NULL,
	from_name      TEXT NOT NULL,
	to_name        TEXT NOT NULL,
	notes          TEXT CHECK (length(notes) <= 10000),
	created_by_sub TEXT,
	created_at     TEXT NOT NULL
) STRICT;

CREATE INDEX hive_moves_hive_date ON hive_moves (hive_id, date);
-- For the SET NULL when an apiary is deleted, and for erasure.
CREATE INDEX hive_moves_from ON hive_moves (from_apiary_id);
CREATE INDEX hive_moves_to ON hive_moves (to_apiary_id);
CREATE INDEX hive_moves_created_by ON hive_moves (created_by_sub);
