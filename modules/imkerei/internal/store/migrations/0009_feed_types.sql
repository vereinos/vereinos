-- Feed types of one's own (UserFeedType of Stockkarte): personal reference
-- data with density and sugar content, next to the built-in feed types in
-- the code (feeding.go). feeding_actions.feed_type_id names either a
-- built-in id or a row here, so it has no foreign key: the module sets it
-- to NULL when an own feed type is deleted, and the feeding keeps the copy
-- of label, density and sugar content it was written with.
CREATE TABLE user_feed_types (
	id            TEXT PRIMARY KEY,
	owner_sub     TEXT NOT NULL,
	label         TEXT NOT NULL,
	form          TEXT NOT NULL CHECK (form IN ('SYRUP', 'INVERT_SYRUP', 'FONDANT', 'CANDY', 'DRY_SUGAR', 'HONEY', 'PROTEIN', 'OTHER')),
	density       REAL CHECK (density > 0 AND density <= 2),
	sugar_content REAL NOT NULL CHECK (sugar_content BETWEEN 0 AND 100),
	archived      INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL,
	UNIQUE (owner_sub, label)
) STRICT;

CREATE INDEX feeding_actions_feed_type ON feeding_actions (feed_type_id);
