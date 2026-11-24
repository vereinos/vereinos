-- Consent of the administration that a module may read the postal
-- address of single members (core.register.address, package
-- core/internal/addressdir, docs/datenschutz/rueckweg-mitglieder.md).
-- The permission in the manifest is not enough: the address goes out
-- only while the module has a row here. The core writes it only when a
-- person ticks the box in the install or update dialog
-- (module.address_consented in the audit log), never on a move or
-- through the CLI. It goes when the module is removed, when an update
-- drops the permission, when its job fails, and with the OIDC client of
-- the module.

CREATE TABLE module_address_consents (
	module_id  TEXT NOT NULL PRIMARY KEY CHECK (length(module_id) BETWEEN 1 AND 64),
	-- When the person agreed (RFC 3339, UTC).
	granted_at TEXT NOT NULL CHECK (length(granted_at) BETWEEN 20 AND 40),
	-- The account of the person who agreed. No foreign key: like the
	-- actor in the audit log it names who acted.
	granted_by TEXT NOT NULL CHECK (length(granted_by) BETWEEN 1 AND 64),
	-- The install or update job the consent came with, NULL once it
	-- succeeded: if it fails, the consent goes again, so it never holds
	-- for a version that did not arrive.
	job_id     TEXT CHECK (job_id IS NULL OR length(job_id) BETWEEN 1 AND 64)
) STRICT;

-- Every way the client of a module goes (removal, a failed install, the
-- CLI) takes the consent along.
CREATE TRIGGER module_address_consents_client_removed
AFTER DELETE ON oidc_clients
BEGIN
	DELETE FROM module_address_consents WHERE module_id = OLD.id;
END;
