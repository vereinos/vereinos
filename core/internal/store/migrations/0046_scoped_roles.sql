-- Club structure, part 4-i (docs/konzept-vereinsstruktur.md, docs/rollen.md,
-- "Rollen mit Geltungsbereich"): a role assigned to an account for one
-- department and all its sub-departments. Only roles.Service (files
-- roles/scoped*.go) reads this table; every other check of rights sees
-- club-wide assignments only, so a forgotten reader fails closed. Purpose
-- and retention are described in docs/datenschutz/rollen-geltungsbereich.md.

CREATE TABLE scoped_role_assignments (
	-- Pseudonymous ID of the account holding the role.
	principal_id  TEXT NOT NULL CHECK (length(principal_id) BETWEEN 1 AND 64),
	-- The role; deleting it deletes its assignments (roles.Service records
	-- role.scope_unassign for each first).
	role_id       TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
	-- The top of the scope; a department with assignments is not deleted.
	department_id TEXT NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
	-- When the role was assigned (RFC 3339, UTC), for support and audits.
	created_at    TEXT NOT NULL,
	PRIMARY KEY (principal_id, role_id, department_id)
) STRICT;

-- Deleting a department and moving one (rolereach) look up by department,
-- deleting a role and listing its assignments by role.
CREATE INDEX scoped_role_assignments_department ON scoped_role_assignments (department_id);
CREATE INDEX scoped_role_assignments_role ON scoped_role_assignments (role_id);

-- The messages of these triggers are checked in store/scopedroles_test.go;
-- change them together. roles.Service refuses first with a field or error
-- code, the triggers back it for every other writer.

-- (1) "admin" only directly and club-wide (E4): the view effective_admins
-- reads role_assignments only.
CREATE TRIGGER scoped_role_assignments_no_admin_insert
BEFORE INSERT ON scoped_role_assignments
WHEN NEW.role_id = 'admin'
BEGIN
	SELECT RAISE(ABORT, 'scoped role: admin cannot be assigned with a scope');
END;

CREATE TRIGGER scoped_role_assignments_no_admin_update
BEFORE UPDATE ON scoped_role_assignments
WHEN NEW.role_id = 'admin'
BEGIN
	SELECT RAISE(ABORT, 'scoped role: admin cannot be assigned with a scope');
END;

-- (2) Only roles whose rights are all scopable (access.Scopable lists the
-- same rights; change both together).
CREATE TRIGGER scoped_role_assignments_scopable
BEFORE INSERT ON scoped_role_assignments
WHEN EXISTS (SELECT 1 FROM role_rights WHERE role_id = NEW.role_id
	AND "right" NOT IN ('core.members.read', 'core.members.write'))
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

-- (3) A role assigned with a scope gets no right that acts club-wide only.
CREATE TRIGGER role_rights_scopable_insert
BEFORE INSERT ON role_rights
WHEN NEW."right" NOT IN ('core.members.read', 'core.members.write')
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = NEW.role_id)
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

CREATE TRIGGER role_rights_scopable_update
BEFORE UPDATE ON role_rights
WHEN NEW."right" NOT IN ('core.members.read', 'core.members.write')
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = NEW.role_id)
BEGIN
	SELECT RAISE(ABORT, 'scoped role: the role has a right that acts club-wide only');
END;

-- (4) As for direct roles (0007, 0009, 0026, 0042): only existing,
-- unlocked regular accounts whose member has no leaving date. Covers
-- REPLACE and upserts, which run the insert; (5) rules out UPDATE.
CREATE TRIGGER scoped_role_assignments_need_account
BEFORE INSERT ON scoped_role_assignments
WHEN NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.principal_id)
BEGIN
	SELECT RAISE(ABORT, 'roles can only be assigned to accounts');
END;

CREATE TRIGGER scoped_role_assignments_no_disabled_account
BEFORE INSERT ON scoped_role_assignments
WHEN EXISTS (SELECT 1 FROM accounts WHERE id = NEW.principal_id AND disabled_at IS NOT NULL)
BEGIN
	SELECT RAISE(ABORT, 'roles cannot be assigned to a locked account');
END;

CREATE TRIGGER scoped_role_assignments_no_guest
BEFORE INSERT ON scoped_role_assignments
WHEN EXISTS (SELECT 1 FROM accounts WHERE id = NEW.principal_id AND kind = 'guest')
BEGIN
	SELECT RAISE(ABORT, 'guests get no role');
END;

CREATE TRIGGER scoped_role_assignments_no_leaving_member
BEFORE INSERT ON scoped_role_assignments
WHEN EXISTS (
	SELECT 1 FROM accounts a JOIN members m ON m.id = a.member_id
	WHERE a.id = NEW.principal_id AND m.left_on IS NOT NULL
)
BEGIN
	SELECT RAISE(ABORT, 'roles cannot be assigned to an account whose member is leaving');
END;

-- (5) An assignment is given or withdrawn, never changed in place: an
-- update would skip the checks of roles.Service.AssignScoped.
CREATE TRIGGER scoped_role_assignments_fixed
BEFORE UPDATE ON scoped_role_assignments
BEGIN
	SELECT RAISE(ABORT, 'scoped role: an assignment cannot change');
END;

-- (6) As accounts_no_delete_with_roles and accounts_no_lock_with_roles
-- (0007, 0009): roles.Service.RemovePrincipal withdraws these assignments
-- first, so every end is in the audit log.
CREATE TRIGGER accounts_no_delete_with_scoped_roles
BEFORE DELETE ON accounts
WHEN EXISTS (SELECT 1 FROM scoped_role_assignments WHERE principal_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'withdraw the roles of an account before deleting it');
END;

CREATE TRIGGER accounts_no_lock_with_scoped_roles
BEFORE UPDATE OF disabled_at ON accounts
WHEN NEW.disabled_at IS NOT NULL
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE principal_id = NEW.id)
BEGIN
	SELECT RAISE(ABORT, 'withdraw the roles of an account before locking it');
END;

CREATE TRIGGER accounts_no_locked_insert_with_scoped_roles
BEFORE INSERT ON accounts
WHEN NEW.disabled_at IS NOT NULL
	AND EXISTS (SELECT 1 FROM scoped_role_assignments WHERE principal_id = NEW.id)
BEGIN
	SELECT RAISE(ABORT, 'withdraw the roles of an account before locking it');
END;
