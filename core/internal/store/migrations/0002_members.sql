-- Member register of the core (issue #3). Only what every club needs;
-- purpose and retention are described in docs/mitglieder.md. Rows are erased
-- automatically member_retention_years full calendar years after the year
-- of leaving (members.Service.PurgeExpired).
CREATE TABLE members (
	-- Random UUIDv4 from crypto/rand: not enumerable; later the pseudonymous
	-- subject that modules see.
	id          TEXT NOT NULL PRIMARY KEY,
	-- Given name, to recognise the person (member list, general meeting).
	given_name  TEXT NOT NULL CHECK (length(given_name) BETWEEN 1 AND 100),
	-- Family name, to recognise the person and to sort the member list.
	family_name TEXT NOT NULL CHECK (length(family_name) BETWEEN 1 AND 100),
	-- Date of joining (YYYY-MM-DD): proof of membership (voting rights, dues).
	joined_on   TEXT NOT NULL CHECK (joined_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	-- Date of leaving (YYYY-MM-DD), NULL while there is none; may lie in the
	-- future (notice to a date). Proof of membership and start of the
	-- retention period.
	left_on     TEXT CHECK (left_on IS NULL OR (left_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND left_on >= joined_on)),
	-- Creation time of the row (RFC 3339, UTC), for operations and support.
	created_at  TEXT NOT NULL,
	-- Time of the last change (RFC 3339, UTC), for operations and support.
	updated_at  TEXT NOT NULL
) STRICT;

-- The purge deletes by left_on; the status filter reads it.
CREATE INDEX members_left_on ON members (left_on);
-- The member list is sorted by family name, then given name.
CREATE INDEX members_name ON members (family_name, given_name);
