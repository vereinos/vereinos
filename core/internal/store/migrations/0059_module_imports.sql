-- Import of a table into a list of a module (contract 3, provides.imports,
-- docs/import.md): the consent of the administration, the "Later" state of
-- the wizard and the lock of a running save. Nothing is filled in: every
-- list starts without consent, also those of modules installed before this
-- migration and those that know members through another permission.
-- All three go with the OIDC client of the module.

-- Consent that a module gets the pseudonyms of members through one of its
-- lists with a field of type member (package importgate). It holds for one
-- list of one module of one publisher and origin and for what the text
-- named then.
CREATE TABLE module_import_consents (
	module_id    TEXT NOT NULL REFERENCES oidc_clients (id) ON DELETE CASCADE,
	kind         TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 32),
	publisher    TEXT NOT NULL CHECK (length(publisher) BETWEEN 1 AND 64),
	-- Where the module came from when the person agreed, as in
	-- module_capability_grants (0057): a module installed by hand has the
	-- publisher of the project, too, but never takes over a consent given
	-- for the one of the catalog.
	origin       TEXT NOT NULL CHECK (origin IN ('project', 'publisher', 'manual', 'unknown')),
	-- Hash of what the person saw: name and right of the list, key, name and
	-- type of every field (importgate.ShownSHA256).
	shown_sha256 TEXT NOT NULL CHECK (length(shown_sha256) = 64 AND shown_sha256 NOT GLOB '*[^0-9a-f]*'),
	-- When the person agreed (RFC 3339, UTC) and which account. No foreign
	-- key: like the actor in the audit log it names who acted.
	granted_at   TEXT NOT NULL CHECK (length(granted_at) BETWEEN 20 AND 40),
	granted_by   TEXT NOT NULL CHECK (length(granted_by) BETWEEN 1 AND 64),
	PRIMARY KEY (module_id, kind)
) STRICT;

-- What "Later" remembers per account and list, as import_wizard (0034) does
-- for the member list: step, separator, sheet and the mapping of fields to
-- column headers, never the file or a row.
CREATE TABLE import_list_wizard (
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	module_id  TEXT NOT NULL REFERENCES oidc_clients (id) ON DELETE CASCADE,
	kind       TEXT NOT NULL CHECK (length(kind) BETWEEN 1 AND 32),
	-- The validated state as JSON, at most 8 KB.
	state      TEXT NOT NULL CHECK (length(CAST(state AS BLOB)) <= 8192),
	-- Last save (RFC 3339, UTC); deleted after 90 days.
	updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	PRIMARY KEY (account_id, module_id, kind)
) STRICT;

CREATE INDEX import_list_wizard_updated_at ON import_list_wizard (updated_at);
CREATE INDEX import_list_wizard_module_id ON import_list_wizard (module_id);

-- A save the core may still be waiting for. Until locked_until (Unix time in
-- milliseconds) the core starts no second save into the module and does not
-- call its /vos/erase. While the core runs it keeps the time itself, on a
-- clock nobody sets (importgate.Locks); the row is what a restart takes over.
CREATE TABLE module_import_saves (
	module_id    TEXT NOT NULL PRIMARY KEY REFERENCES oidc_clients (id) ON DELETE CASCADE,
	locked_until INTEGER NOT NULL
) STRICT;
