-- Apiaries (Stände) and hives (Völker), modelled on Apiary and Hive of
-- Stockkarte. owner_sub is the pairwise subject of the sign-in, never an
-- account or member ID of the core.
CREATE TABLE apiaries (
	id              TEXT PRIMARY KEY,
	owner_sub       TEXT NOT NULL,
	name            TEXT NOT NULL,
	location        TEXT,
	latitude        REAL CHECK (latitude BETWEEN -90 AND 90),
	longitude       REAL CHECK (longitude BETWEEN -180 AND 180),
	inspection_type TEXT NOT NULL DEFAULT 'data_driven' CHECK (inspection_type IN ('subjective', 'data_driven')),
	created_at      TEXT NOT NULL,
	updated_at      TEXT NOT NULL
) STRICT;

CREATE INDEX apiaries_owner ON apiaries (owner_sub);

CREATE TABLE hives (
	id                TEXT PRIMARY KEY,
	apiary_id         TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	name              TEXT NOT NULL,
	notes             TEXT NOT NULL DEFAULT '',
	installation_date TEXT,
	status            TEXT NOT NULL CHECK (status IN ('ACTIVE', 'INACTIVE', 'DEAD', 'SOLD', 'UNKNOWN', 'ARCHIVED')),
	position_row      INTEGER CHECK (position_row >= 0),
	position_col      INTEGER CHECK (position_col >= 0),
	-- JSON of HiveSettings, written by the module only.
	settings          TEXT NOT NULL DEFAULT '{}',
	created_at        TEXT NOT NULL,
	updated_at        TEXT NOT NULL
) STRICT;

CREATE INDEX hives_apiary ON hives (apiary_id);
