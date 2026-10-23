-- The club itself (issue #10): its name and colour, which the
-- administration UI derives its Material 3 colours from, and how far the
-- first administrator got in the setup wizard. Organisation data without
-- personal reference; purpose and retention are described in docs/verein.md.

-- Exactly one row, created here, so existing installations see the wizard
-- as "open" as well.
CREATE TABLE club (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	-- Empty until the administration names the club.
	name        TEXT NOT NULL DEFAULT '' CHECK (length(name) <= 100),
	-- Seed colour as #rrggbb in lower case; NULL means the default colour.
	-- Checked strictly because it ends up as a CSS value.
	color       TEXT NULL CHECK (color IS NULL
		OR color GLOB '#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'),
	wizard      TEXT NOT NULL DEFAULT 'open' CHECK (wizard IN ('open', 'later', 'dismissed', 'done')),
	wizard_step INTEGER NOT NULL DEFAULT 0 CHECK (wizard_step BETWEEN 0 AND 2),
	updated_at  TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

INSERT INTO club (id, updated_at) VALUES (1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- The row is never removed; the service only updates it.
CREATE TRIGGER club_no_delete
BEFORE DELETE ON club
BEGIN
	SELECT RAISE(ABORT, 'the club row cannot be deleted');
END;
