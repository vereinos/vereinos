-- Chat, part 3d-i: groups bound to a role of the core.
--
-- role_id: the fixed ID of the role (core role directory) whose active
-- holders are the members of this group; NULL for a normal group and
-- always for direct conversations. Only the ID is stored, never the name
-- of the role or who holds it (those stay in memory). Goes with the
-- group; a role deleted in the core sets it back to NULL.
ALTER TABLE conversations ADD COLUMN role_id TEXT
	CHECK (role_id IS NULL OR (kind = 'group' AND length(role_id) BETWEEN 1 AND 64));

-- At most one group per role.
CREATE UNIQUE INDEX conversations_role ON conversations (role_id) WHERE role_id IS NOT NULL;
