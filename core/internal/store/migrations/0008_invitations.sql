-- Further accounts by invitation (issue #41): the administration creates a
-- one-time link for a member, and whoever redeems it gets an account with a
-- passkey and no role. Purpose and retention are described in
-- docs/datenschutz/anmeldung.md.

-- Member the account belongs to, so the administration knows whom it gives
-- a role; a display name alone (possibly a pseudonym) does not tell. This
-- replaces "No link to a member" in 0005. Only the id, no copy of names.
-- NULL for the first account and for accounts from before this migration.
-- Erasing the member sets it to NULL; what happens to the account then is
-- up to deleting accounts (a later step).
ALTER TABLE accounts ADD COLUMN member_id TEXT REFERENCES members (id) ON DELETE SET NULL;

-- At most one account per member (NULLs do not collide). Also serves the
-- foreign key when a member is erased.
CREATE UNIQUE INDEX accounts_member ON accounts (member_id);

CREATE TABLE invitations (
	-- Random UUIDv4, to list and revoke an invitation without its token.
	id         TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
	-- SHA-256 of the token in the invitation link. The token itself is
	-- never stored, so a copy of the database creates no account.
	token_hash BLOB NOT NULL UNIQUE CHECK (length(token_hash) = 32),
	-- Member the new account will belong to; one open invitation per
	-- member. Erasing the member deletes the invitation.
	member_id  TEXT NOT NULL UNIQUE REFERENCES members (id) ON DELETE CASCADE,
	-- Creation time (RFC 3339, UTC), shown in the list of invitations.
	created_at TEXT NOT NULL,
	-- End of validity (RFC 3339, UTC, 7 days after creation); the daily
	-- purge deletes expired invitations.
	expires_at TEXT NOT NULL
) STRICT;

CREATE INDEX invitations_expires_at ON invitations (expires_at);
