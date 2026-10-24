-- Address of a module installation: its surface opens under
-- <label>.<host of public_url>, label = <id>-<8 random characters>. A new
-- installation gets a new label, so it does not inherit cookies, web
-- storage or service workers of an earlier module with the same ID
-- (docs/ingress.md). The installation is the OIDC registration: removing
-- the client removes the address. Labels are made by vos-core (crypto
-- random), so rows of 0015 get theirs at the next `vos-core ingress set`.
-- No personal data.

CREATE TABLE module_addresses (
	-- Module ID. No foreign key: `oidc-client set` needs the address for
	-- the redirect URIs before it stores the client.
	module_id  TEXT NOT NULL PRIMARY KEY CHECK (length(module_id) BETWEEN 2 AND 32),
	-- Leftmost label of the module host: a DNS label of a–z, 0–9 and dashes,
	-- neither starting nor ending with a dash.
	label      TEXT NOT NULL UNIQUE CHECK (length(label) BETWEEN 4 AND 63
		AND label NOT GLOB '*[^a-z0-9-]*'
		AND label NOT GLOB '-*'
		AND label NOT GLOB '*-'),
	-- Time the address was made (RFC 3339, UTC).
	created_at TEXT NOT NULL
) STRICT;

CREATE TRIGGER module_addresses_client_removed
AFTER DELETE ON oidc_clients
BEGIN
	DELETE FROM module_addresses WHERE module_id = OLD.id;
END;
