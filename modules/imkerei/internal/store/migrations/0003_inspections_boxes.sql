-- Boxes (Zargen) of a hive and inspections (Durchsichten) with their
-- observations, modelled on Box, Inspection and Observation of Stockkarte.
-- frame_size_id names a built-in frame size of the module (no table).
CREATE TABLE boxes (
	id              TEXT PRIMARY KEY,
	hive_id         TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	position        INTEGER NOT NULL CHECK (position >= 0),
	frame_count     INTEGER NOT NULL CHECK (frame_count >= 0),
	max_frame_count INTEGER NOT NULL DEFAULT 10 CHECK (max_frame_count >= 1),
	has_excluder    INTEGER NOT NULL DEFAULT 0 CHECK (has_excluder IN (0, 1)),
	type            TEXT NOT NULL CHECK (type IN ('BROOD', 'HONEY', 'FEEDER')),
	variant         TEXT CHECK (variant IN ('LANGSTROTH_DEEP', 'LANGSTROTH_MEDIUM', 'LANGSTROTH_SHALLOW', 'B_DEEP', 'B_SHALLOW',
		'DADANT', 'NATIONAL_DEEP', 'NATIONAL_SHALLOW', 'WARRE', 'TOP_BAR', 'DEUTSCH_NORMAL', 'DEUTSCH_NORMAL_1_5',
		'DEUTSCH_NORMAL_FLAT', 'DEUTSCH_NORMAL_HALF', 'ZANDER', 'ZANDER_1_5', 'ZANDER_FLAT', 'ZANDER_HALF', 'CUSTOM')),
	frame_size_id   TEXT,
	color           TEXT,
	added_at        TEXT NOT NULL,
	winterized      INTEGER NOT NULL DEFAULT 0 CHECK (winterized IN (0, 1)),
	UNIQUE (hive_id, position)
) STRICT;

-- created_by_sub is the pairwise subject of whoever created the
-- inspection, never a name. It is set to NULL when that subject is erased
-- or its share of the apiary expires; the inspection stays with the hive.
CREATE TABLE inspections (
	id                 TEXT PRIMARY KEY,
	hive_id            TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	date               TEXT NOT NULL,
	is_all_day         INTEGER NOT NULL DEFAULT 1 CHECK (is_all_day IN (0, 1)),
	temperature        REAL CHECK (temperature BETWEEN -50 AND 60),
	weather_conditions TEXT,
	notes              TEXT,
	status             TEXT NOT NULL CHECK (status IN ('SCHEDULED', 'OVERDUE', 'COMPLETED', 'CANCELLED')),
	created_by_sub     TEXT,
	overall_score      REAL CHECK (overall_score BETWEEN 0 AND 10),
	population_score   REAL CHECK (population_score BETWEEN 0 AND 10),
	stores_score       REAL CHECK (stores_score BETWEEN 0 AND 10),
	queen_score        REAL CHECK (queen_score BETWEEN 0 AND 10),
	created_at         TEXT NOT NULL,
	updated_at         TEXT NOT NULL
) STRICT;

CREATE INDEX inspections_hive_date ON inspections (hive_id, date);
CREATE INDEX inspections_status_date ON inspections (status, date);
CREATE INDEX inspections_created_by ON inspections (created_by_sub);

-- One row per observed value, with the type names of Stockkarte
-- (strength, capped_brood, additional_calm, reminder_needs_super, ...).
CREATE TABLE inspection_observations (
	id            TEXT PRIMARY KEY,
	inspection_id TEXT NOT NULL REFERENCES inspections (id) ON DELETE CASCADE,
	type          TEXT NOT NULL,
	numeric_value REAL,
	text_value    TEXT,
	boolean_value INTEGER CHECK (boolean_value IN (0, 1)),
	UNIQUE (inspection_id, type)
) STRICT;
