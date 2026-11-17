-- Honey lots, jar types and fillings, modelled on HoneyLot, JarType,
-- JarTypeComponent and HoneyFilling of Stockkarte. A lot is bulk honey of
-- one keeper from her completed harvests; a filling puts it into jars of
-- a jar type, books the jars into finished goods (stock items of the
-- category HONEY, per lot number with the best-before date) and the parts
-- of the jar type out of the stock. withdrawal_ack_* is the confirmation
-- of the keeper that honey of a lot with withdrawal conflicts may be
-- filled (new, not in Stockkarte).
CREATE TABLE honey_lots (
	id                    TEXT PRIMARY KEY,
	owner_sub             TEXT NOT NULL,
	lot_number            TEXT NOT NULL,
	honey_type            TEXT NOT NULL,
	harvest_date          TEXT NOT NULL,
	quantity_kg           REAL NOT NULL CHECK (quantity_kg > 0 AND quantity_kg <= 100000),
	container             TEXT,
	water_content         REAL CHECK (water_content BETWEEN 10 AND 30),
	notes                 TEXT,
	closed                INTEGER NOT NULL DEFAULT 0 CHECK (closed IN (0, 1)),
	withdrawal_ack_at     TEXT,
	withdrawal_ack_note   TEXT,
	withdrawal_ack_by_sub TEXT,
	created_at            TEXT NOT NULL,
	updated_at            TEXT NOT NULL,
	UNIQUE (owner_sub, lot_number)
) STRICT;

-- A jar size and what one jar takes from the stock.
CREATE TABLE jar_types (
	id            TEXT PRIMARY KEY,
	owner_sub     TEXT NOT NULL,
	name          TEXT NOT NULL,
	fill_weight_g INTEGER NOT NULL CHECK (fill_weight_g BETWEEN 10 AND 5000),
	archived      INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL,
	UNIQUE (owner_sub, name)
) STRICT;

-- The parts of a jar type, per jar in the unit of the item. An item in a
-- jar type cannot be deleted (no ON DELETE); the module refuses first.
CREATE TABLE jar_type_parts (
	jar_type_id TEXT NOT NULL REFERENCES jar_types (id) ON DELETE CASCADE,
	item_id     TEXT NOT NULL REFERENCES stock_items (id),
	quantity    REAL NOT NULL CHECK (quantity > 0 AND quantity <= 1000),
	PRIMARY KEY (jar_type_id, item_id)
) STRICT;

CREATE INDEX jar_type_parts_item ON jar_type_parts (item_id);

-- Jars of one jar type filled from a lot. Jar type and finished goods item
-- have no ON DELETE: the module refuses to delete either while a filling
-- names them, and /vos/erase deletes the lots first.
CREATE TABLE honey_fillings (
	id              TEXT PRIMARY KEY,
	lot_id          TEXT NOT NULL REFERENCES honey_lots (id) ON DELETE CASCADE,
	jar_type_id     TEXT NOT NULL REFERENCES jar_types (id),
	product_item_id TEXT NOT NULL REFERENCES stock_items (id),
	date            TEXT NOT NULL,
	jar_count       INTEGER NOT NULL CHECK (jar_count BETWEEN 1 AND 10000),
	honey_kg        REAL NOT NULL CHECK (honey_kg > 0),
	best_before     TEXT NOT NULL,
	note            TEXT,
	created_by_sub  TEXT,
	created_at      TEXT NOT NULL
) STRICT;

CREATE INDEX honey_fillings_lot ON honey_fillings (lot_id);
CREATE INDEX honey_fillings_jar_type ON honey_fillings (jar_type_id);
CREATE INDEX honey_fillings_product ON honey_fillings (product_item_id);

-- The lot a completed harvest went into.
ALTER TABLE harvests ADD COLUMN honey_lot_id TEXT REFERENCES honey_lots (id) ON DELETE SET NULL;

CREATE INDEX harvests_honey_lot ON harvests (honey_lot_id);

-- Finished goods: the honey type and jar type the jars were filled as.
ALTER TABLE stock_items ADD COLUMN honey_type TEXT;
ALTER TABLE stock_items ADD COLUMN jar_type_id TEXT REFERENCES jar_types (id) ON DELETE SET NULL;

CREATE UNIQUE INDEX stock_items_owner_honey_jar ON stock_items (owner_sub, honey_type, jar_type_id) WHERE jar_type_id IS NOT NULL;
CREATE INDEX stock_items_jar_type ON stock_items (jar_type_id);

-- The jars and parts a filling booked go with it; created_by_sub is set
-- for the kinds of movement new here only.
ALTER TABLE stock_movements ADD COLUMN filling_id TEXT REFERENCES honey_fillings (id) ON DELETE CASCADE;
ALTER TABLE stock_movements ADD COLUMN created_by_sub TEXT;

CREATE INDEX stock_movements_filling ON stock_movements (filling_id);
