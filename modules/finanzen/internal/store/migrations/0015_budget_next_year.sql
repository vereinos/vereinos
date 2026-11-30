-- The budget of the next year before it is opened (decided 2026-11-30,
-- docs/finanzen-verfahren.md section 14): budgets.year no longer refers
-- to fiscal_years. A budget belongs to a fiscal year or to the year right
-- after the last one (trigger budgets_year). SQLite cannot drop a foreign
-- key, so both tables are rebuilt with every row as it is; every other
-- column, CHECK, index and trigger stays word for word as in 0014. The
-- audit log is not touched.
DROP TRIGGER budgets_insert;
DROP TRIGGER budgets_immutable;
DROP TRIGGER budgets_adopt_empty;
DROP TRIGGER budgets_retained;
DROP TRIGGER budget_lines_insert;
DROP TRIGGER budget_lines_update;
DROP TRIGGER budget_lines_retained;

CREATE TABLE budgets_new (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL,
	version INTEGER NOT NULL CHECK (version BETWEEN 1 AND 20),
	state TEXT NOT NULL CHECK (state IN ('DRAFT', 'ADOPTED')),
	adopted_on TEXT CHECK (adopted_on IS NULL OR date(adopted_on) IS adopted_on),
	adopted_body TEXT CHECK (adopted_body IS NULL OR adopted_body IN ('MEMBERS_MEETING', 'BOARD', 'OTHER')),
	-- Where the decision is written down ("TOP 5, Protokoll MV"); free
	-- text, the docs ask for no names.
	adopted_ref TEXT CHECK (adopted_ref IS NULL OR length(adopted_ref) BETWEEN 1 AND 200),
	created_by_sub TEXT,
	adopted_by_sub TEXT,
	created_at TEXT NOT NULL,
	adopted_at TEXT,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	UNIQUE (year, version),
	CHECK (CASE state
		WHEN 'DRAFT' THEN adopted_on IS NULL AND adopted_body IS NULL AND adopted_ref IS NULL AND adopted_by_sub IS NULL AND adopted_at IS NULL
		ELSE adopted_on IS NOT NULL AND adopted_body IS NOT NULL AND adopted_at IS NOT NULL END)
) STRICT;

