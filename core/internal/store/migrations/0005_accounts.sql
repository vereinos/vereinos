-- Accounts, passkeys and sessions for signing in to the core (issue #5).
-- Purpose and retention are described in docs/datenschutz/anmeldung.md.
-- No link to a member: an account is only an administrative login.
CREATE TABLE accounts (
	-- Random UUIDv4 from crypto/rand: the principal for roles and the audit
	-- log and the WebAuthn user handle; holds no personal data.
	id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- Name the account holder chose (may be a pseudonym), to greet them in
	-- the UI and to tell passkeys apart in their passkey manager.
	display_name TEXT NOT NULL CHECK (length(display_name) BETWEEN 1 AND 64),
	-- Creation time (RFC 3339, UTC), for operations and support.
	created_at   TEXT NOT NULL
) STRICT;

CREATE TABLE passkeys (
	-- Credential ID chosen by the authenticator; identifies the passkey at
	-- sign-in. WebAuthn allows at most 1023 bytes.
	credential_id   BLOB NOT NULL PRIMARY KEY CHECK (length(credential_id) BETWEEN 1 AND 1023),
	-- Account the passkey signs in to.
	account_id      TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Public key (COSE), to verify the signature at sign-in.
	public_key      BLOB NOT NULL CHECK (length(public_key) BETWEEN 1 AND 2048),
	-- Signature counter of the authenticator, to detect cloned
	-- authenticators (0 for synced passkeys, which do not count).
	sign_count      INTEGER NOT NULL CHECK (sign_count BETWEEN 0 AND 4294967295),
	-- Transports the browser reported (JSON array, e.g. ["internal"]), as a
	-- hint for the browser at sign-in.
	transports      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(transports) AND json_type(transports) = 'array'),
	-- Backup eligibility flag from registration (1 = synced passkey).
	-- WebAuthn requires it to stay the same at every sign-in.
	backup_eligible INTEGER NOT NULL CHECK (backup_eligible IN (0, 1)),
	-- Creation time (RFC 3339, UTC), so the holder can recognise the passkey.
	created_at      TEXT NOT NULL,
	-- Time of the last sign-in with this passkey (RFC 3339, UTC), NULL until
	-- the first; shows unused passkeys.
	last_used_at    TEXT
) STRICT;

-- Sign-in looks passkeys up by credential_id; this index serves the cascade
-- and listing the passkeys of an account.
CREATE INDEX passkeys_account ON passkeys (account_id);

CREATE TABLE sessions (
	-- Random UUIDv4, to list and revoke a session without its token.
	id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- SHA-256 of the session token in the cookie. The token itself is never
	-- stored, so a copy of the database does not sign anyone in.
	token_hash   BLOB NOT NULL UNIQUE CHECK (length(token_hash) = 32),
	-- Account the session belongs to.
	account_id   TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- Sign-in time (RFC 3339, UTC), shown in the session list.
	created_at   TEXT NOT NULL,
	-- Last request (RFC 3339, UTC, written at most once a minute), for the
	-- idle timeout.
	last_seen_at TEXT NOT NULL,
	-- Absolute end of the session (RFC 3339, UTC), for the absolute timeout.
	expires_at   TEXT NOT NULL
) STRICT;

CREATE INDEX sessions_account ON sessions (account_id);
-- The purge deletes by expires_at and last_seen_at.
CREATE INDEX sessions_expires_at ON sessions (expires_at);
CREATE INDEX sessions_last_seen_at ON sessions (last_seen_at);
