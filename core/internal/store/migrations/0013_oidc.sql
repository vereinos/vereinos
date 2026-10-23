-- OpenID Connect provider for modules (issue #6): registered clients, the
-- signing key of the ID tokens and the short-lived authorization codes and
-- access tokens. Purpose and retention are described in
-- docs/datenschutz/anmeldung.md ("Anmeldung an Modulen").

CREATE TABLE oidc_clients (
	-- Module ID from the manifest; also the OAuth client_id.
	id            TEXT NOT NULL PRIMARY KEY CHECK (length(id) BETWEEN 2 AND 32),
	-- Manifest of the module (JSON), for its name and the rights it
	-- provides (provides.rights), which become the claim vos_rights.
	manifest      TEXT NOT NULL CHECK (json_valid(manifest) AND json_type(manifest) = 'object'),
	-- Allowed redirect URIs (JSON array of strings), compared exactly.
	redirect_uris TEXT NOT NULL CHECK (json_valid(redirect_uris) AND json_type(redirect_uris) = 'array'
		AND json_array_length(redirect_uris) >= 1),
	-- SHA-256 of the client secret. The secret itself is printed once by
	-- `vos-core oidc-client set` and never stored.
	secret_sha256 BLOB NOT NULL CHECK (length(secret_sha256) = 32),
	-- Registration time (RFC 3339, UTC), for operations.
	created_at    TEXT NOT NULL,
	-- Time of the last `set` (RFC 3339, UTC), shown by `oidc-client list`.
	updated_at    TEXT NOT NULL
) STRICT;

CREATE TABLE oidc_signing_keys (
	-- Key ID (RFC 7638 thumbprint of the public key), the "kid" of ID tokens
	-- and the JWKS.
	kid         TEXT NOT NULL PRIMARY KEY CHECK (length(kid) BETWEEN 1 AND 64),
	-- Private P-256 key (32 bytes), encrypted with AES-256-GCM under a key
	-- derived from <data_dir>/core.key: 12-byte nonce, ciphertext, 16-byte
	-- tag. A copy of the database alone signs no token.
	private_enc BLOB NOT NULL CHECK (length(private_enc) = 60),
	-- Creation time (RFC 3339, UTC); the newest key signs.
	created_at  TEXT NOT NULL
) STRICT;

CREATE TABLE oidc_codes (
	-- SHA-256 of the authorization code. The code itself is never stored.
	code_hash      BLOB NOT NULL PRIMARY KEY CHECK (length(code_hash) = 32),
	-- Client the code was issued to; only it may redeem the code.
	client_id      TEXT NOT NULL REFERENCES oidc_clients (id) ON DELETE CASCADE,
	-- Account that signed in.
	account_id     TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Redirect URI of the request; the token request must repeat it.
	redirect_uri   TEXT NOT NULL CHECK (length(redirect_uri) BETWEEN 1 AND 2048),
	-- PKCE S256 challenge (base64url of SHA-256 of the verifier).
	code_challenge TEXT NOT NULL CHECK (length(code_challenge) = 43),
	-- Nonce of the client, copied into the ID token ('' for none).
	nonce          TEXT NOT NULL CHECK (length(nonce) <= 256),
	-- Sign-in time of the core session (RFC 3339, UTC), the claim auth_time.
	auth_time      TEXT NOT NULL,
	-- End of validity (RFC 3339, UTC, 60 seconds after issue); redeeming
	-- deletes the code, the daily purge deletes expired ones.
	expires_at     TEXT NOT NULL
) STRICT;

CREATE INDEX oidc_codes_client ON oidc_codes (client_id);
CREATE INDEX oidc_codes_account ON oidc_codes (account_id);
CREATE INDEX oidc_codes_expires_at ON oidc_codes (expires_at);

CREATE TABLE oidc_tokens (
	-- SHA-256 of the access token. The token itself is never stored.
	token_hash BLOB NOT NULL PRIMARY KEY CHECK (length(token_hash) = 32),
	-- Client the token was issued to; its pairwise sub and rights apply.
	client_id  TEXT NOT NULL REFERENCES oidc_clients (id) ON DELETE CASCADE,
	-- Account the token speaks for at the UserInfo endpoint.
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- End of validity (RFC 3339, UTC, 10 minutes after issue); the daily
	-- purge deletes expired tokens.
	expires_at TEXT NOT NULL
) STRICT;

CREATE INDEX oidc_tokens_client ON oidc_tokens (client_id);
CREATE INDEX oidc_tokens_account ON oidc_tokens (account_id);
CREATE INDEX oidc_tokens_expires_at ON oidc_tokens (expires_at);