CREATE TABLE budget_lines_new (
	budget_id TEXT NOT NULL REFERENCES budgets_new (id),
	category_id TEXT NOT NULL REFERENCES categories (id),
	area TEXT NOT NULL CHECK (area IN ('IDEELL', 'VV', 'ZB', 'WGB')),
	direction TEXT NOT NULL CHECK (direction IN ('IN', 'OUT')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	PRIMARY KEY (budget_id, category_id, area, direction)
) STRICT, WITHOUT ROWID;

INSERT INTO budgets_new (id, year, version, state, adopted_on, adopted_body, adopted_ref, created_by_sub, adopted_by_sub, created_at, adopted_at, retain_until)
	SELECT id, year, version, state, adopted_on, adopted_body, adopted_ref, created_by_sub, adopted_by_sub, created_at, adopted_at, retain_until FROM budgets;
INSERT INTO budget_lines_new (budget_id, category_id, area, direction, amount_cents)
	SELECT budget_id, category_id, area, direction, amount_cents FROM budget_lines;

DROP TABLE budget_lines;
DROP TABLE budgets;
-- The reference of budget_lines_new follows the new name.
ALTER TABLE budgets_new RENAME TO budgets;
ALTER TABLE budget_lines_new RENAME TO budget_lines;

CREATE UNIQUE INDEX budgets_draft ON budgets (year) WHERE state = 'DRAFT';
CREATE INDEX budgets_created_by_sub ON budgets (created_by_sub) WHERE created_by_sub IS NOT NULL;
CREATE INDEX budgets_adopted_by_sub ON budgets (adopted_by_sub) WHERE adopted_by_sub IS NOT NULL;
CREATE INDEX budget_lines_category ON budget_lines (category_id);

-- A budget belongs to a fiscal year or to the year after the last one,
-- not opened yet; without a fiscal year there is no such year.
CREATE TRIGGER budgets_year BEFORE INSERT ON budgets
WHEN NOT EXISTS (SELECT 1 FROM fiscal_years WHERE year = NEW.year)
	AND NEW.year IS NOT (SELECT max(year) FROM fiscal_years) + 1
BEGIN
	SELECT RAISE(ABORT, 'a budget belongs to a fiscal year or the next one');
END;

-- A budget starts as a new DRAFT. INSERT OR REPLACE would delete the
-- row it collides with without firing budgets_retained (recursive
-- triggers are off), so a colliding id or (year, version) is refused here
-- before the conflict is resolved.
CREATE TRIGGER budgets_insert BEFORE INSERT ON budgets
WHEN NEW.state <> 'DRAFT'
	OR EXISTS (SELECT 1 FROM budgets WHERE id = NEW.id OR (year = NEW.year AND version = NEW.version))
BEGIN
	SELECT RAISE(ABORT, 'a budget starts as a new draft');
END;

-- An adopted budget is never changed. A draft keeps its id, year,
-- version, created_at and retain_until, may lose created_by_sub
-- (/vos/erase) and goes only to ADOPTED, with the fields of the decision
-- (CHECK above).
CREATE TRIGGER budgets_immutable BEFORE UPDATE ON budgets
WHEN OLD.state = 'ADOPTED'
	OR NEW.id IS NOT OLD.id OR NEW.year IS NOT OLD.year OR NEW.version IS NOT OLD.version OR NEW.created_at IS NOT OLD.created_at
	OR NEW.retain_until IS NOT OLD.retain_until
	OR (NEW.created_by_sub IS NOT OLD.created_by_sub AND NEW.created_by_sub IS NOT NULL)
	OR (NEW.state IS NOT OLD.state AND NEW.state <> 'ADOPTED')
BEGIN
	SELECT RAISE(ABORT, 'adopted budgets are immutable');
END;

-- A draft is adopted only with at least one line.
CREATE TRIGGER budgets_adopt_empty BEFORE UPDATE ON budgets
WHEN NEW.state = 'ADOPTED' AND NOT EXISTS (SELECT 1 FROM budget_lines WHERE budget_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'an empty budget is not adopted');
END;

CREATE TRIGGER budgets_retained BEFORE DELETE ON budgets
WHEN OLD.state = 'ADOPTED' AND OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'adopted budget is retained');
END;

-- Lines change only on a draft, and their direction fits the category
-- (second line behind Go).
CREATE TRIGGER budget_lines_insert BEFORE INSERT ON budget_lines
WHEN (SELECT state FROM budgets WHERE id = NEW.budget_id) IS NOT 'DRAFT'
	OR NOT EXISTS (SELECT 1 FROM categories WHERE id = NEW.category_id AND direction IN (NEW.direction, 'BOTH'))
BEGIN
	SELECT RAISE(ABORT, 'budget lines only on a draft, in the direction of the category');
END;

CREATE TRIGGER budget_lines_update BEFORE UPDATE ON budget_lines
WHEN (SELECT state FROM budgets WHERE id = OLD.budget_id) IS NOT 'DRAFT'
	OR (SELECT state FROM budgets WHERE id = NEW.budget_id) IS NOT 'DRAFT'
	OR NOT EXISTS (SELECT 1 FROM categories WHERE id = NEW.category_id AND direction IN (NEW.direction, 'BOTH'))
BEGIN
	SELECT RAISE(ABORT, 'budget lines only on a draft, in the direction of the category');
END;

CREATE TRIGGER budget_lines_retained BEFORE DELETE ON budget_lines
WHEN (SELECT state FROM budgets WHERE id = OLD.budget_id) = 'ADOPTED'
	AND (SELECT retain_until FROM budgets WHERE id = OLD.budget_id) >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'budget lines of an adopted budget are retained');
END;
