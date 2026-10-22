-- Roles and rights (issue #4, package core/internal/roles). A role bundles
-- rights from the core and from module manifests; principals get roles.
-- Purpose: access control. Assignments are kept until the role is withdrawn
-- or the account is deleted (roles.Service.RemovePrincipal); see
-- docs/rollen.md.
CREATE TABLE roles (
	-- Fixed, human-readable key such as "kassenwart" (^[a-z][a-z0-9-]{1,31}$),
	-- never changed; "rights" is reserved for the API path.
	id         TEXT NOT NULL PRIMARY KEY CHECK (
		length(id) BETWEEN 2 AND 32
		AND substr(id, 1, 1) BETWEEN 'a' AND 'z'
		AND id NOT GLOB '*[^a-z0-9-]*'
		AND id <> 'rights'),
	-- Display name chosen by the club, e.g. "Kassenwart".
	name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	-- 1 for roles the core ships and protects (admin): no rename, no rights
	-- change, no delete.
	builtin    INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1)),
	-- Creation time (RFC 3339, UTC), for operations and support.
	created_at TEXT NOT NULL,
	-- Time of the last change of name or rights (RFC 3339, UTC).
	updated_at TEXT NOT NULL
) STRICT;

CREATE TABLE role_rights (
	-- The role that grants the right.
	role_id TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
	-- A right from the catalog, e.g. "core.members.read" or
	-- "imkerei.staende.lesen". Rights of removed modules stay and have no
	-- effect.
	"right" TEXT NOT NULL CHECK (length("right") BETWEEN 1 AND 128),
	PRIMARY KEY (role_id, "right")
) STRICT;

CREATE TABLE role_assignments (
	-- Pseudonymous ID of the person (account) holding the role.
	principal_id TEXT NOT NULL CHECK (length(principal_id) BETWEEN 1 AND 64),
	-- The role the person holds.
	role_id      TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
	-- When the role was assigned (RFC 3339, UTC), for support and audits.
	created_at   TEXT NOT NULL,
	PRIMARY KEY (principal_id, role_id)
) STRICT;

-- Listing the holders of a role, counting admins and the cascade on delete
-- look up by role.
CREATE INDEX role_assignments_role ON role_assignments (role_id);

-- The admin role holds every right of the catalog implicitly, so it has no
-- rows in role_rights.
INSERT INTO roles (id, name, builtin, created_at, updated_at)
VALUES ('admin', 'Administration', 1,
	strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- Guards against bugs and stray SQL: built-in roles stay as shipped.
CREATE TRIGGER roles_builtin_no_delete
BEFORE DELETE ON roles
WHEN OLD.builtin = 1
BEGIN
	SELECT RAISE(ABORT, 'built-in roles cannot be deleted');
END;

CREATE TRIGGER roles_builtin_no_update
BEFORE UPDATE ON roles
WHEN OLD.builtin = 1 OR NEW.builtin <> OLD.builtin
BEGIN
	SELECT RAISE(ABORT, 'built-in roles cannot be changed');
END;

-- REPLACE, INSERT OR REPLACE and upserts delete a conflicting row without
-- firing roles_builtin_no_delete (recursive_triggers is off), while
-- ON DELETE CASCADE still removes its rights and assignments. So an insert
-- may neither name a built-in role nor create one. Created after the seed,
-- which it would reject.
CREATE TRIGGER roles_builtin_no_insert
BEFORE INSERT ON roles
WHEN NEW.builtin <> 0 OR EXISTS (SELECT 1 FROM roles WHERE id = NEW.id AND builtin = 1)
BEGIN
	SELECT RAISE(ABORT, 'built-in roles cannot be created or replaced');
END;

-- The id is fixed. UPDATE OR REPLACE to the id of another role would delete
-- that role the same way.
CREATE TRIGGER roles_id_fixed
BEFORE UPDATE OF id ON roles
WHEN NEW.id IS NOT OLD.id
BEGIN
	SELECT RAISE(ABORT, 'role ids cannot be changed');
END;

CREATE TRIGGER role_rights_builtin_none
BEFORE INSERT ON role_rights
WHEN (SELECT builtin FROM roles WHERE id = NEW.role_id) = 1
BEGIN
	SELECT RAISE(ABORT, 'built-in roles have no stored rights');
END;

CREATE TRIGGER role_rights_builtin_none_update
BEFORE UPDATE ON role_rights
WHEN (SELECT builtin FROM roles WHERE id = NEW.role_id) = 1
BEGIN
	SELECT RAISE(ABORT, 'built-in roles have no stored rights');
END;

-- Assignments are inserted and deleted, never changed; an update could move
-- "admin" away from its last holder.
CREATE TRIGGER role_assignments_no_update
BEFORE UPDATE ON role_assignments
BEGIN
	SELECT RAISE(ABORT, 'role assignments cannot be changed');
END;

-- Backs roles.Service: the last holder of "admin" keeps it. REPLACE on an
-- assignment skips this trigger but re-inserts the same principal and role,
-- so it cannot remove an administrator.
CREATE TRIGGER role_assignments_keep_admin
BEFORE DELETE ON role_assignments
WHEN OLD.role_id = 'admin'
	AND (SELECT COUNT(*) FROM role_assignments WHERE role_id = 'admin') < 2
BEGIN
	SELECT RAISE(ABORT, 'the last administrator cannot be removed');
END;
