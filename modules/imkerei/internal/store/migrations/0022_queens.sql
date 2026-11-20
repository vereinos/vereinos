-- Queens of hives (W4), modelled on Queen and QueenMovement of
-- Stockkarte, without breeding. The colour is never stored: it follows
-- from year (international marking colours).
--
-- owner_sub is the keeper: the owner of the apiary of the hive when the
-- queen was entered. A queen in a hive is reached through the apiary of
-- that hive; one without a hive (removed, or entered without one) only by
-- owner_sub. Deleting a hive for good deletes the queens in it.
CREATE TABLE queens (
	id                TEXT PRIMARY KEY,
	owner_sub         TEXT NOT NULL,
	hive_id           TEXT REFERENCES hives (id) ON DELETE CASCADE,
	year              INTEGER CHECK (year IS NULL OR year BETWEEN 1900 AND 2200),
	marked            INTEGER NOT NULL DEFAULT 0 CHECK (marked IN (0, 1)),
	clipped           INTEGER NOT NULL DEFAULT 0 CHECK (clipped IN (0, 1)),
	source            TEXT CHECK (source IS NULL OR source IN ('OWN_REARING', 'PURCHASED', 'SWARM', 'SUPERSEDURE')),
	status            TEXT NOT NULL CHECK (status IN ('VIRGIN', 'ACTIVE', 'REPLACED', 'DEAD', 'UNKNOWN')),
	line              TEXT CHECK (length(line) <= 200),
	notes             TEXT CHECK (length(notes) <= 5000),
	installed_at      TEXT,
	replaced_at       TEXT,
	status_changed_at TEXT NOT NULL,
	created_at        TEXT NOT NULL,
	updated_at        TEXT NOT NULL
) STRICT;

-- At most one current queen (ACTIVE or VIRGIN) per hive.
CREATE UNIQUE INDEX queens_current ON queens (hive_id) WHERE hive_id IS NOT NULL AND status IN ('ACTIVE', 'VIRGIN');
CREATE INDEX queens_hive ON queens (hive_id);
CREATE INDEX queens_owner ON queens (owner_sub);

-- What happened to a queen: entered (INSTALL), entered in place of
-- another (REQUEEN), moved with a split or back (SPLIT, SPLIT_UNDO), moved
-- (TRANSFER) or taken out as dead or unknown (REMOVED). A hive deleted
-- leaves NULL behind.
CREATE TABLE queen_events (
	id           TEXT PRIMARY KEY,
	queen_id     TEXT NOT NULL REFERENCES queens (id) ON DELETE CASCADE,
	from_hive_id TEXT REFERENCES hives (id) ON DELETE SET NULL,
	to_hive_id   TEXT REFERENCES hives (id) ON DELETE SET NULL,
	date         TEXT NOT NULL,
	kind         TEXT NOT NULL CHECK (kind IN ('INSTALL', 'REQUEEN', 'SPLIT', 'SPLIT_UNDO', 'TRANSFER', 'REMOVED')),
	notes        TEXT CHECK (length(notes) <= 5000)
) STRICT;

CREATE INDEX queen_events_queen ON queen_events (queen_id, date);
CREATE INDEX queen_events_from ON queen_events (from_hive_id);
CREATE INDEX queen_events_to ON queen_events (to_hive_id);
