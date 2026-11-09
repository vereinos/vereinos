-- State of the export wizard per account (package core/internal/clubexport,
-- docs/export.md): what "Later" remembers, so the desk can offer to
-- continue. Only keys (kind, step, columns, filter, format), never names
-- or member IDs. Purpose and retention are described in
-- docs/datenschutz/export.md.

CREATE TABLE export_wizard (
	-- Gone with the account.
	account_id TEXT PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
	-- The validated state as JSON, at most 2 KB.
	state      TEXT NOT NULL CHECK (length(state) <= 2048),
	-- Last save (RFC 3339, UTC). After 90 days the state is deleted on
	-- reading and by the purge, which also runs at every start of the core.
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

-- The purge deletes by age.
CREATE INDEX export_wizard_updated_at ON export_wizard (updated_at);
