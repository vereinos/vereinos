-- MCP gateway (package core/internal/mcp, docs/mcp.md): AI applications
-- connect over OAuth with an account and call the core tools. The tables
-- belong to package mcp alone; modules never see them. Purpose and
-- retention are described in docs/datenschutz/mcp.md.

CREATE TABLE mcp_clients (
	-- Cache of the client ID metadata documents (CIMD): the client_id is
	-- the https URL of the document.
	client_id     TEXT PRIMARY KEY CHECK (length(client_id) BETWEEN 9 AND 2048 AND client_id GLOB 'https://*'),
	-- client_name of the document, '' without one.
	name          TEXT NOT NULL CHECK (length(name) <= 100),
	-- redirect_uris of the document (JSON array of strings), compared exactly.
	redirect_uris TEXT NOT NULL CHECK (json_valid(redirect_uris) AND json_type(redirect_uris) = 'array'
		AND json_array_length(redirect_uris) BETWEEN 1 AND 10),
	-- When the document was fetched and until when the cache holds it
	-- (RFC 3339, UTC; at most 24 hours).
	fetched_at    TEXT NOT NULL CHECK (fetched_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	expires_at    TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;

CREATE TABLE mcp_requests (
	-- Random ID in /verbinden?anfrage=<id>; the request waits for the
	-- decision of its account on the consent page (10 minutes).
	id             TEXT PRIMARY KEY CHECK (length(id) = 32 AND id NOT GLOB '*[^0-9a-f]*'),
	account_id     TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	client_id      TEXT NOT NULL CHECK (length(client_id) <= 2048),
	-- client_name of the document when the request came, for the page.
	client_name    TEXT NOT NULL CHECK (length(client_name) <= 100),
	redirect_uri   TEXT NOT NULL CHECK (length(redirect_uri) <= 2048),
	-- state of the client, '' without one; goes back unchanged.
	state          TEXT NOT NULL CHECK (length(state) <= 512),
	code_challenge TEXT NOT NULL CHECK (length(code_challenge) = 43),
	scope          TEXT NOT NULL CHECK (scope = 'mcp'),
	expires_at     TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
CREATE INDEX mcp_requests_account ON mcp_requests (account_id);

CREATE TABLE mcp_grants (
	-- A connection: the consent of an account for a client and scope.
	-- Random ID, the {id} of DELETE /api/v1/me/mcp/connections/{id}.
	id           TEXT PRIMARY KEY CHECK (length(id) = 32 AND id NOT GLOB '*[^0-9a-f]*'),
	account_id   TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	client_id    TEXT NOT NULL CHECK (length(client_id) <= 2048),
	-- client_name when the person agreed, so the list of connections does
	-- not depend on the cache.
	client_name  TEXT NOT NULL CHECK (length(client_name) <= 100),
	scope        TEXT NOT NULL CHECK (scope = 'mcp'),
	created_at   TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- Last token refresh or tool call, NULL before the first.
	last_used_at TEXT CHECK (last_used_at IS NULL OR last_used_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- Number of tool calls.
	calls        INTEGER NOT NULL DEFAULT 0 CHECK (calls >= 0),
	-- 30 days after the last use (or the consent); then the purge deletes
	-- the connection with its tokens.
	expires_at   TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	UNIQUE (account_id, client_id, scope)
) STRICT;

CREATE TABLE mcp_codes (
	-- SHA-256 of the authorization code (60 seconds, used once).
	code_hash      BLOB PRIMARY KEY CHECK (length(code_hash) = 32),
	grant_id       TEXT NOT NULL REFERENCES mcp_grants (id) ON DELETE CASCADE,
	redirect_uri   TEXT NOT NULL CHECK (length(redirect_uri) <= 2048),
	code_challenge TEXT NOT NULL CHECK (length(code_challenge) = 43),
	expires_at     TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
CREATE INDEX mcp_codes_grant ON mcp_codes (grant_id);

CREATE TABLE mcp_tokens (
	-- SHA-256 of an access token (10 minutes) or refresh token (30 days
	-- from the last use); the tokens themselves are never stored.
	token_hash  BLOB PRIMARY KEY CHECK (length(token_hash) = 32),
	grant_id    TEXT NOT NULL REFERENCES mcp_grants (id) ON DELETE CASCADE,
	kind        TEXT NOT NULL CHECK (kind IN ('access', 'refresh')),
	-- The resource the token is for (<public_url>/mcp).
	resource    TEXT NOT NULL CHECK (length(resource) <= 2048),
	expires_at  TEXT NOT NULL CHECK (expires_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	-- When a refresh token was exchanged for a new one; it stays until it
	-- expires, so a second use is noticed and ends the connection.
	replaced_at TEXT CHECK (replaced_at IS NULL OR (kind = 'refresh'
		AND replaced_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'))
) STRICT;
CREATE INDEX mcp_tokens_grant ON mcp_tokens (grant_id);
