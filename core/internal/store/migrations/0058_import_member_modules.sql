-- A module with an import list that has a field of type member (contract 3,
-- provides.imports, sdk/pflicht-endpunkte.md) gets pseudonyms of members
-- from the import service, so it knows members without core.register.read.
-- From the moment its manifest is stored it takes part in the erasure and
-- the access report of members like the modules of migration 0048
-- (erasure_member_modules, docs/datenschutz/loeschung.md). Nothing to fill
-- in: no core before this migration accepted such a manifest.
--
-- json_tree walks the lists whatever their form, so a manifest of another
-- form never fails the statement that stores it.

DROP TRIGGER erasure_member_modules_client_inserted;
DROP TRIGGER erasure_member_modules_manifest_updated;

CREATE TRIGGER erasure_member_modules_client_inserted
AFTER INSERT ON oidc_clients
WHEN NEW.id GLOB '[a-z][a-z0-9-]*' AND (
	EXISTS (SELECT 1 FROM json_each(NEW.manifest, '$.permissions')
		WHERE value IN ('core.memberships.read', 'core.register.read'))
	OR EXISTS (SELECT 1 FROM json_tree(NEW.manifest, '$.provides.imports')
		WHERE key = 'type' AND atom = 'member'))
BEGIN
	INSERT INTO erasure_member_modules (module_id, since) VALUES (NEW.id, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	ON CONFLICT (module_id) DO UPDATE SET since = excluded.since;
END;

CREATE TRIGGER erasure_member_modules_manifest_updated
AFTER UPDATE OF manifest ON oidc_clients
WHEN NEW.id GLOB '[a-z][a-z0-9-]*' AND (
	EXISTS (SELECT 1 FROM json_each(NEW.manifest, '$.permissions')
		WHERE value IN ('core.memberships.read', 'core.register.read'))
	OR EXISTS (SELECT 1 FROM json_tree(NEW.manifest, '$.provides.imports')
		WHERE key = 'type' AND atom = 'member'))
BEGIN
	INSERT INTO erasure_member_modules (module_id, since) VALUES (NEW.id, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	ON CONFLICT (module_id) DO UPDATE SET since = excluded.since;
END;
