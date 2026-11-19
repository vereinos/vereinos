-- Club structure, part 3 (docs/konzept-vereinsstruktur.md, docs/rollen.md):
-- a role bound to a group. Every active regular account whose member is in
-- the group today holds the role; nothing about that is stored, it is
-- computed on every check (roles.Service). Purpose and retention are
-- described in docs/datenschutz/gruppen.md.

-- Bindings of roles to groups. Organisation data without personal
-- reference: which role a group gives, never who is in it.
CREATE TABLE role_group_assignments (
	-- The role; deleting it deletes its bindings.
	role_id    TEXT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
	-- The group; deleting it deletes its bindings (groups.Service records
	-- them in group.delete).
	group_id   TEXT NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
	-- When the role was bound (RFC 3339, UTC), for operations and support.
	created_at TEXT NOT NULL,
	PRIMARY KEY (role_id, group_id)
) STRICT;

-- The roles of a group (rights checks, group.delete).
CREATE INDEX role_group_assignments_group ON role_group_assignments (group_id);

-- "admin" never comes through a group: there is always an effective
-- administrator (view effective_admins, migration 0036), and that view
-- reads role_assignments only. roles.Service refuses first
-- (admin_not_allowed); the triggers back it for every other writer. The
-- messages are checked in store/rolegroups_test.go; change them together.
CREATE TRIGGER role_group_assignments_no_admin_insert
BEFORE INSERT ON role_group_assignments
WHEN NEW.role_id = 'admin'
BEGIN
	SELECT RAISE(ABORT, 'role group: admin cannot be bound to a group');
END;

CREATE TRIGGER role_group_assignments_no_admin_update
BEFORE UPDATE ON role_group_assignments
WHEN NEW.role_id = 'admin'
BEGIN
	SELECT RAISE(ABORT, 'role group: admin cannot be bound to a group');
END;

-- A binding is bound or unbound, never changed in place: an update would
-- skip the checks of binding (roles.Service.BindGroup).
CREATE TRIGGER role_group_assignments_fixed
BEFORE UPDATE ON role_group_assignments
BEGIN
	SELECT RAISE(ABORT, 'role group: a binding cannot change');
END;

-- The account that created an invitation. Redeeming checks again that it
-- may give every role the member reaches through groups (auth.InviteFinish):
-- groups can change in between. A pseudonymous account ID that goes with
-- the invitation (redeemed, expired, revoked); NULL once the account is
-- deleted and for invitations from before this migration, which then give
-- no group role (redeeming fails while the member reaches one).
ALTER TABLE invitations ADD COLUMN invited_by TEXT NULL REFERENCES accounts (id) ON DELETE SET NULL;
