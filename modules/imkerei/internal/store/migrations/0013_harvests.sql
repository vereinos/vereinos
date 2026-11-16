-- Honey harvests, modelled on Harvest, HarvestHive and HarvestAction of
-- Stockkarte. A harvest belongs to an apiary and goes with it; honey_type
-- and water_content are new. A harvest has no creator: only its HARVEST
-- actions name whoever finished it.
CREATE TABLE harvests (
	id                TEXT PRIMARY KEY,
	apiary_id         TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	date              TEXT NOT NULL,
	status            TEXT NOT NULL CHECK (status IN ('DRAFT', 'IN_PROGRESS', 'COMPLETED')),
	total_weight      REAL CHECK (total_weight > 0 AND total_weight <= 100000),
	total_weight_unit TEXT NOT NULL DEFAULT 'kg' CHECK (total_weight_unit IN ('kg', 'g')),
	honey_type        TEXT,
	water_content     REAL CHECK (water_content BETWEEN 10 AND 30),
	notes             TEXT,
	created_at        TEXT NOT NULL,
	updated_at        TEXT NOT NULL
) STRICT;

CREATE INDEX harvests_apiary_date ON harvests (apiary_id, date);

-- The hives of a harvest. hive_name is copied when the row is written, so
-- the harvest still names a hive deleted for good (hive_id NULL).
CREATE TABLE harvest_hives (
	id                TEXT PRIMARY KEY,
	harvest_id        TEXT NOT NULL REFERENCES harvests (id) ON DELETE CASCADE,
	hive_id           TEXT REFERENCES hives (id) ON DELETE SET NULL,
	hive_name         TEXT NOT NULL,
	frames_taken      INTEGER NOT NULL CHECK (frames_taken BETWEEN 1 AND 100),
	honey_amount      REAL CHECK (honey_amount >= 0),
	honey_amount_unit TEXT NOT NULL DEFAULT 'kg' CHECK (honey_amount_unit IN ('kg', 'g')),
	honey_percentage  REAL CHECK (honey_percentage BETWEEN 0 AND 100),
	UNIQUE (harvest_id, hive_id)
) STRICT;

CREATE INDEX harvest_hives_hive ON harvest_hives (hive_id);

-- The harvest a HARVEST action was made by when it was finished.
ALTER TABLE actions ADD COLUMN harvest_id TEXT REFERENCES harvests (id) ON DELETE SET NULL;

CREATE INDEX actions_harvest ON actions (harvest_id);

-- The details of a HARVEST: the honey of the hive.
CREATE TABLE harvest_actions (
	action_id TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	amount    REAL NOT NULL CHECK (amount > 0),
	unit      TEXT NOT NULL CHECK (unit IN ('kg', 'g'))
) STRICT;
