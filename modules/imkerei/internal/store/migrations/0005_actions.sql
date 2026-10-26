-- Actions (what was done at a hive: feeding, frames, boxes, maintenance,
-- notes), modelled on Action and its detail models in Stockkarte. type
-- knows every value of ActionType, also those the module does not take
-- yet, so later stages need not rebuild the table.
--
-- inspection_id links an action to the inspection it was done at; then
-- hive_id and date follow those of the inspection. created_by_sub is the
-- pairwise subject of whoever created the action, never a name; it is set
-- to NULL as for inspections.
CREATE TABLE actions (
	id             TEXT PRIMARY KEY,
	hive_id        TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	inspection_id  TEXT REFERENCES inspections (id) ON DELETE CASCADE,
	type           TEXT NOT NULL CHECK (type IN ('FEEDING', 'TREATMENT', 'FRAME', 'HARVEST', 'BOX_CONFIGURATION',
		'MAINTENANCE', 'NOTE', 'STATUS_CHANGE', 'SPLIT', 'OTHER')),
	notes          TEXT,
	date           TEXT NOT NULL,
	created_by_sub TEXT,
	created_at     TEXT NOT NULL,
	updated_at     TEXT NOT NULL
) STRICT;

CREATE INDEX actions_hive_date ON actions (hive_id, date);
CREATE INDEX actions_inspection ON actions (inspection_id);
CREATE INDEX actions_type_hive ON actions (type, hive_id);
CREATE INDEX actions_created_by ON actions (created_by_sub);

-- The details of a FEEDING, with the old and the v2 fields of
-- FeedingAction. amount_g and sugar_g are derived by the module.
CREATE TABLE feeding_actions (
	action_id      TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	feed_type      TEXT NOT NULL,
	amount         REAL NOT NULL CHECK (amount > 0),
	unit           TEXT NOT NULL,
	concentration  TEXT,
	feed_type_id   TEXT,
	entered_amount REAL CHECK (entered_amount > 0),
	entered_unit   TEXT CHECK (entered_unit IN ('g', 'kg', 'ml', 'l')),
	amount_g       REAL CHECK (amount_g >= 0),
	density        REAL CHECK (density > 0),
	sugar_content  REAL CHECK (sugar_content BETWEEN 0 AND 100),
	sugar_g        REAL CHECK (sugar_g >= 0),
	water_added_ml REAL CHECK (water_added_ml >= 0)
) STRICT;

-- Frames added (positive) or taken (negative).
CREATE TABLE frame_actions (
	action_id TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	quantity  INTEGER NOT NULL CHECK (quantity BETWEEN -1000 AND 1000)
) STRICT;

-- A change of the boxes of a hive; boxes is the JSON list
-- [{"type","frameCount"}] of the boxes after it, by position.
CREATE TABLE box_configuration_actions (
	action_id      TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	boxes_added    INTEGER NOT NULL CHECK (boxes_added >= 0),
	boxes_removed  INTEGER NOT NULL CHECK (boxes_removed >= 0),
	frames_added   INTEGER NOT NULL CHECK (frames_added >= 0),
	frames_removed INTEGER NOT NULL CHECK (frames_removed >= 0),
	total_boxes    INTEGER NOT NULL CHECK (total_boxes >= 0),
	total_frames   INTEGER NOT NULL CHECK (total_frames >= 0),
	boxes          TEXT
) STRICT;

CREATE TABLE maintenance_actions (
	action_id TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	component TEXT NOT NULL CHECK (component IN ('BOX', 'BOTTOM_BOARD', 'COVER')),
	status    TEXT NOT NULL CHECK (status IN ('CLEANED', 'REPLACED'))
) STRICT;
