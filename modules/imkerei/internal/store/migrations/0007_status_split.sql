-- Status changes and splits (Ableger), modelled on StatusChangeAction and
-- SplitAction of Stockkarte.
--
-- The status of a hive follows to_status of its newest STATUS_CHANGE
-- action. from_status is the status before, NULL if not known.
CREATE TABLE status_change_actions (
	action_id   TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	from_status TEXT CHECK (from_status IS NULL OR from_status IN ('ACTIVE', 'INACTIVE', 'DEAD', 'SOLD', 'UNKNOWN', 'ARCHIVED')),
	to_status   TEXT NOT NULL CHECK (to_status IN ('ACTIVE', 'INACTIVE', 'DEAD', 'SOLD', 'UNKNOWN', 'ARCHIVED'))
) STRICT;

-- A split writes two SPLIT actions with one split_id: SOURCE at the mother,
-- NEW at the daughter. counterpart_hive_id is the other hive; it becomes
-- NULL when that hive is deleted.
CREATE TABLE split_actions (
	action_id           TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	split_id            TEXT NOT NULL,
	role                TEXT NOT NULL CHECK (role IN ('SOURCE', 'NEW')),
	counterpart_hive_id TEXT REFERENCES hives (id) ON DELETE SET NULL,
	frames_moved        INTEGER NOT NULL CHECK (frames_moved BETWEEN 0 AND 1000),
	queen_disposition   TEXT NOT NULL CHECK (queen_disposition IN ('STAYED_WITH_SOURCE', 'MOVED_TO_NEW', 'NEW_IS_QUEENLESS')),
	UNIQUE (split_id, role)
) STRICT;

-- For the SET NULL when a hive is deleted.
CREATE INDEX split_actions_counterpart ON split_actions (counterpart_hive_id);

-- The mother a hive was split from; NULL for every hive before.
ALTER TABLE hives ADD COLUMN parent_hive_id TEXT REFERENCES hives (id) ON DELETE SET NULL;

CREATE INDEX hives_parent ON hives (parent_hive_id);
