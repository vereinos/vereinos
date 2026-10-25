-- Data of the desk tiles (package core/internal/tiles, sdk/tiles.md): what
-- a module wants its tile on the desk of one account to show, a number, a
-- short list or the next appointment. One row per account and module; a
-- new call replaces it. Purpose and retention are described in
-- docs/datenschutz/kacheln.md.

CREATE TABLE module_tiles (
	-- The account the data is for; gone with the account. The pairwise
	-- subject the module sent is not stored.
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- The sending module, from its sign-in (manifest id pattern).
	module_id  TEXT NOT NULL CHECK (length(module_id) BETWEEN 2 AND 32
		AND module_id NOT GLOB '*[^a-z0-9-]*'
		AND substr(module_id, 1, 1) GLOB '[a-z]'),
	type       TEXT NOT NULL CHECK (type IN ('count', 'list', 'event')),
	-- Title, count, rows, time and link as JSON, at most 8 KiB.
	content    TEXT NOT NULL CHECK (json_valid(content) AND json_type(content) = 'object' AND length(CAST(content AS BLOB)) <= 8192),
	-- Last call (RFC 3339, UTC).
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- End of the data (RFC 3339, UTC), at most 7 days after updated_at.
	-- Expired rows are no longer read; the daily purge deletes them.
	expires_at TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	PRIMARY KEY (account_id, module_id)
) STRICT;

-- The purge deletes by end.
CREATE INDEX module_tiles_expires_at ON module_tiles (expires_at);
