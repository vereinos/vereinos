-- Module updates the core started (package core/internal/modules,
-- docs/supervisor.md "Update mit Zustimmung"): the manifest the
-- administration agreed to waits here until the update succeeded, then
-- the core applies it to the OIDC client of the module and deletes the
-- row. A failed update deletes it without applying anything; no row
-- stays longer than 7 days. Purpose and retention:
-- docs/datenschutz/verzeichnis.md.

CREATE TABLE module_update_consents (
	module_id       TEXT PRIMARY KEY CHECK (length(module_id) BETWEEN 1 AND 64),
	-- Version and manifest_sha256 of the catalog entry, as in
	-- module.update_requested.
	version         TEXT NOT NULL CHECK (length(version) BETWEEN 5 AND 32),
	manifest_sha256 TEXT NOT NULL CHECK (length(manifest_sha256) = 64 AND manifest_sha256 NOT GLOB '*[^0-9a-f]*'),
	-- The version installed when the core started the update ('' if the
	-- supervisor did not list the module): an unknown job counts as
	-- succeeded only if the module runs version now and this is another.
	from_version    TEXT NOT NULL CHECK (from_version = '' OR length(from_version) BETWEEN 5 AND 32),
	-- The manifest bytes the core checked against manifest_sha256; only
	-- these are applied.
	manifest        BLOB NOT NULL CHECK (length(manifest) BETWEEN 1 AND 65536),
	-- What the administration agreed the update may change, sorted and
	-- joined by commas ('' for nothing).
	changes         TEXT NOT NULL CHECK (length(changes) <= 128),
	-- Who asked for the update: the actor of oidc.client_set afterwards.
	-- No foreign key: like the actor in the audit log it names who acted,
	-- and the row goes within 7 days anyway.
	account_id      TEXT NOT NULL CHECK (length(account_id) BETWEEN 1 AND 64),
	-- The job of the supervisor, '' until it accepted it.
	job_id          TEXT NOT NULL CHECK (job_id = '' OR (length(job_id) = 32 AND job_id NOT GLOB '*[^0-9a-f]*')),
	created_at      TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
