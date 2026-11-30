-- F6-i: reserves under § 62 Abs. 1 Nr. 1–3 AO (docs/finanzen-verfahren.md,
-- section 15). A reserve is a decision of the club, no entry: balances,
-- surplus and hash chain never look at it. Its state is the sum of its
-- moves (ALLOCATE adds, RELEASE takes away); a move is never changed, a
-- mistake is corrected by a reversal of the same kind, year and amount
-- that counts negative and carries a reason. The kinds are listed here
-- and in store.ReserveKinds, nowhere else.
CREATE TABLE reserves (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	kind TEXT NOT NULL CHECK (kind IN ('PURPOSE', 'REPLACEMENT', 'FREE')),
	name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
	-- The project or the asset; free text, the docs ask for no names.
	purpose TEXT NOT NULL CHECK (length(purpose) <= 500),
	planned_year INTEGER CHECK (planned_year IS NULL OR planned_year BETWEEN 2000 AND 2100),
	created_year INTEGER NOT NULL CHECK (created_year BETWEEN 2000 AND 9999),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	-- December 31st of created_year + retention.RecordYears, raised to the
	-- latest retain_until of its moves (reserve_moves_retain).
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until)
) STRICT;
CREATE INDEX reserves_created_by_sub ON reserves (created_by_sub) WHERE created_by_sub IS NOT NULL;

-- year is the fiscal year the move allocates to or releases from; a
-- closed or audited year takes moves too (the decision often falls in the
-- general meeting of the year after). A reversal has no decision of its
-- own but a reason.
CREATE TABLE reserve_moves (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	reserve_id TEXT NOT NULL REFERENCES reserves (id),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	kind TEXT NOT NULL CHECK (kind IN ('ALLOCATE', 'RELEASE')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	decided_on TEXT CHECK (decided_on IS NULL OR date(decided_on) IS decided_on),
	decided_body TEXT CHECK (decided_body IS NULL OR decided_body IN ('MEMBERS_MEETING', 'BOARD', 'OTHER')),
	-- Where the decision is written down; free text, the docs ask for no
	-- names.
	decided_ref TEXT CHECK (decided_ref IS NULL OR length(decided_ref) BETWEEN 1 AND 200),
	reverses_id TEXT UNIQUE REFERENCES reserve_moves (id),
	reason TEXT CHECK (reason IS NULL OR length(reason) BETWEEN 1 AND 200),
	recorded_by_sub TEXT,
	recorded_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	CHECK (CASE WHEN reverses_id IS NULL
		THEN decided_on IS NOT NULL AND decided_body IS NOT NULL AND reason IS NULL
		ELSE decided_on IS NULL AND decided_body IS NULL AND decided_ref IS NULL AND reason IS NOT NULL END)
) STRICT;
CREATE INDEX reserve_moves_reserve ON reserve_moves (reserve_id, year);
CREATE INDEX reserve_moves_year ON reserve_moves (year);
CREATE INDEX reserve_moves_recorded_by_sub ON reserve_moves (recorded_by_sub) WHERE recorded_by_sub IS NOT NULL;

-- INSERT OR REPLACE would delete the row it collides with without firing
-- the triggers of DELETE (recursive triggers are off), so a colliding id
-- is refused before the conflict is resolved.
CREATE TRIGGER reserves_insert BEFORE INSERT ON reserves
WHEN EXISTS (SELECT 1 FROM reserves WHERE id = NEW.id)
BEGIN
	SELECT RAISE(ABORT, 'a reserve starts new');
END;

-- A reserve is never changed; it may lose created_by_sub (/vos/erase), and
-- retain_until only rises.
CREATE TRIGGER reserves_immutable BEFORE UPDATE ON reserves
WHEN NEW.id IS NOT OLD.id OR NEW.kind IS NOT OLD.kind OR NEW.name IS NOT OLD.name OR NEW.purpose IS NOT OLD.purpose
	OR NEW.planned_year IS NOT OLD.planned_year OR NEW.created_year IS NOT OLD.created_year OR NEW.created_at IS NOT OLD.created_at
	OR NEW.retain_until < OLD.retain_until
	OR (NEW.created_by_sub IS NOT OLD.created_by_sub AND NEW.created_by_sub IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'reserves are immutable');
END;

-- A reserve goes only without moves: by hand before the first, by the
-- purge run after its moves.
CREATE TRIGGER reserves_retained BEFORE DELETE ON reserves
WHEN EXISTS (SELECT 1 FROM reserve_moves WHERE reserve_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'a reserve with moves is retained');
END;

CREATE TRIGGER reserve_moves_insert BEFORE INSERT ON reserve_moves
WHEN EXISTS (SELECT 1 FROM reserve_moves WHERE id = NEW.id OR (NEW.reverses_id IS NOT NULL AND reverses_id = NEW.reverses_id))
BEGIN
	SELECT RAISE(ABORT, 'a move starts new');
END;

-- A reversal mirrors an original of the same reserve, year, kind and
-- amount that is no reversal itself.
CREATE TRIGGER reserve_moves_reversal BEFORE INSERT ON reserve_moves
WHEN NEW.reverses_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM reserve_moves WHERE id = NEW.reverses_id AND reverses_id IS NULL
	AND reserve_id = NEW.reserve_id AND year = NEW.year AND kind = NEW.kind AND amount_cents = NEW.amount_cents)
BEGIN
	SELECT RAISE(ABORT, 'a reversal mirrors an original');
END;

-- A move is never changed; past its own retain_until it may lose
-- recorded_by_sub (purge run), as its reserve may still be held.
CREATE TRIGGER reserve_moves_immutable BEFORE UPDATE ON reserve_moves
WHEN NOT (NEW.recorded_by_sub IS NULL AND OLD.retain_until < date('now')
	AND NEW.id IS OLD.id AND NEW.reserve_id IS OLD.reserve_id AND NEW.year IS OLD.year AND NEW.kind IS OLD.kind
	AND NEW.amount_cents IS OLD.amount_cents AND NEW.decided_on IS OLD.decided_on AND NEW.decided_body IS OLD.decided_body
	AND NEW.decided_ref IS OLD.decided_ref AND NEW.reverses_id IS OLD.reverses_id AND NEW.reason IS OLD.reason
	AND NEW.recorded_at IS OLD.recorded_at AND NEW.retain_until IS OLD.retain_until)
BEGIN
	SELECT RAISE(ABORT, 'reserve moves are immutable');
END;

CREATE TRIGGER reserve_moves_retained BEFORE DELETE ON reserve_moves
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'reserve move is retained');
END;

-- The sum of every move of a reserve never falls below 0; Go checks the
-- end of every year (second line).
CREATE TRIGGER reserve_moves_balance AFTER INSERT ON reserve_moves
WHEN (SELECT sum(CASE WHEN kind = 'ALLOCATE' THEN amount_cents ELSE -amount_cents END * CASE WHEN reverses_id IS NULL THEN 1 ELSE -1 END)
	FROM reserve_moves WHERE reserve_id = NEW.reserve_id) < 0
BEGIN
	SELECT RAISE(ABORT, 'a reserve never falls below 0');
END;

CREATE TRIGGER reserve_moves_retain AFTER INSERT ON reserve_moves
WHEN NEW.retain_until > (SELECT retain_until FROM reserves WHERE id = NEW.reserve_id)
BEGIN
	UPDATE reserves SET retain_until = NEW.retain_until WHERE id = NEW.reserve_id;
END;
