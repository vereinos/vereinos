-- Capabilities the administration allowed a module (contract 2,
-- docs/modul-faehigkeiten.md): offline runs a service worker, wasm allows
-- WebAssembly. A capability is effective only while the stored manifest
-- of the module asks for it and it has a row here (package capability).
-- The core writes a row when a person allows it in the install or update
-- dialog or in the module view (source consent, module.capability_granted
-- in the audit log), or when it takes over the offline mode of one of the
-- four modules of the project catalog that 2026.12.6 allowed by name
-- (source grandfathered, module.capability_grandfathered); never on a
-- move or through the CLI. A row goes when the person switches the
-- capability off (module.capability_revoked), when the install job it
-- came with fails, when it was given for a module of the project catalog
-- and the supervisor says that the module no longer comes from there, and
-- with the OIDC client of the module.

CREATE TABLE module_capability_grants (
	module_id  TEXT NOT NULL CHECK (length(module_id) BETWEEN 1 AND 64),
	capability TEXT NOT NULL CHECK (capability IN ('offline', 'wasm')),
	-- The publisher of the module the consent was given for: an update
	-- from another publisher asks again.
	publisher  TEXT NOT NULL CHECK (length(publisher) BETWEEN 1 AND 64),
	source     TEXT NOT NULL CHECK (source IN ('consent', 'grandfathered')),
	-- Where the module came from when it was allowed, as the person was
	-- told: from the catalog of the project, of another publisher, by hand,
	-- or not known. A row for 'project' goes once the supervisor reports
	-- another origin; the takeover counts as 'project'.
	origin     TEXT NOT NULL CHECK (origin IN ('project', 'publisher', 'manual', 'unknown')),
	-- When it was allowed (RFC 3339, UTC).
	granted_at TEXT NOT NULL CHECK (length(granted_at) BETWEEN 20 AND 40),
	-- The account of the person who allowed it, NULL for the takeover.
	-- No foreign key: like the actor in the audit log it names who acted.
	granted_by TEXT CHECK (granted_by IS NULL OR length(granted_by) BETWEEN 1 AND 64),
	-- The install job the consent came with, NULL once it succeeded or
	-- without one: if the job fails, the row goes again. An update ties
	-- its grants only while the core stores them after its success.
	job_id     TEXT CHECK (job_id IS NULL OR length(job_id) BETWEEN 1 AND 64),
	PRIMARY KEY (module_id, capability),
	CHECK ((source = 'grandfathered') = (granted_by IS NULL)),
	CHECK (source <> 'grandfathered' OR origin = 'project')
) STRICT;

-- Every way the client of a module goes (removal, a failed install, the
-- CLI) takes the capabilities along.
CREATE TRIGGER module_capability_grants_client_removed
AFTER DELETE ON oidc_clients
BEGIN
	DELETE FROM module_capability_grants WHERE module_id = OLD.id;
END;

-- The mark of the takeover, at most one row. The core writes it at its
-- first start with this table (first_seen_at, grace_until = 24 hours
-- later) and never again, so a restart does not extend the grace period
-- (module.capability_grace_started). Until done_at the four modules of
-- the old list of names keep their offline mode as in 2026.12.6, at most
-- until grace_until (module.capability_grace_expired once at expired_at).
-- modules are the IDs whose offline mode was taken over, as a JSON list.
CREATE TABLE capability_grandfathering (
	id            INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
	first_seen_at TEXT NOT NULL CHECK (length(first_seen_at) BETWEEN 20 AND 40),
	grace_until   TEXT NOT NULL CHECK (length(grace_until) BETWEEN 20 AND 40),
	-- The version of the core at first_seen_at.
	core_version  TEXT NOT NULL CHECK (length(core_version) BETWEEN 1 AND 128),
	done_at       TEXT CHECK (done_at IS NULL OR length(done_at) BETWEEN 20 AND 40),
	expired_at    TEXT CHECK (expired_at IS NULL OR length(expired_at) BETWEEN 20 AND 40),
	modules       TEXT NOT NULL DEFAULT '[]' CHECK (length(modules) BETWEEN 2 AND 1024)
) STRICT;

-- The consent to capabilities of an update waits with the update in
-- module_update_consents and becomes a grant only once the update
-- succeeded: until then the module installed before keeps exactly the
-- grants it had, also those of its publisher if the update comes from
-- another one. capability_consent are the capabilities allowed, in the
-- order offline, wasm, joined by commas; publisher is the one of the
-- update, '' for a rollback and rows of older cores.
ALTER TABLE module_update_consents ADD COLUMN capability_consent TEXT NOT NULL DEFAULT ''
	CHECK (capability_consent IN ('', 'offline', 'wasm', 'offline,wasm'));
ALTER TABLE module_update_consents ADD COLUMN publisher TEXT NOT NULL DEFAULT ''
	CHECK (length(publisher) <= 64);
