-- Club structure, part 2 (docs/konzept-vereinsstruktur.md): groups of
-- members, kept by hand ("manual") or derived from a rule over departments
-- and fee types ("rule"). Purpose and retention are described in
-- docs/datenschutz/gruppen.md. The service is groups.Service; the triggers
-- below back its checks, so no other writer can break the rules. The
-- members of a rule group are computed on every read and never stored.

-- Groups of the club (e.g. "Übungsleiter", "Jugend Fußball"). Organisation
-- data without personal reference.
CREATE TABLE groups (
	-- Random UUIDv4 from crypto/rand.
	id         TEXT NOT NULL PRIMARY KEY,
	-- Short key (a-z, 0-9, -), unique in the club: stable name of the group
	-- for a later transport between installations (E7). Suggested from the
	-- name, never from personal data.
	key        TEXT NOT NULL UNIQUE CHECK (length(key) BETWEEN 1 AND 64 AND key NOT GLOB '*[^a-z0-9-]*'),
	-- Display name chosen by the club, unique in the club (the service
	-- compares without case).
	name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	-- 'manual': members are added by hand (group_members); 'rule': members
	-- follow from group_rules. Fixed once the group exists.
	kind       TEXT NOT NULL CHECK (kind IN ('manual', 'rule')),
	-- Creation time of the row (RFC 3339, UTC), for operations and support.
	created_at TEXT NOT NULL,
	-- Time of the last change (RFC 3339, UTC), for operations and support.
	updated_at TEXT NOT NULL
) STRICT;

-- The kind of a group never changes: a manual group does not turn into a
-- rule group and back. The messages of all triggers below are checked in
-- store/groups_test.go; change them together.
CREATE TRIGGER groups_kind_fixed
BEFORE UPDATE OF kind ON groups
WHEN NEW.kind IS NOT OLD.kind
BEGIN
	SELECT RAISE(ABORT, 'group: the kind cannot change');
END;

-- The rule of a rule group: a member is in the group on a day when at least
-- one line matches. A table instead of JSON, so that the foreign keys keep
-- a named department or fee type from being deleted. No personal data.
CREATE TABLE group_rules (
	-- The rule group; deleting it deletes its rule.
	group_id      TEXT NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
	-- Order of the line within the rule (0–19), as the club entered it.
	position      INTEGER NOT NULL CHECK (position BETWEEN 0 AND 19),
	-- Department whose members match; it cannot be deleted while a rule
	-- names it.
	department_id TEXT NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
	-- 1: members of sub-departments match as well; 0: only the department.
	subtree       INTEGER NOT NULL CHECK (subtree IN (0, 1)),
	-- Fee type of the department the membership must have; NULL for any.
	fee_type_id   TEXT NULL REFERENCES fee_types (id) ON DELETE RESTRICT,
	PRIMARY KEY (group_id, position)
) STRICT;

-- The checks before deleting a department or a fee type.
CREATE INDEX group_rules_department ON group_rules (department_id);
CREATE INDEX group_rules_fee_type ON group_rules (fee_type_id);

-- A rule line belongs to a rule group, names a fee type of its own
-- department and, with a fee type, no sub-departments.
CREATE TRIGGER group_rules_check_insert
BEFORE INSERT ON group_rules
BEGIN
	SELECT RAISE(ABORT, 'group rule: not a rule group')
	WHERE NOT EXISTS (SELECT 1 FROM groups WHERE id = NEW.group_id AND kind = 'rule');
	SELECT RAISE(ABORT, 'group rule: fee type of another department')
	WHERE NEW.fee_type_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM fee_types WHERE id = NEW.fee_type_id AND department_id = NEW.department_id);
	SELECT RAISE(ABORT, 'group rule: fee type with sub-departments')
	WHERE NEW.fee_type_id IS NOT NULL AND NEW.subtree <> 0;
END;

CREATE TRIGGER group_rules_check_update
BEFORE UPDATE ON group_rules
BEGIN
	SELECT RAISE(ABORT, 'group rule: not a rule group')
	WHERE NOT EXISTS (SELECT 1 FROM groups WHERE id = NEW.group_id AND kind = 'rule');
	SELECT RAISE(ABORT, 'group rule: fee type of another department')
	WHERE NEW.fee_type_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM fee_types WHERE id = NEW.fee_type_id AND department_id = NEW.department_id);
	SELECT RAISE(ABORT, 'group rule: fee type with sub-departments')
	WHERE NEW.fee_type_id IS NOT NULL AND NEW.subtree <> 0;
END;

-- Members of a manual group. Personal data: who belongs to which group.
-- Removing deletes the row at once (no history); otherwise it stays as long
-- as the member is stored and goes with it (cascade), so that taking back
-- a leaving loses nothing. Only members active on a day count on that day.
CREATE TABLE group_members (
	-- The manual group; deleting it deletes its entries.
	group_id  TEXT NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
	-- The member; its erasure takes the entries along.
	member_id TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	-- When the member was added (RFC 3339, UTC), shown in the access report.
	added_at  TEXT NOT NULL,
	PRIMARY KEY (group_id, member_id)
) STRICT;

-- The groups of a member (access report, GroupsOfMember).
CREATE INDEX group_members_member ON group_members (member_id);

-- Only manual groups have entries; the members of a rule group are derived.
CREATE TRIGGER group_members_check_insert
BEFORE INSERT ON group_members
WHEN EXISTS (SELECT 1 FROM groups WHERE id = NEW.group_id AND kind = 'rule')
BEGIN
	SELECT RAISE(ABORT, 'group member: rule group');
END;

CREATE TRIGGER group_members_check_update
BEFORE UPDATE OF group_id ON group_members
WHEN EXISTS (SELECT 1 FROM groups WHERE id = NEW.group_id AND kind = 'rule')
BEGIN
	SELECT RAISE(ABORT, 'group member: rule group');
END;
