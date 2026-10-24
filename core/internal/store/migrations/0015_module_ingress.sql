-- Ingress to module user interfaces under <id>.<host of public_url> (issue
-- #15). One row per module whose surface the core proxies; set by
-- `vos-core ingress set`.
-- No personal data (docs/ingress.md).

CREATE TABLE module_ingress (
	-- Module ID; only modules registered as OIDC clients get a surface, and
	-- removing the client removes the entry.
	module_id  TEXT NOT NULL PRIMARY KEY REFERENCES oidc_clients (id) ON DELETE CASCADE,
	-- Where the core reaches the module: http://<host>:<port> (no path,
	-- query or user info) or unix:<absolute path>. Checked by vos-core.
	upstream   TEXT NOT NULL CHECK (length(upstream) BETWEEN 6 AND 512
		AND (upstream GLOB 'http://*' OR upstream GLOB 'unix:/*')),
	-- Times of the first and the last `set` (RFC 3339, UTC).
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
) STRICT;
