-- The setup wizard gets the step "Domain" between club and security
-- (docs/verein.md): steps are now 0 language, 1 club, 2 domain,
-- 3 security. SQLite cannot change a CHECK constraint, so the table is
-- built anew with the same columns and trigger; a stored step 2
-- (security) becomes 3.

DROP TRIGGER club_no_delete;

CREATE TABLE club_new (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	-- Empty until the administration names the club.
	name        TEXT NOT NULL DEFAULT '' CHECK (length(name) <= 100),
	-- Seed colour as #rrggbb in lower case; NULL means the default colour.
	-- Checked strictly because it ends up as a CSS value.
	color       TEXT NULL CHECK (color IS NULL
		OR color GLOB '#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'),
	wizard      TEXT NOT NULL DEFAULT 'open' CHECK (wizard IN ('open', 'later', 'dismissed', 'done')),
	wizard_step INTEGER NOT NULL DEFAULT 0 CHECK (wizard_step BETWEEN 0 AND 3),
	updated_at  TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

INSERT INTO club_new (id, name, color, wizard, wizard_step, updated_at)
	SELECT id, name, color, wizard, CASE wizard_step WHEN 2 THEN 3 ELSE wizard_step END, updated_at FROM club;

DROP TABLE club;
ALTER TABLE club_new RENAME TO club;

-- The row is never removed; the service only updates it.
CREATE TRIGGER club_no_delete
BEFORE DELETE ON club
BEGIN
	SELECT RAISE(ABORT, 'the club row cannot be deleted');
END;
