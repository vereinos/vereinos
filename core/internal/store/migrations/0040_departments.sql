-- Club structure, part 1 (docs/konzept-vereinsstruktur.md): departments
-- as a tree, their fee types and which member belongs to which department
-- when. Purpose and retention are described in
-- docs/datenschutz/abteilungen.md. The service is departments.Service; the
-- triggers below back its checks, so no other writer can break the rules.

-- Departments of the club (e.g. "Fußball", "Fußball / Jugend"). Organisation
-- data without personal reference.
CREATE TABLE departments (
	-- Random UUIDv4 from crypto/rand.
	id         TEXT NOT NULL PRIMARY KEY,
	-- Short key (a-z, 0-9, -), unique in the club: stable name of the
	-- department for a later transport between installations (E7). Suggested
	-- from the name, never from personal data.
	key        TEXT NOT NULL UNIQUE CHECK (length(key) BETWEEN 1 AND 64 AND key NOT GLOB '*[^a-z0-9-]*'),
	-- Parent department; NULL for a department at the top. A department with
	-- sub-departments cannot be deleted.
	parent_id  TEXT NULL REFERENCES departments (id) ON DELETE RESTRICT CHECK (parent_id IS NULL OR parent_id <> id),
	-- Display name chosen by the club, unique among siblings (the service
	-- compares without case).
	name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	-- Creation time of the row (RFC 3339, UTC), for operations and support.
	created_at TEXT NOT NULL,
	-- Time of the last change (RFC 3339, UTC), for operations and support.
	updated_at TEXT NOT NULL
) STRICT;

-- Children of a department: tree, depth and the check before deleting.
CREATE INDEX departments_parent ON departments (parent_id);

-- Fee types of a department (e.g. "Erwachsene", "Jugend"): named categories
-- only; amounts belong to the module for fees.
CREATE TABLE fee_types (
	-- Random UUIDv4 from crypto/rand.
	id            TEXT NOT NULL PRIMARY KEY,
	-- Department the fee type belongs to; it never changes.
	department_id TEXT NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
	-- Short key (a-z, 0-9, -), unique within the department, for a later
	-- transport (E7).
	key           TEXT NOT NULL CHECK (length(key) BETWEEN 1 AND 64 AND key NOT GLOB '*[^a-z0-9-]*'),
	-- Display name, unique within the department (the service compares
	-- without case).
	name          TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
	-- Creation time of the row (RFC 3339, UTC), for operations and support.
	created_at    TEXT NOT NULL,
	-- Time of the last change (RFC 3339, UTC), for operations and support.
	updated_at    TEXT NOT NULL,
	UNIQUE (department_id, key)
) STRICT;

-- A fee type stays in its department: memberships rely on it.
CREATE TRIGGER fee_types_department_fixed
BEFORE UPDATE OF department_id ON fee_types
WHEN NEW.department_id IS NOT OLD.department_id
BEGIN
	SELECT RAISE(ABORT, 'department structure: a fee type cannot change its department');
END;

