-- F3b: sub cash boxes. An account is kept by the holders of the roles of
-- the core assigned to it (finanzen.teilkasse); the holders themselves
-- come from the role directory of the core and are never stored here.
-- No person, only the IDs of account and role.
CREATE TABLE sub_cash_roles (
	account_id TEXT NOT NULL REFERENCES accounts (id),
	-- ^[a-z][a-z0-9-]{1,31}$ like a role of the core.
	role_id TEXT NOT NULL CHECK (length(role_id) BETWEEN 2 AND 32 AND substr(role_id, 1, 1) BETWEEN 'a' AND 'z'
		AND role_id NOT GLOB '*[^a-z0-9-]*'),
	PRIMARY KEY (account_id, role_id)
) STRICT, WITHOUT ROWID;

CREATE TRIGGER sub_cash_roles_limit BEFORE INSERT ON sub_cash_roles
WHEN (SELECT count(*) FROM sub_cash_roles WHERE account_id = NEW.account_id) >= 8
BEGIN
	SELECT RAISE(ABORT, 'too many roles for the account');
END;
