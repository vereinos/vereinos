-- Erasure and data export of members under their pseudonym (package
-- core/internal/erasure, docs/datenschutz/loeschung.md,
-- docs/datenschutz/rueckweg-mitglieder.md): a module with
-- core.memberships.read or core.register.read knows members without an
-- account, by the pseudonym of the member at that module. The erasure of
-- a member therefore gets one part per such module, with that pseudonym
-- as subject and subject_kind 'member'. Purpose: enforcement of the
-- erasure and of the right of access; kept until the data of the module
-- is deleted. Nothing to fill in: no manifest could ask for the
-- permissions before this migration.

-- What the subject of a part is: the pairwise subject of an account, or
-- the pseudonym of a member. Existing parts are parts of accounts.
ALTER TABLE erasure_parts ADD COLUMN subject_kind TEXT NOT NULL DEFAULT 'account'
	CHECK (subject_kind IN ('account', 'member'));

-- Modules that may hold data of members without an account: every module
-- whose manifest asked for core.memberships.read or core.register.read.
-- A row stays when the permission is withdrawn or the module is removed
-- without purge, since the data may stay; only a remove with purge
-- (erasure.Service.ModulePurged) deletes it.
CREATE TABLE erasure_member_modules (
	module_id TEXT NOT NULL PRIMARY KEY CHECK (module_id GLOB '[a-z][a-z0-9-]*'),
	-- RFC 3339, UTC: when a manifest with one of the permissions was
	-- stored the last time.
	since     TEXT NOT NULL CHECK (since GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

CREATE TRIGGER erasure_member_modules_client_inserted
AFTER INSERT ON oidc_clients
WHEN NEW.id GLOB '[a-z][a-z0-9-]*' AND EXISTS (SELECT 1 FROM json_each(NEW.manifest, '$.permissions')
	WHERE value IN ('core.memberships.read', 'core.register.read'))
BEGIN
	INSERT INTO erasure_member_modules (module_id, since) VALUES (NEW.id, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	ON CONFLICT (module_id) DO UPDATE SET since = excluded.since;
END;

CREATE TRIGGER erasure_member_modules_manifest_updated
AFTER UPDATE OF manifest ON oidc_clients
WHEN NEW.id GLOB '[a-z][a-z0-9-]*' AND EXISTS (SELECT 1 FROM json_each(NEW.manifest, '$.permissions')
	WHERE value IN ('core.memberships.read', 'core.register.read'))
BEGIN
	INSERT INTO erasure_member_modules (module_id, since) VALUES (NEW.id, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	ON CONFLICT (module_id) DO UPDATE SET since = excluded.since;
END;
