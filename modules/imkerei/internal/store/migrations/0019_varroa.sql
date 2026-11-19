-- Varroa counts of a hive (W1): the natural mite fall on a board over 1 to
-- 30 days, or a sample of bees (sugar roll, alcohol wash) of 1 to 500 g.
-- date and board_inserted_at are days (YYYY-MM-DD) in the time zone of the
-- club. The id comes from the client, so a repeat from the offline queue
-- finds the stored count. apiary_id follows the hive like that of quick
-- checks, so the shares of the apiary decide who sees it.
CREATE TABLE varroa_counts (
	id                TEXT PRIMARY KEY,
	apiary_id         TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	hive_id           TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	method            TEXT NOT NULL CHECK (method IN ('NATURAL_FALL', 'SUGAR_ROLL', 'ALCOHOL_WASH')),
	date              TEXT NOT NULL CHECK (date(date) IS date),
	board_inserted_at TEXT CHECK (date(board_inserted_at) IS board_inserted_at),
	mites             INTEGER NOT NULL CHECK (mites BETWEEN 0 AND 100000),
	bee_grams         INTEGER CHECK (bee_grams BETWEEN 1 AND 500),
	note              TEXT CHECK (length(note) <= 1000),
	created_by_sub    TEXT,
	created_at        TEXT NOT NULL,
	updated_at        TEXT NOT NULL,
	CHECK (CASE method
		WHEN 'NATURAL_FALL' THEN board_inserted_at IS NOT NULL AND bee_grams IS NULL
			AND julianday(date) - julianday(board_inserted_at) BETWEEN 1 AND 30
		ELSE board_inserted_at IS NULL AND bee_grams IS NOT NULL
	END)
) STRICT;

CREATE INDEX varroa_counts_hive_date ON varroa_counts (hive_id, date);
CREATE INDEX varroa_counts_apiary ON varroa_counts (apiary_id);
CREATE INDEX varroa_counts_created_by ON varroa_counts (created_by_sub);

-- The thresholds of a keeper per month; a row overrides the defaults of
-- the module (store/varroa_defaults.go) for that month, NULL means no
-- assessment. They hold at every apiary the keeper owns.
CREATE TABLE varroa_thresholds (
	owner_sub    TEXT NOT NULL,
	month        INTEGER NOT NULL CHECK (month BETWEEN 1 AND 12),
	fall_per_day REAL CHECK (fall_per_day BETWEEN 0 AND 1000),
	per_10g      REAL CHECK (per_10g BETWEEN 0 AND 1000),
	PRIMARY KEY (owner_sub, month)
) STRICT;

-- When the keeper checked the thresholds; without a row the surface asks
-- to check them.
CREATE TABLE varroa_threshold_reviews (
	owner_sub    TEXT PRIMARY KEY,
	confirmed_at TEXT NOT NULL
) STRICT;
