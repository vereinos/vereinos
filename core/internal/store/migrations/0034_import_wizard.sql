-- State of the import wizard per account (package core/internal/clubimport,
-- docs/import.md): what "Later" remembers, so the desk can offer to
-- continue. Only the step, the separator and the mapping of target fields
-- to column headers; never the file, names or member IDs. Purpose and
-- retention are described in docs/datenschutz/import.md.

CREATE TABLE import_wizard (
	-- Gone with the account.
	account_id TEXT PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
	-- The validated state as JSON, at most 2 KB.
	state      TEXT NOT NULL CHECK (length(state) <= 2048),
	-- Last save (RFC 3339, UTC). After 90 days the state is deleted on
	-- reading and by the purge, which also runs at every start of the core.
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- The purge deletes by age.
CREATE INDEX import_wizard_updated_at ON import_wizard (updated_at);
