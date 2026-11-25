-- F1a-ii: categories of income and expenses with a proposed tax area and
-- the marks for § 19 UStG and § 67a AO, cost centres (a department of
-- the core or a project) and the template the club chose. Bookings of
-- F1b-i point at both (entry_lines, 0003), so neither is ever deleted.

ALTER TABLE settings ADD COLUMN template TEXT CHECK (template IS NULL OR template IN ('SPORT', 'CULTURE', 'SUPPORT', 'EMPTY'));

-- key is fixed: vos-ledger.v1 names it as category_hint. direction is
-- fixed too, because bookings rely on it. default_area is only a
-- proposal; the area of a booking stands on each of its lines.
CREATE TABLE categories (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	key TEXT NOT NULL UNIQUE CHECK (length(key) BETWEEN 2 AND 40 AND key GLOB '[a-z]*' AND key NOT GLOB '*[^a-z0-9_]*'),
	name_de TEXT NOT NULL CHECK (length(name_de) BETWEEN 1 AND 60),
	name_en TEXT CHECK (name_en IS NULL OR length(name_en) BETWEEN 1 AND 60),
	direction TEXT NOT NULL CHECK (direction IN ('IN', 'OUT', 'BOTH')),
	default_area TEXT NOT NULL CHECK (default_area IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	taxable_turnover INTEGER NOT NULL DEFAULT 0 CHECK (taxable_turnover IN (0, 1)),
	sport_event INTEGER NOT NULL DEFAULT 0 CHECK (sport_event IN (0, 1)),
	chart_account TEXT CHECK (chart_account IS NULL OR (length(chart_account) BETWEEN 4 AND 8 AND chart_account NOT GLOB '*[^0-9]*')),
	active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	CHECK (direction = 'IN' OR (taxable_turnover = 0 AND sport_event = 0))
) STRICT;
CREATE INDEX categories_created_by_sub ON categories (created_by_sub) WHERE created_by_sub IS NOT NULL;

CREATE TRIGGER categories_fixed BEFORE UPDATE OF id, key, direction ON categories
WHEN NEW.id IS NOT OLD.id OR NEW.key IS NOT OLD.key OR NEW.direction IS NOT OLD.direction
BEGIN
	SELECT RAISE(ABORT, 'id, key and direction of a category are fixed');
END;

CREATE TRIGGER categories_kept BEFORE DELETE ON categories
BEGIN
	SELECT RAISE(ABORT, 'categories are never deleted');
END;

-- department_id is the ID of a department of the core, no foreign key:
-- the module checks it at the core when it is saved. Names are unique
-- regardless of case (Go compares with Unicode case folding; the index
-- backs it up for ASCII).
CREATE TABLE cost_centers (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
	department_id TEXT CHECK (department_id IS NULL OR length(department_id) BETWEEN 1 AND 64),
	active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
	created_by_sub TEXT,
	created_at TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX cost_centers_name ON cost_centers (lower(name));
CREATE UNIQUE INDEX cost_centers_department ON cost_centers (department_id) WHERE department_id IS NOT NULL;
CREATE INDEX cost_centers_created_by_sub ON cost_centers (created_by_sub) WHERE created_by_sub IS NOT NULL;

CREATE TRIGGER cost_centers_fixed BEFORE UPDATE OF id ON cost_centers
WHEN NEW.id IS NOT OLD.id
BEGIN
	SELECT RAISE(ABORT, 'the id of a cost centre is fixed');
END;

CREATE TRIGGER cost_centers_kept BEFORE DELETE ON cost_centers
BEGIN
	SELECT RAISE(ABORT, 'cost centres are never deleted');
END;
