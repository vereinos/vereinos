-- Locking and deleting accounts (issue #42): access ends when the member
-- leaves, and the administration can lock an account. Purpose and
-- retention are described in docs/datenschutz/anmeldung.md.

-- Time the account was locked (RFC 3339, UTC), NULL while it is active.
-- Kept until the account is unlocked or deleted, as proof since when it
-- has had no access.
ALTER TABLE accounts ADD COLUMN disabled_at TEXT
	CHECK (disabled_at IS NULL OR disabled_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z');

-- Why the account is locked: "admin" (by the administration, may be
-- unlocked) or "member_left" (the member has left; stays locked and is
-- deleted with the member). Set together with disabled_at or not at all.
ALTER TABLE accounts ADD COLUMN disabled_reason TEXT
	CHECK ((disabled_reason IS NULL) = (disabled_at IS NULL)
		AND (disabled_reason IS NULL OR disabled_reason IN ('admin', 'member_left')));

-- The purge deletes locked accounts whose member is gone.
CREATE INDEX accounts_disabled ON accounts (disabled_reason) WHERE disabled_reason IS NOT NULL;

-- (a) A locked account gets no role. Covers REPLACE and upserts, which run
-- the insert; role_assignments_no_update rules out UPDATE.
CREATE TRIGGER role_assignments_no_disabled_account
BEFORE INSERT ON role_assignments
WHEN EXISTS (SELECT 1 FROM accounts WHERE id = NEW.principal_id AND disabled_at IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'roles cannot be assigned to a locked account');
END;

-- (b) A locked account gets no session.
CREATE TRIGGER sessions_no_disabled_account
BEFORE INSERT ON sessions
WHEN EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND disabled_at IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'a locked account cannot sign in');
END;

CREATE TRIGGER sessions_no_disabled_account_update
BEFORE UPDATE OF account_id ON sessions
WHEN EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND disabled_at IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'a locked account cannot sign in');
END;

-- (c) An account is locked only after roles.Service.RemovePrincipal has
-- withdrawn its roles, so every end of an assignment is in the audit log
-- and a locked account never counts as an administrator: the trigger
-- role_assignments_keep_account_admin from 0007 stays correct unchanged.
-- The insert trigger covers REPLACE INTO accounts.
CREATE TRIGGER accounts_no_lock_with_roles
BEFORE UPDATE OF disabled_at ON accounts
WHEN NEW.disabled_at IS NOT NULL
	AND EXISTS (SELECT 1 FROM role_assignments WHERE principal_id = NEW.id)
BEGIN
	SELECT RAISE(ABORT, 'withdraw the roles of an account before locking it');
END;

CREATE TRIGGER accounts_no_locked_insert_with_roles
BEFORE INSERT ON accounts
WHEN NEW.disabled_at IS NOT NULL
	AND EXISTS (SELECT 1 FROM role_assignments WHERE principal_id = NEW.id)
BEGIN
	SELECT RAISE(ABORT, 'withdraw the roles of an account before locking it');
END;

-- Roles an account held when the administration locked it, so that
-- unlocking can give them back without reconstructing them from memory or
-- the audit log. Kept until the account is unlocked or deleted; a lock
-- because the member left remembers nothing (the roles end for good). A
-- deleted role drops out by itself.
CREATE TABLE account_locked_roles (
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	role_id    TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
	PRIMARY KEY (account_id, role_id)
) STRICT;

-- Serves the cascade when a role is deleted.
CREATE INDEX account_locked_roles_role ON account_locked_roles (role_id);
