-- More sign-in factors per account: several named passkeys, an
-- authenticator app (TOTP), the fresh confirmation of a session and the
-- recovery link of `vos-core recover` (issue #36). Purpose and retention
-- are described in docs/datenschutz/anmeldung.md.

-- Name the holder gave a passkey, to tell several apart (may be empty; the
-- UI then shows its creation date).
ALTER TABLE passkeys ADD COLUMN name TEXT NOT NULL DEFAULT '' CHECK (length(name) <= 64);

-- Time of the last confirmation with a passkey or code (RFC 3339, UTC):
-- sensitive changes need one within the last minutes. Sessions from
-- before this migration count as confirmed at sign-in.
ALTER TABLE sessions ADD COLUMN verified_at TEXT NOT NULL DEFAULT '';
UPDATE sessions SET verified_at = created_at;

CREATE TABLE totp (
	-- Account the authenticator app belongs to; at most one per account.
	account_id   TEXT NOT NULL PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
	-- Shared secret (20 bytes), encrypted with AES-256-GCM under a key
	-- derived from <data_dir>/core.key: 12-byte nonce, ciphertext, 16-byte
	-- tag. A copy of the database alone yields no usable secret.
	secret_enc   BLOB NOT NULL CHECK (length(secret_enc) = 48),
	-- Highest 30-second time step a code was accepted for; a code counts
	-- only for a later step, so an observed code cannot be used again.
	last_step    INTEGER NOT NULL CHECK (last_step >= 0),
	-- Setup time (RFC 3339, UTC), shown on the security page.
	created_at   TEXT NOT NULL,
	-- Time of the last accepted code (RFC 3339, UTC), NULL until the first.
	last_used_at TEXT
) STRICT;

CREATE TABLE recovery_tokens (
	-- SHA-256 of the token in the recovery link. The token itself is never
	-- stored, so a copy of the database recovers no account.
	token_hash BLOB NOT NULL PRIMARY KEY CHECK (length(token_hash) = 32),
	-- Account that gets a new passkey; one open link per account.
	account_id TEXT NOT NULL UNIQUE REFERENCES accounts (id) ON DELETE CASCADE,
	-- Issue time (RFC 3339, UTC), for operations.
	created_at TEXT NOT NULL,
	-- End of validity (RFC 3339, UTC, 30 minutes after issue); the daily
	-- purge deletes expired tokens.
	expires_at TEXT NOT NULL
) STRICT;

CREATE INDEX recovery_tokens_expires_at ON recovery_tokens (expires_at);
