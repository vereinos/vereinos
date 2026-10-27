-- Treatments (Behandlungen) and the stock of veterinary medicines, modelled
-- on TreatmentProduct, TreatmentAction, StockItem and StockMovement of
-- Stockkarte, and the hold of the medicine record (Bestandsbuch).
--
-- The built-in treatment products live in the code (catalog.go) with fixed
-- IDs; this table holds only products of one's own. product_id and
-- treatment_product_id below name either, so they have no foreign key: the
-- module sets them to NULL when an own product is deleted.
CREATE TABLE treatment_products (
	id                     TEXT PRIMARY KEY,
	owner_sub              TEXT NOT NULL,
	name                   TEXT NOT NULL,
	physical_form          TEXT NOT NULL CHECK (physical_form IN ('LIQUID', 'POWDER', 'GEL', 'STRIP', 'GASEOUS')),
	application_method     TEXT CHECK (application_method IN ('TRICKLE', 'SPRAY', 'SUBLIMATE', 'EVAPORATE', 'INSERT', 'OTHER')),
	default_unit           TEXT,
	density                REAL CHECK (density > 0 AND density <= 10),
	withdrawal_period_days INTEGER CHECK (withdrawal_period_days BETWEEN 0 AND 365),
	created_at             TEXT NOT NULL,
	updated_at             TEXT NOT NULL,
	UNIQUE (owner_sub, name)
) STRICT;

-- A treatment (TREATMENT action). product and withdrawal_period_days are
-- copied from the product when the treatment is written, so the medicine
-- record stays right when the product changes or goes.
CREATE TABLE treatment_actions (
	action_id              TEXT PRIMARY KEY REFERENCES actions (id) ON DELETE CASCADE,
	product                TEXT NOT NULL,
	product_id             TEXT,
	quantity               REAL CHECK (quantity > 0),
	unit                   TEXT NOT NULL,
	lot_number             TEXT,
	duration               TEXT,
	withdrawal_period_days INTEGER CHECK (withdrawal_period_days BETWEEN 0 AND 365),
	mite_count_method      TEXT CHECK (mite_count_method IN ('NATURAL_DROP', 'SUGAR_ROLL', 'ALCOHOL_WASH', 'CO2', 'OTHER')),
	mite_count_before      REAL CHECK (mite_count_before >= 0),
	mite_count_after       REAL CHECK (mite_count_after >= 0),
	mite_sample_size       INTEGER CHECK (mite_sample_size > 0)
) STRICT;

CREATE INDEX treatment_actions_product ON treatment_actions (product_id);

-- The stock of a person. category knows every category of Stockkarte, also
-- those the module does not take yet. An archived item has no product, so
-- it neither consumes stock nor blocks the product for a new item.
CREATE TABLE stock_items (
	id                   TEXT PRIMARY KEY,
	owner_sub            TEXT NOT NULL,
	name                 TEXT NOT NULL,
	category             TEXT NOT NULL CHECK (category IN ('FEED', 'TREATMENT', 'SUPPLIES', 'PACKAGING', 'OTHER', 'HONEY')),
	unit                 TEXT NOT NULL CHECK (unit IN ('g', 'ml', 'pcs')),
	treatment_product_id TEXT,
	catalog_id           TEXT,
	min_quantity         REAL CHECK (min_quantity >= 0),
	notes                TEXT,
	archived             INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
	created_at           TEXT NOT NULL,
	updated_at           TEXT NOT NULL,
	UNIQUE (owner_sub, name),
	UNIQUE (owner_sub, treatment_product_id)
) STRICT;

CREATE INDEX stock_items_product ON stock_items (treatment_product_id);

-- quantity is the signed change in the unit of the item. A CONSUMPTION
-- comes from a treatment (action_id) and goes with it; there is no column
-- for whoever booked a movement.
CREATE TABLE stock_movements (
	id          TEXT PRIMARY KEY,
	item_id     TEXT NOT NULL REFERENCES stock_items (id) ON DELETE CASCADE,
	type        TEXT NOT NULL CHECK (type IN ('PURCHASE', 'CONSUMPTION', 'ADJUSTMENT', 'PRODUCTION', 'SALE')),
	quantity    REAL NOT NULL,
	date        TEXT NOT NULL,
	supplier    TEXT,
	lot_number  TEXT,
	expiry_date TEXT,
	total_price REAL CHECK (total_price >= 0),
	note        TEXT,
	action_id   TEXT UNIQUE REFERENCES actions (id) ON DELETE CASCADE,
	created_at  TEXT NOT NULL
) STRICT;

CREATE INDEX stock_movements_item_date ON stock_movements (item_id, date);

-- Entries of the medicine record (Art. 108 Regulation (EU) 2019/6) whose
-- source was deleted (/vos/erase, an apiary, a hive, the undo of a split)
-- before the end of the five years of Art. 108(4). Only what Art. 108(2)
-- asks for: no notes, no creator, no coordinates. source_id is the ID of
-- the movement or action it was.
CREATE TABLE medicine_record_holds (
	owner_sub              TEXT NOT NULL,
	kind                   TEXT NOT NULL CHECK (kind IN ('ACQUISITION', 'ADMINISTRATION')),
	source_id              TEXT NOT NULL,
	date                   TEXT NOT NULL,
	movement_type          TEXT CHECK (movement_type IN ('PURCHASE', 'ADJUSTMENT')),
	product                TEXT NOT NULL,
	quantity               REAL,
	unit                   TEXT NOT NULL,
	lot_number             TEXT,
	supplier               TEXT,
	expiry_date            TEXT,
	apiary_name            TEXT,
	hive_id                TEXT,
	hive_name              TEXT,
	withdrawal_period_days INTEGER,
	duration               TEXT,
	held_until             TEXT NOT NULL,
	created_at             TEXT NOT NULL,
	PRIMARY KEY (kind, source_id)
) STRICT;

CREATE INDEX medicine_record_holds_owner ON medicine_record_holds (owner_sub, date);
CREATE INDEX medicine_record_holds_until ON medicine_record_holds (held_until);