-- Who belongs to which department from when to when, with which fee type.
-- Personal data: proof of the membership in the department (department
-- fees, claims under § 195 BGB). Erased with the member (cascade) or, once
-- ended, member_retention_years full calendar years after the year of the
-- end (departments.Service.PurgeExpired).
CREATE TABLE department_memberships (
	-- Random UUIDv4 from crypto/rand.
	id            TEXT NOT NULL PRIMARY KEY,
	-- The member; its erasure takes the memberships along.
	member_id     TEXT NOT NULL REFERENCES members (id) ON DELETE CASCADE,
	-- The department; it cannot be deleted while memberships name it.
	department_id TEXT NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
	-- Fee type of the department; NULL without one.
	fee_type_id   TEXT NULL REFERENCES fee_types (id) ON DELETE RESTRICT,
	-- First day (YYYY-MM-DD), not before the member joined the club.
	started_on    TEXT NOT NULL CHECK (started_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	-- Last day (YYYY-MM-DD); NULL while open. Start of the retention period.
	ended_on      TEXT CHECK (ended_on IS NULL OR (ended_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND ended_on >= started_on)),
	-- Creation time of the row (RFC 3339, UTC), for operations and support.
	created_at    TEXT NOT NULL,
	-- Time of the last change (RFC 3339, UTC), for operations and support.
	updated_at    TEXT NOT NULL
) STRICT;

-- Memberships of a member (member page, access report, overlap trigger).
CREATE INDEX department_memberships_member ON department_memberships (member_id, department_id);
-- Members of a department (filter of the member list, check before deleting).
CREATE INDEX department_memberships_department ON department_memberships (department_id);
-- The purge deletes by ended_on.
CREATE INDEX department_memberships_ended_on ON department_memberships (ended_on);
-- The check before deleting a fee type.
CREATE INDEX department_memberships_fee_type ON department_memberships (fee_type_id);

-- The rules of a membership, for INSERT and UPDATE alike. The messages are
-- the constants in store/departments.go; change them together.
CREATE TRIGGER department_memberships_check_insert
BEFORE INSERT ON department_memberships
BEGIN
	SELECT RAISE(ABORT, 'department membership: fee type of another department')
	WHERE NEW.fee_type_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM fee_types WHERE id = NEW.fee_type_id AND department_id = NEW.department_id);
	SELECT RAISE(ABORT, 'department membership: starts before joining')
	WHERE EXISTS (SELECT 1 FROM members WHERE id = NEW.member_id AND NEW.started_on < joined_on);
	SELECT RAISE(ABORT, 'department membership: overlapping period')
	WHERE EXISTS (SELECT 1 FROM department_memberships o
		WHERE o.member_id = NEW.member_id AND o.department_id = NEW.department_id AND o.id <> NEW.id
			AND NEW.started_on <= coalesce(o.ended_on, '9999-12-31')
			AND o.started_on <= coalesce(NEW.ended_on, '9999-12-31'));
END;

CREATE TRIGGER department_memberships_check_update
BEFORE UPDATE ON department_memberships
BEGIN
	SELECT RAISE(ABORT, 'department membership: fee type of another department')
	WHERE NEW.fee_type_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM fee_types WHERE id = NEW.fee_type_id AND department_id = NEW.department_id);
	SELECT RAISE(ABORT, 'department membership: starts before joining')
	WHERE EXISTS (SELECT 1 FROM members WHERE id = NEW.member_id AND NEW.started_on < joined_on);
	SELECT RAISE(ABORT, 'department membership: overlapping period')
	WHERE EXISTS (SELECT 1 FROM department_memberships o
		WHERE o.member_id = NEW.member_id AND o.department_id = NEW.department_id AND o.id <> NEW.id
			AND NEW.started_on <= coalesce(o.ended_on, '9999-12-31')
			AND o.started_on <= coalesce(NEW.ended_on, '9999-12-31'));
END;

-- The joining date of a member does not move behind the start of one of its
-- department memberships (members.Service.Update answers joined_on =
-- after_department_start).
CREATE TRIGGER members_joined_before_departments
BEFORE UPDATE OF joined_on ON members
WHEN EXISTS (SELECT 1 FROM department_memberships WHERE member_id = NEW.id AND started_on < NEW.joined_on)
BEGIN
	SELECT RAISE(ABORT, 'member: joined after the start of a department membership');
END;

-- State of the assistant "Set up departments" (docs/abteilungen.md): one
-- state of the club, offered on the start page of the administration until
-- someone finishes or dismisses it. Unlike wizard and wizard_step of 0011
-- (the first setup of the core) it has no step counter, and unlike
-- import_wizard it is no state per account.
ALTER TABLE club ADD COLUMN structure_wizard TEXT NOT NULL DEFAULT 'open'
	CHECK (structure_wizard IN ('open', 'later', 'dismissed', 'done'));
