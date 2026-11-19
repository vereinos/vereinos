-- Sales of finished goods (HONEY and OTHER items), modelled on the sales
-- of Stockkarte, but immutable: a sale is corrected by a reversal, never
-- changed or deleted before retain_until. Amounts are gross cents, tax
-- rates basis points (700 = 7 %).

-- The price and the tax rate an item sells at.
ALTER TABLE stock_items ADD COLUMN sale_price_cents INTEGER CHECK (sale_price_cents BETWEEN 0 AND 10000000);
ALTER TABLE stock_items ADD COLUMN vat_rate_bp INTEGER CHECK (vat_rate_bp BETWEEN 0 AND 2700);

-- The customers of a keeper; the keeper is the controller, the club the
-- processor (R12).
CREATE TABLE customers (
	id           TEXT PRIMARY KEY,
	owner_sub    TEXT NOT NULL,
	name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
	street       TEXT CHECK (length(street) <= 120),
	postal_code  TEXT CHECK (length(postal_code) <= 20),
	city         TEXT CHECK (length(city) <= 80),
	country      TEXT CHECK (length(country) <= 60),
	email        TEXT CHECK (length(email) <= 254),
	phone        TEXT CHECK (length(phone) <= 40),
	notes        TEXT CHECK (length(notes) <= 1000),
	created_at   TEXT NOT NULL,
	updated_at   TEXT NOT NULL,
	last_sale_at TEXT
) STRICT;

CREATE INDEX customers_owner ON customers (owner_sub, name);

-- A sale or the reversal of one (reverses_sale_id). buyer is the copy of
-- name and address of the customer when the sale was written, so that it
-- outlives the customer. No foreign key points at a table the keeper can
-- delete from; retain_until (YYYY-MM-DD) is fixed when the row is written.
-- client_hash fingerprints the request of a client_id, to tell a repeat
-- from another sale under the same client_id.
CREATE TABLE sales (
	id               TEXT PRIMARY KEY,
	owner_sub        TEXT NOT NULL,
	receipt_year     INTEGER NOT NULL CHECK (receipt_year BETWEEN 1900 AND 9999),
	receipt_seq      INTEGER NOT NULL CHECK (receipt_seq BETWEEN 1 AND 99999),
	date             TEXT NOT NULL,
	channel          TEXT NOT NULL CHECK (channel IN ('FARM_GATE', 'MARKET', 'RESELLER', 'ONLINE', 'GIFT', 'OWN_USE', 'OTHER')),
	payment          TEXT NOT NULL CHECK (payment IN ('CASH', 'CARD', 'TRANSFER', 'NONE')),
	buyer            TEXT CHECK (buyer IS NULL OR json_valid(buyer)),
	note             TEXT CHECK (length(note) <= 500),
	reverses_sale_id TEXT,
	client_id        TEXT,
	client_hash      TEXT,
	retain_until     TEXT NOT NULL,
	created_at       TEXT NOT NULL,
	UNIQUE (owner_sub, receipt_year, receipt_seq),
	UNIQUE (owner_sub, client_id),
	CHECK ((client_id IS NULL) = (client_hash IS NULL))
) STRICT;

CREATE UNIQUE INDEX sales_reverses ON sales (reverses_sale_id) WHERE reverses_sale_id IS NOT NULL;
CREATE INDEX sales_owner_date ON sales (owner_sub, date);
CREATE INDEX sales_retain ON sales (retain_until);

-- A line of a sale: one item under one lot. item_id has no foreign key,
-- description and unit are copies, so that the trace outlives the item.
-- A reversal has the negated quantities.
CREATE TABLE sale_lines (
	id               TEXT PRIMARY KEY,
	sale_id          TEXT NOT NULL REFERENCES sales (id),
	position         INTEGER NOT NULL CHECK (position BETWEEN 1 AND 10000),
	item_id          TEXT NOT NULL,
	description      TEXT NOT NULL,
	unit             TEXT NOT NULL CHECK (unit IN ('g', 'ml', 'pcs')),
	quantity         REAL NOT NULL CHECK (quantity <> 0 AND abs(quantity) <= 10000),
	unit_price_cents INTEGER NOT NULL CHECK (unit_price_cents BETWEEN 0 AND 10000000),
	vat_rate_bp      INTEGER NOT NULL CHECK (vat_rate_bp BETWEEN 0 AND 2700),
	lot_number       TEXT,
	UNIQUE (sale_id, position)
) STRICT;

CREATE INDEX sale_lines_lot ON sale_lines (lot_number);

-- Whether a keeper sells commercially; without a row she does not. It
-- decides retain_until of the sales written while it holds.
CREATE TABLE sales_settings (
	owner_sub  TEXT PRIMARY KEY,
	commercial INTEGER NOT NULL DEFAULT 0 CHECK (commercial IN (0, 1)),
	updated_at TEXT NOT NULL
) STRICT;

-- The customer of a sale: the one link that changes, it goes with the
-- customer.
CREATE TABLE sale_customers (
	sale_id     TEXT PRIMARY KEY REFERENCES sales (id) ON DELETE CASCADE,
	customer_id TEXT NOT NULL REFERENCES customers (id) ON DELETE CASCADE
) STRICT;

CREATE INDEX sale_customers_customer ON sale_customers (customer_id);

-- The movement a line of a sale booked.
ALTER TABLE stock_movements ADD COLUMN sale_line_id TEXT REFERENCES sale_lines (id) ON DELETE SET NULL;

CREATE INDEX stock_movements_sale_line ON stock_movements (sale_line_id);

-- Sales and their lines never change, and go only once retain_until has
-- passed (the lines first: their foreign key has no ON DELETE).
CREATE TRIGGER sales_no_update BEFORE UPDATE ON sales
BEGIN
	SELECT RAISE(ABORT, 'sales are immutable');
END;

CREATE TRIGGER sales_retained BEFORE DELETE ON sales
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'sale is retained');
END;

CREATE TRIGGER sale_lines_no_update BEFORE UPDATE ON sale_lines
BEGIN
	SELECT RAISE(ABORT, 'sales are immutable');
END;

CREATE TRIGGER sale_lines_retained BEFORE DELETE ON sale_lines
WHEN (SELECT retain_until FROM sales WHERE id = OLD.sale_id) >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'sale is retained');
END;
